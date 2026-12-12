package api_test

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/fahrelop/en-micro/internal/analyze"
	"github.com/fahrelop/en-micro/internal/api"
	"github.com/fahrelop/en-micro/internal/fetch"
	"github.com/fahrelop/en-micro/internal/query"
	"github.com/fahrelop/en-micro/internal/store"
)

// seedAssets scans a small dataset through the store so the assets index holds
// 25 Joomla sites, 5 WordPress sites, 5 plain sites and one odd Apache site.
func seedAssets(t *testing.T, st *store.Store) {
	t.Helper()
	ctx := context.Background()
	var hosts []string
	var res []fetch.Result
	now := time.Now().UTC()
	add := func(h string, r fetch.Result) {
		hosts = append(hosts, h)
		r.Host, r.Outcome, r.FetchedAt = h, fetch.OutHTTP, now
		if r.Status == 0 {
			r.Status = 200
		}
		if r.Headers == nil {
			r.Headers = map[string]string{"Server": "nginx/1.24.0"}
		}
		r.IP, r.FinalURL = "93.184.216.34", "https://"+h+"/"
		r.TLS = &fetch.TLSInfo{Valid: true, Issuer: "R11", Subject: h}
		res = append(res, r)
	}
	for i := 1; i <= 25; i++ {
		add(fmt.Sprintf("joomla%d.ac.id", i), fetch.Result{Findings: []analyze.Finding{{Tech: "joomla", Category: "cms", Verdict: analyze.Verified, Version: "4.4"}}})
	}
	for i := 1; i <= 5; i++ {
		add(fmt.Sprintf("wp%d.org", i), fetch.Result{Findings: []analyze.Finding{{Tech: "wordpress", Category: "cms", Verdict: analyze.Verified, Version: "6.6.2", Components: []string{"plugin:woocommerce"}}}})
		add(fmt.Sprintf("plain%d.org", i), fetch.Result{})
	}
	add("odd.go.id", fetch.Result{Status: 404, Headers: map[string]string{"Server": "Apache", "X-Powered-By": "PHP/7.4"},
		Findings: []analyze.Finding{{Tech: "ojs", Category: "cms", Verdict: analyze.Verified, Version: "3.3.0.8"}}})
	hosts = append(hosts, "dead.org")
	res = append(res, fetch.Result{Host: "dead.org", Outcome: fetch.OutNXDomain, FetchedAt: now})

	ds, _ := st.CreateDataset(ctx, "seed", "upload", nil)
	i := 0
	st.LoadDomains(ctx, ds.ID, func() (string, bool) {
		if i == len(hosts) {
			return "", false
		}
		i++
		return hosts[i-1], true
	})
	st.DatasetStored(ctx, ds.ID, int64(len(hosts)), 0, 0, 1, "x", "y")
	if _, err := st.CreateCampaign(ctx, "seed", []string{ds.ID}, store.CampaignOptions{}); err != nil {
		t.Fatal(err)
	}
	ag, _, _ := st.CreateAgent(ctx, "seed", nil)
	b, err := st.LeaseBlocks(ctx, ag.ID, 1)
	if err != nil || len(b) != 1 {
		t.Fatalf("lease %v %v", b, err)
	}
	if err := st.SubmitResults(ctx, ag.ID, store.LeaseRef{BlockID: b[0].ID, Generation: b[0].Generation}, res, true); err != nil {
		t.Fatal(err)
	}
}

type lensT struct {
	t    *testing.T
	base string
	st   *store.Store
}

func newLens(t *testing.T, mod func(*api.Server)) *lensT {
	st := testStore(t)
	seedAssets(t, st)
	srv := &api.Server{Store: st, Log: slog.New(slog.NewTextHandler(io.Discard, nil)), AdminAPIKey: testKey}
	if mod != nil {
		mod(srv)
	}
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	return &lensT{t: t, base: ts.URL, st: st}
}

