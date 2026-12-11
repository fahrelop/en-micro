package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

// BlockSize is the number of hosts in one work unit.
const BlockSize = 2000

// CampaignOptions control a scan.
type CampaignOptions struct {
	Components bool `json:"components"`
	OnlyNew    bool `json:"only_new"`
}

// Campaign with live counters.
type Campaign struct {
	ID             string           `json:"id"`
	Name           string           `json:"name"`
	Status         string           `json:"status"`
	DatasetIDs     []string         `json:"dataset_ids"`
	Options        CampaignOptions  `json:"options"`
	Total          int64            `json:"total"`
	Done           int64            `json:"done"`
	Pending        int64            `json:"pending"`
	Leased         int64            `json:"leased"`
	Outcomes       map[string]int64 `json:"outcomes"`
	WordPress      WPCounts         `json:"wordpress"`
	HostsPerSecond float64          `json:"hosts_per_second"`
	ETASeconds     *int64           `json:"eta_seconds"`
	CreatedAt      time.Time        `json:"created_at"`
	StartedAt      *time.Time       `json:"started_at"`
	FinishedAt     *time.Time       `json:"finished_at"`
}

// WPCounts are WordPress verdict counters.
type WPCounts struct {
	Verified int64 `json:"verified"`
	Probable int64 `json:"probable"`
}

const wpVerifiedKey, wpProbableKey = "wp:verified", "wp:probable"

// CreateCampaign creates a running campaign and its work blocks.
func (s *Store) CreateCampaign(ctx context.Context, name string, datasetIDs []string, opt CampaignOptions) (Campaign, error) {
	if len(datasetIDs) == 0 {
		return Campaign{}, fmt.Errorf("%w: no datasets selected", ErrConflict)
	}
	id := NewID("cp")
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		var total int64
		for _, ds := range datasetIDs {
			var status string
			var n int64
			if err := tx.QueryRow(ctx, `SELECT status, domains FROM datasets WHERE id=$1`, ds).Scan(&status, &n); err != nil {
				return fmt.Errorf("dataset %s: %w", ds, notFound(err))
			}
			if status != "ready" {
				return fmt.Errorf("%w: dataset %s is %s", ErrConflict, ds, status)
			}
			total += n
		}
		optJSON, _ := json.Marshal(opt)
		if _, err := tx.Exec(ctx, `INSERT INTO campaigns(id,name,status,dataset_ids,options,total,started_at) VALUES ($1,$2,'running',$3,$4,$5,now())`,
			id, name, datasetIDs, optJSON, total); err != nil {
			return err
		}
		for _, ds := range datasetIDs {
			if _, err := tx.Exec(ctx, `INSERT INTO blocks(campaign_id,dataset_id,seq_from,seq_to)
				SELECT $1, $2, g, LEAST(g + $3 - 1, d.domains) FROM datasets d, generate_series(1, d.domains, $3) g WHERE d.id=$2`,
				id, ds, BlockSize); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return Campaign{}, err
	}
	return s.GetCampaign(ctx, id)
}

const campaignCols = `id,name,status,dataset_ids,options,total,created_at,started_at,finished_at`

func scanCampaign(row pgx.Row) (Campaign, error) {
	var c Campaign
	var opt []byte
	err := row.Scan(&c.ID, &c.Name, &c.Status, &c.DatasetIDs, &opt, &c.Total, &c.CreatedAt, &c.StartedAt, &c.FinishedAt)
	if err == nil {
		json.Unmarshal(opt, &c.Options)
	}
	return c, notFound(err)
}

// GetCampaign returns a campaign with counters.
func (s *Store) GetCampaign(ctx context.Context, id string) (Campaign, error) {
	c, err := scanCampaign(s.Pool.QueryRow(ctx, `SELECT `+campaignCols+` FROM campaigns WHERE id=$1`, id))
	if err != nil {
		return c, err
	}
	return c, s.fillCounters(ctx, &c)
}

// ListCampaigns lists campaigns newest first.
func (s *Store) ListCampaigns(ctx context.Context, status string, limit int, cursor string) ([]Campaign, string, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+campaignCols+` FROM campaigns WHERE ($1='' OR status=$1) AND ($2='' OR id<$2) ORDER BY id DESC LIMIT $3`, status, cursor, limit+1)
	if err != nil {
		return nil, "", err
	}
	out, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Campaign, error) { return scanCampaign(r) })
	if err != nil {
		return nil, "", err
	}
	next := ""
	if len(out) > limit {
		out = out[:limit]
		next = out[limit-1].ID
	}
	for i := range out {
		if err := s.fillCounters(ctx, &out[i]); err != nil {
			return nil, "", err
		}
	}
	return out, next, nil
}

