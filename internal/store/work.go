package store

import (
	"context"
	"encoding/json"
	"fmt"
	"net/netip"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/fahrelop/en-micro/internal/analyze"
	"github.com/fahrelop/en-micro/internal/fetch"
)

// LeaseTTL is how long a block lease lives without a heartbeat.
const LeaseTTL = 120 * time.Second

// MaxAttempts after which a block is abandoned (marked done).
const MaxAttempts = 5

// Block is a leased unit of work sent to an agent.
type Block struct {
	ID         int64           `json:"block_id"`
	CampaignID string          `json:"campaign_id"`
	Generation int             `json:"generation"`
	Options    CampaignOptions `json:"options"`
	Hosts      []string        `json:"hosts"`
	Skipped    int             `json:"skipped"` // opted-out hosts not sent
}

// LeaseBlocks hands up to n pending blocks of running campaigns to an agent.
// Opted-out hosts are filtered here, so opt-outs apply even to old datasets.
func (s *Store) LeaseBlocks(ctx context.Context, agentID string, n int) ([]Block, error) {
	optout, err := s.OptOutPatterns(ctx)
	if err != nil {
		return nil, err
	}
	var out []Block
	err = pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `UPDATE blocks b SET state=1, agent_id=$1, generation=generation+1, attempts=attempts+1, done_count=0,
			lease_expires=now()+$3::interval
			WHERE b.id IN (
				SELECT b2.id FROM blocks b2 JOIN campaigns c ON c.id=b2.campaign_id
				WHERE b2.state=0 AND c.status='running'
				ORDER BY c.created_at, b2.id
				LIMIT $2 FOR UPDATE OF b2 SKIP LOCKED)
			RETURNING b.id, b.campaign_id, b.generation, b.dataset_id, b.seq_from, b.seq_to`, agentID, n, fmt.Sprintf("%d seconds", int(LeaseTTL.Seconds())))
		if err != nil {
			return err
		}
		type leased struct {
			Block
			ds       string
			from, to int64
		}
		var ls []leased
		for rows.Next() {
			var l leased
			if err := rows.Scan(&l.ID, &l.CampaignID, &l.Generation, &l.ds, &l.from, &l.to); err != nil {
				return err
			}
			ls = append(ls, l)
		}
		if err := rows.Err(); err != nil {
			return err
		}
		for _, l := range ls {
			var opt []byte
			if err := tx.QueryRow(ctx, `SELECT options FROM campaigns WHERE id=$1`, l.CampaignID).Scan(&opt); err != nil {
				return err
			}
			json.Unmarshal(opt, &l.Options)
			hrows, err := tx.Query(ctx, `SELECT host FROM dataset_domains WHERE dataset_id=$1 AND seq BETWEEN $2 AND $3 ORDER BY seq`, l.ds, l.from, l.to)
			if err != nil {
				return err
			}
			hosts, err := pgx.CollectRows(hrows, pgx.RowTo[string])
			if err != nil {
				return err
			}
			l.Hosts = hosts[:0]
			for _, h := range hosts {
				if OptedOut(h, optout) {
					l.Skipped++
					continue
				}
				l.Hosts = append(l.Hosts, h)
			}
			out = append(out, l.Block)
		}
		return nil
	})
	return out, err
}

// OptedOut reports whether host equals or is a subdomain of any pattern.
func OptedOut(host string, patterns map[string]bool) bool {
	if len(patterns) == 0 {
		return false
	}
	for h := host; ; {
		if patterns[h] {
			return true
		}
		i := strings.IndexByte(h, '.')
		if i < 0 {
			return false
		}
		h = h[i+1:]
	}
}

// LeaseRef identifies a held lease.
type LeaseRef struct {
	BlockID    int64 `json:"block_id"`
	Generation int   `json:"generation"`
}

