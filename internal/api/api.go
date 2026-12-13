// Package api serves the admin API (/api/v1, see docs/api.md) and the agent
// protocol (/agent/v1).
package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/fahrelop/en-micro/internal/blob"
	"github.com/fahrelop/en-micro/internal/dataset"
	"github.com/fahrelop/en-micro/internal/export"
	"github.com/fahrelop/en-micro/internal/fleet"
	"github.com/fahrelop/en-micro/internal/fleet/do"
	"github.com/fahrelop/en-micro/internal/store"
)

// Version of the controller.
const Version = "0.1.0"

// Server holds dependencies.
type Server struct {
	Store        *store.Store
	Blob         blob.Store
	Importer     *dataset.Importer
	Exporter     *export.Exporter
	Fleet        *fleet.Manager
	AdminAPIKey  string        // optional bearer key for scripts
	AgentBinary  string        // path of the agent binary served to droplets
	AgentSHA     func() string // its checksum
	TrustProxy   bool          // honor X-Forwarded-For for agent IPs
	SecureCookie bool
	AdminAllow   []netip.Prefix            // optional source allowlist for /api/v1 (EM_ADMIN_ALLOW_CIDRS)
	LensURL      string                    // public site URL (EM_LENS_URL); sign-in callbacks are built from it
	OAuth        map[string]*OAuthProvider // configured sign-in providers by name (google, github)
	loginOnce    sync.Once
	logins       *loginLimiter
	metOnce      sync.Once
	m            *metrics
	statsMu      sync.Mutex
	statsAt      time.Time
	statsVal     store.Stats
	lensSt       lensState
	Log          *slog.Logger
	// BG is the context for background jobs (imports, exports).
	BG context.Context
}

type ctxKey int

const actorKey ctxKey = 1

func actor(r *http.Request) string {
	if a, ok := r.Context().Value(actorKey).(string); ok {
		return a
	}
	return "unknown"
}

// Handler returns the full HTTP handler.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	admin := func(pattern string, h http.HandlerFunc) { mux.Handle(pattern, s.requireAdmin(h)) }
	agent := func(pattern string, h agentHandler) { mux.Handle(pattern, s.requireAgent(h)) }

	mux.HandleFunc("GET /api/v1/health", s.health)
	s.lensRoutes(mux) // public search API: no admin auth, no admin CIDR rule
	mux.HandleFunc("POST /api/v1/auth/login", s.login)
	admin("POST /api/v1/auth/logout", s.logout)
	admin("GET /api/v1/auth/me", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 200, map[string]any{"user": map[string]string{"username": actor(r)}})
	})
	admin("GET /api/v1/stats", s.stats)
	admin("GET /metrics", s.metricsHandler)

	admin("GET /api/v1/datasets", s.listDatasets)
	admin("GET /api/v1/datasets/s3", s.listS3)
	admin("GET /api/v1/datasets/{id}", s.getDataset)
	admin("GET /api/v1/datasets/{id}/sample", s.sampleDataset)
	admin("DELETE /api/v1/datasets/{id}", s.deleteDataset)
	admin("POST /api/v1/datasets/preview", s.previewDataset)
	admin("POST /api/v1/datasets/upload", s.uploadDataset)
	admin("POST /api/v1/datasets/import-s3", s.importS3)
	admin("POST /api/v1/datasets/import-url", s.importURL)

	admin("GET /api/v1/campaigns", s.listCampaigns)
	admin("POST /api/v1/campaigns", s.createCampaign)
	admin("GET /api/v1/campaigns/{id}", s.getCampaign)
	admin("POST /api/v1/campaigns/{id}/{action}", s.campaignAction)
	admin("GET /api/v1/campaigns/{id}/timeseries", s.timeseries)
	admin("GET /api/v1/campaigns/{id}/verify", s.verifyCampaign)

	admin("GET /api/v1/results", s.listResults)
	admin("GET /api/v1/wordpress", s.listWordPress)
	admin("GET /api/v1/wordpress/summary", s.wpSummary)
	admin("GET /api/v1/wordpress/export.csv", s.wpCSV)

	admin("GET /api/v1/exports", s.listExports)
	admin("POST /api/v1/exports", s.createExport)
	admin("GET /api/v1/exports/{id}", s.getExport)

	admin("GET /api/v1/agents", s.listAgents)
	admin("POST /api/v1/agents", s.createAgent)
	admin("DELETE /api/v1/agents/{id}", s.deleteAgent)

	admin("GET /api/v1/fleet", s.fleetStatus)
	admin("GET /api/v1/fleet/options", s.fleetOptions)
	admin("POST /api/v1/fleet/droplets", s.fleetCreate)
	admin("DELETE /api/v1/fleet/droplets/{id}", s.fleetDelete)
	admin("POST /api/v1/fleet/droplets/{id}/actions", s.fleetAction)
	admin("POST /api/v1/fleet/scale", s.fleetScale)
	admin("PUT /api/v1/fleet/settings", s.fleetSettings)
	admin("PUT /api/v1/fleet/token", s.fleetToken)

	admin("GET /api/v1/settings", s.getSettings)
	admin("PUT /api/v1/settings", s.putSettings)
	admin("GET /api/v1/optout", s.listOptOut)
	admin("POST /api/v1/optout", s.addOptOut)
	admin("DELETE /api/v1/optout/{id}", s.deleteOptOut)
	admin("GET /api/v1/audit", s.listAudit)

	agent("POST /agent/v1/hello", s.agentHello)
	agent("POST /agent/v1/lease", s.agentLease)
	agent("POST /agent/v1/results", s.agentResults)
	agent("POST /agent/v1/heartbeat", s.agentHeartbeat)
	agent("GET /agent/v1/binary", s.agentBinary)
	agent("GET /agent/v1/binary.sha256", func(w http.ResponseWriter, r *http.Request, _ string) {
		w.Header().Set("Content-Type", "text/plain")
		fmt.Fprint(w, s.AgentSHA())
	})

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) { writeErr(w, 404, "not_found", "no such route") })
	return s.logRequests(mux)
}

