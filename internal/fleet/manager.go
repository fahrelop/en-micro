// Package fleet manages the DigitalOcean scan fleet: provisioning droplets
// with a bootstrapped agent, live status, cost and bandwidth accounting,
// budget guard, scaling and optional autoscaling.
package fleet

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/fahrelop/en-micro/internal/fleet/do"
	"github.com/fahrelop/en-micro/internal/store"
)

// Tag marks droplets owned by this fleet.
const Tag = "en-micro-agent"

// ErrBudget / ErrLimit / ErrNotConfigured are returned by Create.
var (
	ErrBudget        = errors.New("budget_exceeded")
	ErrLimit         = errors.New("droplet_limit")
	ErrNotConfigured = errors.New("DigitalOcean token not configured")
	// ErrInvalid wraps bad input (400); ErrSetup wraps controller
	// misconfiguration the operator must fix (409). Both carry a message
	// meant for the UI, never "internal error".
	ErrInvalid = errors.New("invalid request")
	ErrSetup   = errors.New("controller setup incomplete")
)

// Settings are operator fleet settings.
type Settings struct {
	Autoscale        bool     `json:"autoscale"`
	Min              int      `json:"min"`
	Max              int      `json:"max"`
	DefaultRegion    string   `json:"default_region"`
	DefaultSize      string   `json:"default_size"`
	BudgetMonthlyUSD float64  `json:"budget_monthly_usd"`
	HostnameDomain   string   `json:"hostname_domain"`
	Image            string   `json:"image"`
	SSHKeys          []string `json:"ssh_keys"`
}

// DefaultSettings for a new deployment (5–8 droplet fleet).
var DefaultSettings = Settings{Min: 5, Max: 8, DefaultRegion: "sgp1", DefaultSize: "c-4", BudgetMonthlyUSD: 600, Image: "ubuntu-24-04-x64"}

// Config wires the manager.
type Config struct {
	Store       *store.Store
	PublicURL   string        // controller URL reachable from droplets
	SecretKey   string        // encrypts the stored DO token
	EnvToken    string        // EM_DO_TOKEN overrides the stored token
	AgentSHA256 func() string // checksum of the agent binary served to droplets
	NewClient   func(token string) *do.Client
	Log         *slog.Logger
}

// Manager is safe for concurrent use.
type Manager struct {
	cfg Config

	mu        sync.Mutex
	view      *View
	viewAt    time.Time
	options   *Options
	optionsAt time.Time
	bwBytes   map[int64]float64
	bwAt      time.Time

	// autoscale failure state (backoff + surfaced in the fleet view)
	asErr     string
	asErrAt   time.Time
	asNext    time.Time
	asBackoff time.Duration
}

// StuckAfter: a droplet whose agent is not online this long after creation
// most likely failed cloud-init (download, checksum, unbound). Replace it.
const StuckAfter = 10 * time.Minute

// New creates a Manager.
func New(cfg Config) *Manager {
	if cfg.NewClient == nil {
		cfg.NewClient = do.New
	}
	if cfg.Log == nil {
		cfg.Log = slog.Default()
	}
	return &Manager{cfg: cfg, bwBytes: map[int64]float64{}}
}

// ---------- token storage ----------

func (m *Manager) aead() (cipher.AEAD, error) {
	if m.cfg.SecretKey == "" {
		return nil, fmt.Errorf("%w: EM_SECRET_KEY is required to store the DigitalOcean token", ErrSetup)
	}
	k := sha256.Sum256([]byte(m.cfg.SecretKey))
	b, _ := aes.NewCipher(k[:])
	return cipher.NewGCM(b)
}

// SetToken validates and stores an encrypted token.
func (m *Manager) SetToken(ctx context.Context, token string) error {
	token = strings.TrimSpace(token)
	if _, err := m.cfg.NewClient(token).GetAccount(ctx); err != nil {
		return fmt.Errorf("token check failed: %w", err)
	}
	g, err := m.aead()
	if err != nil {
		return err
	}
	nonce := make([]byte, g.NonceSize())
	rand.Read(nonce)
	sealed := g.Seal(nonce, nonce, []byte(token), []byte("do_token"))
	m.invalidate()
	return m.cfg.Store.PutJSON(ctx, "do_token", base64.StdEncoding.EncodeToString(sealed))
}

