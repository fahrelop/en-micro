package dataset

import (
	"strings"
	"testing"
)

// FuzzNormalize: never panics; accepted output is a canonical lowercase
// hostname that normalizes to itself (idempotent), with no scheme, path,
// port, spaces or wildcard.
func FuzzNormalize(f *testing.F) {
	for _, s := range []string{"Example.COM", "https://www.example.org:443/path?q=1", "*.example.net.", "bücher.de",
		"xn--bcher-kva.de", "1.2.3.4", "[::1]", "localhost", "a..b.com", " spaced.com ", "-bad-.com", strings.Repeat("a", 70) + ".com", "\x00.com"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		out, ok := Normalize(raw)
		if !ok {
			return
		}
		if out == "" || out != strings.ToLower(out) || strings.ContainsAny(out, " /:*?#@[]\t\r\n") || !strings.Contains(out, ".") {
			t.Fatalf("Normalize(%q) = %q: not canonical", raw, out)
		}
		if len(out) > 253 {
			t.Fatalf("Normalize(%q) too long: %d", raw, len(out))
		}
		again, ok2 := Normalize(out)
		if !ok2 || again != out {
			t.Fatalf("not idempotent: %q → %q → %q (%v)", raw, out, again, ok2)
		}
	})
}
