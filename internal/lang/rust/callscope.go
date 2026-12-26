package rust

import (
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// hiddenName is a name bound for the calls that start between two offsets.
type hiddenName struct {
	name     string
	from, to uint32
}

// hiddenCalls lists the path calls whose first name is not the module's
// (row RM-E2, docs/lang/rust-method-calls.md): `f(..)` where a match arm, an
// `if let` or `while let` condition, or a parameter, `let`, `for` or closure
// of a function inside a function binds `f` there, and `A::f(..)` where `A`
// is a type parameter of the function or of an item around it. (An item in a
// function body that names a type parameter of the function does not compile,
// rustc E0401, so the outer ones stay in the list.)
func hiddenCalls(root *parse.Node) map[contract.Span]bool {
	out := map[contract.Span]bool{}
	var walk func(n *parse.Node, generics map[string]bool, names []hiddenName, inFunction bool)
	walk = func(n *parse.Node, generics map[string]bool, names []hiddenName, inFunction bool) {
		if n == nil {
			return
		}
		bind := func(pattern *parse.Node, from, to uint32) {
			for _, name := range boundNames(pattern, nil) {
				names = append(names[:len(names):len(names)], hiddenName{name, from, to})
			}
		}
		switch n.Kind {
		case "impl_item", "trait_item":
			walk(n.Fields["body"], genericNames(n.Fields["type_parameters"], generics), nil, inFunction)
			return
		case "function_item":
			generics = genericNames(n.Fields["type_parameters"], generics)
			names = nil
			if inFunction {
				if params := n.Fields["parameters"]; params != nil {
					for _, p := range params.Children {
						bind(p.Fields["pattern"], n.Start, n.End)
					}
				}
				var locals func(p *parse.Node)
				locals = func(p *parse.Node) {
					if p == nil || p.Kind == "function_item" || p.Kind == "mod_item" {
						return
					}
					switch p.Kind {
					case "let_declaration", "for_expression":
						bind(p.Fields["pattern"], n.Start, n.End)
					case "closure_expression":
						bind(p.Fields["parameters"], n.Start, n.End)
					}
					for _, c := range p.Children {
						locals(c)
					}
				}
				locals(n.Fields["body"])
			}
			walk(n.Fields["body"], generics, names, true)
			return
		case "match_arm":
			bind(n.Fields["pattern"], n.Start, n.End)
		case "if_expression", "while_expression":
			body := n.Fields["consequence"]
			if body == nil {
				body = n.Fields["body"]
			}
			if body != nil {
				var conditions func(c *parse.Node)
				conditions = func(c *parse.Node) {
					if c == nil {
						return
					}
					if c.Kind == "let_condition" {
						// The value is read before the names are bound.
						bind(c.Fields["pattern"], c.End, body.End)
						return
					}
					if c.Kind == "let_chain" {
						for _, k := range c.Children {
							conditions(k)
						}
					}
				}
				conditions(n.Fields["condition"])
			}
		case "call_expression":
			callee := n.Fields["function"]
			if callee != nil && callee.Kind == "generic_function" {
				callee = callee.Fields["function"]
			}
			if callee == nil {
				break
			}
			switch callee.Kind {
			case "identifier":
				for _, h := range names {
					if h.name == callee.Text && h.from <= n.Start && n.Start < h.to {
						out[facts.Span(n)] = true
					}
				}
			case "scoped_identifier":
				if first, _, _ := strings.Cut(callee.Text, "::"); generics[strings.TrimSpace(first)] {
					out[facts.Span(n)] = true
				}
			}
		}
		if n.Kind == "mod_item" {
			generics, names, inFunction = nil, nil, false
		}
		for _, c := range n.Children {
			walk(c, generics, names, inFunction)
		}
	}
	walk(root, nil, nil, false)
	return out
}

// boundNames lists the names a pattern binds: its identifiers and shorthand
// field patterns, but no path, no type and no guard. A constant written as a
// bare name counts as bound; a function cannot share its name.
func boundNames(p *parse.Node, out []string) []string {
	if p == nil {
		return out
	}
	switch p.Kind {
	case "identifier", "shorthand_field_identifier":
		return append(out, p.Text)
	case "scoped_identifier":
		return out
	}
	for _, c := range p.Children {
		if c != p.Fields["type"] && c != p.Fields["condition"] {
			out = boundNames(c, out)
		}
	}
	return out
}
