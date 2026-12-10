package typescript

import (
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// The entry point capture of T104 for TypeScript and JavaScript files
// (facts.TSEntry; grammar audit, entry-typescript.md "Grammar audit"). It
// walks the syntax tree kind by kind as the audit classifies the kinds
// (entryDispatch): every read kind has a capture path, every refused kind
// leaves a refusal marker with its row id, inert kinds are skipped by rule
// and a kind outside the audit goes to the refuse handler. It records
// syntax only; the claim pass decides which value is a library object and
// what a call does.

// entryExits are the callee chains the runtime audit classes as exiting
// (the runtime audit, entry-typescript.md "Runtime audit", class exits), matched by name.
var entryExits = map[string]bool{"process.exit": true, "process.reallyExit": true, "process.abort": true, "process.kill": true, "process.execve": true}

// Handlers of entryDispatch.
const (
	entryRead   = "read"
	entryRefuse = "refuse"
	entrySkip   = "skip"
)

// entryCases are the read kinds the walker handles by a case of its own;
// every other read kind is walked for what it holds (entryWalked).
var entryCases = map[string]bool{
	"program": true, "statement_block": true, "expression_statement": true, "lexical_declaration": true, "variable_declaration": true,
	"using_declaration": true, "variable_declarator": true, "function_declaration": true, "generator_function_declaration": true,
	"function_expression": true, "generator_function": true, "arrow_function": true, "class_declaration": true, "abstract_class_declaration": true,
	"class": true, "class_body": true, "class_heritage": true, "extends_clause": true, "method_definition": true, "public_field_definition": true,
	"field_definition": true, "class_static_block": true, "if_statement": true, "else_clause": true, "for_statement": true, "for_in_statement": true,
	"while_statement": true, "do_statement": true, "switch_statement": true, "switch_body": true, "switch_case": true, "switch_default": true,
	"try_statement": true, "catch_clause": true, "finally_clause": true, "return_statement": true, "throw_statement": true,
	"break_statement": true, "continue_statement": true, "labeled_statement": true, "statement_identifier": true,
	"import_statement": true, "import_clause": true, "named_imports": true, "import_specifier": true, "namespace_import": true,
	"import_require_clause": true, "import_alias": true, "export_statement": true, "export_clause": true, "export_specifier": true,
	"namespace_export": true, "internal_module": true, "module": true, "enum_declaration": true, "enum_body": true, "enum_assignment": true,
	"identifier": true, "undefined": true, "this": true, "super": true, "member_expression": true, "subscript_expression": true,
	"call_expression": true, "new_expression": true, "import": true, "arguments": true, "optional_chain": true,
	"object": true, "pair": true, "shorthand_property_identifier": true, "computed_property_name": true, "spread_element": true,
	"array": true, "binary_expression": true, "ternary_expression": true, "assignment_expression": true, "augmented_assignment_expression": true,
	"update_expression": true, "unary_expression": true, "await_expression": true, "yield_expression": true, "sequence_expression": true,
	"parenthesized_expression": true, "as_expression": true, "satisfies_expression": true, "non_null_expression": true, "type_assertion": true,
	"instantiation_expression": true, "template_string": true, "template_substitution": true, "string": true, "string_fragment": true,
	"escape_sequence": true, "number": true, "true": true, "false": true, "null": true,
	"jsx_element": true, "jsx_self_closing_element": true, "jsx_opening_element": true, "jsx_attribute": true, "jsx_expression": true,
	"object_pattern": true, "array_pattern": true, "assignment_pattern": true, "object_assignment_pattern": true, "pair_pattern": true,
	"rest_pattern": true, "shorthand_property_identifier_pattern": true, "formal_parameters": true, "required_parameter": true,
	"optional_parameter": true, "accessibility_modifier": true, "property_identifier": true, "private_property_identifier": true,
	"nested_identifier": true,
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

// EntryGate reports the admitted libraries a file's module records name
// (import and export declarations, `import x = require`, require calls
// and dynamic imports with a literal specifier) and whether it starts
// with a `#!` line: the import gate and the bin gate of the entry
// capture, read from the syntax tree only.
func EntryGate(root *parse.Node) (libraries []string, bin bool) {
	seen := map[string]bool{}
	add := func(source string) {
		if lib := facts.TSEntryLibrary(source); lib != "" && !seen[lib] {
			seen[lib] = true
			libraries = append(libraries, lib)
		}
	}
	if root == nil {
		return nil, false
	}
	for _, ch := range root.Children {
		if ch.Kind == "hash_bang_line" {
			bin = true
		}
	}
	var walk func(n *parse.Node)
	walk = func(n *parse.Node) {
		switch n.Kind {
		case "import_statement", "export_statement", "import_require_clause":
			if s, ok := entryString(n.Fields["source"]); ok {
				add(s)
			}
		case "call_expression":
			if fn := n.Fields["function"]; fn != nil && (fn.Kind == "import" || fn.Kind == "identifier" && decodeIdentifier(fn.Text) == "require") {
				if args := n.Fields["arguments"]; args != nil && len(args.Children) > 0 {
					if s, ok := entryString(args.Children[0]); ok {
						add(s)
					}
				}
			}
		}
		if EntryGrammar[n.Kind] == "inert" {
			return
		}
		for _, ch := range n.Children {
			walk(ch)
		}
	}
	walk(root)
	sort.Strings(libraries)
	return libraries, bin
}

// entryCapture holds the state of one file's capture.
type entryCapture struct {
	source []byte
	out    *facts.TSEntry
	lite   bool
	depth  int
	// funcs, classes and objects map a function, class or object literal
	// node to 1 + its index.
	funcs   map[*parse.Node]int
	classes map[*parse.Node]int
	objects map[*parse.Node]int
	// stmt and awaited are the call nodes that are an expression
	// statement of their own or directly awaited.
	stmt, awaited map[*parse.Node]bool
	// callRef maps a recorded call node to 1 + its index in its record's
	// Calls; self is the call whose own tree is being reduced.
	callRef map[*parse.Node]int
	self    *parse.Node
	// guardNames are the names bound to a value that reads the process
	// entry's identity (scanGuardNames).
	guardNames map[string]bool
}

// globalObjectName reports an identifier naming the global object:
// `globalThis`, Node's `global`, and the `window` and `self` of browser
// and worker code (grammar row TSG-197).
func globalObjectName(n *parse.Node) bool {
	n = unwrapParens(n)
	if n == nil || n.Kind != "identifier" {
		return false
	}
	switch decodeIdentifier(n.Text) {
	case "globalThis", "global", "window", "self":
		return true
	}
	return false
}

// tspan is the compact span of a node.
func tspan(n *parse.Node) facts.TSSpan { return facts.TSSpanOf(span(n)) }

// entryFrame is the state of one record while its body is walked.
type entryFrame struct {
	index int
	f     *facts.TSEntryFunc
}

// funcUse is how a function, class or object is used where it is written.
type funcUse struct {
	use       string
	call, arg int
	name      string
}

// CaptureEntry captures a file's entry point syntax (facts.TSEntry): in
// full for a file that passes the import or bin gate (EntryGate), as a
// lite record for every other file; nil for a file with nothing to keep
// (no function, call, store, throw or module record). syntaxError marks
// a file the parser recovered from (grammar row TSG-237).
func CaptureEntry(file string, source []byte, root *parse.Node, syntaxError bool) *facts.TSEntry {
	if root == nil {
		return nil
	}
	libraries, bin := EntryGate(root)
	out := &facts.TSEntry{Libraries: libraries, Bin: bin, Rejected: syntaxError}
	switch {
	case len(libraries) > 0:
		out.Gate = facts.TSGateImport
	case bin:
		out.Gate = facts.TSGateBin
	case facts.TSBuildConfig(file):
		out.Gate = facts.TSGateBuild
	default:
		out.Lite = true
	}
	c := &entryCapture{source: source, out: out, lite: out.Lite, depth: facts.TSMaxDepth,
		funcs: map[*parse.Node]int{}, classes: map[*parse.Node]int{}, objects: map[*parse.Node]int{},
		stmt: map[*parse.Node]bool{}, awaited: map[*parse.Node]bool{}, callRef: map[*parse.Node]int{}}
	c.scanGuardNames(root)
	c.record(root, nil, 0, funcUse{use: facts.TSUseDeclared}, facts.TSFuncModule)
	if syntaxError && !hasError(root) {
		// The parser reported a missing token the detached tree cannot
		// show: a refusal at the program.
		out.Refusals = append(out.Refusals, facts.TSEntryRefusal{Row: EntryRefuseRows["ERROR"], Kind: "MISSING", Func: 1, Span: tspan(root)})
	}
	if c.lite {
		m := &out.Funcs[0]
		if len(out.Funcs) == 1 && len(out.Modules) == 0 && len(m.Calls) == 0 && len(m.Stores) == 0 && len(m.Throws) == 0 && len(out.Refusals) == 0 && len(out.Classes) == 0 && len(m.Shapes) == 0 {
			return nil
		}
	}
	return out
}

// hasError reports an ERROR node in the tree.
func hasError(n *parse.Node) bool {
	if n.Kind == "ERROR" {
		return true
	}
	for _, ch := range n.Children {
		if hasError(ch) {
			return true
		}
	}
	return false
}

// record captures one record (the program, a function, a class member
// body or initializer, a namespace body) inside the frame parent at its
// block and returns 1 + its index.
func (c *entryCapture) record(n *parse.Node, parent *entryFrame, block int, u funcUse, kind string) int {
	index := len(c.out.Funcs)
	c.out.Funcs = append(c.out.Funcs, facts.TSEntryFunc{})
	c.funcs[n] = index + 1
	f := facts.TSEntryFunc{Kind: kind, Name: u.name, Use: u.use, Call: u.call, Arg: u.arg, Span: tspan(n),
		Blocks: []facts.TSBlock{{Kind: facts.TSBlockBody}}, BlockSpans: []facts.TSSpan{tspan(n)}}
	if parent != nil {
		f.Parent, f.Block = parent.index+1, block
	}
	if kind == facts.TSFuncModule {
		f.Use = ""
	}
	for _, tok := range n.Tokens {
		switch tok {
		case "async":
			f.Async = true
		case "*":
			f.Generator = true
		case "static":
			f.Static = true
		}
	}
	switch n.Kind {
	case "generator_function", "generator_function_declaration":
		f.Generator = true
	}
	if f.Kind == facts.TSFuncFunction && f.Generator {
		f.Kind = facts.TSFuncGenerator
	}
	fr := &entryFrame{index: index, f: &f}
	body := n.Fields["body"]
	switch n.Kind {
	case "program":
		c.directives(n, &f)
		c.out.Strict = f.Strict
		f.Strict = false
		c.walkChildren(fr, n, 0)
		f.Flow = entryFlow(n.Children)
	case "public_field_definition", "field_definition":
		// A field initializer: Name is the field, the value its body.
		if v := n.Fields["value"]; v != nil {
			if form := unlistedExpr(v); form != "" {
				f.Shapes = append(f.Shapes, facts.TSEntryShape{Form: form, Span: tspan(v)})
			}
			c.walk(fr, v, 0, funcUse{use: facts.TSUseStored}, "")
			f.Flow = entryFlow([]*parse.Node{v})
		}
	default:
		if form := unlistedParams(n); form != "" {
			f.Shapes = append(f.Shapes, facts.TSEntryShape{Form: form, Span: tspan(n)})
		}
		c.params(fr, n)
		if body != nil {
			if body.Kind == "statement_block" {
				c.directives(body, &f)
				f.BlockSpans[0] = tspan(body)
				c.walkChildren(fr, body, 0)
				f.Flow = entryFlow(body.Children)
			} else {
				// An arrow's expression body is its return value.
				if form := unlistedExpr(body); form != "" {
					f.Shapes = append(f.Shapes, facts.TSEntryShape{Form: form, Span: tspan(body)})
				}
				c.walk(fr, body, 0, funcUse{use: facts.TSUseReturned}, "")
				f.Returns = append(f.Returns, facts.TSEntryValue{Value: c.reducePtr(body), Span: tspan(body)})
				f.Flow = entryFlow([]*parse.Node{body})
			}
		} else {
			f.Flow = entryFlow(nil)
		}
	}
	if len(f.Flow) == 0 {
		f.Flow = entryFlow(nil)
	}
	c.out.Funcs[index] = f
	return index + 1
}

// directives reads a `'use strict'` directive in the prologue of a body.
func (c *entryCapture) directives(body *parse.Node, f *facts.TSEntryFunc) {
	for _, st := range body.Children {
		switch st.Kind {
		case "comment", "hash_bang_line":
			continue
		case "expression_statement":
			if len(st.Children) == 1 && st.Children[0].Kind == "string" {
				if s, ok := entryString(st.Children[0]); ok {
					// A directive is compared as written, without escapes.
					if raw := st.Children[0].Text; len(raw) >= 2 && raw[1:len(raw)-1] == "use strict" && s == "use strict" {
						f.Strict = true
					}
					continue
				}
			}
		}
		return
	}
}

// params records a function's formal parameters (or an arrow's single
// parameter) with their defaults in default blocks.
func (c *entryCapture) params(fr *entryFrame, n *parse.Node) {
	if p := n.Fields["parameter"]; p != nil {
		fr.f.Params = append(fr.f.Params, facts.TSEntryParam{Names: []string{decodeIdentifier(p.Text)}, Span: tspan(p)})
		return
	}
	list := n.Fields["parameters"]
	if list == nil {
		return
	}
	for _, p := range list.Children {
		switch p.Kind {
		case "required_parameter", "optional_parameter":
		case "identifier", "object_pattern", "array_pattern", "assignment_pattern", "rest_pattern":
			// JavaScript writes the pattern directly.
			c.param(fr, p, p, nil, "")
			continue
		case "decorator":
			c.refuse(fr, p, 0)
			c.walkChildren(fr, p, 0)
			continue
		default:
			c.dispatchOther(fr, p, 0)
			continue
		}
		pattern := p.Fields["pattern"]
		modifier := ""
		for _, ch := range p.Children {
			switch ch.Kind {
			case "accessibility_modifier":
				modifier = ch.Text
			case "decorator":
				c.refuse(fr, ch, 0)
				c.walkChildren(fr, ch, 0)
			}
		}
		if modifier == "" {
			for _, tok := range p.Tokens {
				if tok == "readonly" || tok == "override" {
					modifier = tok
				}
			}
		}
		c.param(fr, p, pattern, p.Fields["value"], modifier)
	}
}

// param records one parameter: pattern is what it binds, value its
// default (a lazily evaluated part, grammar rows TSG-219, TSG-220).
func (c *entryCapture) param(fr *entryFrame, p, pattern, value *parse.Node, modifier string) {
	if pattern == nil {
		return
	}
	prm := facts.TSEntryParam{Property: modifier, Span: tspan(p)}
	if pattern.Kind == "assignment_pattern" && value == nil {
		value = pattern.Fields["right"]
		pattern = pattern.Fields["left"]
	}
	if pattern.Kind == "rest_pattern" {
		prm.Rest = true
		if len(pattern.Children) > 0 {
			pattern = pattern.Children[0]
		}
	}
	prm.Names = entryPatternNames(pattern)
	if pattern.Kind != "identifier" {
		c.pattern(fr, pattern, 0, false)
		prm.Pattern = c.reducePtr(pattern)
	}
	if value != nil {
		b := c.block(fr, facts.TSBlockDefault, 0, value)
		c.walk(fr, value, b, funcUse{use: facts.TSUseStored}, "")
		prm.Default = c.reducePtr(value)
		prm.Block = b
	}
	fr.f.Params = append(fr.f.Params, prm)
}

// entryPatternNames lists the names a binding pattern binds, in source order.
func entryPatternNames(n *parse.Node) []string {
	var out []string
	var walk func(n *parse.Node)
	walk = func(n *parse.Node) {
		if n == nil {
			return
		}
		switch n.Kind {
		case "identifier", "shorthand_property_identifier_pattern", "undefined":
			out = append(out, decodeIdentifier(n.Text))
		case "pair_pattern":
			walk(n.Fields["value"])
		case "assignment_pattern", "object_assignment_pattern":
			walk(n.Fields["left"])
		case "object_pattern", "array_pattern", "rest_pattern":
			for _, ch := range n.Children {
				walk(ch)
			}
		}
	}
	walk(n)
	return out
}

// pattern walks a destructuring pattern for what it evaluates: computed
// keys, and defaults in default blocks (grammar rows TSG-221, TSG-222).
// target marks an assignment pattern: its member targets are stores.
func (c *entryCapture) pattern(fr *entryFrame, n *parse.Node, block int, target bool) {
	if n == nil {
		return
	}
	switch n.Kind {
	case "identifier", "shorthand_property_identifier_pattern", "undefined":
		if target {
			c.use(fr, n, decodeIdentifier(n.Text), nil, facts.TSCtxTarget, block)
		}
	case "object_pattern", "array_pattern", "rest_pattern":
		for _, ch := range n.Children {
			c.pattern(fr, ch, block, target)
		}
	case "pair_pattern":
		if k := n.Fields["key"]; k != nil && k.Kind == "computed_property_name" {
			c.walkChildren(fr, k, block)
		}
		c.pattern(fr, n.Fields["value"], block, target)
	case "assignment_pattern", "object_assignment_pattern":
		c.pattern(fr, n.Fields["left"], block, target)
		if r := n.Fields["right"]; r != nil {
			b := c.block(fr, facts.TSBlockDefault, block, r)
			c.walk(fr, r, b, funcUse{use: facts.TSUseStored}, "")
		}
	case "member_expression", "subscript_expression":
		// A property target of a destructuring assignment.
		c.walk(fr, n, block, funcUse{use: facts.TSUseOther}, facts.TSCtxTarget)
		fr.f.Stores = append(fr.f.Stores, facts.TSEntryStore{Target: c.reduce(n), Op: "=", Block: block, Span: tspan(n)})
	case "comment":
	default:
		c.dispatchOther(fr, n, block)
	}
}

// block opens a block of kind inside parent; n is the syntax it spans.
func (c *entryCapture) block(fr *entryFrame, kind string, parent int, n *parse.Node) int {
	fr.f.Blocks = append(fr.f.Blocks, facts.TSBlock{Kind: kind, Parent: parent})
	fr.f.BlockSpans = append(fr.f.BlockSpans, tspan(n))
	return len(fr.f.Blocks) - 1
}

func (c *entryCapture) walkChildren(fr *entryFrame, n *parse.Node, block int) {
	for _, ch := range n.Children {
		c.walk(fr, ch, block, funcUse{use: facts.TSUseOther}, "")
	}
}

// refuse records a refusal marker for a refused kind, a parse error or a
// kind outside the audit (row "" when no row names it).
func (c *entryCapture) refuse(fr *entryFrame, n *parse.Node, block int) {
	row := EntryRefuseRows[n.Kind]
	if row == "" {
		row = "unlisted"
	}
	c.out.Refusals = append(c.out.Refusals, facts.TSEntryRefusal{Row: row, Kind: n.Kind, Func: fr.index + 1, Block: block, Span: tspan(n)})
}

// refuseRow records a refusal marker of a field row of the audit.
func (c *entryCapture) refuseRow(fr *entryFrame, row, kind string, n *parse.Node, block int) {
	c.out.Refusals = append(c.out.Refusals, facts.TSEntryRefusal{Row: row, Kind: kind, Func: fr.index + 1, Block: block, Span: tspan(n)})
}

// dispatchOther handles a node no case of the caller expects: by the
// audit's class (a read kind is walked, an inert kind skipped, any other
// kind refused and walked for the names it holds).
func (c *entryCapture) dispatchOther(fr *entryFrame, n *parse.Node, block int) {
	switch entryDispatch(n.Kind) {
	case entrySkip:
		return
	case entryRefuse:
		c.refuse(fr, n, block)
	}
	c.walkChildren(fr, n, block)
}

// use records a value occurrence of a name (full and lite records: the
// closed world checks the occurrences of every file a program evaluates).
func (c *entryCapture) use(fr *entryFrame, n *parse.Node, name string, path []string, ctx string, block int) {
	if name == "" {
		return
	}
	fr.f.Uses = append(fr.f.Uses, facts.TSEntryUse{Name: name, Path: path, Ctx: ctx, Block: block, Span: tspan(n)})
}

// decided reports a condition that is a literal deciding it (true,
// false, null, a number, a string, `!` of one), parenthesized or not;
// `undefined` is a name (it may be shadowed) and decides nothing here.
func decided(n *parse.Node) (truthy, ok bool) {
	n = unwrapParens(n)
	if n == nil {
		return false, false
	}
	switch n.Kind {
	case "true":
		return true, true
	case "false", "null":
		return false, true
	case "number":
		t := strings.ToLower(strings.ReplaceAll(n.Text, "_", ""))
		zero := strings.TrimLeft(strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(strings.TrimSuffix(t, "n"), "0x"), "0o"), "0b"), "0.")
		zero = strings.TrimLeft(strings.Split(zero, "e")[0], "0.")
		return zero != "", true
	case "string", "template_string":
		if s, ok := entryString(n); ok {
			return s != "", true
		}
	case "unary_expression":
		if len(n.Tokens) == 1 && n.Tokens[0] == "!" {
			if v, ok := decided(n.Fields["argument"]); ok {
				return !v, true
			}
		}
	}
	return false, false
}

