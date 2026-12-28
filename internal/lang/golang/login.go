package golang

import (
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// loginName matches the functions kept for login checks although they take
// no request: helpers a middleware asks for a user, a token or a right.
var loginName = regexp.MustCompile(`(?i)(auth|token|session|user|jwt|login|credential|key|cookie|verify|valid|perm|admin|role|principal|identity|bearer|unauthor|forbid|abort|deny|error|respond|reply|json)`)

// maxLoginNodes bounds one kept body; a longer one is cut (LoginFunction.
// Cut), which never decides a state.
const maxLoginNodes = 4000

// captureLogin lowers the functions of a file that may take part in a login
// check: every function whose signature names the request or a handler, and
// the helpers loginName matches.
func captureLogin(file *ast.File, fset *token.FileSet) *facts.LoginSyntax {
	c := &loginCapture{fset: fset, out: &facts.LoginSyntax{Version: facts.LoginVersion}}
	holds := holders(file)
	for _, d := range file.Decls {
		if g, ok := d.(*ast.GenDecl); ok && g.Tok == token.CONST {
			c.consts(g)
			continue
		}
		fn, ok := d.(*ast.FuncDecl)
		if !ok {
			c.literals(d)
			continue
		}
		if fn.Body == nil {
			continue
		}
		if !loginSignature(fn.Type) && !loginName.MatchString(fn.Name.Name) && !holds[strings.TrimPrefix(astReceiver(fn), "*")] {
			c.literals(fn.Body)
			continue
		}
		recv := ""
		if fn.Recv != nil && len(fn.Recv.List) == 1 && len(fn.Recv.List[0].Names) == 1 {
			recv = fn.Recv.List[0].Names[0].Name
		}
		c.function(facts.LoginFunction{Name: fn.Name.Name, Class: astReceiver(fn), Recv: recv}, fn.Type, fn.Body, fn.Pos())
	}
	c.settings(file)
	if len(c.out.Functions) == 0 && len(c.out.Consts) == 0 && len(c.out.Empty) == 0 && len(c.out.Conditions) == 0 {
		return nil
	}
	return c.out
}

// settings keeps the settings with an empty default and the conditions under
// which middleware is registered.
func (c *loginCapture) settings(file *ast.File) {
	ast.Inspect(file, func(n ast.Node) bool {
		switch s := n.(type) {
		case *ast.CallExpr:
			f, ok := s.Fun.(*ast.SelectorExpr)
			if !ok || f.Sel.Name != "SetDefault" || len(s.Args) != 2 {
				return true
			}
			key, okKey := s.Args[0].(*ast.BasicLit)
			value, okValue := s.Args[1].(*ast.BasicLit)
			if okKey && okValue && key.Kind == token.STRING && (value.Value == `""` || value.Value == "``") {
				if name, err := strconv.Unquote(key.Value); err == nil {
					c.out.Empty = append(c.out.Empty, name)
				}
			}
		case *ast.IfStmt:
			uses := false
			ast.Inspect(s.Body, func(n ast.Node) bool {
				if call, ok := n.(*ast.CallExpr); ok {
					if f, ok := call.Fun.(*ast.SelectorExpr); ok && f.Sel.Name == "Use" {
						uses = true
					}
				}
				return !uses
			})
			if text := types.ExprString(s.Cond); uses && s.Init == nil && len(text) <= 120 && !strings.Contains(text, "(func") {
				c.out.Conditions = append(c.out.Conditions, facts.LoginCondition{From: c.fset.Position(s.Body.Pos()).Line, To: c.fset.Position(s.Body.End()).Line, Text: text})
			}
		}
		return true
	})
}

// literals keeps the function literals under n that take a request or a
// handler (a middleware written in a registration).
func (c *loginCapture) literals(n ast.Node) {
	ast.Inspect(n, func(n ast.Node) bool {
		if lit, ok := n.(*ast.FuncLit); ok && loginSignature(lit.Type) {
			c.function(facts.LoginFunction{}, lit.Type, lit.Body, lit.Pos())
			return false
		}
		return true
	})
}

// consts keeps literal constants and the names a plain iota numbers.
func (c *loginCapture) consts(g *ast.GenDecl) {
	numbered := false
	for i, sp := range g.Specs {
		v, ok := sp.(*ast.ValueSpec)
		if !ok {
			continue
		}
		if len(v.Values) > 0 {
			id, isName := v.Values[0].(*ast.Ident)
			numbered = isName && id.Name == "iota" && len(v.Values) == 1
		}
		for k, n := range v.Names {
			var x facts.LoginExpr
			switch {
			case numbered && k == 0:
				x = facts.LoginExpr{K: facts.LoginNumber, N: strconv.Itoa(i)}
			case k < len(v.Values):
				if x = c.expr(v.Values[k]); x.K != facts.LoginString && x.K != facts.LoginNumber {
					continue
				}
			default:
				continue
			}
			if c.out.Consts == nil {
				c.out.Consts = map[string]facts.LoginExpr{}
			}
			c.out.Consts[n.Name] = x
		}
	}
}

// object lowers a composite literal of a named type to its written fields;
// the others are not known ("...").
func (c *loginCapture) object(e *ast.CompositeLit) (facts.LoginExpr, bool) {
	switch t := e.Type.(type) {
	case *ast.Ident:
	case *ast.SelectorExpr:
		if t.Sel.Name == "H" || t.Sel.Name == "Map" {
			// gin.H and the like are maps.
			return facts.LoginExpr{}, false
		}
	default:
		return facts.LoginExpr{}, false
	}
	x := facts.LoginExpr{K: facts.LoginObject, N: typeText(e.Type), Keys: []string{"..."}, A: []facts.LoginExpr{{K: facts.LoginAny}}}
	for _, el := range e.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			// Fields without names; what they hold still counts.
			x.A[0].A = append(x.A[0].A, c.expr(el))
			continue
		}
		key, ok := kv.Key.(*ast.Ident)
		if !ok {
			return facts.LoginExpr{}, false
		}
		x.Keys, x.A = append(x.Keys, key.Name), append(x.A, c.expr(kv.Value))
	}
	return x, true
}

