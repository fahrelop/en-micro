package api

import (
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLoginLimiter(t *testing.T) {
	now := time.Unix(1000, 0)
	l := newLoginLimiter(5, time.Minute)
	l.now = func() time.Time { return now }
	keys := []string{"ip:1.2.3.4", "user:admin"}
	for i := 0; i < 4; i++ {
		if l.fail(keys...) {
			t.Fatalf("limit hit too early at %d", i)
		}
	}
	if b, _ := l.blocked(keys...); b {
		t.Fatal("blocked after 4 failures")
	}
	if !l.fail(keys...) {
		t.Fatal("5th failure should report the limit")
	}
	if b, wait := l.blocked("ip:9.9.9.9", "user:admin"); !b || wait <= 0 {
		t.Fatal("per-user limit must apply from any IP")
	}
	now = now.Add(61 * time.Second)
	if b, _ := l.blocked(keys...); b {
		t.Fatal("window should have expired")
	}
	l.fail(keys...)
	l.reset(keys...)
	if len(l.fails) != 0 {
		t.Fatal("reset left entries")
	}
}

func TestCSRF(t *testing.T) {
	cases := []struct {
		method, ct, site, body string
		ok                     bool
	}{
		{"GET", "", "cross-site", "", true},
		{"POST", "application/json", "same-origin", "{}", true},
		{"POST", "application/json; charset=utf-8", "", "{}", true},
		{"POST", "multipart/form-data; boundary=x", "same-site", "x", true},
		{"POST", "", "", "", true}, // bodyless action
		{"DELETE", "", "same-origin", "", true},
		{"POST", "text/plain", "", "{}", false},
		{"POST", "application/x-www-form-urlencoded", "", "a=b", false},
		{"POST", "", "", "{}", false},
		{"POST", "application/json", "cross-site", "{}", false},
	}
	for i, c := range cases {
		r := httptest.NewRequest(c.method, "/api/v1/x", strings.NewReader(c.body))
		if c.ct != "" {
			r.Header.Set("Content-Type", c.ct)
		}
		if c.site != "" {
			r.Header.Set("Sec-Fetch-Site", c.site)
		}
		if got := csrfOK(r); got != c.ok {
			t.Errorf("case %d %+v: got %v", i, c, got)
		}
	}
}

func TestAdminAllowAndClientIP(t *testing.T) {
	p, err := ParseCIDRs(" 10.0.0.0/8, 203.0.113.7 ,2001:db8::/32")
	if err != nil || len(p) != 3 {
		t.Fatalf("parse: %v %v", p, err)
	}
	if _, err := ParseCIDRs("10.0.0.0/99"); err == nil {
		t.Fatal("bad CIDR accepted")
	}
	s := &Server{AdminAllow: p, TrustProxy: true}
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "127.0.0.1:5000"
	// Client spoofs a first XFF entry; the proxy appends the real address.
	r.Header.Set("X-Forwarded-For", "10.1.1.1, 198.51.100.9")
	if got := s.clientIP(r); got != "198.51.100.9" {
		t.Fatalf("clientIP = %s", got)
	}
	if s.adminAllowed(r) {
		t.Fatal("spoofed XFF must not pass the allowlist")
	}
	r.Header.Set("X-Forwarded-For", "203.0.113.7")
	if !s.adminAllowed(r) {
		t.Fatal("allowed address refused")
	}
	if !(&Server{}).adminAllowed(r) {
		t.Fatal("empty allowlist must allow all")
	}
}
