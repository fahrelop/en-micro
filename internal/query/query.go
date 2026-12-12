// Package query parses the en-micro lens search language and compiles it to a
// parameterized SQL condition over the assets table.
//
//	app="joomla" && (domain="go.id" || domain="ac.id") && status_code!="404"
//
// Grammar:
//
//	expr  = and { "||" and }
//	and   = unary { "&&" unary }
//	unary = "(" expr ")" | term
//	term  = field op string | string       // a bare string searches hosts
//	op    = "=" (contains / match) | "==" (exact) | "!=" (not)
//
// Every user value travels as a bind parameter: the compiled SQL contains only
// fixed fragments, column names and $n placeholders, never input text.
package query

import (
	"fmt"
	"net/netip"
	"sort"
	"strconv"
	"strings"
	"time"
)

// Limits keep a single query cheap to parse and to plan.
const (
	MaxLen      = 1024
	MaxTerms    = 20
	MaxDepth    = 8
	MaxValueLen = 256
)

// Error is a syntax or field error at a byte offset of the query.
type Error struct {
	Pos int    `json:"pos"`
	Msg string `json:"message"`
}

func (e *Error) Error() string { return fmt.Sprintf("query error at %d: %s", e.Pos, e.Msg) }

func errAt(pos int, format string, a ...any) *Error {
	return &Error{Pos: pos, Msg: fmt.Sprintf(format, a...)}
}

// ---------- lexer ----------

type tokKind int

const (
	tEOF tokKind = iota
	tIdent
	tString
	tOp // = == !=
	tAnd
	tOr
	tLParen
	tRParen
)

type token struct {
	kind tokKind
	text string // ident, op, or unescaped string
	pos  int
}

func lex(q string) ([]token, error) {
	var out []token
	for i := 0; i < len(q); {
		c := q[i]
		switch {
		case c == ' ' || c == '\t' || c == '\n' || c == '\r':
			i++
		case c == '(':
			out = append(out, token{tLParen, "(", i})
			i++
		case c == ')':
			out = append(out, token{tRParen, ")", i})
			i++
		case strings.HasPrefix(q[i:], "&&"):
			out = append(out, token{tAnd, "&&", i})
			i += 2
		case strings.HasPrefix(q[i:], "||"):
			out = append(out, token{tOr, "||", i})
			i += 2
		case strings.HasPrefix(q[i:], "=="), strings.HasPrefix(q[i:], "!="):
			out = append(out, token{tOp, q[i : i+2], i})
			i += 2
		case c == '=':
			out = append(out, token{tOp, "=", i})
			i++
		case c == '"':
			start := i
			var b strings.Builder
			i++
			closed := false
			for i < len(q) {
				if q[i] == '\\' && i+1 < len(q) && (q[i+1] == '"' || q[i+1] == '\\') {
					b.WriteByte(q[i+1])
					i += 2
					continue
				}
				if q[i] == '"' {
					closed = true
					i++
					break
				}
				b.WriteByte(q[i])
				i++
			}
			if !closed {
				return nil, errAt(start, "unterminated string")
			}
			if b.Len() > MaxValueLen {
				return nil, errAt(start, "value longer than %d characters", MaxValueLen)
			}
			out = append(out, token{tString, b.String(), start})
		case isIdent(c):
			start := i
			for i < len(q) && isIdent(q[i]) {
				i++
			}
			out = append(out, token{tIdent, strings.ToLower(q[start:i]), start})
		default:
			return nil, errAt(i, "unexpected character %q", c)
		}
	}
	return append(out, token{tEOF, "", len(q)}), nil
}

func isIdent(c byte) bool {
	return c == '_' || c == '.' || ('a' <= c && c <= 'z') || ('A' <= c && c <= 'Z') || ('0' <= c && c <= '9')
}

// ---------- AST ----------

// Node is a parsed expression.
type Node interface{ node() }

