package rust

import (
	"regexp"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// Rust method-call resolution by receiver type (T099): the claim contract
// is docs/lang/rust-method-calls.md. Extraction records syntax only
// (captureMethods); the linker types receivers and looks the method up
// against the current inventory (methodResolver, methodlink.go).

// methodRow is one row of docs/lang/rust-method-calls.md.
type methodRow struct {
	ID, Claim string
}

// methodRows are the contract's rows in document order, then the default
// branch D (TestRustMethodCallContract keeps them 1:1).
var methodRows = []methodRow{
	{"RM-E1", "unchanged: self.m() through the path Type::m"},
	{"RM-E2", "unchanged: path calls through the path resolver"},
	{"RM-T1", "type of self from the impl's self type and the self parameter"},
	{"RM-T2", "type of a name bound once by a fn parameter with a type path"},
	{"RM-T3", "type of a name bound once by an annotated let"},
	{"RM-T4", "type of a name bound once by let = typed expression"},
	{"RM-T5", "type of a struct literal"},
	{"RM-T6", "declared return type of the function a path call resolves to"},
	{"RM-T7", "declared return type of a method an RM-1/RM-2 call resolves to"},
	{"RM-T8", "declared type of a named struct field"},
	{"RM-1", "calls edge to the one accessible inherent method whose self parameter takes the receiver as it is"},
	{"RM-2", "calls edge to the one accessible inherent &self/&mut self method of an owned receiver no trait can preempt"},
	{"D", "nothing: the call stays an unresolved call site"},
}

// configuredRows are the rows of the section "Configured code" of
// docs/lang/rust-method-calls.md (T113 Revision 4), in document order;
// TestRustConfiguredContract keeps them 1:1 and checks that the fixture
// reaches each but CF-D.
var configuredRows = []methodRow{
	{"CF-1", "refused: a `use` carrying a cfg binds the name a step reads"},
	{"CF-2", "refused: a step reads the glob imports of a scope with a glob `use` carrying a cfg"},
	{"CF-3", "refused: an item carrying a cfg has the name a step reads"},
	{"CF-4", "refused: a step enters a module whose `mod` item or body carries a cfg, not enclosing the site"},
	{"CF-5", "refused: a step enters a module whose file carries an inner cfg, not enclosing the site"},
	{"CF-6", "a method or impl carrying a cfg is no resolution target and no return type source; a path call reaching one refuses"},
	{"CF-7", "a method of an impl in a module of CF-4 or CF-5 not enclosing the call is no resolution target; a path call through it refuses"},
	{"CF-8", "a named field carrying a cfg: no field of its name is typed"},
	{"CF-9", "a `#[macro_use] extern crate` carrying a cfg: no bare macro name through `#[macro_use]`"},
	{"CF-10", "handled: a module carrying a cfg that encloses the site is read"},
	{"CF-D", "read as before (the cfg union): the refusal-only readers and import edges"},
}

// configuredTagHook observes the configured-code rows the resolution
// takes (tests).
var configuredTagHook func(row string)

func configuredTag(row string) {
	if configuredTagHook != nil {
		configuredTagHook(row)
	}
}

// methodTagHook observes the rows the method-call branches take (tests).
var methodTagHook func(row string)

func methodTag(row string) {
	if methodTagHook != nil {
		methodTagHook(row)
	}
}

// Self parameter forms (facts.RustMethod.Self).
const (
	selfValue = "self"
	selfRef   = "&self"
	selfMut   = "&mut self"
	selfOther = "other"
)

// safeAttributes are the attributes that are no macro: a function or impl
// carrying any other attribute (an attribute macro may rewrite it) is never
// a resolution target nor a return type source.
var safeAttributes = map[string]bool{
	"doc": true, "inline": true, "must_use": true, "allow": true, "warn": true, "deny": true,
	"expect": true, "forbid": true, "cfg": true, "cold": true, "track_caller": true, "deprecated": true,
	"automatically_derived": true, "non_exhaustive": true, "derive": true,
	// `test` is not listed (T109 Revision 3): a `use` or a `#[macro_use]`
	// crate may shadow it, which link time checks.
	"repr": true, "ignore": true, "should_panic": true,
	// T109 Revision 1: built-in attributes of modules and macro
	// definitions, so that they are not read as attribute macros.
	"macro_use": true, "macro_export": true, "path": true,
}

// stdDerives are the derive macros of the standard library.
var stdDerives = map[string]bool{
	"Clone": true, "Copy": true, "Debug": true, "Default": true, "PartialEq": true, "Eq": true,
	"PartialOrd": true, "Ord": true, "Hash": true,
}

// wordPattern matches an identifier in an attribute's arguments.
var wordPattern = regexp.MustCompile(`[A-Za-z_][A-Za-z0-9_]*`)

// stdDeriveMethods are the method names each standard derive's trait
// declares (rust-src 1.97.0, `core::clone`, `core::fmt`, `core::default`,
// `core::cmp`, `core::hash`, read for T113 Revision 7: a derived impl is a
// candidate of `Type::m` that no method node shows).
var stdDeriveMethods = map[string][]string{
	"Clone": {"clone", "clone_from"}, "Copy": nil, "Debug": {"fmt"}, "Default": {"default"},
	"PartialEq": {"eq", "ne"}, "Eq": {"assert_fields_are_eq", "assert_receiver_is_total_eq"},
	"PartialOrd": {"partial_cmp", "lt", "le", "gt", "ge", "__chaining_lt", "__chaining_le", "__chaining_gt", "__chaining_ge"},
	"Ord":        {"cmp", "max", "min", "clamp", "eq", "partial_cmp"}, "Hash": {"hash", "hash_slice"},
}

// lifetimePattern matches a lifetime in a self parameter.
var lifetimePattern = regexp.MustCompile(`'[A-Za-z_][A-Za-z0-9_]*`)

// stdMacros are the standard library's macros that declare no item and
// bind no name in the caller's scope (T109): any other macro invocation
// may do either (`tokio::pin!(x)` expands to `let x = ..`, a statement
// macro may declare `struct A`, an item macro a trait with a blanket impl).
// `include!` and `thread_local!` declare items and are not listed.
var stdMacros = map[string]bool{
	"assert": true, "assert_eq": true, "assert_ne": true, "debug_assert": true, "debug_assert_eq": true,
	"debug_assert_ne": true, "cfg": true, "column": true, "compile_error": true, "concat": true, "dbg": true,
	"env": true, "eprint": true, "eprintln": true, "file": true, "format": true, "format_args": true,
	"include_bytes": true, "include_str": true, "line": true, "matches": true, "module_path": true,
	"option_env": true, "panic": true, "print": true, "println": true, "stringify": true, "todo": true,
	"unimplemented": true, "unreachable": true, "vec": true, "write": true, "writeln": true,
}

// stdMacro reports whether a macro invocation calls a stdMacros macro: its
// name written bare or under std::, core:: or alloc::, and no
// `macro_rules!` of the file defining that name (shadow).
func stdMacro(n *parse.Node, shadow map[string]bool) bool {
	name := strings.TrimPrefix(strings.Join(strings.Fields(facts.Text(n.Fields["macro"])), ""), "::")
	qualified := false
	for _, p := range []string{"std::", "core::", "alloc::"} {
		if rest, ok := strings.CutPrefix(name, p); ok {
			name, qualified = rest, true
			break
		}
	}
	if strings.Contains(name, "::") || !stdMacros[name] {
		return false
	}
	return qualified || !shadow[name]
}

// statementMacro returns the macro invocation a statement is (a macro
// invocation, or an expression statement holding one), nil otherwise.
func statementMacro(n *parse.Node) *parse.Node {
	switch n.Kind {
	case "macro_invocation":
		return n
	case "expression_statement":
		for _, c := range n.Children {
			if c.Kind == "macro_invocation" {
				return c
			}
		}
	}
	return nil
}

// macroDefinitions returns the names of the `macro_rules!` definitions of
// a file.
func macroDefinitions(n *parse.Node, into map[string]bool) {
	if n == nil {
		return
	}
	if n.Kind == "macro_definition" {
		if name := facts.Text(n.Fields["name"]); name != "" {
			into[name] = true
		}
		return
	}
	for _, c := range n.Children {
		macroDefinitions(c, into)
	}
}

// methodCtx is the position of the method-call capture walk.
type methodCtx struct {
	implType     string // self type path of the enclosing impl ("" in a trait body or outside)
	implSpan     contract.Span
	implGenerics map[string]bool
	implBlocked  bool
	implPartial  bool
	// implCfg marks an impl block or trait carrying `#[cfg(..)]` or
	// `#[cfg_attr(..)]` (T113 Revision 4): its methods may be configured
	// out.
	implCfg bool
	// implTrait is the trait path of the enclosing trait impl, blanket
	// marks one whose self type is a type parameter of the impl (T113
	// Revision 6).
	implTrait string
	blanket   bool
	inherent  bool
	module    bool // a direct item of a module (not of an impl or trait body)
	// modAttrs are the attribute macros of the enclosing inline modules
	// (T109 Revision 3): everything inside may be rewritten.
	modAttrs []facts.RustMacroAttr
}

func attributeName(text string) string {
	t := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(text, "#"), "!"))
	t = strings.TrimSuffix(strings.TrimPrefix(t, "["), "]")
	if i := strings.IndexAny(t, "(=["); i >= 0 {
		t = t[:i]
	}
	return strings.Join(strings.Fields(t), "")
}

