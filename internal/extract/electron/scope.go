package electron

import (
	"strconv"

	"github.com/graphvein/graphvein/internal/parse"
)

type declKind int

const (
	// declOther is a name whose value is not read.
	declOther declKind = iota
	declImport
	declVariable
	declParameter
	declFunction
	declClass
	declEnum
	declLoop
)

// rest is the path step of `...name` in a pattern.
const rest = "..."

// decl is one declared name.
type decl struct {
	kind declKind
	name string
	// node declares the name: the function, class, enum, declarator, loop or
	// import statement.
	node *parse.Node
	// value is a variable's initializer or what a loop runs over; typ its
	// written type.
	value, typ *parse.Node
	// path leads from the value or the argument to the name through an
	// object pattern (a key) or an array pattern ("#0").
	path []string
	// fallback is the default value of a parameter or a pattern.
	fallback *parse.Node
	// index is a parameter's position.
	index    int
	constant bool
	// module and export name an import; export is "*" for the module.
	module, export string
	typeOnly       bool
}

// lookup finds the declaration a name means at a node.
func (u *unit) lookup(at *parse.Node, name string) *decl {
	for n := at; n != nil; n = u.parents[n] {
		if !opensScope(n) {
			continue
		}
		if d := u.scope(n)[name]; d != nil {
			return d
		}
	}
	return nil
}

func opensScope(n *parse.Node) bool {
	switch n.Kind {
	case "program", "statement_block", "for_in_statement", "for_statement", "catch_clause", "switch_body", "class_static_block":
		return true
	}
	return isFunction(n)
}

func (u *unit) scope(n *parse.Node) map[string]*decl {
	if s, ok := u.scopes[n]; ok {
		return s
	}
	s := map[string]*decl{}
	u.scopes[n] = s
	add := func(d *decl) {
		if d.name == "" {
			return
		}
		if old := s[d.name]; old != nil && old.node != d.node {
			// Two declarations, such as an overload: a function's body
			// counts, anything else is not read.
			if old.kind == declOther && old.node.Kind == "function_signature" {
				s[d.name] = d
				return
			}
			if d.node.Kind == "function_signature" {
				return
			}
			s[d.name] = &decl{kind: declOther, name: d.name, node: d.node}
			return
		}
		s[d.name] = d
	}
	switch {
	case isFunction(n):
		if n.Kind == "function_expression" {
			if name := n.Fields["name"]; name != nil {
				add(&decl{kind: declFunction, name: name.Text, node: n})
			}
		}
		if p := n.Fields["parameter"]; p != nil {
			add(&decl{kind: declParameter, name: p.Text, node: n})
		}
		for i, p := range parameters(n) {
			pattern, typ, value := p, (*parse.Node)(nil), (*parse.Node)(nil)
			switch p.Kind {
			case "required_parameter", "optional_parameter":
				pattern, typ, value = p.Fields["pattern"], p.Fields["type"], p.Fields["value"]
			case "assignment_pattern":
				pattern, value = p.Fields["left"], p.Fields["right"]
			}
			bind(pattern, nil, value, func(name string, path []string, fallback *parse.Node) {
				add(&decl{kind: declParameter, name: name, node: n, typ: typ, path: path, fallback: fallback, index: i})
			})
		}
		// var reaches the whole function.
		u.hoisted(n.Fields["body"], add)
	case n.Kind == "for_in_statement":
		kind := declLoop
		if !hasToken(n, "of") {
			kind = declOther
		}
		bind(n.Fields["left"], nil, nil, func(name string, path []string, fallback *parse.Node) {
			add(&decl{kind: kind, name: name, node: n, value: n.Fields["right"], path: path, fallback: fallback, constant: true})
		})
	case n.Kind == "catch_clause":
		bind(n.Fields["parameter"], nil, nil, func(name string, _ []string, _ *parse.Node) {
			add(&decl{kind: declOther, name: name, node: n})
		})
	default:
		if n.Kind == "program" {
			u.hoisted(n, add)
		}
		for _, c := range n.Children {
			u.declare(c, add)
		}
	}
	return s
}

// hoisted declares the `var` names of nested blocks.
func (u *unit) hoisted(n *parse.Node, add func(*decl)) {
	if n == nil {
		return
	}
	for _, c := range n.Children {
		if isFunction(c) || c.Kind == "class_declaration" || c.Kind == "class" {
			continue
		}
		if c.Kind == "variable_declaration" && n.Kind != "program" {
			u.declare(c, add)
			continue
		}
		u.hoisted(c, add)
	}
}