// holders are the struct types of the file that keep a request or its
// writer: their methods may answer it.
func holders(file *ast.File) map[string]bool {
	out := map[string]bool{}
	for _, d := range file.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != token.TYPE {
			continue
		}
		for _, sp := range g.Specs {
			t := sp.(*ast.TypeSpec)
			s, ok := t.Type.(*ast.StructType)
			if !ok {
				continue
			}
			for _, f := range s.Fields.List {
				switch typeText(f.Type) {
				case "http.ResponseWriter", "*http.Request", "*gin.Context":
					out[t.Name.Name] = true
				}
			}
		}
	}
	return out
}

var loginTypes = map[string]bool{"Request": true, "ResponseWriter": true, "Context": true, "Handler": true, "HandlerFunc": true, "MiddlewareFunc": true, "HandlersChain": true}

func loginSignature(ft *ast.FuncType) bool {
	found := false
	for _, l := range []*ast.FieldList{ft.Params, ft.Results} {
		if l == nil {
			continue
		}
		for _, f := range l.List {
			ast.Inspect(f.Type, func(n ast.Node) bool {
				if s, ok := n.(*ast.SelectorExpr); ok && loginTypes[s.Sel.Name] {
					found = true
				}
				return !found
			})
		}
	}
	return found
}

type loginCapture struct {
	fset  *token.FileSet
	out   *facts.LoginSyntax
	nodes int
	// results are the named results of the function being lowered.
	results []facts.LoginExpr
}

func (c *loginCapture) line(p token.Pos) int { return c.fset.Position(p).Line }

// function adds a function and returns its 1-based index.
func (c *loginCapture) function(f facts.LoginFunction, ft *ast.FuncType, body *ast.BlockStmt, pos token.Pos) int {
	p := c.fset.Position(pos)
	f.Line, f.Col, f.Offset = p.Line, p.Column, p.Offset
	if ft.Params != nil {
		for _, fl := range ft.Params.List {
			t := typeText(fl.Type)
			if len(fl.Names) == 0 {
				f.Params = append(f.Params, facts.LoginParam{Type: t})
			}
			for _, n := range fl.Names {
				f.Params = append(f.Params, facts.LoginParam{Name: n.Name, Type: t})
			}
		}
	}
	c.out.Functions = append(c.out.Functions, f)
	index := len(c.out.Functions)
	outer, results := c.nodes, c.results
	c.nodes, c.results = 0, nil
	var list []facts.LoginStmt
	// A named result starts as its zero value.
	if ft.Results != nil {
		for _, fl := range ft.Results.List {
			for _, n := range fl.Names {
				zero := facts.LoginStmt{K: facts.LoginLet, N: []string{n.Name}}
				if !zeroMissing(fl.Type) {
					zero.X = &facts.LoginExpr{K: facts.LoginAny}
				}
				list = append(list, zero)
				c.results = append(c.results, facts.LoginExpr{K: facts.LoginName, N: n.Name})
			}
		}
	}
	list = append(list, c.stmts(body.List)...)
	c.out.Functions[index-1].Body = list
	c.out.Functions[index-1].Cut = c.nodes > maxLoginNodes
	c.nodes, c.results = c.nodes+outer, results
	return index
}

