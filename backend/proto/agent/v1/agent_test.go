package agentv1

import (
	"testing"

	"google.golang.org/protobuf/proto"
)

func TestJobRequestRoundTrip(t *testing.T) {
	in := &ServerMessage{Payload: &ServerMessage_JobRequest{JobRequest: &JobRequest{
		JobId:          "6f1c2c1e-0000-4000-8000-000000000001",
		TimeoutSeconds: 600,
		Spec: &JobRequest_VmDeploy{VmDeploy: &VMDeploySpec{
			Vmid: 120, Name: "web-01", CpuCores: 2, MemoryMb: 2048, Bridge: "vmbr0",
			TargetStorage: "local-lvm", SourceVolumeId: "local:iso/jammy.img", DiskGb: 20,
			CiUser: "ubuntu", SshKeys: []string{"ssh-ed25519 AAAA test"}, IpConfig: "ip=dhcp", Start: true,
		}},
	}}}
	raw, err := proto.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	out := &ServerMessage{}
	if err := proto.Unmarshal(raw, out); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(in, out) {
		t.Fatalf("round trip mismatch:\n in=%v\nout=%v", in, out)
	}
	d := out.GetJobRequest().GetVmDeploy()
	if d.GetVmid() != 120 || d.GetSshKeys()[0] != "ssh-ed25519 AAAA test" {
		t.Fatalf("unexpected deploy spec %v", d)
	}
}

func TestAgentMessageRoundTrip(t *testing.T) {
	in := &AgentMessage{Payload: &AgentMessage_JobResult{JobResult: &JobResult{
		JobId: "j", Success: true, Stage: "done", Upid: "UPID:pve1:1:2:3:qmstart:120:root@pam:",
		VmCreated: true, Images: []*CachedImage{{FileName: "jammy.img", SizeBytes: 42, Sha256: "ab"}},
	}}}
	raw, err := proto.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	out := &AgentMessage{}
	if err := proto.Unmarshal(raw, out); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(in, out) {
		t.Fatalf("round trip mismatch")
	}
}

// A JobRequest from a newer server with a spec this version does not know
// decodes with no spec: the agent must then refuse it.
func TestUnknownSpecDecodesAsNil(t *testing.T) {
	// field 99 (unknown), length-delimited empty message; plus job_id.
	raw := []byte{0x0a, 0x01, 'x', 0x9a, 0x06, 0x00}
	req := &JobRequest{}
	if err := proto.Unmarshal(raw, req); err != nil {
		t.Fatal(err)
	}
	if req.GetJobId() != "x" || req.GetSpec() != nil {
		t.Fatalf("expected job id and nil spec, got %v", req)
	}
}
