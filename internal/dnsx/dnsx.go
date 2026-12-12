// Package dnsx is a caching, single-flight, concurrency-bounded DNS client.
//
// On scan droplets it talks to a local unbound cache (127.0.0.1); DNS is the
// bottleneck for domain lists where most names no longer resolve.
package dnsx

import (
	"context"
	"errors"
	"net"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// ErrNonPublic is returned when any answer is not a public unicast address.
var ErrNonPublic = errors.New("non-public DNS answer")

// Resolver looks up the addresses of a host.
type Resolver interface {
	Lookup(ctx context.Context, host string) ([]net.IPAddr, error)
}

var denied = func() []*net.IPNet {
	var out []*net.IPNet
	// Special-purpose ranges that IsGlobalUnicast/IsPrivate do not cover
	// (IANA special-purpose registries). The IPv6 transition ranges embed an
	// IPv4 address (possibly private or 169.254.169.254) and are never websites.
	for _, raw := range []string{
		"0.0.0.0/8", "100.64.0.0/10", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24",
		"198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "240.0.0.0/4",
		"100::/64",       // discard-only
		"2001::/32",      // Teredo
		"2001:2::/48",    // benchmarking
		"2001:10::/28",   // ORCHID
		"2001:20::/28",   // ORCHIDv2
		"2001:db8::/32",  // documentation
		"2002::/16",      // 6to4
		"64:ff9b::/96",   // NAT64 well-known
		"64:ff9b:1::/48", // NAT64 local use
		"fec0::/10",      // site-local (deprecated)
	} {
		_, n, _ := net.ParseCIDR(raw)
		out = append(out, n)
	}
	return out
}()

// PublicIP reports whether ip is a routable public unicast address.
func PublicIP(ip net.IP) bool {
	if !ip.IsGlobalUnicast() || ip.IsPrivate() || ip.IsLoopback() || ip.IsLinkLocalUnicast() {
		return false
	}
	for _, n := range denied {
		if n.Contains(ip) {
			return false
		}
	}
	return true
}

// IsNotFound reports an authoritative "name does not exist" answer.
func IsNotFound(err error) bool {
	var d *net.DNSError
	return errors.As(err, &d) && d.IsNotFound
}

// Config for a Cache.
type Config struct {
	Servers      []string      // host:port; default from $EM_DNS_SERVERS or resolv.conf
	Concurrency  int           // in-flight queries; default 2048
	Timeout      time.Duration // per query; default 1.5s
	MaxEntries   int           // default 65536
	AllowPrivate bool          // tests/benchmarks only
}

type entry struct {
	ips     []net.IPAddr
	err     error
	expires time.Time
}

// Cache is a Resolver with positive/negative caching and single-flight.
type Cache struct {
	cfg      Config
	resolver *net.Resolver
	slots    chan struct{}

	mu      sync.Mutex
	entries map[string]entry
	flights map[string]chan struct{}

	Queries, Hits atomic.Int64
}

// DefaultServers reads $EM_DNS_SERVERS (comma separated IPs) or resolv.conf.
func DefaultServers() []string {
	var out []string
	seen := map[string]bool{}
	add := func(v string) {
		v = strings.TrimSpace(v)
		if net.ParseIP(v) == nil || v == "127.0.0.53" {
			return // skip systemd-resolved stub: it serializes and is slow
		}
		a := net.JoinHostPort(v, "53")
		if !seen[a] {
			seen[a] = true
			out = append(out, a)
		}
	}
	if raw := os.Getenv("EM_DNS_SERVERS"); raw != "" {
		for _, v := range strings.Split(raw, ",") {
			add(v)
		}
	}
	if len(out) == 0 {
		for _, p := range []string{"/run/systemd/resolve/resolv.conf", "/etc/resolv.conf"} {
			data, _ := os.ReadFile(p)
			for _, line := range strings.Split(string(data), "\n") {
				if f := strings.Fields(line); len(f) >= 2 && f[0] == "nameserver" {
					add(f[1])
				}
			}
		}
	}
	if len(out) == 0 {
		out = []string{"1.1.1.1:53", "8.8.8.8:53", "9.9.9.9:53"}
	}
	return out
}

// New creates a Cache.
func New(cfg Config) *Cache {
	if len(cfg.Servers) == 0 {
		cfg.Servers = DefaultServers()
	}
	if cfg.Concurrency <= 0 {
		cfg.Concurrency = 2048
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = 1500 * time.Millisecond
	}
	if cfg.MaxEntries <= 0 {
		cfg.MaxEntries = 65536
	}
	var next atomic.Uint64
	servers := cfg.Servers
	r := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		d := net.Dialer{Timeout: cfg.Timeout}
		return d.DialContext(ctx, network, servers[(next.Add(1)-1)%uint64(len(servers))])
	}}
	return &Cache{cfg: cfg, resolver: r, slots: make(chan struct{}, cfg.Concurrency), entries: map[string]entry{}, flights: map[string]chan struct{}{}}
}

// Lookup resolves host, sharing concurrent queries for the same name.
func (c *Cache) Lookup(ctx context.Context, host string) ([]net.IPAddr, error) {
	host = strings.ToLower(strings.TrimSuffix(host, "."))
	for {
		c.mu.Lock()
		if e, ok := c.entries[host]; ok && time.Now().Before(e.expires) {
			c.mu.Unlock()
			c.Hits.Add(1)
			return e.ips, e.err
		}
		if f, ok := c.flights[host]; ok {
			c.mu.Unlock()
			select {
			case <-f:
				continue
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		f := make(chan struct{})
		c.flights[host] = f
		c.mu.Unlock()

		ips, err := c.query(ctx, host)
		ttl := time.Duration(0)
		switch {
		case err == nil, errors.Is(err, ErrNonPublic):
			ttl = 2 * time.Minute
		case IsNotFound(err):
			ttl = 5 * time.Minute
		}
		c.mu.Lock()
		delete(c.flights, host)
		if ttl > 0 {
			if len(c.entries) >= c.cfg.MaxEntries {
				c.evictLocked()
			}
			c.entries[host] = entry{ips: ips, err: err, expires: time.Now().Add(ttl)}
		}
		close(f)
		c.mu.Unlock()
		return ips, err
	}
}

func (c *Cache) query(ctx context.Context, host string) ([]net.IPAddr, error) {
	select {
	case c.slots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-c.slots }()
	c.Queries.Add(1)
	qctx, cancel := context.WithTimeout(ctx, c.cfg.Timeout)
	defer cancel()
	ips, err := c.resolver.LookupIPAddr(qctx, host)
	if err != nil {
		return nil, err
	}
	if !c.cfg.AllowPrivate {
		for _, ip := range ips {
			if !PublicIP(ip.IP) {
				return nil, ErrNonPublic
			}
		}
	}
	return ips, nil
}

// evictLocked drops expired entries, then a quarter of the rest.
func (c *Cache) evictLocked() {
	now := time.Now()
	for k, e := range c.entries {
		if !now.Before(e.expires) {
			delete(c.entries, k)
		}
	}
	drop := len(c.entries) - c.cfg.MaxEntries*3/4
	for k := range c.entries {
		if drop <= 0 {
			break
		}
		delete(c.entries, k)
		drop--
	}
}

// Static is a fixed map Resolver for tests and local benchmarks. Missing names
// return a not-found DNS error.
type Static map[string][]net.IPAddr

// Lookup implements Resolver.
func (s Static) Lookup(_ context.Context, host string) ([]net.IPAddr, error) {
	if ips, ok := s[strings.ToLower(host)]; ok {
		return ips, nil
	}
	return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
}