// parameters are a function's written parameters, without a `this` type.
func parameters(fn *parse.Node) []*parse.Node {
	var out []*parse.Node
	for _, p := range children(fn.Fields["parameters"]) {
		if pattern := p.Fields["pattern"]; pattern != nil && pattern.Kind == "this" {
			continue
		}
		out = append(out, p)
	}
	return out
}

func (u *unit) declare(n *parse.Node, add func(*decl)) {
	switch n.Kind {
	case "export_statement":
		if d := n.Fields["declaration"]; d != nil {
			u.declare(d, add)
		} else if v := n.Fields["value"]; v != nil && (isFunction(v) || v.Kind == "class") && v.Fields["name"] != nil {
			u.declare(v, add)
		}
	case "function_declaration", "generator_function_declaration", "function_expression":
		if name := n.Fields["name"]; name != nil {
			add(&decl{kind: declFunction, name: name.Text, node: n})
		}
	case "function_signature":
		if name := n.Fields["name"]; name != nil {
			add(&decl{kind: declOther, name: name.Text, node: n})
		}
	case "class_declaration", "abstract_class_declaration", "class":
		if name := n.Fields["name"]; name != nil {
			add(&decl{kind: declClass, name: name.Text, node: n})
		}
	case "enum_declaration":
		if name := n.Fields["name"]; name != nil {
			add(&decl{kind: declEnum, name: name.Text, node: n})
		}
	case "lexical_declaration", "variable_declaration":
		constant := hasToken(n, "const")
		for _, c := range children(n) {
			if c.Kind != "variable_declarator" {
				continue
			}
			bind(c.Fields["name"], nil, nil, func(name string, path []string, fallback *parse.Node) {
				add(&decl{kind: declVariable, name: name, node: c, value: c.Fields["value"], typ: c.Fields["type"], path: path, fallback: fallback, constant: constant})
			})
		}
	case "import_statement":
		u.imports(n, add)
	}
}

func (u *unit) imports(n *parse.Node, add func(*decl)) {
	module, ok := literal(n.Fields["source"])
	typeOnly := hasToken(n, "type")
	if !ok {
		// import x = require("m")
		for _, c := range n.Children {
			if c.Kind != "import_require_clause" {
				continue
			}
			if m, ok := literal(c.Fields["source"]); ok && len(c.Children) > 0 {
				add(&decl{kind: declImport, name: c.Children[0].Text, node: n, module: m, export: "*"})
			}
		}
		return
	}
	named := func(name, export string, typed bool) {
		add(&decl{kind: declImport, name: name, node: n, module: module, export: export, typeOnly: typeOnly || typed})
	}
	for _, clause := range n.Children {
		if clause.Kind != "import_clause" {
			continue
		}
		for _, c := range clause.Children {
			switch c.Kind {
			case "identifier":
				named(c.Text, "default", false)
			case "namespace_import":
				for _, i := range c.Children {
					named(i.Text, "*", false)
				}
			case "named_imports":
				for _, s := range c.Children {
					if s.Kind != "import_specifier" || s.Fields["name"] == nil {
						continue
					}
					export := keyOf(s.Fields["name"])
					name := export
					if a := s.Fields["alias"]; a != nil {
						name = a.Text
					}
					named(name, export, hasToken(s, "type"))
				}
			}
		}
	}
}

