package clients

import (
	"context"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/parse"
)

// Where a followed value goes, read from the syntax tree. The text reader
// (follow.go, value_flow.go) decides from the characters around a name, and
// a position it misreads (a list before a block read as a parameter pattern,
// a JSX expression read as an object literal) would be passed over in
// silence. So every occurrence it reads is checked here: sinks lists every
// place the value of the expression goes, over a closed list of node kinds,
// and a sink the text reader did not record is an escape. A kind no case
// names is an escape too (TestValuePositions holds the table).

// sinkKind is one way a value leaves its expression.
type sinkKind string

const (
	sinkName    sinkKind = "name"    // held by the local name
	sinkFactory sinkKind = "factory" // returned by the function bound to name
	sinkHolder  sinkKind = "holder"  // property prop of the literal held by name
	sinkProp    sinkKind = "prop"    // stored as the property name
	sinkArg     sinkKind = "arg"     // argument index (its property prop) of the callee name
	sinkExport  sinkKind = "export"  // the anonymous default export
	sinkSite    sinkKind = "site"    // a `defaults` or `interceptors` member (at name)
	sinkEscape  sinkKind = "escape"  // anything else: reason
)

type sink struct {
	kind   sinkKind
	name   string
	prop   string
	index  int
	reason string
}

// key identifies a sink the text reader records the same way.
func (s sink) key() string {
	return string(s.kind) + ":" + s.name + ":" + s.prop + ":" + strconv.Itoa(s.index)
}

// syntax is the tree of one file, indexed by position.
type syntax struct {
	code    *codeText
	root    *parse.Node
	parents map[*parse.Node]*parse.Node
	names   map[int]*parse.Node
	// byName lists them by text (namesOf).
	byName map[string][]*parse.Node
	// broken marks a file with a syntax error: what the grammar calls text
	// may be code.
	broken bool
}

// syntaxLanguage is the grammar a file's text is read with.
func syntaxLanguage(file string) string {
	switch path.Ext(file) {
	case ".js", ".jsx", ".mjs", ".cjs":
		return "javascript"
	case ".tsx":
		return "tsx"
	}
	return "typescript"
}

// readSyntax parses src (code is its masked text at the same offsets) with
// parser, or with one of its own when nil; nil when it cannot be read.
func readSyntax(parser *parse.Session, file, src string, code *codeText) *syntax {
	reading("parse", src)
	if parser == nil {
		parser = parse.NewSession(parse.Options{})
		defer parser.Close()
	}
	result := parser.Parse(context.Background(), parse.Job{Language: syntaxLanguage(file), Source: []byte(src)})
	if result.Err != nil || result.Root == nil {
		return nil
	}
	t := newSyntax(result.Root, code)
	t.broken = result.SyntaxError
	return t
}

func newSyntax(root *parse.Node, code *codeText) *syntax {
	t := &syntax{code: code, root: root, parents: map[*parse.Node]*parse.Node{}, names: map[int]*parse.Node{}}
	var visit func(n *parse.Node)
	visit = func(n *parse.Node) {
		if len(n.Children) == 0 {
			t.names[int(n.Start)] = n
		}
		for _, c := range n.Children {
			t.parents[c] = n
			visit(c)
		}
	}
	visit(t.root)
	return t
}

// loadAt returns the call expression [s,e).
func (t *syntax) loadAt(s, e int) *parse.Node {
	for n := t.names[s]; n != nil; n = t.parents[n] {
		if n.Kind == "call_expression" && int(n.Start) == s && int(n.End) == e {
			return n
		}
		if int(n.Start) != s {
			return nil
		}
	}
	return nil
}

// climber follows one value upwards.
type climber struct {
	t *syntax
	// load follows a loaded module (row WO-R2): members keep the value.
	load bool
	// packageCall reports a callee of an installed package, whose result
	// may be the object.
	packageCall func(string) bool
	out         []sink
}

func (c *climber) add(s sink)           { c.out = append(c.out, s) }
func (c *climber) escape(reason string) { c.add(sink{kind: sinkEscape, reason: reason}) }

