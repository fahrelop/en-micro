package api

import (
	"fmt"
	"io"
	"net/http"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/fahrelop/en-micro/internal/store"
)

// metrics are process-local counters exposed at GET /metrics in the
// Prometheus text format (admin auth: use the EM_ADMIN_API_KEY bearer).
// Alert thresholds are in docs/production-readiness.md.
type metrics struct {
	resultsIngested atomic.Int64 // result rows accepted
	resultBatches   atomic.Int64
	results409      atomic.Int64 // stale uploads (lease lost)
	resultErrors    atomic.Int64 // 4xx/5xx other than 409 on /agent/v1/results
	blocksLeased    atomic.Int64
	leaseRequests   atomic.Int64
	heartbeats      atomic.Int64
	loginFailures   atomic.Int64
	loginLockouts   atomic.Int64
	http5xx         atomic.Int64
	ingest          histogram // seconds per results batch (DB time)
	start           time.Time
}

var ingestBuckets = []float64{0.025, 0.05, 0.1, 0.25, 0.5, 1, 2, 5, 10}

type histogram struct {
	mu     sync.Mutex
	counts [10]int64 // len(ingestBuckets)+1 (+Inf)
	sum    float64
	n      int64
}

func (h *histogram) observe(v float64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	i := sort.SearchFloat64s(ingestBuckets, v)
	h.counts[i]++
	h.sum += v
	h.n++
}

func (h *histogram) write(w io.Writer, name, help string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s histogram\n", name, help, name)
	var cum int64
	for i, b := range ingestBuckets {
		cum += h.counts[i]
		fmt.Fprintf(w, "%s_bucket{le=\"%g\"} %d\n", name, b, cum)
	}
	cum += h.counts[len(ingestBuckets)]
	fmt.Fprintf(w, "%s_bucket{le=\"+Inf\"} %d\n%s_sum %g\n%s_count %d\n", name, cum, name, h.sum, name, h.n)
}

func (s *Server) met() *metrics {
	s.metOnce.Do(func() { s.m = &metrics{start: time.Now()} })
	return s.m
}

func counter(w io.Writer, name, help string, v int64) {
	fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s counter\n%s %d\n", name, help, name, name, v)
}

func gauge(w io.Writer, name, help string, v float64) {
	fmt.Fprintf(w, "# HELP %s %s\n# TYPE %s gauge\n%s %g\n", name, help, name, name, v)
}

func (s *Server) metricsHandler(w http.ResponseWriter, r *http.Request) {
	m := s.met()
	w.Header().Set("Content-Type", "text/plain; version=0.0.4")
	counter(w, "em_results_ingested_total", "Result rows accepted from agents.", m.resultsIngested.Load())
	counter(w, "em_result_batches_total", "Result batches accepted.", m.resultBatches.Load())
	counter(w, "em_result_conflicts_total", "Result batches refused with 409 (lease lost).", m.results409.Load())
	counter(w, "em_result_errors_total", "Result batches refused with another error.", m.resultErrors.Load())
	counter(w, "em_lease_requests_total", "Lease requests.", m.leaseRequests.Load())
	counter(w, "em_blocks_leased_total", "Blocks handed out.", m.blocksLeased.Load())
	counter(w, "em_heartbeats_total", "Agent heartbeats.", m.heartbeats.Load())
	counter(w, "em_login_failures_total", "Failed admin logins.", m.loginFailures.Load())
	counter(w, "em_login_lockouts_total", "Login rate-limit lockouts.", m.loginLockouts.Load())
	counter(w, "em_http_5xx_total", "HTTP responses with status >= 500.", m.http5xx.Load())
	m.ingest.write(w, "em_results_ingest_seconds", "Time to store one results batch.")
	gauge(w, "em_uptime_seconds", "Controller uptime.", time.Since(m.start).Seconds())

	ps := s.Store.Pool.Stat()
	gauge(w, "em_db_pool_acquired", "DB connections in use.", float64(ps.AcquiredConns()))
	gauge(w, "em_db_pool_max", "DB pool size.", float64(ps.MaxConns()))
	gauge(w, "em_db_pool_wait_seconds_total", "Cumulative time waiting for a DB connection.", ps.AcquireDuration().Seconds())

	st, err := s.cachedStats(r)
	if err != nil {
		gauge(w, "em_stats_up", "1 if dashboard stats could be computed.", 0)
		return
	}
	gauge(w, "em_stats_up", "1 if dashboard stats could be computed.", 1)
	gauge(w, "em_hosts_per_second", "Scan rate over the last 5 minutes.", st.HostsPerSecond)
	gauge(w, "em_agents_online", "Agents with a recent heartbeat.", float64(st.Agents["online"]))
	gauge(w, "em_agents_total", "Agents not revoked.", float64(st.Agents["total"]))
	gauge(w, "em_campaigns_running", "Running campaigns.", float64(st.Campaigns["running"]))
	fmt.Fprintf(w, "# HELP em_queue_blocks Blocks of active campaigns by state.\n# TYPE em_queue_blocks gauge\n")
	keys := make([]string, 0, len(st.Queue))
	for k := range st.Queue {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(w, "em_queue_blocks{state=%q} %d\n", k, st.Queue[k])
	}
}

// cachedStats shares one DashboardStats computation between concurrent
// pollers (several UI tabs + metrics scrapes) for 3 s.
func (s *Server) cachedStats(r *http.Request) (store.Stats, error) {
	s.statsMu.Lock()
	defer s.statsMu.Unlock()
	if time.Since(s.statsAt) < 3*time.Second {
		return s.statsVal, nil
	}
	st, err := s.Store.DashboardStats(r.Context())
	if err != nil {
		return st, err
	}
	s.statsVal, s.statsAt = st, time.Now()
	return st, nil
}
