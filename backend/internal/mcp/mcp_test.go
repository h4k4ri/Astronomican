package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/h4k4ri/astronomican/backend/internal/shared/pveread"
	"github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const testConnID = "11111111-2222-3333-4444-555555555555"

// fakePVE is a Proxmox API stand-in that records every request it receives.
type fakePVE struct {
	srv         *httptest.Server
	fingerprint string
	mu          sync.Mutex
	requests    []string // "METHOD /path"
	privileges  string   // JSON body for /access/permissions
}

func newFakePVE(t *testing.T, privileges string) *fakePVE {
	t.Helper()
	f := &fakePVE{privileges: privileges}
	f.srv = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.requests = append(f.requests, r.Method+" "+r.URL.Path)
		f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/api2/json/access/permissions":
			_, _ = w.Write([]byte(`{"data":` + f.privileges + `}`))
		case "/api2/json/nodes/pve1/qemu/100/config":
			_, _ = w.Write([]byte(`{"data":{"cores":2,"memory":"4096","name":"web01"}}`))
		case "/api2/json/version":
			_, _ = w.Write([]byte(`{"data":{"version":"9.0.3","release":"9.0"}}`))
		default:
			_, _ = w.Write([]byte(`{"data":[]}`))
		}
	}))
	t.Cleanup(f.srv.Close)
	sum := sha256.Sum256(f.srv.Certificate().Raw)
	f.fingerprint = hex.EncodeToString(sum[:])
	return f
}

func (f *fakePVE) seen() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.requests...)
}

const auditOnly = `{"/":{"Sys.Audit":1,"VM.Audit":1,"Datastore.Audit":1,"SDN.Audit":1}}`

type fakeBackend struct {
	conn  Connection
	mu    sync.Mutex
	audit []AuditEntry
}

func (b *fakeBackend) ListConnections(ctx context.Context) ([]Connection, error) {
	return []Connection{b.conn}, nil
}

func (b *fakeBackend) GetConnection(ctx context.Context, id string) (*Connection, error) {
	if id != b.conn.ID {
		return nil, ErrConnectionNotFound
	}
	c := b.conn
	return &c, nil
}

func (b *fakeBackend) RecordAudit(ctx context.Context, e AuditEntry) error {
	b.mu.Lock()
	b.audit = append(b.audit, e)
	b.mu.Unlock()
	return nil
}

func (b *fakeBackend) entries() []AuditEntry {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]AuditEntry(nil), b.audit...)
}

func newTestTools(pve *fakePVE) (*Tools, *fakeBackend) {
	backend := &fakeBackend{conn: Connection{
		ID: testConnID, Name: "lab", APIURL: pve.srv.URL,
		Fingerprint: pve.fingerprint, TokenID: "audit@pve!mcp", TokenSecret: "s3cret",
	}}
	tools := NewTools(backend, func(c *Connection) (Reader, error) {
		return pveread.New(c.APIURL, c.TokenID, c.TokenSecret, c.Fingerprint, 5*time.Second)
	}, nil)
	return tools, backend
}

func connectInMemory(t *testing.T, tools *Tools) *mcp.ClientSession {
	t.Helper()
	ctx := context.Background()
	st, ct := mcp.NewInMemoryTransports()
	ss, err := NewMCPServer(tools).Connect(ctx, st, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = ss.Close() })
	cs, err := mcp.NewClient(&mcp.Implementation{Name: "test", Version: "1"}, nil).Connect(ctx, ct, nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = cs.Close() })
	return cs
}

func call(t *testing.T, cs *mcp.ClientSession, name string, args map[string]any) (string, bool) {
	t.Helper()
	res, err := cs.CallTool(context.Background(), &mcp.CallToolParams{Name: name, Arguments: args})
	require.NoError(t, err)
	var b strings.Builder
	for _, c := range res.Content {
		if tc, ok := c.(*mcp.TextContent); ok {
			b.WriteString(tc.Text)
		}
	}
	return b.String(), res.IsError
}