// nameSinks lists where the occurrence at offset at of a followed name
// goes; factory: the name holds a function whose calls give the value.
func (t *syntax) nameSinks(at int, load, factory bool, packageCall func(string) bool) []sink {
	c := &climber{t: t, load: load, packageCall: packageCall}
	n := t.names[at]
	if n == nil {
		// Inside a text the grammar does not split (a comment, a string,
		// JSX text).
		if t.plainText(at) {
			return nil
		}
		return []sink{{kind: sinkEscape, reason: "position not read"}}
	}
	switch n.Kind {
	case "identifier":
		c.climb(n, factory)
	case "shorthand_property_identifier":
		c.literal(t.parents[n], n.Text, factory)
	case "property_identifier", "private_property_identifier", "type_identifier", "statement_identifier", "shorthand_property_identifier_pattern", "jsx_text", "comment", "string_fragment", "html_character_reference", "hash_bang_line":
		// A member or key of that name, a type, a label, a binding.
	default:
		c.escape("position " + n.Kind)
	}
	return c.out
}

// expressionSinks lists where the value of the call [s,e) goes.
func (t *syntax) expressionSinks(s, e int, load bool, packageCall func(string) bool) []sink {
	n := t.loadAt(s, e)
	if n == nil {
		return []sink{{kind: sinkEscape, reason: "load not read"}}
	}
	c := &climber{t: t, load: load, packageCall: packageCall}
	c.climb(n, false)
	return c.out
}

// plainText reports an offset inside a leaf that holds no names.
func (t *syntax) plainText(at int) bool {
	n := t.root
	for n != nil {
		t.code.spend(len(n.Children))
		var next *parse.Node
		for _, c := range n.Children {
			if int(c.Start) <= at && at < int(c.End) {
				next = c
				break
			}
		}
		if next == nil {
			break
		}
		n = next
	}
	return textNodes[n.Kind]
}

// textNodes are the kinds of the leaves that hold no names.
var textNodes = map[string]bool{
	"comment": true, "string": true, "string_fragment": true, "template_string": true, "jsx_text": true, "regex": true,
	"regex_pattern": true, "hash_bang_line": true, "html_character_reference": true, "html_comment": true,
}

// propertySinks lists where the property named at offset at goes: the
// member `X.P`, or what a pattern's key P binds.
func (t *syntax) propertySinks(at int, packageCall func(string) bool) []sink {
	c := &climber{t: t, packageCall: packageCall}
	n := t.names[at]
	if n == nil {
		return nil
	}
	p := t.parents[n]
	switch n.Kind {
	case "property_identifier":
		switch {
		case p == nil:
		case p.Kind == "member_expression" && p.Fields["property"] == n:
			if t.written(p) {
				// The property is given another value.
				return nil
			}
			c.climb(p, false)
		case p.Kind == "pair_pattern" && p.Fields["key"] == n:
			c.bound(p.Fields["value"])
		}
	case "shorthand_property_identifier_pattern":
		c.add(sink{kind: sinkName, name: n.Text})
	}
	return c.out
}

// bound records the binding a followed property gives a value to.
func (c *climber) bound(n *parse.Node) {
	if n != nil && n.Kind == "assignment_pattern" {
		n = n.Fields["left"]
	}
	if n == nil || n.Kind != "identifier" {
		c.escape("nested pattern")
		return
	}
	c.add(sink{kind: sinkName, name: n.Text})
}

// unwrapped is the node under parentheses, casts and non-null assertions.
func unwrapped(n *parse.Node) *parse.Node {
	for n != nil && len(n.Children) > 0 {
		switch n.Kind {
		case "parenthesized_expression", "non_null_expression", "as_expression", "satisfies_expression":
			n = n.Children[0]
			continue
		case "type_assertion":
			n = n.Children[len(n.Children)-1]
			continue
		}
		break
	}
	return n
}

