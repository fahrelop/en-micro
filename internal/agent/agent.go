// Package agent is the scan process that runs on each droplet. It leases
// blocks of hosts from the controller, scans them through the two-stage
// pipeline, uploads results in batches, and heartbeats to keep its leases.
package agent

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net/http"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fahrelop/en-micro/internal/analyze"
	"github.com/fahrelop/en-micro/internal/analyze/cms"
	"github.com/fahrelop/en-micro/internal/analyze/wordpress"
	"github.com/fahrelop/en-micro/internal/api"
	"github.com/fahrelop/en-micro/internal/dnsx"
	"github.com/fahrelop/en-micro/internal/fetch"
	"github.com/fahrelop/en-micro/internal/pipeline"
	"github.com/fahrelop/en-micro/internal/store"
)

// Version of the agent.
const Version = "0.1.0"

// ErrUpgrade is returned by Run when the controller serves a newer binary;
// systemd restarts the agent and the pre-start hook installs it.
var ErrUpgrade = errors.New("newer agent binary available")

// Config for an Agent.
type Config struct {
	ControllerURL string
	Token         string
	DNSWorkers    int // 0 = 512 × CPUs (max 8192)
	HTTPWorkers   int // 0 = 192 × CPUs (max 4096)
	BatchSize     int // results per upload; default 500
	MaxBlocks     int // leased blocks in flight; default 32
	Log           *slog.Logger
	// Test hooks.
	Resolver     dnsx.Resolver
	FetchOptions func(*fetch.Config)
}

type block struct {
	ref       store.LeaseRef
	campaign  string
	opts      store.CampaignOptions
	hosts     []string
	fed       int
	done      int
	buf       []fetch.Result
	pending   sync.WaitGroup // in-flight non-final uploads
	cancelled atomic.Bool
	finalSent bool
}

// Agent is one scan process.
type Agent struct {
	cfg    Config
	http   *http.Client
	selfSH string

	mu     sync.Mutex
	blocks map[int64]*block
	order  []int64 // feeding order

	resolver dnsx.Resolver // one cache shared by both pipelines
	pl       *pipeline.Pipeline
	plWP     *pipeline.Pipeline // components variant
	remote   api.AgentConfig
	uploads  chan uploadJob
	done     atomic.Int64
}

type uploadJob struct {
	b       *block
	results []fetch.Result
	final   bool
}

// New creates an Agent.
func New(cfg Config) *Agent {
	if cfg.DNSWorkers <= 0 {
		cfg.DNSWorkers = min(512*runtime.NumCPU(), 8192)
	}
	if cfg.HTTPWorkers <= 0 {
		cfg.HTTPWorkers = min(192*runtime.NumCPU(), 4096)
	}
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = 500
	}
	if cfg.MaxBlocks <= 0 {
		cfg.MaxBlocks = 32
	}
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	return &Agent{cfg: cfg, http: &http.Client{Timeout: 60 * time.Second}, blocks: map[int64]*block{}, uploads: make(chan uploadJob, 256), selfSH: selfSHA()}
}

func selfSHA() string {
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	f, err := os.Open(exe)
	if err != nil {
		return ""
	}
	defer f.Close()
	h := sha256.New()
	io.Copy(h, f)
	return hex.EncodeToString(h.Sum(nil))
}

// call POSTs JSON and decodes the answer. It returns the HTTP status.
func (a *Agent) call(ctx context.Context, method, path string, in, out any) (int, error) {
	var body io.Reader
	gzipped := false
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return 0, err
		}
		// Uploads are DigitalOcean outbound traffic (billed against the
		// bandwidth pool): compress anything non-trivial (~10x for results).
		if len(b) > 1024 {
			var zb bytes.Buffer
			zw, _ := gzip.NewWriterLevel(&zb, gzip.BestSpeed)
			zw.Write(b)
			zw.Close()
			b, gzipped = zb.Bytes(), true
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, a.cfg.ControllerURL+path, body)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Authorization", "Bearer "+a.cfg.Token)
	req.Header.Set("Content-Type", "application/json")
	if gzipped {
		req.Header.Set("Content-Encoding", "gzip")
	}
	resp, err := a.http.Do(req)
	if err != nil {
		return 0, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 300 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return resp.StatusCode, fmt.Errorf("%s: HTTP %d: %s", path, resp.StatusCode, bytes.TrimSpace(msg))
	}
	if out != nil {
		return resp.StatusCode, json.NewDecoder(resp.Body).Decode(out)
	}
	return resp.StatusCode, nil
}

