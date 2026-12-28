package golang

import (
	"go/ast"
	"go/scanner"
	"go/token"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// The outbound HTTP payload (facts.GoOutbound, T119, ADR 0107): the call
// sites a net/http request or an httputil reverse proxy may start from, the
// locals those sites read and the package-level names a file stores to.
// It is syntax only (rule 31): which import a name binds, which receiver is
// an *http.Client and what a URL evaluates to are decided at link time by
// internal/extract/outboundgo under rows OB-GO1..OB-GO6 of
// docs/contract/claims/outbound-http.md.

// outboundImports are the import paths that gate the payload.
var outboundImports = map[string]bool{"net/http": true, "net/http/httputil": true}

// outboundFunctions are the package function names a site may call (the
// package is decided at link time): net/http's request functions and
// registrations, httputil's single-host proxy.
var outboundFunctions = map[string]bool{"Get": true, "Head": true, "Post": true, "PostForm": true, "NewRequest": true, "NewRequestWithContext": true,
	"NewSingleHostReverseProxy": true, "Handle": true}

// outboundMethods are the method names a site may call on a value: the
// *http.Client request methods and a router's Handle (a mount of a proxy).
var outboundMethods = map[string]bool{"Do": true, "Get": true, "Head": true, "Post": true, "PostForm": true, "Handle": true}

// outboundTextLimit bounds an argument text and the text of an
// unreduced expression.
const outboundTextLimit = 240

// captureOutbound returns the outbound payload of a non-test file that
// imports net/http or net/http/httputil, nil for every other file.
func captureOutbound(file string, source []byte, parsed *ast.File, fset *token.FileSet) *facts.GoOutbound {
	if parsed == nil || strings.HasSuffix(file, "_test.go") {
		return nil
	}
	gated := false
	for _, spec := range parsed.Imports {
		p, err := strconv.Unquote(spec.Path.Value)
		gated = gated || err == nil && outboundImports[p]
	}
	if !gated {
		return nil
	}
	c := &outCapture{source: source, fset: fset, stores: map[string]bool{}, owners: map[*facts.GoOutFunc][]int{}, armFor: map[*ast.AssignStmt]*facts.GoOutArm{}, armDone: map[*ast.IfStmt]bool{}}
	out := &facts.GoOutbound{}
	initCount, blankCount := 0, 0
	pkgInit := facts.GoOutFunc{}
	for _, decl := range parsed.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Body == nil || d.Name == nil {
				continue
			}
			name := d.Name.Name
			kind := "function"
			q := name
			receiverType := ""
			if d.Recv != nil {
				kind = "method"
				receiverType = outReceiverType(d.Recv)
				if receiverType == "" {
					continue
				}
				q = receiverType + "." + name
			} else if name == "init" {
				initCount++
				if initCount > 1 {
					q += "@" + strconv.Itoa(initCount)
				}
			} else if name == "_" {
				blankCount++
				if blankCount > 1 {
					q += "@" + strconv.Itoa(blankCount)
				}
			}
			fn := facts.GoOutFunc{Kind: kind, Name: q, ReceiverType: receiverType, Line: fset.Position(d.Pos()).Line}
			c.fn = &fn
			c.scopes = []map[string]int{{}}
			if d.Recv != nil {
				for _, field := range d.Recv.List {
					for _, n := range field.Names {
						if i := c.declare(n, true, field.Type); i > 0 {
							fn.Receiver = i
						}
					}
				}
			}
			c.paramList(d.Type.Params)
			c.fieldList(d.Type.Results)
			c.block(d.Body.List)
			c.fn, c.scopes = nil, nil
			// A function without a site is never read: its locals are
			// read only for its own sites.
			if len(fn.Sites) > 0 {
				out.Funcs = append(out.Funcs, fn)
			}
		case *ast.GenDecl:
			if d.Tok != token.VAR {
				continue
			}
			c.fn = &pkgInit
			c.scopes = []map[string]int{{}}
			for _, spec := range d.Specs {
				vs, ok := spec.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for _, v := range vs.Values {
					c.expr(v)
				}
				for i, n := range vs.Names {
					if n.Name == "_" {
						continue
					}
					v := facts.GoOutVar{Name: n.Name, Line: fset.Position(n.Pos()).Line}
					if vs.Type != nil {
						t := c.reduce(vs.Type, 0)
						v.Type = &t
					}
					switch {
					case len(vs.Values) == len(vs.Names):
						e := c.reduce(vs.Values[i], 0)
						v.Value = &e
					case len(vs.Values) == 1:
						e := c.reduce(vs.Values[0], 0)
						e.Result = i
						v.Value = &e
					}
					out.Vars = append(out.Vars, v)
				}
			}
			c.fn, c.scopes = nil, nil
		}
	}
	if len(pkgInit.Sites) > 0 {
		out.Funcs = append(out.Funcs, pkgInit)
	}
	out.Funcs = keepInvocations(out.Funcs)
	for name := range c.stores {
		out.Stores = append(out.Stores, name)
	}
	sort.Strings(out.Stores)
	return out
}

