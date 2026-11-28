package pveactions

import (
	"context"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"testing"

	"github.com/h4k4ri/astronomican/backend/internal/shared/audit"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func mustGet(t *testing.T, key string) *Action {
	t.Helper()
	a, ok := Get(key)
	require.True(t, ok, key)
	return a
}

func TestRegistryPermissionsExistInMigrations(t *testing.T) {
	files, err := filepath.Glob("../../../migrations/*.up.sql")
	require.NoError(t, err)
	require.NotEmpty(t, files)
	defined := map[string]bool{}
	re := regexp.MustCompile(`'([a-z]+\.[a-z.]+)'\s*,\s*'[a-z]+'\s*,\s*'[a-z.]+'`)
	for _, f := range files {
		b, err := os.ReadFile(f)
		require.NoError(t, err)
		for _, m := range re.FindAllStringSubmatch(string(b), -1) {
			defined[m[1]] = true
		}
	}
	for _, a := range All() {
		assert.True(t, defined[a.Permission], "action %s uses undefined permission %s", a.Key, a.Permission)
		assert.Contains(t, []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete}, a.Method, a.Key)
	}
}

func TestRegistryDeletesAreDestructiveOrSafe(t *testing.T) {
	// Every DELETE that removes a resource must require confirmation. The only
	// exception is discarding pending network changes, which deletes nothing.
	for _, a := range All() {
		if a.Method == http.MethodDelete && a.Key != "node.network.revert" {
			assert.True(t, a.Destructive, "%s should require confirm", a.Key)
		}
	}
}

func TestPrepareBuildsEscapedPath(t *testing.T) {
	a := mustGet(t, "storage.content.delete")
	path, _, err := Prepare(a, Request{
		Path:    map[string]any{"node": "pve1", "storage": "local", "volume": "local:iso/debian.iso"},
		Confirm: true,
	})
	require.NoError(t, err)
	assert.Equal(t, "/nodes/pve1/storage/local/content/local:iso%2Fdebian.iso", path)
}

func TestPrepareRejectsPathInjection(t *testing.T) {
	a := mustGet(t, "qemu.start")
	for _, node := range []any{"pve1/../../access", "pve1?x=1", "", "../x", 12.5} {
		_, _, err := Prepare(a, Request{Path: map[string]any{"node": node, "vmid": 100}})
		var ve *ValidationError
		assert.ErrorAs(t, err, &ve, "%v", node)
	}
	_, _, err := Prepare(a, Request{Path: map[string]any{"node": "pve1", "vmid": "100; rm"}})
	assert.Error(t, err)
	_, _, err = Prepare(a, Request{Path: map[string]any{"node": "pve1"}})
	assert.Error(t, err, "missing vmid")
	_, _, err = Prepare(a, Request{Path: map[string]any{"node": "pve1", "vmid": 100, "extra": "x"}})
	assert.Error(t, err, "unknown path param")
}

func TestPrepareTypedParams(t *testing.T) {
	a := mustGet(t, "qemu.clone")
	path, params, err := Prepare(a, Request{
		Path:   map[string]any{"node": "pve1", "vmid": float64(100)},
		Params: map[string]any{"newid": float64(201), "name": "web02", "full": true, "format": "qcow2"},
	})
	require.NoError(t, err)
	assert.Equal(t, "/nodes/pve1/qemu/100/clone", path)
	assert.Equal(t, int64(201), params["newid"])
	assert.Equal(t, 1, params["full"], "booleans are sent as 0/1")

	_, _, err = Prepare(a, Request{Path: map[string]any{"node": "pve1", "vmid": 100}, Params: map[string]any{"name": "x"}})
	assert.ErrorContains(t, err, "newid")
	_, _, err = Prepare(a, Request{Path: map[string]any{"node": "pve1", "vmid": 100}, Params: map[string]any{"newid": 1, "format": "exe"}})
	assert.ErrorContains(t, err, "format")
	_, _, err = Prepare(a, Request{Path: map[string]any{"node": "pve1", "vmid": 100}, Params: map[string]any{"newid": 1, "bogus": "x"}})
	assert.ErrorContains(t, err, "desconhecido", "closed actions reject unknown params")
}

func TestPreparePatterns(t *testing.T) {
	a := mustGet(t, "qemu.resize")
	base := map[string]any{"node": "pve1", "vmid": 100}
	_, _, err := Prepare(a, Request{Path: base, Params: map[string]any{"disk": "scsi0", "size": "+10G"}})
	assert.NoError(t, err)
	_, _, err = Prepare(a, Request{Path: base, Params: map[string]any{"disk": "scsi0", "size": "10G; reboot"}})
	assert.Error(t, err)
	_, _, err = Prepare(a, Request{Path: base, Params: map[string]any{"disk": "../etc", "size": "1G"}})
	assert.Error(t, err)
}

