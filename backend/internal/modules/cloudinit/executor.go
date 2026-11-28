package cloudinit

import (
	"context"
	"errors"
	"fmt"
	"path"
	"strings"
	"time"

	"github.com/h4k4ri/astronomican/backend/internal/shared/logger"
	agentv1 "github.com/h4k4ri/astronomican/backend/proto/agent/v1"
)

// NodeExecutor runs the node-side work of cloud-init jobs. Two
// implementations exist: the Astronomican agent installed on the node (when it
// is online and not revoked) and the direct path (Proxmox API from the
// backend, SSH as root for template images). The service picks one per job
// with executorFor and does not care which runs.
type NodeExecutor interface {
	// Kind is "agent" or "ssh".
	Kind() string
	DeployVM(ctx context.Context, d *Deployment, src SourceVolume, password string, h StepHooks) error
	StartVM(ctx context.Context, d *Deployment, h StepHooks) error
	StopVM(ctx context.Context, d *Deployment, h StepHooks) error
	// DeleteVM returns ErrVMGone when the VM no longer exists.
	DeleteVM(ctx context.Context, d *Deployment, h StepHooks) error
	CreateTemplate(ctx context.Context, t *Template, h StepHooks) error
	DeleteTemplate(ctx context.Context, t *Template) error
}

// SourceVolume is the image volume a deployment imports its disk from.
type SourceVolume struct {
	StorageID string
	VolumeID  string
}

// StepHooks report progress back into the job and resource records.
type StepHooks struct {
	// Progress moves the job to a new step; stage is the resource status
	// (creating, importing_disk, ...). upid may be empty.
	Progress func(stage, message string, progress int, upid string)
	// Task records the Proxmox task currently running.
	Task func(upid string)
	// OwnVM records whether this deployment owns the VM at its VMID.
	OwnVM func(owned bool) error
}

func (h StepHooks) progress(stage, message string, pct int, upid string) {
	if h.Progress != nil {
		h.Progress(stage, message, pct, upid)
	}
}

func (h StepHooks) task(upid string) {
	if h.Task != nil && upid != "" {
		h.Task(upid)
	}
}

func (h StepHooks) own(owned bool) error {
	if h.OwnVM != nil {
		return h.OwnVM(owned)
	}
	return nil
}

// StepError is a failed step: Message is the job message, Err the cause.
type StepError struct {
	Message string
	UPID    string
	Err     error
}

func (e *StepError) Error() string { return e.Message + ": " + e.Err.Error() }
func (e *StepError) Unwrap() error { return e.Err }

func stepErr(message string, err error, upid string) error {
	return &StepError{Message: message, Err: err, UPID: upid}
}

// ErrVMGone is returned by DeleteVM when the VM was already removed.
var ErrVMGone = errors.New("vm does not exist")

// AgentRunner is the agents module as seen from cloud-init.
type AgentRunner interface {
	// AgentForNode returns the ID of an online, non-revoked agent bound to
	// the node, or "" when there is none.
	AgentForNode(ctx context.Context, connectionID, nodeName string) (string, error)
	// RunAgentJob dispatches req and waits for the result. Errors raised
	// before the agent received the job wrap ErrAgentJobNotSent.
	RunAgentJob(ctx context.Context, agentID string, req *agentv1.JobRequest, cloudinitJobID string, onUpdate func(*agentv1.JobUpdate)) (*agentv1.JobResult, error)
}

// ErrAgentJobNotSent marks agent errors where nothing ran on the node.
var ErrAgentJobNotSent = errors.New("job was not sent to the agent")

// SetAgentRunner enables the agent path. Without it every job runs direct.
func (s *Service) SetAgentRunner(r AgentRunner) { s.agents = r }

// ExecutorInfo tells the UI how jobs for a node will run.
type ExecutorInfo struct {
	Kind    string `json:"kind"` // agent | ssh
	AgentID string `json:"agent_id,omitempty"`
}

// executorFor picks the agent when the node has one online, else the direct path.
func (s *Service) executorFor(ctx context.Context, connectionID, nodeName string) NodeExecutor {
	if s.agents != nil {
		agentID, err := s.agents.AgentForNode(ctx, connectionID, nodeName)
		if err != nil {
			logger.Warn("cloudinit: agent lookup for %s failed, using ssh: %v", nodeName, err)
		} else if agentID != "" {
			return &agentExecutor{runner: s.agents, agentID: agentID}
		}
	}
	return &directExecutor{s: s}
}

func (s *Service) ExecutorFor(ctx context.Context, connectionID, nodeName string) ExecutorInfo {
	ex := s.executorFor(ctx, strings.TrimSpace(connectionID), strings.TrimSpace(nodeName))
	info := ExecutorInfo{Kind: ex.Kind()}
	if a, ok := ex.(*agentExecutor); ok {
		info.AgentID = a.agentID
	}
	return info
}

