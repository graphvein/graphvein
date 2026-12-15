package rust

// EntryGrammar classifies every named node kind of the bundled
// tree-sitter-rust grammar (v0.24.2) for the entry point capture (T104
// Rust grammar audit, its kind rows RSG-1..RSG-169): "read" (the capture
// handles it), "refuse" (the capture records a refusal marker at its
// span, EntryRefuseRows, and walks it for the names it holds) or "inert"
// (it cannot hold a value occurrence or a binding: the capture skips it
// and everything under it). A kind outside the table goes to the refuse
// handler, never to a silent default (entryDispatch);
// TestEntryGrammarAuditRSCapture (scripts/private) keeps the table equal
// to the audit's kind rows.
var EntryGrammar = map[string]string{
	"abstract_type": "read", "arguments": "read", "array_expression": "read", "array_type": "read",
	"assignment_expression": "read", "async_block": "read", "attribute": "read", "attribute_item": "read",
	"await_expression": "read", "base_field_initializer": "read", "binary_expression": "read", "block": "read",
	"boolean_literal": "read", "bracketed_type": "read", "break_expression": "read", "call_expression": "read",
	"captured_pattern": "read", "char_literal": "read", "closure_expression": "read",
	"closure_parameters": "read", "compound_assignment_expr": "read", "const_item": "read",
	"continue_expression": "read", "crate": "read", "declaration_list": "read", "dynamic_type": "read",
	"else_clause": "read", "enum_item": "read", "enum_variant": "read", "enum_variant_list": "read",
	"escape_sequence": "read", "expression_statement": "read", "extern_crate_declaration": "read",
	"field_declaration": "read", "field_declaration_list": "read", "field_expression": "read",
	"field_identifier": "read", "field_initializer": "read", "field_initializer_list": "read",
	"field_pattern": "read", "for_expression": "read", "foreign_mod_item": "read", "fragment_specifier": "read",
	"function_item": "read", "function_modifiers": "read", "function_signature_item": "read",
	"function_type": "read", "generic_function": "read", "generic_pattern": "read", "generic_type": "read",
	"generic_type_with_turbofish": "read", "identifier": "read", "if_expression": "read", "impl_item": "read",
	"index_expression": "read", "inner_attribute_item": "read", "integer_literal": "read", "label": "read",
	"let_chain": "read", "let_condition": "read", "let_declaration": "read", "loop_expression": "read",
	"macro_definition": "read", "macro_invocation": "read", "macro_rule": "read", "match_arm": "read",
	"match_block": "read", "match_expression": "read", "match_pattern": "read", "metavariable": "read",
	"mod_item": "read", "mut_pattern": "read", "mutable_specifier": "read", "negative_literal": "read",
	"never_type": "read", "or_pattern": "read", "ordered_field_declaration_list": "read", "parameter": "read",
	"parameters": "read", "parenthesized_expression": "read", "pointer_type": "read", "qualified_type": "read",
	"range_expression": "read", "range_pattern": "read", "raw_string_literal": "read", "ref_pattern": "read",
	"reference_expression": "read", "reference_pattern": "read", "reference_type": "read",
	"remaining_field_pattern": "read", "return_expression": "read", "scoped_identifier": "read",
	"scoped_type_identifier": "read", "scoped_use_list": "read", "self": "read", "self_parameter": "read",
	"shorthand_field_identifier": "read", "shorthand_field_initializer": "read", "slice_pattern": "read",
	"source_file": "read", "static_item": "read", "string_content": "read", "string_literal": "read",
	"struct_expression": "read", "struct_item": "read", "struct_pattern": "read", "super": "read",
	"token_binding_pattern": "read", "token_repetition": "read", "token_repetition_pattern": "read",
	"token_tree": "read", "token_tree_pattern": "read", "trait_item": "read", "try_expression": "read",
	"tuple_expression": "read", "tuple_pattern": "read", "tuple_struct_pattern": "read", "tuple_type": "read",
	"type_arguments": "read", "type_binding": "read", "type_cast_expression": "read", "type_identifier": "read",
	"type_item": "read", "type_parameter": "read", "type_parameters": "read", "unary_expression": "read",
	"use_as_clause": "read", "use_declaration": "read", "use_list": "read", "use_wildcard": "read",
	"visibility_modifier": "read", "while_expression": "read",
	"gen_block": "refuse", "try_block": "refuse", "union_item": "refuse", "unsafe_block": "refuse",
	"yield_expression":       "refuse",
	"_declaration_statement": "inert", "_expression": "inert", "_literal": "inert", "_literal_pattern": "inert",
	"_pattern": "inert", "_type": "inert", "associated_type": "inert", "block_comment": "inert",
	"bounded_type": "inert", "const_block": "inert", "const_parameter": "inert", "doc_comment": "inert",
	"empty_statement": "inert", "extern_modifier": "inert", "float_literal": "inert", "for_lifetimes": "inert",
	"higher_ranked_trait_bound": "inert", "inner_doc_comment_marker": "inert", "lifetime": "inert",
	"lifetime_parameter": "inert", "line_comment": "inert", "outer_doc_comment_marker": "inert",
	"primitive_type": "inert", "removed_trait_bound": "inert", "shebang": "inert", "trait_bounds": "inert",
	"unit_expression": "inert", "unit_type": "inert", "use_bounds": "inert", "variadic_parameter": "inert",
	"where_clause": "inert", "where_predicate": "inert"}

// EntryRefuseRows are the grammar audit rows of the refused kinds and of
// the parse error row (RSG-215: the parser's ERROR node or a missing
// token), the row id each refusal marker carries.
var EntryRefuseRows = map[string]string{
	"gen_block":        "RSG-64",
	"try_block":        "RSG-141",
	"union_item":       "RSG-155",
	"unsafe_block":     "RSG-158",
	"yield_expression": "RSG-169",
	"ERROR":            "RSG-215",
}

// EntryMarkedRows are the field rows of the grammar audit the capture
// marks by the name written (RsEntryRefusal.Row besides EntryRefuseRows;
// the link pass resolves the name): RSG-194, a macro invocation the
// capture reads by no name (not std, not reviewed, no macro_rules of the
// file, not an admitted library's), and RSG-196, an attribute that is not
// built in (it may be an attribute macro, or a derive's helper attribute
// that link time recognises). TestEntryGrammarAuditRSCapture checks that
// each is a refuse row of the audit.
var EntryMarkedRows = []string{"RSG-194", "RSG-196"}
