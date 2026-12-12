// Package cms detects which CMS or hosted site builder runs a homepage, from
// one response: headers, cookie names, generator meta tags, tag attributes and
// asset URLs. WordPress has its own, deeper analyzer (package wordpress); both
// belong to the exclusive "cms" group, so whichever verifies first ends the
// other's work and pages stop being read early.
//
// Fingerprints are our own, kept in rules.go. Evidence model:
//   - a strong signal (a generator tag, a CMS-only header or cookie, a path no
//     other software uses) verifies a CMS on its own;
//   - two different weak signals verify it; one weak signal is "probable";
//   - asset paths count only on the site's own origin (a CDN or a hotlinked
//     file is not evidence), except platform hosts of hosted builders, which
//     count from <script> and <link> only (hotlinked images do not).
package cms

import (
	"bytes"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"

	"github.com/fahrelop/en-micro/internal/analyze"
)

// Category is the Finding category of every CMS finding.
const Category = "cms"

// Tech is the Finding tech when no CMS was found.
const Tech = "cms"

type kind uint8

const (
	kGenerator kind = iota // meta name=generator content starts with match
	kHeader                // header key; value contains match ("" = present)
	kCookie                // Set-Cookie name starts with match
	kPath                  // same-origin asset path contains match
	kHost                  // <script>/<link> asset host is match or a subdomain of it
	kAttr                  // tag key has attribute attr whose value starts with match ("" = present)
)

type signal struct {
	kind    kind
	key     string // header name, or tag name for kAttr
	attr    string // kAttr attribute
	match   string // lower case
	strong  bool
	version *regexp.Regexp // first group is the version (generator and header values)
	re      *regexp.Regexp // kPath: the lower-case path must also match this
	label   string         // evidence text, derived from the rest
}

// Rule fingerprints one CMS.
type Rule struct {
	Slug, Name string
	signals    []signal
}

// Info names a CMS the analyzer knows.
type Info struct{ Slug, Name string }