// ---------------------------------------------------------------- agent

type agentExecutor struct {
	runner  AgentRunner
	agentID string
	// jobID is the cloud-init job the work belongs to (for the agent job record).
	jobID string
}

func (a *agentExecutor) Kind() string { return "agent" }

func (a *agentExecutor) run(ctx context.Context, req *agentv1.JobRequest, h StepHooks) (*agentv1.JobResult, error) {
	return a.runner.RunAgentJob(ctx, a.agentID, req, a.jobID, func(u *agentv1.JobUpdate) {
		h.progress(u.GetStage(), u.GetMessage(), int(u.GetProgress()), u.GetUpid())
		h.task(u.GetUpid())
	})
}

func agentFailure(res *agentv1.JobResult, fallbackMsg string) error {
	msg := fallbackMsg
	if res.GetStage() != "" {
		msg = fmt.Sprintf("%s (etapa: %s)", fallbackMsg, res.GetStage())
	}
	return stepErr(msg, errors.New(defaultString(res.GetError(), "agent reported a failure")), res.GetUpid())
}

func (a *agentExecutor) DeployVM(ctx context.Context, d *Deployment, src SourceVolume, password string, h StepHooks) error {
	h.progress("creating", "Dispatching deployment to the node agent", 5, "")
	// Ownership first, like the direct path: a VM left by a lost agent can
	// still be cleaned up by deleting the deployment.
	if err := h.own(true); err != nil {
		return stepErr("Failed to record VM ownership", err, "")
	}
	res, err := a.run(ctx, &agentv1.JobRequest{TimeoutSeconds: 4 * 3600, Spec: &agentv1.JobRequest_VmDeploy{VmDeploy: &agentv1.VMDeploySpec{
		Vmid:           int32(d.VMID),
		Name:           d.Name,
		CpuCores:       int32(d.CPUCores),
		MemoryMb:       int32(d.MemoryMB),
		Bridge:         d.Bridge,
		ResourcePool:   d.ResourcePool,
		TargetStorage:  d.TargetStorageID,
		SourceVolumeId: src.VolumeID,
		DiskGb:         int32(d.DiskGB),
		CiUser:         d.Username,
		CiPassword:     password,
		SshKeys:        d.SSHKeys,
		IpConfig:       d.IPConfig,
		Start:          true,
	}}}, h)
	if err != nil {
		if errors.Is(err, ErrAgentJobNotSent) {
			_ = h.own(false)
		}
		return stepErr("Agent job failed", err, "")
	}
	if !res.GetSuccess() {
		if !res.GetVmCreated() {
			_ = h.own(false)
		}
		return agentFailure(res, "Deployment failed on the node agent")
	}
	h.progress("running", "Deployment completed by the node agent", 100, res.GetUpid())
	return nil
}

func (a *agentExecutor) power(ctx context.Context, d *Deployment, action agentv1.VMPowerSpec_Action, h StepHooks) error {
	res, err := a.run(ctx, &agentv1.JobRequest{TimeoutSeconds: 1200, Spec: &agentv1.JobRequest_VmPower{VmPower: &agentv1.VMPowerSpec{Vmid: int32(d.VMID), Action: action}}}, h)
	if err != nil {
		return stepErr("Agent job failed", err, "")
	}
	if !res.GetSuccess() {
		return agentFailure(res, "Power action failed on the node agent")
	}
	h.task(res.GetUpid())
	return nil
}

func (a *agentExecutor) StartVM(ctx context.Context, d *Deployment, h StepHooks) error {
	return a.power(ctx, d, agentv1.VMPowerSpec_ACTION_START, h)
}

func (a *agentExecutor) StopVM(ctx context.Context, d *Deployment, h StepHooks) error {
	return a.power(ctx, d, agentv1.VMPowerSpec_ACTION_STOP, h)
}

func (a *agentExecutor) DeleteVM(ctx context.Context, d *Deployment, h StepHooks) error {
	res, err := a.run(ctx, &agentv1.JobRequest{TimeoutSeconds: 1200, Spec: &agentv1.JobRequest_VmDelete{VmDelete: &agentv1.VMDeleteSpec{Vmid: int32(d.VMID)}}}, h)
	if err != nil {
		return stepErr("Agent job failed", err, "")
	}
	if res.GetVmNotFound() {
		return ErrVMGone
	}
	if !res.GetSuccess() {
		return agentFailure(res, "VM delete failed on the node agent")
	}
	h.task(res.GetUpid())
	return nil
}