// Bool is a && or || of two nodes.
type Bool struct {
	Op          string // "&&" or "||"
	Left, Right Node
}

// Term is one field comparison.
type Term struct {
	Field, Op, Value string
	Pos              int
}

func (Bool) node() {}
func (Term) node() {}

type parser struct {
	toks  []token
	i     int
	terms int
}

// Parse parses a query.
func Parse(q string) (Node, error) {
	if strings.TrimSpace(q) == "" {
		return nil, errAt(0, "empty query")
	}
	if len(q) > MaxLen {
		return nil, errAt(MaxLen, "query longer than %d characters", MaxLen)
	}
	toks, err := lex(q)
	if err != nil {
		return nil, err
	}
	p := &parser{toks: toks}
	n, err := p.or(0)
	if err != nil {
		return nil, err
	}
	if t := p.peek(); t.kind != tEOF {
		return nil, errAt(t.pos, "unexpected %q", t.text)
	}
	return n, nil
}

func (p *parser) peek() token { return p.toks[p.i] }
func (p *parser) next() token { t := p.toks[p.i]; p.i++; return t }

func (p *parser) or(depth int) (Node, error) {
	left, err := p.and(depth)
	if err != nil {
		return nil, err
	}
	for p.peek().kind == tOr {
		p.next()
		right, err := p.and(depth)
		if err != nil {
			return nil, err
		}
		left = Bool{"||", left, right}
	}
	return left, nil
}

func (p *parser) and(depth int) (Node, error) {
	left, err := p.unary(depth)
	if err != nil {
		return nil, err
	}
	for p.peek().kind == tAnd {
		p.next()
		right, err := p.unary(depth)
		if err != nil {
			return nil, err
		}
		left = Bool{"&&", left, right}
	}
	return left, nil
}

func (p *parser) unary(depth int) (Node, error) {
	t := p.next()
	switch t.kind {
	case tLParen:
		if depth+1 > MaxDepth {
			return nil, errAt(t.pos, "parentheses nested deeper than %d", MaxDepth)
		}
		n, err := p.or(depth + 1)
		if err != nil {
			return nil, err
		}
		if c := p.next(); c.kind != tRParen {
			return nil, errAt(c.pos, "missing )")
		}
		return n, nil
	case tString:
		return p.term(Term{Field: "host", Op: "=", Value: t.text, Pos: t.pos})
	case tIdent:
		op := p.next()
		if op.kind != tOp {
			return nil, errAt(op.pos, `expected =, == or != after %s`, t.text)
		}
		v := p.next()
		if v.kind != tString {
			return nil, errAt(v.pos, `expected a "quoted value"`)
		}
		return p.term(Term{Field: t.text, Op: op.text, Value: v.text, Pos: t.pos})
	case tEOF:
		return nil, errAt(t.pos, "query ends too early")
	default:
		return nil, errAt(t.pos, "unexpected %q", t.text)
	}
}

func (p *parser) term(t Term) (Node, error) {
	p.terms++
	if p.terms > MaxTerms {
		return nil, errAt(t.Pos, "more than %d conditions", MaxTerms)
	}
	f, ok := fields[t.Field]
	if !ok {
		return nil, errAt(t.Pos, "unknown field %q: see the field list in the docs", t.Field)
	}
	if t.Op == "==" && !f.exact {
		t.Op = "="
	}
	return t, nil
}

// ---------- compiler ----------

// Compiled is a WHERE condition and its bind arguments, numbered from the
// offset given to Compile.
type Compiled struct {
	Where string
	Args  []any
}

// Compile parses q and compiles it. Placeholders start at $first.
func Compile(q string, first int) (Compiled, error) {
	n, err := Parse(q)
	if err != nil {
		return Compiled{}, err
	}
	c := &compiler{next: first}
	w, err := c.node(n)
	if err != nil {
		return Compiled{}, err
	}
	return Compiled{Where: w, Args: c.args}, nil
}

type compiler struct {
	args []any
	next int
}