// bind reports the names of a pattern with the way to each.
func bind(n *parse.Node, path []string, fallback *parse.Node, name func(string, []string, *parse.Node)) {
	if n == nil {
		return
	}
	step := func(s string) []string { return append(path[:len(path):len(path)], s) }
	switch n.Kind {
	case "identifier", "shorthand_property_identifier_pattern":
		name(n.Text, path, fallback)
	case "object_pattern":
		for _, c := range children(n) {
			switch c.Kind {
			case "shorthand_property_identifier_pattern":
				name(c.Text, step(c.Text), nil)
			case "object_assignment_pattern":
				if left := c.Fields["left"]; left != nil {
					name(left.Text, step(left.Text), c.Fields["right"])
				}
			case "pair_pattern":
				key, value := keyOf(c.Fields["key"]), c.Fields["value"]
				if key == "" {
					key = "?"
				}
				if value != nil && value.Kind == "assignment_pattern" {
					bind(value.Fields["left"], step(key), value.Fields["right"], name)
				} else {
					bind(value, step(key), nil, name)
				}
			case "rest_pattern":
				if len(c.Children) == 1 {
					bind(c.Children[0], step(rest), nil, name)
				}
			}
		}
	case "array_pattern":
		// A hole has no node, so its places are not known.
		list := children(n)
		commas := 0
		for _, t := range n.Tokens {
			if t == "," {
				commas++
			}
		}
		for i, c := range list {
			at := "#" + strconv.Itoa(i)
			if commas >= len(list) {
				at = "?"
			}
			if c.Kind == "assignment_pattern" {
				bind(c.Fields["left"], step(at), c.Fields["right"], name)
			} else if c.Kind == "rest_pattern" {
				bind(c.Children[0], step(rest), nil, name)
			} else {
				bind(c, step(at), nil, name)
			}
		}
	case "rest_pattern":
		if len(n.Children) == 1 {
			bind(n.Children[0], step(rest), nil, name)
		}
	}
}

// fills are the methods that change a list, a Set or a Map.
var fills = setOf("push", "unshift", "splice", "add", "set", "fill", "pop", "shift", "delete", "clear")

// writes finds what the file's statements change: names that get another
// value and objects that get or lose a member.
func (u *unit) writes() {
	if u.written != nil {
		return
	}
	u.written, u.reassigned, u.later = map[*decl]bool{}, map[*decl]bool{}, map[*decl][]*parse.Node{}
	u.filled = map[*decl][]*parse.Node{}
	mark := func(target *parse.Node) {
		target = plain(target)
		if target == nil {
			return
		}
		if target.Kind == "identifier" {
			if d := u.lookup(target, target.Text); d != nil {
				u.reassigned[d] = true
			}
			return
		}
		if target.Kind == "object_pattern" || target.Kind == "array_pattern" {
			bind(target, nil, nil, func(name string, _ []string, _ *parse.Node) {
				if d := u.lookup(target, name); d != nil {
					u.reassigned[d] = true
				}
			})
			return
		}
		root := target
		for root != nil && (root.Kind == "member_expression" || root.Kind == "subscript_expression") {
			root = plain(root.Fields["object"])
		}
		if root != nil && root != target && root.Kind == "identifier" {
			if d := u.lookup(root, root.Text); d != nil {
				u.written[d] = true
			}
		}
	}
	var visit func(*parse.Node)
	visit = func(n *parse.Node) {
		switch n.Kind {
		case "assignment_expression":
			if left := plain(n.Fields["left"]); left != nil && left.Kind == "identifier" {
				if d := u.lookup(left, left.Text); d != nil && d.kind == declVariable && !d.constant && len(d.path) == 0 {
					// A name that starts empty and gets its value later.
					u.later[d] = append(u.later[d], n.Fields["right"])
					break
				}
			}
			mark(n.Fields["left"])
		case "augmented_assignment_expression":
			mark(n.Fields["left"])
		case "update_expression":
			mark(n.Fields["argument"])
		case "unary_expression":
			if hasToken(n, "delete") {
				mark(n.Fields["argument"])
			}
		case "call_expression":
			c := calleeOf(n)
			if c != nil && c.Kind == "member_expression" && fills[nameOf(c)] {
				root := plain(c.Fields["object"])
				for root != nil && (root.Kind == "member_expression" || root.Kind == "subscript_expression") {
					root = plain(root.Fields["object"])
				}
				if root != nil && root.Kind == "identifier" {
					if d := u.lookup(root, root.Text); d != nil {
						u.filled[d] = append(u.filled[d], plain(c.Fields["object"]))
					}
				}
			}
			if c != nil && c.Kind == "member_expression" && c.Fields["object"].Text == "Object" && (nameOf(c) == "assign" || nameOf(c) == "defineProperty" || nameOf(c) == "defineProperties") {
				if args := argumentsOf(n); len(args) > 0 && plain(args[0]).Kind == "identifier" {
					if d := u.lookup(args[0], plain(args[0]).Text); d != nil {
						u.written[d] = true
					}
				}
			}
		}
		for _, c := range n.Children {
			visit(c)
		}
	}
	visit(u.root)
}
