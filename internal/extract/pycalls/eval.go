package pycalls

import (
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// A seg is one piece of an evaluated URL: literal text, or a hole the
// evaluator does not turn into text (an environment read, or any other
// expression, kept by its source text).
type seg struct {
	lit  string
	hole *hole
}

type hole struct {
	// env is the variable an OB-E read names; empty for another
	// expression.
	env        string
	form       string
	def        string
	hasDefault bool
	// text is the expression's compacted source (the base expression).
	text string
	// rootPath marks an env base joined by urllib.parse.urljoin to a
	// reference starting with one slash: the base's own path is replaced.
	rootPath bool
	// parameter names the function whose parameter the hole is (a URL
	// passed to a helper; developer decision 2026-12-13), parameterScope
	// its scope.
	parameter      string
	parameterScope int
}

// alternative is one value a URL may take, with the branches it rests on
// (developer decision 2026-12-13: a name bound in the arms of one if or
// literal match takes each arm's value).
type alternative struct {
	segs     []seg
	branches []branchRef
	// joined marks a URL built by urllib.parse.urljoin (row OB-A8).
	joined bool
}

// branchRef is one arm a value was taken from.
type branchRef struct {
	file string
	line int
	name string
}

// maxAlternatives bounds the values one URL may take.
const maxAlternatives = 8

// maxDepth bounds the names and nested expressions followed.
const maxDepth = 8

func lit(s string) []alternative { return []alternative{{segs: []seg{{lit: s}}}} }

func other(text string) []alternative {
	return []alternative{{segs: []seg{{hole: &hole{text: text}}}}}
}

// concat joins two value lists, every pair (bounded).
func concat(a, b []alternative) []alternative {
	var out []alternative
	for _, x := range a {
		for _, y := range b {
			if len(out) >= maxAlternatives {
				return nil
			}
			out = append(out, alternative{segs: append(append([]seg{}, x.segs...), y.segs...),
				branches: append(append([]branchRef{}, x.branches...), y.branches...), joined: x.joined || y.joined})
		}
	}
	return out
}

func textOf(e facts.RouteExpr) string {
	if e.Text != "" {
		return e.Text
	}
	switch e.Kind {
	case "identifier":
		return e.Name
	case "attribute":
		if e.Object != nil {
			if t := textOf(*e.Object); t != "" {
				return t + "." + e.Name
			}
		}
	case "literal":
		return strconv.Quote(e.Name)
	}
	return ""
}

// evaluator evaluates the URL forms of rows OB-A and OB-E in one file.
type evaluator struct {
	f *fileState
}

// eval returns the values e may take; a value the evaluator does not read
// is one hole.
func (v evaluator) eval(e facts.RouteExpr, scope, depth int) []alternative {
	if depth > maxDepth {
		return other(textOf(e))
	}
	switch e.Kind {
	case "literal":
		return lit(e.Name)
	case "fstring":
		out := lit("")
		for _, p := range e.Parts() {
			out = concat(out, v.eval(p, scope, depth+1))
			if out == nil {
				return other(textOf(e))
			}
		}
		return out
	case "binary_operator":
		parts := e.Parts()
		if len(parts) != 2 {
			return other(textOf(e))
		}
		switch e.Operator() {
		case "+":
			out := concat(v.eval(parts[0], scope, depth+1), v.eval(parts[1], scope, depth+1))
			if out == nil {
				return other(textOf(e))
			}
			return out
		case "%":
			if parts[0].Kind != "literal" {
				return other(textOf(e))
			}
			args := []facts.RouteExpr{parts[1]}
			if parts[1].Kind == "tuple" {
				args = parts[1].Args
			}
			if out, ok := v.percent(parts[0].Name, args, scope, depth); ok {
				return out
			}
		}
		return other(textOf(e))
	case "call":
		if r, ok := v.f.envRead(e, scope); ok {
			return []alternative{{segs: []seg{{hole: &r}}}}
		}
		if e.Object != nil && e.Object.Kind == "attribute" && e.Object.Name == "format" && e.Object.Object != nil && e.Object.Object.Kind == "literal" {
			if out, ok := v.format(e.Object.Object.Name, e, scope, depth); ok {
				return out
			}
			return other(textOf(e))
		}
		if v.f.isUrljoin(e, scope) {
			return v.urljoin(e, scope, depth)
		}
		return other(textOf(e))
	case "subscript":
		if r, ok := v.f.envRead(e, scope); ok {
			return []alternative{{segs: []seg{{hole: &r}}}}
		}
		return other(textOf(e))
	case "boolean_operator", "conditional_expression":
		if r, ok := v.f.envRead(e, scope); ok {
			return []alternative{{segs: []seg{{hole: &r}}}}
		}
		return other(textOf(e))
	case "identifier":
		vals, ok := v.f.nameValues(e.Name, scope)
		if !ok {
			if fn, at, isParam := v.f.parameterOf(e.Name, scope); isParam {
				return []alternative{{segs: []seg{{hole: &hole{text: e.Name, parameter: fn, parameterScope: at}}}}}
			}
			return other(e.Name)
		}
		var out []alternative
		for _, nv := range vals {
			for _, a := range v.eval(nv.value, nv.scope, depth+1) {
				if nv.branch.line > 0 {
					a.branches = append(append([]branchRef{}, a.branches...), nv.branch)
				}
				out = append(out, a)
				if len(out) > maxAlternatives {
					return other(e.Name)
				}
			}
		}
		return out
	}
	return other(textOf(e))
}

// single returns the one literal value of e, if it has exactly one.
func (v evaluator) single(e facts.RouteExpr, scope, depth int) (string, bool) {
	vals := v.eval(e, scope, depth+1)
	if len(vals) != 1 || len(vals[0].branches) > 0 {
		return "", false
	}
	var b strings.Builder
	for _, s := range vals[0].segs {
		if s.hole != nil {
			return "", false
		}
		b.WriteString(s.lit)
	}
	return b.String(), true
}

// percent substitutes printf-style %s, %d and %i conversions (and %%);
// any other conversion, or a count mismatch, is not read.
func (v evaluator) percent(format string, args []facts.RouteExpr, scope, depth int) ([]alternative, bool) {
	out := lit("")
	next := 0
	for i := 0; i < len(format); i++ {
		c := format[i]
		if c != '%' {
			out = concat(out, lit(string(c)))
			continue
		}
		if i+1 >= len(format) {
			return nil, false
		}
		i++
		switch format[i] {
		case '%':
			out = concat(out, lit("%"))
		case 's', 'd', 'i':
			if next >= len(args) {
				return nil, false
			}
			a := args[next]
			next++
			if format[i] != 's' && a.Kind != "integer" {
				out = concat(out, other(textOf(a)))
			} else if a.Kind == "integer" {
				out = concat(out, lit(a.Name))
			} else {
				out = concat(out, v.eval(a, scope, depth+1))
			}
		default:
			return nil, false
		}
		if out == nil {
			return nil, false
		}
	}
	if next != len(args) {
		return nil, false
	}
	return out, true
}

// format substitutes str.format fields `{}`, `{0}` and `{name}` (with
// `{{` and `}}`); a conversion, a format specification, an attribute or
// index in a field, or a missing argument is not read.
func (v evaluator) format(format string, call facts.RouteExpr, scope, depth int) ([]alternative, bool) {
	keywords := map[string]facts.RouteExpr{}
	for _, k := range call.Keywords() {
		if k.Name == "" {
			return nil, false
		}
		keywords[k.Name] = k.Value
	}
	for _, a := range call.Args {
		if a.Kind == "list_splat" {
			return nil, false
		}
	}
	out := lit("")
	auto := 0
	for i := 0; i < len(format); i++ {
		c := format[i]
		switch {
		case c == '{' && i+1 < len(format) && format[i+1] == '{':
			out = concat(out, lit("{"))
			i++
		case c == '}' && i+1 < len(format) && format[i+1] == '}':
			out = concat(out, lit("}"))
			i++
		case c == '}':
			return nil, false
		case c == '{':
			end := strings.IndexByte(format[i:], '}')
			if end < 0 {
				return nil, false
			}
			field := format[i+1 : i+end]
			i += end
			if strings.ContainsAny(field, "!:[.{") {
				return nil, false
			}
			var arg facts.RouteExpr
			switch {
			case field == "":
				if auto >= len(call.Args) {
					return nil, false
				}
				arg = call.Args[auto]
				auto++
			case isDigits(field):
				n, _ := strconv.Atoi(field)
				if n >= len(call.Args) {
					return nil, false
				}
				arg = call.Args[n]
			default:
				a, ok := keywords[field]
				if !ok {
					return nil, false
				}
				arg = a
			}
			if arg.Kind == "integer" {
				out = concat(out, lit(arg.Name))
			} else {
				out = concat(out, v.eval(arg, scope, depth+1))
			}
		default:
			out = concat(out, lit(string(c)))
		}
		if out == nil {
			return nil, false
		}
	}
	return out, true
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// urljoin evaluates urllib.parse.urljoin(base, ref) (row OB-A8): a
// literal base and a literal reference join by CPython's rules (joinURL,
// checked by the urljoin oracle); an environment base with a literal
// reference that starts with one slash keeps the base's origin and
// replaces its path; anything else is not read.
func (v evaluator) urljoin(call facts.RouteExpr, scope, depth int) []alternative {
	if len(call.Args) != 2 || len(call.Keywords()) > 0 {
		return other(textOf(call))
	}
	ref, ok := v.single(call.Args[1], scope, depth)
	if !ok {
		return other(textOf(call))
	}
	bases := v.eval(call.Args[0], scope, depth+1)
	var out []alternative
	for _, b := range bases {
		text, literalBase := segsText(b.segs)
		switch {
		case literalBase:
			joined, ok := joinURL(text, ref)
			if !ok {
				return other(textOf(call))
			}
			out = append(out, alternative{segs: []seg{{lit: joined}}, branches: b.branches, joined: true})
		case len(b.segs) == 1 && b.segs[0].hole.env != "" && strings.HasPrefix(ref, "/") && !strings.HasPrefix(ref, "//"):
			h := *b.segs[0].hole
			h.rootPath = true
			out = append(out, alternative{segs: []seg{{hole: &h}, {lit: ref}}, branches: b.branches, joined: true})
		default:
			return other(textOf(call))
		}
	}
	return out
}

// segsText is the text of segments without holes.
func segsText(segs []seg) (string, bool) {
	var b strings.Builder
	for _, s := range segs {
		if s.hole != nil {
			return "", false
		}
		b.WriteString(s.lit)
	}
	return b.String(), true
}
