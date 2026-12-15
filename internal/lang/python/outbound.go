package python

import (
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// Outbound call syntax (ADR 0107, docs/contract/claims/outbound-http.md):
// the reduced syntax internal/extract/pycalls reads. Gate OG: a file that
// imports requests, httpx, aiohttp or urllib keeps its request calls and
// name values; gate OL: a file that imports uvicorn, flask or aiohttp
// keeps its listen calls (run, run_app) for the local host rows.

// outboundClientModules and outboundListenModules are the top-level
// modules of gates OG and OL.
var (
	outboundClientModules = map[string]bool{"requests": true, "httpx": true, "aiohttp": true, "urllib": true,
		// Libraries row OB-PY9 records as not read.
		"urllib3": true, "httplib2": true, "tornado": true, "treq": true, "grequests": true, "niquests": true, "http": true}
	outboundListenModules = map[string]bool{"uvicorn": true, "flask": true, "aiohttp": true}
)

// outboundRequestHeads are the last callee segments of the request calls
// gate OG keeps: the verbs, request, stream, urlopen and Request.
var outboundRequestHeads = map[string]bool{"get": true, "post": true, "put": true, "patch": true, "delete": true, "head": true,
	"options": true, "request": true, "stream": true, "urlopen": true, "fetch": true}

// outboundListenHeads are the last callee segments of gate OL's calls.
var outboundListenHeads = map[string]bool{"run": true, "run_app": true}

// Bounds of the reduced syntax: nesting depth, kept positional
// arguments, and the length of a kept source text.
const (
	outboundDepth    = 6
	outboundArgs     = 4
	outboundTextSize = 160
)

type outboundCapture struct {
	clients, listens bool
	out              facts.PythonOutbound
	// arms maps the start offset of an assignment written directly in an
	// arm of an if chain or literal match to the chain's line and the arm.
	arms map[uint32][2]int
}

// prepare finds the assignments written directly in the arms of if/elif/
// else chains and of match statements over literal cases.
func (c *outboundCapture) prepare(root *parse.Node) {
	if c == nil {
		return
	}
	c.arms = map[uint32][2]int{}
	mark := func(block *parse.Node, line, arm int) {
		if block == nil {
			return
		}
		for _, st := range block.Children {
			if st.Kind == "expression_statement" && len(st.Children) == 1 && st.Children[0].Kind == "assignment" {
				c.arms[st.Children[0].Start] = [2]int{line, arm}
			}
		}
	}
	var visit func(n *parse.Node)
	visit = func(n *parse.Node) {
		switch n.Kind {
		case "if_statement":
			line := int(n.Row) + 1
			mark(n.Fields["consequence"], line, 0)
			arm := 1
			for _, ch := range n.Children {
				switch ch.Kind {
				case "elif_clause":
					mark(ch.Fields["consequence"], line, arm)
					arm++
				case "else_clause":
					mark(ch.Fields["body"], line, arm)
					arm++
				}
			}
		case "match_statement":
			body := n.Fields["body"]
			if body == nil {
				break
			}
			var cases []*parse.Node
			literalCases := true
			for _, ch := range body.Children {
				if ch.Kind != "case_clause" {
					continue
				}
				cases = append(cases, ch)
				for _, pat := range ch.Children {
					if pat.Kind != "case_pattern" {
						continue
					}
					if !literalCase(pat) {
						literalCases = false
					}
				}
				if ch.Fields["guard"] != nil {
					literalCases = false
				}
			}
			if literalCases {
				for i, ch := range cases {
					mark(ch.Fields["consequence"], int(n.Row)+1, i)
				}
			}
		}
		for _, ch := range n.Children {
			visit(ch)
		}
	}
	visit(root)
}

// literalCase reports a case pattern that is a string or integer literal
// or the wildcard `_`.
func literalCase(pat *parse.Node) bool {
	if strings.TrimSpace(pat.Text) == "_" {
		return true
	}
	if len(pat.Children) != 1 {
		return false
	}
	switch ch := pat.Children[0]; ch.Kind {
	case "string", "concatenated_string":
		_, ok := literal(ch)
		return ok
	case "integer":
		return true
	}
	return false
}

// newOutboundCapture returns nil for a file outside gates OG and OL.
func newOutboundCapture(imports []facts.Import) *outboundCapture {
	c := &outboundCapture{}
	for _, imp := range imports {
		top, _, _ := strings.Cut(imp.Module, ".")
		c.clients = c.clients || outboundClientModules[top]
		c.listens = c.listens || outboundListenModules[top]
	}
	if !c.clients && !c.listens {
		return nil
	}
	return c
}

// call records a request or listen call.
func (c *outboundCapture) call(n *parse.Node, scope int, owner, ownerName string, conditional bool) {
	if c == nil {
		return
	}
	callee := n.Fields["function"]
	if callee == nil {
		return
	}
	last := ""
	switch callee.Kind {
	case "identifier":
		last = identifier(callee.Text)
	case "attribute":
		last = facts.Text(callee.Fields["attribute"])
	default:
		return
	}
	if !(c.clients && outboundRequestHeads[last] || c.listens && outboundListenHeads[last]) {
		return
	}
	if !c.clients && last != "run" && last != "run_app" {
		return
	}
	e := outboundExpr(n, 0)
	if last == "get" && len(e.Args) == 0 && !outboundKeyword(e, "url") {
		// `d.get()` and the like: no URL argument to read.
		return
	}
	c.out.Calls = append(c.out.Calls, facts.PythonOutboundCall{Expression: e, Scope: scope, Span: facts.Span(n), Owner: owner, OwnerName: ownerName, Conditional: conditional})
}

func outboundKeyword(e facts.RouteExpr, name string) bool {
	for _, k := range e.Keywords() {
		if k.Name == name {
			return true
		}
	}
	return false
}

// assign records `name = value` and `receiver.name = value`.
func (c *outboundCapture) assign(n *parse.Node, scope int, conditional bool, method bool) {
	if c == nil {
		return
	}
	left, right := n.Fields["left"], n.Fields["right"]
	if left == nil || right == nil {
		return
	}
	switch left.Kind {
	case "identifier":
		v := facts.PythonOutboundValue{Scope: scope, Name: identifier(left.Text), Value: outboundExpr(right, 0), Conditional: conditional, Line: int(n.Row) + 1}
		if a, ok := c.arms[n.Start]; ok {
			v.Branch, v.Arm = a[0], a[1]
		}
		c.out.Values = append(c.out.Values, v)
	case "attribute":
		object := left.Fields["object"]
		if method && object != nil && object.Kind == "identifier" {
			c.out.Attributes = append(c.out.Attributes, facts.PythonOutboundAttribute{Scope: scope, Receiver: identifier(object.Text),
				Name: facts.Text(left.Fields["attribute"]), Value: outboundExpr(right, 0), Conditional: conditional})
		}
	}
}

// with records `with value as name` (n is the with item's as_pattern).
func (c *outboundCapture) with(n *parse.Node, scope int, conditional bool) {
	if c == nil || len(n.Children) == 0 {
		return
	}
	alias := n.Fields["alias"]
	if alias == nil || len(alias.Children) != 1 || alias.Children[0].Kind != "identifier" {
		return
	}
	c.out.Values = append(c.out.Values, facts.PythonOutboundValue{Scope: scope, Name: identifier(alias.Children[0].Text), Value: outboundExpr(n.Children[0], 0),
		With: true, Conditional: conditional, Line: int(n.Row) + 1})
}

func (c *outboundCapture) finish() *facts.PythonOutbound {
	if c == nil || len(c.out.Calls) == 0 {
		return nil
	}
	return &c.out
}

func outboundText(n *parse.Node) string {
	t := strings.Join(strings.Fields(n.Text), " ")
	if len(t) > outboundTextSize {
		return ""
	}
	return t
}

// outboundExpr reduces an expression to the forms the URL evaluator
// reads: string literals (decoded), f-strings (Kind fstring: Parts are
// literal pieces and the reduced holes, a hole with a conversion or a
// format specification kept as other), integers, names, attribute
// chains, calls, subscripts, `+` and `%` (binary_operator with Operator),
// `or` and `and` (boolean_operator), conditional expressions (Parts: the
// value, the condition as other, the alternative) and tuples. Everything
// else is Kind other with its compacted source text.
func outboundExpr(n *parse.Node, depth int) facts.RouteExpr {
	for n != nil && n.Kind == "parenthesized_expression" && len(n.Children) == 1 {
		n = n.Children[0]
	}
	if n == nil {
		return facts.RouteExpr{Kind: "other"}
	}
	e := facts.RouteExpr{Kind: n.Kind, Offset: int(n.Start)}
	if depth > outboundDepth {
		e.Kind, e.Text = "other", outboundText(n)
		return e
	}
	switch n.Kind {
	case "string", "concatenated_string":
		if s, ok := literal(n); ok {
			e.Kind, e.Name = "literal", s
			return e
		}
		parts, ok := fstringParts(n, depth)
		if !ok {
			e.Kind, e.Text = "other", outboundText(n)
			return e
		}
		e.Kind, e.Text = "fstring", outboundText(n)
		e.SetParts(parts)
		return e
	case "integer":
		e.Name = n.Text
		return e
	case "identifier":
		e.Name = identifier(n.Text)
		return e
	case "attribute":
		o := outboundExpr(n.Fields["object"], depth+1)
		e.Object = &o
		e.Name = facts.Text(n.Fields["attribute"])
		e.Text = outboundText(n)
		return e
	case "call":
		o := outboundExpr(n.Fields["function"], depth+1)
		e.Object = &o
		e.Text = outboundText(n)
		if args := n.Fields["arguments"]; args != nil {
			for _, a := range args.Children {
				switch a.Kind {
				case "comment":
				case "keyword_argument":
					e.SetKeywords(append(e.Keywords(), facts.RouteKeyword{Name: facts.Text(a.Fields["name"]), Value: outboundExpr(a.Fields["value"], depth+1)}))
				case "dictionary_splat":
					e.SetKeywords(append(e.Keywords(), facts.RouteKeyword{Value: facts.RouteExpr{Kind: "dictionary_splat"}}))
				case "list_splat":
					e.Args = append(e.Args, facts.RouteExpr{Kind: "list_splat"})
				default:
					if len(e.Args) < outboundArgs {
						e.Args = append(e.Args, outboundExpr(a, depth+1))
					} else {
						e.Args = append(e.Args, facts.RouteExpr{Kind: "other"})
					}
				}
			}
		}
		return e
	case "subscript":
		o := outboundExpr(n.Fields["value"], depth+1)
		e.Object = &o
		e.Text = outboundText(n)
		if s := n.Fields["subscript"]; s != nil {
			e.Args = []facts.RouteExpr{outboundExpr(s, depth+1)}
		}
		return e
	case "binary_operator":
		left, right := n.Fields["left"], n.Fields["right"]
		if left != nil && right != nil && left.End >= n.Start && right.Start >= left.End && int(right.Start-n.Start) <= len(n.Text) {
			op := strings.TrimSpace(n.Text[left.End-n.Start : right.Start-n.Start])
			if op == "+" || op == "%" {
				e.Text = outboundText(n)
				e.SetOperator(op)
				e.SetParts([]facts.RouteExpr{outboundExpr(left, depth+1), outboundExpr(right, depth+1)})
				return e
			}
		}
	case "boolean_operator":
		if op := strings.Join(n.Tokens, " "); op == "or" || op == "and" {
			e.Text = outboundText(n)
			e.SetOperator(op)
			e.SetParts([]facts.RouteExpr{outboundExpr(n.Fields["left"], depth+1), outboundExpr(n.Fields["right"], depth+1)})
			return e
		}
	case "conditional_expression":
		var named []*parse.Node
		for _, c := range n.Children {
			if c.Kind != "comment" {
				named = append(named, c)
			}
		}
		if len(named) == 3 {
			e.Text = outboundText(n)
			e.SetParts([]facts.RouteExpr{outboundExpr(named[0], depth+1), {Kind: "other", Text: outboundText(named[1])}, outboundExpr(named[2], depth+1)})
			return e
		}
	case "tuple":
		for _, c := range n.Children {
			if c.Kind != "comment" {
				e.Args = append(e.Args, outboundExpr(c, depth+1))
			}
		}
		return e
	}
	e.Kind, e.Text = "other", outboundText(n)
	return e
}

// fstringParts reads an f-string (or an implicit concatenation holding
// one) as literal pieces and holes; ok is false for bytes or an
// undecodable piece.
func fstringParts(n *parse.Node, depth int) ([]facts.RouteExpr, bool) {
	if n.Kind == "concatenated_string" {
		var out []facts.RouteExpr
		for _, c := range n.Children {
			if c.Kind == "comment" {
				continue
			}
			if s, ok := literal(c); ok {
				out = append(out, facts.RouteExpr{Kind: "literal", Name: s})
				continue
			}
			parts, ok := fstringParts(c, depth)
			if !ok {
				return nil, false
			}
			out = append(out, parts...)
		}
		return out, true
	}
	if n.Kind != "string" {
		return nil, false
	}
	s := n.Text
	i := strings.IndexAny(s, "\"'")
	if i < 0 {
		return nil, false
	}
	prefix := strings.ToLower(s[:i])
	if strings.Contains(prefix, "b") || !strings.Contains(prefix, "f") {
		return nil, false
	}
	quote := s[i : i+1]
	if len(s) >= i+6 && s[i:i+3] == strings.Repeat(quote, 3) {
		quote = s[i : i+3]
	}
	var out []facts.RouteExpr
	for _, c := range n.Children {
		switch c.Kind {
		case "string_start", "string_end", "comment":
		case "string_content":
			piece, ok := literal(&parse.Node{Kind: "string", Text: s[:i] + quote + c.Text + quote})
			if !ok {
				return nil, false
			}
			out = append(out, facts.RouteExpr{Kind: "literal", Name: piece})
		case "interpolation":
			x := c.Fields["expression"]
			if x == nil || c.Fields["type_conversion"] != nil || c.Fields["format_specifier"] != nil || strings.Contains(c.Text, "=}") {
				out = append(out, facts.RouteExpr{Kind: "other", Text: outboundText(c)})
				continue
			}
			out = append(out, outboundExpr(x, depth+1))
		default:
			return nil, false
		}
	}
	return out, true
}
