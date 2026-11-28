package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"os/exec"
	"regexp"
	"strings"
	"time"

	agentv1 "github.com/h4k4ri/astronomican/backend/proto/agent/v1"
)

// Reporter streams job progress back to Astronomican.
type Reporter interface {
	Update(stage, message string, progress int, upid string)
	Log(line string)
}

// CommandRunner runs a program with an argv; never through a shell.
type CommandRunner interface {
	Run(ctx context.Context, name string, args ...string) (string, error)
}

type execRunner struct{}

func (execRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	err := cmd.Run()
	s := out.String()
	if len(s) > 64<<10 {
		s = s[len(s)-64<<10:]
	}
	if err != nil {
		return s, fmt.Errorf("%s %s: %w: %s", name, strings.Join(args, " "), err, strings.TrimSpace(lastLines(s, 5)))
	}
	return s, nil
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}

// Executor runs jobs on the local node.
type Executor struct {
	Node  string
	PVE   PVE
	Cache *ImageCache
	Cmd   CommandRunner
	QM    string
}

// NewExecutor wires the executor for the configured node.
func NewExecutor(cfg *Config, pve PVE, cache *ImageCache) *Executor {
	return &Executor{Node: cfg.NodeName, PVE: pve, Cache: cache, Cmd: execRunner{}, QM: cfg.QMPath}
}

// Capabilities lists the job types this agent understands.
func Capabilities() []string {
	return []string{"image_download", "image_list", "image_delete", "template_create", "template_delete", "vm_deploy", "vm_power", "vm_delete"}
}

// ErrUnknownJob is returned for job types this agent does not know.
var ErrUnknownJob = errors.New("unknown job type refused")

// Handle runs one job and returns its result. Unknown specs are refused.
func (e *Executor) Handle(ctx context.Context, req *agentv1.JobRequest, r Reporter) *agentv1.JobResult {
	res := e.handle(ctx, req, r)
	res.JobId = req.GetJobId()
	return res
}

func fail(stage string, err error) *agentv1.JobResult {
	return &agentv1.JobResult{Success: false, Stage: stage, Error: err.Error()}
}

func (e *Executor) handle(ctx context.Context, req *agentv1.JobRequest, r Reporter) *agentv1.JobResult {
	switch sp := req.GetSpec().(type) {
	case *agentv1.JobRequest_ImageDownload:
		d := sp.ImageDownload
		r.Update("downloading", "Downloading image", 0, "")
		img, err := e.Cache.Ensure(ctx, d.GetUrl(), d.GetChecksum(), d.GetFileName(), downloadProgress(r, 0, 100))
		if err != nil {
			return fail("downloading", err)
		}
		return &agentv1.JobResult{Success: true, Stage: "done", Image: img}
	case *agentv1.JobRequest_ImageList:
		list, err := e.Cache.List()
		if err != nil {
			return fail("listing", err)
		}
		return &agentv1.JobResult{Success: true, Images: list}
	case *agentv1.JobRequest_ImageDelete:
		if err := e.Cache.Delete(sp.ImageDelete.GetFileName()); err != nil {
			return fail("deleting", err)
		}
		return &agentv1.JobResult{Success: true}
	case *agentv1.JobRequest_TemplateCreate:
		return e.templateCreate(ctx, sp.TemplateCreate, r)
	case *agentv1.JobRequest_TemplateDelete:
		if err := validVMID(sp.TemplateDelete.GetVmid()); err != nil {
			return fail("validating", err)
		}
		return e.vmDelete(ctx, sp.TemplateDelete.GetVmid(), true, r)
	case *agentv1.JobRequest_VmDeploy:
		return e.vmDeploy(ctx, sp.VmDeploy, r)
	case *agentv1.JobRequest_VmPower:
		return e.vmPower(ctx, sp.VmPower, r)
	case *agentv1.JobRequest_VmDelete:
		if err := validVMID(sp.VmDelete.GetVmid()); err != nil {
			return fail("validating", err)
		}
		return e.vmDelete(ctx, sp.VmDelete.GetVmid(), sp.VmDelete.GetPurge(), r)
	default:
		return fail("validating", ErrUnknownJob)
	}
}

func downloadProgress(r Reporter, from, to int) func(done, total int64) {
	return func(done, total int64) {
		pct := from
		msg := fmt.Sprintf("Downloading image: %d MiB", done>>20)
		if total > 0 {
			pct = from + int(float64(to-from)*float64(done)/float64(total))
			msg = fmt.Sprintf("Downloading image: %d/%d MiB", done>>20, total>>20)
		}
		r.Update("downloading", msg, pct, "")
	}
}

