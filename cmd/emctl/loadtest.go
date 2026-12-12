package main

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"math/rand/v2"
	"mime/multipart"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fahrelop/en-micro/internal/analyze"
	"github.com/fahrelop/en-micro/internal/fetch"
	"github.com/fahrelop/en-micro/internal/store"
)

// ---------- admin HTTP client (shared by verify-campaign and loadtest) ----------

type adminClient struct {
	base, key string
	hc        *http.Client
}

func adminFlags(fs *flag.FlagSet) (*string, *string) {
	url := fs.String("url", envOr("EM_URL", "http://127.0.0.1:8080"), "controller base URL (env EM_URL)")
	key := fs.String("key", os.Getenv("EM_ADMIN_API_KEY"), "admin API key (env EM_ADMIN_API_KEY)")
	return url, key
}

func envOr(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}

func newAdmin(url, key string) (*adminClient, error) {
	if key == "" {
		return nil, errors.New("admin API key required (-key or EM_ADMIN_API_KEY)")
	}
	return &adminClient{base: strings.TrimSuffix(url, "/"), key: key, hc: &http.Client{Timeout: 5 * time.Minute}}, nil
}

func (c *adminClient) do(ctx context.Context, method, path, ct string, body io.Reader, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.key)
	if ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	resp, err := c.hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return fmt.Errorf("%s %s: %d %s", method, path, resp.StatusCode, bytes.TrimSpace(data))
	}
	if out != nil && len(data) > 0 {
		return json.Unmarshal(data, out)
	}
	return nil
}

func (c *adminClient) json(ctx context.Context, method, path string, in, out any) error {
	var body io.Reader
	ct := ""
	if in != nil {
		b, _ := json.Marshal(in)
		body, ct = bytes.NewReader(b), "application/json"
	}
	return c.do(ctx, method, "/api/v1"+path, ct, body, out)
}

// ---------- verify-campaign ----------

func verifyCampaign(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("verify-campaign", flag.ExitOnError)
	url, key := adminFlags(fs)
	fs.Parse(args)
	if fs.NArg() != 1 {
		return errors.New("usage: emctl verify-campaign [-url U] [-key K] <campaign id>")
	}
	c, err := newAdmin(*url, *key)
	if err != nil {
		return err
	}
	rec, err := runVerify(ctx, c, fs.Arg(0))
	if err != nil {
		return err
	}
	if !rec.OK {
		return errors.New("verification FAILED")
	}
	return nil
}

func runVerify(ctx context.Context, c *adminClient, id string) (store.Reconciliation, error) {
	var rec store.Reconciliation
	if err := c.json(ctx, "GET", "/campaigns/"+id+"/verify", nil, &rec); err != nil {
		return rec, err
	}
	for _, ch := range rec.Checks {
		v := "PASS"
		if !ch.OK {
			v = "FAIL"
		}
		fmt.Printf("%s  %-28s %s\n", v, ch.Name, ch.Detail)
	}
	fmt.Printf("campaign %s: ok=%v\n", id, rec.OK)
	return rec, nil
}

// ---------- loadtest ----------

