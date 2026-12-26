package typescript

import (
	"bytes"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// angularJSTag is a test-only hook reporting the rows AJ of
// docs/extract/angularjs-http.md that a branch applies.
var angularJSTag func(row string)

// SetAngularJSTag installs (or, with nil, removes) the row hook.
func SetAngularJSTag(hook func(row string)) { angularJSTag = hook }

func ajTag(row string) {
	if angularJSTag != nil {
		angularJSTag(row)
	}
}

// ajRegistrations are the module methods whose function AngularJS calls
// with injected services (row AJ-2); run takes no name.
var ajRegistrations = map[string]bool{"controller": true, "factory": true, "service": true, "directive": true, "filter": true, "run": true}

// ajChain are the module methods that return the module (AngularJS 1.6.7
// and 1.8.3, setupModuleLoader).
var ajChain = map[string]bool{"provider": true, "factory": true, "service": true, "value": true, "constant": true, "decorator": true,
	"animation": true, "filter": true, "controller": true, "directive": true, "component": true, "config": true, "run": true}

// ajVerbs are `$http`'s short methods with the HTTP method each sends
// (row AJ-7) and the position of their config argument.
var ajVerbs = map[string]struct {
	method string
	config int
}{"get": {"GET", 1}, "delete": {"DELETE", 1}, "head": {"HEAD", 1}, "jsonp": {"GET", 1}, "post": {"POST", 2}, "put": {"PUT", 2}, "patch": {"PATCH", 2}}

// ajBinding is one name of a scope.
type ajBinding struct {
	kind string // "param", "variable", "function" or "other"
	// node is the function of a param or function binding and the
	// declarator of a variable; index is the param's position.
	node  *parse.Node
	index int
	block *parse.Node // the block that holds the declaration
	count int         // declarations and assignments of the name
	scope *ajScope
}

type ajScope struct {
	parent   *ajScope
	function bool
	names    map[string]*ajBinding
}

func (s *ajScope) lookup(name string) *ajBinding {
	for ; s != nil; s = s.parent {
		if b := s.names[name]; b != nil {
			return b
		}
	}
	return nil
}

// ajFile is the lexical reading of one file.
type ajFile struct {
	source []byte
	scopes map[*parse.Node]*ajScope // the scope a node is in
	parent map[*parse.Node]*parse.Node
	params map[*parse.Node]*ajScope // the scope of a function's parameters
	calls  []*parse.Node
	// inject are the assignments of `<name>.$inject`, by binding.
	inject map[*ajBinding][]*parse.Node
	opaque bool // `with` or a direct eval: names prove nothing
	// functions and arrays are the file's, targets what it assigns to.
	functions, arrays, targets []*parse.Node
}

// extractAngularJS attaches the AngularJS payload (ADR 0113) of a script
// that creates an `angular.module`, or calls or changes the injected
// `$http`.
func extractAngularJS(source []byte, root *parse.Node, out *Facts) {
	out.AngularJS = AngularJS(source, root)
}

// AngularJS reads the payload of one script, nil when it holds none.
func AngularJS(source []byte, root *parse.Node) *facts.AngularJSSyntax {
	if !bytes.Contains(source, []byte("$http")) && !(bytes.Contains(source, []byte("angular")) && bytes.Contains(source, []byte(".module"))) {
		return nil
	}
	a := &ajFile{source: source, scopes: map[*parse.Node]*ajScope{}, parent: map[*parse.Node]*parse.Node{}, params: map[*parse.Node]*ajScope{}, inject: map[*ajBinding][]*parse.Node{}}
	top := &ajScope{function: true, names: map[string]*ajBinding{}}
	a.bind(root, nil, top, top, root)
	a.writes(root)
	syntax := &facts.AngularJSSyntax{Version: facts.AngularJSSyntaxVersion, Changes: a.changes()}
	if a.opaque {
		a.calls = nil
	}
	seen := map[contract.Span]bool{}
	for _, c := range a.calls {
		if m, ok := a.creates(c); ok {
			syntax.Modules = append(syntax.Modules, m)
		}
		for _, call := range a.registration(c) {
			// A named function registered twice makes its calls once.
			if !seen[call.Span] {
				seen[call.Span] = true
				syntax.Calls = append(syntax.Calls, call)
			}
		}
	}
	if len(syntax.Modules)+len(syntax.Calls)+len(syntax.Changes) == 0 {
		return nil
	}
	return syntax
}

// ajExtends are the functions that write members of the object they are
// given (`angular.extend`, `Object.assign` and their like).
var ajExtends = map[string]bool{"extend": true, "merge": true, "assign": true, "assignIn": true, "mixin": true, "defineProperty": true, "defineProperties": true,
	"setPrototypeOf": true, "set": true, "deleteProperty": true}

// changes lists the writes to `$http` itself (row AJ-R2): to a member of a
// parameter that receives it, whatever its name and whatever registers the
// function, of a variable set from one, or of a property named `$http`. A
// write below `$http.defaults` is none.
func (a *ajFile) changes() []facts.AngularJSChange {
	http := map[*ajBinding]bool{}
	receives := func(fn *parse.Node, at int) {
		if params, _ := ajParams(fn); at < len(params) {
			if body := a.params[fn]; body != nil && body.names[params[at].Text] != nil {
				http[body.names[params[at].Text]] = true
			}
		}
	}
	position := func(list []*parse.Node, fn *parse.Node) {
		for i, e := range list {
			if s, ok := ajString(e); ok && s == "$http" && fn != nil {
				receives(fn, i)
			}
		}
	}
	for _, fn := range a.functions {
		params, _ := ajParams(fn)
		for i, p := range params {
			if p.Text == "$http" {
				receives(fn, i)
			}
		}
	}
	for _, n := range a.arrays {
		if list := ajChildren(n); len(list) > 1 {
			fn, _ := a.function(list[len(list)-1])
			position(list, fn)
		}
	}
	for b, writes := range a.inject {
		for _, w := range writes {
			if right := w.Fields["right"]; right != nil {
				fn := b.node
				if b.kind == "variable" {
					fn = ajUnwrap(b.node.Fields["value"])
				}
				if fn != nil && ajFunction(fn.Kind) {
					position(ajChildren(right), fn)
				}
			}
		}
	}
	var is func(e *parse.Node, depth int) bool
	is = func(e *parse.Node, depth int) bool {
		e = ajUnwrap(e)
		if e == nil || depth > 8 {
			return false
		}
		switch e.Kind {
		case "member_expression":
			return text(e.Fields["property"]) == "$http"
		case "identifier":
			b := a.scopes[e].lookup(e.Text)
			return b != nil && (http[b] || b.kind == "variable" && is(b.node.Fields["value"], depth+1))
		}
		return false
	}
	var out []facts.AngularJSChange
	add := func(n *parse.Node) {
		out = append(out, facts.AngularJSChange{Text: compact(n.Text), Line: int(n.Row) + 1})
	}
	var target func(n *parse.Node)
	target = func(n *parse.Node) {
		if n.Kind == "member_expression" || n.Kind == "subscript_expression" {
			if is(n.Fields["object"], 0) {
				add(n)
			}
			return
		}
		for _, c := range n.Children {
			target(c)
		}
	}
	for _, n := range a.targets {
		target(n)
	}
	for _, c := range a.calls {
		f := c.Fields["function"]
		if f == nil || f.Kind != "member_expression" || !ajExtends[text(f.Fields["property"])] {
			continue
		}
		args := ajChildren(c.Fields["arguments"])
		if len(args) > 1 && (args[0].Kind == "true" || args[0].Kind == "false") {
			// jQuery's deep flag.
			args = args[1:]
		}
		if len(args) > 0 && is(args[0], 0) {
			add(f)
		}
	}
	return out
}

func ajFunction(kind string) bool {
	switch kind {
	case "function_expression", "function", "function_declaration", "generator_function", "generator_function_declaration", "arrow_function", "method_definition":
		return true
	}
	return false
}

func (s *ajScope) declare(name string, b ajBinding) {
	if old := s.names[name]; old != nil {
		old.count++
		return
	}
	b.count, b.scope = 1, s
	s.names[name] = &b
}

// bind records the scope of every node and declares every name: fn is the
// function scope `var` lands in, block the nearest block node.
func (a *ajFile) bind(n, parent *parse.Node, cur, fn *ajScope, block *parse.Node) {
	a.parent[n] = parent
	a.scopes[n] = cur
	switch {
	case ajFunction(n.Kind):
		if name := n.Fields["name"]; name != nil && (n.Kind == "function_declaration" || n.Kind == "generator_function_declaration") {
			cur.declare(name.Text, ajBinding{kind: "function", node: n, block: block})
		}
		cur = &ajScope{parent: cur, function: true, names: map[string]*ajBinding{}}
		fn = cur
		if name := n.Fields["name"]; name != nil && (n.Kind == "function_expression" || n.Kind == "function") {
			// A function expression's own name, which a parameter hides.
			cur = &ajScope{parent: cur.parent, names: map[string]*ajBinding{}}
			cur.declare(name.Text, ajBinding{kind: "other", node: n})
			cur = &ajScope{parent: cur, function: true, names: map[string]*ajBinding{}}
			fn = cur
		}
		a.functions, a.params[n] = append(a.functions, n), cur
		if params, plain := ajParams(n); plain {
			for i, p := range params {
				cur.declare(p.Text, ajBinding{kind: "param", node: n, index: i})
			}
		} else {
			for _, f := range []string{"parameters", "parameter"} {
				ajNames(n.Fields[f], func(name string) { cur.declare(name, ajBinding{kind: "other", node: n}) })
			}
		}
		block = n
		if body := n.Fields["body"]; body != nil && body.Kind == "statement_block" {
			// The body shares the parameters' scope.
			for _, c := range n.Children {
				if c != body {
					a.bind(c, n, cur, fn, block)
				}
			}
			a.parent[body], a.scopes[body] = n, cur
			for _, c := range body.Children {
				a.bind(c, body, cur, fn, body)
			}
			return
		}
	case n.Kind == "statement_block" || n.Kind == "switch_body" || n.Kind == "for_statement" || n.Kind == "for_in_statement" || n.Kind == "catch_clause" || n.Kind == "class_body" || n.Kind == "class_static_block":
		cur = &ajScope{parent: cur, names: map[string]*ajBinding{}}
		if n.Kind == "catch_clause" {
			ajNames(n.Fields["parameter"], func(name string) { cur.declare(name, ajBinding{kind: "other", node: n}) })
		}
		if n.Kind == "for_in_statement" {
			ajNames(n.Fields["left"], func(name string) { fn.declare(name, ajBinding{kind: "other", node: n}) })
		}
		block = n
	case n.Kind == "variable_declarator":
		scope := cur
		if p := a.parent[n]; p != nil && p.Kind == "variable_declaration" {
			scope = fn
		}
		if name := n.Fields["name"]; name != nil && name.Kind == "identifier" {
			scope.declare(name.Text, ajBinding{kind: "variable", node: n, block: block})
		} else {
			ajNames(name, func(name string) { scope.declare(name, ajBinding{kind: "other", node: n}) })
		}
	case n.Kind == "class_declaration" || n.Kind == "abstract_class_declaration" || n.Kind == "enum_declaration" || n.Kind == "internal_module" || n.Kind == "module":
		if name := n.Fields["name"]; name != nil {
			cur.declare(name.Text, ajBinding{kind: "other", node: n})
		}
	case n.Kind == "import_statement":
		ajNames(n, func(name string) { cur.declare(name, ajBinding{kind: "other", node: n}) })
	case n.Kind == "with_statement":
		a.opaque = true
	case n.Kind == "array":
		a.arrays = append(a.arrays, n)
	case n.Kind == "call_expression":
		a.calls = append(a.calls, n)
		if f := n.Fields["function"]; f != nil && f.Kind == "identifier" && f.Text == "eval" {
			a.opaque = true
		}
	}
	for _, c := range n.Children {
		a.bind(c, n, cur, fn, block)
	}
}

// ajNames calls declare with every identifier under a pattern or an
// import (a wide reading: a name declared too often proves less).
func ajNames(n *parse.Node, declare func(string)) {
	if n == nil {
		return
	}
	if n.Kind == "identifier" || n.Kind == "shorthand_property_identifier_pattern" {
		declare(n.Text)
	}
	for _, c := range n.Children {
		ajNames(c, declare)
	}
}

// ajPlain reports a parameter that is one name. The parser gives
// `undefined`, which AngularJS files often name last, its own kind.
func ajPlain(n *parse.Node) bool {
	return n != nil && (n.Kind == "identifier" || n.Kind == "undefined")
}

// ajParams returns a function's parameters when each is a plain name.
func ajParams(n *parse.Node) ([]*parse.Node, bool) {
	if p := n.Fields["parameter"]; p != nil {
		return []*parse.Node{p}, ajPlain(p)
	}
	var out []*parse.Node
	list := n.Fields["parameters"]
	if list == nil {
		return nil, false
	}
	for _, c := range list.Children {
		switch {
		case c.Kind == "comment":
		case ajPlain(c):
			out = append(out, c)
		case c.Kind == "required_parameter" && len(c.Children) > 0 && ajPlain(c.Fields["pattern"]) && c.Fields["value"] == nil:
			// TypeScript's node, with or without a type.
			out = append(out, c.Fields["pattern"])
		default:
			return nil, false
		}
	}
	return out, true
}

// writes counts the assignments of every name and collects the
// assignments of `<name>.$inject`.
func (a *ajFile) writes(n *parse.Node) {
	var target *parse.Node
	switch n.Kind {
	case "assignment_expression", "augmented_assignment_expression":
		target = n.Fields["left"]
	case "update_expression":
		target = n.Fields["argument"]
	case "for_in_statement":
		target = n.Fields["left"]
	case "unary_expression":
		// `delete $http.get`; other operators write nothing.
		for _, t := range n.Tokens {
			if t == "delete" && n.Fields["argument"] != nil {
				a.targets = append(a.targets, n.Fields["argument"])
			}
		}
	}
	if target != nil {
		a.targets = append(a.targets, target)
		if target.Kind == "member_expression" || target.Kind == "subscript_expression" {
			o, key := target.Fields["object"], text(target.Fields["property"])
			if s, ok := ajString(target.Fields["index"]); ok {
				key = s
			}
			if o != nil && o.Kind == "identifier" && key == "$inject" {
				if b := a.scopes[n].lookup(o.Text); b != nil {
					a.inject[b] = append(a.inject[b], n)
				}
			}
		} else {
			ajNames(target, func(name string) {
				if b := a.scopes[n].lookup(name); b != nil {
					b.count++
				}
			})
		}
	}
	for _, c := range n.Children {
		a.writes(c)
	}
}

func ajUnwrap(n *parse.Node) *parse.Node {
	for n != nil && n.Kind == "parenthesized_expression" {
		inner := ajChildren(n)
		if len(inner) != 1 {
			return n
		}
		n = inner[0]
	}
	return n
}

// ajChildren are a node's children without comments.
func ajChildren(n *parse.Node) []*parse.Node {
	if n == nil {
		return nil
	}
	var out []*parse.Node
	for _, c := range n.Children {
		if c.Kind != "comment" {
			out = append(out, c)
		}
	}
	return out
}

func ajString(n *parse.Node) (string, bool) {
	if n == nil || n.Kind != "string" {
		return "", false
	}
	return jsString(n.Text)
}

// angular reports whether an expression is the AngularJS global (row
// AJ-1).
func (a *ajFile) angular(n *parse.Node, depth int) bool {
	n = ajUnwrap(n)
	if n == nil || depth > 4 {
		return false
	}
	if n.Kind == "member_expression" {
		o, p := n.Fields["object"], n.Fields["property"]
		return o != nil && p != nil && o.Kind == "identifier" && o.Text == "window" && p.Text == "angular" && a.scopes[n].lookup("window") == nil
	}
	if n.Kind != "identifier" {
		return false
	}
	b := a.scopes[n].lookup(n.Text)
	if b == nil {
		return n.Text == "angular"
	}
	if b.kind != "param" || b.count != 1 {
		return false
	}
	// The argument of the immediately invoked function.
	fn := b.node
	outer := a.parent[fn]
	for outer != nil && outer.Kind == "parenthesized_expression" {
		fn, outer = outer, a.parent[outer]
	}
	if outer == nil || outer.Kind != "call_expression" || outer.Fields["function"] != fn {
		return false
	}
	args := ajChildren(outer.Fields["arguments"])
	for i := 0; i <= b.index; i++ {
		if i >= len(args) || args[i].Kind == "spread_element" {
			return false
		}
	}
	return a.angular(args[b.index], depth+1)
}

// module returns the name of the module an expression holds (row AJ-1).
func (a *ajFile) module(n *parse.Node, depth int) (string, bool) {
	n = ajUnwrap(n)
	if n == nil || depth > 64 {
		return "", false
	}
	switch n.Kind {
	case "identifier":
		b := a.scopes[n].lookup(n.Text)
		if b == nil || b.kind != "variable" || b.count != 1 {
			return "", false
		}
		return a.module(b.node.Fields["value"], depth+1)
	case "call_expression":
		f := n.Fields["function"]
		if f == nil || f.Kind != "member_expression" || f.Fields["property"] == nil {
			return "", false
		}
		if f.Fields["property"].Text == "module" && a.angular(f.Fields["object"], 0) {
			args := ajChildren(n.Fields["arguments"])
			if len(args) < 1 || len(args) > 3 {
				return "", false
			}
			name, ok := ajString(args[0])
			return name, ok && name != ""
		}
		if ajChain[f.Fields["property"].Text] {
			return a.module(f.Fields["object"], depth+1)
		}
	}
	return "", false
}

// holder is the variable a chain of module methods starts at when nothing
// in the file declares it: another script of the page may (row AJ-R9).
func (a *ajFile) holder(n *parse.Node) string {
	for {
		n = ajUnwrap(n)
		if n == nil {
			return ""
		}
		f := n.Fields["function"]
		if n.Kind != "call_expression" || f == nil || f.Kind != "member_expression" || !ajChain[text(f.Fields["property"])] {
			break
		}
		n = f.Fields["object"]
	}
	if n.Kind != "identifier" || n.Text == "angular" || a.scopes[n].lookup(n.Text) != nil {
		return ""
	}
	return n.Text
}

// creates reads `angular.module(name, [requires])`.
func (a *ajFile) creates(n *parse.Node) (facts.AngularJSModule, bool) {
	f := n.Fields["function"]
	if f == nil || f.Kind != "member_expression" || f.Fields["property"] == nil || f.Fields["property"].Text != "module" || !a.angular(f.Fields["object"], 0) {
		return facts.AngularJSModule{}, false
	}
	args := ajChildren(n.Fields["arguments"])
	if len(args) < 2 {
		return facts.AngularJSModule{}, false
	}
	name, ok := ajString(args[0])
	if !ok || name == "" {
		return facts.AngularJSModule{}, false
	}
	m := facts.AngularJSModule{Name: name, Line: int(n.Row) + 1, RequiresRead: args[1].Kind == "array"}
	if m.RequiresRead {
		for _, e := range ajChildren(args[1]) {
			r, ok := ajString(e)
			if !ok {
				m.RequiresRead = false
				break
			}
			m.Requires = append(m.Requires, r)
		}
	}
	if !m.RequiresRead {
		m.Requires = nil
	}
	return m, true
}

// registration reads the `$http` calls of the function a module method
// registers (rows AJ-2 to AJ-7).
func (a *ajFile) registration(n *parse.Node) []facts.AngularJSCall {
	f := n.Fields["function"]
	if f == nil || f.Kind != "member_expression" || f.Fields["property"] == nil || !ajRegistrations[f.Fields["property"].Text] {
		return nil
	}
	kind := f.Fields["property"].Text
	module, ok := a.module(f.Fields["object"], 0)
	holder := ""
	if !ok {
		if holder = a.holder(f.Fields["object"]); holder == "" {
			return nil
		}
	}
	args := ajChildren(n.Fields["arguments"])
	name := ""
	if kind != "run" {
		if len(args) != 2 {
			return nil
		}
		if name, ok = ajString(args[0]); !ok {
			return nil
		}
		args = args[1:]
	}
	if len(args) != 1 {
		return nil
	}
	fn, index, injection := a.injected(args[0])
	if fn == nil || kind == "service" && fn.Kind == "arrow_function" {
		return nil
	}
	ajTag("AJ-1")
	ajTag("AJ-2/" + kind)
	params, _ := ajParams(fn)
	param := params[index].Text
	var out []facts.AngularJSCall
	for _, c := range a.calls {
		if c.Start < fn.Start || c.End > fn.End {
			continue
		}
		if call, ok := a.request(c, fn, param); ok {
			ajTag(map[string]string{facts.AngularJSImplicit: "AJ-3", facts.AngularJSArray: "AJ-4", facts.AngularJSInject: "AJ-5"}[injection])
			call.Module, call.Holder, call.Kind, call.Name, call.Injection = module, holder, kind, name, injection
			out = append(out, call)
		}
	}
	return out
}

// function resolves a registered value to a function: one written in
// place, or the name of a function declared once.
func (a *ajFile) function(n *parse.Node) (*parse.Node, *ajBinding) {
	n = ajUnwrap(n)
	if n == nil {
		return nil, nil
	}
	var b *ajBinding
	if n.Kind == "identifier" {
		b = a.scopes[n].lookup(n.Text)
		if b == nil || b.kind != "function" || b.count != 1 {
			return nil, nil
		}
		n = b.node
	}
	switch n.Kind {
	case "function_expression", "function", "function_declaration", "arrow_function":
	default:
		return nil, nil
	}
	for _, t := range n.Tokens {
		if t == "async" || t == "*" {
			return nil, nil
		}
	}
	return n, b
}

// injected finds the parameter that receives `$http`: the function, the
// parameter's position and the injection form (rows AJ-3 to AJ-5), as
// $injector.annotate reads them.
func (a *ajFile) injected(n *parse.Node) (*parse.Node, int, string) {
	n = ajUnwrap(n)
	if n == nil {
		return nil, 0, ""
	}
	names := func(list []*parse.Node) (int, bool) {
		at := -1
		for i, e := range list {
			s, ok := ajString(e)
			if !ok {
				return 0, false
			}
			if s == "$http" {
				if at >= 0 {
					return 0, false
				}
				at = i
			}
		}
		return at, at >= 0
	}
	position := func(fn *parse.Node, at int, form string) (*parse.Node, int, string) {
		params, plain := ajParams(fn)
		if !plain || at >= len(params) {
			return nil, 0, ""
		}
		return fn, at, form
	}
	if n.Kind == "array" {
		list := ajChildren(n)
		if len(list) < 2 {
			return nil, 0, ""
		}
		fn, _ := a.function(list[len(list)-1])
		at, ok := names(list[:len(list)-1])
		if fn == nil || !ok {
			return nil, 0, ""
		}
		return position(fn, at, facts.AngularJSArray)
	}
	fn, b := a.function(n)
	if fn == nil {
		return nil, 0, ""
	}
	if b != nil && len(a.inject[b]) > 0 {
		w := a.inject[b]
		if len(w) != 1 || w[0].Kind != "assignment_expression" || w[0].Fields["right"] == nil || w[0].Fields["right"].Kind != "array" {
			return nil, 0, ""
		}
		statement := a.parent[w[0]]
		if statement == nil || statement.Kind != "expression_statement" || a.parent[statement] != b.block {
			return nil, 0, ""
		}
		at, ok := names(ajChildren(w[0].Fields["right"]))
		if !ok {
			return nil, 0, ""
		}
		return position(fn, at, facts.AngularJSInject)
	}
	params, plain := ajParams(fn)
	if !plain {
		return nil, 0, ""
	}
	for i, p := range params {
		if p.Text == "$http" {
			return fn, i, facts.AngularJSImplicit
		}
	}
	return nil, 0, ""
}

// request reads a call of the injected parameter (rows AJ-6 and AJ-7).
func (a *ajFile) request(n, fn *parse.Node, param string) (facts.AngularJSCall, bool) {
	f := n.Fields["function"]
	injected := func(e *parse.Node) bool {
		if e == nil || e.Kind != "identifier" || e.Text != param {
			return false
		}
		b := a.scopes[e].lookup(param)
		return b != nil && b.kind == "param" && b.node == fn && b.count == 1
	}
	out := facts.AngularJSCall{Span: span(n), Hash: contract.ContentHash(a.source[n.Start:n.End])}
	args := ajChildren(n.Fields["arguments"])
	if n.Fields["arguments"] == nil || n.Fields["arguments"].Kind != "arguments" {
		return out, false
	}
	var url *parse.Node
	switch {
	case injected(f):
		if len(args) != 1 || args[0].Kind != "object" {
			return out, false
		}
		options, ok := ajObject(args[0])
		if !ok || options["url"] == nil {
			return out, false
		}
		ajTag("AJ-6")
		url = options["url"]
		out.Form, out.Method, out.Cached = "config", "GET", ajCached(options)
		if m := options["method"]; m != nil {
			out.MethodText = compact(m.Text)
			var read bool
			out.Method, read = ajString(m)
			if !read {
				out.Method = ""
			}
			// AngularJS upper-cases the method and sends JSONP as the GET
			// of a script element.
			if out.Method = strings.ToUpper(out.Method); out.Method == "JSONP" {
				out.Method = "GET"
			}
		}
	case f != nil && f.Kind == "member_expression" && f.Fields["property"] != nil && injected(f.Fields["object"]):
		v, ok := ajVerbs[f.Fields["property"].Text]
		if !ok || len(args) == 0 || args[0].Kind == "spread_element" {
			return out, false
		}
		ajTag("AJ-7")
		url = args[0]
		out.Form, out.Method = f.Fields["property"].Text, v.method
		if len(args) > v.config {
			// The short method's own url and method win over the
			// config's; only its cache option matters.
			options, ok := ajObject(args[v.config])
			out.Cached = !ok || ajCached(options)
		}
	default:
		return out, false
	}
	out.URLText = compact(url.Text)
	out.URL = ajPieces(a.pieces(url, n, 0))
	return out, true
}

// ajObject reads an object literal's properties; false with a spread, a
// computed or repeated key, or a method.
func ajObject(n *parse.Node) (map[string]*parse.Node, bool) {
	if n == nil || n.Kind != "object" {
		return nil, false
	}
	out := map[string]*parse.Node{}
	for _, c := range ajChildren(n) {
		key, value := "", c
		switch c.Kind {
		case "pair":
			k := c.Fields["key"]
			value = c.Fields["value"]
			if k == nil || value == nil {
				return nil, false
			}
			key = k.Text
			if k.Kind == "string" {
				var ok bool
				if key, ok = jsString(k.Text); !ok {
					return nil, false
				}
			} else if k.Kind != "property_identifier" {
				return nil, false
			}
		case "shorthand_property_identifier":
			key = c.Text
		default:
			return nil, false
		}
		if _, dup := out[key]; dup {
			return nil, false
		}
		out[key] = value
	}
	return out, true
}

func ajCached(options map[string]*parse.Node) bool {
	v := options["cache"]
	return v != nil && v.Kind != "true" && v.Kind != "false"
}

// pieces evaluates a URL expression (row AJ-8) for the call at.
func (a *ajFile) pieces(n, at *parse.Node, depth int) []facts.AngularJSPiece {
	n = ajUnwrap(n)
	if n == nil {
		return []facts.AngularJSPiece{{}}
	}
	if depth > 16 {
		return []facts.AngularJSPiece{{}}
	}
	switch n.Kind {
	case "string":
		if s, ok := jsString(n.Text); ok {
			return []facts.AngularJSPiece{{Literal: true, Text: s}}
		}
	case "template_string":
		var out []facts.AngularJSPiece
		start := n.Start + 1
		text := func(end uint32) bool {
			if end <= start {
				return true
			}
			// jsString reads the text between two quotes.
			s, ok := jsString("`" + n.Text[start-n.Start:end-n.Start] + "`")
			out = append(out, facts.AngularJSPiece{Literal: true, Text: s})
			return ok
		}
		for _, c := range n.Children {
			if c.Kind != "template_substitution" {
				continue
			}
			if !text(c.Start) {
				return []facts.AngularJSPiece{{}}
			}
			out = append(out, a.pieces(substitutionValue(c), at, depth+1)...)
			start = c.End
		}
		if !text(n.End - 1) {
			return []facts.AngularJSPiece{{}}
		}
		return out
	case "binary_expression":
		plus := text(n.Fields["operator"]) == "+"
		for _, t := range n.Tokens {
			plus = plus || t == "+"
		}
		if plus {
			return append(a.pieces(n.Fields["left"], at, depth+1), a.pieces(n.Fields["right"], at, depth+1)...)
		}
	case "identifier", "shorthand_property_identifier":
		b := a.scopes[n].lookup(n.Text)
		if b != nil && b.kind == "variable" && b.count == 1 && a.before(b, at) && (b.scope.parent != nil || a.constant(b)) {
			if value := a.pieces(b.node.Fields["value"], b.node, depth+1); len(value) > 0 && value[0].Literal {
				return value
			}
		}
		return []facts.AngularJSPiece{{Text: n.Text}}
	case "member_expression":
		return []facts.AngularJSPiece{{Text: text(n.Fields["property"])}}
	}
	return []facts.AngularJSPiece{{}}
}

// constant reports a `const`. Every script of a page shares the variables
// of a script's top scope, so only a constant there keeps its value.
func (a *ajFile) constant(b *ajBinding) bool {
	declaration := a.parent[b.node]
	return declaration != nil && declaration.Kind == "lexical_declaration" && (text(declaration.Fields["kind"]) == "const" || strings.HasPrefix(declaration.Text, "const"))
}

// before reports a variable whose declaration, a statement of a block
// around the call at (not of a switch), always runs before it.
func (a *ajFile) before(b *ajBinding, at *parse.Node) bool {
	declaration := a.parent[b.node]
	return b.node.Fields["value"] != nil && b.block != nil && b.block.Kind != "switch_body" && declaration != nil && a.parent[declaration] == b.block &&
		b.node.End <= at.Start && b.block.Start <= at.Start && at.End <= b.block.End
}

// ajPieces joins neighbouring literals; it is nil when the URL does not
// start with literal text.
func ajPieces(in []facts.AngularJSPiece) []facts.AngularJSPiece {
	var out []facts.AngularJSPiece
	for _, p := range in {
		if p.Literal && len(out) > 0 && out[len(out)-1].Literal {
			out[len(out)-1].Text += p.Text
			continue
		}
		out = append(out, p)
	}
	if len(out) == 0 || !out[0].Literal {
		return nil
	}
	ajTag("AJ-8")
	return out
}