// unwrapParens strips parentheses and the erased TypeScript wrappers.
func unwrapParens(n *parse.Node) *parse.Node {
	for n != nil {
		switch n.Kind {
		case "parenthesized_expression", "non_null_expression", "satisfies_expression", "as_expression", "type_assertion", "instantiation_expression":
			var inner *parse.Node
			for _, ch := range n.Children {
				if EntryGrammar[ch.Kind] != "inert" && ch.Kind != "comment" {
					inner = ch
					break
				}
			}
			if inner == nil || n.Kind == "parenthesized_expression" && len(nonComments(n.Children)) != 1 {
				return n
			}
			n = inner
		default:
			return n
		}
	}
	return n
}

func nonComments(list []*parse.Node) []*parse.Node {
	var out []*parse.Node
	for _, n := range list {
		if n.Kind != "comment" {
			out = append(out, n)
		}
	}
	return out
}

// operator is the operator token of a binary, assignment, unary or update
// expression.
func operatorOf(n *parse.Node) string {
	for _, t := range n.Tokens {
		if t != "(" && t != ")" {
			return t
		}
	}
	return ""
}

// walk visits one node of a record's body: u is how its value is used
// (for a function, class or object written there), ctx the occurrence
// context of a name in it.
func (c *entryCapture) walk(fr *entryFrame, n *parse.Node, block int, u funcUse, ctx string) {
	if n == nil {
		return
	}
	c.shape(fr, n, block)
	switch n.Kind {
	case "comment":
		return
	case "statement_block":
		c.walkChildren(fr, n, c.block(fr, facts.TSBlockPlain, block, n))
		return
	case "expression_statement":
		for _, ch := range n.Children {
			if x := unwrapParens(ch); x != nil && (x.Kind == "call_expression" || x.Kind == "new_expression") {
				c.stmt[x] = true
			}
			c.walk(fr, ch, block, funcUse{use: facts.TSUseDiscarded}, "")
		}
		return
	case "lexical_declaration", "variable_declaration", "using_declaration":
		c.declaration(fr, n, block)
		return
	case "function_declaration", "generator_function_declaration":
		name := decodeIdentifier(text(n.Fields["name"]))
		index := c.record(n, fr, block, funcUse{use: facts.TSUseDeclared, name: name}, facts.TSFuncFunction)
		fr.f.Bindings = append(fr.f.Bindings, facts.TSBinding{Kind: facts.TSBindFunction, Names: []string{name}, Block: block, Scope: block, Hoisted: true, Func: index, Span: tspan(n)})
		return
	case "function_expression", "generator_function", "arrow_function", "function":
		kind := facts.TSFuncFunction
		if n.Kind == "arrow_function" {
			kind = facts.TSFuncArrow
		}
		if u.name == "" && n.Fields["name"] != nil {
			u.name = decodeIdentifier(text(n.Fields["name"]))
		}
		c.record(n, fr, block, u, kind)
		return
	case "class_declaration", "abstract_class_declaration", "class":
		c.class(fr, n, block, u)
		return
	case "if_statement":
		b := c.block(fr, facts.TSBlockIf, block, n)
		cond := n.Fields["condition"]
		c.walk(fr, cond, b, funcUse{use: facts.TSUseOther}, "")
		truthy, ok := decided(cond)
		thenKind, elseKind := facts.TSBlockThen, facts.TSBlockElse
		if ok && truthy {
			elseKind = facts.TSBlockNever
		} else if ok {
			thenKind = facts.TSBlockNever
		}
		g, guarded := c.guardOf(cond)
		if cons := n.Fields["consequence"]; cons != nil {
			c.walkStatementIn(fr, cons, c.guardBlock(fr, thenKind, b, cons, g, guarded, true))
		}
		if alt := n.Fields["alternative"]; alt != nil {
			e := c.guardBlock(fr, elseKind, b, alt, g, guarded, false)
			for _, ch := range alt.Children {
				c.walkStatementIn(fr, ch, e)
			}
		}
		return
	case "for_statement":
		b := c.block(fr, facts.TSBlockLoop, block, n)
		for _, ch := range n.Children {
			switch ch {
			case n.Fields["body"]:
				c.walkStatementIn(fr, ch, b)
			case n.Fields["increment"]:
				c.walk(fr, ch, c.block(fr, facts.TSBlockStep, b, ch), funcUse{use: facts.TSUseDiscarded}, "")
			default:
				if ch.Kind == "expression_statement" || ch.Kind == "empty_statement" {
					// The condition is an expression statement in the
					// javascript grammar.
					for _, x := range ch.Children {
						c.walk(fr, x, b, funcUse{use: facts.TSUseOther}, "")
					}
					continue
				}
				c.walk(fr, ch, b, funcUse{use: facts.TSUseOther}, "")
			}
		}
		return
	case "for_in_statement":
		b := c.block(fr, facts.TSBlockLoop, block, n)
		if hasToken(n, "await") {
			fr.f.Suspends = append(fr.f.Suspends, facts.TSEntrySuspend{Kind: facts.TSSuspendForAwait, Block: b, Span: tspan(n)})
			c.out.TopLevelAwait = c.out.TopLevelAwait || fr.index == 0
		}
		c.walk(fr, n.Fields["right"], block, funcUse{use: facts.TSUseOther}, "")
		left := n.Fields["left"]
		decl := ""
		for _, tok := range n.Tokens {
			switch tok {
			case "var", "let", "const", "using":
				decl = tok
			}
		}
		if left != nil {
			x := unwrapParens(left)
			bind := facts.TSBinding{Kind: facts.TSBindLoop, Decl: decl, Names: entryPatternNames(x), Block: b, Scope: b, Span: tspan(left)}
			if hasToken(n, "of") && !hasToken(n, "await") {
				bind.Of = true
				bind.Iterable = c.reducePtr(n.Fields["right"])
				if right := n.Fields["right"]; right != nil {
					sp := tspan(right)
					bind.IterSpan = &sp
				}
				bind.Jumps = loopJumps(n.Fields["body"])
			}
			if decl == "" {
				bind.Kind = facts.TSBindAssign
				bind.Op = "="
			}
			if decl == "var" {
				bind.Scope, bind.Hoisted = 0, true
			}
			if x.Kind != "identifier" {
				bind.Pattern = c.reducePtr(x)
			}
			c.pattern(fr, x, b, decl == "")
			if x.Kind == "member_expression" || x.Kind == "subscript_expression" {
				bind = facts.TSBinding{}
			}
			if bind.Kind != "" {
				fr.f.Bindings = append(fr.f.Bindings, bind)
			}
		}
		c.walkStatementIn(fr, n.Fields["body"], b)
		return
	case "while_statement", "do_statement":
		b := c.block(fr, facts.TSBlockLoop, block, n)
		cond := n.Fields["condition"]
		c.walk(fr, cond, b, funcUse{use: facts.TSUseOther}, "")
		body := n.Fields["body"]
		if truthy, ok := decided(cond); ok && !truthy && n.Kind == "while_statement" {
			c.walkStatementIn(fr, body, c.block(fr, facts.TSBlockNever, b, body))
			return
		}
		c.walkStatementIn(fr, body, b)
		return
	case "switch_statement":
		b := c.block(fr, facts.TSBlockSwitch, block, n)
		c.walk(fr, n.Fields["value"], b, funcUse{use: facts.TSUseOther}, "")
		if body := n.Fields["body"]; body != nil {
			start := switchStart(n.Fields["value"], body)
			ci := -1
			for _, cs := range body.Children {
				switch cs.Kind {
				case "switch_case", "switch_default":
					ci++
					if start >= 0 && ci < start {
						// A literal discriminant and literal tests decide where
						// the switch starts: the clauses before it never run
						// (review RT C5).
						k := c.block(fr, facts.TSBlockNever, b, cs)
						for _, st := range cs.Children {
							c.walk(fr, st, k, funcUse{use: facts.TSUseOther}, "")
						}
						continue
					}
					if v := cs.Fields["value"]; v != nil {
						c.walk(fr, v, c.block(fr, facts.TSBlockTest, b, v), funcUse{use: facts.TSUseOther}, "")
					}
					k := c.block(fr, facts.TSBlockCase, b, cs)
					for _, st := range cs.Children {
						if st != cs.Fields["value"] {
							c.walk(fr, st, k, funcUse{use: facts.TSUseOther}, "")
						}
					}
				default:
					c.dispatchOther(fr, cs, b)
				}
			}
		}
		return
	case "try_statement":
		if body := n.Fields["body"]; body != nil {
			c.walkChildren(fr, body, c.block(fr, facts.TSBlockTry, block, body))
		}
		if h := n.Fields["handler"]; h != nil {
			k := c.block(fr, facts.TSBlockCatch, block, h)
			if p := h.Fields["parameter"]; p != nil {
				bind := facts.TSBinding{Kind: facts.TSBindCatch, Names: entryPatternNames(p), Block: k, Scope: k, Span: tspan(p)}
				if p.Kind != "identifier" {
					c.pattern(fr, p, k, false)
					bind.Pattern = c.reducePtr(p)
				}
				fr.f.Bindings = append(fr.f.Bindings, bind)
			}
			if body := h.Fields["body"]; body != nil {
				c.walkChildren(fr, body, k)
			}
		}
		if fin := n.Fields["finalizer"]; fin != nil {
			k := c.block(fr, facts.TSBlockFinally, block, fin)
			if body := fin.Fields["body"]; body != nil {
				c.walkChildren(fr, body, k)
			}
		}
		return
	case "return_statement", "throw_statement":
		var value *parse.Node
		for _, ch := range n.Children {
			if ch.Kind != "comment" {
				value = ch
			}
		}
		use := facts.TSUseReturned
		if n.Kind == "throw_statement" {
			use = facts.TSUseOther
		}
		c.walk(fr, value, block, funcUse{use: use}, "")
		v := facts.TSEntryValue{Value: c.reducePtr(value), Block: block, Span: tspan(n)}
		if n.Kind == "return_statement" {
			fr.f.Returns = append(fr.f.Returns, v)
		} else {
			fr.f.Throws = append(fr.f.Throws, v)
		}
		return
	case "break_statement", "continue_statement", "statement_identifier":
		return
	case "labeled_statement":
		before := len(fr.f.Blocks)
		for _, ch := range n.Children {
			if ch != n.Fields["label"] {
				c.walk(fr, ch, block, funcUse{use: facts.TSUseOther}, "")
			}
		}
		if len(fr.f.Blocks) > before {
			fr.f.Blocks[before].Label = text(n.Fields["label"])
		}
		return
	case "with_statement":
		c.refuse(fr, n, block)
		c.walkChildren(fr, n, c.block(fr, facts.TSBlockPlain, block, n))
		return
	case "import_statement":
		c.importStatement(fr, n, block)
		return
	case "import_alias":
		c.out.Module = c.out.Module || fr.index == 0
		kids := nonComments(n.Children)
		if len(kids) == 2 {
			name := decodeIdentifier(kids[0].Text)
			c.out.Modules = append(c.out.Modules, facts.TSEntryModule{Kind: facts.TSModImportAlias, Names: []facts.TSEntryName{{Name: name, Local: name}}, Value: c.reducePtr(kids[1]), Func: fr.index + 1, Block: block, Span: tspan(n)})
			fr.f.Bindings = append(fr.f.Bindings, facts.TSBinding{Kind: facts.TSBindImport, Names: []string{name}, Block: block, Scope: block, Import: len(c.out.Modules), Value: c.reducePtr(kids[1]), Span: tspan(n)})
			c.walk(fr, kids[1], block, funcUse{use: facts.TSUseOther}, "")
		}
		return
	case "export_statement":
		c.exportStatement(fr, n, block)
		return
	case "internal_module", "module":
		name := decodeIdentifier(text(n.Fields["name"]))
		if body := n.Fields["body"]; body != nil {
			index := c.record(n, fr, block, funcUse{use: facts.TSUseCalled, name: name}, facts.TSFuncNamespace)
			fr.f.Bindings = append(fr.f.Bindings, facts.TSBinding{Kind: facts.TSBindNamespace, Names: []string{name}, Block: block, Scope: block, Func: index, Span: tspan(n)})
		}
		return
	case "enum_declaration":
		name := decodeIdentifier(text(n.Fields["name"]))
		fr.f.Bindings = append(fr.f.Bindings, facts.TSBinding{Kind: facts.TSBindEnum, Names: []string{name}, Block: block, Scope: block, Span: tspan(n)})
		if body := n.Fields["body"]; body != nil {
			for _, m := range body.Children {
				if m.Kind == "enum_assignment" {
					c.walk(fr, m.Fields["value"], block, funcUse{use: facts.TSUseStored}, "")
				}
			}
		}
		return
	case "identifier", "undefined", "this", "super":
		name := decodeIdentifier(n.Text)
		if n.Kind == "this" || n.Kind == "super" {
			name = n.Kind
		}
		c.use(fr, n, name, nil, ctx, block)
		return
	case "shorthand_property_identifier":
		c.use(fr, n, decodeIdentifier(n.Text), nil, facts.TSCtxShorthand, block)
		return
	case "member_expression", "subscript_expression", "call_expression", "new_expression":
		c.chain(fr, n, block, u, ctx)
		return
	case "object":
		c.object(fr, n, block, u)
		return
	case "array":
		for _, ch := range n.Children {
			c.walk(fr, ch, block, funcUse{use: facts.TSUseStored}, "")
		}
		return
	case "spread_element":
		for _, ch := range n.Children {
			c.walk(fr, ch, block, funcUse{use: facts.TSUseOther}, facts.TSCtxSpread)
		}
		return
	case "binary_expression":
		op := operatorOf(n)
		left, right := n.Fields["left"], n.Fields["right"]
		switch op {
		case "&&", "||", "??":
			c.walk(fr, left, block, funcUse{use: facts.TSUseOther}, "")
			c.walk(fr, right, c.lazyBlock(fr, op, left, block, right), u, "")
			return
		case "==", "!=", "===", "!==":
			c.walk(fr, left, block, funcUse{use: facts.TSUseOther}, facts.TSCtxCompare)
			c.walk(fr, right, block, funcUse{use: facts.TSUseOther}, facts.TSCtxCompare)
			return
		}
		c.walkChildren(fr, n, block)
		return
	case "ternary_expression":
		cond := n.Fields["condition"]
		c.walk(fr, cond, block, funcUse{use: facts.TSUseOther}, "")
		thenKind, elseKind := facts.TSBlockThen, facts.TSBlockElse
		if truthy, ok := decided(cond); ok && truthy {
			elseKind = facts.TSBlockNever
		} else if ok {
			thenKind = facts.TSBlockNever
		}
		g, guarded := c.guardOf(cond)
		if x := n.Fields["consequence"]; x != nil {
			c.walk(fr, x, c.guardBlock(fr, thenKind, block, x, g, guarded, true), u, "")
		}
		if x := n.Fields["alternative"]; x != nil {
			c.walk(fr, x, c.guardBlock(fr, elseKind, block, x, g, guarded, false), u, "")
		}
		return
	case "assignment_expression", "augmented_assignment_expression":
		c.assignment(fr, n, block)
		return
	case "update_expression":
		arg := unwrapParens(n.Fields["argument"])
		c.target(fr, n, arg, operatorOf(n), nil, block)
		return
	case "unary_expression":
		op := operatorOf(n)
		arg := n.Fields["argument"]
		switch op {
		case "delete":
			x := unwrapParens(arg)
			c.walk(fr, x, block, funcUse{use: facts.TSUseOther}, facts.TSCtxDelete)
			if x != nil && (x.Kind == "member_expression" || x.Kind == "subscript_expression") {
				fr.f.Stores = append(fr.f.Stores, facts.TSEntryStore{Target: c.reduce(x), Op: "delete", Block: block, Span: tspan(n)})
			}
			return
		case "typeof":
			c.walk(fr, arg, block, funcUse{use: facts.TSUseOther}, facts.TSCtxTypeof)
			return
		}
		c.walk(fr, arg, block, funcUse{use: facts.TSUseOther}, "")
		return
	case "await_expression", "yield_expression":
		kind := facts.TSSuspendAwait
		if n.Kind == "yield_expression" {
			kind = facts.TSSuspendYield
		} else if fr.index == 0 {
			c.out.TopLevelAwait = true
		}
		fr.f.Suspends = append(fr.f.Suspends, facts.TSEntrySuspend{Kind: kind, Block: block, Span: tspan(n)})
		for _, ch := range n.Children {
			if x := unwrapParens(ch); x != nil && n.Kind == "await_expression" && (x.Kind == "call_expression" || x.Kind == "new_expression") {
				c.awaited[x] = true
			}
			if n.Kind == "await_expression" && ch.Kind == "assignment_expression" && hasToken(ch, "using") {
				// `await using x = v` as the typescript grammar parses it.
				c.usingAssignment(fr, ch, block, true)
				continue
			}
			c.walk(fr, ch, block, funcUse{use: facts.TSUseOther}, "")
		}
		return
	case "parenthesized_expression", "as_expression", "satisfies_expression", "non_null_expression", "type_assertion", "instantiation_expression":
		for _, ch := range n.Children {
			if EntryGrammar[ch.Kind] == "inert" {
				continue
			}
			c.walk(fr, ch, block, u, ctx)
		}
		return
	case "jsx_expression", "jsx_attribute":
		// An attribute value or child is handed to the JSX factory (u).
		for _, ch := range n.Children {
			if ch.Kind != "property_identifier" && ch.Kind != "jsx_namespace_name" {
				c.walk(fr, ch, block, u, ctx)
			}
		}
		return
	case "sequence_expression", "template_string", "template_substitution", "arguments", "jsx_opening_element", "else_clause", "switch_body", "class_heritage", "extends_clause", "computed_property_name", "pair", "export_clause", "named_imports", "import_clause":
		c.walkChildren(fr, n, block)
		return
	case "jsx_element", "jsx_self_closing_element":
		c.jsx(fr, n, block)
		return
	case "string", "string_fragment", "escape_sequence", "number", "true", "false", "null", "property_identifier", "private_property_identifier", "optional_chain", "import", "accessibility_modifier":
		return
	case "decorator":
		c.refuse(fr, n, block)
		c.walkChildren(fr, n, block)
		return
	case "object_pattern", "array_pattern", "assignment_pattern", "object_assignment_pattern", "pair_pattern", "rest_pattern", "shorthand_property_identifier_pattern":
		c.pattern(fr, n, block, false)
		return
	case "nested_identifier":
		kids := nonComments(n.Children)
		if len(kids) > 0 {
			c.walk(fr, kids[0], block, funcUse{use: facts.TSUseOther}, ctx)
		}
		return
	}
	c.dispatchOther(fr, n, block)
}