// same climbs from n over the wrappers that do not change the value.
func (t *syntax) same(n *parse.Node) *parse.Node {
	for {
		p := t.parents[n]
		if p == nil || unwrapped(p) != unwrapped(n) || p.Kind == n.Kind && p == n {
			return n
		}
		switch p.Kind {
		case "parenthesized_expression", "non_null_expression", "as_expression", "satisfies_expression", "type_assertion":
			n = p
			continue
		}
		return n
	}
}

// written reports whether the expression n is a write target: of an
// assignment, an update, a delete, a pattern or a for-in/of head.
func (t *syntax) written(n *parse.Node) bool {
	n = t.same(n)
	p := t.parents[n]
	if p == nil {
		return false
	}
	switch p.Kind {
	case "assignment_expression", "augmented_assignment_expression", "for_in_statement", "assignment_pattern", "object_assignment_pattern":
		return p.Fields["left"] == n
	case "update_expression", "array_pattern", "rest_pattern", "pair_pattern":
		return p.Kind != "pair_pattern" || p.Fields["value"] == n
	case "unary_expression":
		return len(p.Tokens) > 0 && p.Tokens[0] == "delete"
	}
	return false
}

func operator(n *parse.Node) string {
	if op := n.Fields["operator"]; op != nil {
		return op.Text
	}
	if len(n.Tokens) > 0 {
		return n.Tokens[0]
	}
	return ""
}