// outReceiverType reads a method receiver's base type name as the
// structural record does (methodReceiver, row GS-D4): T, *T, T[...] and
// *T[...]; any other form returns "".
func outReceiverType(list *ast.FieldList) string {
	if list == nil || len(list.List) != 1 || len(list.List[0].Names) > 1 {
		return ""
	}
	t := list.List[0].Type
	if s, ok := t.(*ast.StarExpr); ok {
		t = s.X
	}
	switch x := t.(type) {
	case *ast.Ident:
		return x.Name
	case *ast.IndexExpr:
		if id, ok := x.X.(*ast.Ident); ok {
			return id.Name
		}
	case *ast.IndexListExpr:
		if id, ok := x.X.(*ast.Ident); ok {
			return id.Name
		}
	}
	return ""
}

// outCapture walks one declaration with Go's block scoping: every name a
// block declares is a local of the function (one GoOutLocalVar each), so
// that a name written in an expression is read as the local it denotes
// there or, when no enclosing block declares it, as a package-level or
// predeclared name (GoOutFree).
type outCapture struct {
	source []byte
	fset   *token.FileSet
	fn     *facts.GoOutFunc
	scopes []map[string]int
	// depth is the function-literal nesting of the walk; owners holds,
	// per function record, the depth each local was declared at.
	depth  int
	owners map[*facts.GoOutFunc][]int
	stores map[string]bool
	// armFor marks the assignments written directly in an arm of an
	// exhaustive branch statement.
	armFor  map[*ast.AssignStmt]*facts.GoOutArm
	armDone map[*ast.IfStmt]bool
}

func (c *outCapture) push() { c.scopes = append(c.scopes, map[string]int{}) }
func (c *outCapture) pop()  { c.scopes = c.scopes[:len(c.scopes)-1] }

// lookup returns 1 + the local index name denotes, 0 when no enclosing
// block declares it.
func (c *outCapture) lookup(name string) int {
	for i := len(c.scopes) - 1; i >= 0; i-- {
		if v, ok := c.scopes[i][name]; ok {
			return v
		}
	}
	return 0
}

// declare adds a local to the innermost block and returns 1 + its index
// (0 for the blank name).
func (c *outCapture) declare(n *ast.Ident, param bool, typ ast.Expr) int {
	if n == nil || n.Name == "_" {
		return 0
	}
	l := facts.GoOutLocalVar{Name: n.Name, Param: param, Line: c.fset.Position(n.Pos()).Line}
	if typ != nil {
		t := c.reduce(typ, 0)
		l.Type = &t
	}
	c.fn.Locals = append(c.fn.Locals, l)
	c.owners[c.fn] = append(c.owners[c.fn], c.depth)
	i := len(c.fn.Locals)
	c.scopes[len(c.scopes)-1][n.Name] = i
	return i
}

func (c *outCapture) local(i int) *facts.GoOutLocalVar { return &c.fn.Locals[i-1] }

// store records a value stored to a name: a local's value, or a
// package-level name the file changes.
func (c *outCapture) store(n *ast.Ident, value facts.GoOutExpr) {
	if n == nil || n.Name == "_" {
		return
	}
	i := c.lookup(n.Name)
	if i == 0 {
		c.stores[n.Name] = true
		return
	}
	l := c.local(i)
	l.Values = append(l.Values, value)
	if c.owners[c.fn][i-1] != c.depth {
		l.Addr = true
	}
}

// paramList declares a declared function's parameters with their
// positions (GoOutLocalVar.Pos), blank and unnamed ones counted.
func (c *outCapture) paramList(list *ast.FieldList) {
	if list == nil {
		return
	}
	pos := 0
	for _, field := range list.List {
		if len(field.Names) == 0 {
			pos++
			continue
		}
		for _, n := range field.Names {
			pos++
			if i := c.declare(n, true, field.Type); i > 0 {
				c.local(i).Pos = pos
			}
		}
	}
}

func (c *outCapture) fieldList(list *ast.FieldList) {
	if list == nil {
		return
	}
	for _, field := range list.List {
		for _, n := range field.Names {
			c.declare(n, true, field.Type)
		}
	}
}