// walkStatementIn walks a statement that is the whole body of a branch or
// loop (a block's statements belong to the branch's block directly).
func (c *entryCapture) walkStatementIn(fr *entryFrame, n *parse.Node, block int) {
	if n == nil {
		return
	}
	if n.Kind == "statement_block" {
		c.walkChildren(fr, n, block)
		return
	}
	c.walk(fr, n, block, funcUse{use: facts.TSUseOther}, "")
}

// lazyBlock opens the block of a lazily evaluated right operand of op
// (&&, ||, ??, or their assignment forms): never when the left operand is
// a literal that decides the result.
func (c *entryCapture) lazyBlock(fr *entryFrame, op string, left *parse.Node, block int, right *parse.Node) int {
	assign := strings.HasSuffix(op, "=")
	op = strings.TrimSuffix(op, "=")
	kind := map[string]string{"&&": facts.TSBlockAnd, "||": facts.TSBlockOr, "??": facts.TSBlockNullish}[op]
	if x := unwrapParens(left); x != nil {
		truthy, ok := decided(x)
		switch {
		case op == "&&" && ok && !truthy, op == "||" && ok && truthy:
			kind = facts.TSBlockNever
		case op == "??" && x.Kind != "null" && (ok || x.Kind == "object" || x.Kind == "array" || x.Kind == "arrow_function" || x.Kind == "function_expression"):
			// A value that is never null or undefined decides `??`.
			kind = facts.TSBlockNever
		}
	}
	if !assign && (op == "&&" || op == "||") {
		// The right operand of `&&` runs when the left holds, of `||`
		// when it does not (process-entry guards, GTS-43, GTS-47..GTS-49).
		g, guarded := c.guardOf(left)
		return c.guardBlock(fr, kind, block, right, g, guarded, op == "&&")
	}
	return c.block(fr, kind, block, right)
}