// climb follows the value of the expression n to its parent; factory: n is
// a function whose calls give the value.
func (c *climber) climb(n *parse.Node, factory bool) {
	t := c.t
	t.code.spend(1)
	p := t.parents[n]
	if p == nil || t.code.spent() {
		return
	}
	switch p.Kind {
	case "parenthesized_expression":
		if g := t.parents[p]; g != nil {
			switch g.Kind {
			case "if_statement", "while_statement", "do_statement":
				if g.Fields["condition"] == p {
					return
				}
			case "switch_statement":
				if g.Fields["value"] == p {
					return
				}
			}
		}
		c.climb(p, factory)
	case "non_null_expression":
		c.climb(p, factory)
	case "as_expression", "satisfies_expression":
		if len(p.Children) > 0 && p.Children[0] == n {
			c.climb(p, factory)
		}
	case "type_assertion":
		if len(p.Children) > 0 && p.Children[len(p.Children)-1] == n {
			c.climb(p, factory)
		}
	case "await_expression":
		if factory {
			c.escape("function awaited")
			return
		}
		c.climb(p, false)
	case "member_expression":
		if p.Fields["object"] != n {
			return
		}
		c.member(p, factory)
	case "subscript_expression":
		if p.Fields["index"] == n && p.Fields["object"] != n {
			return
		}
		if !c.load || factory {
			c.escape("computed member")
			return
		}
		if t.written(p) {
			c.escape("written")
			return
		}
		c.climb(p, false)
	case "call_expression":
		if p.Fields["function"] != n {
			c.escape("position in a call")
			return
		}
		if factory {
			c.climb(p, false)
			return
		}
		if c.load && n.Kind == "member_expression" && n.Fields["property"] != nil && n.Fields["property"].Text == "then" {
			c.then(p)
		}
	case "new_expression":
		switch {
		case p.Fields["constructor"] != n:
			c.escape("position in a construction")
		case factory:
			c.climb(p, false)
		case !c.load:
			c.escape("constructed")
		}
	case "arguments":
		c.argument(p, n, "", factory)
	case "ternary_expression":
		if p.Fields["condition"] != n {
			c.climb(p, factory)
		}
	case "binary_expression":
		switch operator(p) {
		case "||", "??":
			c.climb(p, factory)
		case "&&":
			if p.Fields["right"] == n {
				c.climb(p, factory)
			}
		case "==", "===", "!=", "!==", "<", ">", "<=", ">=", "+", "-", "*", "/", "%", "**", "|", "&", "^", "<<", ">>", ">>>", "in", "instanceof":
		default:
			c.escape("operator " + operator(p))
		}
	case "sequence_expression":
		if last := p.Children[len(p.Children)-1]; last == n {
			c.climb(p, factory)
		}
	case "unary_expression", "update_expression":
	case "assignment_expression", "augmented_assignment_expression":
		if p.Fields["left"] == n {
			return
		}
		if p.Kind == "augmented_assignment_expression" {
			switch operator(p) {
			case "||=", "&&=", "??=":
			default:
				return
			}
		}
		c.target(p.Fields["left"], factory)
		c.climb(p, factory)
	case "variable_declarator":
		if p.Fields["value"] == n {
			c.target(p.Fields["name"], factory)
		}
	case "assignment_pattern", "object_assignment_pattern":
		if p.Fields["right"] == n {
			c.target(p.Fields["left"], factory)
		}
	case "required_parameter", "optional_parameter":
		if p.Fields["value"] == n {
			c.target(p.Fields["pattern"], factory)
		}
	case "pair":
		if p.Fields["value"] != n {
			return
		}
		key := p.Fields["key"]
		if key == nil || key.Kind != "property_identifier" {
			c.escape("object property")
			return
		}
		c.literal(t.parents[p], key.Text, factory)
	case "computed_property_name", "expression_statement", "for_statement", "switch_case":
	case "for_in_statement":
		if p.Fields["right"] == n {
			c.escape("iterated")
		}
	case "template_substitution":
		if g := t.parents[p]; g != nil {
			if tag := t.parents[g]; tag != nil && tag.Kind == "call_expression" && tag.Fields["arguments"] == g {
				c.escape("template tag")
			}
		}
	case "arrow_function":
		if p.Fields["body"] != n {
			return
		}
		if factory {
			c.escape("function returning a function")
			return
		}
		c.climb(p, true)
	case "return_statement":
		c.returned(p, factory)
	case "export_statement":
		if factory || len(p.Tokens) > 1 && p.Tokens[1] == "=" {
			c.escape("default export function")
			return
		}
		c.add(sink{kind: sinkExport})
	case "public_field_definition", "field_definition":
		name := p.Fields["name"]
		if name == nil {
			name = p.Fields["property"]
		}
		if p.Fields["value"] != n {
			return
		}
		if factory || name == nil || name.Kind != "property_identifier" {
			c.escape("class field")
			return
		}
		c.add(sink{kind: sinkProp, name: name.Text})
	case "nested_identifier":
		// A type's name, or `import x = V.y`.
		for g := t.parents[p]; g != nil; g = t.parents[g] {
			if g.Kind == "import_alias" {
				c.escape("import alias")
			}
			if g.Kind != "nested_identifier" {
				return
			}
		}
	// Bindings, names of declarations and types: no value is read.
	case "function_declaration", "generator_function_declaration", "function_expression", "generator_function", "function_signature",
		"class_declaration", "class", "abstract_class_declaration", "enum_declaration", "internal_module", "module",
		"formal_parameters", "catch_clause", "rest_pattern", "object_pattern", "array_pattern", "pair_pattern",
		"import_specifier", "import_clause", "namespace_import", "export_specifier", "namespace_export",
		"import_require_clause", "type_query", "nested_type_identifier", "type_predicate", "asserts", "this_type",
		"index_signature", "property_signature", "method_signature", "type_parameter", "labeled_statement", "break_statement", "continue_statement":
	default:
		c.escape("position " + p.Kind)
	}
}

// member follows `V.K` (p) for a followed value V.
func (c *climber) member(p *parse.Node, factory bool) {
	t := c.t
	if factory {
		c.escape("function value used")
		return
	}
	property := p.Fields["property"]
	if property == nil || property.Kind != "property_identifier" {
		c.escape("private member")
		return
	}
	if c.load {
		if t.written(p) {
			c.escape("written")
			return
		}
		c.climb(p, false)
		return
	}
	switch name := property.Text; {
	case name == "defaults" || name == "interceptors":
		c.add(sink{kind: sinkSite, name: strconv.Itoa(int(property.Start))})
	case t.written(p):
		c.escape("member written")
	case name == "default":
		c.climb(p, false)
	case name == "create":
		g := t.parents[t.same(p)]
		if g == nil || g.Kind != "call_expression" || g.Fields["function"] != t.same(p) {
			c.escape("axios.create read as a value")
			return
		}
		c.climb(g, false)
	case !instanceMembers[name] && !axiosStatics[name]:
		c.escape("member " + name)
	}
}