// client returns a cookie-keeping client; key, when set, is sent as a bearer API key.
func (l *lensT) client(key string) *client {
	jar, _ := cookiejar.New(nil)
	hc := &http.Client{Jar: jar}
	if key != "" {
		hc.Transport = bearerRT{key}
	}
	return &client{t: l.t, base: l.base, http: hc}
}

type searchOut struct {
	Total       int64            `json:"total"`
	TotalCapped bool             `json:"total_capped"`
	Size        int              `json:"size"`
	Items       []store.Asset    `json:"items"`
	Plan        map[string]any   `json:"plan"`
	Usage       *store.LensUsage `json:"usage"`
	Error       struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Pos     *int   `json:"pos"`
	} `json:"error"`
}

func search(q string, extra ...string) string {
	return "/api/lens/v1/search?q=" + url.QueryEscape(q) + strings.Join(extra, "")
}

func TestLensSearchAnonymous(t *testing.T) {
	// The admin API is restricted to an office range: the public API must not care.
	l := newLens(t, func(s *api.Server) { s.AdminAllow = []netip.Prefix{netip.MustParsePrefix("203.0.113.0/24")} })
	c := l.client("")
	if code := c.do("GET", "/api/v1/stats", nil, nil); code != 403 {
		t.Fatalf("admin API from outside the allowlist: %d", code)
	}
	var out searchOut
	if code := c.do("GET", search(`app="joomla"`), nil, &out); code != 200 || out.Total != 25 || len(out.Items) != 10 || out.Plan["plan"] != "anonymous" {
		t.Fatalf("anon joomla: %d total=%d items=%d plan=%v", code, out.Total, len(out.Items), out.Plan)
	}
	out = searchOut{}
	if code := c.do("GET", search(`app="joomla"`, "&page=2"), nil, &out); code != 403 || out.Error.Code != "plan_limit" {
		t.Fatalf("anon page 2: %d %+v", code, out.Error)
	}
	out = searchOut{}
	if code := c.do("GET", search(`app="joomla" &&`), nil, &out); code != 400 || out.Error.Code != "bad_query" || out.Error.Pos == nil || *out.Error.Pos != 15 {
		t.Fatalf("bad query: %d %+v", code, out.Error)
	}
	// Names work as well as slugs; domain covers subdomains; != is NULL-safe.
	for q, want := range map[string]int64{
		`app="Open Journal Systems"`:                                    1,
		`domain="go.id"`:                                                1,
		`domain="ac.id" && version="4"`:                                 25,
		`app="wordpress" && wp.plugin="woocommerce"`:                    5,
		`server!="nginx"`:                                               1,
		`status_code="404" && powered_by="php/7"`:                       1,
		`"plain" || "wp1"`:                                              6,
		`ip="93.184.216.0/24" && !(app="joomla")`:                       -1, // syntax error expected
		`cert.valid="true" && cert.issuer=="r11" && after="2020-01-01"`: 36,
	} {
		out = searchOut{}
		code := c.do("GET", search(q), nil, &out)
		if want < 0 {
			if code != 400 {
				t.Errorf("%s: %d, want 400", q, code)
			}
			continue
		}
		if code != 200 || out.Total != want {
			t.Errorf("%s: %d total=%d want %d %+v", q, code, out.Total, want, out.Error)
		}
	}
	var h struct{ Asset store.Asset }
	if code := c.do("GET", "/api/lens/v1/host/www.odd.go.id", nil, &h); code != 200 || *h.Asset.CMS != "ojs" || h.Asset.TechVersions["ojs"] != "3.3.0.8" {
		t.Fatalf("host: %d %+v", code, h.Asset)
	}
	if code := c.do("GET", "/api/lens/v1/host/dead.org", nil, nil); code != 404 {
		t.Fatalf("dead host: %d", code)
	}
	var st struct {
		Facets store.Facets `json:"facets"`
	}
	if code := c.do("GET", "/api/lens/v1/stats?q="+url.QueryEscape(`status_code="200"`), nil, &st); code != 200 || st.Facets.Sampled != 35 ||
		st.Facets.Techs[0] != (store.Facet{Value: "joomla", Count: 25}) || st.Facets.Servers[0].Value != "nginx" {
		t.Fatalf("stats: %d %+v", code, st.Facets)
	}
	var ov struct{ Overview store.Overview }
	if code := c.do("GET", "/api/lens/v1/overview", nil, &ov); code != 200 || ov.Overview.Assets != 36 || ov.Overview.TopCMS[0].Value != "joomla" {
		t.Fatalf("overview: %d %+v", code, ov.Overview)
	}
	// Opt-out hides a site from search at once.
	if _, err := l.st.AddOptOut(context.Background(), "odd.go.id", "owner"); err != nil {
		t.Fatal(err)
	}
	out = searchOut{}
	if c.do("GET", search(`domain="go.id"`), nil, &out); out.Total != 0 {
		t.Fatalf("opted-out host still searchable: %+v", out)
	}
	// 30 requests per hour for anonymous visitors (this test made 16 so far).
	code := 0
	for i := 0; i < 20 && code != 429; i++ {
		code = c.do("GET", search(`"wp"`), nil, nil)
	}
	if code != 429 {
		t.Fatalf("anonymous limit never reached: %d", code)
	}
}

