// Package pipeline is the two-stage scan engine used by the agent and by
// `emctl bench`:
//
//	hosts ─► DNS stage (many cheap workers) ─► HTTP stage (fewer, costly workers) ─► results
//
// Dead names (most of any large domain list) never occupy an HTTP worker, and a
// per-IP cap keeps shared-hosting servers from being hammered by parallel
// requests to their many domains.
package pipeline

import (
	"context"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fahrelop/en-micro/internal/dnsx"
	"github.com/fahrelop/en-micro/internal/fetch"
)

// Config for a Pipeline.
type Config struct {
	DNSWorkers  int // default 1024
	HTTPWorkers int // default 512
	PerIPLimit  int // concurrent requests per destination IP; default 4
	Resolver    dnsx.Resolver
	Fetcher     *fetch.Fetcher
}

// Stats are live counters, safe to read while running.
type Stats struct {
	In, Done, Resolved, HTTP, Deferred atomic.Int64
	Outcomes                           sync.Map // outcome -> *atomic.Int64
	Bytes                              atomic.Int64
}

func (s *Stats) count(outcome string) {
	v, _ := s.Outcomes.LoadOrStore(outcome, new(atomic.Int64))
	v.(*atomic.Int64).Add(1)
}

// OutcomeCounts snapshots outcome counters.
func (s *Stats) OutcomeCounts() map[string]int64 {
	out := map[string]int64{}
	s.Outcomes.Range(func(k, v any) bool { out[k.(string)] = v.(*atomic.Int64).Load(); return true })
	return out
}

// Pipeline runs scans.
type Pipeline struct {
	cfg   Config
	limit *ipLimiter
	Stats Stats
}

// New creates a Pipeline.
func New(cfg Config) *Pipeline {
	if cfg.DNSWorkers <= 0 {
		cfg.DNSWorkers = 1024
	}
	if cfg.HTTPWorkers <= 0 {
		cfg.HTTPWorkers = 512
	}
	if cfg.PerIPLimit <= 0 {
		cfg.PerIPLimit = 4
	}
	return &Pipeline{cfg: cfg, limit: newIPLimiter(cfg.PerIPLimit)}
}

// Item is one host to scan; Ref is carried through to the Output untouched
// (the agent uses it to route results back to their work block).
type Item struct {
	Host string
	Ref  any
}

// Output is a finished scan.
type Output struct {
	Ref any
	fetch.Result
}

type resolved struct {
	Item
	ipKey string
	dnsMS float64
}

// Run consumes hosts until in is closed (or ctx ends) and closes out when all
// results have been emitted.
func (p *Pipeline) Run(ctx context.Context, in <-chan Item, out chan<- Output) {
	ready := make(chan resolved, p.cfg.HTTPWorkers*2)
	emit := func(ref any, r fetch.Result) {
		p.Stats.Done.Add(1)
		p.Stats.Bytes.Add(r.Bytes)
		p.Stats.count(r.Outcome)
		out <- Output{Ref: ref, Result: r}
	}

	var dnsWG sync.WaitGroup
	for i := 0; i < p.cfg.DNSWorkers; i++ {
		dnsWG.Add(1)
		go func() {
			defer dnsWG.Done()
			for item := range in {
				host := item.Host
				p.Stats.In.Add(1)
				start := time.Now()
				lctx, cancel := context.WithTimeout(ctx, 3*time.Second)
				ips, err := p.cfg.Resolver.Lookup(lctx, host)
				cancel()
				dms := float64(time.Since(start).Microseconds()) / 1000
				if err != nil {
					r := fetch.Result{Host: host, Outcome: fetch.Classify(err), FetchedAt: start.UTC()}
					r.Timing.DNS, r.Timing.Total = dms, dms
					emit(item.Ref, r)
					continue
				}
				p.Stats.Resolved.Add(1)
				key := ""
				if c := fetch.DialCandidates(ips); len(c) > 0 {
					key = c[0].IP.String()
				}
				select {
				case ready <- resolved{Item: item, ipKey: key, dnsMS: dms}:
				case <-ctx.Done():
					return
				}
			}
		}()
	}
	go func() { dnsWG.Wait(); close(ready) }()

	var httpWG sync.WaitGroup
	for i := 0; i < p.cfg.HTTPWorkers; i++ {
		httpWG.Add(1)
		go func() {
			defer httpWG.Done()
			p.httpWorker(ctx, ready, emit)
		}()
	}
	httpWG.Wait()
	close(out)
}

