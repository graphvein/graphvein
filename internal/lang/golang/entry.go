package golang

import (
	"path"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// Entry point syntax of T104 (ADR 0103; docs/contract/claims/entry-go.md,
// section "Payload"): the cobra command and Go MCP SDK tool tables are read
// at link time from GoFacts.Entry. The capture is syntax only and keeps
// whole function bodies of gated files, because a command tree or tool
// table is built across many statements, helpers and packages.

// entryPackages are the import paths that gate a file.
var entryPackages = map[string]bool{
	"github.com/spf13/cobra":                     true,
	"github.com/modelcontextprotocol/go-sdk/mcp": true,
	"github.com/mark3labs/mcp-go/server":         true,
	"github.com/mark3labs/mcp-go/mcp":            true,
}

// EntryGated reports a file importing one of the libraries the entry rows
// read (the import gate). A package with such a file is an entry package:
// its other files are captured too when they touch command or tool state
// (entryTouches), because a store, removal, registration or reassignment
// there changes the package's objects (P4 of T104 EGO Revision 1).
func EntryGated(imports []facts.Import) bool {
	for _, imp := range imports {
		if entryPackages[imp.Module] {
			return true
		}
	}
	return false
}

// entryCapture holds the state of one file's capture.
type entryCapture struct {
	source []byte
	out    *facts.GoEntry
	// records maps a function literal to its record index, sites a
	// composite literal to 1 + its site index.
	records map[*parse.Node]int
	sites   map[*parse.Node]int
	// at is the record and block a reduced literal is written in.
	atRecord, atBlock int
	imports           []facts.Import
	// nodes are the records' declaration or literal nodes, by index.
	nodes []*parse.Node
}

// entryFrame is the state of one record while its body is walked.
type entryFrame struct {
	index int
	f     *facts.GoEntryFunc
}

// entryTouchNames are the selector names whose occurrence in a non-test
// file of a module may change a command or a server (T104 EGO Revision 2,
// P2', the T104 source audit, internal): the command fields the rows read, and
// the methods that register, remove, replace, group, run or serve commands
// and tools, or add middleware, called or taken as a method value.
var entryTouchNames = map[string]bool{
	"Use": true, "Aliases": true, "Hidden": true, "Deprecated": true, "Run": true, "RunE": true, "GroupID": true,
	"CompletionOptions": true, "DisableDefaultCmd": true,
	"AddCommand": true, "RemoveCommand": true, "ResetCommands": true, "SetHelpCommand": true, "SetGlobalNormalizationFunc": true,
	"AddGroup": true, "SetHelpCommandGroupID": true, "SetCompletionCommandGroupID": true, "InitDefaultHelpCmd": true, "InitDefaultCompletionCmd": true,
	"Execute": true, "ExecuteC": true, "ExecuteContext": true, "ExecuteContextC": true, "SetArgs": true, "Args": true,
	"AddTool": true, "AddTools": true, "AddTaskTool": true, "AddTaskTools": true, "RemoveTools": true, "DeleteTools": true,
	"SetTools": true, "AddSessionTool": true, "AddSessionTools": true, "DeleteSessionTools": true, "RegisterSession": true,
	"GetHooks": true, "AddReceivingMiddleware": true, "AddSendingMiddleware": true, "Start": true, "Listen": true,
	// A command's flag sets: a flag defined on them is a startup check
	// (pflag panics on a name defined twice, the dependency audit).
	"Flags": true, "PersistentFlags": true,
}

// goPredeclared are Go's predeclared identifiers (Go specification,
// "Predeclared identifiers"): the universe block's types, constants, zero
// value and builtin functions.
var goPredeclared = wordSet("any bool byte comparable complex64 complex128 error float32 float64 int int8 int16 int32 int64 rune string uint uint8 uint16 uint32 uint64 uintptr " +
	"true false iota nil " +
	"append cap clear close complex copy delete imag len make max min new panic print println real recover")

// predeclaredDecls lists the predeclared identifiers a file declares at
// package level (a var, const or type spec's name, a function's name),
// sorted, each once (GoFacts.Predeclared; T104 verification VF2, A1). The
// package block encloses every file of the package, so such a name is
// not the universe's anywhere in the package.
func predeclaredDecls(root *parse.Node) []string {
	if root == nil {
		return nil
	}
	seen := map[string]bool{}
	add := func(name string) {
		if goPredeclared[name] {
			seen[name] = true
		}
	}
	for _, d := range root.Children {
		switch d.Kind {
		case "function_declaration":
			add(facts.Text(d.Fields["name"]))
		case "var_declaration":
			for _, spec := range specs(d, "var_spec") {
				for _, name := range identifiers(spec) {
					add(name)
				}
			}
		case "const_declaration":
			for _, spec := range specs(d, "const_spec") {
				for _, name := range identifiers(spec) {
					add(name)
				}
			}
		case "type_declaration":
			for _, spec := range kids(d) {
				if spec.Kind == "type_spec" || spec.Kind == "type_alias" {
					add(facts.Text(spec.Fields["name"]))
				}
			}
		}
	}
	if len(seen) == 0 {
		return nil
	}
	out := make([]string, 0, len(seen))
	for name := range seen {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// captureEntry captures the file's entry point syntax: always for a file
// that passes the import gate (EntryGated), and for any other non-test
// file when it may write to a command or server (entryTouches); nil
// otherwise. The link pass reads every captured file of a module (P2').
func captureEntry(file string, source []byte, root *parse.Node, imports []facts.Import) *facts.GoEntry {
	gated := EntryGated(imports)
	if !gated && strings.HasSuffix(file, "_test.go") {
		// Test files are not part of the program (P6): only a gated test
		// file is read, for its own test-scope claims.
		return nil
	}
	c := &entryCapture{source: source, out: &facts.GoEntry{}, records: map[*parse.Node]int{}, sites: map[*parse.Node]int{}, imports: imports}
	for _, d := range root.Children {
		switch d.Kind {
		case "function_declaration", "method_declaration":
			if d.Fields["body"] != nil {
				c.record(d, 0, 0)
			}
		case "var_declaration":
			for _, spec := range specs(d, "var_spec") {
				c.atRecord, c.atBlock = 0, 0
				v := facts.GoEntryVar{Names: identifiers(spec), Span: facts.Span(spec)}
				if t := spec.Fields["type"]; t != nil {
					e := c.reduce(t)
					v.Type = &e
				}
				for _, val := range valueNodes(spec.Fields["value"]) {
					v.Values = append(v.Values, c.reduce(val))
					c.out.Uses = append(c.out.Uses, c.usesOf(val, nil)...)
				}
				if len(v.Names) > 0 {
					c.out.Vars = append(c.out.Vars, v)
				}
			}
		}
	}
	// The occurrences of each record, once every record's bindings are
	// known (a literal's names resolve through its enclosing records).
	for i, n := range c.nodes {
		if body := n.Fields["body"]; body != nil {
			c.out.Funcs[i].Uses = c.usesOf(body, &recordScope{c: c, index: i})
		}
	}
	if !gated && !entryTouches(c.out) && !importsPflag(imports) {
		// A file that can write no command or server keeps only the
		// callee syntax of its functions (grammar row GG-149): the link
		// pass reads it to classify calls of them, never as part of the
		// closed world.
		lite := &facts.GoEntry{Lite: true, Funcs: c.out.Funcs, Sites: c.out.Sites}
		for i := range lite.Funcs {
			lite.Funcs[i].Uses = nil
		}
		if len(lite.Funcs) == 0 {
			return nil
		}
		return lite
	}
	return c.out
}

// importsPflag reports a file importing github.com/spf13/pflag: it may
// define flags on a command's flag set it is given (a startup check the
// link pass reads).
func importsPflag(imports []facts.Import) bool {
	for _, imp := range imports {
		if imp.Module == "github.com/spf13/pflag" {
			return true
		}
	}
	return false
}

// entryTouches reports captured syntax that may change a module's
// commands or tools (the cheapest syntactic test of P2'): a store whose
// target names one of entryTouchNames or is a pointer indirection, a call
// or another occurrence of a selector naming one, or an assignment to a
// name no enclosing function declares (a package-level var).
func entryTouches(e *facts.GoEntry) bool {
	declared := make([]map[string]bool, len(e.Funcs))
	for i := range e.Funcs {
		f := &e.Funcs[i]
		names := map[string]bool{}
		if f.Receiver != nil {
			names[f.Receiver.Name] = true
		}
		for _, prm := range f.Params {
			names[prm.Name] = true
		}
		for _, prm := range f.Results {
			names[prm.Name] = true
		}
		for _, b := range f.Bindings {
			if b.Kind != facts.GoBindAssign && b.Kind != facts.GoBindRangeAssign && b.Kind != facts.GoBindHandler {
				for _, n := range b.Names {
					names[n] = true
				}
			}
		}
		declared[i] = names
	}
	for i := range e.Funcs {
		f := &e.Funcs[i]
		for _, s := range f.Stores {
			if entryTouchTarget(s.Target) {
				return true
			}
		}
		for _, c := range f.Calls {
			if entryTouchCallee(c.Call.Callee) {
				return true
			}
			for j := range c.Call.Args {
				if entryArgsValue(&c.Call.Args[j], 0) {
					return true
				}
			}
		}
		for _, r := range f.Returns {
			for j := range r.Values {
				if entryArgsValue(&r.Values[j], 0) {
					return true
				}
			}
		}
		for _, u := range f.Uses {
			for _, p := range u.Path {
				if entryTouchNames[p] {
					return true
				}
			}
		}
		for _, b := range f.Bindings {
			if b.Kind != facts.GoBindAssign && b.Kind != facts.GoBindRangeAssign {
				continue
			}
			for _, n := range b.Names {
				if n == "" || n == "_" {
					continue
				}
				local := false
				for j := i; j >= 0 && !local; {
					local = declared[j][n]
					if e.Funcs[j].Parent == 0 {
						break
					}
					j = e.Funcs[j].Parent - 1
				}
				if !local {
					return true
				}
			}
		}
	}
	for _, u := range e.Uses {
		for _, p := range u.Path {
			if entryTouchNames[p] {
				return true
			}
		}
	}
	return false
}

// entryArgsValue reports an expression holding a selector `x.Args` of a
// name (os.Args): passed to a call or returned, it may be written where
// the file's records do not show it (T104 second review RG2, A1).
func entryArgsValue(e *facts.GoExpr, depth int) bool {
	if e == nil || depth > facts.GoMaxDepth {
		return false
	}
	if e.Kind == facts.GoSelector && e.Name == "Args" && e.Object != nil && e.Object.Kind == facts.GoIdentifier {
		return true
	}
	for _, x := range []*facts.GoExpr{e.Object, e.Left, e.Right} {
		if entryArgsValue(x, depth+1) {
			return true
		}
	}
	for i := range e.Args {
		if entryArgsValue(&e.Args[i], depth+1) {
			return true
		}
	}
	for i := range e.Elements {
		if entryArgsValue(&e.Elements[i].Value, depth+1) {
			return true
		}
	}
	return false
}

// entryTouchTarget reports a store target naming a touch name in its
// selector chain or written through a pointer indirection.
func entryTouchTarget(t facts.GoExpr) bool {
	for x := &t; x != nil; x = x.Object {
		switch {
		case x.Kind == facts.GoSelector && entryTouchNames[x.Name]:
			return true
		case x.Kind == facts.GoUnary && x.Value == "*":
			return true
		}
	}
	return false
}

// entryTouchCallee reports a callee chain naming a touch name.
func entryTouchCallee(c *facts.GoExpr) bool {
	for x := c; x != nil; x = x.Object {
		if x.Kind == facts.GoSelector && entryTouchNames[x.Name] {
			return true
		}
		if x.Kind == facts.GoCall {
			return entryTouchCallee(x.Callee)
		}
	}
	return false
}

// reduce reduces an expression, recording function literals and
// qualified composite literals at the current record and block.
func (c *entryCapture) reduce(n *parse.Node) facts.GoExpr {
	return reducer{entry: c}.reduce(n, 0)
}

// funcLiteral records a literal met while reducing and returns its
// expression.
func (c *entryCapture) funcLiteral(n *parse.Node) facts.GoExpr {
	index, ok := c.records[n]
	if !ok {
		index = c.record(n, c.atRecord, c.atBlock)
	}
	return facts.GoExpr{Kind: facts.GoFuncLit, Func: index + 1}
}

// site returns 1 + the site index of a qualified composite literal.
func (c *entryCapture) site(n *parse.Node) int {
	if i, ok := c.sites[n]; ok {
		return i
	}
	c.out.Sites = append(c.out.Sites, facts.GoEntrySite{Span: facts.Span(n), Hash: contract.ContentHash(c.source[n.Start:n.End])})
	c.sites[n] = len(c.out.Sites)
	return len(c.out.Sites)
}

// record captures one function declaration or literal (inside the record
// parent-1 at its block) and returns its index.
func (c *entryCapture) record(fn *parse.Node, parent, block int) int {
	index := len(c.out.Funcs)
	c.out.Funcs = append(c.out.Funcs, facts.GoEntryFunc{})
	c.nodes = append(c.nodes, fn)
	if fn.Kind == "func_literal" {
		c.records[fn] = index
	} else {
		parent, block = 0, 0
	}
	savedRecord, savedBlock := c.atRecord, c.atBlock
	f := facts.GoEntryFunc{Span: facts.Span(fn), Parent: parent, Block: block, Blocks: []facts.GoBlock{{Kind: facts.GoBlockBody}}, BlockSpans: []contract.Span{{}}}
	c.atRecord, c.atBlock = index+1, 0
	f.Params = c.params(fn.Fields["parameters"])
	f.Results = c.params(fn.Fields["result"])
	if fn.Kind != "func_literal" {
		f.Name = facts.Text(fn.Fields["name"])
		if fn.Kind == "method_declaration" {
			_, _, f.Receiver = receiverType(fn)
		}
		// Type parameters are local type names of the signature and the
		// body (Go specification, "Declarations and scope").
		f.LocalTypes = append(f.LocalTypes, typeParams(fn)...)
		if f.Receiver != nil {
			f.LocalTypes = append(f.LocalTypes, receiverTypeParams(f.Receiver.Type)...)
		}
	}
	fr := &entryFrame{index: index, f: &f}
	if body := fn.Fields["body"]; body != nil {
		f.BlockSpans[0] = facts.Span(body)
		c.walkChildren(fr, body, 0)
		f.Flow = entryFlow(body)
	}
	c.out.Funcs[index] = f
	c.atRecord, c.atBlock = savedRecord, savedBlock
	return index
}

// receiverTypeParams returns the type parameter names a generic
// receiver's type declares (`func (s *S[T]) M()`: T).
func receiverTypeParams(t facts.GoExpr) []string {
	if t.Kind == facts.GoPointer && t.Object != nil {
		t = *t.Object
	}
	if t.Kind != facts.GoIndex {
		return nil
	}
	var out []string
	for _, a := range t.Args {
		if a.Kind == facts.GoIdentifier && a.Name != "_" {
			out = append(out, a.Name)
		}
	}
	return out
}

// params reduces a parameter or result list as params does.
func (c *entryCapture) params(list *parse.Node) []facts.GoParam {
	return params(list)
}

// block opens a scope of kind inside parent; n is the syntax that opens
// it (its span bounds the names declared in it).
func (fr *entryFrame) block(kind string, parent int, n *parse.Node) int {
	fr.f.Blocks = append(fr.f.Blocks, facts.GoBlock{Parent: parent, Kind: kind})
	fr.f.BlockSpans = append(fr.f.BlockSpans, facts.Span(n))
	return len(fr.f.Blocks) - 1
}

func (c *entryCapture) walkChildren(fr *entryFrame, n *parse.Node, block int) {
	for _, ch := range n.Children {
		c.walk(fr, ch, block)
	}
}

// at sets the record and block for the reductions of one statement part.
func (c *entryCapture) at(fr *entryFrame, block int) {
	c.atRecord, c.atBlock = fr.index+1, block
}

// walk visits one node of a record's body: blocks, bindings, stores,
// calls, returns and function literals.
func (c *entryCapture) walk(fr *entryFrame, n *parse.Node, block int) {
	if n == nil {
		return
	}
	switch n.Kind {
	case "func_literal":
		if _, done := c.records[n]; !done {
			c.record(n, fr.index+1, block)
		}
		return
	case "block":
		c.walkChildren(fr, n, fr.block(facts.GoBlockPlain, block, n))
		return
	case "if_statement":
		b := fr.block(facts.GoBlockIf, block, n)
		for _, ch := range n.Children {
			switch ch {
			case n.Fields["consequence"]:
				c.walkChildren(fr, ch, fr.block(facts.GoBlockThen, b, ch))
			case n.Fields["alternative"]:
				e := fr.block(facts.GoBlockElse, b, ch)
				if ch.Kind == "block" {
					c.walkChildren(fr, ch, e)
				} else {
					c.walk(fr, ch, e)
				}
			default:
				c.walk(fr, ch, b)
			}
		}
		return
	case "for_statement":
		if hold := loopHold(n, ""); hold != "" {
			fr.f.Holds = append(fr.f.Holds, facts.GoEntryHold{Kind: hold, Block: block, Span: facts.Span(n)})
		}
		b := fr.block(facts.GoBlockFor, block, n)
		for _, ch := range n.Children {
			if ch == n.Fields["body"] {
				c.walkChildren(fr, ch, b)
			} else {
				c.walk(fr, ch, b)
			}
		}
		return
	case "expression_switch_statement", "type_switch_statement", "select_statement":
		if n.Kind == "select_statement" {
			// select {} blocks forever; a select with cases may block
			// (grammar rows GG-87, GG-151).
			hold := facts.GoHoldForever
			for _, ch := range n.Children {
				if ch.Kind == "communication_case" || ch.Kind == "default_case" {
					hold = facts.GoHoldMayBlock
				}
			}
			fr.f.Holds = append(fr.f.Holds, facts.GoEntryHold{Kind: hold, Block: block, Span: facts.Span(n)})
		}
		b := block
		if n.Kind != "select_statement" {
			b = fr.block(facts.GoBlockSwitch, block, n)
		}
		c.bindings(fr, n, b)
		sw := c.switchOnName(n, b)
		for _, ch := range n.Children {
			switch ch.Kind {
			case "expression_case", "default_case", "type_case", "communication_case":
				cb := fr.block(facts.GoBlockCase, b, ch)
				if sw != nil {
					c.at(fr, b)
					sw.Clauses = append(sw.Clauses, c.clause(ch, cb))
				}
				c.walkChildren(fr, ch, cb)
			default:
				if ch != n.Fields["alias"] {
					c.walk(fr, ch, b)
				}
			}
		}
		if sw != nil {
			fr.f.Switches = append(fr.f.Switches, *sw)
		}
		return
	case "go_statement", "defer_statement":
		kind := facts.GoBlockGo
		if n.Kind == "defer_statement" {
			kind = facts.GoBlockDefer
		}
		async := fr.block(kind, block, n)
		for _, ch := range n.Children {
			if ch.Kind != "call_expression" {
				c.walk(fr, ch, async)
				continue
			}
			// The function value and the arguments are evaluated where
			// the statement is written; only the call runs later or on
			// another goroutine (Go specification, "Go statements",
			// "Defer statements"; grammar rows GG-96, GG-97).
			c.asyncCall(fr, ch, async)
			fn := ch.Fields["function"]
			for _, x := range ch.Children {
				switch {
				case x == fn && literalCallee(fn) != nil:
					// The deferred or started literal, parenthesized or
					// not, runs later (T104 verification VF, A7).
					c.walk(fr, x, async)
				case x == fn && fn.Kind == "selector_expression":
					c.walk(fr, fn.Fields["operand"], block)
				case x == fn:
					c.walk(fr, x, block)
				default:
					c.walk(fr, x, block)
				}
			}
		}
		return
	case "binary_expression":
		if op := operator(n); op == "&&" || op == "||" {
			// Short-circuit evaluation (grammar row GG-116): the right
			// operand runs only when the left one does not decide the
			// result, and never when the left one is the literal that
			// decides it.
			left, right := n.Fields["left"], n.Fields["right"]
			kind := facts.GoBlockShort
			if decides(left, op) {
				kind = facts.GoBlockNever
			}
			for _, ch := range n.Children {
				if ch == right {
					c.walk(fr, ch, fr.block(kind, block, ch))
				} else {
					c.walk(fr, ch, block)
				}
			}
			return
		}
	case "range_clause", "short_var_declaration", "receive_statement", "var_spec", "const_spec":
		c.bindings(fr, n, block)
		if n.Kind == "range_clause" || n.Kind == "receive_statement" {
			c.clauseStores(fr, n, block)
		}
	case "inc_statement", "dec_statement":
		// x.F++ and a[i]-- assign to their operand (GG-71, GG-72): a
		// target that is not a name is a store, never a read (T104
		// verification VF2, A2).
		if x := kids(n); len(x) == 1 && !nameNode(x[0]) {
			c.at(fr, block)
			op := "++"
			if n.Kind == "dec_statement" {
				op = "--"
			}
			fr.f.Stores = append(fr.f.Stores, facts.GoEntryStore{Target: c.reduce(x[0]), Op: op, Value: facts.GoExpr{Kind: facts.GoUnknown}, Block: block, Span: facts.Span(n)})
		}
	case "type_declaration":
		// A type declared in the body: a local type name (it may shadow a
		// package type of the same name).
		for _, spec := range kids(n) {
			if name := facts.Text(spec.Fields["name"]); name != "" && (spec.Kind == "type_spec" || spec.Kind == "type_alias") {
				fr.f.LocalTypes = append(fr.f.LocalTypes, name)
			}
		}
	case "assignment_statement":
		c.stores(fr, n, block)
		c.bindings(fr, n, block)
	case "return_statement":
		c.at(fr, block)
		r := facts.GoRouteReturn{Block: block, Span: facts.Span(n)}
		for _, ch := range kids(n) {
			for _, v := range valueNodes(ch) {
				r.Values = append(r.Values, c.reduce(v))
			}
		}
		fr.f.Returns = append(fr.f.Returns, r)
	case "call_expression":
		if entryCallee(n.Fields["function"]) {
			c.at(fr, block)
			fr.f.Calls = append(fr.f.Calls, facts.GoEntryCall{Call: c.reduce(n), Block: block, Span: facts.Span(n), Hash: contract.ContentHash(c.source[n.Start:n.End])})
		} else {
			// A call of an unknown function (GG-100: a call result, a
			// type assertion, an index, a literal called at once): it may
			// end or block what follows.
			fr.f.Holds = append(fr.f.Holds, calleeHold(n, block))
		}
	case "unary_expression":
		if operator(n) == "<-" {
			// A receive may block forever (GG-151).
			fr.f.Holds = append(fr.f.Holds, facts.GoEntryHold{Kind: facts.GoHoldMayBlock, Block: block, Span: facts.Span(n)})
		}
	case "goto_statement":
		// A goto leaves the body without a proven order (GG-92).
		fr.f.Holds = append(fr.f.Holds, facts.GoEntryHold{Kind: facts.GoHoldGoto, Block: block, Span: facts.Span(n)})
		return
	case "labeled_statement":
		// A labeled loop: `break L` inside targets it (GG-89..GG-91).
		label := facts.Text(n.Fields["label"])
		for _, ch := range n.Children {
			if ch.Kind == "for_statement" {
				if hold := loopHold(ch, label); hold != "" {
					fr.f.Holds = append(fr.f.Holds, facts.GoEntryHold{Kind: hold, Block: block, Span: facts.Span(ch)})
				}
				b := fr.block(facts.GoBlockFor, block, ch)
				for _, x := range ch.Children {
					if x == ch.Fields["body"] {
						c.walkChildren(fr, x, b)
					} else {
						c.walk(fr, x, b)
					}
				}
				continue
			}
			c.walk(fr, ch, block)
		}
		return
	default:
		switch EntryGrammar[n.Kind] {
		case "read", "refuse":
			// A read kind without its own case is walked for what it
			// holds; the refused expression kinds (a conversion, an
			// instantiation taken as a value) are walked too: the
			// occurrences in them refuse the objects they name (uses).
		case "inert":
			return
		default:
			// A kind the audit does not list: the refuse handler.
			fr.f.Holds = append(fr.f.Holds, facts.GoEntryHold{Kind: facts.GoHoldRefused, Detail: n.Kind, Block: block, Span: facts.Span(n)})
		}
	}
	c.walkChildren(fr, n, block)
}

// asyncCall records the call of a go or defer statement in its block: a
// kept call, or a hold for a callee that is no name or selector.
func (c *entryCapture) asyncCall(fr *entryFrame, n *parse.Node, block int) {
	if entryCallee(n.Fields["function"]) {
		c.at(fr, block)
		fr.f.Calls = append(fr.f.Calls, facts.GoEntryCall{Call: c.reduce(n), Block: block, Span: facts.Span(n), Hash: contract.ContentHash(c.source[n.Start:n.End])})
		return
	}
	fr.f.Holds = append(fr.f.Holds, calleeHold(n, block))
}

// calleeHold is the hold of a call whose callee is no name or selector:
// GoHoldMayBlock for a function literal called where it is written,
// parenthesized or not (`func() {..}()`, `(func() {..})()`), starting
// where the literal starts (the link pass finds the literal's record by
// it); GoHoldCall otherwise (T104 verification VF, C3 and A7).
func calleeHold(n *parse.Node, block int) facts.GoEntryHold {
	if lit := literalCallee(n.Fields["function"]); lit != nil {
		span := facts.Span(n)
		ls := facts.Span(lit)
		span.StartLine, span.StartColumn = ls.StartLine, ls.StartColumn
		return facts.GoEntryHold{Kind: facts.GoHoldMayBlock, Block: block, Span: span}
	}
	return facts.GoEntryHold{Kind: facts.GoHoldCall, Block: block, Span: facts.Span(n)}
}

// literalCallee returns the function literal a callee is, parenthesized
// or not (Go specification, "Calls": the function value may be any
// expression), or nil.
func literalCallee(f *parse.Node) *parse.Node {
	for f != nil && f.Kind == "parenthesized_expression" && len(kids(f)) == 1 {
		f = kids(f)[0]
	}
	if f != nil && f.Kind == "func_literal" {
		return f
	}
	return nil
}

// decides reports a left operand of && (the literal false) or || (the
// literal true), parenthesized or not, that decides the result without
// the right operand.
func decides(left *parse.Node, op string) bool {
	for left != nil && left.Kind == "parenthesized_expression" && len(kids(left)) == 1 {
		left = kids(left)[0]
	}
	if left == nil {
		return false
	}
	return op == "&&" && left.Kind == "false" || op == "||" && left.Kind == "true"
}

// loopHold classifies a for statement without condition and without
// range (GG-75, GG-78, GG-93): GoHoldForever when nothing in its body can
// end it (no break targeting it, no goto, return or call), GoHoldMayBlock
// when something may; "" for a loop with a condition or a range.
func loopHold(n *parse.Node, label string) string {
	for _, ch := range n.Children {
		if ch == n.Fields["body"] {
			continue
		}
		switch ch.Kind {
		case "for_clause":
			if ch.Fields["condition"] != nil {
				return ""
			}
		case "comment":
		case "range_clause":
			return ""
		default:
			// A condition expression.
			return ""
		}
	}
	if loopMayEnd(n.Fields["body"], label, 0) {
		return facts.GoHoldMayBlock
	}
	return facts.GoHoldForever
}

// loopMayEnd reports a break targeting the loop (unlabeled outside nested
// loops, switches and selects, or naming its label), a continue naming
// another loop's label (it leaves this one), a goto, a return or a call
// in a loop body, outside function literals.
func loopMayEnd(n *parse.Node, label string, nested int) bool {
	if n == nil {
		return false
	}
	switch n.Kind {
	case "func_literal":
		return false
	case "break_statement":
		target := ""
		for _, ch := range n.Children {
			if ch.Kind == "label_name" {
				target = ch.Text
			}
		}
		if target == "" && nested == 0 || target != "" && target == label {
			return true
		}
	case "continue_statement":
		target := ""
		for _, ch := range n.Children {
			if ch.Kind == "label_name" {
				target = ch.Text
			}
		}
		if target != "" && target != label {
			return true
		}
	case "goto_statement", "return_statement", "call_expression":
		return true
	case "for_statement", "expression_switch_statement", "type_switch_statement", "select_statement":
		nested++
	}
	for _, ch := range n.Children {
		if loopMayEnd(ch, label, nested) {
			return true
		}
	}
	return false
}

// entryCallee reports a callee the payload keeps: a name, a selector, or
// an instantiation of one (f[T], pkg.F[A, B]).
func entryCallee(n *parse.Node) bool {
	if n == nil {
		return false
	}
	switch n.Kind {
	case "identifier", "selector_expression":
		return true
	case "index_expression":
		return entryCallee(n.Fields["operand"])
	case "generic_type":
		return entryCallee(n.Fields["type"])
	}
	return false
}

// bindings records the names a node declares or assigns.
func (c *entryCapture) bindings(fr *entryFrame, n *parse.Node, block int) {
	for _, b := range bindingsOf(n, block) {
		c.at(fr, b.block)
		g := facts.GoBinding{Kind: b.kind, Names: b.names, Block: b.block, Span: facts.Span(b.span)}
		if b.typ != nil {
			t := c.reduce(b.typ)
			g.Type = &t
		}
		for _, v := range b.values {
			g.Values = append(g.Values, c.reduce(v))
		}
		fr.f.Bindings = append(fr.f.Bindings, g)
	}
}

// stores records the targets of an assignment that are not names (a
// selector, an index, a pointer indirection) with their values, paired by
// position; on a value-count mismatch (x.F, y = f()) the value is unknown.
func (c *entryCapture) stores(fr *entryFrame, n *parse.Node, block int) {
	op := ""
	for _, tok := range n.Tokens {
		if strings.HasSuffix(tok, "=") && tok != "==" && tok != "!=" && tok != "<=" && tok != ">=" && tok != ":=" {
			op = tok
			break
		}
	}
	left, right := valueNodes(n.Fields["left"]), valueNodes(n.Fields["right"])
	if op == "" {
		return
	}
	for i, l := range left {
		for l.Kind == "parenthesized_expression" && len(kids(l)) == 1 {
			l = kids(l)[0]
		}
		if nameNode(l) {
			continue
		}
		c.at(fr, block)
		value := facts.GoExpr{Kind: facts.GoUnknown}
		if len(left) == len(right) {
			value = c.reduce(right[i])
		}
		fr.f.Stores = append(fr.f.Stores, facts.GoEntryStore{Target: c.reduce(l), Op: op, Value: value, Block: block, Span: facts.Span(n)})
	}
}

// clauseStores records the targets of a range clause (`for k, x.F =
// range e`) and of a select case's receive (`case a[i] = <-ch:`) that are
// not names as stores (T104 verification VF2, A2): each assigns its target
// as an assignment statement does. The range's elements are not known
// (Value unknown); a receive's value pairs with a single target.
func (c *entryCapture) clauseStores(fr *entryFrame, n *parse.Node, block int) {
	for _, tok := range n.Tokens {
		if tok == ":=" {
			// A declaration: its targets are names.
			return
		}
	}
	left := valueNodes(n.Fields["left"])
	var right []*parse.Node
	if n.Kind == "receive_statement" {
		right = valueNodes(n.Fields["right"])
	}
	for _, l := range left {
		for l.Kind == "parenthesized_expression" && len(kids(l)) == 1 {
			l = kids(l)[0]
		}
		if nameNode(l) {
			continue
		}
		c.at(fr, block)
		value := facts.GoExpr{Kind: facts.GoUnknown}
		if len(left) == 1 && len(right) == 1 {
			value = c.reduce(right[0])
		}
		fr.f.Stores = append(fr.f.Stores, facts.GoEntryStore{Target: c.reduce(l), Op: "=", Value: value, Block: block, Span: facts.Span(n)})
	}
}

// switchOnName starts the record of an expression switch whose tag is a
// name and that has no initializer (GoEntrySwitch, payload version 27);
// nil for any other switch.
func (c *entryCapture) switchOnName(n *parse.Node, block int) *facts.GoEntrySwitch {
	if n.Kind != "expression_switch_statement" || n.Fields["initializer"] != nil {
		return nil
	}
	tag := unparen(n.Fields["value"])
	if tag == nil || tag.Kind != "identifier" {
		return nil
	}
	return &facts.GoEntrySwitch{Tag: tag.Text, TagSpan: facts.Span(tag), Block: block, Span: facts.Span(n)}
}

// clause records one clause of a switch on a name: its case values and
// whether a fallthrough of this switch is written in it (anywhere in it,
// outside nested switches and function literals: an over-approximation
// that only lets control pass to more clauses).
func (c *entryCapture) clause(ch *parse.Node, block int) facts.GoEntryClause {
	cl := facts.GoEntryClause{Block: block, Default: ch.Kind == "default_case"}
	if ch.Kind == "expression_case" {
		for _, v := range valueNodes(ch.Fields["value"]) {
			cl.Values = append(cl.Values, c.reduce(v))
		}
	}
	var falls func(x *parse.Node) bool
	falls = func(x *parse.Node) bool {
		for _, k := range x.Children {
			switch k.Kind {
			case "fallthrough_statement":
				return true
			case "func_literal", "expression_switch_statement", "type_switch_statement":
				continue
			}
			if falls(k) {
				return true
			}
		}
		return false
	}
	cl.Fallthrough = falls(ch)
	return cl
}

// unparen strips parentheses around a single expression.
func unparen(n *parse.Node) *parse.Node {
	for n != nil && n.Kind == "parenthesized_expression" && len(kids(n)) == 1 {
		n = kids(n)[0]
	}
	return n
}

// BuildConditional reports a file that only some build configurations
// select: one with a build constraint line (Build) or a _GOOS / _GOARCH
// file name suffix. A registration in such a file is conditional (T104 EGO
// Revision 1, P3).
func BuildConditional(file string, build []string) bool {
	if len(build) > 0 {
		return true
	}
	goos, goarch := fileNamePort(path.Base(file))
	return goos != "" || goarch != ""
}

// recordScope resolves a name in a record and its enclosing records: the
// innermost record declaring it decides whether the name may hold an
// object (a candidate) at all.
type recordScope struct {
	c     *entryCapture
	index int
}

// candidate reports a name whose occurrences the link pass may need: a
// name no enclosing record declares (a package-level name or an import),
// a parameter, receiver or result, or a local declared by a define or var
// with a value that may be an object (a name, a selector, a call, a
// composite, an address) or with a declared type. A constant, a range or
// type-switch variable, or a result past the first of a multi-value call
// never holds an object the rows read.
func (rs *recordScope) candidate(name string) bool {
	if rs == nil {
		return true
	}
	for i := rs.index; ; {
		f := &rs.c.out.Funcs[i]
		if f.Receiver != nil && f.Receiver.Name == name {
			return true
		}
		for _, prm := range append(append([]facts.GoParam(nil), f.Params...), f.Results...) {
			if prm.Name == name {
				return true
			}
		}
		declared, cand := false, false
		for _, b := range f.Bindings {
			if b.Kind == facts.GoBindAssign || b.Kind == facts.GoBindRangeAssign || b.Kind == facts.GoBindHandler {
				continue
			}
			for j, n := range b.Names {
				if n != name {
					continue
				}
				declared = true
				if b.Kind == facts.GoBindRange && j == 1 && len(b.Values) == 1 && b.Values[0].Kind == facts.GoComposite {
					// The value variable of a range over a composite
					// literal (payload version 27): it may hold an element
					// the rows read (a table of commands).
					cand = true
					continue
				}
				if b.Kind != facts.GoBindDefine && b.Kind != facts.GoBindVar {
					continue
				}
				if b.Type != nil {
					cand = true
				}
				var v *facts.GoExpr
				switch {
				case len(b.Values) == len(b.Names):
					v = &b.Values[j]
				case len(b.Values) == 1 && j == 0:
					v = &b.Values[0]
				}
				if v != nil {
					switch v.Kind {
					case facts.GoIdentifier, facts.GoSelector, facts.GoCall, facts.GoComposite, facts.GoUnary, facts.GoIndex, facts.GoUnknown:
						cand = true
					}
				}
			}
		}
		if declared {
			return cand
		}
		if f.Parent == 0 {
			return true
		}
		i = f.Parent - 1
	}
}

// useContext is where an expression stands for the occurrence rules.
type useContext struct {
	// kind: "callee", "store", "arg", "return", "elem", "addr" or "" (any
	// other position).
	kind string
	// captured marks a callee or argument of a call the payload keeps
	// (in a record, with a name or selector callee), or a store target or
	// return of a record.
	captured bool
	key      string
	typ      *parse.Node
}

// usesOf lists the occurrences of names in n that the payload keeps
// nowhere else (GoEntryUse; T104 EGO Revision 2, P1'). scope is nil at
// package level, where no call, store or return is kept.
func (c *entryCapture) usesOf(n *parse.Node, scope *recordScope) []facts.GoEntryUse {
	var out []facts.GoEntryUse
	inRecord := scope != nil
	var walk func(n *parse.Node, ctx useContext)
	occurrence := func(name string, path []string, n *parse.Node, ctx useContext) {
		if name == "_" || name == "" {
			return
		}
		touch := false
		for _, p := range path {
			touch = touch || entryTouchNames[p]
		}
		if !touch && !scope.candidate(name) {
			return
		}
		switch ctx.kind {
		case "callee":
			if len(path) == 0 || ctx.captured {
				return
			}
		case "store":
			if len(path) > 0 && ctx.captured {
				return
			}
		case "arg", "return":
			// The call's argument or the return value, a name or a
			// selector chain of one, is kept in the call or return.
			if ctx.captured {
				return
			}
		case "elem":
			if len(path) == 0 && ctx.captured {
				return
			}
		}
		u := facts.GoEntryUse{Name: name, Path: path, Call: ctx.kind == "callee", Addr: ctx.kind == "addr", Cmp: ctx.kind == "cmp" || ctx.kind == "tag",
			Read: ctx.kind == "read", Range: ctx.kind == "range", Tag: ctx.kind == "tag", Span: facts.Span(n)}
		if ctx.kind == "elem" {
			u.Key = ctx.key
			if ctx.typ != nil {
				t := reduce(ctx.typ, 0)
				u.Type = &t
			}
		}
		out = append(out, u)
	}
	other := useContext{}
	walkAll := func(n *parse.Node) {
		for _, ch := range kids(n) {
			walk(ch, other)
		}
	}
	walk = func(n *parse.Node, ctx useContext) {
		if n == nil {
			return
		}
		switch n.Kind {
		case "func_literal":
			// Its own record.
			return
		case "identifier":
			occurrence(n.Text, nil, n, ctx)
			return
		case "selector_expression":
			var path []string
			x := n
			for x != nil && x.Kind == "selector_expression" {
				path = append([]string{facts.Text(x.Fields["field"])}, path...)
				x = x.Fields["operand"]
			}
			for x != nil && x.Kind == "parenthesized_expression" && len(kids(x)) == 1 {
				x = kids(x)[0]
			}
			if x != nil && x.Kind == "identifier" {
				occurrence(x.Text, path, n, ctx)
				return
			}
			walk(x, other)
			return
		case "parenthesized_expression":
			if inner := kids(n); len(inner) == 1 {
				walk(inner[0], ctx)
				return
			}
		case "unary_expression":
			if operator(n) == "&" {
				walk(n.Fields["operand"], useContext{kind: "addr"})
				return
			}
			walk(n.Fields["operand"], other)
			return
		case "call_expression":
			captured := inRecord && entryCallee(n.Fields["function"])
			walk(n.Fields["function"], useContext{kind: "callee", captured: captured})
			for _, a := range kids(n.Fields["arguments"]) {
				switch {
				case a.Kind == "variadic_argument":
					walkAll(a)
				case a.Kind == "composite_literal" || a.Kind == "unary_expression" && operator(a) == "&" && a.Fields["operand"] != nil && a.Fields["operand"].Kind == "composite_literal":
					lit := a
					if a.Kind == "unary_expression" {
						lit = a.Fields["operand"]
					}
					c.compositeUses(lit, captured, walk)
				default:
					walk(a, useContext{kind: "arg", captured: captured})
				}
			}
			return
		case "composite_literal":
			c.compositeUses(n, false, walk)
			return
		case "return_statement":
			for _, ch := range kids(n) {
				for _, v := range valueNodes(ch) {
					walk(v, useContext{kind: "return", captured: inRecord})
				}
			}
			return
		case "assignment_statement":
			for _, l := range valueNodes(n.Fields["left"]) {
				for l.Kind == "parenthesized_expression" && len(kids(l)) == 1 {
					l = kids(l)[0]
				}
				if l.Kind == "identifier" {
					continue
				}
				walk(l, useContext{kind: "store", captured: inRecord})
			}
			for _, r := range valueNodes(n.Fields["right"]) {
				walk(r, other)
			}
			return
		case "short_var_declaration", "receive_statement":
			if n.Fields["left"] != nil && n.Fields["right"] != nil {
				if n.Kind == "receive_statement" {
					// A select case's receive assigns its targets: a
					// target that is not a name is a store (VF2 A2).
					for _, l := range valueNodes(n.Fields["left"]) {
						for l.Kind == "parenthesized_expression" && len(kids(l)) == 1 {
							l = kids(l)[0]
						}
						if l.Kind != "identifier" {
							walk(l, useContext{kind: "store", captured: inRecord})
						}
					}
				}
				for _, r := range valueNodes(n.Fields["right"]) {
					walk(r, other)
				}
				return
			}
		case "var_spec":
			for _, v := range valueNodes(n.Fields["value"]) {
				walk(v, other)
			}
			return
		case "range_clause":
			// `for k, x.F = range e` assigns its targets: a target that
			// is not a name is a store, never a read (VF2 A2).
			if l := n.Fields["left"]; l != nil {
				for _, x := range valueNodes(l) {
					for x.Kind == "parenthesized_expression" && len(kids(x)) == 1 {
						x = kids(x)[0]
					}
					if !nameNode(x) {
						walk(x, useContext{kind: "store", captured: inRecord})
					}
				}
			}
			if r := unparen(n.Fields["right"]); r != nil && r.Kind == "composite_literal" {
				// The literal's positional elements are copied to the
				// range variables (payload version 27).
				c.compositeUsesAs(r, false, useContext{kind: "range"}, walk)
				return
			}
			walk(n.Fields["right"], useContext{kind: "read"})
			return
		case "expression_switch_statement":
			// A switch with a tag compares the tag with each case value
			// (==): both are comparisons (payload version 27).
			tag := n.Fields["value"]
			if tag == nil {
				break
			}
			walk(n.Fields["initializer"], other)
			walk(tag, useContext{kind: "tag"})
			for _, ch := range kids(n) {
				if ch == tag || ch == n.Fields["initializer"] {
					continue
				}
				if ch.Kind != "expression_case" {
					walk(ch, other)
					continue
				}
				for _, k := range kids(ch) {
					if k == ch.Fields["value"] {
						for _, v := range valueNodes(k) {
							walk(v, useContext{kind: "cmp"})
						}
						continue
					}
					walk(k, other)
				}
			}
			return
		case "const_declaration", "type_declaration", "parameter_list", "labeled_statement_label", "label_name",
			"type_identifier", "field_identifier", "package_identifier", "qualified_type", "pointer_type", "slice_type", "array_type",
			"map_type", "channel_type", "function_type", "interface_type", "struct_type", "generic_type":
			return
		case "labeled_statement":
			for _, ch := range kids(n) {
				if ch.Kind != "label_name" {
					walk(ch, other)
				}
			}
			return
		case "type_assertion_expression":
			walk(n.Fields["operand"], other)
			return
		case "inc_statement", "dec_statement":
			// x.F++ assigns its operand (VF2 A2): a store.
			for _, x := range kids(n) {
				for x.Kind == "parenthesized_expression" && len(kids(x)) == 1 {
					x = kids(x)[0]
				}
				if !nameNode(x) {
					walk(x, useContext{kind: "store", captured: inRecord})
				}
			}
			return
		case "binary_expression":
			if op := operator(n); op == "==" || op == "!=" {
				walk(n.Fields["left"], useContext{kind: "cmp"})
				walk(n.Fields["right"], useContext{kind: "cmp"})
				return
			}
		case "index_expression":
			// The element is read unless the index expression is assigned
			// to or addressed.
			operand := other
			if ctx.kind != "store" && ctx.kind != "addr" {
				operand = useContext{kind: "read"}
			}
			walk(n.Fields["operand"], operand)
			walk(n.Fields["index"], other)
			return
		case "keyed_element":
			// A keyed element outside a composite (cannot occur).
		default:
			if EntryGrammar[n.Kind] == "inert" {
				return
			}
			// Every other kind (read, refused or not in the audit) is
			// walked: each name in it is an occurrence, which refuses the
			// object it holds unless a row lists it.
		}
		walkAll(n)
	}
	walk(n, other)
	return out
}

// compositeUses walks a composite literal: keyed element values in their
// element context (a direct argument of a captured call is form (c) of
// the occurrence rules), positional elements as any other position.
func (c *entryCapture) compositeUses(lit *parse.Node, inArg bool, walk func(*parse.Node, useContext)) {
	c.compositeUsesAs(lit, inArg, useContext{}, walk)
}

// compositeUsesAs is compositeUses with the context of the literal's own
// positional elements (a range clause's literal: "range").
func (c *entryCapture) compositeUsesAs(lit *parse.Node, inArg bool, positional useContext, walk func(*parse.Node, useContext)) {
	body := lit.Fields["body"]
	for _, el := range kids(body) {
		switch el.Kind {
		case "keyed_element":
			parts := kids(el)
			if len(parts) != 2 {
				continue
			}
			key := ""
			if k := firstChild(parts[0]); k != nil && k.Kind == "identifier" {
				key = k.Text
			} else if parts[0].Kind == "identifier" || parts[0].Kind == "field_identifier" {
				key = parts[0].Text
			} else {
				walk(parts[0], useContext{})
			}
			value := parts[1]
			if value.Kind == "literal_element" {
				if v := firstChild(value); v != nil {
					value = v
				}
			}
			if value.Kind == "literal_value" {
				// A nested untyped composite ({..} inside []T{..}).
				c.compositeUses(&parse.Node{Fields: map[string]*parse.Node{"body": value}}, false, walk)
				continue
			}
			walk(value, useContext{kind: "elem", captured: inArg, key: key, typ: lit.Fields["type"]})
		case "literal_element":
			v := firstChild(el)
			if v != nil && v.Kind == "literal_value" {
				c.compositeUses(&parse.Node{Fields: map[string]*parse.Node{"body": v}}, false, walk)
				continue
			}
			walk(v, positional)
		default:
			walk(el, useContext{})
		}
	}
}
