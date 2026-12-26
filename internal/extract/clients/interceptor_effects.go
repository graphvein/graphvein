package clients

import (
	"slices"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/parse"
)

// Request interceptors read from the syntax tree (rows IW-1 to IW-4, IW-6
// and IW-U of docs/extract/clients.md, "Page addresses, build constants,
// class fields and interceptor writes (T137)"). The textual audit of row
// WO-R3 admits an interceptor only when it can change nothing but headers.
// One it refuses is read here statement by statement over a closed list of
// forms; what it does to a request's address becomes a list of effects, each
// with the conditions on the address it stands under, and is applied to
// every call of the object. A form outside the list leaves the refusal.

// addressEffect is one write of the address.
type addressEffect struct {
	// kind is "prefix" (`p.url = C + p.url`), "default" (`p.baseURL =
	// p.baseURL || E`), "base" (`p.baseURL = E`) or "opaque".
	kind string
	// tests are the conditions the write stands under, all of them needed.
	tests []addressTest
	// value is C or E, read in file; keepEmpty marks a default by `??`.
	value     expr
	file      string
	keepEmpty bool
}

// interceptorReader reads one interceptor function.
type interceptorReader struct {
	r    *resolver
	file string
	// config are the names that hold the config, address those that hold
	// its url as a string, queried those that hold the url with a query
	// behind it, tested those that hold the outcome of tests on the url.
	config map[string]bool
	// The numbers are those of the writes read before the name was bound:
	// the name holds the address as it was then.
	address, queried map[string]int
	// asked says that a query stands behind the address by now, and unasked
	// are the names bound to it before.
	asked   bool
	unasked map[string]bool
	tested  map[string][]addressTest
	// locals are the names the function binds.
	locals map[string]bool
	// resolve is the resolving function of `new Promise(…)`.
	resolve string
	effects []addressEffect
	steps   int
	// copied are the config names a copy was taken of: they are neither
	// written nor returned afterwards. helper marks a function the
	// interceptor hands the config to.
	copied map[string]bool
	helper bool
}

func newInterceptorReader(r *resolver, file, config string) *interceptorReader {
	return &interceptorReader{r: r, file: file, config: map[string]bool{config: true}, address: map[string]int{}, queried: map[string]int{}, unasked: map[string]bool{}, tested: map[string][]addressTest{}, locals: map[string]bool{}, copied: map[string]bool{}}
}

// interceptorEffects reads the interceptor registered at offset at (the
// `interceptors` name) of a file; ok is false when a form is not read. The
// text is the key of the one axios object it is certainly registered on: the
// module's top level does it, on a receiver the resolver reads as that object.
// It is empty when the registration may not run, or the receiver may be
// another object.
func (r *resolver) interceptorEffects(file string, at int) ([]addressEffect, string, bool) {
	key := file + ":" + strconv.Itoa(at)
	old, ok := r.interceptors[key]
	if !ok {
		if r.interceptors == nil {
			r.interceptors = map[string]interceptorReading{}
		}
		if len(r.interceptors) < maxInterceptors {
			old.effects, old.object, old.ok = r.readInterceptor(file, at)
		}
		r.interceptors[key] = old
	}
	return old.effects, old.object, old.ok
}

// maxInterceptors bounds the interceptors read from trees in one link: a
// program registers a handful, a generated file may name thousands.
const maxInterceptors = 200

// maxTreeBytes bounds the text whose trees are loaded to read interceptors
// and the functions they name.
const maxTreeBytes = 24 << 20

// interceptorReading is what interceptorEffects returned for one place.
type interceptorReading struct {
	effects []addressEffect
	object  string
	ok      bool
}

func (r *resolver) readInterceptor(file string, at int) ([]addressEffect, string, bool) {
	t := r.tree(file)
	if t == nil || t.broken {
		return nil, "", false
	}
	n := t.names[at]
	for i := 0; i < 3; i++ {
		if n = t.parents[n]; n == nil || n.Kind != "member_expression" {
			return nil, "", false
		}
	}
	call := t.parents[n]
	if call == nil || call.Kind != "call_expression" || call.Fields["function"] != n || text(n.Fields["property"]) != "use" || text(n.Fields["object"].Fields["property"]) != "request" {
		return nil, "", false
	}
	args := arguments(call)
	if len(args) == 0 || len(args) > 2 || len(args) == 2 && !onlyRejects(args[1]) {
		return nil, "", false
	}
	fn, defined := unwrapped(args[0]), file
	if fn.Kind == "identifier" {
		if fn, defined = r.functionNode(file, fn.Text); fn == nil {
			return nil, "", false
		}
	}
	p, ok := onlyParameter(fn)
	if !ok {
		return nil, "", false
	}
	x := newInterceptorReader(r, defined, p)
	object := ""
	if s := t.parents[call]; s != nil && s.Kind == "expression_statement" && t.parents[s] != nil && t.parents[s].Kind == "program" {
		if v := r.resolve(file, 0, typescript.URLExpression(n.Fields["object"].Fields["object"].Fields["object"]), 0, nil); isAxios(v) {
			object = objectKey(v)
		}
	}
	body := fn.Fields["body"]
	switch {
	case body == nil:
		return nil, "", false
	case body.Kind != "statement_block":
		return nil, object, x.returned(body)
	}
	ends, ok := x.block(body, nil)
	if !ok || !ends {
		return nil, "", false
	}
	return x.effects, object, true
}

