package python

// EntryGrammar classifies every named node kind of the bundled
// tree-sitter-python grammar (v0.25.0) for the entry point capture (T104
// Python grammar audit, its tree-sitter kind rows PYG-1..PYG-129): "read"
// (the capture handles it), "refuse" (the capture records a refusal
// marker at its span, EntryRefuseRows) or
// "inert" (it cannot hold a value occurrence or a binding: the capture
// skips it and everything under it). A kind outside the table goes to the
// refuse handler, never to a silent default (entryDispatch);
// TestEntryGrammarAuditPyCapture (scripts/private) keeps the table equal to
// the audit's kind rows.
var EntryGrammar = map[string]string{
	"aliased_import": "read", "argument_list": "read", "as_pattern": "read", "as_pattern_target": "read",
	"assert_statement": "read", "assignment": "read", "attribute": "read", "augmented_assignment": "read",
	"await": "read", "binary_operator": "read", "block": "read", "boolean_operator": "read", "break_statement": "read",
	"call": "read", "case_clause": "read", "case_pattern": "read", "class_definition": "read", "class_pattern": "read",
	"comparison_operator": "read", "complex_pattern": "read", "concatenated_string": "read",
	"conditional_expression": "read", "constrained_type": "read", "continue_statement": "read",
	"decorated_definition": "read", "decorator": "read", "default_parameter": "read", "delete_statement": "read",
	"dict_pattern": "read", "dictionary": "read", "dictionary_comprehension": "read", "dictionary_splat": "read",
	"dictionary_splat_pattern": "read", "dotted_name": "read", "elif_clause": "read", "ellipsis": "read",
	"else_clause": "read", "escape_interpolation": "read", "escape_sequence": "read", "except_clause": "read",
	"expression_list": "read", "expression_statement": "read", "false": "read", "finally_clause": "read", "float": "read",
	"for_in_clause": "read", "for_statement": "read", "format_expression": "read", "format_specifier": "read",
	"function_definition": "read", "future_import_statement": "read", "generator_expression": "read",
	"generic_type": "read", "global_statement": "read", "identifier": "read", "if_clause": "read", "if_statement": "read",
	"import_from_statement": "read", "import_prefix": "read", "import_statement": "read", "integer": "read",
	"interpolation": "read", "keyword_argument": "read", "keyword_pattern": "read", "keyword_separator": "read",
	"lambda": "read", "lambda_parameters": "read", "list": "read", "list_comprehension": "read", "list_pattern": "read",
	"list_splat": "read", "list_splat_pattern": "read", "match_statement": "read", "member_type": "read",
	"module": "read", "named_expression": "read", "none": "read", "nonlocal_statement": "read", "not_operator": "read",
	"pair": "read", "parameters": "read", "parenthesized_expression": "read", "parenthesized_list_splat": "read",
	"pattern_list": "read", "positional_separator": "read", "raise_statement": "read", "relative_import": "read",
	"return_statement": "read", "set": "read", "set_comprehension": "read", "slice": "read", "splat_pattern": "read",
	"splat_type": "read", "string": "read", "string_content": "read", "string_start": "read", "subscript": "read",
	"true": "read", "try_statement": "read", "tuple": "read", "tuple_pattern": "read", "type": "read",
	"type_alias_statement": "read", "type_parameter": "read", "typed_default_parameter": "read",
	"typed_parameter": "read", "unary_operator": "read", "union_pattern": "read", "union_type": "read",
	"while_statement": "read", "wildcard_import": "read", "with_clause": "read", "with_item": "read",
	"with_statement": "read", "yield": "read",
	"chevron": "refuse", "exec_statement": "refuse", "print_statement": "refuse",
	"_compound_statement": "inert", "_simple_statement": "inert", "comment": "inert", "expression": "inert",
	"line_continuation": "inert", "parameter": "inert", "pass_statement": "inert", "pattern": "inert",
	"primary_expression": "inert", "string_end": "inert", "type_conversion": "inert",
}

// EntryRefuseRows are the grammar audit rows of the refused kinds and of
// the parse error row (PYG-335: the parser's ERROR node, a missing token,
// or a form the reference Python rejects), the row id each refusal marker
// carries.
var EntryRefuseRows = map[string]string{
	"chevron":         "PYG-22",
	"exec_statement":  "PYG-44",
	"print_statement": "PYG-86",
	"ERROR":           "PYG-335",
}

// EntryMarkedRows are the field rows of the grammar audit the capture
// marks by syntax or by the name a call writes (PyEntryRefusal.Row besides
// EntryRefuseRows): barry_as_FLUFL, the dynamic forms PYG-305..PYG-310 and
// PYG-313, the 3-argument type(), a module `__getattr__`/`__dir__` and a
// `__path__` change. TestEntryGrammarAuditPyCapture checks that each is a
// refuse row of the audit.
var EntryMarkedRows = []string{"PYG-266", "PYG-305", "PYG-306", "PYG-307", "PYG-308", "PYG-309", "PYG-310", "PYG-313", "PYG-320", "PYG-331", "PYG-332"}
