package pbsactions

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/h4k4ri/astronomican/backend/internal/modules/pbs"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeResolver struct{}

func (fakeResolver) Resolve(ctx context.Context, id string, includeInactive bool) (*pbs.Connection, pbs.Credentials, error) {
	if id != "c1" {
		return nil, pbs.Credentials{}, pbs.ErrNotFound
	}
	return &pbs.Connection{ID: "c1"}, pbs.Credentials{}, nil
}

type fakeReader struct{ paths []string }

func (f *fakeReader) Get(ctx context.Context, path string, v any) error {
	f.paths = append(f.paths, path)
	return nil
}
func (f *fakeReader) GetWithParams(ctx context.Context, path string, params map[string]string, v any) error {
	f.paths = append(f.paths, path+"?"+params["store"])
	return nil
}

func testRouter(perms ...string) (http.Handler, *fakeReader, *fakeExec) {
	h := NewHandler(fakeResolver{}, &memAudit{}, 0)
	h.can = allow(perms...)
	h.engine = NewEngine(h.can, &memAudit{})
	reader, exec := &fakeReader{}, &fakeExec{}
	h.newReader = func(pbs.Credentials) (Reader, error) { return reader, nil }
	h.newWriter = func(pbs.Credentials) (Executor, error) { return exec, nil }
	r := chi.NewRouter()
	r.Get("/connections/{id}/read", h.Read)
	r.Post("/connections/{id}/actions/{key}", h.Run)
	return r, reader, exec
}

func do(t *testing.T, h http.Handler, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestReadEnforcesAreaPermission(t *testing.T) {
	h, reader, _ := testRouter("pbs.datastore.read")
	rec := do(t, h, http.MethodGet, "/connections/c1/read?path="+url.QueryEscape("/admin/datastore/store1/snapshots"), "")
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, []string{"/admin/datastore/store1/snapshots"}, reader.paths)

	rec = do(t, h, http.MethodGet, "/connections/c1/read?path=/access/users", "")
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Contains(t, rec.Body.String(), "pbs.access.read")

	rec = do(t, h, http.MethodGet, "/connections/c1/read?path=/admin/datastore/store1/download", "")
	assert.Equal(t, http.StatusBadRequest, rec.Code)

	rec = do(t, h, http.MethodGet, "/connections/nope/read?path=/admin/datastore", "")
	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.Len(t, reader.paths, 1)
}

func TestRunGoesThroughEngine(t *testing.T) {
	h, _, exec := testRouter("pbs.datastore.execute")
	rec := do(t, h, http.MethodPost, "/connections/c1/actions/admin.datastore.gc", `{"path":{"store":"store1"}}`)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, []string{"POST /admin/datastore/store1/gc"}, exec.calls)

	rec = do(t, h, http.MethodPost, "/connections/c1/actions/config.datastore.delete", `{"path":{"name":"store1"},"confirm":true}`)
	assert.Equal(t, http.StatusForbidden, rec.Code)
	rec = do(t, h, http.MethodPost, "/connections/c1/actions/nope", `{}`)
	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.Len(t, exec.calls, 1)
}
