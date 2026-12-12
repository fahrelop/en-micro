package cms_test

import (
	"net/http"
	"strings"
	"testing"

	"github.com/fahrelop/en-micro/internal/analyze"
	"github.com/fahrelop/en-micro/internal/analyze/cms"
	"github.com/fahrelop/en-micro/internal/analyze/wordpress"
)

// run analyzes one response with both CMS analyzers, as the agent does, and
// returns the generic CMS finding and the full result.
func run(t *testing.T, headers map[string]string, body, target, final string) (analyze.Finding, analyze.Result) {
	t.Helper()
	h := http.Header{}
	for k, v := range headers {
		for _, line := range strings.Split(v, "\n") {
			h.Add(k, line)
		}
	}
	ct := "text/html; charset=utf-8"
	if v, ok := headers["Content-Type"]; ok {
		ct = v
	}
	res, err := analyze.Run(h, strings.NewReader(body), analyze.Context{Target: target, FinalURL: final, ContentType: ct}, 64<<10,
		[]analyze.Factory{wordpress.New(wordpress.Options{}), cms.New()})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Findings) != 2 || res.Findings[1].Category != cms.Category {
		t.Fatalf("findings %+v", res.Findings)
	}
	return res.Findings[1], res
}

type tcase struct {
	name    string
	headers map[string]string
	body    string
	final   string // default https://site.example/
	tech    string
	verdict string
	version string
}

func page(head, body string) string {
	return "<!doctype html><html><head>" + head + "</head><body>" + body + "</body></html>"
}