// --- Lock 4: the tool allowlist ---

func TestEveryToolIsReadOnly(t *testing.T) {
	pve := newFakePVE(t, auditOnly)
	tools, _ := newTestTools(pve)
	cs := connectInMemory(t, tools)

	res, err := cs.ListTools(context.Background(), nil)
	require.NoError(t, err)
	require.NotEmpty(t, res.Tools)
	require.Len(t, res.Tools, len(tools.Names()))

	readName := regexp.MustCompile(`^(get_|list_)[a-z_]+$|^proxmox_get$`)
	for _, tool := range res.Tools {
		assert.Regexp(t, readName, tool.Name, "tool names must describe reads")
		require.NotNil(t, tool.Annotations, tool.Name)
		assert.True(t, tool.Annotations.ReadOnlyHint, tool.Name)
		require.NotNil(t, tool.Annotations.DestructiveHint, tool.Name)
		assert.False(t, *tool.Annotations.DestructiveHint, tool.Name)
	}
}

func TestNoMutatingVerbsInToolNames(t *testing.T) {
	pve := newFakePVE(t, auditOnly)
	tools, _ := newTestTools(pve)
	NewMCPServer(tools)
	forbidden := regexp.MustCompile(`(?i)(create|update|set|delete|remove|start|stop|shutdown|reboot|reset|suspend|resume|migrate|clone|rollback|exec|write|put|post|patch|apply|restore|upload)`)
	for _, name := range tools.Names() {
		assert.NotRegexp(t, forbidden, name)
	}
}

// --- Behaviour against a Proxmox API ---

func TestToolsReadAndOnlyEverSendGET(t *testing.T) {
	pve := newFakePVE(t, auditOnly)
	tools, backend := newTestTools(pve)
	cs := connectInMemory(t, tools)

	out, isErr := call(t, cs, "get_vm_config", map[string]any{"connection_id": testConnID, "node": "pve1", "vmid": 100})
	require.False(t, isErr, out)
	assert.Contains(t, out, "web01")

	out, isErr = call(t, cs, "list_connections", map[string]any{})
	require.False(t, isErr, out)
	assert.Contains(t, out, "lab")
	assert.NotContains(t, out, "s3cret", "secrets must never be returned")
	assert.NotContains(t, out, "audit@pve!mcp")

	for name, args := range map[string]map[string]any{
		"get_version":          {"connection_id": testConnID},
		"list_nodes":           {"connection_id": testConnID},
		"list_vms":             {"connection_id": testConnID, "node": "pve1"},
		"list_storage_content": {"connection_id": testConnID, "node": "pve1", "storage": "local-lvm", "content": "images"},
		"get_node_rrddata":     {"connection_id": testConnID, "node": "pve1", "timeframe": "day"},
		"proxmox_get":          {"connection_id": testConnID, "path": "/cluster/ha/status/current"},
	} {
		out, isErr := call(t, cs, name, args)
		assert.False(t, isErr, "%s: %s", name, out)
	}

	for _, r := range pve.seen() {
		assert.True(t, strings.HasPrefix(r, "GET "), "non-GET reached Proxmox: %s", r)
	}
	assert.Contains(t, pve.seen(), "GET /api2/json/nodes/pve1/qemu/100/config")

	// Every call is audited.
	entries := backend.entries()
	assert.Len(t, entries, 8)
	for _, e := range entries {
		assert.NotEmpty(t, e.Tool)
	}
}

// --- Lock 3: the PVE token must be audit-only ---