// retry calls fn with jittered exponential backoff until it succeeds, ctx ends,
// or fn reports a permanent failure.
func retry(ctx context.Context, fn func() (permanent bool, err error)) error {
	delay := 500 * time.Millisecond
	for {
		perm, err := fn()
		if err == nil || perm {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(delay + time.Duration(rand.Int64N(int64(delay)))):
		}
		delay = min(delay*2, 30*time.Second)
	}
}

func (a *Agent) newPipeline(components bool) *pipeline.Pipeline {
	resolver := a.resolver
	fc := fetch.Config{
		Resolver: resolver, UserAgent: a.remote.UserAgent,
		Timeout:   time.Duration(a.remote.TimeoutMS) * time.Millisecond,
		MaxBytes:  int64(a.remote.MaxBodyKB) << 10,
		Analyzers: []analyze.Factory{wordpress.New(wordpress.Options{Components: components}), cms.New()},
	}
	if a.cfg.FetchOptions != nil {
		a.cfg.FetchOptions(&fc)
	}
	return pipeline.New(pipeline.Config{DNSWorkers: a.cfg.DNSWorkers, HTTPWorkers: a.cfg.HTTPWorkers, PerIPLimit: a.remote.PerIPLimit, Resolver: resolver, Fetcher: fetch.New(fc)})
}

// Run scans until ctx ends, the token is revoked, or an upgrade is needed.
func (a *Agent) Run(ctx context.Context) error {
	host, _ := os.Hostname()
	var hello struct {
		AgentID string          `json:"agent_id"`
		Config  api.AgentConfig `json:"config"`
	}
	err := retry(ctx, func() (bool, error) {
		st, err := a.call(ctx, http.MethodPost, "/agent/v1/hello", api.HelloRequest{Version: Version, Hostname: host, CPUs: runtime.NumCPU()}, &hello)
		if err != nil {
			a.cfg.Log.Warn("hello failed", "err", err)
		}
		return st == 401, err
	})
	if err != nil {
		return err
	}
	a.remote = hello.Config
	if a.needsUpgrade(a.remote) {
		return ErrUpgrade
	}
	a.cfg.Log.Info("agent started", "id", hello.AgentID, "dns_workers", a.cfg.DNSWorkers, "http_workers", a.cfg.HTTPWorkers, "per_ip", a.remote.PerIPLimit)

	ctx, cancel := context.WithCancelCause(ctx)
	defer cancel(nil)
	// Two pipelines share the process: plugin/theme collection reads whole
	// pages, so campaigns that need it do not slow the fast path.
	a.resolver = a.cfg.Resolver
	if a.resolver == nil {
		a.resolver = dnsx.New(dnsx.Config{Concurrency: a.cfg.DNSWorkers * 2})
	}
	a.pl = a.newPipeline(false)
	a.plWP = a.newPipeline(true)
	var wg sync.WaitGroup
	for _, p := range []*pipeline.Pipeline{a.pl, a.plWP} {
		in := make(chan pipeline.Item, 1024)
		out := make(chan pipeline.Output, 1024)
		feedCh := in
		comps := p == a.plWP
		wg.Add(3)
		go func(p *pipeline.Pipeline) { defer wg.Done(); p.Run(ctx, in, out) }(p)
		go func() { defer wg.Done(); a.feed(ctx, feedCh, comps) }()
		go func() { defer wg.Done(); a.collect(out) }()
	}
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); a.uploader(ctx) }()
	}
	go a.leaseLoop(ctx)
	go func() {
		if err := a.heartbeatLoop(ctx); err != nil {
			cancel(err)
		}
	}()
	<-ctx.Done()
	wg.Wait()
	if c := context.Cause(ctx); c != nil && !errors.Is(c, context.Canceled) {
		return c
	}
	return nil
}

