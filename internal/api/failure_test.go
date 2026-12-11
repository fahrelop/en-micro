package api_test

// Layer-1 failure-injection tests (docs/launch-test.md). Each test drives
// the real HTTP API and PostgreSQL with a scripted fake agent, so failures
// can be injected at exact points: an agent dies mid-block, the controller
// restarts, a stale agent uploads late, the campaign is paused or stopped,
// an opt-out lands mid-run, S3 fails, DigitalOcean errors.

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/fahrelop/en-micro/internal/analyze"
	"github.com/fahrelop/en-micro/internal/api"
	"github.com/fahrelop/en-micro/internal/blob"
	"github.com/fahrelop/en-micro/internal/dataset"
	"github.com/fahrelop/en-micro/internal/export"
	"github.com/fahrelop/en-micro/internal/fetch"
	"github.com/fahrelop/en-micro/internal/fleet"
	"github.com/fahrelop/en-micro/internal/fleet/do"
	"github.com/fahrelop/en-micro/internal/store"
)

const testKey = "test-admin-key-0123456789abcdef0123"

// faultBlob fails writes while fail is set (S3 outage).
type faultBlob struct {
	blob.Store
	fail atomic.Bool
}

var errS3Down = errors.New("injected S3 failure")

func (f *faultBlob) PutFile(ctx context.Context, key, path, sha string) error {
	if f.fail.Load() {
		return errS3Down
	}
	return f.Store.PutFile(ctx, key, path, sha)
}

func (f *faultBlob) PutBytes(ctx context.Context, key string, data []byte, ct string) error {
	if f.fail.Load() {
		return errS3Down
	}
	return f.Store.PutBytes(ctx, key, data, ct)
}

type harness struct {
	t        *testing.T
	st       *store.Store
	blob     *faultBlob
	dir      string
	ctx      context.Context
	srv      *httptest.Server
	c        *client
	doURL    string
	agentSHA string
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{t: t, st: testStore(t), dir: t.TempDir()}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	h.ctx = ctx
	bs, _ := blob.NewDir(h.dir + "/objects")
	h.blob = &faultBlob{Store: bs}
	h.start()
	return h
}

// start (re)creates the controller on the same database: a restart.
func (h *harness) start() {
	if h.srv != nil {
		h.srv.Close()
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	cfg := fleet.Config{Store: h.st, PublicURL: "https://ctl.example.com", SecretKey: "test-secret", Log: log,
		AgentSHA256: func() string { return h.agentSHA }}
	if h.doURL != "" {
		url := h.doURL
		cfg.EnvToken = "dop_test"
		cfg.NewClient = func(tok string) *do.Client { c := do.New(tok); c.BaseURL = url; return c }
	}
	srv := &api.Server{Store: h.st, Blob: h.blob, Fleet: fleet.New(cfg), Log: log, BG: h.ctx, AdminAPIKey: testKey,
		AgentSHA: func() string { return "" },
		Importer: dataset.NewImporter(h.st, h.blob, h.dir+"/tmp", 2), Exporter: &export.Exporter{Store: h.st, Blob: h.blob, TempDir: h.dir + "/tmp"}}
	h.srv = httptest.NewServer(srv.Handler())
	h.t.Cleanup(h.srv.Close)
	h.c = &client{t: h.t, base: h.srv.URL + "/api/v1", http: &http.Client{Transport: bearerRT{testKey}}}
}

type bearerRT struct{ key string }

func (b bearerRT) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+b.key)
	return http.DefaultTransport.RoundTrip(r)
}