// httpWorker fetches resolved hosts. When a host's IP is at its cap the item
// goes to a small local backlog and the worker takes other work instead of
// blocking, so one busy shared-hosting IP cannot stall the fleet.
func (p *Pipeline) httpWorker(ctx context.Context, ready <-chan resolved, emit func(any, fetch.Result)) {
	const backlogCap = 8
	var backlog []resolved
	do := func(item resolved, release func()) {
		defer release()
		p.Stats.HTTP.Add(1)
		r := p.cfg.Fetcher.Fetch(ctx, item.Host)
		r.Timing.DNS = item.dnsMS
		r.Timing.Total += item.dnsMS
		emit(item.Ref, r)
	}
	tryBacklog := func() bool {
		for i, item := range backlog {
			if rel, ok := p.limit.tryAcquire(item.ipKey); ok {
				backlog = append(backlog[:i], backlog[i+1:]...)
				do(item, rel)
				return true
			}
		}
		return false
	}
	for {
		if len(backlog) > 0 && tryBacklog() {
			continue
		}
		var item resolved
		var ok bool
		if len(backlog) >= backlogCap {
			// Backlog full: wait for the oldest item's IP.
			item, backlog = backlog[0], backlog[1:]
			rel, err := p.limit.acquire(ctx, item.ipKey)
			if err != nil {
				return
			}
			do(item, rel)
			continue
		}
		if len(backlog) > 0 {
			select {
			case item, ok = <-ready:
			case <-time.After(20 * time.Millisecond):
				continue
			case <-ctx.Done():
				return
			}
		} else {
			select {
			case item, ok = <-ready:
			case <-ctx.Done():
				return
			}
		}
		if !ok {
			// Input finished: drain the backlog, waiting as needed.
			for _, it := range backlog {
				rel, err := p.limit.acquire(ctx, it.ipKey)
				if err != nil {
					return
				}
				do(it, rel)
			}
			return
		}
		if rel, ok := p.limit.tryAcquire(item.ipKey); ok {
			do(item, rel)
		} else {
			p.Stats.Deferred.Add(1)
			backlog = append(backlog, item)
		}
	}
}

// ipLimiter caps concurrent requests per destination IP.
type ipLimiter struct {
	max int
	mu  sync.Mutex
	m   map[string]*ipSlot
}

type ipSlot struct {
	sem  chan struct{}
	refs int
}

func newIPLimiter(max int) *ipLimiter { return &ipLimiter{max: max, m: map[string]*ipSlot{}} }

func (l *ipLimiter) ref(ip string) *ipSlot {
	l.mu.Lock()
	defer l.mu.Unlock()
	s := l.m[ip]
	if s == nil {
		s = &ipSlot{sem: make(chan struct{}, l.max)}
		l.m[ip] = s
	}
	s.refs++
	return s
}

func (l *ipLimiter) unref(ip string, s *ipSlot) {
	l.mu.Lock()
	s.refs--
	if s.refs == 0 {
		delete(l.m, ip)
	}
	l.mu.Unlock()
}

func (l *ipLimiter) tryAcquire(ip string) (func(), bool) {
	if ip == "" || net.ParseIP(ip) == nil {
		return func() {}, true
	}
	s := l.ref(ip)
	select {
	case s.sem <- struct{}{}:
		return func() { <-s.sem; l.unref(ip, s) }, true
	default:
		l.unref(ip, s)
		return nil, false
	}
}

func (l *ipLimiter) acquire(ctx context.Context, ip string) (func(), error) {
	if ip == "" || net.ParseIP(ip) == nil {
		return func() {}, nil
	}
	s := l.ref(ip)
	select {
	case s.sem <- struct{}{}:
		return func() { <-s.sem; l.unref(ip, s) }, nil
	case <-ctx.Done():
		l.unref(ip, s)
		return nil, ctx.Err()
	}
}