// Every field and operator compiles to SQL PostgreSQL accepts.
func TestLensEveryFieldRunsInPostgres(t *testing.T) {
	st := testStore(t)
	seedAssets(t, st)
	ctx := context.Background()
	samples := map[string]string{"app": "joomla", "tech": "joomla", "cms": "drupal", "version": "6", "host": "a", "domain": "a.b", "ip": "1.2.3.4",
		"status_code": "200", "server": "a", "powered_by": "a", "content_type": "a", "cert.subject": "a", "cert.issuer": "a'b",
		"cert.valid": "true", "wp.plugin": "a", "wp.theme": "a", "after": "2026-01-01", "before": "2026-01-01"}
	for field, v := range samples {
		for _, op := range []string{"=", "==", "!="} {
			q := field + op + `"` + v + `"`
			c, err := query.Compile(q, 1)
			if err != nil {
				t.Fatalf("%s: %v", q, err)
			}
			if _, err := st.SearchAssets(ctx, c.Where, c.Args, 5, 0, 100); err != nil {
				t.Errorf("%s: %v (%s)", q, err, c.Where)
			}
			if _, err := st.AssetFacets(ctx, c.Where, c.Args, 100, 5); err != nil {
				t.Errorf("facets %s: %v", q, err)
			}
		}
	}
}

