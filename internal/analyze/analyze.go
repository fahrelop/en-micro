// Package analyze runs technology analyzers over one bounded, streamed HTTP
// response. The body is tokenized once and shared by every analyzer; reading
// stops early as soon as every analyzer has reached a final verdict.
package analyze

import (
	"io"
	"net/http"
	"strings"

	"golang.org/x/net/html"
)

// Verdicts, strongest first. "unknown" means the response could not be
// analyzed (transport failure, non-HTML) and is never a claim of absence.
const (
	Verified   = "verified"
	Probable   = "probable"
	NoEvidence = "no_evidence"
	Unknown    = "unknown"
)

// Context describes the response being analyzed.
type Context struct {
	Target      string // hostname that was requested
	FinalURL    string // URL of the response after redirects
	ContentType string
}

// State is passed to Finish.
type State struct {
	HTML      bool // body was HTML and was tokenized
	Complete  bool // whole body was read (no truncation, no early exit)
	EarlyExit bool // reading stopped because all analyzers were done
}

// Attr is one tag attribute. Key is lower case; values are only valid during
// the Observe call.
type Attr struct{ Key, Val []byte }

// Tag is a start or self-closing tag. Name is lower case. The slices are reused
// between calls: analyzers must copy anything they keep.
type Tag struct {
	Name  []byte
	Attrs []Attr
}

// Get returns the value of the named attribute (case-insensitive key).
func (t *Tag) Get(key string) []byte {
	for _, a := range t.Attrs {
		if string(a.Key) == key {
			return a.Val
		}
	}
	return nil
}

// Finding is the outcome of one analyzer.
type Finding struct {
	Tech string `json:"tech"`
	// Category groups technologies, e.g. "cms". Empty for older agents.
	Category string   `json:"category,omitempty"`
	Verdict  string   `json:"verdict"`
	Version  string   `json:"version,omitempty"`
	Evidence []string `json:"evidence"`
	// Components are sub-technologies such as "plugin:woocommerce".
	Components []string `json:"components,omitempty"`
}

// Analyzer inspects headers and HTML tags of one response.
type Analyzer interface {
	// Headers is called once before the body. Returning true means the
	// analyzer is already done and needs no body.
	Headers(h http.Header) (done bool)
	// Wants reports whether tags with this lower-case name are interesting.
	Wants(name []byte) bool
	// Observe receives wanted tags. Returning true means the analyzer is done.
	Observe(t *Tag) (done bool)
	Finish(State) Finding
}

// Exclusive is implemented by analyzers of technologies that rule each other
// out: a site runs one CMS. Once one analyzer of a group is done with a
// positive result, Run stops feeding the others of that group, so a verified
// WordPress site still stops reading at <body>.
type Exclusive interface {
	Group() string
	Positive() bool
}

// Factory creates fresh per-response analyzer state.
type Factory func(Context) Analyzer

// Result of analyzing one response.
type Result struct {
	Findings  []Finding
	Bytes     int64 // body bytes read
	Truncated bool  // body was larger than the limit
	EarlyExit bool
}

type countingReader struct {
	r io.Reader
	n int64
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += int64(n)
	return n, err
}

// IsHTML reports whether a Content-Type should be tokenized. A missing type is
// treated as HTML because many small servers omit it.
func IsHTML(contentType string) bool {
	kind := strings.ToLower(strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0]))
	return kind == "" || kind == "text/html" || kind == "application/xhtml+xml"
}

// Run analyzes headers and at most limit bytes of body. The caller still owns
// and must close body; Run never reads past the point where all analyzers are
// done, which is the main speed win on large pages.
func Run(header http.Header, body io.Reader, ctx Context, limit int64, factories []Factory) (Result, error) {
	if limit < 0 {
		limit = 0
	}
	analyzers := make([]Analyzer, len(factories))
	done := make([]bool, len(factories))
	pending := len(factories)
	markDone := func(i int) {
		done[i] = true
		pending--
		ex, ok := analyzers[i].(Exclusive)
		if !ok || !ex.Positive() {
			return
		}
		for j, b := range analyzers {
			if j == i || done[j] || b == nil {
				continue
			}
			if other, ok := b.(Exclusive); ok && other.Group() == ex.Group() {
				done[j] = true
				pending--
			}
		}
	}
	for i, f := range factories {
		analyzers[i] = f(ctx)
	}
	for i, a := range analyzers {
		if !done[i] && a.Headers(header) {
			markDone(i)
		}
	}
	reader := &countingReader{r: io.LimitReader(body, limit+1)}
	state := State{HTML: IsHTML(ctx.ContentType)}
	finish := func(complete bool, err error) (Result, error) {
		res := Result{Bytes: reader.n, Truncated: reader.n > limit, EarlyExit: state.EarlyExit}
		if res.Truncated {
			res.Bytes = limit
		}
		state.Complete = complete && !res.Truncated && !state.EarlyExit
		res.Findings = make([]Finding, len(analyzers))
		for i, a := range analyzers {
			res.Findings[i] = a.Finish(state)
		}
		return res, err
	}
	if len(analyzers) == 0 || pending == 0 {
		state.EarlyExit = len(analyzers) > 0
		return finish(true, nil)
	}
	if !state.HTML {
		return finish(false, nil)
	}
	z := html.NewTokenizer(reader)
	z.SetMaxBuf(int(limit + 1))
	var tag Tag
	for {
		tt := z.Next()
		switch tt {
		case html.ErrorToken:
			err := z.Err()
			if err == io.EOF {
				return finish(true, nil)
			}
			if err == html.ErrBufferExceeded {
				return finish(false, nil)
			}
			return finish(false, err)
		case html.StartTagToken, html.SelfClosingTagToken:
			name, hasAttr := z.TagName()
			wanted := false
			for i, a := range analyzers {
				if !done[i] && a.Wants(name) {
					wanted = true
					break
				}
			}
			if !wanted {
				continue
			}
			tag.Name = append(tag.Name[:0], name...)
			tag.Attrs = tag.Attrs[:0]
			for hasAttr {
				var k, v []byte
				k, v, hasAttr = z.TagAttr()
				tag.Attrs = append(tag.Attrs, Attr{Key: k, Val: v}) // valid until z.Next
			}
			for i, a := range analyzers {
				if done[i] || !a.Wants(tag.Name) {
					continue
				}
				if a.Observe(&tag) {
					markDone(i)
				}
			}
			if pending == 0 {
				state.EarlyExit = true
				return finish(false, nil)
			}
		}
	}
}
