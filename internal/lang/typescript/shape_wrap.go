package typescript

import (
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// Wrappers around a handler (row SH-E51) and the conditions a branch puts
// on the request (row SH-E42) of docs/contract/claims/route-shape-express.md.

// wrapperOf reports a function n, with its body, that returns the function
// at offset inner and is a wrapper of its only parameter: inner calls it
// exactly once, not in a branch, a loop or a callback, with its own
// request, response and next in that order (or with its only rest
// parameter), and uses the three for nothing but an error of that call.
func wrapperOf(n, body *parse.Node, inner int, f *facts.ShapeFunction) bool {
	if f.Async || len(f.Params) != 1 || f.Params[0].Name == "" || f.Params[0].Default || strings.HasPrefix(n.Kind, "generator") {
		return false
	}
	name := f.Params[0].Name
	// The body holds the inner function alone.
	var fn *parse.Node
	statements := 0
	var find func(p *parse.Node)
	find = func(p *parse.Node) {
		if p == nil || fn != nil {
			return
		}
		if int(p.Start) == inner && shapeFunctionKinds[p.Kind] {
			fn = p
			return
		}
		for _, ch := range p.Children {
			find(ch)
		}
	}
	find(body)
	if fn == nil || strings.HasPrefix(fn.Kind, "generator") {
		return false
	}
	if body.Kind == "statement_block" {
		for _, ch := range body.Children {
			switch ch.Kind {
			case "comment":
			case "return_statement":
				statements++
			case "lexical_declaration", "function_declaration":
				if !(ch.Start <= fn.Start && fn.End <= ch.End) || len(ch.Children) != 1 && ch.Kind == "lexical_declaration" {
					return false
				}
				statements++
			default:
				return false
			}
		}
		if statements > 2 {
			return false
		}
	}
	w := wrapCheck{name: name}
	if p := fn.Fields["parameters"]; p != nil {
		for _, item := range p.Children {
			if item.Kind == "comment" || thisParameter(item) {
				continue
			}
			if parameterDefault(item) != nil {
				return false
			}
			pattern := item
			if item.Kind == "required_parameter" {
				pattern = item.Fields["pattern"]
			}
			if pattern == nil {
				return false
			}
			switch pattern.Kind {
			case "identifier":
				w.params = append(w.params, pattern.Text)
			case "rest_pattern":
				if r := firstChild(pattern); r != nil && r.Kind == "identifier" {
					w.rest = r.Text
				}
			default:
				return false
			}
		}
	}
	if !(len(w.params) == 3 && w.rest == "" || len(w.params) == 0 && w.rest != "") || slices.Contains(w.params, name) || w.rest == name {
		return false
	}
	return w.accepts(fn.Fields["body"])
}

// wrapCheck reads the body of a wrapper's inner function.
type wrapCheck struct {
	name   string
	params []string
	rest   string
	// call is the call of the wrapped function; result the const its value
	// is bound to and last the const bound to the last element of rest.
	call         *parse.Node
	result, last string
	// allowed are the parts where an error of the call is handled.
	allowed []*parse.Node
}

func (w *wrapCheck) accepts(body *parse.Node) bool {
	if body == nil {
		return false
	}
	// The path from the body to the only use of the wrapped function.
	var path []*parse.Node
	uses := 0
	var walk func(n *parse.Node, up []*parse.Node)
	walk = func(n *parse.Node, up []*parse.Node) {
		if n == nil {
			return
		}
		if n.Kind == "identifier" || n.Kind == "shorthand_property_identifier" || n.Kind == "shorthand_property_identifier_pattern" {
			switch n.Text {
			case w.name:
				uses++
				path = append([]*parse.Node(nil), up...)
			case "arguments", "eval":
				uses += 2
			}
		}
		up = append(up, n)
		for _, ch := range n.Children {
			walk(ch, up)
		}
	}
	walk(body, nil)
	if uses != 1 || len(path) == 0 {
		return false
	}
	at := len(path) - 1
	w.call = path[at]
	if w.call.Kind != "call_expression" || w.call.Fields["function"] == nil || w.call.Fields["function"].Kind != "identifier" || w.call.Fields["function"].Text != w.name || hasToken(w.call, "?.") || !w.passesOwn(w.call.Fields["arguments"]) {
		return false
	}
	for _, ch := range w.call.Children {
		if ch.Kind == "optional_chain" {
			return false
		}
	}
	// Outwards: only forms that run the call once.
	value := w.call
	for i := at - 1; i >= 0; i-- {
		up := path[i]
		switch up.Kind {
		case "await_expression", "parenthesized_expression", "return_statement", "expression_statement":
		case "statement_block":
			if i == 0 {
				value = up
				continue
			}
			// The body of a try statement of the function's own body.
			try := path[i-1]
			if try.Kind != "try_statement" || try.Fields["body"] != up || i != 2 || path[0].Kind != "statement_block" || try.Fields["finalizer"] != nil && mentionsAny(try.Fields["finalizer"], w.own()) {
				return false
			}
			if h := try.Fields["handler"]; h != nil {
				w.allowed = append(w.allowed, h)
			}
			value = try
			i--
			continue
		case "variable_declarator":
			name := up.Fields["name"]
			if name == nil || name.Kind != "identifier" || i == 0 || path[i-1].Kind != "lexical_declaration" || !hasToken(path[i-1], "const") {
				return false
			}
			w.result = name.Text
			i--
			value = path[i]
			continue
		case "arguments":
			// Promise.resolve(call)
			if i == 0 || !promiseResolve(path[i-1], value) {
				return false
			}
			i--
			value = path[i]
			continue
		case "member_expression":
			// call.catch(...)
			if i == 0 || !w.catches(path[i-1], up, value) {
				return false
			}
			i--
			value = path[i]
			continue
		default:
			return false
		}
		value = up
	}
	return w.restUnused(body)
}

func (w *wrapCheck) own() []string {
	if w.rest != "" {
		return []string{w.rest}
	}
	return w.params
}

// passesOwn reports the arguments `req, res, next`, or `...args`.
func (w *wrapCheck) passesOwn(args *parse.Node) bool {
	if args == nil {
		return false
	}
	var got []string
	for _, a := range args.Children {
		switch {
		case a.Kind == "comment":
		case a.Kind == "identifier" && w.rest == "":
			got = append(got, a.Text)
		case a.Kind == "spread_element" && w.rest != "" && firstChild(a) != nil && firstChild(a).Kind == "identifier":
			got = append(got, firstChild(a).Text)
		default:
			return false
		}
	}
	return slices.Equal(got, w.own())
}

// promiseResolve reports `Promise.resolve(value)`.
func promiseResolve(call, value *parse.Node) bool {
	fn := call.Fields["function"]
	return call.Kind == "call_expression" && fn != nil && fn.Kind == "member_expression" && text(fn.Fields["object"]) == "Promise" && text(fn.Fields["property"]) == "resolve" &&
		argCount(call.Fields["arguments"]) == 1 && firstChild(call.Fields["arguments"]) == value
}

// catches reports `value.catch(handler)`, with member its callee, and
// allows the handler: next itself, or a function.
func (w *wrapCheck) catches(call, member, value *parse.Node) bool {
	if call.Kind != "call_expression" || call.Fields["function"] != member || member.Fields["object"] != value || text(member.Fields["property"]) != "catch" || argCount(call.Fields["arguments"]) != 1 {
		return false
	}
	h := unparen(firstChild(call.Fields["arguments"]))
	if h == nil {
		return false
	}
	if h.Kind == "arrow_function" || h.Kind == "function_expression" {
		w.allowed = append(w.allowed, h)
		return true
	}
	if w.nextValue(h) {
		w.allowed = append(w.allowed, h)
		return true
	}
	return false
}

// nextValue reports next: the third parameter, the last element of the
// rest parameter, or a const bound to it.
func (w *wrapCheck) nextValue(n *parse.Node) bool {
	n = unparen(n)
	if n == nil {
		return false
	}
	if n.Kind == "identifier" {
		return len(w.params) == 3 && n.Text == w.params[2] || w.last != "" && n.Text == w.last
	}
	if w.rest == "" || n.Kind != "subscript_expression" || text(n.Fields["object"]) != w.rest {
		return false
	}
	i := n.Fields["index"]
	return i != nil && (i.Text == "2" || strings.ReplaceAll(i.Text, " ", "") == w.rest+".length-1")
}

// restUnused checks everything outside the call: the statements after it
// may handle its rejection, and nothing uses the parameters but the parts
// that handle an error, where next receives an error only.
func (w *wrapCheck) restUnused(body *parse.Node) bool {
	if body.Kind == "statement_block" {
		for _, st := range body.Children {
			// const next = args[args.length - 1];
			if st.Kind != "lexical_declaration" || len(st.Children) != 1 || w.rest == "" {
				continue
			}
			d := st.Children[0]
			if d.Kind == "variable_declarator" && d.Fields["name"] != nil && d.Fields["name"].Kind == "identifier" && w.nextValue(d.Fields["value"]) {
				w.last = d.Fields["name"].Text
				w.allowed = append(w.allowed, d)
			}
		}
	}
	ok := true
	var walk func(n *parse.Node, inside bool)
	walk = func(n *parse.Node, inside bool) {
		if n == nil || !ok || n == w.call {
			return
		}
		if n.Kind == "call_expression" && w.result != "" {
			// `Promise.resolve(result).catch(next)`, `result.catch(next)`.
			if m := n.Fields["function"]; m != nil && m.Kind == "member_expression" && text(m.Fields["property"]) == "catch" {
				o := unparen(m.Fields["object"])
				if o != nil && (o.Kind == "identifier" && o.Text == w.result || o.Kind == "call_expression" && argCount(o.Fields["arguments"]) == 1 && text(firstChild(o.Fields["arguments"])) == w.result && promiseResolve(o, firstChild(o.Fields["arguments"]))) {
					if !w.catches(n, m, m.Fields["object"]) {
						ok = false
						return
					}
				}
			}
		}
		inside = inside || slices.Contains(w.allowed, n)
		if n.Kind == "identifier" || n.Kind == "shorthand_property_identifier" {
			next := len(w.params) == 3 && n.Text == w.params[2] || w.last != "" && n.Text == w.last
			if !inside && (slices.Contains(w.own(), n.Text) || next) {
				ok = false
				return
			}
		}
		if inside && n.Kind == "call_expression" {
			if fn := unparen(n.Fields["function"]); w.nextValue(fn) && !w.errorOnly(n) {
				ok = false
				return
			}
		}
		if inside && (n.Kind == "arguments" || n.Kind == "assignment_expression" || n.Kind == "variable_declarator" || n.Kind == "pair") && !slices.Contains(w.allowed, n) {
			// next given away, or a request value bound to another name.
			for _, ch := range n.Children {
				if w.nextValue(ch) && !slices.Contains(w.allowed, ch) {
					ok = false
					return
				}
			}
		}
		for _, ch := range n.Children {
			walk(ch, inside)
		}
	}
	walk(body, false)
	return ok
}

// errorOnly reports `next(e)` with the caught error or a new one: any
// argument that is no literal, for next runs the handler for none.
func (w *wrapCheck) errorOnly(call *parse.Node) bool {
	if argCount(call.Fields["arguments"]) != 1 {
		return false
	}
	a := unparen(firstChild(call.Fields["arguments"]))
	return a != nil && (a.Kind == "identifier" && a.Text != "undefined" || a.Kind == "new_expression")
}

func mentionsAny(n *parse.Node, names []string) bool {
	if n == nil {
		return false
	}
	if (n.Kind == "identifier" || n.Kind == "shorthand_property_identifier") && slices.Contains(names, n.Text) {
		return true
	}
	return slices.ContainsFunc(n.Children, func(ch *parse.Node) bool { return mentionsAny(ch, names) })
}

// negated is a test with the other result.
func negated(t *facts.ShapeTest) *facts.ShapeTest {
	if t == nil {
		return nil
	}
	return &facts.ShapeTest{Op: "!", Args: []facts.ShapeTest{*t}}
}

// addressMembers are the request members a test may ask for.
var addressMembers = map[string]bool{"method": true, "originalUrl": true, "url": true, "path": true}

// requestTest reads a condition; nil when no part asks for the request's
// method, address or path parameters in a form that is read.
func (c *shapeCollector) requestTest(n *parse.Node, depth int) *facts.ShapeTest {
	t := c.test(n, depth)
	var known func(t facts.ShapeTest) bool
	known = func(t facts.ShapeTest) bool {
		return t.Name != "" || slices.ContainsFunc(t.Args, known)
	}
	if !known(t) {
		return nil
	}
	return &t
}

func (c *shapeCollector) test(n *parse.Node, depth int) facts.ShapeTest {
	other := facts.ShapeTest{Op: "?"}
	n = shapeUnwrap(n)
	if n == nil || depth > 8 {
		return other
	}
	switch n.Kind {
	case "identifier":
		if v := c.constOf(n); v != nil {
			return c.test(v, depth+1)
		}
		if t, ok := c.address(n, depth); ok && strings.HasPrefix(t.Name, "params.") {
			t.Op = "set"
			return t
		}
	case "member_expression":
		if t, ok := c.address(n, depth); ok && strings.HasPrefix(t.Name, "params.") {
			t.Op = "set"
			return t
		}
	case "unary_expression":
		if hasToken(n, "!") {
			return facts.ShapeTest{Op: "!", Args: []facts.ShapeTest{c.test(n.Fields["argument"], depth+1)}}
		}
	case "binary_expression":
		left, right := n.Fields["left"], n.Fields["right"]
		for _, op := range []string{"&&", "||"} {
			if hasToken(n, op) {
				return facts.ShapeTest{Op: op, Args: []facts.ShapeTest{c.test(left, depth+1), c.test(right, depth+1)}}
			}
		}
		equal, unequal := hasToken(n, "===") || hasToken(n, "=="), hasToken(n, "!==") || hasToken(n, "!=")
		if !equal && !unequal {
			return other
		}
		value, ok := stringValue(right)
		if !ok {
			left = right
			if value, ok = stringValue(n.Fields["left"]); !ok {
				return other
			}
		}
		t, ok := c.address(left, depth)
		if !ok {
			return other
		}
		t.Op, t.Value = "is", value
		if unequal {
			return facts.ShapeTest{Op: "!", Args: []facts.ShapeTest{t}}
		}
		return t
	case "call_expression":
		fn := shapeUnwrap(n.Fields["function"])
		if fn == nil || fn.Kind != "member_expression" || argCount(n.Fields["arguments"]) != 1 {
			return other
		}
		arg := firstChild(n.Fields["arguments"])
		switch text(fn.Fields["property"]) {
		case "startsWith":
			value, ok := stringValue(arg)
			t, found := c.address(fn.Fields["object"], depth)
			if !ok || !found {
				return other
			}
			t.Op, t.Value = "starts", value
			return t
		case "includes":
			// ['GET', 'HEAD'].includes(req.method)
			list := shapeUnwrap(fn.Fields["object"])
			t, found := c.address(arg, depth)
			if list == nil || list.Kind != "array" || !found {
				return other
			}
			out := facts.ShapeTest{Op: "||"}
			for _, ch := range list.Children {
				if ch.Kind == "comment" {
					continue
				}
				value, ok := stringValue(ch)
				if !ok {
					return other
				}
				one := t
				one.Op, one.Value = "is", value
				out.Args = append(out.Args, one)
			}
			return out
		}
	}
	return other
}

// constOf is the initializer of a const of the function, nil for a name
// bound to a parameter path or to anything else.
func (c *shapeCollector) constOf(n *parse.Node) *parse.Node {
	if _, ok := c.origins[n.Text]; ok || c.shadow[n.Text] > 0 {
		return nil
	}
	return c.consts[n.Text]
}

func stringValue(n *parse.Node) (string, bool) {
	n = shapeUnwrap(n)
	if n == nil || n.Kind != "string" || len(n.Text) < 2 || strings.Contains(n.Text, `\`) {
		return "", false
	}
	return n.Text[1 : len(n.Text)-1], true
}

// address reads an expression that is the request's method, address or a
// path parameter, or the address without its query string
// (`req.originalUrl.split('?')[0]`).
func (c *shapeCollector) address(n *parse.Node, depth int) (facts.ShapeTest, bool) {
	n = shapeUnwrap(n)
	if n == nil || depth > 8 {
		return facts.ShapeTest{}, false
	}
	if o, whole, ok := c.rootWhole(n); ok && !whole {
		switch {
		case len(o.path) == 1 && addressMembers[o.path[0]]:
			return facts.ShapeTest{Param: o.param, Name: o.path[0]}, true
		case len(o.path) == 2 && o.path[0] == "params":
			return facts.ShapeTest{Param: o.param, Name: "params." + o.path[1]}, true
		}
		return facts.ShapeTest{}, false
	}
	if n.Kind == "identifier" {
		if v := c.constOf(n); v != nil {
			return c.address(v, depth+1)
		}
	}
	if n.Kind == "subscript_expression" && text(n.Fields["index"]) == "0" {
		call := shapeUnwrap(n.Fields["object"])
		if call == nil || call.Kind != "call_expression" || call.Fields["arguments"] == nil {
			return facts.ShapeTest{}, false
		}
		fn := shapeUnwrap(call.Fields["function"])
		if fn == nil || fn.Kind != "member_expression" || text(fn.Fields["property"]) != "split" {
			return facts.ShapeTest{}, false
		}
		if v, ok := stringValue(firstChild(call.Fields["arguments"])); !ok || v != "?" {
			return facts.ShapeTest{}, false
		}
		t, ok := c.address(fn.Fields["object"], depth+1)
		t.Cut = true
		return t, ok && t.Name != "method"
	}
	return facts.ShapeTest{}, false
}

// testsPath is the 1-based index of the parameter whose `params` a
// condition uses itself, 0 for none.
func (c *shapeCollector) testsPath(n *parse.Node, depth int) int {
	if n == nil || depth > 40 {
		return 0
	}
	if n.Kind == "identifier" || n.Kind == "member_expression" || n.Kind == "subscript_expression" {
		if o, _, ok := c.rootWhole(n); ok {
			if len(o.path) > 0 && o.path[0] == "params" && o.param >= 0 {
				return o.param + 1
			}
			return 0
		}
		if n.Kind == "identifier" {
			// What a call gives for the parameter (a row, a parsed value) is
			// no test of it.
			if v := c.constOf(n); v != nil && !hasAwait(v) && shapeUnwrap(v).Kind != "call_expression" {
				return c.testsPath(v, depth+1)
			}
			return 0
		}
	}
	for _, ch := range n.Children {
		if at := c.testsPath(ch, depth+1); at > 0 {
			return at
		}
	}
	return 0
}

// returnedValues fills Gives and GivesFns: the names and functions in the
// places of a returned value that may be used as one, through object
// literals, lists, conditions and the function's own consts.
func returnedValues(body *parse.Node, c *shapeCollector, f *facts.ShapeFunction) {
	known := map[int]bool{f.ReturnFn: true}
	for _, at := range f.ReturnFns {
		known[at] = true
	}
	for _, at := range f.ReturnMembers {
		known[at] = true
	}
	own := map[string]bool{}
	for _, p := range f.Params {
		own[p.Name] = true
	}
	var value func(n *parse.Node, depth int)
	value = func(n *parse.Node, depth int) {
		n = shapeUnwrap(n)
		if n == nil || depth > 6 {
			return
		}
		switch n.Kind {
		case "identifier", "shorthand_property_identifier":
			if n.Text == "undefined" || own[n.Text] {
				return
			}
			if v := c.consts[n.Text]; v != nil {
				value(v, depth+1)
				return
			}
			if at := innerFunction(body, &parse.Node{Kind: "identifier", Text: n.Text}, c); at != 0 {
				if !known[at] {
					known[at] = true
					f.GivesFns = append(f.GivesFns, at)
				}
				return
			}
			if c.count[n.Text] == 0 && !slices.Contains(f.Gives, n.Text) {
				f.Gives = append(f.Gives, n.Text)
			}
		case "arrow_function", "function_expression", "method_definition":
			if at := int(n.Start); !known[at] {
				known[at] = true
				f.GivesFns = append(f.GivesFns, at)
			}
		case "object", "array", "spread_element":
			for _, ch := range n.Children {
				if ch.Kind == "pair" {
					ch = ch.Fields["value"]
				}
				value(ch, depth+1)
			}
		case "ternary_expression":
			value(n.Fields["consequence"], depth+1)
			value(n.Fields["alternative"], depth+1)
		case "binary_expression":
			if hasToken(n, "||") || hasToken(n, "&&") || hasToken(n, "??") {
				value(n.Fields["left"], depth+1)
				value(n.Fields["right"], depth+1)
			}
		}
	}
	if body.Kind != "statement_block" {
		value(body, 0)
		return
	}
	var walk func(n *parse.Node)
	walk = func(n *parse.Node) {
		if n == nil || shapeFunctionKinds[n.Kind] {
			return
		}
		if n.Kind == "return_statement" {
			value(firstChild(n), 0)
			return
		}
		for _, ch := range n.Children {
			walk(ch)
		}
	}
	walk(body)
}
