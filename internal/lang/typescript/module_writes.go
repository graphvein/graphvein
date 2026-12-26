package typescript

import (
	"path"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// What a file does with the modules it loads (row RQ-5): a CommonJS module
// value is one object for the whole process, so a member another file
// writes changes what every importer calls. Every value a load gives is
// followed up the tree over a closed list of positions; it is read, bound
// to a name (followed in its scope), exported (an ExportLoad, through which
// other files reach it), or written. Any other position hands the object
// on, which counts as a write of every member.

// moduleValue is what an expression holds of a loaded module: the member
// path from the module's value ("" for the value itself).
type moduleValue struct {
	module, member string
	line           int
	// namespace marks what import() or a namespace import gives, whose
	// member `default` is the CommonJS module's value.
	namespace bool
	// promise marks an import() not yet awaited, entry a `require.cache`
	// entry, whose member `exports` is the module's value.
	promise, entry bool
}

func (v moduleValue) at(member string) (moduleValue, bool) {
	if v.entry {
		v.entry = false
		return v, member == "exports"
	}
	if v.namespace {
		v.namespace = false
		if member == "default" {
			return v, true
		}
	}
	v.member = strings.Trim(v.member+"."+member, ".")
	return v, true
}

// unreadLoad is the specifier of a load whose target the text does not
// fix. A specifier ending in "*" stands for every module whose path starts
// with the text before it.
const unreadLoad = "?"

// loadTarget reads the specifier of a load call: a literal, or a path
// joined to `__dirname` from literals.
func loadTarget(call *parse.Node) string {
	args := call.Fields["arguments"]
	if args == nil {
		return unreadLoad
	}
	list := nonCommentChildren(args)
	if len(list) == 0 {
		return unreadLoad
	}
	return pathText(list[0])
}

func pathText(n *parse.Node) string {
	n = peelExpression(n)
	if n == nil {
		return unreadLoad
	}
	if s, ok := stringLiteral(n); ok && s != "" {
		return s
	}
	relative := func(s string) string {
		if s = path.Clean(s); strings.HasPrefix(s, "..") {
			return s
		}
		return "./" + s
	}
	prefix := func(s string) string {
		if !strings.HasPrefix(s, ".") {
			return unreadLoad
		}
		return s + "*"
	}
	switch n.Kind {
	case "template_string":
		text := ""
		for _, c := range n.Children {
			if c.Kind != "string_fragment" {
				if c.Kind == "template_substitution" && text == "" && len(c.Children) == 1 && c.Children[0].Text == "__dirname" {
					text = "."
					continue
				}
				return prefix(text)
			}
			text += c.Text
		}
		return text
	case "binary_expression":
		left, right := peelExpression(n.Fields["left"]), n.Fields["right"]
		if left == nil || !hasToken(n, "+") {
			return unreadLoad
		}
		if left.Kind == "identifier" && left.Text == "__dirname" {
			if s, ok := stringLiteral(right); ok {
				return relative("." + s)
			}
			return unreadLoad
		}
		if s, ok := stringLiteral(left); ok {
			return prefix(s)
		}
		if s := pathText(left); strings.HasSuffix(s, "*") {
			return s
		}
	case "call_expression":
		callee := compact(text(n.Fields["function"]))
		if callee == "require.resolve" {
			return loadTarget(n)
		}
		last := callee[strings.LastIndex(callee, ".")+1:]
		args := n.Fields["arguments"]
		if last != "join" && last != "resolve" || args == nil {
			return unreadLoad
		}
		list := nonCommentChildren(args)
		if len(list) == 0 || list[0].Kind != "identifier" || list[0].Text != "__dirname" {
			return unreadLoad
		}
		joined := "."
		for _, a := range list[1:] {
			s, ok := stringLiteral(a)
			if !ok {
				return relative(joined) + "/*"
			}
			if strings.HasPrefix(s, "/") && last == "resolve" {
				return unreadLoad
			}
			joined = path.Join(joined, s)
		}
		return relative(joined)
	}
	return unreadLoad
}

type bindingKey struct {
	scope *parse.Node
	name  string
}

// moduleUses reads one file.
type moduleUses struct {
	root     *parse.Node
	parents  map[*parse.Node]*parse.Node
	declared map[bindingKey]bool
	values   map[bindingKey][]moduleValue
	grew     bool
	seen     map[facts.ExportWrite]bool
	writes   []facts.ExportWrite
	loads    []facts.ExportWrite
}

// readModuleUses returns the member writes of a file on modules it loads,
// and the loaded values its own exports hold (Member: the exported path).
func readModuleUses(root *parse.Node) (writes, loads []facts.ExportWrite) {
	u := &moduleUses{root: root, parents: map[*parse.Node]*parse.Node{}, declared: map[bindingKey]bool{}, values: map[bindingKey][]moduleValue{}}
	loaded := false
	walk(root, func(n *parse.Node) bool {
		for _, c := range n.Children {
			u.parents[c] = n
		}
		loaded = loaded || n.Kind == "import_statement" || n.Kind == "export_statement" && n.Fields["source"] != nil || loadCall(n) || n.Kind == "member_expression" && requireCache(n)
		return true
	})
	if !loaded {
		return nil, nil
	}
	walk(root, func(n *parse.Node) bool { u.declare(n); return true })
	for round := 0; round < 32; round++ {
		u.grew, u.seen, u.writes, u.loads = false, map[facts.ExportWrite]bool{}, nil, nil
		walk(root, func(n *parse.Node) bool { u.visit(n); return true })
		if !u.grew {
			break
		}
	}
	return u.writes, u.loads
}

func loadCall(n *parse.Node) bool {
	if n == nil || n.Kind != "call_expression" {
		return false
	}
	callee := n.Fields["function"]
	return callee != nil && (callee.Kind == "import" || callee.Kind == "identifier" && callee.Text == "require" || callee.Kind == "member_expression" && compact(callee.Text) == "module.require")
}

func requireCache(n *parse.Node) bool {
	object, property := n.Fields["object"], n.Fields["property"]
	return object != nil && object.Kind == "identifier" && object.Text == "require" && text(property) == "cache"
}

func functionNode(n *parse.Node) bool {
	switch n.Kind {
	case "function_declaration", "function_expression", "function", "generator_function", "generator_function_declaration", "method_definition", "arrow_function", "class_static_block":
		return true
	}
	return false
}

// scopeOf is the nearest scope around n (of functions only, for var).
func (u *moduleUses) scopeOf(n *parse.Node, function bool) *parse.Node {
	for p := u.parents[n]; p != nil; p = u.parents[p] {
		if functionNode(p) {
			return p
		}
		if function {
			continue
		}
		switch p.Kind {
		case "statement_block", "for_statement", "for_in_statement", "switch_body", "catch_clause":
			return p
		}
	}
	return u.root
}

func (u *moduleUses) declare(n *parse.Node) {
	add := func(scope *parse.Node, pattern *parse.Node) {
		patternBindings(pattern, func(name string) { u.declared[bindingKey{scope, name}] = true })
	}
	switch n.Kind {
	case "variable_declarator":
		p := u.parents[n]
		add(u.scopeOf(n, p != nil && p.Kind == "variable_declaration"), n.Fields["name"])
	case "for_in_statement":
		if hasToken(n, "const") || hasToken(n, "let") || n.Fields["kind"] != nil && n.Fields["kind"].Text != "var" {
			add(n, n.Fields["left"])
		} else if hasToken(n, "var") || n.Fields["kind"] != nil {
			add(u.scopeOf(n, true), n.Fields["left"])
		}
	case "catch_clause":
		add(n, n.Fields["parameter"])
	case "import_statement":
		walk(n, func(c *parse.Node) bool {
			if c.Kind == "identifier" {
				u.declared[bindingKey{u.root, c.Text}] = true
			}
			return true
		})
	case "class_declaration", "enum_declaration":
		if name := n.Fields["name"]; name != nil {
			u.declared[bindingKey{u.scopeOf(n, false), name.Text}] = true
		}
	}
	if functionNode(n) {
		for _, field := range []string{"parameters", "parameter"} {
			add(n, n.Fields[field])
		}
		name := n.Fields["name"]
		switch n.Kind {
		case "function_declaration", "generator_function_declaration":
			if name != nil {
				u.declared[bindingKey{u.scopeOf(n, false), name.Text}] = true
			}
		case "function_expression", "function", "generator_function":
			if name != nil {
				u.declared[bindingKey{n, name.Text}] = true
			}
		}
	}
}

// key is the binding a name at n refers to.
func (u *moduleUses) key(n *parse.Node, name string) bindingKey {
	for p := n; p != nil; p = u.parents[p] {
		if k := (bindingKey{p, name}); u.declared[k] {
			return k
		}
	}
	return bindingKey{u.root, name}
}

func (u *moduleUses) hold(n *parse.Node, name string, v moduleValue) {
	k := u.key(n, name)
	for _, old := range u.values[k] {
		if old == v {
			return
		}
	}
	if len(u.values[k]) >= 16 {
		return
	}
	u.values[k] = append(u.values[k], v)
	u.grew = true
}

func (u *moduleUses) record(list *[]facts.ExportWrite, w facts.ExportWrite) {
	// The line only tells a load before the file's alias registration.
	mark := w
	mark.Line = 0
	if list == &u.loads {
		mark.Line = -1
	}
	if !u.seen[mark] {
		u.seen[mark] = true
		*list = append(*list, w)
	}
}

// write records a write of a member of the value ("*": any).
func (u *moduleUses) write(v moduleValue, member string) {
	if v.module == "" || v.module == unreadLoad && member == "*" || nodeBuiltin(v.module) {
		// A load of no known module that is only handed on: row RQ-5
		// states the gap.
		return
	}
	if v.entry {
		if member != "exports" {
			return
		}
		member = "*"
	}
	if v.namespace && member == "default" {
		return
	}
	u.record(&u.writes, facts.ExportWrite{Module: v.module, Object: v.member, Member: member, Line: v.line})
}

func (u *moduleUses) export(v moduleValue, name string) {
	if v.module == "" || v.module == unreadLoad || v.promise || v.entry || nodeBuiltin(v.module) {
		return
	}
	u.record(&u.loads, facts.ExportWrite{Module: v.module, Object: v.member, Member: name, Line: v.line})
}

func (u *moduleUses) visit(n *parse.Node) {
	line := int(n.Row) + 1
	switch n.Kind {
	case "call_expression":
		if loadCall(n) {
			callee := n.Fields["function"]
			dynamic := callee.Kind == "import"
			u.climb(n, moduleValue{module: loadTarget(n), line: line, namespace: dynamic, promise: dynamic})
		}
	case "member_expression":
		if requireCache(n) {
			u.cache(n, line)
		}
	case "import_statement":
		u.imports(n, line)
	case "export_statement":
		source, ok := stringLiteral(n.Fields["source"])
		if n.Fields["source"] == nil || !ok {
			return
		}
		walk(n, func(c *parse.Node) bool {
			if c.Kind == "export_specifier" {
				name, alias := text(c.Fields["name"]), text(c.Fields["alias"])
				if alias == "" {
					alias = name
				}
				v, _ := moduleValue{module: source, line: line, namespace: true}.at(name)
				u.export(v, exportedName(alias))
			}
			return true
		})
	case "identifier", "shorthand_property_identifier":
		if !u.reads(n) {
			return
		}
		for _, v := range u.values[u.key(n, n.Text)] {
			u.climb(n, v)
		}
	}
}

func exportedName(name string) string {
	if name == "default" {
		return ""
	}
	return name
}

// reads reports an identifier that stands for the binding's value.
func (u *moduleUses) reads(n *parse.Node) bool {
	p := u.parents[n]
	if p == nil {
		return false
	}
	switch p.Kind {
	case "import_specifier", "import_clause", "namespace_import", "function_declaration", "generator_function_declaration", "class_declaration", "formal_parameters", "required_parameter", "optional_parameter", "rest_pattern", "array_pattern", "labeled_statement", "type_query", "nested_identifier", "nested_type_identifier", "namespace_export":
		return p.Kind == "class_declaration" && p.Fields["name"] != n || p.Fields["value"] == n
	case "variable_declarator":
		return p.Fields["value"] == n
	case "pair_pattern":
		return false
	case "assignment_pattern", "object_assignment_pattern":
		return p.Fields["right"] == n
	case "catch_clause":
		return false
	case "arrow_function":
		return p.Fields["body"] == n
	case "function_expression", "function", "generator_function":
		return false
	}
	return true
}

func (u *moduleUses) imports(n *parse.Node, line int) {
	source, ok := stringLiteral(n.Fields["source"])
	if !ok || hasToken(n, "type") {
		return
	}
	module := moduleValue{module: source, line: line}
	walk(n, func(c *parse.Node) bool {
		switch c.Kind {
		case "import_clause":
			for _, d := range c.Children {
				if d.Kind == "identifier" {
					u.hold(n, d.Text, module)
				}
			}
		case "namespace_import":
			v := module
			v.namespace = true
			for _, d := range c.Children {
				if d.Kind == "identifier" {
					u.hold(n, d.Text, v)
				}
			}
		case "import_specifier":
			if hasToken(c, "type") {
				return false
			}
			name, local := c.Fields["name"], c.Fields["alias"]
			if local == nil {
				local = name
			}
			if name != nil {
				v := module
				v.namespace = true
				if v, ok := v.at(name.Text); ok {
					u.hold(n, local.Text, v)
				}
			}
			return false
		}
		return true
	})
}

// cache follows `require.cache[E]`.
func (u *moduleUses) cache(n *parse.Node, line int) {
	n = u.same(n)
	p := u.parents[n]
	if p == nil || p.Kind != "subscript_expression" || p.Fields["object"] != n {
		return
	}
	target := unreadLoad
	if index := peelExpression(p.Fields["index"]); index != nil && index.Kind == "call_expression" {
		target = pathText(index)
	}
	if u.target(p) {
		// The entry is deleted or replaced: the module loads again.
		return
	}
	u.climb(p, moduleValue{module: target, line: line, entry: true})
}

// same climbs over parentheses, casts and non-null assertions.
func (u *moduleUses) same(n *parse.Node) *parse.Node {
	for {
		p := u.parents[n]
		if p == nil {
			return n
		}
		switch p.Kind {
		case "parenthesized_expression", "non_null_expression":
			n = p
			continue
		case "as_expression", "satisfies_expression":
			if len(p.Children) > 0 && p.Children[0] == n {
				n = p
				continue
			}
		}
		return n
	}
}

// target reports whether the expression n is written: assigned, updated,
// deleted, or the target of a pattern or a loop.
func (u *moduleUses) target(n *parse.Node) bool {
	n = u.same(n)
	p := u.parents[n]
	if p == nil {
		return false
	}
	switch p.Kind {
	case "assignment_expression", "augmented_assignment_expression", "for_in_statement", "assignment_pattern", "object_assignment_pattern":
		return p.Fields["left"] == n
	case "update_expression", "array_pattern", "rest_pattern":
		return true
	case "pair_pattern":
		return p.Fields["value"] == n
	case "unary_expression":
		return hasToken(p, "delete")
	}
	return false
}

// readingCalls are the functions that only read their arguments.
var readingCalls = keySet("Object.keys Object.values Object.entries Object.getOwnPropertyNames Object.getPrototypeOf Object.is Object.isFrozen Object.freeze Object.hasOwn Array.isArray Boolean String Number JSON.stringify typeof")

// climb follows the value v of the expression n.
func (u *moduleUses) climb(n *parse.Node, v moduleValue) {
	n = u.same(n)
	p := u.parents[n]
	if p == nil {
		return
	}
	handed := func() { u.write(v, "*") }
	if n.Kind == "shorthand_property_identifier" {
		u.inObject(p, n.Text, v)
		return
	}
	switch p.Kind {
	case "await_expression":
		v.promise = false
		u.climb(p, v)
	case "member_expression":
		if p.Fields["object"] != n {
			return
		}
		name := text(p.Fields["property"])
		if v.promise {
			u.promised(p, name, v)
			return
		}
		if u.target(p) {
			u.write(v, name)
			return
		}
		g := u.parents[u.same(p)]
		called := g != nil && g.Kind == "call_expression" && g.Fields["function"] == u.same(p)
		if called && strings.HasPrefix(name, "__") && protoMember(name) {
			handed()
			return
		}
		if next, ok := v.at(name); ok {
			u.climb(p, next)
		}
	case "subscript_expression":
		if p.Fields["object"] != n {
			return
		}
		name, literal := stringLiteral(p.Fields["index"])
		if u.target(p) {
			if !literal {
				name = "*"
			}
			u.write(v, name)
			return
		}
		if literal {
			if next, ok := v.at(name); ok {
				u.climb(p, next)
			}
		}
	case "call_expression", "new_expression":
		// Called, or constructed.
	case "arguments":
		u.argument(p, n, v)
	case "variable_declarator":
		if p.Fields["value"] != n {
			return
		}
		u.bind(p.Fields["name"], v)
		if d := u.parents[p]; d != nil && u.parents[d] != nil && u.parents[d].Kind == "export_statement" {
			if name := p.Fields["name"]; name != nil && name.Kind == "identifier" {
				u.export(v, name.Text)
			}
		}
	case "assignment_expression", "augmented_assignment_expression":
		if p.Fields["left"] == n {
			return
		}
		left := peelExpression(p.Fields["left"])
		if left == nil {
			return
		}
		if _, member, ok := exportsTarget(left); ok {
			u.export(v, member)
		} else if left.Kind == "identifier" || left.Kind == "object_pattern" {
			u.bind(left, v)
		} else {
			handed()
		}
		u.climb(p, v)
	case "assignment_pattern", "object_assignment_pattern", "required_parameter", "optional_parameter":
		switch n {
		case p.Fields["right"]:
			u.bind(p.Fields["left"], v)
		case p.Fields["value"]:
			u.bind(p.Fields["pattern"], v)
		}
	case "pair":
		if p.Fields["value"] != n {
			return
		}
		key, ok := pairKey(p)
		if !ok {
			handed()
			return
		}
		u.inObject(u.parents[p], key, v)
	case "ternary_expression":
		if p.Fields["condition"] != n {
			u.climb(p, v)
		}
	case "binary_expression":
		if hasToken(p, "||") || hasToken(p, "??") || hasToken(p, "&&") && p.Fields["right"] == n {
			u.climb(p, v)
		}
	case "sequence_expression":
		if p.Children[len(p.Children)-1] == n {
			u.climb(p, v)
		}
	case "export_statement":
		u.export(v, "")
	case "export_specifier":
		statement := u.parents[u.parents[p]]
		if p.Fields["name"] != n || statement != nil && statement.Fields["source"] != nil {
			return
		}
		name := text(p.Fields["alias"])
		if name == "" {
			name = n.Text
		}
		u.export(v, exportedName(name))
	case "for_in_statement":
		if p.Fields["right"] == n && hasToken(p, "of") {
			handed()
		}
	case "spread_element", "unary_expression", "update_expression", "expression_statement", "computed_property_name", "template_substitution",
		"parenthesized_expression", "for_statement", "switch_case", "type_query", "class_heritage", "extends_clause", "jsx_opening_element", "jsx_closing_element", "jsx_self_closing_element":
		// Copied, read, compared or discarded; a base class; a JSX tag.
	default:
		handed()
	}
}

// promised follows a member of the promise an import() gives.
func (u *moduleUses) promised(member *parse.Node, name string, v moduleValue) {
	call := u.parents[u.same(member)]
	if call == nil || call.Kind != "call_expression" || call.Fields["function"] != u.same(member) {
		return
	}
	if name != "then" {
		u.climb(call, v)
		return
	}
	v.promise = false
	list := nonCommentChildren(call.Fields["arguments"])
	if len(list) == 0 {
		return
	}
	fn := peelExpression(list[0])
	if fn == nil || !functionNode(fn) {
		u.write(v, "*")
		return
	}
	param := fn.Fields["parameter"]
	if param == nil {
		if params := fn.Fields["parameters"]; params != nil {
			if all := nonCommentChildren(params); len(all) > 0 {
				param = all[0]
			}
		}
	}
	if param != nil && param.Fields["pattern"] != nil {
		param = param.Fields["pattern"]
	}
	if param != nil {
		u.bind(param, v)
	}
	// What the callback returns: `then((m) => m.default)`.
	if body := fn.Fields["body"]; body != nil && body.Kind != "statement_block" {
		return
	}
}

// bind gives the value to a name or a pattern.
func (u *moduleUses) bind(pattern *parse.Node, v moduleValue) {
	pattern = peelExpression(pattern)
	if pattern == nil {
		return
	}
	if v.promise {
		// A name for the promise: what awaits it is not followed.
		u.write(v, "*")
		return
	}
	switch pattern.Kind {
	case "identifier", "shorthand_property_identifier_pattern":
		u.hold(pattern, pattern.Text, v)
	case "assignment_pattern", "object_assignment_pattern":
		u.bind(pattern.Fields["left"], v)
	case "object_pattern":
		for _, c := range pattern.Children {
			switch c.Kind {
			case "shorthand_property_identifier_pattern":
				if next, ok := v.at(c.Text); ok {
					u.bind(c, next)
				}
			case "object_assignment_pattern":
				if next, ok := v.at(text(c.Fields["left"])); ok {
					u.bind(c, next)
				}
			case "pair_pattern":
				key, ok := pairKey(c)
				if !ok {
					// Some member of the value.
					continue
				}
				if next, ok := v.at(key); ok {
					u.bind(c.Fields["value"], next)
				}
			}
		}
	default:
		u.write(v, "*")
	}
}

// inObject follows a value stored under a key of an object literal: into
// the file's exports, or handed on.
func (u *moduleUses) inObject(object *parse.Node, key string, v moduleValue) {
	name := key
	for object != nil && object.Kind == "object" {
		n := u.same(object)
		p := u.parents[n]
		if p == nil {
			break
		}
		switch {
		case p.Kind == "assignment_expression" && p.Fields["right"] == n:
			if _, member, ok := exportsTarget(peelExpression(p.Fields["left"])); ok {
				if g := u.parents[p]; g != nil && g.Kind == "expression_statement" {
					u.export(v, strings.Trim(member+"."+name, "."))
					return
				}
			}
		case p.Kind == "export_statement":
			u.export(v, name)
			return
		case p.Kind == "pair" && p.Fields["value"] == n:
			if outer, ok := pairKey(p); ok {
				name = outer + "." + name
				object = u.parents[p]
				continue
			}
		}
		break
	}
	u.write(v, "*")
}

// argument follows an argument of a call: functions of the closed list
// read it, `Object.assign` copies every argument but the first.
func (u *moduleUses) argument(list, n *parse.Node, v moduleValue) {
	call := u.parents[list]
	callee := ""
	if call != nil && call.Kind == "call_expression" {
		callee = compact(text(call.Fields["function"]))
	}
	if readingCalls[callee] || strings.HasPrefix(callee, "console.") {
		return
	}
	if callee == "Object.assign" {
		if args := nonCommentChildren(list); len(args) > 0 && args[0] != n {
			return
		}
	}
	u.write(v, "*")
}
