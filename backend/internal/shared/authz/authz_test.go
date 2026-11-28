package authz

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/h4k4ri/astronomican/backend/internal/shared/authctx"
	"github.com/stretchr/testify/assert"
)

type testClaims struct{ id string }

func (c testClaims) GetUserID() string { return c.id }

func okHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
}

func serve(h http.Handler, userID string) int {
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	if userID != "" {
		req = req.WithContext(authctx.SetClaimsInContext(req.Context(), testClaims{id: userID}))
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

func staticLoader(perms map[string][]string) PermissionLoader {
	return func(ctx context.Context, userID string) ([]string, error) {
		return perms[userID], nil
	}
}

func TestRequireAllowsGrantedPermission(t *testing.T) {
	a := New(staticLoader(map[string][]string{"u1": {"nodes.read"}}), time.Minute)
	assert.Equal(t, http.StatusOK, serve(a.Require("nodes.read")(okHandler()), "u1"))
}

func TestRequireDeniesMissingPermission(t *testing.T) {
	a := New(staticLoader(map[string][]string{"u1": {"nodes.read"}}), time.Minute)
	assert.Equal(t, http.StatusForbidden, serve(a.Require("nodes.write")(okHandler()), "u1"))
}

func TestRequireAnyOf(t *testing.T) {
	a := New(staticLoader(map[string][]string{"u1": {"b"}}), time.Minute)
	assert.Equal(t, http.StatusOK, serve(a.Require("a", "b")(okHandler()), "u1"))
}

func TestRequireWithoutClaimsIsUnauthorized(t *testing.T) {
	a := New(staticLoader(nil), time.Minute)
	assert.Equal(t, http.StatusUnauthorized, serve(a.Require("nodes.read")(okHandler()), ""))
}

func TestRequireFailsClosedOnLoaderError(t *testing.T) {
	a := New(func(ctx context.Context, userID string) ([]string, error) {
		return nil, errors.New("db down")
	}, time.Minute)
	assert.Equal(t, http.StatusInternalServerError, serve(a.Require("nodes.read")(okHandler()), "u1"))
}

func TestPackageRequireWithoutDefaultDenies(t *testing.T) {
	SetDefault(nil)
	assert.Equal(t, http.StatusForbidden, serve(Require("nodes.read")(okHandler()), "u1"))
}

func TestPackageRequireUsesDefault(t *testing.T) {
	SetDefault(New(staticLoader(map[string][]string{"u1": {"nodes.read"}}), time.Minute))
	t.Cleanup(func() { SetDefault(nil) })
	assert.Equal(t, http.StatusOK, serve(Require("nodes.read")(okHandler()), "u1"))
}

func TestCacheExpiresAndReloads(t *testing.T) {
	calls := 0
	granted := []string{"nodes.read"}
	a := New(func(ctx context.Context, userID string) ([]string, error) {
		calls++
		return granted, nil
	}, time.Minute)
	now := time.Now()
	a.now = func() time.Time { return now }

	h := a.Require("nodes.read")(okHandler())
	assert.Equal(t, http.StatusOK, serve(h, "u1"))
	assert.Equal(t, http.StatusOK, serve(h, "u1"))
	assert.Equal(t, 1, calls, "second request must hit the cache")

	// Permission revoked: still cached until TTL passes.
	granted = nil
	now = now.Add(2 * time.Minute)
	assert.Equal(t, http.StatusForbidden, serve(h, "u1"))
	assert.Equal(t, 2, calls)
}

func TestInvalidateForcesReload(t *testing.T) {
	calls := 0
	a := New(func(ctx context.Context, userID string) ([]string, error) {
		calls++
		return []string{"x"}, nil
	}, time.Hour)
	h := a.Require("x")(okHandler())
	serve(h, "u1")
	a.Invalidate("u1")
	serve(h, "u1")
	assert.Equal(t, 2, calls)
}
