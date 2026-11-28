package security

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"net/url"
	"strings"

	"github.com/h4k4ri/astronomican/backend/internal/shared/response"
)

const (
	CSRFCookieName = "csrf_token"
	CSRFHeaderName = "X-CSRF-Token"
	csrfTokenBytes = 32
	csrfMaxAge     = 7 * 24 * 60 * 60
)

// Cookies whose presence means the browser session authenticates the request,
// which is what makes it forgeable cross-site.
var sessionCookieNames = []string{"access_token", "refresh_token"}

// CSRF implements double-submit cookie protection: unsafe requests must carry
// the X-CSRF-Token header with the same value as the csrf_token cookie. A
// cross-site attacker can make the browser send the cookie but cannot read it
// to build the header. Origin and Sec-Fetch-Site are checked as extra layers.
type CSRF struct {
	origins      *OriginMatcher
	cookieDomain string
}

func NewCSRF(origins *OriginMatcher, cookieDomain string) *CSRF {
	return &CSRF{origins: origins, cookieDomain: cookieDomain}
}

func isSafeMethod(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodTrace:
		return true
	}
	return false
}

// Middleware rejects unsafe requests without a valid CSRF token.
func (c *CSRF) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isSafeMethod(r.Method) {
			next.ServeHTTP(w, r)
			return
		}

		// Requests authenticated only by an Authorization header (API clients,
		// the MCP server) are not CSRF-able: browsers never attach that header
		// cross-site, and cross-origin fetch with it is blocked by CORS.
		if hasBearer(r) && !hasSessionCookie(r) {
			next.ServeHTTP(w, r)
			return
		}

		if strings.EqualFold(r.Header.Get("Sec-Fetch-Site"), "cross-site") {
			response.Error(w, http.StatusForbidden, "Cross-site request blocked")
			return
		}

		if origin := requestOrigin(r); origin != "" && !c.origins.Allowed(origin) {
			response.Error(w, http.StatusForbidden, "Origin not allowed")
			return
		}

		cookie, err := r.Cookie(CSRFCookieName)
		header := r.Header.Get(CSRFHeaderName)
		if err != nil || cookie.Value == "" || header == "" ||
			subtle.ConstantTimeCompare([]byte(cookie.Value), []byte(header)) != 1 {
			response.Error(w, http.StatusForbidden, "Invalid or missing CSRF token")
			return
		}

		next.ServeHTTP(w, r)
	})
}

// Issue generates a fresh token and sets it as the csrf_token cookie. The
// cookie is readable by JavaScript on purpose (the frontend copies it into the
// header) but is Secure and SameSite=Strict.
func (c *CSRF) Issue(w http.ResponseWriter) (string, error) {
	buf := make([]byte, csrfTokenBytes)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	token := hex.EncodeToString(buf)
	http.SetCookie(w, &http.Cookie{
		Name:     CSRFCookieName,
		Value:    token,
		Path:     "/",
		Domain:   c.cookieDomain,
		HttpOnly: false,
		Secure:   true,
		SameSite: http.SameSiteStrictMode,
		MaxAge:   csrfMaxAge,
	})
	return token, nil
}

// TokenHandler serves GET /api/v1/auth/csrf. It returns the current token,
// issuing one when the browser has none yet.
func (c *CSRF) TokenHandler(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(CSRFCookieName); err == nil && isValidCSRFToken(cookie.Value) {
		response.Success(w, map[string]string{"csrf_token": cookie.Value})
		return
	}
	token, err := c.Issue(w)
	if err != nil {
		response.Error(w, http.StatusInternalServerError, "Failed to issue CSRF token")
		return
	}
	response.Success(w, map[string]string{"csrf_token": token})
}

func isValidCSRFToken(v string) bool {
	if len(v) != csrfTokenBytes*2 {
		return false
	}
	_, err := hex.DecodeString(v)
	return err == nil
}

func hasBearer(r *http.Request) bool {
	parts := strings.SplitN(r.Header.Get("Authorization"), " ", 2)
	return len(parts) == 2 && strings.EqualFold(parts[0], "bearer") && parts[1] != ""
}

func hasSessionCookie(r *http.Request) bool {
	for _, name := range sessionCookieNames {
		if c, err := r.Cookie(name); err == nil && c.Value != "" {
			return true
		}
	}
	return false
}

// requestOrigin returns the Origin header, falling back to the origin of the
// Referer. Empty when the client sent neither (non-browser clients).
func requestOrigin(r *http.Request) string {
	if o := r.Header.Get("Origin"); o != "" {
		return o
	}
	if ref := r.Header.Get("Referer"); ref != "" {
		if u, err := url.Parse(ref); err == nil && u.Scheme != "" && u.Host != "" {
			return u.Scheme + "://" + u.Host
		}
	}
	return ""
}

// ParseOriginList splits a comma-separated origin list (CORS_ALLOWED_ORIGINS).
func ParseOriginList(raw string) []string {
	origins := []string{}
	for _, entry := range strings.Split(raw, ",") {
		if origin := strings.TrimSpace(entry); origin != "" {
			origins = append(origins, origin)
		}
	}
	return origins
}

// OriginMatcher matches request origins against an allowlist. Patterns may
// contain a single "*" wildcard, in the same style as CORS_ALLOWED_ORIGINS
// (e.g. "https://localhost:*"). The wildcard never matches "/".
type OriginMatcher struct {
	patterns []string
}

func NewOriginMatcher(patterns []string) *OriginMatcher {
	cleaned := make([]string, 0, len(patterns))
	for _, p := range patterns {
		if p = strings.TrimSpace(p); p != "" {
			cleaned = append(cleaned, strings.ToLower(strings.TrimRight(p, "/")))
		}
	}
	return &OriginMatcher{patterns: cleaned}
}

func (m *OriginMatcher) Allowed(origin string) bool {
	if m == nil {
		return false
	}
	origin = strings.ToLower(strings.TrimRight(strings.TrimSpace(origin), "/"))
	if origin == "" || origin == "null" {
		return false
	}
	for _, p := range m.patterns {
		if matchOriginPattern(p, origin) {
			return true
		}
	}
	return false
}

func matchOriginPattern(pattern, origin string) bool {
	star := strings.Index(pattern, "*")
	if star < 0 {
		return pattern == origin
	}
	prefix, suffix := pattern[:star], pattern[star+1:]
	if len(origin) < len(prefix)+len(suffix) ||
		!strings.HasPrefix(origin, prefix) || !strings.HasSuffix(origin, suffix) {
		return false
	}
	middle := origin[len(prefix) : len(origin)-len(suffix)]
	if middle == "" || strings.Contains(middle, "/") {
		return false
	}
	// A wildcard in the port position only matches a numeric port.
	if strings.HasSuffix(prefix, ":") {
		for _, ch := range middle {
			if ch < '0' || ch > '9' {
				return false
			}
		}
	}
	return true
}

// AllowedRequestOrigin reports whether the request's Origin (or Referer) is in
// the allowlist. Used by WebSocket upgraders, which browsers do not protect
// with CORS.
func (m *OriginMatcher) AllowedRequestOrigin(r *http.Request) bool {
	return m.Allowed(requestOrigin(r))
}