func (e *Executor) nodePath() string { return "/nodes/" + url.PathEscape(e.Node) }

func (e *Executor) vmPath(vmid int32) string { return e.nodePath() + "/qemu/" + itoa(vmid) }

func (e *Executor) vmidInUse(ctx context.Context, vmid int32) (bool, error) {
	data, err := e.PVE.Get(ctx, "/cluster/resources", url.Values{"type": {"vm"}})
	if err != nil {
		return false, err
	}
	var list []struct {
		VMID int64 `json:"vmid"`
	}
	if err := json.Unmarshal(data, &list); err != nil {
		return false, err
	}
	for _, g := range list {
		if g.VMID == int64(vmid) {
			return true, nil
		}
	}
	return false, nil
}

func (e *Executor) checkStorage(ctx context.Context, storage string) error {
	data, err := e.PVE.Get(ctx, e.nodePath()+"/storage", nil)
	if err != nil {
		return err
	}
	var list []struct {
		Storage string `json:"storage"`
		Enabled *int   `json:"enabled"`
		Active  int    `json:"active"`
		Content string `json:"content"`
	}
	if err := json.Unmarshal(data, &list); err != nil {
		return err
	}
	for _, s := range list {
		if s.Storage != storage {
			continue
		}
		if (s.Enabled != nil && *s.Enabled != 1) || s.Active != 1 {
			return fmt.Errorf("storage %s is not active", storage)
		}
		if !strings.Contains(s.Content, "images") && !strings.Contains(s.Content, "rootdir") {
			return fmt.Errorf("storage %s does not support VM disks", storage)
		}
		return nil
	}
	return fmt.Errorf("storage %s not found on node %s", storage, e.Node)
}

func (e *Executor) volumeSize(ctx context.Context, volid string) (int64, error) {
	storage, _, _ := strings.Cut(volid, ":")
	data, err := e.PVE.Get(ctx, e.nodePath()+"/storage/"+url.PathEscape(storage)+"/content", nil)
	if err != nil {
		return 0, err
	}
	var list []struct {
		Volid string `json:"volid"`
		Size  int64  `json:"size"`
	}
	if err := json.Unmarshal(data, &list); err != nil {
		return 0, err
	}
	for _, c := range list {
		if c.Volid == volid {
			return c.Size, nil
		}
	}
	return 0, fmt.Errorf("volume %s not found in storage %s", volid, storage)
}

// call runs a mutating API call and waits for its task, if any.
func (e *Executor) call(ctx context.Context, r Reporter, method, path string, form url.Values, timeout time.Duration) (string, error) {
	data, err := e.PVE.Do(ctx, method, path, form)
	if err != nil {
		return "", err
	}
	upid := upidOf(data)
	if upid != "" {
		r.Update("", "", -1, upid)
	}
	return upid, waitTask(ctx, e.PVE, e.Node, upid, timeout)
}

func createVMForm(vmid int32, name string, cores, memory int32, bridge, pool string) url.Values {
	f := url.Values{
		"vmid":    {itoa(vmid)},
		"name":    {name},
		"cores":   {itoa(cores)},
		"memory":  {itoa(memory)},
		"ostype":  {"l26"},
		"net0":    {"virtio,bridge=" + bridge},
		"scsihw":  {"virtio-scsi-pci"},
		"serial0": {"socket"},
		"agent":   {"1"},
	}
	if pool != "" {
		f.Set("pool", pool)
	}
	return f
}

// cleanupVM removes a VM this job created and could not finish.
func (e *Executor) cleanupVM(vmid int32, r Reporter) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	_, _ = e.PVE.Do(ctx, http.MethodPost, e.vmPath(vmid)+"/status/stop", nil)
	time.Sleep(2 * time.Second)
	if _, err := e.call(ctx, r, http.MethodDelete, e.vmPath(vmid), url.Values{"purge": {"1"}, "destroy-unreferenced-disks": {"1"}}, 4*time.Minute); err != nil {
		r.Log("cleanup of vm " + itoa(vmid) + " failed: " + err.Error())
	}
}

var importedRe = regexp.MustCompile(`'(?:unused\d+:)?([a-zA-Z][a-zA-Z0-9\-_.]*:[A-Za-z0-9/._\-]+)'`)