// declaration records a lexical, var or using declaration.
func (c *entryCapture) declaration(fr *entryFrame, n *parse.Node, block int) {
	kind := facts.TSBindVar
	switch {
	case n.Kind == "using_declaration" && hasToken(n, "await"):
		kind = facts.TSBindAwaitUsing
	case n.Kind == "using_declaration":
		kind = facts.TSBindUsing
	case hasToken(n, "let"):
		kind = facts.TSBindLet
	case hasToken(n, "const"):
		kind = facts.TSBindConst
	}
	for _, d := range n.Children {
		if d.Kind != "variable_declarator" {
			c.dispatchOther(fr, d, block)
			continue
		}
		name, value := d.Fields["name"], d.Fields["value"]
		bind := facts.TSBinding{Kind: kind, Names: entryPatternNames(name), Block: block, Scope: block, Span: tspan(d)}
		switch kind {
		case facts.TSBindVar:
			bind.Scope, bind.Hoisted = 0, true
		default:
			bind.TDZ = true
		}
		u := funcUse{use: facts.TSUseStored}
		if name != nil && name.Kind == "identifier" {
			u.name = decodeIdentifier(name.Text)
		} else if name != nil {
			c.pattern(fr, name, block, false)
			bind.Pattern = c.reducePtr(name)
		}
		c.walk(fr, value, block, u, "")
		bind.Value = c.reducePtr(value)
		fr.f.Bindings = append(fr.f.Bindings, bind)
		if kind == facts.TSBindAwaitUsing {
			fr.f.Suspends = append(fr.f.Suspends, facts.TSEntrySuspend{Kind: facts.TSSuspendDispose, Block: block, Span: tspan(d)})
			c.out.TopLevelAwait = c.out.TopLevelAwait || fr.index == 0
		}
	}
}

