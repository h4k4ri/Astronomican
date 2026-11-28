package security

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func seenIP(remote string, headers map[string]string) string {
	var got string
	h := TrustedRealIP(ParseTrustedProxies("127.0.0.1,::1"))(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = ClientIP(r)
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = remote
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	h.ServeHTTP(httptest.NewRecorder(), req)
	return got
}

func TestTrustedRealIPIgnoresHeadersFromUntrustedPeers(t *testing.T) {
	assert.Equal(t, "203.0.113.9", seenIP("203.0.113.9:5555", map[string]string{"X-Forwarded-For": "1.2.3.4", "X-Real-IP": "5.6.7.8"}))
}

func TestTrustedRealIPUsesRightmostFromTrustedProxy(t *testing.T) {
	// The client forged "1.2.3.4"; the Vite proxy appended the real address.
	assert.Equal(t, "198.51.100.7", seenIP("127.0.0.1:40000", map[string]string{"X-Forwarded-For": "1.2.3.4, 198.51.100.7"}))
	assert.Equal(t, "2001:db8::1", seenIP("[::1]:40000", map[string]string{"X-Forwarded-For": "2001:db8::1"}))
	assert.Equal(t, "127.0.0.1", seenIP("127.0.0.1:40000", nil))
	assert.Equal(t, "127.0.0.1", seenIP("127.0.0.1:40000", map[string]string{"X-Forwarded-For": "garbage"}))
}

func TestLoginLimiterPerAccountAndIP(t *testing.T) {
	l := NewLoginLimiter(15*time.Minute, 3, 5)
	now := time.Now()
	l.now = func() time.Time { return now }

	for i := 0; i < 3; i++ {
		ok, _ := l.Allow("Admin@x", "10.0.0.1")
		assert.True(t, ok)
		l.Failure("admin@x", "10.0.0.1")
	}
	ok, retry := l.Allow("admin@x", "10.0.0.2")
	assert.False(t, ok, "per-account limit holds across IPs")
	assert.InDelta(t, (15 * time.Minute).Seconds(), retry.Seconds(), 1)

	// Other accounts from the same IP still work until the IP limit.
	ok, _ = l.Allow("other@x", "10.0.0.1")
	assert.True(t, ok)
	l.Failure("other@x", "10.0.0.1")
	l.Failure("third@x", "10.0.0.1")
	ok, _ = l.Allow("fourth@x", "10.0.0.1")
	assert.False(t, ok, "per-IP limit")

	// The window slides.
	now = now.Add(16 * time.Minute)
	ok, _ = l.Allow("admin@x", "10.0.0.1")
	assert.True(t, ok)
}

func TestLoginLimiterSuccessResetsAccount(t *testing.T) {
	l := NewLoginLimiter(time.Minute, 2, 100)
	l.Failure("a@x", "ip")
	l.Success("a@x")
	l.Failure("a@x", "ip")
	ok, _ := l.Allow("a@x", "ip")
	assert.True(t, ok)
}