func (m *Manager) token(ctx context.Context) (string, error) {
	if m.cfg.EnvToken != "" {
		return m.cfg.EnvToken, nil
	}
	var enc string
	if err := m.cfg.Store.GetJSON(ctx, "do_token", &enc); err != nil {
		return "", err
	}
	if enc == "" {
		return "", ErrNotConfigured
	}
	raw, err := base64.StdEncoding.DecodeString(enc)
	if err != nil {
		return "", err
	}
	g, err := m.aead()
	if err != nil {
		return "", err
	}
	if len(raw) < g.NonceSize() {
		return "", fmt.Errorf("%w: stored token corrupt; paste the token again", ErrSetup)
	}
	pt, err := g.Open(nil, raw[:g.NonceSize()], raw[g.NonceSize():], []byte("do_token"))
	if err != nil {
		return "", fmt.Errorf("%w: stored token cannot be decrypted (EM_SECRET_KEY changed?); paste the token again", ErrSetup)
	}
	return string(pt), nil
}

// Client returns a DO client with the configured token (ErrNotConfigured
// when none is set). Used by emctl preflight.
func (m *Manager) Client(ctx context.Context) (*do.Client, error) { return m.client(ctx) }

func (m *Manager) client(ctx context.Context) (*do.Client, error) {
	t, err := m.token(ctx)
	if err != nil {
		return nil, err
	}
	return m.cfg.NewClient(t), nil
}

// ---------- settings ----------

// GetSettings returns fleet settings with defaults.
func (m *Manager) GetSettings(ctx context.Context) (Settings, error) {
	s := DefaultSettings
	err := m.cfg.Store.GetJSON(ctx, "fleet", &s)
	return s, err
}

// PutSettings saves settings (partial JSON is merged by the caller).
func (m *Manager) PutSettings(ctx context.Context, s Settings) error {
	if s.Min < 0 || s.Max < s.Min || s.Max > 200 {
		return fmt.Errorf("%w: invalid min/max", ErrInvalid)
	}
	m.invalidate()
	return m.cfg.Store.PutJSON(ctx, "fleet", s)
}

// ---------- views ----------

// Options are regions and sizes for create forms.
type Options struct {
	Regions []RegionView `json:"regions"`
	Sizes   []SizeView   `json:"sizes"`
}

// RegionView is a region option.
type RegionView struct {
	Slug      string `json:"slug"`
	Name      string `json:"name"`
	Available bool   `json:"available"`
}

// SizeView is a size option.
type SizeView struct {
	Slug            string   `json:"slug"`
	VCPUs           int      `json:"vcpus"`
	MemoryMB        int      `json:"memory_mb"`
	PriceHourlyUSD  float64  `json:"price_hourly_usd"`
	PriceMonthlyUSD float64  `json:"price_monthly_usd"`
	TransferTB      float64  `json:"transfer_tb"`
	Regions         []string `json:"regions"`
	Description     string   `json:"description"`
}

// GetOptions lists regions and sizes (cached for an hour).
func (m *Manager) GetOptions(ctx context.Context) (*Options, error) {
	m.mu.Lock()
	if m.options != nil && time.Since(m.optionsAt) < time.Hour {
		o := m.options
		m.mu.Unlock()
		return o, nil
	}
	m.mu.Unlock()
	c, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	regions, err := c.ListRegions(ctx)
	if err != nil {
		return nil, err
	}
	sizes, err := c.ListSizes(ctx)
	if err != nil {
		return nil, err
	}
	o := &Options{}
	for _, r := range regions {
		o.Regions = append(o.Regions, RegionView{r.Slug, r.Name, r.Available})
	}
	sort.Slice(o.Regions, func(i, j int) bool { return o.Regions[i].Slug < o.Regions[j].Slug })
	for _, s := range sizes {
		if !s.Available {
			continue
		}
		o.Sizes = append(o.Sizes, SizeView{s.Slug, s.VCPUs, s.Memory, s.PriceHourly, s.PriceMonthly, s.Transfer, s.Regions, s.Description})
	}
	sort.Slice(o.Sizes, func(i, j int) bool { return o.Sizes[i].PriceHourlyUSD < o.Sizes[j].PriceHourlyUSD })
	m.mu.Lock()
	m.options, m.optionsAt = o, time.Now()
	m.mu.Unlock()
	return o, nil
}

