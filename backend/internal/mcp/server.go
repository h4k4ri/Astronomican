package mcp

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"sync"
	"time"

	"github.com/h4k4ri/astronomican/backend/internal/shared/security"
	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Version of the MCP server implementation.
const Version = "1.0.0"

// Scope carried by every verified token.
const scopeRead = "astronomican:mcp:read"

// clientIPHeader is set by the server itself (never trusted from clients) so
// tool handlers can audit the caller's address.
const clientIPHeader = "X-Astronomican-Mcp-Client-Ip"

type HTTPOptions struct {
	// AllowedOrigins: requests carrying an Origin header must match. MCP
	// clients do not send Origin; browsers do, so an empty list blocks every
	// browser-originated request (DNS rebinding, drive-by pages).
	AllowedOrigins []string
	// RequestsPerMinute per token. Zero disables the limit.
	RequestsPerMinute int
}

// IdentityVerifier resolves a bearer token.
type IdentityVerifier func(ctx context.Context, token string) (*Identity, error)

// NewMCPServer builds the MCP server with the read-only tools.
func NewMCPServer(tools *Tools) *mcp.Server {
	srv := mcp.NewServer(&mcp.Implementation{Name: "astronomican-readonly", Version: Version}, &mcp.ServerOptions{
		Instructions: "Read-only access to Proxmox VE clusters managed by Astronomican. " +
			"No tool can create, modify, start, stop or delete anything. " +
			"Start with list_connections, then use connection_id in other tools.",
	})
	tools.Register(srv)
	return srv
}

// NewHTTPHandler wraps the MCP server in the authenticated HTTP stack.
func NewHTTPHandler(srv *mcp.Server, verify IdentityVerifier, opts HTTPOptions) http.Handler {
	streamable := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return srv }, &mcp.StreamableHTTPOptions{
		SessionTimeout: 30 * time.Minute,
	})

	tokenVerifier := func(ctx context.Context, token string, _ *http.Request) (*auth.TokenInfo, error) {
		id, err := verify(ctx, token)
		if errors.Is(err, ErrTokenInvalid) {
			return nil, fmt.Errorf("%w: %v", auth.ErrInvalidToken, err)
		}
		if err != nil {
			return nil, err
		}
		return &auth.TokenInfo{
			Scopes:     []string{scopeRead},
			Expiration: id.ExpiresAt,
			// Binds MCP sessions to the user: another user's token cannot
			// continue someone else's session.
			UserID: id.UserID,
			Extra:  map[string]any{"token_id": id.TokenID, "email": id.Email},
		}, nil
	}

	var h http.Handler = streamable
	h = rateLimit(h, opts.RequestsPerMinute)
	h = auth.RequireBearerToken(tokenVerifier, &auth.RequireBearerTokenOptions{Scopes: []string{scopeRead}})(h)
	h = originGuard(h, security.NewOriginMatcher(opts.AllowedOrigins))
	h = withClientIP(h)
	h = security.SecurityHeadersMiddleware()(h)
	return h
}

func originGuard(next http.Handler, allowed *security.OriginMatcher) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := r.Header.Get("Origin"); origin != "" && !allowed.Allowed(origin) {
			http.Error(w, "origin not allowed", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func withClientIP(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			host = r.RemoteAddr
		}
		r.Header.Set(clientIPHeader, host)
		next.ServeHTTP(w, r)
	})
}

// rateLimit applies a fixed one-minute window per token.
func rateLimit(next http.Handler, perMinute int) http.Handler {
	if perMinute <= 0 {
		return next
	}
	type window struct {
		start time.Time
		count int
	}
	var mu sync.Mutex
	windows := map[string]*window{}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		key := r.RemoteAddr
		if ti := auth.TokenInfoFromContext(r.Context()); ti != nil {
			if id, ok := ti.Extra["token_id"].(string); ok {
				key = id
			}
		}
		now := time.Now()
		mu.Lock()
		win := windows[key]
		if win == nil || now.Sub(win.start) >= time.Minute {
			win = &window{start: now}
			windows[key] = win
		}
		win.count++
		over := win.count > perMinute
		retry := time.Minute - now.Sub(win.start)
		// Drop idle windows so the map cannot grow without bound.
		if len(windows) > 10000 {
			for k, v := range windows {
				if now.Sub(v.start) >= time.Minute {
					delete(windows, k)
				}
			}
		}
		mu.Unlock()

		if over {
			w.Header().Set("Retry-After", fmt.Sprint(int(retry.Seconds())+1))
			http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, r)
	})
}
