package api

// en-micro lens: the public search API (/api/lens/v1, see docs/lens-api.md).
// It is a separate surface from the admin API: its own accounts, sessions and
// cookie; no route here can reach /api/v1, and admin credentials mean nothing
// here. Every query is compiled by internal/query into bind parameters.

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/fahrelop/en-micro/internal/analyze/cms"
	"github.com/fahrelop/en-micro/internal/query"
	"github.com/fahrelop/en-micro/internal/store"
)

const lensCookie = "lens_session"

// Plan limits. Anonymous visitors are limited per IP in memory; accounts per
// user, with the daily result quota kept in the database.
type lensPlan struct {
	Name         string `json:"plan"`
	MaxPageSize  int    `json:"max_page_size"`
	MaxResults   int    `json:"max_results"`     // deepest result reachable by paging
	DailyResults int64  `json:"daily_results"`   // 0 = no daily quota
	HourlyCalls  int    `json:"hourly_requests"` // searches, stats and host lookups
}

var (
	planAnonymous = lensPlan{Name: "anonymous", MaxPageSize: 10, MaxResults: 10, HourlyCalls: 30}
	planFree      = lensPlan{Name: "free", MaxPageSize: 100, MaxResults: 1000, DailyResults: 1000, HourlyCalls: 600}
)

func planFor(u *store.LensUser) lensPlan {
	if u == nil {
		return planAnonymous
	}
	return planFree // paid plans come later
}

// countCap bounds totals: counting every match of a broad query over millions
// of rows is the most expensive part of a search.
const countCap = 10000

type lensState struct {
	once     sync.Once
	calls    *loginLimiter // requests per hour, keyed by ip: or user:
	signups  *loginLimiter // signups per IP per hour
	logins   *loginLimiter // failed logins per minute
	pending  pendingLogins // Google/GitHub sign-ins in progress
	ovMu     sync.Mutex
	ovAt     time.Time
	overview store.Overview
}

func (s *Server) lens() *lensState {
	s.lensSt.once.Do(func() {
		s.lensSt.calls = newLoginLimiter(planFree.HourlyCalls, time.Hour)
		s.lensSt.signups = newLoginLimiter(5, time.Hour)
		s.lensSt.logins = newLoginLimiter(5, time.Minute)
	})
	return &s.lensSt
}

func init() {
	// Let users write technology names as well as slugs: app="Open Journal Systems".
	query.TechAliases["wordpress"] = "wordpress"
	for _, k := range cms.Known() {
		name := strings.ToLower(k.Name)
		query.TechAliases[k.Slug] = k.Slug
		query.TechAliases[name] = k.Slug
		if base, extra, ok := strings.Cut(name, " ("); ok { // "magento (adobe commerce)"
			query.TechAliases[base] = k.Slug
			query.TechAliases[strings.TrimSuffix(extra, ")")] = k.Slug
		}
	}
}

func (s *Server) lensRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/lens/v1/overview", s.lensOverview)
	mux.HandleFunc("GET /api/lens/v1/fields", s.lensFields)
	mux.HandleFunc("GET /api/lens/v1/search", s.lensSearch)
	mux.HandleFunc("GET /api/lens/v1/stats", s.lensStats)
	mux.HandleFunc("GET /api/lens/v1/host/{host}", s.lensHost)
	mux.HandleFunc("POST /api/lens/v1/auth/signup", s.lensSignup)
	mux.HandleFunc("POST /api/lens/v1/auth/login", s.lensLogin)
	mux.HandleFunc("POST /api/lens/v1/auth/logout", s.lensLogout)
	mux.HandleFunc("GET /api/lens/v1/auth/me", s.lensMe)
	mux.HandleFunc("POST /api/lens/v1/auth/apikey", s.lensRotateKey)
	mux.HandleFunc("GET /api/lens/v1/auth/providers", s.lensProviders)
	mux.HandleFunc("GET /api/lens/v1/auth/{provider}/start", s.oauthStart)
	mux.HandleFunc("GET /api/lens/v1/auth/{provider}/callback", s.oauthCallback)
	mux.HandleFunc("/api/lens/", func(w http.ResponseWriter, r *http.Request) { writeErr(w, 404, "not_found", "no such route") })
}

