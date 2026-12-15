package rust

import (
	"path"
	"sort"
	"strconv"
	"strings"

	"golang.org/x/text/unicode/norm"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// The entry point capture of T104 for Rust files (facts.RsEntry; the Rust
// grammar audit, rows RSG-n). It walks the
// tree-sitter tree the indexer already parses kind by kind as the audit
// classifies the kinds (entryDispatch): every read kind has a capture path,
// every refused kind leaves a refusal marker with its row id, inert kinds
// are skipped by rule and a kind outside the audit goes to the refuse
// handler. Token trees (macro arguments, attribute arguments, macro_rules
// rules) are kept as the parser's own tokens (entryTokens), never lexed by
// hand. It records syntax only; the claim pass decides which crate a path
// names, which macro a name resolves to and what a call does.
// Identifiers drop the raw prefix `r#` and are NFC-normalised as rustc
// compares them (grammar row RSG-206).

// Handlers of entryDispatch.
const (
	entryRead   = "read"
	entryRefuse = "refuse"
	entrySkip   = "skip"
)

// entryCases are the read kinds the walker handles by a case of its own
// (every read kind of the audit: TestEntryDispatchRS).
var entryCases = map[string]bool{}

func init() {
	for _, k := range strings.Fields(`source_file declaration_list block expression_statement let_declaration
		attribute attribute_item inner_attribute_item function_item function_signature_item function_modifiers
		parameters parameter self_parameter closure_expression closure_parameters async_block await_expression
		struct_item field_declaration_list field_declaration ordered_field_declaration_list enum_item enum_variant
		enum_variant_list impl_item trait_item type_item const_item static_item mod_item use_declaration
		scoped_use_list use_list use_as_clause use_wildcard extern_crate_declaration foreign_mod_item
		macro_definition macro_rule macro_invocation token_tree token_tree_pattern token_binding_pattern
		token_repetition token_repetition_pattern metavariable fragment_specifier visibility_modifier
		if_expression else_clause let_condition let_chain match_expression match_block match_arm match_pattern
		loop_expression while_expression for_expression label break_expression continue_expression
		return_expression try_expression call_expression arguments field_expression index_expression
		generic_function struct_expression field_initializer_list field_initializer shorthand_field_initializer
		base_field_initializer binary_expression unary_expression assignment_expression compound_assignment_expr
		reference_expression type_cast_expression range_expression parenthesized_expression tuple_expression
		array_expression identifier scoped_identifier self super crate field_identifier
		shorthand_field_identifier type_identifier scoped_type_identifier generic_type
		generic_type_with_turbofish type_arguments type_binding type_parameters type_parameter reference_type
		pointer_type array_type tuple_type function_type dynamic_type abstract_type never_type bracketed_type
		qualified_type string_literal raw_string_literal string_content escape_sequence char_literal
		integer_literal boolean_literal negative_literal captured_pattern field_pattern generic_pattern
		mut_pattern mutable_specifier or_pattern range_pattern ref_pattern reference_pattern
		remaining_field_pattern slice_pattern struct_pattern tuple_pattern tuple_struct_pattern`) {
		entryCases[k] = true
	}
}

// entryDispatch names the handler of a node kind: the read handler for a
// read kind of the audit (EntryGrammar), skip for an inert kind, and the
// refuse handler for a refused kind, the parser's ERROR node and any kind
// the audit does not list (no silent default).
func entryDispatch(kind string) string {
	switch EntryGrammar[kind] {
	case "read":
		return entryRead
	case "inert":
		return entrySkip
	}
	return entryRefuse
}

// entryStdMacros are the stable std macros of the Rust runtime audit (its
// listing's macros, plus `addr_of`/`addr_of_mut` under std::ptr): an
// invocation of one by its bare name or under std::, core:: or alloc::
// keeps its tokens (link time checks that a bare name is not shadowed,
// grammar row RSG-193).
var entryStdMacros = map[string]bool{}

func init() {
	for _, m := range strings.Fields(`assert assert_eq assert_matches assert_ne cfg cfg_select column compile_error
		concat dbg debug_assert debug_assert_eq debug_assert_matches debug_assert_ne env eprint eprintln file
		format format_args include include_bytes include_str is_x86_feature_detected line matches module_path
		option_env panic print println stringify thread_local todo try unimplemented unreachable vec write writeln
		addr_of addr_of_mut`) {
		entryStdMacros[m] = true
	}
}

// entryLibraryMacros are the macros of the admitted libraries the API
// audit reads (clap's `command!`, `arg!`, `value_parser!` and the
// `crate_*!` macros; rmcp exports none the rows read), kept with their
// tokens under their library's path or bare (a `use` decides at link
// time).
var entryLibraryMacros = map[string]bool{
	"command": true, "arg": true, "value_parser": true, "crate_name": true, "crate_version": true,
	"crate_authors": true, "crate_description": true,
}

// entryExitMacros are the std macros the runtime audit classes as
// panicking (RsEntryExit kinds).
var entryExitMacros = map[string]string{
	"panic": facts.RsExitPanic, "unreachable": facts.RsExitPanic, "todo": facts.RsExitPanic, "unimplemented": facts.RsExitPanic,
	"assert": facts.RsExitAssert, "assert_eq": facts.RsExitAssert, "assert_ne": facts.RsExitAssert, "assert_matches": facts.RsExitAssert,
	"debug_assert": facts.RsExitDebugAssert, "debug_assert_eq": facts.RsExitDebugAssert, "debug_assert_ne": facts.RsExitDebugAssert,
	"debug_assert_matches": facts.RsExitDebugAssert,
}

// entryExitCalls are the last path segments of the std functions the
// runtime audit classes as exiting or always panicking, by the name a
// call writes (the link pass decides whether the path is the runtime's).
var entryExitCalls = map[string]string{
	"exit": facts.RsExitExit, "abort": facts.RsExitExit,
	"panic_any": facts.RsExitPanic, "resume_unwind": facts.RsExitPanic,
}

// entryExitMethods are the method names the runtime audit classes as
// exiting (`CommandExt::exec`) or panicking on a value (`unwrap` family).
var entryExitMethods = map[string]string{
	"exec": facts.RsExitExit, "unwrap": facts.RsExitUnwrap, "expect": facts.RsExitUnwrap,
	"unwrap_err": facts.RsExitUnwrap, "expect_err": facts.RsExitUnwrap,
}

// entryBuiltinAttrs are the attributes that are no attribute macro (rustc's
// built-in attributes, grammar row RSG-14, and the tool attributes):
// every other attribute path leaves an RSG-196 marker by name.
var entryBuiltinAttrs = map[string]bool{}

func init() {
	for _, a := range strings.Fields(`doc allow warn deny forbid expect deprecated must_use non_exhaustive repr inline
		cold track_caller automatically_derived cfg cfg_attr derive path test bench ignore should_panic macro_use
		macro_export no_mangle export_name link_section link link_name link_ordinal no_link used no_std no_core
		no_implicit_prelude no_main recursion_limit type_length_limit windows_subsystem crate_name crate_type
		global_allocator panic_handler target_feature instruction_set proc_macro proc_macro_derive
		proc_macro_attribute feature debugger_visualizer collapse_debuginfo unsafe naked optimize coverage
		patchable_function_entry`) {
		entryBuiltinAttrs[a] = true
	}
}

// builtinAttr reports whether an attribute path is built in: a listed name
// or a tool attribute (`rustfmt::`, `clippy::`, `diagnostic::`, `rust_analyzer::`).
func builtinAttr(p string) bool {
	if entryBuiltinAttrs[p] {
		return true
	}
	for _, tool := range []string{"rustfmt::", "clippy::", "diagnostic::", "rust_analyzer::", "rustdoc::"} {
		if strings.HasPrefix(p, tool) {
			return true
		}
	}
	return false
}

// entryIdent is an identifier as rustc compares it: without the raw
// prefix and NFC-normalised (grammar rows RSG-70, RSG-206).
func entryIdent(s string) string {
	s = strings.TrimPrefix(s, "r#")
	if norm.NFC.IsNormalString(s) {
		return s
	}
	return norm.NFC.String(s)
}

// EntryGate reports the admitted libraries the file's paths name and its
// target gates, read from the syntax tree only: an identifier naming a
// library (a path's first segment, a use tree, an extern crate, an
// attribute path or a token of attribute or macro arguments), the binary
// target file names (`main.rs`, a file directly under `bin/`) and a
// module-level `fn main`.
func EntryGate(file string, root *parse.Node) (libraries []string, bin, main bool) {
	if root == nil {
		return nil, false, false
	}
	base := path.Base(file)
	bin = base == "main.rs" || path.Base(path.Dir(file)) == "bin"
	seen := map[string]bool{}
	var walk func(*parse.Node)
	walk = func(n *parse.Node) {
		switch n.Kind {
		case "identifier", "type_identifier":
			if lib := facts.RsEntryLibrary(entryIdent(n.Text)); lib != "" {
				seen[lib] = true
			}
			return
		case "line_comment", "block_comment", "string_literal", "raw_string_literal", "char_literal":
			return
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	for _, c := range root.Children {
		if c.Kind == "function_item" && entryIdent(facts.Text(c.Fields["name"])) == "main" {
			main = true
		}
		walk(c)
	}
	for lib := range seen {
		libraries = append(libraries, lib)
	}
	sort.Strings(libraries)
	return libraries, bin, main
}

// entryCapture holds the state of one file's capture.
type entryCapture struct {
	source []byte
	out    *facts.RsEntry
	lite   bool
	// rules are the names the file's macro_rules definitions declare.
	rules map[string]bool
	// funcs maps a closure or async block node to 1 + its record index,
	// blocks a block-like expression node to 1 + its first block index in
	// the record holding it, macros an invocation node to 1 + its index.
	funcs  map[*parse.Node]int
	blocks map[*parse.Node]int
	macros map[*parse.Node]int
	// callRef maps a recorded call node to 1 + its index in its record's
	// Calls, tryRef a `?` node to 1 + its index in Tries; self is the call
	// whose own tree is being reduced.
	callRef map[*parse.Node]int
	tryRef  map[*parse.Node]int
	self    *parse.Node
	// stmt, awaited and tried are the call nodes that are an expression
	// statement of their own, directly awaited or directly followed by `?`.
	stmt, awaited, tried map[*parse.Node]bool
}

// rspan is the compact span of a node.
func rspan(n *parse.Node) facts.RsSpan { return facts.RsSpanOf(facts.Span(n)) }

// entryFrame is the state of one record while its body is walked.
type entryFrame struct {
	index int
	f     *facts.RsEntryFunc
	// module is the inline module path of the record.
	module string
}

// itemCtx is where an item is written: its inline module path, the
// enclosing impl, trait, foreign block or mod item (1 + its index), and the
// record and block of a local item.
type itemCtx struct {
	module string
	parent int
	fr     *entryFrame
	block  int
}

// CaptureEntry captures a file's entry point syntax (facts.RsEntry): in
// full for a file that passes a gate (EntryGate), as a lite record for
// every other file; nil for a lite file with nothing to keep (no item,
// macro or refusal).
func CaptureEntry(file string, source []byte, root *parse.Node) *facts.RsEntry {
	if root == nil {
		return nil
	}
	libraries, bin, main := EntryGate(file, root)
	out := &facts.RsEntry{Libraries: libraries, Bin: bin, Main: main}
	switch {
	case len(libraries) > 0:
		out.Gate = facts.RsGateLibrary
	case bin:
		out.Gate = facts.RsGateBin
	case main:
		out.Gate = facts.RsGateMain
	default:
		out.Lite = true
	}
	c := &entryCapture{source: source, out: out, lite: out.Lite, rules: map[string]bool{},
		funcs: map[*parse.Node]int{}, blocks: map[*parse.Node]int{}, macros: map[*parse.Node]int{},
		callRef: map[*parse.Node]int{}, tryRef: map[*parse.Node]int{},
		stmt: map[*parse.Node]bool{}, awaited: map[*parse.Node]bool{}, tried: map[*parse.Node]bool{}}
	c.collectRules(root)
	c.items(root.Children, itemCtx{}, &out.Inner)
	out.Funcs, out.Items, out.Macros, out.Refusals = exact(out.Funcs), exact(out.Items), exact(out.Macros), exact(out.Refusals)
	if c.lite && len(out.Items) == 0 && len(out.Macros) == 0 && len(out.Refusals) == 0 && len(out.Inner) == 0 {
		return nil
	}
	return out
}

// collectRules records the names of the file's macro_rules definitions,
// wherever they are written (their textual scope is decided at link time).
func (c *entryCapture) collectRules(n *parse.Node) {
	if n.Kind == "macro_definition" {
		c.rules[entryIdent(facts.Text(n.Fields["name"]))] = true
	}
	for _, ch := range n.Children {
		c.collectRules(ch)
	}
}

// refuse records a refusal marker for a refused kind, a parse error or a
// kind outside the audit (row "unlisted" when no row names it).
func (c *entryCapture) refuse(fr *entryFrame, n *parse.Node, block int) {
	row := EntryRefuseRows[n.Kind]
	if row == "" {
		row = "unlisted"
	}
	c.refuseRow(fr, row, n.Kind, "", n, block)
}

// refuseRow records a refusal marker of an audit row.
func (c *entryCapture) refuseRow(fr *entryFrame, row, kind, name string, n *parse.Node, block int) {
	r := facts.RsEntryRefusal{Row: row, Kind: kind, Name: name, Block: block, Span: rspan(n)}
	if fr != nil {
		r.Func = fr.index + 1
	}
	c.out.Refusals = append(c.out.Refusals, r)
}

// skipped reports a node the walkers pass over: comments and the other
// inert kinds.
func skipped(n *parse.Node) bool {
	return n == nil || EntryGrammar[n.Kind] == "inert"
}

// items captures a list of items (a file, a declaration list, an inline
// module's body). Outer attributes attach to the next item; inner ones go
// to inner (the file's, or the enclosing item's).
func (c *entryCapture) items(list []*parse.Node, ctx itemCtx, inner *[]facts.RsAttr) {
	var pending []facts.RsAttr
	for _, n := range list {
		switch {
		case n.Kind == "attribute_item":
			pending = append(pending, c.attribute(ctx.fr, n, ctx.block, false))
			continue
		case n.Kind == "inner_attribute_item":
			a := c.attribute(ctx.fr, n, ctx.block, true)
			if inner != nil {
				*inner = append(*inner, a)
			}
			continue
		case skipped(n):
			continue
		}
		c.item(n, ctx, pending)
		pending = nil
	}
}

// item captures one item with its outer attributes; returns 1 + its index
// in Items (0 when n is no item).
func (c *entryCapture) item(n *parse.Node, ctx itemCtx, attrs []facts.RsAttr) int {
	kind := map[string]string{
		"function_item": facts.RsItemFn, "function_signature_item": facts.RsItemFn, "struct_item": facts.RsItemStruct,
		"union_item": facts.RsItemUnion, "enum_item": facts.RsItemEnum, "trait_item": facts.RsItemTrait,
		"impl_item": facts.RsItemImpl, "type_item": facts.RsItemType, "const_item": facts.RsItemConst,
		"static_item": facts.RsItemStatic, "mod_item": facts.RsItemMod, "use_declaration": facts.RsItemUse,
		"extern_crate_declaration": facts.RsItemExtern, "foreign_mod_item": facts.RsItemForeign,
		"macro_definition": facts.RsItemMacro, "macro_invocation": facts.RsItemInvoke,
	}[n.Kind]
	if kind == "" {
		// A kind no item case reads in an item list: refused (ERROR, a
		// kind outside the audit) or read by the expression walker.
		if entryDispatch(n.Kind) == entryRefuse {
			c.refuse(ctx.fr, n, ctx.block)
		}
		if ctx.fr != nil {
			c.expr(ctx.fr, n, ctx.block, facts.RsUseOther, "")
		} else {
			c.orphan(n)
		}
		return 0
	}
	if kind == facts.RsItemUnion {
		c.refuse(ctx.fr, n, ctx.block)
	}
	it := facts.RsEntryItem{Kind: kind, Module: ctx.module, Vis: visibility(n), Attrs: attrs, Parent: ctx.parent, Block: ctx.block, Span: rspan(n)}
	if ctx.fr != nil {
		it.Func = ctx.fr.index + 1
	}
	if name := n.Fields["name"]; name != nil && kind != facts.RsItemExtern {
		it.Name = entryIdent(name.Text)
	}
	it.Generics = typeParamNames(n.Fields["type_parameters"])
	c.markAttrs(ctx.fr, attrs, ctx.block)
	index := len(c.out.Items)
	c.out.Items = append(c.out.Items, it)
	self := index + 1
	if ctx.fr != nil && it.Name != "" && kind != facts.RsItemImpl && kind != facts.RsItemUse && kind != facts.RsItemMacro {
		ctx.fr.f.Bindings = append(ctx.fr.f.Bindings, facts.RsBinding{Kind: facts.RsBindItem, Names: []string{it.Name}, Block: ctx.block, Scope: ctx.block, Item: self, Span: rspan(n)})
	}
	switch n.Kind {
	case "function_item", "function_signature_item":
		it.Record = c.function(n, ctx, self, it.Name)
	case "struct_item", "union_item":
		it.Shape, it.Fields = c.fields(n.Fields["body"])
	case "enum_item":
		if body := n.Fields["body"]; body != nil {
			it.Variants = c.variants(body)
		}
	case "impl_item":
		it.Type = c.typePtr(n.Fields["type"])
		it.Trait = c.typePtr(n.Fields["trait"])
		for _, t := range n.Tokens {
			switch t {
			case "!":
				it.Negative = true
			case "unsafe":
				it.Unsafe = true
			}
		}
		if body := n.Fields["body"]; body != nil {
			c.out.Items[index] = it
			var inner []facts.RsAttr
			c.items(body.Children, itemCtx{module: ctx.module, parent: self, fr: ctx.fr, block: ctx.block}, &inner)
			it.Attrs = append(it.Attrs, inner...)
		}
	case "trait_item":
		for _, t := range n.Tokens {
			if t == "unsafe" {
				it.Unsafe = true
			}
		}
		if body := n.Fields["body"]; body != nil {
			c.out.Items[index] = it
			var inner []facts.RsAttr
			c.items(body.Children, itemCtx{module: ctx.module, parent: self, fr: ctx.fr, block: ctx.block}, &inner)
			it.Attrs = append(it.Attrs, inner...)
		}
	case "foreign_mod_item":
		for _, ch := range n.Children {
			if ch.Kind == "extern_modifier" {
				it.Name = "C"
				if s := firstOfKind(ch, "string_literal"); s != nil {
					it.Name, _ = StringLiteral(s.Text)
				}
			}
		}
		if body := n.Fields["body"]; body != nil {
			c.out.Items[index] = it
			var inner []facts.RsAttr
			c.items(body.Children, itemCtx{module: ctx.module, parent: self, fr: ctx.fr, block: ctx.block}, &inner)
			it.Attrs = append(it.Attrs, inner...)
		}
	case "type_item":
		it.Type = c.typePtr(n.Fields["type"])
	case "const_item", "static_item":
		it.Type = c.typePtr(n.Fields["type"])
		for _, ch := range n.Children {
			if ch.Kind == "mutable_specifier" {
				it.Mut = true
			}
		}
		if v := n.Fields["value"]; v != nil {
			k := facts.RsFuncConst
			if n.Kind == "static_item" {
				k = facts.RsFuncStatic
			}
			it.Record = c.initialiser(n, v, ctx, self, it.Name, k)
		}
	case "mod_item":
		for _, a := range attrs {
			if a.Path == "path" && a.Value != nil && a.Value.Kind == facts.RsString {
				it.Path = a.Value.Value
			}
		}
		if body := n.Fields["body"]; body != nil {
			it.Inline = true
			module := it.Name
			if ctx.module != "" {
				module = ctx.module + "::" + it.Name
			}
			if ctx.fr != nil {
				// A mod item in a block: its items are no items of the
				// file's module tree, but still the function's syntax.
				module = ctx.module
			}
			c.out.Items[index] = it
			var inner []facts.RsAttr
			c.items(body.Children, itemCtx{module: module, parent: self, fr: ctx.fr, block: ctx.block}, &inner)
			it.Attrs = append(it.Attrs, inner...)
		}
	case "use_declaration":
		t := useTree(n.Fields["argument"])
		it.Use = &t
	case "extern_crate_declaration":
		it.Crate = entryIdent(facts.Text(n.Fields["name"]))
		it.Name = it.Crate
		if alias := n.Fields["alias"]; alias != nil {
			it.Name = entryIdent(alias.Text)
		}
	case "macro_definition":
		for _, r := range n.Children {
			if r.Kind != "macro_rule" {
				continue
			}
			it.Rules = append(it.Rules, facts.RsMacroRule{Pattern: c.tokens(r.Fields["left"]), Body: c.tokens(r.Fields["right"]), Span: rspan(r)})
		}
	case "macro_invocation":
		it.Name = ""
		it.Macro = c.macro(ctx.fr, n, ctx.block, facts.RsMacroItem)
	}
	c.out.Items[index] = it
	return self
}

// orphan walks a node outside any record (a parse error at module level,
// a kind outside the audit): its macros and refusals are still recorded.
func (c *entryCapture) orphan(n *parse.Node) {
	for _, ch := range n.Children {
		switch {
		case ch.Kind == "macro_invocation":
			c.macro(nil, ch, 0, facts.RsMacroItem)
		case entryDispatch(ch.Kind) == entryRefuse:
			c.refuse(nil, ch, 0)
			c.orphan(ch)
		default:
			c.orphan(ch)
		}
	}
}

// markAttrs leaves an RSG-196 marker for each attribute that is not built
// in (by name: the link pass decides whether it is an attribute macro or
// a derive's helper attribute).
func (c *entryCapture) markAttrs(fr *entryFrame, attrs []facts.RsAttr, block int) {
	for _, a := range attrs {
		if a.Path != "" && !builtinAttr(a.Path) {
			c.out.Refusals = append(c.out.Refusals, facts.RsEntryRefusal{Row: "RSG-196", Kind: "attribute", Name: a.Path, Func: frIndex(fr), Block: block, Span: a.Span})
		}
		for _, t := range a.Then {
			if t.Path != "" && !builtinAttr(t.Path) {
				c.out.Refusals = append(c.out.Refusals, facts.RsEntryRefusal{Row: "RSG-196", Kind: "attribute", Name: t.Path, Func: frIndex(fr), Block: block, Span: a.Span})
			}
		}
	}
}

func frIndex(fr *entryFrame) int {
	if fr == nil {
		return 0
	}
	return fr.index + 1
}

func firstOfKind(n *parse.Node, kind string) *parse.Node {
	for _, ch := range n.Children {
		if ch.Kind == kind {
			return ch
		}
	}
	return nil
}

// typeParamNames are the names of a type_parameters list's type and const
// parameters (lifetimes are inert).
func typeParamNames(n *parse.Node) []string {
	if n == nil {
		return nil
	}
	var out []string
	for _, p := range n.Children {
		if p.Kind == "type_parameter" || p.Kind == "const_parameter" {
			if name := p.Fields["name"]; name != nil {
				out = append(out, entryIdent(name.Text))
			}
		}
	}
	return out
}

// fields reads a struct's or variant's field list.
func (c *entryCapture) fields(body *parse.Node) (string, []facts.RsField) {
	if body == nil {
		return "unit", nil
	}
	var out []facts.RsField
	var pending []facts.RsAttr
	switch body.Kind {
	case "field_declaration_list":
		for _, f := range body.Children {
			switch f.Kind {
			case "attribute_item":
				pending = append(pending, c.attribute(nil, f, 0, false))
			case "field_declaration":
				out = append(out, facts.RsField{Name: entryIdent(facts.Text(f.Fields["name"])), Vis: visibility(f), Type: c.typePtr(f.Fields["type"]), Attrs: pending, Span: rspan(f)})
				pending = nil
			}
		}
		return "named", out
	case "ordered_field_declaration_list":
		// Children: per field optional attributes and visibility, then
		// its type (several `type` fields share one name: read children).
		vis := ""
		start := -1
		for _, f := range body.Children {
			switch {
			case f.Kind == "attribute_item":
				pending = append(pending, c.attribute(nil, f, 0, false))
				if start < 0 {
					start = int(f.Start)
				}
			case f.Kind == "visibility_modifier":
				vis = compact(f.Text)
				if start < 0 {
					start = int(f.Start)
				}
			case trivia(f):
			default:
				sp := rspan(f)
				out = append(out, facts.RsField{Name: strconv.Itoa(len(out)), Vis: vis, Type: c.typePtr(f), Attrs: pending, Span: sp})
				pending, vis, start = nil, "", -1
			}
		}
		return "tuple", out
	}
	return "unit", nil
}

// variants reads an enum's variant list.
func (c *entryCapture) variants(body *parse.Node) []facts.RsVariant {
	var out []facts.RsVariant
	var pending []facts.RsAttr
	for _, v := range body.Children {
		switch v.Kind {
		case "attribute_item":
			pending = append(pending, c.attribute(nil, v, 0, false))
		case "enum_variant":
			shape, fields := c.fields(v.Fields["body"])
			out = append(out, facts.RsVariant{Name: entryIdent(facts.Text(v.Fields["name"])), Vis: visibility(v), Attrs: pending, Shape: shape, Fields: fields, Value: c.constPtr(v.Fields["value"]), Span: rspan(v)})
			pending = nil
		}
	}
	return out
}

// useTree reads a use declaration's argument.
func useTree(n *parse.Node) facts.RsUseTree {
	if n == nil {
		return facts.RsUseTree{}
	}
	switch n.Kind {
	case "scoped_use_list":
		t := facts.RsUseTree{Path: pathText(n.Fields["path"]), Group: true}
		if l := n.Fields["list"]; l != nil {
			for _, ch := range l.Children {
				if !trivia(ch) && ch.Kind != "attribute_item" {
					t.List = append(t.List, useTree(ch))
				}
			}
		}
		return t
	case "use_list":
		t := facts.RsUseTree{Group: true}
		for _, ch := range n.Children {
			if !trivia(ch) && ch.Kind != "attribute_item" {
				t.List = append(t.List, useTree(ch))
			}
		}
		return t
	case "use_as_clause":
		return facts.RsUseTree{Path: pathText(n.Fields["path"]), Alias: entryIdent(facts.Text(n.Fields["alias"]))}
	case "use_wildcard":
		p := ""
		for _, ch := range n.Children {
			if !trivia(ch) {
				p = pathText(ch)
			}
		}
		return facts.RsUseTree{Path: p, Glob: true}
	}
	return facts.RsUseTree{Path: pathText(n)}
}

// pathText is a path as written, white space and generic arguments
// removed, identifiers normalised (`a::b::C`, `::std::x`, `<X as T>::m`).
func pathText(n *parse.Node) string {
	if n == nil {
		return ""
	}
	switch n.Kind {
	case "identifier", "type_identifier", "field_identifier", "shorthand_field_identifier":
		return entryIdent(n.Text)
	case "scoped_identifier", "scoped_type_identifier":
		name := pathText(n.Fields["name"])
		p := n.Fields["path"]
		if p == nil {
			if strings.HasPrefix(strings.TrimSpace(n.Text), "::") {
				return "::" + name
			}
			return name
		}
		return pathText(p) + "::" + name
	case "generic_function":
		return pathText(n.Fields["function"])
	case "generic_type", "generic_type_with_turbofish":
		return pathText(n.Fields["type"])
	case "bracketed_type":
		return compactType(n.Text)
	}
	return compactType(n.Text)
}

// extractEntry sets the entry payload version on a file's facts and its
// capture. A failure of the capture never stops the file's extraction:
// the payload is then a lite record holding one capture_failed marker.
func extractEntry(file string, source []byte, root *parse.Node, r *facts.RustFacts) {
	r.EntryVersion = facts.RsEntryVersion
	defer func() {
		if v := recover(); v != nil {
			r.Entry = &facts.RsEntry{Lite: true, Refusals: []facts.RsEntryRefusal{{Row: "capture_failed", Kind: "source_file"}}}
		}
	}()
	r.Entry = CaptureEntry(file, source, root)
}

// rejectEntry keeps the entry payload of a refused file (rows RS-F2,
// RS-F3), marked rejected with an RSG-215 marker of the form (a syntax
// error tree-sitter recovered from, also a missing token, or a lone CR):
// the claim pass reads no claim from it.
func rejectEntry(old, r *facts.RustFacts, form string) {
	r.EntryVersion = facts.RsEntryVersion
	if old == nil || old.Entry == nil {
		r.Entry = &facts.RsEntry{Lite: true}
	} else {
		r.Entry = old.Entry
	}
	r.Entry.Rejected = true
	r.Entry.Refusals = append(r.Entry.Refusals, facts.RsEntryRefusal{Row: EntryRefuseRows["ERROR"], Kind: form})
}

// trivia reports a node that is no operand: comments, an empty statement,
// doc comment markers (inert kinds that hold no syntax of a value; the
// other inert kinds, as `()` or a float literal, are operands).
func trivia(n *parse.Node) bool {
	if n == nil {
		return true
	}
	switch n.Kind {
	case "line_comment", "block_comment", "doc_comment", "empty_statement", "shebang", "inner_doc_comment_marker", "outer_doc_comment_marker":
		return true
	}
	return false
}