var positive = []tcase{
	// Joomla
	{name: "joomla generator", body: page(`<meta name="generator" content="Joomla! - Open Source Content Management">`, ""), tech: "joomla", verdict: analyze.Verified},
	{name: "joomla old generator version", body: page(`<meta name="generator" content="Joomla! 1.5 - Open Source Content Management">`, ""), tech: "joomla", verdict: analyze.Verified, version: "1.5"},
	{name: "joomla 4 script options", body: page(`<script type="application/json" class="joomla-script-options new">{}</script>`, ""), tech: "joomla", verdict: analyze.Verified},
	{name: "joomla two weak paths", body: page(`<script src="/media/system/js/core.js"></script><link href="/media/jui/css/bootstrap.css" rel="stylesheet">`, ""), tech: "joomla", verdict: analyze.Verified},
	{name: "joomla one weak path", body: page(`<script src="/media/system/js/core.js"></script>`, ""), tech: "joomla", verdict: analyze.Probable},
	// Drupal
	{name: "drupal header", headers: map[string]string{"X-Generator": "Drupal 10 (https://www.drupal.org)"}, body: page("", ""), tech: "drupal", verdict: analyze.Verified, version: "10"},
	{name: "drupal 7 generator", body: page(`<meta name="Generator" content="Drupal 7 (http://drupal.org)">`, ""), tech: "drupal", verdict: analyze.Verified, version: "7"},
	{name: "drupal settings json", body: page(`<script type="application/json" data-drupal-selector="drupal-settings-json">{}</script>`, ""), tech: "drupal", verdict: analyze.Verified},
	{name: "drupal cache header", headers: map[string]string{"X-Drupal-Cache": "HIT"}, body: page("", ""), tech: "drupal", verdict: analyze.Verified},
	{name: "drupal core js", body: page(`<script src="/core/misc/drupal.js?v=10.2.0"></script>`, ""), tech: "drupal", verdict: analyze.Verified},
	// TYPO3
	{name: "typo3 generator", body: page(`<meta name="generator" content="TYPO3 CMS">`, ""), tech: "typo3", verdict: analyze.Verified},
	{name: "typo3 paths", body: page(`<link rel="stylesheet" href="/typo3conf/ext/site/Resources/Public/main.css"><script src="/typo3temp/assets/compressed/merged.js"></script>`, ""), tech: "typo3", verdict: analyze.Verified},
	// Magento
	{name: "magento 2 init", body: page(`<script type="text/x-magento-init">{}</script>`, ""), tech: "magento", verdict: analyze.Verified},
	{name: "magento 2 static", body: page(`<link rel="stylesheet" href="https://site.example/static/version1712345678/frontend/Magento/luma/en_US/css/styles-m.css">`, ""), tech: "magento", verdict: analyze.Verified},
	{name: "magento 1 skin", body: page(`<link rel="stylesheet" href="/skin/frontend/rwd/default/css/styles.css">`, ""), tech: "magento", verdict: analyze.Verified},
	// PrestaShop
	{name: "prestashop cookie", headers: map[string]string{"Set-Cookie": "PrestaShop-a1b2c3=def; path=/; HttpOnly"}, body: page("", ""), tech: "prestashop", verdict: analyze.Verified},
	{name: "prestashop generator", body: page(`<meta name="generator" content="PrestaShop">`, ""), tech: "prestashop", verdict: analyze.Verified},
	// OpenCart
	{name: "opencart theme", body: page(`<link href="catalog/view/theme/default/stylesheet/stylesheet.css" rel="stylesheet">`, ""), tech: "opencart", verdict: analyze.Verified},
	{name: "opencart cookie", headers: map[string]string{"Set-Cookie": "OCSESSID=abc; path=/"}, body: page("", ""), tech: "opencart", verdict: analyze.Verified},
	// Ghost
	{name: "ghost generator", body: page(`<meta name="generator" content="Ghost 5.82">`, ""), tech: "ghost", verdict: analyze.Verified, version: "5.82"},
	{name: "ghost portal", body: page("", `<script defer src="https://cdn.jsdelivr.net/ghost/portal@~2.37/umd/portal.min.js" data-ghost="https://site.example/" data-key="x"></script>`), tech: "ghost", verdict: analyze.Verified},
	// 1C-Bitrix
	{name: "bitrix path", body: page(`<script src="/bitrix/js/main/core/core.js"></script>`, ""), tech: "bitrix", verdict: analyze.Verified},
	{name: "bitrix header", headers: map[string]string{"X-Powered-CMS": "Bitrix Site Manager (DEMO)"}, body: page("", ""), tech: "bitrix", verdict: analyze.Verified},
	// DNN
	{name: "dnn cookie", headers: map[string]string{"Set-Cookie": "dnn_IsMobile=False; path=/"}, body: page("", ""), tech: "dnn", verdict: analyze.Verified},
	{name: "dnn portals default", body: page(`<link href="/Portals/_default/default.css" rel="stylesheet">`, ""), tech: "dnn", verdict: analyze.Verified},
	// Umbraco
	{name: "umbraco header", headers: map[string]string{"X-Umbraco-Version": "8.18.8"}, body: page("", ""), tech: "umbraco", verdict: analyze.Verified, version: "8.18.8"},
	// Concrete
	{name: "concrete5 generator", body: page(`<meta name="generator" content="concrete5 - 8.5.4">`, ""), tech: "concrete", verdict: analyze.Verified, version: "8.5.4"},
	{name: "concrete cms generator", body: page(`<meta name="generator" content="Concrete CMS">`, ""), tech: "concrete", verdict: analyze.Verified},
	// Craft
	{name: "craft header", headers: map[string]string{"X-Powered-By": "Craft CMS"}, body: page("", ""), tech: "craft", verdict: analyze.Verified},
	{name: "craft cpresources", body: page(`<link rel="stylesheet" href="/cpresources/a1b2/css/app.css">`, ""), tech: "craft", verdict: analyze.Verified},
	// AEM
	{name: "aem clientlibs", body: page(`<link rel="stylesheet" href="/etc.clientlibs/site/clientlibs/clientlib-site.min.css">`, ""), tech: "aem", verdict: analyze.Verified},
	// Sitecore
	{name: "sitecore cookie", headers: map[string]string{"Set-Cookie": "SC_ANALYTICS_GLOBAL_COOKIE=abc; path=/"}, body: page("", ""), tech: "sitecore", verdict: analyze.Verified},
	{name: "sitecore two paths", body: page("", `<img src="/-/media/images/hero.jpg"><script src="/sitecore/shell/x.js"></script>`), tech: "sitecore", verdict: analyze.Verified},
	// HubSpot
	{name: "hubspot generator", body: page(`<meta name="generator" content="HubSpot">`, ""), tech: "hubspot", verdict: analyze.Verified},
	{name: "hubspot hsstatic", body: page(`<script src="/hs/hsstatic/content-cwv-embed/static-1.1293/embed.js"></script>`, ""), tech: "hubspot", verdict: analyze.Verified},
	// Moodle
	{name: "moodle cookie", headers: map[string]string{"Set-Cookie": "MoodleSession=abc; path=/"}, body: page("", ""), tech: "moodle", verdict: analyze.Verified},
	{name: "moodle yui", body: page(`<script src="https://elearning.site.example/theme/yui_combo.php?rollup/3.17.2/yui-moodlesimple-min.js"></script>`, ""), final: "https://elearning.site.example/", tech: "moodle", verdict: analyze.Verified},
	// OJS
	{name: "ojs generator", body: page(`<meta name="generator" content="Open Journal Systems 3.3.0.8">`, ""), tech: "ojs", verdict: analyze.Verified, version: "3.3.0.8"},
	{name: "ojs cookie", headers: map[string]string{"Set-Cookie": "OJSSID=abc; path=/"}, body: page("", ""), tech: "ojs", verdict: analyze.Verified},
	// Shopify
	{name: "shopify header", headers: map[string]string{"X-ShopId": "12345"}, body: page("", ""), tech: "shopify", verdict: analyze.Verified},
	{name: "shopify cdn script", body: page(`<script src="//cdn.shopify.com/s/files/1/0/t/1/assets/theme.js"></script>`, ""), tech: "shopify", verdict: analyze.Verified},
	{name: "shopify meta", body: page(`<meta name="shopify-checkout-api-token" content="x">`, ""), tech: "shopify", verdict: analyze.Verified},
	// Wix
	{name: "wix generator", body: page(`<meta name="generator" content="Wix.com Website Builder">`, ""), tech: "wix", verdict: analyze.Verified},
	{name: "wix static", body: page(`<script src="https://static.parastorage.com/unpkg/react@18/umd/react.production.min.js"></script>`, ""), tech: "wix", verdict: analyze.Verified},
	// Squarespace
	{name: "squarespace script", body: page(`<script src="https://static1.squarespace.com/static/vta/5c5a519771c10ba3470d8101/scripts/site-bundle.js"></script>`, ""), tech: "squarespace", verdict: analyze.Verified},
	{name: "squarespace server", headers: map[string]string{"Server": "Squarespace"}, body: page("", ""), tech: "squarespace", verdict: analyze.Verified},
	// Webflow
	{name: "webflow html attr", body: `<!DOCTYPE html><html data-wf-page="abc" data-wf-site="def"><head></head><body></body></html>`, tech: "webflow", verdict: analyze.Verified},
	{name: "webflow cdn", body: page(`<link href="https://cdn.prod.website-files.com/abc/css/site.webflow.css" rel="stylesheet">`, ""), tech: "webflow", verdict: analyze.Verified},
	// Weebly
	{name: "weebly", body: page(`<script src="//cdn2.editmysite.com/js/site/main.js"></script>`, ""), tech: "weebly", verdict: analyze.Verified},
	// Blogger
	{name: "blogger generator", body: page(`<meta content='blogger' name='generator'/>`, ""), tech: "blogger", verdict: analyze.Verified},
	{name: "blogger widgets", body: page("", `<script src="https://www.blogger.com/static/v1/widgets/2975350028-widgets.js"></script>`), tech: "blogger", verdict: analyze.Verified},
	// BigCommerce, Duda
	{name: "bigcommerce", body: page(`<script src="https://cdn11.bigcommerce.com/s-abc/stencil/1/js/theme-bundle.main.js"></script>`, ""), tech: "bigcommerce", verdict: analyze.Verified},
	{name: "duda", body: page(`<link rel="stylesheet" href="https://irp.cdn-website.com/abc/files/site.css">`, ""), tech: "duda", verdict: analyze.Verified},
}

