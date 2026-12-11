package store

import (
	"context"
	"fmt"
	"time"
)

// PruneResults deletes per-host result rows of campaigns that finished more
// than maxAge ago, in chunks so it never holds long locks. Campaign counters
// and the WordPress inventory are kept. Returns rows deleted.
func (s *Store) PruneResults(ctx context.Context, maxAge time.Duration) (int64, error) {
	if maxAge <= 0 {
		return 0, nil
	}
	cutoff := fmt.Sprintf("%d seconds", int64(maxAge.Seconds()))
	var total int64
	for ctx.Err() == nil {
		tag, err := s.Pool.Exec(ctx, `DELETE FROM results WHERE ctid IN (
			SELECT r.ctid FROM results r JOIN campaigns c ON c.id=r.campaign_id
			WHERE c.finished_at < now() - $1::interval LIMIT 20000)`, cutoff)
		if err != nil {
			return total, err
		}
		total += tag.RowsAffected()
		if tag.RowsAffected() == 0 {
			break
		}
	}
	return total, ctx.Err()
}

// Reconciliation is the outcome of VerifyCampaign.
type Reconciliation struct {
	CampaignID string  `json:"campaign_id"`
	Checks     []Check `json:"checks"`
	OK         bool    `json:"ok"`
}

// Check is one reconciliation assertion.
type Check struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

// VerifyCampaign checks a finished campaign's invariants: no work left, every
// host accounted for, and counters equal to the stored results.
func (s *Store) VerifyCampaign(ctx context.Context, id string) (Reconciliation, error) {
	rec := Reconciliation{CampaignID: id, OK: true}
	add := func(name string, ok bool, format string, a ...any) {
		rec.Checks = append(rec.Checks, Check{Name: name, OK: ok, Detail: fmt.Sprintf(format, a...)})
		rec.OK = rec.OK && ok
	}
	c, err := s.GetCampaign(ctx, id)
	if err != nil {
		return rec, err
	}
	finished := c.Status == "completed" || c.Status == "stopped"
	add("campaign finished", finished, "status=%s", c.Status)
	var pending, leased int64
	s.Pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE state=0), count(*) FILTER (WHERE state=1) FROM blocks WHERE campaign_id=$1`, id).Scan(&pending, &leased)
	add("no leased blocks", leased == 0, "leased=%d", leased)
	if c.Status == "completed" {
		add("all hosts done", c.Done == c.Total && pending == 0, "done=%d total=%d pending_blocks=%d", c.Done, c.Total, pending)
	}
	var rows int64
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FROM results WHERE campaign_id=$1`, id).Scan(&rows); err != nil {
		return rec, err
	}
	add("results ≤ total", rows <= c.Total, "results=%d total=%d (difference = opted-out, abandoned or duplicate hosts)", rows, c.Total)
	actual := map[string]int64{}
	r, err := s.Pool.Query(ctx, `SELECT outcome, count(*) FROM results WHERE campaign_id=$1 GROUP BY outcome
		UNION ALL SELECT 'wp:'||(wordpress->>'verdict'), count(*) FROM results WHERE campaign_id=$1 AND wordpress->>'verdict' IN ('verified','probable') GROUP BY 1`, id)
	if err != nil {
		return rec, err
	}
	var k string
	var v int64
	for r.Next() {
		if err := r.Scan(&k, &v); err != nil {
			return rec, err
		}
		actual[k] = v
	}
	stored := map[string]int64{}
	for k, v := range c.Outcomes {
		stored[k] = v
	}
	stored["wp:verified"], stored["wp:probable"] = c.WordPress.Verified, c.WordPress.Probable
	keys := map[string]bool{}
	for k := range actual {
		keys[k] = true
	}
	for k := range stored {
		keys[k] = true
	}
	mismatch := ""
	for k := range keys {
		if actual[k] != stored[k] {
			mismatch += fmt.Sprintf(" %s: counter=%d results=%d;", k, stored[k], actual[k])
		}
	}
	add("counters match results", mismatch == "", "%s", map[bool]string{true: "all equal", false: mismatch}[mismatch == ""])
	return rec, nil
}
