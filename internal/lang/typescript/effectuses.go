package typescript

import (
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// effectUses lists where a file uses a name of its module as a value (ADR
// 0153, row EH-S4): not in a type, a text or a comment, not where the name is
// declared or exported, and not where a function declares the same name for
// itself. module are the names the module declares or imports.
func effectUses(root *parse.Node, module func(string) bool) []facts.EffectUse {
	w := usesWalk{module: module, hidden: map[string]int{}}
	w.walk(root, 0)
	return w.out
}

// effectNames reads the uses of a file that imports an Effect package.
func effectNames(e *effectScoped, root *parse.Node, r *facts.RouteFacts, out *Facts) []facts.EffectUse {
	imports := e != nil
	for _, i := range out.Imports {
		imports = imports || i.Module == "effect" || strings.HasPrefix(i.Module, "effect/") || strings.HasPrefix(i.Module, "@effect/")
	}
	if !imports || len(r.Scopes) == 0 {
		return nil
	}
	return effectUses(root, func(name string) bool {
		_, ok := r.Scopes[0].Bindings[name]
		return ok
	})
}

type usesWalk struct {
	module func(string) bool
	// hidden counts the declarations around a place that hide a name.
	hidden map[string]int
	out    []facts.EffectUse
}

func (w *usesWalk) add(name, member string, at uint32, conditional int) {
	if w.hidden[name] == 0 && w.module(name) {
		w.out = append(w.out, facts.EffectUse{At: int(at), Name: name, Member: member, Conditional: conditional})
	}
}

// valueless are the nodes that hold no value: types, imports and exports of
// names.
var valueless = map[string]bool{"comment": true, "string": true, "regex": true, "type_annotation": true, "type_arguments": true, "type_parameters": true, "type_alias_declaration": true,
	"interface_declaration": true, "implements_clause": true, "ambient_declaration": true, "import_statement": true, "export_clause": true, "type_predicate_annotation": true, "asserts_annotation": true}

func (w *usesWalk) walk(n *parse.Node, conditional int) {
	if n == nil || valueless[n.Kind] {
		return
	}
	switch n.Kind {
	case "identifier", "shorthand_property_identifier":
		w.add(n.Text, "", n.Start, conditional)
		return
	case "member_expression":
		if o := n.Fields["object"]; o != nil {
			if p := n.Fields["property"]; o.Kind == "identifier" && p != nil {
				w.add(o.Text, p.Text, n.Start, conditional)
				return
			}
			w.walk(o, conditional)
		}
		return
	case "as_expression", "satisfies_expression":
		if len(n.Children) > 0 {
			w.walk(n.Children[0], conditional)
		}
		return
	case "ternary_expression":
		w.walk(n.Fields["condition"], conditional)
		from := len(w.out)
		w.walk(n.Fields["consequence"], conditional+1)
		middle := len(w.out)
		w.walk(n.Fields["alternative"], conditional+1)
		// What both arms use is used either way.
		for i := from; i < middle; i++ {
			for j := middle; j < len(w.out); j++ {
				if a, b := &w.out[i], &w.out[j]; a.Name == b.Name && a.Member == b.Member && a.Conditional == conditional+1 && b.Conditional == conditional+1 {
					a.Conditional = conditional
				}
			}
		}
		return
	case "if_statement":
		condition := n.Fields["condition"]
		for _, c := range n.Children {
			if c == condition {
				w.walk(c, conditional)
			} else {
				w.walk(c, conditional+1)
			}
		}
		return
	case "switch_case", "catch_clause":
		conditional++
	case "binary_expression":
		for _, token := range n.Tokens {
			if token == "&&" || token == "||" || token == "??" {
				w.walk(n.Fields["left"], conditional)
				w.walk(n.Fields["right"], conditional+1)
				return
			}
		}
	case "variable_declarator":
		w.defaults(n.Fields["name"], conditional)
		w.walk(n.Fields["value"], conditional)
		return
	case "pair":
		if k := n.Fields["key"]; k != nil && k.Kind == "computed_property_name" {
			w.walk(k, conditional)
		}
		w.walk(n.Fields["value"], conditional)
		return
	case "class_declaration", "abstract_class_declaration", "class":
		for _, c := range n.Children {
			if c != n.Fields["name"] {
				w.walk(c, conditional)
			}
		}
		return
	case "public_field_definition":
		w.walk(n.Fields["value"], conditional)
		return
	case "arrow_function", "function_expression", "generator_function", "function_declaration", "generator_function_declaration", "method_definition":
		var names []string
		for _, field := range []string{"parameters", "parameter"} {
			names = namesOf(n.Fields[field], names)
		}
		if name := n.Fields["name"]; name != nil && (n.Kind == "function_expression" || n.Kind == "generator_function") {
			names = append(names, name.Text)
		}
		w.within(names, func() {
			w.defaults(n.Fields["parameters"], conditional)
			w.walk(n.Fields["body"], conditional)
		})
		return
	case "for_in_statement":
		names := namesOf(n.Fields["left"], nil)
		w.within(names, func() {
			w.walk(n.Fields["right"], conditional)
			w.walk(n.Fields["body"], conditional)
		})
		return
	case "statement_block", "for_statement", "switch_body":
		w.within(blockDeclares(n), func() {
			for _, c := range n.Children {
				w.walk(c, conditional)
				if c.Kind == "if_statement" && effectLeaves(c) {
					conditional++
				}
			}
		})
		return
	}
	for _, c := range n.Children {
		w.walk(c, conditional)
	}
}

func (w *usesWalk) within(names []string, run func()) {
	for _, name := range names {
		w.hidden[name]++
	}
	run()
	for _, name := range names {
		w.hidden[name]--
	}
}

// defaults walks the default values of a pattern.
func (w *usesWalk) defaults(n *parse.Node, conditional int) {
	if n == nil || valueless[n.Kind] {
		return
	}
	switch n.Kind {
	case "assignment_pattern", "object_assignment_pattern":
		w.walk(n.Fields["right"], conditional+1)
		w.defaults(n.Fields["left"], conditional)
		return
	case "required_parameter", "optional_parameter":
		w.walk(n.Fields["value"], conditional+1)
		w.defaults(n.Fields["pattern"], conditional)
		return
	}
	for _, c := range n.Children {
		w.defaults(c, conditional)
	}
}

// namesOf are the names a pattern or a list of parameters declares.
func namesOf(n *parse.Node, out []string) []string {
	if n == nil || valueless[n.Kind] {
		return out
	}
	switch n.Kind {
	case "identifier", "shorthand_property_identifier_pattern":
		return append(out, n.Text)
	case "required_parameter", "optional_parameter":
		return namesOf(n.Fields["pattern"], out)
	case "assignment_pattern", "object_assignment_pattern":
		return namesOf(n.Fields["left"], out)
	case "pair_pattern":
		return namesOf(n.Fields["value"], out)
	}
	for _, c := range n.Children {
		out = namesOf(c, out)
	}
	return out
}

// blockDeclares are the names the statements of a block declare.
func blockDeclares(n *parse.Node) []string {
	var out []string
	for _, c := range n.Children {
		switch c.Kind {
		case "lexical_declaration", "variable_declaration":
			for _, d := range c.Children {
				if d.Kind == "variable_declarator" {
					out = namesOf(d.Fields["name"], out)
				}
			}
		case "function_declaration", "generator_function_declaration", "class_declaration", "abstract_class_declaration":
			if name := c.Fields["name"]; name != nil {
				out = append(out, name.Text)
			}
		}
	}
	return out
}
