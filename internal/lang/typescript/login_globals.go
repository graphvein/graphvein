package typescript

import (
	"regexp"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// This file reads what a file does with members of globalThis, where some
// programs keep the one object of a library (row LC-45 of
// docs/contract/claims/login-checks.md). Every form that is not read as a use
// that leaves it alone counts as one that may set it.

var globalWord = regexp.MustCompile(`\b(globalThis|global)\b`)

// globalWrapped are the nodes around a value that change nothing about it.
var globalWrapped = map[string]bool{"parenthesized_expression": true, "as_expression": true, "satisfies_expression": true, "non_null_expression": true}

func bareNode(n *parse.Node) *parse.Node {
	for n != nil && globalWrapped[n.Kind] {
		n = firstNamedNode(n)
	}
	return n
}

func globalUse(root *parse.Node) *facts.LoginGlobals {
	if !globalWord.MatchString(root.Text) {
		return nil
	}
	g := &facts.LoginGlobals{Read: map[string][]string{}}
	names := map[string]bool{"globalThis": true, "global": true}
	// member is the path of members behind globalThis, nil for anything else.
	var member func(n *parse.Node) []string
	member = func(n *parse.Node) []string {
		n = bareNode(n)
		if n == nil || n.Kind != "member_expression" {
			return nil
		}
		o, name := bareNode(n.Fields["object"]), text(n.Fields["property"])
		if o != nil && o.Kind == "identifier" && names[o.Text] {
			return []string{name}
		}
		if p := member(o); p != nil {
			return append(p, name)
		}
		return nil
	}
	aliased := map[*parse.Node]bool{}
	for _, s := range root.Children {
		exported := s.Kind == "export_statement"
		if exported {
			s = s.Fields["declaration"]
		}
		if s == nil || s.Kind != "lexical_declaration" || !hasToken(s, "const") {
			continue
		}
		for _, d := range s.Children {
			name, v := d.Fields["name"], bareNode(d.Fields["value"])
			if d.Kind != "variable_declarator" || name == nil || v == nil {
				continue
			}
			if v.Kind == "identifier" && names[v.Text] {
				if name.Kind == "identifier" && !exported {
					names[name.Text], aliased[name], aliased[v] = true, true, true
					g.Alias = append(g.Alias, name.Text)
				}
				continue
			}
			p := member(v)
			switch {
			case p == nil:
			case name.Kind == "identifier":
				g.Read[name.Text] = p
			case name.Kind == "object_pattern":
				for _, ch := range name.Children {
					switch ch.Kind {
					case "shorthand_property_identifier_pattern":
						g.Read[ch.Text] = append(append([]string(nil), p...), ch.Text)
					case "pair_pattern":
						if k, to := ch.Fields["key"], ch.Fields["value"]; k != nil && k.Kind == "property_identifier" && to != nil && to.Kind == "identifier" {
							g.Read[to.Text] = append(append([]string(nil), p...), k.Text)
						}
					}
				}
			}
		}
	}
	var up []*parse.Node
	var walk func(n *parse.Node)
	walk = func(n *parse.Node) {
		if n == nil {
			return
		}
		if (n.Kind == "identifier" || n.Kind == "shorthand_property_identifier") && names[n.Text] && !aliased[n] {
			if w, ok := globalWrite(n, up); ok {
				g.Written = append(g.Written, w)
			}
		}
		up = append(up, n)
		for _, ch := range n.Children {
			walk(ch)
		}
		up = up[:len(up)-1]
	}
	walk(root)
	if len(g.Alias)+len(g.Read)+len(g.Written) == 0 {
		return nil
	}
	return g
}

// globalWrite is what the code around a mention of globalThis may set; ok is
// false when it only reads. up are the nodes around it, the closest last.
func globalWrite(n *parse.Node, up []*parse.Node) (facts.LoginGlobalWrite, bool) {
	w := facts.LoginGlobalWrite{Line: int(n.Row) + 1}
	// around goes to the next node that is more than a wrapper; at is the
	// child the way came from.
	at := n
	around := func() *parse.Node {
		for len(up) > 0 {
			p := up[len(up)-1]
			up = up[:len(up)-1]
			if !globalWrapped[p.Kind] {
				return p
			}
			at = p
		}
		return nil
	}
	p := around()
	if p == nil {
		return w, true
	}
	if n.Kind == "identifier" {
		switch p.Kind {
		case "unary_expression", "type_query", "binary_expression", "ambient_declaration":
			// typeof globalThis, "x" in globalThis.
			return w, false
		case "variable_declarator", "required_parameter", "optional_parameter", "import_specifier", "function_declaration":
			if p.Fields["name"] == at || p.Fields["pattern"] == at {
				// A name of its own: it is no longer told apart.
				return w, true
			}
		}
	}
	if p.Kind != "member_expression" || p.Fields["object"] != at {
		if p.Kind == "subscript_expression" && p.Fields["object"] == at {
			outer := around
			at = p
			q := outer()
			if q != nil && !(q.Kind == "assignment_expression" && q.Fields["left"] == at) && (q.Kind == "variable_declarator" || q.Kind == "binary_expression" || q.Kind == "if_statement" || q.Kind == "return_statement") {
				return w, false
			}
		}
		return w, true
	}
	w.Name = text(p.Fields["property"])
	deep := false
	for {
		at = p
		p = around()
		if p == nil {
			return w, false
		}
		switch p.Kind {
		case "member_expression":
			if p.Fields["object"] != at {
				return w, false
			}
			deep = true
			continue
		case "subscript_expression":
			if p.Fields["object"] != at {
				return w, false
			}
			deep = true
			continue
		case "assignment_expression", "augmented_assignment_expression":
			if p.Fields["left"] != at {
				return w, false
			}
			op := loginOperator(p)
			if !deep && (p.Kind == "assignment_expression" || op == "??=" || op == "||=") {
				x := routeExpr(p.Fields["right"])
				w.X = &x
			}
			return w, true
		case "call_expression", "new_expression":
			// g.auth.api.getSession() leaves it alone.
			return w, false
		case "arguments", "update_expression", "object_assignment_pattern", "pair_pattern", "array_pattern", "for_in_statement", "spread_element":
			// It is handed on, or set by a form that is not read.
			return w, true
		case "unary_expression":
			return w, loginOperator(p) == "delete"
		}
		return w, false
	}
}
