package golang

import (
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// This file states the owner type of a store-position use of a field name
// where the syntax of the file proves it (row RN-owners of
// docs/lang/go-routes.md; contract rows GR-F1, GR-F2): `T{f: v}`,
// `&T{f: v}`, an element of a typed slice, array or map literal whose type
// is elided, and `x.f = v` with x a receiver, parameter or local whose
// declaration states its type. A store whose owner is not proven here
// keeps counting for every struct (row RN-stores).
//
// Types in Go are static: a name's type is the one its declaration gives
// it, whatever is assigned later. The reading therefore needs only the
// declaration in scope, never the order of the assignments.

// ownerKind says how much of a type the syntax states.
type ownerKind int

const (
	ownerUnknown ownerKind = iota
	// ownerNamed is a package-level type name T or pkg.T, or a field path
	// below one.
	ownerNamed
	// ownerStruct is an anonymous struct type (node).
	ownerStruct
	// ownerList is a slice or array (elem), ownerMap a map (key, elem).
	ownerList
	ownerMap
)

// ownerType is a statically known type; pointers are dropped (a field
// selector and an elided &T element see through one).
type ownerType struct {
	kind ownerKind
	name string
	path []string
	// generic marks an instantiated type: its fields and elements may have
	// the type of a type argument.
	generic bool
	// param marks a type parameter (kind ownerUnknown).
	param     bool
	node      *parse.Node
	key, elem *ownerType
	// selected are, for a variable whose type is not stated, the field and
	// method names the code selects on it, and fields and elem the types
	// of its fields and elements, each unknown in the same way: every
	// expression that reaches this value has the one static type, so the
	// type has every one of these names.
	selected map[string]bool
	fields   map[string]*ownerType
	// from is, for a value of unstated type that a call of another package's
	// function gives (its fields, elements and method results included),
	// that function as pkg.F.
	from string
}

// ownerNone is a type nothing is known of.
var ownerNone = &ownerType{}

// unstated is a new type of kind ownerUnknown that collects the names
// selected on it.
func unstated() *ownerType { return &ownerType{selected: map[string]bool{}} }

// ownerScope is one lexical block: the types of the variables it declares
// (unstated for a variable whose type the syntax does not give).
type ownerScope struct {
	parent *ownerScope
	vars   map[string]*ownerType
	// types are the types declared in a block of a function: the type node,
	// nil for an alias.
	types map[string]*parse.Node
}

// localStruct is the struct type a function-local declaration in scope
// gives the type name t (nil: none, or no struct type).
func (s *ownerScope) localStruct(t *parse.Node) *parse.Node {
	if t == nil || t.Kind != "type_identifier" {
		return nil
	}
	for ; s != nil; s = s.parent {
		if n, ok := s.types[t.Text]; ok {
			if n != nil && n.Kind == "struct_type" {
				return n
			}
			return nil
		}
	}
	return nil
}

func (s *ownerScope) declare(name string, t *ownerType) {
	if name == "" || name == "_" {
		return
	}
	if t == nil || t == ownerNone {
		t = unstated()
	}
	s.vars[name] = t
}

func (s *ownerScope) lookup(name string) *ownerType {
	for ; s != nil; s = s.parent {
		if t, ok := s.vars[name]; ok {
			return t
		}
	}
	return ownerNone
}

// declared reports a variable of that name in scope.
func (s *ownerScope) declared(name string) bool {
	for ; s != nil; s = s.parent {
		if _, ok := s.vars[name]; ok {
			return true
		}
	}
	return false
}

func (s *ownerScope) child() *ownerScope {
	return &ownerScope{parent: s, vars: map[string]*ownerType{}}
}

// ownerPredeclared are the predeclared types a field may have without
// being a router type (a field of one of them never makes two struct types
// identical when the other's is a router).
var ownerPredeclared = map[string]bool{
	"bool": true, "string": true, "error": true, "any": true, "byte": true, "rune": true, "uintptr": true,
	"int": true, "int8": true, "int16": true, "int32": true, "int64": true,
	"uint": true, "uint8": true, "uint16": true, "uint32": true, "uint64": true,
	"float32": true, "float64": true, "complex64": true, "complex128": true,
}

// storeOwners reads the owners of a file's store positions.
type storeOwners struct {
	// hidden are the names the file declares as a type parameter or a
	// local type anywhere: such a name proves no package-level type.
	hidden map[string]bool
	// generic are the type parameters among them.
	generic map[string]bool
	// basic are those of the function walked that allow predeclared types
	// only ([T int | string]); any reports that it has another one, a generic
	// receiver's included, and open are the *x targets inside such a
	// function: a value there may have the type an instantiation gives.
	basic map[string]bool
	any   bool
	open  map[*parse.Node]bool
	// stated are the owner types of the store positions met: the target's
	// selector or the keyed element. none are the positions that store in
	// no field a router or a struct may be read from: a keyed element of a
	// slice, array or map literal, whose key is an expression, and a store
	// of a value of an unnamed type no router field takes (plainValue).
	stated map[*parse.Node]*ownerType
	none   map[*parse.Node]bool
	// through names, for a target *y.f, the field f, y being no name the
	// file leaves undeclared (a package or a variable of another file).
	through map[*parse.Node]string
}

// hiddenTypes lists the type parameters (a generic receiver's included)
// and the types declared inside functions of a file.
func hiddenTypes(root *parse.Node) map[string]bool {
	out := map[string]bool{}
	var walk func(n *parse.Node, local bool)
	walk = func(n *parse.Node, local bool) {
		switch n.Kind {
		case "function_declaration", "method_declaration":
			for _, name := range typeParams(n) {
				out[name] = true
			}
			if n.Kind == "method_declaration" {
				for _, name := range receiverParams(n) {
					out[name] = true
				}
			}
			local = true
		case "func_literal":
			local = true
		case "type_spec", "type_alias":
			if local {
				out[facts.Text(n.Fields["name"])] = true
			}
		}
		for _, ch := range n.Children {
			walk(ch, local)
		}
	}
	walk(root, false)
	return out
}

// typeParamNames lists the names a file declares as type parameters and
// never as a type.
func typeParamNames(root *parse.Node) map[string]bool {
	out, types := map[string]bool{}, map[string]bool{}
	var walk func(n *parse.Node)
	walk = func(n *parse.Node) {
		switch n.Kind {
		case "function_declaration", "type_spec", "type_alias":
			for _, name := range typeParams(n) {
				out[name] = true
			}
			if n.Kind != "function_declaration" {
				types[facts.Text(n.Fields["name"])] = true
			}
		case "method_declaration":
			for _, name := range receiverParams(n) {
				out[name] = true
			}
		}
		for _, ch := range n.Children {
			walk(ch)
		}
	}
	walk(root)
	for name := range types {
		delete(out, name)
	}
	return out
}

// receiverParams are the type parameters a method's receiver names.
func receiverParams(method *parse.Node) []string {
	var out []string
	var args func(x *parse.Node)
	args = func(x *parse.Node) {
		if x == nil {
			return
		}
		if x.Kind == "type_arguments" {
			out = append(out, typeNames(x)...)
			return
		}
		for _, ch := range x.Children {
			args(ch)
		}
	}
	args(method.Fields["receiver"])
	return out
}

// basicParams are the type parameters of a function declaration that are
// constrained to predeclared types; any reports another one.
func basicParams(fn *parse.Node) (basic map[string]bool, any bool) {
	basic = map[string]bool{}
	list := fn.Fields["type_parameters"]
	if list == nil {
		return basic, false
	}
	for _, p := range kids(list) {
		if !basicConstraint(p.Fields["type"]) {
			any = true
			continue
		}
		for _, name := range identifiers(p) {
			basic[name] = true
		}
	}
	return basic, any
}

// basicConstraint reports a constraint written as a union of predeclared
// types that are no interface, each with or without ~.
func basicConstraint(n *parse.Node) bool {
	found := false
	var only func(n *parse.Node) bool
	only = func(n *parse.Node) bool {
		if n == nil {
			return false
		}
		switch n.Kind {
		case "type_identifier":
			found = true
			return ownerPredeclared[n.Text] && n.Text != "any" && n.Text != "error"
		case "type_constraint", "type_elem", "negated_type":
			for _, ch := range kids(n) {
				if !only(ch) {
					return false
				}
			}
			return true
		}
		return false
	}
	return only(n) && found
}

// typeNames are the type identifiers of a subtree.
func typeNames(n *parse.Node) []string {
	var out []string
	if n.Kind == "type_identifier" || n.Kind == "identifier" {
		out = append(out, n.Text)
	}
	for _, ch := range n.Children {
		out = append(out, typeNames(ch)...)
	}
	return out
}

// of is the type a type expression states.
func (o *storeOwners) of(t *parse.Node) *ownerType {
	for t != nil && (t.Kind == "pointer_type" || t.Kind == "parenthesized_type") {
		t = firstChild(t)
	}
	if t == nil {
		return ownerNone
	}
	switch t.Kind {
	case "type_identifier":
		if o.basic[t.Text] {
			return &ownerType{kind: ownerNamed, name: "int"}
		}
		if o.generic[t.Text] {
			return &ownerType{param: true}
		}
		if o.hidden[t.Text] {
			return ownerNone
		}
		return &ownerType{kind: ownerNamed, name: t.Text}
	case "qualified_type":
		pkg, name := facts.Text(t.Fields["package"]), facts.Text(t.Fields["name"])
		if pkg == "" || name == "" {
			return ownerNone
		}
		return &ownerType{kind: ownerNamed, name: pkg + "." + name}
	case "generic_type":
		if g := o.of(t.Fields["type"]); g.kind == ownerNamed {
			g.generic = true
			return g
		}
		return ownerNone
	case "struct_type":
		return &ownerType{kind: ownerStruct, node: t}
	case "slice_type", "array_type", "implicit_length_array_type":
		return &ownerType{kind: ownerList, elem: o.of(t.Fields["element"])}
	case "map_type":
		return &ownerType{kind: ownerMap, key: o.of(t.Fields["key"]), elem: o.of(t.Fields["value"])}
	}
	return ownerNone
}

// literalType is the type a composite literal's type expression states. A
// struct type declared in the function has no name another file could use:
// it is a type of unstated name that has the fields its declaration names.
func (o *storeOwners) literalType(t *parse.Node, s *ownerScope) *ownerType {
	if t == nil {
		return ownerNone
	}
	switch t.Kind {
	case "pointer_type", "parenthesized_type":
		return o.literalType(firstChild(t), s)
	case "slice_type", "array_type", "implicit_length_array_type":
		return &ownerType{kind: ownerList, elem: o.literalType(t.Fields["element"], s)}
	case "map_type":
		return &ownerType{kind: ownerMap, key: o.literalType(t.Fields["key"], s), elem: o.literalType(t.Fields["value"], s)}
	}
	if st := s.localStruct(t); st != nil {
		local := unstated()
		for _, name := range structFieldNames(st) {
			local.selected[name] = true
		}
		return local
	}
	return o.of(t)
}

// structFieldNode is the declared type node of field name of an anonymous
// struct (nil: not declared directly, so it may be promoted).
func structFieldNode(st *parse.Node, name string) *parse.Node {
	for _, list := range st.Children {
		if list.Kind != "field_declaration_list" {
			continue
		}
		for _, f := range kids(list) {
			if f.Kind != "field_declaration" {
				continue
			}
			for _, c := range f.Children {
				if c.Kind == "field_identifier" && c.Text == name {
					return f.Fields["type"]
				}
			}
		}
	}
	return nil
}

// structFieldNames are the names of the named fields of a struct type.
func structFieldNames(st *parse.Node) []string {
	var out []string
	for _, list := range st.Children {
		if list.Kind != "field_declaration_list" {
			continue
		}
		for _, f := range kids(list) {
			if f.Kind != "field_declaration" {
				continue
			}
			for _, c := range f.Children {
				if c.Kind == "field_identifier" && c.Text != "_" {
					out = append(out, c.Text)
				}
			}
		}
	}
	return out
}

// plainStruct reports an anonymous struct type whose every field has a
// plainFieldType: no struct with a router field is identical to it.
func (o *storeOwners) plainStruct(st *parse.Node) bool {
	for _, list := range st.Children {
		if list.Kind != "field_declaration_list" {
			continue
		}
		for _, f := range kids(list) {
			if f.Kind == "field_declaration" && !o.plainFieldType(f.Fields["type"]) {
				return false
			}
		}
	}
	return true
}

// plainFieldType reports a field type that is no router type under any
// name: a predeclared type, a slice, array, map, channel, function or
// struct type, or a pointer to one. A struct type with such a field f is
// never identical to one whose field f is a router, so no conversion or
// assignment turns one into the other (Go specification, Type identity).
func (o *storeOwners) plainFieldType(t *parse.Node) bool {
	for t != nil && (t.Kind == "pointer_type" || t.Kind == "parenthesized_type") {
		t = firstChild(t)
	}
	if t == nil {
		return false
	}
	switch t.Kind {
	case "type_identifier":
		return ownerPredeclared[t.Text] && !o.hidden[t.Text]
	case "slice_type", "array_type", "map_type", "channel_type", "function_type", "struct_type":
		return true
	}
	return false
}

// expr is the static type of an expression.
func (o *storeOwners) expr(n *parse.Node, s *ownerScope) *ownerType {
	if n == nil {
		return ownerNone
	}
	switch n.Kind {
	case "identifier":
		return s.lookup(n.Text)
	case "parenthesized_expression":
		return o.expr(firstChild(n), s)
	case "unary_expression":
		if op := operator(n); op == "&" || op == "*" {
			return o.expr(n.Fields["operand"], s)
		}
	case "composite_literal":
		return o.of(n.Fields["type"])
	case "type_assertion_expression":
		return o.of(n.Fields["type"])
	case "selector_expression":
		return o.field(o.expr(n.Fields["operand"], s), facts.Text(n.Fields["field"]))
	case "index_expression":
		return o.expr(n.Fields["operand"], s).element()
	case "type_conversion_expression":
		return o.result(n, s)
	case "call_expression":
		if f := n.Fields["function"]; f != nil && f.Kind == "identifier" && f.Text == "new" && !s.declared("new") {
			if a := firstChild(n.Fields["arguments"]); a != nil && !s.declared(a.Text) {
				return o.of(a)
			}
		}
		if from := o.from(n, s); from != "" {
			t := unstated()
			t.from = from
			return t
		}
	}
	return ownerNone
}

// from is the function pkg.F a call's result comes from (ownerType.from):
// the called one, or the one that gave the value whose method is called.
func (o *storeOwners) from(call *parse.Node, s *ownerScope) string {
	if call.Kind == "type_conversion_expression" {
		// pkg.F[A](x), or a conversion to pkg.T[A].
		t := call.Fields["type"]
		if t != nil && t.Kind == "generic_type" {
			t = t.Fields["type"]
		}
		if t != nil && t.Kind == "qualified_type" {
			return facts.Text(t.Fields["package"]) + "." + facts.Text(t.Fields["name"])
		}
		return ""
	}
	f := call.Fields["function"]
	for f != nil && (f.Kind == "parenthesized_expression" || f.Kind == "index_expression" || f.Kind == "type_instantiation_expression") {
		f = firstChild(f)
	}
	if f == nil || f.Kind != "selector_expression" {
		return ""
	}
	x := f.Fields["operand"]
	if x != nil && x.Kind == "identifier" && !s.declared(x.Text) {
		return x.Text + "." + facts.Text(f.Fields["field"])
	}
	return o.expr(x, s).from
}

// plainValue reports a value whose static type is an unnamed one that is
// not assignable to a pointer to a named type, to a struct or to a router
// interface: a string, number or boolean literal, a binary expression, an
// arithmetic or logical unary one, a function literal, a call of append or
// make, and a slice, array, map or value of a predeclared type that is no
// interface (a literal, or a name declared with such a type).
func (o *storeOwners) plainValue(n *parse.Node, s *ownerScope) bool {
	for n != nil && n.Kind == "parenthesized_expression" {
		n = firstChild(n)
	}
	if n == nil {
		return false
	}
	switch n.Kind {
	case "interpreted_string_literal", "raw_string_literal", "int_literal", "float_literal", "imaginary_literal", "rune_literal", "binary_expression", "func_literal", "true", "false":
		return true
	case "unary_expression":
		if op := operator(n); op == "!" || op == "-" || op == "+" || op == "^" {
			return true
		}
	}
	if n.Kind == "call_expression" {
		f := n.Fields["function"]
		return f != nil && f.Kind == "identifier" && (f.Text == "append" || f.Text == "make") && !s.declared(f.Text)
	}
	t := o.expr(n, s)
	return t.kind == ownerList || t.kind == ownerMap ||
		t.kind == ownerNamed && len(t.path) == 0 && ownerPredeclared[t.name] && t.name != "any" && t.name != "error"
}

// result is the type of one of several values an expression gives: a
// call's results have a type each.
func (o *storeOwners) result(n *parse.Node, s *ownerScope) *ownerType {
	t := unstated()
	if n != nil && (n.Kind == "call_expression" || n.Kind == "type_conversion_expression") {
		t.from = o.from(n, s)
	}
	return t
}

// below is the type of a field or element of a named type.
func (t *ownerType) below(step string) *ownerType {
	if t.generic {
		return ownerNone
	}
	return &ownerType{kind: ownerNamed, name: t.name, path: append(append([]string(nil), t.path...), step)}
}

// element is the type of a value of a slice, array or map.
func (t *ownerType) element() *ownerType {
	if t.kind == ownerUnknown && t.selected != nil && t.elem == nil {
		t.elem = unstated()
		t.elem.from = t.from
	}
	if t.kind == ownerNamed {
		return t.below(facts.GoElementStep)
	}
	if t.elem == nil {
		return ownerNone
	}
	return t.elem
}

// field is the type of x.name with x of type t.
func (o *storeOwners) field(t *ownerType, name string) *ownerType {
	switch t.kind {
	case ownerUnknown:
		if t.selected == nil {
			return ownerNone
		}
		if t.fields == nil {
			t.fields = map[string]*ownerType{}
		}
		if t.fields[name] == nil {
			t.fields[name] = unstated()
			t.fields[name].from = t.from
		}
		return t.fields[name]
	case ownerNamed:
		return t.below(name)
	case ownerStruct:
		if f := structFieldNode(t.node, name); f != nil {
			return o.of(f)
		}
	}
	return ownerNone
}

// walk visits n in scope s, declaring names as their statements run.
func (o *storeOwners) walk(n *parse.Node, s *ownerScope) {
	if n == nil {
		return
	}
	each := func(s *ownerScope) {
		for _, ch := range n.Children {
			o.walk(ch, s)
		}
	}
	target := func(x *parse.Node) {
		for x != nil && x.Kind == "parenthesized_expression" {
			x = firstChild(x)
		}
		if x != nil && x.Kind == "selector_expression" {
			o.stated[x] = o.expr(x.Fields["operand"], s)
		}
		if x = dereference(x); x != nil {
			sel := x.Fields["operand"]
			for sel != nil && sel.Kind == "parenthesized_expression" {
				sel = firstChild(sel)
			}
			o.stated[x], o.open[x] = o.expr(sel, s), o.any
			if sel != nil && sel.Kind == "selector_expression" {
				if y := sel.Fields["operand"]; y != nil && (y.Kind != "identifier" || s.declared(y.Text)) {
					o.through[x] = facts.Text(sel.Fields["field"])
				}
			}
		}
	}
	switch n.Kind {
	case "function_declaration", "method_declaration", "func_literal":
		if n.Kind != "func_literal" {
			o.basic, o.any = basicParams(n)
			o.any = o.any || n.Kind == "method_declaration" && len(receiverParams(n)) > 0
			defer func() { o.basic, o.any = nil, false }()
		}
		// Receiver, parameters and results share the body's block.
		in := s.child()
		o.params(n.Fields["receiver"], in)
		o.params(n.Fields["parameters"], in)
		if r := n.Fields["result"]; r != nil && r.Kind == "parameter_list" {
			o.params(r, in)
		}
		if body := n.Fields["body"]; body != nil {
			for _, ch := range body.Children {
				o.walk(ch, in)
			}
		}
		return
	case "block", "if_statement", "for_statement", "expression_switch_statement", "select_statement", "expression_case", "default_case", "communication_case":
		each(s.child())
		return
	case "type_switch_statement":
		in := s.child()
		for _, ch := range n.Children {
			if ch == n.Fields["alias"] {
				// Its type differs per clause.
				for _, x := range append(valueNodes(ch), ch) {
					if x.Kind == "identifier" {
						in.vars[x.Text] = ownerNone
					}
				}
				continue
			}
			o.walk(ch, in)
		}
		return
	case "type_case":
		each(s.child())
		return
	case "var_spec":
		for _, ch := range n.Children {
			if ch.Kind != "identifier" {
				o.walk(ch, s)
			}
		}
		names := identifiers(n)
		vals := valueNodes(n.Fields["value"])
		types := make([]*ownerType, len(names))
		for i := range names {
			if t := n.Fields["type"]; t != nil {
				types[i] = o.of(t)
			} else if len(vals) == len(names) {
				types[i] = o.expr(vals[i], s)
			} else if len(vals) == 1 {
				types[i] = o.result(vals[0], s)
			}
		}
		for i, name := range names {
			s.declare(name, types[i])
		}
		return
	case "const_spec":
		each(s)
		for _, name := range identifiers(n) {
			s.declare(name, nil)
		}
		return
	case "short_var_declaration":
		o.walk(n.Fields["right"], s)
		left, vals := kids(n.Fields["left"]), valueNodes(n.Fields["right"])
		types := make([]*ownerType, len(left))
		for i := range left {
			if len(vals) == len(left) {
				types[i] = o.expr(vals[i], s)
			} else if len(vals) == 1 {
				types[i] = o.result(vals[0], s)
			}
		}
		for i, x := range left {
			if _, again := s.vars[x.Text]; again {
				// := assigns a name the block already declares.
				continue
			}
			s.declare(x.Text, types[i])
		}
		return
	case "range_clause":
		o.walk(n.Fields["right"], s)
		left := kids(n.Fields["left"])
		define := false
		for _, tok := range n.Tokens {
			define = define || tok == ":="
		}
		if !define {
			for _, x := range left {
				target(x)
				o.walk(x, s)
			}
			return
		}
		t := o.expr(n.Fields["right"], s)
		for i, x := range left {
			var elem *ownerType
			if i == 1 {
				elem = t.element()
			}
			s.declare(x.Text, elem)
		}
		return
	case "receive_statement":
		o.walk(n.Fields["right"], s)
		define := false
		for _, tok := range n.Tokens {
			define = define || tok == ":="
		}
		for _, x := range kids(n.Fields["left"]) {
			if define {
				s.declare(x.Text, nil)
				continue
			}
			target(x)
			o.walk(x, s)
		}
		return
	case "assignment_statement":
		left, vals := kids(n.Fields["left"]), valueNodes(n.Fields["right"])
		for i, x := range left {
			target(x)
			if len(vals) == len(left) && facts.Text(n.Fields["operator"]) != ":=" && isAssign(n) && o.plainValue(vals[i], s) {
				for x != nil && x.Kind == "parenthesized_expression" {
					x = firstChild(x)
				}
				o.none[x] = true
			}
		}
	case "inc_statement", "dec_statement":
		target(firstChild(n))
	case "unary_expression":
		if operator(n) == "&" {
			target(n.Fields["operand"])
		}
	case "selector_expression":
		if t := o.expr(n.Fields["operand"], s); t.kind == ownerUnknown && t.selected != nil {
			t.selected[facts.Text(n.Fields["field"])] = true
		}
	case "type_spec", "type_alias":
		if s.parent != nil {
			if s.types == nil {
				s.types = map[string]*parse.Node{}
			}
			s.types[facts.Text(n.Fields["name"])] = nil
			if n.Kind == "type_spec" {
				s.types[facts.Text(n.Fields["name"])] = n.Fields["type"]
			}
		}
	case "composite_literal":
		o.literal(n.Fields["body"], o.literalType(n.Fields["type"], s), s)
		return
	case "literal_value":
		o.literal(n, ownerNone, s)
		return
	}
	each(s)
}

// params declares a parameter list's names.
func (o *storeOwners) params(list *parse.Node, s *ownerScope) {
	for _, p := range kids(list) {
		var t *ownerType
		switch p.Kind {
		case "parameter_declaration":
			t = o.of(p.Fields["type"])
		case "variadic_parameter_declaration":
			t = &ownerType{kind: ownerList, elem: o.of(p.Fields["type"])}
		default:
			continue
		}
		for _, name := range identifiers(p) {
			s.declare(name, t)
		}
	}
}

// plainElements reports a composite literal body whose every element is a
// value no router field takes (plainValue).
func (o *storeOwners) plainElements(body *parse.Node, s *ownerScope) bool {
	for _, el := range kids(body) {
		for el != nil && el.Kind == "literal_element" {
			el = firstChild(el)
		}
		if el != nil && el.Kind != "comment" && !o.plainValue(el, s) {
			return false
		}
	}
	return true
}

// literal reads a composite literal's elements with the literal's type.
func (o *storeOwners) literal(body *parse.Node, t *ownerType, s *ownerScope) {
	element := func(el *parse.Node, t *ownerType) {
		for el != nil && el.Kind == "literal_element" {
			el = firstChild(el)
		}
		if el != nil && el.Kind == "literal_value" {
			if t == nil {
				t = ownerNone
			}
			o.literal(el, t, s)
			return
		}
		o.walk(el, s)
	}
	if positional(body) {
		o.stated[body] = t
		o.none[body] = o.plainElements(body, s)
	}
	for _, el := range kids(body) {
		if el.Kind != "keyed_element" {
			// A positional element: a list's elided literal takes the
			// element type; a struct's cannot elide its type.
			var et *ownerType
			switch t.kind {
			case ownerList:
				et = t.elem
			case ownerNamed:
				// A defined slice or array type; a struct has no
				// element step.
				et = t.below(facts.GoElementStep)
			}
			element(el, et)
			continue
		}
		k, v := firstChild(el), el.Fields["value"]
		if v == nil {
			if ks := kids(el); len(ks) > 1 {
				v = ks[len(ks)-1]
			}
		}
		for k != nil && k.Kind == "literal_element" {
			k = firstChild(k)
		}
		switch t.kind {
		case ownerList:
			o.none[el] = true
			o.walk(k, s)
			element(v, t.elem)
			continue
		case ownerMap:
			o.none[el] = true
			element(k, t.key)
			element(v, t.elem)
			continue
		}
		if k != nil && (k.Kind == "identifier" || k.Kind == "field_identifier") {
			o.stated[el] = t
			if w := v; w != nil {
				for w.Kind == "literal_element" && firstChild(w) != nil {
					w = firstChild(w)
				}
				if o.plainValue(w, s) {
					o.none[el] = true
				}
			}
		} else {
			o.walk(k, s)
		}
		// An elided literal is an element: only a map, slice or array type
		// lets its elements leave their type out.
		var et *ownerType
		if t.kind == ownerNamed {
			et = t.below(facts.GoElementStep)
		}
		element(v, et)
	}
}

// ownerSelected bounds the selected names stated of one owner: one name the
// struct lacks decides, so a few suffice.
const ownerSelected = 12

// readStores splits a file's store positions (row RN-stores) into those
// whose owner type the syntax proves (owned, row RN-owners: owner text to
// field names; an owner of unstated type is named by the names selected on
// it) and the counts of the others. kept reports the positions
// the route payload keeps as writes the link pass reads (nil: none).
func readStores(root *parse.Node, kept func(*parse.Node) bool) (owned map[string][]string, unproven map[string]int) {
	unproven = map[string]int{}
	seen := map[string]map[string]bool{}
	o := &storeOwners{hidden: hiddenTypes(root), generic: typeParamNames(root), open: map[*parse.Node]bool{}, stated: map[*parse.Node]*ownerType{}, none: map[*parse.Node]bool{}, through: map[*parse.Node]string{}}
	o.walk(root, &ownerScope{vars: map[string]*ownerType{}})
	add := func(owner, field string) {
		if seen[owner] == nil {
			seen[owner] = map[string]bool{}
		}
		seen[owner][field] = true
	}
	storePositions(root, kept, func(n *parse.Node, field string) {
		t := o.stated[n]
		if field == facts.GoWholeStore && t != nil && n.Kind == "literal_value" && t.kind == ownerStruct && !o.none[n] && !o.plainStruct(t.node) {
			add(facts.GoShapeOwner+strings.Join(allFieldNames(t.node), " "), field)
			return
		}
		if field == facts.GoWholeStore && t != nil && t.kind == ownerStruct && !o.plainStruct(t.node) {
			// The type has the fields its text declares.
			t = &ownerType{selected: map[string]bool{}}
			for _, name := range structFieldNames(o.stated[n].node) {
				t.selected[name] = true
			}
		}
		switch {
		case n == nil:
			// A reflection lookup by name.
			add(facts.GoReflectOwner, field)
			return
		case o.none[n]:
			return
		case t == nil:
		case field == facts.GoWholeStore && (t.param || t.kind == ownerUnknown && o.open[n]):
			// Any type an instantiation gives.
			add(facts.GoPointerOwner+"?", field)
			return
		case field == facts.GoWholeStore && t.kind == ownerUnknown && o.through[n] != "":
			key := facts.GoPointerOwner + o.through[n]
			if t.from != "" {
				key += "@" + t.from
			}
			add(key, field)
			return
		case field == facts.GoWholeStore && (t.kind == ownerList || t.kind == ownerMap || t.kind == ownerNamed && len(t.path) == 0 && ownerPredeclared[t.name]):
			// No struct.
			return
		case t.kind == ownerUnknown:
			var names []string
			for name := range t.selected {
				if name != field {
					names = append(names, name)
				}
			}
			if sort.Strings(names); len(names) > 0 {
				if len(names) > ownerSelected {
					names = names[:ownerSelected]
				}
				add(facts.GoSelectedOwner+strings.Join(names, ","), field)
				return
			}
		case t.kind == ownerStruct:
			if field == facts.GoWholeStore && o.plainStruct(t.node) {
				return
			}
			if f := structFieldNode(t.node, field); f != nil && o.plainFieldType(f) {
				return
			}
		case t.kind == ownerNamed:
			k := t.name
			if len(t.path) > 0 {
				k += "#" + strings.Join(t.path, ".")
			}
			add(k, field)
			return
		}
		unproven["."+field]++
	})
	if len(seen) > 0 {
		owned = map[string][]string{}
		for k, fields := range seen {
			for f := range fields {
				owned[k] = append(owned[k], f)
			}
			sort.Strings(owned[k])
		}
	}
	return owned, unproven
}

// innerTypes reads a file's local and anonymous struct types (rows RN-inner
// and RN-twins); GoFacts.Structs holds the package-level ones only. fields
// are their fields whose type names types, as "f T" for each type T or
// pkg.T the field's type mentions outside a slice, array, map, channel,
// function or struct type; an embedded field is named by its type. A type
// parameter or a type declared in a function is written "?": its name says
// nothing in another file. shapes are the field names in order,
// space-separated, of each such struct type a router field may belong to.
func innerTypes(root *parse.Node) (fields, shapes []string) {
	o := &storeOwners{hidden: hiddenTypes(root)}
	set, shape := map[string]bool{}, map[string]bool{}
	var walk func(n *parse.Node, top bool)
	walk = func(n *parse.Node, top bool) {
		if n.Kind == "field_declaration" && !top {
			names := fieldNames(n)
			for _, t := range namedTypes(n.Fields["type"], o.hidden) {
				for _, name := range names {
					set[name+" "+t] = true
				}
			}
		}
		if n.Kind == "struct_type" && !top && !o.plainStruct(n) {
			if names := allFieldNames(n); len(names) > 0 {
				shape[strings.Join(names, " ")] = true
			}
		}
		for _, ch := range n.Children {
			// The fields of a package-level `type T struct {...}` are
			// GoStruct's; a struct type nested in one of them is not.
			walk(ch, n.Kind == "source_file" || top && (n.Kind == "type_declaration" || n.Kind == "type_spec" || n.Kind == "struct_type" && ch.Kind == "field_declaration_list" || n.Kind == "field_declaration_list"))
		}
	}
	walk(root, true)
	return sortedNames(set), sortedNames(shape)
}

// allFieldNames are the field names of a struct type in order, "_" and embedded
// fields included.
func allFieldNames(st *parse.Node) []string {
	var names []string
	for _, list := range st.Children {
		if list.Kind != "field_declaration_list" {
			continue
		}
		for _, f := range kids(list) {
			if f.Kind == "field_declaration" {
				names = append(names, fieldNames(f)...)
			}
		}
	}
	return names
}

// fieldNames are the names of a field declaration, an embedded field's its
// type's name.
func fieldNames(f *parse.Node) []string {
	var out []string
	for _, ch := range f.Children {
		if ch.Kind == "field_identifier" {
			out = append(out, ch.Text)
		}
	}
	if out != nil {
		return out
	}
	t := f.Fields["type"]
	for t != nil {
		switch t.Kind {
		case "pointer_type", "parenthesized_type":
			t = firstChild(t)
			continue
		case "generic_type":
			t = t.Fields["type"]
			continue
		case "type_identifier":
			return []string{t.Text}
		case "qualified_type":
			return []string{facts.Text(t.Fields["name"])}
		}
		break
	}
	return nil
}

// namedTypes are the types T and pkg.T a type expression mentions behind
// pointers and in type arguments ("?" for one hidden holds): a pointer that
// a value of the type is, or that an instantiated type holds, may point to
// a struct of one of them.
func namedTypes(t *parse.Node, hidden map[string]bool) []string {
	if t == nil {
		return nil
	}
	switch t.Kind {
	case "type_identifier":
		if hidden[t.Text] {
			return []string{"?"}
		}
		if ownerPredeclared[t.Text] {
			return nil
		}
		return []string{t.Text}
	case "qualified_type":
		return []string{facts.Text(t.Fields["package"]) + "." + facts.Text(t.Fields["name"])}
	case "pointer_type", "parenthesized_type":
		return namedTypes(firstChild(t), hidden)
	case "generic_type":
		out := namedTypes(t.Fields["type"], hidden)
		if args := t.Fields["type_arguments"]; args != nil {
			out = append(out, argumentTypes(args, hidden)...)
		}
		return out
	}
	return nil
}

// argumentTypes are the types T and pkg.T written anywhere in type
// arguments, "?" for one hidden holds.
func argumentTypes(n *parse.Node, hidden map[string]bool) []string {
	switch n.Kind {
	case "type_identifier", "qualified_type":
		return namedTypes(n, hidden)
	}
	var out []string
	for _, ch := range n.Children {
		out = append(out, argumentTypes(ch, hidden)...)
	}
	return out
}

// outsideArgs lists, as "pkg.T A", the types A a file writes as type
// arguments of a qualified type pkg.T (row RN-args): a field of pkg.T may
// hold a pointer to A. A value a function pkg.F[A] gives is not listed: the
// file that calls it names F (ownerType.from), any other one a type.
func outsideArgs(root *parse.Node) []string {
	set, hidden := map[string]bool{}, hiddenTypes(root)
	var walk func(n *parse.Node, called bool)
	walk = func(n *parse.Node, called bool) {
		if base := n.Fields["type"]; !called && n.Kind == "generic_type" && base != nil && base.Kind == "qualified_type" && n.Fields["type_arguments"] != nil {
			name := facts.Text(base.Fields["package"]) + "." + facts.Text(base.Fields["name"])
			for _, a := range argumentTypes(n.Fields["type_arguments"], hidden) {
				set[name+" "+a] = true
			}
		}
		for _, ch := range n.Children {
			// The grammar reads the call pkg.F[A](x) as a conversion.
			walk(ch, n.Kind == "type_conversion_expression" && ch == n.Fields["type"])
		}
	}
	walk(root, false)
	return sortedNames(set)
}

// unvalued lists the package-level names of a file whose value the payload
// does not hold: every variable, and every constant whose value is no
// string-shaped expression of its own (row RN-unvalued).
func unvalued(root *parse.Node) []string {
	set := map[string]bool{}
	var walk func(n *parse.Node)
	walk = func(n *parse.Node) {
		switch n.Kind {
		case "function_declaration", "method_declaration", "func_literal", "type_declaration":
			return
		case "var_spec", "const_spec":
			names := identifiers(n)
			vals := values(n)
			for i, name := range names {
				if name != "_" && (n.Kind == "var_spec" || len(vals) != len(names) || !stringShaped(vals[i])) {
					set[name] = true
				}
			}
			return
		}
		for _, ch := range n.Children {
			walk(ch)
		}
	}
	walk(root)
	return sortedNames(set)
}

func sortedNames(set map[string]bool) []string {
	var out []string
	for s := range set {
		out = append(out, s)
	}
	sort.Strings(out)
	return out
}

// embeds lists the types a file's struct types embed, and the types its
// function-local type declarations name (row RN-embeds): T or pkg.T,
// sorted, each once. Every struct type counts: package-level, local or
// anonymous.
func embeds(root *parse.Node) []string {
	set := map[string]bool{}
	add := func(t *parse.Node) {
		for t != nil {
			switch t.Kind {
			case "pointer_type", "parenthesized_type":
				t = firstChild(t)
				continue
			case "generic_type":
				t = t.Fields["type"]
				continue
			case "type_identifier":
				if !ownerPredeclared[t.Text] {
					set[t.Text] = true
				}
			case "qualified_type":
				set[facts.Text(t.Fields["package"])+"."+facts.Text(t.Fields["name"])] = true
			}
			return
		}
	}
	var walk func(n *parse.Node, local bool)
	walk = func(n *parse.Node, local bool) {
		switch n.Kind {
		case "function_declaration", "method_declaration", "func_literal":
			local = true
		case "type_spec", "type_alias":
			if local {
				add(n.Fields["type"])
			}
		case "field_declaration":
			named := false
			for _, ch := range n.Children {
				named = named || ch.Kind == "field_identifier"
			}
			if !named {
				add(n.Fields["type"])
			}
		}
		for _, ch := range n.Children {
			walk(ch, local)
		}
	}
	walk(root, false)
	var out []string
	for name := range set {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}
