package mcp

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// ErrTokenNotReadOnly means the connection's PVE token can modify something.
var ErrTokenNotReadOnly = errors.New("proxmox token has non-audit privileges; refusing to use it")

// Reader is the read surface the MCP needs from a Proxmox client.
type Reader interface {
	Get(ctx context.Context, path string, v any) error
	GetWithParams(ctx context.Context, path string, params any, v any) error
}

// isAuditPrivilege accepts only Proxmox "*.Audit" privileges, i.e. exactly
// what the built-in PVEAuditor role grants. Anything else (VM.PowerMgmt,
// VM.Monitor, Sys.Modify, Datastore.Allocate, Sys.Console, ...) is rejected.
func isAuditPrivilege(priv string) bool {
	return strings.HasSuffix(priv, ".Audit")
}

// CheckReadOnlyToken asks Proxmox which privileges the token effectively has
// (GET /access/permissions) and fails if any is not an audit privilege.
func CheckReadOnlyToken(ctx context.Context, c Reader) error {
	var perms map[string]map[string]any
	if err := c.Get(ctx, "/access/permissions", &perms); err != nil {
		return fmt.Errorf("read token privileges: %w", err)
	}
	var bad []string
	for path, privs := range perms {
		for priv := range privs {
			if !isAuditPrivilege(priv) {
				bad = append(bad, path+":"+priv)
			}
		}
	}
	if len(bad) > 0 {
		sort.Strings(bad)
		if len(bad) > 5 {
			bad = append(bad[:5], fmt.Sprintf("... (+%d)", len(bad)-5))
		}
		return fmt.Errorf("%w: %s", ErrTokenNotReadOnly, strings.Join(bad, ", "))
	}
	return nil
}

// privilegeCache remembers the result of CheckReadOnlyToken per connection and
// token, so privileges are re-verified periodically rather than on every call.
type privilegeCache struct {
	ttl time.Duration
	now func() time.Time
	mu  sync.Mutex
	m   map[string]privilegeEntry
}

type privilegeEntry struct {
	err     error
	expires time.Time
}

func newPrivilegeCache(ttl time.Duration) *privilegeCache {
	return &privilegeCache{ttl: ttl, now: time.Now, m: make(map[string]privilegeEntry)}
}

func (p *privilegeCache) verify(ctx context.Context, key string, c Reader) error {
	p.mu.Lock()
	e, ok := p.m[key]
	p.mu.Unlock()
	if ok && p.now().Before(e.expires) {
		return e.err
	}
	err := CheckReadOnlyToken(ctx, c)
	// Transport failures are not cached as a verdict: retry on the next call.
	if err == nil || errors.Is(err, ErrTokenNotReadOnly) {
		p.mu.Lock()
		p.m[key] = privilegeEntry{err: err, expires: p.now().Add(p.ttl)}
		p.mu.Unlock()
	}
	return err
}