func TestTokenWithWritePrivilegesIsRefused(t *testing.T) {
	pve := newFakePVE(t, `{"/":{"VM.Audit":1,"VM.PowerMgmt":1},"/vms/100":{"VM.Allocate":1}}`)
	tools, backend := newTestTools(pve)
	cs := connectInMemory(t, tools)

	out, isErr := call(t, cs, "get_vm_config", map[string]any{"connection_id": testConnID, "node": "pve1", "vmid": 100})
	require.True(t, isErr)
	assert.Contains(t, out, "non-audit privileges")
	assert.Contains(t, out, "VM.PowerMgmt")

	// Only the privilege check reached Proxmox; the actual read never ran.
	assert.Equal(t, []string{"GET /api2/json/access/permissions"}, pve.seen())

	entries := backend.entries()
	require.Len(t, entries, 1)
	assert.False(t, entries[0].Success)
	assert.Equal(t, testConnID, entries[0].ConnectionID)
}

// --- Input validation (path injection) ---

func TestInputValidationBlocksInjection(t *testing.T) {
	pve := newFakePVE(t, auditOnly)
	tools, _ := newTestTools(pve)
	cs := connectInMemory(t, tools)

	cases := []struct {
		tool string
		args map[string]any
	}{
		{"proxmox_get", map[string]any{"connection_id": testConnID, "path": "/nodes/../access/users"}},
		{"proxmox_get", map[string]any{"connection_id": testConnID, "path": "/nodes/pve1/%2e%2e/x"}},
		{"proxmox_get", map[string]any{"connection_id": testConnID, "path": "/version?x=1"}},
		{"proxmox_get", map[string]any{"connection_id": testConnID, "path": "/nodes/pve1/qemu/100/vncwebsocket"}},
		{"proxmox_get", map[string]any{"connection_id": testConnID, "path": "version"}},
		{"get_vm_config", map[string]any{"connection_id": testConnID, "node": "pve1/../../access", "vmid": 100}},
		{"get_vm_config", map[string]any{"connection_id": testConnID, "node": "pve1", "vmid": -1}},
		{"list_storage_content", map[string]any{"connection_id": testConnID, "node": "pve1", "storage": "../x"}},
		{"get_task_status", map[string]any{"connection_id": testConnID, "node": "pve1", "upid": "UPID:a/b"}},
		{"get_version", map[string]any{"connection_id": "not-a-uuid"}},
		{"get_version", map[string]any{"connection_id": "99999999-2222-3333-4444-555555555555"}},
	}
	for _, c := range cases {
		out, isErr := call(t, cs, c.tool, c.args)
		assert.True(t, isErr, "%s %v should fail, got %s", c.tool, c.args, out)
	}
	assert.Empty(t, pve.seen(), "rejected input must never reach Proxmox")
}

func TestOversizedResultIsTruncated(t *testing.T) {
	pve := newFakePVE(t, auditOnly)
	tools, _ := newTestTools(pve)
	tools.maxResultBytes = 32
	cs := connectInMemory(t, tools)
	out, isErr := call(t, cs, "get_vm_config", map[string]any{"connection_id": testConnID, "node": "pve1", "vmid": 100})
	require.False(t, isErr)
	assert.Contains(t, out, "[truncated")
}

// --- HTTP stack: auth, origin, rate limit (locks 5 and 6) ---

func verifierFor(valid string) IdentityVerifier {
	return func(ctx context.Context, token string) (*Identity, error) {
		if token != valid {
			return nil, ErrTokenInvalid
		}
		return &Identity{TokenID: "tok-1", UserID: "user-1", Email: "a@b", ExpiresAt: time.Now().Add(time.Hour)}, nil
	}
}

type headerRT struct {
	base http.RoundTripper
	h    map[string]string
}

func (rt headerRT) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	for k, v := range rt.h {
		r.Header.Set(k, v)
	}
	return rt.base.RoundTrip(r)
}

func newHTTPTestServer(t *testing.T, opts HTTPOptions) (*httptest.Server, *fakeBackend) {
	t.Helper()
	pve := newFakePVE(t, auditOnly)
	tools, backend := newTestTools(pve)
	srv := httptest.NewServer(NewHTTPHandler(NewMCPServer(tools), verifierFor("pxh_mcp_good"), opts))
	t.Cleanup(srv.Close)
	return srv, backend
}

