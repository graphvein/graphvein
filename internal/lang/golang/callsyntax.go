package golang

import (
	"go/ast"
	"go/token"
	"slices"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file writes down what link time needs to know the declared type of
// the value a call starts from (rows GS-T1 to GS-T6 of
// docs/lang/go-structure.md): the types a file declares, what its functions
// return, its package-level names, and the callee of every call with the
// function's own names already replaced by their declarations. It is syntax
// only; callresolve.go decides what a name means and which method is called.
//
// The payload is a list of nodes, each written once and naming its parts by
// their number, so that a receiver used in a hundred calls costs one line.
// Number 0 means "not read": a node that needs an unread part is not
// written, and a call without a node claims nothing. That is the default
// branch: a new form of the language claims nothing until a row reads it.

// The node kinds. A node is one line: its kind, a name where the kind has
// one, and the numbers of its parts.
const (
	nodeName    = 'n' // a name no function declares: package level, import or predeclared
	nodeSelect  = 's' // x.Name
	nodeCall    = 'c' // result i of calling x: "c x i"
	nodeIndex   = 'x' // x[i], or an instantiation F[T], T[A]
	nodeRange   = 'g' // variable i of a range over x: "g x i"
	nodeReceive = 'w' // <-x
	nodeMade    = 'N' // new(x), make(x): "Nnew x"
	nodeStar    = 'p' // *x: a pointer type or a dereference
	nodeAddress = 'r' // &x
	nodeValue   = 'v' // a value of type x
	nodeHeld    = 'k' // what a variable declared with x holds: never the function x itself
	nodeList    = 'a' // []x, [n]x, ...x
	nodeMap     = 'm' // map[x]y
	nodeChan    = 'h' // chan x
	nodeFunc    = 'f' // a function type or signature: its results
	nodeStruct  = 't' // a struct type: its fields
	nodeIface   = 'i' // an interface type: its methods and embedded types
	nodeField   = 'd' // a field, or a method of an interface: "dName x"
	nodeEmbed   = 'e' // an embedded type: "eName x"
)

// The kinds of package-level declarations in facts.GoCalls.Decls, each
// "kind name node"; a method's name is Receiver.Name.
const (
	declType   = 'T'
	declAlias  = 'A'
	declFunc   = 'F'
	declMethod = 'M'
	declValue  = 'V'
)

type callSyntax struct {
	fset   *token.FileSet
	file   *ast.File
	lines  []string
	number map[string]int
	locals map[*ast.Object]int
	// clause is the clause of a type switch the walk is in, by the
	// statement that declares the switch's variable.
	clause map[*ast.AssignStmt]*ast.CaseClause
	// repeated holds, for a constant without a type or value, the
	// declaration it repeats.
	repeated map[*ast.ValueSpec]*ast.ValueSpec
	// lost are the names go/parser does not resolve in the function being
	// read (audit row S9), unclear the variables it declares although Go
	// assigns to another one (S7).
	lost    map[string]bool
	unclear map[*ast.Object]bool
	// receiver are the names in the brackets of the receiver of the method
	// being read: its type parameters. go/parser leaves a name that means
	// one without an object (go.dev/issue/50956, audit row S10).
	receiver map[string]bool
	// open are the variables being written: one that depends on itself is
	// not read (a type switch's variable named in a clause's list, S6b).
	// depth bounds every recursion, whatever the source holds.
	open  map[*ast.Object]bool
	depth int
	// results holds the first result of the calls written so far.
	results map[*ast.CallExpr]int
	// outer are the package's type declarations, params their type
	// parameters. In a `type ( ... )` group go/parser keeps the parameters
	// of one type in scope for the types after it, and takes those types
	// for local ones.
	outer  map[any]bool
	params map[any]*ast.TypeSpec
	// passed are the names handed over as a value, in the order of the text.
	passed []passedName
}

// passedName is a name in the place of an argument, a field or an element.
type passedName struct {
	offset int
	facts.GoPassed
}

// maxCallDepth bounds the recursions over a source's expressions and
// declarations. What lies deeper is not read.
const maxCallDepth = 10000

// calleeSpan is the position of what a call calls. The parsers agree on it
// also where tree-sitter does not know the form of an argument.
type calleeSpan struct{ start, end int }

// goCallee is a call's callee node and where the call ends.
type goCallee struct {
	node int
	end  token.Position
}

// captureCalls returns the file's call payload and the callee node of every
// call in a declared function.
// Beside them it returns the names handed over as a value, without their
// declarations.
func captureCalls(f *ast.File, fset *token.FileSet) (*facts.GoCalls, map[calleeSpan]goCallee, []passedName) {
	c := &callSyntax{fset: fset, file: f, number: map[string]int{}, locals: map[*ast.Object]int{}, clause: map[*ast.AssignStmt]*ast.CaseClause{}, repeated: map[*ast.ValueSpec]*ast.ValueSpec{}, lost: map[string]bool{}, unclear: map[*ast.Object]bool{}, open: map[*ast.Object]bool{}, results: map[*ast.CallExpr]int{}, outer: map[any]bool{}, params: map[any]*ast.TypeSpec{}}
	ast.Inspect(f, func(n ast.Node) bool {
		if g, ok := n.(*ast.GenDecl); ok && g.Tok == token.CONST {
			var last *ast.ValueSpec
			for _, s := range g.Specs {
				v := s.(*ast.ValueSpec)
				if v.Type != nil || len(v.Values) > 0 || last == nil {
					last = v
				}
				c.repeated[v] = last
			}
		}
		return true
	})
	for _, d := range f.Decls {
		if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.TYPE {
			for _, s := range g.Specs {
				t := s.(*ast.TypeSpec)
				c.outer[t] = true
				if t.TypeParams != nil {
					for _, p := range t.TypeParams.List {
						c.params[p] = t
					}
				}
			}
		}
	}
	var decls []string
	declare := func(kind byte, name string, node int) {
		if name != "_" {
			decls = append(decls, string(kind)+name+" "+strconv.Itoa(node))
		}
	}
	spans := map[calleeSpan]goCallee{}
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.GenDecl:
			for _, s := range d.Specs {
				switch s := s.(type) {
				case *ast.TypeSpec:
					kind := byte(declType)
					if s.Assign.IsValid() {
						kind = declAlias
					}
					declare(kind, s.Name.Name, c.expr(s.Type))
				case *ast.ValueSpec:
					for i, name := range s.Names {
						declare(declValue, name.Name, c.valueOf(s, i))
					}
					for _, v := range s.Values {
						c.calls(v, spans)
					}
					clear(c.lost)
				}
			}
		case *ast.FuncDecl:
			c.receiver = receiverTypeNames(d)
			if d.Recv != nil {
				declare(declMethod, receiverBase(d)+"."+d.Name.Name, c.signature(d.Type))
			} else if d.Name.Name != "init" {
				declare(declFunc, d.Name.Name, c.signature(d.Type))
			}
			if d.Body != nil {
				c.calls(d.Body, spans)
				clear(c.lost)
			}
			c.receiver = nil
		}
	}
	return &facts.GoCalls{Nodes: strings.Join(c.lines, "\n"), Decls: strings.Join(decls, "\n")}, spans, c.passed
}