// then follows the module a promise's callback receives.
func (c *climber) then(call *parse.Node) {
	args := call.Fields["arguments"]
	if args == nil || len(args.Children) == 0 {
		return
	}
	fn := args.Children[0]
	if fn.Kind != "arrow_function" && fn.Kind != "function_expression" {
		c.escape("then callback not inline")
		return
	}
	param := fn.Fields["parameter"]
	if param == nil {
		if list := fn.Fields["parameters"]; list != nil && len(list.Children) > 0 {
			param = list.Children[0]
		}
	}
	if param == nil {
		return
	}
	if pattern := param.Fields["pattern"]; pattern != nil {
		param = pattern
	}
	c.target(param, false)
}

// target records the place an assignment or a declaration gives the value.
func (c *climber) target(n *parse.Node, factory bool) {
	n = unwrapped(n)
	if n == nil {
		c.escape("no target")
		return
	}
	switch n.Kind {
	case "identifier", "shorthand_property_identifier_pattern":
		kind := sinkName
		if factory {
			kind = sinkFactory
		}
		c.add(sink{kind: kind, name: n.Text})
	case "member_expression":
		property := n.Fields["property"]
		if factory || c.load || property == nil || property.Kind != "property_identifier" || property.Text == "exports" || property.Text == "prototype" || property.Text == "__proto__" {
			c.escape("stored in a member")
			return
		}
		c.add(sink{kind: sinkProp, name: property.Text})
	case "object_pattern":
		if !c.load || factory {
			c.escape("destructuring")
			return
		}
		for _, part := range n.Children {
			switch part.Kind {
			case "shorthand_property_identifier_pattern":
				c.target(part, false)
			case "object_assignment_pattern":
				c.target(part.Fields["left"], false)
			case "pair_pattern":
				c.bound(part.Fields["value"])
			case "comment":
			default:
				c.escape("pattern with a rest or nested element")
			}
		}
	default:
		c.escape("stored in " + n.Kind)
	}
}

var thisWord = regexp.MustCompile(`(^|[^\w$.])this\b`)

// literal follows an object literal that holds the value as its property
// key: to a local, or to the function it is an argument of. A method of the
// literal that uses `this` reaches the property.
func (c *climber) literal(object *parse.Node, key string, factory bool) {
	t := c.t
	if object == nil || object.Kind != "object" || factory || key == "__proto__" {
		c.escape("object property")
		return
	}
	t.code.spend(expressionSteps * int(object.End-object.Start))
	if thisWord.MatchString(t.code.code[object.Start:object.End]) {
		c.escape("a literal that reads its members through this")
		return
	}
	n := t.same(object)
	p := t.parents[n]
	switch {
	case p == nil:
	case p.Kind == "variable_declarator" && p.Fields["value"] == n, p.Kind == "assignment_expression" && p.Fields["right"] == n && t.discarded(p):
		left := p.Fields["name"]
		if left == nil {
			left = p.Fields["left"]
		}
		if left != nil && left.Kind == "identifier" {
			c.add(sink{kind: sinkHolder, name: left.Text, prop: key})
			return
		}
	case p.Kind == "arguments":
		c.argument(p, n, key, false)
		return
	}
	c.escape("object literal holding the value")
}

func (t *syntax) discarded(n *parse.Node) bool {
	p := t.parents[t.same(n)]
	return p != nil && p.Kind == "expression_statement"
}