// usingAssignment records `[await] using x = v` as the typescript grammar
// parses it (an assignment expression holding a `using` token).
func (c *entryCapture) usingAssignment(fr *entryFrame, n *parse.Node, block int, await bool) {
	left, right := n.Fields["left"], n.Fields["right"]
	kind := facts.TSBindUsing
	if await {
		c.out.TopLevelAwait = c.out.TopLevelAwait || fr.index == 0
		kind = facts.TSBindAwaitUsing
		fr.f.Suspends = append(fr.f.Suspends, facts.TSEntrySuspend{Kind: facts.TSSuspendDispose, Block: block, Span: tspan(n)})
	}
	u := funcUse{use: facts.TSUseStored}
	if left != nil && left.Kind == "identifier" {
		u.name = decodeIdentifier(left.Text)
	}
	c.walk(fr, right, block, u, "")
	fr.f.Bindings = append(fr.f.Bindings, facts.TSBinding{Kind: kind, Names: entryPatternNames(left), Block: block, Scope: block, TDZ: true, Value: c.reducePtr(right), Span: tspan(n)})
}

// assignment records an assignment or augmented assignment.
func (c *entryCapture) assignment(fr *entryFrame, n *parse.Node, block int) {
	if hasToken(n, "using") {
		c.usingAssignment(fr, n, block, false)
		return
	}
	op := operatorOf(n)
	left, right := unwrapParens(n.Fields["left"]), n.Fields["right"]
	rb := block
	switch op {
	case "&&=", "||=", "??=":
		c.walk(fr, left, block, funcUse{use: facts.TSUseOther}, "")
		rb = c.lazyBlock(fr, op, nil, block, right)
	}
	u := funcUse{use: facts.TSUseStored}
	if left != nil && left.Kind == "identifier" {
		u.name = decodeIdentifier(left.Text)
	}
	c.walk(fr, right, rb, u, "")
	c.target(fr, n, left, op, right, rb)
}

// target records the write of an assignment, update or delete target.
func (c *entryCapture) target(fr *entryFrame, n, left *parse.Node, op string, value *parse.Node, block int) {
	if left == nil {
		return
	}
	switch left.Kind {
	case "identifier", "undefined":
		name := decodeIdentifier(left.Text)
		c.use(fr, left, name, nil, facts.TSCtxTarget, block)
		fr.f.Bindings = append(fr.f.Bindings, facts.TSBinding{Kind: facts.TSBindAssign, Op: op, Names: []string{name}, Block: block, Scope: block, Value: c.reducePtr(value), Span: tspan(n)})
	case "member_expression", "subscript_expression":
		c.walk(fr, left, block, funcUse{use: facts.TSUseOther}, facts.TSCtxTarget)
		fr.f.Stores = append(fr.f.Stores, facts.TSEntryStore{Target: c.reduce(left), Op: op, Value: c.reducePtr(value), Block: block, Span: tspan(n)})
	case "object_pattern", "array_pattern":
		c.pattern(fr, left, block, true)
		fr.f.Bindings = append(fr.f.Bindings, facts.TSBinding{Kind: facts.TSBindAssign, Op: op, Names: entryPatternNames(left), Pattern: c.reducePtr(left), Block: block, Scope: block, Value: c.reducePtr(value), Span: tspan(n)})
	default:
		c.walk(fr, left, block, funcUse{use: facts.TSUseOther}, facts.TSCtxTarget)
	}
}

// chainLink is one member, subscript or call of a chain, top first.
type chainLinks []*parse.Node

// chainOf lists the links of the chain whose top is n (member reads,
// subscripts, calls and new expressions, through erased wrappers) and its
// base (the expression the chain starts from).
func chainOf(n *parse.Node) (links chainLinks, base *parse.Node) {
	x := n
	for x != nil {
		switch x.Kind {
		case "member_expression", "subscript_expression":
			links = append(links, x)
			x = unwrapParens(x.Fields["object"])
		case "call_expression":
			links = append(links, x)
			x = x.Fields["function"]
			if y := unwrapParens(x); y != nil && (y.Kind == "member_expression" || y.Kind == "subscript_expression" || y.Kind == "call_expression") && y == x {
				continue
			}
			// A parenthesized callee `(a.b)()` keeps the receiver; `(0,
			// a.b)()` does not: the parentheses end the chain only for a
			// sequence (it is the base).
			if y := unwrapParens(x); y != nil && (y.Kind == "member_expression" || y.Kind == "subscript_expression" || y.Kind == "call_expression") {
				x = y
				continue
			}
			return links, x
		default:
			return links, x
		}
	}
	return links, x
}

// optional reports a `?.` at a link.
func optional(link *parse.Node) bool {
	if link.Fields["optional_chain"] != nil || hasToken(link, "?.") {
		return true
	}
	for _, ch := range link.Children {
		if ch.Kind == "optional_chain" {
			return true
		}
	}
	return false
}

// chain walks a chain of member reads, subscripts and calls (and a new
// expression): the base in the current block, every link above the
// deepest `?.` in an optional block (grammar rows TSG-127, TSG-200,
// TSG-207, TSG-210), each call recorded in its block, its arguments
// walked as arguments of it, and one occurrence for a name or `this` at
// the base with the property path read through it.
func (c *entryCapture) chain(fr *entryFrame, top *parse.Node, block int, u funcUse, ctx string) {
	if top.Kind == "new_expression" {
		c.newExpression(fr, top, block, u)
		return
	}
	links, base := chainOf(top)
	// The deepest optional link: links above it (and it, for a call)
	// run only when the value before it is not null or undefined.
	deep := -1
	for i, l := range links {
		if optional(l) {
			deep = i
		}
	}
	blocks := make([]int, len(links))
	for i := range blocks {
		blocks[i] = block
	}
	if deep >= 0 {
		kind := facts.TSBlockOpt
		if b := unwrapParens(base); b != nil && b.Kind == "null" && deep == len(links)-1 {
			kind = facts.TSBlockNever
		}
		opt := c.block(fr, kind, block, top)
		for i := 0; i <= deep; i++ {
			blocks[i] = opt
		}
	}
	// The base: a name or this read through the member links right
	// above it.
	b := unwrapParens(base)
	var path []string
	end := len(links)
	for end > 0 && links[end-1].Kind != "call_expression" {
		l := links[end-1]
		if l.Kind == "member_expression" {
			path = append(path, decodeIdentifier(text(l.Fields["property"])))
		} else if s, ok := literalKey(l.Fields["index"]); ok {
			path = append(path, s)
		} else {
			path = append(path, "[]")
		}
		end--
	}
	useCtx := ctx
	if end > 0 {
		// The member links end at a call: they are its callee.
		useCtx = facts.TSCtxCallee
	} else if len(links) > 0 && ctx == "" {
		useCtx = ""
	}
	switch {
	case b != nil && (b.Kind == "identifier" || b.Kind == "undefined" || b.Kind == "this" || b.Kind == "super"):
		name := decodeIdentifier(b.Text)
		if b.Kind == "this" || b.Kind == "super" {
			name = b.Kind
		}
		if len(links) > 0 && links[len(links)-1].Kind == "call_expression" && end == len(links) {
			useCtx = facts.TSCtxCallee
		}
		c.use(fr, b, name, path, useCtx, block)
	case b != nil && b.Kind == "import":
		// Dynamic import: its record is made with the call below.
	default:
		bu := funcUse{use: facts.TSUseOther}
		if len(links) > 0 && links[len(links)-1].Kind == "call_expression" && end == len(links) {
			bu = funcUse{use: facts.TSUseCalled}
		}
		c.walk(fr, base, block, bu, "")
	}
	// The links bottom up.
	for i := len(links) - 1; i >= 0; i-- {
		l := links[i]
		lb := blocks[i]
		switch l.Kind {
		case "member_expression":
		case "subscript_expression":
			idx := l.Fields["index"]
			if _, ok := literalKey(idx); !ok {
				c.walk(fr, idx, lb, funcUse{use: facts.TSUseOther}, "")
			}
		case "call_expression":
			c.call(fr, l, lb, i == 0 && u.use == facts.TSUseDiscarded)
		}
	}
}

// literalKey returns the property name of a subscript key that is a
// string or number literal (`o['k']`, `o[0]`).
func literalKey(n *parse.Node) (string, bool) {
	x := unwrapParens(n)
	if x == nil {
		return "", false
	}
	if s, ok := entryString(x); ok {
		return s, true
	}
	if x.Kind == "number" {
		return x.Text, true
	}
	return "", false
}