func (c *compiler) arg(v any) string {
	c.args = append(c.args, v)
	c.next++
	return "$" + strconv.Itoa(c.next-1)
}

func (c *compiler) node(n Node) (string, error) {
	switch n := n.(type) {
	case Bool:
		l, err := c.node(n.Left)
		if err != nil {
			return "", err
		}
		r, err := c.node(n.Right)
		if err != nil {
			return "", err
		}
		op := " AND "
		if n.Op == "||" {
			op = " OR "
		}
		return "(" + l + op + r + ")", nil
	case Term:
		cond, err := fields[n.Field].sql(c, n)
		if err != nil {
			return "", err
		}
		// NULL-safe: a missing server or certificate is "not nginx", never unknown.
		if n.Op == "!=" {
			return "NOT COALESCE((" + cond + "), false)", nil
		}
		return "COALESCE((" + cond + "), false)", nil
	}
	return "", errAt(0, "internal: unknown node")
}

// ---------- fields ----------

type field struct {
	help  string
	exact bool // "==" differs from "="
	sql   func(c *compiler, t Term) (string, error)
}

// FieldInfo documents one search field.
type FieldInfo struct {
	Name, Help string
	Exact      bool
}

// Fields lists the search fields, sorted by name.
func Fields() []FieldInfo {
	out := make([]FieldInfo, 0, len(fields))
	for name, f := range fields {
		out = append(out, FieldInfo{name, f.help, f.exact})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func contains(c *compiler, col string, t Term) string {
	if t.Op == "==" {
		return "lower(" + col + ") = " + c.arg(strings.ToLower(t.Value))
	}
	return col + " ILIKE " + c.arg("%"+likeEscape(t.Value)+"%") + ` ESCAPE '\'`
}

// TechAliases maps lower-case display names and slugs to tech slugs. The api
// package fills it from the analyzers at startup.
var TechAliases = map[string]string{}

func techSlug(v string) string {
	v = strings.ToLower(strings.TrimSpace(v))
	if s, ok := TechAliases[v]; ok {
		return s
	}
	return v
}

var fields map[string]field

func init() {
	tech := field{help: `technology or CMS, by slug or name: app="joomla", app="Open Journal Systems"`,
		sql: func(c *compiler, t Term) (string, error) {
			return "techs @> ARRAY[" + c.arg(techSlug(t.Value)) + "::text]", nil
		}}
	host := field{help: `host contains the text (host=="x.org" for exact)`, exact: true,
		sql: func(c *compiler, t Term) (string, error) {
			v := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(t.Value)), "www.")
			if t.Op == "==" {
				return "host = " + c.arg(v), nil
			}
			return "host LIKE " + c.arg("%"+likeEscape(v)+"%") + ` ESCAPE '\'`, nil
		}}
	fields = map[string]field{
		"app":  tech,
		"tech": tech,
		"cms": {help: `the site's CMS: cms="drupal"`, sql: func(c *compiler, t Term) (string, error) {
			return "cms = " + c.arg(techSlug(t.Value)), nil
		}},
		"version": {help: `version of any detected technology, prefix match: version="6.6" (== for exact)`, exact: true,
			sql: func(c *compiler, t Term) (string, error) {
				if t.Op == "==" {
					return "EXISTS (SELECT 1 FROM jsonb_each_text(tech_versions) tv WHERE tv.value = " + c.arg(t.Value) + ")", nil
				}
				return "EXISTS (SELECT 1 FROM jsonb_each_text(tech_versions) tv WHERE tv.value LIKE " + c.arg(likeEscape(t.Value)+"%") + ` ESCAPE '\')`, nil
			}},
		"host": host,
		"domain": {help: `a domain and all its subdomains: domain="go.id"`,
			sql: func(c *compiler, t Term) (string, error) {
				v := strings.Trim(strings.ToLower(strings.TrimSpace(t.Value)), ".")
				if v == "" {
					return "", errAt(t.Pos, "domain is empty")
				}
				return "(host = " + c.arg(v) + " OR host LIKE " + c.arg("%."+likeEscape(v)) + ` ESCAPE '\')`, nil
			}},
		"ip": {help: `IP address or CIDR range: ip="203.0.113.0/24"`,
			sql: func(c *compiler, t Term) (string, error) {
				v := strings.TrimSpace(t.Value)
				p, err := netip.ParsePrefix(v)
				if err != nil {
					a, err2 := netip.ParseAddr(v)
					if err2 != nil {
						return "", errAt(t.Pos, "ip must be an address or CIDR range")
					}
					p = netip.PrefixFrom(a, a.BitLen())
				}
				return "ip <<= " + c.arg(p.Masked().String()) + "::inet", nil
			}},
		"status_code": {help: `HTTP status: status_code="200"`,
			sql: func(c *compiler, t Term) (string, error) {
				n, err := strconv.Atoi(strings.TrimSpace(t.Value))
				if err != nil || n < 100 || n > 999 {
					return "", errAt(t.Pos, "status_code must be a number like 200")
				}
				return "status = " + c.arg(n), nil
			}},
		"server": {help: `Server header contains: server="nginx"`, exact: true,
			sql: func(c *compiler, t Term) (string, error) { return contains(c, "server", t), nil }},
		"powered_by": {help: `X-Powered-By header contains: powered_by="PHP/7"`, exact: true,
			sql: func(c *compiler, t Term) (string, error) { return contains(c, "powered_by", t), nil }},
		"content_type": {help: `Content-Type contains: content_type="text/html"`, exact: true,
			sql: func(c *compiler, t Term) (string, error) { return contains(c, "content_type", t), nil }},
		"cert.subject": {help: `certificate subject contains: cert.subject="example"`, exact: true,
			sql: func(c *compiler, t Term) (string, error) { return contains(c, "(tls->>'subject')", t), nil }},
		"cert.issuer": {help: `certificate issuer contains: cert.issuer="Let's Encrypt"`, exact: true,
			sql: func(c *compiler, t Term) (string, error) { return contains(c, "(tls->>'issuer')", t), nil }},
		"cert.valid": {help: `certificate passed our checks: cert.valid="false"`,
			sql: func(c *compiler, t Term) (string, error) {
				b, err := strconv.ParseBool(strings.TrimSpace(t.Value))
				if err != nil {
					return "", errAt(t.Pos, `cert.valid must be "true" or "false"`)
				}
				return "(tls->>'valid')::boolean = " + c.arg(b), nil
			}},
		"wp.plugin": {help: `WordPress plugin slug: wp.plugin="woocommerce"`,
			sql: func(c *compiler, t Term) (string, error) {
				return "components @> ARRAY[" + c.arg("plugin:"+strings.ToLower(strings.TrimSpace(t.Value))) + "::text]", nil
			}},
		"wp.theme": {help: `WordPress theme slug: wp.theme="astra"`,
			sql: func(c *compiler, t Term) (string, error) {
				return "components @> ARRAY[" + c.arg("theme:"+strings.ToLower(strings.TrimSpace(t.Value))) + "::text]", nil
			}},
		"after": {help: `seen on or after a date: after="2026-12-01"`,
			sql: func(c *compiler, t Term) (string, error) {
				d, err := time.Parse("2006-01-02", strings.TrimSpace(t.Value))
				if err != nil {
					return "", errAt(t.Pos, "dates are YYYY-MM-DD")
				}
				return "last_seen >= " + c.arg(d), nil
			}},
		"before": {help: `last seen before a date: before="2026-12-01"`,
			sql: func(c *compiler, t Term) (string, error) {
				d, err := time.Parse("2006-01-02", strings.TrimSpace(t.Value))
				if err != nil {
					return "", errAt(t.Pos, "dates are YYYY-MM-DD")
				}
				return "last_seen < " + c.arg(d), nil
			}},
	}
}
