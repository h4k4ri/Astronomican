package agent

import (
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	agentv1 "github.com/h4k4ri/astronomican/backend/proto/agent/v1"
)

func validDeploy() *agentv1.VMDeploySpec {
	return &agentv1.VMDeploySpec{
		Vmid: 120, Name: "web-01", CpuCores: 2, MemoryMb: 2048, Bridge: "vmbr0",
		TargetStorage: "local-lvm", SourceVolumeId: "local:iso/jammy.img", DiskGb: 20,
		CiUser: "ubuntu", CiPassword: "s3cret!", SshKeys: []string{"ssh-ed25519 AAAAC3Nza user@host"},
		IpConfig: "ip=10.0.0.5/24,gw=10.0.0.1", Start: true,
	}
}

func TestValidateDeploy(t *testing.T) {
	if err := validateDeploy(validDeploy()); err != nil {
		t.Fatalf("valid spec refused: %v", err)
	}
	bad := map[string]func(d *agentv1.VMDeploySpec){
		"vmid low":        func(d *agentv1.VMDeploySpec) { d.Vmid = 99 },
		"vmid negative":   func(d *agentv1.VMDeploySpec) { d.Vmid = -1 },
		"name injection":  func(d *agentv1.VMDeploySpec) { d.Name = "x;rm -rf /" },
		"storage option":  func(d *agentv1.VMDeploySpec) { d.TargetStorage = "local,import-from=/etc/shadow" },
		"storage path":    func(d *agentv1.VMDeploySpec) { d.TargetStorage = "../x" },
		"bridge comma":    func(d *agentv1.VMDeploySpec) { d.Bridge = "vmbr0,firewall=0" },
		"volume abs path": func(d *agentv1.VMDeploySpec) { d.SourceVolumeId = "/etc/shadow" },
		"volume dotdot":   func(d *agentv1.VMDeploySpec) { d.SourceVolumeId = "local:../../etc/shadow" },
		"pool comma":      func(d *agentv1.VMDeploySpec) { d.ResourcePool = "a,b" },
		"ci user":         func(d *agentv1.VMDeploySpec) { d.CiUser = "root\nx" },
		"password nl":     func(d *agentv1.VMDeploySpec) { d.CiPassword = "a\nb" },
		"ssh key nl":      func(d *agentv1.VMDeploySpec) { d.SshKeys = []string{"ssh-ed25519 AAAA\nssh-rsa BBBB"} },
		"ssh key junk":    func(d *agentv1.VMDeploySpec) { d.SshKeys = []string{"not a key"} },
		"ipconfig key":    func(d *agentv1.VMDeploySpec) { d.IpConfig = "ip=dhcp,cicustom=user=local:snippets/x" },
		"ipconfig chars":  func(d *agentv1.VMDeploySpec) { d.IpConfig = "ip=dhcp;reboot" },
		"cpu":             func(d *agentv1.VMDeploySpec) { d.CpuCores = 0 },
		"disk":            func(d *agentv1.VMDeploySpec) { d.DiskGb = 0 },
	}
	for name, mut := range bad {
		d := validDeploy()
		mut(d)
		if err := validateDeploy(d); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestValidURLAndChecksum(t *testing.T) {
	for _, u := range []string{"https://cloud-images.ubuntu.com/jammy.img", "http://10.0.0.1:8080/a.qcow2"} {
		if _, err := validURL(u); err != nil {
			t.Errorf("%s refused: %v", u, err)
		}
	}
	for _, u := range []string{"file:///etc/shadow", "ftp://x/y", "gopher://x", "https://", "/local/path", "https://a b/c", ""} {
		if _, err := validURL(u); err == nil {
			t.Errorf("%q accepted", u)
		}
	}
	good := "sha256:" + strings.Repeat("a", 64)
	if _, _, err := parseChecksum(good); err != nil {
		t.Error(err)
	}
	if _, _, err := parseChecksum("SHA512:" + strings.Repeat("F", 128)); err != nil {
		t.Error(err)
	}
	for _, c := range []string{"md5:abc", "sha256:xyz", "sha256:" + strings.Repeat("a", 63), strings.Repeat("a", 64)} {
		if _, _, err := parseChecksum(c); err == nil {
			t.Errorf("%q accepted", c)
		}
	}
}

func TestConfinedPath(t *testing.T) {
	dir := t.TempDir()
	if p, err := confinedPath(dir, "jammy.img"); err != nil || filepath.Dir(p) != dir {
		t.Fatalf("plain name: %s %v", p, err)
	}
	for _, n := range []string{"../x", "a/b", "/etc/passwd", ".hidden", "..", "", "a\x00b"} {
		if _, err := confinedPath(dir, n); err == nil {
			t.Errorf("%q accepted", n)
		}
	}
	// A symlink planted in the cache dir must not lead outside it.
	outside := filepath.Join(t.TempDir(), "secret")
	_ = os.WriteFile(outside, []byte("x"), 0o600)
	if err := os.Symlink(outside, filepath.Join(dir, "link.img")); err != nil {
		t.Fatal(err)
	}
	if _, err := confinedPath(dir, "link.img"); err == nil {
		t.Error("symlink escaping the cache dir accepted")
	}
}

type nopReporter struct {
	mu      sync.Mutex
	updates []string
}

func (r *nopReporter) Update(stage, msg string, p int, upid string) {
	r.mu.Lock()
	r.updates = append(r.updates, stage)
	r.mu.Unlock()
}
func (r *nopReporter) Log(string) {}

func TestUnknownJobRefused(t *testing.T) {
	e := &Executor{Node: "pve1"}
	res := e.Handle(context.Background(), &agentv1.JobRequest{JobId: "j1"}, &nopReporter{})
	if res.GetSuccess() || !strings.Contains(res.GetError(), "unknown job type") || res.GetJobId() != "j1" {
		t.Fatalf("unknown job: %v", res)
	}
}

func TestImageCacheDownloadVerifyListDelete(t *testing.T) {
	body := []byte("fake qcow2 image contents")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(body) }))
	defer srv.Close()
	cache, err := NewImageCache(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	s256 := sha256.Sum256(body)
	s512 := sha512.Sum512(body)

	if _, err := cache.Ensure(ctx, srv.URL+"/jammy.img", "sha256:"+strings.Repeat("0", 64), "", nil); err == nil || !strings.Contains(err.Error(), "checksum mismatch") {
		t.Fatalf("mismatch not detected: %v", err)
	}
	if list, _ := cache.List(); len(list) != 0 {
		t.Fatalf("failed download left files: %v", list)
	}
	img, err := cache.Ensure(ctx, srv.URL+"/jammy.img", "sha512:"+hex.EncodeToString(s512[:]), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if img.GetFileName() != "jammy.img" || img.GetSha256() != hex.EncodeToString(s256[:]) || img.GetSizeBytes() != int64(len(body)) {
		t.Fatalf("cached image %v", img)
	}
	list, _ := cache.List()
	if len(list) != 1 {
		t.Fatalf("list: %v", list)
	}
	if err := cache.Delete("../jammy.img"); err == nil {
		t.Fatal("traversal delete accepted")
	}
	if err := cache.Delete("jammy.img"); err != nil {
		t.Fatal(err)
	}
	if list, _ := cache.List(); len(list) != 0 {
		t.Fatalf("not deleted: %v", list)
	}
}

// fakePVE records calls and answers like a minimal Proxmox API.
type fakePVE struct {
	mu    sync.Mutex
	calls []string
	forms map[string]url.Values
	vmids []int
}

func (f *fakePVE) Get(_ context.Context, path string, q url.Values) (json.RawMessage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, "GET "+path)
	switch {
	case path == "/cluster/resources":
		out := []map[string]any{}
		for _, v := range f.vmids {
			out = append(out, map[string]any{"vmid": v})
		}
		b, _ := json.Marshal(out)
		return b, nil
	case path == "/nodes/pve1/storage":
		return json.RawMessage(`[{"storage":"local-lvm","enabled":1,"active":1,"content":"images,rootdir"},{"storage":"local","active":1,"content":"iso,import"}]`), nil
	case path == "/nodes/pve1/storage/local/content":
		return json.RawMessage(`[{"volid":"local:iso/jammy.img","size":2361393152}]`), nil
	case strings.HasSuffix(path, "/status"):
		return json.RawMessage(`{"status":"stopped","exitstatus":"OK"}`), nil
	}
	return nil, &PVEError{Status: 404, Msg: "not found"}
}