// Known lists every CMS the analyzer can report, sorted by name.
func Known() []Info {
	out := make([]Info, 0, len(rules))
	for _, r := range rules {
		out = append(out, Info{r.Slug, r.Name})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

type ref struct {
	rule int
	sig  *signal
}

// Indexes built once from the rule table.
var (
	byGenerator []ref
	byHeader    []ref
	byCookie    []ref
	byPath      []ref
	byHost      []ref
	byTag       = map[string][]ref{}
	// start2 marks the first two bytes of any marker, so the fast path scans an
	// asset URL once instead of searching it for every marker.
	start2 [1 << 16]bool
	cand   = map[uint16][][]byte{} // markers by their first two bytes
)

func init() {
	seen := map[string]bool{}
	for i := range rules {
		for j := range rules[i].signals {
			s := &rules[i].signals[j]
			s.match = strings.ToLower(s.match)
			r := ref{i, s}
			switch s.kind {
			case kGenerator:
				s.label = `generator "` + s.match + `"`
				byGenerator = append(byGenerator, r)
			case kHeader:
				s.key = http.CanonicalHeaderKey(s.key)
				s.label = "header " + s.key
				byHeader = append(byHeader, r)
			case kCookie:
				s.label = "cookie " + s.match + "*"
				byCookie = append(byCookie, r)
			case kPath:
				s.label = "asset path " + s.match
				byPath = append(byPath, r)
			case kHost:
				s.label = "asset host " + s.match
				byHost = append(byHost, r)
			case kAttr:
				s.label = "<" + s.key + " " + s.attr + ">"
				byTag[s.key] = append(byTag[s.key], r)
			}
			// Fast-path markers drop the leading slash: pages often use
			// relative asset URLs ("catalog/view/theme/…").
			if m := strings.TrimPrefix(s.match, "/"); (s.kind == kPath || s.kind == kHost) && !seen[m] {
				seen[m] = true
				k := uint16(m[0])<<8 | uint16(m[1])
				start2[k] = true
				cand[k] = append(cand[k], []byte(m))
			}
		}
	}
}

// New returns a factory.
func New() analyze.Factory {
	return func(ctx analyze.Context) analyze.Analyzer { return newAnalyzer(ctx) }
}

type hit struct {
	strong   bool
	evidence map[string]bool
	version  string
}

type analyzer struct {
	target      string
	base        *url.URL
	finalOrigin string
	hits        map[int]*hit // lazily: most pages have no CMS evidence at all
	inBody      bool
	buf         []byte
}

// Origin strips a leading www. and lower-cases a host.
func Origin(host string) string { return strings.TrimPrefix(strings.ToLower(host), "www.") }

func newAnalyzer(ctx analyze.Context) *analyzer {
	a := &analyzer{target: Origin(ctx.Target)}
	if u, err := url.Parse(ctx.FinalURL); err == nil && u.Host != "" {
		a.base = u
		a.finalOrigin = Origin(u.Hostname())
	}
	return a
}

func (a *analyzer) Group() string { return Category }

func (a *analyzer) Positive() bool {
	_, h := a.best()
	return h != nil && h.verified()
}

func (h *hit) verified() bool { return h.strong || len(h.evidence) >= 2 }

func (a *analyzer) add(r ref, version string) {
	if a.hits == nil {
		a.hits = map[int]*hit{}
	}
	h := a.hits[r.rule]
	if h == nil {
		h = &hit{evidence: map[string]bool{}}
		a.hits[r.rule] = h
	}
	h.evidence[r.sig.label] = true
	if r.sig.strong {
		h.strong = true
	}
	if h.version == "" && version != "" {
		h.version = version
	}
}

func versionOf(s *signal, value string) string {
	if s.version == nil {
		return ""
	}
	if m := s.version.FindStringSubmatch(value); len(m) > 1 {
		return m[1]
	}
	return ""
}

func (a *analyzer) Headers(h http.Header) bool {
	for _, r := range byHeader {
		for _, v := range h.Values(r.sig.key) {
			if r.sig.match == "" || strings.Contains(strings.ToLower(v), r.sig.match) {
				a.add(r, versionOf(r.sig, v))
				break
			}
		}
	}
	if len(byCookie) > 0 {
		for _, c := range h.Values("Set-Cookie") {
			name, _, _ := strings.Cut(c, "=")
			name = strings.ToLower(strings.TrimSpace(name))
			for _, r := range byCookie {
				if strings.HasPrefix(name, r.sig.match) {
					a.add(r, "")
				}
			}
		}
	}
	return false // the generator tag in <head> may still give a version
}

func (a *analyzer) Wants(name []byte) bool {
	switch string(name) {
	case "meta", "link", "script", "img", "source", "base", "body", "html":
		return true
	}
	return false
}

func (a *analyzer) Observe(t *analyze.Tag) bool {
	name := string(t.Name)
	if name == "body" {
		a.inBody = true
	}
	for _, r := range byTag[name] {
		v := t.Get(r.sig.attr)
		if v != nil && (r.sig.match == "" || bytes.HasPrefix(bytes.ToLower(v), []byte(r.sig.match))) {
			a.add(r, "")
		}
	}
	switch name {
	case "base":
		if href := t.Get("href"); len(href) > 0 && a.base != nil {
			if u, err := url.Parse(string(href)); err == nil {
				a.base = a.base.ResolveReference(u)
			}
		}
	case "meta":
		if strings.EqualFold(string(t.Get("name")), "generator") {
			content := strings.TrimSpace(string(t.Get("content")))
			g := strings.ToLower(content)
			for _, r := range byGenerator {
				if strings.HasPrefix(g, r.sig.match) {
					a.add(r, versionOf(r.sig, content))
				}
			}
		}
	case "link":
		a.asset(t.Get("href"), true)
	case "script":
		a.asset(t.Get("src"), true)
	case "img", "source":
		a.asset(t.Get("src"), false)
	}
	// Done once a CMS is verified and nothing better can come: past <head>
	// (where generator versions live) or already with a version.
	_, h := a.best()
	return h != nil && h.verified() && (a.inBody || h.version != "")
}

func (a *analyzer) asset(raw []byte, code bool) {
	if len(raw) == 0 || a.base == nil {
		return
	}
	// Fast path: lower-case into a reused buffer and look for any marker before
	// paying for a URL parse. Almost every asset on a page matches nothing.
	a.buf = append(a.buf[:0], raw...)
	low := a.buf
	for i, c := range low {
		if 'A' <= c && c <= 'Z' {
			low[i] = c + ('a' - 'A')
		}
	}
	if !hasMarker(low) {
		return
	}
	u, err := url.Parse(string(raw))
	if err != nil {
		return
	}
	u = a.base.ResolveReference(u)
	host := strings.ToLower(u.Hostname())
	if code {
		for _, r := range byHost {
			if host == r.sig.match || strings.HasSuffix(host, "."+r.sig.match) {
				a.add(r, "")
			}
		}
	}
	if Origin(host) != a.finalOrigin {
		return // CDN or third-party file: not evidence for this site
	}
	path := strings.ToLower(u.Path)
	for _, r := range byPath {
		if strings.Contains(path, r.sig.match) && (r.sig.re == nil || r.sig.re.MatchString(path)) {
			a.add(r, "")
		}
	}
}

func hasMarker(low []byte) bool {
	for i := 0; i+1 < len(low); i++ {
		k := uint16(low[i])<<8 | uint16(low[i+1])
		if !start2[k] {
			continue
		}
		for _, m := range cand[k] {
			if bytes.HasPrefix(low[i:], m) {
				return true
			}
		}
	}
	return false
}

// best returns the strongest candidate: verified before probable, then the
// most evidence, then rule order (stable).
func (a *analyzer) best() (int, *hit) {
	bi, bh := -1, (*hit)(nil)
	for i, h := range a.hits {
		if bh == nil || better(i, h, bi, bh) {
			bi, bh = i, h
		}
	}
	return bi, bh
}

func better(i int, h *hit, j int, o *hit) bool {
	if h.verified() != o.verified() {
		return h.verified()
	}
	if h.strong != o.strong {
		return h.strong
	}
	if len(h.evidence) != len(o.evidence) {
		return len(h.evidence) > len(o.evidence)
	}
	return i < j
}

func (a *analyzer) Finish(s analyze.State) analyze.Finding {
	f := analyze.Finding{Tech: Tech, Category: Category, Verdict: analyze.NoEvidence, Evidence: []string{}}
	i, h := a.best()
	if h == nil {
		if !s.HTML {
			f.Verdict = analyze.Unknown
		}
		return f
	}
	f.Tech = rules[i].Slug
	for e := range h.evidence {
		f.Evidence = append(f.Evidence, e)
	}
	sort.Strings(f.Evidence)
	f.Version = h.version
	f.Verdict = analyze.Probable
	if h.verified() {
		f.Verdict = analyze.Verified
		if a.finalOrigin == "" || a.finalOrigin != a.target {
			f.Verdict = analyze.Probable
			f.Evidence = append(f.Evidence, "cross-host redirect")
		}
	}
	return f
}