// argument follows the argument n of a call (its property prop).
func (c *climber) argument(list, n *parse.Node, prop string, factory bool) {
	call := c.t.parents[list]
	callee := calleeOf(call)
	if factory || callee == "" {
		c.escape("call argument")
		return
	}
	index := 0
	c.t.code.spend(len(list.Children))
	for _, a := range list.Children {
		if a == n {
			break
		}
		if a.Kind == "spread_element" {
			c.escape("call argument after a spread")
			return
		}
		if a.Kind != "comment" {
			index++
		}
	}
	if callee == "Object.assign" && index == 0 && prop == "" && !c.load && assignsPlainLiterals(c.t.code, int(list.Start), int(list.End)-1) {
		c.climb(call, false)
		return
	}
	if c.packageCall != nil && c.packageCall(callee) {
		c.climb(call, false)
		return
	}
	c.add(sink{kind: sinkArg, name: callee, prop: prop, index: index})
}

// calleeOf is the callee `f` or `ns.f` of a call, "" for any other.
func calleeOf(call *parse.Node) string {
	if call == nil || call.Kind != "call_expression" {
		return ""
	}
	fn := call.Fields["function"]
	if fn == nil {
		return ""
	}
	if fn.Kind == "identifier" {
		return fn.Text
	}
	if fn.Kind == "member_expression" && fn.Fields["optional_chain"] == nil {
		object, property := fn.Fields["object"], fn.Fields["property"]
		if object != nil && object.Kind == "identifier" && property != nil && property.Kind == "property_identifier" {
			return object.Text + "." + property.Text
		}
	}
	return ""
}

// returned follows a returned value to the function returning it.
func (c *climber) returned(n *parse.Node, factory bool) {
	if factory {
		c.escape("function returned")
		return
	}
	for p := c.t.parents[n]; p != nil; p = c.t.parents[p] {
		switch p.Kind {
		case "function_declaration":
			if name := p.Fields["name"]; name != nil {
				c.add(sink{kind: sinkFactory, name: name.Text})
				return
			}
			c.escape("returned")
			return
		case "arrow_function", "function_expression":
			c.climb(p, true)
			return
		case "method_definition", "generator_function", "generator_function_declaration", "class_static_block":
			c.escape("returned")
			return
		}
	}
	c.escape("returned")
}

// holderSinks lists where the occurrence at offset at of a local whose
// properties props hold followed objects goes.
func (t *syntax) holderSinks(at int, name string, props map[string]bool, packageCall func(string) bool) []sink {
	n := t.names[at]
	if n == nil {
		if t.plainText(at) {
			return nil
		}
		return []sink{{kind: sinkEscape, reason: "position not read"}}
	}
	c := &climber{t: t, packageCall: packageCall}
	switch n.Kind {
	case "identifier":
	case "shorthand_property_identifier":
		c.escape("holder stored in an object")
		return c.out
	default:
		return nil
	}
	n = t.same(n)
	p := t.parents[n]
	if p != nil && p.Kind == "member_expression" && p.Fields["object"] == n {
		property := p.Fields["property"]
		if property == nil || property.Kind != "property_identifier" {
			c.escape("private member of a holder")
			return c.out
		}
		if props[property.Text] {
			if !t.written(p) {
				c.climb(p, false)
			}
			return c.out
		}
		if t.called(p) && !t.plainMethod(name, property.Text) {
			c.escape("method of an object holding an axios object")
		}
		return c.out
	}
	if p != nil && p.Kind == "variable_declarator" && p.Fields["value"] == n {
		if pattern := p.Fields["name"]; pattern != nil && pattern.Kind == "object_pattern" {
			t.holderPattern(c, pattern, props)
			return c.out
		}
	}
	if p != nil && p.Kind == "arguments" {
		callee := calleeOf(t.parents[p])
		if callee == "" || packageCall != nil && packageCall(callee) {
			c.escape("call argument")
			return c.out
		}
		for prop := range props {
			c.argument(p, n, prop, false)
		}
		return c.out
	}
	c.climb(n, false)
	return c.out
}