// upload imports a dataset file through the API and waits for it.
func (h *harness) upload(name string, content []byte) store.Dataset {
	h.t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", name)
	fw.Write(content)
	mw.Close()
	req, _ := http.NewRequest("POST", h.c.base+"/datasets/upload", &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := h.c.http.Do(req)
	if err != nil || resp.StatusCode != 202 {
		h.t.Fatalf("upload %s: %v %v", name, err, resp)
	}
	var ds store.Dataset
	json.NewDecoder(resp.Body).Decode(&ds)
	resp.Body.Close()
	return h.waitDataset(ds.ID)
}

func (h *harness) waitDataset(id string) store.Dataset {
	var ds store.Dataset
	for i := 0; i < 200; i++ {
		h.c.do("GET", "/datasets/"+id, nil, &ds)
		if ds.Status != "importing" {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	return ds
}

func (h *harness) campaign(dsID string) store.Campaign {
	h.t.Helper()
	var cp store.Campaign
	if code := h.c.do("POST", "/campaigns", map[string]any{"name": "t", "dataset_ids": []string{dsID}}, &cp); code != 201 {
		h.t.Fatalf("create campaign: %d", code)
	}
	return cp
}

func (h *harness) getCampaign(id string) store.Campaign {
	var cp store.Campaign
	h.c.do("GET", "/campaigns/"+id, nil, &cp)
	return cp
}

func (h *harness) verify(id string) {
	h.t.Helper()
	var rec store.Reconciliation
	h.c.do("GET", "/campaigns/"+id+"/verify", nil, &rec)
	if !rec.OK {
		h.t.Fatalf("verify-campaign failed: %+v", rec.Checks)
	}
}

func hostList(prefix string, n int) []byte {
	var b strings.Builder
	for i := 0; i < n; i++ {
		fmt.Fprintf(&b, "%s%d.example\n", prefix, i)
	}
	return []byte(b.String())
}

// fakeAgent speaks the agent protocol with scripted behavior.
type fakeAgent struct {
	h     *harness
	id    string
	token string
}

func (h *harness) agent(name string) *fakeAgent {
	var out struct {
		Agent struct{ ID string } `json:"agent"`
		Token string              `json:"token"`
	}
	h.c.do("POST", "/agents", map[string]string{"name": name}, &out)
	return &fakeAgent{h: h, id: out.Agent.ID, token: out.Token}
}

func (a *fakeAgent) call(path string, in, out any) int {
	a.h.t.Helper()
	b, _ := json.Marshal(in)
	var zb bytes.Buffer
	zw := gzip.NewWriter(&zb)
	zw.Write(b)
	zw.Close()
	req, _ := http.NewRequest("POST", a.h.srv.URL+path, &zb)
	req.Header.Set("Authorization", "Bearer "+a.token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Content-Encoding", "gzip")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		a.h.t.Fatal(err)
	}
	defer resp.Body.Close()
	if out != nil {
		json.NewDecoder(resp.Body).Decode(out)
	}
	return resp.StatusCode
}

func (a *fakeAgent) lease(max int) []store.Block {
	var out struct{ Blocks []store.Block }
	if code := a.call("/agent/v1/lease", map[string]int{"max": max}, &out); code != 200 {
		a.h.t.Fatalf("lease: %d", code)
	}
	return out.Blocks
}

// results reports hosts; every host ending in 0 is WordPress, the rest
// plain HTTP, unless outcome overrides.
func (a *fakeAgent) results(b store.Block, hosts []string, final bool, outcome string) int {
	rs := make([]fetch.Result, 0, len(hosts))
	for _, host := range hosts {
		r := fetch.Result{Host: host, Outcome: fetch.OutHTTP, Status: 200, IP: "198.51.100.1", FetchedAt: time.Now().UTC()}
		if outcome != "" {
			r = fetch.Result{Host: host, Outcome: outcome, FetchedAt: time.Now().UTC()}
		} else if strings.HasSuffix(strings.TrimSuffix(host, ".example"), "0") {
			r.Findings = []analyze.Finding{{Tech: "wordpress", Verdict: analyze.Verified, Version: "6.7", Evidence: []string{"generator meta"}}}
		}
		rs = append(rs, r)
	}
	return a.call("/agent/v1/results", map[string]any{"block_id": b.ID, "generation": b.Generation, "final": final, "results": rs}, nil)
}

func (a *fakeAgent) complete(b store.Block) {
	a.h.t.Helper()
	if code := a.results(b, b.Hosts, true, ""); code != 200 {
		a.h.t.Fatalf("results for block %d: %d", b.ID, code)
	}
}

func (a *fakeAgent) heartbeat(held ...store.Block) []int64 {
	refs := []store.LeaseRef{}
	for _, b := range held {
		refs = append(refs, store.LeaseRef{BlockID: b.ID, Generation: b.Generation})
	}
	var out struct {
		Cancel []int64 `json:"cancel"`
	}
	a.call("/agent/v1/heartbeat", map[string]any{"version": "test", "leases": refs}, &out)
	return out.Cancel
}

func (h *harness) expireLeasesOf(agentID string) {
	h.t.Helper()
	if _, err := h.st.Pool.Exec(h.ctx, `UPDATE blocks SET lease_expires=now()-interval '1 second' WHERE agent_id=$1 AND state=1`, agentID); err != nil {
		h.t.Fatal(err)
	}
	if _, err := h.st.ExpireLeases(h.ctx); err != nil {
		h.t.Fatal(err)
	}
}

// An agent dies mid-block, the controller restarts, another agent finishes,
// and the dead agent's late upload is refused: counts stay exact.
func TestFailureAgentDiesControllerRestarts(t *testing.T) {
	h := newHarness(t)
	ds := h.upload("hosts.txt", hostList("h", 5000)) // 3 blocks: 2000, 2000, 1000
	if ds.Status != "ready" || ds.Domains != 5000 {
		t.Fatalf("dataset %+v", ds)
	}
	cp := h.campaign(ds.ID)

	a1 := h.agent("doomed")
	blocks := a1.lease(1)
	if len(blocks) != 1 {
		t.Fatalf("leased %d", len(blocks))
	}
	b := blocks[0]
	if code := a1.results(b, b.Hosts[:700], false, ""); code != 200 {
		t.Fatalf("partial upload %d", code)
	}
	// a1 dies (no more heartbeats). The controller restarts too.
	h.start()
	h.expireLeasesOf(a1.id)

	a2 := h.agent("survivor")
	for {
		bs := a2.lease(4)
		if len(bs) == 0 {
			break
		}
		for _, x := range bs {
			a2.complete(x)
		}
	}
	// The dead agent comes back and uploads its stale block: fenced.
	if code := a1.results(b, b.Hosts[700:], true, ""); code != 409 {
		t.Fatalf("stale upload got %d, want 409", code)
	}
	cp = h.getCampaign(cp.ID)
	if cp.Status != "completed" || cp.Done != 5000 || cp.Outcomes["http_response"] != 5000 || cp.WordPress.Verified != 500 {
		t.Fatalf("campaign %+v", cp)
	}
	h.verify(cp.ID)
}

// The same final batch is delivered twice (response lost, agent retried).
func TestFailureDuplicateFinalBatch(t *testing.T) {
	h := newHarness(t)
	cp := h.campaign(h.upload("h.txt", hostList("d", 100)).ID)
	a := h.agent("a")
	b := a.lease(1)[0]
	a.complete(b)
	if code := a.results(b, b.Hosts, true, ""); code != 409 && code != 200 {
		t.Fatalf("retry got %d", code)
	}
	cp = h.getCampaign(cp.ID)
	if cp.Done != 100 || cp.Outcomes["http_response"] != 100 || cp.WordPress.Verified != 10 {
		t.Fatalf("double counted: %+v", cp)
	}
	h.verify(cp.ID)
}

// Pause hands out nothing; resume continues; an opt-out added mid-run
// applies to blocks leased afterwards; stop cancels held leases.
func TestFailurePauseOptOutStop(t *testing.T) {
	h := newHarness(t)
	cp := h.campaign(h.upload("h.txt", hostList("p", 6000)).ID) // 3 blocks
	a := h.agent("a")
	first := a.lease(1)[0]
	a.complete(first)

	h.c.do("POST", "/campaigns/"+cp.ID+"/pause", nil, nil)
	if got := a.lease(4); len(got) != 0 {
		t.Fatalf("paused campaign leased %d blocks", len(got))
	}
	h.c.do("POST", "/campaigns/"+cp.ID+"/resume", nil, nil)

	// Opt out a host of a block that is not leased yet.
	var victim string
	for i := 0; i < 6000; i++ {
		if !strings.Contains(strings.Join(first.Hosts, ","), fmt.Sprintf("p%d.example", i)) {
			victim = fmt.Sprintf("p%d.example", i)
			break
		}
	}
	if code := h.c.do("POST", "/optout", map[string]string{"pattern": victim, "reason": "test"}, nil); code >= 300 {
		t.Fatalf("optout %d", code)
	}
	second := a.lease(1)[0]
	third := a.lease(1)[0]
	all := append(append([]string{}, second.Hosts...), third.Hosts...)
	for _, x := range all {
		if x == victim {
			t.Fatalf("opted-out host %s was leased", victim)
		}
	}
	if second.Skipped+third.Skipped != 1 {
		t.Fatalf("skipped %d+%d, want 1", second.Skipped, third.Skipped)
	}
	a.complete(second)

	// Stop while holding the third block: heartbeat cancels it, uploads refused.
	h.c.do("POST", "/campaigns/"+cp.ID+"/stop", nil, nil)
	if cancel := a.heartbeat(third); len(cancel) != 1 || cancel[0] != third.ID {
		t.Fatalf("heartbeat cancel = %v", cancel)
	}
	if code := a.results(third, third.Hosts, true, ""); code != 409 {
		t.Fatalf("upload after stop got %d", code)
	}
	cp = h.getCampaign(cp.ID)
	if cp.Status != "stopped" || cp.Leased != 0 {
		t.Fatalf("campaign after stop %+v", cp)
	}
}

// S3 down: import and export fail cleanly and succeed on retry.
func TestFailureS3Outage(t *testing.T) {
	h := newHarness(t)
	h.blob.fail.Store(true)
	ds := h.upload("h.txt", hostList("s", 50))
	if ds.Status != "failed" || ds.Error == nil || !strings.Contains(*ds.Error, "injected") {
		t.Fatalf("import during outage: %+v", ds)
	}
	h.blob.fail.Store(false)
	ds = h.upload("h.txt", hostList("s", 50))
	if ds.Status != "ready" {
		t.Fatalf("import after outage: %+v %v", ds, ds.Error)
	}
	cp := h.campaign(ds.ID)
	a := h.agent("a")
	a.complete(a.lease(1)[0])
	h.verify(cp.ID)

	exportOnce := func() store.Export {
		var ex store.Export
		h.c.do("POST", "/exports", map[string]string{"kind": "wordpress-all-time"}, &ex)
		for i := 0; i < 200 && ex.Status == "running"; i++ {
			time.Sleep(25 * time.Millisecond)
			h.c.do("GET", "/exports/"+ex.ID, nil, &ex)
		}
		return ex
	}
	h.blob.fail.Store(true)
	if ex := exportOnce(); ex.Status != "failed" {
		t.Fatalf("export during outage: %+v", ex)
	}
	h.blob.fail.Store(false)
	if ex := exportOnce(); ex.Status != "verified" || ex.Domains != 5 {
		t.Fatalf("export after outage: %+v %v", ex, ex.Error)
	}
}

// DigitalOcean errors surface as clean API errors and create no droplets.
func TestFailureDigitalOceanErrors(t *testing.T) {
	var mode atomic.Value
	mode.Store("ok")
	var creates atomic.Int32
	doSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch mode.Load() {
		case "429":
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(429)
			fmt.Fprint(w, `{"id":"too_many_requests","message":"API Rate limit exceeded."}`)
			return
		case "500":
			w.WriteHeader(500)
			fmt.Fprint(w, `{"id":"server_error","message":"Server was unable to give you a response."}`)
			return
		case "401":
			w.WriteHeader(401)
			fmt.Fprint(w, `{"id":"unauthorized","message":"Unable to authenticate you"}`)
			return
		}
		switch {
		case r.URL.Path == "/account":
			fmt.Fprint(w, `{"account":{"droplet_limit":10,"email_verified":true,"status":"active"}}`)
		case r.URL.Path == "/sizes":
			fmt.Fprint(w, `{"sizes":[{"slug":"c-4","vcpus":4,"memory":8192,"transfer":5,"price_hourly":0.125,"price_monthly":84,"regions":["sgp1"],"available":true}]}`)
		case r.URL.Path == "/droplets" && r.Method == "POST":
			creates.Add(1)
			w.WriteHeader(422)
			fmt.Fprint(w, `{"id":"unprocessable_entity","message":"You specified an invalid size for Droplet creation."}`)
		case r.URL.Path == "/droplets":
			fmt.Fprint(w, `{"droplets":[],"links":{},"meta":{"total":0}}`)
		default:
			fmt.Fprint(w, `{}`)
		}
	}))
	defer doSrv.Close()
	h := newHarness(t)
	h.doURL = doSrv.URL
	h.start()

	// Misconfiguration is a 409 with an actionable message, not a 500.
	var se struct {
		Error struct{ Code, Message string } `json:"error"`
	}
	if code := h.c.do("POST", "/fleet/droplets", map[string]any{"count": 1, "region": "sgp1", "size": "c-4"}, &se); code != 409 || !strings.Contains(se.Error.Message, "EM_AGENT_BINARY") {
		t.Fatalf("missing agent binary: %d %+v", code, se)
	}
	if code := h.c.do("POST", "/fleet/droplets", map[string]any{"count": 51, "region": "sgp1", "size": "c-4"}, &se); code != 400 {
		t.Fatalf("count 51: %d %+v", code, se)
	}
	h.agentSHA = strings.Repeat("a", 64)

	for _, m := range []string{"429", "500", "401"} {
		mode.Store(m)
		var e struct {
			Error struct{ Code, Message string } `json:"error"`
		}
		code := h.c.do("POST", "/fleet/droplets", map[string]any{"count": 1, "region": "sgp1", "size": "c-4"}, &e)
		if code < 400 || code == 500 || e.Error.Message == "" {
			t.Fatalf("DO %s: API answered %d %+v", m, code, e)
		}
		var v struct {
			Configured bool
			Error      string
		}
		h.c.do("GET", "/fleet", nil, &v)
		if v.Error == "" {
			t.Fatalf("DO %s: fleet view hides the error: %+v", m, v)
		}
	}
	mode.Store("ok")
	var e struct {
		Error struct{ Code, Message string } `json:"error"`
	}
	if code := h.c.do("POST", "/fleet/droplets", map[string]any{"count": 1, "region": "sgp1", "size": "c-4"}, &e); code != 502 || !strings.Contains(e.Error.Message, "invalid size") {
		t.Fatalf("DO 422: %d %+v", code, e)
	}
	// A failed create must not leave an agent token behind.
	var agents struct{ Items []store.Agent }
	h.c.do("GET", "/agents", nil, &agents)
	if len(agents.Items) != 0 {
		t.Fatalf("orphan agents after failed create: %d", len(agents.Items))
	}
}