// receiverBase is the name a method's receiver type is written with, "?" for
// a form the compiler rejects.
func receiverBase(d *ast.FuncDecl) string {
	if len(d.Recv.List) != 1 {
		return "?"
	}
	t := ast.Unparen(d.Recv.List[0].Type)
	if star, ok := t.(*ast.StarExpr); ok {
		t = ast.Unparen(star.X)
	}
	switch g := t.(type) {
	case *ast.IndexExpr:
		t = g.X
	case *ast.IndexListExpr:
		t = g.X
	}
	if id, ok := t.(*ast.Ident); ok {
		return id.Name
	}
	return "?"
}

// receiverTypeNames are the type parameters a method's receiver names: A and B
// of func (x *T[A, B]) M().
func receiverTypeNames(d *ast.FuncDecl) map[string]bool {
	if d.Recv == nil || len(d.Recv.List) == 0 {
		return nil
	}
	t := ast.Unparen(d.Recv.List[0].Type)
	if star, ok := t.(*ast.StarExpr); ok {
		t = ast.Unparen(star.X)
	}
	var in []ast.Expr
	switch g := t.(type) {
	case *ast.IndexExpr:
		in = []ast.Expr{g.Index}
	case *ast.IndexListExpr:
		in = g.Indices
	}
	out := map[string]bool{}
	for _, e := range in {
		if id, ok := ast.Unparen(e).(*ast.Ident); ok {
			out[id.Name] = true
		}
	}
	return out
}

