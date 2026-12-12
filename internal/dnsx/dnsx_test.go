package dnsx

import (
	"context"
	"errors"
	"net"
	"testing"
)

// Invariant 5: scanning must never reach private, loopback or metadata
// addresses. Every special-purpose range below must be refused.
func TestPublicIP(t *testing.T) {
	refused := []string{
		// IPv4
		"0.0.0.0", "0.1.2.3", // this network
		"10.0.0.1", "172.16.0.1", "192.168.1.1", // RFC 1918
		"127.0.0.1", "127.8.8.8", // loopback
		"169.254.169.254", "169.254.0.1", // link-local, cloud metadata
		"100.64.0.1", "100.127.255.254", // carrier-grade NAT
		"192.0.0.1", "192.0.2.1", "198.51.100.1", "203.0.113.1", // IETF, documentation
		"192.88.99.1",                  // 6to4 relay anycast (deprecated)
		"198.18.0.1",                   // benchmarking
		"224.0.0.1", "239.255.255.250", // multicast
		"240.0.0.1", "255.255.255.255", // reserved, broadcast
		// IPv4 written as IPv6
		"::ffff:127.0.0.1", "::ffff:10.0.0.1", "::ffff:169.254.169.254",
		// IPv6
		"::", "::1", // unspecified, loopback
		"fe80::1", "fd00::1", "fc00::1", // link-local, unique local
		"fec0::1",                  // site-local (deprecated, still routed internally by some stacks)
		"ff02::1",                  // multicast
		"2001:db8::1",              // documentation
		"64:ff9b::a00:1",           // NAT64 well-known prefix (embeds 10.0.0.1)
		"64:ff9b:1::a9fe:a9fe",     // NAT64 local-use prefix (embeds 169.254.169.254)
		"2002:a00:1::",             // 6to4 (embeds 10.0.0.1)
		"2002:a9fe:a9fe::1",        // 6to4 (embeds 169.254.169.254)
		"2001:0:4136:e378::1",      // Teredo
		"100::1",                   // discard-only
		"2001:2::1",                // benchmarking
		"2001:10::1", "2001:20::1", // ORCHID
	}
	for _, s := range refused {
		ip := net.ParseIP(s)
		if ip == nil {
			t.Fatalf("bad test address %q", s)
		}
		if PublicIP(ip) {
			t.Errorf("PublicIP(%s) = true, want false", s)
		}
	}
	allowed := []string{"8.8.8.8", "1.1.1.1", "93.184.216.34", "104.16.0.1", "2606:4700::6810:84e5", "2a03:2880:f12f:83:face:b00c::25de", "2001:4860:4860::8888"}
	for _, s := range allowed {
		if !PublicIP(net.ParseIP(s)) {
			t.Errorf("PublicIP(%s) = false, want true", s)
		}
	}
}

// A redirect to an IP literal reaches the resolver as that literal: the cache
// must refuse it without sending a query.
func TestCacheRefusesNonPublicLiterals(t *testing.T) {
	c := New(Config{Servers: []string{"127.0.0.1:1"}})
	for _, host := range []string{"127.0.0.1", "169.254.169.254", "10.1.2.3", "::1", "fd00::1"} {
		if _, err := c.Lookup(context.Background(), host); !errors.Is(err, ErrNonPublic) {
			t.Errorf("Lookup(%s) err = %v, want ErrNonPublic", host, err)
		}
	}
}

func TestCacheAllowPrivateForTests(t *testing.T) {
	c := New(Config{Servers: []string{"127.0.0.1:1"}, AllowPrivate: true})
	ips, err := c.Lookup(context.Background(), "127.0.0.1")
	if err != nil || len(ips) != 1 || !ips[0].IP.IsLoopback() {
		t.Fatalf("got %v, %v", ips, err)
	}
}
