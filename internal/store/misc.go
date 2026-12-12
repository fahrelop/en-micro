package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"
)

// ---------- settings ----------

// Settings are operator-tunable scan settings.
type Settings struct {
	UserAgent  string `json:"user_agent"`
	InfoURL    string `json:"info_url"`
	AbuseEmail string `json:"abuse_email"`
	PerIPLimit int    `json:"per_ip_limit"`
	TimeoutMS  int    `json:"timeout_ms"`
	MaxBodyKB  int    `json:"max_body_kb"`
}

// DefaultSettings are used until an operator saves settings.
var DefaultSettings = Settings{UserAgent: "", InfoURL: "", AbuseEmail: "", PerIPLimit: 4, TimeoutMS: 8000, MaxBodyKB: 64}

// GetJSON loads a settings key into v, leaving v unchanged if missing.
func (s *Store) GetJSON(ctx context.Context, key string, v any) error {
	var raw []byte
	err := s.Pool.QueryRow(ctx, `SELECT value FROM settings WHERE key=$1`, key).Scan(&raw)
	if err == pgx.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, v)
}

// PutJSON stores a settings key.
func (s *Store) PutJSON(ctx context.Context, key string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	_, err = s.Pool.Exec(ctx, `INSERT INTO settings VALUES ($1,$2) ON CONFLICT (key) DO UPDATE SET value=EXCLUDED.value`, key, raw)
	return err
}

// GetSettings returns scan settings with defaults.
func (s *Store) GetSettings(ctx context.Context) (Settings, error) {
	v := DefaultSettings
	err := s.GetJSON(ctx, "scan", &v)
	return v, err
}

// ---------- opt-out ----------

// OptOut is one opt-out entry.
type OptOut struct {
	ID        int64     `json:"id,string"` // contract: IDs are strings
	Pattern   string    `json:"pattern"`
	Reason    *string   `json:"reason"`
	CreatedAt time.Time `json:"created_at"`
}

// OptOutPatterns returns all patterns as a set.
func (s *Store) OptOutPatterns(ctx context.Context) (map[string]bool, error) {
	rows, err := s.Pool.Query(ctx, `SELECT pattern FROM optout`)
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, pgx.RowTo[string])
	m := make(map[string]bool, len(list))
	for _, p := range list {
		m[p] = true
	}
	return m, err
}