// call records one call expression (its callee already walked by chain)
// and walks its arguments.
func (c *entryCapture) call(fr *entryFrame, n *parse.Node, block int, _ bool) {
	index := len(fr.f.Calls)
	fr.f.Calls = append(fr.f.Calls, facts.TSEntryCall{Block: block, Statement: c.stmt[n], Awaited: c.awaited[n], Span: tspan(n),
		Hash: contract.ContentHash(c.source[n.Start:n.End])})
	callee := unwrapParens(n.Fields["function"])
	args := n.Fields["arguments"]
	// Module records and refused callees.
	if callee != nil {
		switch {
		case callee.Kind == "import":
			c.moduleCall(fr, facts.TSModDynamic, args, block, n)
		case callee.Kind == "identifier" && decodeIdentifier(callee.Text) == "require":
			c.moduleCall(fr, facts.TSModRequire, args, block, n)
		case callee.Kind == "identifier" && decodeIdentifier(callee.Text) == "eval":
			c.refuseRow(fr, "TSG-196", "eval", n, block)
		case callee.Kind == "identifier" && decodeIdentifier(callee.Text) == "Function":
			c.refuseRow(fr, "TSG-197", "Function", n, block)
		case callee.Kind == "sequence_expression":
			if kids := nonComments(callee.Children); len(kids) > 0 {
				if last := unwrapParens(kids[len(kids)-1]); last != nil && last.Kind == "identifier" && decodeIdentifier(last.Text) == "eval" {
					c.refuseRow(fr, "TSG-197", "eval", n, block)
				}
			}
		case callee.Kind == "member_expression" && decodeIdentifier(text(callee.Fields["property"])) == "eval" && globalObjectName(callee.Fields["object"]):
			// `globalThis.eval(..)` and the global object's other names: an
			// indirect eval. `x.eval(..)` on any other receiver is a method of
			// that object (a Redis client's `eval`, ...): a call the pass
			// classes at link time, where a receiver proven to be the global
			// object is EA-1 again (TB3, row TSG-197).
			c.refuseRow(fr, "TSG-197", "eval", n, block)
		}
		if name := chainName(callee); entryExits[name] {
			fr.f.Exits = append(fr.f.Exits, facts.TSEntryExit{Name: name, Block: block, Span: tspan(n)})
		}
	}
	if args != nil {
		if args.Kind == "template_string" {
			// A tagged template: the substitutions are arguments.
			c.walk(fr, args, block, funcUse{use: facts.TSUseArgument, call: index + 1}, facts.TSCtxArg)
		} else {
			for i, a := range nonComments(args.Children) {
				c.walk(fr, a, block, funcUse{use: facts.TSUseArgument, call: index + 1, arg: i}, facts.TSCtxArg)
			}
		}
	}
	fr.f.Calls[index].Call = c.reduceCall(n, index)
}

// chainName is the dotted name of a callee chain of plain names
// (`process.exit`), "" for any other callee.
func chainName(n *parse.Node) string {
	n = unwrapParens(n)
	switch {
	case n == nil:
		return ""
	case n.Kind == "identifier":
		return decodeIdentifier(n.Text)
	case n.Kind == "member_expression" && !optional(n):
		if o := chainName(n.Fields["object"]); o != "" {
			return o + "." + decodeIdentifier(text(n.Fields["property"]))
		}
	}
	return ""
}

// moduleCall records a require call or dynamic import.
func (c *entryCapture) moduleCall(fr *entryFrame, kind string, args *parse.Node, block int, n *parse.Node) {
	m := facts.TSEntryModule{Kind: kind, Func: fr.index + 1, Block: block, Span: tspan(n)}
	if args != nil && args.Kind == "arguments" {
		if kids := nonComments(args.Children); len(kids) > 0 {
			if s, ok := entryString(unwrapParens(kids[0])); ok {
				m.Source = s
			} else {
				m.Value = c.reducePtr(kids[0])
			}
		}
	}
	c.out.Modules = append(c.out.Modules, m)
}

// newExpression records a new expression as a call.
func (c *entryCapture) newExpression(fr *entryFrame, n *parse.Node, block int, u funcUse) {
	ctor := n.Fields["constructor"]
	x := unwrapParens(ctor)
	if x != nil && (x.Kind == "identifier" || x.Kind == "member_expression" || x.Kind == "this") {
		links, base := chainOf(x)
		if b := unwrapParens(base); b != nil && (b.Kind == "identifier" || b.Kind == "this") && allMembers(links) {
			var path []string
			for i := len(links) - 1; i >= 0; i-- {
				path = append(path, decodeIdentifier(text(links[i].Fields["property"])))
			}
			name := decodeIdentifier(b.Text)
			if b.Kind == "this" {
				name = "this"
			}
			c.use(fr, b, name, path, facts.TSCtxCallee, block)
		} else {
			c.walk(fr, ctor, block, funcUse{use: facts.TSUseOther}, "")
		}
	} else {
		c.walk(fr, ctor, block, funcUse{use: facts.TSUseOther}, "")
	}
	if x != nil && x.Kind == "identifier" && decodeIdentifier(x.Text) == "Function" {
		c.refuseRow(fr, "TSG-197", "Function", n, block)
	}
	index := len(fr.f.Calls)
	fr.f.Calls = append(fr.f.Calls, facts.TSEntryCall{Block: block, Statement: c.stmt[n], Awaited: c.awaited[n], Span: tspan(n),
		Hash: contract.ContentHash(c.source[n.Start:n.End])})
	if args := n.Fields["arguments"]; args != nil {
		for i, a := range nonComments(args.Children) {
			c.walk(fr, a, block, funcUse{use: facts.TSUseArgument, call: index + 1, arg: i}, facts.TSCtxArg)
		}
	}
	fr.f.Calls[index].Call = c.reduceCall(n, index)
}

func allMembers(links chainLinks) bool {
	for _, l := range links {
		if l.Kind != "member_expression" || optional(l) {
			return false
		}
	}
	return true
}

// jsx records a JSX element as a call of the JSX factory (grammar rows
// TSG-96, TSG-100): its tag (a component is a value handed to the
// library), attributes and children.
func (c *entryCapture) jsx(fr *entryFrame, n *parse.Node, block int) {
	open := n
	if n.Kind == "jsx_element" {
		open = n.Fields["open_tag"]
	}
	index := len(fr.f.Calls)
	fr.f.Calls = append(fr.f.Calls, facts.TSEntryCall{Block: block, Span: tspan(n)})
	if open != nil {
		if tag := open.Fields["name"]; tag != nil && tag.Kind == "identifier" {
			name := decodeIdentifier(tag.Text)
			if name != "" && strings.ToLower(name[:1]) != name[:1] || strings.Contains(name, ".") {
				c.use(fr, tag, name, nil, facts.TSCtxArg, block)
			}
		} else if tag != nil && tag.Kind == "member_expression" {
			c.walk(fr, tag, block, funcUse{use: facts.TSUseOther}, facts.TSCtxArg)
		}
		for _, ch := range open.Children {
			if ch != open.Fields["name"] {
				c.walk(fr, ch, block, funcUse{use: facts.TSUseArgument, call: index + 1}, "")
			}
		}
	}
	if n.Kind == "jsx_element" {
		for _, ch := range n.Children {
			if ch == open || ch.Kind == "jsx_closing_element" {
				continue
			}
			c.walk(fr, ch, block, funcUse{use: facts.TSUseArgument, call: index + 1}, "")
		}
	}
	fr.f.Calls[index].Call = c.reduceCall(n, index)
}

// object records an object literal (full and lite records: payload
// version 7 keeps a lite record's object literal keys, so a definition
// object a gated file reads from a lite one, such as a tool definition
// passed to a registration helper, is read) and walks its values.
func (c *entryCapture) object(fr *entryFrame, n *parse.Node, block int, u funcUse) {
	index := len(c.out.Objects)
	c.out.Objects = append(c.out.Objects, facts.TSEntryObject{Span: tspan(n)})
	c.objects[n] = index + 1
	var keys []facts.TSEntryKey
	for _, p := range n.Children {
		switch p.Kind {
		case "pair":
			k := facts.TSEntryKey{Kind: facts.TSKeyProperty, Span: tspan(p)}
			key, value := p.Fields["key"], p.Fields["value"]
			if key != nil && key.Kind == "computed_property_name" {
				k.Computed = true
				inner := unwrapParens(firstNamed(key))
				if s, ok := literalKey(inner); ok {
					k.Name = s
				} else {
					c.walkChildren(fr, key, block)
					k.Key = c.reducePtr(inner)
					c.refuseRow(fr, "TSG-224", "computed_property_name", key, block)
				}
			} else {
				k.Name = entryPropertyName(key)
				if k.Name == "__proto__" {
					k.Kind = facts.TSKeyProto
					c.refuseRow(fr, "TSG-223", "pair", p, block)
				}
			}
			c.walk(fr, value, block, funcUse{use: facts.TSUseStored, name: k.Name}, "")
			k.Value = c.reducePtr(value)
			keys = append(keys, k)
		case "shorthand_property_identifier":
			name := decodeIdentifier(p.Text)
			c.use(fr, p, name, nil, facts.TSCtxShorthand, block)
			keys = append(keys, facts.TSEntryKey{Kind: facts.TSKeyShorthand, Name: name, Value: &facts.TSExpr{Kind: facts.TSIdent, Name: name}, Span: tspan(p)})
		case "spread_element":
			c.walk(fr, p, block, funcUse{use: facts.TSUseOther}, "")
			var v *facts.TSExpr
			if kids := nonComments(p.Children); len(kids) > 0 {
				v = c.reducePtr(kids[0])
			}
			keys = append(keys, facts.TSEntryKey{Kind: facts.TSKeySpread, Value: v, Span: tspan(p)})
		case "method_definition":
			k := c.method(fr, p, block, -(index + 1))
			keys = append(keys, k)
		case "comment":
		default:
			c.dispatchOther(fr, p, block)
		}
	}
	c.out.Objects[index].Keys = keys
}

func firstNamed(n *parse.Node) *parse.Node {
	for _, ch := range n.Children {
		if ch.Kind != "comment" {
			return ch
		}
	}
	return nil
}

// entryPropertyName is the decoded name of a property key: an identifier or
// reserved word, a string's value, a number's text.
func entryPropertyName(key *parse.Node) string {
	if key == nil {
		return ""
	}
	if s, ok := entryString(key); ok {
		return s
	}
	return decodeIdentifier(key.Text)
}

// method records an object or class method, accessor or constructor and
// returns its object key (Owner: -(1+object) or 1+class).
func (c *entryCapture) method(fr *entryFrame, p *parse.Node, block, owner int) facts.TSEntryKey {
	k := facts.TSEntryKey{Kind: facts.TSKeyMethod, Span: tspan(p)}
	kind := facts.TSFuncMethod
	switch {
	case hasToken(p, "get"):
		k.Kind, kind = facts.TSKeyGetter, facts.TSFuncGetter
	case hasToken(p, "set"):
		k.Kind, kind = facts.TSKeySetter, facts.TSFuncSetter
	}
	name := p.Fields["name"]
	if name != nil && name.Kind == "computed_property_name" {
		k.Computed = true
		inner := unwrapParens(firstNamed(name))
		if s, ok := literalKey(inner); ok {
			k.Name = s
		} else {
			c.walkChildren(fr, name, block)
			k.Key = c.reducePtr(inner)
			if owner < 0 {
				c.refuseRow(fr, "TSG-224", "computed_property_name", name, block)
			}
		}
	} else {
		k.Name = entryPropertyName(name)
	}
	if owner > 0 && k.Name == "constructor" && !k.Computed && kind == facts.TSFuncMethod {
		kind = facts.TSFuncConstructor
	}
	for _, ch := range p.Children {
		if ch.Kind == "decorator" {
			c.refuse(fr, ch, block)
			c.walkChildren(fr, ch, block)
		}
	}
	k.Func = c.record(p, fr, block, funcUse{use: facts.TSUseMember, name: k.Name}, kind)
	c.out.Funcs[k.Func-1].Owner = owner
	return k
}