// add writes a node once and returns its number.
func (c *callSyntax) add(kind byte, name string, parts ...int) int {
	b := append(make([]byte, 0, 24), kind)
	b = append(b, name...)
	for _, p := range parts {
		b = strconv.AppendInt(append(b, ' '), int64(p), 10)
	}
	line := string(b)
	n, ok := c.number[line]
	if !ok {
		c.lines = append(c.lines, line)
		n = len(c.lines)
		c.number[line] = n
	}
	return n
}

// part writes a node of one part, or nothing when the part is not read.
func (c *callSyntax) part(kind byte, name string, x int, more ...int) int {
	if x == 0 {
		return 0
	}
	return c.add(kind, name, append([]int{x}, more...)...)
}

// calls records the callee of every call below n, following the clauses of
// type switches.
func (c *callSyntax) calls(body ast.Node, spans map[calleeSpan]goCallee) {
	ast.Inspect(body, func(n ast.Node) bool {
		if g, ok := n.(*ast.GenDecl); ok && g.Tok == token.TYPE {
			generic := false
			for _, s := range g.Specs {
				t := s.(*ast.TypeSpec)
				if generic {
					c.lost[t.Name.Name] = true
				}
				generic = generic || t.TypeParams != nil
			}
		}
		return true
	})
	var visit func(ast.Node) bool
	visit = func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.CallExpr:
			c.chain(n)
			if node := c.expr(n.Fun); node != 0 {
				spans[calleeSpan{c.fset.PositionFor(n.Fun.Pos(), false).Offset, c.fset.PositionFor(n.Fun.End(), false).Offset}] = goCallee{node, c.fset.PositionFor(n.End(), false)}
			}
			for _, a := range n.Args {
				c.pass(a, func() string { return written(n.Fun) }, false)
			}
		case *ast.CompositeLit:
			for _, e := range n.Elts {
				if kv, ok := e.(*ast.KeyValueExpr); ok {
					before := len(c.passed)
					if c.pass(kv.Value, func() string { return c.fieldName(n.Type, kv.Key) }, true); len(c.passed) > before {
						if id, ok := kv.Key.(*ast.Ident); ok {
							c.passed[before].Key = id.Name
						}
					}
				} else {
					c.pass(e, func() string { return written(n.Type) }, true)
				}
			}
		case *ast.TypeSwitchStmt:
			symbol, ok := n.Assign.(*ast.AssignStmt)
			if !ok {
				return true
			}
			if n.Init != nil {
				ast.Inspect(n.Init, visit)
			}
			ast.Inspect(symbol.Rhs[0], visit)
			for _, s := range n.Body.List {
				clause := s.(*ast.CaseClause)
				c.clause[symbol] = clause
				c.assignedAgain(symbol, clause)
				for _, s := range clause.Body {
					ast.Inspect(s, visit)
				}
			}
			delete(c.clause, symbol)
			return false
		}
		return true
	}
	ast.Inspect(body, visit)
}

// pass keeps a name, a member chain or an instantiation of one that is handed
// over: only link time knows whether it names a function.
func (c *callSyntax) pass(e ast.Expr, to func() string, field bool) {
	x := ast.Unparen(e)
	switch i := x.(type) {
	case *ast.IndexExpr:
		x = i.X
	case *ast.IndexListExpr:
		x = i.X
	}
	switch x := x.(type) {
	case *ast.Ident:
		if c.local(x) || goPredeclared[x.Name] {
			return // a variable: what it holds may change
		}
	case *ast.SelectorExpr:
	default:
		return
	}
	node := c.expr(e)
	if node == 0 {
		return
	}
	from, end := c.fset.PositionFor(e.Pos(), false), c.fset.PositionFor(e.End(), false)
	c.passed = append(c.passed, passedName{from.Offset, facts.GoPassed{To: to(), Node: node, Field: field,
		Span: contract.Span{StartLine: from.Line, StartColumn: from.Column - 1, EndLine: end.Line, EndColumn: end.Column - 1}}})
}