// DropletView is a fleet table row.
type DropletView struct {
	ID             int64       `json:"id"`
	Name           string      `json:"name"`
	Region         string      `json:"region"`
	Size           string      `json:"size"`
	Status         string      `json:"status"`
	IP             string      `json:"ip"`
	CreatedAt      time.Time   `json:"created_at"`
	PriceHourlyUSD float64     `json:"price_hourly_usd"`
	TransferTB     float64     `json:"transfer_tb"`
	OutboundGB     float64     `json:"outbound_gb_month"`
	Agent          *AgentBrief `json:"agent"`
	// AgentStuck: created more than StuckAfter ago and its agent is not online.
	AgentStuck bool `json:"agent_stuck"`
}

// AgentBrief is the agent bound to a droplet.
type AgentBrief struct {
	ID             string             `json:"id"`
	Online         bool               `json:"online"`
	HostsPerSecond float64            `json:"hosts_per_second"`
	CPUPercent     float64            `json:"cpu_percent"`
	MemPercent     float64            `json:"mem_percent"`
	NetMbps        map[string]float64 `json:"net_mbps"`
}

// View is GET /fleet.
type View struct {
	Configured bool          `json:"configured"`
	Error      string        `json:"error,omitempty"`
	Account    *do.Account   `json:"account"`
	Droplets   []DropletView `json:"droplets"`
	Cost       struct {
		HourlyUSD         float64  `json:"hourly_usd"`
		MonthToDateUSD    *float64 `json:"month_to_date_usd"`
		ProjectedMonthUSD float64  `json:"projected_month_usd"`
		BudgetMonthlyUSD  float64  `json:"budget_monthly_usd"`
	} `json:"cost"`
	Bandwidth struct {
		PoolTB      float64 `json:"pool_tb"`
		UsedTB      float64 `json:"used_tb"`
		ProjectedTB float64 `json:"projected_tb"`
		Note        string  `json:"note"`
	} `json:"bandwidth"`
	Autoscale struct {
		LastError     string     `json:"last_error,omitempty"`
		LastErrorAt   *time.Time `json:"last_error_at,omitempty"`
		NextAttemptAt *time.Time `json:"next_attempt_at,omitempty"`
	} `json:"autoscale"`
	Settings Settings  `json:"settings"`
	At       time.Time `json:"at"`
}

func (m *Manager) invalidate() {
	m.mu.Lock()
	m.view = nil
	m.mu.Unlock()
}

// Status returns the fleet view (cached 10 s to respect DO rate limits).
func (m *Manager) Status(ctx context.Context) (*View, error) {
	m.mu.Lock()
	if m.view != nil && time.Since(m.viewAt) < 10*time.Second {
		v := m.view
		m.mu.Unlock()
		return v, nil
	}
	m.mu.Unlock()
	v := &View{At: time.Now().UTC(), Droplets: []DropletView{}}
	m.mu.Lock()
	if m.asErr != "" {
		at, next := m.asErrAt, m.asNext
		v.Autoscale.LastError, v.Autoscale.LastErrorAt, v.Autoscale.NextAttemptAt = m.asErr, &at, &next
	}
	m.mu.Unlock()
	settings, err := m.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	v.Settings = settings
	v.Cost.BudgetMonthlyUSD = settings.BudgetMonthlyUSD
	c, err := m.client(ctx)
	if errors.Is(err, ErrNotConfigured) {
		return v, nil
	}
	if err != nil {
		v.Error = err.Error()
		return v, nil
	}
	v.Configured = true
	acct, err := c.GetAccount(ctx)
	if err != nil {
		v.Error = err.Error()
		return v, nil
	}
	v.Account = &acct
	droplets, err := c.ListDroplets(ctx, Tag)
	if err != nil {
		v.Error = err.Error()
		return v, nil
	}
	if bal, err := c.GetBalance(ctx); err == nil {
		mtd := bal.MonthToDateUSD()
		v.Cost.MonthToDateUSD = &mtd
	}
	bw := m.outbound(ctx, c, droplets)
	now := time.Now().UTC()
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	monthHours := monthStart.AddDate(0, 1, 0).Sub(monthStart).Hours()
	elapsed := now.Sub(monthStart).Hours()
	var usedBytes float64
	for _, d := range droplets {
		dv := DropletView{ID: d.ID, Name: d.Name, Region: d.Region.Slug, Size: d.SizeSlug, Status: d.Status, IP: d.PublicIPv4(),
			CreatedAt: d.CreatedAt, PriceHourlyUSD: d.Size.PriceHourly, TransferTB: d.Size.Transfer, OutboundGB: bw[d.ID] / 1e9}
		usedBytes += bw[d.ID]
		v.Cost.HourlyUSD += d.Size.PriceHourly
		// DO pools each droplet's allowance, prorated by hours present this month.
		alive := now.Sub(maxTime(d.CreatedAt, monthStart)).Hours()
		v.Bandwidth.PoolTB += d.Size.Transfer * min(1, (alive+(monthHours-elapsed))/monthHours)
		if a, err := m.cfg.Store.AgentByDroplet(ctx, d.ID); err == nil && a != nil {
			dv.Agent = &AgentBrief{ID: a.ID, Online: a.Online, HostsPerSecond: a.HostsPerSecond, CPUPercent: a.CPUPercent, MemPercent: a.MemPercent, NetMbps: a.NetMbps}
		}
		dv.AgentStuck = now.Sub(d.CreatedAt) > StuckAfter && (dv.Agent == nil || !dv.Agent.Online)
		v.Droplets = append(v.Droplets, dv)
	}
	sort.Slice(v.Droplets, func(i, j int) bool { return v.Droplets[i].Name < v.Droplets[j].Name })
	v.Cost.ProjectedMonthUSD = v.Cost.HourlyUSD * (monthHours - elapsed)
	if v.Cost.MonthToDateUSD != nil {
		v.Cost.ProjectedMonthUSD += *v.Cost.MonthToDateUSD
	}
	v.Bandwidth.UsedTB = usedBytes / 1e12
	if elapsed > 1 {
		v.Bandwidth.ProjectedTB = v.Bandwidth.UsedTB / elapsed * monthHours
	}
	v.Bandwidth.Note = "Only outbound transfer counts against the pool; scanning is mostly inbound."
	m.mu.Lock()
	m.view, m.viewAt = v, time.Now()
	m.mu.Unlock()
	return v, nil
}