func (e *Executor) templateCreate(ctx context.Context, t *agentv1.TemplateCreateSpec, r Reporter) *agentv1.JobResult {
	if err := validateTemplate(t); err != nil {
		return fail("validating", err)
	}
	if err := e.checkStorage(ctx, t.GetTargetStorage()); err != nil {
		return fail("validating", err)
	}
	if inUse, err := e.vmidInUse(ctx, t.GetVmid()); err != nil {
		return fail("validating", err)
	} else if inUse {
		return fail("validating", fmt.Errorf("vmid %d is already in use", t.GetVmid()))
	}

	r.Update("downloading", "Downloading image", 5, "")
	img, err := e.Cache.Ensure(ctx, t.GetSourceUrl(), t.GetChecksum(), t.GetFileName(), downloadProgress(r, 5, 40))
	if err != nil {
		return fail("downloading", err)
	}
	imgPath, err := e.Cache.Path(img.GetFileName())
	if err != nil {
		return fail("downloading", err)
	}

	r.Update("creating", "Creating VM", 45, "")
	vmid := t.GetVmid()
	if _, err := e.call(ctx, r, http.MethodPost, e.nodePath()+"/qemu", createVMForm(vmid, t.GetName(), t.GetCpuCores(), t.GetMemoryMb(), t.GetBridge(), ""), 15*time.Minute); err != nil {
		return fail("creating", err)
	}
	failCleanup := func(stage string, err error) *agentv1.JobResult {
		e.cleanupVM(vmid, r)
		return fail(stage, err)
	}

	r.Update("importing_disk", "Importing disk", 60, "")
	out, err := e.Cmd.Run(ctx, e.QM, "importdisk", itoa(vmid), imgPath, t.GetTargetStorage())
	if err != nil {
		return failCleanup("importing_disk", err)
	}
	volid := ""
	if m := importedRe.FindAllStringSubmatch(out, -1); len(m) > 0 {
		volid = m[len(m)-1][1]
	}
	if volid == "" {
		volid, err = e.unusedDisk(ctx, vmid)
		if err != nil {
			return failCleanup("importing_disk", err)
		}
	}
	if err := validVolume(volid); err != nil {
		return failCleanup("importing_disk", err)
	}

	r.Update("configuring", "Attaching disk", 85, "")
	if _, err := e.call(ctx, r, http.MethodPost, e.vmPath(vmid)+"/config", url.Values{"scsi0": {volid}, "boot": {"order=scsi0"}}, 15*time.Minute); err != nil {
		return failCleanup("configuring", err)
	}
	r.Update("templating", "Converting to template", 95, "")
	upid, err := e.call(ctx, r, http.MethodPost, e.vmPath(vmid)+"/template", nil, 15*time.Minute)
	if err != nil {
		return failCleanup("templating", err)
	}
	if t.GetRemoveCachedImage() {
		_ = e.Cache.Delete(img.GetFileName())
	}
	return &agentv1.JobResult{Success: true, Stage: "done", Upid: upid, VmCreated: true, Image: img}
}

func (e *Executor) unusedDisk(ctx context.Context, vmid int32) (string, error) {
	data, err := e.PVE.Get(ctx, e.vmPath(vmid)+"/config", nil)
	if err != nil {
		return "", err
	}
	var cfg map[string]any
	if err := json.Unmarshal(data, &cfg); err != nil {
		return "", err
	}
	if v, ok := cfg["unused0"].(string); ok && v != "" {
		return v, nil
	}
	return "", errors.New("imported disk not found in the vm config")
}

