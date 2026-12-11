package store

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/fahrelop/en-micro/internal/analyze"
	"github.com/fahrelop/en-micro/internal/fetch"
	"github.com/jackc/pgx/v5"
)

// testDB opens a migrated store in its own schema (skips if
// $EM_TEST_DATABASE_URL is unset).
func testDB(t *testing.T) *Store {
	t.Helper()
	url := os.Getenv("EM_TEST_DATABASE_URL")
	if url == "" {
		t.Skip("EM_TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	schema := "t_" + strings.TrimPrefix(NewID("x"), "x_")
	c, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Exec(ctx, `CREATE SCHEMA `+schema); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Exec(context.Background(), `DROP SCHEMA `+schema+` CASCADE`); c.Close(context.Background()) })
	sep := " search_path="
	if strings.Contains(url, "://") {
		sep = "?search_path="
		if strings.Contains(url, "?") {
			sep = "&search_path="
		}
	}
	s, err := Open(ctx, url+sep+schema)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	return s
}

func list(hosts []string) func() (string, bool) {
	i := 0
	return func() (string, bool) {
		if i >= len(hosts) {
			return "", false
		}
		i++
		return hosts[i-1], true
	}
}

func TestCampaignLifecycle(t *testing.T) {
	s := testDB(t)
	ctx := context.Background()
	ds, err := s.CreateDataset(ctx, "t", "upload", map[string]string{"filename": "x.txt"})
	if err != nil {
		t.Fatal(err)
	}
	var hosts []string
	for i := 0; i < BlockSize+10; i++ {
		hosts = append(hosts, fmt.Sprintf("h%d.org", i))
	}
	hosts = append(hosts, "h1.org", "h2.org", "blocked.optout.org") // 2 dupes
	kept, dupes, err := s.LoadDomains(ctx, ds.ID, list(hosts))
	if err != nil || kept != BlockSize+11 || dupes != 2 {
		t.Fatalf("kept=%d dupes=%d err=%v", kept, dupes, err)
	}
	if err := s.DatasetStored(ctx, ds.ID, kept, dupes, 0, 10, "sha", "key"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.AddOptOut(ctx, "optout.org", "asked"); err != nil {
		t.Fatal(err)
	}
	cp, err := s.CreateCampaign(ctx, "c", []string{ds.ID}, CampaignOptions{})
	if err != nil || cp.Total != kept || cp.Pending != kept {
		t.Fatalf("%+v %v", cp, err)
	}
	ag, tok, err := s.CreateAgent(ctx, "a1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if id, err := s.AgentByToken(ctx, tok); err != nil || id != ag.ID {
		t.Fatal("token auth", err)
	}
	blocks, err := s.LeaseBlocks(ctx, ag.ID, 5)
	if err != nil || len(blocks) != 2 {
		t.Fatalf("blocks=%d err=%v", len(blocks), err)
	}
	if blocks[1].Skipped != 1 || len(blocks[1].Hosts) != 10 {
		t.Fatalf("opt-out filter: %+v", blocks[1])
	}
	// Stale generation is fenced.
	if err := s.SubmitResults(ctx, ag.ID, LeaseRef{blocks[0].ID, blocks[0].Generation + 1}, nil, true); !errors.Is(err, ErrConflict) {
		t.Fatalf("expected conflict, got %v", err)
	}
	for _, b := range blocks {
		var res []fetch.Result
		for _, h := range b.Hosts {
			r := fetch.Result{Host: h, Outcome: fetch.OutNXDomain, FetchedAt: time.Now()}
			if h == "h5.org" {
				r = fetch.Result{Host: h, Outcome: fetch.OutHTTP, Status: 200, IP: "203.0.113.9", Headers: map[string]string{"Server": "nginx"},
					Findings: []analyze.Finding{{Tech: "wordpress", Verdict: analyze.Verified, Version: "6.6", Components: []string{"plugin:woocommerce"}}}, FetchedAt: time.Now()}
			}
			res = append(res, r)
		}
		half := len(res) / 2
		if err := s.SubmitResults(ctx, ag.ID, LeaseRef{b.ID, b.Generation}, res[:half], false); err != nil {
			t.Fatal(err)
		}
		if _, err := s.RenewLeases(ctx, ag.ID, []LeaseRef{{b.ID, b.Generation}}); err != nil {
			t.Fatal(err)
		}
		if err := s.SubmitResults(ctx, ag.ID, LeaseRef{b.ID, b.Generation}, res[half:], true); err != nil {
			t.Fatal(err)
		}
	}
	cp, _ = s.GetCampaign(ctx, cp.ID)
	if cp.Status != "completed" || cp.Done != kept || cp.WordPress.Verified != 1 || cp.Outcomes["nxdomain"] != kept-2 {
		t.Fatalf("campaign %+v", cp)
	}
	wp, _, err := s.ListWordPress(ctx, WPFilter{Component: "plugin:woocommerce"}, 10, "")
	if err != nil || len(wp) != 1 || *wp[0].Version != "6.6" || *wp[0].IP != "203.0.113.9" {
		t.Fatalf("wp %+v %v", wp, err)
	}
	st, err := s.DashboardStats(ctx)
	if err != nil || st.WordPress.Verified != 1 || st.ScannedTotal != kept-1 {
		t.Fatalf("stats %+v %v", st, err)
	}
	sum, err := s.WordPressSummary(ctx)
	if err != nil || sum.Total != 1 || sum.ByVersion[0].Version != "6.6" {
		t.Fatalf("summary %+v %v", sum, err)
	}
}

func TestLeaseExpiryAndStop(t *testing.T) {
	s := testDB(t)
	ctx := context.Background()
	ds, _ := s.CreateDataset(ctx, "t", "upload", nil)
	s.LoadDomains(ctx, ds.ID, list([]string{"a.org", "b.org"}))
	s.DatasetStored(ctx, ds.ID, 2, 0, 0, 1, "x", "y")
	cp, _ := s.CreateCampaign(ctx, "c", []string{ds.ID}, CampaignOptions{})
	ag, _, _ := s.CreateAgent(ctx, "a", nil)
	b, _ := s.LeaseBlocks(ctx, ag.ID, 1)
	s.Pool.Exec(ctx, `UPDATE blocks SET lease_expires=now()-interval '1 second'`)
	if n, err := s.ExpireLeases(ctx); err != nil || n != 1 {
		t.Fatalf("expire n=%d err=%v", n, err)
	}
	if err := s.SubmitResults(ctx, ag.ID, LeaseRef{b[0].ID, b[0].Generation}, nil, true); !errors.Is(err, ErrConflict) {
		t.Fatal("expired lease must be fenced")
	}
	b2, _ := s.LeaseBlocks(ctx, ag.ID, 1)
	if len(b2) != 1 || b2[0].Generation != b[0].Generation+1 {
		t.Fatalf("re-lease %+v", b2)
	}
	cp, err := s.SetCampaignStatus(ctx, cp.ID, "stop")
	if err != nil || cp.Status != "stopping" {
		t.Fatalf("%+v %v", cp, err)
	}
	cancel, err := s.RenewLeases(ctx, ag.ID, []LeaseRef{{b2[0].ID, b2[0].Generation}})
	if err != nil || len(cancel) != 1 {
		t.Fatalf("cancel %v %v", cancel, err)
	}
	cp, _ = s.GetCampaign(ctx, cp.ID)
	if cp.Status != "stopped" {
		t.Fatalf("status %s", cp.Status)
	}
}

func TestCountersIdempotent(t *testing.T) {
	s := testDB(t)
	ctx := context.Background()
	ds, _ := s.CreateDataset(ctx, "t", "upload", nil)
	var hosts []string
	for i := 0; i < 50; i++ {
		hosts = append(hosts, fmt.Sprintf("x%d.org", i))
	}
	s.LoadDomains(ctx, ds.ID, list(hosts))
	s.DatasetStored(ctx, ds.ID, 50, 0, 0, 1, "x", "y")
	cp, _ := s.CreateCampaign(ctx, "c", []string{ds.ID}, CampaignOptions{})
	ag, _, _ := s.CreateAgent(ctx, "a", nil)
	mk := func(outcome string, wp bool) []fetch.Result {
		var res []fetch.Result
		for _, h := range hosts {
			r := fetch.Result{Host: h, Outcome: outcome, FetchedAt: time.Now()}
			if wp {
				r.Status = 200
				r.Findings = []analyze.Finding{{Tech: "wordpress", Verdict: analyze.Verified}}
			}
			res = append(res, r)
		}
		return res
	}
	b, _ := s.LeaseBlocks(ctx, ag.ID, 1)
	ref := LeaseRef{b[0].ID, b[0].Generation}
	// Same batch twice (response lost after commit, agent retries).
	s.SubmitResults(ctx, ag.ID, ref, mk(fetch.OutTimeout, false), false)
	s.SubmitResults(ctx, ag.ID, ref, mk(fetch.OutTimeout, false), false)
	// Lease expires; another pass of the block changes outcomes.
	s.Pool.Exec(ctx, `UPDATE blocks SET lease_expires=now()-interval '1 second'`)
	s.ExpireLeases(ctx)
	b, _ = s.LeaseBlocks(ctx, ag.ID, 1)
	if err := s.SubmitResults(ctx, ag.ID, LeaseRef{b[0].ID, b[0].Generation}, mk(fetch.OutHTTP, true), true); err != nil {
		t.Fatal(err)
	}
	cp, _ = s.GetCampaign(ctx, cp.ID)
	if cp.Outcomes[fetch.OutTimeout] != 0 || cp.Outcomes[fetch.OutHTTP] != 50 || cp.WordPress.Verified != 50 {
		t.Fatalf("counters drifted: %+v %+v", cp.Outcomes, cp.WordPress)
	}
	rec, err := s.VerifyCampaign(ctx, cp.ID)
	if err != nil || !rec.OK {
		t.Fatalf("verify: %+v %v", rec, err)
	}
}