// outbound refreshes month-to-date outbound bytes per droplet every 15 min.
func (m *Manager) outbound(ctx context.Context, c *do.Client, ds []do.Droplet) map[int64]float64 {
	m.mu.Lock()
	fresh := time.Since(m.bwAt) < 15*time.Minute
	out := make(map[int64]float64, len(m.bwBytes))
	for k, v := range m.bwBytes {
		out[k] = v
	}
	m.mu.Unlock()
	if fresh {
		return out
	}
	now := time.Now().UTC()
	start := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	for _, d := range ds {
		if b, err := c.OutboundBytes(ctx, d.ID, maxTime(start, d.CreatedAt), now); err == nil {
			out[d.ID] = b
		}
	}
	m.mu.Lock()
	m.bwBytes, m.bwAt = out, time.Now()
	m.mu.Unlock()
	return out
}

func maxTime(a, b time.Time) time.Time {
	if a.After(b) {
		return a
	}
	return b
}

// ---------- mutations ----------

// Create provisions count droplets with bootstrapped agents.
func (m *Manager) Create(ctx context.Context, count int, region, size, actor string) ([]DropletView, error) {
	if count < 1 || count > 50 {
		return nil, fmt.Errorf("%w: count must be 1..50", ErrInvalid)
	}
	if m.cfg.PublicURL == "" {
		return nil, fmt.Errorf("%w: EM_PUBLIC_URL is not set: droplets could not reach the controller", ErrSetup)
	}
	c, err := m.client(ctx)
	if err != nil {
		return nil, err
	}
	settings, err := m.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	if region == "" {
		region = settings.DefaultRegion
	}
	if size == "" {
		size = settings.DefaultSize
	}
	opts, err := m.GetOptions(ctx)
	if err != nil {
		return nil, err
	}
	var sz *SizeView
	for i := range opts.Sizes {
		if opts.Sizes[i].Slug == size {
			sz = &opts.Sizes[i]
		}
	}
	if sz == nil {
		return nil, fmt.Errorf("%w: unknown or unavailable size %q", ErrInvalid, size)
	}
	acct, err := c.GetAccount(ctx)
	if err != nil {
		return nil, err
	}
	existing, err := c.ListDroplets(ctx, "")
	if err != nil {
		return nil, err
	}
	if acct.DropletLimit > 0 && len(existing)+count > acct.DropletLimit {
		return nil, fmt.Errorf("%w: account limit %d, existing %d", ErrLimit, acct.DropletLimit, len(existing))
	}
	var hourly float64
	for _, d := range existing {
		if hasTag(d.Tags, Tag) {
			hourly += d.Size.PriceHourly
		}
	}
	if settings.BudgetMonthlyUSD > 0 && (hourly+float64(count)*sz.PriceHourlyUSD)*730 > settings.BudgetMonthlyUSD {
		return nil, fmt.Errorf("%w: fleet would cost $%.0f/month, budget $%.0f", ErrBudget, (hourly+float64(count)*sz.PriceHourlyUSD)*730, settings.BudgetMonthlyUSD)
	}
	sha := m.cfg.AgentSHA256()
	if sha == "" {
		return nil, fmt.Errorf("%w: agent binary not available on the controller (EM_AGENT_BINARY)", ErrSetup)
	}
	var out []DropletView
	for i := 0; i < count; i++ {
		name := fmt.Sprintf("em-agent-%s-%s", region, strings.ToLower(store.RandomToken()[:6]))
		if settings.HostnameDomain != "" {
			name += "." + strings.Trim(settings.HostnameDomain, ".") // FQDN: DO sets reverse DNS
		}
		agent, tok, err := m.cfg.Store.CreateAgent(ctx, name, nil)
		if err != nil {
			return out, err
		}
		ud, err := UserData(UserDataParams{ControllerURL: strings.TrimSuffix(m.cfg.PublicURL, "/"), AgentToken: tok, AgentSHA256: sha, Hostname: name})
		if err != nil {
			return out, err
		}
		d, err := c.CreateDroplet(ctx, do.CreateRequest{Name: name, Region: region, Size: size, Image: settings.Image, Tags: []string{Tag},
			UserData: ud, Monitoring: true, SSHKeys: settings.SSHKeys})
		if err != nil {
			m.cfg.Store.RevokeAgent(ctx, agent.ID)
			return out, err
		}
		m.cfg.Store.Pool.Exec(ctx, `UPDATE agents SET droplet_id=$2 WHERE id=$1`, agent.ID, d.ID)
		m.cfg.Store.Pool.Exec(ctx, `INSERT INTO fleet_droplets(droplet_id,name,region,size,price_hourly,agent_id) VALUES ($1,$2,$3,$4,$5,$6) ON CONFLICT DO NOTHING`,
			d.ID, name, region, size, sz.PriceHourlyUSD, agent.ID)
		m.cfg.Store.Audit(ctx, actor, "fleet.create", fmt.Sprint(d.ID), map[string]string{"name": name, "region": region, "size": size})
		out = append(out, DropletView{ID: d.ID, Name: name, Region: region, Size: size, Status: d.Status, CreatedAt: d.CreatedAt,
			PriceHourlyUSD: sz.PriceHourlyUSD, TransferTB: sz.TransferTB, Agent: &AgentBrief{ID: agent.ID}})
	}
	m.invalidate()
	return out, nil
}