func safeAttribute(text string) bool {
	name := attributeName(text)
	// T109 Revision 4: `rustfmt::` and `clippy::` attributes may name a
	// module of that name in scope, which link time checks; they are no
	// safe attribute here (the item is no resolution target).
	return safeAttributes[name]
}

// cfgAttribute reports whether an attribute (outer or inner) is `cfg` or
// `cfg_attr` (T113 Revision 4): the item, `use` or module carrying it may
// be configured out (`cfg_attr` can expand to `cfg`). A path ending in
// either name counts too, which can only refuse more.
func cfgAttribute(text string) bool {
	name := attributeName(compact(text))
	if i := strings.LastIndex(name, "::"); i >= 0 {
		name = name[i+2:]
	}
	return name == "cfg" || name == "cfg_attr"
}

// namedAttribute reports whether an attribute (outer or inner) is name,
// written directly or as an argument of `cfg_attr`, which may apply it
// (T113 Revision 7: `no_std`, `no_implicit_prelude`).
func namedAttribute(text, name string) bool {
	t := compact(text)
	switch attributeName(t) {
	case name:
		return true
	case "cfg_attr":
		for _, w := range wordPattern.FindAllString(t, -1) {
			if w == name {
				return true
			}
		}
	}
	return false
}

// innerAttribute reports whether a source file or an inline module's
// body carries an inner attribute namedAttribute reads as name.
func innerAttribute(body *parse.Node, name string) bool {
	if body == nil {
		return false
	}
	for _, c := range body.Children {
		if c.Kind == "inner_attribute_item" && namedAttribute(c.Text, name) {
			return true
		}
	}
	return false
}

// lastSegmentOf is the last segment of a type path ("" for none).
func lastSegmentOf(p string) string {
	return p[strings.LastIndex(p, ":")+1:]
}