func (a *Agent) needsUpgrade(c api.AgentConfig) bool {
	return c.AgentSHA256 != "" && a.selfSH != "" && c.AgentSHA256 != a.selfSH
}

// unfed counts hosts leased but not yet handed to a pipeline.
func (a *Agent) unfed() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	n := 0
	for _, b := range a.blocks {
		if !b.cancelled.Load() {
			n += len(b.hosts) - b.fed
		}
	}
	return n
}

func (a *Agent) leaseLoop(ctx context.Context) {
	low := a.cfg.DNSWorkers * 2
	for ctx.Err() == nil {
		a.mu.Lock()
		inFlight := len(a.blocks)
		a.mu.Unlock()
		if a.unfed() >= low || inFlight >= a.cfg.MaxBlocks {
			sleep(ctx, 200*time.Millisecond)
			continue
		}
		var out struct {
			Blocks       []store.Block `json:"blocks"`
			RetryAfterMS int           `json:"retry_after_ms"`
		}
		want := min(4, a.cfg.MaxBlocks-inFlight)
		if _, err := a.call(ctx, http.MethodPost, "/agent/v1/lease", map[string]int{"max": want}, &out); err != nil {
			a.cfg.Log.Warn("lease failed", "err", err)
			sleep(ctx, 3*time.Second)
			continue
		}
		if len(out.Blocks) == 0 {
			sleep(ctx, time.Duration(max(out.RetryAfterMS, 1000))*time.Millisecond)
			continue
		}
		a.mu.Lock()
		for _, lb := range out.Blocks {
			b := &block{ref: store.LeaseRef{BlockID: lb.ID, Generation: lb.Generation}, campaign: lb.CampaignID, opts: lb.Options, hosts: lb.Hosts}
			a.blocks[lb.ID] = b
			a.order = append(a.order, lb.ID)
			if len(b.hosts) == 0 { // everything opted out
				b.finalSent = true
				a.mu.Unlock()
				a.uploads <- uploadJob{b: b, final: true}
				a.mu.Lock()
			}
		}
		a.mu.Unlock()
	}
}

// feed hands hosts from leased blocks to one pipeline.
func (a *Agent) feed(ctx context.Context, in chan<- pipeline.Item, components bool) {
	defer close(in)
	for ctx.Err() == nil {
		var b *block
		var h string
		a.mu.Lock()
		for _, id := range a.order {
			cand := a.blocks[id]
			if cand == nil || cand.cancelled.Load() || cand.fed >= len(cand.hosts) || cand.opts.Components != components {
				continue
			}
			b, h = cand, cand.hosts[cand.fed]
			cand.fed++
			break
		}
		a.mu.Unlock()
		if b == nil {
			sleep(ctx, 50*time.Millisecond)
			continue
		}
		select {
		case in <- pipeline.Item{Host: h, Ref: b}:
		case <-ctx.Done():
			return
		}
	}
}

// collect routes results to their blocks and queues uploads.
func (a *Agent) collect(out <-chan pipeline.Output) {
	for o := range out {
		a.done.Add(1)
		b := o.Ref.(*block)
		if b.cancelled.Load() {
			continue
		}
		a.mu.Lock()
		b.done++
		b.buf = append(b.buf, o.Result)
		var job *uploadJob
		switch {
		case b.done >= len(b.hosts) && !b.finalSent:
			b.finalSent = true
			job = &uploadJob{b: b, results: b.buf, final: true}
			b.buf = nil
		case len(b.buf) >= a.cfg.BatchSize:
			b.pending.Add(1)
			job = &uploadJob{b: b, results: b.buf}
			b.buf = nil
		}
		a.mu.Unlock()
		if job != nil {
			a.uploads <- *job
		}
	}
}

