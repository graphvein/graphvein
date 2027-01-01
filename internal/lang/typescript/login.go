package typescript

import (
	"path"
	"regexp"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// This file lowers TypeScript and JavaScript functions for login checks
// (package logincheck): functions that take a request, the exports of
// Next.js route, API and middleware files, and the helpers whose name
// speaks of a login.

var loginName = regexp.MustCompile(`(?i)(auth|token|session|user|jwt|login|credential|key|cookie|verify|valid|perm|admin|role|principal|identity|bearer|unauthor|forbid|error|respond|response|parserequest|crypt|guard|protect|client|handler|middleware|wrap|catch|create\w*context)`)

// loginParams are the parameter names and types of a request, a response,
// the next step and a login.
var loginParams = regexp.MustCompile(`^(_?req|_?request|_?res|_?response|_?next|ctx|context|error|err|jwt|session|authorization|auth_?[Hh]eader|api_?[Kk]ey|(access|auth|id|session|bearer)?_?[Tt]oken)$`)

var loginTypes = regexp.MustCompile(`Request|Response|RequestHandler|NextFunction|NextApiHandler`)

const maxLoginNodes = 5000

type loginCapture struct {
	out   *facts.LoginSyntax
	nodes int
	// route: every function of the file runs on the server for a request.
	route bool
	// only: nothing but server actions is kept (a file with JSX).
	only bool
	// steps are the starts of the functions given to a call of loginSteps.
	steps map[uint32]bool
	// procedures: the file makes tRPC procedures, so any function given to a
	// call may be one's own (audited(procedure, resolver)).
	procedures bool
	// promises are the calls of the outermost function that are not awaited.
	promises map[*parse.Node]int
	// quiet is the last function body, from and to, that loginRefuses does not
	// match: no body inside it does.
	quiet [2]int
}

// loginProcedure matches the code of a file that makes tRPC procedures.
var loginProcedure = regexp.MustCompile(`[pP]rocedure\b`)

// loginSteps are the methods of a tRPC builder that take a middleware or the
// procedure's own function (row LC-13).
var loginSteps = map[string]bool{"use": true, "middleware": true, "unstable_pipe": true, "query": true, "mutation": true, "subscription": true}

// serverDirective reports a list of statements that starts with 'use server':
// what it holds are server actions (row LC-28).
func serverDirective(n *parse.Node) bool {
	if n == nil {
		return false
	}
	for _, s := range n.Children {
		if s.Kind == "comment" {
			continue
		}
		if s.Kind != "expression_statement" {
			return false
		}
		if t := strings.Trim(strings.TrimSpace(s.Text), ";\"'"); t != "use strict" {
			return t == "use server"
		}
	}
	return false
}

// loginRouteFile reports a file whose exports Next.js calls with a request,
// or whose functions run on the server.
func loginRouteFile(file string) bool {
	base := strings.TrimSuffix(path.Base(file), path.Ext(file))
	return base == "route" || base == "middleware" || base == "proxy" || strings.Contains("/"+file, "/pages/api/")
}

func extractLogin(file string, root *parse.Node, out *Facts) {
	if root == nil || strings.HasSuffix(file, ".d.ts") {
		return
	}
	c := &loginCapture{out: &facts.LoginSyntax{Version: facts.LoginVersion}, route: loginRouteFile(file) || serverDirective(root), steps: map[uint32]bool{}}
	c.only = !c.route && (path.Ext(file) == ".tsx" || path.Ext(file) == ".jsx")
	c.procedures = loginProcedure.MatchString(root.Text)
	c.scan(root, "", "")
	c.config(root, file)
	c.out.Axios = loginAxios.MatchString(root.Text)
	c.out.Globals = globalUse(root)
	if c.out.Globals != nil || c.out.Axios || len(c.out.Functions) > 0 || len(c.out.Consts) > 0 || len(c.out.Outlines) > 0 {
		out.Login = c.out
	}
}

// loginAxios matches a member that changes every request of an axios object.
var loginAxios = regexp.MustCompile(`\.\s*(interceptors|defaults)\b`)

// config keeps the exported config of a middleware or proxy file.
func (c *loginCapture) config(root *parse.Node, file string) {
	if base := strings.TrimSuffix(path.Base(file), path.Ext(file)); base != "middleware" && base != "proxy" {
		return
	}
	for _, s := range root.Children {
		d := s.Fields["declaration"]
		if s.Kind != "export_statement" || d == nil || d.Kind != "lexical_declaration" {
			continue
		}
		for _, v := range d.Children {
			if v.Kind == "variable_declarator" && text(v.Fields["name"]) == "config" {
				c.nodes = 0
				c.out.Consts = map[string]facts.LoginExpr{"config": c.expr(v.Fields["value"])}
			}
		}
	}
}

// scan finds the outermost functions to keep; name is what the node around
// one binds it to.
func (c *loginCapture) scan(n *parse.Node, name, class string) {
	if n == nil {
		return
	}
	if shapeFunctionKinds[n.Kind] {
		refuses := false
		if own := text(n.Fields["name"]); own != "" {
			name = own
		}
		if serverDirective(n.Fields["body"]) || !c.only && (c.steps[uint32(n.Start)] || c.keep(n, name)) {
			c.lower(n, name, class)
			return
		}
		if b := n.Fields["body"]; !c.only && b != nil && !(c.quiet[0] <= int(b.Start) && int(b.End) <= c.quiet[1]) {
			if !loginRefuses.MatchString(b.Text) {
				c.quiet = [2]int{int(b.Start), int(b.End)}
			} else {
				refuses = true
			}
		}
		if refuses {
			at := c.lower(n, name, class)
			if b := n.Fields["body"]; b != nil && b.Kind == "statement_block" && len(c.out.Functions[at-1].Body) > 1 {
				c.out.Functions[at-1].Aside = true
				c.outline(n)
			}
			return
		}
		if !c.only {
			c.outline(n)
		}
	}
	if n.Kind == "call_expression" {
		if f, args := n.Fields["function"], n.Fields["arguments"]; f != nil && args != nil && (c.procedures || f.Kind == "member_expression" && loginSteps[text(f.Fields["property"])]) {
			for _, a := range args.Children {
				c.steps[uint32(a.Start)] = true
			}
		}
	}
	for _, ch := range n.Children {
		child := ""
		switch n.Kind {
		case "variable_declarator":
			child = text(n.Fields["name"])
		case "pair":
			child = text(n.Fields["key"])
		case "assignment_expression":
			if l := n.Fields["left"]; l != nil {
				child = text(l)
				child = child[strings.LastIndex(child, ".")+1:]
			}
		case "public_field_definition":
			child = text(n.Fields["name"])
		case "parenthesized_expression", "as_expression", "satisfies_expression":
			child = name
		}
		in := class
		if n.Kind == "class_declaration" || n.Kind == "class" {
			in = text(n.Fields["name"])
		}
		c.scan(ch, child, in)
	}
}

func (c *loginCapture) keep(n *parse.Node, name string) bool {
	if c.route || loginName.MatchString(name) || name == "constructor" {
		return true
	}
	for _, p := range loginItems(n) {
		if name, typ := loginParam(p); loginParams.MatchString(name) || loginTypes.MatchString(typ) || loginApp.MatchString(p.Text) || loginPick.MatchString(p.Text) {
			return true
		}
	}
	body := text(n.Fields["body"])
	return loginTypes.MatchString(text(n.Fields["return_type"])) || loginBody.MatchString(body) || loginFactory.MatchString(body)
}

// loginApp matches a parameter that is given an application or router: the
// function may add middleware to it.
var loginApp = regexp.MustCompile(`^\s*(\{[^{}]*\b(app|router|server)\b[^{}]*\}|(app|router|server|application)\b)`)

// loginPick matches a parameter that takes the request, the context or a login
// out of an object: ({ ctx, input }) => ...
var loginPick = regexp.MustCompile(`^\s*\{[^{}]*\b(ctx|context|req|request|session|next)\b[^{}]*\}`)

// loginRefuses matches the code of a function that may refuse a request or
// make the answer or error that does: such a helper is kept whatever its name.
var loginRefuses = regexp.MustCompile(`\bthrow\b|\bnew\s+[\w$.]*(Error|Exception|Response)\b|\bResponse\.(json|redirect|error)\(|\.(status|sendStatus|writeHead)\(|\b(redirect|unauthorized|forbidden|createError|createHttpError)\(`)

// loginFactory matches the code of a function that makes a function of a
// request: (options) => (req, res, next) => ..., (fn) => (...args) => ...
var loginFactory = regexp.MustCompile(`\(\s*(_?(req|request)\b[^()]*|\.\.\.\w+\s*)\)\s*(=>|\{)`)

// loginBody matches the code of a function that may read a login without a
// request in its hands, as Next.js lets it.
var loginBody = regexp.MustCompile(`\b(cookies|headers|getServerSession|currentUser|auth|getUser|getSession|getToken|getClaims)\(`)

// outline keeps what a function that is not kept calls.
func (c *loginCapture) outline(n *parse.Node) {
	o := facts.LoginOutline{Offset: int(n.Start)}
	var walk func(*parse.Node)
	walk = func(m *parse.Node) {
		if m == nil || len(o.Calls) > 60 {
			return
		}
		if m.Kind == "call_expression" {
			name := "?"
			if f := m.Fields["function"]; f != nil && (f.Kind == "identifier" || f.Kind == "member_expression") && len(f.Text) <= 80 {
				name = strings.Join(strings.Fields(f.Text), "")
			}
			if !contains(o.Calls, name) {
				o.Calls = append(o.Calls, name)
			}
		}
		for _, ch := range m.Children {
			walk(ch)
		}
	}
	walk(n.Fields["body"])
	c.out.Outlines = append(c.out.Outlines, o)
}

func loginItems(n *parse.Node) []*parse.Node {
	if p := n.Fields["parameter"]; p != nil {
		return []*parse.Node{p}
	}
	var out []*parse.Node
	if p := n.Fields["parameters"]; p != nil {
		for _, item := range p.Children {
			if item.Kind != "comment" && !thisParameter(item) {
				out = append(out, item)
			}
		}
	}
	return out
}

func loginPattern(item *parse.Node) *parse.Node {
	if item.Kind == "required_parameter" || item.Kind == "optional_parameter" {
		return item.Fields["pattern"]
	}
	return item
}

func loginParam(item *parse.Node) (name, typ string) {
	if t := item.Fields["type"]; t != nil {
		typ = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(t.Text), ":"))
		if len(typ) > 80 {
			typ = typ[:80]
		}
	}
	p := loginPattern(item)
	if p != nil && p.Kind == "assignment_pattern" {
		p = p.Fields["left"]
	}
	if p != nil && p.Kind == "identifier" {
		name = p.Text
	}
	return name, typ
}