// captureBlocks records, over a whole file, the statement macros of every
// block with the block holding each, the self type names of impls inside
// blocks, and the associated const names of inherent impls (T113 Revision
// 7: candidates the method nodes do not show).
func captureBlocks(n *parse.Node, inBlock bool, shadow map[string]bool, out *facts.RustMethods) {
	if n == nil {
		return
	}
	switch n.Kind {
	case "impl_item":
		generics := genericNames(n.Fields["type_parameters"], nil)
		if inBlock {
			name := lastSegmentOf(typePath(n.Fields["type"], generics, ""))
			if name == "" {
				t := n.Fields["type"]
				for t != nil && t.Kind == "reference_type" {
					t = t.Fields["type"]
				}
				if t != nil && t.Kind == "generic_type" {
					t = t.Fields["type"]
				}
				name = lastSegmentOf(strings.Join(strings.Fields(facts.Text(t)), ""))
			}
			out.LocalImpls = append(out.LocalImpls, name)
		}
		if n.Fields["trait"] == nil && n.Fields["body"] != nil {
			for _, c := range n.Fields["body"].Children {
				if c.Kind == "const_item" && c.Fields["name"] != nil {
					out.AssocConsts = append(out.AssocConsts, c.Fields["name"].Text)
				}
			}
		}
	case "block":
		for _, c := range n.Children {
			if mi := statementMacro(c); mi != nil && !stdMacro(mi, shadow) {
				out.BlockMacros = append(out.BlockMacros, facts.RustBlockMacro{Macro: macroRef(mi), Block: facts.Span(n)})
			}
		}
		inBlock = true
	}
	for _, c := range n.Children {
		captureBlocks(c, inBlock, shadow, out)
	}
}

// compactTrait is a trait path as an impl writes it, without white
// space, generic arguments or a leading `dyn`/`?` marker.
func compactTrait(text string) string {
	t := strings.Join(strings.Fields(text), "")
	if i := strings.Index(t, "<"); i >= 0 {
		t = t[:i]
	}
	if i := strings.Index(t, "("); i >= 0 {
		t = t[:i]
	}
	return t
}

// blanketSelf reports whether an impl's self type is one of its type
// parameters, directly or behind a reference (`T`, `&T`, `&mut T`).
func blanketSelf(t *parse.Node, generics map[string]bool) bool {
	for t != nil && t.Kind == "reference_type" {
		t = t.Fields["type"]
	}
	return t != nil && t.Kind == "type_identifier" && generics[t.Text]
}

// innerCfg reports whether a source file or an inline module's body
// carries an inner `#![cfg(..)]` or `#![cfg_attr(..)]` attribute.
func innerCfg(body *parse.Node) bool {
	if body == nil {
		return false
	}
	for _, c := range body.Children {
		if c.Kind == "inner_attribute_item" && cfgAttribute(c.Text) {
			return true
		}
	}
	return false
}

// derives returns the derive macro paths of a #[derive(..)] attribute.
func derives(text string) []string {
	if attributeName(text) != "derive" {
		return nil
	}
	open, end := strings.Index(text, "("), strings.LastIndex(text, ")")
	if open < 0 || end < open {
		return nil
	}
	var out []string
	for _, d := range strings.Split(text[open+1:end], ",") {
		if d = strings.Join(strings.Fields(d), ""); d != "" {
			out = append(out, d)
		}
	}
	return out
}

func genericNames(params *parse.Node, into map[string]bool) map[string]bool {
	out := map[string]bool{}
	for k := range into {
		out[k] = true
	}
	if params == nil {
		return out
	}
	for _, c := range params.Children {
		if c.Kind == "lifetime" || c.Kind == "lifetime_parameter" {
			continue
		}
		if c.Kind == "type_identifier" {
			out[c.Text] = true
			continue
		}
		var first func(n *parse.Node) bool
		first = func(n *parse.Node) bool {
			if n.Kind == "type_identifier" || n.Kind == "identifier" {
				out[n.Text] = true
				return true
			}
			for _, k := range n.Children {
				if first(k) {
					return true
				}
			}
			return false
		}
		first(c)
	}
	return out
}

// typePath returns a type path without generic arguments when the type
// node is one (a plain or scoped type identifier, possibly generic), "" for
// any other type or a path through a generic parameter.
func typePath(t *parse.Node, generics map[string]bool, implType string) string {
	if t == nil {
		return ""
	}
	if t.Kind == "generic_type" {
		t = t.Fields["type"]
		if t == nil {
			return ""
		}
	}
	if t.Kind != "type_identifier" && t.Kind != "scoped_type_identifier" {
		return ""
	}
	p := strings.Join(strings.Fields(t.Text), "")
	if strings.Contains(p, "<") {
		return ""
	}
	first := strings.Split(p, "::")[0]
	if generics[first] {
		return ""
	}
	if first == "Self" {
		if p != "Self" || implType == "" {
			return ""
		}
		return implType
	}
	return p
}

// declaredType reads T, &T and &mut T (any lifetime) for a type path T.
func declaredType(t *parse.Node, generics map[string]bool, implType string) (facts.RustDeclaredType, bool) {
	if t == nil {
		return facts.RustDeclaredType{}, false
	}
	form := ""
	if t.Kind == "reference_type" {
		form = "&"
		for _, c := range t.Children {
			if c.Kind == "mutable_specifier" {
				form = "&mut"
			}
		}
		t = t.Fields["type"]
	}
	p := typePath(t, generics, implType)
	if p == "" {
		return facts.RustDeclaredType{}, false
	}
	return facts.RustDeclaredType{Path: p, Form: form, Span: facts.Span(t)}, true
}