// block walks a statement list in a scope of its own.
func (c *outCapture) block(list []ast.Stmt) {
	c.push()
	defer c.pop()
	c.stmts(list)
}

// stmts walks a statement list in the current scope and reads the default
// flow of row OB-E3 on the locals the list defines.
func (c *outCapture) stmts(list []ast.Stmt) {
	// ok maps a local defined by `v, ok := ...` in this list to its ok.
	defined := map[int]int{}
	for _, s := range list {
		if i, lit, ok := c.defaultFlow(s, defined); ok {
			c.stmt(s)
			l := c.local(i)
			l.Default, l.HasDefault, l.DefaultLine = lit, true, c.fset.Position(s.Pos()).Line
			continue
		}
		if a, ok := s.(*ast.AssignStmt); ok && a.Tok == token.DEFINE {
			c.stmt(s)
			if len(a.Lhs) >= 1 {
				if id, ok := a.Lhs[0].(*ast.Ident); ok {
					if i := c.scopes[len(c.scopes)-1][id.Name]; i > 0 {
						defined[i] = 0
						if len(a.Lhs) == 2 {
							if okID, ok := a.Lhs[1].(*ast.Ident); ok {
								defined[i] = c.scopes[len(c.scopes)-1][okID.Name]
							}
						}
					}
				}
			}
			continue
		}
		if d, ok := s.(*ast.DeclStmt); ok {
			c.stmt(s)
			if g, ok := d.Decl.(*ast.GenDecl); ok && g.Tok == token.VAR {
				for _, spec := range g.Specs {
					if vs, ok := spec.(*ast.ValueSpec); ok {
						for _, n := range vs.Names {
							if i := c.scopes[len(c.scopes)-1][n.Name]; i > 0 {
								defined[i] = 0
							}
						}
					}
				}
			}
			continue
		}
		c.stmt(s)
	}
}

// defaultFlow matches `if v == "" { v = "lit" }` (also `"" == v`) and
// `if !ok { v = "lit" }` on a local this list defined earlier (ok the
// second name of its definition): no init, no else, one assignment.
func (c *outCapture) defaultFlow(s ast.Stmt, defined map[int]int) (int, string, bool) {
	ifs, ok := s.(*ast.IfStmt)
	if !ok || ifs.Init != nil || ifs.Else != nil || len(ifs.Body.List) != 1 {
		return 0, "", false
	}
	a, ok := ifs.Body.List[0].(*ast.AssignStmt)
	if !ok || a.Tok != token.ASSIGN || len(a.Lhs) != 1 || len(a.Rhs) != 1 {
		return 0, "", false
	}
	target, ok := a.Lhs[0].(*ast.Ident)
	lit, ok2 := a.Rhs[0].(*ast.BasicLit)
	if !ok || !ok2 || lit.Kind != token.STRING {
		return 0, "", false
	}
	value, err := strconv.Unquote(lit.Value)
	if err != nil {
		return 0, "", false
	}
	i := c.scopes[len(c.scopes)-1][target.Name]
	okLocal, isDefined := defined[i]
	if i == 0 || !isDefined {
		return 0, "", false
	}
	switch cond := ifs.Cond.(type) {
	case *ast.BinaryExpr:
		if cond.Op != token.EQL {
			return 0, "", false
		}
		x, y := cond.X, cond.Y
		if isEmptyString(x) {
			x, y = y, x
		}
		id, ok := x.(*ast.Ident)
		if !ok || id.Name != target.Name || !isEmptyString(y) {
			return 0, "", false
		}
	case *ast.UnaryExpr:
		id, ok := cond.X.(*ast.Ident)
		if cond.Op != token.NOT || !ok || okLocal == 0 || c.scopes[len(c.scopes)-1][id.Name] != okLocal {
			return 0, "", false
		}
	default:
		return 0, "", false
	}
	return i, value, true
}

func isEmptyString(e ast.Expr) bool {
	lit, ok := e.(*ast.BasicLit)
	return ok && lit.Kind == token.STRING && (lit.Value == `""` || lit.Value == "``")
}

