package store

import (
	"context"
	"encoding/json"
	"net/netip"
	"sort"
	"strings"
	"time"

	"github.com/fahrelop/en-micro/internal/analyze"
	"github.com/fahrelop/en-micro/internal/fetch"
	"github.com/jackc/pgx/v5"
)

// Asset is the latest observation of one canonical host: what the public
// search indexes.
type Asset struct {
	Host         string            `json:"host"`
	IP           *string           `json:"ip"`
	Status       *int              `json:"status"`
	FinalURL     *string           `json:"final_url"`
	Server       *string           `json:"server"`
	PoweredBy    *string           `json:"powered_by"`
	ContentType  *string           `json:"content_type"`
	TLS          *fetch.TLSInfo    `json:"tls"`
	CMS          *string           `json:"cms"`
	CMSVerdict   *string           `json:"cms_verdict"`
	Techs        []string          `json:"techs"`
	TechVersions map[string]string `json:"tech_versions"`
	Components   []string          `json:"components"`
	FirstSeen    time.Time         `json:"first_seen"`
	LastSeen     time.Time         `json:"last_seen"`
}

// AssetColumns are selected, in this order, by every asset query (scanAsset).
const AssetColumns = `host, host(ip) AS ip_text, status, final_url, server, powered_by, content_type, tls, cms, cms_verdict, techs, tech_versions, components, first_seen, last_seen`

// ScanAsset reads one row selected with AssetColumns.
func ScanAsset(row pgx.Row) (Asset, error) {
	var a Asset
	var tls, versions []byte
	if err := row.Scan(&a.Host, &a.IP, &a.Status, &a.FinalURL, &a.Server, &a.PoweredBy, &a.ContentType, &tls, &a.CMS, &a.CMSVerdict,
		&a.Techs, &versions, &a.Components, &a.FirstSeen, &a.LastSeen); err != nil {
		return a, err
	}
	if len(tls) > 0 {
		a.TLS = &fetch.TLSInfo{}
		json.Unmarshal(tls, a.TLS)
	}
	a.TechVersions = map[string]string{}
	json.Unmarshal(versions, &a.TechVersions)
	if a.Techs == nil {
		a.Techs = []string{}
	}
	if a.Components == nil {
		a.Components = []string{}
	}
	return a, nil
}

// GetAsset returns one host (www. is ignored).
func (s *Store) GetAsset(ctx context.Context, host string) (Asset, error) {
	a, err := ScanAsset(s.Pool.QueryRow(ctx, `SELECT `+AssetColumns+` FROM assets WHERE host=$1`, CanonicalHost(host)))
	if err == pgx.ErrNoRows {
		return a, ErrNotFound
	}
	return a, err
}

// CanonicalHost lower-cases a host and strips a leading www.
func CanonicalHost(h string) string { return strings.TrimPrefix(strings.ToLower(h), "www.") }