func (f *fakePVE) Do(_ context.Context, method, path string, form url.Values) (json.RawMessage, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	key := method + " " + path
	f.calls = append(f.calls, key)
	if f.forms == nil {
		f.forms = map[string]url.Values{}
	}
	f.forms[key+fmt.Sprint(len(f.calls))] = form
	return json.RawMessage(fmt.Sprintf(`"UPID:pve1:0001:0002:0003:task%d:120:root@pam:"`, len(f.calls))), nil
}

func TestDeployFlow(t *testing.T) {
	pve := &fakePVE{}
	e := &Executor{Node: "pve1", PVE: pve}
	rep := &nopReporter{}
	res := e.Handle(context.Background(), &agentv1.JobRequest{JobId: "j", Spec: &agentv1.JobRequest_VmDeploy{VmDeploy: validDeploy()}}, rep)
	if !res.GetSuccess() || !res.GetVmCreated() {
		t.Fatalf("deploy failed: %v", res)
	}
	want := []string{"POST /nodes/pve1/qemu", "POST /nodes/pve1/qemu/120/config", "POST /nodes/pve1/qemu/120/config", "PUT /nodes/pve1/qemu/120/resize", "POST /nodes/pve1/qemu/120/status/start"}
	var mutating []string
	for _, c := range pve.calls {
		if !strings.HasPrefix(c, "GET") {
			mutating = append(mutating, c)
		}
	}
	if strings.Join(mutating, "|") != strings.Join(want, "|") {
		t.Fatalf("calls:\n%v\nwant\n%v", mutating, want)
	}
	// VMID already in use: refused before anything is created.
	pve2 := &fakePVE{vmids: []int{120}}
	res = (&Executor{Node: "pve1", PVE: pve2}).Handle(context.Background(), &agentv1.JobRequest{Spec: &agentv1.JobRequest_VmDeploy{VmDeploy: validDeploy()}}, rep)
	if res.GetSuccess() || res.GetVmCreated() || !strings.Contains(res.GetError(), "already used") {
		t.Fatalf("vmid in use: %v", res)
	}
}