func typeText(e ast.Expr) string {
	switch t := e.(type) {
	case *ast.StarExpr:
		return "*" + typeText(t.X)
	case *ast.Ident:
		return t.Name
	case *ast.SelectorExpr:
		return typeText(t.X) + "." + t.Sel.Name
	case *ast.Ellipsis:
		return "..." + typeText(t.Elt)
	case *ast.ArrayType:
		return "[]" + typeText(t.Elt)
	case *ast.FuncType:
		return "func"
	}
	return "?"
}

func (c *loginCapture) stmts(list []ast.Stmt) []facts.LoginStmt {
	var out []facts.LoginStmt
	for _, s := range list {
		if c.nodes > maxLoginNodes {
			break
		}
		out = append(out, c.stmt(s)...)
	}
	return out
}

func (c *loginCapture) stmt(s ast.Stmt) []facts.LoginStmt {
	c.nodes++
	if s == nil {
		return nil
	}
	l := c.line(s.Pos())
	other := []facts.LoginStmt{{K: facts.LoginOther, L: l}}
	switch s := s.(type) {
	case *ast.BlockStmt:
		return []facts.LoginStmt{{K: facts.LoginBlock, A: c.stmts(s.List)}}
	case *ast.ExprStmt:
		return []facts.LoginStmt{{K: facts.LoginDo, L: l, X: c.ptr(s.X)}}
	case *ast.DeferStmt:
		// It runs when the function ends, also after a panic.
		return []facts.LoginStmt{{K: facts.LoginDefer, L: l, X: c.ptr(s.Call)}}
	case *ast.GoStmt:
		return nil
	case *ast.EmptyStmt, *ast.IncDecStmt:
		return nil
	case *ast.SendStmt:
		return []facts.LoginStmt{{K: facts.LoginDo, L: l, X: c.ptr(s.Value)}}
	case *ast.DeclStmt:
		g, ok := s.Decl.(*ast.GenDecl)
		if !ok || g.Tok != token.VAR && g.Tok != token.CONST {
			return nil
		}
		var out []facts.LoginStmt
		for _, sp := range g.Specs {
			v, ok := sp.(*ast.ValueSpec)
			if !ok {
				continue
			}
			var names []string
			for _, n := range v.Names {
				names = append(names, blank(n.Name))
			}
			if len(v.Values) == 0 && !zeroMissing(v.Type) {
				// A struct's zero value has its fields.
				x := facts.LoginExpr{K: facts.LoginAny}
				if id, ok := v.Type.(*ast.Ident); ok {
					x = facts.LoginExpr{K: facts.LoginZero, N: id.Name}
				}
				out = append(out, facts.LoginStmt{K: facts.LoginLet, L: l, N: names, X: &x})
				continue
			}
			out = append(out, c.let(l, names, v.Values))
		}
		return out
	case *ast.AssignStmt:
		var names []string
		plain := true
		for _, e := range s.Lhs {
			if id, ok := e.(*ast.Ident); ok {
				names = append(names, blank(id.Name))
			} else {
				names, plain = append(names, ""), false
			}
		}
		if s.Tok != token.ASSIGN && s.Tok != token.DEFINE {
			// x += y: the new value is not followed.
			return []facts.LoginStmt{{K: facts.LoginLet, L: l, N: names, X: &facts.LoginExpr{K: facts.LoginAny, A: c.exprs(append(append([]ast.Expr(nil), s.Lhs...), s.Rhs...))}}}
		}
		out := []facts.LoginStmt{c.let(l, names, s.Rhs)}
		if !plain && len(s.Lhs) == 1 && len(s.Rhs) == 1 {
			out = []facts.LoginStmt{{K: facts.LoginDo, L: l, X: &facts.LoginExpr{K: facts.LoginAssign, O: c.ptr(s.Lhs[0]), A: c.exprs(s.Rhs)}}}
		}
		return out
	case *ast.IfStmt:
		out := facts.LoginStmt{K: facts.LoginIf, L: l, X: c.ptr(s.Cond), A: c.stmts(s.Body.List)}
		if s.Else != nil {
			out.B = c.stmt(s.Else)
		}
		if s.Init != nil {
			return []facts.LoginStmt{{K: facts.LoginBlock, A: append(c.stmt(s.Init), out)}}
		}
		return []facts.LoginStmt{out}
	case *ast.ReturnStmt:
		if len(s.Results) == 0 {
			return []facts.LoginStmt{{K: facts.LoginReturn, L: l, Xs: c.results}}
		}
		return []facts.LoginStmt{{K: facts.LoginReturn, L: l, Xs: c.exprs(s.Results)}}
	case *ast.ForStmt:
		out := facts.LoginStmt{K: facts.LoginLoop, L: l, A: c.stmts(s.Body.List)}
		if s.Init != nil {
			return []facts.LoginStmt{{K: facts.LoginBlock, A: append(c.stmt(s.Init), out)}}
		}
		return []facts.LoginStmt{out}
	case *ast.RangeStmt:
		out := facts.LoginStmt{K: facts.LoginLoop, L: l, X: c.ptr(s.X), A: c.stmts(s.Body.List)}
		for _, e := range []ast.Expr{s.Key, s.Value} {
			if id, ok := e.(*ast.Ident); ok {
				out.N = append(out.N, blank(id.Name))
			}
		}
		return []facts.LoginStmt{out}
	case *ast.SwitchStmt:
		out := facts.LoginStmt{K: facts.LoginSwitch, L: l}
		if s.Tag != nil {
			out.X = c.ptr(s.Tag)
		}
		for _, b := range s.Body.List {
			cc, ok := b.(*ast.CaseClause)
			if !ok {
				return other
			}
			for _, t := range cc.Body {
				if br, ok := t.(*ast.BranchStmt); ok && br.Tok == token.FALLTHROUGH {
					return other
				}
			}
			out.A = append(out.A, facts.LoginStmt{K: facts.LoginCase, L: c.line(cc.Pos()), Xs: c.exprs(cc.List), A: c.stmts(cc.Body)})
		}
		if s.Init != nil {
			return []facts.LoginStmt{{K: facts.LoginBlock, A: append(c.stmt(s.Init), out)}}
		}
		return []facts.LoginStmt{out}
	case *ast.TypeSwitchStmt:
		// Which case runs is not decided: each may.
		out := facts.LoginStmt{K: facts.LoginSwitch, L: l, X: &facts.LoginExpr{K: facts.LoginAny}}
		for _, b := range s.Body.List {
			cc, ok := b.(*ast.CaseClause)
			if !ok {
				return other
			}
			k := facts.LoginStmt{K: facts.LoginCase, L: c.line(cc.Pos()), A: c.stmts(cc.Body)}
			if len(cc.List) > 0 {
				k.Xs = []facts.LoginExpr{{K: facts.LoginAny}}
			}
			out.A = append(out.A, k)
		}
		if a, ok := s.Assign.(*ast.AssignStmt); ok && len(a.Lhs) == 1 {
			if id, ok := a.Lhs[0].(*ast.Ident); ok {
				return []facts.LoginStmt{{K: facts.LoginBlock, A: []facts.LoginStmt{{K: facts.LoginLet, L: l, N: []string{blank(id.Name)}, X: &facts.LoginExpr{K: facts.LoginAny}}, out}}}
			}
		}
		return []facts.LoginStmt{out}
	case *ast.BranchStmt:
		if s.Label == nil && (s.Tok == token.BREAK || s.Tok == token.CONTINUE) {
			out := facts.LoginStmt{K: facts.LoginLeave, L: l}
			if s.Tok == token.CONTINUE {
				out.N = []string{"continue"}
			}
			return []facts.LoginStmt{out}
		}
	}
	return other
}