func (c *loginCapture) lower(n *parse.Node, name, class string) int {
	if c.promises == nil {
		c.promises = readPromises(n)
		defer func() { c.promises = nil }()
	}
	f := facts.LoginFunction{Async: loginAsync(n), Name: name, Class: class, Recv: "this", Line: int(n.Row) + 1, Col: int(n.Column), Offset: int(n.Start)}
	if n.Kind == "arrow_function" {
		// An arrow function sees the "this" around it.
		f.Recv = ""
	}
	var first []facts.LoginStmt
	for i, item := range loginItems(n) {
		prm := facts.LoginParam{}
		prm.Name, prm.Type = loginParam(item)
		p := loginPattern(item)
		// An argument that is left out is undefined.
		prm.Default = &facts.LoginExpr{K: facts.LoginNil, N: undefined}
		if v := item.Fields["value"]; v != nil {
			x := c.expr(v)
			prm.Default = &x
		} else if p != nil && p.Kind == "assignment_pattern" {
			x := c.expr(p.Fields["right"])
			prm.Default = &x
			p = p.Fields["left"]
		}
		if p != nil && p.Kind == "rest_pattern" {
			prm.Name, prm.Type = text(firstNamedNode(p)), "..."
		} else if p != nil && p.Kind != "identifier" {
			prm.Name = "\x00p" + string(rune('0'+i%10))
			first = append(first, c.pattern(p, facts.LoginExpr{K: facts.LoginName, N: prm.Name})...)
		}
		f.Params = append(f.Params, prm)
	}
	c.out.Functions = append(c.out.Functions, f)
	index := len(c.out.Functions)
	outer := c.nodes
	c.nodes = 0
	body := n.Fields["body"]
	list := first
	if body != nil && body.Kind == "statement_block" {
		list = append(list, c.block(body)...)
	} else if body != nil {
		list = append(list, facts.LoginStmt{K: facts.LoginReturn, L: int(body.Row) + 1, Xs: []facts.LoginExpr{c.expr(body)}})
	}
	c.out.Functions[index-1].Body = list
	c.out.Functions[index-1].Cut = c.nodes > maxLoginNodes
	c.nodes += outer
	return index
}

