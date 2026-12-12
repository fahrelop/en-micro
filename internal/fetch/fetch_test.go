package fetch

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fahrelop/en-micro/internal/dnsx"
)

// newTestFetcher sends every dial to srv while the fetcher believes it talks to
// the addresses in static. AllowPrivate stays false, so the public-IP checks
// run exactly as on a real scan.
func newTestFetcher(srv *httptest.Server, static dnsx.Static) *Fetcher {
	_, port, _ := net.SplitHostPort(srv.Listener.Addr().String())
	return New(Config{
		Resolver: static, Timeout: 3 * time.Second,
		DialOverride: func(_, _ string) string { return net.JoinHostPort("127.0.0.1", port) },
	})
}

var publicIP = []net.IPAddr{{IP: net.ParseIP("93.184.216.34")}}

// Invariant 5 (R15): a public site that redirects to a metadata or private
// address must not get a request through. The check runs on every redirect hop.
func TestRedirectToNonPublicIsBlocked(t *testing.T) {
	for _, target := range []string{
		"http://169.254.169.254/latest/meta-data/",
		"http://127.0.0.1/",
		"http://[::1]/",
		"http://internal.test/",
		"http://[2002:a9fe:a9fe::1]/", // 6to4 wrapping 169.254.169.254
	} {
		t.Run(target, func(t *testing.T) {
			var leaked atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if strings.HasPrefix(r.Host, "public.test") {
					http.Redirect(w, r, target, http.StatusFound)
					return
				}
				leaked.Add(1)
				w.Write([]byte("secret"))
			}))
			defer srv.Close()
			static := dnsx.Static{
				"public.test":       publicIP,
				"internal.test":     {{IP: net.ParseIP("10.0.0.5")}},
				"169.254.169.254":   {{IP: net.ParseIP("169.254.169.254")}},
				"127.0.0.1":         {{IP: net.ParseIP("127.0.0.1")}},
				"::1":               {{IP: net.ParseIP("::1")}},
				"2002:a9fe:a9fe::1": {{IP: net.ParseIP("2002:a9fe:a9fe::1")}},
			}
			r := newTestFetcher(srv, static).Fetch(context.Background(), "public.test")
			if r.Outcome != OutBlocked {
				t.Fatalf("outcome = %q (status %d, redirects %v), want %q", r.Outcome, r.Status, r.Redirects, OutBlocked)
			}
			if n := leaked.Load(); n != 0 {
				t.Fatalf("%d request(s) reached the non-public target", n)
			}
		})
	}
}

// A name with one public and one private answer is refused as a whole:
// the dialer may pick either address.
func TestMixedAnswerIsBlocked(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("request reached the server: %s", r.Host)
	}))
	defer srv.Close()
	static := dnsx.Static{"mixed.test": {publicIP[0], {IP: net.ParseIP("10.0.0.9")}}}
	r := newTestFetcher(srv, static).Fetch(context.Background(), "mixed.test")
	if r.Outcome != OutBlocked {
		t.Fatalf("outcome = %q, want %q", r.Outcome, OutBlocked)
	}
}

// Redirects to other ports, schemes or URLs with credentials are refused
// before any connection is made.
func TestRedirectToDisallowedURLIsBlocked(t *testing.T) {
	for _, target := range []string{"http://public.test:6379/", "ftp://public.test/", "http://user:pw@public.test/", "file:///etc/passwd"} {
		t.Run(target, func(t *testing.T) {
			var hits atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if hits.Add(1) > 2 { // the HTTPS attempt fails, then one plain-HTTP request
					t.Errorf("unexpected extra request %s", r.URL)
				}
				http.Redirect(w, r, target, http.StatusFound)
			}))
			defer srv.Close()
			r := newTestFetcher(srv, dnsx.Static{"public.test": publicIP}).Fetch(context.Background(), "public.test")
			if r.Outcome != OutBlocked {
				t.Fatalf("outcome = %q, want %q", r.Outcome, OutBlocked)
			}
		})
	}
}

// A public site is fetched normally through the same harness, so the tests
// above fail for the right reason.
func TestPublicSiteIsFetched(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		w.Write([]byte("<html><head><title>ok</title></head><body></body></html>"))
	}))
	defer srv.Close()
	r := newTestFetcher(srv, dnsx.Static{"public.test": publicIP}).Fetch(context.Background(), "public.test")
	if r.Outcome != OutHTTP || r.Status != 200 {
		t.Fatalf("got outcome %q status %d err %q", r.Outcome, r.Status, r.Error)
	}
	if !r.Fallback {
		t.Fatalf("expected HTTPS→HTTP fallback against a plain-HTTP server")
	}
}