// RenewLeases extends held leases and returns the blocks the agent must drop
// (campaign stopped, or lease lost to expiry).
func (s *Store) RenewLeases(ctx context.Context, agentID string, held []LeaseRef) (cancel []int64, err error) {
	for _, h := range held {
		var status string
		err := s.Pool.QueryRow(ctx, `UPDATE blocks b SET lease_expires=now()+$4::interval FROM campaigns c
			WHERE b.id=$1 AND b.agent_id=$2 AND b.generation=$3 AND b.state=1 AND c.id=b.campaign_id
			RETURNING c.status`, h.BlockID, agentID, h.Generation, fmt.Sprintf("%d seconds", int(LeaseTTL.Seconds()))).Scan(&status)
		if err == pgx.ErrNoRows || (err == nil && status != "running" && status != "paused") {
			cancel = append(cancel, h.BlockID)
			if err == nil {
				// Campaign is stopping: release the lease now.
				s.Pool.Exec(ctx, `UPDATE blocks SET state=0, agent_id=NULL WHERE id=$1 AND generation=$2`, h.BlockID, h.Generation)
			}
			continue
		}
		if err != nil {
			return nil, err
		}
	}
	return cancel, s.finalizeStopping(ctx)
}

// ExpireLeases returns expired leases to the queue (or abandons blocks that
// failed too often) and finalizes stopping/completed campaigns.
func (s *Store) ExpireLeases(ctx context.Context) (int64, error) {
	tag, err := s.Pool.Exec(ctx, `UPDATE blocks SET state=CASE WHEN attempts >= $1 THEN 2 ELSE 0 END, agent_id=NULL
		WHERE state=1 AND lease_expires < now()`, MaxAttempts)
	if err != nil {
		return 0, err
	}
	if err := s.finalizeStopping(ctx); err != nil {
		return 0, err
	}
	return tag.RowsAffected(), s.completeCampaigns(ctx)
}

func (s *Store) finalizeStopping(ctx context.Context) error {
	_, err := s.Pool.Exec(ctx, `UPDATE campaigns c SET status='stopped', finished_at=now()
		WHERE status='stopping' AND NOT EXISTS (SELECT 1 FROM blocks WHERE campaign_id=c.id AND state=1)`)
	return err
}

func (s *Store) completeCampaigns(ctx context.Context) error {
	_, err := s.Pool.Exec(ctx, `UPDATE campaigns c SET status='completed', finished_at=now()
		WHERE status IN ('running','paused') AND NOT EXISTS (SELECT 1 FROM blocks WHERE campaign_id=c.id AND state<>2)`)
	return err
}

// SubmitResults stores a batch for a leased block. final marks the block done.
// It returns ErrConflict if the lease is no longer held by this agent
// (fenced by generation), so a stale agent can never overwrite newer work.
func (s *Store) SubmitResults(ctx context.Context, agentID string, ref LeaseRef, results []fetch.Result, final bool) error {
	return pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var campaignID string
		err := tx.QueryRow(ctx, `SELECT campaign_id FROM blocks WHERE id=$1 AND agent_id=$2 AND generation=$3 AND state=1 FOR UPDATE`,
			ref.BlockID, agentID, ref.Generation).Scan(&campaignID)
		if err == pgx.ErrNoRows {
			return fmt.Errorf("%w: lease lost", ErrConflict)
		}
		if err != nil {
			return err
		}
		if len(results) > 0 {
			if err := insertResults(ctx, tx, campaignID, results); err != nil {
				return err
			}
		}
		if final {
			_, err = tx.Exec(ctx, `UPDATE blocks SET state=2, done_count=seq_to-seq_from+1, lease_expires=NULL WHERE id=$1`, ref.BlockID)
		} else {
			_, err = tx.Exec(ctx, `UPDATE blocks SET done_count=done_count+$2, lease_expires=now()+$3::interval WHERE id=$1`,
				ref.BlockID, len(results), fmt.Sprintf("%d seconds", int(LeaseTTL.Seconds())))
		}
		if err != nil {
			return err
		}
		if final {
			_, err = tx.Exec(ctx, `UPDATE campaigns c SET status=CASE WHEN status='stopping' THEN 'stopped' ELSE 'completed' END, finished_at=now()
				WHERE id=$1 AND status IN ('running','paused','stopping') AND NOT EXISTS (SELECT 1 FROM blocks WHERE campaign_id=c.id AND state<>2)`, campaignID)
		}
		return err
	})
}

// WordPressFinding extracts the WordPress finding of a result, if any.
func WordPressFinding(r *fetch.Result) *analyze.Finding {
	for i := range r.Findings {
		if r.Findings[i].Tech == "wordpress" {
			return &r.Findings[i]
		}
	}
	return nil
}