// Import edge cases: gzip, ';' CSV, BOM, CRLF, nothing valid.
func TestFailureImportEdgeCases(t *testing.T) {
	h := newHarness(t)
	var gz bytes.Buffer
	zw := gzip.NewWriter(&gz)
	zw.Write(hostList("g", 20))
	zw.Close()
	cases := []struct {
		name    string
		content []byte
		status  string
		domains int64
	}{
		{"list.txt.gz", gz.Bytes(), "ready", 20},
		{"semi.csv", []byte("rank;domain;country\n1;a.example;de\n2;b.example;fr\n"), "ready", 2},
		{"bom.csv", []byte("\ufeffdomain,rank\r\nbom1.example,1\r\nbom2.example,2\r\n"), "ready", 2},
		{"crlf.txt", []byte("c1.example\r\nc2.example\r\n\r\n# comment\r\n"), "ready", 2},
		{"junk.txt", []byte("not a domain\n127.0.0.1\nlocalhost\n"), "failed", 0},
		{"empty.txt", []byte(""), "failed", 0},
	}
	for _, c := range cases {
		ds := h.upload(c.name, c.content)
		if ds.Status != c.status || ds.Domains != c.domains {
			t.Errorf("%s: status %s domains %d (err %v), want %s %d", c.name, ds.Status, ds.Domains, ds.Error, c.status, c.domains)
		}
	}
}
