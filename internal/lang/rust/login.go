package rust

import (
	"regexp"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// This file lowers Rust functions for login checks (package logincheck):
// extractors, middleware functions, the answers of error types and the
// helpers whose name speaks of a login. `match`, `if let` and `?` become
// tests of Option and Result values; a block's last expression is its
// value.

var loginName = regexp.MustCompile(`(?i)(auth|token|session|user|jwt|login|credential|key|cookie|verify|valid|perm|admin|role|principal|identity|bearer|error|from_request|into_response)`)

var loginTypes = regexp.MustCompile(`\b(Next|Request|Parts|HeaderMap|CookieJar|TypedHeader|IntoResponse|Response|Json|State|StatusCode)\b`)

const maxLoginNodes = 4000

type loginCapture struct {
	out   *facts.LoginSyntax
	nodes int
	temps int
}

func safeCaptureLogin(source []byte, root *parse.Node) (out *facts.LoginSyntax) {
	defer func() {
		if recover() != nil {
			out = nil
		}
	}()
	if s := string(source); !strings.Contains(s, "axum") && !strings.Contains(s, "http") {
		return nil
	}
	c := &loginCapture{out: &facts.LoginSyntax{Version: facts.LoginVersion}}
	c.walk(root, "")
	if len(c.out.Functions) == 0 {
		return nil
	}
	return c.out
}

func (c *loginCapture) walk(n *parse.Node, class string) {
	if n == nil {
		return
	}
	switch n.Kind {
	case "function_item":
		name := facts.Text(n.Fields["name"])
		if loginName.MatchString(name) || loginTypes.MatchString(facts.Text(n.Fields["parameters"])+" "+facts.Text(n.Fields["return_type"])) {
			c.function(n, facts.LoginFunction{Name: name, Class: class})
		}
		return
	case "impl_item":
		self := compactType(facts.Text(n.Fields["type"]))
		if i := strings.Index(self, "<"); i > 0 {
			self = self[:i]
		}
		c.walk(n.Fields["body"], lastPart(self))
		return
	}
	for _, ch := range n.Children {
		c.walk(ch, class)
	}
}

func lastPart(p string) string { return p[strings.LastIndex(p, ":")+1:] }

func (c *loginCapture) function(n *parse.Node, f facts.LoginFunction) int {
	f.Line, f.Col = line(n), int(n.Column)
	if ps := n.Fields["parameters"]; ps != nil {
		for _, p := range ps.Children {
			switch p.Kind {
			case "self_parameter":
				f.Recv = "self"
			case "parameter":
				prm := facts.LoginParam{Type: compactType(facts.Text(p.Fields["type"]))}
				if len(prm.Type) > 120 {
					prm.Type = prm.Type[:120]
				}
				names := loginNames(p.Fields["pattern"])
				if len(names) > 0 {
					prm.Name = names[0]
				}
				f.Params = append(f.Params, prm)
			case "identifier":
				// A closure's bare parameter.
				f.Params = append(f.Params, facts.LoginParam{Name: p.Text})
			}
		}
	}
	c.out.Functions = append(c.out.Functions, f)
	index := len(c.out.Functions)
	outer := c.nodes
	c.nodes = 0
	body := c.tail(n.Fields["body"], returned)
	c.out.Functions[index-1].Body = body
	c.out.Functions[index-1].Cut = c.nodes > maxLoginNodes
	c.nodes += outer
	return index
}

// loginNames are the names a pattern binds, in order.
func loginNames(n *parse.Node) []string {
	if n == nil {
		return nil
	}
	switch n.Kind {
	case "identifier", "shorthand_field_identifier":
		if n.Text == "None" || n.Text != "" && n.Text[0] >= 'A' && n.Text[0] <= 'Z' {
			return nil
		}
		return []string{n.Text}
	case "scoped_identifier", "type_identifier", "field_identifier":
		return nil
	}
	var out []string
	for _, ch := range n.Children {
		out = append(out, loginNames(ch)...)
	}
	return out
}

// sink says what happens with a value.
type sink func(l int, x facts.LoginExpr) facts.LoginStmt

func returned(l int, x facts.LoginExpr) facts.LoginStmt {
	return facts.LoginStmt{K: facts.LoginReturn, L: l, Xs: []facts.LoginExpr{x}}
}

func dropped(l int, x facts.LoginExpr) facts.LoginStmt {
	return facts.LoginStmt{K: facts.LoginDo, L: l, X: &x}
}

func bound(names []string) sink {
	return func(l int, x facts.LoginExpr) facts.LoginStmt {
		return facts.LoginStmt{K: facts.LoginLet, L: l, N: names, X: &x}
	}
}

func loginValue(n *parse.Node) *parse.Node {
	for n != nil && (n.Kind == "parenthesized_expression" || n.Kind == "await_expression" || n.Kind == "reference_expression" || n.Kind == "type_cast_expression") {
		var in *parse.Node
		for _, ch := range n.Children {
			if ch.Kind != "mutable_specifier" && ch.Kind != "line_comment" && ch.Kind != "block_comment" {
				in = ch
				break
			}
		}
		n = in
	}
	return n
}

// tail lowers an expression whose value goes to into: branches give theirs
// one by one.
func (c *loginCapture) tail(n *parse.Node, into sink) []facts.LoginStmt {
	n = loginValue(n)
	if n == nil {
		return nil
	}
	c.nodes++
	l := line(n)
	switch n.Kind {
	case "block", "unsafe_block", "async_block":
		if n.Kind != "block" {
			for _, ch := range n.Children {
				if ch.Kind == "block" {
					return c.tail(ch, into)
				}
			}
			return nil
		}
		return []facts.LoginStmt{{K: facts.LoginBlock, A: c.block(n, into)}}
	case "if_expression":
		out := facts.LoginStmt{K: facts.LoginIf, L: l}
		pre, cond, binds := c.condition(n.Fields["condition"])
		out.X = &cond
		out.A = append(binds, c.tail(n.Fields["consequence"], into)...)
		if e := n.Fields["alternative"]; e != nil {
			if e.Kind == "else_clause" {
				e = firstReal(e)
			}
			out.B = c.tail(e, into)
		}
		return append(pre, out)
	case "match_expression":
		c.temps++
		tmp := "\x00m" + string(rune('a'+c.temps%26))
		v := c.expr(n.Fields["value"])
		out := []facts.LoginStmt{{K: facts.LoginLet, L: l, N: []string{tmp}, X: &v}}
		var arms []facts.LoginStmt
		if b := n.Fields["body"]; b != nil {
			for _, a := range b.Children {
				if a.Kind != "match_arm" {
					continue
				}
				p := a.Fields["pattern"]
				cond, binds := c.pattern(firstReal(p), facts.LoginExpr{K: facts.LoginName, N: tmp})
				if p != nil && p.Fields["condition"] != nil {
					cond = facts.LoginExpr{K: facts.LoginAnd, A: []facts.LoginExpr{cond, {K: facts.LoginAny}}}
				}
				arms = append(arms, facts.LoginStmt{K: facts.LoginIf, L: line(a), X: &cond, A: append(binds, c.tail(a.Fields["value"], into)...)})
			}
		}
		for i := len(arms) - 2; i >= 0; i-- {
			arms[i].B = []facts.LoginStmt{arms[i+1]}
		}
		if len(arms) > 0 {
			out = append(out, arms[0])
		}
		return out
	case "return_expression":
		return c.tail(firstReal(n), returned)
	case "loop_expression", "while_expression", "for_expression":
		out := facts.LoginStmt{K: facts.LoginLoop, L: l, A: c.tail(n.Fields["body"], dropped)}
		if n.Kind == "for_expression" {
			x := c.expr(n.Fields["value"])
			out.X = &x
			out.N = loginNames(n.Fields["pattern"])
		}
		return []facts.LoginStmt{out}
	case "break_expression":
		return []facts.LoginStmt{{K: facts.LoginLeave, L: l}}
	case "continue_expression":
		return []facts.LoginStmt{{K: facts.LoginLeave, L: l, N: []string{"continue"}}}
	}
	return []facts.LoginStmt{into(l, c.expr(n))}
}

func firstReal(n *parse.Node) *parse.Node {
	if n == nil {
		return nil
	}
	for _, ch := range n.Children {
		if ch.Kind != "line_comment" && ch.Kind != "block_comment" {
			return ch
		}
	}
	if n.Kind == "match_pattern" {
		return &parse.Node{Kind: "_", Text: n.Text}
	}
	return nil
}

func (c *loginCapture) block(n *parse.Node, into sink) []facts.LoginStmt {
	var out []facts.LoginStmt
	for i, s := range n.Children {
		if c.nodes > maxLoginNodes {
			break
		}
		c.nodes++
		l := line(s)
		switch s.Kind {
		case "line_comment", "block_comment", "use_declaration", "const_item", "static_item", "struct_item", "enum_item", "impl_item", "empty_statement", "attribute_item", "function_item":
		case "let_declaration":
			v := s.Fields["value"]
			names := loginNames(s.Fields["pattern"])
			if v == nil {
				out = append(out, facts.LoginStmt{K: facts.LoginLet, L: l, N: names, X: &facts.LoginExpr{K: facts.LoginAny}})
				continue
			}
			if alt := s.Fields["alternative"]; alt != nil {
				// let Some(x) = v else { return ... };
				c.temps++
				tmp := "\x00m" + string(rune('a'+c.temps%26))
				x := c.expr(v)
				cond, binds := c.pattern(s.Fields["pattern"], facts.LoginExpr{K: facts.LoginName, N: tmp})
				out = append(out, facts.LoginStmt{K: facts.LoginLet, L: l, N: []string{tmp}, X: &x}, facts.LoginStmt{K: facts.LoginIf, L: l, X: &cond, B: c.tail(alt, dropped)})
				out = append(out, binds...)
				continue
			}
			if p := s.Fields["pattern"]; p != nil && p.Kind != "identifier" && p.Kind != "mut_pattern" {
				// The parts of a pattern are not followed.
				x := c.expr(v)
				out = append(out, facts.LoginStmt{K: facts.LoginDo, L: l, X: &x})
				for _, name := range names {
					out = append(out, facts.LoginStmt{K: facts.LoginLet, L: l, N: []string{name}, X: &facts.LoginExpr{K: facts.LoginAny}})
				}
				continue
			}
			if len(names) == 0 {
				names = []string{""}
			}
			out = append(out, c.tail(v, bound(names))...)
		case "expression_statement":
			out = append(out, c.tail(firstReal(s), c.statement(s, i == len(n.Children)-1, into))...)
		case "macro_invocation":
			out = append(out, into(l, c.expr(s)))
		default:
			// The block's last expression.
			out = append(out, c.tail(s, into)...)
		}
	}
	return out
}

// statement is the sink of an expression statement: a last `if` or `match`
// without a semicolon is the block's value.
func (c *loginCapture) statement(s *parse.Node, last bool, into sink) sink {
	if last && !strings.HasSuffix(strings.TrimSpace(s.Text), ";") {
		return into
	}
	return dropped
}

// condition lowers an if's condition; binds are the names it binds.
func (c *loginCapture) condition(n *parse.Node) (pre []facts.LoginStmt, cond facts.LoginExpr, binds []facts.LoginStmt) {
	n = loginValue(n)
	if n == nil {
		return nil, facts.LoginExpr{K: facts.LoginAny}, nil
	}
	if n.Kind == "let_condition" {
		c.temps++
		tmp := "\x00m" + string(rune('a'+c.temps%26))
		x := c.expr(n.Fields["value"])
		cond, binds = c.pattern(n.Fields["pattern"], facts.LoginExpr{K: facts.LoginName, N: tmp})
		return []facts.LoginStmt{{K: facts.LoginLet, L: line(n), N: []string{tmp}, X: &x}}, cond, binds
	}
	if n.Kind == "let_chain" {
		// Which parts hold is not decided; the names are not known.
		for _, name := range loginNames(n) {
			binds = append(binds, facts.LoginStmt{K: facts.LoginLet, N: []string{name}, X: &facts.LoginExpr{K: facts.LoginAny}})
		}
		return nil, facts.LoginExpr{K: facts.LoginAny}, binds
	}
	return nil, c.expr(n), nil
}

// pattern tests from against a pattern and binds its names.
func (c *loginCapture) pattern(p *parse.Node, from facts.LoginExpr) (facts.LoginExpr, []facts.LoginStmt) {
	always := facts.LoginExpr{K: facts.LoginTrue}
	if p == nil {
		return always, nil
	}
	is := func(name string) facts.LoginExpr {
		o := from
		return facts.LoginExpr{K: facts.LoginIs, N: lastPart(name), O: &o}
	}
	unknown := func(names []string) []facts.LoginStmt {
		var out []facts.LoginStmt
		for _, n := range names {
			out = append(out, facts.LoginStmt{K: facts.LoginLet, N: []string{n}, X: &facts.LoginExpr{K: facts.LoginAny}})
		}
		return out
	}
	switch p.Kind {
	case "_":
		if p.Text == "None" {
			return is("None"), nil
		}
		return always, nil
	case "match_pattern":
		return c.pattern(firstReal(p), from)
	case "identifier":
		if names := loginNames(p); len(names) == 1 {
			x := from
			return always, []facts.LoginStmt{{K: facts.LoginLet, N: names, X: &x}}
		}
		return is(p.Text), nil
	case "scoped_identifier":
		return is(compactType(p.Text)), nil
	case "tuple_struct_pattern", "struct_pattern":
		name := compactType(facts.Text(p.Fields["type"]))
		names := loginNames(p)
		if last := lastPart(name); (last == "Some" || last == "Ok" || last == "Err") && len(names) == 1 {
			x := from
			return is(name), []facts.LoginStmt{{K: facts.LoginLet, N: names, X: &x}}
		}
		return is(name), unknown(names)
	case "or_pattern":
		var out facts.LoginExpr
		for _, ch := range p.Children {
			cond, _ := c.pattern(ch, from)
			if out.K == "" {
				out = cond
			} else {
				out = facts.LoginExpr{K: facts.LoginOr, A: []facts.LoginExpr{out, cond}}
			}
		}
		return out, unknown(loginNames(p))
	case "ref_pattern", "mut_pattern", "reference_pattern":
		return c.pattern(p.Children[len(p.Children)-1], from)
	}
	return facts.LoginExpr{K: facts.LoginAny}, unknown(loginNames(p))
}

var loginOps = map[string]string{"&&": facts.LoginAnd, "||": facts.LoginOr, "==": facts.LoginEqual, "!=": facts.LoginDiffer, "<": facts.LoginLess, ">": facts.LoginMore}

func (c *loginCapture) expr(n *parse.Node) facts.LoginExpr {
	n = loginValue(n)
	c.nodes++
	none := facts.LoginExpr{K: facts.LoginAny}
	if n == nil || c.nodes > maxLoginNodes {
		return none
	}
	parts := func(list []*parse.Node) []facts.LoginExpr {
		var out []facts.LoginExpr
		for _, ch := range list {
			if ch.Kind != "line_comment" && ch.Kind != "block_comment" && ch.Kind != "type_arguments" {
				out = append(out, c.expr(ch))
			}
		}
		return out
	}
	switch n.Kind {
	case "identifier", "self":
		if n.Text == "None" {
			return facts.LoginExpr{K: facts.LoginNil}
		}
		return facts.LoginExpr{K: facts.LoginName, N: n.Text}
	case "scoped_identifier":
		return facts.LoginExpr{K: facts.LoginName, N: compactType(n.Text)}
	case "generic_function":
		return c.expr(n.Fields["function"])
	case "boolean_literal":
		if n.Text == "true" {
			return facts.LoginExpr{K: facts.LoginTrue}
		}
		return facts.LoginExpr{K: facts.LoginFalse}
	case "integer_literal":
		return facts.LoginExpr{K: facts.LoginNumber, N: n.Text}
	case "string_literal":
		if s := strings.Trim(n.Text, `"`); len(s) <= 200 {
			return facts.LoginExpr{K: facts.LoginString, N: s}
		}
		return facts.LoginExpr{K: facts.LoginText}
	case "unit_expression":
		return facts.LoginExpr{K: facts.LoginTrue}
	case "try_expression":
		o := c.expr(firstReal(n))
		return facts.LoginExpr{K: facts.LoginTryOp, O: &o}
	case "unary_expression":
		o := c.expr(firstReal(n))
		if strings.HasPrefix(strings.TrimSpace(n.Text), "!") {
			return facts.LoginExpr{K: facts.LoginNot, O: &o}
		}
		if strings.HasPrefix(strings.TrimSpace(n.Text), "*") {
			return o
		}
		return facts.LoginExpr{K: facts.LoginAny, A: []facts.LoginExpr{o}}
	case "binary_expression":
		op := facts.Text(n.Fields["operator"])
		if op == "" && len(n.Tokens) > 0 {
			op = n.Tokens[0]
		}
		k := loginOps[op]
		if k == "" {
			k = facts.LoginAny
		}
		return facts.LoginExpr{K: k, L: line(n), A: []facts.LoginExpr{c.expr(n.Fields["left"]), c.expr(n.Fields["right"])}}
	case "field_expression":
		o := c.expr(n.Fields["value"])
		return facts.LoginExpr{K: facts.LoginMember, N: facts.Text(n.Fields["field"]), O: &o}
	case "index_expression":
		if len(n.Children) == 2 {
			return facts.LoginExpr{K: facts.LoginAny, A: parts(n.Children)}
		}
	case "call_expression":
		fn := n.Fields["function"]
		x := facts.LoginExpr{K: facts.LoginCall, L: line(n)}
		if fn != nil && fn.Kind == "generic_function" {
			// extensions.get::<CurrentUser>(): the type is an argument.
			if t := fn.Fields["type_arguments"]; t != nil && len(facts.Text(t)) < 120 {
				x.N = compactType(t.Text)
			}
		}
		o := c.expr(fn)
		x.O = &o
		if a := n.Fields["arguments"]; a != nil {
			x.A = parts(a.Children)
		}
		return x
	case "closure_expression":
		f := facts.LoginFunction{}
		return facts.LoginExpr{K: facts.LoginFunc, F: c.function(n, f)}
	case "tuple_expression", "array_expression":
		return facts.LoginExpr{K: facts.LoginList, A: parts(n.Children)}
	case "assignment_expression":
		left := loginValue(n.Fields["left"])
		if left != nil && (left.Kind == "identifier" || left.Kind == "field_expression") {
			o := c.expr(left)
			return facts.LoginExpr{K: facts.LoginAssign, O: &o, A: []facts.LoginExpr{c.expr(n.Fields["right"])}}
		}
	case "struct_expression":
		// A struct or a variant with fields.
		o := facts.LoginExpr{K: facts.LoginName, N: compactType(facts.Text(n.Fields["name"]))}
		return facts.LoginExpr{K: facts.LoginNew, L: line(n), O: &o}
	case "if_expression", "match_expression", "block":
		// A value given by branches inside a larger expression.
		return none
	case "macro_invocation", "float_literal", "char_literal":
		return none
	}
	return facts.LoginExpr{K: facts.LoginAny, A: parts(n.Children)}
}