// wpKey returns the counter key of a stored WordPress verdict ("" if none).
func wpKey(verdict *string) string {
	if verdict != nil && (*verdict == analyze.Verified || *verdict == analyze.Probable) {
		return "wp:" + *verdict
	}
	return ""
}

// insertResults upserts a batch and moves counters by deltas only, so a
// retried batch or a re-scanned block never double-counts (invariant: the
// outcome counters always equal GROUP BY outcome over results).
func insertResults(ctx context.Context, tx pgx.Tx, campaignID string, results []fetch.Result) error {
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE IF NOT EXISTS res_stage (LIKE results) ON COMMIT DELETE ROWS`); err != nil {
		return err
	}
	minute := time.Now().UTC().Truncate(time.Minute)
	type inv struct {
		host, verdict, version, server string
		ip                             *netip.Addr
		comps                          []string
		seen                           time.Time
	}
	var invs []inv
	var wpSeen int64
	rows := make([][]any, 0, len(results))
	seen := map[string]bool{}
	for i := range results {
		r := &results[i]
		if seen[r.Host] {
			continue
		}
		seen[r.Host] = true
		var ip *netip.Addr
		if a, err := netip.ParseAddr(r.IP); err == nil {
			ip = &a
		}
		var headers, wp, timing, tlsInfo []byte
		if r.TLS != nil {
			tlsInfo, _ = json.Marshal(r.TLS)
		}
		if len(r.Headers) > 0 {
			headers, _ = json.Marshal(r.Headers)
		}
		if f := WordPressFinding(r); f != nil && f.Verdict != analyze.Unknown {
			wp, _ = json.Marshal(f)
			if f.Verdict == analyze.Verified || f.Verdict == analyze.Probable {
				wpSeen++
				invs = append(invs, inv{host: strings.TrimPrefix(r.Host, "www."), verdict: f.Verdict, version: f.Version,
					server: r.Headers["Server"], ip: ip, comps: f.Components, seen: r.FetchedAt})
			}
		}
		if r.Status != 0 || r.IP != "" { // DNS failures carry no useful timing: keep rows small
			timing, _ = json.Marshal(r.Timing)
		}
		var status *int
		if r.Status != 0 {
			status = &r.Status
		}
		var final *string
		if r.FinalURL != "" {
			final = &r.FinalURL
		}
		fetched := r.FetchedAt
		if fetched.IsZero() {
			fetched = time.Now().UTC()
		}
		rows = append(rows, []any{campaignID, r.Host, r.Outcome, status, final, ip, nullJSON(headers), nullJSON(wp), nullJSON(timing), fetched, nullJSON(tlsInfo)})
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"res_stage"},
		[]string{"campaign_id", "host", "outcome", "status", "final_url", "ip", "headers", "wordpress", "timing", "fetched_at", "tls"},
		pgx.CopyFromRows(rows)); err != nil {
		return err
	}
	// 1) Lock the rows this batch will overwrite, in host order (deadlock-free),
	// and remember their outcome/verdict. A separate statement is required:
	// a locking CTE in the same statement as the upsert skips rows it updates.
	type prev struct{ outcome, verdict *string }
	old := map[string]prev{}
	lr, err := tx.Query(ctx, `SELECT r.host, r.outcome, r.wordpress->>'verdict' FROM results r
		JOIN res_stage s ON s.campaign_id=r.campaign_id AND s.host=r.host
		ORDER BY r.host FOR UPDATE OF r`)
	if err != nil {
		return err
	}
	var h string
	var po, pv *string
	if _, err := pgx.ForEachRow(lr, []any{&h, &po, &pv}, func() error { old[h] = prev{po, pv}; return nil }); err != nil {
		return err
	}
	// 2) Upsert; xmax=0 identifies true inserts.
	dr, err := tx.Query(ctx, `INSERT INTO results SELECT * FROM res_stage ORDER BY host
		ON CONFLICT (campaign_id, host) DO UPDATE SET
		outcome=EXCLUDED.outcome, status=EXCLUDED.status, final_url=EXCLUDED.final_url, ip=EXCLUDED.ip, headers=EXCLUDED.headers,
		wordpress=EXCLUDED.wordpress, timing=EXCLUDED.timing, fetched_at=EXCLUDED.fetched_at, tls=EXCLUDED.tls
		RETURNING host, outcome, wordpress->>'verdict', (xmax = 0)`)
	if err != nil {
		return err
	}
	delta := map[string]int64{}
	var newOutcome string
	var newVerdict *string
	var inserted bool
	_, err = pgx.ForEachRow(dr, []any{&h, &newOutcome, &newVerdict, &inserted}, func() error {
		p, hadOld := old[h]
		switch {
		case inserted:
			delta[newOutcome]++
			if k := wpKey(newVerdict); k != "" {
				delta[k]++
			}
		case hadOld:
			delta[*p.outcome]--
			delta[newOutcome]++
			if k := wpKey(p.verdict); k != "" {
				delta[k]--
			}
			if k := wpKey(newVerdict); k != "" {
				delta[k]++
			}
		default:
			// Row inserted concurrently by another transaction after step 1
			// (same host in two datasets of one campaign): it counted the
			// host; skip rather than double-count.
		}
		return nil
	})
	if err != nil {
		return err
	}
	keys := make([]string, 0, len(delta))
	vals := make([]int64, 0, len(delta))
	for k, v := range delta {
		if v != 0 {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys) // fixed lock order across concurrent batches
	for _, k := range keys {
		vals = append(vals, delta[k])
	}
	if len(keys) > 0 {
		if _, err := tx.Exec(ctx, `INSERT INTO campaign_outcomes (campaign_id, outcome, count)
			SELECT $1, k, v FROM unnest($2::text[], $3::bigint[]) AS t(k, v) ORDER BY k
			ON CONFLICT (campaign_id, outcome) DO UPDATE SET count = campaign_outcomes.count + EXCLUDED.count`, campaignID, keys, vals); err != nil {
			return err
		}
	}
	// Throughput counter: counts work done (including re-scans); it is a rate, not a total.
	if _, err := tx.Exec(ctx, `INSERT INTO campaign_minutes VALUES ($1,$2,$3,$4) ON CONFLICT (campaign_id,minute) DO UPDATE SET done=campaign_minutes.done+EXCLUDED.done, wordpress=campaign_minutes.wordpress+EXCLUDED.wordpress`,
		campaignID, minute, int64(len(rows)), wpSeen); err != nil {
		return err
	}
	sort.Slice(invs, func(i, j int) bool { return invs[i].host < invs[j].host })
	batch := &pgx.Batch{}
	invSeen := map[string]bool{}
	for _, v := range invs {
		if invSeen[v.host] {
			continue
		}
		invSeen[v.host] = true
		comps := v.comps
		if comps == nil {
			comps = []string{}
		}
		batch.Queue(`INSERT INTO wp_inventory(host,verdict,version,components,ip,server,campaign_id,first_seen,last_seen)
			VALUES ($1,$2,NULLIF($3,''),$4,$5,NULLIF($6,''),$7,$8,$8)
			ON CONFLICT (host) DO UPDATE SET
			  verdict=CASE WHEN wp_inventory.verdict='verified' AND EXCLUDED.verdict='probable' AND wp_inventory.last_seen > now()-interval '30 days' THEN wp_inventory.verdict ELSE EXCLUDED.verdict END,
			  version=COALESCE(EXCLUDED.version, wp_inventory.version),
			  components=CASE WHEN cardinality(EXCLUDED.components)>0 THEN EXCLUDED.components ELSE wp_inventory.components END,
			  ip=COALESCE(EXCLUDED.ip, wp_inventory.ip), server=COALESCE(EXCLUDED.server, wp_inventory.server),
			  campaign_id=EXCLUDED.campaign_id, last_seen=GREATEST(wp_inventory.last_seen, EXCLUDED.last_seen)`,
			v.host, v.verdict, v.version, comps, v.ip, v.server, campaignID, v.seen)
	}
	if batch.Len() > 0 {
		if err := tx.SendBatch(ctx, batch).Close(); err != nil {
			return err
		}
	}
	return upsertAssets(ctx, tx, assetRows(campaignID, results))
}

func nullJSON(b []byte) any {
	if len(b) == 0 {
		return nil
	}
	return b
}