func (e *Executor) vmDeploy(ctx context.Context, d *agentv1.VMDeploySpec, r Reporter) *agentv1.JobResult {
	if err := validateDeploy(d); err != nil {
		return fail("validating", err)
	}
	vmid := d.GetVmid()
	r.Update("creating", "Validating target storage and source volume", 8, "")
	if err := e.checkStorage(ctx, d.GetTargetStorage()); err != nil {
		return fail("validating", err)
	}
	size, err := e.volumeSize(ctx, d.GetSourceVolumeId())
	if err != nil {
		return fail("validating", err)
	}
	sizeGB := int32(math.Ceil(float64(size) / float64(1<<30)))
	if d.GetDiskGb() < sizeGB {
		return fail("validating", fmt.Errorf("disk_gb must be greater than or equal to the source image size (%d GB)", sizeGB))
	}
	if inUse, err := e.vmidInUse(ctx, vmid); err != nil {
		return fail("validating", err)
	} else if inUse {
		return fail("validating", fmt.Errorf("vmid %d is already used by another guest in this cluster", vmid))
	}

	r.Update("creating", "Creating empty VM", 10, "")
	upid, err := e.call(ctx, r, http.MethodPost, e.nodePath()+"/qemu", createVMForm(vmid, d.GetName(), d.GetCpuCores(), d.GetMemoryMb(), d.GetBridge(), d.GetResourcePool()), 15*time.Minute)
	if err != nil {
		// The create task may have failed half way; report it as not ours.
		return &agentv1.JobResult{Success: false, Stage: "creating", Error: err.Error(), Upid: upid}
	}
	failed := func(stage string, err error, upid string) *agentv1.JobResult {
		return &agentv1.JobResult{Success: false, Stage: stage, Error: err.Error(), Upid: upid, VmCreated: true}
	}

	r.Update("importing_disk", "Importing disk image", 35, upid)
	upid, err = e.call(ctx, r, http.MethodPost, e.vmPath(vmid)+"/config",
		url.Values{"scsi0": {d.GetTargetStorage() + ":0,import-from=" + d.GetSourceVolumeId()}}, 30*time.Minute)
	if err != nil {
		return failed("importing_disk", err, upid)
	}

	r.Update("configuring", "Applying cloud-init configuration", 60, upid)
	form := url.Values{
		"boot":      {"order=scsi0"},
		"ide2":      {d.GetTargetStorage() + ":cloudinit"},
		"ciuser":    {d.GetCiUser()},
		"ipconfig0": {d.GetIpConfig()},
	}
	if pw := d.GetCiPassword(); pw != "" {
		form.Set("cipassword", pw)
	}
	if keys := d.GetSshKeys(); len(keys) > 0 {
		trimmed := make([]string, 0, len(keys))
		for _, k := range keys {
			trimmed = append(trimmed, strings.TrimSpace(k))
		}
		form.Set("sshkeys", strings.ReplaceAll(url.QueryEscape(strings.Join(trimmed, "\n")), "+", "%20"))
	}
	upid, err = e.call(ctx, r, http.MethodPost, e.vmPath(vmid)+"/config", form, 15*time.Minute)
	if err != nil {
		return failed("configuring", err, upid)
	}

	if d.GetDiskGb() > sizeGB {
		r.Update("resizing", "Resizing disk", 80, upid)
		upid, err = e.call(ctx, r, http.MethodPut, e.vmPath(vmid)+"/resize", url.Values{"disk": {"scsi0"}, "size": {itoa(d.GetDiskGb()) + "G"}}, 30*time.Minute)
		if err != nil {
			return failed("resizing", err, upid)
		}
	}

	if d.GetStart() {
		r.Update("starting", "Starting virtual machine", 90, upid)
		upid, err = e.call(ctx, r, http.MethodPost, e.vmPath(vmid)+"/status/start", nil, 15*time.Minute)
		if err != nil {
			return failed("starting", err, upid)
		}
	}
	return &agentv1.JobResult{Success: true, Stage: "done", Upid: upid, VmCreated: true}
}

func (e *Executor) vmPower(ctx context.Context, p *agentv1.VMPowerSpec, r Reporter) *agentv1.JobResult {
	if err := validVMID(p.GetVmid()); err != nil {
		return fail("validating", err)
	}
	var action, stage string
	switch p.GetAction() {
	case agentv1.VMPowerSpec_ACTION_START:
		action, stage = "start", "starting"
	case agentv1.VMPowerSpec_ACTION_STOP:
		action, stage = "stop", "stopping"
	default:
		return fail("validating", errors.New("unknown power action"))
	}
	r.Update(stage, "VM "+action, 20, "")
	upid, err := e.call(ctx, r, http.MethodPost, e.vmPath(p.GetVmid())+"/status/"+action, nil, 15*time.Minute)
	if err != nil {
		return &agentv1.JobResult{Success: false, Stage: stage, Error: err.Error(), Upid: upid, VmNotFound: isNotFound(err)}
	}
	return &agentv1.JobResult{Success: true, Stage: "done", Upid: upid}
}

func (e *Executor) vmDelete(ctx context.Context, vmid int32, purge bool, r Reporter) *agentv1.JobResult {
	r.Update("deleting", "Removing VM", 20, "")
	// Make sure the VM is ours to delete on this node.
	if _, err := e.PVE.Get(ctx, e.vmPath(vmid)+"/status/current", nil); err != nil {
		return &agentv1.JobResult{Success: false, Stage: "deleting", Error: err.Error(), VmNotFound: isNotFound(err)}
	}
	form := url.Values{}
	if purge {
		form.Set("purge", "1")
	}
	upid, err := e.call(ctx, r, http.MethodDelete, e.vmPath(vmid), form, 15*time.Minute)
	if err != nil {
		return &agentv1.JobResult{Success: false, Stage: "deleting", Error: err.Error(), Upid: upid, VmNotFound: isNotFound(err)}
	}
	return &agentv1.JobResult{Success: true, Stage: "done", Upid: upid}
}