func (a *agentExecutor) CreateTemplate(ctx context.Context, t *Template, h StepHooks) error {
	h.progress("downloading", "Dispatching template to the node agent", 10, "")
	res, err := a.run(ctx, &agentv1.JobRequest{TimeoutSeconds: 4 * 3600, Spec: &agentv1.JobRequest_TemplateCreate{TemplateCreate: &agentv1.TemplateCreateSpec{
		Vmid:          int32(t.VMID),
		Name:          t.Name,
		SourceUrl:     t.SourceURL,
		Checksum:      t.Checksum,
		FileName:      path.Base(normalizeDownloadPath(t.DownloadPath, t.SourceURL)),
		TargetStorage: t.TargetStorageID,
		Bridge:        defaultString(t.Bridge, defaultTemplateBridge),
		CpuCores:      int32(t.CPUCores),
		MemoryMb:      int32(t.MemoryMB),
	}}}, h)
	if err != nil {
		return stepErr("Agent job failed", err, "")
	}
	if !res.GetSuccess() {
		return agentFailure(res, "Template creation failed on the node agent")
	}
	return nil
}

func (a *agentExecutor) DeleteTemplate(ctx context.Context, t *Template) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	res, err := a.run(ctx, &agentv1.JobRequest{TimeoutSeconds: 540, Spec: &agentv1.JobRequest_TemplateDelete{TemplateDelete: &agentv1.TemplateDeleteSpec{Vmid: int32(t.VMID)}}}, StepHooks{})
	if err != nil {
		return err
	}
	if !res.GetSuccess() && !res.GetVmNotFound() {
		return errors.New(defaultString(res.GetError(), "template delete failed on the node agent"))
	}
	return nil
}

// ---------------------------------------------------------------- direct (API + SSH)

// directExecutor is the original path: the backend calls the Proxmox API for
// VMs and SSHes into the node as root for template images.
type directExecutor struct {
	s *Service
}

func (e *directExecutor) Kind() string { return "ssh" }

func (e *directExecutor) DeployVM(ctx context.Context, d *Deployment, src SourceVolume, password string, h StepHooks) error {
	bundle, err := e.s.newProxmoxClient(ctx, d.ConnectionID)
	if err != nil {
		return stepErr("Failed to prepare Proxmox client", err, "")
	}
	if err := bundle.validateTargetStorage(ctx, d.NodeName, d.TargetStorageID); err != nil {
		return stepErr("Target storage validation failed", err, "")
	}
	sourceSize, err := bundle.getStorageContentSize(ctx, d.NodeName, src.StorageID, src.VolumeID)
	if err != nil {
		return stepErr("Failed to resolve source volume", err, "")
	}
	sourceSizeGB := ceilBytesToGiB(sourceSize)
	if d.DiskGB < sourceSizeGB {
		return stepErr("Disk size validation failed", fmt.Errorf("disk_gb must be greater than or equal to the source image size (%d GB)", sourceSizeGB), "")
	}
	// Never build on top of a guest that already exists: the VMID must be free.
	inUse, err := bundle.vmidInUse(ctx, d.VMID)
	if err != nil {
		return stepErr("Failed to check VMID", err, "")
	}
	if inUse {
		return stepErr("VMID already in use", fmt.Errorf("vmid %d is already used by another guest in this cluster", d.VMID), "")
	}

	h.progress("creating", "Creating empty VM", 10, "")
	// Ownership is recorded before the create call so that a VM left behind by
	// a crash mid-creation can still be cleaned up, and cleared again if the
	// creation fails (the VM is then not ours, or does not exist).
	if err := h.own(true); err != nil {
		return stepErr("Failed to record VM ownership", err, "")
	}
	task, err := bundle.createEmptyVM(ctx, d.NodeName, d.VMID, d.Name, d.CPUCores, d.MemoryMB, d.Bridge, d.ResourcePool)
	if err != nil {
		_ = h.own(false)
		return stepErr("Failed to create VM", err, "")
	}
	h.task(string(task.UPID))
	if err := task.WaitFor(ctx, 900); err != nil {
		_ = h.own(false)
		return stepErr("VM creation task failed", err, string(task.UPID))
	}

	h.progress("importing_disk", "Importing disk image", 35, string(task.UPID))
	importTask, err := bundle.importDisk(ctx, d.NodeName, d.VMID, d.TargetStorageID, src.VolumeID)
	if err != nil {
		return stepErr("Failed to import disk", err, string(task.UPID))
	}
	h.task(string(importTask.UPID))
	if err := importTask.WaitFor(ctx, 1800); err != nil {
		return stepErr("Disk import failed", err, string(importTask.UPID))
	}

	h.progress("configuring", "Applying cloud-init configuration", 60, string(importTask.UPID))
	configTask, err := bundle.setCloudInitBootAndDisk(ctx, d.NodeName, d.VMID, d.TargetStorageID, d.Username, password, strings.Join(d.SSHKeys, "\n"), d.IPConfig)
	if err != nil {
		return stepErr("Failed to configure cloud-init", err, "")
	}
	h.task(string(configTask.UPID))
	if err := configTask.WaitFor(ctx, 900); err != nil {
		return stepErr("Cloud-init configuration failed", err, string(configTask.UPID))
	}
	lastUPID := string(configTask.UPID)

	if d.DiskGB > sourceSizeGB {
		h.progress("resizing", "Resizing disk", 80, lastUPID)
		resizeTask, err := bundle.resizeDisk(ctx, d.NodeName, d.VMID, "scsi0", d.DiskGB)
		if err != nil {
			return stepErr("Disk resize failed", err, lastUPID)
		}
		h.task(string(resizeTask.UPID))
		if err := resizeTask.WaitFor(ctx, 1800); err != nil {
			return stepErr("Disk resize failed", err, string(resizeTask.UPID))
		}
		lastUPID = string(resizeTask.UPID)
	}

	h.progress("starting", "Starting virtual machine", 90, lastUPID)
	startTask, err := bundle.startVM(ctx, d.NodeName, d.VMID)
	if err != nil {
		return stepErr("Failed to start VM", err, lastUPID)
	}
	h.task(string(startTask.UPID))
	if err := startTask.WaitFor(ctx, 900); err != nil {
		return stepErr("VM start failed", err, string(startTask.UPID))
	}
	h.progress("running", "Deployment completed successfully", 100, string(startTask.UPID))
	return nil
}

