// Package fetch performs one bounded homepage GET per host and streams the
// response through analyzers. Bodies are never stored.
package fetch

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/fahrelop/en-micro/internal/analyze"
	"github.com/fahrelop/en-micro/internal/dnsx"
)

// Outcomes.
const (
	OutHTTP          = "http_response"
	OutNXDomain      = "nxdomain"
	OutDNSTemporary  = "dns_temporary"
	OutTimeout       = "timeout"
	OutTransport     = "transport"
	OutTLS           = "tls"
	OutBlocked       = "blocked" // non-public address or disallowed URL
	OutRedirectLimit = "redirect_limit"
	OutRateLimited   = "rate_limited"
	OutInvalid       = "invalid"
)

// DefaultUserAgent identifies the scanner; operators override it with their
// info URL so site owners can find the opt-out page.
const DefaultUserAgent = "en-micro/0.1 (+https://example.invalid/scanner; homepage technology index)"

// Timings in milliseconds.
type Timings struct {
	DNS     float64 `json:"dns_ms"`
	Connect float64 `json:"connect_ms"`
	TLS     float64 `json:"tls_ms"`
	TTFB    float64 `json:"ttfb_ms"`
	Total   float64 `json:"total_ms"`
}

// Result of fetching one host.
type Result struct {
	Host      string            `json:"host"`
	Outcome   string            `json:"outcome"`
	Status    int               `json:"status,omitempty"`
	FinalURL  string            `json:"final_url,omitempty"`
	IP        string            `json:"ip,omitempty"`
	Headers   map[string]string `json:"headers,omitempty"`
	Redirects []string          `json:"redirects,omitempty"`
	Bytes     int64             `json:"bytes"`
	Truncated bool              `json:"truncated,omitempty"`
	EarlyExit bool              `json:"early_exit,omitempty"`
	Fallback  bool              `json:"http_fallback,omitempty"`
	Error     string            `json:"error,omitempty"`
	TLS       *TLSInfo          `json:"tls,omitempty"`
	Findings  []analyze.Finding `json:"findings,omitempty"`
	Timing    Timings           `json:"timing"`
	FetchedAt time.Time         `json:"fetched_at"`
}

// TLSInfo describes the certificate of the final HTTPS response. Valid is a
// cheap approximation (not expired, hostname matches, not self-signed);
// full chain verification would cost ~1 ms CPU per host.
type TLSInfo struct {
	Valid    bool      `json:"valid"`
	Problem  string    `json:"problem,omitempty"` // expired | not_yet_valid | hostname_mismatch | self_signed
	Version  string    `json:"version"`
	Subject  string    `json:"subject,omitempty"`
	Issuer   string    `json:"issuer,omitempty"`
	NotAfter time.Time `json:"not_after"`
	SANs     int       `json:"sans"`
}

func certInfo(cs *tls.ConnectionState, host string) *TLSInfo {
	if cs == nil || len(cs.PeerCertificates) == 0 {
		return nil
	}
	c := cs.PeerCertificates[0]
	info := &TLSInfo{Version: tls.VersionName(cs.Version), Subject: c.Subject.CommonName, Issuer: c.Issuer.CommonName, NotAfter: c.NotAfter.UTC(), SANs: len(c.DNSNames)}
	now := time.Now()
	switch {
	case now.After(c.NotAfter):
		info.Problem = "expired"
	case now.Before(c.NotBefore):
		info.Problem = "not_yet_valid"
	case c.VerifyHostname(host) != nil:
		info.Problem = "hostname_mismatch"
	case len(cs.PeerCertificates) == 1 && c.Subject.String() == c.Issuer.String():
		info.Problem = "self_signed"
	}
	info.Valid = info.Problem == ""
	return info
}

// Config for a Fetcher.
type Config struct {
	Timeout      time.Duration // whole fetch incl. redirects; default 8s
	MaxBytes     int64         // body read budget; default 64 KiB
	MaxRedirects int           // default 3
	UserAgent    string
	Resolver     dnsx.Resolver
	Analyzers    []analyze.Factory
	KeepHeaders  []string // response headers recorded in Result

	// Test/benchmark hooks. Never enabled on real scans.
	AllowPrivate bool
	DialOverride func(ip, port string) string // returns address to dial
}

var defaultHeaders = []string{"Server", "Content-Type", "X-Powered-By", "Link", "X-Pingback", "Location", "Retry-After"}