// class records a class declaration or expression: its heritage, then
// its members in order (grammar rows TSG-31..TSG-34, TSG-140).
func (c *entryCapture) class(fr *entryFrame, n *parse.Node, block int, u funcUse) {
	index := len(c.out.Classes)
	c.out.Classes = append(c.out.Classes, facts.TSEntryClass{})
	c.classes[n] = index + 1
	cl := facts.TSEntryClass{Name: decodeIdentifier(text(n.Fields["name"])), Func: fr.index + 1, Block: block, Use: u.use, Span: tspan(n)}
	if cl.Name == "" {
		cl.Name = u.name
	}
	if n.Kind != "class" {
		cl.Use = facts.TSUseDeclared
		fr.f.Bindings = append(fr.f.Bindings, facts.TSBinding{Kind: facts.TSBindClass, Names: []string{cl.Name}, Block: block, Scope: block, TDZ: true, Class: index + 1, Span: tspan(n)})
	}
	for _, ch := range n.Children {
		switch ch.Kind {
		case "decorator":
			cl.Decorated = true
			c.refuse(fr, ch, block)
			c.walkChildren(fr, ch, block)
		case "class_heritage":
			for _, h := range ch.Children {
				switch h.Kind {
				case "extends_clause":
					v := h.Fields["value"]
					c.walk(fr, v, block, funcUse{use: facts.TSUseOther}, "")
					cl.Heritage = c.reducePtr(v)
				case "implements_clause", "comment":
				default:
					// The javascript grammar: the expression itself.
					c.walk(fr, h, block, funcUse{use: facts.TSUseOther}, "")
					cl.Heritage = c.reducePtr(h)
				}
			}
		}
	}
	body := n.Fields["body"]
	if body != nil {
		cb := c.block(fr, facts.TSBlockClass, block, body)
		for _, m := range body.Children {
			switch m.Kind {
			case "method_definition":
				k := c.method(fr, m, cb, index+1)
				member := facts.TSEntryMember{Kind: facts.TSMemberMethod, Name: k.Name, Key: k.Key, Static: hasToken(m, "static"), Func: k.Func, Span: tspan(m)}
				switch c.out.Funcs[k.Func-1].Kind {
				case facts.TSFuncGetter:
					member.Kind = facts.TSMemberGetter
				case facts.TSFuncSetter:
					member.Kind = facts.TSMemberSetter
				case facts.TSFuncConstructor:
					member.Kind = facts.TSMemberConstructor
				}
				cl.Members = append(cl.Members, member)
			case "public_field_definition", "field_definition":
				member := facts.TSEntryMember{Kind: facts.TSMemberField, Static: hasToken(m, "static"), Span: tspan(m)}
				name := m.Fields["name"]
				if name == nil {
					name = m.Fields["property"]
				}
				if name != nil && name.Kind == "computed_property_name" {
					inner := unwrapParens(firstNamed(name))
					if s, ok := literalKey(inner); ok {
						member.Name = s
					} else {
						c.walkChildren(fr, name, cb)
						member.Key = c.reducePtr(inner)
					}
				} else {
					member.Name = entryPropertyName(name)
				}
				for _, ch := range m.Children {
					if ch.Kind == "decorator" {
						cl.Decorated = true
						c.refuse(fr, ch, cb)
						c.walkChildren(fr, ch, cb)
					}
				}
				if m.Fields["value"] != nil && !hasToken(m, "declare") {
					member.Func = c.record(m, fr, cb, funcUse{use: facts.TSUseMember, name: member.Name}, facts.TSFuncField)
					c.out.Funcs[member.Func-1].Owner = index + 1
				}
				cl.Members = append(cl.Members, member)
			case "class_static_block":
				f := c.record(m, fr, cb, funcUse{use: facts.TSUseMember}, facts.TSFuncStatic)
				c.out.Funcs[f-1].Owner = index + 1
				cl.Members = append(cl.Members, facts.TSEntryMember{Kind: facts.TSMemberStatic, Static: true, Func: f, Span: tspan(m)})
			case "decorator":
				cl.Decorated = true
				c.refuse(fr, m, cb)
				c.walkChildren(fr, m, cb)
			case "comment":
			default:
				c.dispatchOther(fr, m, cb)
			}
		}
	}
	c.out.Classes[index] = cl
}

// importStatement records an import declaration (or `import x =
// require(..)`) and its bindings (hoisted: initialised before the body
// runs, grammar row TSG-85).
func (c *entryCapture) importStatement(fr *entryFrame, n *parse.Node, block int) {
	if fr.index == 0 {
		c.out.Module = true
	}
	m := facts.TSEntryModule{Kind: facts.TSModImport, TypeOnly: hasToken(n, "type"), Func: fr.index + 1, Block: block, Span: tspan(n)}
	if s, ok := entryString(n.Fields["source"]); ok {
		m.Source = s
	}
	for _, ch := range n.Children {
		switch ch.Kind {
		case "import_clause":
			for _, x := range ch.Children {
				switch x.Kind {
				case "identifier":
					name := decodeIdentifier(x.Text)
					m.Names = append(m.Names, facts.TSEntryName{Name: "default", Local: name})
				case "namespace_import":
					if id := firstNamed(x); id != nil {
						m.Namespace = decodeIdentifier(id.Text)
					}
				case "named_imports":
					for _, s := range x.Children {
						if s.Kind != "import_specifier" {
							continue
						}
						nm := moduleName(s.Fields["name"])
						local := nm
						if a := s.Fields["alias"]; a != nil {
							local = decodeIdentifier(a.Text)
						}
						m.Names = append(m.Names, facts.TSEntryName{Name: nm, Local: local, TypeOnly: hasToken(s, "type")})
					}
				}
			}
		case "import_require_clause":
			m.Kind = facts.TSModImportEquals
			if s, ok := entryString(ch.Fields["source"]); ok {
				m.Source = s
			}
			if id := firstNamed(ch); id != nil && id.Kind == "identifier" {
				name := decodeIdentifier(id.Text)
				m.Names = append(m.Names, facts.TSEntryName{Name: "=", Local: name})
			}
		}
	}
	c.out.Modules = append(c.out.Modules, m)
	mi := len(c.out.Modules)
	var names []string
	for _, nm := range m.Names {
		names = append(names, nm.Local)
	}
	if m.Namespace != "" {
		names = append(names, m.Namespace)
	}
	if len(names) > 0 {
		fr.f.Bindings = append(fr.f.Bindings, facts.TSBinding{Kind: facts.TSBindImport, Names: names, Block: block, Scope: block, Hoisted: true, Import: mi, Span: tspan(n)})
	}
}

// moduleName is an import or export name: an identifier or a string
// export name (`"a-b" as c`).
func moduleName(n *parse.Node) string {
	if n == nil {
		return ""
	}
	if s, ok := entryString(n); ok {
		return s
	}
	return decodeIdentifier(n.Text)
}

// exportStatement records an export declaration and walks what it
// evaluates.
func (c *entryCapture) exportStatement(fr *entryFrame, n *parse.Node, block int) {
	if fr.index == 0 {
		c.out.Module = true
	}
	m := facts.TSEntryModule{Kind: facts.TSModExport, TypeOnly: hasToken(n, "type"), Func: fr.index + 1, Block: block, Span: tspan(n)}
	source, hasSource := entryString(n.Fields["source"])
	if hasSource {
		m.Kind, m.Source = facts.TSModExportFrom, source
		m.Star = hasToken(n, "*")
	}
	isDefault := hasToken(n, "default")
	if hasToken(n, "=") && !isDefault {
		m.Kind = facts.TSModExportAssign
	}
	for _, ch := range n.Children {
		switch {
		case ch == n.Fields["source"]:
		case ch.Kind == "export_clause":
			for _, s := range ch.Children {
				if s.Kind != "export_specifier" {
					continue
				}
				nm := moduleName(s.Fields["name"])
				alias := nm
				if a := s.Fields["alias"]; a != nil {
					alias = moduleName(a)
				}
				m.Names = append(m.Names, facts.TSEntryName{Name: alias, Local: nm, TypeOnly: hasToken(s, "type")})
			}
		case ch.Kind == "namespace_export":
			if id := firstNamed(ch); id != nil {
				m.Namespace = moduleName(id)
			}
		case ch.Kind == "decorator":
			c.refuse(fr, ch, block)
			c.walkChildren(fr, ch, block)
		case ch.Kind == "comment":
		case ch == n.Fields["declaration"]:
			if isDefault {
				m.Kind = facts.TSModExportDefault
			} else {
				m.Kind = facts.TSModExportDecl
			}
			before := len(fr.f.Bindings)
			c.walk(fr, ch, block, funcUse{use: facts.TSUseExported}, "")
			for _, b := range fr.f.Bindings[before:] {
				for _, name := range b.Names {
					m.Names = append(m.Names, facts.TSEntryName{Name: name, Local: name})
				}
			}
			if isDefault {
				m.Value = c.reducePtr(ch)
			}
		default:
			// export default <expression>, export = <expression>.
			if isDefault {
				m.Kind = facts.TSModExportDefault
			}
			c.walk(fr, ch, block, funcUse{use: facts.TSUseExported}, "")
			m.Value = c.reducePtr(ch)
		}
	}
	c.out.Modules = append(c.out.Modules, m)
}

// reduceCall reduces the tree of the call recorded at index (its own
// node is not a reference to itself).
func (c *entryCapture) reduceCall(n *parse.Node, index int) facts.TSExpr {
	saved := c.self
	c.self = n
	e := c.reduce(n)
	c.self = saved
	c.callRef[n] = index + 1
	return e
}

// reducePtr reduces an expression, nil for nil (full depth in full and
// lite records alike, payload version 4).
func (c *entryCapture) reducePtr(n *parse.Node) *facts.TSExpr {
	if n == nil {
		return nil
	}
	e := c.reduce(n)
	return &e
}

// reduce reduces an expression (types erased); the functions, classes and
// objects in it must have been walked.
func (c *entryCapture) reduce(n *parse.Node) facts.TSExpr {
	return c.reduceAt(n, 0)
}