func postInitialize(t *testing.T, url string, headers map[string]string) int {
	t.Helper()
	body := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`
	req, _ := http.NewRequest(http.MethodPost, url, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	resp.Body.Close()
	return resp.StatusCode
}

func TestHTTPRequiresValidBearer(t *testing.T) {
	srv, _ := newHTTPTestServer(t, HTTPOptions{})
	assert.Equal(t, http.StatusUnauthorized, postInitialize(t, srv.URL, nil))
	assert.Equal(t, http.StatusUnauthorized, postInitialize(t, srv.URL, map[string]string{"Authorization": "Bearer pxh_mcp_bad"}))
	assert.Equal(t, http.StatusOK, postInitialize(t, srv.URL, map[string]string{"Authorization": "Bearer pxh_mcp_good"}))
}

func TestHTTPBlocksBrowserOrigins(t *testing.T) {
	srv, _ := newHTTPTestServer(t, HTTPOptions{})
	assert.Equal(t, http.StatusForbidden, postInitialize(t, srv.URL, map[string]string{
		"Authorization": "Bearer pxh_mcp_good", "Origin": "https://evil.example",
	}))

	srv2, _ := newHTTPTestServer(t, HTTPOptions{AllowedOrigins: []string{"https://ok.example"}})
	assert.Equal(t, http.StatusOK, postInitialize(t, srv2.URL, map[string]string{
		"Authorization": "Bearer pxh_mcp_good", "Origin": "https://ok.example",
	}))
}

func TestHTTPRateLimitPerToken(t *testing.T) {
	srv, _ := newHTTPTestServer(t, HTTPOptions{RequestsPerMinute: 2})
	h := map[string]string{"Authorization": "Bearer pxh_mcp_good"}
	assert.Equal(t, http.StatusOK, postInitialize(t, srv.URL, h))
	assert.Equal(t, http.StatusOK, postInitialize(t, srv.URL, h))
	assert.Equal(t, http.StatusTooManyRequests, postInitialize(t, srv.URL, h))
}

func TestHTTPEndToEndToolCallIsAuditedWithIdentity(t *testing.T) {
	srv, backend := newHTTPTestServer(t, HTTPOptions{})
	httpClient := &http.Client{Transport: headerRT{base: http.DefaultTransport, h: map[string]string{"Authorization": "Bearer pxh_mcp_good"}}}

	cs, err := mcp.NewClient(&mcp.Implementation{Name: "t", Version: "1"}, nil).
		Connect(context.Background(), &mcp.StreamableClientTransport{Endpoint: srv.URL, HTTPClient: httpClient}, nil)
	require.NoError(t, err)
	defer cs.Close()

	out, isErr := call(t, cs, "get_version", map[string]any{"connection_id": testConnID})
	require.False(t, isErr, out)
	assert.Contains(t, out, "9.0.3")

	entries := backend.entries()
	require.Len(t, entries, 1)
	assert.Equal(t, "user-1", entries[0].UserID)
	assert.Equal(t, "tok-1", entries[0].TokenID)
	assert.Equal(t, "127.0.0.1", entries[0].ClientIP)
	assert.True(t, entries[0].Success)
}

func TestValidateRawPath(t *testing.T) {
	ok := map[string]string{
		"/version":                     "/version",
		"/api2/json/cluster/resources": "/cluster/resources",
		"/nodes/pve1/tasks/UPID:pve1:0001:abc:qmstart:100:root@pam!tok:/status": "/nodes/pve1/tasks/UPID:pve1:0001:abc:qmstart:100:root@pam!tok:/status",
	}
	for in, want := range ok {
		got, err := validateRawPath(in)
		require.NoError(t, err, in)
		assert.Equal(t, want, got)
	}
}