func (c *outCapture) stmt(s ast.Stmt) {
	switch x := s.(type) {
	case nil:
	case *ast.BlockStmt:
		c.block(x.List)
	case *ast.AssignStmt:
		c.assign(x)
	case *ast.DeclStmt:
		g, ok := x.Decl.(*ast.GenDecl)
		if !ok {
			return
		}
		for _, spec := range g.Specs {
			switch sp := spec.(type) {
			case *ast.ValueSpec:
				for _, v := range sp.Values {
					c.expr(v)
				}
				var values []facts.GoOutExpr
				for i := range sp.Names {
					switch {
					case len(sp.Values) == len(sp.Names):
						values = append(values, c.reduce(sp.Values[i], 0))
					case len(sp.Values) == 1:
						v := c.reduce(sp.Values[0], 0)
						v.Result = i
						values = append(values, v)
					case len(sp.Values) == 0 && g.Tok == token.VAR:
						// The zero value: a var with no value.
						values = append(values, facts.GoOutExpr{Kind: facts.GoOutOther, Text: "zero"})
					default:
						values = append(values, facts.GoOutExpr{Kind: facts.GoOutOther})
					}
				}
				for i, n := range sp.Names {
					if j := c.declare(n, false, sp.Type); j > 0 {
						c.local(j).Values = append(c.local(j).Values, values[i])
					}
				}
			case *ast.TypeSpec:
				c.declare(sp.Name, false, nil)
			}
		}
	case *ast.IfStmt:
		c.markIfArms(x)
		c.push()
		c.stmt(x.Init)
		c.expr(x.Cond)
		c.stmt(x.Body)
		c.stmt(x.Else)
		c.pop()
	case *ast.ForStmt:
		c.push()
		c.stmt(x.Init)
		c.expr(x.Cond)
		c.stmt(x.Post)
		c.stmt(x.Body)
		c.pop()
	case *ast.RangeStmt:
		c.expr(x.X)
		c.push()
		for _, e := range []ast.Expr{x.Key, x.Value} {
			id, ok := e.(*ast.Ident)
			switch {
			case e == nil:
			case x.Tok == token.DEFINE && ok:
				if j := c.declare(id, false, nil); j > 0 {
					c.local(j).Values = append(c.local(j).Values, facts.GoOutExpr{Kind: facts.GoOutOther, Text: "range"})
				}
			default:
				c.target(e, facts.GoOutExpr{Kind: facts.GoOutOther, Text: "range"})
			}
		}
		c.stmt(x.Body)
		c.pop()
	case *ast.SwitchStmt:
		c.markSwitchArms(x)
		c.push()
		c.stmt(x.Init)
		c.expr(x.Tag)
		c.clauses(x.Body, nil)
		c.pop()
	case *ast.TypeSwitchStmt:
		c.push()
		c.stmt(x.Init)
		var alias *ast.Ident
		if a, ok := x.Assign.(*ast.AssignStmt); ok && len(a.Lhs) == 1 && len(a.Rhs) == 1 {
			alias, _ = a.Lhs[0].(*ast.Ident)
			c.expr(a.Rhs[0])
		} else if e, ok := x.Assign.(*ast.ExprStmt); ok {
			c.expr(e.X)
		}
		c.clauses(x.Body, alias)
		c.pop()
	case *ast.SelectStmt:
		for _, cl := range x.Body.List {
			cc, ok := cl.(*ast.CommClause)
			if !ok {
				continue
			}
			c.push()
			c.stmt(cc.Comm)
			c.stmts(cc.Body)
			c.pop()
		}
	case *ast.LabeledStmt:
		c.stmt(x.Stmt)
	case *ast.ExprStmt:
		c.expr(x.X)
	case *ast.GoStmt:
		c.expr(x.Call)
	case *ast.DeferStmt:
		c.expr(x.Call)
	case *ast.ReturnStmt:
		for _, e := range x.Results {
			c.alias(e)
			c.expr(e)
		}
	case *ast.SendStmt:
		c.expr(x.Chan)
		c.alias(x.Value)
		c.expr(x.Value)
	case *ast.IncDecStmt:
		c.expr(x.X)
		c.target(x.X, facts.GoOutExpr{Kind: facts.GoOutOther, Text: "incdec"})
	}
}

// clauses walks the case clauses of a switch, each in a scope of its own;
// a type switch's alias is declared in every clause.
func (c *outCapture) clauses(body *ast.BlockStmt, alias *ast.Ident) {
	if body == nil {
		return
	}
	for _, cl := range body.List {
		cc, ok := cl.(*ast.CaseClause)
		if !ok {
			continue
		}
		for _, e := range cc.List {
			c.expr(e)
		}
		c.push()
		if alias != nil {
			if j := c.declare(alias, false, nil); j > 0 {
				c.local(j).Values = append(c.local(j).Values, facts.GoOutExpr{Kind: facts.GoOutOther, Text: "type switch"})
			}
		}
		c.stmts(cc.Body)
		c.pop()
	}
}