func hasTag(tags []string, t string) bool {
	for _, x := range tags {
		if x == t {
			return true
		}
	}
	return false
}

func (m *Manager) owned(ctx context.Context, c *do.Client, id int64) (*do.Droplet, error) {
	ds, err := c.ListDroplets(ctx, Tag)
	if err != nil {
		return nil, err
	}
	for i := range ds {
		if ds[i].ID == id {
			return &ds[i], nil
		}
	}
	return nil, store.ErrNotFound // never touch droplets this fleet does not own
}

// Delete destroys a fleet droplet and revokes its agent.
func (m *Manager) Delete(ctx context.Context, id int64, actor string) error {
	c, err := m.client(ctx)
	if err != nil {
		return err
	}
	if _, err := m.owned(ctx, c, id); err != nil {
		return err
	}
	if err := c.DeleteDroplet(ctx, id); err != nil {
		return err
	}
	if a, _ := m.cfg.Store.AgentByDroplet(ctx, id); a != nil {
		m.cfg.Store.RevokeAgent(ctx, a.ID)
	}
	m.cfg.Store.Pool.Exec(ctx, `UPDATE fleet_droplets SET deleted_at=now() WHERE droplet_id=$1`, id)
	m.cfg.Store.Audit(ctx, actor, "fleet.delete", fmt.Sprint(id), nil)
	m.invalidate()
	return nil
}