// written is a name or member chain as the code has it, without type
// arguments and pointers; "" for any other expression.
func written(e ast.Expr) string {
	switch e := e.(type) {
	case *ast.Ident:
		return e.Name
	case *ast.SelectorExpr:
		if x := written(e.X); x != "" {
			return x + "." + e.Sel.Name
		}
		return e.Sel.Name
	case *ast.ParenExpr:
		return written(e.X)
	case *ast.StarExpr:
		return written(e.X)
	case *ast.IndexExpr:
		return written(e.X)
	case *ast.IndexListExpr:
		return written(e.X)
	}
	return ""
}

// fieldName names a field of a struct literal: Command.Action. A key that is
// no name, or a name that a scope of the function or a dot import may declare,
// is the key of a map or an index: "". Link time drops the name of a key that
// the package declares.
func (c *callSyntax) fieldName(typ, key ast.Expr) string {
	id, ok := key.(*ast.Ident)
	if !ok || c.local(id) || goPredeclared[id.Name] || slices.ContainsFunc(c.file.Imports, func(i *ast.ImportSpec) bool { return i.Name != nil && i.Name.Name == "." }) {
		return ""
	}
	switch t := ast.Unparen(literalType(typ)).(type) {
	case *ast.MapType, *ast.ArrayType:
		return ""
	default:
		if name := written(t); name != "" {
			return name + "." + id.Name
		}
	}
	return id.Name
}

// literalType is typ, or an empty name for the literal of an element, whose type
// the literal around it says.
func literalType(typ ast.Expr) ast.Expr {
	if typ == nil {
		return &ast.Ident{}
	}
	return typ
}

// chain writes the calls that a call starts with, a.B() before a.B().C(), so
// that each call of a long chain is read once.
func (c *callSyntax) chain(call *ast.CallExpr) {
	var calls []*ast.CallExpr
	for e := ast.Expr(call); e != nil; {
		switch x := e.(type) {
		case *ast.CallExpr:
			if _, done := c.results[x]; done {
				e = nil
				continue
			}
			calls = append(calls, x)
			e = x.Fun
		case *ast.SelectorExpr:
			e = x.X
		case *ast.ParenExpr:
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.StarExpr:
			e = x.X
		default:
			e = nil
		}
	}
	for i := len(calls) - 1; i >= 0; i-- {
		c.results[calls[i]] = c.result(calls[i], 0)
	}
}

// assignedAgain marks the variables that `n, x := f()` declares for
// go/parser directly in a clause of `switch x := v.(type)`: Go assigns to
// the clause's own x there.
func (c *callSyntax) assignedAgain(symbol *ast.AssignStmt, clause *ast.CaseClause) {
	name := symbol.Lhs[0].(*ast.Ident).Name
	for _, s := range clause.Body {
		for {
			l, ok := s.(*ast.LabeledStmt)
			if !ok {
				break
			}
			s = l.Stmt
		}
		a, ok := s.(*ast.AssignStmt)
		if !ok || a.Tok != token.DEFINE {
			continue
		}
		for _, l := range a.Lhs {
			if id, ok := l.(*ast.Ident); ok && id.Name == name && id.Obj != nil {
				c.unclear[id.Obj] = true
			}
		}
	}
}

// local reports a name a function or a type's parameter list declares.
func (c *callSyntax) local(id *ast.Ident) bool {
	if id.Obj == nil || c.outer[id.Obj.Decl] || c.file.Scope != nil && c.file.Scope.Lookup(id.Name) == id.Obj {
		return false
	}
	t := c.params[id.Obj.Decl]
	return t == nil || id.Pos() < t.End()
}