func TestPrepareOpenParamsWithDenylist(t *testing.T) {
	a := mustGet(t, "qemu.config.update")
	base := map[string]any{"node": "pve1", "vmid": 100}
	_, params, err := Prepare(a, Request{Path: base, Params: map[string]any{"cores": float64(4), "net0": "virtio,bridge=vmbr0", "onboot": true}})
	require.NoError(t, err)
	assert.Equal(t, int64(4), params["cores"])
	assert.Equal(t, 1, params["onboot"])

	_, _, err = Prepare(a, Request{Path: base, Params: map[string]any{"args": "-no-reboot"}})
	assert.ErrorContains(t, err, "args")
	_, _, err = Prepare(a, Request{Path: base, Params: map[string]any{"Bad Key": "x"}})
	assert.Error(t, err)
	_, _, err = Prepare(a, Request{Path: base, Params: map[string]any{"nested": map[string]any{"a": 1}}})
	assert.Error(t, err)
}

func TestPrepareFixedParamsCannotBeOverridden(t *testing.T) {
	a := mustGet(t, "node.reboot")
	_, params, err := Prepare(a, Request{Path: map[string]any{"node": "pve1"}, Confirm: true})
	require.NoError(t, err)
	assert.Equal(t, "reboot", params["command"])

	_, _, err = Prepare(a, Request{Path: map[string]any{"node": "pve1"}, Params: map[string]any{"command": "shutdown"}, Confirm: true})
	assert.ErrorContains(t, err, "fixo")
}

func TestPrepareDestructiveRequiresConfirm(t *testing.T) {
	a := mustGet(t, "qemu.delete")
	req := Request{Path: map[string]any{"node": "pve1", "vmid": 100}}
	_, _, err := Prepare(a, req)
	assert.ErrorIs(t, err, ErrConfirmationRequired)
	req.Confirm = true
	_, _, err = Prepare(a, req)
	assert.NoError(t, err)
}

func TestRedactHidesSecrets(t *testing.T) {
	a := mustGet(t, "qemu.agent.set-user-password")
	out := Redact(a, map[string]any{"username": "root", "password": "hunter2"})
	assert.Equal(t, "***", out["password"])
	assert.Equal(t, "root", out["username"])

	cfg := mustGet(t, "qemu.config.update")
	out = Redact(cfg, map[string]any{"cipassword": "s3cret", "cores": 2})
	assert.Equal(t, "***", out["cipassword"])
	assert.Equal(t, 2, out["cores"])
}

// --- Execute ---

type fakeExec struct {
	calls  []string
	params map[string]any
	reply  any
	err    error
}

func (f *fakeExec) Do(ctx context.Context, method, path string, params map[string]any, v any) error {
	f.calls = append(f.calls, method+" "+path)
	f.params = params
	if f.err != nil {
		return f.err
	}
	if p, ok := v.(*any); ok {
		*p = f.reply
	}
	return nil
}

type memAudit struct{ entries []audit.Entry }

func (m *memAudit) Record(ctx context.Context, e audit.Entry) error {
	m.entries = append(m.entries, e)
	return nil
}

func allow(perms ...string) PermissionChecker {
	set := map[string]bool{}
	for _, p := range perms {
		set[p] = true
	}
	return func(ctx context.Context, userID, perm string) (bool, error) { return set[perm], nil }
}

func TestExecuteReturnsUPIDAndAudits(t *testing.T) {
	rec := &memAudit{}
	e := NewEngine(allow("vms.execute"), rec)
	ex := &fakeExec{reply: "UPID:pve1:0001:abc:qmstart:100:root@pam!tok:"}

	res, err := e.Execute(context.Background(), Identity{UserID: "u1", ClientIP: "10.0.0.1"}, "c1", ex,
		mustGet(t, "qemu.start"), Request{Path: map[string]any{"node": "pve1", "vmid": 100}})
	require.NoError(t, err)
	assert.Equal(t, []string{"POST /nodes/pve1/qemu/100/status/start"}, ex.calls)
	assert.Equal(t, "UPID:pve1:0001:abc:qmstart:100:root@pam!tok:", res.UPID)
	assert.Equal(t, "pve1", res.Node)

	require.Len(t, rec.entries, 1)
	got := rec.entries[0]
	assert.True(t, got.Success)
	assert.Equal(t, "qemu.start", got.Action)
	assert.Equal(t, "u1", got.UserID)
	assert.Equal(t, "c1", got.ConnectionID)
	assert.Equal(t, res.UPID, got.UPID)
}