// assetRows turns the HTTP responses of a batch into staged asset rows, one per
// canonical host (the latest fetch wins), sorted by host for lock order.
func assetRows(campaignID string, results []fetch.Result) [][]any {
	type row struct {
		r    *fetch.Result
		host string
	}
	byHost := map[string]row{}
	for i := range results {
		r := &results[i]
		if r.Outcome != fetch.OutHTTP {
			continue
		}
		h := CanonicalHost(r.Host)
		if prev, ok := byHost[h]; ok && !r.FetchedAt.After(prev.r.FetchedAt) {
			continue
		}
		byHost[h] = row{r, h}
	}
	hosts := make([]string, 0, len(byHost))
	for h := range byHost {
		hosts = append(hosts, h)
	}
	sort.Strings(hosts)
	out := make([][]any, 0, len(hosts))
	for _, h := range hosts {
		r := byHost[h].r
		var ip *netip.Addr
		if a, err := netip.ParseAddr(r.IP); err == nil {
			ip = &a
		}
		var tls []byte
		if r.TLS != nil {
			tls, _ = json.Marshal(r.TLS)
		}
		techs := []string{}
		versions := map[string]string{}
		components := []string{}
		var cms, cmsVerdict *string
		for i := range r.Findings {
			f := &r.Findings[i]
			if f.Verdict != analyze.Verified && f.Verdict != analyze.Probable {
				continue
			}
			techs = append(techs, f.Tech)
			if f.Version != "" {
				versions[f.Tech] = f.Version
			}
			if f.Tech == "wordpress" {
				components = append(components, f.Components...)
			}
			isCMS := f.Category == "cms" || f.Tech == "wordpress" // older agents send no category
			if isCMS && (cms == nil || (*cmsVerdict != analyze.Verified && f.Verdict == analyze.Verified)) {
				tech, verdict := f.Tech, f.Verdict
				cms, cmsVerdict = &tech, &verdict
			}
		}
		sort.Strings(techs)
		vjson, _ := json.Marshal(versions)
		seen := r.FetchedAt
		if seen.IsZero() {
			seen = time.Now().UTC()
		}
		out = append(out, []any{h, ip, nilInt(r.Status), nilStr(r.FinalURL), nilStr(r.Headers["Server"]), nilStr(r.Headers["X-Powered-By"]),
			nilStr(r.Headers["Content-Type"]), nullJSON(tls), cms, cmsVerdict, techs, vjson, components, campaignID, seen, seen})
	}
	return out
}

var assetCols = []string{"host", "ip", "status", "final_url", "server", "powered_by", "content_type", "tls", "cms", "cms_verdict",
	"techs", "tech_versions", "components", "campaign_id", "first_seen", "last_seen"}

// upsertAssets writes a batch's asset rows in host order. A newer observation
// replaces the row; a retried or late older batch changes nothing.
func upsertAssets(ctx context.Context, tx pgx.Tx, rows [][]any) error {
	if len(rows) == 0 {
		return nil
	}
	if _, err := tx.Exec(ctx, `CREATE TEMP TABLE IF NOT EXISTS asset_stage (LIKE assets) ON COMMIT DELETE ROWS`); err != nil {
		return err
	}
	if _, err := tx.CopyFrom(ctx, pgx.Identifier{"asset_stage"}, assetCols, pgx.CopyFromRows(rows)); err != nil {
		return err
	}
	_, err := tx.Exec(ctx, `INSERT INTO assets AS a (`+strings.Join(assetCols, ",")+`)
		SELECT `+strings.Join(assetCols, ",")+` FROM asset_stage ORDER BY host
		ON CONFLICT (host) DO UPDATE SET
		  ip=EXCLUDED.ip, status=EXCLUDED.status, final_url=EXCLUDED.final_url, server=EXCLUDED.server,
		  powered_by=EXCLUDED.powered_by, content_type=EXCLUDED.content_type, tls=EXCLUDED.tls,
		  cms=EXCLUDED.cms, cms_verdict=EXCLUDED.cms_verdict, techs=EXCLUDED.techs, tech_versions=EXCLUDED.tech_versions,
		  components=CASE WHEN cardinality(EXCLUDED.components)>0 OR EXCLUDED.cms IS DISTINCT FROM 'wordpress' THEN EXCLUDED.components ELSE a.components END,
		  campaign_id=EXCLUDED.campaign_id, last_seen=EXCLUDED.last_seen
		WHERE EXCLUDED.last_seen >= a.last_seen`)
	return err
}

// deleteAssetsUnder removes a domain and its subdomains from the index (opt-out).
func deleteAssetsUnder(ctx context.Context, tx pgx.Tx, pattern string) error {
	_, err := tx.Exec(ctx, `DELETE FROM assets WHERE host=$1 OR host=$2 OR host LIKE $3 ESCAPE '\'`,
		pattern, CanonicalHost(pattern), "%."+likeEscape(pattern))
	return err
}

func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func nilStr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func nilInt(n int) *int {
	if n == 0 {
		return nil
	}
	return &n
}