func (e *directExecutor) StartVM(ctx context.Context, d *Deployment, h StepHooks) error {
	bundle, err := e.s.newProxmoxClient(ctx, d.ConnectionID)
	if err != nil {
		return stepErr("Failed to prepare Proxmox client", err, "")
	}
	task, err := bundle.startVM(ctx, d.NodeName, d.VMID)
	if err != nil {
		return stepErr("Failed to start VM", err, "")
	}
	h.task(string(task.UPID))
	if err := task.WaitFor(ctx, 900); err != nil {
		return stepErr("VM start failed", err, string(task.UPID))
	}
	return nil
}

func (e *directExecutor) StopVM(ctx context.Context, d *Deployment, h StepHooks) error {
	bundle, err := e.s.newProxmoxClient(ctx, d.ConnectionID)
	if err != nil {
		return stepErr("Failed to prepare Proxmox client", err, "")
	}
	task, err := bundle.stopVM(ctx, d.NodeName, d.VMID)
	if err != nil {
		return stepErr("Failed to stop VM", err, "")
	}
	h.task(string(task.UPID))
	if err := task.WaitFor(ctx, 900); err != nil {
		return stepErr("VM stop failed", err, string(task.UPID))
	}
	return nil
}

func (e *directExecutor) DeleteVM(ctx context.Context, d *Deployment, h StepHooks) error {
	bundle, err := e.s.newProxmoxClient(ctx, d.ConnectionID)
	if err != nil {
		return stepErr("Failed to prepare Proxmox client", err, "")
	}
	task, err := bundle.deleteVM(ctx, d.NodeName, d.VMID)
	if err != nil {
		if isNotFoundError(err) {
			return ErrVMGone
		}
		return stepErr("Failed to delete VM", err, "")
	}
	h.task(string(task.UPID))
	if err := task.WaitFor(ctx, 900); err != nil {
		if isNotFoundError(err) {
			return ErrVMGone
		}
		return stepErr("VM delete failed", err, string(task.UPID))
	}
	return nil
}

func (e *directExecutor) CreateTemplate(ctx context.Context, t *Template, h StepHooks) error {
	access, secrets, err := e.s.resolveSSHAccess(ctx, t.NodeID)
	if err != nil {
		return stepErr("Failed to resolve SSH access", err, "")
	}
	downloadPath := normalizeDownloadPath(t.DownloadPath, t.SourceURL)
	h.progress("downloading", "Downloading image to node", 20, "")
	if _, err := e.s.runSSHCommand(ctx, access, secrets, buildTemplateCommand(t, downloadPath)); err != nil {
		return stepErr("Template creation failed", err, "")
	}
	return nil
}

func (e *directExecutor) DeleteTemplate(ctx context.Context, t *Template) error {
	access, secrets, err := e.s.resolveSSHAccess(ctx, t.NodeID)
	if err != nil {
		return err
	}
	command := fmt.Sprintf(`
set -eu
VMID=%d
if [ "$(id -u)" -eq 0 ]; then
  QM="qm"
else
  QM="sudo -n qm"
fi
$QM destroy "$VMID" --purge 1
`, t.VMID)
	_, err = e.s.runSSHCommand(ctx, access, secrets, command)
	return err
}
