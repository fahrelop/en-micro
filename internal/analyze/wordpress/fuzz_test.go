package wordpress

import (
	"net/http"
	"strings"
	"testing"

	"github.com/fahrelop/en-micro/internal/analyze"
)

// FuzzAnalyzer: arbitrary bytes never panic, never read past the limit,
// and always produce one of the defined verdicts.
func FuzzAnalyzer(f *testing.F) {
	for _, s := range []string{
		`<meta name="generator" content="WordPress 6.4.2">`,
		`<link href="/wp-content/themes/a/style.css?ver=1"><script src="/wp-includes/x.js?ver=6.1">`,
		`<img src="/wp-content/uploads/a.png">`, `<a href="//[::1]/wp-content/">`, `<script>"</script>`, "\xff\xfe<\x00",
	} {
		f.Add(s, "<https://e.org/wp-json/>; rel=\"https://api.w.org/\"")
	}
	f.Fuzz(func(t *testing.T, body, link string) {
		h := http.Header{}
		h.Set("Link", link)
		const limit = 16 << 10
		res, err := analyze.Run(h, strings.NewReader(body), analyze.Context{Target: "e.org", FinalURL: "https://e.org/", ContentType: "text/html"}, limit, []analyze.Factory{New(Options{Components: true})})
		if err != nil {
			return
		}
		if res.Bytes > limit {
			t.Fatalf("read %d > limit", res.Bytes)
		}
		switch res.Findings[0].Verdict {
		case analyze.Verified, analyze.Probable, analyze.NoEvidence, analyze.Unknown:
		default:
			t.Fatalf("bad verdict %q", res.Findings[0].Verdict)
		}
	})
}