func selfForm(params *parse.Node) string {
	if params == nil {
		return ""
	}
	for _, c := range params.Children {
		if c.Kind != "self_parameter" {
			continue
		}
		text := lifetimePattern.ReplaceAllString(c.Text, "")
		switch strings.Join(strings.Fields(strings.ReplaceAll(text, "&", "& ")), " ") {
		case "self", "mut self":
			return selfValue
		case "& self":
			return selfRef
		case "& mut self":
			return selfMut
		}
		return selfOther
	}
	return ""
}

// named reports whether a syntax node is a named node (not punctuation).
func named(n *parse.Node) bool {
	if n.Kind == "" {
		return false
	}
	c := n.Kind[0]
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// partialImpl reports whether an inherent impl applies to only some
// instantiations of its self type (row RM-1, T109): a self type argument
// that is no type or const parameter of the impl, or one used twice; a
// type parameter with a bound other than `?Sized`; a where-clause.
// Lifetime parameters and arguments are not read.
func partialImpl(n *parse.Node) bool {
	own := map[string]bool{}
	if params := n.Fields["type_parameters"]; params != nil {
		for _, c := range params.Children {
			switch c.Kind {
			case "type_parameter", "const_parameter":
				if c.Fields["name"] == nil {
					return true
				}
				own[c.Fields["name"].Text] = true
				if b := c.Fields["bounds"]; b != nil {
					for _, k := range b.Children {
						if named(k) && k.Kind != "removed_trait_bound" {
							return true
						}
					}
				}
			case "type_identifier":
				own[c.Text] = true
			case "lifetime_parameter", "lifetime":
			default:
				if named(c) {
					return true
				}
			}
		}
	}
	for _, c := range n.Children {
		if c.Kind == "where_clause" {
			return true
		}
	}
	t := n.Fields["type"]
	if t == nil || t.Kind != "generic_type" {
		return false
	}
	args := t.Fields["type_arguments"]
	if args == nil {
		return true
	}
	seen := map[string]bool{}
	for _, a := range args.Children {
		if !named(a) || a.Kind == "lifetime" {
			continue
		}
		if a.Kind != "type_identifier" && a.Kind != "identifier" || !own[a.Text] || seen[a.Text] {
			return true
		}
		seen[a.Text] = true
	}
	return false
}

func methodVisibility(n *parse.Node) string {
	for _, c := range n.Children {
		if c.Kind == "visibility_modifier" {
			switch strings.Join(strings.Fields(c.Text), "") {
			case "pub":
				return "pub"
			case "pub(crate)":
				return "crate"
			case "pub(super)":
				// T113 Revision 6: read by path calls only (RM-E1,
				// RM-E2); RM-1 and RM-T8 treat it as restricted.
				return "super"
			}
			return "restricted"
		}
	}
	return "private"
}

// bodyItemKinds are the items a function body may declare; a function with
// one claims no method call (a block item could shadow a type path).
var bodyItemKinds = map[string]bool{
	"function_item": true, "struct_item": true, "enum_item": true, "union_item": true, "impl_item": true,
	"trait_item": true, "mod_item": true, "use_declaration": true, "type_item": true, "const_item": true,
	"static_item": true, "macro_definition": true, "extern_crate_declaration": true, "foreign_mod_item": true,
	"function_signature_item": true,
}

// hasBodyItem reports whether a function body declares an item.
func hasBodyItem(n *parse.Node) bool {
	if n == nil {
		return false
	}
	for _, c := range n.Children {
		if bodyItemKinds[c.Kind] || hasBodyItem(c) {
			return true
		}
	}
	return false
}

// macroRef is the cached form of a macro invocation.
func macroRef(n *parse.Node) facts.RustMacro {
	return facts.RustMacro{Path: strings.Join(strings.Fields(facts.Text(n.Fields["macro"])), ""), Span: facts.Span(n)}
}

// statementMacros collects the macro invocations outside stdMacros in
// statement position of a function body (T109: such a macro may declare
// `struct A`; only a reviewed external macro does not refuse, Revision 1).
func statementMacros(n *parse.Node, shadow map[string]bool, out *[]facts.RustMacro) {
	if n == nil {
		return
	}
	for _, c := range n.Children {
		if n.Kind == "block" {
			if mi := statementMacro(c); mi != nil && !stdMacro(mi, shadow) {
				*out = append(*out, macroRef(mi))
			}
		}
		statementMacros(c, shadow, out)
	}
}

// localBinding is the single binding of a name in a function.
type localBinding struct {
	param     bool
	typ       facts.RustDeclaredType
	typed     bool
	value     *parse.Node
	after     contract.Span // the let statement: uses must follow it
	block     contract.Span // the block holding the let
	row       string
	unhandled bool
}

func before(a, b contract.Span) bool {
	return a.EndLine < b.StartLine || a.EndLine == b.StartLine && a.EndColumn <= b.StartColumn
}

// methodFn captures the method calls of one function body.
type methodFn struct {
	ctx    methodCtx
	shadow map[string]bool
	// stmtMacros are the body's statement macros outside stdMacros,
	// mentions the macros outside stdMacros whose token tree names each
	// name, and cur the macros the call being captured depends on (T109
	// Revision 1).
	stmtMacros []facts.RustMacro
	mentions   map[string][]facts.RustMacro
	cur        []facts.RustMacro
	// fnAttrs and bodyNames are the enclosing function's attribute macros
	// and its body's `__` identifiers (T109 Revision 2).
	fnAttrs   []facts.RustMacroAttr
	bodyNames []string
	generics  map[string]bool
	self      string
	counts    map[string]int
	bindings  map[string]*localBinding
	out       *facts.RustMethods
}

func plainIdent(p *parse.Node) string {
	if p != nil && p.Kind == "identifier" {
		return p.Text
	}
	return ""
}

// countIdents counts the names a pattern binds: its identifiers, the
// shorthand field patterns `S { x }`, `S { ref x }`, `S { mut x }` included
// (T109).
func countIdents(p *parse.Node, counts map[string]int) {
	if p == nil {
		return
	}
	if p.Kind == "identifier" || p.Kind == "shorthand_field_identifier" {
		counts[p.Text]++
		return
	}
	for _, c := range p.Children {
		countIdents(c, counts)
	}
}

// bind counts every binding of the body and records the plain ones.
func (m *methodFn) bind(n *parse.Node, parent *parse.Node) {
	if n == nil {
		return
	}
	switch n.Kind {
	case "let_declaration":
		countIdents(n.Fields["pattern"], m.counts)
		if name := plainIdent(n.Fields["pattern"]); name != "" && parent != nil && parent.Kind == "block" && n.Fields["alternative"] == nil {
			b := &localBinding{after: facts.Span(n), block: facts.Span(parent)}
			if t := n.Fields["type"]; t != nil {
				b.typ, b.typed = declaredType(t, m.generics, m.ctx.implType)
				b.row = "RM-T3"
				b.unhandled = !b.typed
			} else {
				b.value, b.row = n.Fields["value"], "RM-T4"
			}
			m.bindings[name] = b
		}
	case "let_condition", "for_expression":
		countIdents(n.Fields["pattern"], m.counts)
	case "match_arm":
		countIdents(n.Fields["pattern"], m.counts)
	case "closure_parameters":
		countIdents(n, m.counts)
		return
	case "macro_invocation":
		// T109: a name in the token tree of a macro outside stdMacros may
		// be bound again by its expansion (tokio::pin!(x)); the claims
		// that read the name depend on the macro (Revision 1).
		if !stdMacro(n, m.shadow) {
			names := map[string]int{}
			for _, c := range n.Children {
				if c.Kind == "token_tree" {
					countIdents(c, names)
				}
			}
			for name := range names {
				m.mentions[name] = append(m.mentions[name], macroRef(n))
			}
		}
		return
	}
	for _, c := range n.Children {
		m.bind(c, n)
	}
}

// recv returns the receiver syntax of a method call, nil when no row reads
// its form.
func (m *methodFn) recv(v *parse.Node, use contract.Span) *facts.RustRecv {
	if v == nil {
		return nil
	}
	switch v.Kind {
	case "self":
		if m.ctx.implType == "" {
			return nil
		}
		form := ""
		switch m.self {
		case selfValue:
		case selfRef:
			form = "&"
		case selfMut:
			form = "&mut"
		default:
			return nil
		}
		return &facts.RustRecv{Kind: "type", Row: "RM-T1", Type: facts.RustDeclaredType{Path: m.ctx.implType, Form: form, Span: m.ctx.implSpan}, Span: facts.Span(v)}
	case "identifier":
		// The name's own position: a use inside its let's initializer is
		// not after the let (no cycle).
		use = facts.Span(v)
		m.cur = append(m.cur, m.mentions[v.Text]...)
		b := m.bindings[v.Text]
		if b == nil || m.counts[v.Text] != 1 || b.unhandled {
			return nil
		}
		if b.param {
			return &facts.RustRecv{Kind: "type", Row: "RM-T2", Type: b.typ, Span: facts.Span(v)}
		}
		if !before(b.after, use) || !within(use, b.block) {
			return nil
		}
		if b.typed {
			return &facts.RustRecv{Kind: "type", Row: "RM-T3", Type: b.typ, Span: facts.Span(v)}
		}
		inner := m.recv(b.value, use)
		if inner == nil || inner.Kind == "type" && inner.Row != "RM-T5" {
			// let y = x (a moved or copied name) is not a row.
			return nil
		}
		return &facts.RustRecv{Kind: "let", Row: "RM-T4", Base: inner, Span: facts.Span(v)}
	case "struct_expression":
		p := typePath(v.Fields["name"], m.generics, m.ctx.implType)
		if p == "" {
			return nil
		}
		return &facts.RustRecv{Kind: "type", Row: "RM-T5", Type: facts.RustDeclaredType{Path: p, Span: facts.Span(v)}, Span: facts.Span(v)}
	case "call_expression":
		f := v.Fields["function"]
		if f == nil {
			return nil
		}
		switch f.Kind {
		case "identifier", "scoped_identifier":
			name := f.Text
			if !strings.Contains(name, "::") {
				m.cur = append(m.cur, m.mentions[name]...)
			}
			if !strings.Contains(name, "::") && m.counts[name] > 0 {
				// A local name (a closure) shadows the function.
				return nil
			}
			if first, _, path := strings.Cut(name, "::"); path && m.generics[first] {
				// The associated function of a type parameter (RM-E2).
				return nil
			}
			if strings.HasPrefix(name, "Self::") {
				if m.ctx.implType == "" {
					return nil
				}
				name = m.ctx.implType + strings.TrimPrefix(name, "Self")
			}
			return &facts.RustRecv{Kind: "call", Row: "RM-T6", Name: name, Span: facts.Span(v)}
		case "field_expression":
			field := f.Fields["field"]
			if field == nil || field.Kind != "field_identifier" {
				return nil
			}
			base := m.recv(f.Fields["value"], use)
			if base == nil {
				return nil
			}
			return &facts.RustRecv{Kind: "method", Row: "RM-T7", Name: field.Text, Base: base, Span: facts.Span(v)}
		}
		return nil
	case "field_expression":
		field := v.Fields["field"]
		if field == nil || field.Kind != "field_identifier" {
			return nil
		}
		base := m.recv(v.Fields["value"], use)
		if base == nil {
			return nil
		}
		return &facts.RustRecv{Kind: "field", Row: "RM-T8", Name: field.Text, Base: base, Span: facts.Span(v)}
	}
	return nil
}

func (m *methodFn) calls(n *parse.Node) {
	if n == nil {
		return
	}
	if n.Kind == "call_expression" {
		f := n.Fields["function"]
		if f != nil && f.Kind == "generic_function" {
			f = f.Fields["function"]
		}
		if f != nil && f.Kind == "field_expression" {
			if field := f.Fields["field"]; field != nil && field.Kind == "field_identifier" {
				m.cur = append([]facts.RustMacro(nil), m.stmtMacros...)
				if r := m.recv(f.Fields["value"], facts.Span(n)); r != nil {
					m.out.Calls = append(m.out.Calls, facts.RustMethodCall{Span: facts.Span(n), Name: field.Text, Recv: *r, Macros: uniqueMacros(m.cur), FnAttrs: m.fnAttrs, BodyNames: m.bodyNames})
				}
			}
		}
	}
	for _, c := range n.Children {
		m.calls(c)
	}
}

// uniqueMacros returns the macros once each, in span order.
func uniqueMacros(in []facts.RustMacro) []facts.RustMacro {
	seen := map[facts.RustMacro]bool{}
	var out []facts.RustMacro
	for _, mc := range in {
		if !seen[mc] {
			seen[mc] = true
			out = append(out, mc)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return before(out[i].Span, out[j].Span) || out[i].Span == out[j].Span && out[i].Path < out[j].Path
	})
	return out
}

// macroAttributes returns the attribute names of an item that are no
// built-in attribute and its derive paths outside the standard library's
// (T109 Revision 1).
func macroAttributes(attrs []string, kind string) ([]facts.RustMacroAttr, []string) {
	var names []facts.RustMacroAttr
	var ds []string
	for _, a := range attrs {
		if name := attributeName(a); name == "derive" {
			switch kind {
			case "struct_item", "enum_item", "union_item":
			default:
				// T109 Revision 4: a derive attribute on another item is
				// an attribute macro (`derive` shadowed) or an error.
				names = append(names, facts.RustMacroAttr{Path: "derive", Args: attributeArgs(a)})
			}
			for _, d := range derives(a) {
				if !stdDerives[d] {
					ds = append(ds, d)
				}
			}
		} else if !safeAttribute(a) {
			names = append(names, facts.RustMacroAttr{Path: name, Args: attributeArgs(a)})
		}
	}
	return names, ds
}

// attributeArgs returns an attribute's arguments (after its path) without
// white space.
func attributeArgs(text string) string {
	t := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(text, "#"), "!"))
	t = strings.TrimSuffix(strings.TrimPrefix(t, "["), "]")
	if i := strings.IndexAny(t, "(=["); i >= 0 {
		return strings.Join(strings.Fields(t[i:]), "")
	}
	return ""
}