func (t *syntax) holderPattern(c *climber, pattern *parse.Node, props map[string]bool) {
	for _, part := range pattern.Children {
		switch part.Kind {
		case "shorthand_property_identifier_pattern":
			if props[part.Text] {
				c.add(sink{kind: sinkName, name: part.Text})
			}
		case "object_assignment_pattern":
			if left := part.Fields["left"]; left != nil && props[left.Text] {
				c.add(sink{kind: sinkName, name: left.Text})
			}
		case "pair_pattern":
			key := part.Fields["key"]
			if key == nil || key.Kind != "property_identifier" {
				c.escape("computed key of a holder")
			} else if props[key.Text] {
				c.bound(part.Fields["value"])
			}
		case "comment":
		default:
			c.escape("rest element of a holder")
		}
	}
}

// called reports whether the member chain starting at n is called
// (`H.k()`, `H.k.call(x)`).
func (t *syntax) called(n *parse.Node) bool {
	for {
		n = t.same(n)
		p := t.parents[n]
		switch {
		case p == nil:
			return false
		case p.Kind == "call_expression" && p.Fields["function"] == n, p.Kind == "new_expression" && p.Fields["constructor"] == n:
			return true
		case (p.Kind == "member_expression" || p.Kind == "subscript_expression") && p.Fields["object"] == n:
			n = p
		default:
			return false
		}
	}
}

// plainMethod reports whether the property key of the one object literal
// the local name is declared with is a function written there whose text has
// no `this` (literal checks the whole text), and no statement gives the
// name or the property another value.
func (t *syntax) plainMethod(name, key string) bool {
	// A visit of every node.
	t.code.spend(4 * len(t.code.code))
	found, plain := 0, false
	var visit func(n *parse.Node)
	visit = func(n *parse.Node) {
		switch n.Kind {
		case "variable_declarator":
			if id := n.Fields["name"]; id != nil && id.Kind == "identifier" && id.Text == name {
				found++
				if value := unwrapped(n.Fields["value"]); value != nil && value.Kind == "object" {
					plain = functionMember(value, key)
				}
			}
		case "member_expression":
			if object, property := unwrapped(n.Fields["object"]), n.Fields["property"]; object != nil && object.Kind == "identifier" && object.Text == name && property != nil && property.Text == key && t.written(n) {
				found += 2
			}
		case "identifier":
			if n.Text == name && t.written(n) {
				found += 2
			}
		}
		for _, c := range n.Children {
			visit(c)
		}
	}
	visit(t.root)
	return found == 1 && plain
}

// functionMember reports whether the last property key of the literal is a
// function written in it, after which nothing is spread.
func functionMember(object *parse.Node, key string) bool {
	ok := false
	for _, part := range object.Children {
		switch part.Kind {
		case "method_definition":
			if name := part.Fields["name"]; name != nil && name.Text == key {
				ok = true
			}
		case "pair":
			if name := part.Fields["key"]; name == nil || name.Kind != "property_identifier" {
				ok = false
			} else if name.Text == key {
				value := part.Fields["value"]
				ok = value != nil && (value.Kind == "arrow_function" || value.Kind == "function_expression")
			}
		case "shorthand_property_identifier":
			if part.Text == key {
				ok = false
			}
		case "spread_element":
			ok = false
		}
	}
	return ok
}

// syntaxCache keeps the sinks read from the trees, the last tree, and every
// earlier one in packed form (a tree takes many times the size of its
// text), so a file is parsed once.
type syntaxCache struct {
	parser *parse.Session
	file   string
	tree   *syntax
	sinks  map[string][]sink
	packed map[string]*packedSyntax
	names  nameTable
}

// newSyntaxCache returns a cache that parses with parser, which its owner
// closes; nil opens a parser per file.
func newSyntaxCache(parser *parse.Session) *syntaxCache {
	return &syntaxCache{parser: parser, sinks: map[string][]sink{}, packed: map[string]*packedSyntax{}, names: nameTable{ids: map[string]uint16{}}}
}