// lensIdentity resolves an API key (Authorization: Bearer eml_…) or a session
// cookie. A presented but invalid key is an error, never anonymous access.
func (s *Server) lensIdentity(r *http.Request) (*store.LensUser, bool, error) {
	if tok := bearer(r); tok != "" {
		u, err := s.Store.LensAPIKeyUser(r.Context(), tok)
		if err != nil {
			return nil, true, err
		}
		return &u, true, nil
	}
	if c, err := r.Cookie(lensCookie); err == nil && c.Value != "" {
		if u, err := s.Store.LensSessionUser(r.Context(), c.Value); err == nil {
			return &u, false, nil
		}
	}
	return nil, false, nil
}

// lensAccess checks identity and the hourly request limit. It writes the
// error answer itself and returns ok=false when the request must stop.
func (s *Server) lensAccess(w http.ResponseWriter, r *http.Request) (*store.LensUser, lensPlan, bool) {
	u, _, err := s.lensIdentity(r)
	if err != nil {
		writeErr(w, 401, "unauthorized", "invalid API key")
		return nil, lensPlan{}, false
	}
	p := planFor(u)
	key := "ip:" + s.clientIP(r)
	if u != nil {
		key = "user:" + u.ID
	}
	st := s.lens()
	st.calls.mu.Lock()
	n := len(st.calls.prune(key, st.calls.now()))
	st.calls.mu.Unlock()
	if n >= p.HourlyCalls {
		w.Header().Set("Retry-After", "600")
		msg := "hourly request limit reached"
		if u == nil {
			msg += "; sign up for a free account to search more"
		}
		writeErr(w, 429, "rate_limited", msg)
		return nil, p, false
	}
	st.calls.fail(key) // counts the request
	return u, p, true
}

func (s *Server) lensOverview(w http.ResponseWriter, r *http.Request) {
	st := s.lens()
	st.ovMu.Lock()
	defer st.ovMu.Unlock()
	if time.Since(st.ovAt) > 5*time.Minute {
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		o, err := s.Store.AssetOverview(ctx, 15)
		if err != nil {
			s.fail(w, err)
			return
		}
		st.overview, st.ovAt = o, time.Now()
	}
	w.Header().Set("Cache-Control", "public, max-age=60")
	writeJSON(w, 200, map[string]any{"overview": st.overview, "updated_at": st.ovAt.UTC()})
}

func (s *Server) lensFields(w http.ResponseWriter, r *http.Request) {
	techs := []map[string]string{{"slug": "wordpress", "name": "WordPress"}}
	for _, k := range cms.Known() {
		techs = append(techs, map[string]string{"slug": k.Slug, "name": k.Name})
	}
	fields := []map[string]any{}
	for _, f := range query.Fields() {
		fields = append(fields, map[string]any{"name": f.Name, "help": f.Help, "exact": f.Exact})
	}
	w.Header().Set("Cache-Control", "public, max-age=3600")
	writeJSON(w, 200, map[string]any{"fields": fields, "techs": techs,
		"limits": map[string]any{"anonymous": planAnonymous, "free": planFree, "count_cap": countCap, "query_max_length": query.MaxLen}})
}

func (s *Server) lensQueryErr(w http.ResponseWriter, err error) bool {
	var qe *query.Error
	if errors.As(err, &qe) {
		writeJSON(w, 400, map[string]any{"error": map[string]any{"code": "bad_query", "message": qe.Msg, "pos": qe.Pos}})
		return true
	}
	if errors.Is(err, store.ErrQueryTimeout) {
		writeErr(w, 422, "query_too_broad", "the query took too long; add a filter such as app=, domain= or status_code=")
		return true
	}
	return false
}