func (c *entryCapture) reduceAt(n *parse.Node, depth int) facts.TSExpr {
	if n == nil {
		return facts.TSExpr{Kind: facts.TSUnknown}
	}
	if ref := c.callRef[n]; ref > 0 && n != c.self {
		return facts.TSExpr{Kind: facts.TSRef, Ref: ref}
	}
	if depth >= c.depth {
		return facts.TSExpr{Kind: facts.TSUnknown}
	}
	sub := func(x *parse.Node) *facts.TSExpr {
		if x == nil {
			return nil
		}
		e := c.reduceAt(x, depth+1)
		return &e
	}
	list := func(xs []*parse.Node) []facts.TSExpr {
		var out []facts.TSExpr
		for _, x := range xs {
			if x.Kind == "comment" || EntryGrammar[x.Kind] == "inert" {
				continue
			}
			out = append(out, c.reduceAt(x, depth+1))
		}
		return out
	}
	args := list
	switch n.Kind {
	case "identifier", "undefined", "shorthand_property_identifier", "shorthand_property_identifier_pattern", "property_identifier", "statement_identifier":
		return facts.TSExpr{Kind: facts.TSIdent, Name: decodeIdentifier(n.Text)}
	case "this":
		return facts.TSExpr{Kind: facts.TSThis}
	case "super":
		return facts.TSExpr{Kind: facts.TSSuper}
	case "member_expression", "nested_identifier":
		return facts.TSExpr{Kind: facts.TSMember, Name: decodeIdentifier(text(n.Fields["property"])), Object: sub(n.Fields["object"]), Optional: optional(n)}
	case "subscript_expression":
		if s, ok := literalKey(n.Fields["index"]); ok {
			return facts.TSExpr{Kind: facts.TSMember, Name: s, Object: sub(n.Fields["object"]), Optional: optional(n)}
		}
		return facts.TSExpr{Kind: facts.TSIndex, Object: sub(n.Fields["object"]), Index: sub(n.Fields["index"]), Optional: optional(n)}
	case "call_expression":
		fn := n.Fields["function"]
		e := facts.TSExpr{Kind: facts.TSCall, Object: sub(fn), Optional: optional(n)}
		if fn != nil && fn.Kind == "import" {
			e = facts.TSExpr{Kind: facts.TSImportCall}
		}
		if a := n.Fields["arguments"]; a != nil {
			if a.Kind == "template_string" {
				// A tagged template (version 7 marks it: Name "`").
				e.Name = "`"
				e.Args = []facts.TSExpr{c.reduceAt(a, depth+1)}
			} else {
				e.Args = args(a.Children)
			}
		}
		return e
	case "new_expression":
		e := facts.TSExpr{Kind: facts.TSNew, Object: sub(n.Fields["constructor"])}
		if a := n.Fields["arguments"]; a != nil {
			e.Args = args(a.Children)
		}
		return e
	case "string":
		s, _ := entryString(n)
		return facts.TSExpr{Kind: facts.TSString, Value: s}
	case "template_string":
		if s, ok := entryString(n); ok {
			return facts.TSExpr{Kind: facts.TSString, Value: s}
		}
		var subs []*parse.Node
		for _, ch := range n.Children {
			if ch.Kind == "template_substitution" {
				if x := firstNamed(ch); x != nil {
					subs = append(subs, x)
				}
			}
		}
		return facts.TSExpr{Kind: facts.TSTemplate, Args: list(subs)}
	case "number":
		return facts.TSExpr{Kind: facts.TSNumber, Value: n.Text}
	case "true", "false":
		return facts.TSExpr{Kind: facts.TSBool, Value: n.Kind}
	case "null":
		return facts.TSExpr{Kind: facts.TSNull}
	case "regex":
		return facts.TSExpr{Kind: facts.TSRegex}
	case "array":
		return facts.TSExpr{Kind: facts.TSArray, Args: list(n.Children)}
	case "object":
		return facts.TSExpr{Kind: facts.TSObject, Obj: c.objects[n]}
	case "function_expression", "generator_function", "arrow_function", "function", "function_declaration", "generator_function_declaration":
		return facts.TSExpr{Kind: facts.TSFunc, Func: c.funcs[n]}
	case "class", "class_declaration", "abstract_class_declaration":
		return facts.TSExpr{Kind: facts.TSClass, Class: c.classes[n]}
	case "unary_expression":
		return facts.TSExpr{Kind: facts.TSUnary, Name: operatorOf(n), Object: sub(n.Fields["argument"])}
	case "binary_expression":
		op := operatorOf(n)
		kind := facts.TSBinary
		if op == "&&" || op == "||" || op == "??" {
			kind = facts.TSLogical
		}
		return facts.TSExpr{Kind: kind, Name: op, Args: list([]*parse.Node{n.Fields["left"], n.Fields["right"]})}
	case "ternary_expression":
		return facts.TSExpr{Kind: facts.TSCond, Args: list([]*parse.Node{n.Fields["condition"], n.Fields["consequence"], n.Fields["alternative"]})}
	case "assignment_expression", "augmented_assignment_expression":
		return facts.TSExpr{Kind: facts.TSAssign, Name: operatorOf(n), Args: list([]*parse.Node{n.Fields["left"], n.Fields["right"]})}
	case "update_expression":
		return facts.TSExpr{Kind: facts.TSUpdate, Name: operatorOf(n), Object: sub(n.Fields["argument"])}
	case "sequence_expression":
		return facts.TSExpr{Kind: facts.TSSequence, Args: list(n.Children)}
	case "spread_element":
		return facts.TSExpr{Kind: facts.TSSpread, Object: sub(firstNamed(n))}
	case "await_expression":
		return facts.TSExpr{Kind: facts.TSAwait, Object: sub(firstNamed(n))}
	case "yield_expression":
		return facts.TSExpr{Kind: facts.TSYield, Object: sub(firstNamed(n))}
	case "parenthesized_expression", "as_expression", "satisfies_expression", "non_null_expression", "type_assertion", "instantiation_expression":
		if x := unwrapParens(n); x != n {
			return c.reduceAt(x, depth)
		}
		return facts.TSExpr{Kind: facts.TSSequence, Args: list(n.Children)}
	case "jsx_element", "jsx_self_closing_element":
		open := n
		if n.Kind == "jsx_element" {
			open = n.Fields["open_tag"]
		}
		e := facts.TSExpr{Kind: facts.TSJSX}
		if open != nil {
			e.Name = text(open.Fields["name"])
		}
		return e
	case "object_pattern":
		var props []facts.TSExpr
		for _, p := range n.Children {
			if p.Kind == "comment" {
				continue
			}
			props = append(props, c.reducePatternProp(p, depth+1))
		}
		return facts.TSExpr{Kind: facts.TSObjectPattern, Args: props}
	case "array_pattern":
		return facts.TSExpr{Kind: facts.TSArrayPattern, Args: list(n.Children)}
	case "rest_pattern":
		return facts.TSExpr{Kind: facts.TSRest, Object: sub(firstNamed(n))}
	case "assignment_pattern", "object_assignment_pattern":
		return facts.TSExpr{Kind: facts.TSDefault, Object: sub(n.Fields["left"]), Args: list([]*parse.Node{n.Fields["right"]})}
	}
	return facts.TSExpr{Kind: facts.TSUnknown, Name: n.Kind}
}

// reducePatternProp reduces one property of an object pattern.
func (c *entryCapture) reducePatternProp(p *parse.Node, depth int) facts.TSExpr {
	switch p.Kind {
	case "shorthand_property_identifier_pattern":
		name := decodeIdentifier(p.Text)
		return facts.TSExpr{Kind: facts.TSPatternProp, Name: name, Object: &facts.TSExpr{Kind: facts.TSIdent, Name: name}}
	case "object_assignment_pattern":
		left := p.Fields["left"]
		if left != nil && left.Kind == "shorthand_property_identifier_pattern" {
			name := decodeIdentifier(left.Text)
			e := facts.TSExpr{Kind: facts.TSPatternProp, Name: name, Object: &facts.TSExpr{Kind: facts.TSIdent, Name: name}}
			if r := p.Fields["right"]; r != nil {
				e.Args = []facts.TSExpr{c.reduceAt(r, depth+1)}
			}
			return e
		}
	case "pair_pattern":
		key := p.Fields["key"]
		e := facts.TSExpr{Kind: facts.TSPatternProp}
		if key != nil && key.Kind == "computed_property_name" {
			inner := unwrapParens(firstNamed(key))
			if s, ok := literalKey(inner); ok {
				e.Name = s
			} else {
				x := c.reduceAt(inner, depth+1)
				e.Index = &x
			}
		} else {
			e.Name = entryPropertyName(key)
		}
		if v := p.Fields["value"]; v != nil {
			x := c.reduceAt(v, depth+1)
			e.Object = &x
		}
		return e
	}
	return c.reduceAt(p, depth)
}

// loopJumps reports a loop body that may leave an iteration early or
// suspend: a break, continue, return, throw, await or yield outside the
// functions and classes it holds.
func loopJumps(n *parse.Node) bool {
	if n == nil {
		return false
	}
	switch n.Kind {
	case "break_statement", "continue_statement", "return_statement", "throw_statement", "await_expression", "yield_expression":
		return true
	case "function_declaration", "function_expression", "arrow_function", "method_definition", "class_declaration", "class",
		"generator_function_declaration", "generator_function":
		return false
	}
	for _, ch := range n.Children {
		if loopJumps(ch) {
			return true
		}
	}
	return false
}

// switchStart returns the index of the clause a switch statement starts
// at when its discriminant and every case test are literals (a string,
// number, true, false or null; ECMA-262 CaseBlockEvaluation with strict
// equality): the first case whose test equals the discriminant, else the
// default clause, else one past the last clause (no clause runs); -1 when
// it is not decided.
func switchStart(value, body *parse.Node) int {
	d, ok := literalValue(value)
	if !ok {
		return -1
	}
	def, n := -1, 0
	match := -1
	for _, cs := range body.Children {
		switch cs.Kind {
		case "switch_case":
			v, ok := literalValue(cs.Fields["value"])
			if !ok {
				return -1
			}
			if match < 0 && v == d {
				match = n
			}
			n++
		case "switch_default":
			def = n
			n++
		}
	}
	switch {
	case match >= 0:
		return match
	case def >= 0:
		return def
	}
	return n
}

// literalValue renders a literal operand of strict equality: a string's
// decoded value, a decimal number's value, true, false or null.
func literalValue(n *parse.Node) (string, bool) {
	n = unwrapParens(n)
	if n == nil {
		return "", false
	}
	switch n.Kind {
	case "true", "false", "null":
		return n.Kind, true
	case "number":
		f, err := strconv.ParseFloat(strings.ReplaceAll(n.Text, "_", ""), 64)
		if err != nil || strings.ContainsAny(n.Text, "xXoObBn") {
			return "", false
		}
		return "n:" + strconv.FormatFloat(f, 'g', -1, 64), true
	case "string":
		if s, ok := entryString(n); ok {
			return "s:" + s, true
		}
	}
	return "", false
}