// assign walks an assignment: the values first (their sites and literals),
// then the stores, so that a site whose result is stored knows its name.
func (c *outCapture) assign(a *ast.AssignStmt) {
	before := len(c.fn.Sites)
	for _, e := range a.Rhs {
		c.alias(e)
		c.expr(e)
	}
	arm := c.armFor[a]
	if a.Tok != token.ASSIGN {
		arm = nil
	}
	values := make([]facts.GoOutExpr, len(a.Lhs))
	for i := range a.Lhs {
		switch {
		case a.Tok == token.ADD_ASSIGN && len(a.Rhs) == 1:
			left, right := c.reduce(a.Lhs[0], 1), c.reduce(a.Rhs[0], 1)
			values[i] = facts.GoOutExpr{Kind: facts.GoOutAdd, Left: &left, Right: &right}
		case a.Tok != token.DEFINE && a.Tok != token.ASSIGN:
			values[i] = facts.GoOutExpr{Kind: facts.GoOutOther, Text: a.Tok.String()}
		case len(a.Rhs) == len(a.Lhs):
			values[i] = c.reduce(a.Rhs[i], 0)
		case len(a.Rhs) == 1:
			values[i] = c.reduce(a.Rhs[0], 0)
			values[i].Result = i
		default:
			values[i] = facts.GoOutExpr{Kind: facts.GoOutOther}
		}
	}
	for i := range values {
		values[i].Arm = arm
	}
	for i, e := range a.Lhs {
		id, isIdent := e.(*ast.Ident)
		if a.Tok == token.DEFINE && isIdent {
			if j := c.scopes[len(c.scopes)-1][id.Name]; j > 0 {
				// A redeclared name of the same block: a store.
				c.store(id, values[i])
				continue
			}
			if j := c.declare(id, false, nil); j > 0 {
				c.local(j).Values = append(c.local(j).Values, values[i])
			}
			continue
		}
		c.target(e, values[i])
	}
	// The site whose first result the first name receives.
	if len(a.Rhs) == 1 && len(a.Lhs) >= 1 && len(c.fn.Sites) > before {
		// The call's own site: the first site of the value (an
		// argument's call, a wrapper's invocation included, comes after
		// it).
		call, ok := a.Rhs[0].(*ast.CallExpr)
		first := &c.fn.Sites[before]
		if id, isIdent := a.Lhs[0].(*ast.Ident); ok && isIdent && first.Span == c.span(call) {
			first.Assign = c.lookup(id.Name)
			first.Arm = arm
		}
	}
}

// target records a store through an assignment's left operand.
func (c *outCapture) target(e ast.Expr, value facts.GoOutExpr) {
	switch x := e.(type) {
	case *ast.Ident:
		c.store(x, value)
	case *ast.ParenExpr:
		c.target(x.X, value)
	case *ast.StarExpr:
		// *v = e: a store through the name's pointer (row OB-GO5's
		// local, T126 review 2, V5).
		c.aliasRoot(x.X)
		c.expr(x.X)
	case *ast.SelectorExpr:
		if id, ok := x.X.(*ast.Ident); ok {
			if i := c.lookup(id.Name); i > 0 {
				l := c.local(i)
				l.Fields = append(l.Fields, x.Sel.Name)
			}
		}
		c.expr(x.X)
	default:
		c.expr(e)
	}
}

// expr walks an expression for its sites, function literals and address
// operations.
func (c *outCapture) expr(e ast.Expr) {
	if e == nil {
		return
	}
	ast.Inspect(e, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit:
			c.depth++
			c.push()
			c.fieldList(x.Type.Params)
			c.fieldList(x.Type.Results)
			c.block(x.Body.List)
			c.pop()
			c.depth--
			return false
		case *ast.CompositeLit:
			for _, el := range x.Elts {
				if kv, ok := el.(*ast.KeyValueExpr); ok {
					el = kv.Value
				}
				c.alias(el)
			}
		case *ast.UnaryExpr:
			if x.Op == token.AND {
				if _, ok := x.X.(*ast.SelectorExpr); ok {
					// &v.F: a field of the name written through a
					// pointer (V5).
					c.aliasRoot(x.X)
				}
				if id, ok := x.X.(*ast.Ident); ok {
					if i := c.lookup(id.Name); i > 0 {
						c.local(i).Addr = true
					} else {
						c.stores[id.Name] = true
					}
				}
			}
		case *ast.CallExpr:
			c.site(x)
			c.passed(x)
		}
		return true
	})
}

