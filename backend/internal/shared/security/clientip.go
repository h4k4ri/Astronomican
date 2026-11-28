package security

import (
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

// TrustedRealIP sets r.RemoteAddr to the client address. X-Forwarded-For and
// X-Real-IP are honoured only when the direct peer is a trusted proxy (by
// default loopback, i.e. the Vite proxy on the same host). Anyone connecting
// straight to the API cannot spoof their address with those headers.
//
// With X-Forwarded-For the rightmost entry is used: it is the one appended by
// the trusted proxy; entries to its left come from the client and are forged
// trivially.
func TrustedRealIP(trusted []*net.IPNet) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			peer := peerIP(r.RemoteAddr)
			if peer != nil && ipInNets(peer, trusted) {
				if ip := forwardedIP(r); ip != nil {
					r.RemoteAddr = net.JoinHostPort(ip.String(), "0")
				}
			}
			next.ServeHTTP(w, r)
		})
	}
}

// ParseTrustedProxies parses a comma-separated list of IPs/CIDRs.
func ParseTrustedProxies(raw string) []*net.IPNet {
	var nets []*net.IPNet
	for _, entry := range strings.Split(raw, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if !strings.Contains(entry, "/") {
			if ip := net.ParseIP(entry); ip != nil && ip.To4() != nil {
				entry += "/32"
			} else {
				entry += "/128"
			}
		}
		if _, n, err := net.ParseCIDR(entry); err == nil {
			nets = append(nets, n)
		}
	}
	return nets
}

// ClientIP returns the host part of r.RemoteAddr (after TrustedRealIP).
func ClientIP(r *http.Request) string {
	if ip := peerIP(r.RemoteAddr); ip != nil {
		return ip.String()
	}
	return r.RemoteAddr
}

func peerIP(remoteAddr string) net.IP {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		host = remoteAddr
	}
	return net.ParseIP(strings.Trim(host, "[]"))
}

func forwardedIP(r *http.Request) net.IP {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		if ip := net.ParseIP(strings.TrimSpace(parts[len(parts)-1])); ip != nil {
			return ip
		}
	}
	if ip := net.ParseIP(strings.TrimSpace(r.Header.Get("X-Real-IP"))); ip != nil {
		return ip
	}
	return nil
}

func ipInNets(ip net.IP, nets []*net.IPNet) bool {
	for _, n := range nets {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// LoginLimiter throttles failed logins per account and per client IP within a
// sliding window. Counting per account cannot be bypassed by changing IPs;
// counting per IP limits spraying many accounts from one address.
type LoginLimiter struct {
	window     time.Duration
	perAccount int
	perIP      int
	now        func() time.Time

	mu       sync.Mutex
	failures map[string][]time.Time
}

func NewLoginLimiter(window time.Duration, perAccount, perIP int) *LoginLimiter {
	return &LoginLimiter{
		window:     window,
		perAccount: perAccount,
		perIP:      perIP,
		now:        time.Now,
		failures:   make(map[string][]time.Time),
	}
}

func accountKey(email string) string { return "a:" + strings.ToLower(strings.TrimSpace(email)) }
func ipKey(ip string) string         { return "i:" + ip }

// Allow reports whether a login attempt may proceed and, if not, how long to
// wait before the oldest failure leaves the window.
func (l *LoginLimiter) Allow(email, ip string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	for key, limit := range map[string]int{accountKey(email): l.perAccount, ipKey(ip): l.perIP} {
		recent := l.prune(key, now)
		if len(recent) >= limit {
			return false, recent[0].Add(l.window).Sub(now)
		}
	}
	return true, 0
}

// Failure records a failed attempt.
func (l *LoginLimiter) Failure(email, ip string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	for _, key := range []string{accountKey(email), ipKey(ip)} {
		l.failures[key] = append(l.prune(key, now), now)
	}
	if len(l.failures) > 50000 {
		for key := range l.failures {
			l.prune(key, now)
		}
	}
}

// Success clears the account's failures (not the IP's).
func (l *LoginLimiter) Success(email string) {
	l.mu.Lock()
	delete(l.failures, accountKey(email))
	l.mu.Unlock()
}

func (l *LoginLimiter) prune(key string, now time.Time) []time.Time {
	list := l.failures[key]
	i := 0
	for i < len(list) && now.Sub(list[i]) >= l.window {
		i++
	}
	list = list[i:]
	if len(list) == 0 {
		delete(l.failures, key)
		return nil
	}
	l.failures[key] = list
	return list
}