func (s *Server) lensSearch(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	u, p, ok := s.lensAccess(w, r)
	if !ok {
		return
	}
	qs := r.URL.Query()
	q := qs.Get("q")
	c, err := query.Compile(q, 1)
	if err != nil {
		s.lensQueryErr(w, err)
		return
	}
	size, _ := strconv.Atoi(qs.Get("size"))
	page, _ := strconv.Atoi(qs.Get("page"))
	size = max(1, min(cmp0(size, 10), p.MaxPageSize))
	page = max(1, page)
	offset := (page - 1) * size
	if offset+size > p.MaxResults {
		msg := "your plan shows the first " + strconv.Itoa(p.MaxResults) + " results of a query"
		if u == nil {
			msg += "; sign up for a free account to see more"
		}
		writeErr(w, 403, "plan_limit", msg)
		return
	}
	if u != nil && p.DailyResults > 0 {
		usage, err := s.Store.GetLensUsage(r.Context(), u.ID)
		if err != nil {
			s.fail(w, err)
			return
		}
		if usage.Results >= p.DailyResults {
			writeErr(w, 429, "quota_exceeded", "daily result quota used up; it resets at 00:00 UTC")
			return
		}
		size = int(min(int64(size), p.DailyResults-usage.Results))
	}
	res, err := s.Store.SearchAssets(r.Context(), c.Where, c.Args, size, offset, countCap)
	if err != nil {
		if !s.lensQueryErr(w, err) {
			s.fail(w, err)
		}
		return
	}
	out := map[string]any{"query": q, "page": page, "size": size, "total": res.Total, "total_capped": res.Capped,
		"items": res.Items, "took_ms": time.Since(start).Milliseconds(), "plan": p}
	if u != nil {
		usage, err := s.Store.AddLensUsage(r.Context(), u.ID, len(res.Items))
		if err != nil {
			s.fail(w, err)
			return
		}
		out["usage"] = usage
	}
	writeJSON(w, 200, out)
}

func cmp0(v, def int) int {
	if v == 0 {
		return def
	}
	return v
}

func (s *Server) lensStats(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.lensAccess(w, r); !ok {
		return
	}
	q := r.URL.Query().Get("q")
	c, err := query.Compile(q, 1)
	if err != nil {
		s.lensQueryErr(w, err)
		return
	}
	f, err := s.Store.AssetFacets(r.Context(), c.Where, c.Args, countCap, 10)
	if err != nil {
		if !s.lensQueryErr(w, err) {
			s.fail(w, err)
		}
		return
	}
	writeJSON(w, 200, map[string]any{"query": q, "facets": f})
}

func (s *Server) lensHost(w http.ResponseWriter, r *http.Request) {
	if _, _, ok := s.lensAccess(w, r); !ok {
		return
	}
	a, err := s.Store.GetAsset(r.Context(), r.PathValue("host"))
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"asset": a})
}

// ---------- accounts ----------

func (s *Server) lensCookieSet(w http.ResponseWriter, tok string, ttl time.Duration) {
	http.SetCookie(w, &http.Cookie{Name: lensCookie, Value: tok, Path: "/", HttpOnly: true, Secure: s.SecureCookie,
		SameSite: http.SameSiteLaxMode, MaxAge: int(ttl.Seconds())})
}

const lensSessionTTL = 30 * 24 * time.Hour

func (s *Server) lensFail(w http.ResponseWriter, err error) {
	if errors.Is(err, store.ErrInvalidInput) {
		writeErr(w, 400, "bad_request", strings.TrimPrefix(err.Error(), store.ErrInvalidInput.Error()+": "))
		return
	}
	if errors.Is(err, store.ErrConflict) {
		writeErr(w, 409, "conflict", strings.TrimPrefix(err.Error(), store.ErrConflict.Error()+": "))
		return
	}
	s.fail(w, err)
}

