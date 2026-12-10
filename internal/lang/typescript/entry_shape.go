package typescript

import (
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// StartupShape is one row of the closed list of startup forms
// (docs/contract/claims/entry-typescript.md, section "Startup shapes",
// rows TSS-*): a statement or expression form that cannot throw, end the
// program or change a command or tool by itself. A command or tool is a
// fact only when everything that runs before it is a listed form; the
// capture marks every statement outside the syntactic rows
// (TSEntryFunc.Shapes), the link pass checks the rows' conditions on
// values (the Pass column).
type StartupShape struct {
	Row string
	// Kinds are the tree-sitter node kinds the row admits ("" for a row
	// the link pass decides on values alone).
	Kinds []string
	// Pass marks a row whose condition the link pass checks on values.
	Pass bool
}

// StartupShapes is the closed list, 1:1 with the claim file's table
// (TestStartupShapesTS).
var StartupShapes = []StartupShape{
	{Row: "TSS-1", Kinds: []string{"import_statement", "import_alias"}, Pass: true},
	{Row: "TSS-2", Kinds: []string{"export_statement"}},
	{Row: "TSS-3", Kinds: []string{"function_declaration", "generator_function_declaration"}},
	{Row: "TSS-4", Kinds: []string{"class_declaration", "abstract_class_declaration", "class"}},
	{Row: "TSS-5", Kinds: []string{"lexical_declaration", "variable_declaration"}, Pass: true},
	{Row: "TSS-6", Kinds: []string{"string", "number", "true", "false", "null", "template_string"}},
	{Row: "TSS-7", Kinds: []string{"array", "object"}},
	{Row: "TSS-8", Kinds: []string{"identifier", "undefined"}, Pass: true},
	{Row: "TSS-9", Kinds: []string{"member_expression", "subscript_expression"}, Pass: true},
	{Row: "TSS-10", Kinds: []string{"call_expression", "new_expression"}, Pass: true},
	{Row: "TSS-11", Kinds: []string{"function_expression", "arrow_function", "function", "generator_function"}},
	{Row: "TSS-12", Kinds: []string{"await_expression"}, Pass: true},
	{Row: "TSS-13", Kinds: []string{"if_statement"}, Pass: true},
	{Row: "TSS-14", Kinds: []string{"unary_expression", "binary_expression", "ternary_expression"}, Pass: true},
	{Row: "TSS-15", Kinds: []string{"expression_statement", "statement_block", "empty_statement", "return_statement"}},
	{Row: "TSS-16", Kinds: []string{"type_alias_declaration", "interface_declaration", "ambient_declaration"}},
	{Row: "TSS-17", Kinds: []string{"meta_property"}},
	{Row: "TSS-18", Kinds: []string{"assignment_expression"}, Pass: true},
	{Row: "TSS-19", Pass: true},
}

// startupStatements are the statement kinds the capture classifies; any
// other statement kind is outside the list.
var startupStatements = map[string]bool{
	"expression_statement": true, "lexical_declaration": true, "variable_declaration": true, "using_declaration": true,
	"function_declaration": true, "generator_function_declaration": true, "class_declaration": true, "abstract_class_declaration": true,
	"if_statement": true, "for_statement": true, "for_in_statement": true, "while_statement": true, "do_statement": true,
	"switch_statement": true, "try_statement": true, "return_statement": true, "throw_statement": true,
	"break_statement": true, "continue_statement": true, "labeled_statement": true, "with_statement": true,
	"import_statement": true, "import_alias": true, "export_statement": true, "internal_module": true, "module": true,
	"enum_declaration": true, "empty_statement": true, "debugger_statement": true, "type_alias_declaration": true,
	"interface_declaration": true, "ambient_declaration": true,
}

// shape records a statement outside the closed list of startup forms
// (rows TSS-*) in the record of the frame, with the first node kind that
// is not listed.
func (c *entryCapture) shape(fr *entryFrame, n *parse.Node, block int) {
	if !startupStatements[n.Kind] {
		return
	}
	form := unlistedStatement(n)
	if form == "" && n.Kind == "if_statement" {
		form = c.unlistedCondition(n.Fields["condition"])
	}
	if form != "" {
		fr.f.Shapes = append(fr.f.Shapes, facts.TSEntryShape{Form: form, Block: block, Span: tspan(n)})
	}
}

// unlistedStatement returns the first form of a statement that no
// syntactic row lists ("" when the statement's own part is listed; the
// statements nested in it are classified on their own).
func unlistedStatement(n *parse.Node) string {
	switch n.Kind {
	case "function_declaration", "generator_function_declaration", "import_statement", "import_alias", "empty_statement",
		"type_alias_declaration", "interface_declaration", "ambient_declaration":
		return ""
	case "class_declaration", "abstract_class_declaration":
		return unlistedClass(n)
	case "lexical_declaration", "variable_declaration":
		for _, d := range n.Children {
			if d.Kind != "variable_declarator" {
				continue
			}
			if name := d.Fields["name"]; name == nil || name.Kind != "identifier" && !simpleObjectPattern(name) {
				return "pattern"
			}
			if v := d.Fields["value"]; v != nil {
				if f := unlistedExpr(v); f != "" {
					return f
				}
			}
		}
		return ""
	case "expression_statement":
		for _, ch := range n.Children {
			if ch.Kind == "comment" || ch.Kind == ";" {
				continue
			}
			x := unwrapParens(ch)
			if x != nil && x.Kind == "await_expression" {
				for _, op := range x.Children {
					if op.Kind != "comment" {
						x = unwrapParens(op)
					}
				}
			}
			switch {
			case x == nil:
			case x.Kind == "call_expression" || x.Kind == "new_expression" || x.Kind == "assignment_expression":
			case x.Kind == "string" && ch == firstNamed(n):
				// A directive.
			default:
				// The evaluator reads an expression statement through its
				// calls: one without a call (a member read, an operator) is
				// not checked on values.
				return "expression statement " + x.Kind
			}
			if x != nil && x.Kind == "assignment_expression" && x.Children != nil {
				if commonJSExport(x.Fields["left"]) {
					return unlistedExpr(x.Fields["right"])
				}
				return "assignment_expression"
			}
			if f := unlistedExpr(ch); f != "" {
				return f
			}
		}
		return ""
	case "if_statement":
		return unlistedExpr(n.Fields["condition"])
	case "return_statement":
		for _, ch := range n.Children {
			if ch.Kind != "comment" && ch.Kind != "return" && ch.Kind != ";" {
				if f := unlistedExpr(ch); f != "" {
					return f
				}
			}
		}
		return ""
	case "export_statement":
		if hasToken(n, "=") && !hasToken(n, "default") {
			// `export = value`
			for _, ch := range n.Children {
				if ch.Kind != "export" && ch.Kind != "=" && ch.Kind != ";" && ch.Kind != "comment" {
					return unlistedExpr(ch)
				}
			}
		}
		for _, ch := range n.Children {
			if ch.Kind == "decorator" {
				return "decorator"
			}
		}
		if v := n.Fields["value"]; v != nil {
			return unlistedExpr(v)
		}
		return ""
	}
	return n.Kind
}

// simpleObjectPattern reports `{ a, b: c }`: shorthand names and
// properties with a plain key bound to a plain name (no default, no
// nesting, no rest, no computed key).
func simpleObjectPattern(n *parse.Node) bool {
	if n.Kind != "object_pattern" {
		return false
	}
	for _, ch := range n.Children {
		switch ch.Kind {
		case "{", "}", ",", "comment", "shorthand_property_identifier_pattern":
		case "pair_pattern":
			k, v := ch.Fields["key"], ch.Fields["value"]
			if k == nil || v == nil || k.Kind != "property_identifier" || v.Kind != "identifier" {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// commonJSExport reports a target `module.exports` or
// `exports.<name>` / `module.exports.<name>` (row TSS-18).
func commonJSExport(n *parse.Node) bool {
	n = unwrapParens(n)
	if n == nil || n.Kind != "member_expression" {
		return false
	}
	obj := unwrapParens(n.Fields["object"])
	prop := text(n.Fields["property"])
	if obj == nil {
		return false
	}
	if obj.Kind == "identifier" && obj.Text == "module" && prop == "exports" {
		return true
	}
	if obj.Kind == "identifier" && obj.Text == "exports" {
		return true
	}
	if obj.Kind == "member_expression" {
		o2 := unwrapParens(obj.Fields["object"])
		return o2 != nil && o2.Kind == "identifier" && o2.Text == "module" && text(obj.Fields["property"]) == "exports"
	}
	return false
}

// unlistedClass checks a class declaration or expression (row TSS-4): no
// decorator, no heritage, no computed member name, no static block, and
// static fields only with literal initialisers.
func unlistedClass(n *parse.Node) string {
	for _, ch := range n.Children {
		switch ch.Kind {
		case "decorator":
			return "decorator"
		case "class_heritage":
			return "class_heritage"
		}
	}
	body := n.Fields["body"]
	if body == nil {
		return ""
	}
	for _, m := range body.Children {
		switch m.Kind {
		case "method_definition", "public_field_definition", "field_definition":
			name := m.Fields["name"]
			if name == nil {
				name = m.Fields["property"]
			}
			if name != nil && name.Kind == "computed_property_name" {
				return "computed_property_name"
			}
			for _, ch := range m.Children {
				if ch.Kind == "decorator" {
					return "decorator"
				}
			}
			if m.Kind != "method_definition" && hasToken(m, "static") {
				if v := m.Fields["value"]; v != nil && !literal(unwrapParens(v)) {
					return "static field"
				}
			}
		case "class_static_block":
			return "class_static_block"
		case "decorator":
			return "decorator"
		}
	}
	return ""
}

// literal reports a primitive literal (row TSS-6 without templates).
func literal(n *parse.Node) bool {
	if n == nil {
		return false
	}
	switch n.Kind {
	case "string", "number", "true", "false", "null", "undefined":
		return true
	case "template_string":
		for _, ch := range n.Children {
			if ch.Kind == "template_substitution" {
				return false
			}
		}
		return true
	}
	return false
}

// unlistedExpr returns the first form of an expression no syntactic row
// lists, or "".
func unlistedExpr(n *parse.Node) string {
	if n == nil {
		return ""
	}
	switch n.Kind {
	case "comment":
		return ""
	case "parenthesized_expression", "as_expression", "satisfies_expression", "non_null_expression", "type_assertion", "instantiation_expression":
		for _, ch := range n.Children {
			switch ch.Kind {
			case "(", ")", "comment", "as", "satisfies", "!", "<", ">":
				continue
			}
			if isTypeNode(ch) {
				continue
			}
			if f := unlistedExpr(ch); f != "" {
				return f
			}
		}
		return ""
	case "string", "number", "true", "false", "null", "undefined", "identifier", "meta_property":
		return ""
	case "template_string":
		for _, ch := range n.Children {
			if ch.Kind != "template_substitution" {
				continue
			}
			for _, s := range ch.Children {
				if s.Kind != "${" && s.Kind != "}" && s.Kind != "comment" && !literal(unwrapParens(s)) {
					return "template_substitution"
				}
			}
		}
		return ""
	case "function_expression", "arrow_function", "function", "generator_function":
		return ""
	case "class":
		return unlistedClass(n)
	case "array":
		for _, ch := range n.Children {
			switch ch.Kind {
			case "[", "]", ",", "comment":
				continue
			}
			if f := unlistedExpr(ch); f != "" {
				return f
			}
		}
		return ""
	case "object":
		for _, ch := range n.Children {
			switch ch.Kind {
			case "{", "}", ",", "comment", "shorthand_property_identifier":
			case "pair":
				k := ch.Fields["key"]
				if k == nil || k.Kind == "computed_property_name" {
					return "computed_property_name"
				}
				key, ok := literalKey(k)
				if k.Kind == "property_identifier" {
					key, ok = k.Text, true
				}
				if !ok || key == "__proto__" {
					return "__proto__"
				}
				if f := unlistedExpr(ch.Fields["value"]); f != "" {
					return f
				}
			case "method_definition":
				if name := ch.Fields["name"]; name == nil || name.Kind == "computed_property_name" {
					return "computed_property_name"
				}
			default:
				return ch.Kind
			}
		}
		return ""
	case "member_expression":
		if f := unlistedExpr(n.Fields["object"]); f != "" {
			return f
		}
		return ""
	case "subscript_expression":
		idx := unwrapParens(n.Fields["index"])
		if idx == nil || idx.Kind != "string" && idx.Kind != "number" {
			return "computed member"
		}
		return unlistedExpr(n.Fields["object"])
	case "call_expression", "new_expression":
		fn := n.Fields["function"]
		if n.Kind == "new_expression" {
			fn = n.Fields["constructor"]
		}
		if fn == nil || fn.Kind == "import" {
			return "import()"
		}
		if f := unlistedExpr(fn); f != "" {
			return f
		}
		args := n.Fields["arguments"]
		if args != nil && args.Kind == "template_string" {
			return "tagged template"
		}
		if args != nil {
			for _, a := range args.Children {
				switch a.Kind {
				case "(", ")", ",", "comment":
					continue
				}
				if f := unlistedExpr(a); f != "" {
					return f
				}
			}
		}
		return ""
	case "await_expression":
		for _, ch := range n.Children {
			if ch.Kind != "await" && ch.Kind != "comment" {
				if f := unlistedExpr(ch); f != "" {
					return f
				}
			}
		}
		return ""
	case "unary_expression":
		if operatorOf(n) != "!" {
			return "unary " + operatorOf(n)
		}
		return unlistedExpr(n.Fields["argument"])
	case "binary_expression":
		switch operatorOf(n) {
		case "===", "!==", "&&", "||", "??":
			if f := unlistedExpr(n.Fields["left"]); f != "" {
				return f
			}
			return unlistedExpr(n.Fields["right"])
		}
		return "binary " + operatorOf(n)
	case "ternary_expression":
		for _, k := range []string{"condition", "consequence", "alternative"} {
			if f := unlistedExpr(n.Fields[k]); f != "" {
				return f
			}
		}
		return ""
	}
	return n.Kind
}

// isTypeNode reports a node of a type annotation the erasure drops.
func isTypeNode(n *parse.Node) bool {
	switch n.Kind {
	case "type_identifier", "predefined_type", "generic_type", "type_arguments", "object_type", "union_type", "array_type",
		"tuple_type", "literal_type", "function_type", "nested_type_identifier", "intersection_type", "parenthesized_type",
		"index_type_query", "lookup_type", "conditional_type", "readonly_type", "type_query", "const":
		return true
	}
	return false
}

// unlistedParams returns "parameter" for a function whose parameters run
// code at a call (a default value, a destructuring pattern), or "".
func unlistedParams(n *parse.Node) string {
	params := n.Fields["parameters"]
	if params == nil {
		if p := n.Fields["parameter"]; p != nil && p.Kind != "identifier" {
			return "parameter"
		}
		return ""
	}
	for _, p := range params.Children {
		switch p.Kind {
		case "identifier", "comment":
		case "required_parameter", "optional_parameter":
			pat := p.Fields["pattern"]
			if pat != nil && pat.Kind == "rest_pattern" && len(pat.Children) == 1 && pat.Children[0].Kind == "identifier" {
				continue
			}
			if p.Fields["value"] != nil || pat == nil || pat.Kind != "identifier" && pat.Kind != "this" {
				return "parameter"
			}
		case "rest_pattern":
			for _, ch := range p.Children {
				if ch.Kind != "identifier" && ch.Kind != "comment" && !isTypeNode(ch) && ch.Kind != "type_annotation" {
					return "parameter"
				}
			}
		default:
			return "parameter"
		}
	}
	return ""
}

// unlistedCondition returns the first form of an if condition the pass
// does not evaluate on values: a process-entry guard of the closed list
// (GTS-43, GTS-47, GTS-48) is listed; otherwise only literals, names and
// the operators !, ===, !==, &&, || and ?? over them (no member read, no
// call), row TSS-13.
func (c *entryCapture) unlistedCondition(cond *parse.Node) string {
	if form, _, ok := guardForm(cond); ok && form != facts.TSGuardRead {
		return ""
	}
	if _, ok := c.guardOf(cond); ok {
		return ""
	}
	var walk func(n *parse.Node) string
	walk = func(n *parse.Node) string {
		n = unwrapParens(n)
		if n == nil {
			return ""
		}
		switch n.Kind {
		case "string", "number", "true", "false", "null", "undefined", "identifier":
			return ""
		case "unary_expression":
			if operatorOf(n) != "!" {
				return "condition " + n.Kind
			}
			return walk(n.Fields["argument"])
		case "binary_expression":
			switch operatorOf(n) {
			case "===", "!==", "&&", "||", "??":
				if f := walk(n.Fields["left"]); f != "" {
					return f
				}
				return walk(n.Fields["right"])
			}
		}
		return "condition " + n.Kind
	}
	return walk(cond)
}
