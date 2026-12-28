package effectrpc

import (
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/rpc"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// answer is what a condition says about one tag.
type answer int

const (
	unsure answer = iota
	yes
	no
)

func answered(b bool) answer {
	if b {
		return yes
	}
	return no
}

func (a answer) not() answer {
	switch a {
	case yes:
		return no
	case no:
		return yes
	}
	return unsure
}

// part is an argument of RpcGroup.make that was not read.
type part struct {
	file  string
	scope int
	expr  facts.RouteExpr
}

// excludes reports an open group none of whose unread parts can hold a tag:
// each is a list filtered by a condition that refuses it (row ER-G5).
func (l *linker) excludes(g *group, tag string) bool {
	if len(g.parts) == 0 {
		return false
	}
	for _, p := range g.parts {
		list, ok := spreadOf(p.expr)
		if !ok || !l.refuses(p.file, p.scope, list, tag, 0) {
			return false
		}
	}
	return true
}

// refuses reports a list that <list>.filter(condition) keeps free of a tag.
func (l *linker) refuses(file string, scope int, e facts.RouteExpr, tag string, depth int) bool {
	if depth > 6 {
		return false
	}
	switch e.Kind {
	case "identifier":
		at, v, ok := l.fixed(file, scope, e.Name)
		return ok && l.refuses(at.file, at.scope, v, tag, depth+1)
	case "as_expression", "satisfies_expression":
		inner, ok := l.unwrap(file, e)
		return ok && l.refuses(file, scope, inner, tag, depth+1)
	case "call_expression":
		if e.Object == nil || e.Object.Kind != "member_expression" || e.Object.Name != "filter" || e.Object.Object == nil || len(e.Args) == 0 {
			return false
		}
		if f := l.eval(file, scope, e.Args[0]); f.kind == function && l.passes(f.fn, tag, 0) == no {
			return true
		}
		return l.refuses(file, scope, *e.Object.Object, tag, depth+1)
	}
	return false
}

// listReads are the methods that leave a list or a set as it is.
var listReads = map[string]bool{"some": true, "every": true, "includes": true, "has": true, "filter": true, "map": true, "flatMap": true, "find": true, "indexOf": true, "join": true, "forEach": true,
	"slice": true, "concat": true, "keys": true, "values": true, "entries": true}

// fixed is the value of a constant that its file does not change afterwards,
// and where to read it.
func (l *linker) fixed(file string, scope int, name string) (part, facts.RouteExpr, bool) {
	b, at, ok := l.lexical(file, scope, name)
	if ok && b.Module != "" {
		x := l.in.Modules.ImportBinding(file, b.Module, b.Export, "")
		if x.External || x.Ambiguous || x.Namespace || x.File == "" {
			return part{}, facts.RouteExpr{}, false
		}
		file, name = x.File, x.Name
		b, at, ok = l.lexical(file, 0, name)
	}
	if !ok || b.Mutable || b.Module != "" || b.Value.Kind == "" || b.Value.Kind == "parameter" || l.changed(file, at, name) {
		return part{}, facts.RouteExpr{}, false
	}
	for _, c := range l.in.TypeScript[file].Routes.Clients {
		callee := c.Expression.Object
		if c.Expression.Kind != "call_expression" || callee == nil || callee.Kind != "member_expression" || callee.Object == nil || callee.Object.Kind != "identifier" || callee.Object.Name != name || listReads[callee.Name] {
			continue
		}
		if _, scope, ok := l.lexical(file, c.Scope, name); ok && scope == at {
			return part{}, facts.RouteExpr{}, false
		}
	}
	return part{file: file, scope: at}, b.Value, true
}

// condition is a function that decides about the procedure it gets; elements
// are the texts that the parameter of a callback in it stands for, by the
// scope of the callback.
type condition struct {
	fn       *functionValue
	tag      string
	elements map[int]string
	depth    int
}

// passes is what a function of a procedure answers for a tag: its only return
// is one of the forms of row ER-G5.
func (l *linker) passes(f *functionValue, tag string, depth int) answer {
	if depth > 6 || len(f.returns) != 1 || f.async || f.effectful {
		return unsure
	}
	return l.decide(condition{fn: f, tag: tag, elements: map[int]string{}, depth: depth}, f.scope, f.returns[0])
}

func (l *linker) decide(c condition, scope int, e facts.RouteExpr) answer {
	file := c.fn.file
	switch e.Kind {
	case "unary_expression":
		if call := l.index(file).ending[end(e)]; call != nil && strings.HasPrefix(e.Text, "!") && call.Expression.Offset == e.Offset+1 {
			return l.decide(c, scope, call.Expression).not()
		}
	case "binary_expression":
		parts := e.Parts()
		if len(parts) != 2 || end(parts[0]) > parts[1].Offset || parts[1].Offset-e.Offset > len(e.Text) {
			return unsure
		}
		switch strings.TrimSpace(e.Text[end(parts[0])-e.Offset : parts[1].Offset-e.Offset]) {
		case "&&":
			a, b := l.decide(c, scope, parts[0]), l.decide(c, scope, parts[1])
			if a == no || b == no {
				return no
			} else if a == yes && b == yes {
				return yes
			}
		case "||":
			a, b := l.decide(c, scope, parts[0]), l.decide(c, scope, parts[1])
			if a == yes || b == yes {
				return yes
			} else if a == no && b == no {
				return no
			}
		case "===", "==":
			return l.equal(c, scope, parts[0], parts[1])
		case "!==", "!=":
			return l.equal(c, scope, parts[0], parts[1]).not()
		}
	case "call_expression":
		if e.Object == nil || len(e.Args) != 1 {
			return unsure
		}
		callee, arg := *e.Object, e.Args[0]
		if callee.Kind == "identifier" {
			// Another condition gets the procedure itself.
			if at, param, prop, ok := l.parameterRoot(file, scope, arg); ok && at == c.fn.scope && param == 0 && prop == "" {
				if f := l.eval(file, scope, callee); f.kind == function {
					return l.passes(f.fn, c.tag, c.depth+1)
				}
			}
			return unsure
		}
		if callee.Kind != "member_expression" || callee.Object == nil {
			return unsure
		}
		switch callee.Name {
		case "startsWith", "endsWith":
			whole, ok := l.textOf(c, scope, *callee.Object)
			piece, known := l.textOf(c, scope, arg)
			if !ok || !known {
				return unsure
			}
			if callee.Name == "startsWith" {
				return answered(strings.HasPrefix(whole, piece))
			}
			return answered(strings.HasSuffix(whole, piece))
		case "includes", "has":
			list, ok := l.texts(file, scope, *callee.Object, 0)
			text, known := l.textOf(c, scope, arg)
			if !ok || !known {
				return unsure
			}
			return answered(slices.Contains(list, text))
		case "some":
			list, ok := l.texts(file, scope, *callee.Object, 0)
			f := l.eval(file, scope, arg)
			if !ok || f.kind != function || f.fn.file != file || len(f.fn.returns) != 1 {
				return unsure
			}
			out := no
			for _, text := range list {
				inner := c
				inner.elements = map[int]string{f.fn.scope: text}
				for at, other := range c.elements {
					inner.elements[at] = other
				}
				switch l.decide(inner, f.fn.scope, f.fn.returns[0]) {
				case yes:
					return yes
				case unsure:
					out = unsure
				}
			}
			return out
		}
	}
	return unsure
}

func (l *linker) equal(c condition, scope int, a, b facts.RouteExpr) answer {
	x, ok := l.textOf(c, scope, a)
	y, known := l.textOf(c, scope, b)
	if !ok || !known {
		return unsure
	}
	return answered(x == y)
}

// textOf is the text of an expression of a condition: the tag of its
// procedure, an element of a list, a constant, or a template of these.
func (l *linker) textOf(c condition, scope int, e facts.RouteExpr) (string, bool) {
	if e.Kind == "template_string" {
		out := ""
		for _, p := range e.Parts() {
			text, ok := l.textOf(c, scope, p)
			if !ok {
				return "", false
			}
			out += text
		}
		return out, len(e.Parts()) > 0
	}
	if at, param, prop, ok := l.parameterRoot(c.fn.file, scope, e); ok {
		if at == c.fn.scope {
			return c.tag, param == 0 && prop == "_tag"
		}
		text, ok := c.elements[at]
		return text, ok && param == 0 && prop == ""
	}
	text, _, ok := l.constant(c.fn.file, scope, e)
	return text, ok
}

// texts reads a list or a set of texts: every element is one that is read.
func (l *linker) texts(file string, scope int, e facts.RouteExpr, depth int) ([]string, bool) {
	if depth > 6 {
		return nil, false
	}
	switch e.Kind {
	case "identifier":
		at, v, ok := l.fixed(file, scope, e.Name)
		if !ok {
			return nil, false
		}
		return l.texts(at.file, at.scope, v, depth+1)
	case "new_expression":
		if e.Object == nil || e.Object.Name != "Set" || len(e.Args) != 1 {
			return nil, false
		}
		if _, _, own := l.lexical(file, scope, "Set"); own {
			return nil, false
		}
		return l.texts(file, scope, e.Args[0], depth+1)
	case "array", "as_expression", "satisfies_expression":
		elements, ok := arrayElements(e.Text)
		if !ok {
			return nil, false
		}
		var out []string
		for _, text := range elements {
			if quote := text[0]; quote == '"' || quote == '\'' {
				out = append(out, text[1:len(text)-1])
				continue
			}
			rest, spread := strings.CutPrefix(text, "...")
			chain, ok := rpc.ParseChain(rest)
			if !ok {
				return nil, false
			}
			if spread {
				list, ok := l.texts(file, scope, chain, depth+1)
				if !ok {
					return nil, false
				}
				out = append(out, list...)
				continue
			}
			value, _, ok := l.constant(file, scope, chain)
			if !ok {
				return nil, false
			}
			out = append(out, value)
		}
		return out, true
	}
	return nil, false
}

// arrayElements splits the text of an array literal, which `as const` or
// another type may follow, into its elements: texts in quotes and plain names.
// Any other element makes it fail.
func arrayElements(text string) (out []string, ok bool) {
	if !strings.HasPrefix(text, "[") {
		return nil, false
	}
	rest := text[1:]
	for {
		rest = strings.TrimLeft(rest, " \t\r\n")
		switch {
		case rest == "":
			return nil, false
		case strings.HasPrefix(rest, "]"):
			after := rest[1:]
			return out, after == "" || typeSuffix.MatchString(after)
		case strings.HasPrefix(rest, "//"):
			_, rest, _ = strings.Cut(rest, "\n")
			continue
		case strings.HasPrefix(rest, "/*"):
			_, rest, _ = strings.Cut(rest, "*/")
			continue
		}
		n := 0
		if rest[0] == '"' || rest[0] == '\'' {
			if n = strings.IndexByte(rest[1:], rest[0]) + 2; n < 2 || strings.ContainsAny(rest[:n], "\\\n") {
				return nil, false
			}
		} else if n = strings.IndexAny(rest, ",]/\r\n"); n < 1 {
			return nil, false
		}
		out = append(out, strings.TrimSpace(rest[:n]))
		rest = strings.TrimLeft(rest[n:], " \t\r\n")
		if strings.HasPrefix(rest, ",") {
			rest = rest[1:]
		} else if !strings.HasPrefix(rest, "]") {
			return nil, false
		}
	}
}