func (s *Store) fillCounters(ctx context.Context, c *Campaign) error {
	err := s.Pool.QueryRow(ctx, `SELECT
		COALESCE(sum(CASE WHEN state=2 THEN seq_to-seq_from+1 ELSE done_count END),0),
		COALESCE(sum(CASE WHEN state=0 THEN seq_to-seq_from+1 END),0),
		COALESCE(sum(CASE WHEN state=1 THEN seq_to-seq_from+1-done_count END),0)
		FROM blocks WHERE campaign_id=$1`, c.ID).Scan(&c.Done, &c.Pending, &c.Leased)
	if err != nil {
		return err
	}
	c.Outcomes = map[string]int64{}
	rows, err := s.Pool.Query(ctx, `SELECT outcome, count FROM campaign_outcomes WHERE campaign_id=$1`, c.ID)
	if err != nil {
		return err
	}
	var k string
	var v int64
	_, err = pgx.ForEachRow(rows, []any{&k, &v}, func() error {
		switch k {
		case wpVerifiedKey:
			c.WordPress.Verified = v
		case wpProbableKey:
			c.WordPress.Probable = v
		default:
			c.Outcomes[k] = v
		}
		return nil
	})
	if err != nil {
		return err
	}
	// Rate over the last 5 complete-ish minutes.
	var done int64
	var first *time.Time
	if err := s.Pool.QueryRow(ctx, `SELECT COALESCE(sum(done),0), min(minute) FROM campaign_minutes WHERE campaign_id=$1 AND minute > now() - interval '5 minutes'`, c.ID).Scan(&done, &first); err != nil {
		return err
	}
	if first != nil && done > 0 {
		secs := time.Since(*first).Seconds()
		if secs < 60 {
			secs = 60
		}
		c.HostsPerSecond = float64(done) / secs
		if c.Status == "running" && c.HostsPerSecond > 0 {
			eta := int64(float64(c.Total-c.Done) / c.HostsPerSecond)
			c.ETASeconds = &eta
		}
	}
	return nil
}

// SetCampaignStatus applies pause / resume / stop.
func (s *Store) SetCampaignStatus(ctx context.Context, id, action string) (Campaign, error) {
	var q string
	switch action {
	case "pause":
		q = `UPDATE campaigns SET status='paused' WHERE id=$1 AND status='running'`
	case "resume":
		q = `UPDATE campaigns SET status='running' WHERE id=$1 AND status='paused'`
	case "stop":
		q = `UPDATE campaigns SET status=CASE WHEN EXISTS(SELECT 1 FROM blocks WHERE campaign_id=$1 AND state=1) THEN 'stopping' ELSE 'stopped' END,
			finished_at=CASE WHEN EXISTS(SELECT 1 FROM blocks WHERE campaign_id=$1 AND state=1) THEN NULL ELSE now() END
			WHERE id=$1 AND status IN ('running','paused','queued')`
	default:
		return Campaign{}, fmt.Errorf("%w: unknown action %q", ErrConflict, action)
	}
	tag, err := s.Pool.Exec(ctx, q, id)
	if err != nil {
		return Campaign{}, err
	}
	if tag.RowsAffected() == 0 {
		c, err := s.GetCampaign(ctx, id)
		if err != nil {
			return c, err
		}
		return c, fmt.Errorf("%w: cannot %s a %s campaign", ErrConflict, action, c.Status)
	}
	return s.GetCampaign(ctx, id)
}

// TimePoint is one chart point.
type TimePoint struct {
	T                  time.Time `json:"t"`
	HostsPerSecond     float64   `json:"hosts_per_second"`
	WordPressPerMinute int64     `json:"wordpress_per_minute"`
}

// Timeseries returns per-minute throughput.
func (s *Store) Timeseries(ctx context.Context, campaignID string, minutes int) ([]TimePoint, error) {
	rows, err := s.Pool.Query(ctx, `SELECT minute, done, wordpress FROM campaign_minutes WHERE ($1='' OR campaign_id=$1) AND minute > now() - make_interval(mins => $2) ORDER BY minute`, campaignID, minutes)
	if err != nil {
		return nil, err
	}
	agg := map[time.Time]*TimePoint{}
	var order []time.Time
	var t time.Time
	var done, wp int64
	_, err = pgx.ForEachRow(rows, []any{&t, &done, &wp}, func() error {
		p := agg[t]
		if p == nil {
			p = &TimePoint{T: t}
			agg[t] = p
			order = append(order, t)
		}
		p.HostsPerSecond += float64(done) / 60
		p.WordPressPerMinute += wp
		return nil
	})
	out := make([]TimePoint, 0, len(order))
	for _, t := range order {
		out = append(out, *agg[t])
	}
	return out, err
}