func firstNamedNode(n *parse.Node) *parse.Node {
	for _, ch := range n.Children {
		if ch.Kind != "comment" {
			return ch
		}
	}
	return nil
}

// block lowers statements; a function declaration is there from the start.
func (c *loginCapture) block(n *parse.Node) []facts.LoginStmt {
	if n == nil {
		return nil
	}
	if n.Kind != "statement_block" && n.Kind != "switch_case" && n.Kind != "switch_default" {
		return c.stmt(n)
	}
	var first, out []facts.LoginStmt
	for _, s := range n.Children {
		if n.Fields["value"] == s && n.Kind == "switch_case" {
			continue
		}
		if c.nodes > maxLoginNodes {
			break
		}
		l := c.stmt(s)
		if s.Kind == "function_declaration" {
			first = append(first, l...)
			continue
		}
		out = append(out, l...)
	}
	return append(first, out...)
}

func (c *loginCapture) stmt(n *parse.Node) []facts.LoginStmt {
	c.nodes++
	l := int(n.Row) + 1
	one := func(s facts.LoginStmt) []facts.LoginStmt { s.L = l; return []facts.LoginStmt{s} }
	switch n.Kind {
	case "comment", "empty_statement", "interface_declaration", "type_alias_declaration", "class_declaration", "import_statement", "enum_declaration":
		return nil
	case "statement_block":
		return one(facts.LoginStmt{K: facts.LoginBlock, A: c.block(n)})
	case "expression_statement":
		if out := c.destructured(firstNamedNode(n)); out != nil {
			return out
		}
		x := c.expr(firstNamedNode(n))
		return one(facts.LoginStmt{K: facts.LoginDo, X: &x})
	case "lexical_declaration", "variable_declaration":
		var out []facts.LoginStmt
		for _, d := range n.Children {
			if d.Kind != "variable_declarator" {
				continue
			}
			name, v := d.Fields["name"], d.Fields["value"]
			if name == nil {
				continue
			}
			if v == nil {
				out = append(out, facts.LoginStmt{K: facts.LoginLet, L: int(d.Row) + 1, N: []string{text(name)}})
				continue
			}
			x := c.expr(v)
			if name.Kind == "identifier" {
				out = append(out, facts.LoginStmt{K: facts.LoginLet, L: int(d.Row) + 1, N: []string{name.Text}, X: &x})
				continue
			}
			tmp := "\x00v"
			out = append(out, facts.LoginStmt{K: facts.LoginLet, L: int(d.Row) + 1, N: []string{tmp}, X: &x})
			out = append(out, c.pattern(name, facts.LoginExpr{K: facts.LoginName, N: tmp})...)
		}
		return out
	case "function_declaration", "generator_function_declaration":
		return one(facts.LoginStmt{K: facts.LoginLet, N: []string{text(n.Fields["name"])}, X: &facts.LoginExpr{K: facts.LoginFunc, F: c.lower(n, "", "")}})
	case "return_statement":
		if v := firstNamedNode(n); v != nil {
			return one(facts.LoginStmt{K: facts.LoginReturn, Xs: []facts.LoginExpr{c.expr(v)}})
		}
		return one(facts.LoginStmt{K: facts.LoginReturn})
	case "throw_statement":
		x := c.expr(firstNamedNode(n))
		return one(facts.LoginStmt{K: facts.LoginThrow, X: &x})
	case "if_statement":
		x := c.expr(n.Fields["condition"])
		out := facts.LoginStmt{K: facts.LoginIf, X: &x, A: c.block(n.Fields["consequence"])}
		if e := n.Fields["alternative"]; e != nil {
			if e.Kind == "else_clause" {
				e = firstNamedNode(e)
			}
			out.B = c.block(e)
		}
		return one(out)
	case "for_statement", "while_statement", "do_statement":
		out := facts.LoginStmt{K: facts.LoginLoop, A: c.block(n.Fields["body"])}
		if i := n.Fields["initializer"]; i != nil && strings.HasSuffix(i.Kind, "_declaration") {
			return one(facts.LoginStmt{K: facts.LoginBlock, A: append(c.stmt(i), out)})
		}
		return one(out)
	case "for_in_statement":
		x := c.expr(n.Fields["right"])
		name := ""
		if left := n.Fields["left"]; left != nil && left.Kind == "identifier" {
			name = left.Text
		}
		return one(facts.LoginStmt{K: facts.LoginLoop, X: &x, N: []string{name}, A: c.block(n.Fields["body"])})
	case "break_statement", "continue_statement":
		if firstNamedNode(n) != nil {
			return one(facts.LoginStmt{K: facts.LoginOther})
		}
		out := facts.LoginStmt{K: facts.LoginLeave}
		if n.Kind == "continue_statement" {
			out.N = []string{"continue"}
		}
		return one(out)
	case "try_statement":
		out := facts.LoginStmt{K: facts.LoginTry, A: c.block(n.Fields["body"])}
		if h := n.Fields["handler"]; h != nil {
			k := facts.LoginStmt{K: facts.LoginCase, L: int(h.Row) + 1, A: c.block(h.Fields["body"])}
			if p := h.Fields["parameter"]; p != nil && p.Kind == "identifier" {
				k.N = []string{p.Text}
			}
			out.B = []facts.LoginStmt{k}
		}
		if f := n.Fields["finalizer"]; f != nil {
			out.C = c.block(f.Fields["body"])
		}
		return one(out)
	case "switch_statement":
		x := c.expr(n.Fields["value"])
		out := facts.LoginStmt{K: facts.LoginSwitch, X: &x}
		if b := n.Fields["body"]; b != nil {
			var pending []facts.LoginExpr
			for _, k := range b.Children {
				if k.Kind != "switch_case" && k.Kind != "switch_default" {
					continue
				}
				s := facts.LoginStmt{K: facts.LoginCase, L: int(k.Row) + 1, A: c.block(k)}
				if k.Kind == "switch_case" {
					s.Xs = append(pending, c.expr(k.Fields["value"]))
					if len(s.A) == 0 {
						// It runs on into the next case.
						pending = s.Xs
						continue
					}
				}
				pending = nil
				out.A = append(out.A, s)
			}
		}
		return one(out)
	}
	return one(facts.LoginStmt{K: facts.LoginOther})
}

