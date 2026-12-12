// Package wordpress detects WordPress from one homepage response.
//
// Speed rules: header evidence is checked before the body; once a site is
// verified the analyzer stops at the <body> tag (the version lives in <head>),
// so most WordPress pages are only read up to the end of their head.
package wordpress

import (
	"bytes"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/fahrelop/en-micro/internal/analyze"
)

const Tech = "wordpress"

const (
	evGenerator   = "generator meta"
	evRESTHeader  = "REST API Link header"
	evRESTLink    = "REST API link tag"
	evPingback    = "X-Pingback xmlrpc header"
	evWPContent   = "wp-content resource"
	evWPIncludes  = "wp-includes resource"
	evCrossHost   = "cross-host redirect"
	maxComponents = 64
)

var (
	restRel    = []byte("https://api.w.org/")
	wpContent  = []byte("/wp-content/")
	wpIncludes = []byte("/wp-includes/")
)

var versionRe = regexp.MustCompile(`^\d+\.\d+(?:\.\d+)?$`)

// Options tune the analyzer.
type Options struct {
	// Components records plugin and theme slugs seen in asset URLs.
	Components bool
}

// New returns a factory with the given options.
func New(opt Options) analyze.Factory {
	return func(ctx analyze.Context) analyze.Analyzer { return newAnalyzer(ctx, opt) }
}

type analyzer struct {
	opt         Options
	target      string
	base        *url.URL
	finalOrigin string
	evidence    map[string]bool
	strong      bool
	version     string
	verVersion  string // fallback from ?ver= on wp-includes assets
	components  map[string]bool
}

// Origin strips a leading www. and lower-cases a host.
func Origin(host string) string { return strings.TrimPrefix(strings.ToLower(host), "www.") }

func newAnalyzer(ctx analyze.Context, opt Options) *analyzer {
	a := &analyzer{opt: opt, target: Origin(ctx.Target), evidence: map[string]bool{}}
	if u, err := url.Parse(ctx.FinalURL); err == nil && u.Host != "" {
		a.base = u
		a.finalOrigin = Origin(u.Hostname())
	}
	if opt.Components {
		a.components = map[string]bool{}
	}
	return a
}

// Group and Positive make WordPress exclusive with the other CMS analyzers.
func (a *analyzer) Group() string  { return "cms" }
func (a *analyzer) Positive() bool { return a.verified() }

func (a *analyzer) verified() bool {
	return a.strong || (a.evidence[evWPContent] && a.evidence[evWPIncludes])
}

func (a *analyzer) Headers(h http.Header) bool {
	for _, link := range h.Values("Link") {
		if strings.Contains(link, "https://api.w.org/") {
			a.evidence[evRESTHeader] = true
			a.strong = true
		}
	}
	if p := h.Get("X-Pingback"); strings.HasSuffix(strings.TrimSpace(p), "/xmlrpc.php") {
		a.evidence[evPingback] = true
	}
	return false // still read <head> for the version
}

func (a *analyzer) Wants(name []byte) bool {
	switch string(name) {
	case "meta", "link", "script", "img", "base", "body", "source":
		return true
	}
	return false
}

func (a *analyzer) Observe(t *analyze.Tag) bool {
	switch string(t.Name) {
	case "body":
		// End of <head>: a verified site with no version in head will not
		// produce one later, so stop reading.
		return a.verified() && !a.opt.Components
	case "base":
		if href := t.Get("href"); len(href) > 0 && a.base != nil {
			if u, err := url.Parse(string(href)); err == nil {
				a.base = a.base.ResolveReference(u)
			}
		}
	case "meta":
		if strings.EqualFold(string(t.Get("name")), "generator") {
			g := strings.ToLower(strings.TrimSpace(string(t.Get("content"))))
			if g == "wordpress" || strings.HasPrefix(g, "wordpress ") {
				a.evidence[evGenerator] = true
				a.strong = true
				if v := strings.TrimSpace(strings.TrimPrefix(g, "wordpress")); versionRe.MatchString(v) {
					a.version = v
				}
			}
		}
	case "link":
		a.asset(t.Get("href"), t.Get("rel"))
	case "script", "img", "source":
		a.asset(t.Get("src"), nil)
	}
	return a.verified() && a.version != "" && !a.opt.Components
}

func (a *analyzer) asset(raw, rel []byte) {
	if len(raw) == 0 || a.base == nil || a.finalOrigin == "" {
		return
	}
	// Fast filter: almost every asset on a page is irrelevant; skip the URL
	// parse (the main allocation cost) unless the raw value can matter.
	isREST := rel != nil && bytes.Contains(rel, restRel)
	if !isREST && !bytes.Contains(raw, wpContent) && !bytes.Contains(raw, wpIncludes) {
		return
	}
	if !isREST && a.components == nil {
		hasInc := bytes.Contains(raw, wpIncludes)
		if a.evidence[evWPContent] && (!hasInc || (a.evidence[evWPIncludes] && a.verVersion != "")) {
			return // nothing more to learn from this asset
		}
	}
	u, err := url.Parse(string(raw))
	if err != nil {
		return
	}
	u = a.base.ResolveReference(u)
	if Origin(u.Hostname()) != a.finalOrigin {
		return // CDN or third-party asset: not evidence for this host
	}
	path := strings.ToLower(u.Path)
	if i := strings.Index(path, "/wp-content/"); i >= 0 {
		a.evidence[evWPContent] = true
		a.component(path[i+len("/wp-content/"):])
	}
	if strings.Contains(path, "/wp-includes/") {
		a.evidence[evWPIncludes] = true
		if v := u.Query().Get("ver"); a.verVersion == "" && versionRe.MatchString(v) {
			a.verVersion = v
		}
	}
	if rel != nil && strings.Contains(string(rel), "https://api.w.org/") &&
		(strings.Contains(path, "/wp-json") || u.Query().Has("rest_route")) {
		a.evidence[evRESTLink] = true
		a.strong = true
	}
}

// component records "plugin:slug" / "theme:slug" from a path after /wp-content/.
func (a *analyzer) component(rest string) {
	if a.components == nil || len(a.components) >= maxComponents {
		return
	}
	parts := strings.SplitN(rest, "/", 3)
	if len(parts) < 3 || parts[1] == "" {
		return
	}
	switch parts[0] {
	case "plugins":
		a.components["plugin:"+parts[1]] = true
	case "themes":
		a.components["theme:"+parts[1]] = true
	}
}

func (a *analyzer) Finish(s analyze.State) analyze.Finding {
	f := analyze.Finding{Tech: Tech, Category: "cms", Verdict: analyze.NoEvidence, Evidence: []string{}}
	if !s.HTML && len(a.evidence) == 0 {
		f.Verdict = analyze.Unknown
		return f
	}
	for e := range a.evidence {
		f.Evidence = append(f.Evidence, e)
	}
	sort.Strings(f.Evidence)
	switch {
	case a.verified():
		f.Verdict = analyze.Verified
		if a.finalOrigin == "" || a.finalOrigin != a.target {
			f.Verdict = analyze.Probable
			f.Evidence = append(f.Evidence, evCrossHost)
		}
	case len(a.evidence) > 0:
		f.Verdict = analyze.Probable
	}
	if f.Verdict != analyze.NoEvidence {
		f.Version = a.version
		if f.Version == "" {
			f.Version = a.verVersion
		}
	}
	for c := range a.components {
		f.Components = append(f.Components, c)
	}
	sort.Strings(f.Components)
	return f
}