// loadtest drives a real controller + PostgreSQL with simulated agents that
// lease blocks and upload synthetic results as fast as allowed, without any
// scanning. It measures what the control plane sustains (target in
// docs/launch-test.md: 20k results/s for 20 min, ingest p95 < 1 s) and ends
// with a verify-campaign reconciliation.
//
// It creates a dataset of synthetic *.loadtest.invalid hosts, a campaign
// and N agents; the agents are revoked at the end. Never run against a
// controller with real agents online: they would lease the same campaign.
func loadtest(ctx context.Context, args []string) error {
	fs := flag.NewFlagSet("loadtest", flag.ExitOnError)
	url, key := adminFlags(fs)
	agents := fs.Int("agents", 16, "simulated agents")
	hosts := fs.Int("hosts", 2_000_000, "synthetic hosts in the dataset")
	dur := fs.Duration("duration", 20*time.Minute, "max run time")
	batch := fs.Int("batch", 500, "results per upload")
	rate := fs.Int("rate", 0, "cap on total results/s (0 = as fast as possible)")
	wp := fs.Float64("wp", 0.05, "fraction of hosts reported as WordPress")
	dsID := fs.String("dataset", "", "reuse an existing dataset id instead of uploading")
	fs.Parse(args)
	c, err := newAdmin(*url, *key)
	if err != nil {
		return err
	}
	run := fmt.Sprintf("lt%d", time.Now().Unix())

	// 1. dataset
	if *dsID == "" {
		fmt.Printf("uploading dataset of %d hosts…\n", *hosts)
		id, err := uploadSynthetic(ctx, c, run, *hosts)
		if err != nil {
			return err
		}
		*dsID = id
	}
	var ds struct {
		ID, Status string
		Error      *string
		Domains    int64 `json:"domains"`
	}
	for {
		if err := c.json(ctx, "GET", "/datasets/"+*dsID, nil, &ds); err != nil {
			return err
		}
		if ds.Status == "ready" {
			break
		}
		if ds.Status == "failed" {
			return fmt.Errorf("dataset import failed: %v", ds.Error)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
	fmt.Printf("dataset %s ready: %d domains\n", ds.ID, ds.Domains)

	// 2. campaign
	var cp store.Campaign
	if err := c.json(ctx, "POST", "/campaigns", map[string]any{"name": "loadtest " + run, "dataset_ids": []string{ds.ID}}, &cp); err != nil {
		return err
	}
	fmt.Printf("campaign %s: %d hosts\n", cp.ID, cp.Total)

	// 3. agents
	type agentCred struct{ id, token string }
	var creds []agentCred
	defer func() {
		for _, a := range creds {
			c.json(context.Background(), "DELETE", "/agents/"+a.id, nil, nil)
		}
		fmt.Printf("revoked %d load-test agents\n", len(creds))
	}()
	for i := 0; i < *agents; i++ {
		var out struct {
			Agent struct{ ID string } `json:"agent"`
			Token string              `json:"token"`
		}
		if err := c.json(ctx, "POST", "/agents", map[string]string{"name": fmt.Sprintf("%s-%02d", run, i)}, &out); err != nil {
			return err
		}
		creds = append(creds, agentCred{out.Agent.ID, out.Token})
	}

	// 4. run
	st := &ltStats{}
	var limiter <-chan time.Time
	if *rate > 0 {
		per := time.Second * time.Duration(*batch) / time.Duration(*rate)
		t := time.NewTicker(per)
		defer t.Stop()
		limiter = t.C
	}
	rctx, cancel := context.WithTimeout(ctx, *dur)
	defer cancel()
	var wg sync.WaitGroup
	start := time.Now()
	for i, a := range creds {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sa := &simAgent{base: c.base, token: a.token, batch: *batch, wp: *wp, st: st, limiter: limiter, rng: rand.New(rand.NewPCG(uint64(i), uint64(start.UnixNano())))}
			sa.run(rctx)
		}()
	}
	done := make(chan struct{})
	go func() {
		t := time.NewTicker(10 * time.Second)
		defer t.Stop()
		last, lastAt := int64(0), start
		for {
			select {
			case <-done:
				return
			case <-t.C:
			}
			n := st.results.Load()
			fmt.Printf("%6.0fs  %8.0f results/s  total %d  %s  409s %d  errors %d\n", time.Since(start).Seconds(),
				float64(n-last)/time.Since(lastAt).Seconds(), n, st.latencies(), st.conflicts.Load(), st.errors.Load())
			last, lastAt = n, time.Now()
			var cur store.Campaign
			if c.json(ctx, "GET", "/campaigns/"+cp.ID, nil, &cur) == nil && cur.Status == "completed" {
				cancel()
			}
		}
	}()
	wg.Wait()
	close(done)
	elapsed := time.Since(start)
	n := st.results.Load()
	fmt.Printf("\n== load test: %d results in %s = %.0f results/s; %s; 409s %d; errors %d\n",
		n, elapsed.Round(time.Second), float64(n)/elapsed.Seconds(), st.overall(), st.conflicts.Load(), st.errors.Load())
	if e := st.lastErr.Load(); e != nil {
		fmt.Println("last error:", *e)
	}

	// 5. reconcile
	c.json(ctx, "GET", "/campaigns/"+cp.ID, nil, &cp)
	if cp.Status != "completed" {
		fmt.Printf("campaign not finished (%d/%d); stopping it\n", cp.Done, cp.Total)
		c.json(ctx, "POST", "/campaigns/"+cp.ID+"/stop", nil, nil)
		for i := 0; i < 60 && cp.Status != "stopped"; i++ {
			time.Sleep(2 * time.Second)
			c.json(ctx, "GET", "/campaigns/"+cp.ID, nil, &cp)
		}
	}
	rec, err := runVerify(ctx, c, cp.ID)
	if err != nil {
		return err
	}
	if !rec.OK || st.errors.Load() > 0 {
		return errors.New("load test FAILED (see checks/errors above)")
	}
	return nil
}

func uploadSynthetic(ctx context.Context, c *adminClient, run string, n int) (string, error) {
	pr, pw := io.Pipe()
	mw := multipart.NewWriter(pw)
	go func() {
		err := func() error {
			if err := mw.WriteField("name", "loadtest "+run); err != nil {
				return err
			}
			part, err := mw.CreateFormFile("file", run+".txt.gz")
			if err != nil {
				return err
			}
			zw := gzip.NewWriter(part)
			bw := bufio.NewWriterSize(zw, 1<<20)
			for i := 0; i < n; i++ {
				fmt.Fprintf(bw, "h%d.%s.loadtest.invalid\n", i, run)
			}
			if err := bw.Flush(); err != nil {
				return err
			}
			if err := zw.Close(); err != nil {
				return err
			}
			return mw.Close()
		}()
		pw.CloseWithError(err)
	}()
	var ds struct{ ID string }
	err := c.do(ctx, "POST", "/api/v1/datasets/upload", mw.FormDataContentType(), pr, &ds)
	return ds.ID, err
}

type ltStats struct {
	results, conflicts, errors atomic.Int64
	lastErr                    atomic.Pointer[string]
	mu                         sync.Mutex
	lat                        []time.Duration // upload latencies since last report
	all                        []time.Duration // every upload latency (summary)
}

func (s *ltStats) observe(d time.Duration) {
	s.mu.Lock()
	s.lat = append(s.lat, d)
	s.all = append(s.all, d)
	s.mu.Unlock()
}

func (s *ltStats) fail(err error) {
	s.errors.Add(1)
	e := err.Error()
	s.lastErr.Store(&e)
}

// latencies reports p50/p95/p99 and resets the window.
func (s *ltStats) latencies() string {
	s.mu.Lock()
	l := s.lat
	s.lat = nil
	s.mu.Unlock()
	return quantiles(l)
}

func (s *ltStats) overall() string {
	s.mu.Lock()
	l := append([]time.Duration(nil), s.all...)
	s.mu.Unlock()
	return quantiles(l)
}

func quantiles(l []time.Duration) string {
	if len(l) == 0 {
		return "upload p50/p95/p99 -"
	}
	sort.Slice(l, func(i, j int) bool { return l[i] < l[j] })
	q := func(p float64) time.Duration { return l[int(p*float64(len(l)-1))].Round(time.Millisecond) }
	return fmt.Sprintf("upload p50/p95/p99 %s/%s/%s", q(0.5), q(0.95), q(0.99))
}

type simAgent struct {
	base, token string
	batch       int
	wp          float64
	st          *ltStats
	limiter     <-chan time.Time
	rng         *rand.Rand
	hc          http.Client

	mu   sync.Mutex
	held map[int64]int // block → generation
}

func (a *simAgent) call(ctx context.Context, path string, in, out any) (int, error) {
	b, _ := json.Marshal(in)
	var zb bytes.Buffer
	zw, _ := gzip.NewWriterLevel(&zb, gzip.BestSpeed)
	zw.Write(b)
	zw.Close()
	req, _ := http.NewRequestWithContext(ctx, "POST", a.base+path, &zb)
	req.Header.Set("Authorization", "Bearer "+a.token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Content-Encoding", "gzip")
	resp, err := a.hc.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return resp.StatusCode, fmt.Errorf("%s: %d %s", path, resp.StatusCode, bytes.TrimSpace(data))
	}
	if out != nil {
		return resp.StatusCode, json.Unmarshal(data, out)
	}
	return resp.StatusCode, nil
}

func (a *simAgent) run(ctx context.Context) {
	a.held = map[int64]int{}
	if _, err := a.call(ctx, "/agent/v1/hello", map[string]any{"version": "loadtest", "hostname": "loadtest", "cpus": 4}, nil); err != nil {
		a.st.fail(err)
		return
	}
	go a.heartbeats(ctx)
	for ctx.Err() == nil {
		var lease struct {
			Blocks       []store.Block `json:"blocks"`
			RetryAfterMS int           `json:"retry_after_ms"`
		}
		if _, err := a.call(ctx, "/agent/v1/lease", map[string]int{"max": 2}, &lease); err != nil {
			if ctx.Err() == nil {
				a.st.fail(err)
				time.Sleep(time.Second)
			}
			continue
		}
		if len(lease.Blocks) == 0 {
			select {
			case <-ctx.Done():
			case <-time.After(time.Duration(max(lease.RetryAfterMS, 500)) * time.Millisecond):
			}
			continue
		}
		for _, b := range lease.Blocks {
			a.mu.Lock()
			a.held[b.ID] = b.Generation
			a.mu.Unlock()
		}
		for _, b := range lease.Blocks {
			a.block(ctx, b)
			a.mu.Lock()
			delete(a.held, b.ID)
			a.mu.Unlock()
		}
	}
}

func (a *simAgent) block(ctx context.Context, b store.Block) {
	for i := 0; i < len(b.Hosts) || i == 0; i += a.batch {
		end := min(i+a.batch, len(b.Hosts))
		if a.limiter != nil {
			select {
			case <-ctx.Done():
				return
			case <-a.limiter:
			}
		}
		rs := make([]fetch.Result, 0, end-i)
		for _, h := range b.Hosts[i:end] {
			rs = append(rs, a.result(h))
		}
		t0 := time.Now()
		code, err := a.call(ctx, "/agent/v1/results", map[string]any{"block_id": b.ID, "generation": b.Generation, "final": end == len(b.Hosts), "results": rs}, nil)
		if code == 409 {
			a.st.conflicts.Add(1)
			return
		}
		if err != nil {
			if ctx.Err() == nil {
				a.st.fail(err)
			}
			return
		}
		a.st.observe(time.Since(t0))
		a.st.results.Add(int64(len(rs)))
		if end == len(b.Hosts) {
			return
		}
	}
}

// result fabricates a plausible result mix: ~45% DNS failures, ~45% HTTP
// responses (wp fraction of all hosts WordPress), ~10% timeouts.
func (a *simAgent) result(host string) fetch.Result {
	now := time.Now().UTC()
	r := a.rng.Float64()
	switch {
	case r < 0.45:
		return fetch.Result{Host: host, Outcome: fetch.OutNXDomain, FetchedAt: now}
	case r < 0.55:
		return fetch.Result{Host: host, Outcome: fetch.OutTimeout, IP: "198.51.100.1", Error: "timeout", FetchedAt: now,
			Timing: fetch.Timings{DNS: 20, Total: 8000}}
	}
	res := fetch.Result{Host: host, Outcome: fetch.OutHTTP, Status: 200, FinalURL: "https://" + host + "/", IP: "198.51.100.1",
		Headers: map[string]string{"Server": "nginx", "Content-Type": "text/html; charset=UTF-8"}, Bytes: 31000, EarlyExit: true,
		TLS:    &fetch.TLSInfo{Valid: true, Version: "TLS 1.3", Subject: host, Issuer: "R11", NotAfter: now.Add(60 * 24 * time.Hour), SANs: 2},
		Timing: fetch.Timings{DNS: 20, Connect: 80, TLS: 120, TTFB: 300, Total: 420}, FetchedAt: now}
	if a.rng.Float64() < a.wp/0.45 {
		res.Findings = []analyze.Finding{{Tech: "wordpress", Category: "cms", Verdict: "verified", Version: "6.7.1", Evidence: []string{"generator meta", "rest link header"},
			Components: []string{"plugin:woocommerce", "theme:astra"}}}
	} else if a.rng.Float64() < 0.15 {
		c := simCMS[a.rng.IntN(len(simCMS))]
		res.Findings = []analyze.Finding{{Tech: "wordpress", Category: "cms", Verdict: "no_evidence", Evidence: []string{}},
			{Tech: c[0], Category: "cms", Verdict: "verified", Version: c[1], Evidence: []string{"generator meta"}}}
	}
	return res
}

// simCMS is the load test's mix of non-WordPress CMS (slug, version).
var simCMS = [][2]string{{"joomla", ""}, {"drupal", "10"}, {"shopify", ""}, {"ojs", "3.3.0.8"}, {"moodle", ""}, {"wix", ""}, {"ghost", "5.82"}, {"prestashop", ""}}

func (a *simAgent) heartbeats(ctx context.Context) {
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		a.mu.Lock()
		leases := make([]store.LeaseRef, 0, len(a.held))
		for id, g := range a.held {
			leases = append(leases, store.LeaseRef{BlockID: id, Generation: g})
		}
		a.mu.Unlock()
		if _, err := a.call(ctx, "/agent/v1/heartbeat", map[string]any{"version": "loadtest", "leases": leases}, nil); err != nil && ctx.Err() == nil {
			a.st.fail(err)
		}
	}
}
