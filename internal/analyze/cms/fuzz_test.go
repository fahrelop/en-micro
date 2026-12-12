package cms_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/fahrelop/en-micro/internal/analyze"
	"github.com/fahrelop/en-micro/internal/analyze/cms"
	"github.com/fahrelop/en-micro/internal/analyze/wordpress"
)

// FuzzCMS: arbitrary bodies, headers and cookies never panic, never read past
// the limit, and always produce a defined verdict for a known CMS (or none).
func FuzzCMS(f *testing.F) {
	for _, c := range positive {
		f.Add(c.body, c.headers["X-Generator"], c.headers["Set-Cookie"])
	}
	for _, s := range []string{`<script src="catalog/view/theme/x.js">`, `<html data-wf-site>`, `<a href="//[::1]/bitrix/js/">`, `<script src="%zz">`, "\xff\xfe<\x00", `<base href="http://[x">`} {
		f.Add(s, "Drupal", "PrestaShop-")
	}
	known := map[string]bool{cms.Tech: true}
	for _, k := range cms.Known() {
		known[k.Slug] = true
	}
	f.Fuzz(func(t *testing.T, body, generator, cookie string) {
		h := http.Header{}
		h.Set("X-Generator", generator)
		h.Set("Set-Cookie", cookie)
		const limit = 16 << 10
		res, err := analyze.Run(h, strings.NewReader(body), analyze.Context{Target: "e.org", FinalURL: "https://e.org/", ContentType: "text/html"}, limit,
			[]analyze.Factory{wordpress.New(wordpress.Options{}), cms.New()})
		if err != nil {
			return
		}
		if res.Bytes > limit {
			t.Fatalf("read %d > limit", res.Bytes)
		}
		got := res.Findings[1]
		if !known[got.Tech] || got.Category != cms.Category {
			t.Fatalf("unknown finding %+v", got)
		}
		switch got.Verdict {
		case analyze.Verified, analyze.Probable, analyze.NoEvidence, analyze.Unknown:
		default:
			t.Fatalf("bad verdict %q", got.Verdict)
		}
	})
}
