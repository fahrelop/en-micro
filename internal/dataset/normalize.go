// Package dataset normalizes and stores domain lists.
package dataset

import (
	"net"
	"strings"
	"unicode/utf8"

	"golang.org/x/net/idna"
)

var idnaProfile = idna.New(idna.MapForLookup(), idna.Transitional(false), idna.StrictDomainName(true), idna.ValidateLabels(true))

// Normalize turns a dataset row (domain, URL, "*.domain", with or without
// scheme/path/port) into a lower-case ASCII hostname. "www." is kept, so
// a.org and www.a.org stay separate targets. IP literals are rejected.
func Normalize(raw string) (string, bool) {
	s := strings.TrimSpace(raw)
	if s == "" || strings.HasPrefix(s, "#") || !utf8.ValidString(s) {
		return "", false
	}
	if i := strings.Index(s, "://"); i >= 0 {
		s = s[i+3:]
	}
	if i := strings.IndexAny(s, "/?#"); i >= 0 {
		s = s[:i]
	}
	if i := strings.LastIndex(s, "@"); i >= 0 {
		s = s[i+1:]
	}
	if h, _, err := net.SplitHostPort(s); err == nil {
		s = h
	}
	s = strings.TrimPrefix(s, "*.")
	s = strings.TrimSuffix(s, ".")
	if s == "" || len(s) > 253 || net.ParseIP(strings.Trim(s, "[]")) != nil {
		return "", false
	}
	ascii, err := idnaProfile.ToASCII(s)
	if err != nil {
		return "", false
	}
	ascii = strings.ToLower(ascii)
	if !strings.Contains(ascii, ".") {
		return "", false
	}
	for _, label := range strings.Split(ascii, ".") {
		if label == "" || len(label) > 63 {
			return "", false
		}
	}
	// The output must be stable: exports are re-imported as datasets, so a
	// host that does not normalize to itself would silently disappear.
	if again, err := idnaProfile.ToASCII(ascii); err != nil || again != ascii {
		return "", false
	}
	return ascii, true
}