// undefined is the N of a LoginNil that is JavaScript's undefined, not null.
const undefined = "undefined"

// destructured lowers ({ auth, error } = await parse(request)), nil for any
// other expression.
func (c *loginCapture) destructured(n *parse.Node) []facts.LoginStmt {
	for n != nil && n.Kind == "parenthesized_expression" {
		n = firstNamedNode(n)
	}
	if n == nil || n.Kind != "assignment_expression" {
		return nil
	}
	left := n.Fields["left"]
	if left == nil || left.Kind != "object_pattern" && left.Kind != "array_pattern" {
		return nil
	}
	x := c.expr(n.Fields["right"])
	tmp := "\x00v"
	out := []facts.LoginStmt{{K: facts.LoginLet, L: int(n.Row) + 1, N: []string{tmp}, X: &x}}
	return append(out, c.pattern(left, facts.LoginExpr{K: facts.LoginName, N: tmp})...)
}

// unknownNames gives every name an assignment's pattern sets a value that is
// not known.
func (c *loginCapture) unknownNames(p *parse.Node) []facts.LoginExpr {
	var out []facts.LoginExpr
	var walk func(*parse.Node)
	walk = func(m *parse.Node) {
		if m == nil {
			return
		}
		if m.Kind == "identifier" || m.Kind == "shorthand_property_identifier_pattern" {
			out = append(out, facts.LoginExpr{K: facts.LoginAssign, O: &facts.LoginExpr{K: facts.LoginName, N: m.Text}, A: []facts.LoginExpr{{K: facts.LoginAny}}})
		}
		for _, ch := range m.Children {
			walk(ch)
		}
	}
	walk(p)
	return out
}

