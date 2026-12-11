package api

import (
	"fmt"
	"net/http"
	"net/netip"
	"strings"
	"sync"
	"time"
)

// loginLimiter allows at most `max` failed logins per key in a sliding
// window. Keys are "ip:<addr>" and "user:<name>" so neither a single
// source nor a distributed guess against one account can brute force.
type loginLimiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	fails  map[string][]time.Time
	now    func() time.Time
}

func newLoginLimiter(max int, window time.Duration) *loginLimiter {
	return &loginLimiter{max: max, window: window, fails: map[string][]time.Time{}, now: time.Now}
}

func (l *loginLimiter) prune(k string, now time.Time) []time.Time {
	ts := l.fails[k]
	i := 0
	for i < len(ts) && now.Sub(ts[i]) >= l.window {
		i++
	}
	ts = ts[i:]
	if len(ts) == 0 {
		delete(l.fails, k)
		return nil
	}
	l.fails[k] = ts
	return ts
}

// blocked reports whether any key is over the limit and, if so, how long
// until the oldest failure leaves the window.
func (l *loginLimiter) blocked(keys ...string) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	for _, k := range keys {
		if ts := l.prune(k, now); len(ts) >= l.max {
			return true, l.window - now.Sub(ts[0])
		}
	}
	return false, 0
}

// fail records a failure; it returns true when this failure reached the
// limit for some key (worth one audit entry).
func (l *loginLimiter) fail(keys ...string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	hit := false
	for _, k := range keys {
		ts := append(l.prune(k, now), now)
		l.fails[k] = ts
		if len(ts) == l.max {
			hit = true
		}
	}
	if len(l.fails) > 100000 { // memory guard against address spraying
		for k := range l.fails {
			l.prune(k, now)
		}
	}
	return hit
}

func (l *loginLimiter) reset(keys ...string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, k := range keys {
		delete(l.fails, k)
	}
}

// ParseCIDRs parses a comma-separated allowlist ("" = allow all).
func ParseCIDRs(s string) ([]netip.Prefix, error) {
	var out []netip.Prefix
	for _, f := range strings.Split(s, ",") {
		f = strings.TrimSpace(f)
		if f == "" {
			continue
		}
		if !strings.Contains(f, "/") {
			a, err := netip.ParseAddr(f)
			if err != nil {
				return nil, fmt.Errorf("bad address %q: %w", f, err)
			}
			out = append(out, netip.PrefixFrom(a, a.BitLen()))
			continue
		}
		p, err := netip.ParsePrefix(f)
		if err != nil {
			return nil, fmt.Errorf("bad CIDR %q: %w", f, err)
		}
		out = append(out, p.Masked())
	}
	return out, nil
}

func (s *Server) adminAllowed(r *http.Request) bool {
	if len(s.AdminAllow) == 0 {
		return true
	}
	a, err := netip.ParseAddr(s.clientIP(r))
	if err != nil {
		return false
	}
	a = a.Unmap()
	for _, p := range s.AdminAllow {
		if p.Contains(a) {
			return true
		}
	}
	return false
}

// csrfOK rejects browser cross-site state changes. Cookies are SameSite=Lax
// already; this is defense in depth: the content types an HTML form can
// send without a CORS preflight (text/plain, urlencoded) are refused, and
// so is any request the browser labels cross-site. Multipart is allowed
// (uploads) and is covered by the Sec-Fetch-Site check.
func csrfOK(r *http.Request) bool {
	switch r.Method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return true
	}
	if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
		return false
	}
	ct := strings.ToLower(r.Header.Get("Content-Type"))
	if ct == "" {
		return r.ContentLength <= 0 // bodyless actions (DELETE, pause, logout)
	}
	return strings.HasPrefix(ct, "application/json") || strings.HasPrefix(ct, "multipart/form-data")
}