func TestLensAccounts(t *testing.T) {
	l := newLens(t, nil)
	c := l.client("")
	var e searchOut
	if code := c.do("POST", "/api/lens/v1/auth/signup", map[string]string{"email": "not-an-email", "password": "long-enough-pw"}, &e); code != 400 {
		t.Fatalf("bad email: %d", code)
	}
	if code := c.do("POST", "/api/lens/v1/auth/signup", map[string]string{"email": "a@b.co", "password": "short"}, &e); code != 400 {
		t.Fatalf("short password: %d", code)
	}
	var me struct {
		User   *store.LensUser       `json:"user"`
		Plan   map[string]any        `json:"plan"`
		APIKey *store.LensAPIKeyInfo `json:"api_key"`
		Usage  store.LensUsage       `json:"usage"`
	}
	if code := c.do("POST", "/api/lens/v1/auth/signup", map[string]string{"email": " Hunter@Example.ID ", "password": "correct horse battery"}, &me); code != 201 || me.User.Email != "hunter@example.id" {
		t.Fatalf("signup: %d %+v", code, me.User)
	}
	if code := l.client("").do("POST", "/api/lens/v1/auth/signup", map[string]string{"email": "hunter@example.id", "password": "correct horse battery"}, nil); code != 409 {
		t.Fatalf("duplicate signup: %d", code)
	}
	// Signed up = logged in.
	if code := c.do("GET", "/api/lens/v1/auth/me", nil, &me); code != 200 || me.User == nil || me.Plan["plan"] != "free" || me.APIKey != nil {
		t.Fatalf("me: %d %+v", code, me)
	}
	var out searchOut
	if code := c.do("GET", search(`app="joomla"`, "&size=100"), nil, &out); code != 200 || len(out.Items) != 25 || out.Usage.Results != 25 {
		t.Fatalf("free search: %d items=%d usage=%+v", code, len(out.Items), out.Usage)
	}
	if code := c.do("GET", search(`app="joomla"`, "&size=100&page=11"), nil, &out); code != 403 {
		t.Fatalf("free beyond 1000 results: %d", code)
	}
	// A public session is not an admin session.
	if code := c.do("GET", "/api/v1/stats", nil, nil); code != 401 {
		t.Fatalf("lens cookie reached the admin API: %d", code)
	}
	// API key: shown once, works as bearer, cannot mint keys, is not the admin key.
	var k struct {
		APIKey string `json:"api_key"`
	}
	if code := c.do("POST", "/api/lens/v1/auth/apikey", map[string]string{}, &k); code != 201 || !strings.HasPrefix(k.APIKey, "eml_") {
		t.Fatalf("rotate: %d %q", code, k.APIKey)
	}
	kc := l.client(k.APIKey)
	out = searchOut{}
	if code := kc.do("GET", search(`domain="org"`, "&size=50"), nil, &out); code != 200 || out.Total != 10 || out.Usage.Results != 35 {
		t.Fatalf("api key search: %d %+v usage %+v", code, out.Error, out.Usage)
	}
	if code := kc.do("POST", "/api/lens/v1/auth/apikey", map[string]string{}, nil); code != 401 {
		t.Fatalf("api key minted a key: %d", code)
	}
	if code := l.client("eml_wrong").do("GET", search(`"x"`), nil, nil); code != 401 {
		t.Fatalf("wrong key: %d", code)
	}
	if code := l.client(testKey).do("GET", search(`"x"`), nil, nil); code != 401 {
		t.Fatalf("admin key accepted by the public API: %d", code)
	}
	if code := c.do("GET", "/api/lens/v1/auth/me", nil, &me); code != 200 || me.APIKey == nil || !strings.HasPrefix(k.APIKey, me.APIKey.Prefix) || me.Usage.Queries != 2 {
		t.Fatalf("me after key: %+v", me)
	}
	// Daily quota: 1,000 results; the last page is cut to what is left.
	l.st.Pool.Exec(context.Background(), `UPDATE lens_usage SET results=995`)
	out = searchOut{}
	if code := kc.do("GET", search(`app="joomla"`, "&size=100"), nil, &out); code != 200 || len(out.Items) != 5 {
		t.Fatalf("near quota: %d items=%d", code, len(out.Items))
	}
	if code := kc.do("GET", search(`app="joomla"`), nil, &out); code != 429 {
		t.Fatalf("over quota: %d", code)
	}
	// CSRF: a form post cannot sign anyone up.
	req, _ := http.NewRequest("POST", l.base+"/api/lens/v1/auth/signup", strings.NewReader("email=x@y.co&password=0123456789"))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if resp, err := http.DefaultClient.Do(req); err != nil || resp.StatusCode != 403 {
		t.Fatalf("form signup: %v %v", resp, err)
	}
	// Login and logout.
	c2 := l.client("")
	if code := c2.do("POST", "/api/lens/v1/auth/login", map[string]string{"email": "hunter@example.id", "password": "wrong password!"}, nil); code != 401 {
		t.Fatalf("wrong password: %d", code)
	}
	if code := c2.do("POST", "/api/lens/v1/auth/login", map[string]string{"email": "HUNTER@example.id", "password": "correct horse battery"}, &me); code != 200 {
		t.Fatalf("login: %d", code)
	}
	if code := c2.do("POST", "/api/lens/v1/auth/logout", map[string]string{}, nil); code != 204 {
		t.Fatalf("logout: %d", code)
	}
	if c2.do("GET", "/api/lens/v1/auth/me", nil, &me); me.User != nil {
		t.Fatalf("still logged in after logout: %+v", me.User)
	}
}