func TestExecuteDeniedNeverReachesProxmox(t *testing.T) {
	rec := &memAudit{}
	e := NewEngine(allow("vms.read"), rec)
	ex := &fakeExec{}
	_, err := e.Execute(context.Background(), Identity{UserID: "u1"}, "c1", ex,
		mustGet(t, "qemu.delete"), Request{Path: map[string]any{"node": "pve1", "vmid": 100}, Confirm: true})
	assert.ErrorIs(t, err, ErrForbidden)
	assert.Empty(t, ex.calls)
	require.Len(t, rec.entries, 1)
	assert.False(t, rec.entries[0].Success)
}

func TestExecuteValidationErrorNeverReachesProxmox(t *testing.T) {
	e := NewEngine(allow("vms.delete"), &memAudit{})
	ex := &fakeExec{}
	_, err := e.Execute(context.Background(), Identity{UserID: "u1"}, "c1", ex,
		mustGet(t, "qemu.delete"), Request{Path: map[string]any{"node": "pve1", "vmid": 100}})
	assert.ErrorIs(t, err, ErrConfirmationRequired)
	assert.Empty(t, ex.calls)
}

func TestExecuteAuditsRedactedParamsAndProxmoxErrors(t *testing.T) {
	rec := &memAudit{}
	e := NewEngine(allow("vms.agent.exec"), rec)
	ex := &fakeExec{err: errors.New("500 agent not running")}
	_, err := e.Execute(context.Background(), Identity{UserID: "u1"}, "c1", ex,
		mustGet(t, "qemu.agent.set-user-password"),
		Request{Path: map[string]any{"node": "pve1", "vmid": 100}, Params: map[string]any{"username": "root", "password": "hunter2"}, Confirm: true})
	require.Error(t, err)
	assert.Equal(t, "hunter2", ex.params["password"], "the real value is sent to Proxmox")
	require.Len(t, rec.entries, 1)
	params := rec.entries[0].Params.(map[string]any)
	assert.Equal(t, "***", params["password"], "but never stored")
	assert.Contains(t, rec.entries[0].Error, "agent not running")
}

// --- Generic reads (Fase 5) ---

func TestReadPermissionMapping(t *testing.T) {
	cases := map[string]string{
		"/nodes/pve1/qemu/100/config":         "vms.read",
		"/nodes/pve1/qemu/100/firewall/rules": "firewall.read",
		"/nodes/pve1/lxc":                     "containers.read",
		"/nodes/pve1/storage/local/content":   "storage.read",
		"/storage":                            "storage.read",
		"/cluster/backup":                     "backup.read",
		"/cluster/backup-info/not-backed-up":  "backup.read",
		"/cluster/ha/status/current":          "ha.read",
		"/cluster/sdn/vnets":                  "sdn.read",
		"/nodes/pve1/ceph/osd":                "ceph.read",
		"/cluster/replication":                "replication.read",
		"/nodes/pve1/certificates/info":       "acme.read",
		"/access/users":                       "pve.access.read",
		"/version":                            "connections.read",
		"/nodes/pve1/status":                  "connections.read",
		// Paths used by the guest/node detail screens.
		"/nodes/pve1/qemu/100/agent/network-get-interfaces": "vms.read",
		"/nodes/pve1/qemu/100/agent/get-fsinfo":             "vms.read",
		"/nodes/pve1/qemu/100/rrddata":                      "vms.read",
		"/nodes/pve1/lxc/200/interfaces":                    "containers.read",
		"/nodes/pve1/lxc/200/rrddata":                       "containers.read",
		"/nodes/pve1/apt/update":                            "connections.read",
		"/nodes/pve1/disks/zfs":                             "connections.read",
		"/nodes/pve1/disks/smart":                           "connections.read",
		"/cluster/status":                                   "connections.read",
		"/cluster/tasks":                                    "connections.read",
		"/cluster/ceph/status":                              "ceph.read",
	}
	for path, want := range cases {
		assert.Equal(t, want, ReadPermission(path), path)
	}
}

func TestValidateReadPath(t *testing.T) {
	ok, err := ValidateReadPath("/api2/json/nodes/pve1/tasks/UPID:pve1:1:2:qmstart:100:root@pam!t:/status")
	require.NoError(t, err)
	assert.Equal(t, "/nodes/pve1/tasks/UPID:pve1:1:2:qmstart:100:root@pam!t:/status", ok)
	for _, bad := range []string{"", "version", "/nodes/../access", "/nodes/%2e%2e", "/version?x=1", "/nodes/pve1/qemu/100/vncwebsocket"} {
		_, err := ValidateReadPath(bad)
		assert.Error(t, err, bad)
	}
}
