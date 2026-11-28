// Package authz enforces RBAC permissions on HTTP routes.
//
// Permissions are loaded per user from the database (resource.action names,
// e.g. "nodes.read") and cached for a short TTL so that role changes and
// revocations take effect quickly without querying on every request.
//
// The package is fail-closed: if no Authorizer has been configured, or the
// permissions cannot be loaded, the request is denied.
package authz

import (
	"context"
	"net/http"
	"sync"
	"time"

	"github.com/h4k4ri/astronomican/backend/internal/shared/authctx"
	"github.com/h4k4ri/astronomican/backend/internal/shared/response"
)

// PermissionLoader returns the permission names granted to a user.
type PermissionLoader func(ctx context.Context, userID string) ([]string, error)

type cacheEntry struct {
	perms   map[string]struct{}
	expires time.Time
}

type Authorizer struct {
	load  PermissionLoader
	ttl   time.Duration
	now   func() time.Time
	mu    sync.Mutex
	cache map[string]cacheEntry
}

func New(load PermissionLoader, ttl time.Duration) *Authorizer {
	return &Authorizer{
		load:  load,
		ttl:   ttl,
		now:   time.Now,
		cache: make(map[string]cacheEntry),
	}
}

// HasAny reports whether the user holds at least one of the given permissions.
func (a *Authorizer) HasAny(ctx context.Context, userID string, perms ...string) (bool, error) {
	granted, err := a.permissions(ctx, userID)
	if err != nil {
		return false, err
	}
	for _, p := range perms {
		if _, ok := granted[p]; ok {
			return true, nil
		}
	}
	return false, nil
}

// Invalidate drops the cached permissions of a user (or of everyone when
// userID is empty), forcing a reload on the next request.
func (a *Authorizer) Invalidate(userID string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if userID == "" {
		a.cache = make(map[string]cacheEntry)
		return
	}
	delete(a.cache, userID)
}

func (a *Authorizer) permissions(ctx context.Context, userID string) (map[string]struct{}, error) {
	now := a.now()

	a.mu.Lock()
	entry, ok := a.cache[userID]
	a.mu.Unlock()
	if ok && now.Before(entry.expires) {
		return entry.perms, nil
	}

	names, err := a.load(ctx, userID)
	if err != nil {
		return nil, err
	}
	perms := make(map[string]struct{}, len(names))
	for _, n := range names {
		perms[n] = struct{}{}
	}

	a.mu.Lock()
	a.cache[userID] = cacheEntry{perms: perms, expires: now.Add(a.ttl)}
	a.mu.Unlock()

	return perms, nil
}

// Require returns a middleware that allows the request only when the
// authenticated user holds at least one of perms. It must run after the
// authentication middleware that puts claims in the request context.
func (a *Authorizer) Require(perms ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if a == nil {
				response.Error(w, http.StatusForbidden, "Permission denied")
				return
			}
			claims, err := authctx.GetClaimsFromContext(r.Context())
			if err != nil || claims.GetUserID() == "" {
				response.Error(w, http.StatusUnauthorized, "Authentication required")
				return
			}
			ok, err := a.HasAny(r.Context(), claims.GetUserID(), perms...)
			if err != nil {
				response.Error(w, http.StatusInternalServerError, "Failed to verify permissions")
				return
			}
			if !ok {
				response.Error(w, http.StatusForbidden, "Permission denied")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

var (
	defaultMu sync.RWMutex
	defaultAz *Authorizer
)

// SetDefault installs the Authorizer used by the package-level Require.
func SetDefault(a *Authorizer) {
	defaultMu.Lock()
	defaultAz = a
	defaultMu.Unlock()
}

// Default returns the installed Authorizer, or nil.
func Default() *Authorizer {
	defaultMu.RLock()
	defer defaultMu.RUnlock()
	return defaultAz
}

// Require is the package-level form used by module RegisterRoutes. The
// Authorizer is resolved per request, so routes may be registered before
// SetDefault runs; with no Authorizer installed every request is denied.
func Require(perms ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			Default().Require(perms...)(next).ServeHTTP(w, r)
		})
	}
}