// pattern binds the names of an object or array pattern to members of from.
func (c *loginCapture) pattern(p *parse.Node, from facts.LoginExpr) []facts.LoginStmt {
	l := int(p.Row) + 1
	let := func(name string, x facts.LoginExpr) facts.LoginStmt {
		return facts.LoginStmt{K: facts.LoginLet, L: l, N: []string{name}, X: &x}
	}
	member := func(key string) facts.LoginExpr {
		o := from
		return facts.LoginExpr{K: facts.LoginMember, N: key, O: &o}
	}
	var out []facts.LoginStmt
	value := func(v *parse.Node, x facts.LoginExpr) {
		if v != nil && (v.Kind == "assignment_pattern" || v.Kind == "object_assignment_pattern") {
			x = facts.LoginExpr{K: facts.LoginElse, A: []facts.LoginExpr{x, c.expr(v.Fields["right"])}}
			v = v.Fields["left"]
		}
		if v == nil {
			return
		}
		if v.Kind == "object_pattern" || v.Kind == "array_pattern" {
			out = append(out, c.pattern(v, x)...)
			return
		}
		out = append(out, let(text(v), x))
	}
	switch p.Kind {
	case "object_pattern":
		for _, ch := range p.Children {
			switch ch.Kind {
			case "shorthand_property_identifier_pattern":
				out = append(out, let(ch.Text, member(ch.Text)))
			case "object_assignment_pattern":
				value(ch, member(text(ch.Fields["left"])))
			case "pair_pattern":
				value(ch.Fields["value"], member(strings.Trim(text(ch.Fields["key"]), `"'`)))
			case "rest_pattern":
				out = append(out, let(text(firstNamedNode(ch)), facts.LoginExpr{K: facts.LoginAny, A: []facts.LoginExpr{from}}))
			}
		}
	case "array_pattern":
		i := 0
		for _, ch := range p.Children {
			if ch.Kind == "comment" {
				continue
			}
			o := from
			value(ch, facts.LoginExpr{K: facts.LoginIndex, O: &o, A: []facts.LoginExpr{{K: facts.LoginNumber, N: string(rune('0' + i%10))}}})
			i++
		}
	}
	return out
}

