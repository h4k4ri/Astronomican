package security

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const validToken = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func newTestCSRF() *CSRF {
	return NewCSRF(NewOriginMatcher([]string{"https://app.example.com:5173", "https://localhost:*"}), "")
}

func passthrough() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
}

func doCSRF(t *testing.T, method string, mutate func(r *http.Request)) int {
	t.Helper()
	req := httptest.NewRequest(method, "https://api.local/api/v1/x", nil)
	if mutate != nil {
		mutate(req)
	}
	rec := httptest.NewRecorder()
	newTestCSRF().Middleware(passthrough()).ServeHTTP(rec, req)
	return rec.Code
}

func withSession(r *http.Request) {
	r.AddCookie(&http.Cookie{Name: "access_token", Value: "jwt"})
}

func withToken(r *http.Request) {
	r.AddCookie(&http.Cookie{Name: CSRFCookieName, Value: validToken})
	r.Header.Set(CSRFHeaderName, validToken)
}

func TestCSRFSafeMethodsPass(t *testing.T) {
	for _, m := range []string{http.MethodGet, http.MethodHead, http.MethodOptions} {
		assert.Equal(t, http.StatusOK, doCSRF(t, m, withSession), m)
	}
}

func TestCSRFUnsafeWithoutTokenIsRejected(t *testing.T) {
	for _, m := range []string{http.MethodPost, http.MethodPut, http.MethodDelete, http.MethodPatch} {
		assert.Equal(t, http.StatusForbidden, doCSRF(t, m, withSession), m)
	}
}

func TestCSRFLoginWithoutCookiesStillNeedsToken(t *testing.T) {
	assert.Equal(t, http.StatusForbidden, doCSRF(t, http.MethodPost, nil))
	assert.Equal(t, http.StatusOK, doCSRF(t, http.MethodPost, withToken))
}

func TestCSRFValidTokenPasses(t *testing.T) {
	assert.Equal(t, http.StatusOK, doCSRF(t, http.MethodPost, func(r *http.Request) {
		withSession(r)
		withToken(r)
		r.Header.Set("Origin", "https://app.example.com:5173")
	}))
}

func TestCSRFMismatchedTokenIsRejected(t *testing.T) {
	assert.Equal(t, http.StatusForbidden, doCSRF(t, http.MethodPost, func(r *http.Request) {
		withSession(r)
		r.AddCookie(&http.Cookie{Name: CSRFCookieName, Value: validToken})
		r.Header.Set(CSRFHeaderName, strings.Repeat("f", 64))
	}))
}

func TestCSRFHeaderWithoutCookieIsRejected(t *testing.T) {
	assert.Equal(t, http.StatusForbidden, doCSRF(t, http.MethodPost, func(r *http.Request) {
		withSession(r)
		r.Header.Set(CSRFHeaderName, validToken)
	}))
}

func TestCSRFDisallowedOriginIsRejected(t *testing.T) {
	assert.Equal(t, http.StatusForbidden, doCSRF(t, http.MethodPost, func(r *http.Request) {
		withSession(r)
		withToken(r)
		r.Header.Set("Origin", "https://evil.example")
	}))
}

func TestCSRFRefererFallbackIsChecked(t *testing.T) {
	assert.Equal(t, http.StatusForbidden, doCSRF(t, http.MethodPost, func(r *http.Request) {
		withSession(r)
		withToken(r)
		r.Header.Set("Referer", "https://evil.example/page")
	}))
}

func TestCSRFCrossSiteFetchIsRejected(t *testing.T) {
	assert.Equal(t, http.StatusForbidden, doCSRF(t, http.MethodPost, func(r *http.Request) {
		withSession(r)
		withToken(r)
		r.Header.Set("Sec-Fetch-Site", "cross-site")
	}))
}

func TestCSRFBearerOnlyIsExempt(t *testing.T) {
	assert.Equal(t, http.StatusOK, doCSRF(t, http.MethodPost, func(r *http.Request) {
		r.Header.Set("Authorization", "Bearer abc")
	}))
}

func TestCSRFBearerWithSessionCookieIsNotExempt(t *testing.T) {
	assert.Equal(t, http.StatusForbidden, doCSRF(t, http.MethodPost, func(r *http.Request) {
		withSession(r)
		r.Header.Set("Authorization", "Bearer abc")
	}))
}

func TestCSRFIssueSetsSecureStrictCookie(t *testing.T) {
	rec := httptest.NewRecorder()
	token, err := newTestCSRF().Issue(rec)
	require.NoError(t, err)
	assert.True(t, isValidCSRFToken(token))

	cookies := rec.Result().Cookies()
	require.Len(t, cookies, 1)
	c := cookies[0]
	assert.Equal(t, CSRFCookieName, c.Name)
	assert.Equal(t, token, c.Value)
	assert.True(t, c.Secure)
	assert.False(t, c.HttpOnly)
	assert.Equal(t, http.SameSiteStrictMode, c.SameSite)
}

func TestCSRFTokenHandlerReusesExistingCookie(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/csrf", nil)
	req.AddCookie(&http.Cookie{Name: CSRFCookieName, Value: validToken})
	rec := httptest.NewRecorder()
	newTestCSRF().TokenHandler(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), validToken)
	assert.Empty(t, rec.Result().Cookies(), "must not rotate a valid token")
}

func TestCSRFTokenHandlerIssuesWhenMissing(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/csrf", nil)
	rec := httptest.NewRecorder()
	newTestCSRF().TokenHandler(rec, req)
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Len(t, rec.Result().Cookies(), 1)
}

func TestOriginMatcher(t *testing.T) {
	m := NewOriginMatcher([]string{"https://app.example.com:5173", "https://localhost:*", "https://[::1]:*", "https://*.corp.example"})
	cases := map[string]bool{
		"https://app.example.com:5173":       true,
		"HTTPS://APP.EXAMPLE.COM:5173/":      true,
		"http://app.example.com:5173":        false,
		"https://app.example.com:5174":       false,
		"https://localhost:5173":             true,
		"https://localhost:":                 false,
		"https://localhost:5173.evil.x":      false,
		"https://[::1]:5173":                 true,
		"https://a.corp.example":             true,
		"https://corp.example":               false,
		"https://evil.example/.corp.example": false,
		"null":                               false,
		"":                                   false,
	}
	for origin, want := range cases {
		assert.Equal(t, want, m.Allowed(origin), origin)
	}
}