var negative = []tcase{
	{name: "plain page", body: page(`<title>Hello</title><link rel="stylesheet" href="/css/site.css">`, `<script src="/js/app.js"></script>`), tech: cms.Tech, verdict: analyze.NoEvidence},
	{name: "other generator", body: page(`<meta name="generator" content="Hugo 0.120.4">`, ""), tech: cms.Tech, verdict: analyze.NoEvidence},
	{name: "joomla path on a CDN", body: page(`<script src="https://cdn.other.example/media/system/js/core.js"></script><link href="https://cdn.other.example/media/jui/css/b.css" rel="stylesheet">`, ""), tech: cms.Tech, verdict: analyze.NoEvidence},
	{name: "links are not assets", body: page("", `<a href="/typo3conf/">x</a><a href="/bitrix/js/">y</a>`), tech: cms.Tech, verdict: analyze.NoEvidence},
	{name: "hotlinked shopify image", body: page("", `<img src="https://cdn.shopify.com/s/files/1/0/products/shoe.jpg">`), tech: cms.Tech, verdict: analyze.NoEvidence},
	{name: "hotlinked wix image", body: page("", `<img src="https://static.wixstatic.com/media/abc.jpg">`), tech: cms.Tech, verdict: analyze.NoEvidence},
	{name: "lookalike host", body: page(`<script src="https://cdn.shopify.com.evil.example/x.js"></script><script src="https://notwebsite-files.com/x.js"></script>`, ""), tech: cms.Tech, verdict: analyze.NoEvidence},
	{name: "generic session cookie", headers: map[string]string{"Set-Cookie": "PHPSESSID=abc; path=/"}, body: page("", ""), tech: cms.Tech, verdict: analyze.NoEvidence},
	{name: "wordpress is not reported here", body: page(`<meta name="generator" content="WordPress 6.6.2">`, ""), tech: cms.Tech, verdict: analyze.NoEvidence},
	{name: "not html", headers: map[string]string{"Content-Type": "application/json"}, body: `{"generator":"Joomla!"}`, tech: cms.Tech, verdict: analyze.Unknown},
	{name: "cross-host redirect", body: page(`<meta name="generator" content="Joomla! - Open Source Content Management">`, ""), final: "https://other.example/", tech: "joomla", verdict: analyze.Probable},
}