// tree is the syntax tree of a parsed file.
func (r *resolver) tree(file string) *syntax {
	if _, ok := r.sources[file]; !ok || r.unparsed[file] || !auditedJS(file) {
		return nil
	}
	s := r.source(file)
	if r.syntax.file != file {
		// A tree is built again each time another file was read between.
		if r.treeBytes += len(s.src); r.treeBytes > maxTreeBytes {
			return nil
		}
	}
	r.syntax.load(file, s.src, s.text())
	return r.syntax.tree
}

func text(n *parse.Node) string {
	if n == nil {
		return ""
	}
	return n.Text
}

func arguments(call *parse.Node) []*parse.Node {
	return uncommented(call.Fields["arguments"])
}

func uncommented(n *parse.Node) []*parse.Node {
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

func functionKind(n *parse.Node) bool {
	return n != nil && (n.Kind == "arrow_function" || n.Kind == "function_expression" || n.Kind == "function_declaration")
}

// onlyParameter is the name of a function's one plain parameter.
func onlyParameter(fn *parse.Node) (string, bool) {
	if !functionKind(fn) {
		return "", false
	}
	if p := fn.Fields["parameter"]; p != nil {
		return p.Text, p.Kind == "identifier"
	}
	ps := uncommented(fn.Fields["parameters"])
	if len(ps) != 1 {
		return "", false
	}
	p := ps[0]
	if p.Kind == "required_parameter" && p.Fields["value"] == nil {
		p = p.Fields["pattern"]
	}
	return text(p), p != nil && p.Kind == "identifier"
}

// functionNode is the one function a file binds to a name, or the one a
// scanned module it imports the name from does.
func (r *resolver) functionNode(file, name string) (*parse.Node, string) {
	key := [2]string{file, name}
	old, ok := r.functionNodes[key]
	if !ok {
		if r.functionNodes == nil {
			r.functionNodes = map[[2]string]definedFunction{}
		}
		// Finding a name takes a walk over the file's names.
		if r.treeBytes += len(r.source(file).src); r.treeBytes <= maxTreeBytes {
			old.node, old.file = r.findFunctionNode(file, name)
		}
		r.functionNodes[key] = old
	}
	return old.node, old.file
}

// definedFunction is what functionNode returned for one name.
type definedFunction struct {
	node *parse.Node
	file string
}

func (r *resolver) findFunctionNode(file, name string) (*parse.Node, string) {
	t := r.tree(file)
	if t == nil {
		return nil, ""
	}
	src := r.source(file).src
	c := r.source(file).text()
	if importBound(c, name, r.texts) {
		var b typescript.ExportBinding
		for _, st := range r.texts.importsOf(c.code, src) {
			if exported, ok := st.bindings[name]; ok && !st.reexport && !st.typeOnly && exported != "*" {
				b = r.modules.ImportBinding(file, st.spec, exported, "")
			}
		}
		if b.External || b.Ambiguous || b.Namespace || b.File == "" || b.File == file || !onlyImported(c, src, name, r.texts) {
			return nil, ""
		}
		file, name = b.File, b.Name
		if t = r.tree(file); t == nil || t.broken {
			return nil, ""
		}
	}
	var found *parse.Node
	bindings := 0
	for _, n := range t.names {
		if n.Text != name || n.Kind != "identifier" {
			continue
		}
		p := t.parents[n]
		switch {
		case p.Kind == "function_declaration" && p.Fields["name"] == n:
			found = p
			bindings++
		case p.Kind == "variable_declarator" && p.Fields["name"] == n:
			bindings++
			if v := unwrapped(p.Fields["value"]); functionKind(v) && t.parents[p] != nil && slices.Contains(t.parents[p].Tokens, "const") {
				found = v
			}
		case t.written(n), p.Kind == "required_parameter", p.Kind == "optional_parameter", p.Kind == "formal_parameters", p.Kind == "rest_pattern", p.Kind == "catch_clause",
			p.Kind == "arrow_function" && p.Fields["parameter"] == n:
			bindings += 2
		}
	}
	if bindings != 1 {
		return nil, ""
	}
	return found, file
}

// onlyRejects reports a handler that sends no other request: absent, or a
// function whose every return is a rejection or its own parameter, the error
// itself, and whose end is one. It runs only when another interceptor failed.
func onlyRejects(n *parse.Node) bool {
	n = unwrapped(n)
	if n.Kind == "null" || n.Kind == "undefined" || n.Kind == "identifier" && n.Text == "undefined" {
		return true
	}
	if !functionKind(n) {
		return false
	}
	own, _ := onlyParameter(n)
	rejection := func(e *parse.Node) bool {
		e = unwrapped(e)
		return e != nil && e.Kind == "identifier" && e.Text == own || e != nil && e.Kind == "call_expression" && compactText(text(e.Fields["function"])) == "Promise.reject"
	}
	body := n.Fields["body"]
	if body == nil || body.Kind != "statement_block" {
		return rejection(body)
	}
	ok := true
	var visit func(*parse.Node)
	visit = func(n *parse.Node) {
		if functionKind(n) || n.Kind == "method_definition" {
			return
		}
		if n.Kind == "return_statement" {
			list := uncommented(n)
			ok = ok && len(list) == 1 && rejection(list[0])
		}
		for _, c := range n.Children {
			visit(c)
		}
	}
	visit(body)
	list := uncommented(body)
	return ok && len(list) > 0 && (list[len(list)-1].Kind == "return_statement" || list[len(list)-1].Kind == "throw_statement")
}

func with(tests []addressTest, more ...addressTest) []addressTest {
	return append(slices.Clone(tests), more...)
}

// block reads the statements of a block under conditions. ends reports that
// every way through it leaves the function.
func (x *interceptorReader) block(b *parse.Node, conditions []addressTest) (ends, ok bool) {
	for _, s := range uncommented(b) {
		if ends {
			// Code after a return does not run.
			return true, true
		}
		var added []addressTest
		ends, added, ok = x.statement(s, conditions)
		if !ok {
			return false, false
		}
		conditions = with(conditions, added...)
	}
	return ends, true
}

// statement reads one statement: whether it leaves the function, and the
// conditions that hold after it.
func (x *interceptorReader) statement(s *parse.Node, conditions []addressTest) (bool, []addressTest, bool) {
	if x.steps++; x.steps > 2000 {
		return false, nil, false
	}
	unsure := with(conditions, addressTest{kind: "unknown"})
	switch s.Kind {
	case "comment", "empty_statement", "debugger_statement":
		return false, nil, true
	case "statement_block":
		ends, ok := x.block(s, conditions)
		return ends, nil, ok
	case "return_statement":
		list := uncommented(s)
		if x.helper && len(list) == 0 {
			return true, nil, true
		}
		return true, nil, len(list) == 1 && x.returned(list[0])
	case "throw_statement":
		return true, nil, x.inertAll(s)
	case "lexical_declaration", "variable_declaration":
		for _, d := range uncommented(s) {
			if d.Kind != "variable_declarator" || !x.declare(d, slices.Contains(s.Tokens, "const"), conditions) {
				return false, nil, false
			}
		}
		return false, nil, true
	case "expression_statement":
		list := uncommented(s)
		if len(list) != 1 {
			return false, nil, false
		}
		return false, nil, x.effect(list[0], conditions)
	case "if_statement":
		condition := s.Fields["condition"]
		tests, single, ok := x.condition(condition)
		if !ok {
			return false, nil, false
		}
		thenEnds, _, ok := x.branch(s.Fields["consequence"], with(conditions, tests...))
		if !ok {
			return false, nil, false
		}
		otherwise := []addressTest{{kind: "unknown"}}
		if single {
			otherwise = []addressTest{tests[0]}
			otherwise[0].negated = !otherwise[0].negated
		}
		elseEnds := false
		if alternative := s.Fields["alternative"]; alternative != nil {
			if elseEnds, _, ok = x.branch(alternative, with(conditions, otherwise...)); !ok {
				return false, nil, false
			}
		}
		switch {
		case thenEnds && elseEnds:
			return true, nil, true
		case thenEnds:
			return false, otherwise, true
		case elseEnds:
			return false, tests, true
		}
		return false, nil, true
	case "try_statement":
		// An error may leave any statement of the block.
		ends, ok := x.block(s.Fields["body"], unsure)
		if !ok {
			return false, nil, false
		}
		handled := true
		if h := s.Fields["handler"]; h != nil {
			if p := h.Fields["parameter"]; p != nil && !x.bindLocals(p) {
				return false, nil, false
			}
			if handled, ok = x.block(h.Fields["body"], unsure); !ok {
				return false, nil, false
			}
		}
		if f := s.Fields["finalizer"]; f != nil {
			body := f.Fields["body"]
			if body == nil {
				return false, nil, false
			}
			if _, ok := x.block(body, unsure); !ok {
				return false, nil, false
			}
		}
		return ends && handled, []addressTest{{kind: "unknown"}}, true
	case "for_in_statement", "for_statement", "while_statement":
		for _, c := range uncommented(s) {
			if c == s.Fields["body"] {
				if _, _, ok := x.branch(c, unsure); !ok {
					return false, nil, false
				}
				continue
			}
			if c == s.Fields["left"] {
				if !x.bindLocals(c) {
					return false, nil, false
				}
				continue
			}
			if !x.inert(c) {
				return false, nil, false
			}
		}
		return false, []addressTest{{kind: "unknown"}}, true
	}
	return false, nil, false
}

func (x *interceptorReader) branch(n *parse.Node, conditions []addressTest) (bool, []addressTest, bool) {
	if n == nil {
		return false, nil, false
	}
	if n.Kind == "else_clause" {
		list := uncommented(n)
		if len(list) != 1 {
			return false, nil, false
		}
		n = list[0]
	}
	return x.statement(n, conditions)
}

// bindLocals records the names a pattern binds; false when one of them is
// a name the reader follows.
func (x *interceptorReader) bindLocals(n *parse.Node) bool {
	if n.Kind == "identifier" || n.Kind == "shorthand_property_identifier_pattern" {
		if x.follows(n.Text) {
			return false
		}
		x.locals[n.Text] = true
		return true
	}
	if n.Kind == "property_identifier" {
		return true
	}
	if n.Kind == "assignment_pattern" || n.Kind == "object_assignment_pattern" {
		return x.bindLocals(n.Fields["left"]) && x.inert(n.Fields["right"])
	}
	for _, c := range uncommented(n) {
		if !x.bindLocals(c) {
			return false
		}
	}
	return true
}

func (x *interceptorReader) follows(name string) bool {
	_, address := x.address[name]
	_, queried := x.queried[name]
	return x.config[name] || address || queried || x.tested[name] != nil || name == x.resolve
}

func (x *interceptorReader) declare(d *parse.Node, constant bool, conditions []addressTest) bool {
	name, value := d.Fields["name"], unwrapped(d.Fields["value"])
	if name == nil {
		return false
	}
	if name.Kind != "identifier" {
		return value != nil && x.inert(value) && x.bindLocals(name)
	}
	if x.follows(name.Text) {
		return false
	}
	x.locals[name.Text] = true
	switch {
	case value == nil:
		return !constant
	case value.Kind == "identifier" && x.config[value.Text]:
		x.config[name.Text] = constant
		return constant
	case constant && value.Kind == "object" && x.returned(value):
		// A copy: from here on it is the config.
		for c := range x.config {
			x.copied[c] = true
		}
		x.config[name.Text] = true
		return true
	case x.isAddress(value):
		if constant {
			x.address[name.Text], x.unasked[name.Text] = len(x.effects), !x.asked
		}
		return true
	case x.addsQuery(value):
		x.queried[name.Text] = len(x.effects)
		return true
	}
	if !x.inert(value) {
		return false
	}
	if constant {
		if tests, _, ok := x.condition(value); ok && slices.ContainsFunc(tests, func(t addressTest) bool { return t.kind != "unknown" }) {
			x.tested[name.Text] = tests
		}
	}
	return true
}

// configMember reads `p.K`: K, for a config name p.
func (x *interceptorReader) configMember(n *parse.Node) (string, bool) {
	n = unwrapped(n)
	if n == nil || n.Kind != "member_expression" {
		return "", false
	}
	o := unwrapped(n.Fields["object"])
	if o == nil || o.Kind != "identifier" || !x.config[o.Text] {
		return "", false
	}
	return text(n.Fields["property"]), true
}

// addressAt reads `p.url`, a name that holds it, or either with an empty
// text for a missing address: the number of writes read before the address
// was as it is there.
func (x *interceptorReader) addressAt(n *parse.Node) (int, bool) {
	n = unwrapped(n)
	if n == nil {
		return 0, false
	}
	if n.Kind == "binary_expression" {
		if op := operator(n); op != "||" && op != "??" || !emptyText(n.Fields["right"]) {
			return 0, false
		}
		return x.addressAt(n.Fields["left"])
	}
	if n.Kind == "identifier" {
		at, ok := x.address[n.Text]
		return at, ok
	}
	key, ok := x.configMember(n)
	return len(x.effects), ok && key == "url"
}

// isAddress reports an expression that is the address as it is now: a name
// bound to it before a write is another text.
func (x *interceptorReader) isAddress(n *parse.Node) bool {
	at, ok := x.addressAt(n)
	return ok && !x.writtenSince(at)
}

// writtenSince reports a write of `p.url` after the first at writes.
func (x *interceptorReader) writtenSince(at int) bool {
	return slices.ContainsFunc(x.effects[at:], func(e addressEffect) bool { return e.kind == "prefix" || e.kind == "opaque" })
}

func emptyText(n *parse.Node) bool {
	n = unwrapped(n)
	return n != nil && (n.Text == "''" || n.Text == `""` || n.Text == "``")
}

// flat lists the operands of a concatenation or a template, in order; the
// written parts of a template are nodes of kind "written".
func flat(n *parse.Node) []*parse.Node {
	n = unwrapped(n)
	if n == nil {
		return nil
	}
	switch {
	case n.Kind == "binary_expression" && operator(n) == "+":
		return append(flat(n.Fields["left"]), flat(n.Fields["right"])...)
	case n.Kind == "template_string":
		var out []*parse.Node
		start := n.Start + 1
		written := func(end uint32) {
			if end > start {
				out = append(out, &parse.Node{Kind: "written", Text: n.Text[start-n.Start : end-n.Start], Start: start, End: end})
			}
		}
		for _, c := range n.Children {
			if c.Kind != "template_substitution" {
				continue
			}
			written(c.Start)
			start = c.End
			if list := uncommented(c); len(list) == 1 {
				out = append(out, flat(list[0])...)
			}
		}
		written(n.End - 1)
		return out
	}
	return []*parse.Node{n}
}

// writtenText is the text of a written part or a string literal.
func writtenText(n *parse.Node) (string, bool) {
	if n.Kind == "written" {
		return n.Text, !strings.Contains(n.Text, `\`)
	}
	if n.Kind == "string" && len(n.Text) >= 2 {
		return n.Text[1 : len(n.Text)-1], !strings.Contains(n.Text, `\`)
	}
	return "", false
}

// isQueried reports a name that holds the address as it is now with a query
// behind it.
func (x *interceptorReader) isQueried(name string) bool {
	at, ok := x.queried[name]
	return ok && !x.writtenSince(at)
}

// addsQuery reports the address followed by a query: text that starts with
// `?`, or a separator chosen by whether the address has one.
func (x *interceptorReader) addsQuery(n *parse.Node) bool {
	parts := flat(n)
	if len(parts) < 2 {
		u := unwrapped(n)
		if u != nil && u.Kind == "identifier" && x.isQueried(u.Text) {
			return true
		}
		// `u.slice(0, -1)` of an address with a query cuts its last
		// character, at most the `?`.
		if u != nil && u.Kind == "call_expression" && len(arguments(u)) == 2 && arguments(u)[0].Text == "0" && arguments(u)[1].Text == "-1" {
			callee := u.Fields["function"]
			return callee != nil && callee.Kind == "member_expression" && text(callee.Fields["property"]) == "slice" && callee.Fields["object"].Kind == "identifier" && x.isQueried(callee.Fields["object"].Text)
		}
		return false
	}
	if first := unwrapped(parts[0]); first.Kind == "identifier" && x.isQueried(first.Text) {
		return x.inertList(parts[1:])
	}
	if !x.isAddress(parts[0]) || !x.inertList(parts[1:]) {
		return false
	}
	if s, ok := writtenText(parts[1]); ok {
		return strings.HasPrefix(s, "?")
	}
	return x.separator(parts[1])
}

// separator reports `u.includes('?') ? '&' : '?'`.
func (x *interceptorReader) separator(n *parse.Node) bool {
	n = unwrapped(n)
	if n == nil || n.Kind != "ternary_expression" {
		return false
	}
	// The separator is chosen by the query itself.
	asked := x.asked
	x.asked = false
	tests, single, ok := x.condition(n.Fields["condition"])
	x.asked = asked
	if !ok || !single || tests[0].kind != "includes" || tests[0].text != "?" {
		return false
	}
	yes, no := unwrapped(n.Fields["consequence"]), unwrapped(n.Fields["alternative"])
	if tests[0].negated {
		yes, no = no, yes
	}
	a, okA := writtenText(yes)
	b, okB := writtenText(no)
	return okA && okB && strings.HasPrefix(a, "&") && strings.HasPrefix(b, "?")
}

func (x *interceptorReader) inertList(list []*parse.Node) bool {
	for _, n := range list {
		if n.Kind != "written" && !x.inert(n) {
			return false
		}
	}
	return true
}

func (x *interceptorReader) inertAll(n *parse.Node) bool {
	return x.inertList(uncommented(n))
}

// condition reads a condition: tests that all hold when it does (single:
// it is exactly one of them). ok is false when it is not inert.
func (x *interceptorReader) condition(n *parse.Node) ([]addressTest, bool, bool) {
	unknown := []addressTest{{kind: "unknown"}}
	n = unwrapped(n)
	if n == nil || !x.inert(n) {
		return nil, false, false
	}
	switch n.Kind {
	case "binary_expression":
		if operator(n) == "&&" {
			a, _, okA := x.condition(n.Fields["left"])
			b, _, okB := x.condition(n.Fields["right"])
			return append(a, b...), false, okA && okB
		}
	case "unary_expression":
		if len(n.Tokens) > 0 && n.Tokens[0] == "!" || operator(n) == "!" {
			argument := unwrapped(n.Fields["argument"])
			if key, ok := x.configMember(argument); ok && key == "baseURL" {
				return []addressTest{{kind: "nobase"}}, true, true
			}
			tests, single, ok := x.condition(argument)
			if ok && single {
				tests = slices.Clone(tests)
				tests[0].negated = !tests[0].negated
				return tests, true, true
			}
			return unknown, false, ok
		}
	case "identifier":
		if tests := x.tested[n.Text]; tests != nil {
			return slices.Clone(tests), len(tests) == 1, true
		}
	case "call_expression":
		callee, args := n.Fields["function"], arguments(n)
		if callee == nil || callee.Kind != "member_expression" || len(args) != 1 {
			break
		}
		object, method, argument := unwrapped(callee.Fields["object"]), text(callee.Fields["property"]), unwrapped(args[0])
		if at, ok := x.addressAt(argument); ok && method == "test" && object.Kind == "regex" {
			return x.beforeQuery(argument, regexTest(object, at)), true, true
		}
		at, ok := x.addressAt(object)
		if !ok {
			break
		}
		if method == "match" && argument.Kind == "regex" {
			return x.beforeQuery(object, regexTest(argument, at)), true, true
		}
		kind := map[string]string{"includes": "includes", "startsWith": "starts", "endsWith": "ends"}[method]
		if s, ok := writtenText(argument); ok && kind != "" {
			return x.beforeQuery(object, []addressTest{{kind: kind, text: s, at: at}}), true, true
		}
	}
	return unknown, false, true
}

// beforeQuery leaves a condition on the address undecided once a query stands
// behind it, which the address read here does not hold; only its start is the
// same.
func (x *interceptorReader) beforeQuery(n *parse.Node, tests []addressTest) []addressTest {
	n = unwrapped(n)
	if !x.asked || n.Kind == "identifier" && x.unasked[n.Text] || tests[0].kind == "starts" && !strings.Contains(tests[0].text, "?") {
		return tests
	}
	return []addressTest{{kind: "unknown"}}
}

func regexTest(n *parse.Node, at int) []addressTest {
	end := strings.LastIndexByte(n.Text, '/')
	if end < 1 {
		return []addressTest{{kind: "unknown"}}
	}
	return []addressTest{{kind: "match", text: n.Text[1:end], flags: n.Text[end+1:], at: at}}
}

// effect reads an expression statement.
func (x *interceptorReader) effect(n *parse.Node, conditions []addressTest) bool {
	n = unwrapped(n)
	switch n.Kind {
	case "assignment_expression", "augmented_assignment_expression":
		return x.write(n, conditions)
	case "await_expression":
		if list := uncommented(n); len(list) == 1 && x.handsOn(unwrapped(list[0])) {
			return true
		}
	case "call_expression":
		if x.handsOn(n) {
			return true
		}
		if callee := n.Fields["function"]; x.resolve != "" && callee != nil && callee.Kind == "identifier" && callee.Text == x.resolve {
			args := arguments(n)
			return len(args) == 1 && x.returned(args[0])
		}
	case "unary_expression":
		if len(n.Tokens) > 0 && n.Tokens[0] == "delete" {
			if key, ok := x.configMember(n.Fields["argument"]); ok {
				return keyKeepsURL(key) || key == "params"
			}
		}
	}
	return x.inert(n)
}

// handsOn reads the statement `f(…, p, …)` whose f is one function of the
// file or of a module it imports it from, and which leaves the address
// alone (one level).
func (x *interceptorReader) handsOn(n *parse.Node) bool {
	callee := n.Fields["function"]
	if x.helper || n.Kind != "call_expression" || callee == nil || callee.Kind != "identifier" || x.locals[callee.Text] {
		return false
	}
	at := -1
	for i, a := range arguments(n) {
		if u := unwrapped(a); u.Kind == "identifier" && x.config[u.Text] && at < 0 {
			at = i
		} else if !x.inert(a) {
			return false
		}
	}
	if at < 0 {
		return false
	}
	fn, file := x.r.functionNode(x.file, callee.Text)
	if fn == nil || fn.Fields["body"] == nil || fn.Fields["body"].Kind != "statement_block" {
		return false
	}
	ps := uncommented(fn.Fields["parameters"])
	if at >= len(ps) {
		return false
	}
	p := ps[at]
	if p.Kind == "required_parameter" || p.Kind == "optional_parameter" {
		p = p.Fields["pattern"]
	}
	if p == nil || p.Kind != "identifier" {
		return false
	}
	y := newInterceptorReader(x.r, file, p.Text)
	y.helper = true
	_, ok := y.block(fn.Fields["body"], nil)
	return ok && len(y.effects) == 0
}

// write reads an assignment.
func (x *interceptorReader) write(n *parse.Node, conditions []addressTest) bool {
	left, right := unwrapped(n.Fields["left"]), n.Fields["right"]
	op := "="
	if n.Kind == "augmented_assignment_expression" {
		op = operator(n)
	}
	if left == nil || right == nil {
		return false
	}
	if left.Kind == "identifier" {
		if _, ok := x.queried[left.Text]; ok {
			return x.isQueried(left.Text) && (op == "=" && x.addsQuery(right) || op == "+=" && x.inert(right))
		}
		return !x.follows(left.Text) && x.inert(right)
	}
	if left.Kind != "member_expression" && left.Kind != "subscript_expression" {
		// A pattern writes what it names.
		return !x.mentions(left) && x.inert(right)
	}
	// The key of the config the target is, or is below.
	root, direct := left, true
	for {
		if key, ok := x.configMember(root); ok {
			if x.copied[unwrapped(root.Fields["object"]).Text] {
				return false
			}
			return x.writeKey(key, op, direct, right, conditions)
		}
		if root.Kind != "member_expression" && root.Kind != "subscript_expression" {
			break
		}
		if root.Kind == "subscript_expression" && !x.inert(root.Fields["index"]) {
			return false
		}
		root, direct = unwrapped(root.Fields["object"]), false
	}
	return x.inert(left) && x.inert(right)
}

func (x *interceptorReader) writeKey(key, op string, direct bool, right *parse.Node, conditions []addressTest) bool {
	if keyKeepsURL(key) {
		return x.inert(right)
	}
	if key == "params" {
		// Row IW-1: params become the query of the address.
		pageTag("IW-1")
		return x.inert(right)
	}
	if !direct || !x.inert(right) {
		return false
	}
	add := func(e addressEffect) bool {
		e.tests, e.file = conditions, x.file
		if e.value.Kind != "" && x.usesLocals(right, e.kind == "prefix") {
			if e.kind == "prefix" {
				e = addressEffect{kind: "opaque", tests: conditions}
			} else {
				e.value = expr{Kind: "dynamic", Text: e.value.Text}
			}
		}
		x.effects = append(x.effects, e)
		return true
	}
	switch key {
	case "url":
		if op == "=" && (x.isAddress(right) || x.addsQuery(right)) {
			pageTag("IW-1")
			x.asked = x.asked || !x.isAddress(right)
			return true
		}
		if op == "+=" {
			if parts := flat(right); len(parts) > 0 {
				if s, ok := writtenText(parts[0]); ok && strings.HasPrefix(s, "?") || x.separator(parts[0]) {
					pageTag("IW-1")
					x.asked = true
					return true
				}
			}
		}
		if parts := flat(right); op == "=" && len(parts) > 1 && x.isAddress(parts[len(parts)-1]) {
			// Row IW-4: text before the address.
			lead := parts[:len(parts)-1]
			value := expr{Kind: "template_string", Text: right.Text}
			for _, p := range lead {
				if p.Kind == "written" {
					s, ok := writtenText(p)
					if !ok {
						return add(addressEffect{kind: "opaque"})
					}
					value.SetParts(append(value.Parts(), expr{Kind: "literal", Name: s, Text: p.Text}))
					continue
				}
				if x.mentions(p) {
					return add(addressEffect{kind: "opaque"})
				}
				value.SetParts(append(value.Parts(), typescript.URLExpression(p)))
			}
			return add(addressEffect{kind: "prefix", value: value})
		}
		return add(addressEffect{kind: "opaque"})
	case "baseURL":
		e := addressEffect{kind: "base", value: typescript.URLExpression(right)}
		v := unwrapped(right)
		switch {
		case op == "||=" || op == "??=":
			e.kind, e.keepEmpty = "default", op == "??="
		case op != "=":
			e = addressEffect{kind: "opaque"}
		case v.Kind == "binary_expression" && (operator(v) == "||" || operator(v) == "??"):
			if k, ok := x.configMember(v.Fields["left"]); ok && k == "baseURL" {
				right = v.Fields["right"]
				e = addressEffect{kind: "default", value: typescript.URLExpression(right), keepEmpty: operator(v) == "??"}
			}
		case len(conditions) > 0 && conditions[len(conditions)-1] == addressTest{kind: "nobase"}:
			e.kind = "default"
			conditions = conditions[:len(conditions)-1]
		}
		if e.kind != "opaque" && x.mentions(right) {
			e = addressEffect{kind: "opaque"}
		}
		return add(e)
	}
	return add(addressEffect{kind: "opaque"})
}

// mentions reports an expression that reads the config.
func (x *interceptorReader) mentions(n *parse.Node) bool {
	if n.Kind == "identifier" && x.follows(n.Text) {
		return true
	}
	return slices.ContainsFunc(n.Children, x.mentions)
}

// usesLocals reports an expression that reads a name the function binds.
// With prefix, a name that holds the address is the end of the text and no
// part of what is written before it.
func (x *interceptorReader) usesLocals(n *parse.Node, prefix bool) bool {
	if n.Kind == "identifier" && x.locals[n.Text] {
		_, address := x.address[n.Text]
		return !prefix || !address
	}
	return slices.ContainsFunc(n.Children, func(c *parse.Node) bool { return x.usesLocals(c, prefix) })
}

// returned reads what the interceptor hands back: the config, a copy of it
// that changes only keys that keep the address, a promise of either, or a
// rejection.
func (x *interceptorReader) returned(n *parse.Node) bool {
	n = unwrapped(n)
	if n == nil {
		return false
	}
	if x.helper {
		// What a helper returns is not used.
		return x.inert(n)
	}
	switch n.Kind {
	case "identifier":
		return x.config[n.Text] && !x.copied[n.Text]
	case "object":
		for i, c := range uncommented(n) {
			switch {
			case c.Kind == "spread_element":
				list := uncommented(c)
				if i != 0 || len(list) != 1 || list[0].Kind != "identifier" || !x.config[list[0].Text] || x.copied[list[0].Text] {
					return false
				}
			case i == 0:
				return false
			case c.Kind == "pair":
				k := c.Fields["key"]
				if k == nil || k.Kind != "property_identifier" || !keyKeepsURL(k.Text) && k.Text != "params" || !x.inert(c.Fields["value"]) {
					return false
				}
			case c.Kind == "shorthand_property_identifier":
				if !keyKeepsURL(c.Text) && c.Text != "params" || x.follows(c.Text) {
					return false
				}
			default:
				return false
			}
		}
		return len(uncommented(n)) > 0
	case "call_expression":
		callee, args := compactText(text(n.Fields["function"])), arguments(n)
		if callee == "Promise.resolve" {
			return len(args) == 1 && x.returned(args[0])
		}
		return callee == "Promise.reject" && x.inertList(args)
	case "new_expression":
		// Row IW-6: `new Promise((resolve) => { … resolve(p) … })`.
		args := arguments(n)
		if text(n.Fields["constructor"]) != "Promise" || len(args) != 1 || x.resolve != "" {
			return false
		}
		fn := unwrapped(args[0])
		if !functionKind(fn) {
			return false
		}
		var names []*parse.Node
		if p := fn.Fields["parameter"]; p != nil {
			names = []*parse.Node{p}
		} else {
			for _, p := range uncommented(fn.Fields["parameters"]) {
				if p.Kind == "required_parameter" {
					p = p.Fields["pattern"]
				}
				names = append(names, p)
			}
		}
		for i, p := range names {
			if p == nil || p.Kind != "identifier" || x.follows(p.Text) || i > 1 {
				return false
			}
		}
		if len(names) == 0 {
			return false
		}
		pageTag("IW-6")
		x.resolve = names[0].Text
		ok := x.nested(fn)
		x.resolve = ""
		return ok
	}
	return false
}

// nested reads a function inside the interceptor: it may run at any time,
// or never.
func (x *interceptorReader) nested(fn *parse.Node) bool {
	body := fn.Fields["body"]
	if body == nil {
		return false
	}
	if body.Kind != "statement_block" {
		return x.effect(body, []addressTest{{kind: "unknown"}})
	}
	for _, s := range uncommented(body) {
		if s.Kind == "return_statement" {
			if !x.inertAll(s) {
				return false
			}
			continue
		}
		if _, _, ok := x.statement(s, []addressTest{{kind: "unknown"}}); !ok {
			return false
		}
	}
	return true
}

// inert reports an expression that cannot change the config or hand it to
// other code: the config stands in it only as a member read whose value is a
// text or a part that holds no address.
func (x *interceptorReader) inert(n *parse.Node) bool {
	if n == nil {
		return false
	}
	if x.steps++; x.steps > 20000 {
		return false
	}
	switch n.Kind {
	case "identifier", "shorthand_property_identifier":
		return !x.config[n.Text] && (x.resolve == "" || n.Text != x.resolve) && n.Text != "eval" && n.Text != "Function" && n.Text != "arguments"
	case "member_expression":
		if key, ok := x.configMember(n); ok {
			return keyKeepsURL(key) || key == "url" || key == "baseURL" || key == "method" || key == "params"
		}
		return x.inert(n.Fields["object"])
	case "assignment_expression", "augmented_assignment_expression", "update_expression":
		target := n.Fields["left"]
		if target == nil {
			target = n.Fields["argument"]
		}
		if u := unwrapped(target); u == nil || u.Kind == "identifier" && x.follows(u.Text) || x.mentions(u) {
			return false
		}
		return n.Kind == "update_expression" || x.inert(n.Fields["right"])
	case "unary_expression":
		if len(n.Tokens) > 0 && n.Tokens[0] == "delete" {
			return !x.mentions(n)
		}
	case "arrow_function", "function_expression", "function_declaration":
		if !x.mentions(n) {
			return true
		}
		if p := n.Fields["parameter"]; p != nil && !x.bindLocals(p) {
			return false
		}
		for _, p := range uncommented(n.Fields["parameters"]) {
			if p.Kind == "required_parameter" || p.Kind == "optional_parameter" {
				p = p.Fields["pattern"]
			}
			if p == nil || !x.bindLocals(p) {
				return false
			}
		}
		return x.nested(n)
	case "class", "with_statement", "yield_expression":
		return !x.mentions(n)
	}
	for _, c := range n.Children {
		if c.Kind == "comment" || c.Kind == "type_annotation" || c.Kind == "type_arguments" {
			continue
		}
		if !x.inert(c) {
			return false
		}
	}
	return true
}
