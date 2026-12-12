package query

import (
	"regexp"
	"strings"
	"testing"
)

func TestCompile(t *testing.T) {
	TechAliases = map[string]string{"open journal systems": "ojs", "wordpress": "wordpress"}
	cases := []struct {
		q     string
		where string
		args  []any
	}{
		{`app="joomla"`, `COALESCE((techs @> ARRAY[$1::text]), false)`, []any{"joomla"}},
		{`app="Open Journal Systems"`, `COALESCE((techs @> ARRAY[$1::text]), false)`, []any{"ojs"}},
		{`"shop"`, `COALESCE((host LIKE $1 ESCAPE '\'), false)`, []any{"%shop%"}},
		{`host=="WWW.Example.org"`, `COALESCE((host = $1), false)`, []any{"example.org"}},
		{`domain="go.id"`, `COALESCE(((host = $1 OR host LIKE $2 ESCAPE '\')), false)`, []any{"go.id", "%.go.id"}},
		{`server!="nginx"`, `NOT COALESCE((server ILIKE $1 ESCAPE '\'), false)`, []any{"%nginx%"}},
		{`server=="nginx"`, `COALESCE((lower(server) = $1), false)`, []any{"nginx"}},
		{`ip="203.0.113.7/24"`, `COALESCE((ip <<= $1::inet), false)`, []any{"203.0.113.0/24"}},
		{`ip="2001:db8::1"`, `COALESCE((ip <<= $1::inet), false)`, []any{"2001:db8::1/128"}},
		{`status_code="404"`, `COALESCE((status = $1), false)`, []any{404}},
		{`app=="drupal"`, `COALESCE((techs @> ARRAY[$1::text]), false)`, []any{"drupal"}}, // == on a non-exact field acts as =
		{`wp.plugin="WooCommerce"`, `COALESCE((components @> ARRAY[$1::text]), false)`, []any{"plugin:woocommerce"}},
		{`server="100%_\\x"`, `COALESCE((server ILIKE $1 ESCAPE '\'), false)`, []any{`%100\%\_\\x%`}},
		{`a="\"quoted\""`, "", nil}, // unknown field, see errors below
		{`app="wordpress" && (domain="ac.id" || domain="go.id") && cert.valid="false"`,
			`((COALESCE((techs @> ARRAY[$1::text]), false) AND (COALESCE(((host = $2 OR host LIKE $3 ESCAPE '\')), false) OR COALESCE(((host = $4 OR host LIKE $5 ESCAPE '\')), false))) AND COALESCE(((tls->>'valid')::boolean = $6), false))`,
			[]any{"wordpress", "ac.id", "%.ac.id", "go.id", "%.go.id", false}},
	}
	for _, c := range cases {
		if c.where == "" {
			continue
		}
		got, err := Compile(c.q, 1)
		if err != nil {
			t.Fatalf("%s: %v", c.q, err)
		}
		if got.Where != c.where {
			t.Errorf("%s:\n got  %s\n want %s", c.q, got.Where, c.where)
		}
		if len(got.Args) != len(c.args) {
			t.Errorf("%s: args %v, want %v", c.q, got.Args, c.args)
			continue
		}
		for i := range c.args {
			if got.Args[i] != c.args[i] {
				t.Errorf("%s: arg %d = %#v, want %#v", c.q, i, got.Args[i], c.args[i])
			}
		}
	}
	// Placeholders start at the offset the caller asks for.
	if got, _ := Compile(`app="x"`, 3); !strings.Contains(got.Where, "$3") {
		t.Fatalf("offset ignored: %s", got.Where)
	}
}

func TestErrors(t *testing.T) {
	for q, pos := range map[string]int{
		``:                       0,
		`app=`:                   4,
		`app="x`:                 4,
		`nope="x"`:               0,
		`app="x" &&`:             10,
		`(app="x"`:               8,
		`app="x")`:               7,
		`app "x"`:                4,
		`status_code="ok"`:       0,
		`ip="10.0.0.300"`:        0,
		`after="yesterday"`:      0,
		`cert.valid="maybe"`:     0,
		`app="x" ; DROP TABLE x`: 8,
		`app="x" & app="y"`:      8,
		strings.Repeat("(", 9) + `"x"` + strings.Repeat(")", 9): 8,
	} {
		_, err := Compile(q, 1)
		e, ok := err.(*Error)
		if !ok {
			t.Errorf("%q: err %v, want *Error", q, err)
			continue
		}
		if e.Pos != pos {
			t.Errorf("%q: pos %d (%s), want %d", q, e.Pos, e.Msg, pos)
		}
	}
	long := strings.Repeat(`app="x" || `, 20) + `app="y"`
	if _, err := Compile(long, 1); err == nil || !strings.Contains(err.Error(), "more than 20") {
		t.Errorf("21 terms: %v", err)
	}
	if _, err := Compile(`"`+strings.Repeat("a", 300)+`"`, 1); err == nil {
		t.Error("300-character value accepted")
	}
}

