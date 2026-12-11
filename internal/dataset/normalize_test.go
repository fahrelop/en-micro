package dataset

import "testing"

func TestNormalize(t *testing.T) {
	cases := map[string]string{
		"Example.ORG":                "example.org",
		"https://www.a.org/path?q=1": "www.a.org",
		"http://user@b.org:8080/":    "b.org",
		"*.c.org.":                   "c.org",
		"bücher.de":                  "xn--bcher-kva.de",
		"  d.org  ":                  "d.org",
	}
	for in, want := range cases {
		if got, ok := Normalize(in); !ok || got != want {
			t.Errorf("%q: got %q %v want %q", in, got, ok, want)
		}
	}
	for _, bad := range []string{"", "# comment", "localhost", "1.2.3.4", "[::1]", "a..b.org", "-bad-.org"} {
		if got, ok := Normalize(bad); ok {
			t.Errorf("%q accepted as %q", bad, got)
		}
	}
}