// Act runs reboot | replace | upgrade_agent.
func (m *Manager) Act(ctx context.Context, id int64, typ, actor string) error {
	c, err := m.client(ctx)
	if err != nil {
		return err
	}
	d, err := m.owned(ctx, c, id)
	if err != nil {
		return err
	}
	m.cfg.Store.Audit(ctx, actor, "fleet."+typ, fmt.Sprint(id), nil)
	switch typ {
	case "reboot", "upgrade_agent":
		// The agent updates itself from the controller on every restart.
		return c.Action(ctx, id, "reboot")
	case "replace":
		// New droplet (new IP) first, then remove the old one; its leases
		// expire and are re-leased by the fleet.
		if _, err := m.Create(ctx, 1, d.Region.Slug, d.SizeSlug, actor); err != nil {
			return err
		}
		return m.Delete(ctx, id, actor)
	}
	return fmt.Errorf("%w: unknown action %q", ErrInvalid, typ)
}

// Scale grows or shrinks the fleet to count droplets.
func (m *Manager) Scale(ctx context.Context, count int, actor string) (creating, deleting int, err error) {
	c, err := m.client(ctx)
	if err != nil {
		return 0, 0, err
	}
	ds, err := c.ListDroplets(ctx, Tag)
	if err != nil {
		return 0, 0, err
	}
	switch {
	case count > len(ds):
		created, err := m.Create(ctx, count-len(ds), "", "", actor)
		return len(created), 0, err
	case count < len(ds):
		// Remove droplets whose agents are offline first, then the newest.
		sort.Slice(ds, func(i, j int) bool {
			oi, oj := m.agentOnline(ctx, ds[i].ID), m.agentOnline(ctx, ds[j].ID)
			if oi != oj {
				return !oi
			}
			return ds[i].CreatedAt.After(ds[j].CreatedAt)
		})
		for _, d := range ds[:len(ds)-count] {
			if err := m.Delete(ctx, d.ID, actor); err != nil {
				return 0, deleting, err
			}
			deleting++
		}
	}
	return 0, deleting, nil
}

func (m *Manager) agentOnline(ctx context.Context, dropletID int64) bool {
	a, _ := m.cfg.Store.AgentByDroplet(ctx, dropletID)
	return a != nil && a.Online
}

// Autoscale runs until ctx ends: with autoscale on, the fleet grows to Max
// while work is queued and shrinks to Min when idle, within the budget.
func (m *Manager) Autoscale(ctx context.Context, every time.Duration) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		s, err := m.GetSettings(ctx)
		if err != nil || !s.Autoscale {
			continue
		}
		m.mu.Lock()
		wait := time.Now().Before(m.asNext)
		m.mu.Unlock()
		if wait {
			continue
		}
		if _, err := m.token(ctx); err != nil {
			continue
		}
		st, err := m.cfg.Store.DashboardStats(ctx)
		if err != nil {
			continue
		}
		target := s.Min
		if st.Queue["pending"] > 0 {
			target = s.Max
		}
		v, err := m.Status(ctx)
		if err != nil || !v.Configured || len(v.Droplets) == target {
			continue
		}
		c, d, err := m.Scale(ctx, target, "autoscale")
		m.autoscaleResult(err)
		if err != nil {
			m.cfg.Log.Warn("autoscale", "err", err, "retry_at", m.asNextAt())
		} else {
			m.cfg.Log.Info("autoscale", "target", target, "creating", c, "deleting", d)
		}
	}
}

// autoscaleResult records a scale attempt: errors back off exponentially
// (1, 2, 4 … 30 min) so a failing DO call is not retried every minute.
func (m *Manager) autoscaleResult(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if err == nil {
		m.asErr, m.asBackoff, m.asNext = "", 0, time.Time{}
		return
	}
	if m.asBackoff == 0 {
		m.asBackoff = time.Minute
	} else {
		m.asBackoff = min(m.asBackoff*2, 30*time.Minute)
	}
	m.asErr, m.asErrAt, m.asNext = err.Error(), time.Now().UTC(), time.Now().UTC().Add(m.asBackoff)
	m.view = nil
}

func (m *Manager) asNextAt() time.Time {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.asNext
}

// AgentBinarySHA hashes a file (helper for Config.AgentSHA256).
func AgentBinarySHA(path string) func() string {
	var mu sync.Mutex
	var sha string
	var mod time.Time
	return func() string {
		mu.Lock()
		defer mu.Unlock()
		fi, err := os.Stat(path)
		if err != nil {
			return ""
		}
		if fi.ModTime().Equal(mod) && sha != "" {
			return sha
		}
		f, err := os.Open(path)
		if err != nil {
			return ""
		}
		defer f.Close()
		h := sha256.New()
		if _, err := io.Copy(h, f); err != nil {
			return ""
		}
		sha, mod = fmt.Sprintf("%x", h.Sum(nil)), fi.ModTime()
		return sha
	}
}
