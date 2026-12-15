package python

import (
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// The entry point capture of T104 for Python files (facts.PyEntry; grammar
// audit, rows PYG-n). It walks the tree-sitter
// tree the indexer already parses kind by kind as the audit classifies the
// kinds (entryDispatch): every read kind has a capture path, every refused
// kind leaves a refusal marker with its row id, inert kinds are skipped by
// rule and a kind outside the audit goes to the refuse handler. It
// records syntax only; the claim pass decides which value is a library
// object and what a call does. Identifiers are NFKC-normalised as the
// reference Python stores them (ADR 0069).

// Handlers of entryDispatch.
const (
	entryRead   = "read"
	entryRefuse = "refuse"
	entrySkip   = "skip"
)

// entryCases are the read kinds the walker handles by a case of its own
// (every read kind of the audit: TestEntryDispatchPy).
var entryCases = map[string]bool{}

func init() {
	for _, k := range strings.Fields(`module block expression_statement assignment augmented_assignment
		named_expression function_definition decorated_definition decorator class_definition lambda
		lambda_parameters parameters default_parameter typed_parameter typed_default_parameter keyword_separator
		positional_separator list_splat_pattern dictionary_splat_pattern if_statement elif_clause else_clause
		for_statement while_statement try_statement except_clause finally_clause with_statement with_clause
		with_item match_statement case_clause case_pattern as_pattern as_pattern_target class_pattern
		complex_pattern dict_pattern keyword_pattern list_pattern splat_pattern union_pattern tuple_pattern
		pattern_list return_statement raise_statement assert_statement break_statement continue_statement
		delete_statement global_statement nonlocal_statement import_statement import_from_statement
		future_import_statement aliased_import dotted_name relative_import import_prefix wildcard_import
		type_alias_statement type_parameter type generic_type union_type member_type constrained_type splat_type
		identifier attribute subscript slice call argument_list keyword_argument list_splat dictionary_splat
		parenthesized_list_splat generator_expression list_comprehension set_comprehension
		dictionary_comprehension for_in_clause if_clause list tuple set dictionary pair expression_list
		parenthesized_expression boolean_operator not_operator comparison_operator binary_operator
		unary_operator conditional_expression await yield string concatenated_string string_start
		string_content escape_sequence escape_interpolation interpolation format_specifier format_expression
		integer float true false none ellipsis`) {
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

// entryExits are the callables the runtime audit classes as exiting
// (the T104 Python runtime audit, class exits), by the module and
// name a call writes; a call of the bare name (`from os import _exit`) is
// recorded too: the link pass decides whether a name is the runtime's.
var entryExits = map[string]bool{
	"exit": true, "quit": true, "sys.exit": true, "os._exit": true, "os.abort": true, "os.execl": true, "os.execle": true,
	"os.execlp": true, "os.execlpe": true, "os.execv": true, "os.execve": true, "os.execvp": true, "os.execvpe": true,
	"os.kill": true, "os.killpg": true, "signal.default_int_handler": true, "signal.pthread_kill": true,
	"signal.raise_signal": true,
}

// entryRefusedCalls are the callee chains of the grammar audit's dynamic
// refuse rows, by name as written (the link pass resolves the name: a
// repository function of the same name is no refusal).
var entryRefusedCalls = map[string]string{
	"globals": "PYG-308", "vars": "PYG-308", "locals": "PYG-308",
	"__import__": "PYG-309", "importlib.import_module": "PYG-309", "import_module": "PYG-309",
	"importlib.reload": "PYG-309", "pkgutil.resolve_name": "PYG-309", "resolve_name": "PYG-309",
	"pkgutil.iter_modules": "PYG-309", "iter_modules": "PYG-309", "pkgutil.walk_packages": "PYG-309",
	"walk_packages": "PYG-309", "runpy.run_module": "PYG-309", "runpy.run_path": "PYG-309",
	"run_module": "PYG-309", "run_path": "PYG-309",
	"gc.get_objects": "PYG-310", "gc.get_referrers": "PYG-310", "gc.get_referents": "PYG-310",
	"get_referrers": "PYG-310", "get_referents": "PYG-310", "sys._getframe": "PYG-310", "_getframe": "PYG-310",
	"inspect.currentframe": "PYG-310", "currentframe": "PYG-310", "inspect.stack": "PYG-310",
	"types.new_class": "PYG-320", "new_class": "PYG-320",
	"compile": "PYG-306",
}

// entryNamespaceAttrs are the attribute names that reach a namespace
// (grammar row PYG-308): a module's or object's `__dict__`, a frame's
// globals and locals.
var entryNamespaceAttrs = map[string]bool{"__dict__": true, "f_globals": true, "f_locals": true}

// pep723 matches the opening line of a PEP 723 inline script metadata
// block.
var pep723 = regexp.MustCompile(`^# /// script\s*$`)

// EntryGate reports the admitted libraries a file's imports name and its
// script gates, read from the syntax tree only: the import gate (any
// import statement, also inside a function or a try, a relative or
// absolute from import whose module path or imported name is a library's
// name, and a literal `__import__` or `importlib.import_module`), the
// `__main__.py` file name, a `__name__ == "__main__"` or `!=` test in the
// module body outside functions and classes, and a PEP 723 block.
func EntryGate(file string, root *parse.Node) (libraries []string, main, guard, script bool) {
	if root == nil {
		return nil, false, false, false
	}
	main = path.Base(file) == "__main__.py"
	seen := map[string]bool{}
	add := func(lib string) {
		if lib != "" && !seen[lib] {
			seen[lib] = true
			libraries = append(libraries, lib)
		}
	}
	addName := func(name string) {
		for _, lib := range facts.PyEntryLibraries {
			if name == lib {
				add(lib)
			}
		}
	}
	for _, ch := range root.Children {
		if ch.Kind == "comment" && pep723.MatchString(strings.TrimRight(ch.Text, "\r")) {
			script = true
		}
	}
	var walk func(n *parse.Node, top bool)
	walk = func(n *parse.Node, top bool) {
		switch n.Kind {
		case "import_statement":
			for _, ch := range n.Children {
				switch ch.Kind {
				case "dotted_name":
					add(facts.PyEntryLibrary(moduleName(ch)))
				case "aliased_import":
					add(facts.PyEntryLibrary(moduleName(ch.Fields["name"])))
				}
			}
		case "import_from_statement":
			mod := n.Fields["module_name"]
			if mod != nil && mod.Kind == "dotted_name" {
				add(facts.PyEntryLibrary(moduleName(mod)))
			} else if mod != nil {
				for _, part := range strings.Split(strings.TrimLeft(moduleName(mod), "."), ".") {
					addName(part)
				}
			}
			for _, ch := range n.Children {
				if ch == mod {
					continue
				}
				switch ch.Kind {
				case "dotted_name":
					addName(moduleName(ch))
				case "aliased_import":
					addName(moduleName(ch.Fields["name"]))
				}
			}
		case "call":
			switch entryChainName(n.Fields["function"]) {
			case "__import__", "importlib.import_module", "import_module":
				if args := n.Fields["arguments"]; args != nil && args.Kind == "argument_list" {
					if kids := nonComments(args.Children); len(kids) > 0 {
						if s, ok := entryString(kids[0]); ok {
							add(facts.PyEntryLibrary(s))
						}
					}
				}
			}
		case "comparison_operator":
			if top && mainTest(n) {
				guard = true
			}
		case "function_definition", "class_definition", "lambda":
			top = false
		}
		if EntryGrammar[n.Kind] == "inert" {
			return
		}
		for _, ch := range n.Children {
			walk(ch, top)
		}
	}
	walk(root, true)
	sort.Strings(libraries)
	return libraries, main, guard, script
}

// mainTest reports `__name__ == "__main__"` or `__name__ != "__main__"`
// (a program's code then sits in the else branch) in either operand order.
func mainTest(n *parse.Node) bool {
	kids := nonComments(n.Children)
	if len(kids) != 2 || len(n.Tokens) != 1 || n.Tokens[0] != "==" && n.Tokens[0] != "!=" {
		return false
	}
	a, b := unwrapParens(kids[0]), unwrapParens(kids[1])
	isName := func(x *parse.Node) bool {
		return x != nil && x.Kind == "identifier" && identifier(x.Text) == "__name__"
	}
	isMain := func(x *parse.Node) bool { s, ok := entryString(x); return ok && s == "__main__" }
	return isName(a) && isMain(b) || isMain(a) && isName(b)
}

// membershipTest reports a comparison `a in b` or `a not in b`.
func membershipTest(n *parse.Node) bool {
	switch strings.Join(n.Tokens, " ") {
	case "in", "not in":
		return true
	}
	return false
}

// entryString decodes a plain string literal (also a concatenation of
// plain ones); f-strings, t-strings and bytes are not plain literals.
func entryString(n *parse.Node) (string, bool) {
	n = unwrapParens(n)
	if n == nil {
		return "", false
	}
	switch n.Kind {
	case "string":
		if p := stringPrefix(n); strings.ContainsAny(p, "fFtTbB") {
			return "", false
		}
		return literal(n)
	case "concatenated_string":
		var b strings.Builder
		for _, ch := range nonComments(n.Children) {
			s, ok := entryString(ch)
			if !ok {
				return "", false
			}
			b.WriteString(s)
		}
		return b.String(), true
	}
	return "", false
}

// stringPrefix is the prefix of a string node (the text of its
// string_start before the quote).
func stringPrefix(n *parse.Node) string {
	for _, ch := range n.Children {
		if ch.Kind == "string_start" {
			return strings.TrimRight(ch.Text, `"'`)
		}
	}
	return ""
}

// entryCapture holds the state of one file's capture.
type entryCapture struct {
	source []byte
	out    *facts.PyEntry
	lite   bool
	depth  int
	// funcs and classes map a lambda or class node to 1 + its index.
	funcs   map[*parse.Node]int
	classes map[*parse.Node]int
	// comps maps a comprehension node to 1 + its block index.
	comps map[*parse.Node]int
	// stmt and awaited are the call nodes that are an expression
	// statement of their own or directly awaited.
	stmt, awaited map[*parse.Node]bool
	// callRef maps a recorded call node to 1 + its index in its record's
	// Calls; self is the call whose own tree is being reduced.
	callRef map[*parse.Node]int
	self    *parse.Node
	// membership is the right operand of the membership test being
	// walked (`x in sys.modules` reaches nothing: no PYG-308 marker).
	membership *parse.Node
}

// pspan is the compact span of a node.
func pspan(n *parse.Node) facts.PySpan { return facts.PySpanOf(facts.Span(n)) }

// entryFrame is the state of one record while its body is walked.
type entryFrame struct {
	index int
	f     *facts.PyEntryFunc
	// class is 1 + the class index of a class body record.
	class int
}

// funcUse is how a lambda or class is used where it is written.
type funcUse struct {
	use     string
	call    int
	arg     int
	keyword string
	name    string
}

// CaptureEntry captures a file's entry point syntax (facts.PyEntry): in
// full for a file that passes a gate (EntryGate), as a lite record for
// every other file; nil for a lite file with nothing to keep (no
// function, class, binding, call, store, raise, import or refusal).
func CaptureEntry(file string, source []byte, root *parse.Node) *facts.PyEntry {
	if root == nil {
		return nil
	}
	libraries, main, guard, script := EntryGate(file, root)
	out := &facts.PyEntry{Libraries: libraries, Main: main, Guard: guard, Script: script}
	switch {
	case len(libraries) > 0:
		out.Gate = facts.PyGateImport
	case main:
		out.Gate = facts.PyGateMain
	case guard:
		out.Gate = facts.PyGateGuard
	case script:
		out.Gate = facts.PyGateScript
	default:
		out.Lite = true
	}
	c := &entryCapture{source: source, out: out, lite: out.Lite, depth: facts.PyMaxDepth,
		funcs: map[*parse.Node]int{}, classes: map[*parse.Node]int{}, comps: map[*parse.Node]int{},
		stmt: map[*parse.Node]bool{}, awaited: map[*parse.Node]bool{}, callRef: map[*parse.Node]int{}}
	c.moduleRecord(root)
	out.All = entryAll(root)
	out.Intern()
	if c.lite {
		m := &out.Funcs[0]
		if len(out.Funcs) == 1 && len(out.Imports) == 0 && len(m.Bindings) == 0 && len(m.Calls) == 0 && len(m.Stores) == 0 && len(m.Raises) == 0 && len(out.Refusals) == 0 && len(out.Classes) == 0 && out.All == nil {
			return nil
		}
	}
	return out
}

// newRecord appends a record and returns its frame.
func (c *entryCapture) newRecord(n *parse.Node, parent *entryFrame, block int, u funcUse, kind string) *entryFrame {
	index := len(c.out.Funcs)
	f := facts.PyEntryFunc{Kind: kind, Name: u.name, Use: u.use, Call: u.call, Arg: u.arg, Keyword: u.keyword, Span: pspan(n),
		Blocks: []facts.PyBlock{{Kind: facts.PyBlockBody}}, BlockSpans: []facts.PySpan{pspan(n)}}
	if parent != nil {
		f.Parent, f.Block = parent.index+1, block
	}
	c.out.Funcs = append(c.out.Funcs, f)
	return &entryFrame{index: index}
}

// commit stores a record's frame back into the list.
func (c *entryCapture) commit(fr *entryFrame, f *facts.PyEntryFunc) {
	if len(f.Flow) == 0 {
		f.Flow = entryFlow(nil)
	}
	c.out.Funcs[fr.index] = *f
}

// moduleRecord captures the module body.
func (c *entryCapture) moduleRecord(root *parse.Node) {
	fr := c.newRecord(root, nil, 0, funcUse{}, facts.PyFuncModule)
	f := c.out.Funcs[fr.index]
	fr.f = &f
	c.statements(fr, root.Children, 0)
	f.Flow = entryFlow(root.Children)
	c.commit(fr, &f)
}

// block opens a block of kind inside parent; n is the syntax it spans.
func (c *entryCapture) block(fr *entryFrame, kind string, parent int, n *parse.Node) int {
	fr.f.Blocks = append(fr.f.Blocks, facts.PyBlock{Kind: kind, Parent: parent})
	fr.f.BlockSpans = append(fr.f.BlockSpans, pspan(n))
	return len(fr.f.Blocks) - 1
}

// statements walks the statements of a block (Python blocks are no
// scopes: their bindings are the record's).
func (c *entryCapture) statements(fr *entryFrame, list []*parse.Node, block int) {
	for _, st := range list {
		c.walk(fr, st, block, funcUse{use: facts.PyUseOther}, "")
	}
}

// walkBody walks a statement body node (a block, or a simple statement
// list on the same line).
func (c *entryCapture) walkBody(fr *entryFrame, n *parse.Node, block int) {
	if n == nil {
		return
	}
	if n.Kind == "block" {
		c.statements(fr, n.Children, block)
		return
	}
	c.walk(fr, n, block, funcUse{use: facts.PyUseOther}, "")
}

// refuse records a refusal marker for a refused kind, a parse error or a
// kind outside the audit (row "unlisted" when no row names it).
func (c *entryCapture) refuse(fr *entryFrame, n *parse.Node, block int) {
	row := EntryRefuseRows[n.Kind]
	if row == "" {
		row = "unlisted"
	}
	c.out.Refusals = append(c.out.Refusals, facts.PyEntryRefusal{Row: row, Kind: n.Kind, Func: fr.index + 1, Block: block, Span: pspan(n)})
}

// refuseRow records a refusal marker of a field row of the audit.
func (c *entryCapture) refuseRow(fr *entryFrame, row, kind string, n *parse.Node, block int) {
	c.out.Refusals = append(c.out.Refusals, facts.PyEntryRefusal{Row: row, Kind: kind, Func: fr.index + 1, Block: block, Span: pspan(n)})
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

func (c *entryCapture) walkChildren(fr *entryFrame, n *parse.Node, block int) {
	for _, ch := range n.Children {
		c.walk(fr, ch, block, funcUse{use: facts.PyUseOther}, "")
	}
}

// use records a value occurrence of a name.
func (c *entryCapture) use(fr *entryFrame, n *parse.Node, name string, p []string, ctx string, block int) {
	if name == "" {
		return
	}
	fr.f.Uses = append(fr.f.Uses, facts.PyEntryUse{Name: name, Path: p, Ctx: ctx, Block: block, Span: pspan(n)})
}

// decided reports a condition that is a literal deciding it: True, False,
// None, `...`, a number, a plain string, an empty or non-empty display of
// literals, `not` of one (grammar rows PYG-119..PYG-127, PYG-296); names
// (also `__debug__` and TYPE_CHECKING) are decided by the link pass.
func decided(n *parse.Node) (truthy, ok bool) {
	n = unwrapParens(n)
	if n == nil {
		return false, false
	}
	switch n.Kind {
	case "true", "ellipsis":
		return true, true
	case "false", "none":
		return false, true
	case "integer", "float":
		t := strings.ToLower(strings.ReplaceAll(n.Text, "_", ""))
		if strings.HasSuffix(t, "j") {
			t = strings.TrimSuffix(t, "j")
		}
		for _, p := range []string{"0x", "0o", "0b"} {
			t = strings.TrimPrefix(t, p)
		}
		mantissa := strings.Split(t, "e")[0]
		return strings.Trim(mantissa, "0.") != "", true
	case "string", "concatenated_string":
		if s, ok := entryString(n); ok {
			return s != "", true
		}
	case "list", "tuple", "set", "dictionary":
		// A display is truthy exactly when it has an element; an empty
		// one is falsy. Its elements are evaluated either way.
		return len(nonComments(n.Children)) > 0, true
	case "not_operator":
		if v, ok := decided(n.Fields["argument"]); ok {
			return !v, true
		}
	}
	return false, false
}

// unwrapParens strips parentheses that only group.
func unwrapParens(n *parse.Node) *parse.Node {
	for n != nil && n.Kind == "parenthesized_expression" {
		kids := nonComments(n.Children)
		if len(kids) != 1 {
			return n
		}
		n = kids[0]
	}
	return n
}

func nonComments(list []*parse.Node) []*parse.Node {
	var out []*parse.Node
	for _, n := range list {
		if n.Kind != "comment" && n.Kind != "line_continuation" {
			out = append(out, n)
		}
	}
	return out
}

// operatorOf is the first operator token of a node.
func operatorOf(n *parse.Node) string {
	for _, t := range n.Tokens {
		if t != "(" && t != ")" {
			return t
		}
	}
	return ""
}

// walk visits one node of a record's body: u is how its value is used
// (for a lambda written there), ctx the occurrence context of a name in it.
func (c *entryCapture) walk(fr *entryFrame, n *parse.Node, block int, u funcUse, ctx string) {
	if n == nil {
		return
	}
	switch n.Kind {
	case "comment", "line_continuation":
		return
	case "block", "module":
		c.statements(fr, n.Children, block)
		return
	case "expression_statement":
		kids := nonComments(n.Children)
		for _, ch := range kids {
			if x := unwrapParens(ch); x != nil && x.Kind == "call" && len(kids) == 1 {
				c.stmt[x] = true
			}
			c.walk(fr, ch, block, funcUse{use: facts.PyUseDiscarded}, "")
		}
		return
	case "assignment":
		c.assignment(fr, n, block)
		return
	case "augmented_assignment":
		c.augmented(fr, n, block)
		return
	case "named_expression":
		name := identifier(text(n.Fields["name"]))
		c.walk(fr, n.Fields["value"], block, funcUse{use: facts.PyUseStored, name: name}, "")
		c.use(fr, n.Fields["name"], name, nil, facts.PyCtxTarget, block)
		fr.f.Bindings = append(fr.f.Bindings, facts.PyBinding{Kind: facts.PyBindWalrus, Names: []string{name}, Op: ":=", Value: c.reducePtr(n.Fields["value"]), Block: block, Span: pspan(n)})
		return
	case "function_definition":
		c.function(fr, n, nil, block)
		return
	case "class_definition":
		c.class(fr, n, nil, block)
		return
	case "decorated_definition":
		var decorators []*parse.Node
		for _, ch := range n.Children {
			if ch.Kind == "decorator" {
				decorators = append(decorators, ch)
			}
		}
		def := n.Fields["definition"]
		switch {
		case def != nil && def.Kind == "function_definition":
			c.function(fr, def, decorators, block)
		case def != nil && def.Kind == "class_definition":
			c.class(fr, def, decorators, block)
		default:
			c.decorators(fr, decorators, block)
			c.dispatchOther(fr, def, block)
		}
		return
	case "decorator":
		c.decorators(fr, []*parse.Node{n}, block)
		return
	case "lambda":
		c.lambda(fr, n, block, u)
		return
	case "if_statement":
		var rest []*parse.Node
		for _, ch := range n.Children {
			if ch.Kind == "elif_clause" || ch.Kind == "else_clause" {
				rest = append(rest, ch)
			}
		}
		c.ifChain(fr, n, n.Fields["condition"], n.Fields["consequence"], rest, block)
		return
	case "for_statement":
		c.forStatement(fr, n, block)
		return
	case "while_statement":
		cond := n.Fields["condition"]
		b := c.block(fr, facts.PyBlockLoop, block, n)
		fr.f.Blocks[b].Cond = c.reducePtr(cond)
		c.walk(fr, cond, b, funcUse{use: facts.PyUseOther}, "")
		truthy, ok := decided(cond)
		body := n.Fields["body"]
		if ok && !truthy {
			c.walkBody(fr, body, c.block(fr, facts.PyBlockNever, b, body))
		} else if body != nil {
			c.walkBody(fr, body, b)
		}
		if alt := n.Fields["alternative"]; alt != nil {
			kind := facts.PyBlockLoopElse
			if ok && truthy {
				// `while True:` ends only by break, which skips the else.
				kind = facts.PyBlockNever
			}
			c.walkBody(fr, alt.Fields["body"], c.block(fr, kind, block, alt))
		}
		return
	case "try_statement":
		c.tryStatement(fr, n, block)
		return
	case "with_statement":
		c.withStatement(fr, n, block)
		return
	case "match_statement":
		c.matchStatement(fr, n, block)
		return
	case "return_statement":
		value := firstNamed(n)
		c.walk(fr, value, block, funcUse{use: facts.PyUseReturned}, "")
		fr.f.Returns = append(fr.f.Returns, facts.PyEntryValue{Value: c.reducePtr(value), Block: block, Span: pspan(n)})
		return
	case "raise_statement":
		var value *parse.Node
		cause := n.Fields["cause"]
		for _, ch := range nonComments(n.Children) {
			if ch != cause {
				value = ch
				break
			}
		}
		c.walk(fr, value, block, funcUse{use: facts.PyUseOther}, "")
		c.walk(fr, cause, block, funcUse{use: facts.PyUseOther}, "")
		fr.f.Raises = append(fr.f.Raises, facts.PyEntryRaise{Kind: facts.PyRaise, Value: c.reducePtr(value), Cause: c.reducePtr(cause), Block: block, Span: pspan(n)})
		return
	case "assert_statement":
		kids := nonComments(n.Children)
		if len(kids) > 0 {
			c.walk(fr, kids[0], block, funcUse{use: facts.PyUseOther}, "")
			fr.f.Raises = append(fr.f.Raises, facts.PyEntryRaise{Kind: facts.PyAssert, Value: c.reducePtr(kids[0]), Block: block, Span: pspan(n)})
		}
		for _, m := range kids[min(1, len(kids)):] {
			c.walk(fr, m, c.block(fr, facts.PyBlockAssert, block, m), funcUse{use: facts.PyUseOther}, "")
		}
		return
	case "break_statement", "continue_statement", "pass_statement":
		return
	case "delete_statement":
		for _, t := range nonComments(n.Children) {
			if t.Kind == "expression_list" {
				for _, x := range nonComments(t.Children) {
					c.deleteTarget(fr, n, x, block)
				}
				continue
			}
			c.deleteTarget(fr, n, t, block)
		}
		return
	case "global_statement", "nonlocal_statement":
		kind := facts.PyBindGlobal
		if n.Kind == "nonlocal_statement" {
			kind = facts.PyBindNonlocal
		}
		var names []string
		for _, ch := range n.Children {
			if ch.Kind == "identifier" {
				names = append(names, identifier(ch.Text))
			}
		}
		fr.f.Bindings = append(fr.f.Bindings, facts.PyBinding{Kind: kind, Names: names, Block: block, Span: pspan(n)})
		return
	case "import_statement", "import_from_statement", "future_import_statement":
		c.importStatement(fr, n, block)
		return
	case "type_alias_statement":
		left, right := n.Fields["left"], n.Fields["right"]
		b := c.block(fr, facts.PyBlockAnnotation, block, n)
		name := ""
		if left != nil {
			if id := typeHead(left); id != nil {
				name = identifier(id.Text)
			}
			c.typeParams(fr, left, b)
		}
		c.walk(fr, right, b, funcUse{use: facts.PyUseOther}, "")
		fr.f.Bindings = append(fr.f.Bindings, facts.PyBinding{Kind: facts.PyBindTypeAlias, Names: []string{name}, Value: c.reducePtr(right), Block: block, Span: pspan(n)})
		return
	case "identifier":
		c.use(fr, n, identifier(n.Text), nil, ctx, block)
		return
	case "attribute", "subscript", "call":
		c.chain(fr, n, block, u, ctx)
		return
	case "await":
		fr.f.Suspends = append(fr.f.Suspends, facts.PyEntrySuspend{Kind: facts.PySuspendAwait, Block: block, Span: pspan(n)})
		for _, ch := range n.Children {
			if x := unwrapParens(ch); x != nil && x.Kind == "call" {
				c.awaited[x] = true
			}
			c.walk(fr, ch, block, funcUse{use: facts.PyUseOther}, "")
		}
		return
	case "yield":
		kind := facts.PySuspendYield
		if hasToken(n, "from") {
			kind = facts.PySuspendYieldFrom
		}
		if fr.f.Kind == facts.PyFuncFunction || fr.f.Kind == facts.PyFuncLambda {
			fr.f.Generator = true
		}
		fr.f.Suspends = append(fr.f.Suspends, facts.PyEntrySuspend{Kind: kind, Block: block, Span: pspan(n)})
		c.walkChildren(fr, n, block)
		return
	case "boolean_operator":
		left, right := n.Fields["left"], n.Fields["right"]
		c.walk(fr, left, block, funcUse{use: facts.PyUseOther}, "")
		op := operatorOf(n)
		kind := facts.PyBlockAnd
		if op == "or" {
			kind = facts.PyBlockOr
		}
		if truthy, ok := decided(left); ok && (op == "and" && !truthy || op == "or" && truthy) {
			kind = facts.PyBlockNever
		}
		c.walk(fr, right, c.block(fr, kind, block, right), u, "")
		return
	case "conditional_expression":
		kids := nonComments(n.Children)
		if len(kids) != 3 {
			c.walkChildren(fr, n, block)
			return
		}
		cons, cond, alt := kids[0], kids[1], kids[2]
		c.walk(fr, cond, block, funcUse{use: facts.PyUseOther}, "")
		thenKind, elseKind := facts.PyBlockThen, facts.PyBlockElse
		if truthy, ok := decided(cond); ok && truthy {
			elseKind = facts.PyBlockNever
		} else if ok {
			thenKind = facts.PyBlockNever
		}
		c.walk(fr, cons, c.block(fr, thenKind, block, cons), u, "")
		c.walk(fr, alt, c.block(fr, elseKind, block, alt), u, "")
		return
	case "comparison_operator":
		kids := nonComments(n.Children)
		compare := len(n.Tokens) == 1 && (n.Tokens[0] == "==" || n.Tokens[0] == "!=" || n.Tokens[0] == "is")
		ctxOf := func() string {
			if compare {
				return facts.PyCtxCompare
			}
			return ""
		}
		for i, ch := range kids {
			if i == 2 {
				// The operands after the first comparison of a chain run
				// only when it holds (PYG-257).
				rest := c.block(fr, facts.PyBlockChain, block, ch)
				for _, x := range kids[2:] {
					c.walk(fr, x, rest, funcUse{use: facts.PyUseOther}, "")
				}
				break
			}
			if i == 1 && len(kids) == 2 && membershipTest(n) {
				// `x in sys.modules`: the right operand of a membership
				// test yields a bool only (the reach row of PYG-308).
				c.membership = unwrapParens(ch)
			}
			c.walk(fr, ch, block, funcUse{use: facts.PyUseOther}, ctxOf())
			c.membership = nil
		}
		return
	case "not_operator", "binary_operator", "unary_operator", "slice", "concatenated_string", "format_specifier",
		"keyword_separator", "positional_separator", "argument_list", "expression_list", "pattern_list", "tuple_pattern",
		"list_pattern", "else_clause", "elif_clause", "finally_clause", "with_clause", "if_clause", "case_pattern",
		"as_pattern_target", "type", "generic_type", "union_type", "member_type", "constrained_type", "splat_type",
		"type_parameter", "class_pattern", "complex_pattern", "dict_pattern", "keyword_pattern", "splat_pattern",
		"union_pattern", "parameters", "lambda_parameters":
		c.walkChildren(fr, n, block)
		return
	case "list", "tuple", "set", "pair", "dictionary":
		for _, ch := range n.Children {
			c.walk(fr, ch, block, funcUse{use: facts.PyUseStored}, "")
		}
		return
	case "parenthesized_expression":
		for _, ch := range n.Children {
			c.walk(fr, ch, block, u, ctx)
		}
		return
	case "list_splat", "dictionary_splat", "parenthesized_list_splat", "list_splat_pattern", "dictionary_splat_pattern":
		for _, ch := range n.Children {
			c.walk(fr, ch, block, funcUse{use: facts.PyUseOther}, facts.PyCtxSplat)
		}
		return
	case "keyword_argument":
		c.walk(fr, n.Fields["value"], block, funcUse{use: facts.PyUseArgument, keyword: identifier(text(n.Fields["name"]))}, facts.PyCtxArg)
		return
	case "list_comprehension", "set_comprehension", "dictionary_comprehension", "generator_expression":
		c.comprehension(fr, n, block)
		return
	case "for_in_clause", "with_item", "except_clause", "case_clause", "default_parameter", "typed_parameter", "typed_default_parameter", "as_pattern":
		// Read by their parents; met elsewhere (a recovered tree) they
		// are walked for the names they hold.
		c.walkChildren(fr, n, block)
		return
	case "string":
		c.walkChildren(fr, n, block)
		return
	case "interpolation", "format_expression":
		for _, ch := range n.Children {
			if ch.Kind == "type_conversion" {
				continue
			}
			c.walk(fr, ch, block, funcUse{use: facts.PyUseOther}, "")
		}
		return
	case "dotted_name":
		// A value pattern (`case Color.RED`) or a recovered module path:
		// a read of its first name through the rest.
		ids := nonComments(n.Children)
		if len(ids) > 0 {
			var p []string
			for _, id := range ids[1:] {
				p = append(p, identifier(id.Text))
			}
			c.use(fr, n, identifier(ids[0].Text), p, ctx, block)
		}
		return
	case "string_start", "string_content", "escape_sequence", "escape_interpolation", "integer", "float", "true", "false",
		"none", "ellipsis", "aliased_import", "relative_import", "import_prefix", "wildcard_import":
		return
	case "print_statement", "exec_statement", "chevron", "ERROR":
		c.refuse(fr, n, block)
		c.walkChildren(fr, n, block)
		return
	}
	c.dispatchOther(fr, n, block)
}

// typeHead is the name a type alias statement binds (the identifier of
// its left type, before any type parameters).
func typeHead(n *parse.Node) *parse.Node {
	for x := n; x != nil; {
		switch x.Kind {
		case "identifier":
			return x
		case "type", "generic_type":
			x = firstNamed(x)
		default:
			return nil
		}
	}
	return nil
}

// typeParams binds the PEP 695 type parameters of a generic type head (a
// type alias's left side) in the annotation block b.
func (c *entryCapture) typeParams(fr *entryFrame, head *parse.Node, b int) {
	var walk func(n *parse.Node)
	walk = func(n *parse.Node) {
		if n == nil {
			return
		}
		switch n.Kind {
		case "type_parameter":
			c.typeParameterList(fr, n, b)
			return
		case "type", "generic_type":
			for _, ch := range n.Children {
				walk(ch)
			}
		}
	}
	walk(head)
}

// typeParameterList binds the names of a `[T, *Ts, **P, U: int]` list and
// walks bounds and defaults (lazily evaluated, PYG-272) in block b.
func (c *entryCapture) typeParameterList(fr *entryFrame, n *parse.Node, b int) []string {
	var names []string
	for _, p := range nonComments(n.Children) {
		x := p
		if x.Kind == "type" {
			x = firstNamed(x)
		}
		if x == nil {
			continue
		}
		var name *parse.Node
		switch x.Kind {
		case "identifier":
			name = x
		case "constrained_type":
			kids := nonComments(x.Children)
			if len(kids) > 0 {
				name = typeHead(kids[0])
			}
			for _, k := range kids[min(1, len(kids)):] {
				c.walk(fr, k, b, funcUse{use: facts.PyUseOther}, "")
			}
		case "splat_type":
			name = firstNamed(x)
		default:
			c.walk(fr, x, b, funcUse{use: facts.PyUseOther}, "")
		}
		if name != nil && name.Kind == "identifier" {
			names = append(names, identifier(name.Text))
		}
	}
	if len(names) > 0 {
		fr.f.Bindings = append(fr.f.Bindings, facts.PyBinding{Kind: facts.PyBindTypeParam, Names: names, Block: b, Scope: b, Span: pspan(n)})
	}
	return names
}

// ifChain walks an if statement or an elif: the condition in an if block,
// the consequence in a then block, the elif and else clauses in an else
// block (an elif is an if inside it). A literal condition decides.
func (c *entryCapture) ifChain(fr *entryFrame, n, cond, cons *parse.Node, rest []*parse.Node, block int) {
	b := c.block(fr, facts.PyBlockIf, block, n)
	fr.f.Blocks[b].Cond = c.reducePtr(cond)
	c.walk(fr, cond, b, funcUse{use: facts.PyUseOther}, "")
	thenKind, elseKind := facts.PyBlockThen, facts.PyBlockElse
	if truthy, ok := decided(cond); ok && truthy {
		elseKind = facts.PyBlockNever
	} else if ok {
		thenKind = facts.PyBlockNever
	}
	if cons != nil {
		c.walkBody(fr, cons, c.block(fr, thenKind, b, cons))
	}
	if len(rest) == 0 {
		return
	}
	first := rest[0]
	e := c.block(fr, elseKind, b, first)
	if len(rest) > 1 {
		// The span of the else part runs to the end of the statement.
		last := pspan(rest[len(rest)-1])
		fr.f.BlockSpans[e][2], fr.f.BlockSpans[e][3] = last[2], last[3]
	}
	switch first.Kind {
	case "elif_clause":
		c.ifChain(fr, first, first.Fields["condition"], first.Fields["consequence"], rest[1:], e)
	case "else_clause":
		c.walkBody(fr, first.Fields["body"], e)
	default:
		c.dispatchOther(fr, first, e)
	}
}

// forStatement walks a for statement: the iterable in the enclosing block
// (evaluated once), the target and body in a loop block, the else clause
// in a loop_else block.
func (c *entryCapture) forStatement(fr *entryFrame, n *parse.Node, block int) {
	c.walk(fr, n.Fields["right"], block, funcUse{use: facts.PyUseOther}, "")
	b := c.block(fr, facts.PyBlockLoop, block, n)
	if hasToken(n, "async") {
		fr.f.Blocks[b].Async = true
		fr.f.Suspends = append(fr.f.Suspends, facts.PyEntrySuspend{Kind: facts.PySuspendAsyncFor, Block: b, Span: pspan(n)})
	}
	c.target(fr, n, n.Fields["left"], "=", nil, b, facts.PyBindFor, 0)
	c.walkBody(fr, n.Fields["body"], b)
	if alt := n.Fields["alternative"]; alt != nil {
		c.walkBody(fr, alt.Fields["body"], c.block(fr, facts.PyBlockLoopElse, block, alt))
	}
}

// tryStatement walks a try statement's body, handlers (type in an
// except_type block, the alias bound in the handler), else and finally.
func (c *entryCapture) tryStatement(fr *entryFrame, n *parse.Node, block int) {
	for _, ch := range n.Children {
		switch ch.Kind {
		case "block":
			c.walkBody(fr, ch, c.block(fr, facts.PyBlockTry, block, ch))
		case "except_clause":
			k := c.block(fr, facts.PyBlockExcept, block, ch)
			for _, x := range nonComments(ch.Children) {
				switch {
				case x.Kind == "block":
					c.walkBody(fr, x, k)
				case x.Kind == "as_pattern":
					// `except E as e`: E in the type block, e bound for the handler.
					kids := nonComments(x.Children)
					if len(kids) > 0 {
						c.walk(fr, kids[0], c.block(fr, facts.PyBlockExceptType, k, kids[0]), funcUse{use: facts.PyUseOther}, "")
					}
					if alias := x.Fields["alias"]; alias != nil {
						t := firstNamed(alias)
						if t != nil && t.Kind == "identifier" {
							name := identifier(t.Text)
							c.use(fr, t, name, nil, facts.PyCtxTarget, k)
							fr.f.Bindings = append(fr.f.Bindings, facts.PyBinding{Kind: facts.PyBindExcept, Names: []string{name}, Value: c.reducePtr(kids[0]), Block: k, Span: pspan(x)})
						} else {
							c.walk(fr, alias, k, funcUse{use: facts.PyUseOther}, facts.PyCtxTarget)
						}
					}
				default:
					c.walk(fr, x, c.block(fr, facts.PyBlockExceptType, k, x), funcUse{use: facts.PyUseOther}, "")
				}
			}
		case "else_clause":
			c.walkBody(fr, ch.Fields["body"], c.block(fr, facts.PyBlockTryElse, block, ch))
		case "finally_clause":
			k := c.block(fr, facts.PyBlockFinally, block, ch)
			for _, x := range nonComments(ch.Children) {
				c.walkBody(fr, x, k)
			}
		case "comment":
		default:
			c.dispatchOther(fr, ch, block)
		}
	}
}

// withStatement walks a with statement: each item's expression in the
// enclosing block (entered left to right), its target bound in the with
// block, then the body there.
func (c *entryCapture) withStatement(fr *entryFrame, n *parse.Node, block int) {
	body := n.Fields["body"]
	b := c.block(fr, facts.PyBlockWith, block, n)
	if hasToken(n, "async") {
		fr.f.Blocks[b].Async = true
		fr.f.Suspends = append(fr.f.Suspends, facts.PyEntrySuspend{Kind: facts.PySuspendAsyncWith, Block: b, Span: pspan(n)})
	}
	for _, ch := range n.Children {
		if ch.Kind != "with_clause" {
			continue
		}
		for _, item := range ch.Children {
			if item.Kind != "with_item" {
				if item.Kind != "comment" {
					c.dispatchOther(fr, item, block)
				}
				continue
			}
			v := unwrapParens(item.Fields["value"])
			if v != nil && v.Kind == "as_pattern" {
				kids := nonComments(v.Children)
				var value *parse.Node
				if len(kids) > 0 {
					value = kids[0]
				}
				c.walk(fr, value, block, funcUse{use: facts.PyUseOther}, "")
				if alias := v.Fields["alias"]; alias != nil {
					c.target(fr, v, firstNamed(alias), "=", value, b, facts.PyBindWith, 0)
				}
				continue
			}
			c.walk(fr, item.Fields["value"], block, funcUse{use: facts.PyUseOther}, "")
		}
	}
	c.walkBody(fr, body, b)
}

// matchStatement walks a match statement: the subject in the enclosing
// block, then each case in its case block (pattern, guard block, body).
func (c *entryCapture) matchStatement(fr *entryFrame, n *parse.Node, block int) {
	subject := n.Fields["subject"]
	c.walk(fr, subject, block, funcUse{use: facts.PyUseOther}, "")
	m := c.block(fr, facts.PyBlockMatch, block, n)
	fr.f.Blocks[m].Cond = c.reducePtr(subject)
	for _, cs := range matchCases(n) {
		k := c.block(fr, facts.PyBlockCase, m, cs)
		guard := cs.Fields["guard"]
		var names []string
		for _, ch := range nonComments(cs.Children) {
			switch {
			case ch.Kind == "case_pattern":
				names = append(names, c.casePattern(fr, ch, k)...)
			case ch == guard:
				c.walkChildren(fr, ch, c.block(fr, facts.PyBlockGuard, k, ch))
			case ch.Kind == "block":
			default:
				c.dispatchOther(fr, ch, k)
			}
		}
		if len(names) > 0 {
			fr.f.Bindings = append(fr.f.Bindings, facts.PyBinding{Kind: facts.PyBindCase, Names: names, Block: k, Span: pspan(cs)})
		}
		fr.f.Blocks[k].Irrefutable = guard == nil && caseIrrefutable(cs)
		c.walkBody(fr, cs.Fields["consequence"], k)
	}
}

// matchCases lists the case clauses of a match statement.
func matchCases(n *parse.Node) []*parse.Node {
	var out []*parse.Node
	for _, ch := range n.Children {
		if ch.Kind == "block" {
			for _, cs := range ch.Children {
				if cs.Kind == "case_clause" {
					out = append(out, cs)
				}
			}
		}
	}
	return out
}

// caseIrrefutable reports a case clause whose patterns always match: a
// capture name or `_`, alone or as an alternative of an or pattern
// (CPython rejects such a case before the last, PYG-301).
func caseIrrefutable(cs *parse.Node) bool {
	var patterns []*parse.Node
	for _, ch := range cs.Children {
		if ch.Kind == "case_pattern" {
			patterns = append(patterns, ch)
		}
	}
	if len(patterns) != 1 {
		return false
	}
	var irrefutable func(n *parse.Node) bool
	irrefutable = func(n *parse.Node) bool {
		kids := nonComments(n.Children)
		switch n.Kind {
		case "case_pattern":
			if len(kids) == 0 {
				return strings.TrimSpace(n.Text) == "_"
			}
			return len(kids) == 1 && irrefutable(kids[0])
		case "dotted_name":
			return len(kids) == 1
		case "identifier":
			return true
		case "as_pattern":
			return len(kids) > 0 && irrefutable(kids[0])
		case "union_pattern":
			for _, k := range kids {
				if irrefutable(k) {
					return true
				}
			}
		}
		return false
	}
	return irrefutable(patterns[0])
}

// casePattern walks a case pattern in its case block: value patterns read
// their dotted names, class patterns their class; it returns the capture
// names (a bare name in a pattern captures, `_` does not).
func (c *entryCapture) casePattern(fr *entryFrame, n *parse.Node, block int) []string {
	var names []string
	var walk func(n *parse.Node, capture bool)
	walk = func(n *parse.Node, capture bool) {
		if n == nil {
			return
		}
		switch n.Kind {
		case "case_pattern":
			kids := nonComments(n.Children)
			for _, k := range kids {
				walk(k, len(kids) == 1)
			}
		case "dotted_name":
			ids := nonComments(n.Children)
			if capture && len(ids) == 1 {
				if name := identifier(ids[0].Text); name != "_" {
					names = append(names, name)
				}
				return
			}
			c.walk(fr, n, block, funcUse{use: facts.PyUseOther}, facts.PyCtxCompare)
		case "class_pattern":
			for _, k := range nonComments(n.Children) {
				if k.Kind == "dotted_name" {
					c.walk(fr, k, block, funcUse{use: facts.PyUseOther}, "")
					continue
				}
				walk(k, false)
			}
		case "keyword_pattern":
			kids := nonComments(n.Children)
			for _, k := range kids[min(1, len(kids)):] {
				walk(k, true)
			}
		case "as_pattern":
			kids := nonComments(n.Children)
			if len(kids) > 0 {
				walk(kids[0], false)
			}
			if alias := n.Fields["alias"]; alias != nil {
				if t := firstNamed(alias); t != nil && t.Kind == "identifier" {
					names = append(names, identifier(t.Text))
				}
			}
		case "splat_pattern":
			if t := firstNamed(n); t != nil && t.Kind == "identifier" {
				if name := identifier(t.Text); name != "_" {
					names = append(names, name)
				}
			}
		case "identifier":
			if capture {
				if name := identifier(n.Text); name != "_" {
					names = append(names, name)
				}
			}
		case "dict_pattern":
			for _, k := range nonComments(n.Children) {
				if k == n.Fields["key"] || k.Kind == "string" || k.Kind == "integer" || k.Kind == "float" {
					walk(k, false)
					continue
				}
				walk(k, true)
			}
		case "list_pattern", "tuple_pattern", "union_pattern":
			for _, k := range nonComments(n.Children) {
				walk(k, true)
			}
		case "complex_pattern", "string", "concatenated_string", "integer", "float", "true", "false", "none":
			c.walk(fr, n, block, funcUse{use: facts.PyUseOther}, "")
		default:
			c.dispatchOther(fr, n, block)
		}
	}
	walk(n, true)
	return names
}

// assignment records an assignment: the value first, then each target left
// to right (a chain `a = b = v` nests in the tree; grammar row PYG-288), or
// an annotated name without value (binds nothing, PYG-328).
func (c *entryCapture) assignment(fr *entryFrame, n *parse.Node, block int) {
	var targets []*parse.Node
	x := n
	var annotation *parse.Node
	for x != nil && x.Kind == "assignment" {
		targets = append(targets, x.Fields["left"])
		if t := x.Fields["type"]; t != nil {
			annotation = t
		}
		next := x.Fields["right"]
		if next == nil {
			x = nil
			break
		}
		x = next
	}
	value := x
	var ann *facts.PyExpr
	annBlock := 0
	if annotation != nil {
		annBlock = c.block(fr, facts.PyBlockAnnotation, block, annotation)
		c.walk(fr, annotation, annBlock, funcUse{use: facts.PyUseOther}, "")
		ann = c.reducePtr(annotation)
	}
	if value == nil {
		// `x: T`: binds nothing; a target that is not a name is evaluated.
		for _, t := range targets {
			t = unwrapParens(t)
			if t != nil && t.Kind == "identifier" {
				fr.f.Bindings = append(fr.f.Bindings, facts.PyBinding{Kind: facts.PyBindAnnotation, Names: []string{identifier(t.Text)}, Annotated: true, Annotation: ann, Block: block, Span: pspan(n)})
				continue
			}
			c.walk(fr, t, block, funcUse{use: facts.PyUseOther}, "")
		}
		return
	}
	u := funcUse{use: facts.PyUseStored}
	if len(targets) == 1 {
		if t := unwrapParens(targets[0]); t != nil && t.Kind == "identifier" {
			u.name = identifier(t.Text)
		}
	}
	c.walk(fr, value, block, u, "")
	before := len(fr.f.Bindings)
	for _, t := range targets {
		c.target(fr, n, t, "=", value, block, facts.PyBindAssign, 0)
	}
	if annotation != nil {
		for i := before; i < len(fr.f.Bindings); i++ {
			fr.f.Bindings[i].Annotated, fr.f.Bindings[i].Annotation = true, ann
		}
	}
	if fr.index == 0 {
		for _, t := range targets {
			if t = unwrapParens(t); t != nil && t.Kind == "identifier" && identifier(t.Text) == "__path__" {
				c.refuseRow(fr, "PYG-332", "__path__", n, block)
			}
		}
	}
}

// augmented records an augmented assignment: the target is read, the value
// evaluated, then the target written (PYG-13).
func (c *entryCapture) augmented(fr *entryFrame, n *parse.Node, block int) {
	left, right := unwrapParens(n.Fields["left"]), n.Fields["right"]
	op := operatorOf(n)
	c.walk(fr, right, block, funcUse{use: facts.PyUseStored}, "")
	c.target(fr, n, left, op, right, block, facts.PyBindAssign, 0)
	if fr.index == 0 && left != nil && left.Kind == "identifier" && identifier(left.Text) == "__path__" {
		c.refuseRow(fr, "PYG-332", "__path__", n, block)
	}
}

// target records the write of an assignment, for, with or comprehension
// target: names are bindings of kind (Scope scope), attribute and
// subscript targets stores, tuple and list targets both, with their
// pattern.
func (c *entryCapture) target(fr *entryFrame, n, t *parse.Node, op string, value *parse.Node, block int, kind string, scope int) {
	t = unwrapParens(t)
	if t == nil {
		return
	}
	switch t.Kind {
	case "identifier":
		name := identifier(t.Text)
		c.use(fr, t, name, nil, facts.PyCtxTarget, block)
		fr.f.Bindings = append(fr.f.Bindings, facts.PyBinding{Kind: kind, Op: op, Names: []string{name}, Value: c.reducePtr(value), Block: block, Scope: scope, Span: pspan(n)})
	case "attribute", "subscript":
		c.walk(fr, t, block, funcUse{use: facts.PyUseOther}, facts.PyCtxTarget)
		c.store(fr, t, op, value, block, n)
	case "pattern_list", "tuple_pattern", "list_pattern", "tuple", "list", "expression_list", "list_splat_pattern", "list_splat":
		names := c.patternTargets(fr, n, t, block, op)
		fr.f.Bindings = append(fr.f.Bindings, facts.PyBinding{Kind: kind, Op: op, Names: names, Pattern: c.reducePtr(t), Value: c.reducePtr(value), Block: block, Scope: scope, Span: pspan(n)})
	default:
		c.walk(fr, t, block, funcUse{use: facts.PyUseOther}, facts.PyCtxTarget)
	}
}

// patternTargets walks a tuple or list target: names are returned (in
// order), attribute and subscript elements are stores without a value.
func (c *entryCapture) patternTargets(fr *entryFrame, n, t *parse.Node, block int, op string) []string {
	var names []string
	var walk func(x *parse.Node)
	walk = func(x *parse.Node) {
		x = unwrapParens(x)
		if x == nil {
			return
		}
		switch x.Kind {
		case "identifier":
			name := identifier(x.Text)
			c.use(fr, x, name, nil, facts.PyCtxTarget, block)
			names = append(names, name)
		case "attribute", "subscript":
			c.walk(fr, x, block, funcUse{use: facts.PyUseOther}, facts.PyCtxTarget)
			c.store(fr, x, op, nil, block, n)
		case "pattern_list", "tuple_pattern", "list_pattern", "tuple", "list", "expression_list", "list_splat_pattern", "list_splat":
			for _, ch := range nonComments(x.Children) {
				walk(ch)
			}
		default:
			c.dispatchOther(fr, x, block)
		}
	}
	walk(t)
	return names
}

// store records a write to an attribute or subscript target and the
// namespace refusal of a store through globals(), vars(), locals(),
// sys.modules or a __dict__ (PYG-313).
func (c *entryCapture) store(fr *entryFrame, t *parse.Node, op string, value *parse.Node, block int, n *parse.Node) {
	fr.f.Stores = append(fr.f.Stores, facts.PyEntryStore{Target: c.reduce(t), Op: op, Value: c.reducePtr(value), Block: block, Span: pspan(n)})
	if t.Kind == "subscript" && namespaceObject(t.Fields["value"]) {
		c.refuseRow(fr, "PYG-313", "subscript", t, block)
	}
}

// namespaceObject reports an expression that is a namespace by syntax: a
// call of globals, vars or locals, `sys.modules`, or an attribute
// `__dict__`.
func namespaceObject(n *parse.Node) bool {
	n = unwrapParens(n)
	if n == nil {
		return false
	}
	switch n.Kind {
	case "call":
		switch entryChainName(n.Fields["function"]) {
		case "globals", "vars", "locals":
			return true
		}
	case "attribute":
		name := identifier(text(n.Fields["attribute"]))
		return name == "__dict__" || entryChainName(n) == "sys.modules"
	}
	return false
}

// deleteTarget records one target of a del statement.
func (c *entryCapture) deleteTarget(fr *entryFrame, n, t *parse.Node, block int) {
	t = unwrapParens(t)
	if t == nil {
		return
	}
	switch t.Kind {
	case "identifier":
		name := identifier(t.Text)
		c.use(fr, t, name, nil, facts.PyCtxDelete, block)
		fr.f.Bindings = append(fr.f.Bindings, facts.PyBinding{Kind: facts.PyBindDelete, Names: []string{name}, Block: block, Span: pspan(n)})
	case "attribute", "subscript":
		c.walk(fr, t, block, funcUse{use: facts.PyUseOther}, facts.PyCtxDelete)
		fr.f.Stores = append(fr.f.Stores, facts.PyEntryStore{Target: c.reduce(t), Op: "del", Block: block, Span: pspan(n)})
		if t.Kind == "subscript" && namespaceObject(t.Fields["value"]) {
			c.refuseRow(fr, "PYG-313", "subscript", t, block)
		}
	case "tuple", "list", "expression_list", "pattern_list":
		for _, x := range nonComments(t.Children) {
			c.deleteTarget(fr, n, x, block)
		}
	default:
		c.walk(fr, t, block, funcUse{use: facts.PyUseOther}, facts.PyCtxDelete)
	}
}

// decorators walks decorator expressions top to bottom in the parent,
// each in a decorator block (eager, at definition: PYG-31, PYG-262).
func (c *entryCapture) decorators(fr *entryFrame, list []*parse.Node, block int) []facts.PyEntryDecorator {
	var out []facts.PyEntryDecorator
	for _, d := range list {
		x := firstNamed(d)
		b := c.block(fr, facts.PyBlockDecorator, block, d)
		c.walk(fr, x, b, funcUse{use: facts.PyUseOther}, "")
		e := facts.PyExpr{Kind: facts.PyUnknown}
		if x != nil {
			e = c.reduce(x)
		}
		out = append(out, facts.PyEntryDecorator{Expr: e, Block: b, Span: pspan(d)})
	}
	return out
}

// function records a def: its decorators, defaults and annotations in the
// parent at block (decorators top to bottom, then the defaults left to
// right; annotations lazily), then the body as its own record, and the
// binding of its name in the parent.
func (c *entryCapture) function(fr *entryFrame, n *parse.Node, decorators []*parse.Node, block int) {
	name := identifier(text(n.Fields["name"]))
	decs := c.decorators(fr, decorators, block)
	if tp := n.Fields["type_parameters"]; tp != nil {
		c.typeParameterList(fr, tp, c.block(fr, facts.PyBlockAnnotation, block, tp))
	}
	params := c.params(fr, n.Fields["parameters"], block)
	var ret *facts.PyExpr
	retBlock := 0
	if rt := n.Fields["return_type"]; rt != nil {
		retBlock = c.block(fr, facts.PyBlockAnnotation, block, rt)
		c.walk(fr, rt, retBlock, funcUse{use: facts.PyUseOther}, "")
		ret = c.reducePtr(rt)
	}
	u := funcUse{use: facts.PyUseDeclared, name: name}
	if fr.class > 0 {
		u.use = facts.PyUseMember
	}
	if len(decs) > 0 {
		u.use = facts.PyUseDecorated
	}
	child := c.newRecord(n, fr, block, u, facts.PyFuncFunction)
	f := c.out.Funcs[child.index]
	child.f = &f
	f.Async = hasToken(n, "async")
	f.Decorators, f.Params, f.ReturnType, f.ReturnBlock = decs, params, ret, retBlock
	if fr.class > 0 {
		f.Owner = fr.class
	}
	body := n.Fields["body"]
	if body != nil {
		f.BlockSpans[0] = pspan(body)
		c.walkBody(child, body, 0)
		f.Flow = entryFlow(bodyStatements(body))
	}
	c.commit(child, &f)
	fr.f.Bindings = append(fr.f.Bindings, facts.PyBinding{Kind: facts.PyBindFunction, Names: []string{name}, Block: block, Func: child.index + 1, Span: pspan(n)})
	if fr.index == 0 && (name == "__getattr__" || name == "__dir__") {
		c.refuseRow(fr, "PYG-331", name, n, block)
	}
}

// bodyStatements lists the statements of a body node.
func bodyStatements(body *parse.Node) []*parse.Node {
	if body == nil {
		return nil
	}
	if body.Kind == "block" {
		return body.Children
	}
	return []*parse.Node{body}
}

// params records the formal parameters of a def or lambda: defaults are
// walked in the parent (fr) in default blocks, annotations in annotation
// blocks.
func (c *entryCapture) params(fr *entryFrame, list *parse.Node, block int) []facts.PyEntryParam {
	if list == nil {
		return nil
	}
	var out []facts.PyEntryParam
	kind := facts.PyParamPositional
	for _, p := range list.Children {
		prm := facts.PyEntryParam{Kind: kind, Span: pspan(p)}
		var name, value, annotation *parse.Node
		switch p.Kind {
		case "identifier":
			name = p
		case "default_parameter", "typed_default_parameter":
			name, value, annotation = p.Fields["name"], p.Fields["value"], p.Fields["type"]
		case "typed_parameter":
			annotation = p.Fields["type"]
			for _, ch := range p.Children {
				if ch != annotation && ch.Kind != "comment" {
					name = ch
					break
				}
			}
		case "list_splat_pattern", "dictionary_splat_pattern":
			name = p
		case "positional_separator":
			for i := range out {
				if out[i].Kind == facts.PyParamPositional {
					out[i].Kind = facts.PyParamPositionalOnly
				}
			}
			continue
		case "keyword_separator":
			kind = facts.PyParamKeywordOnly
			continue
		case "comment":
			continue
		default:
			c.dispatchOther(fr, p, block)
			continue
		}
		if name != nil {
			switch name.Kind {
			case "list_splat_pattern":
				prm.Kind = facts.PyParamVarPositional
				kind = facts.PyParamKeywordOnly
				name = firstNamed(name)
			case "dictionary_splat_pattern":
				prm.Kind = facts.PyParamVarKeyword
				name = firstNamed(name)
			}
		}
		if name != nil && name.Kind == "identifier" {
			prm.Name = identifier(name.Text)
		}
		if value != nil {
			prm.Block = c.block(fr, facts.PyBlockDefault, block, value)
			c.walk(fr, value, prm.Block, funcUse{use: facts.PyUseDefault, name: prm.Name}, "")
			prm.Default = c.reducePtr(value)
		}
		if annotation != nil {
			prm.AnnotationBlock = c.block(fr, facts.PyBlockAnnotation, block, annotation)
			c.walk(fr, annotation, prm.AnnotationBlock, funcUse{use: facts.PyUseOther}, "")
			prm.Annotation = c.reducePtr(annotation)
		}
		out = append(out, prm)
	}
	return out
}

// lambda records a lambda expression: defaults in the parent when the
// expression is evaluated, the body (its return value) as its own record.
func (c *entryCapture) lambda(fr *entryFrame, n *parse.Node, block int, u funcUse) {
	params := c.params(fr, n.Fields["parameters"], block)
	if u.name == "" {
		u.name = u.keyword
	}
	child := c.newRecord(n, fr, block, u, facts.PyFuncLambda)
	c.funcs[n] = child.index + 1
	f := c.out.Funcs[child.index]
	child.f = &f
	f.Params = params
	if body := n.Fields["body"]; body != nil {
		f.BlockSpans[0] = pspan(body)
		c.walk(child, body, 0, funcUse{use: facts.PyUseReturned}, "")
		f.Returns = append(f.Returns, facts.PyEntryValue{Value: c.reducePtr(body), Span: pspan(body)})
		f.Flow = entryFlow([]*parse.Node{body})
	}
	c.commit(child, &f)
}

// class records a class statement: decorators, then bases and keywords in
// the parent at block (eager), then the body as a class record run at
// definition, and the binding of its name.
func (c *entryCapture) class(fr *entryFrame, n *parse.Node, decorators []*parse.Node, block int) {
	index := len(c.out.Classes)
	c.out.Classes = append(c.out.Classes, facts.PyEntryClass{})
	c.classes[n] = index + 1
	cl := facts.PyEntryClass{Name: identifier(text(n.Fields["name"])), Func: fr.index + 1, Block: block, Span: pspan(n), Use: facts.PyUseDeclared}
	if fr.class > 0 {
		cl.Use = facts.PyUseMember
	}
	cl.Decorators = c.decorators(fr, decorators, block)
	if len(cl.Decorators) > 0 {
		cl.Use = facts.PyUseDecorated
	}
	if tp := n.Fields["type_parameters"]; tp != nil {
		cl.TypeParams = c.typeParameterList(fr, tp, c.block(fr, facts.PyBlockAnnotation, block, tp))
	}
	if sup := n.Fields["superclasses"]; sup != nil {
		for _, a := range nonComments(sup.Children) {
			switch a.Kind {
			case "keyword_argument":
				c.walk(fr, a.Fields["value"], block, funcUse{use: facts.PyUseOther}, "")
				cl.Keywords = append(cl.Keywords, c.reduceArg(a, 0))
			case "dictionary_splat":
				c.walk(fr, a, block, funcUse{use: facts.PyUseOther}, "")
				cl.Keywords = append(cl.Keywords, c.reduceArg(a, 0))
			default:
				c.walk(fr, a, block, funcUse{use: facts.PyUseOther}, "")
				cl.Bases = append(cl.Bases, c.reduceArg(a, 0))
			}
		}
	}
	child := c.newRecord(n, fr, block, funcUse{name: cl.Name}, facts.PyFuncClass)
	child.class = index + 1
	f := c.out.Funcs[child.index]
	child.f = &f
	f.Owner = index + 1
	body := n.Fields["body"]
	if body != nil {
		f.BlockSpans[0] = pspan(body)
		for _, st := range bodyStatements(body) {
			if st.Kind == "comment" {
				continue
			}
			funcs, classes := len(c.out.Funcs), len(c.out.Classes)
			before := len(f.Bindings)
			c.walk(child, st, 0, funcUse{use: facts.PyUseOther}, "")
			cl.Members = append(cl.Members, c.member(st, &f, before, funcs, classes))
		}
		f.Flow = entryFlow(bodyStatements(body))
	}
	cl.Body = child.index + 1
	c.commit(child, &f)
	c.out.Classes[index] = cl
	fr.f.Bindings = append(fr.f.Bindings, facts.PyBinding{Kind: facts.PyBindClass, Names: []string{cl.Name}, Block: block, Class: index + 1, Span: pspan(n)})
}

// member describes one statement of a class body after it was walked.
func (c *entryCapture) member(st *parse.Node, f *facts.PyEntryFunc, before, funcs, classes int) facts.PyEntryMember {
	m := facts.PyEntryMember{Kind: facts.PyMemberStatement, Span: pspan(st)}
	def := st
	if def.Kind == "decorated_definition" {
		def = def.Fields["definition"]
	}
	switch {
	case def != nil && def.Kind == "function_definition" && funcs < len(c.out.Funcs):
		m.Kind, m.Func, m.Names = facts.PyMemberFunction, funcs+1, []string{c.out.Funcs[funcs].Name}
		if len(f.Bindings) > before {
			m.Func = f.Bindings[len(f.Bindings)-1].Func
		}
	case def != nil && def.Kind == "class_definition" && classes < len(c.out.Classes):
		m.Kind, m.Class = facts.PyMemberClass, classes+1
		m.Names = []string{identifier(text(def.Fields["name"]))}
	case st.Kind == "expression_statement":
		for _, b := range f.Bindings[before:] {
			switch b.Kind {
			case facts.PyBindAssign:
				m.Kind = facts.PyMemberAssign
				m.Names = append(m.Names, b.Names...)
			case facts.PyBindAnnotation:
				if m.Kind == facts.PyMemberStatement {
					m.Kind = facts.PyMemberAnnotation
				}
				m.Names = append(m.Names, b.Names...)
			}
		}
	}
	return m
}

// comprehension walks a comprehension or generator expression: its first
// iterable in the enclosing block, everything else in its own block
// (PYG-48, PYG-54, PYG-258, PYG-259).
func (c *entryCapture) comprehension(fr *entryFrame, n *parse.Node, block int) {
	kind := facts.PyBlockComprehension
	if n.Kind == "generator_expression" {
		kind = facts.PyBlockGenerator
	}
	var clauses []*parse.Node
	for _, ch := range n.Children {
		if ch.Kind == "for_in_clause" || ch.Kind == "if_clause" {
			clauses = append(clauses, ch)
		}
	}
	first := true
	var b int
	for _, cl := range clauses {
		if cl.Kind == "for_in_clause" && first {
			c.walk(fr, cl.Fields["right"], block, funcUse{use: facts.PyUseOther}, "")
			b = c.block(fr, kind, block, n)
			c.comps[n] = b + 1
			first = false
			c.comprehensionTarget(fr, cl, b)
			continue
		}
		if first {
			// A recovered tree without a for clause first.
			b = c.block(fr, kind, block, n)
			c.comps[n] = b + 1
			first = false
		}
		if cl.Kind == "for_in_clause" {
			c.walk(fr, cl.Fields["right"], b, funcUse{use: facts.PyUseOther}, "")
			c.comprehensionTarget(fr, cl, b)
			continue
		}
		c.walkChildren(fr, cl, b)
	}
	if first {
		b = c.block(fr, kind, block, n)
		c.comps[n] = b + 1
	}
	body := n.Fields["body"]
	c.walk(fr, body, b, funcUse{use: facts.PyUseStored}, "")
	for _, ch := range n.Children {
		if ch != body && ch.Kind != "for_in_clause" && ch.Kind != "if_clause" && ch.Kind != "comment" {
			c.walk(fr, ch, b, funcUse{use: facts.PyUseOther}, "")
		}
	}
}

// comprehensionTarget binds a for clause's target in the comprehension's
// scope (block b); `async for` suspends.
func (c *entryCapture) comprehensionTarget(fr *entryFrame, cl *parse.Node, b int) {
	if hasToken(cl, "async") {
		fr.f.Suspends = append(fr.f.Suspends, facts.PyEntrySuspend{Kind: facts.PySuspendAsyncFor, Block: b, Span: pspan(cl)})
	}
	c.target(fr, cl, cl.Fields["left"], "=", nil, b, facts.PyBindComprehend, b)
}

// importStatement records an import, from import or future import with
// its bindings.
func (c *entryCapture) importStatement(fr *entryFrame, n *parse.Node, block int) {
	m := facts.PyEntryImport{Kind: facts.PyImport, Func: fr.index + 1, Block: block, Span: pspan(n)}
	var locals []string
	mod := n.Fields["module_name"]
	switch n.Kind {
	case "import_statement":
		for _, ch := range n.Children {
			switch ch.Kind {
			case "dotted_name":
				name := moduleName(ch)
				local, _, _ := strings.Cut(name, ".")
				m.Names = append(m.Names, facts.PyEntryName{Name: name, Local: local})
				locals = append(locals, local)
			case "aliased_import":
				name := moduleName(ch.Fields["name"])
				local := identifier(text(ch.Fields["alias"]))
				m.Names = append(m.Names, facts.PyEntryName{Name: name, Local: local})
				locals = append(locals, local)
			}
		}
	case "import_from_statement", "future_import_statement":
		m.Kind = facts.PyImportFrom
		if n.Kind == "future_import_statement" {
			m.Kind, m.Module = facts.PyImportFuture, "__future__"
		} else {
			m.Module = moduleName(mod)
			m.Level = len(m.Module) - len(strings.TrimLeft(m.Module, "."))
		}
		for _, ch := range n.Children {
			if ch == mod {
				continue
			}
			switch ch.Kind {
			case "dotted_name":
				name := moduleName(ch)
				m.Names = append(m.Names, facts.PyEntryName{Name: name, Local: name})
				locals = append(locals, name)
			case "aliased_import":
				name := moduleName(ch.Fields["name"])
				local := identifier(text(ch.Fields["alias"]))
				m.Names = append(m.Names, facts.PyEntryName{Name: name, Local: local})
				locals = append(locals, local)
			case "wildcard_import":
				m.Kind = facts.PyImportStar
			}
		}
		if m.Kind == facts.PyImportFuture {
			for _, nm := range m.Names {
				c.out.Future = append(c.out.Future, nm.Name)
				if nm.Name == "barry_as_FLUFL" {
					c.refuseRow(fr, "PYG-266", "barry_as_FLUFL", n, block)
				}
			}
			locals = nil
		}
	}
	c.out.Imports = append(c.out.Imports, m)
	mi := len(c.out.Imports)
	switch {
	case m.Kind == facts.PyImportStar:
		fr.f.Bindings = append(fr.f.Bindings, facts.PyBinding{Kind: facts.PyBindStar, Block: block, Import: mi, Span: pspan(n)})
	case len(locals) > 0:
		for _, l := range locals {
			c.use(fr, n, l, nil, facts.PyCtxTarget, block)
		}
		fr.f.Bindings = append(fr.f.Bindings, facts.PyBinding{Kind: facts.PyBindImport, Names: locals, Block: block, Import: mi, Span: pspan(n)})
	}
}

// entryLinks are the attribute, subscript and call links of a chain, top
// first.
type entryLinks []*parse.Node

// entryChainOf lists the links of the chain whose top is n and its base (the
// expression the chain starts from).
func entryChainOf(n *parse.Node) (links entryLinks, base *parse.Node) {
	x := n
	for x != nil {
		switch x.Kind {
		case "attribute":
			links = append(links, x)
			x = unwrapParens(x.Fields["object"])
		case "subscript":
			links = append(links, x)
			x = unwrapParens(x.Fields["value"])
		case "call":
			links = append(links, x)
			x = unwrapParens(x.Fields["function"])
		default:
			return links, x
		}
	}
	return links, x
}

// entrySubscriptKeys are the key expressions of a subscript (several for
// `x[a, b]` written without parentheses).
func entrySubscriptKeys(n *parse.Node) []*parse.Node {
	var out []*parse.Node
	value := n.Fields["value"]
	for _, ch := range n.Children {
		if ch != value && ch.Kind != "comment" {
			out = append(out, ch)
		}
	}
	return out
}

// chain walks a chain of attribute reads, subscripts and calls: the base,
// then the links bottom up (each call recorded with its arguments), and
// one occurrence for a name at the base with the attribute path read
// through it.
func (c *entryCapture) chain(fr *entryFrame, top *parse.Node, block int, u funcUse, ctx string) {
	links, base := entryChainOf(top)
	var p []string
	end := len(links)
	for end > 0 && links[end-1].Kind != "call" {
		l := links[end-1]
		if l.Kind == "attribute" {
			p = append(p, identifier(text(l.Fields["attribute"])))
		} else if keys := entrySubscriptKeys(l); len(keys) == 1 {
			if s, ok := entryString(keys[0]); ok {
				p = append(p, "["+s+"]")
			} else {
				p = append(p, "[]")
			}
		} else {
			p = append(p, "[]")
		}
		end--
	}
	useCtx := ctx
	if end > 0 {
		// The links end at a call: they are its callee.
		useCtx = facts.PyCtxCallee
	} else if len(links) > 0 && ctx == facts.PyCtxArg {
		useCtx = facts.PyCtxArg
	}
	b := unwrapParens(base)
	switch {
	case b != nil && b.Kind == "identifier":
		c.use(fr, b, identifier(b.Text), p, useCtx, block)
		if identifier(b.Text) == "sys" && len(p) > 0 && p[0] == "modules" && !(top == c.membership && len(links) == 1) {
			c.refuseRow(fr, "PYG-308", "sys.modules", top, block)
		}
	default:
		bu := funcUse{use: facts.PyUseOther}
		if len(links) > 0 && links[len(links)-1].Kind == "call" {
			bu = funcUse{use: facts.PyUseCalled}
		}
		c.walk(fr, base, block, bu, "")
	}
	for i := len(links) - 1; i >= 0; i-- {
		l := links[i]
		switch l.Kind {
		case "attribute":
			if entryNamespaceAttrs[identifier(text(l.Fields["attribute"]))] {
				c.refuseRow(fr, "PYG-308", identifier(text(l.Fields["attribute"])), l, block)
			}
		case "subscript":
			for _, k := range entrySubscriptKeys(l) {
				c.walk(fr, k, block, funcUse{use: facts.PyUseOther}, "")
			}
		case "call":
			c.call(fr, l, block)
		}
	}
}

// entryChainName is the dotted name of a callee chain of plain names
// (`sys.exit`), "" for any other callee.
func entryChainName(n *parse.Node) string {
	n = unwrapParens(n)
	switch {
	case n == nil:
		return ""
	case n.Kind == "identifier":
		return identifier(n.Text)
	case n.Kind == "attribute":
		if o := entryChainName(n.Fields["object"]); o != "" {
			return o + "." + identifier(text(n.Fields["attribute"]))
		}
	}
	return ""
}

// entryCallArgs lists the arguments of a call: the argument list's children,
// or the generator expression that is its only argument.
func entryCallArgs(n *parse.Node) []*parse.Node {
	args := n.Fields["arguments"]
	if args == nil {
		return nil
	}
	if args.Kind == "generator_expression" {
		return []*parse.Node{args}
	}
	return nonComments(args.Children)
}

// call records one call (its callee already walked by chain), its module
// record, refusal marker and exit by name, and walks its arguments.
func (c *entryCapture) call(fr *entryFrame, n *parse.Node, block int) {
	index := len(fr.f.Calls)
	fr.f.Calls = append(fr.f.Calls, facts.PyEntryCall{Block: block, Statement: c.stmt[n], Awaited: c.awaited[n], Span: pspan(n),
		Hash: contract.ContentHash(c.source[n.Start:n.End])})
	args := entryCallArgs(n)
	name := entryChainName(n.Fields["function"])
	positional := 0
	for _, a := range args {
		switch a.Kind {
		case "keyword_argument":
			c.walk(fr, a.Fields["value"], block, funcUse{use: facts.PyUseArgument, call: index + 1, keyword: identifier(text(a.Fields["name"]))}, facts.PyCtxArg)
		case "list_splat", "dictionary_splat", "parenthesized_list_splat":
			c.walk(fr, a, block, funcUse{use: facts.PyUseArgument, call: index + 1}, facts.PyCtxSplat)
		default:
			c.walk(fr, a, block, funcUse{use: facts.PyUseArgument, call: index + 1, arg: positional}, facts.PyCtxArg)
			positional++
		}
	}
	if name != "" {
		c.callForms(fr, n, name, args, block)
	}
	fr.f.Calls[index].Call = c.reduceCall(n, index)
}

// callForms records what a callee chain names by syntax: a dynamic
// import, an exit, a refused dynamic form.
func (c *entryCapture) callForms(fr *entryFrame, n *parse.Node, name string, args []*parse.Node, block int) {
	last := name
	if i := strings.LastIndex(name, "."); i >= 0 {
		last = name[i+1:]
	}
	if entryExits[name] || !strings.Contains(name, ".") && entryExits["os."+name] || !strings.Contains(name, ".") && (entryExits["signal."+name] || entryExits["sys."+name]) {
		fr.f.Exits = append(fr.f.Exits, facts.PyEntryExit{Name: name, Block: block, Span: pspan(n)})
	}
	switch name {
	case "__import__", "importlib.import_module", "import_module":
		m := facts.PyEntryImport{Kind: facts.PyImportDynamic, Func: fr.index + 1, Block: block, Span: pspan(n)}
		if len(args) > 0 && args[0].Kind != "keyword_argument" {
			if s, ok := entryString(args[0]); ok {
				m.Module = s
			} else {
				m.Value = c.reducePtr(args[0])
			}
		}
		c.out.Imports = append(c.out.Imports, m)
	}
	if row := entryRefusedCalls[name]; row != "" {
		c.refuseRow(fr, row, name, n, block)
		return
	}
	var positional []*parse.Node
	namespace := false
	for _, a := range args {
		switch a.Kind {
		case "keyword_argument":
			if k := identifier(text(a.Fields["name"])); k == "globals" || k == "locals" {
				namespace = true
				if namespaceObject(a.Fields["value"]) {
					namespace = false
				}
			}
		case "list_splat", "dictionary_splat":
			namespace = true
		default:
			positional = append(positional, a)
		}
	}
	switch name {
	case "exec", "eval":
		// The default namespaces or globals()/locals()/vars() (PYG-305);
		// namespaces built for the call (PYG-306).
		row := "PYG-305"
		for _, a := range positional[min(1, len(positional)):] {
			if !namespaceObject(a) {
				row = "PYG-306"
			}
		}
		if namespace {
			row = "PYG-306"
		}
		c.refuseRow(fr, row, name, n, block)
	case "getattr", "setattr", "delattr", "hasattr":
		if len(positional) < 2 {
			c.refuseRow(fr, "PYG-307", name, n, block)
		} else if _, ok := entryString(positional[1]); !ok {
			c.refuseRow(fr, "PYG-307", name, n, block)
		}
	case "type":
		if len(positional) == 3 {
			c.refuseRow(fr, "PYG-320", name, n, block)
		}
	}
	if fr.index == 0 && strings.HasPrefix(name, "__path__.") && (last == "append" || last == "extend" || last == "insert") {
		c.refuseRow(fr, "PYG-332", name, n, block)
	}
}

// reduceCall reduces the tree of the call recorded at index (its own
// node is not a reference to itself).
func (c *entryCapture) reduceCall(n *parse.Node, index int) facts.PyExpr {
	saved := c.self
	c.self = n
	e := c.reduce(n)
	c.self = saved
	c.callRef[n] = index + 1
	return e
}

// reducePtr reduces an expression, nil for nil (a lite record at full
// depth too, payload version 2).
func (c *entryCapture) reducePtr(n *parse.Node) *facts.PyExpr {
	if n == nil {
		return nil
	}
	e := c.reduce(n)
	return &e
}

// reduce reduces an expression; the lambdas, classes and comprehensions
// in it must have been walked.
func (c *entryCapture) reduce(n *parse.Node) facts.PyExpr {
	return c.reduceAt(n, 0)
}

// reduceArg reduces one call argument (keyword, splat or positional).
func (c *entryCapture) reduceArg(a *parse.Node, depth int) facts.PyExpr {
	switch a.Kind {
	case "keyword_argument":
		v := c.reduceAt(a.Fields["value"], depth+1)
		return facts.PyExpr{Kind: facts.PyKeyword, Name: identifier(text(a.Fields["name"])), Object: &v}
	case "list_splat", "parenthesized_list_splat":
		v := c.reduceAt(firstNamed(a), depth+1)
		return facts.PyExpr{Kind: facts.PyStar, Object: &v}
	case "dictionary_splat":
		v := c.reduceAt(firstNamed(a), depth+1)
		return facts.PyExpr{Kind: facts.PyDoubleStar, Object: &v}
	}
	return c.reduceAt(a, depth)
}

func (c *entryCapture) reduceAt(n *parse.Node, depth int) facts.PyExpr {
	if n == nil {
		return facts.PyExpr{Kind: facts.PyUnknown}
	}
	if ref := c.callRef[n]; ref > 0 && n != c.self {
		return facts.PyExpr{Kind: facts.PyRef, Ref: ref}
	}
	if depth >= c.depth {
		return facts.PyExpr{Kind: facts.PyUnknown}
	}
	sub := func(x *parse.Node) *facts.PyExpr {
		if x == nil {
			return nil
		}
		e := c.reduceAt(x, depth+1)
		return &e
	}
	list := func(xs []*parse.Node) []facts.PyExpr {
		var out []facts.PyExpr
		for _, x := range xs {
			if x == nil || x.Kind == "comment" || x.Kind == "line_continuation" || EntryGrammar[x.Kind] == "inert" {
				continue
			}
			out = append(out, c.reduceArg(x, depth+1))
		}
		return out
	}
	switch n.Kind {
	case "identifier":
		return facts.PyExpr{Kind: facts.PyIdent, Name: identifier(n.Text)}
	case "attribute":
		return facts.PyExpr{Kind: facts.PyAttr, Name: identifier(text(n.Fields["attribute"])), Object: sub(n.Fields["object"])}
	case "subscript":
		keys := entrySubscriptKeys(n)
		e := facts.PyExpr{Kind: facts.PyIndex, Object: sub(n.Fields["value"])}
		if len(keys) == 1 {
			e.Index = sub(keys[0])
		} else {
			e.Index = &facts.PyExpr{Kind: facts.PyTuple, Args: list(keys)}
		}
		return e
	case "call":
		e := facts.PyExpr{Kind: facts.PyCall, Object: sub(n.Fields["function"])}
		e.Args = list(entryCallArgs(n))
		return e
	case "string":
		p := stringPrefix(n)
		switch {
		case strings.ContainsAny(p, "bB"):
			return facts.PyExpr{Kind: facts.PyBytes}
		case strings.ContainsAny(p, "fFtT"):
			var parts []*parse.Node
			for _, ch := range n.Children {
				if ch.Kind == "interpolation" {
					parts = append(parts, ch.Fields["expression"])
				}
			}
			name := "f"
			if strings.ContainsAny(p, "tT") {
				name = "t"
			}
			return facts.PyExpr{Kind: facts.PyFString, Name: name, Args: list(parts)}
		}
		if s, ok := entryString(n); ok {
			return facts.PyExpr{Kind: facts.PyString, Value: s}
		}
		return facts.PyExpr{Kind: facts.PyUnknown, Name: n.Kind}
	case "concatenated_string":
		if s, ok := entryString(n); ok {
			return facts.PyExpr{Kind: facts.PyString, Value: s}
		}
		var parts []facts.PyExpr
		for _, ch := range nonComments(n.Children) {
			x := c.reduceAt(ch, depth+1)
			if x.Kind == facts.PyFString {
				parts = append(parts, x.Args...)
			}
		}
		return facts.PyExpr{Kind: facts.PyFString, Name: "f", Args: parts}
	case "integer", "float":
		return facts.PyExpr{Kind: facts.PyNumber, Value: n.Text}
	case "true":
		return facts.PyExpr{Kind: facts.PyBool, Value: "True"}
	case "false":
		return facts.PyExpr{Kind: facts.PyBool, Value: "False"}
	case "none":
		return facts.PyExpr{Kind: facts.PyNone}
	case "ellipsis":
		return facts.PyExpr{Kind: facts.PyEllipsis}
	case "list", "list_pattern":
		return facts.PyExpr{Kind: facts.PyList, Args: list(n.Children)}
	case "tuple", "expression_list", "pattern_list", "tuple_pattern":
		return facts.PyExpr{Kind: facts.PyTuple, Args: list(n.Children)}
	case "set":
		return facts.PyExpr{Kind: facts.PySet, Args: list(n.Children)}
	case "dictionary":
		var entries []facts.PyExpr
		for _, ch := range nonComments(n.Children) {
			switch ch.Kind {
			case "pair":
				entries = append(entries, facts.PyExpr{Kind: facts.PyPair, Args: list([]*parse.Node{ch.Fields["key"], ch.Fields["value"]})})
			default:
				entries = append(entries, c.reduceArg(ch, depth+1))
			}
		}
		return facts.PyExpr{Kind: facts.PyDict, Args: entries}
	case "list_splat", "list_splat_pattern", "parenthesized_list_splat":
		return facts.PyExpr{Kind: facts.PyStar, Object: sub(firstNamed(n))}
	case "dictionary_splat", "dictionary_splat_pattern":
		return facts.PyExpr{Kind: facts.PyDoubleStar, Object: sub(firstNamed(n))}
	case "keyword_argument":
		return c.reduceArg(n, depth)
	case "lambda":
		return facts.PyExpr{Kind: facts.PyLambda, Func: c.funcs[n]}
	case "list_comprehension", "set_comprehension", "dictionary_comprehension", "generator_expression":
		name := map[string]string{"list_comprehension": "list", "set_comprehension": "set", "dictionary_comprehension": "dict", "generator_expression": "generator"}[n.Kind]
		e := facts.PyExpr{Kind: facts.PyComp, Name: name, Block: c.comps[n]}
		body := n.Fields["body"]
		if body != nil && body.Kind == "pair" {
			e.Object = &facts.PyExpr{Kind: facts.PyPair, Args: list([]*parse.Node{body.Fields["key"], body.Fields["value"]})}
		} else {
			e.Object = sub(body)
		}
		for _, ch := range n.Children {
			if ch.Kind == "for_in_clause" {
				e.Index = sub(ch.Fields["right"])
				break
			}
		}
		return e
	case "unary_operator":
		return facts.PyExpr{Kind: facts.PyUnary, Name: operatorOf(n), Object: sub(n.Fields["argument"])}
	case "not_operator":
		return facts.PyExpr{Kind: facts.PyNot, Object: sub(n.Fields["argument"])}
	case "binary_operator":
		return facts.PyExpr{Kind: facts.PyBinary, Name: operatorOf(n), Args: list([]*parse.Node{n.Fields["left"], n.Fields["right"]})}
	case "boolean_operator":
		return facts.PyExpr{Kind: facts.PyBoolOp, Name: operatorOf(n), Args: list([]*parse.Node{n.Fields["left"], n.Fields["right"]})}
	case "comparison_operator":
		return facts.PyExpr{Kind: facts.PyCompare, Name: strings.Join(n.Tokens, " "), Args: list(n.Children)}
	case "conditional_expression":
		kids := nonComments(n.Children)
		if len(kids) == 3 {
			return facts.PyExpr{Kind: facts.PyCond, Args: list([]*parse.Node{kids[1], kids[0], kids[2]})}
		}
	case "named_expression":
		return facts.PyExpr{Kind: facts.PyWalrus, Name: identifier(text(n.Fields["name"])), Object: sub(n.Fields["value"])}
	case "await":
		return facts.PyExpr{Kind: facts.PyAwait, Object: sub(firstNamed(n))}
	case "yield":
		e := facts.PyExpr{Kind: facts.PyYield, Object: sub(firstNamed(n))}
		if hasToken(n, "from") {
			e.Name = "from"
		}
		return e
	case "slice":
		return facts.PyExpr{Kind: facts.PySlice, Args: list(n.Children)}
	case "parenthesized_expression":
		if x := unwrapParens(n); x != n {
			return c.reduceAt(x, depth)
		}
	case "type":
		if x := firstNamed(n); x != nil {
			return c.reduceAt(x, depth)
		}
	case "generic_type":
		kids := nonComments(n.Children)
		e := facts.PyExpr{Kind: facts.PyIndex}
		if len(kids) > 0 {
			e.Object = sub(kids[0])
		}
		var params []*parse.Node
		for _, k := range kids[min(1, len(kids)):] {
			if k.Kind == "type_parameter" {
				params = append(params, nonComments(k.Children)...)
			}
		}
		if args := list(params); len(args) == 1 {
			e.Index = &args[0]
		} else {
			e.Index = &facts.PyExpr{Kind: facts.PyTuple, Args: args}
		}
		return e
	case "union_type":
		return facts.PyExpr{Kind: facts.PyBinary, Name: "|", Args: list(n.Children)}
	case "member_type":
		kids := nonComments(n.Children)
		if len(kids) == 2 {
			return facts.PyExpr{Kind: facts.PyAttr, Name: identifier(kids[1].Text), Object: sub(kids[0])}
		}
	case "class_definition":
		return facts.PyExpr{Kind: facts.PyClassRef, Class: c.classes[n]}
	}
	return facts.PyExpr{Kind: facts.PyUnknown, Name: n.Kind}
}

// entryAll reads the module's `__all__` as grammar row PYG-329 does:
// unconditional module-level statements assigning a list or tuple of
// string literals, `+=` of one, `__all__.append(<literal>)` and
// `__all__.extend(<list or tuple of literals>)`; any other occurrence of
// the name in the file makes it Unknown. nil when the file never names it.
func entryAll(root *parse.Node) *facts.PyEntryAll {
	total := 0
	var count func(n *parse.Node)
	count = func(n *parse.Node) {
		if n.Kind == "identifier" && identifier(n.Text) == "__all__" {
			total++
		}
		for _, ch := range n.Children {
			count(ch)
		}
	}
	count(root)
	if total == 0 {
		return nil
	}
	strs := func(n *parse.Node) ([]string, bool) {
		n = unwrapParens(n)
		if n == nil || n.Kind != "list" && n.Kind != "tuple" {
			return nil, false
		}
		var out []string
		for _, ch := range nonComments(n.Children) {
			s, ok := entryString(ch)
			if !ok {
				return nil, false
			}
			out = append(out, s)
		}
		return out, true
	}
	isAll := func(n *parse.Node) bool {
		n = unwrapParens(n)
		return n != nil && n.Kind == "identifier" && identifier(n.Text) == "__all__"
	}
	all := &facts.PyEntryAll{}
	read := 0
	for _, st := range root.Children {
		if st.Kind != "expression_statement" {
			continue
		}
		kids := nonComments(st.Children)
		if len(kids) != 1 {
			continue
		}
		x := kids[0]
		switch x.Kind {
		case "assignment":
			if isAll(x.Fields["left"]) && x.Fields["type"] == nil {
				if names, ok := strs(x.Fields["right"]); ok {
					all.Names = names
					read++
				}
			}
		case "augmented_assignment":
			if isAll(x.Fields["left"]) && operatorOf(x) == "+=" {
				if names, ok := strs(x.Fields["right"]); ok {
					all.Names = append(all.Names, names...)
					read++
				}
			}
		case "call":
			fn := unwrapParens(x.Fields["function"])
			if fn == nil || fn.Kind != "attribute" || !isAll(fn.Fields["object"]) {
				continue
			}
			args := entryCallArgs(x)
			if len(args) != 1 {
				continue
			}
			switch identifier(text(fn.Fields["attribute"])) {
			case "append":
				if s, ok := entryString(args[0]); ok {
					all.Names = append(all.Names, s)
					read++
				}
			case "extend":
				if names, ok := strs(args[0]); ok {
					all.Names = append(all.Names, names...)
					read++
				}
			}
		}
	}
	if read != total {
		return &facts.PyEntryAll{Unknown: true}
	}
	return all
}

// text is the text of an optional node.
func text(n *parse.Node) string {
	if n == nil {
		return ""
	}
	return n.Text
}

// extractEntry attaches the entry point payload (T104, facts.PyEntry) and
// its version, which every extracted file carries (a cache of another
// version is a miss).
func extractEntry(file string, source []byte, root *parse.Node, out *facts.Facts) {
	if out.Python == nil {
		out.Python = &facts.PythonFacts{}
	}
	out.Python.EntryVersion = facts.PyEntryVersion
	defer func() {
		if v := recover(); v != nil {
			// A capture failure keeps the file's other facts: its entry
			// payload is a refusal the claim pass reads (AGENTS.md: one
			// failure never stops the others).
			s := pspan(root)
			out.Python.Entry = &facts.PyEntry{Lite: true, Rejected: true,
				Funcs:    []facts.PyEntryFunc{{Kind: facts.PyFuncModule, Span: s, Blocks: []facts.PyBlock{{Kind: facts.PyBlockBody}}, BlockSpans: []facts.PySpan{s}, Flow: []facts.PyFlow{{}}}},
				Refusals: []facts.PyEntryRefusal{{Row: "capture_failed", Kind: "panic", Func: 1, Span: s}}}
		}
	}()
	out.Python.Entry = CaptureEntry(file, source, root)
}

// rejectEntry marks the entry payload of a file the reference Python
// rejects (PS-F2, grammar row PYG-335): kept, Rejected with the form, and
// a refusal marker when the tree shows no error node (a rejection form,
// or a missing token the detached tree cannot show).
func rejectEntry(old *facts.PythonFacts, p *facts.PythonFacts, form string) {
	if old == nil {
		return
	}
	p.EntryVersion, p.Entry = old.EntryVersion, old.Entry
	e := p.Entry
	if e == nil {
		return
	}
	e.Rejected, e.RejectForm = true, form
	for _, r := range e.Refusals {
		if r.Row == EntryRefuseRows["ERROR"] {
			return
		}
	}
	kind := form
	if form == rejectTreeSitterError {
		kind = "MISSING"
	}
	e.Refusals = append(e.Refusals, facts.PyEntryRefusal{Row: EntryRefuseRows["ERROR"], Kind: kind, Func: 1, Span: e.Funcs[0].Span})
}
