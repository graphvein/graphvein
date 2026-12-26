package golang

import (
	"strconv"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// This file captures the syntax of routers held in struct fields (task
// T126, rows RG-field, RC-field, RL-field, RC-owner and
// RN-unkept of docs/lang/go-routes.md; contract rows GR-F1-GR-F3): a
// registration or subrouter call whose receiver is a field chain
// (api.BaseRoutes.Users.Handle(...)), a write of a value into a field
// chain (api.BaseRoutes.Users = api.BaseRoutes.APIRoot.PathPrefix(p).Subrouter()),
// the method calls on the local a field write starts at
// (api.InitUser()), and the field uses outside the kept syntax. Which
// field holds a router, which write and which owner object a read sees,
// is decided at link time.

// fieldStarters are the method names that start a router call chain on a
// field receiver (row RC-field): registrations and subrouter prefixes of
// net/http, chi and gorilla/mux. Other router methods on fields are
// captured where the file's own gate already passes.
var fieldStarters = map[string]bool{"Handle": true, "HandleFunc": true, "Path": true, "PathPrefix": true, "NewRoute": true}

// fieldRoot is the identifier a selector chain x.f or x.f.g starts at; nil
// for any other expression.
func fieldRoot(n *parse.Node) *parse.Node {
	if n == nil || n.Kind != "selector_expression" {
		return nil
	}
	for n != nil && n.Kind == "selector_expression" {
		n = n.Fields["operand"]
	}
	if n == nil || n.Kind != "identifier" {
		return nil
	}
	return n
}

// fieldChain reports a field chain rooted at a name that is no import of
// the file.
func (c *routeCapture) fieldChain(n *parse.Node) bool {
	root := fieldRoot(n)
	return root != nil && !c.imports[root.Text]
}

// fieldRouted reports a router call chain whose innermost call is a
// fieldStarters method on a field chain (row RC-field):
// x.f.Handle(p, h).Methods(m), x.f.g.PathPrefix(p).Subrouter().
func (c *routeCapture) fieldRouted(call *parse.Node) bool {
	node := call
	for node != nil && node.Kind == "call_expression" {
		callee := node.Fields["function"]
		if callee == nil || callee.Kind != "selector_expression" {
			return false
		}
		op := callee.Fields["operand"]
		if op != nil && op.Kind == "call_expression" {
			node = op
			continue
		}
		return fieldStarters[facts.Text(callee.Fields["field"])] && c.fieldChain(op)
	}
	return false
}

// fieldGate reports a file holding a fieldRouted call (row RG-field).
func (c *routeCapture) fieldGate(n *parse.Node) bool {
	if n.Kind == "call_expression" && c.fieldRouted(n) {
		return true
	}
	for _, ch := range n.Children {
		if c.fieldGate(ch) {
			return true
		}
	}
	return false
}

// fieldValue reports a value a field write is kept for (row RL-field): one
// the router filter keeps, a field chain, or a call whose receiver chain
// starts at a field chain (x.f.PathPrefix(p).Subrouter()).
func (c *routeCapture) fieldValue(v *parse.Node, m *maybeRouter) bool {
	for v != nil && v.Kind == "parenthesized_expression" {
		v = firstChild(v)
	}
	if v == nil {
		return false
	}
	if m != nil && m.value(v) || c.fieldChain(v) {
		return true
	}
	for v != nil && v.Kind == "call_expression" {
		callee := v.Fields["function"]
		if callee == nil || callee.Kind != "selector_expression" {
			return false
		}
		op := callee.Fields["operand"]
		if c.fieldChain(op) {
			return true
		}
		v = op
	}
	return false
}

// ownerCall reports a method call x.M(...) on a name that is no import
// (row RC-owner candidate; kept when a kept field write starts at x).
func (c *routeCapture) ownerCall(n *parse.Node) string {
	callee := n.Fields["function"]
	if callee == nil || callee.Kind != "selector_expression" {
		return ""
	}
	op := callee.Fields["operand"]
	if op == nil || op.Kind != "identifier" || c.imports[op.Text] {
		return ""
	}
	return op.Text
}

// unkept counts, per `.f` key, the selector uses of a gated file (as
// nameUses counts them) that the route payload does not keep (row
// RN-unkept): the link pass reads a router held in a field only when
// every use of the field's name in the module is kept syntax.
func (c *routeCapture) unkept(root *parse.Node, imports []facts.Import) map[string]int {
	out := map[string]int{}
	skip := map[*parse.Node]bool{}
	var walk func(n *parse.Node)
	walk = func(n *parse.Node) {
		if n == nil {
			return
		}
		if n.Kind == "call_expression" {
			if f := n.Fields["function"]; f != nil {
				skip[f] = true
			}
		}
		if n.Kind == "selector_expression" {
			op := n.Fields["operand"]
			if !skip[n] && !c.keptSel[n] && !(op != nil && op.Kind == "identifier" && c.imports[op.Text]) {
				out["."+facts.Text(n.Fields["field"])]++
			}
			walk(op)
			return
		}
		for _, ch := range n.Children {
			walk(ch)
		}
	}
	walk(root)
	// Row RN-stores: the store-position uses no kept write holds, under
	// "=.f".
	owned, unproven := readStores(root, func(n *parse.Node) bool { return c.keptSel[n] })
	for k, n := range unproven {
		out["="+k] += n
	}
	c.out.StoreOwners = owned
	if len(out) == 0 {
		return nil
	}
	return out
}

// storePositions visits the uses of a field name in a position that may
// change the field (row RN-stores, T126 review 2, V1): a selector x.f as
// the target of an assignment, op-assignment, increment or decrement,
// range clause or receive (node: the selector); the operand of `&` (&x.f:
// the field may be written through the pointer); a keyed composite element
// f: v (node: the keyed element); and a reflection lookup
// X.FieldByName("f") with a string literal (no node). Two forms name no
// field and store into every field of their type (facts.GoWholeStore, T126
// review 3): an assignment to *x (node: the dereference) and a composite
// literal with a positional element (node: its body). kept reports the
// uses the route payload keeps as writes the link pass reads (a one-to-one
// `x.f = v` whose target is kept, a kept keyed element); nil keeps none (a
// file without route payload).
func storePositions(root *parse.Node, kept func(*parse.Node) bool, visit func(n *parse.Node, field string)) {
	add := func(n *parse.Node) {
		for n != nil && n.Kind == "parenthesized_expression" {
			n = firstChild(n)
		}
		if n != nil && n.Kind == "selector_expression" {
			visit(n, facts.Text(n.Fields["field"]))
		}
	}
	// whole visits *x as a target: a store into every field of x's type.
	whole := func(n *parse.Node) {
		if n = dereference(n); n != nil {
			visit(n, facts.GoWholeStore)
		}
	}
	var walk func(n *parse.Node)
	walk = func(n *parse.Node) {
		if n == nil {
			return
		}
		switch n.Kind {
		case "assignment_statement":
			left, right := kids(n.Fields["left"]), kids(n.Fields["right"])
			one := isAssign(n) && len(left) == 1 && len(right) == 1
			for _, x := range left {
				if one && kept != nil && kept(x) {
					continue
				}
				add(x)
				if isAssign(n) {
					whole(x)
				}
			}
		case "inc_statement", "dec_statement":
			add(firstChild(n))
		case "range_clause", "receive_statement":
			if left := n.Fields["left"]; left != nil {
				for _, x := range kids(left) {
					add(x)
					whole(x)
				}
			}
		case "literal_value":
			if positional(n) {
				visit(n, facts.GoWholeStore)
			}
		case "unary_expression":
			if operator(n) == "&" {
				add(n.Fields["operand"])
			}
		case "keyed_element":
			if k := firstChild(n); k != nil && (kept == nil || !kept(n)) {
				if k.Kind == "literal_element" {
					k = firstChild(k)
				}
				if k != nil && (k.Kind == "identifier" || k.Kind == "field_identifier") {
					visit(n, k.Text)
				}
			}
		case "call_expression":
			if f := n.Fields["function"]; f != nil && f.Kind == "selector_expression" && facts.Text(f.Fields["field"]) == "FieldByName" {
				if a := firstChild(n.Fields["arguments"]); a != nil && (a.Kind == "interpreted_string_literal" || a.Kind == "raw_string_literal") {
					if v, err := strconv.Unquote(a.Text); err == nil {
						visit(nil, v)
					}
				}
			}
		}
		for _, ch := range n.Children {
			walk(ch)
		}
	}
	walk(root)
}

// dereference is the node *x of a target in any parentheses; nil for any
// other expression.
func dereference(n *parse.Node) *parse.Node {
	for n != nil && n.Kind == "parenthesized_expression" {
		n = firstChild(n)
	}
	if n != nil && n.Kind == "unary_expression" && operator(n) == "*" {
		return n
	}
	return nil
}

// positional reports a composite literal body with a positional element.
func positional(body *parse.Node) bool {
	for _, el := range kids(body) {
		if el.Kind != "keyed_element" && el.Kind != "comment" {
			return true
		}
	}
	return false
}

// guardedReturns lists the return statements of a file whose last value is
// a name x and that stand directly in the body of `if x != nil` (or
// `if nil != x`) with no statement before them in that body naming x (row
// RR-guarded, T126 review 2, V3): x holds a non-nil value there.
func guardedReturns(root *parse.Node) map[*parse.Node]bool {
	out := map[*parse.Node]bool{}
	names := func(n *parse.Node, name string) bool {
		found := false
		var walk func(*parse.Node)
		walk = func(x *parse.Node) {
			if found || x == nil {
				return
			}
			if x.Kind == "identifier" && x.Text == name {
				found = true
				return
			}
			for _, ch := range x.Children {
				walk(ch)
			}
		}
		walk(n)
		return found
	}
	var walk func(n *parse.Node)
	walk = func(n *parse.Node) {
		if n.Kind == "if_statement" {
			if name := nonNilTest(n.Fields["condition"]); name != "" {
				stmts := kids(n.Fields["consequence"])
				if len(stmts) == 1 && stmts[0].Kind == "statement_list" {
					stmts = kids(stmts[0])
				}
				for _, st := range stmts {
					if st.Kind == "return_statement" {
						if list := kids(st); len(list) == 1 {
							if vs := valueNodes(list[0]); len(vs) > 0 {
								if last := vs[len(vs)-1]; last.Kind == "identifier" && last.Text == name {
									out[st] = true
								}
							}
						}
					}
					if names(st, name) {
						break
					}
				}
			}
		}
		for _, ch := range n.Children {
			walk(ch)
		}
	}
	walk(root)
	return out
}

// nonNilTest is x of a condition `x != nil` or `nil != x`; "" otherwise.
func nonNilTest(cond *parse.Node) string {
	for cond != nil && cond.Kind == "parenthesized_expression" {
		cond = firstChild(cond)
	}
	if cond == nil || cond.Kind != "binary_expression" || operator(cond) != "!=" {
		return ""
	}
	l, r := cond.Fields["left"], cond.Fields["right"]
	if l != nil && r != nil && r.Kind == "nil" && l.Kind == "identifier" {
		return l.Text
	}
	if l != nil && r != nil && l.Kind == "nil" && r.Kind == "identifier" {
		return r.Text
	}
	return ""
}
