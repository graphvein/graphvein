package typescript

import (
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// lazyLets finds the module-level `let` names a file fills on first use
// (row SB-K3 of docs/extract/supabase.md): declared without a value, or
// with null or undefined, and written only by `x = f(...)`, `x ??= f(...)`
// or `x ||= f(...)`. Any other write of the name anywhere in the file (an
// update, a destructuring target, a loop head, another value), a second
// declaration of the name, or code whose writes cannot be read (eval, with,
// a syntax error) leaves the name out. The writes themselves are recorded by
// the route walk, which knows their scopes.
func lazyLets(root *parse.Node, sites []pwSite) map[string]*facts.LazyLet {
	out := map[string]*facts.LazyLet{}
	for _, n := range root.Children {
		if n.Kind == "export_statement" && n.Fields["declaration"] != nil {
			n = n.Fields["declaration"]
		}
		if n.Kind != "lexical_declaration" || !hasToken(n, "let") {
			continue
		}
		for _, d := range n.Children {
			name := d.Fields["name"]
			if d.Kind != "variable_declarator" || name == nil || name.Kind != "identifier" || !emptyValue(d.Fields["value"]) {
				continue
			}
			out[name.Text] = &facts.LazyLet{Name: name.Text}
		}
	}
	if len(out) == 0 {
		return out
	}
	written, declared := map[string]bool{}, map[string]int{}
	for _, s := range sites {
		if s.name == "" {
			switch s.row {
			case "PW-9", "PW-10", "PW-U":
				return map[string]*facts.LazyLet{}
			}
			continue
		}
		if out[s.name] == nil {
			continue
		}
		if s.row == "PW-7" {
			// A declaration with a value: the name's own (null), or another
			// binding of the name.
			declared[s.name]++
			continue
		}
		if !lazyWrite(s) {
			delete(out, s.name)
			continue
		}
		written[s.name] = true
	}
	for name := range out {
		if !written[name] || declared[name] > 1 {
			delete(out, name)
		}
	}
	return out
}

// emptyValue reports a declarator without a value, or with null or
// undefined.
func emptyValue(v *parse.Node) bool {
	return v == nil || v.Kind == "null" || v.Kind == "undefined" || v.Kind == "identifier" && v.Text == "undefined"
}

// lazyWrite reports `x = f(...)`, `x ??= f(...)` and `x ||= f(...)`, the
// call awaited or not.
func lazyWrite(s pwSite) bool {
	n := s.node
	if n == nil || n.Fields["left"] != s.target {
		return false
	}
	switch n.Kind {
	case "assignment_expression":
	case "augmented_assignment_expression":
		if !hasToken(n, "??=") && !hasToken(n, "||=") {
			return false
		}
	default:
		return false
	}
	v := unparen(n.Fields["right"])
	if v != nil && v.Kind == "await_expression" {
		for _, c := range v.Children {
			if c.Kind != "comment" {
				v = unparen(c)
				break
			}
		}
	}
	return v != nil && v.Kind == "call_expression"
}