// dunderNames returns the identifiers of a body that start with `__`.
func dunderNames(n *parse.Node, into map[string]bool) {
	if n == nil {
		return
	}
	if n.Kind == "identifier" && strings.HasPrefix(n.Text, "__") {
		into[n.Text] = true
	}
	for _, c := range n.Children {
		dunderNames(c, into)
	}
}

// captureMethods records the method-call syntax of a file (rows RM-T*);
// nil when the file has nothing to record.
func captureMethods(root *parse.Node, nodes []contract.Node) *facts.RustMethods {
	type key = contract.Span
	ids := map[key]contract.Node{}
	for _, n := range nodes {
		if n.Span == nil || localNode(n) {
			continue
		}
		switch n.Kind {
		case "function", "method", "struct", "enum", "union", "type_alias", "trait":
			ids[*n.Span] = n
		}
	}
	out := &facts.RustMethods{Returns: map[string]facts.RustDeclaredType{}, Fields: map[string]map[string]facts.RustMethodField{}, Methods: map[string]facts.RustMethod{}, Aliases: map[string]facts.RustDeclaredType{}}
	shadow := map[string]bool{}
	macroDefinitions(root, shadow)
	var visit func(n *parse.Node, ctx methodCtx, attrs []string)
	visitChildren := func(n *parse.Node, ctx methodCtx) {
		var attrs []string
		for _, c := range n.Children {
			if c.Kind == "attribute_item" {
				attrs = append(attrs, c.Text)
				continue
			}
			if c.Kind == "line_comment" || c.Kind == "block_comment" {
				continue
			}
			visit(c, ctx, attrs)
			attrs = nil
		}
	}
	configured := func(attrs []string) bool {
		for _, a := range attrs {
			if cfgAttribute(a) {
				return true
			}
		}
		return false
	}
	safe := func(attrs []string) bool {
		for _, a := range attrs {
			if !safeAttribute(a) {
				return false
			}
		}
		return true
	}
	visit = func(n *parse.Node, ctx methodCtx, attrs []string) {
		if ctx.module {
			// T109 Revision 1: a module-level item with an attribute or
			// derive macro.
			names, ds := macroAttributes(attrs, n.Kind)
			switch n.Kind {
			case "struct_item", "enum_item", "union_item":
				// T109 Revision 3: a type of a module under an attribute
				// macro may be rewritten.
				names = append(append([]facts.RustMacroAttr(nil), names...), ctx.modAttrs...)
			}
			if len(names) > 0 || len(ds) > 0 {
				item := facts.RustMacroItem{Kind: n.Kind, Span: facts.Span(n), Attrs: names, Derives: ds}
				if node, ok := ids[facts.Span(n)]; ok {
					switch node.Kind {
					case "struct", "enum", "union", "trait":
						item.Identity = node.Identity
					}
				}
				out.Items = append(out.Items, item)
			}
		}
		switch n.Kind {
		case "extern_crate_declaration":
			for _, a := range attrs {
				if attributeName(a) == "macro_use" && n.Fields["name"] != nil {
					out.MacroUse = append(out.MacroUse, n.Fields["name"].Text)
					if configured(attrs) {
						// T113 Revision 4: the item may be configured out.
						out.MacroUseCfg = append(out.MacroUseCfg, n.Fields["name"].Text)
					}
				}
			}
			return
		case "function_item", "function_signature_item":
		case "macro_invocation", "expression_statement":
			// T109: a module-level macro invocation outside stdMacros.
			if mi := statementMacro(n); ctx.module && mi != nil && !stdMacro(mi, shadow) {
				out.ItemMacros = append(out.ItemMacros, facts.Span(mi))
			}
			return
		case "type_item":
			// T109: a module-level type alias and the type path it names.
			node, ok := ids[facts.Span(n)]
			if !ctx.module || !ok || node.Kind != "type_alias" {
				return
			}
			if t := n.Fields["type"]; t != nil {
				if p := typePath(t, genericNames(n.Fields["type_parameters"], nil), ""); p != "" {
					target := t
					if t.Kind == "generic_type" && t.Fields["type"] != nil {
						target = t.Fields["type"]
					}
					out.Aliases[node.Identity] = facts.RustDeclaredType{Path: p, Span: facts.Span(target)}
				}
			}
			return
		case "struct_item", "enum_item", "union_item":
			node, ok := ids[facts.Span(n)]
			if !ok {
				return
			}
			generics := genericNames(n.Fields["type_parameters"], nil)
			if n.Kind == "enum_item" && n.Fields["body"] != nil {
				// T113 Revision 7 (K4): `Enum::V` names the variant.
				for _, v := range n.Fields["body"].Children {
					if v.Kind == "enum_variant" && v.Fields["name"] != nil {
						if out.Variants == nil {
							out.Variants = map[string][]string{}
						}
						out.Variants[node.Identity] = append(out.Variants[node.Identity], v.Fields["name"].Text)
					}
				}
			}
			for _, a := range attrs {
				for _, d := range derives(a) {
					out.TraitImpls = append(out.TraitImpls, facts.RustTraitImpl{Trait: d, Derive: true, Type: facts.RustDeclaredType{Path: node.Name, Span: facts.Span(n.Fields["name"])}})
				}
			}
			if n.Kind != "struct_item" || n.Fields["body"] == nil || n.Fields["body"].Kind != "field_declaration_list" {
				return
			}
			fields := map[string]facts.RustMethodField{}
			// T113 Revision 4: a field carrying `#[cfg(..)]` or
			// `#[cfg_attr(..)]` may be configured out and another field of
			// its name in; no field of that name is read.
			dropped := map[string]bool{}
			var fieldAttrs []string
			for _, f := range n.Fields["body"].Children {
				if f.Kind == "attribute_item" {
					fieldAttrs = append(fieldAttrs, f.Text)
					continue
				}
				if f.Kind != "field_declaration" {
					if f.Kind != "line_comment" && f.Kind != "block_comment" {
						fieldAttrs = nil
					}
					continue
				}
				cfgField := configured(fieldAttrs)
				fieldAttrs = nil
				if f.Fields["name"] == nil {
					continue
				}
				name := f.Fields["name"].Text
				if cfgField {
					configuredTag("CF-8")
					dropped[name] = true
					continue
				}
				if t, ok := declaredType(f.Fields["type"], generics, ""); ok {
					fields[name] = facts.RustMethodField{Type: t, Visibility: methodVisibility(f)}
				}
			}
			for name := range dropped {
				delete(fields, name)
			}
			if len(fields) > 0 {
				out.Fields[node.Identity] = fields
			}
			return
		case "impl_item":
			// T113 Revision 6: an inner `#![cfg]`/`#![cfg_attr]` of the
			// impl body configures the impl too.
			inner := methodCtx{implGenerics: genericNames(n.Fields["type_parameters"], nil), implBlocked: !safe(attrs) || len(ctx.modAttrs) > 0, implCfg: configured(attrs) || innerCfg(n.Fields["body"])}
			if t := n.Fields["type"]; t != nil {
				inner.implType = typePath(t, inner.implGenerics, "")
				inner.implSpan = facts.Span(t)
			}
			if tr := n.Fields["trait"]; tr != nil {
				if inner.implType != "" {
					trait := strings.Join(strings.Fields(tr.Text), "")
					if i := strings.Index(trait, "<"); i >= 0 {
						trait = trait[:i]
					}
					out.TraitImpls = append(out.TraitImpls, facts.RustTraitImpl{Trait: trait, Type: facts.RustDeclaredType{Path: inner.implType, Span: inner.implSpan}, Macro: inner.implBlocked})
				}
				inner.implTrait = compactTrait(tr.Text)
				inner.blanket = blanketSelf(n.Fields["type"], inner.implGenerics)
			} else {
				inner.inherent = true
				inner.implPartial = partialImpl(n)
			}
			if b := n.Fields["body"]; b != nil {
				visitChildren(b, inner)
			}
			return
		case "trait_item":
			if b := n.Fields["body"]; b != nil {
				for _, c := range b.Children {
					if (c.Kind == "function_item" || c.Kind == "function_signature_item") && c.Fields["name"] != nil {
						out.TraitMethods = append(out.TraitMethods, c.Fields["name"].Text)
					}
					// T109 Revision 1: a macro in a trait body may declare
					// methods the scan never sees.
					if mi := statementMacro(c); mi != nil && !stdMacro(mi, shadow) {
						out.TraitMacro = true
					}
				}
				// T109: the trait's type parameters are generic parameters of
				// its default bodies and declared return types.
				// T109 Revision 3: an attribute macro on the trait (or its
				// module) may rewrite its default bodies.
				visitChildren(b, methodCtx{implGenerics: genericNames(n.Fields["type_parameters"], nil), implBlocked: !safe(attrs) || len(ctx.modAttrs) > 0, implCfg: configured(attrs) || innerCfg(b)})
			}
			return
		case "mod_item":
			// T109 Revision 3: an attribute macro on an inline module
			// refuses everything inside, as an impl attribute does, and
			// makes it a module with an item macro.
			inner := methodCtx{module: true, modAttrs: ctx.modAttrs}
			if names, _ := macroAttributes(attrs, n.Kind); len(names) > 0 {
				inner.modAttrs = append(append([]facts.RustMacroAttr(nil), ctx.modAttrs...), names...)
				if b := n.Fields["body"]; b != nil {
					out.ItemMacros = append(out.ItemMacros, facts.Span(b))
				}
			}
			visitChildren(n, inner)
			return
		case "declaration_list", "source_file":
			visitChildren(n, methodCtx{module: true, modAttrs: ctx.modAttrs})
			return
		case "foreign_mod_item":
			// T113 Revision 6: an extern block carrying an outer or inner
			// cfg configures every function it declares.
			visitChildren(n, methodCtx{module: true, modAttrs: ctx.modAttrs, implCfg: configured(attrs) || innerCfg(n.Fields["body"])})
			return
		default:
			return
		}
		node, ok := ids[facts.Span(n)]
		if !ok {
			return
		}
		generics := genericNames(n.Fields["type_parameters"], ctx.implGenerics)
		blocked := ctx.implBlocked || !safe(attrs) || len(ctx.modAttrs) > 0
		// T113 Revision 4: a configured function, method or impl is no
		// resolution target nor return type source.
		// T113 Revision 6: so does an inner one of the function's body.
		cfgFn := ctx.implCfg || configured(attrs) || innerCfg(n.Fields["body"])
		self := selfForm(n.Fields["parameters"])
		if node.Kind == "method" && ctx.inherent {
			out.Methods[node.Identity] = facts.RustMethod{Self: self, Visibility: methodVisibility(n), Blocked: blocked, Partial: ctx.implPartial, Cfg: cfgFn}
		} else if node.Kind == "method" && cfgFn {
			// T113 Revision 5 (row CF-6): a configured method of a trait
			// impl or trait is no target of a path call either.
			out.CfgMethods = append(out.CfgMethods, node.Identity)
		}
		if node.Kind == "method" && !ctx.inherent {
			// T113 Revision 7 (K6): the self form RM-E1 compares.
			if out.TraitSelf == nil {
				out.TraitSelf = map[string]string{}
			}
			out.TraitSelf[node.Identity] = self
		}
		if node.Kind == "method" && ctx.implTrait != "" {
			// T113 Revision 6: the trait a path call's trait candidate
			// needs in scope, and the names a blanket impl may supply.
			if out.TraitPaths == nil {
				out.TraitPaths = map[string]string{}
			}
			out.TraitPaths[node.Identity] = ctx.implTrait
			if ctx.blanket {
				out.Blanket = append(out.Blanket, node.Identity)
			}
		}
		async := false
		for _, c := range n.Children {
			if c.Kind == "function_modifiers" && strings.Contains(c.Text, "async") {
				async = true
			}
		}
		if rt := n.Fields["return_type"]; rt != nil && !async && !blocked && !cfgFn {
			if t, ok := declaredType(rt, generics, ctx.implType); ok {
				out.Returns[node.Identity] = t
			}
		}
		body := n.Fields["body"]
		if body == nil || hasBodyItem(body) || ctx.implBlocked || len(ctx.modAttrs) > 0 {
			// T109 Revision 1: an attribute macro on the impl may rewrite
			// the body.
			return
		}
		m := &methodFn{ctx: ctx, shadow: shadow, mentions: map[string][]facts.RustMacro{}, generics: generics, self: self, counts: map[string]int{}, bindings: map[string]*localBinding{}, out: out}
		// T109 Revisions 1 and 2: an attribute macro on the function may
		// rewrite the body; only a reviewed one does not refuse.
		if names, _ := macroAttributes(attrs, n.Kind); len(names) > 0 {
			m.fnAttrs = names
			dunder := map[string]bool{}
			dunderNames(body, dunder)
			for name := range dunder {
				m.bodyNames = append(m.bodyNames, name)
			}
			sort.Strings(m.bodyNames)
		}
		if params := n.Fields["parameters"]; params != nil {
			for _, p := range params.Children {
				if p.Kind != "parameter" {
					continue
				}
				countIdents(p.Fields["pattern"], m.counts)
				if name := plainIdent(p.Fields["pattern"]); name != "" {
					t, ok := declaredType(p.Fields["type"], generics, ctx.implType)
					m.bindings[name] = &localBinding{param: true, typ: t, typed: ok, unhandled: !ok, row: "RM-T2"}
				}
			}
		}
		statementMacros(body, shadow, &m.stmtMacros)
		m.bind(body, n)
		m.calls(body)
	}
	visit(root, methodCtx{}, nil)
	captureBlocks(root, false, shadow, out)
	if len(out.Calls) == 0 && len(out.Returns) == 0 && len(out.Fields) == 0 && len(out.Methods) == 0 && len(out.TraitImpls) == 0 && len(out.TraitMethods) == 0 && len(out.Aliases) == 0 && len(out.ItemMacros) == 0 && len(out.Items) == 0 && !out.TraitMacro && len(out.MacroUse) == 0 && len(out.CfgMethods) == 0 && len(out.TraitPaths) == 0 &&
		len(out.TraitSelf) == 0 && len(out.AssocConsts) == 0 && len(out.Variants) == 0 && len(out.LocalImpls) == 0 && len(out.BlockMacros) == 0 {
		return nil
	}
	return out
}