// ---------- helpers ----------

type apiError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]apiError{"error": {Code: code, Message: msg}})
}

// fail maps errors to HTTP answers.
func (s *Server) fail(w http.ResponseWriter, err error) {
	var doErr *do.APIError
	switch {
	case errors.Is(err, store.ErrNotFound), errors.Is(err, blob.ErrNotFound):
		writeErr(w, 404, "not_found", err.Error())
	case errors.Is(err, store.ErrConflict):
		writeErr(w, 409, "conflict", err.Error())
	case errors.Is(err, fleet.ErrBudget):
		writeErr(w, 409, "budget_exceeded", err.Error())
	case errors.Is(err, fleet.ErrLimit):
		writeErr(w, 409, "droplet_limit", err.Error())
	case errors.Is(err, fleet.ErrNotConfigured), errors.Is(err, fleet.ErrSetup):
		writeErr(w, 409, "conflict", err.Error())
	case errors.Is(err, fleet.ErrInvalid):
		writeErr(w, 400, "bad_request", err.Error())
	case errors.As(err, &doErr):
		writeErr(w, 502, "unavailable", doErr.Error())
	case errors.Is(err, errBadRequest):
		writeErr(w, 400, "bad_request", err.Error())
	default:
		s.Log.Error("request failed", "err", err)
		writeErr(w, 500, "internal", "internal error")
	}
}

var errBadRequest = errors.New("bad request")

func badRequest(format string, a ...any) error {
	return fmt.Errorf("%w: %s", errBadRequest, fmt.Sprintf(format, a...))
}

func decode(r *http.Request, v any) error {
	dec := json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20))
	if err := dec.Decode(v); err != nil {
		return badRequest("invalid JSON body: %v", err)
	}
	return nil
}

func limit(r *http.Request) int {
	n, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil || n <= 0 {
		return 50
	}
	return min(n, 500)
}

func page[T any](items []T, next string) map[string]any {
	if items == nil {
		items = []T{}
	}
	var nc any
	if next != "" {
		nc = next
	}
	return map[string]any{"items": items, "next_cursor": nc}
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) { r.status = code; r.ResponseWriter.WriteHeader(code) }
func (r *statusRecorder) Flush() {
	if f, ok := r.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: 200}
		next.ServeHTTP(rec, r)
		if rec.status >= 500 {
			s.met().http5xx.Add(1)
		}
		if strings.HasPrefix(r.URL.Path, "/agent/") && rec.status < 400 {
			return // agents are chatty
		}
		s.Log.Info("http", "method", r.Method, "path", r.URL.Path, "status", rec.status, "ms", time.Since(start).Milliseconds())
	})
}

func (s *Server) clientIP(r *http.Request) string {
	if s.TrustProxy {
		// The last hop is the one our own proxy (Caddy/ALB) appended; earlier
		// entries are client-controlled and must not be trusted.
		if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
			parts := strings.Split(xff, ",")
			return strings.TrimSpace(parts[len(parts)-1])
		}
	}
	host, _, _ := net.SplitHostPort(r.RemoteAddr)
	return host
}