type fakeCmd struct{ argv [][]string }

func (f *fakeCmd) Run(_ context.Context, name string, args ...string) (string, error) {
	f.argv = append(f.argv, append([]string{name}, args...))
	return "Successfully imported disk as 'unused0:local-lvm:vm-9000-disk-0'\n", nil
}

func TestTemplateFlowUsesArgvAndCache(t *testing.T) {
	body := []byte("image")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(body) }))
	defer srv.Close()
	cache, _ := NewImageCache(t.TempDir())
	cmd := &fakeCmd{}
	pve := &fakePVE{}
	e := &Executor{Node: "pve1", PVE: pve, Cache: cache, Cmd: cmd, QM: "/usr/sbin/qm"}
	sum := sha256.Sum256(body)
	res := e.Handle(context.Background(), &agentv1.JobRequest{Spec: &agentv1.JobRequest_TemplateCreate{TemplateCreate: &agentv1.TemplateCreateSpec{
		Vmid: 9000, Name: "ubuntu-2204", SourceUrl: srv.URL + "/jammy.img", Checksum: "sha256:" + hex.EncodeToString(sum[:]),
		TargetStorage: "local-lvm", Bridge: "vmbr0", CpuCores: 2, MemoryMb: 2048,
	}}}, &nopReporter{})
	if !res.GetSuccess() {
		t.Fatalf("template: %v", res)
	}
	if len(cmd.argv) != 1 {
		t.Fatalf("argv: %v", cmd.argv)
	}
	a := cmd.argv[0]
	p, _ := cache.Path("jammy.img")
	if a[0] != "/usr/sbin/qm" || a[1] != "importdisk" || a[2] != "9000" || a[3] != p || a[4] != "local-lvm" {
		t.Fatalf("unexpected argv %q", a)
	}
	var attached bool
	for k, f := range pve.forms {
		if strings.HasPrefix(k, "POST /nodes/pve1/qemu/9000/config") && f.Get("scsi0") == "local-lvm:vm-9000-disk-0" {
			attached = true
		}
	}
	if !attached {
		t.Fatalf("imported disk not attached: %v", pve.forms)
	}
	if list, _ := cache.List(); len(list) != 1 {
		t.Fatal("image should stay cached")
	}
}

