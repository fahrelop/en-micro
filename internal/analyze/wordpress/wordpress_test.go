package wordpress

import (
	"net/http"
	"strings"
	"testing"

	"github.com/fahrelop/en-micro/internal/analyze"
)

func run(t *testing.T, h http.Header, body, target, final string, opt Options) (analyze.Finding, analyze.Result) {
	t.Helper()
	if h == nil {
		h = http.Header{}
	}
	res, err := analyze.Run(h, strings.NewReader(body), analyze.Context{Target: target, FinalURL: final, ContentType: "text/html"}, 64<<10, []analyze.Factory{New(opt)})
	if err != nil {
		t.Fatal(err)
	}
	return res.Findings[0], res
}

func TestGeneratorVerifiedWithVersionAndEarlyExit(t *testing.T) {
	body := `<html><head><meta name="generator" content="WordPress 6.4.2"></head><body>` + strings.Repeat("x", 50000) + `</body></html>`
	f, res := run(t, nil, body, "example.org", "https://example.org/", Options{})
	if f.Verdict != analyze.Verified || f.Version != "6.4.2" {
		t.Fatalf("got %+v", f)
	}
	if !res.EarlyExit || res.Bytes > 8192 {
		t.Fatalf("expected early exit before body, read %d", res.Bytes)
	}
}

func TestContentAndIncludesVerified(t *testing.T) {
	body := `<head><link rel="stylesheet" href="/wp-content/themes/astra/style.css"><script src="https://www.example.org/wp-includes/js/jquery.js?ver=6.5"></script></head><body></body>`
	f, _ := run(t, nil, body, "example.org", "https://www.example.org/", Options{})
	if f.Verdict != analyze.Verified || f.Version != "6.5" {
		t.Fatalf("got %+v", f)
	}
}

func TestHeaderOnlyStrong(t *testing.T) {
	h := http.Header{"Link": {`<https://example.org/wp-json/>; rel="https://api.w.org/"`}}
	f, res := run(t, h, `<head></head><body>`+strings.Repeat("y", 30000)+`</body>`, "example.org", "https://example.org/", Options{})
	if f.Verdict != analyze.Verified || !res.EarlyExit {
		t.Fatalf("got %+v early=%v", f, res.EarlyExit)
	}
}

func TestThirdPartyAssetsIgnored(t *testing.T) {
	body := `<script src="https://cdn.other.com/wp-content/x.js"></script><img src="https://cdn.other.com/wp-includes/y.png">`
	f, _ := run(t, nil, body, "example.org", "https://example.org/", Options{})
	if f.Verdict != analyze.NoEvidence {
		t.Fatalf("got %+v", f)
	}
}

func TestSingleWeakSignalIsProbable(t *testing.T) {
	f, _ := run(t, nil, `<img src="/wp-content/uploads/a.png">`, "example.org", "https://example.org/", Options{})
	if f.Verdict != analyze.Probable {
		t.Fatalf("got %+v", f)
	}
}

func TestCrossHostDowngraded(t *testing.T) {
	f, _ := run(t, nil, `<meta name="generator" content="WordPress">`, "example.org", "https://other.net/", Options{})
	if f.Verdict != analyze.Probable {
		t.Fatalf("got %+v", f)
	}
}

func TestComponents(t *testing.T) {
	body := `<head><meta name="generator" content="WordPress 6.6"><link href="/wp-content/plugins/woocommerce/a.css"><script src="/wp-content/themes/divi/b.js"></script></head><body><img src="/wp-content/plugins/elementor/c.png"></body>`
	f, _ := run(t, nil, body, "example.org", "https://example.org/", Options{Components: true})
	want := "plugin:elementor,plugin:woocommerce,theme:divi"
	if strings.Join(f.Components, ",") != want {
		t.Fatalf("components %v", f.Components)
	}
}

func TestNonHTMLUnknown(t *testing.T) {
	res, _ := analyze.Run(http.Header{}, strings.NewReader("{}"), analyze.Context{Target: "a.org", FinalURL: "https://a.org/", ContentType: "application/json"}, 1024, []analyze.Factory{New(Options{})})
	if res.Findings[0].Verdict != analyze.Unknown {
		t.Fatalf("got %+v", res.Findings[0])
	}
}

func BenchmarkLargePage(b *testing.B) {
	body := `<html><head><title>x</title>` + strings.Repeat(`<link rel="stylesheet" href="/a.css">`, 40) + `</head><body>` + strings.Repeat(`<div><p>text</p><img src="/wp-content/uploads/x.png"></div>`, 800) + `</body></html>`
	b.SetBytes(int64(len(body)))
	for i := 0; i < b.N; i++ {
		analyze.Run(http.Header{}, strings.NewReader(body), analyze.Context{Target: "a.org", FinalURL: "https://a.org/", ContentType: "text/html"}, 64<<10, []analyze.Factory{New(Options{})})
	}
}