func (a *Agent) uploader(ctx context.Context) {
	for {
		var job uploadJob
		select {
		case job = <-a.uploads:
		case <-ctx.Done():
			return
		}
		if job.final {
			job.b.pending.Wait() // final batch goes last
		}
		err := retry(ctx, func() (bool, error) {
			if job.b.cancelled.Load() {
				return true, nil
			}
			st, err := a.call(ctx, http.MethodPost, "/agent/v1/results", api.ResultsRequest{BlockID: job.b.ref.BlockID, Generation: job.b.ref.Generation, Final: job.final, Results: job.results}, nil)
			if st == 409 { // lease lost: someone else owns this block now
				job.b.cancelled.Store(true)
				return true, nil
			}
			if err != nil {
				a.cfg.Log.Warn("upload failed", "block", job.b.ref.BlockID, "err", err)
			}
			return false, err
		})
		if !job.final {
			job.b.pending.Done()
		}
		if job.final || job.b.cancelled.Load() {
			a.drop(job.b.ref.BlockID)
		}
		_ = err
	}
}

func (a *Agent) drop(id int64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if b := a.blocks[id]; b != nil && (b.finalSent || b.cancelled.Load()) {
		a.removeLocked(id)
	}
}

func (a *Agent) removeLocked(id int64) {
	delete(a.blocks, id)
	for i, x := range a.order {
		if x == id {
			a.order = append(a.order[:i], a.order[i+1:]...)
			break
		}
	}
}

func (a *Agent) heartbeatLoop(ctx context.Context) error {
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	sys := newSysStats()
	lastDone, lastAt := int64(0), time.Now()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-t.C:
		}
		a.mu.Lock()
		leases := make([]store.LeaseRef, 0, len(a.blocks))
		for _, b := range a.blocks {
			if !b.cancelled.Load() {
				leases = append(leases, b.ref)
			}
		}
		a.mu.Unlock()
		done := a.done.Load()
		rate := float64(done-lastDone) / time.Since(lastAt).Seconds()
		lastDone, lastAt = done, time.Now()
		cpu, mem, rx, tx := sys.sample()
		req := api.HeartbeatRequest{Version: Version, Leases: leases, Stats: store.AgentStats{
			HostsPerSecond: rate, CPUPercent: cpu, MemPercent: mem, Leased: len(leases), Done: done,
			NetMbps:     map[string]float64{"rx": rx, "tx": tx},
			Concurrency: map[string]int{"dns": a.cfg.DNSWorkers, "http": a.cfg.HTTPWorkers},
		}}
		var resp struct {
			Cancel []int64         `json:"cancel"`
			Config api.AgentConfig `json:"config"`
		}
		st, err := a.call(ctx, http.MethodPost, "/agent/v1/heartbeat", req, &resp)
		if st == 401 {
			return errors.New("agent token revoked")
		}
		if err != nil {
			a.cfg.Log.Warn("heartbeat failed", "err", err)
			continue
		}
		a.mu.Lock()
		for _, id := range resp.Cancel {
			if b := a.blocks[id]; b != nil {
				b.cancelled.Store(true)
				a.removeLocked(id)
			}
		}
		a.mu.Unlock()
		if a.needsUpgrade(resp.Config) {
			return ErrUpgrade
		}
		if resp.Config.UserAgent != a.remote.UserAgent || resp.Config.PerIPLimit != a.remote.PerIPLimit ||
			resp.Config.TimeoutMS != a.remote.TimeoutMS || resp.Config.MaxBodyKB != a.remote.MaxBodyKB {
			return errors.New("scan settings changed; restarting to apply")
		}
		a.cfg.Log.Info("heartbeat", "hosts_per_s", int(rate), "leases", len(leases), "cpu", int(cpu), "rx_mbps", int(rx))
	}
}

func sleep(ctx context.Context, d time.Duration) {
	select {
	case <-ctx.Done():
	case <-time.After(d):
	}
}
