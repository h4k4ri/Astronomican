package pbsactions

import (
	"context"
	"errors"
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

func TestPrepareBuildsEscapedPath(t *testing.T) {
	a := mustGet(t, "access.users.token.delete")
	path, _, err := Prepare(a, Request{
		Path:    map[string]any{"userid": "backup@pbs", "token-name": "ci"},
		Confirm: true,
	})
	require.NoError(t, err)
	assert.Equal(t, "/access/users/backup@pbs/token/ci", path)

	a = mustGet(t, "nodes.tasks.delete")
	path, _, err = Prepare(a, Request{
		Path:    map[string]any{"node": "localhost", "upid": `UPID:localhost:1:2:3:4:verify:store1\x2dvm:root@pam:`},
		Confirm: true,
	})
	require.NoError(t, err)
	assert.Equal(t, `/nodes/localhost/tasks/UPID:localhost:1:2:3:4:verify:store1%5Cx2dvm:root@pam:`, path)
}

func TestPrepareRejectsPathInjection(t *testing.T) {
	a := mustGet(t, "admin.datastore.gc")
	for _, store := range []any{"store1/../../access", "s?x=1", "", "../x", 12.5, "a b"} {
		_, _, err := Prepare(a, Request{Path: map[string]any{"store": store}})
		var ve *ValidationError
		assert.ErrorAs(t, err, &ve, "%v", store)
	}
	_, _, err := Prepare(a, Request{Path: map[string]any{}})
	assert.Error(t, err, "missing store")
	_, _, err = Prepare(a, Request{Path: map[string]any{"store": "store1", "extra": "x"}})
	assert.Error(t, err, "unknown path param")
}

func TestPrepareTypedParams(t *testing.T) {
	a := mustGet(t, "config.remote.create")
	_, params, err := Prepare(a, Request{Params: map[string]any{
		"name": "offsite", "host": "pbs2.example.com", "auth-id": "sync@pbs!job", "password": "s3cret",
		"port": float64(8007), "use-node-proxy": "1",
	}})
	require.NoError(t, err)
	assert.Equal(t, int64(8007), params["port"])
	assert.Equal(t, true, params["use-node-proxy"], "PBS wants JSON booleans")

	_, _, err = Prepare(a, Request{Params: map[string]any{"name": "offsite", "host": "h"}})
	assert.ErrorContains(t, err, "obrigatório")
	_, _, err = Prepare(a, Request{Params: map[string]any{"name": "offsite", "host": "h", "auth-id": "a@pbs", "password": "x", "bogus": 1}})
	assert.ErrorContains(t, err, "desconhecido", "unknown params are rejected")
	_, _, err = Prepare(a, Request{Params: map[string]any{"name": "offsite", "host": "h", "auth-id": "a@pbs", "password": "x", "port": "abc"}})
	assert.ErrorContains(t, err, "port")
}

func TestPrepareEnumListAndLimits(t *testing.T) {
	a := mustGet(t, "config.datastore.update")
	base := map[string]any{"name": "store1"}
	_, params, err := Prepare(a, Request{Path: base, Params: map[string]any{"delete": []any{"comment", "gc-schedule"}}})
	require.NoError(t, err)
	assert.Equal(t, []string{"comment", "gc-schedule"}, params["delete"])
	_, _, err = Prepare(a, Request{Path: base, Params: map[string]any{"delete": []any{"path"}}})
	assert.ErrorContains(t, err, "delete")
	_, _, err = Prepare(a, Request{Path: base, Params: map[string]any{"comment": map[string]any{"x": 1}}})
	assert.Error(t, err)

	var maxed *Param
	for i := range a.Params {
		if a.Params[i].Name == "comment" {
			maxed = &a.Params[i]
		}
	}
	require.NotNil(t, maxed)
	require.Greater(t, maxed.MaxLen, 0)
	long := make([]byte, maxed.MaxLen+1)
	for i := range long {
		long[i] = 'x'
	}
	_, _, err = Prepare(a, Request{Path: base, Params: map[string]any{"comment": string(long)}})
	assert.ErrorContains(t, err, "longo")
}

func TestPrepareDestructiveRequiresConfirm(t *testing.T) {
	a := mustGet(t, "config.datastore.delete")
	req := Request{Path: map[string]any{"name": "store1"}}
	_, _, err := Prepare(a, req)
	assert.ErrorIs(t, err, ErrConfirmationRequired)
	req.Confirm = true
	_, _, err = Prepare(a, req)
	assert.NoError(t, err)
}

func TestRedactHidesSecrets(t *testing.T) {
	a := mustGet(t, "config.s3.create")
	out := Redact(a, map[string]any{"id": "s3one", "access-key": "AKIA", "secret-key": "hunter2", "endpoint": "s3.example.com"})
	assert.Equal(t, "***", out["secret-key"])
	assert.Equal(t, "***", out["access-key"])
	assert.Equal(t, "s3one", out["id"])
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
	e := NewEngine(allow("pbs.datastore.execute"), rec)
	upid := "UPID:pbs1:00000C3A:0000A1B2:00000000:6745A1B2:garbage_collection:store1:root@pam:"
	ex := &fakeExec{reply: upid}

	res, err := e.Execute(context.Background(), Identity{UserID: "u1", ClientIP: "10.0.0.1"}, "c1", ex,
		mustGet(t, "admin.datastore.gc"), Request{Path: map[string]any{"store": "store1"}})
	require.NoError(t, err)
	assert.Equal(t, []string{"POST /admin/datastore/store1/gc"}, ex.calls)
	assert.Equal(t, upid, res.UPID)
	assert.Equal(t, "pbs1", res.Node)

	require.Len(t, rec.entries, 1)
	got := rec.entries[0]
	assert.True(t, got.Success)
	assert.Equal(t, AuditKind, got.Kind)
	assert.Equal(t, "pbs.admin.datastore.gc", got.Action)
	assert.Equal(t, "u1", got.UserID)
	assert.Equal(t, "c1", got.ConnectionID)
	assert.Equal(t, upid, got.UPID)
	assert.Equal(t, "/admin/datastore/store1/gc", got.Target)
}

func TestExecuteDeniedNeverReachesPBS(t *testing.T) {
	rec := &memAudit{}
	e := NewEngine(allow("pbs.datastore.read"), rec)
	ex := &fakeExec{}
	_, err := e.Execute(context.Background(), Identity{UserID: "u1"}, "c1", ex,
		mustGet(t, "config.datastore.delete"), Request{Path: map[string]any{"name": "store1"}, Confirm: true})
	assert.ErrorIs(t, err, ErrForbidden)
	assert.Empty(t, ex.calls)
	require.Len(t, rec.entries, 1)
	assert.False(t, rec.entries[0].Success)
}

func TestExecuteValidationErrorNeverReachesPBS(t *testing.T) {
	e := NewEngine(allow("pbs.datastore.delete"), &memAudit{})
	ex := &fakeExec{}
	_, err := e.Execute(context.Background(), Identity{UserID: "u1"}, "c1", ex,
		mustGet(t, "config.datastore.delete"), Request{Path: map[string]any{"name": "store1"}})
	assert.ErrorIs(t, err, ErrConfirmationRequired)
	assert.Empty(t, ex.calls)
}

func TestExecuteAuditsRedactedParamsAndPBSErrors(t *testing.T) {
	rec := &memAudit{}
	e := NewEngine(allow("pbs.config.write"), rec)
	ex := &fakeExec{err: errors.New("PBS respondeu HTTP 400: remote already exists")}
	_, err := e.Execute(context.Background(), Identity{UserID: "u1"}, "c1", ex,
		mustGet(t, "config.remote.create"),
		Request{Params: map[string]any{"name": "offsite", "host": "h", "auth-id": "sync@pbs", "password": "hunter2"}})
	require.Error(t, err)
	assert.Equal(t, "hunter2", ex.params["password"], "the real value is sent to PBS")
	require.Len(t, rec.entries, 1)
	params := rec.entries[0].Params.(map[string]any)
	assert.Equal(t, "***", params["password"], "but never stored")
	assert.Equal(t, "offsite", params["name"])
	assert.Contains(t, rec.entries[0].Error, "already exists")
}

// --- Generic reads ---

func TestReadPermissionMapping(t *testing.T) {
	cases := map[string]string{
		"/admin/datastore/store1/snapshots": "pbs.datastore.read",
		"/admin/datastore":                  "pbs.datastore.read",
		"/config/datastore":                 "pbs.datastore.read",
		"/config/sync/job1":                 "pbs.datastore.read",
		"/status/datastore-usage":           "pbs.datastore.read",
		"/tape/drive":                       "pbs.tape.read",
		"/config/media-pool":                "pbs.tape.read",
		"/access/users":                     "pbs.access.read",
		"/config/access/ldap":               "pbs.access.read",
		"/config/remote":                    "pbs.config.read",
		"/config/notifications/endpoints":   "pbs.config.read",
		"/version":                          "pbs.config.read",
		"/nodes/localhost/tasks":            "pbs.node.read",
		"/nodes/localhost/disks/list":       "pbs.node.read",
	}
	for path, want := range cases {
		assert.Equal(t, want, ReadPermission(path), path)
	}
}

func TestValidateReadPath(t *testing.T) {
	ok, err := ValidateReadPath("/api2/json/nodes/localhost/tasks/UPID:localhost:1:2:3:4:verify:store1\\x2dvm:root@pam!tok:/status")
	require.NoError(t, err)
	assert.Equal(t, "/nodes/localhost/tasks/UPID:localhost:1:2:3:4:verify:store1\\x2dvm:root@pam!tok:/status", ok)
	assert.Equal(t, "/nodes/localhost/tasks/UPID:localhost:1:2:3:4:verify:store1%5Cx2dvm:root@pam%21tok:/status", EscapePath(ok))
	for _, bad := range []string{
		"", "version", "/nodes/../access", "/nodes/%2e%2e", "/version?x=1",
		"/nodes/localhost/vncwebsocket",                           // console
		"/admin/datastore/store1/download",                        // binary
		"/admin/datastore/store1/pxar-file-download",              // binary
		"/backup/_upgrade_", "/reader/_upgrade_/chunk", "/backup", // backup protocol
		"/tape/media/destroy", // side effects: action only
	} {
		_, err := ValidateReadPath(bad)
		assert.Error(t, err, bad)
	}
}