// Fetcher is safe for concurrent use.
type Fetcher struct {
	cfg    Config
	client *http.Client
}

// New creates a Fetcher.
func New(cfg Config) *Fetcher {
	if cfg.Timeout <= 0 {
		cfg.Timeout = 8 * time.Second
	}
	if cfg.MaxBytes <= 0 {
		cfg.MaxBytes = 64 << 10
	}
	if cfg.MaxRedirects <= 0 {
		cfg.MaxRedirects = 3
	}
	if cfg.UserAgent == "" {
		cfg.UserAgent = DefaultUserAgent
	}
	if cfg.KeepHeaders == nil {
		cfg.KeepHeaders = defaultHeaders
	}
	if cfg.Resolver == nil {
		cfg.Resolver = dnsx.New(dnsx.Config{AllowPrivate: cfg.AllowPrivate})
	}
	dialer := &net.Dialer{Timeout: 2500 * time.Millisecond}
	tr := &http.Transport{
		// Every target is a different origin: keep-alive only costs memory
		// and idle-connection bookkeeping, so it is disabled.
		DisableKeepAlives:      true,
		ForceAttemptHTTP2:      false,
		TLSHandshakeTimeout:    3 * time.Second,
		ResponseHeaderTimeout:  cfg.Timeout,
		MaxResponseHeaderBytes: 64 << 10,
		ReadBufferSize:         16 << 10,
		WriteBufferSize:        4 << 10,
		DisableCompression:     false,
		// Certificates are not verified: the scanner sends nothing secret and
		// must fingerprint sites with expired or self-signed certificates.
		// Validity is recorded instead (see certInfo).
		TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS10, InsecureSkipVerify: true}, //nolint:gosec // intentional, see above
	}
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, err
		}
		ips, err := cfg.Resolver.Lookup(ctx, host)
		if err != nil {
			return nil, err
		}
		if !cfg.AllowPrivate {
			for _, ip := range ips {
				if !dnsx.PublicIP(ip.IP) {
					return nil, dnsx.ErrNonPublic
				}
			}
		}
		var last error = errors.New("empty DNS answer")
		for _, ip := range DialCandidates(ips) {
			target := net.JoinHostPort(ip.IP.String(), port)
			if cfg.DialOverride != nil {
				target = cfg.DialOverride(ip.IP.String(), port)
			}
			c, e := dialer.DialContext(ctx, network, target)
			if e == nil {
				return c, nil
			}
			last = e
		}
		return nil, last
	}
	return &Fetcher{cfg: cfg, client: &http.Client{Transport: tr, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

// DialCandidates bounds dial attempts on hosts with many dead records: at most
// one IPv4 then one IPv6 address.
func DialCandidates(ips []net.IPAddr) []net.IPAddr {
	var v4, v6 *net.IPAddr
	for i := range ips {
		if ips[i].IP.To4() != nil {
			if v4 == nil {
				v4 = &ips[i]
			}
		} else if v6 == nil {
			v6 = &ips[i]
		}
	}
	out := make([]net.IPAddr, 0, 2)
	if v4 != nil {
		out = append(out, *v4)
	}
	if v6 != nil {
		out = append(out, *v6)
	}
	return out
}

// Classify maps an error to an outcome.
func Classify(err error) string {
	switch {
	case err == nil:
		return OutHTTP
	case errors.Is(err, dnsx.ErrNonPublic):
		return OutBlocked
	case dnsx.IsNotFound(err):
		return OutNXDomain
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return OutDNSTemporary
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return OutTimeout
	}
	var ne net.Error
	if errors.As(err, &ne) && ne.Timeout() {
		return OutTimeout
	}
	var certErr *tls.CertificateVerificationError
	var recErr tls.RecordHeaderError
	if errors.As(err, &certErr) || errors.As(err, &recErr) || strings.Contains(err.Error(), "tls:") {
		return OutTLS
	}
	return OutTransport
}

func validURL(u *url.URL) bool {
	return (u.Scheme == "http" || u.Scheme == "https") && u.User == nil && u.Hostname() != "" &&
		(u.Port() == "" || u.Port() == "80" || u.Port() == "443")
}

func ms(d time.Duration) float64 { return float64(d.Microseconds()) / 1000 }

// Fetch GETs https://host/ (falling back to http:// on TLS/transport failure),
// follows up to MaxRedirects redirects, and analyzes the final response.
func (f *Fetcher) Fetch(parent context.Context, host string) Result {
	start := time.Now()
	res := Result{Host: host, FetchedAt: start.UTC()}
	ctx, cancel := context.WithTimeout(parent, f.cfg.Timeout)
	defer cancel()

	var mu sync.Mutex
	var t Timings
	var connStart, tlsStart time.Time
	trace := &httptrace.ClientTrace{
		ConnectStart: func(string, string) { mu.Lock(); connStart = time.Now(); mu.Unlock() },
		ConnectDone: func(string, string, error) {
			mu.Lock()
			if !connStart.IsZero() {
				t.Connect += ms(time.Since(connStart))
			}
			mu.Unlock()
		},
		TLSHandshakeStart: func() { mu.Lock(); tlsStart = time.Now(); mu.Unlock() },
		TLSHandshakeDone: func(tls.ConnectionState, error) {
			mu.Lock()
			if !tlsStart.IsZero() {
				t.TLS += ms(time.Since(tlsStart))
			}
			mu.Unlock()
		},
		GotFirstResponseByte: func() { mu.Lock(); t.TTFB = ms(time.Since(start)); mu.Unlock() },
		GotConn: func(info httptrace.GotConnInfo) {
			if ra := info.Conn.RemoteAddr(); ra != nil {
				ip, _, _ := net.SplitHostPort(ra.String())
				mu.Lock()
				res.IP = ip
				mu.Unlock()
			}
		},
	}
	ctx = httptrace.WithClientTrace(ctx, trace)

	current := "https://" + host + "/"
	for redirects := 0; ; {
		u, err := url.Parse(current)
		if err != nil || !validURL(u) {
			res.Outcome = OutBlocked
			break
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, current, nil)
		if err != nil {
			res.Outcome = OutInvalid
			break
		}
		req.Header.Set("User-Agent", f.cfg.UserAgent)
		req.Header.Set("Accept", "text/html,application/xhtml+xml;q=0.9,*/*;q=0.5")
		resp, err := f.client.Do(req)
		if err != nil {
			res.Outcome = Classify(err)
			res.Error = trimErr(err)
			dl, _ := ctx.Deadline()
			if !res.Fallback && redirects == 0 && (res.Outcome == OutTLS || res.Outcome == OutTransport) && time.Until(dl) > 500*time.Millisecond {
				res.Fallback = true
				current = "http://" + host + "/"
				continue
			}
			break
		}
		res.Status = resp.StatusCode
		res.FinalURL = current
		res.Error = ""
		if resp.StatusCode >= 300 && resp.StatusCode < 400 && resp.Header.Get("Location") != "" {
			loc, e := resp.Location()
			resp.Body.Close()
			if e != nil || redirects >= f.cfg.MaxRedirects || len(loc.String()) > 2048 {
				res.Outcome = OutRedirectLimit
				break
			}
			res.Redirects = append(res.Redirects, loc.String())
			current = loc.String()
			redirects++
			continue
		}
		res.Headers = make(map[string]string, len(f.cfg.KeepHeaders))
		for _, name := range f.cfg.KeepHeaders {
			if v := strings.Join(resp.Header.Values(name), ", "); v != "" {
				if len(v) > 1024 {
					v = v[:1024]
				}
				res.Headers[name] = v
			}
		}
		if resp.TLS != nil {
			if u, err := url.Parse(current); err == nil {
				res.TLS = certInfo(resp.TLS, u.Hostname())
			}
		}
		ar, aerr := analyze.Run(resp.Header, resp.Body, analyze.Context{Target: host, FinalURL: current, ContentType: resp.Header.Get("Content-Type")}, f.cfg.MaxBytes, f.cfg.Analyzers)
		resp.Body.Close()
		res.Findings, res.Bytes, res.Truncated, res.EarlyExit = ar.Findings, ar.Bytes, ar.Truncated, ar.EarlyExit
		switch {
		case aerr != nil:
			res.Outcome = Classify(aerr)
			res.Error = trimErr(aerr)
		case resp.StatusCode == http.StatusTooManyRequests:
			res.Outcome = OutRateLimited
		default:
			res.Outcome = OutHTTP
		}
		break
	}
	mu.Lock()
	res.Timing = t
	mu.Unlock()
	res.Timing.Total = ms(time.Since(start))
	return res
}

func trimErr(err error) string {
	s := err.Error()
	if len(s) > 200 {
		s = s[:200]
	}
	return s
}