func (s *Server) lensSignup(w http.ResponseWriter, r *http.Request) {
	if !csrfOK(r) {
		writeErr(w, 403, "forbidden", "sign-up must be a same-site JSON request")
		return
	}
	var in struct{ Email, Password string }
	if err := decode(r, &in); err != nil {
		s.fail(w, err)
		return
	}
	ip := "ip:" + s.clientIP(r)
	st := s.lens()
	if blocked, _ := st.signups.blocked(ip); blocked {
		writeErr(w, 429, "rate_limited", "too many sign-ups from your address; try again later")
		return
	}
	u, err := s.Store.CreateLensUser(r.Context(), in.Email, in.Password)
	if err != nil {
		s.lensFail(w, err)
		return
	}
	st.signups.fail(ip)
	tok, _, err := s.Store.LensLogin(r.Context(), u.Email, in.Password, lensSessionTTL)
	if err != nil {
		s.fail(w, err)
		return
	}
	s.lensCookieSet(w, tok, lensSessionTTL)
	writeJSON(w, 201, map[string]any{"user": u})
}

func (s *Server) lensLogin(w http.ResponseWriter, r *http.Request) {
	if !csrfOK(r) {
		writeErr(w, 403, "forbidden", "login must be a same-site JSON request")
		return
	}
	var in struct{ Email, Password string }
	if err := decode(r, &in); err != nil {
		s.fail(w, err)
		return
	}
	st := s.lens()
	keys := []string{"ip:" + s.clientIP(r), "email:" + strings.ToLower(strings.TrimSpace(in.Email))}
	if blocked, wait := st.logins.blocked(keys...); blocked {
		w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		writeErr(w, 429, "rate_limited", "too many failed logins; try again in a minute")
		return
	}
	tok, u, err := s.Store.LensLogin(r.Context(), in.Email, in.Password, lensSessionTTL)
	if err != nil {
		st.logins.fail(keys...)
		writeErr(w, 401, "unauthorized", "wrong email or password")
		return
	}
	st.logins.reset(keys...)
	s.lensCookieSet(w, tok, lensSessionTTL)
	writeJSON(w, 200, map[string]any{"user": u})
}

func (s *Server) lensLogout(w http.ResponseWriter, r *http.Request) {
	if !csrfOK(r) {
		writeErr(w, 403, "forbidden", "logout must be a same-site request")
		return
	}
	if c, err := r.Cookie(lensCookie); err == nil {
		s.Store.LensLogout(r.Context(), c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: lensCookie, Value: "", Path: "/", MaxAge: -1})
	w.WriteHeader(204)
}

func (s *Server) lensMe(w http.ResponseWriter, r *http.Request) {
	u, _, err := s.lensIdentity(r)
	if err != nil {
		writeErr(w, 401, "unauthorized", "invalid API key")
		return
	}
	if u == nil {
		writeJSON(w, 200, map[string]any{"user": nil, "plan": planAnonymous})
		return
	}
	key, err := s.Store.GetLensAPIKey(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err)
		return
	}
	usage, err := s.Store.GetLensUsage(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err)
		return
	}
	methods, err := s.Store.LensLoginMethods(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"user": u, "plan": planFor(u), "api_key": key, "usage": usage, "login_methods": methods})
}

// lensRotateKey needs the browser session: an API key cannot mint keys.
func (s *Server) lensRotateKey(w http.ResponseWriter, r *http.Request) {
	if !csrfOK(r) {
		writeErr(w, 403, "forbidden", "must be a same-site request")
		return
	}
	u, viaKey, err := s.lensIdentity(r)
	if err != nil || u == nil || viaKey {
		writeErr(w, 401, "unauthorized", "log in to manage your API key")
		return
	}
	key, err := s.Store.RotateLensAPIKey(r.Context(), u.ID)
	if err != nil {
		s.fail(w, err)
		return
	}
	writeJSON(w, 201, map[string]any{"api_key": key, "note": "shown once; store it now"})
}