func TestRules(t *testing.T) {
	for _, set := range [][]tcase{positive, negative} {
		for _, c := range set {
			t.Run(c.name, func(t *testing.T) {
				final := c.final
				if final == "" {
					final = "https://site.example/"
				}
				target := "site.example"
				if strings.Contains(final, "elearning.") {
					target = "elearning.site.example"
				}
				f, _ := run(t, c.headers, c.body, target, final)
				if f.Tech != c.tech || f.Verdict != c.verdict {
					t.Fatalf("got %s/%s %v, want %s/%s", f.Tech, f.Verdict, f.Evidence, c.tech, c.verdict)
				}
				if f.Version != c.version {
					t.Errorf("version %q, want %q", f.Version, c.version)
				}
			})
		}
	}
}

// Every CMS the analyzer claims to know has at least one verifying test.
func TestEveryRuleIsTested(t *testing.T) {
	covered := map[string]bool{}
	for _, c := range positive {
		if c.verdict == analyze.Verified {
			covered[c.tech] = true
		}
	}
	for _, k := range cms.Known() {
		if !covered[k.Slug] {
			t.Errorf("no verified test for %s (%s)", k.Slug, k.Name)
		}
	}
}

// One CMS per site: a verified WordPress page still stops reading at <body>,
// and a verified Drupal page stops WordPress early too.
func TestExclusiveEarlyExit(t *testing.T) {
	big := strings.Repeat(`<p>lorem ipsum dolor sit amet</p><img src="/img/x.png">`, 1500) // ~80 KB
	wpHead := `<meta name="generator" content="WordPress 6.6.2"><link rel="stylesheet" href="/wp-content/themes/a/style.css">`
	f, res := run(t, nil, page(wpHead, big), "site.example", "https://site.example/")
	if !res.EarlyExit || res.Bytes > 8<<10 {
		t.Fatalf("WordPress page: early=%v bytes=%d, want an early exit at <body>", res.EarlyExit, res.Bytes)
	}
	if res.Findings[0].Verdict != analyze.Verified || f.Verdict != analyze.NoEvidence {
		t.Fatalf("findings %+v", res.Findings)
	}

	f, res = run(t, map[string]string{"X-Generator": "Drupal 10 (https://www.drupal.org)"}, page(`<title>x</title>`, big), "site.example", "https://site.example/")
	if !res.EarlyExit || res.Bytes > 8<<10 || f.Tech != "drupal" || f.Verdict != analyze.Verified {
		t.Fatalf("Drupal page: early=%v bytes=%d finding %+v", res.EarlyExit, res.Bytes, f)
	}

	// No CMS: the page is read to the limit, as before this analyzer existed.
	_, res = run(t, nil, page(`<title>x</title>`, big), "site.example", "https://site.example/")
	if res.EarlyExit || !res.Truncated {
		t.Fatalf("plain page: early=%v truncated=%v", res.EarlyExit, res.Truncated)
	}
}

func BenchmarkPlainPage(b *testing.B) {
	body := page(`<title>x</title><link rel="stylesheet" href="/css/a.css">`, strings.Repeat(`<p>t</p><img src="/img/photo-123.jpg"><script src="/js/app.js?v=1"></script>`, 400))
	h := http.Header{}
	ctx := analyze.Context{Target: "site.example", FinalURL: "https://site.example/", ContentType: "text/html"}
	for _, set := range []struct {
		name string
		f    []analyze.Factory
	}{
		{"wordpress", []analyze.Factory{wordpress.New(wordpress.Options{})}},
		{"wordpress+cms", []analyze.Factory{wordpress.New(wordpress.Options{}), cms.New()}},
	} {
		b.Run(set.name, func(b *testing.B) {
			b.ReportAllocs()
			b.SetBytes(int64(len(body)))
			for i := 0; i < b.N; i++ {
				analyze.Run(h, strings.NewReader(body), ctx, 64<<10, set.f)
			}
		})
	}
}
