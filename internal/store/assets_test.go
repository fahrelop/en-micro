package store

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/fahrelop/en-micro/internal/analyze"
	"github.com/fahrelop/en-micro/internal/fetch"
)

func TestAssetsUpsert(t *testing.T) {
	s := testDB(t)
	ctx := context.Background()
	hosts := []string{"joomla.org", "wp.org", "dead.org", "plain.org", "www.both.org", "both.org", "x5.org", "shop.x5.org", "notx5.org"}
	ds, _ := s.CreateDataset(ctx, "t", "upload", nil)
	s.LoadDomains(ctx, ds.ID, list(hosts))
	s.DatasetStored(ctx, ds.ID, int64(len(hosts)), 0, 0, 1, "x", "y")
	cp, _ := s.CreateCampaign(ctx, "c", []string{ds.ID}, CampaignOptions{})
	ag, _, _ := s.CreateAgent(ctx, "a", nil)

	t0 := time.Now().UTC().Truncate(time.Millisecond)
	http := func(h string, at time.Time, f ...analyze.Finding) fetch.Result {
		return fetch.Result{Host: h, Outcome: fetch.OutHTTP, Status: 200, IP: "93.184.216.34", FinalURL: "https://" + h + "/",
			Headers: map[string]string{"Server": "nginx", "X-Powered-By": "PHP/8.2"}, FetchedAt: at, Findings: f}
	}
	joomla := analyze.Finding{Tech: "joomla", Category: "cms", Verdict: analyze.Verified, Version: "4.2"}
	wp := analyze.Finding{Tech: "wordpress", Category: "cms", Verdict: analyze.Verified, Version: "6.6.2", Components: []string{"plugin:woocommerce"}}
	noCMS := analyze.Finding{Tech: "cms", Category: "cms", Verdict: analyze.NoEvidence}
	first := []fetch.Result{
		http("joomla.org", t0, analyze.Finding{Tech: "wordpress", Verdict: analyze.NoEvidence}, joomla),
		http("wp.org", t0, wp, noCMS),
		{Host: "dead.org", Outcome: fetch.OutTimeout, FetchedAt: t0},
		http("plain.org", t0, noCMS),
		http("www.both.org", t0.Add(-time.Second), noCMS),
		http("both.org", t0, joomla),
		http("x5.org", t0), http("shop.x5.org", t0), http("notx5.org", t0),
	}
	submit := func(res []fetch.Result, final bool) {
		t.Helper()
		b, err := s.LeaseBlocks(ctx, ag.ID, 1)
		if err != nil || len(b) != 1 {
			t.Fatalf("lease: %v %v", b, err)
		}
		ref := LeaseRef{b[0].ID, b[0].Generation}
		if err := s.SubmitResults(ctx, ag.ID, ref, res, false); err != nil {
			t.Fatal(err)
		}
		if err := s.SubmitResults(ctx, ag.ID, ref, res, final); err != nil { // retried batch
			t.Fatal(err)
		}
		if !final {
			s.Pool.Exec(ctx, `UPDATE blocks SET lease_expires=now()-interval '1 second'`)
			s.ExpireLeases(ctx)
		}
	}
	submit(first, false)

	count := func() int {
		var n int
		s.Pool.QueryRow(ctx, `SELECT count(*) FROM assets`).Scan(&n)
		return n
	}
	if n := count(); n != 7 { // all HTTP responses; dead.org has none; www.both.org merged into both.org
		t.Fatalf("assets = %d, want 7", n)
	}
	a, err := s.GetAsset(ctx, "joomla.org")
	if err != nil || *a.CMS != "joomla" || *a.CMSVerdict != analyze.Verified || !slices.Equal(a.Techs, []string{"joomla"}) || a.TechVersions["joomla"] != "4.2" ||
		*a.Server != "nginx" || *a.PoweredBy != "PHP/8.2" || *a.IP != "93.184.216.34" {
		t.Fatalf("joomla.org: %+v %v", a, err)
	}
	if a, _ := s.GetAsset(ctx, "www.wp.org"); *a.CMS != "wordpress" || !slices.Equal(a.Components, []string{"plugin:woocommerce"}) {
		t.Fatalf("wp.org: %+v", a)
	}
	if a, _ := s.GetAsset(ctx, "plain.org"); a.CMS != nil || len(a.Techs) != 0 {
		t.Fatalf("plain.org: %+v", a)
	}
	if a, _ := s.GetAsset(ctx, "both.org"); a.CMS == nil || *a.CMS != "joomla" { // the later fetch of the pair wins
		t.Fatalf("both.org: %+v", a)
	}

	// A newer scan replaces the tech set; a WordPress re-scan without
	// component collection keeps the components already known.
	t1 := t0.Add(time.Hour)
	drupal := analyze.Finding{Tech: "drupal", Category: "cms", Verdict: analyze.Probable}
	wpFast := analyze.Finding{Tech: "wordpress", Category: "cms", Verdict: analyze.Verified, Version: "6.7"}
	submit([]fetch.Result{http("joomla.org", t1, drupal), http("wp.org", t1, wpFast, noCMS)}, false)
	a, _ = s.GetAsset(ctx, "joomla.org")
	if *a.CMS != "drupal" || *a.CMSVerdict != analyze.Probable || !slices.Equal(a.Techs, []string{"drupal"}) || len(a.TechVersions) != 0 || !a.FirstSeen.Equal(t0) || !a.LastSeen.Equal(t1) {
		t.Fatalf("joomla.org after re-scan: %+v", a)
	}
	if a, _ := s.GetAsset(ctx, "wp.org"); a.TechVersions["wordpress"] != "6.7" || !slices.Equal(a.Components, []string{"plugin:woocommerce"}) {
		t.Fatalf("wp.org after fast re-scan: %+v", a)
	}

	// A late batch with older data changes nothing.
	submit([]fetch.Result{http("joomla.org", t0.Add(time.Minute), joomla)}, true)
	if a, _ := s.GetAsset(ctx, "joomla.org"); *a.CMS != "drupal" {
		t.Fatalf("older batch overwrote newer data: %+v", a)
	}

	// Opt-out removes the domain and its subdomains, not look-alikes.
	if _, err := s.AddOptOut(ctx, "x5.org", "owner request"); err != nil {
		t.Fatal(err)
	}
	for h, want := range map[string]bool{"x5.org": false, "shop.x5.org": false, "notx5.org": true} {
		if _, err := s.GetAsset(ctx, h); (err == nil) != want {
			t.Errorf("%s present=%v, want %v", h, err == nil, want)
		}
	}
	if rec, err := s.VerifyCampaign(ctx, cp.ID); err != nil || !rec.OK {
		t.Fatalf("verify: %+v %v", rec, err)
	}
}