// zeroMissing reports a type whose zero value is nil, "", 0 or false.
func zeroMissing(t ast.Expr) bool {
	switch t := t.(type) {
	case *ast.StarExpr, *ast.MapType, *ast.FuncType, *ast.InterfaceType, *ast.ChanType:
		return true
	case *ast.ArrayType:
		return t.Len == nil
	case *ast.Ident:
		switch t.Name {
		case "string", "bool", "error", "any", "int", "int32", "int64", "uint", "uint32", "uint64":
			return true
		}
	}
	return false
}

func (c *loginCapture) let(l int, names []string, values []ast.Expr) facts.LoginStmt {
	out := facts.LoginStmt{K: facts.LoginLet, L: l, N: names}
	switch {
	case len(values) == 0:
	case len(values) == 1:
		out.X = c.ptr(values[0])
	default:
		out.Xs = c.exprs(values)
	}
	return out
}

func blank(n string) string {
	if n == "_" {
		return ""
	}
	return n
}

func (c *loginCapture) ptr(e ast.Expr) *facts.LoginExpr { x := c.expr(e); return &x }

func (c *loginCapture) exprs(list []ast.Expr) []facts.LoginExpr {
	var out []facts.LoginExpr
	for _, e := range list {
		out = append(out, c.expr(e))
	}
	return out
}