// expr writes an expression or a type; both have one syntax.
func (c *callSyntax) expr(e ast.Expr) int {
	if c.depth >= maxCallDepth {
		return 0
	}
	c.depth++
	defer func() { c.depth-- }()
	switch e := e.(type) {
	case *ast.ParenExpr:
		return c.expr(e.X)
	case *ast.Ident:
		switch {
		case e.Name == "_" || c.lost[e.Name] || e.Obj == nil && c.receiver[e.Name]:
			return 0
		case goPredeclaredTypes[e.Name] && !c.local(e):
			return 0 // no method to call; a package's own type of the name is not read
		case c.local(e):
			return c.variable(e.Obj)
		}
		return c.add(nodeName, e.Name)
	case *ast.SelectorExpr:
		return c.part(nodeSelect, e.Sel.Name, c.expr(e.X))
	case *ast.StarExpr:
		return c.part(nodeStar, "", c.expr(e.X))
	case *ast.UnaryExpr:
		switch e.Op {
		case token.AND:
			return c.part(nodeAddress, "", c.expr(e.X))
		case token.ARROW:
			return c.part(nodeReceive, "", c.expr(e.X))
		}
	case *ast.SliceExpr:
		return c.expr(e.X)
	case *ast.CompositeLit:
		return c.typed(e.Type)
	case *ast.TypeAssertExpr:
		return c.typed(e.Type)
	case *ast.FuncLit:
		return c.part(nodeValue, "", c.signature(e.Type))
	case *ast.IndexExpr:
		return c.part(nodeIndex, "", c.expr(e.X))
	case *ast.IndexListExpr:
		return c.part(nodeIndex, "", c.expr(e.X))
	case *ast.CallExpr:
		if n, ok := c.results[e]; ok {
			return n
		}
		return c.result(e, 0)
	case *ast.ArrayType:
		return c.part(nodeList, "", c.expr(e.Elt))
	case *ast.Ellipsis:
		return c.part(nodeList, "", c.expr(e.Elt))
	case *ast.ChanType:
		return c.part(nodeChan, "", c.expr(e.Value))
	case *ast.MapType:
		key, value := c.expr(e.Key), c.expr(e.Value)
		if key == 0 && value == 0 {
			return 0
		}
		return c.add(nodeMap, "", key, value)
	case *ast.FuncType:
		return c.signature(e)
	case *ast.StructType:
		return c.add(nodeStruct, "", c.fields(e.Fields)...)
	case *ast.InterfaceType:
		return c.add(nodeIface, "", c.fields(e.Methods)...)
	}
	return 0
}

// typed writes a value of a written type.
func (c *callSyntax) typed(t ast.Expr) int {
	if t == nil {
		return 0
	}
	return c.part(nodeValue, "", c.expr(t))
}

// result writes result i of a call.
func (c *callSyntax) result(e *ast.CallExpr, i int) int {
	if id, ok := ast.Unparen(e.Fun).(*ast.Ident); ok && !c.local(id) && (id.Name == "new" || id.Name == "make") {
		if len(e.Args) == 0 || i != 0 {
			return 0
		}
		return c.part(nodeMade, id.Name, c.expr(e.Args[0]))
	}
	if i == 0 && len(e.Args) == 1 && c.onceValue(e.Fun) {
		// GS-T7: a function that returns what the argument returns.
		if n := c.part(nodeHeld, "", c.expr(e.Args[0])); n != 0 {
			structureTag("GS-T7")
			return n
		}
	}
	return c.part(nodeCall, "", c.expr(e.Fun), i)
}

// onceValue reports sync.OnceValue and sync.OnceValues of the standard
// library.
func (c *callSyntax) onceValue(fun ast.Expr) bool {
	switch f := ast.Unparen(fun).(type) {
	case *ast.IndexExpr:
		fun = f.X
	case *ast.IndexListExpr:
		fun = f.X
	}
	s, ok := ast.Unparen(fun).(*ast.SelectorExpr)
	if !ok || s.Sel.Name != "OnceValue" && s.Sel.Name != "OnceValues" {
		return false
	}
	x, ok := s.X.(*ast.Ident)
	if !ok || c.local(x) {
		return false
	}
	for _, i := range c.file.Imports {
		if i.Path.Value == `"sync"` && (i.Name == nil && x.Name == "sync" || i.Name != nil && i.Name.Name == x.Name) {
			return true
		}
	}
	return false
}

// signature writes the results of a function type, 0 when none is read.
func (c *callSyntax) signature(f *ast.FuncType) int {
	var results []int
	read := false
	if f.Results != nil {
		for _, r := range f.Results.List {
			t := c.expr(r.Type)
			read = read || t != 0
			for range max(1, len(r.Names)) {
				results = append(results, t)
			}
		}
	}
	if !read {
		return 0
	}
	return c.add(nodeFunc, "", results...)
}

