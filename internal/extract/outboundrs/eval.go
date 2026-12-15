package outboundrs

import (
	"github.com/graphvein/graphvein/internal/extract/outboundurl"
	"regexp"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// maxEvalSteps bounds one evaluation (names followed, calls read).
const maxEvalSteps = 96

// maxArms bounds the alternatives of one if or match.
const maxArms = 8

// scope is where an expression is read: a file, the function record and
// the lexical scope of the site (the module resolver's scope index).
type scope struct {
	file  string
	fn    *facts.RustOutFunc
	scope int
}

// evaluator reads the URL expression of one call.
type evaluator struct {
	l     *linker
	steps int
	// constant and evaluated say what the value went through (the
	// resolution of the path entry).
	constant, evaluated bool
	// formatted, concatenated and joined mark a value built by format!,
	// concat! or Url::join.
	formatted, concatenated, joined bool
	// failed marks a form the rows refuse anywhere in the value (a format
	// spec, a join the rows do not read): the URL is not resolved.
	failed bool
	// replace marks an environment base joined by Url::join to a rooted
	// reference: the base's own path is replaced.
	replace bool
	// parsed marks a value that went through url::Url::parse (dot
	// segments are removed as the url crate removes them).
	parsed bool
	// visiting holds the locals being evaluated (no cycles).
	visiting map[int]bool
	// choice fixes the arm an if or match reads (key: its line and kind),
	// and found is the first one met without a choice: the URL is then
	// evaluated once per arm (the branch rule).
	choice map[string]int
	found  *branchExpr
}

// branchExpr is an if or match expression whose arms give the URL's
// value.
type branchExpr struct {
	key  string
	arms int
	line int
}

func (l *linker) newEvaluator() *evaluator {
	return &evaluator{l: l, visiting: map[int]bool{}}
}

func other(text string) []segment { return []segment{{Kind: SegOther, Text: text}} }

// eval returns the segments of e's string value.
func (ev *evaluator) eval(s scope, e facts.RustOutExpr) []segment {
	ev.steps++
	if ev.steps > maxEvalSteps {
		return other(exprText(e))
	}
	switch e.Kind {
	case facts.RustOutString:
		return []segment{{Kind: SegLiteral, Text: e.Value}}
	case facts.RustOutInt:
		return []segment{{Kind: SegLiteral, Text: e.Value}}
	case facts.RustOutLocal:
		return ev.local(s, e)
	case facts.RustOutPath:
		if v, ok := ev.l.constant(s, e.Name); ok {
			ev.constant = true
			return []segment{{Kind: SegLiteral, Text: v}}
		}
	case facts.RustOutRef, facts.RustOutTry, facts.RustOutAwait:
		if e.X != nil {
			return ev.eval(s, *e.X)
		}
	case facts.RustOutAdd:
		if e.X != nil && len(e.Args) == 1 {
			left := ev.eval(s, *e.X)
			return append(left, ev.eval(s, e.Args[0])...)
		}
	case facts.RustOutMethod:
		if v, ok := ev.method(s, e); ok {
			return v
		}
	case facts.RustOutCall:
		if v, ok := ev.call(s, e); ok {
			return v
		}
	case facts.RustOutMacro:
		if v, ok := ev.macro(s, e); ok {
			return v
		}
	case facts.RustOutIf, facts.RustOutMatch:
		return ev.branch(s, e)
	}
	return other(exprText(e))
}

// local reads a function local: a parameter or a pattern name is its
// name; a let bound once without mut (and never borrowed mutably) is its
// value.
func (ev *evaluator) local(s scope, e facts.RustOutExpr) []segment {
	if e.Local < 1 || e.Local > len(s.fn.Locals) {
		return other(e.Name)
	}
	l := s.fn.Locals[e.Local-1]
	if l.Param || l.Pattern || l.Mut || l.RefMut || len(l.Values) != 1 || ev.visiting[e.Local] || l.Values[0].Kind == facts.RustOutSiteRef {
		return other(e.Name)
	}
	ev.visiting[e.Local] = true
	defer delete(ev.visiting, e.Local)
	ev.evaluated = true
	return ev.eval(s, l.Values[0])
}

// passThrough are the methods whose result is the receiver's string
// value (row OB-RS5), and unwrap and expect of a Result.
var passThrough = map[string]bool{"to_string": true, "to_owned": true, "into": true, "as_str": true, "as_ref": true, "clone": true, "unwrap": true, "expect": true}

// method reads a pass-through, an environment default (row OB-E4) or a
// Url::join (row OB-RS6).
func (ev *evaluator) method(s scope, e facts.RustOutExpr) ([]segment, bool) {
	if e.X == nil {
		return nil, false
	}
	switch {
	case passThrough[e.Name] && (len(e.Args) == 0 || e.Name == "expect" && len(e.Args) == 1):
		return ev.eval(s, *e.X), true
	case e.Name == "unwrap_or_default" && len(e.Args) == 0:
		if env, ok := ev.envRead(s, *e.X); ok {
			return []segment{env}, true
		}
	case e.Name == "unwrap_or" && len(e.Args) == 1, e.Name == "unwrap_or_else" && len(e.Args) == 1:
		env, ok := ev.envRead(s, *e.X)
		if !ok {
			return nil, false
		}
		d := e.Args[0]
		if e.Name == "unwrap_or_else" {
			if d.Kind != facts.RustOutClosure || d.X == nil {
				return nil, false
			}
			d = *d.X
		}
		if v, ok := ev.literal(s, d); ok {
			env.Def, env.HasDef = v, true
			return []segment{env}, true
		}
		// A default the rows do not read: the read keeps no default.
		return []segment{env}, true
	case e.Name == "join" && len(e.Args) == 1:
		return ev.join(s, *e.X, e.Args[0])
	}
	return nil, false
}

// envRead reads an environment read written before a default:
// std::env::var("X") (row OB-E4), its Result passed through `?` or ok
// as written.
func (ev *evaluator) envRead(s scope, e facts.RustOutExpr) (segment, bool) {
	if e.Kind != facts.RustOutCall || e.X == nil || e.X.Kind != facts.RustOutPath || len(e.Args) != 1 || e.Args[0].Kind != facts.RustOutString {
		return segment{}, false
	}
	if crate, name, ok := ev.l.crateOf(s, e.X.Name); !ok || crate != "std" || name != "env::var" {
		return segment{}, false
	}
	return segment{Kind: SegEnv, Env: e.Args[0].Value, Form: outbound.EnvRustVar}, true
}

// literal reads a value the evaluator gives as one literal.
func (ev *evaluator) literal(s scope, e facts.RustOutExpr) (string, bool) {
	inner := &evaluator{l: ev.l, visiting: map[int]bool{}}
	segs := merge(inner.eval(s, e))
	if inner.failed || inner.found != nil {
		return "", false
	}
	if len(segs) == 0 {
		return "", true
	}
	if len(segs) != 1 || segs[0].Kind != SegLiteral {
		return "", false
	}
	return segs[0].Text, true
}

// call reads std::env::var (row OB-E4), String::from and Url::parse
// (row OB-RS6).
func (ev *evaluator) call(s scope, e facts.RustOutExpr) ([]segment, bool) {
	if e.X == nil || e.X.Kind != facts.RustOutPath {
		return nil, false
	}
	if env, ok := ev.envRead(s, e); ok {
		return []segment{env}, true
	}
	crate, name, ok := ev.l.crateOf(s, e.X.Name)
	switch {
	case len(e.Args) != 1:
	case e.X.Name == "String::from" && ev.l.unshadowed(s, "String"), ok && crate == "std" && name == "string::String::from":
		return ev.eval(s, e.Args[0]), true
	case ok && (crate == "url" || crate == "reqwest") && name == "Url::parse":
		ev.parsed = true
		return ev.eval(s, e.Args[0]), true
	}
	return nil, false
}

// macro reads format! (row OB-RS5), concat! and env! (row OB-E4).
func (ev *evaluator) macro(s scope, e facts.RustOutExpr) ([]segment, bool) {
	switch e.Name {
	case "env":
		if len(e.Args) == 1 && e.Args[0].Kind == facts.RustOutString {
			return []segment{{Kind: SegEnv, Env: e.Args[0].Value, Form: outbound.EnvRustMacro}}, true
		}
	case "concat":
		var b strings.Builder
		for _, a := range e.Args {
			switch a.Kind {
			case facts.RustOutString, facts.RustOutInt:
				b.WriteString(a.Value)
			default:
				ev.failed = true
				return []segment{{Kind: SegHole}}, true
			}
		}
		ev.concatenated = true
		return []segment{{Kind: SegLiteral, Text: b.String()}}, true
	case "format":
		return ev.format(s, e), true
	}
	return nil, false
}

// placeholder matches one format argument: `{}`, `{0}`, `{name}`, with an
// optional `:spec`.
var placeholder = regexp.MustCompile(`^\{([A-Za-z_][A-Za-z0-9_]*|[0-9]+)?(:[^{}]*)?\}`)

// format reads format!: literal text (with `{{` and `}}`), `{}` (the next
// positional argument), `{0}` and `{name}` (a named argument or a name
// captured from the scope). A format spec refuses the URL (row OB-RS5).
func (ev *evaluator) format(s scope, e facts.RustOutExpr) []segment {
	fail := func() []segment {
		ev.failed = true
		return []segment{{Kind: SegHole}}
	}
	if len(e.Args) == 0 || e.Args[0].Kind != facts.RustOutString {
		return fail()
	}
	ev.formatted = true
	var positional []facts.RustOutExpr
	named := map[string]facts.RustOutExpr{}
	for _, a := range e.Args[1:] {
		if a.Kind == facts.RustOutNamed {
			if a.X == nil {
				return fail()
			}
			if _, dup := named[a.Name]; !dup {
				named[a.Name] = *a.X
			}
			continue
		}
		positional = append(positional, a)
	}
	f := e.Args[0].Value
	var out []segment
	next := 0
	for len(f) > 0 {
		switch {
		case strings.HasPrefix(f, "{{"):
			out = append(out, segment{Kind: SegLiteral, Text: "{"})
			f = f[2:]
		case strings.HasPrefix(f, "}}"):
			out = append(out, segment{Kind: SegLiteral, Text: "}"})
			f = f[2:]
		case f[0] == '{':
			m := placeholder.FindStringSubmatch(f)
			if m == nil || m[2] != "" {
				return fail()
			}
			var arg facts.RustOutExpr
			switch {
			case m[1] == "":
				if next >= len(positional) {
					return fail()
				}
				arg = positional[next]
				next++
			case m[1][0] >= '0' && m[1][0] <= '9':
				i, err := strconv.Atoi(m[1])
				if err != nil || i >= len(positional) {
					return fail()
				}
				arg = positional[i]
			default:
				v, ok := named[m[1]]
				if !ok {
					return fail()
				}
				arg = v
			}
			out = append(out, ev.eval(s, arg)...)
			f = f[len(m[0]):]
		case f[0] == '}':
			return fail()
		default:
			i := strings.IndexAny(f, "{}")
			if i < 0 {
				i = len(f)
			}
			out = append(out, segment{Kind: SegLiteral, Text: f[:i]})
			f = f[i:]
		}
	}
	return out
}

// branch reads an if with a final else or a match: once per arm (the
// branch rule, SI-V19); the first such expression met without a choice
// is recorded and its spelling returned.
func (ev *evaluator) branch(s scope, e facts.RustOutExpr) []segment {
	key := e.Kind + ":" + strconv.Itoa(e.Line)
	if k, ok := ev.choice[key]; ok && k < len(e.Args) {
		ev.evaluated = true
		return ev.eval(s, e.Args[k])
	}
	if len(e.Args) < 2 || len(e.Args) > maxArms {
		return other(exprText(e))
	}
	if ev.found == nil {
		ev.found = &branchExpr{key: key, arms: len(e.Args), line: e.Line}
	}
	return other(exprText(e))
}

// join reads base.join(ref) on a url::Url base (row OB-RS6): a literal
// absolute base is joined as the url crate joins; an environment base
// takes a rooted reference as its path.
func (ev *evaluator) join(s scope, base, ref facts.RustOutExpr) ([]segment, bool) {
	if !ev.l.isURL(s, base, 0) {
		return nil, false
	}
	ev.joined = true
	fail := func() ([]segment, bool) {
		ev.failed = true
		return []segment{{Kind: SegHole}}, true
	}
	r, ok := ev.literal(s, ref)
	if !ok || !readableReference(r) {
		return fail()
	}
	b := merge(ev.eval(s, base))
	switch {
	case len(b) == 1 && b[0].Kind == SegLiteral:
		joined, ok := JoinURL(b[0].Text, r)
		if !ok {
			return fail()
		}
		return []segment{{Kind: SegLiteral, Text: joined}}, true
	case len(b) == 1 && b[0].Kind == SegEnv && strings.HasPrefix(r, "/") && !strings.HasPrefix(r, "//"):
		// The reference replaces the environment base's path.
		ev.replace = true
		return []segment{b[0], {Kind: SegLiteral, Text: removeDotSegments(cutQuery(r))}}, true
	}
	return fail()
}

// isURL reports whether e is a url::Url value: Url::parse(..) passed
// through `?`, unwrap or expect, a join of one, a clone or reference of
// one, or a local bound once to one.
func (l *linker) isURL(s scope, e facts.RustOutExpr, depth int) bool {
	if depth > 8 {
		return false
	}
	switch e.Kind {
	case facts.RustOutTry, facts.RustOutRef:
		return e.X != nil && l.isURL(s, *e.X, depth+1)
	case facts.RustOutMethod:
		switch e.Name {
		case "unwrap", "expect", "clone", "join":
			return e.X != nil && l.isURL(s, *e.X, depth+1)
		}
	case facts.RustOutCall:
		if e.X != nil && e.X.Kind == facts.RustOutPath {
			crate, name, ok := l.crateOf(s, e.X.Name)
			return ok && (crate == "url" || crate == "reqwest") && name == "Url::parse"
		}
	case facts.RustOutLocal:
		if e.Local >= 1 && e.Local <= len(s.fn.Locals) {
			v := s.fn.Locals[e.Local-1]
			return !v.Param && !v.Pattern && !v.Mut && !v.RefMut && len(v.Values) == 1 && l.isURL(s, v.Values[0], depth+1)
		}
	}
	return false
}

// readableReference reports whether a join reference has only the forms
// row OB-RS6 reads: no scheme, no `//` authority, no backslash, no
// percent-encoded dot, nothing the url crate would percent-encode in a
// path, ASCII only.
func readableReference(r string) bool {
	if strings.HasPrefix(r, "//") || strings.ContainsAny(r, "\\\"<>`{} \t\r\n|^") || strings.Contains(strings.ToLower(r), "%2e") {
		return false
	}
	for i := 0; i < len(r); i++ {
		if r[i] < 0x21 || r[i] > 0x7e {
			return false
		}
	}
	if i := strings.IndexAny(r, ":/?#"); i >= 0 && r[i] == ':' {
		return false
	}
	return true
}

// JoinURL is url::Url::join for an absolute http(s) base without
// credentials and a reference readableReference accepts (WHATWG URL
// Standard, checked by the RS-O oracle): a rooted reference replaces the
// path, an empty, query or fragment reference keeps it, any other is
// resolved against the base path's directory; dot segments are removed.
// The result has no query or fragment.
func JoinURL(base, ref string) (string, bool) {
	origin, path, ok := splitBase(base)
	if !ok || !readableReference(ref) {
		return "", false
	}
	ref = cutQuery(ref)
	switch {
	case ref == "":
	case strings.HasPrefix(ref, "/"):
		path = ref
	default:
		path = path[:strings.LastIndex(path, "/")+1] + ref
	}
	return origin + removeDotSegments(path), true
}

// splitBase splits a literal absolute http(s) URL into its origin
// (lower-cased scheme and host, default port dropped) and its parsed path
// ("/" when empty); false for credentials, a query-less authority the
// rows do not read, or a path the url crate would percent-encode.
func splitBase(u string) (string, string, bool) {
	lower := strings.ToLower(u)
	scheme := ""
	switch {
	case strings.HasPrefix(lower, "http://"):
		scheme = "http"
	case strings.HasPrefix(lower, "https://"):
		scheme = "https"
	default:
		return "", "", false
	}
	rest := u[len(scheme)+3:]
	end := strings.IndexAny(rest, "/?#")
	authority, path := rest, "/"
	if end >= 0 {
		authority = rest[:end]
		path = cutQuery(rest[end:])
		if path == "" {
			path = "/"
		}
	}
	if strings.Contains(authority, "@") {
		return "", "", false
	}
	host, port, ok := outboundurl.SplitAuthority(authority)
	if !ok || strings.ContainsAny(path, "\\\"<>`{} ") || strings.Contains(strings.ToLower(path), "%2e") {
		return "", "", false
	}
	if scheme == "http" && port == "80" || scheme == "https" && port == "443" {
		port = ""
	}
	origin := scheme + "://" + host
	if port != "" {
		origin += ":" + port
	}
	return origin, removeDotSegments(path), true
}

func cutQuery(s string) string {
	if i := strings.IndexAny(s, "?#"); i >= 0 {
		return s[:i]
	}
	return s
}

// removeDotSegments removes `.` and `..` path segments (RFC 3986 section
// 5.2.4, as the WHATWG URL Standard's path parser does for these forms).
func removeDotSegments(path string) string {
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	segs := strings.Split(path[1:], "/")
	var out []string
	for i, seg := range segs {
		last := i == len(segs)-1
		switch seg {
		case ".":
			if last {
				out = append(out, "")
			}
		case "..":
			if len(out) > 0 {
				out = out[:len(out)-1]
			}
			if last {
				out = append(out, "")
			}
		default:
			out = append(out, seg)
		}
	}
	return "/" + strings.Join(out, "/")
}

// hasDotSegment reports whether a path template holds a `.` or `..`
// segment, or a percent-encoded dot.
func hasDotSegment(template string) bool {
	if strings.Contains(strings.ToLower(template), "%2e") {
		return true
	}
	for _, seg := range strings.Split(template, "/") {
		if seg == "." || seg == ".." {
			return true
		}
	}
	return false
}

// exprText spells a reduced expression for a base expression or a URL
// text: its source text where kept, else rebuilt.
func exprText(e facts.RustOutExpr) string {
	switch e.Kind {
	case facts.RustOutString:
		return strconv.Quote(e.Value)
	case facts.RustOutInt:
		return e.Value
	case facts.RustOutLocal, facts.RustOutPath:
		return e.Name
	case facts.RustOutSelf:
		return "self"
	case facts.RustOutField:
		if e.X != nil {
			return exprText(*e.X) + "." + e.Name
		}
	case facts.RustOutMethod:
		if e.X != nil {
			return exprText(*e.X) + "." + e.Name + "(" + argsText(e.Args) + ")"
		}
	case facts.RustOutCall:
		if e.X != nil {
			return exprText(*e.X) + "(" + argsText(e.Args) + ")"
		}
	case facts.RustOutMacro:
		return e.Name + "!(" + argsText(e.Args) + ")"
	case facts.RustOutRef:
		if e.X != nil {
			return "&" + exprText(*e.X)
		}
	case facts.RustOutTry:
		if e.X != nil {
			return exprText(*e.X) + "?"
		}
	case facts.RustOutAwait:
		if e.X != nil {
			return exprText(*e.X) + ".await"
		}
	case facts.RustOutAdd:
		if e.X != nil && len(e.Args) == 1 {
			return exprText(*e.X) + " + " + exprText(e.Args[0])
		}
	case facts.RustOutIf:
		return "if ... else ..."
	case facts.RustOutMatch:
		return "match ..."
	}
	if e.Text != "" {
		return e.Text
	}
	return "..."
}

func argsText(args []facts.RustOutExpr) string {
	var parts []string
	for _, a := range args {
		if a.Kind == facts.RustOutNamed && a.Value == "capture" {
			continue
		}
		if a.Text != "" {
			parts = append(parts, a.Text)
		} else {
			parts = append(parts, exprText(a))
		}
	}
	return strings.Join(parts, ", ")
}
