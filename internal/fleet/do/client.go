// Package do is a small DigitalOcean API v2 client covering what the fleet
// manager needs: account, balance, sizes, regions, droplets, actions, metrics.
package do

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// DefaultBaseURL of the DigitalOcean API.
const DefaultBaseURL = "https://api.digitalocean.com/v2"

// Client talks to the DO API. The token is never logged or returned.
type Client struct {
	BaseURL string
	token   string
	HTTP    *http.Client
}

// New creates a client.
func New(token string) *Client {
	return &Client{BaseURL: DefaultBaseURL, token: token, HTTP: &http.Client{Timeout: 30 * time.Second}}
}

// APIError is a non-2xx answer.
type APIError struct {
	Status  int
	ID      string `json:"id"`
	Message string `json:"message"`
}

func (e *APIError) Error() string {
	return fmt.Sprintf("DigitalOcean HTTP %d: %s", e.Status, e.Message)
}

func (c *Client) do(ctx context.Context, method, path string, body, out any) error {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.BaseURL+path, rd)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("DigitalOcean API unreachable: %w", err)
	}
	defer resp.Body.Close()
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if resp.StatusCode >= 300 {
		e := &APIError{Status: resp.StatusCode}
		json.Unmarshal(data, e)
		if len(e.Message) > 300 {
			e.Message = e.Message[:300]
		}
		return e
	}
	if out != nil && len(data) > 0 {
		return json.Unmarshal(data, out)
	}
	return nil
}

// Account details.
type Account struct {
	DropletLimit  int    `json:"droplet_limit"`
	EmailVerified bool   `json:"email_verified"`
	Status        string `json:"status"`
}

// GetAccount returns the account.
func (c *Client) GetAccount(ctx context.Context) (Account, error) {
	var out struct{ Account Account }
	err := c.do(ctx, http.MethodGet, "/account", nil, &out)
	return out.Account, err
}

// Balance is the billing balance (amounts are decimal strings in USD).
type Balance struct {
	MonthToDateUsage string `json:"month_to_date_usage"`
	AccountBalance   string `json:"account_balance"`
	GeneratedAt      string `json:"generated_at"`
}

// MonthToDateUSD parses the month-to-date usage.
func (b Balance) MonthToDateUSD() float64 {
	f, _ := strconv.ParseFloat(b.MonthToDateUsage, 64)
	return f
}

// GetBalance returns billing balance (needs a token with billing read scope).
func (c *Client) GetBalance(ctx context.Context) (Balance, error) {
	var out Balance
	err := c.do(ctx, http.MethodGet, "/customers/my/balance", nil, &out)
	return out, err
}

// Size is a droplet size.
type Size struct {
	Slug         string   `json:"slug"`
	VCPUs        int      `json:"vcpus"`
	Memory       int      `json:"memory"`
	Disk         int      `json:"disk"`
	Transfer     float64  `json:"transfer"` // TB per month
	PriceHourly  float64  `json:"price_hourly"`
	PriceMonthly float64  `json:"price_monthly"`
	Regions      []string `json:"regions"`
	Available    bool     `json:"available"`
	Description  string   `json:"description"`
}

// ListSizes returns all sizes.
func (c *Client) ListSizes(ctx context.Context) ([]Size, error) {
	var out struct{ Sizes []Size }
	err := c.do(ctx, http.MethodGet, "/sizes?per_page=200", nil, &out)
	return out.Sizes, err
}

// Region is a datacenter region.
type Region struct {
	Slug      string `json:"slug"`
	Name      string `json:"name"`
	Available bool   `json:"available"`
}

// ListRegions returns all regions.
func (c *Client) ListRegions(ctx context.Context) ([]Region, error) {
	var out struct{ Regions []Region }
	err := c.do(ctx, http.MethodGet, "/regions?per_page=200", nil, &out)
	return out.Regions, err
}

