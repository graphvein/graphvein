package golang

// EntryGrammar classifies every named node kind of the bundled
// tree-sitter-go grammar (v0.25.0, internal/parse/grammars) for the entry
// point capture (T104 grammar audit; docs/contract/claims/entry-go.md,
// section "Grammar audit"): "read" (the capture walks or reads it),
// "refuse" (an object written in it is unproven, or a registration in it
// conditional: the capture records it for the link pass) or "inert" (it
// cannot hold a value occurrence or a binding: the capture skips it). The
// capture sends a kind outside this table to its refuse handler, never
// to a silent default; TestEntryGrammarAuditGo keeps the table equal to
// the grammar and to the public audit.
var EntryGrammar = map[string]string{
	"argument_list": "read", "array_type": "read", "assignment_statement": "read", "binary_expression": "read", "blank_identifier": "read",
	"block": "read", "break_statement": "read", "call_expression": "read", "channel_type": "read", "comment": "read",
	"communication_case": "read", "composite_literal": "read", "const_declaration": "read", "const_spec": "read",
	"continue_statement": "read", "dec_statement": "read", "default_case": "read", "defer_statement": "read", "escape_sequence": "read",
	"expression_case": "read", "expression_list": "read", "fallthrough_statement": "read", "expression_statement": "read", "expression_switch_statement": "read",
	"false": "read", "field_declaration": "read", "field_declaration_list": "read", "field_identifier": "read", "for_clause": "read",
	"for_statement": "read", "func_literal": "read", "function_declaration": "read", "function_type": "read", "generic_type": "read",
	"go_statement": "read", "identifier": "read", "if_statement": "read", "implicit_length_array_type": "read", "import_declaration": "read",
	"import_spec": "read", "import_spec_list": "read", "inc_statement": "read", "index_expression": "read", "int_literal": "read",
	"interface_type": "read", "interpreted_string_literal": "read", "interpreted_string_literal_content": "read", "keyed_element": "read",
	"label_name": "read", "labeled_statement": "read", "literal_element": "read", "literal_value": "read", "map_type": "read",
	"method_declaration": "read", "nil": "read", "package_clause": "read", "package_identifier": "read", "parameter_declaration": "read",
	"parameter_list": "read", "parenthesized_expression": "read", "parenthesized_type": "read", "pointer_type": "read",
	"qualified_type": "read", "range_clause": "read", "raw_string_literal": "read", "raw_string_literal_content": "read",
	"receive_statement": "read", "return_statement": "read", "select_statement": "read", "selector_expression": "read",
	"send_statement": "read", "short_var_declaration": "read", "slice_expression": "read", "slice_type": "read", "source_file": "read",
	"statement_list": "read", "struct_type": "read", "true": "read", "type_alias": "read", "type_arguments": "read",
	"type_assertion_expression": "read", "type_case": "read", "type_declaration": "read", "type_identifier": "read",
	"type_parameter_declaration": "read", "type_parameter_list": "read", "type_spec": "read", "type_switch_statement": "read",
	"unary_expression": "read", "var_declaration": "read", "var_spec": "read", "var_spec_list": "read", "variadic_argument": "read",
	"variadic_parameter_declaration": "read",
	"dot":                            "refuse", "goto_statement": "refuse", "type_conversion_expression": "refuse", "type_instantiation_expression": "refuse",
	"_expression": "inert", "_simple_statement": "inert", "_simple_type": "inert", "_statement": "inert", "_type": "inert",
	"empty_statement": "inert", "float_literal": "inert", "imaginary_literal": "inert", "iota": "inert",
	"method_elem": "inert", "negated_type": "inert", "rune_literal": "inert", "type_constraint": "inert", "type_elem": "inert",
}
