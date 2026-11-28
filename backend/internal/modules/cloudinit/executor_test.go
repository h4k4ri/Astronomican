package cloudinit

import (
	"context"
	"errors"
	"fmt"
	"testing"

	agentv1 "github.com/h4k4ri/astronomican/backend/proto/agent/v1"
)

type fakeRunner struct {
	agentID string
	lookErr error
	result  *agentv1.JobResult
	runErr  error
	updates []*agentv1.JobUpdate
	got     *agentv1.JobRequest
	jobID   string
}

func (f *fakeRunner) AgentForNode(_ context.Context, connID, node string) (string, error) {
	if connID != "conn-1" || node != "pve1" {
		return "", nil
	}
	return f.agentID, f.lookErr
}

func (f *fakeRunner) RunAgentJob(_ context.Context, agentID string, req *agentv1.JobRequest, jobID string, on func(*agentv1.JobUpdate)) (*agentv1.JobResult, error) {
	f.got, f.jobID = req, jobID
	for _, u := range f.updates {
		on(u)
	}
	return f.result, f.runErr
}

func TestExecutorSelection(t *testing.T) {
	ctx := context.Background()
	s := &Service{}
	if got := s.executorFor(ctx, "conn-1", "pve1").Kind(); got != "ssh" {
		t.Fatalf("no agents module: %s", got)
	}
	r := &fakeRunner{}
	s.SetAgentRunner(r)
	if got := s.executorFor(ctx, "conn-1", "pve1").Kind(); got != "ssh" {
		t.Fatalf("no online agent: %s", got)
	}
	r.agentID = "a-1"
	ex := s.executorFor(ctx, "conn-1", "pve1")
	if ex.Kind() != "agent" || ex.(*agentExecutor).agentID != "a-1" {
		t.Fatalf("online agent not picked: %#v", ex)
	}
	if info := s.ExecutorFor(ctx, "conn-1", "pve1"); info.Kind != "agent" || info.AgentID != "a-1" {
		t.Fatalf("info %+v", info)
	}
	if got := s.executorFor(ctx, "conn-1", "pve2").Kind(); got != "ssh" {
		t.Fatalf("other node must fall back: %s", got)
	}
	r.lookErr = errors.New("db down")
	if got := s.executorFor(ctx, "conn-1", "pve1").Kind(); got != "ssh" {
		t.Fatalf("lookup error must fall back to ssh: %s", got)
	}
}

type hookLog struct {
	stages []string
	owned  []bool
	upids  []string
}

func (h *hookLog) hooks() StepHooks {
	return StepHooks{
		Progress: func(stage, msg string, p int, upid string) { h.stages = append(h.stages, stage) },
		Task:     func(upid string) { h.upids = append(h.upids, upid) },
		OwnVM:    func(o bool) error { h.owned = append(h.owned, o); return nil },
	}
}

func testDeployment() *Deployment {
	return &Deployment{Name: "web-01", VMID: 120, ConnectionID: "conn-1", NodeName: "pve1", TargetStorageID: "local-lvm",
		Bridge: "vmbr0", CPUCores: 2, MemoryMB: 2048, DiskGB: 20, Username: "ubuntu", IPConfig: "ip=dhcp", SSHKeys: []string{"ssh-ed25519 AAAA"}}
}

func TestAgentExecutorDeploy(t *testing.T) {
	ctx := context.Background()
	r := &fakeRunner{agentID: "a-1",
		updates: []*agentv1.JobUpdate{{Stage: "creating", Progress: 10}, {Stage: "importing_disk", Progress: 35, Upid: "UPID:x"}},
		result:  &agentv1.JobResult{Success: true, Upid: "UPID:start", VmCreated: true}}
	ex := &agentExecutor{runner: r, agentID: "a-1", jobID: "job-1"}
	h := &hookLog{}
	if err := ex.DeployVM(ctx, testDeployment(), SourceVolume{StorageID: "local", VolumeID: "local:iso/jammy.img"}, "pw", h.hooks()); err != nil {
		t.Fatal(err)
	}
	d := r.got.GetVmDeploy()
	if d.GetVmid() != 120 || d.GetSourceVolumeId() != "local:iso/jammy.img" || d.GetCiPassword() != "pw" || !d.GetStart() || r.jobID != "job-1" {
		t.Fatalf("spec %v", d)
	}
	if fmt.Sprint(h.owned) != "[true]" || len(h.upids) != 1 || h.upids[0] != "UPID:x" {
		t.Fatalf("hooks owned=%v upids=%v", h.owned, h.upids)
	}

	// Failure before the VM exists releases ownership.
	r.result = &agentv1.JobResult{Success: false, Stage: "validating", Error: "vmid in use"}
	h = &hookLog{}
	err := ex.DeployVM(ctx, testDeployment(), SourceVolume{}, "", h.hooks())
	var se *StepError
	if !errors.As(err, &se) || fmt.Sprint(h.owned) != "[true false]" {
		t.Fatalf("err=%v owned=%v", err, h.owned)
	}
	// Failure after the VM was created keeps it owned (so delete cleans it up).
	r.result = &agentv1.JobResult{Success: false, Stage: "starting", Error: "boom", VmCreated: true}
	h = &hookLog{}
	_ = ex.DeployVM(ctx, testDeployment(), SourceVolume{}, "", h.hooks())
	if fmt.Sprint(h.owned) != "[true]" {
		t.Fatalf("owned=%v", h.owned)
	}
	// Not sent at all: released.
	r.result, r.runErr = nil, fmt.Errorf("%w: offline", ErrAgentJobNotSent)
	h = &hookLog{}
	_ = ex.DeployVM(ctx, testDeployment(), SourceVolume{}, "", h.hooks())
	if fmt.Sprint(h.owned) != "[true false]" {
		t.Fatalf("owned=%v", h.owned)
	}
}

func TestAgentExecutorDeleteGone(t *testing.T) {
	r := &fakeRunner{result: &agentv1.JobResult{Success: false, VmNotFound: true, Error: "does not exist"}}
	ex := &agentExecutor{runner: r, agentID: "a-1"}
	if err := ex.DeleteVM(context.Background(), testDeployment(), StepHooks{}); !errors.Is(err, ErrVMGone) {
		t.Fatalf("want ErrVMGone, got %v", err)
	}
}

func TestAgentExecutorTemplateSpec(t *testing.T) {
	r := &fakeRunner{result: &agentv1.JobResult{Success: true}}
	ex := &agentExecutor{runner: r, agentID: "a-1"}
	tpl := &Template{Name: "ubuntu", VMID: 9000, SourceURL: "https://example.com/img/jammy.img", DownloadPath: "/var/lib/vz/template/iso/",
		Checksum: "sha256:" + fmt.Sprintf("%064d", 0), TargetStorageID: "local-lvm", CPUCores: 2, MemoryMB: 2048}
	if err := ex.CreateTemplate(context.Background(), tpl, StepHooks{}); err != nil {
		t.Fatal(err)
	}
	tc := r.got.GetTemplateCreate()
	if tc.GetFileName() != "jammy.img" || tc.GetChecksum() != tpl.Checksum || tc.GetBridge() != "vmbr0" {
		t.Fatalf("spec %v", tc)
	}
}
