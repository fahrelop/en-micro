package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/fahrelop/en-micro/internal/agent"
	"github.com/fahrelop/en-micro/internal/api"
	"github.com/fahrelop/en-micro/internal/blob"
	"github.com/fahrelop/en-micro/internal/dataset"
	"github.com/fahrelop/en-micro/internal/dnsx"
	"github.com/fahrelop/en-micro/internal/export"
	"github.com/fahrelop/en-micro/internal/fetch"
	"github.com/fahrelop/en-micro/internal/fleet"
	"github.com/fahrelop/en-micro/internal/fleet/do"
	"github.com/fahrelop/en-micro/internal/store"
	"github.com/fahrelop/en-micro/internal/store/storetest"
)

func testStore(t *testing.T) *store.Store { return storetest.Open(t) }

type client struct {
	t    *testing.T
	base string
	http *http.Client
}

func (c *client) do(method, path string, in, out any) int {
	c.t.Helper()
	var body io.Reader
	if in != nil {
		b, _ := json.Marshal(in)
		body = bytes.NewReader(b)
	}
	req, _ := http.NewRequest(method, c.base+path, body)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(resp.Body)
	if out != nil && len(data) > 0 {
		if err := json.Unmarshal(data, out); err != nil {
			c.t.Fatalf("%s %s: %v: %s", method, path, err, data)
		}
	}
	return resp.StatusCode
}

