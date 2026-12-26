package typescript

import (
	"slices"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// givenAway records the names n gives away (facts.GivenName). used are
// the lists that are arguments of a `use` call: the Express rows read
// their elements as middleware.
func (m *exprMemo) givenAway(r *facts.RouteFacts, n *parse.Node, scope int, used map[*parse.Node]bool) {
	add := func(kind, to string, v *parse.Node) {
		v = unparen(v)
		if v == nil {
			return
		}
		if v.Kind == "identifier" || v.Kind == "shorthand_property_identifier" || v.Kind == "member_expression" && v.Fields["object"] != nil && v.Fields["object"].Kind == "identifier" {
			e := facts.RouteExpr{Kind: "identifier", Name: v.Text, Text: v.Text, Offset: int(v.Start)}
			if v.Kind == "member_expression" {
				e = m.route(v)
			}
			r.GivenAway = append(r.GivenAway, facts.GivenName{Kind: kind, To: to, Value: e, Scope: scope, Span: span(n)})
		}
	}
	object := func(to string, v *parse.Node) {
		if v = unparen(v); v == nil || v.Kind != "object" {
			return
		}
		for _, ch := range v.Children {
			switch ch.Kind {
			case "pair":
				add("object", to, ch.Fields["value"])
			case "shorthand_property_identifier":
				add("object", to, ch)
			}
		}
	}
	switch n.Kind {
	case "new_expression":
		if args := n.Fields["arguments"]; args != nil {
			to := text(n.Fields["constructor"])
			for _, a := range args.Children {
				add("new", to, a)
				object(to, a)
			}
		}
	case "call_expression":
		if fn, args := n.Fields["function"], n.Fields["arguments"]; fn != nil && fn.Kind == "member_expression" && text(fn.Fields["property"]) == "use" && args != nil {
			for _, a := range args.Children {
				used[a] = a.Kind == "array"
			}
		}
	case "array":
		if !used[n] {
			for _, ch := range n.Children {
				add("list", "a list", ch)
				object("a list", ch)
			}
		}
	case "assignment_expression":
		left := unparen(n.Fields["left"])
		if left == nil || left.Kind != "member_expression" {
			return
		}
		if root := baseName(m.route(left)); root == "module" || root == "exports" {
			return
		}
		add("member", left.Text, n.Fields["right"])
		object(left.Text, n.Fields["right"])
	case "variable_declarator":
		if name := n.Fields["name"]; name != nil && name.Kind == "identifier" {
			object(name.Text, n.Fields["value"])
		}
	}
}

// keepGiven keeps the names bound to an import or to what a call returns,
// the only ones an app or a router may have.
func keepGiven(r *facts.RouteFacts) {
	r.GivenAway = slices.DeleteFunc(r.GivenAway, func(g facts.GivenName) bool {
		name := baseName(g.Value)
		for at := g.Scope; at >= 0 && at < len(r.Scopes); at = r.Scopes[at].Parent {
			if b, ok := r.Scopes[at].Bindings[name]; ok {
				switch b.Value.Kind {
				case "call_expression", "member_expression", "await_expression", "identifier":
					return false
				}
				return b.Module == ""
			}
		}
		return true
	})
	if len(r.GivenAway) == 0 {
		r.GivenAway = nil
	}
}

func baseName(e facts.RouteExpr) string {
	for e.Object != nil {
		e = *e.Object
	}
	return e.Name
}