// passed records, for each local passed as a whole argument, the callee
// text (PassedTo); a Do call is a site of its own.
func (c *outCapture) passed(call *ast.CallExpr) {
	if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Do" {
		return
	}
	callee := ""
	for _, a := range call.Args {
		id, ok := a.(*ast.Ident)
		if !ok {
			continue
		}
		i := c.lookup(id.Name)
		if i == 0 {
			continue
		}
		if callee == "" {
			callee = c.compact(call.Fun)
		}
		l := c.local(i)
		seen := false
		for _, p := range l.PassedTo {
			seen = seen || p == callee
		}
		if !seen && len(l.PassedTo) < 4 {
			l.PassedTo = append(l.PassedTo, callee)
		}
	}
}

// markIfArms marks the assignments written directly in each arm of an
// if/else chain that ends in a plain else (exactly one arm runs). The
// chain is marked once, from its first if.
func (c *outCapture) markIfArms(x *ast.IfStmt) {
	if c.marked(x) {
		return
	}
	var bodies []*ast.BlockStmt
	chain := []*ast.IfStmt{}
walk:
	for cur := x; ; {
		chain = append(chain, cur)
		bodies = append(bodies, cur.Body)
		switch e := cur.Else.(type) {
		case *ast.IfStmt:
			cur = e
		case *ast.BlockStmt:
			bodies = append(bodies, e)
			break walk
		default:
			// No final else: the statement may run no arm.
			bodies = nil
			break walk
		}
	}
	for _, i := range chain {
		c.armDone[i] = true
	}
	c.markArms(x, bodies)
}

// markSwitchArms marks the arms of a switch with a tag whose case values
// are all literals, with a default clause and no fallthrough.
func (c *outCapture) markSwitchArms(x *ast.SwitchStmt) {
	if x.Tag == nil || x.Body == nil {
		return
	}
	var bodies []*ast.BlockStmt
	hasDefault := false
	for _, cl := range x.Body.List {
		cc, ok := cl.(*ast.CaseClause)
		if !ok {
			return
		}
		if cc.List == nil {
			hasDefault = true
		}
		for _, e := range cc.List {
			if _, lit := e.(*ast.BasicLit); !lit {
				return
			}
		}
		if n := len(cc.Body); n > 0 {
			if b, ok := cc.Body[n-1].(*ast.BranchStmt); ok && b.Tok == token.FALLTHROUGH {
				return
			}
		}
		bodies = append(bodies, &ast.BlockStmt{List: cc.Body})
	}
	if !hasDefault {
		return
	}
	c.markArms(x, bodies)
}

func (c *outCapture) markArms(stmt ast.Stmt, bodies []*ast.BlockStmt) {
	if len(bodies) < 2 {
		return
	}
	line, end := c.fset.Position(stmt.Pos()).Line, c.fset.Position(stmt.End()).Line
	for k, b := range bodies {
		arm := &facts.GoOutArm{Line: line, End: end, Arm: k + 1, Arms: len(bodies)}
		for _, s := range b.List {
			if a, ok := s.(*ast.AssignStmt); ok {
				c.armFor[a] = arm
			}
		}
	}
}

// marked reports whether an if statement was marked as part of a chain
// already (an else-if is walked as its own statement).
func (c *outCapture) marked(x *ast.IfStmt) bool { return c.armDone[x] }

// site records a call named like a request function or method.
func (c *outCapture) site(call *ast.CallExpr) {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		if id, ok := call.Fun.(*ast.Ident); ok && c.lookup(id.Name) == 0 {
			// F(...): a wrapper's invocation when the file declares F
			// with a site.
			c.invoke(call, id.Name)
		}
		return
	}
	name := sel.Sel.Name
	id, isIdent := sel.X.(*ast.Ident)
	free := isIdent && c.lookup(id.Name) == 0
	if !(free && outboundFunctions[name]) && !outboundMethods[name] {
		if isIdent && !free {
			// x.M(...) on a local: a wrapper's invocation when the file
			// declares M with a site (kept by invocations).
			c.invoke(call, name)
		}
		return
	}
	if !free && name == "Get" && !clientShaped(sel.X) {
		return
	}
	s := facts.GoOutSite{Callee: c.reduce(call.Fun, 0), Closure: c.depth > 0, Span: c.span(call), Hash: contract.ContentHash(c.text(call))}
	for _, a := range call.Args {
		s.Args = append(s.Args, c.reduce(a, 0))
		s.Texts = append(s.Texts, c.compact(a))
	}
	if call.Ellipsis.IsValid() && len(s.Args) > 0 {
		s.Args[len(s.Args)-1].Ellipsis = true
	}
	c.fn.Sites = append(c.fn.Sites, s)
}