// ---------- auth ----------

const cookieName = "em_session"

func bearer(r *http.Request) string {
	if h := r.Header.Get("Authorization"); strings.HasPrefix(h, "Bearer ") {
		return strings.TrimSpace(h[7:])
	}
	return ""
}

func (s *Server) requireAdmin(h http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.adminAllowed(r) {
			writeErr(w, 403, "forbidden", "source address not allowed")
			return
		}
		user := ""
		if tok := bearer(r); tok != "" && s.AdminAPIKey != "" && subtleEq(tok, s.AdminAPIKey) {
			user = "api-key"
		} else if c, err := r.Cookie(cookieName); err == nil {
			if u, err := s.Store.SessionUser(r.Context(), c.Value); err == nil {
				user = u
			}
		}
		if user == "" {
			writeErr(w, 401, "unauthorized", "login required")
			return
		}
		if user != "api-key" && !csrfOK(r) {
			writeErr(w, 403, "forbidden", "state-changing requests must be same-site JSON or multipart")
			return
		}
		h(w, r.WithContext(context.WithValue(r.Context(), actorKey, user)))
	})
}

func (s *Server) health(w http.ResponseWriter, r *http.Request) {
	out := map[string]string{"status": "ok", "version": Version, "db": "ok", "s3": "ok"}
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if err := s.Store.Pool.Ping(ctx); err != nil {
		out["db"], out["status"] = "error", "degraded"
	}
	if _, _, err := s.Blob.List(ctx, blob.DatasetPrefix, "", 1); err != nil {
		out["s3"], out["status"] = "error", "degraded"
	}
	writeJSON(w, 200, out)
}

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	if !s.adminAllowed(r) {
		writeErr(w, 403, "forbidden", "source address not allowed")
		return
	}
	if !csrfOK(r) {
		writeErr(w, 403, "forbidden", "login must be a same-site JSON request")
		return
	}
	var in struct{ Username, Password string }
	if err := decode(r, &in); err != nil {
		s.fail(w, err)
		return
	}
	s.loginOnce.Do(func() {
		if s.logins == nil {
			s.logins = newLoginLimiter(5, time.Minute)
		}
	})
	ip := s.clientIP(r)
	keys := []string{"ip:" + ip, "user:" + strings.ToLower(in.Username)}
	if blocked, wait := s.logins.blocked(keys...); blocked {
		w.Header().Set("Retry-After", fmt.Sprint(int(wait.Seconds())+1))
		writeErr(w, 429, "rate_limited", "too many failed logins; try again later")
		return
	}
	tok, err := s.Store.Login(r.Context(), in.Username, in.Password, 7*24*time.Hour)
	if err != nil {
		s.met().loginFailures.Add(1)
		if s.logins.fail(keys...) {
			s.met().loginLockouts.Add(1)
			s.Store.Audit(r.Context(), in.Username, "auth.lockout", "", map[string]string{"ip": ip})
			s.Log.Warn("login lockout", "user", in.Username, "ip", ip)
		}
		time.Sleep(300 * time.Millisecond) // slow down guessing
		writeErr(w, 401, "unauthorized", "invalid username or password")
		return
	}
	s.logins.reset(keys...)
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: tok, Path: "/", HttpOnly: true, Secure: s.SecureCookie, SameSite: http.SameSiteLaxMode, MaxAge: 7 * 24 * 3600})
	s.Store.Audit(r.Context(), in.Username, "auth.login", "", map[string]string{"ip": s.clientIP(r)})
	writeJSON(w, 200, map[string]any{"user": map[string]string{"username": in.Username}})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		s.Store.Logout(r.Context(), c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1})
	w.WriteHeader(204)
}

func (s *Server) stats(w http.ResponseWriter, r *http.Request) {
	st, err := s.cachedStats(r)
	if err != nil {
		s.fail(w, err)
		return
	}
	out := map[string]any{}
	raw, _ := json.Marshal(st)
	json.Unmarshal(raw, &out)
	fleetInfo := map[string]any{"droplets": 0, "hourly_cost_usd": 0, "month_to_date_usd": nil}
	if s.Fleet != nil {
		if v, err := s.Fleet.Status(r.Context()); err == nil && v.Configured {
			fleetInfo = map[string]any{"droplets": len(v.Droplets), "hourly_cost_usd": v.Cost.HourlyUSD, "month_to_date_usd": v.Cost.MonthToDateUSD}
		}
	}
	out["fleet"] = fleetInfo
	writeJSON(w, 200, out)
}