// fields writes the fields of a struct type or the elements of an interface
// type. A field whose type is not read is still written: it has its name.
func (c *callSyntax) fields(list *ast.FieldList) []int {
	var out []int
	if list == nil {
		return nil
	}
	for _, f := range list.List {
		t := c.expr(f.Type)
		if len(f.Names) == 0 {
			out = append(out, c.add(nodeEmbed, embeddedName(f.Type), t))
		}
		for _, n := range f.Names {
			if n.Name != "_" {
				out = append(out, c.add(nodeField, n.Name, t))
			}
		}
	}
	return out
}

// embeddedName is the field name of an embedded type: T of T, *T, p.T and
// T[A]; "" for the elements only an interface has.
func embeddedName(t ast.Expr) string {
	switch t := t.(type) {
	case *ast.ParenExpr:
		return embeddedName(t.X)
	case *ast.StarExpr:
		return embeddedName(t.X)
	case *ast.IndexExpr:
		return embeddedName(t.X)
	case *ast.IndexListExpr:
		return embeddedName(t.X)
	case *ast.SelectorExpr:
		return t.Sel.Name
	case *ast.Ident:
		return t.Name
	}
	return ""
}

// valueOf writes name i of a var or const declaration.
func (c *callSyntax) valueOf(s *ast.ValueSpec, i int) int {
	if r := c.repeated[s]; r != nil {
		s = r
	}
	if s.Type != nil {
		return c.typed(s.Type)
	}
	return c.assigned(s.Values, len(s.Names), i)
}

// assigned writes value i of n names assigned from the expressions rhs.
func (c *callSyntax) assigned(rhs []ast.Expr, n, i int) int {
	if len(rhs) == n && i < n {
		return c.expr(rhs[i])
	}
	if len(rhs) != 1 {
		return 0
	}
	x := ast.Unparen(rhs[0])
	if call, ok := x.(*ast.CallExpr); ok {
		return c.result(call, i)
	}
	if i > 0 {
		return 0 // v, ok := m[k], <-c, x.(T)
	}
	return c.expr(x)
}

// variable writes a name a function declares by its declaration: its type,
// or the value it is declared with. A type gives nothing (it has no node).
func (c *callSyntax) variable(o *ast.Object) int {
	if c.unclear[o] || c.open[o] || o.Kind == ast.Typ {
		return 0
	}
	c.open[o] = true
	defer delete(c.open, o)
	if a, ok := o.Decl.(*ast.AssignStmt); ok {
		if clause := c.clause[a]; clause != nil {
			// The variable of a type switch: another one in each clause.
			if len(clause.List) == 1 {
				if id, ok := ast.Unparen(clause.List[0]).(*ast.Ident); !ok || id.Name != "nil" {
					return c.typed(clause.List[0])
				}
			}
			if x, ok := ast.Unparen(a.Rhs[0]).(*ast.TypeAssertExpr); ok {
				return c.expr(x.X)
			}
			return 0
		}
	}
	if n, ok := c.locals[o]; ok {
		return n
	}
	n := 0
	switch d := o.Decl.(type) {
	case *ast.Field:
		n = c.typed(d.Type)
	case *ast.ValueSpec:
		for i, name := range d.Names {
			if name.Obj == o {
				n = c.valueOf(d, i)
				break
			}
		}
	case *ast.AssignStmt:
		for i, l := range d.Lhs {
			if id, ok := l.(*ast.Ident); !ok || id.Obj != o {
				continue
			}
			if u, ok := d.Rhs[0].(*ast.UnaryExpr); ok && u.Op == token.RANGE {
				n = c.part(nodeRange, "", c.expr(u.X), i)
			} else {
				n = c.assigned(d.Rhs, len(d.Lhs), i)
			}
			break
		}
	}
	if _, assigned := o.Decl.(*ast.AssignStmt); assigned && n != 0 {
		structureTag("GS-T2")
	}
	if n != 0 && strings.IndexByte("nsx", c.lines[n-1][0]) >= 0 {
		n = c.add(nodeHeld, "", n)
	}
	c.locals[o] = n
	return n
}