func TestTokenFilePermissions(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "agent-token.secret")
	tok := "psa_" + strings.Repeat("A", 43)

	if _, err := ReadTokenFile(p); err == nil {
		t.Fatal("missing file accepted")
	}
	if err := WriteTokenFile(p, tok); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(p); st.Mode().Perm() != 0o600 {
		t.Fatalf("written with mode %#o", st.Mode().Perm())
	}
	if got, err := ReadTokenFile(p); err != nil || got != tok {
		t.Fatalf("read: %q %v", got, err)
	}
	for _, mode := range []os.FileMode{0o640, 0o604, 0o644, 0o660} {
		_ = os.Chmod(p, mode)
		if _, err := ReadTokenFile(p); err == nil {
			t.Errorf("mode %#o accepted", mode)
		}
	}
	_ = os.Chmod(p, 0o600)
	_ = os.WriteFile(p, []byte("\n"), 0o600)
	if _, err := ReadTokenFile(p); err == nil {
		t.Error("empty token accepted")
	}
	_ = os.WriteFile(p, []byte("pxa_notanagenttoken\n"), 0o600)
	if _, err := ReadTokenFile(p); err == nil {
		t.Error("enrollment-style token accepted")
	}
	if _, err := ReadTokenFile(dir); err == nil {
		t.Error("directory accepted")
	}
	link := filepath.Join(dir, "link")
	_ = WriteTokenFile(p, tok)
	_ = os.Symlink(p, link)
	if _, err := ReadTokenFile(link); err == nil {
		t.Error("symlink accepted")
	}
	if err := WriteTokenFile(p, "not-a-token"); err == nil {
		t.Error("invalid token written")
	}
	// Env override.
	t.Setenv(TokenFileEnv, "/custom/token")
	if (&Config{AgentTokenFile: p}).TokenFile() != "/custom/token" {
		t.Error("env override ignored")
	}
	if !(tokenCreds{}).RequireTransportSecurity() {
		t.Error("token creds must require TLS")
	}
}

// The agent refuses to (re)connect with a token file readable by others.
func TestSessionRefusesBadTokenFile(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "agent-token.secret")
	_ = os.WriteFile(p, []byte("psa_"+strings.Repeat("A", 43)+"\n"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "agent_id"), []byte("x"), 0o600)
	a := &Agent{Cfg: &Config{StateDir: dir, AgentTokenFile: p, CAFingerprint: "sha256:" + strings.Repeat("0", 64)}}
	if err := a.session(context.Background()); err == nil || !strings.Contains(err.Error(), "group or others") {
		t.Fatalf("want permission error, got %v", err)
	}
}