// sample is a valid value per field, used to prove values never reach the SQL.
var sample = map[string]string{
	"app": "joomla", "tech": "joomla", "cms": "drupal", "version": "6", "host": "a", "domain": "a.b", "ip": "1.2.3.4",
	"status_code": "200", "server": "a", "powered_by": "a", "content_type": "a", "cert.subject": "a", "cert.issuer": "a",
	"cert.valid": "true", "wp.plugin": "a", "wp.theme": "a", "after": "2026-01-01", "before": "2026-01-01",
}

// rebuild prints a parsed query with every value replaced by the field's sample.
// It adds only the parentheses the tree needs (&& binds tighter than ||, both
// are left-associative), so it never nests deeper than the original query:
// wrapping every Bool turned a valid 10-term chain into 9 levels and broke the
// fuzz test in CI.
func rebuild(n Node) string {
	switch n := n.(type) {
	case Bool:
		l, r := rebuild(n.Left), rebuild(n.Right)
		if lb, ok := n.Left.(Bool); ok && n.Op == "&&" && lb.Op == "||" {
			l = "(" + l + ")"
		}
		if rb, ok := n.Right.(Bool); ok && (rb.Op == n.Op || (n.Op == "&&" && rb.Op == "||")) {
			r = "(" + r + ")"
		}
		return l + " " + n.Op + " " + r
	case Term:
		return n.Field + n.Op + `"` + sample[n.Field] + `"`
	}
	return ""
}

// The rebuilt query parses to the same tree as the original, without deeper nesting.
func TestRebuildKeepsStructure(t *testing.T) {
	for _, q := range []string{
		strings.TrimSuffix(strings.Repeat(`"a" && `, 10), " && "), // the CI fuzz failure
		`"a" || "b" && "c"`, `("a" || "b") && "c"`, `"a" && ("b" && "c")`, `"a" || ("b" || "c")`, `("a" && "b") || "c"`,
		`(((((((("a"))))))))`, `"a" && ("b" || ("c" && ("d" || "e")))`,
	} {
		n, err := Parse(q)
		if err != nil {
			t.Fatalf("%s: %v", q, err)
		}
		m, err := Parse(rebuild(n))
		if err != nil {
			t.Fatalf("%s → %s: %v", q, rebuild(n), err)
		}
		if rebuild(m) != rebuild(n) {
			t.Errorf("%s: structure changed: %s vs %s", q, rebuild(n), rebuild(m))
		}
	}
}

var placeholder = regexp.MustCompile(`\$\d+`)

func TestEveryFieldHasASample(t *testing.T) {
	for _, f := range Fields() {
		if _, ok := sample[f.Name]; !ok {
			t.Errorf("field %s has no sample value", f.Name)
		}
	}
}

// FuzzQuery: arbitrary input never panics; when it compiles, the SQL is the
// same as for the same query with harmless values (so no input text reaches
// the SQL) and every placeholder has an argument.
func FuzzQuery(f *testing.F) {
	for _, s := range []string{`app="joomla"`, `"shop" && server!="nginx"`, `(domain="go.id" || ip="10.0.0.0/8") && status_code="200"`,
		`app="x\"'; DROP TABLE assets; --"`, `cert.issuer=="Let's Encrypt"`, `version=="6.6.2"`, `((("a")))`, `a=b`, strings.TrimSuffix(strings.Repeat(`"a"&&`, 10), "&&"), "\x00\"", `after="2026-02-30"`} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, q string) {
		c, err := Compile(q, 1)
		if err != nil {
			if _, ok := err.(*Error); !ok {
				t.Fatalf("non-query error %T %v", err, err)
			}
			return
		}
		if n := len(placeholder.FindAllString(c.Where, -1)); n != len(c.Args) {
			t.Fatalf("%d placeholders, %d args: %s", n, len(c.Args), c.Where)
		}
		n, _ := Parse(q)
		ref, err := Compile(rebuild(n), 1)
		if err != nil {
			t.Fatalf("rebuilt query failed: %q: %v", rebuild(n), err)
		}
		if ref.Where != c.Where {
			t.Fatalf("SQL depends on values:\n%s\n%s", c.Where, ref.Where)
		}
	})
}
