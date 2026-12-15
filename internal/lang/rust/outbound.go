package rust

import (
	"bytes"
	"regexp"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// This file captures the outbound HTTP call syntax that the Rust outbound
// pass reads (rows OB-RS1 to OB-RS6 of docs/contract/claims/outbound-http.md,
// ADR 0107): for a file that names reqwest, ureq or hyper, every function
// or method body holding a call named like a request function, a client
// method or a request builder, with the names its body binds and the
// values stored to them. It records syntax only; which crate a path names
// is decided at link time by the module resolver.

// outboundGate names the crates whose spelling gates the capture.
var outboundGate = [][]byte{[]byte("reqwest"), []byte("ureq"), []byte("hyper")}

// outboundSiteNames are the method and function names a site's chain
// holds: the request verbs, `request`, `builder` (hyper's
// `Request::builder`) and the methods that send a request builder.
var outboundSiteNames = map[string]bool{"get": true, "post": true, "put": true, "patch": true, "delete": true, "head": true, "request": true, "builder": true,
	// The send methods, so that a stored builder's send is recorded.
	"send": true, "call": true, "send_json": true, "send_string": true, "send_form": true, "send_bytes": true, "send_empty": true, "send_request": true}

// outboundMacros are the macros whose token trees are split into
// arguments; every other macro invocation is an RustOutOther value.
var outboundMacros = map[string]bool{"format": true, "std::format": true, "alloc::format": true, "concat": true, "std::concat": true, "core::concat": true, "env": true, "std::env": true, "core::env": true}

// formatCapture matches a format string's argument name `{name}` or
// `{name:...}` (an inline capture of a name in scope).
var formatCapture = regexp.MustCompile(`\{([A-Za-z_][A-Za-z0-9_]*)(?::[^{}]*)?\}`)

type outCapture struct {
	file   string
	source []byte
	owners map[contract.Span]contract.Node
	funcs  []facts.RustOutFunc
}

// outFunc is the state of one function body being captured.
type outFunc struct {
	c       *outCapture
	out     facts.RustOutFunc
	scopes  []map[string]int
	closure int
}

// captureOutbound returns the outbound payload of a file, nil when the
// file names none of the gate crates or holds no site.
func captureOutbound(file string, source []byte, root *parse.Node, nodes []contract.Node) *facts.RustOutbound {
	gated := false
	for _, g := range outboundGate {
		gated = gated || bytes.Contains(source, g)
	}
	if !gated || root == nil {
		return nil
	}
	c := &outCapture{file: file, source: source, owners: map[contract.Span]contract.Node{}}
	for _, n := range nodes {
		if n.Span != nil && (n.Kind == "function" || n.Kind == "method") && !localNode(n) {
			c.owners[*n.Span] = n
		}
	}
	c.items(root, "")
	if len(c.funcs) == 0 {
		return nil
	}
	return &facts.RustOutbound{Version: facts.RustOutboundVersion, Funcs: c.funcs}
}

// items visits item positions: functions are captured, impl blocks give
// their methods a self type, modules and other items are searched for
// functions.
func (c *outCapture) items(n *parse.Node, self string) {
	if n == nil {
		return
	}
	switch n.Kind {
	case "function_item":
		c.function(n, self)
		return
	case "impl_item":
		self = typePath(n.Fields["type"], genericNames(n.Fields["type_parameters"], nil), "")
	case "trait_item":
		self = ""
	}
	for _, ch := range n.Children {
		c.items(ch, self)
	}
}

// function captures one function body; it keeps the record only when the
// body holds a site.
func (c *outCapture) function(n *parse.Node, self string) {
	body := n.Fields["body"]
	if body == nil {
		return
	}
	span := facts.Span(n)
	f := &outFunc{c: c, out: facts.RustOutFunc{Owner: facts.ID("file", c.file, c.file), Self: self, Span: span}}
	if node, ok := c.owners[span]; ok {
		f.out.Owner, f.out.Name = node.Identity, node.QualifiedName
	}
	f.push()
	if params := n.Fields["parameters"]; params != nil {
		for _, p := range params.Children {
			f.param(p)
		}
	}
	f.block(body)
	f.pop()
	if len(f.out.Sites) > 0 {
		c.funcs = append(c.funcs, f.out)
	}
}

func (f *outFunc) push() { f.scopes = append(f.scopes, map[string]int{}) }
func (f *outFunc) pop()  { f.scopes = f.scopes[:len(f.scopes)-1] }

// declare binds a name in the innermost scope and returns its local
// index (1-based).
func (f *outFunc) declare(v facts.RustOutVar) int {
	f.out.Locals = append(f.out.Locals, v)
	i := len(f.out.Locals)
	f.scopes[len(f.scopes)-1][v.Name] = i
	return i
}

func (f *outFunc) lookup(name string) int {
	for i := len(f.scopes) - 1; i >= 0; i-- {
		if l, ok := f.scopes[i][name]; ok {
			return l
		}
	}
	return 0
}

// param declares a function or closure parameter.
func (f *outFunc) param(p *parse.Node) {
	switch p.Kind {
	case "parameter":
		pat := p.Fields["pattern"]
		if pat != nil && pat.Kind == "identifier" {
			v := facts.RustOutVar{Name: pat.Text, Param: true, Line: int(p.Row) + 1}
			v.Type = declaredPath(p.Fields["type"])
			for _, ch := range p.Children {
				if ch.Kind == "mutable_specifier" {
					v.Mut = true
				}
			}
			f.declare(v)
			return
		}
		f.patternNames(pat, true)
	case "identifier":
		f.declare(facts.RustOutVar{Name: p.Text, Param: true, Line: int(p.Row) + 1})
	default:
		f.patternNames(p, true)
	}
}

// declaredPath is the path of a declared type T, &T or &mut T without
// generic arguments; "" for any other type.
func declaredPath(t *parse.Node) string {
	if t == nil {
		return ""
	}
	if t.Kind == "reference_type" {
		t = t.Fields["type"]
	}
	if t == nil || t.Kind != "type_identifier" && t.Kind != "scoped_type_identifier" {
		return ""
	}
	p := strings.Join(strings.Fields(t.Text), "")
	if strings.Contains(p, "<") {
		return ""
	}
	return p
}

// patternNames declares every identifier a pattern binds as a name whose
// value is not read.
func (f *outFunc) patternNames(n *parse.Node, param bool) {
	if n == nil {
		return
	}
	switch n.Kind {
	case "identifier":
		f.declare(facts.RustOutVar{Name: n.Text, Param: param, Pattern: !param, Line: int(n.Row) + 1})
		return
	case "scoped_identifier", "type_identifier", "scoped_type_identifier", "string_literal", "raw_string_literal", "integer_literal":
		return
	case "tuple_struct_pattern", "struct_pattern":
		for i, ch := range n.Children {
			if i == 0 && (ch.Kind == "identifier" || ch.Kind == "scoped_identifier" || ch.Kind == "type_identifier" || ch.Kind == "scoped_type_identifier") {
				continue
			}
			if n.Kind == "struct_pattern" && ch.Kind == "field_pattern" {
				if name := ch.Fields["name"]; name != nil && ch.Fields["pattern"] == nil {
					f.declare(facts.RustOutVar{Name: name.Text, Param: param, Pattern: !param, Line: int(ch.Row) + 1})
					continue
				}
				f.patternNames(ch.Fields["pattern"], param)
				continue
			}
			f.patternNames(ch, param)
		}
		return
	}
	for _, ch := range n.Children {
		f.patternNames(ch, param)
	}
}

// block captures a block's statements in a new scope and returns the
// value of its tail expression (RustOutOther when it has none).
func (f *outFunc) block(n *parse.Node) facts.RustOutExpr {
	f.push()
	defer f.pop()
	tail := facts.RustOutExpr{Kind: facts.RustOutOther, Text: "{...}"}
	var last *parse.Node
	for _, ch := range n.Children {
		if ch.Kind != "line_comment" && ch.Kind != "block_comment" && ch.Kind != "attribute_item" {
			last = ch
		}
	}
	for _, ch := range n.Children {
		switch ch.Kind {
		case "line_comment", "block_comment", "attribute_item", "inner_attribute_item":
		case "let_declaration":
			f.let(ch)
		case "expression_statement":
			for _, e := range ch.Children {
				if e.Kind != "line_comment" && e.Kind != "block_comment" {
					f.statement(e)
				}
			}
		case "function_item":
			f.c.function(ch, "")
		case "impl_item", "mod_item", "trait_item":
			f.c.items(ch, "")
		case "struct_item", "enum_item", "union_item", "type_item", "use_declaration", "const_item", "static_item", "macro_definition", "extern_crate_declaration":
		default:
			v := f.maximal(ch, "", 0)
			if ch == last {
				tail = v
			}
		}
	}
	return tail
}

// statement captures an expression statement: an assignment to a local
// stores a value; any other expression is a maximal expression.
func (f *outFunc) statement(e *parse.Node) {
	switch e.Kind {
	case "assignment_expression":
		left := e.Fields["left"]
		v, site := f.maximalSite(e.Fields["right"], "", 0)
		if left != nil && left.Kind == "identifier" {
			if l := f.lookup(left.Text); l > 0 {
				if site >= 0 {
					f.out.Sites[site].Assign = l
					v = facts.RustOutExpr{Kind: facts.RustOutSiteRef, Local: site + 1}
				}
				f.out.Locals[l-1].Values = append(f.out.Locals[l-1].Values, v)
				return
			}
		}
		f.maximal(left, "", 0)
	case "compound_assignment_expr":
		left := e.Fields["left"]
		f.maximal(e.Fields["right"], "", 0)
		if left != nil && left.Kind == "identifier" {
			if l := f.lookup(left.Text); l > 0 {
				f.out.Locals[l-1].Values = append(f.out.Locals[l-1].Values, facts.RustOutExpr{Kind: facts.RustOutOther, Text: f.text(e)})
				return
			}
		}
		f.maximal(left, "", 0)
	default:
		f.maximal(e, "", 0)
	}
}

// let captures a let declaration: the value is read before the pattern's
// names are bound (they shadow from the next statement on).
func (f *outFunc) let(n *parse.Node) {
	var v facts.RustOutExpr
	site := -1
	value := n.Fields["value"]
	if value != nil {
		v, site = f.maximalSite(value, "", 0)
	}
	if alt := n.Fields["alternative"]; alt != nil {
		f.maximal(alt, "", 0)
	}
	pat := n.Fields["pattern"]
	if pat == nil || pat.Kind != "identifier" {
		f.patternNames(pat, false)
		return
	}
	local := facts.RustOutVar{Name: pat.Text, Line: int(n.Row) + 1, Type: declaredPath(n.Fields["type"])}
	if n.Fields["type"] != nil && local.Type == "" {
		local.Type = "?"
	}
	for _, ch := range n.Children {
		if ch.Kind == "mutable_specifier" {
			local.Mut = true
		}
	}
	if site >= 0 {
		v = facts.RustOutExpr{Kind: facts.RustOutSiteRef, Local: site + 1}
	}
	if value != nil {
		local.Values = []facts.RustOutExpr{v}
	}
	l := f.declare(local)
	if site >= 0 {
		f.out.Sites[site].Assign = l
	}
}

// maximal reduces an expression in a maximal position and records it as
// a site when its chain holds a site call.
func (f *outFunc) maximal(n *parse.Node, argOf string, depth int) facts.RustOutExpr {
	v, _ := f.maximalSite(n, argOf, depth)
	return v
}

func (f *outFunc) maximalSite(n *parse.Node, argOf string, depth int) (facts.RustOutExpr, int) {
	if n == nil {
		return facts.RustOutExpr{Kind: facts.RustOutOther}, -1
	}
	v := f.reduce(n, depth)
	if n.Kind == "block" || !siteChain(v) {
		// A block's value is its tail expression, recorded where the
		// block captures it.
		return v, -1
	}
	f.out.Sites = append(f.out.Sites, facts.RustOutSite{Expr: v, ArgOf: argOf, Closure: f.closure > 0, Span: facts.Span(n), Hash: contract.ContentHash([]byte(n.Text))})
	return v, len(f.out.Sites) - 1
}

// siteChain reports whether an expression's chain (the receivers and
// callees below it, not its arguments) holds a site call.
func siteChain(e facts.RustOutExpr) bool {
	for cur := &e; cur != nil; cur = cur.X {
		switch cur.Kind {
		case facts.RustOutMethod:
			if outboundSiteNames[cur.Name] {
				return true
			}
		case facts.RustOutCall:
			if cur.X != nil && cur.X.Kind == facts.RustOutPath && outboundSiteNames[outLast(cur.X.Name)] {
				return true
			}
			if cur.X != nil && cur.X.Kind != facts.RustOutPath {
				return false
			}
		case facts.RustOutTry, facts.RustOutAwait, facts.RustOutField:
		default:
			return false
		}
	}
	return false
}

// outLast is a path's last segment.
func outLast(path string) string {
	if i := strings.LastIndex(path, "::"); i >= 0 {
		return path[i+2:]
	}
	return path
}

// outTextMax bounds the text an expression keeps (a base expression or
// URL expression is shown; a longer one is cut).
const outTextMax = 160

func (f *outFunc) text(n *parse.Node) string {
	if n == nil {
		return ""
	}
	return outClip(strings.Join(strings.Fields(n.Text), " "))
}

func outClip(s string) string {
	if len(s) <= outTextMax {
		return s
	}
	cut := outTextMax
	for cut > 0 && s[cut]&0xC0 == 0x80 {
		cut--
	}
	return s[:cut] + "..."
}

func other(f *outFunc, n *parse.Node) facts.RustOutExpr {
	return facts.RustOutExpr{Kind: facts.RustOutOther, Text: f.text(n)}
}

// reduce reduces an expression; sub-expressions in maximal positions
// (arguments, blocks, closure bodies) are captured as maximal expressions
// themselves.
func (f *outFunc) reduce(n *parse.Node, depth int) facts.RustOutExpr {
	if depth > facts.RustOutMaxDepth {
		f.search(n)
		return other(f, n)
	}
	switch n.Kind {
	case "string_literal", "raw_string_literal":
		if s, ok := StringLiteral(n.Text); ok {
			return facts.RustOutExpr{Kind: facts.RustOutString, Value: s}
		}
		return other(f, n)
	case "integer_literal":
		if strings.Trim(n.Text, "0123456789") == "" {
			return facts.RustOutExpr{Kind: facts.RustOutInt, Value: n.Text}
		}
		return other(f, n)
	case "identifier":
		if l := f.lookup(n.Text); l > 0 {
			return facts.RustOutExpr{Kind: facts.RustOutLocal, Local: l, Name: n.Text}
		}
		return facts.RustOutExpr{Kind: facts.RustOutPath, Name: n.Text}
	case "self":
		return facts.RustOutExpr{Kind: facts.RustOutSelf}
	case "scoped_identifier", "generic_function":
		if n.Kind == "generic_function" {
			inner := n.Fields["function"]
			if inner == nil {
				return other(f, n)
			}
			return f.reduce(inner, depth)
		}
		if p := strings.Join(strings.Fields(rustPath(n)), ""); p != "" && !strings.Contains(p, "<") {
			return facts.RustOutExpr{Kind: facts.RustOutPath, Name: p}
		}
		return other(f, n)
	case "field_expression":
		value := n.Fields["value"]
		field := n.Fields["field"]
		if value == nil || field == nil {
			return other(f, n)
		}
		x := f.reduce(value, depth+1)
		return facts.RustOutExpr{Kind: facts.RustOutField, Name: field.Text, X: &x}
	case "call_expression":
		return f.call(n, depth)
	case "macro_invocation":
		return f.macro(n, depth)
	case "binary_expression":
		left, right := n.Fields["left"], n.Fields["right"]
		if left == nil || right == nil {
			return other(f, n)
		}
		if len(n.Tokens) == 1 && n.Tokens[0] == "+" {
			l := f.reduce(left, depth+1)
			r := f.reduce(right, depth+1)
			return facts.RustOutExpr{Kind: facts.RustOutAdd, X: &l, Args: []facts.RustOutExpr{r}}
		}
		f.search(n)
		return other(f, n)
	case "reference_expression":
		value := n.Fields["value"]
		if value == nil {
			return other(f, n)
		}
		for _, ch := range n.Children {
			if ch.Kind == "mutable_specifier" && value.Kind == "identifier" {
				if l := f.lookup(value.Text); l > 0 {
					f.out.Locals[l-1].RefMut = true
				}
			}
		}
		x := f.reduce(value, depth+1)
		return facts.RustOutExpr{Kind: facts.RustOutRef, X: &x}
	case "try_expression", "await_expression", "parenthesized_expression":
		var inner *parse.Node
		for _, ch := range n.Children {
			if ch.Kind != "line_comment" && ch.Kind != "block_comment" {
				inner = ch
				break
			}
		}
		if inner == nil {
			return other(f, n)
		}
		x := f.reduce(inner, depth+1)
		switch n.Kind {
		case "try_expression":
			return facts.RustOutExpr{Kind: facts.RustOutTry, X: &x}
		case "await_expression":
			return facts.RustOutExpr{Kind: facts.RustOutAwait, X: &x}
		}
		return x
	case "closure_expression":
		return f.closureExpr(n, depth)
	case "block":
		return f.block(n)
	case "if_expression":
		return f.ifExpr(n, depth)
	case "match_expression":
		return f.matchExpr(n, depth)
	}
	f.search(n)
	return other(f, n)
}

// search captures the maximal expressions and bindings inside an
// expression the reducer does not read (loops, struct literals, ...).
func (f *outFunc) search(n *parse.Node) {
	switch n.Kind {
	case "block":
		f.block(n)
		return
	case "closure_expression":
		f.closureExpr(n, 0)
		return
	case "for_expression":
		f.maximal(n.Fields["value"], "", 0)
		f.push()
		f.patternNames(n.Fields["pattern"], false)
		if b := n.Fields["body"]; b != nil {
			f.block(b)
		}
		f.pop()
		return
	case "while_expression", "if_expression":
		f.push()
		f.condition(n.Fields["condition"])
		if b := n.Fields["body"]; b != nil {
			f.block(b)
		}
		if b := n.Fields["consequence"]; b != nil {
			f.block(b)
		}
		f.pop()
		if alt := n.Fields["alternative"]; alt != nil {
			f.search(alt)
		}
		return
	case "match_expression":
		f.matchExpr(n, 0)
		return
	case "let_condition", "let_chain":
		f.condition(n)
		return
	case "function_item":
		f.c.function(n, "")
		return
	}
	for _, ch := range n.Children {
		switch {
		case ch.Kind == "line_comment" || ch.Kind == "block_comment":
		case strings.HasSuffix(ch.Kind, "_pattern") || strings.HasSuffix(ch.Kind, "_type") || ch.Kind == "type_identifier" || ch.Kind == "type_arguments":
		default:
			f.maximal(ch, "", 0)
		}
	}
}

// condition captures an if or while condition; the names a let
// condition binds are declared in the current scope (the caller pushes
// the scope of the consequence).
func (f *outFunc) condition(n *parse.Node) {
	if n == nil {
		return
	}
	switch n.Kind {
	case "let_condition":
		f.maximal(n.Fields["value"], "", 0)
		f.patternNames(n.Fields["pattern"], false)
	case "let_chain":
		for _, ch := range n.Children {
			f.condition(ch)
		}
	default:
		f.maximal(n, "", 0)
	}
}

// call reduces a call: a method call x.m(args) or a path call p(args).
func (f *outFunc) call(n *parse.Node, depth int) facts.RustOutExpr {
	fn := n.Fields["function"]
	if fn == nil {
		return other(f, n)
	}
	if fn.Kind == "generic_function" && fn.Fields["function"] != nil {
		fn = fn.Fields["function"]
	}
	if fn.Kind == "field_expression" && fn.Fields["value"] != nil && fn.Fields["field"] != nil {
		name := fn.Fields["field"].Text
		x := f.reduce(fn.Fields["value"], depth+1)
		return facts.RustOutExpr{Kind: facts.RustOutMethod, Name: name, X: &x, Args: f.args(n.Fields["arguments"], name, depth)}
	}
	x := f.reduce(fn, depth+1)
	name := ""
	if x.Kind == facts.RustOutPath {
		name = outLast(x.Name)
	}
	return facts.RustOutExpr{Kind: facts.RustOutCall, X: &x, Args: f.args(n.Fields["arguments"], name, depth)}
}

// args reduces call arguments as maximal expressions (each with its
// text) and records a local passed whole to the callee name.
func (f *outFunc) args(n *parse.Node, callee string, depth int) []facts.RustOutExpr {
	if n == nil {
		return nil
	}
	var out []facts.RustOutExpr
	for _, a := range n.Children {
		if a.Kind == "line_comment" || a.Kind == "block_comment" || a.Kind == "attribute_item" {
			continue
		}
		v := f.maximal(a, callee, depth+1)
		v.Text = f.text(a)
		out = append(out, v)
		target := a
		if a.Kind == "reference_expression" && a.Fields["value"] != nil {
			target = a.Fields["value"]
		}
		if target.Kind == "identifier" && callee != "" {
			if l := f.lookup(target.Text); l > 0 {
				f.passed(l, callee)
			}
		}
	}
	return out
}

func (f *outFunc) passed(l int, callee string) {
	v := &f.out.Locals[l-1]
	for _, p := range v.PassedTo {
		if p == callee {
			return
		}
	}
	if len(v.PassedTo) < 4 {
		v.PassedTo = append(v.PassedTo, callee)
	}
}

// closureExpr reduces a closure: its parameters are bound in a new scope;
// its body is a block's tail or an expression.
func (f *outFunc) closureExpr(n *parse.Node, depth int) facts.RustOutExpr {
	f.push()
	f.closure++
	defer func() { f.closure--; f.pop() }()
	if params := n.Fields["parameters"]; params != nil {
		for _, p := range params.Children {
			f.param(p)
		}
	}
	body := n.Fields["body"]
	if body == nil {
		return other(f, n)
	}
	var x facts.RustOutExpr
	if body.Kind == "block" {
		x = f.block(body)
	} else {
		x = f.maximal(body, "", depth+1)
	}
	return facts.RustOutExpr{Kind: facts.RustOutClosure, X: &x}
}

// ifExpr reduces an if expression with a final else to its arms' values
// (else-if chains flattened); an if without a final else, or with a let
// condition anywhere in the chain, is searched only.
func (f *outFunc) ifExpr(n *parse.Node, depth int) facts.RustOutExpr {
	var chain []*parse.Node
	var last *parse.Node
	for cur := n; cur != nil && last == nil; {
		cond := cur.Fields["condition"]
		if cond == nil || cond.Kind == "let_condition" || cond.Kind == "let_chain" || cur.Fields["consequence"] == nil {
			break
		}
		chain = append(chain, cur)
		alt := cur.Fields["alternative"]
		cur = nil
		if alt == nil {
			break
		}
		for _, ch := range alt.Children {
			switch ch.Kind {
			case "block":
				last = ch
			case "if_expression":
				cur = ch
			}
		}
	}
	if last == nil {
		f.search(n)
		return other(f, n)
	}
	out := facts.RustOutExpr{Kind: facts.RustOutIf, Line: int(n.Row) + 1}
	for _, c := range chain {
		f.maximal(c.Fields["condition"], "", 0)
		out.Args = append(out.Args, f.block(c.Fields["consequence"]))
	}
	out.Args = append(out.Args, f.block(last))
	return out
}

// matchExpr reduces a match expression to its arms' values; the names an
// arm's pattern binds are scoped to the arm.
func (f *outFunc) matchExpr(n *parse.Node, depth int) facts.RustOutExpr {
	f.maximal(n.Fields["value"], "", 0)
	out := facts.RustOutExpr{Kind: facts.RustOutMatch, Line: int(n.Row) + 1}
	body := n.Fields["body"]
	if body == nil {
		return other(f, n)
	}
	for _, arm := range body.Children {
		if arm.Kind != "match_arm" {
			continue
		}
		f.push()
		if pat := arm.Fields["pattern"]; pat != nil {
			guard := pat.Fields["condition"]
			for _, ch := range pat.Children {
				if ch != guard {
					f.patternNames(ch, false)
				}
			}
			if guard != nil {
				f.maximal(guard, "", 0)
			}
		}
		out.Args = append(out.Args, f.maximal(arm.Fields["value"], "", depth+1))
		f.pop()
	}
	return out
}

// macro reduces format!, concat! and env! invocations to their arguments
// (a token tree is split on its top-level commas); any other macro is an
// RustOutOther value.
func (f *outFunc) macro(n *parse.Node, depth int) facts.RustOutExpr {
	name := strings.Join(strings.Fields(facts.Text(n.Fields["macro"])), "")
	name = strings.TrimPrefix(name, "::")
	var tree *parse.Node
	for _, ch := range n.Children {
		if ch.Kind == "token_tree" {
			tree = ch
		}
	}
	if !outboundMacros[name] || tree == nil {
		return other(f, n)
	}
	out := facts.RustOutExpr{Kind: facts.RustOutMacro, Name: outLast(name)}
	args := macroArgs(tree)
	if args == nil && len(tree.Children) > 0 {
		return other(f, n)
	}
	named := map[string]bool{}
	for _, a := range args {
		v := f.token(a, tree)
		if v.Kind == facts.RustOutNamed {
			named[v.Name] = true
		}
		out.Args = append(out.Args, v)
	}
	if out.Name == "format" && len(out.Args) > 0 && out.Args[0].Kind == facts.RustOutString {
		for _, m := range formatCapture.FindAllStringSubmatch(out.Args[0].Value, -1) {
			if named[m[1]] {
				continue
			}
			named[m[1]] = true
			x := facts.RustOutExpr{Kind: facts.RustOutPath, Name: m[1]}
			if l := f.lookup(m[1]); l > 0 {
				x = facts.RustOutExpr{Kind: facts.RustOutLocal, Local: l, Name: m[1]}
			}
			out.Args = append(out.Args, facts.RustOutExpr{Kind: facts.RustOutNamed, Name: m[1], Value: "capture", X: &x})
		}
	}
	return out
}

// token reduces one macro argument written as tokens: a named argument
// `name = value`, or a postfix chain: a literal, a name, a path, a path
// call `p(..)` or a string macro `m!(..)`, followed by fields `.f`,
// method calls `.m(..)` and `?` (a `?` after the last token, and a
// leading `&`, are not seen: both pass the value through).
func (f *outFunc) token(a macroArg, tree *parse.Node) facts.RustOutExpr {
	text := ""
	if len(a.nodes) > 0 {
		first, last := a.nodes[0], a.nodes[len(a.nodes)-1]
		if first.Start >= tree.Start && last.End <= tree.End {
			text = outClip(strings.Join(strings.Fields(tree.Text[first.Start-tree.Start:last.End-tree.Start]), " "))
		}
	}
	fail := facts.RustOutExpr{Kind: facts.RustOutOther, Text: text}
	nodes := a.nodes
	gaps := make([]string, len(a.gaps))
	for i, g := range a.gaps {
		gaps[i] = strings.Join(strings.Fields(g), "")
	}
	if len(nodes) == 0 {
		return fail
	}
	if len(nodes) >= 2 && nodes[0].Kind == "identifier" && gaps[0] == "=" {
		rest := macroArg{nodes: nodes[1:], gaps: a.gaps[1:]}
		x := f.token(rest, tree)
		return facts.RustOutExpr{Kind: facts.RustOutNamed, Name: nodes[0].Text, X: &x, Text: text}
	}
	// gap(i) is the punctuation between nodes[i-1] and nodes[i].
	gap := func(i int) string { return gaps[i-1] }
	i := 0
	var x facts.RustOutExpr
	switch n := nodes[0]; n.Kind {
	case "string_literal", "raw_string_literal", "integer_literal", "self":
		x = f.reduce(n, 0)
		i = 1
	case "identifier":
		path := n.Text
		i = 1
		for i < len(nodes) && gap(i) == "::" && nodes[i].Kind == "identifier" {
			path += "::" + nodes[i].Text
			i++
		}
		switch {
		case i < len(nodes) && gap(i) == "!" && nodes[i].Kind == "token_tree":
			if !outboundMacros[path] {
				return fail
			}
			m := facts.RustOutExpr{Kind: facts.RustOutMacro, Name: outLast(path)}
			for _, inner := range macroArgs(nodes[i]) {
				m.Args = append(m.Args, f.token(inner, nodes[i]))
			}
			x = m
			i++
		case i < len(nodes) && gap(i) == "" && nodes[i].Kind == "token_tree":
			callee := facts.RustOutExpr{Kind: facts.RustOutPath, Name: path}
			if !strings.Contains(path, "::") {
				callee = f.reduce(n, 0)
			}
			x = facts.RustOutExpr{Kind: facts.RustOutCall, X: &callee, Args: f.tokenArgs(nodes[i])}
			i++
		case strings.Contains(path, "::"):
			x = facts.RustOutExpr{Kind: facts.RustOutPath, Name: path}
		default:
			x = f.reduce(n, 0)
		}
	default:
		return fail
	}
	for i < len(nodes) {
		g := gap(i)
		for strings.HasPrefix(g, "?") {
			prev := x
			x = facts.RustOutExpr{Kind: facts.RustOutTry, X: &prev}
			g = g[1:]
		}
		if g != "." || nodes[i].Kind != "identifier" {
			return fail
		}
		name := nodes[i].Text
		i++
		prev := x
		if i < len(nodes) && gap(i) == "" && nodes[i].Kind == "token_tree" {
			x = facts.RustOutExpr{Kind: facts.RustOutMethod, Name: name, X: &prev, Args: f.tokenArgs(nodes[i])}
			i++
			continue
		}
		x = facts.RustOutExpr{Kind: facts.RustOutField, Name: name, X: &prev}
	}
	x.Text = text
	return x
}

// tokenArgs reduces the arguments of a call written inside a token tree.
func (f *outFunc) tokenArgs(tree *parse.Node) []facts.RustOutExpr {
	var out []facts.RustOutExpr
	for _, a := range macroArgs(tree) {
		out = append(out, f.token(a, tree))
	}
	return out
}