// invoke records a call that may invoke a wrapper the file declares
// (GoOutSite.Invoke); invocations of names that hold no site are dropped
// when the file is done (keepInvocations).
func (c *outCapture) invoke(call *ast.CallExpr, name string) {
	if len(call.Args) == 0 {
		return
	}
	s := facts.GoOutSite{Callee: c.reduce(call.Fun, 0), Closure: c.depth > 0, Invoke: true, Span: c.span(call), Hash: contract.ContentHash(c.text(call))}
	for _, a := range call.Args {
		s.Args = append(s.Args, c.reduce(a, 0))
		s.Texts = append(s.Texts, c.compact(a))
	}
	if call.Ellipsis.IsValid() && len(s.Args) > 0 {
		s.Args[len(s.Args)-1].Ellipsis = true
	}
	c.fn.Sites = append(c.fn.Sites, s)
}

// keepInvocations keeps the invocations of the functions and methods
// the file declares that hold a request site, or an invocation kept
// before (three levels of wrappers at most), and drops every other
// invocation and the records left without a site.
func keepInvocations(funcs []facts.GoOutFunc) []facts.GoOutFunc {
	short := func(fn *facts.GoOutFunc) string {
		if i := strings.LastIndex(fn.Name, "."); i >= 0 {
			return fn.Name[i+1:]
		}
		return fn.Name
	}
	calls := map[string]bool{}
	for i := range funcs {
		for _, s := range funcs[i].Sites {
			if !s.Invoke && funcs[i].Kind != "" {
				calls[short(&funcs[i])] = true
			}
		}
	}
	for level := 1; level < 3; level++ {
		next := map[string]bool{}
		for i := range funcs {
			for _, s := range funcs[i].Sites {
				if s.Invoke && calls[s.Callee.Name] && funcs[i].Kind != "" {
					next[short(&funcs[i])] = true
				}
			}
		}
		for k := range next {
			calls[k] = true
		}
	}
	var out []facts.GoOutFunc
	for _, fn := range funcs {
		var sites []facts.GoOutSite
		for _, s := range fn.Sites {
			if !s.Invoke || calls[s.Callee.Name] {
				sites = append(sites, s)
			}
		}
		fn.Sites = sites
		if len(sites) > 0 {
			out = append(out, fn)
		}
	}
	return out
}

// clientShaped reports whether a Get receiver may be a client value: a
// name, or a selector of a field not named like the net/http header,
// URL and form values (r.Header.Get, r.URL.Query().Get, r.Form.Get), so
// that handler files keep no site per header read. Dropping a site claims
// nothing (the call stays row OB-U).
func clientShaped(x ast.Expr) bool {
	switch v := x.(type) {
	case *ast.Ident:
		return true
	case *ast.SelectorExpr:
		switch v.Sel.Name {
		case "Header", "Trailer", "URL", "Form", "PostForm", "Values", "Query":
			return false
		}
		return clientShaped(v.X)
	case *ast.ParenExpr:
		return clientShaped(v.X)
	}
	return false
}

// reduce gives the reduced form of an expression (GoOutExpr).
func (c *outCapture) reduce(e ast.Expr, depth int) facts.GoOutExpr {
	if e == nil {
		return facts.GoOutExpr{Kind: facts.GoOutOther}
	}
	if depth > facts.GoMaxDepth {
		return facts.GoOutExpr{Kind: facts.GoOutOther, Text: c.compact(e)}
	}
	sub := func(x ast.Expr) *facts.GoOutExpr {
		v := c.reduce(x, depth+1)
		return &v
	}
	switch x := e.(type) {
	case *ast.BasicLit:
		switch x.Kind {
		case token.STRING:
			if v, err := strconv.Unquote(x.Value); err == nil {
				return facts.GoOutExpr{Kind: facts.GoOutString, Value: v}
			}
		case token.INT:
			return facts.GoOutExpr{Kind: facts.GoOutInt, Value: x.Value}
		}
	case *ast.Ident:
		if x.Name == "_" {
			break
		}
		if i := c.lookup(x.Name); i > 0 {
			return facts.GoOutExpr{Kind: facts.GoOutLocal, Name: x.Name, Local: i}
		}
		return facts.GoOutExpr{Kind: facts.GoOutFree, Name: x.Name}
	case *ast.ParenExpr:
		return c.reduce(x.X, depth)
	case *ast.SelectorExpr:
		return facts.GoOutExpr{Kind: facts.GoOutSelect, Name: x.Sel.Name, X: sub(x.X)}
	case *ast.CallExpr:
		out := facts.GoOutExpr{Kind: facts.GoOutCall, X: sub(x.Fun), Ellipsis: x.Ellipsis.IsValid()}
		for _, a := range x.Args {
			out.Args = append(out.Args, c.reduce(a, depth+1))
		}
		return out
	case *ast.BinaryExpr:
		if x.Op == token.ADD {
			return facts.GoOutExpr{Kind: facts.GoOutAdd, Left: sub(x.X), Right: sub(x.Y)}
		}
	case *ast.UnaryExpr:
		if x.Op == token.AND {
			return facts.GoOutExpr{Kind: facts.GoOutAddr, X: sub(x.X)}
		}
	case *ast.StarExpr:
		return facts.GoOutExpr{Kind: facts.GoOutStar, X: sub(x.X)}
	case *ast.CompositeLit:
		if x.Type != nil {
			out := facts.GoOutExpr{Kind: facts.GoOutComposite, X: sub(x.Type)}
			if t, ok := x.Type.(*ast.SelectorExpr); ok && t.Sel.Name == "URL" {
				for _, el := range x.Elts {
					out.Args = append(out.Args, c.urlField(el, depth))
				}
			}
			return out
		}
	case *ast.FuncLit:
		return facts.GoOutExpr{Kind: facts.GoOutFuncLit}
	}
	return facts.GoOutExpr{Kind: facts.GoOutOther, Text: c.compact(e)}
}