// ListOptOut lists entries.
func (s *Store) ListOptOut(ctx context.Context, q string, limit int, cursor int64) ([]OptOut, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,pattern,reason,created_at FROM optout WHERE ($1='' OR pattern ILIKE '%'||$1||'%') AND ($2=0 OR id<$2) ORDER BY id DESC LIMIT $3`, q, cursor, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[OptOut])
}

// AddOptOut inserts a pattern.
func (s *Store) AddOptOut(ctx context.Context, pattern, reason string) (OptOut, error) {
	var o OptOut
	err := pgx.BeginFunc(ctx, s.Pool, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `INSERT INTO optout(pattern,reason) VALUES ($1,NULLIF($2,'')) ON CONFLICT (pattern) DO UPDATE SET reason=EXCLUDED.reason RETURNING id,pattern,reason,created_at`, pattern, reason).
			Scan(&o.ID, &o.Pattern, &o.Reason, &o.CreatedAt); err != nil {
			return err
		}
		return deleteAssetsUnder(ctx, tx, pattern) // hidden from search at once, not only from future scans
	})
	return o, err
}

// DeleteOptOut removes a pattern.
func (s *Store) DeleteOptOut(ctx context.Context, id int64) error {
	tag, err := s.Pool.Exec(ctx, `DELETE FROM optout WHERE id=$1`, id)
	if err == nil && tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return err
}

// ---------- audit ----------

// AuditEntry is one admin action.
type AuditEntry struct {
	ID        int64           `json:"id,string"` // contract: IDs are strings
	Actor     string          `json:"actor"`
	Action    string          `json:"action"`
	Target    *string         `json:"target"`
	Details   json.RawMessage `json:"details"`
	CreatedAt time.Time       `json:"created_at"`
}

// Audit records an action; failures are ignored by callers on purpose.
func (s *Store) Audit(ctx context.Context, actor, action, target string, details any) {
	raw, _ := json.Marshal(details)
	s.Pool.Exec(ctx, `INSERT INTO audit(actor,action,target,details) VALUES ($1,$2,NULLIF($3,''),$4)`, actor, action, target, raw)
}

// ListAudit lists entries newest first.
func (s *Store) ListAudit(ctx context.Context, limit int, cursor int64) ([]AuditEntry, error) {
	rows, err := s.Pool.Query(ctx, `SELECT id,actor,action,target,details,created_at FROM audit WHERE ($1=0 OR id<$1) ORDER BY id DESC LIMIT $2`, cursor, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[AuditEntry])
}

// ---------- admin auth ----------

func hashToken(t string) string {
	h := sha256.Sum256([]byte(t))
	return hex.EncodeToString(h[:])
}

// RandomToken returns a 256-bit hex token.
func RandomToken() string {
	var b [32]byte
	rand.Read(b[:])
	return hex.EncodeToString(b[:])
}

// EnsureAdmin creates or updates an admin user's password.
func (s *Store) EnsureAdmin(ctx context.Context, username, password string) error {
	h, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	_, err = s.Pool.Exec(ctx, `INSERT INTO admin_users VALUES ($1,$2) ON CONFLICT (username) DO UPDATE SET password_hash=EXCLUDED.password_hash`, username, string(h))
	return err
}

// Login checks a password and creates a session token.
func (s *Store) Login(ctx context.Context, username, password string, ttl time.Duration) (string, error) {
	var hash string
	err := s.Pool.QueryRow(ctx, `SELECT password_hash FROM admin_users WHERE username=$1`, username).Scan(&hash)
	if err != nil || bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) != nil {
		return "", ErrNotFound
	}
	tok := RandomToken()
	_, err = s.Pool.Exec(ctx, `INSERT INTO sessions VALUES ($1,$2,now()+$3::interval)`, hashToken(tok), username, fmt.Sprintf("%d seconds", int(ttl.Seconds())))
	s.Pool.Exec(ctx, `DELETE FROM sessions WHERE expires_at < now()`)
	return tok, err
}

// SessionUser resolves a session token.
func (s *Store) SessionUser(ctx context.Context, token string) (string, error) {
	var u string
	err := s.Pool.QueryRow(ctx, `SELECT username FROM sessions WHERE token_hash=$1 AND expires_at > now()`, hashToken(token)).Scan(&u)
	return u, notFound(err)
}

// Logout deletes a session.
func (s *Store) Logout(ctx context.Context, token string) error {
	_, err := s.Pool.Exec(ctx, `DELETE FROM sessions WHERE token_hash=$1`, hashToken(token))
	return err
}

// ---------- agents ----------

// AgentStats are reported by heartbeats.
type AgentStats struct {
	HostsPerSecond float64            `json:"hosts_per_second"`
	Concurrency    map[string]int     `json:"concurrency"`
	CPUPercent     float64            `json:"cpu_percent"`
	MemPercent     float64            `json:"mem_percent"`
	NetMbps        map[string]float64 `json:"net_mbps"`
	Leased         int                `json:"leased"`
	Done           int64              `json:"done"`
}

// Agent is a registered scan process.
type Agent struct {
	ID            string     `json:"id"`
	Name          string     `json:"name"`
	DropletID     *int64     `json:"droplet_id"`
	IP            string     `json:"ip"`      // "" until the first hello
	Version       string     `json:"version"` // "" until the first hello
	Online        bool       `json:"online"`
	LastHeartbeat *time.Time `json:"last_heartbeat"`
	AgentStats
	CreatedAt time.Time `json:"created_at"`
}

// OnlineWindow after the last heartbeat during which an agent is online.
const OnlineWindow = 45 * time.Second

// CreateAgent registers an agent and returns its one-time token.
func (s *Store) CreateAgent(ctx context.Context, name string, dropletID *int64) (Agent, string, error) {
	tok := "ema_" + RandomToken()
	id := NewID("ag")
	_, err := s.Pool.Exec(ctx, `INSERT INTO agents(id,name,token_hash,droplet_id) VALUES ($1,$2,$3,$4)`, id, name, hashToken(tok), dropletID)
	if err != nil {
		return Agent{}, "", err
	}
	a, err := s.GetAgent(ctx, id)
	return a, tok, err
}

const agentCols = `id,name,droplet_id,COALESCE(ip,''),COALESCE(version,''),last_heartbeat,stats,created_at`

func scanAgent(row pgx.Row) (Agent, error) {
	var a Agent
	var stats []byte
	err := row.Scan(&a.ID, &a.Name, &a.DropletID, &a.IP, &a.Version, &a.LastHeartbeat, &stats, &a.CreatedAt)
	if err == nil {
		json.Unmarshal(stats, &a.AgentStats)
		// The UI contract has no nulls here: a droplet's agent is listed
		// before its first heartbeat (docs/api.md, Agents).
		if a.Concurrency == nil {
			a.Concurrency = map[string]int{"dns": 0, "http": 0}
		}
		if a.NetMbps == nil {
			a.NetMbps = map[string]float64{"rx": 0, "tx": 0}
		}
		a.Online = a.LastHeartbeat != nil && time.Since(*a.LastHeartbeat) < OnlineWindow
		if !a.Online {
			a.HostsPerSecond = 0
		}
	}
	return a, notFound(err)
}

// GetAgent returns an agent.
func (s *Store) GetAgent(ctx context.Context, id string) (Agent, error) {
	return scanAgent(s.Pool.QueryRow(ctx, `SELECT `+agentCols+` FROM agents WHERE id=$1 AND NOT revoked`, id))
}

// ListAgents lists non-revoked agents.
func (s *Store) ListAgents(ctx context.Context) ([]Agent, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+agentCols+` FROM agents WHERE NOT revoked ORDER BY name`)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Agent, error) { return scanAgent(r) })
}

// AgentByToken authenticates an agent.
func (s *Store) AgentByToken(ctx context.Context, token string) (string, error) {
	var id string
	err := s.Pool.QueryRow(ctx, `SELECT id FROM agents WHERE token_hash=$1 AND NOT revoked`, hashToken(token)).Scan(&id)
	return id, notFound(err)
}

// AgentHeartbeat records liveness and stats.
func (s *Store) AgentHeartbeat(ctx context.Context, id, ip, version string, st AgentStats) error {
	raw, _ := json.Marshal(st)
	_, err := s.Pool.Exec(ctx, `UPDATE agents SET last_heartbeat=now(), ip=NULLIF($2,''), version=NULLIF($3,''), stats=$4 WHERE id=$1`, id, ip, version, raw)
	return err
}

// RevokeAgent revokes a token and releases its leases.
func (s *Store) RevokeAgent(ctx context.Context, id string) error {
	tag, err := s.Pool.Exec(ctx, `UPDATE agents SET revoked=true WHERE id=$1 AND NOT revoked`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	_, err = s.Pool.Exec(ctx, `UPDATE blocks SET state=0, agent_id=NULL WHERE agent_id=$1 AND state=1`, id)
	return err
}

// AgentByDroplet finds the agent bound to a droplet.
func (s *Store) AgentByDroplet(ctx context.Context, dropletID int64) (*Agent, error) {
	a, err := scanAgent(s.Pool.QueryRow(ctx, `SELECT `+agentCols+` FROM agents WHERE droplet_id=$1 AND NOT revoked ORDER BY created_at DESC LIMIT 1`, dropletID))
	if err == ErrNotFound {
		return nil, nil
	}
	return &a, err
}

// ---------- results & WordPress ----------

// ResultRow is a stored scan result.
type ResultRow struct {
	Host       string          `json:"host"`
	CampaignID string          `json:"campaign_id"`
	Outcome    string          `json:"outcome"`
	Status     *int            `json:"status"`
	FinalURL   *string         `json:"final_url"`
	IP         *string         `json:"ip"`
	Headers    json.RawMessage `json:"headers"`
	WordPress  json.RawMessage `json:"wordpress"`
	Timing     json.RawMessage `json:"timing"`
	FetchedAt  time.Time       `json:"fetched_at"`
	TLS        json.RawMessage `json:"tls"`
}

// ListResults pages results; cursor is the last host.
func (s *Store) ListResults(ctx context.Context, campaignID, outcome, q string, limit int, cursor string) ([]ResultRow, string, error) {
	rows, err := s.Pool.Query(ctx, `SELECT host,campaign_id,outcome,status,final_url,host(ip) AS ip_s,headers,wordpress,COALESCE(timing,'{}'::jsonb),fetched_at,tls FROM results
		WHERE ($1='' OR campaign_id=$1) AND ($2='' OR outcome=$2) AND ($3='' OR host LIKE '%'||$3||'%') AND ($4='' OR host>$4)
		ORDER BY host LIMIT $5`, campaignID, outcome, strings.ToLower(q), cursor, limit+1)
	if err != nil {
		return nil, "", err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[ResultRow])
	if err != nil {
		return nil, "", err
	}
	next := ""
	if len(out) > limit {
		out = out[:limit]
		next = out[limit-1].Host
	}
	return out, next, nil
}

// WPRow is a WordPress inventory row.
type WPRow struct {
	Host       string    `json:"host"`
	Verdict    string    `json:"verdict"`
	Version    *string   `json:"version"`
	Components []string  `json:"components"`
	IP         *string   `json:"ip"`
	Server     *string   `json:"server"`
	FirstSeen  time.Time `json:"first_seen"`
	LastSeen   time.Time `json:"last_seen"`
	CampaignID *string   `json:"campaign_id"`
}

// WPFilter filters the inventory.
type WPFilter struct {
	Verdict, Version, Component, Q string
}

const wpWhere = `($1='' OR verdict=$1) AND ($2='' OR version LIKE $2||'%') AND ($3='' OR components @> ARRAY[$3]::text[]) AND ($4='' OR host LIKE '%'||$4||'%')`

// ListWordPress pages the inventory by host.
func (s *Store) ListWordPress(ctx context.Context, f WPFilter, limit int, cursor string) ([]WPRow, string, error) {
	rows, err := s.Pool.Query(ctx, `SELECT host,verdict,version,components,host(ip) AS ip_s,server,first_seen,last_seen,campaign_id FROM wp_inventory
		WHERE `+wpWhere+` AND ($5='' OR host>$5) ORDER BY host LIMIT $6`, f.Verdict, f.Version, f.Component, strings.ToLower(f.Q), cursor, limit+1)
	if err != nil {
		return nil, "", err
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[WPRow])
	if err != nil {
		return nil, "", err
	}
	next := ""
	if len(out) > limit {
		out = out[:limit]
		next = out[limit-1].Host
	}
	return out, next, nil
}

// IterWordPress streams filtered inventory rows (CSV export, S3 export).
func (s *Store) IterWordPress(ctx context.Context, f WPFilter, fn func(WPRow) error) error {
	tx, err := s.Pool.BeginTx(ctx, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly})
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, `SELECT host,verdict,version,components,host(ip) AS ip_s,server,first_seen,last_seen,campaign_id FROM wp_inventory WHERE `+wpWhere+` ORDER BY host`,
		f.Verdict, f.Version, f.Component, strings.ToLower(f.Q))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var r WPRow
		if err := rows.Scan(&r.Host, &r.Verdict, &r.Version, &r.Components, &r.IP, &r.Server, &r.FirstSeen, &r.LastSeen, &r.CampaignID); err != nil {
			return err
		}
		if err := fn(r); err != nil {
			return err
		}
	}
	return rows.Err()
}

// NameCount is a grouped count.
type NameCount struct {
	Name    string `json:"name,omitempty"`
	Version string `json:"version,omitempty"`
	Count   int64  `json:"count"`
}

// WPSummary aggregates the inventory.
type WPSummary struct {
	Total         int64       `json:"total"`
	Verified      int64       `json:"verified"`
	Probable      int64       `json:"probable"`
	ByVersion     []NameCount `json:"by_version"`
	TopComponents []NameCount `json:"top_components"`
}

// WordPressSummary returns inventory aggregates.
func (s *Store) WordPressSummary(ctx context.Context) (WPSummary, error) {
	var sum WPSummary
	if err := s.Pool.QueryRow(ctx, `SELECT count(*), count(*) FILTER (WHERE verdict='verified'), count(*) FILTER (WHERE verdict='probable') FROM wp_inventory`).Scan(&sum.Total, &sum.Verified, &sum.Probable); err != nil {
		return sum, err
	}
	rows, err := s.Pool.Query(ctx, `SELECT COALESCE(substring(version from '^\d+\.\d+'),'unknown') v, count(*) FROM wp_inventory GROUP BY v ORDER BY 2 DESC LIMIT 30`)
	if err != nil {
		return sum, err
	}
	sum.ByVersion, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (NameCount, error) {
		var n NameCount
		return n, r.Scan(&n.Version, &n.Count)
	})
	if err != nil {
		return sum, err
	}
	rows, err = s.Pool.Query(ctx, `SELECT c, count(*) FROM wp_inventory, unnest(components) c GROUP BY c ORDER BY 2 DESC LIMIT 50`)
	if err != nil {
		return sum, err
	}
	sum.TopComponents, err = pgx.CollectRows(rows, func(r pgx.CollectableRow) (NameCount, error) {
		var n NameCount
		return n, r.Scan(&n.Name, &n.Count)
	})
	return sum, err
}

// ---------- dashboard ----------

// Stats is the dashboard summary.
type Stats struct {
	HostsPerSecond     float64          `json:"hosts_per_second"`
	ScannedTotal       int64            `json:"scanned_total"`
	HTTPResponsesTotal int64            `json:"http_responses_total"`
	WordPress          WPCounts         `json:"wordpress"`
	Campaigns          map[string]int64 `json:"campaigns"`
	Agents             map[string]int64 `json:"agents"`
	Queue              map[string]int64 `json:"queue"`
	OutcomesLastHour   map[string]int64 `json:"outcomes_last_hour"`
}

// DashboardStats computes the dashboard summary from counters only.
func (s *Store) DashboardStats(ctx context.Context) (Stats, error) {
	st := Stats{Campaigns: map[string]int64{"running": 0, "paused": 0}, Agents: map[string]int64{}, Queue: map[string]int64{}, OutcomesLastHour: map[string]int64{}}
	var recent int64
	var first *time.Time
	if err := s.Pool.QueryRow(ctx, `SELECT COALESCE(sum(done),0), min(minute) FROM campaign_minutes WHERE minute > now()-interval '5 minutes'`).Scan(&recent, &first); err != nil {
		return st, err
	}
	if first != nil {
		secs := max(time.Since(*first).Seconds(), 60)
		st.HostsPerSecond = float64(recent) / secs
	}
	if err := s.Pool.QueryRow(ctx, `SELECT COALESCE(sum(count) FILTER (WHERE outcome NOT LIKE 'wp:%'),0), COALESCE(sum(count) FILTER (WHERE outcome='http_response'),0) FROM campaign_outcomes`).Scan(&st.ScannedTotal, &st.HTTPResponsesTotal); err != nil {
		return st, err
	}
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE verdict='verified'), count(*) FILTER (WHERE verdict='probable') FROM wp_inventory`).Scan(&st.WordPress.Verified, &st.WordPress.Probable); err != nil {
		return st, err
	}
	rows, _ := s.Pool.Query(ctx, `SELECT status, count(*) FROM campaigns WHERE status IN ('running','paused','stopping') GROUP BY status`)
	var k string
	var v int64
	if _, err := pgx.ForEachRow(rows, []any{&k, &v}, func() error { st.Campaigns[k] = v; return nil }); err != nil {
		return st, err
	}
	var online, total int64
	if err := s.Pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE last_heartbeat > now()-$1::interval), count(*) FROM agents WHERE NOT revoked`, fmt.Sprintf("%d seconds", int(OnlineWindow.Seconds()))).Scan(&online, &total); err != nil {
		return st, err
	}
	st.Agents["online"], st.Agents["total"] = online, total
	var pending, leased int64
	if err := s.Pool.QueryRow(ctx, `SELECT COALESCE(sum(seq_to-seq_from+1) FILTER (WHERE b.state=0),0), COALESCE(sum(seq_to-seq_from+1-done_count) FILTER (WHERE b.state=1),0)
		FROM blocks b JOIN campaigns c ON c.id=b.campaign_id WHERE c.status IN ('running','paused','stopping')`).Scan(&pending, &leased); err != nil {
		return st, err
	}
	st.Queue["pending"], st.Queue["leased"] = pending, leased
	return st, nil
}

// ---------- exports ----------

// Export is an S3 snapshot.
type Export struct {
	ID         string     `json:"id"`
	Kind       string     `json:"kind"`
	Status     string     `json:"status"`
	Domains    int64      `json:"domains"`
	Bytes      int64      `json:"bytes"`
	SHA256     *string    `json:"sha256"`
	S3Key      *string    `json:"s3_key"`
	Error      *string    `json:"error"`
	CreatedAt  time.Time  `json:"created_at"`
	FinishedAt *time.Time `json:"finished_at"`
}

const exportCols = `id,kind,status,domains,bytes,sha256,s3_key,error,created_at,finished_at`

// CreateExport inserts a running export, refusing if one is running.
func (s *Store) CreateExport(ctx context.Context, kind string) (Export, error) {
	var e Export
	err := s.Pool.QueryRow(ctx, `INSERT INTO exports(id,kind,status) SELECT $1,$2,'running' WHERE NOT EXISTS (SELECT 1 FROM exports WHERE kind=$2 AND status='running') RETURNING `+exportCols, NewID("ex"), kind).
		Scan(&e.ID, &e.Kind, &e.Status, &e.Domains, &e.Bytes, &e.SHA256, &e.S3Key, &e.Error, &e.CreatedAt, &e.FinishedAt)
	if err == pgx.ErrNoRows {
		return e, fmt.Errorf("%w: an export of this kind is already running", ErrConflict)
	}
	return e, err
}

// FinishExport records the export outcome.
func (s *Store) FinishExport(ctx context.Context, id string, domains, bytes int64, sha, key string, cause error) error {
	if cause != nil {
		_, err := s.Pool.Exec(ctx, `UPDATE exports SET status='failed', error=$2, finished_at=now() WHERE id=$1`, id, cause.Error())
		return err
	}
	_, err := s.Pool.Exec(ctx, `UPDATE exports SET status='verified', domains=$2, bytes=$3, sha256=$4, s3_key=$5, finished_at=now() WHERE id=$1`, id, domains, bytes, sha, key)
	return err
}

// ListExports lists exports newest first.
func (s *Store) ListExports(ctx context.Context, limit int) ([]Export, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+exportCols+` FROM exports ORDER BY id DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Export])
}

// GetExport returns one export.
func (s *Store) GetExport(ctx context.Context, id string) (Export, error) {
	rows, err := s.Pool.Query(ctx, `SELECT `+exportCols+` FROM exports WHERE id=$1`, id)
	if err != nil {
		return Export{}, err
	}
	e, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[Export])
	return e, notFound(err)
}