func TestEndToEnd(t *testing.T) {
	st := testStore(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dir := t.TempDir()
	bs, _ := blob.NewDir(dir + "/objects")
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	// Fake DigitalOcean API.
	var doMu sync.Mutex
	droplets := []map[string]any{}
	doSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		doMu.Lock()
		defer doMu.Unlock()
		if r.Header.Get("Authorization") != "Bearer dop_test" {
			w.WriteHeader(401)
			fmt.Fprint(w, `{"id":"unauthorized","message":"Unable to authenticate you"}`)
			return
		}
		switch {
		case r.URL.Path == "/account":
			fmt.Fprint(w, `{"account":{"droplet_limit":10,"email_verified":true,"status":"active"}}`)
		case r.URL.Path == "/customers/my/balance":
			fmt.Fprint(w, `{"month_to_date_usage":"12.34"}`)
		case r.URL.Path == "/sizes":
			fmt.Fprint(w, `{"sizes":[{"slug":"c-4","vcpus":4,"memory":8192,"transfer":5,"price_hourly":0.125,"price_monthly":84,"regions":["sgp1"],"available":true}]}`)
		case r.URL.Path == "/regions":
			fmt.Fprint(w, `{"regions":[{"slug":"sgp1","name":"Singapore 1","available":true}]}`)
		case r.URL.Path == "/droplets" && r.Method == "POST":
			var in do.CreateRequest
			json.NewDecoder(r.Body).Decode(&in)
			if !strings.Contains(in.UserData, "EM_AGENT_TOKEN=ema_") || !strings.Contains(in.UserData, "unbound") {
				w.WriteHeader(422)
				return
			}
			d := map[string]any{"id": 1000 + len(droplets), "name": in.Name, "status": "active", "created_at": time.Now().UTC().Format(time.RFC3339),
				"size_slug": in.Size, "size": map[string]any{"price_hourly": 0.125, "transfer": 5}, "region": map[string]any{"slug": in.Region}, "tags": in.Tags,
				"networks": map[string]any{"v4": []map[string]string{{"ip_address": "203.0.113.50", "type": "public"}}}}
			droplets = append(droplets, d)
			json.NewEncoder(w).Encode(map[string]any{"droplet": d})
		case r.URL.Path == "/droplets":
			json.NewEncoder(w).Encode(map[string]any{"droplets": droplets})
		case strings.HasPrefix(r.URL.Path, "/droplets/") && r.Method == "DELETE":
			droplets = droplets[:0]
			w.WriteHeader(204)
		case strings.HasPrefix(r.URL.Path, "/monitoring/"):
			fmt.Fprint(w, `{"data":{"result":[{"values":[[1700000000,"8"],[1700000060,"8"]]}]}}`)
		default:
			w.WriteHeader(404)
		}
	}))
	defer doSrv.Close()

	binPath := dir + "/em-agent"
	os.WriteFile(binPath, []byte("fake agent binary"), 0o755)
	fl := fleet.New(fleet.Config{Store: st, PublicURL: "https://ctl.example.com", SecretKey: "test-secret",
		AgentSHA256: fleet.AgentBinarySHA(binPath), Log: log,
		NewClient: func(tok string) *do.Client { c := do.New(tok); c.BaseURL = doSrv.URL; return c }})
	srv := &api.Server{Store: st, Blob: bs, Fleet: fl, Log: log, BG: ctx, AgentBinary: binPath, AgentSHA: func() string { return "" },
		Importer: dataset.NewImporter(st, bs, dir+"/tmp", 2), Exporter: &export.Exporter{Store: st, Blob: bs, TempDir: dir + "/tmp"}}
	ctl := httptest.NewServer(srv.Handler())
	defer ctl.Close()
	jar, _ := cookiejar.New(nil)
	c := &client{t: t, base: ctl.URL + "/api/v1", http: &http.Client{Jar: jar}}

	// Auth.
	if code := c.do("GET", "/stats", nil, nil); code != 401 {
		t.Fatalf("unauthenticated stats: %d", code)
	}
	st.EnsureAdmin(ctx, "admin", "correct horse battery")
	if code := c.do("POST", "/auth/login", map[string]string{"username": "admin", "password": "wrong"}, nil); code != 401 {
		t.Fatal("bad password accepted")
	}
	if code := c.do("POST", "/auth/login", map[string]string{"username": "admin", "password": "correct horse battery"}, nil); code != 200 {
		t.Fatal("login failed")
	}

	// Dataset upload (CSV with header, duplicates, junk).
	var csvBody strings.Builder
	csvBody.WriteString("rank,domain\n")
	var hosts []string
	for i := 0; i < 300; i++ {
		kind := []string{"wp", "plain", "dead"}[i%3]
		h := fmt.Sprintf("%s%d.example", kind, i)
		hosts = append(hosts, h)
		fmt.Fprintf(&csvBody, "%d,https://%s/\n", i, strings.ToUpper(h))
	}
	csvBody.WriteString("999,wp0.example\n1000,not a domain\n")
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	mw.WriteField("name", "e2e list")
	fw, _ := mw.CreateFormFile("file", "list.csv")
	fw.Write([]byte(csvBody.String()))
	mw.Close()
	req, _ := http.NewRequest("POST", c.base+"/datasets/upload", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := c.http.Do(req)
	if err != nil || resp.StatusCode != 202 {
		t.Fatalf("upload: %v %v", err, resp.StatusCode)
	}
	var ds store.Dataset
	json.NewDecoder(resp.Body).Decode(&ds)
	resp.Body.Close()
	for i := 0; i < 100 && ds.Status == "importing"; i++ {
		time.Sleep(50 * time.Millisecond)
		c.do("GET", "/datasets/"+ds.ID, nil, &ds)
	}
	if ds.Status != "ready" || ds.Domains != 300 || ds.DuplicatesRemoved != 1 || ds.InvalidRows != 1 || ds.S3Key == nil {
		t.Fatalf("dataset %+v err=%v", ds, ds.Error)
	}

	// Opt-out one host, then start a campaign.
	c.do("POST", "/optout", map[string]string{"pattern": "plain1.example", "reason": "owner request"}, nil)
	var cp store.Campaign
	if code := c.do("POST", "/campaigns", map[string]any{"name": "e2e", "dataset_ids": []string{ds.ID}, "options": map[string]bool{"components": true}}, &cp); code != 201 {
		t.Fatalf("create campaign %d", code)
	}

	// Fake websites + an agent.
	site := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.Host, "wp") {
			fmt.Fprint(w, `<html><head><meta name="generator" content="WordPress 6.7"><link href="/wp-content/plugins/woocommerce/x.css"></head><body></body></html>`)
			return
		}
		fmt.Fprint(w, `<html><head><title>plain</title></head></html>`)
	}))
	defer site.Close()
	_, port, _ := net.SplitHostPort(site.Listener.Addr().String())
	static := dnsx.Static{}
	for _, h := range hosts {
		if !strings.HasPrefix(h, "dead") {
			static[h] = []net.IPAddr{{IP: net.ParseIP("10.1.2.3")}}
		}
	}
	var agentResp struct {
		Token string `json:"token"`
	}
	c.do("POST", "/agents", map[string]string{"name": "test-agent"}, &agentResp)
	ag := agent.New(agent.Config{ControllerURL: ctl.URL, Token: agentResp.Token, DNSWorkers: 16, HTTPWorkers: 16, BatchSize: 40, Log: log, Resolver: static,
		FetchOptions: func(fc *fetch.Config) {
			fc.AllowPrivate = true
			fc.DialOverride = func(_, _ string) string { return "127.0.0.1:" + port }
		}})
	agentCtx, stopAgent := context.WithCancel(ctx)
	defer stopAgent()
	go ag.Run(agentCtx)

	deadline := time.Now().Add(30 * time.Second)
	for cp.Status != "completed" && time.Now().Before(deadline) {
		time.Sleep(200 * time.Millisecond)
		c.do("GET", "/campaigns/"+cp.ID, nil, &cp)
	}
	if cp.Status != "completed" || cp.Done != 300 || cp.WordPress.Verified != 100 || cp.Outcomes["nxdomain"] != 100 || cp.Outcomes["http_response"] != 199 {
		t.Fatalf("campaign %+v", cp)
	}

	var wp struct {
		Items []store.WPRow `json:"items"`
		Next  *string       `json:"next_cursor"`
	}
	c.do("GET", "/wordpress?component=plugin:woocommerce&limit=500", nil, &wp)
	if len(wp.Items) != 100 || *wp.Items[0].Version != "6.7" {
		t.Fatalf("wordpress %d", len(wp.Items))
	}
	var stats map[string]any
	c.do("GET", "/stats", nil, &stats)
	if stats["wordpress"].(map[string]any)["verified"].(float64) != 100 {
		t.Fatalf("stats %v", stats)
	}

	// Reconciliation: counters must equal the stored results exactly.
	var rec store.Reconciliation
	c.do("GET", "/campaigns/"+cp.ID+"/verify", nil, &rec)
	if !rec.OK || len(rec.Checks) == 0 {
		t.Fatalf("verify-campaign %+v", rec)
	}
	// Metrics (Prometheus text) reflect the ingested results.
	mresp, err := c.http.Get(strings.TrimSuffix(c.base, "/api/v1") + "/metrics")
	if err != nil {
		t.Fatal(err)
	}
	mbody, _ := io.ReadAll(mresp.Body)
	mresp.Body.Close()
	for _, want := range []string{"em_results_ingested_total 299", "em_agents_online 1", "em_results_ingest_seconds_count "} {
		if !strings.Contains(string(mbody), want) {
			t.Fatalf("metrics missing %q:\n%s", want, mbody)
		}
	}
	// CSRF guard: a form-encoded state change with the session cookie is refused.
	freq, _ := http.NewRequest("POST", c.base+"/campaigns/"+cp.ID+"/pause", strings.NewReader("a=b"))
	freq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if fresp, err := c.http.Do(freq); err != nil || fresp.StatusCode != 403 {
		t.Fatalf("csrf: %v %v", fresp, err)
	}

	// S3 export, verified by read-back.
	var ex store.Export
	c.do("POST", "/exports", map[string]string{"kind": "wordpress-all-time"}, &ex)
	for i := 0; i < 100 && ex.Status == "running"; i++ {
		time.Sleep(50 * time.Millisecond)
		c.do("GET", "/exports/"+ex.ID, nil, &ex)
	}
	if ex.Status != "verified" || ex.Domains != 100 || !strings.HasPrefix(*ex.S3Key, blob.DatasetPrefix) {
		t.Fatalf("export %+v %v", ex, ex.Error)
	}
	// The exported list is itself importable as a dataset.
	var s3list struct {
		Items []map[string]any `json:"items"`
	}
	c.do("GET", "/datasets/s3", nil, &s3list)
	if len(s3list.Items) < 2 {
		t.Fatalf("s3 list %v", s3list)
	}

	// Fleet: not configured → configured with a token → create → status → delete.
	var fv fleet.View
	c.do("GET", "/fleet", nil, &fv)
	if fv.Configured {
		t.Fatal("fleet should not be configured yet")
	}
	if code := c.do("PUT", "/fleet/token", map[string]string{"token": "bad"}, nil); code != 400 {
		t.Fatalf("bad token accepted: %d", code)
	}
	if code := c.do("PUT", "/fleet/token", map[string]string{"token": "dop_test"}, nil); code != 204 {
		t.Fatalf("token %d", code)
	}
	if code := c.do("PUT", "/fleet/settings", map[string]any{"budget_monthly_usd": 100}, nil); code != 200 {
		t.Fatal("settings")
	}
	var errResp map[string]map[string]string
	if code := c.do("POST", "/fleet/droplets", map[string]any{"count": 2, "region": "sgp1", "size": "c-4"}, &errResp); code != 409 || errResp["error"]["code"] != "budget_exceeded" {
		t.Fatalf("budget guard: %d %v", code, errResp)
	}
	c.do("PUT", "/fleet/settings", map[string]any{"budget_monthly_usd": 600}, nil)
	if code := c.do("POST", "/fleet/droplets", map[string]any{"count": 1, "region": "sgp1", "size": "c-4"}, nil); code != 202 {
		t.Fatalf("create droplet %d", code)
	}
	c.do("GET", "/fleet", nil, &fv)
	if !fv.Configured || len(fv.Droplets) != 1 || fv.Droplets[0].Agent == nil || fv.Cost.HourlyUSD != 0.125 || *fv.Cost.MonthToDateUSD != 12.34 {
		t.Fatalf("fleet view %+v", fv)
	}
	if code := c.do("DELETE", fmt.Sprintf("/fleet/droplets/%d", fv.Droplets[0].ID), nil, nil); code != 202 {
		t.Fatalf("delete %d", code)
	}
	var audit struct{ Items []store.AuditEntry }
	c.do("GET", "/audit", nil, &audit)
	if len(audit.Items) < 5 {
		t.Fatalf("audit %d", len(audit.Items))
	}
}