// urlField is one element of a url.URL literal (GoOutField).
func (c *outCapture) urlField(e ast.Expr, depth int) facts.GoOutExpr {
	out := facts.GoOutExpr{Kind: facts.GoOutField}
	kv, ok := e.(*ast.KeyValueExpr)
	if !ok {
		return out
	}
	if key, ok := kv.Key.(*ast.Ident); ok {
		out.Name = key.Name
	}
	switch out.Name {
	case "Scheme", "Host", "Path":
		v := c.reduce(kv.Value, depth+1)
		out.X = &v
	}
	return out
}

func (c *outCapture) span(n ast.Node) contract.Span {
	start, end := c.fset.Position(n.Pos()), c.fset.Position(n.End())
	return contract.Span{StartLine: start.Line, StartColumn: start.Column - 1, EndLine: end.Line, EndColumn: end.Column - 1}
}

func (c *outCapture) text(n ast.Node) []byte {
	start, end := c.fset.Position(n.Pos()).Offset, c.fset.Position(n.End()).Offset
	if start < 0 || end > len(c.source) || start > end {
		return nil
	}
	return c.source[start:end]
}

// compact is an expression's source text without white space and
// comments between its tokens (one space between two words), bounded by
// outboundTextLimit.
func (c *outCapture) compact(n ast.Node) string {
	src := c.text(n)
	fs := token.NewFileSet()
	var s scanner.Scanner
	s.Init(fs.AddFile("", -1, len(src)), src, nil, 0)
	var b strings.Builder
	prevWord := false
	for {
		_, tok, lit := s.Scan()
		if tok == token.EOF {
			break
		}
		if tok == token.SEMICOLON && lit == "\n" {
			continue
		}
		text := lit
		if text == "" {
			text = tok.String()
		}
		word := tok.IsKeyword() || tok.IsLiteral()
		if word && prevWord {
			b.WriteByte(' ')
		}
		b.WriteString(text)
		prevWord = word
		if b.Len() > outboundTextLimit {
			break
		}
	}
	out := b.String()
	if len(out) > outboundTextLimit {
		out = out[:outboundTextLimit] + "..."
	}
	return out
}

// alias marks a local read as a whole value (GoOutLocalVar.Alias, row
// OB-GO5, T126 review 2, V5): copied by an assignment, returned, sent or
// put in a composite literal; another name may then change what it points
// to.
func (c *outCapture) alias(e ast.Expr) {
	for {
		p, ok := e.(*ast.ParenExpr)
		if !ok {
			break
		}
		e = p.X
	}
	if id, ok := e.(*ast.Ident); ok {
		if i := c.lookup(id.Name); i > 0 {
			c.local(i).Alias = true
		}
	}
}

// aliasRoot marks the local a selector, index or star chain starts at
// (&v.F, *v = e).
func (c *outCapture) aliasRoot(e ast.Expr) {
	for {
		switch x := e.(type) {
		case *ast.ParenExpr:
			e = x.X
		case *ast.SelectorExpr:
			e = x.X
		case *ast.StarExpr:
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.Ident:
			if i := c.lookup(x.Name); i > 0 {
				c.local(i).Alias = true
			}
			return
		default:
			return
		}
	}
}
