package typescript

// EntryGrammar classifies every named node kind of the bundled
// tree-sitter-typescript, tsx (v0.23.2) and tree-sitter-javascript
// (v0.25.0) grammars for the entry point capture (T104 TypeScript grammar
// audit, entry-typescript.md "Grammar audit"; the kind rows): "read" (the
// capture handles it), "refuse" (the capture records a refusal marker at
// its span, EntryRefuseRows) or "inert" (it cannot hold a value
// occurrence or a binding: the capture skips it and everything under it).
// A kind outside the table goes to the refuse handler, never to a silent
// default (entryDispatch); TestEntryGrammarAuditTSCapture (scripts/private)
// keeps the table equal to the audit's kind rows.
var EntryGrammar = map[string]string{
	"abstract_class_declaration": "read", "accessibility_modifier": "read", "arguments": "read", "array": "read",
	"array_pattern": "read", "arrow_function": "read", "as_expression": "read", "assignment_expression": "read",
	"assignment_pattern": "read", "augmented_assignment_expression": "read", "await_expression": "read",
	"binary_expression": "read", "break_statement": "read", "call_expression": "read", "catch_clause": "read", "class": "read",
	"class_body": "read", "class_declaration": "read", "class_heritage": "read", "class_static_block": "read",
	"computed_property_name": "read", "continue_statement": "read", "do_statement": "read", "else_clause": "read",
	"enum_assignment": "read", "enum_body": "read", "enum_declaration": "read", "escape_sequence": "read", "export_clause": "read",
	"export_specifier": "read", "export_statement": "read", "expression_statement": "read", "extends_clause": "read",
	"false": "read", "field_definition": "read", "finally_clause": "read", "for_in_statement": "read", "for_statement": "read",
	"formal_parameters": "read", "function_declaration": "read", "function_expression": "read", "generator_function": "read",
	"generator_function_declaration": "read", "identifier": "read", "if_statement": "read", "import": "read",
	"import_alias": "read", "import_clause": "read", "import_require_clause": "read", "import_specifier": "read",
	"import_statement": "read", "instantiation_expression": "read", "internal_module": "read", "jsx_attribute": "read",
	"jsx_element": "read", "jsx_expression": "read", "jsx_opening_element": "read", "jsx_self_closing_element": "read",
	"labeled_statement": "read", "lexical_declaration": "read", "member_expression": "read", "method_definition": "read",
	"module": "read", "named_imports": "read", "namespace_export": "read", "namespace_import": "read", "nested_identifier": "read",
	"new_expression": "read", "non_null_expression": "read", "null": "read", "number": "read", "object": "read",
	"object_assignment_pattern": "read", "object_pattern": "read", "optional_chain": "read", "optional_parameter": "read",
	"pair": "read", "pair_pattern": "read", "parenthesized_expression": "read", "private_property_identifier": "read",
	"program": "read", "property_identifier": "read", "public_field_definition": "read", "required_parameter": "read",
	"rest_pattern": "read", "return_statement": "read", "satisfies_expression": "read", "sequence_expression": "read",
	"shorthand_property_identifier": "read", "shorthand_property_identifier_pattern": "read", "spread_element": "read",
	"statement_block": "read", "statement_identifier": "read", "string": "read", "string_fragment": "read",
	"subscript_expression": "read", "super": "read", "switch_body": "read", "switch_case": "read", "switch_default": "read",
	"switch_statement": "read", "template_string": "read", "template_substitution": "read", "ternary_expression": "read",
	"this": "read", "throw_statement": "read", "true": "read", "try_statement": "read", "type_assertion": "read",
	"unary_expression": "read", "undefined": "read", "update_expression": "read", "using_declaration": "read",
	"variable_declaration": "read", "variable_declarator": "read", "while_statement": "read", "yield_expression": "read",
	"decorator": "refuse", "with_statement": "refuse",
	"abstract_method_signature": "inert", "adding_type_annotation": "inert", "ambient_declaration": "inert", "array_type": "inert",
	"asserts": "inert", "asserts_annotation": "inert", "call_signature": "inert", "comment": "inert", "conditional_type": "inert",
	"constraint": "inert", "construct_signature": "inert", "constructor_type": "inert", "debugger_statement": "inert",
	"declaration": "inert", "default_type": "inert", "empty_statement": "inert", "existential_type": "inert", "expression": "inert",
	"extends_type_clause": "inert", "flow_maybe_type": "inert", "function_signature": "inert", "function_type": "inert",
	"generic_type": "inert", "hash_bang_line": "inert", "html_character_reference": "inert", "html_comment": "inert",
	"implements_clause": "inert", "import_attribute": "inert", "index_signature": "inert", "index_type_query": "inert",
	"infer_type": "inert", "interface_body": "inert", "interface_declaration": "inert", "intersection_type": "inert",
	"jsx_closing_element": "inert", "jsx_namespace_name": "inert", "jsx_text": "inert", "literal_type": "inert",
	"lookup_type": "inert", "mapped_type_clause": "inert", "meta_property": "inert", "method_signature": "inert",
	"nested_type_identifier": "inert", "object_type": "inert", "omitting_type_annotation": "inert",
	"opting_type_annotation": "inert", "optional_type": "inert", "override_modifier": "inert", "parenthesized_type": "inert",
	"pattern": "inert", "predefined_type": "inert", "primary_expression": "inert", "primary_type": "inert",
	"property_signature": "inert", "readonly_type": "inert", "regex": "inert", "regex_flags": "inert", "regex_pattern": "inert",
	"rest_type": "inert", "statement": "inert", "template_literal_type": "inert", "template_type": "inert", "this_type": "inert",
	"tuple_type": "inert", "type": "inert", "type_alias_declaration": "inert", "type_annotation": "inert",
	"type_arguments": "inert", "type_identifier": "inert", "type_parameter": "inert", "type_parameters": "inert",
	"type_predicate": "inert", "type_predicate_annotation": "inert", "type_query": "inert", "union_type": "inert",
}

// EntryRefuseRows are the grammar audit rows of the refused kinds and of
// the parse error row (TSG-237: the parser's ERROR node), the row id each
// refusal marker carries.
var EntryRefuseRows = map[string]string{
	"decorator":      "TSG-43",
	"with_statement": "TSG-193",
	"ERROR":          "TSG-237",
}
