package pipeline

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fahrelop/en-micro/internal/analyze"
	"github.com/fahrelop/en-micro/internal/analyze/wordpress"
	"github.com/fahrelop/en-micro/internal/dnsx"
	"github.com/fahrelop/en-micro/internal/fetch"
)

const wpPage = `<html><head><meta name="generator" content="WordPress 6.6.1"><link href="/wp-content/themes/x/s.css"></head><body>hello</body></html>`

func TestPipelineEndToEnd(t *testing.T) {
	var inflight, peak atomic.Int64
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := inflight.Add(1)
		defer inflight.Add(-1)
		for {
			p := peak.Load()
			if n <= p || peak.CompareAndSwap(p, n) {
				break
			}
		}
		time.Sleep(20 * time.Millisecond)
		host := strings.Split(r.Host, ":")[0]
		switch {
		case strings.HasPrefix(host, "wp"):
			fmt.Fprint(w, wpPage)
		case strings.HasPrefix(host, "redir"):
			http.Redirect(w, r, "https://wp-target.test/", http.StatusMovedPermanently)
		default:
			fmt.Fprint(w, "<html><head><title>plain</title></head><body></body></html>")
		}
	})
	tlsSrv := httptest.NewTLSServer(handler)
	defer tlsSrv.Close()
	_, tlsPort, _ := net.SplitHostPort(tlsSrv.Listener.Addr().String())

	shared := []net.IPAddr{{IP: net.ParseIP("10.0.0.1")}}
	static := dnsx.Static{"wp-target.test": shared}
	var hosts []string
	for i := 0; i < 20; i++ {
		for _, prefix := range []string{"wp", "plain", "redir"} {
			h := fmt.Sprintf("%s%d.test", prefix, i)
			static[h] = shared // all on one IP: exercises the per-IP cap
			hosts = append(hosts, h)
		}
		hosts = append(hosts, fmt.Sprintf("dead%d.test", i))
	}
	f := fetch.New(fetch.Config{
		Resolver: static, AllowPrivate: true, Timeout: 5 * time.Second,
		DialOverride: func(_, _ string) string { return "127.0.0.1:" + tlsPort },
		Analyzers:    []analyze.Factory{wordpress.New(wordpress.Options{})},
	})
	p := New(Config{DNSWorkers: 16, HTTPWorkers: 32, PerIPLimit: 3, Resolver: static, Fetcher: f})
	in := make(chan Item)
	out := make(chan Output, 16)
	go func() {
		for _, h := range hosts {
			in <- Item{Host: h}
		}
		close(in)
	}()
	go p.Run(context.Background(), in, out)
	got := map[string]fetch.Result{}
	for r := range out {
		got[r.Host] = r.Result
	}
	if len(got) != len(hosts) {
		t.Fatalf("got %d results, want %d", len(got), len(hosts))
	}
	if peak.Load() > 3 {
		t.Fatalf("per-IP cap exceeded: peak %d", peak.Load())
	}
	if r := got["dead3.test"]; r.Outcome != fetch.OutNXDomain {
		t.Fatalf("dead: %+v", r)
	}
	if r := got["wp3.test"]; r.Outcome != fetch.OutHTTP || r.Findings[0].Verdict != analyze.Verified || r.Findings[0].Version != "6.6.1" {
		t.Fatalf("wp: %+v", r)
	}
	if r := got["wp3.test"]; r.TLS == nil || r.TLS.Valid || r.TLS.Problem != "hostname_mismatch" {
		t.Fatalf("tls info: %+v", r.TLS)
	}
	if r := got["plain3.test"]; r.Findings[0].Verdict != analyze.NoEvidence {
		t.Fatalf("plain: %+v", r)
	}
	if r := got["redir3.test"]; len(r.Redirects) != 1 || r.Findings[0].Verdict != analyze.Probable {
		t.Fatalf("redirect should be cross-host probable: %+v", r)
	}
}

func TestBlocksPrivateAddresses(t *testing.T) {
	static := dnsx.Static{"internal.test": {{IP: net.ParseIP("127.0.0.1")}}}
	f := fetch.New(fetch.Config{Resolver: static, Timeout: time.Second})
	r := f.Fetch(context.Background(), "internal.test")
	if r.Outcome != fetch.OutBlocked {
		t.Fatalf("got %+v", r)
	}
}
