package python

import (
	"regexp"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// This file lowers Python functions for login checks (package logincheck):
// every function of a file that imports fastapi or starlette, and in the
// other files the helpers whose name speaks of a login.

var loginName = regexp.MustCompile(`(?i)(auth|token|session|user|jwt|login|credential|key|cookie|verify|valid|perm|admin|role|principal|identity|bearer|error|raise|decode)`)

const maxLoginNodes = 4000

type loginCapture struct {
	out   *facts.LoginSyntax
	gated bool
	nodes int
	// coroutines are the calls of the outermost function that are not awaited.
	coroutines map[*parse.Node]int
}

func newLoginCapture(imports []facts.Import) *loginCapture {
	c := &loginCapture{out: &facts.LoginSyntax{Version: facts.LoginVersion}}
	for _, imp := range imports {
		first := strings.SplitN(imp.Module, ".", 2)[0]
		c.gated = c.gated || !strings.HasPrefix(imp.Module, ".") && (first == "fastapi" || first == "starlette")
	}
	return c
}

func (c *loginCapture) finish() *facts.LoginSyntax {
	if len(c.out.Functions) == 0 && len(c.out.Global) == 0 && len(c.out.Classes) == 0 && len(c.out.Consts) == 0 && len(c.out.Overrides) == 0 {
		return nil
	}
	return c.out
}

// function captures the function whose scope is scope.
func (c *loginCapture) function(n *parse.Node, scope int, class string, decorators []string) {
	name := identifier(facts.Text(n.Fields["name"]))
	if !c.gated && !loginName.MatchString(name) {
		return
	}
	c.lower(n, facts.LoginFunction{Name: name, Class: class, Offset: scope, Decorators: decorators})
}

// decoratorNames are the decorators of a definition as dotted names, "?" for any other expression.
func decoratorNames(list []*parse.Node) []string {
	var out []string
	for _, d := range list {
		v := firstNamed(d)
		if v != nil && v.Kind == "call" {
			v = v.Fields["function"]
		}
		name := "?"
		if v != nil && (v.Kind == "identifier" || v.Kind == "attribute") {
			if t := compactText(v.Text); loginDotted.MatchString(t) {
				name = t
			}
		}
		out = append(out, name)
	}
	return out
}

var loginDotted = regexp.MustCompile(`^[\pL_][\pL\pN_]*(\.[\pL_][\pL\pN_]*)*$`)

// class captures the attributes and decorators of a module's class (row
// LC-9): a class-based route's dependencies are annotated attributes.
func (c *loginCapture) class(n *parse.Node, decorators []*parse.Node, scope int) {
	body := n.Fields["body"]
	if !c.gated || body == nil {
		return
	}
	k := facts.LoginClass{Line: int(n.Row) + 1, Scope: scope}
	for _, d := range decorators {
		if x := firstNamed(d); x != nil {
			k.Decorators = append(k.Decorators, dependencyExpr(x, 0))
		}
	}
	for _, s := range body.Children {
		switch s.Kind {
		case "comment", "pass_statement", "function_definition", "decorated_definition", "class_definition":
			continue
		case "expression_statement":
			v := firstNamed(s)
			if v == nil || v.Kind == "string" || v.Kind == "ellipsis" {
				continue
			}
			left := v.Fields["left"]
			if v.Kind != "assignment" || left == nil || left.Kind != "identifier" {
				k.Other = true
				continue
			}
			a := facts.LoginAttr{PythonDependencyParameter: facts.PythonDependencyParameter{Name: identifier(left.Text), Span: facts.Span(v)}}
			if t := v.Fields["type"]; t != nil {
				x := dependencyExpr(t, 0)
				a.Annotation, a.Annotated = &x, true
			}
			if right := v.Fields["right"]; right != nil {
				a.Value = true
				for right.Kind == "parenthesized_expression" && len(right.Children) == 1 {
					right = right.Children[0]
				}
				if right.Kind == "call" {
					x := dependencyExpr(right, 0)
					a.Default = &x
				}
			}
			k.Attributes = append(k.Attributes, a)
		default:
			k.Other = true
		}
	}
	c.out.Classes = append(c.out.Classes, k)
}

// loginConst matches the calls whose values a module's name keeps: an
// exception, and a client that asks other services.
var loginConst = regexp.MustCompile(`(HTTPException|\bClient|\bAsyncClient|\bSession|\bsession|\bClientSession)$`)

// constants keeps the module's names for an HTTPException or a client.
func (c *loginCapture) constants(root *parse.Node) {
	if !c.gated || root == nil {
		return
	}
	for _, s := range root.Children {
		if s.Kind != "expression_statement" {
			continue
		}
		v := firstNamed(s)
		if v == nil || v.Kind != "assignment" {
			continue
		}
		left, right := v.Fields["left"], v.Fields["right"]
		if left == nil || right == nil || left.Kind != "identifier" || right.Kind != "call" || !loginConst.MatchString(facts.Text(right.Fields["function"])) {
			continue
		}
		if c.out.Consts == nil {
			c.out.Consts = map[string]facts.LoginExpr{}
		}
		c.nodes = 0
		c.out.Consts[identifier(left.Text)] = c.expr(right)
	}
}

// global captures app.add_middleware(X, ...) and app.middleware("http")(f).
func (c *loginCapture) global(call *parse.Node, scope int, conditional bool) {
	fn := call.Fields["function"]
	if fn != nil && (facts.Text(fn) == "FastAPI" || facts.Text(fn) == "Starlette" || strings.HasSuffix(facts.Text(fn), ".FastAPI")) {
		c.constructed(call, scope)
		return
	}
	if on := middlewareCall(fn); on != nil {
		if args := callArgs(call); len(args) == 1 {
			c.nodes = 0
			x := c.expr(args[0])
			c.register(facts.LoginGlobal{Line: int(call.Row) + 1, X: &x, Scope: scope, Conditional: conditional}, on)
		}
		return
	}
	if fn == nil || fn.Kind != "attribute" {
		return
	}
	switch identifier(facts.Text(fn.Fields["attribute"])) {
	case "add_middleware":
	case "update":
		// app.dependency_overrides.update({get_user: guest})
		if o := fn.Fields["object"]; o != nil && o.Kind == "attribute" && identifier(facts.Text(o.Fields["attribute"])) == "dependency_overrides" {
			c.overrides(call, callArgs(call), scope)
		}
		return
	default:
		return
	}
	args := callArgs(call)
	if len(args) == 0 {
		return
	}
	c.nodes = 0
	x := c.expr(args[0])
	if args[0].Kind == "keyword_argument" {
		x = c.expr(args[0].Fields["value"])
	}
	c.register(facts.LoginGlobal{Line: int(call.Row) + 1, X: &x, Scope: scope, Conditional: conditional}, fn.Fields["object"])
}

func (c *loginCapture) register(g facts.LoginGlobal, on *parse.Node) {
	if on != nil {
		x := dependencyExpr(on, 0)
		g.On = &x
	}
	c.out.Global = append(c.out.Global, g)
}

// middlewareCall is the application of app.middleware("http").
func middlewareCall(n *parse.Node) *parse.Node {
	if n == nil || n.Kind != "call" {
		return nil
	}
	fn := n.Fields["function"]
	if fn == nil || fn.Kind != "attribute" || identifier(facts.Text(fn.Fields["attribute"])) != "middleware" {
		return nil
	}
	return fn.Fields["object"]
}

// override captures app.dependency_overrides[get_user] = guest and
// app.dependency_overrides = {get_user: guest}.
func (c *loginCapture) override(n *parse.Node, scope int) {
	left := n.Fields["left"]
	if left == nil {
		return
	}
	target := left
	if left.Kind == "subscript" {
		target = left.Fields["value"]
	}
	if target == nil || target.Kind != "attribute" || identifier(facts.Text(target.Fields["attribute"])) != "dependency_overrides" {
		return
	}
	if left.Kind != "subscript" {
		if right := n.Fields["right"]; right != nil {
			c.overrides(n, []*parse.Node{right}, scope)
		}
		return
	}
	c.nodes = 0
	x := c.expr(left)
	o := facts.LoginOverride{Line: int(n.Row) + 1, Scope: scope}
	if len(x.A) == 1 {
		o.X = &x.A[0]
	}
	c.out.Overrides = append(c.out.Overrides, o)
}

// overrides reads the keys of a dictionary of overrides.
func (c *loginCapture) overrides(at *parse.Node, args []*parse.Node, scope int) {
	if len(args) != 1 || args[0].Kind != "dictionary" {
		c.out.Overrides = append(c.out.Overrides, facts.LoginOverride{Line: int(at.Row) + 1, Scope: scope})
		return
	}
	for _, ch := range args[0].Children {
		if ch.Kind == "comment" {
			continue
		}
		o := facts.LoginOverride{Line: int(ch.Row) + 1, Scope: scope}
		if ch.Kind == "pair" {
			c.nodes = 0
			x := c.expr(ch.Fields["key"])
			o.X = &x
		}
		c.out.Overrides = append(c.out.Overrides, o)
	}
}

// constructed captures FastAPI(middleware=[Middleware(X, ...)]); a list that
// is not literal, or an item of another form, names no middleware.
func (c *loginCapture) constructed(call *parse.Node, scope int) {
	for _, a := range callArgs(call) {
		if a.Kind != "keyword_argument" || facts.Text(a.Fields["name"]) != "middleware" {
			continue
		}
		c.nodes = 0
		add := func(n *parse.Node, x facts.LoginExpr) {
			c.out.Global = append(c.out.Global, facts.LoginGlobal{Line: int(n.Row) + 1, X: &x, Scope: scope, App: int(call.Start) + 1})
		}
		list := a.Fields["value"]
		if list == nil || list.Kind != "list" {
			add(a, facts.LoginExpr{K: facts.LoginAny})
			continue
		}
		for _, item := range list.Children {
			if item.Kind == "comment" {
				continue
			}
			if args := callArgs(item); item.Kind == "call" && len(args) > 0 {
				add(item, c.expr(args[0]))
			} else {
				add(item, facts.LoginExpr{K: facts.LoginAny})
			}
		}
	}
}

// decorated captures a function that @app.middleware("http") registers.
func (c *loginCapture) decorated(n *parse.Node, scope int, conditional bool) {
	def := n.Fields["definition"]
	if def == nil || def.Kind != "function_definition" {
		return
	}
	for _, d := range n.Children {
		if d.Kind != "decorator" {
			continue
		}
		call := firstNamed(d)
		if call == nil || call.Kind != "call" {
			continue
		}
		fn := call.Fields["function"]
		if fn == nil || fn.Kind != "attribute" || identifier(facts.Text(fn.Fields["attribute"])) != "middleware" {
			continue
		}
		c.register(facts.LoginGlobal{Line: int(d.Row) + 1, X: &facts.LoginExpr{K: facts.LoginName, N: identifier(facts.Text(def.Fields["name"]))}, Scope: scope, Conditional: conditional}, fn.Fields["object"])
	}
}

func (c *loginCapture) lower(n *parse.Node, f facts.LoginFunction) int {
	if c.coroutines == nil {
		c.coroutines = readCoroutines(n)
		defer func() { c.coroutines = nil }()
	}
	f.Line, f.Col, f.Async = int(n.Row)+1, int(n.Column), loginAsync(n)
	if ps := n.Fields["parameters"]; ps != nil {
		for _, p := range ps.Children {
			text := strings.TrimSpace(p.Text)
			if p.Kind == "comment" || text == "/" || text == "*" || p.Kind == "keyword_separator" || p.Kind == "positional_separator" {
				continue
			}
			nameNode := p
			if p.Kind != "identifier" {
				if nameNode = p.Fields["name"]; nameNode == nil && len(p.Children) > 0 {
					nameNode = p.Children[0]
				}
			}
			for nameNode != nil && nameNode.Kind != "identifier" && len(nameNode.Children) > 0 {
				nameNode = nameNode.Children[0]
			}
			if nameNode == nil {
				continue
			}
			prm := facts.LoginParam{Name: identifier(nameNode.Text)}
			if t := p.Fields["type"]; t != nil {
				prm.Type = compactText(t.Text)
				if len(prm.Type) > 80 {
					prm.Type = prm.Type[:80]
				}
			}
			if strings.HasPrefix(text, "*") && !strings.HasPrefix(text, "**") {
				prm.Type = "..."
			}
			if v := p.Fields["value"]; v != nil {
				x := c.expr(v)
				prm.Default = &x
			}
			f.Params = append(f.Params, prm)
		}
	}
	if f.Class != "" && len(f.Params) > 0 {
		f.Recv, f.Params = f.Params[0].Name, f.Params[1:]
	}
	c.out.Functions = append(c.out.Functions, f)
	index := len(c.out.Functions)
	outer := c.nodes
	c.nodes = 0
	var body []facts.LoginStmt
	if b := n.Fields["body"]; n.Kind == "lambda" && b != nil {
		body = []facts.LoginStmt{{K: facts.LoginReturn, L: int(b.Row) + 1, Xs: []facts.LoginExpr{c.expr(b)}}}
	} else {
		body = c.block(b)
	}
	c.out.Functions[index-1].Body = body
	c.out.Functions[index-1].Cut = c.nodes > maxLoginNodes
	c.nodes += outer
	return index
}

func (c *loginCapture) block(n *parse.Node) []facts.LoginStmt {
	if n == nil {
		return nil
	}
	if n.Kind != "block" {
		return c.stmt(n)
	}
	var out []facts.LoginStmt
	for _, s := range n.Children {
		if c.nodes > maxLoginNodes {
			break
		}
		out = append(out, c.stmt(s)...)
	}
	return out
}

func (c *loginCapture) stmt(n *parse.Node) []facts.LoginStmt {
	c.nodes++
	l := int(n.Row) + 1
	one := func(s facts.LoginStmt) []facts.LoginStmt { s.L = l; return []facts.LoginStmt{s} }
	switch n.Kind {
	case "comment", "pass_statement", "import_statement", "import_from_statement", "future_import_statement", "global_statement", "nonlocal_statement", "class_definition", "delete_statement", "print_statement":
		return nil
	case "block":
		return one(facts.LoginStmt{K: facts.LoginBlock, A: c.block(n)})
	case "expression_statement":
		v := firstNamed(n)
		if v == nil {
			return nil
		}
		switch v.Kind {
		case "assignment", "augmented_assignment":
			return c.assign(v, l)
		case "yield":
			// A dependency hands its value over here.
			x := facts.LoginExpr{K: facts.LoginNil}
			if y := firstNamed(v); y != nil {
				x = c.expr(y)
			}
			return one(facts.LoginStmt{K: facts.LoginReturn, Xs: []facts.LoginExpr{x}})
		}
		x := c.expr(v)
		return one(facts.LoginStmt{K: facts.LoginDo, X: &x})
	case "assignment", "augmented_assignment":
		return c.assign(n, l)
	case "return_statement":
		v := firstNamed(n)
		if v == nil {
			return one(facts.LoginStmt{K: facts.LoginReturn, Xs: []facts.LoginExpr{{K: facts.LoginNil}}})
		}
		return one(facts.LoginStmt{K: facts.LoginReturn, Xs: []facts.LoginExpr{c.expr(v)}})
	case "raise_statement":
		v := firstNamed(n)
		if v == nil {
			return one(facts.LoginStmt{K: facts.LoginThrow})
		}
		x := c.expr(v)
		return one(facts.LoginStmt{K: facts.LoginThrow, X: &x})
	case "if_statement":
		cond := c.expr(n.Fields["condition"])
		out := facts.LoginStmt{K: facts.LoginIf, X: &cond, A: c.block(n.Fields["consequence"])}
		var rest []*parse.Node
		for _, ch := range n.Children {
			if ch.Kind == "elif_clause" || ch.Kind == "else_clause" {
				rest = append(rest, ch)
			}
		}
		out.B = c.elifs(rest)
		return one(out)
	case "while_statement":
		return one(facts.LoginStmt{K: facts.LoginLoop, A: c.block(n.Fields["body"])})
	case "for_statement":
		x := c.expr(n.Fields["right"])
		return one(facts.LoginStmt{K: facts.LoginLoop, X: &x, N: c.names(n.Fields["left"]), A: c.block(n.Fields["body"])})
	case "break_statement":
		return one(facts.LoginStmt{K: facts.LoginLeave})
	case "continue_statement":
		return one(facts.LoginStmt{K: facts.LoginLeave, N: []string{"continue"}})
	case "with_statement":
		out := facts.LoginStmt{K: facts.LoginBlock}
		if w := firstKind(n, "with_clause"); w != nil {
			for _, it := range w.Children {
				if it.Kind != "with_item" {
					continue
				}
				v := it.Fields["value"]
				if v == nil {
					v = firstNamed(it)
				}
				if v == nil {
					continue
				}
				let := facts.LoginStmt{K: facts.LoginDo, L: l}
				if v.Kind == "as_pattern" {
					let.K = facts.LoginLet
					let.N = []string{""}
					if alias := v.Fields["alias"]; alias != nil {
						let.N = c.names(alias)
					}
					v = firstNamed(v)
				}
				x := c.expr(v)
				let.X = &x
				out.A = append(out.A, let)
			}
		}
		out.A = append(out.A, c.block(n.Fields["body"])...)
		return one(out)
	case "try_statement":
		out := facts.LoginStmt{K: facts.LoginTry, A: c.block(n.Fields["body"])}
		for _, ch := range n.Children {
			switch ch.Kind {
			case "except_clause", "except_group_clause":
				k := facts.LoginStmt{K: facts.LoginCase, L: int(ch.Row) + 1}
				for _, p := range ch.Children {
					switch p.Kind {
					case "comment":
					case "block":
						k.A = c.block(p)
					case "as_pattern":
						if alias := p.Fields["alias"]; alias != nil {
							k.N = c.names(alias)
						}
						k.Xs = append(k.Xs, c.types(firstNamed(p))...)
					default:
						k.Xs = append(k.Xs, c.types(p)...)
					}
				}
				out.B = append(out.B, k)
			case "else_clause":
				out.A = append(out.A, c.block(lastBlock(ch))...)
			case "finally_clause":
				out.C = c.block(lastBlock(ch))
			}
		}
		return one(out)
	case "function_definition":
		name := identifier(facts.Text(n.Fields["name"]))
		return one(facts.LoginStmt{K: facts.LoginLet, N: []string{name}, X: &facts.LoginExpr{K: facts.LoginFunc, F: c.lower(n, facts.LoginFunction{Offset: -1})}})
	case "decorated_definition":
		if d := n.Fields["definition"]; d != nil && d.Kind == "function_definition" {
			x := facts.LoginExpr{K: facts.LoginAny}
			if onlyWraps(n) {
				x = facts.LoginExpr{K: facts.LoginFunc, F: c.lower(d, facts.LoginFunction{Offset: -1})}
			}
			return one(facts.LoginStmt{K: facts.LoginLet, N: []string{identifier(facts.Text(d.Fields["name"]))}, X: &x})
		}
		return nil
	case "assert_statement":
		var parts []facts.LoginExpr
		for _, ch := range namedChildren(n) {
			parts = append(parts, c.expr(ch))
		}
		if len(parts) == 0 {
			return nil
		}
		return one(facts.LoginStmt{K: facts.LoginIf, X: &parts[0], B: []facts.LoginStmt{{K: facts.LoginThrow, L: l, X: &facts.LoginExpr{K: facts.LoginName, N: "AssertionError"}}}})
	}
	return one(facts.LoginStmt{K: facts.LoginOther})
}

func (c *loginCapture) elifs(rest []*parse.Node) []facts.LoginStmt {
	if len(rest) == 0 {
		return nil
	}
	ch := rest[0]
	if ch.Kind == "else_clause" {
		return c.block(lastBlock(ch))
	}
	cond := c.expr(ch.Fields["condition"])
	return []facts.LoginStmt{{K: facts.LoginIf, L: int(ch.Row) + 1, X: &cond, A: c.block(ch.Fields["consequence"]), B: c.elifs(rest[1:])}}
}

func lastBlock(n *parse.Node) *parse.Node {
	var out *parse.Node
	for _, ch := range n.Children {
		if ch.Kind == "block" {
			out = ch
		}
	}
	return out
}

func firstKind(n *parse.Node, kind string) *parse.Node {
	for _, ch := range n.Children {
		if ch.Kind == kind {
			return ch
		}
	}
	return nil
}

// types are the exception classes an except clause names.
func (c *loginCapture) types(n *parse.Node) []facts.LoginExpr {
	if n == nil {
		return nil
	}
	if n.Kind == "tuple" || n.Kind == "parenthesized_expression" {
		var out []facts.LoginExpr
		for _, ch := range n.Children {
			if ch.Kind != "comment" {
				out = append(out, c.types(ch)...)
			}
		}
		return out
	}
	return []facts.LoginExpr{c.expr(n)}
}

func (c *loginCapture) names(n *parse.Node) []string {
	if n == nil {
		return []string{""}
	}
	switch n.Kind {
	case "identifier":
		return []string{identifier(n.Text)}
	case "pattern_list", "tuple_pattern", "list_pattern":
		var out []string
		for _, ch := range n.Children {
			switch ch.Kind {
			case "comment":
			case "identifier":
				out = append(out, identifier(ch.Text))
			default:
				out = append(out, "")
			}
		}
		return out
	case "as_pattern_target":
		return c.names(firstNamed(n))
	}
	return []string{""}
}

func (c *loginCapture) assign(n *parse.Node, l int) []facts.LoginStmt {
	left, right := n.Fields["left"], n.Fields["right"]
	if right == nil {
		// A bare annotation binds nothing.
		return nil
	}
	if right.Kind == "assignment" {
		return append(c.assign(right, l), facts.LoginStmt{K: facts.LoginLet, L: l, N: c.names(left), X: &facts.LoginExpr{K: facts.LoginAny}})
	}
	x := c.expr(right)
	if n.Kind == "augmented_assignment" {
		x = facts.LoginExpr{K: facts.LoginAny, A: []facts.LoginExpr{c.expr(left), x}}
	}
	if left != nil && (left.Kind == "attribute" || left.Kind == "subscript") {
		o := c.expr(left)
		return []facts.LoginStmt{{K: facts.LoginDo, L: l, X: &facts.LoginExpr{K: facts.LoginAssign, O: &o, A: []facts.LoginExpr{x}}}}
	}
	return []facts.LoginStmt{{K: facts.LoginLet, L: l, N: c.names(left), X: &x}}
}

func (c *loginCapture) expr(n *parse.Node) facts.LoginExpr {
	c.nodes++
	none := facts.LoginExpr{K: facts.LoginAny}
	if n == nil || c.nodes > maxLoginNodes {
		return none
	}
	parts := func(list []*parse.Node) []facts.LoginExpr {
		var out []facts.LoginExpr
		for _, ch := range list {
			if ch.Kind != "comment" {
				out = append(out, c.expr(ch))
			}
		}
		return out
	}
	switch n.Kind {
	case "parenthesized_expression", "await", "type":
		return c.expr(firstNamed(n))
	case "identifier":
		return facts.LoginExpr{K: facts.LoginName, N: identifier(n.Text)}
	case "none":
		return facts.LoginExpr{K: facts.LoginNil}
	case "true":
		return facts.LoginExpr{K: facts.LoginTrue}
	case "false":
		return facts.LoginExpr{K: facts.LoginFalse}
	case "integer":
		return facts.LoginExpr{K: facts.LoginNumber, N: n.Text}
	case "string", "concatenated_string":
		if s := shapeExpr(n, 0); s.Kind == "literal" && len(s.Name) <= 200 {
			return facts.LoginExpr{K: facts.LoginString, N: s.Name}
		}
		if t := strings.ToLower(n.Text); strings.HasPrefix(t, "b") && len(t) <= 200 {
			// b"authorization", as raw headers are compared.
			return facts.LoginExpr{K: facts.LoginString, N: strings.Trim(n.Text[1:], `"'`)}
		}
		return facts.LoginExpr{K: facts.LoginText, N: written(n), A: c.values(n)}
	case "binary_operator":
		if left, right := n.Fields["left"], n.Fields["right"]; left != nil && right != nil && contains(n.Tokens, "+") {
			return facts.LoginExpr{K: facts.LoginAny, N: "+", A: []facts.LoginExpr{c.expr(left), c.expr(right)}}
		}
	case "attribute":
		o := c.expr(n.Fields["object"])
		return facts.LoginExpr{K: facts.LoginMember, N: identifier(facts.Text(n.Fields["attribute"])), O: &o}
	case "subscript":
		o := c.expr(n.Fields["value"])
		i := none
		for _, ch := range n.Children[1:] {
			if ch.Kind != "comment" {
				i = c.expr(ch)
				break
			}
		}
		return facts.LoginExpr{K: facts.LoginIndex, O: &o, A: []facts.LoginExpr{i}}
	case "call":
		o := c.expr(n.Fields["function"])
		x := facts.LoginExpr{K: facts.LoginCall, L: int(n.Row) + 1, O: &o, P: c.coroutines[n]}
		named := false
		for _, a := range callArgs(n) {
			key, v := "", a
			switch a.Kind {
			case "comment":
				continue
			case "keyword_argument":
				key, v, named = identifier(facts.Text(a.Fields["name"])), a.Fields["value"], true
			case "dictionary_splat":
				key, v, named = "**", firstNamed(a), true
			case "list_splat":
				in := c.expr(firstNamed(a))
				x.A, x.Keys = append(x.A, facts.LoginExpr{K: facts.LoginSpread, O: &in}), append(x.Keys, "")
				continue
			}
			x.A, x.Keys = append(x.A, c.expr(v)), append(x.Keys, key)
		}
		if !named {
			x.Keys = nil
		}
		return x
	case "not_operator":
		o := c.expr(n.Fields["argument"])
		return facts.LoginExpr{K: facts.LoginNot, O: &o}
	case "boolean_operator":
		k := facts.LoginAnd
		if facts.Text(n.Fields["operator"]) == "or" || contains(n.Tokens, "or") {
			k = facts.LoginOr
		}
		return facts.LoginExpr{K: k, A: []facts.LoginExpr{c.expr(n.Fields["left"]), c.expr(n.Fields["right"])}}
	case "comparison_operator":
		kids := namedChildren(n)
		op := strings.Join(n.Tokens, " ")
		if len(kids) != 2 {
			return facts.LoginExpr{K: facts.LoginAny, A: parts(kids)}
		}
		k := ""
		switch op {
		case "==", "is":
			k = facts.LoginEqual
		case "!=", "is not", "<>":
			k = facts.LoginDiffer
		case "<":
			k = facts.LoginLess
		case ">":
			k = facts.LoginMore
		case "in":
			k = facts.LoginIn
		case "not in":
			in := facts.LoginExpr{K: facts.LoginIn, A: parts(kids)}
			return facts.LoginExpr{K: facts.LoginNot, O: &in}
		case ">=", "<=":
			return facts.LoginExpr{K: facts.LoginAny, N: op, A: parts(kids)}
		default:
			return facts.LoginExpr{K: facts.LoginAny, A: parts(kids)}
		}
		return facts.LoginExpr{K: k, A: parts(kids)}
	case "conditional_expression":
		kids := namedChildren(n)
		if len(kids) == 3 {
			return facts.LoginExpr{K: facts.LoginCond, A: []facts.LoginExpr{c.expr(kids[1]), c.expr(kids[0]), c.expr(kids[2])}}
		}
	case "named_expression":
		o := c.expr(n.Fields["name"])
		return facts.LoginExpr{K: facts.LoginAssign, O: &o, A: []facts.LoginExpr{c.expr(n.Fields["value"])}}
	case "list", "tuple", "expression_list", "set":
		return facts.LoginExpr{K: facts.LoginList, A: parts(n.Children)}
	case "dictionary":
		x := facts.LoginExpr{K: facts.LoginObject}
		for _, ch := range n.Children {
			switch ch.Kind {
			case "pair":
				k := c.expr(ch.Fields["key"])
				if k.K != facts.LoginString {
					k.N = "..."
				}
				x.Keys, x.A = append(x.Keys, k.N), append(x.A, c.expr(ch.Fields["value"]))
			case "dictionary_splat":
				x.Keys, x.A = append(x.Keys, "..."), append(x.A, c.expr(firstNamed(ch)))
			}
		}
		return x
	case "lambda":
		return facts.LoginExpr{K: facts.LoginFunc, F: c.lower(n, facts.LoginFunction{Offset: -1})}
	case "ellipsis":
		return none
	}
	return facts.LoginExpr{K: facts.LoginAny, A: parts(n.Children)}
}

// written is an f-string with its values in braces, "" for a long one.
func written(n *parse.Node) string {
	var b strings.Builder
	var walk func(n *parse.Node)
	walk = func(n *parse.Node) {
		for _, ch := range n.Children {
			switch ch.Kind {
			case "string_start", "string_end":
			case "interpolation":
				b.WriteString("{" + compactText(facts.Text(firstNamed(ch))) + "}")
			case "string_content":
				if len(ch.Children) == 0 {
					b.WriteString(ch.Text)
				} else {
					walk(ch)
				}
			default:
				walk(ch)
			}
		}
	}
	walk(n)
	if b.Len() > 160 {
		return ""
	}
	return b.String()
}

// values are the expressions written in an f-string.
func (c *loginCapture) values(n *parse.Node) []facts.LoginExpr {
	var out []facts.LoginExpr
	for _, ch := range n.Children {
		if ch.Kind == "interpolation" {
			out = append(out, c.expr(firstNamed(ch)))
		} else {
			out = append(out, c.values(ch)...)
		}
	}
	return out
}

// onlyWraps reports a function whose decorators are all functools.wraps, which
// gives the function back as it is.
func onlyWraps(n *parse.Node) bool {
	for _, d := range n.Children {
		if d.Kind != "decorator" {
			continue
		}
		call := firstNamed(d)
		if call == nil || call.Kind != "call" {
			return false
		}
		if name := facts.Text(call.Fields["function"]); name != "wraps" && name != "functools.wraps" {
			return false
		}
	}
	return true
}