// load makes the file's tree the current one.
func (c *syntaxCache) load(file, src string, code *codeText) {
	if c.file == file && c.tree != nil {
		return
	}
	c.file, c.tree = file, nil
	if p, ok := c.packed[file]; ok && p.src == src {
		if p.nodes != nil {
			c.tree = newSyntax(p.unpack(&c.names), code)
			c.tree.broken = p.broken
		}
		return
	}
	c.tree = readSyntax(c.parser, file, src, code)
	p := &packedSyntax{src: src}
	if c.tree != nil {
		if p.broken = c.tree.broken; !p.pack(c.tree.root, &c.names) {
			return
		}
	}
	c.packed[file] = p
}

// read returns the sinks known under key for the file, or computes them
// from its tree.
func (c *syntaxCache) read(file, src string, code *codeText, key string, compute func(*syntax) []sink) []sink {
	key = file + "\x00" + key
	if out, ok := c.sinks[key]; ok {
		return out
	}
	c.load(file, src, code)
	out := []sink{{kind: sinkEscape, reason: "syntax not read"}}
	if c.tree != nil {
		out = compute(c.tree)
	}
	c.sinks[key] = out
	return out
}

// text reports an offset inside JSX text, a string or a comment, as the tree
// of a file without a syntax error has it.
func (c *syntaxCache) text(file, src string, code *codeText, at int) bool {
	return len(c.read(file, src, code, strconv.Itoa(at)+"text", func(t *syntax) []sink {
		n := t.names[at]
		if !t.broken && (n != nil && textNodes[n.Kind] || n == nil && t.plainText(at)) {
			return nil
		}
		return []sink{{kind: sinkEscape, reason: "code"}}
	})) == 0
}

// checked runs the text reading of one occurrence and compares it with the
// sinks of the syntax tree: a sink the text reading did not record is an
// escape. An escape the text reading reports stands.
func (f *follower) checked(at int, key string, compute func(*syntax) []sink, read func()) {
	f.text.spend(occurrenceSteps)
	src := f.scripts
	if src == "" {
		src = f.code
	}
	if f.syntax == nil {
		f.syntax = newSyntaxCache(nil)
	}
	if f.syntax.text(f.file, src, f.text, at) {
		// Text of the page or of a string names nothing (row AX-N2).
		woTag("AX-N2")
		return
	}
	before := origins{}
	before.merge(f.cur)
	f.failed, f.seen = false, map[string]bool{}
	read()
	if f.failed {
		return
	}
	for _, s := range f.syntax.read(f.file, src, f.text, strconv.Itoa(at)+key, compute) {
		if s.kind != sinkEscape && f.seen[s.key()] {
			continue
		}
		reason := s.reason
		if reason == "" {
			reason = "the value reaches the " + string(s.kind) + " " + strings.TrimSpace(s.name+" "+s.prop)
		}
		f.cur.merge(before)
		f.fail(at, reason)
	}
}

func (f *follower) saw(s sink) {
	if f.seen != nil {
		f.seen[s.key()] = true
	}
}

func propsKey(props map[string]bool) string {
	list := make([]string, 0, len(props))
	for p := range props {
		list = append(list, p)
	}
	sort.Strings(list)
	return strings.Join(list, ",")
}

func (r *resolver) syntaxes() *syntaxCache {
	if r.syntax == nil {
		r.syntax = newSyntaxCache(nil)
	}
	return r.syntax
}

type loadReading struct {
	unsafe  string
	touches bool
}

// loadUse is loadUse of a load of a repository file, read once.
func (r *resolver) loadUse(file, src string, code *codeText, s, e int) (string, bool) {
	key := file + "\x00" + strconv.Itoa(s)
	if old, ok := r.loadReadings[key]; ok {
		return old.unsafe, old.touches
	}
	unsafe, touches := loadUse(r.syntaxes(), file, src, code, s, e)
	if r.loadReadings == nil {
		r.loadReadings = map[string]loadReading{}
	}
	r.loadReadings[key] = loadReading{unsafe, touches}
	return unsafe, touches
}