// Droplet is a VM.
type Droplet struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"created_at"`
	SizeSlug  string    `json:"size_slug"`
	Size      Size      `json:"size"`
	Region    Region    `json:"region"`
	Tags      []string  `json:"tags"`
	Networks  struct {
		V4 []struct {
			IPAddress string `json:"ip_address"`
			Type      string `json:"type"`
		} `json:"v4"`
	} `json:"networks"`
}

// PublicIPv4 returns the public address, if assigned.
func (d Droplet) PublicIPv4() string {
	for _, n := range d.Networks.V4 {
		if n.Type == "public" {
			return n.IPAddress
		}
	}
	return ""
}

// ListDroplets returns droplets with a tag (all pages).
func (c *Client) ListDroplets(ctx context.Context, tag string) ([]Droplet, error) {
	var all []Droplet
	for page := 1; page <= 50; page++ {
		var out struct {
			Droplets []Droplet
			Links    struct {
				Pages struct {
					Next string `json:"next"`
				} `json:"pages"`
			} `json:"links"`
		}
		q := url.Values{"per_page": {"200"}, "page": {strconv.Itoa(page)}}
		if tag != "" {
			q.Set("tag_name", tag)
		}
		if err := c.do(ctx, http.MethodGet, "/droplets?"+q.Encode(), nil, &out); err != nil {
			return nil, err
		}
		all = append(all, out.Droplets...)
		if out.Links.Pages.Next == "" {
			break
		}
	}
	return all, nil
}

// CreateRequest creates one droplet.
type CreateRequest struct {
	Name       string   `json:"name"`
	Region     string   `json:"region"`
	Size       string   `json:"size"`
	Image      string   `json:"image"`
	Tags       []string `json:"tags"`
	UserData   string   `json:"user_data,omitempty"`
	Monitoring bool     `json:"monitoring"`
	IPv6       bool     `json:"ipv6"`
	SSHKeys    []string `json:"ssh_keys,omitempty"`
}

// CreateDroplet creates a droplet.
func (c *Client) CreateDroplet(ctx context.Context, r CreateRequest) (Droplet, error) {
	var out struct{ Droplet Droplet }
	err := c.do(ctx, http.MethodPost, "/droplets", r, &out)
	return out.Droplet, err
}

// DeleteDroplet destroys a droplet.
func (c *Client) DeleteDroplet(ctx context.Context, id int64) error {
	return c.do(ctx, http.MethodDelete, "/droplets/"+strconv.FormatInt(id, 10), nil, nil)
}

// Action runs a droplet action such as "reboot" or "power_cycle".
func (c *Client) Action(ctx context.Context, id int64, typ string) error {
	return c.do(ctx, http.MethodPost, "/droplets/"+strconv.FormatInt(id, 10)+"/actions", map[string]string{"type": typ}, nil)
}

// OutboundBytes integrates the public outbound bandwidth metric (Mbps
// samples) of a droplet over [start, end]. Only outbound transfer counts
// against DigitalOcean's bandwidth pool; inbound is free.
func (c *Client) OutboundBytes(ctx context.Context, id int64, start, end time.Time) (float64, error) {
	q := url.Values{"host_id": {strconv.FormatInt(id, 10)}, "interface": {"public"}, "direction": {"outbound"},
		"start": {strconv.FormatInt(start.Unix(), 10)}, "end": {strconv.FormatInt(end.Unix(), 10)}}
	var out struct {
		Data struct {
			Result []struct {
				Values [][2]any `json:"values"`
			} `json:"result"`
		} `json:"data"`
	}
	if err := c.do(ctx, http.MethodGet, "/monitoring/metrics/droplet/bandwidth?"+q.Encode(), nil, &out); err != nil {
		return 0, err
	}
	var total float64
	for _, series := range out.Data.Result {
		var prevT float64
		for i, v := range series.Values {
			t, _ := v[0].(float64)
			s, _ := v[1].(string)
			mbps, _ := strconv.ParseFloat(s, 64)
			if i > 0 {
				total += mbps * 1e6 / 8 * (t - prevT)
			}
			prevT = t
		}
	}
	return total, nil
}