func loginOperator(n *parse.Node) string {
	if op := text(n.Fields["operator"]); op != "" {
		return op
	}
	if len(n.Tokens) > 0 {
		return n.Tokens[0]
	}
	return ""
}

var loginOps = map[string]string{"&&": facts.LoginAnd, "||": facts.LoginOr, "??": facts.LoginElse, "==": facts.LoginEqual, "===": facts.LoginEqual,
	"!=": facts.LoginDiffer, "!==": facts.LoginDiffer, "<": facts.LoginLess, ">": facts.LoginMore, "in": facts.LoginAny}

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
	case "parenthesized_expression", "await_expression", "as_expression", "satisfies_expression", "non_null_expression":
		return c.expr(firstNamedNode(n))
	case "type_assertion":
		if k := n.Children; len(k) > 0 {
			return c.expr(k[len(k)-1])
		}
	case "identifier", "this", "super":
		if n.Text == "undefined" {
			return facts.LoginExpr{K: facts.LoginNil, N: undefined}
		}
		return facts.LoginExpr{K: facts.LoginName, N: n.Text}
	case "null":
		return facts.LoginExpr{K: facts.LoginNil}
	case "undefined":
		return facts.LoginExpr{K: facts.LoginNil, N: undefined}
	case "true":
		return facts.LoginExpr{K: facts.LoginTrue}
	case "false":
		return facts.LoginExpr{K: facts.LoginFalse}
	case "number":
		return facts.LoginExpr{K: facts.LoginNumber, N: n.Text}
	case "string":
		if s := strings.Trim(n.Text, "\"'"); len(s) <= 200 {
			return facts.LoginExpr{K: facts.LoginString, N: s}
		}
		return facts.LoginExpr{K: facts.LoginText}
	case "template_string":
		var in []facts.LoginExpr
		for _, ch := range n.Children {
			if ch.Kind == "template_substitution" {
				in = append(in, c.expr(firstNamedNode(ch)))
			}
		}
		if len(in) == 0 && len(n.Text) <= 200 {
			return facts.LoginExpr{K: facts.LoginString, N: strings.Trim(n.Text, "`")}
		}
		x := facts.LoginExpr{K: facts.LoginText, A: in}
		if t := strings.Trim(n.Text, "`"); len(t) <= 160 && !strings.Contains(t, "\n") {
			x.N = strings.ReplaceAll(t, "${", "{")
		}
		return x
	case "member_expression":
		o := c.expr(n.Fields["object"])
		return facts.LoginExpr{K: facts.LoginMember, N: text(n.Fields["property"]), O: &o, Q: loginOptional(n)}
	case "subscript_expression":
		o := c.expr(n.Fields["object"])
		return facts.LoginExpr{K: facts.LoginIndex, O: &o, A: []facts.LoginExpr{c.expr(n.Fields["index"])}, Q: loginOptional(n)}
	case "call_expression", "new_expression":
		x := facts.LoginExpr{K: facts.LoginCall, L: int(n.Row) + 1, P: c.promises[n]}
		fn := n.Fields["function"]
		if n.Kind == "new_expression" {
			x.K, fn = facts.LoginNew, n.Fields["constructor"]
		}
		o := c.expr(fn)
		x.O = &o
		if a := n.Fields["arguments"]; a != nil && a.Kind == "arguments" {
			for _, ch := range a.Children {
				if ch.Kind == "comment" {
					continue
				}
				if ch.Kind == "spread_element" {
					in := c.expr(firstNamedNode(ch))
					x.A = append(x.A, facts.LoginExpr{K: facts.LoginSpread, O: &in})
					continue
				}
				x.A = append(x.A, c.expr(ch))
			}
		}
		return x
	case "unary_expression":
		o := c.expr(n.Fields["argument"])
		switch loginOperator(n) {
		case "!":
			return facts.LoginExpr{K: facts.LoginNot, O: &o}
		case "void":
			return facts.LoginExpr{K: facts.LoginNil, N: undefined}
		case "typeof":
			return facts.LoginExpr{K: facts.LoginAny, N: "typeof", A: []facts.LoginExpr{o}}
		case "delete":
			if o.K == facts.LoginMember {
				return facts.LoginExpr{K: facts.LoginAssign, O: &o, A: []facts.LoginExpr{{K: facts.LoginNil, N: undefined}}}
			}
		}
		return facts.LoginExpr{K: facts.LoginAny, A: []facts.LoginExpr{o}}
	case "binary_expression":
		k := loginOps[loginOperator(n)]
		if k == "" {
			k = facts.LoginAny
		}
		x := facts.LoginExpr{K: k, L: int(n.Row) + 1, A: []facts.LoginExpr{c.expr(n.Fields["left"]), c.expr(n.Fields["right"])}}
		if op := loginOperator(n); k == facts.LoginAny && (op == "+" || op == ">=" || op == "<=" || op == "instanceof" || op == "in") {
			x.N = op
		} else if op == "==" || op == "!=" {
			// They take null for undefined.
			x.N = "=="
		}
		return x
	case "ternary_expression":
		return facts.LoginExpr{K: facts.LoginCond, A: []facts.LoginExpr{c.expr(n.Fields["condition"]), c.expr(n.Fields["consequence"]), c.expr(n.Fields["alternative"])}}
	case "assignment_expression":
		left := n.Fields["left"]
		if left != nil && (left.Kind == "identifier" || left.Kind == "member_expression") {
			o := c.expr(left)
			return facts.LoginExpr{K: facts.LoginAssign, O: &o, A: []facts.LoginExpr{c.expr(n.Fields["right"])}}
		}
		if left != nil && left.Kind == "subscript_expression" {
			o := c.expr(left)
			return facts.LoginExpr{K: facts.LoginAssign, O: &o, A: []facts.LoginExpr{c.expr(n.Fields["right"])}}
		}
		return facts.LoginExpr{K: facts.LoginAny, A: append([]facts.LoginExpr{c.expr(n.Fields["right"])}, c.unknownNames(left)...)}
	case "augmented_assignment_expression":
		// a ||= b, a ??= b, a &&= b; every other operator gives a value that
		// is not known.
		left := n.Fields["left"]
		if left != nil && (left.Kind == "identifier" || left.Kind == "member_expression") {
			o := c.expr(left)
			k, name := loginOps[strings.TrimSuffix(loginOperator(n), "=")], ""
			if k != facts.LoginAnd && k != facts.LoginOr && k != facts.LoginElse {
				k = facts.LoginAny
				if loginOperator(n) == "+=" {
					name = "+"
				}
			}
			return facts.LoginExpr{K: facts.LoginAssign, O: &o, A: []facts.LoginExpr{{K: k, N: name, A: []facts.LoginExpr{o, c.expr(n.Fields["right"])}}}}
		}
	case "update_expression":
		if a := n.Fields["argument"]; a != nil && (a.Kind == "identifier" || a.Kind == "member_expression") {
			o := c.expr(a)
			return facts.LoginExpr{K: facts.LoginAssign, O: &o, A: []facts.LoginExpr{none}}
		}
		return none
	case "object":
		x := facts.LoginExpr{K: facts.LoginObject}
		add := func(k string, v facts.LoginExpr) { x.Keys, x.A = append(x.Keys, k), append(x.A, v) }
		for _, ch := range n.Children {
			switch ch.Kind {
			case "pair":
				key := ch.Fields["key"]
				if key != nil && key.Kind == "computed_property_name" {
					add("...", none)
					continue
				}
				add(strings.Trim(text(key), `"'`), c.expr(ch.Fields["value"]))
			case "shorthand_property_identifier":
				add(ch.Text, facts.LoginExpr{K: facts.LoginName, N: ch.Text})
			case "spread_element":
				add("...", c.expr(firstNamedNode(ch)))
			case "method_definition":
				add(text(ch.Fields["name"]), facts.LoginExpr{K: facts.LoginFunc, F: c.lower(ch, "", "")})
			}
		}
		return x
	case "array":
		var out []facts.LoginExpr
		for _, ch := range n.Children {
			if ch.Kind == "comment" {
				continue
			}
			if ch.Kind == "spread_element" {
				return facts.LoginExpr{K: facts.LoginAny, A: parts(n.Children)}
			}
			out = append(out, c.expr(ch))
		}
		return facts.LoginExpr{K: facts.LoginList, A: out}
	case "arrow_function", "function_expression", "function":
		return facts.LoginExpr{K: facts.LoginFunc, F: c.lower(n, "", "")}
	case "sequence_expression":
		if k := n.Children; len(k) > 0 {
			return c.expr(k[len(k)-1])
		}
	case "regex", "class", "type_arguments":
		return none
	}
	return facts.LoginExpr{K: facts.LoginAny, A: parts(n.Children)}
}

func loginOptional(n *parse.Node) bool {
	if n.Fields["optional_chain"] != nil {
		return true
	}
	for _, ch := range n.Children {
		if ch.Kind == "optional_chain" {
			return true
		}
	}
	return hasToken(n, "?.")
}