var goLoginOps = map[token.Token]string{token.LAND: facts.LoginAnd, token.LOR: facts.LoginOr, token.EQL: facts.LoginEqual, token.NEQ: facts.LoginDiffer, token.LSS: facts.LoginLess, token.GTR: facts.LoginMore}

func (c *loginCapture) expr(e ast.Expr) facts.LoginExpr {
	c.nodes++
	if c.nodes > maxLoginNodes {
		return facts.LoginExpr{K: facts.LoginAny}
	}
	switch e := e.(type) {
	case *ast.ParenExpr:
		return c.expr(e.X)
	case *ast.Ident:
		switch e.Name {
		case "nil":
			return facts.LoginExpr{K: facts.LoginNil}
		case "true":
			return facts.LoginExpr{K: facts.LoginTrue}
		case "false":
			return facts.LoginExpr{K: facts.LoginFalse}
		}
		return facts.LoginExpr{K: facts.LoginName, N: e.Name}
	case *ast.BasicLit:
		switch e.Kind {
		case token.STRING:
			if s, err := strconv.Unquote(e.Value); err == nil {
				if len(s) > 200 {
					s = s[:200]
				}
				return facts.LoginExpr{K: facts.LoginString, N: s}
			}
		case token.INT:
			return facts.LoginExpr{K: facts.LoginNumber, N: e.Value}
		}
	case *ast.SelectorExpr:
		return facts.LoginExpr{K: facts.LoginMember, N: e.Sel.Name, O: c.ptr(e.X)}
	case *ast.StarExpr:
		return c.expr(e.X)
	case *ast.UnaryExpr:
		switch e.Op {
		case token.NOT:
			return facts.LoginExpr{K: facts.LoginNot, O: c.ptr(e.X)}
		case token.AND:
			x := c.expr(e.X)
			if x.K == facts.LoginName {
				// The function it is given to may set the variable.
				x.Q = true
			}
			if x.K == facts.LoginObject {
				// &T{...}: a function that is given it may change it.
				x.Q = true
			}
			return x
		}
		return facts.LoginExpr{K: facts.LoginAny, A: c.exprs([]ast.Expr{e.X})}
	case *ast.BinaryExpr:
		k, ok := goLoginOps[e.Op]
		if !ok {
			k = facts.LoginAny
		}
		x := facts.LoginExpr{K: k, L: c.line(e.Pos()), A: c.exprs([]ast.Expr{e.X, e.Y})}
		if e.Op == token.ADD || e.Op == token.GEQ || e.Op == token.LEQ {
			x.N = e.Op.String()
		}
		return x
	case *ast.CallExpr:
		x := facts.LoginExpr{K: facts.LoginCall, L: c.line(e.Pos()), O: c.ptr(e.Fun), A: c.exprs(e.Args)}
		if e.Ellipsis != token.NoPos && len(x.A) > 0 {
			last := x.A[len(x.A)-1]
			x.A[len(x.A)-1] = facts.LoginExpr{K: facts.LoginSpread, O: &last}
		}
		return x
	case *ast.IndexExpr:
		return facts.LoginExpr{K: facts.LoginIndex, O: c.ptr(e.X), A: c.exprs([]ast.Expr{e.Index})}
	case *ast.FuncLit:
		return facts.LoginExpr{K: facts.LoginFunc, F: c.function(facts.LoginFunction{}, e.Type, e.Body, e.Pos())}
	case *ast.CompositeLit:
		if a, ok := e.Type.(*ast.ArrayType); ok && a.Len == nil {
			return facts.LoginExpr{K: facts.LoginList, A: c.exprs(e.Elts)}
		}
		if x, ok := c.object(e); ok {
			return x
		}
		// A value with fields; which ones it leaves empty does not matter.
		var parts []ast.Expr
		for _, el := range e.Elts {
			if kv, ok := el.(*ast.KeyValueExpr); ok {
				el = kv.Value
			}
			parts = append(parts, el)
		}
		return facts.LoginExpr{K: facts.LoginText, A: c.exprs(parts)}
	case *ast.TypeAssertExpr:
		return facts.LoginExpr{K: facts.LoginCall, N: "assert", L: c.line(e.Pos()), O: &facts.LoginExpr{K: facts.LoginName, N: "\x00assert"}, A: c.exprs([]ast.Expr{e.X})}
	case *ast.SliceExpr:
		return facts.LoginExpr{K: facts.LoginAny, A: c.exprs([]ast.Expr{e.X})}
	}
	return facts.LoginExpr{K: facts.LoginAny}
}
