package rust

import (
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// Records, statements and expressions of the entry capture.

// newRecord appends a record and returns its frame; parent is the frame
// the record is written in (nil for an item at module level).
func (c *entryCapture) newRecord(n *parse.Node, parent *entryFrame, block int, kind, name, module string) *entryFrame {
	index := len(c.out.Funcs)
	f := facts.RsEntryFunc{Kind: kind, Name: name, Module: module, Span: rspan(n),
		Blocks: []facts.RsBlock{{Kind: facts.RsBlockBody}}, BlockSpans: []facts.RsSpan{rspan(n)}}
	if parent != nil {
		f.Parent, f.Block = parent.index+1, block
	}
	c.out.Funcs = append(c.out.Funcs, f)
	fr := &entryFrame{index: index, module: module}
	fr.f = &facts.RsEntryFunc{}
	*fr.f = f
	return fr
}

// commit stores a record's frame back into the list, its lists cut to
// their length (the payload of every file stays in memory while a
// repository is indexed).
func (c *entryCapture) commit(fr *entryFrame) {
	f := fr.f
	if len(f.Flow) == 0 {
		f.Flow = []facts.RsFlow{{}}
	}
	f.Blocks, f.BlockSpans, f.Bindings, f.Calls = exact(f.Blocks), exact(f.BlockSpans), exact(f.Bindings), exact(f.Calls)
	f.Structs, f.Stores, f.Jumps, f.Tries = exact(f.Structs), exact(f.Stores), exact(f.Jumps), exact(f.Tries)
	f.Matches, f.Suspends, f.Exits, f.Attrs = exact(f.Matches), exact(f.Suspends), exact(f.Exits), exact(f.Attrs)
	f.Uses, f.Flow, f.Params = exact(f.Uses), exact(f.Flow), exact(f.Params)
	c.out.Funcs[fr.index] = *f
}

// exact returns a list without spare capacity.
func exact[T any](s []T) []T {
	if cap(s) == len(s) {
		return s
	}
	return append(make([]T, 0, len(s)), s...)
}

// newBlock opens a block of kind inside parent; n is the syntax it spans.
func (c *entryCapture) newBlock(fr *entryFrame, kind string, parent int, n *parse.Node) int {
	fr.f.Blocks = append(fr.f.Blocks, facts.RsBlock{Kind: kind, Parent: parent})
	fr.f.BlockSpans = append(fr.f.BlockSpans, rspan(n))
	return len(fr.f.Blocks) - 1
}

// function captures a fn item or signature as a record; returns 1 + its
// index.
func (c *entryCapture) function(n *parse.Node, ctx itemCtx, item int, name string) int {
	fr := c.newRecord(n, ctx.fr, ctx.block, facts.RsFuncFunction, name, ctx.module)
	f := fr.f
	f.Item = item
	f.Generics = typeParamNames(n.Fields["type_parameters"])
	for _, ch := range n.Children {
		if ch.Kind != "function_modifiers" {
			continue
		}
		for _, t := range ch.Tokens {
			switch t {
			case "async":
				f.Async = true
			case "const":
				f.Const = true
			case "unsafe":
				f.Unsafe = true
			case "extern":
				f.Extern = "C"
			}
		}
		for _, m := range ch.Children {
			if m.Kind == "extern_modifier" {
				f.Extern = "C"
				if s := firstOfKind(m, "string_literal"); s != nil {
					f.Extern, _ = StringLiteral(s.Text)
				}
			}
		}
	}
	c.params(fr, n.Fields["parameters"])
	if rt := n.Fields["return_type"]; rt != nil {
		f.Return = c.typePtr(rt)
		f.Never = rt.Kind == "never_type"
	}
	body := n.Fields["body"]
	if body == nil {
		f.Bodiless = true
	} else {
		c.blocks[body] = 1
		c.blockContents(fr, body, 0, true)
		f.Flow = entryFlow(body)
	}
	c.commit(fr)
	return fr.index + 1
}

// params captures a function's parameters as bindings of its body.
func (c *entryCapture) params(fr *entryFrame, list *parse.Node) {
	if list == nil {
		return
	}
	var pending []facts.RsAttr
	for _, p := range list.Children {
		switch p.Kind {
		case "attribute_item":
			pending = append(pending, c.attribute(fr, p, 0, false))
		case "self_parameter":
			fr.f.SelfParam = compactType(p.Text)
			pending = nil
		case "parameter":
			c.param(fr, p.Fields["pattern"], p.Fields["type"], p, pending)
			pending = nil
		default:
			if !skipped(p) {
				// A pattern without a type (a closure parameter).
				c.param(fr, p, nil, p, pending)
				pending = nil
			}
		}
	}
}

func (c *entryCapture) param(fr *entryFrame, pat, typ, n *parse.Node, attrs []facts.RsAttr) {
	if pat == nil {
		return
	}
	pe := c.pattern(fr, pat, 0)
	fr.f.Params = append(fr.f.Params, facts.RsParam{Pattern: pe, Type: c.typePtr(typ), Attrs: attrs, Span: rspan(n)})
	names, muts := entryPatternNames(pat)
	b := facts.RsBinding{Kind: facts.RsBindParam, Names: names, Mut: muts, Type: c.typePtr(typ), Span: rspan(n)}
	if pat.Kind != "identifier" {
		b.Pattern = &pe
	}
	fr.f.Bindings = append(fr.f.Bindings, b)
	c.markAttrs(fr, attrs, 0)
}

// initialiser captures a const's or static's value as a record.
func (c *entryCapture) initialiser(n, value *parse.Node, ctx itemCtx, item int, name, kind string) int {
	fr := c.newRecord(value, ctx.fr, ctx.block, kind, name, ctx.module)
	fr.f.Item = item
	c.valueBody(fr, value)
	c.commit(fr)
	return fr.index + 1
}

// valueBody walks an expression that is a record's whole body (a const or
// static initialiser, a closure's expression body): its value is the
// record's tail.
func (c *entryCapture) valueBody(fr *entryFrame, value *parse.Node) {
	if value.Kind == "block" {
		c.blocks[value] = 1
		c.blockContents(fr, value, 0, true)
		fr.f.Flow = entryFlow(value)
		return
	}
	c.expr(fr, value, 0, facts.RsUseReturned, "")
	v := c.reducePtr(fr, value)
	fr.f.Jumps = append(fr.f.Jumps, facts.RsEntryJump{Kind: facts.RsJumpTail, Value: v, Span: rspan(value)})
	fr.f.Flow = entryFlow(value)
}

// closure captures a closure expression or async block as a record.
func (c *entryCapture) closure(fr *entryFrame, n *parse.Node, block int, u entryUse) {
	kind := facts.RsFuncClosure
	if n.Kind == "async_block" {
		kind = facts.RsFuncAsync
	}
	name := u.name
	inner := c.newRecord(n, fr, block, kind, name, fr.module)
	inner.f.Use, inner.f.Call, inner.f.Arg = u.use, u.call, u.arg
	c.funcs[n] = inner.index + 1
	for _, t := range n.Tokens {
		switch t {
		case "move":
			inner.f.Move = true
		case "async":
			inner.f.Async = true
		}
	}
	if n.Kind == "async_block" {
		inner.f.Async = true
		if body := firstOfKind(n, "block"); body != nil {
			c.blocks[body] = 1
			c.blockContents(inner, body, 0, true)
			inner.f.Flow = entryFlow(body)
		}
	} else {
		for _, ch := range n.Children {
			if ch.Kind == "closure_parameters" {
				c.params(inner, ch)
			}
		}
		if rt := n.Fields["return_type"]; rt != nil {
			inner.f.Return = c.typePtr(rt)
		}
		if body := n.Fields["body"]; body != nil {
			c.valueBody(inner, body)
		}
	}
	c.commit(inner)
}

// entryUse is how a closure or async block is used where it is written.
type entryUse struct {
	use       string
	call, arg int
	name      string
}

// blockContents walks a block's statements in block b (the block's own
// index): items, let declarations, expression statements and the tail
// expression. body marks a record's body, whose tail is its value.
func (c *entryCapture) blockContents(fr *entryFrame, n *parse.Node, b int, body bool) {
	var pending []facts.RsAttr
	kids := n.Children
	// The tail is the last named child that is an expression, not a
	// statement, and not followed by a `;` (the parser makes `e;` an
	// expression_statement).
	var tail *parse.Node
	for i := len(kids) - 1; i >= 0; i-- {
		k := kids[i]
		if trivia(k) || k.Kind == "label" {
			continue
		}
		if k.Kind != "expression_statement" && k.Kind != "let_declaration" && k.Kind != "attribute_item" && k.Kind != "inner_attribute_item" && !itemKind(k.Kind) && !braceMacro(k) {
			tail = k
		}
		break
	}
	for _, k := range kids {
		switch {
		case k.Kind == "label" || trivia(k):
			continue
		case k.Kind == "attribute_item":
			pending = append(pending, c.attribute(fr, k, b, false))
			continue
		case k.Kind == "inner_attribute_item":
			a := c.attribute(fr, k, b, true)
			fr.f.Attrs = append(fr.f.Attrs, facts.RsEntryAttrs{Attrs: []facts.RsAttr{a}, Block: b, Span: rspan(n)})
			continue
		case itemKind(k.Kind):
			c.item(k, itemCtx{module: fr.module, fr: fr, block: b}, pending)
			pending = nil
			continue
		}
		if len(pending) > 0 {
			fr.f.Attrs = append(fr.f.Attrs, facts.RsEntryAttrs{Attrs: pending, Block: b, Span: rspan(k)})
			c.markAttrs(fr, pending, b)
			pending = nil
		}
		switch {
		case k != tail && k.Kind == "macro_invocation":
			// A macro statement (`m! { .. }` needs no `;`).
			c.macro(fr, k, b, facts.RsMacroStatement)
		case k.Kind == "let_declaration":
			c.let(fr, k, b)
		case k.Kind == "expression_statement":
			c.statement(fr, k, b)
		case k == tail:
			u := facts.RsUseOther
			if body {
				u = facts.RsUseReturned
			}
			c.expr(fr, k, b, u, "")
			fr.f.Jumps = append(fr.f.Jumps, facts.RsEntryJump{Kind: facts.RsJumpTail, Value: c.reducePtr(fr, k), Block: b, Span: rspan(k)})
		default:
			if entryDispatch(k.Kind) == entryRefuse && k.Kind != "unsafe_block" && k.Kind != "try_block" && k.Kind != "gen_block" && k.Kind != "yield_expression" {
				c.refuse(fr, k, b)
				c.walkChildren(fr, k, b)
				continue
			}
			c.expr(fr, k, b, facts.RsUseOther, "")
		}
	}
}

// braceMacro reports a macro invocation written with braces: in a block
// it is a statement, never the block's value.
func braceMacro(n *parse.Node) bool {
	if n.Kind != "macro_invocation" {
		return false
	}
	tt := firstOfKind(n, "token_tree")
	return tt != nil && len(tt.Tokens) > 0 && tt.Tokens[0] == "{"
}

// itemKind reports the item kinds a block may hold.
func itemKind(kind string) bool {
	switch kind {
	case "function_item", "function_signature_item", "struct_item", "union_item", "enum_item", "trait_item", "impl_item",
		"type_item", "const_item", "static_item", "mod_item", "use_declaration", "extern_crate_declaration",
		"foreign_mod_item", "macro_definition":
		return true
	}
	return false
}

// statement walks an expression statement.
func (c *entryCapture) statement(fr *entryFrame, n *parse.Node, b int) {
	var e *parse.Node
	for _, ch := range n.Children {
		if !trivia(ch) {
			e = ch
			break
		}
	}
	if e == nil {
		return
	}
	x := unwrapParen(e)
	switch x.Kind {
	case "call_expression":
		c.stmt[x] = true
	case "macro_invocation":
		c.macro(fr, x, b, facts.RsMacroStatement)
		return
	case "try_expression", "await_expression":
		// `f()?;`, `f().await;` discard the call's value too.
		if inner := unwrapParen(firstExpr(x)); inner != nil && inner.Kind == "call_expression" {
			c.stmt[inner] = true
		}
	}
	c.expr(fr, e, b, facts.RsUseDiscarded, "")
}

// let walks a let declaration: its value, its else block, its binding.
func (c *entryCapture) let(fr *entryFrame, n *parse.Node, b int) {
	pat, value, alt := n.Fields["pattern"], n.Fields["value"], n.Fields["alternative"]
	name := ""
	if pat != nil && pat.Kind == "identifier" {
		name = entryIdent(pat.Text)
	}
	if value != nil {
		c.exprNamed(fr, value, b, facts.RsUseStored, "", name)
	}
	kind := facts.RsBindLet
	if alt != nil {
		kind = facts.RsBindLetElse
		e := c.newBlock(fr, facts.RsBlockLetElse, b, alt)
		c.blocks[alt] = e + 1
		c.blockContents(fr, alt, e, false)
	}
	bind := facts.RsBinding{Kind: kind, Type: c.typePtr(n.Fields["type"]), Block: b, Scope: b, Span: rspan(n)}
	if pat != nil {
		pe := c.pattern(fr, pat, b)
		bind.Names, bind.Mut = entryPatternNames(pat)
		if pat.Kind != "identifier" {
			bind.Pattern = &pe
		}
	}
	if value != nil {
		bind.Value = c.reducePtr(fr, value)
	}
	fr.f.Bindings = append(fr.f.Bindings, bind)
}

// unwrapParen strips parentheses that only group.
func unwrapParen(n *parse.Node) *parse.Node {
	for n != nil && n.Kind == "parenthesized_expression" {
		x := firstExpr(n)
		if x == nil {
			return n
		}
		n = x
	}
	return n
}

// firstExpr is a node's first named child that is not inert.
func firstExpr(n *parse.Node) *parse.Node {
	if n == nil {
		return nil
	}
	for _, ch := range n.Children {
		if !trivia(ch) && ch.Kind != "attribute_item" && ch.Kind != "label" && ch.Kind != "mutable_specifier" {
			return ch
		}
	}
	return nil
}

// walkChildren walks every named child as an expression.
func (c *entryCapture) walkChildren(fr *entryFrame, n *parse.Node, b int) {
	for _, ch := range n.Children {
		c.expr(fr, ch, b, facts.RsUseOther, "")
	}
}

func (c *entryCapture) use(fr *entryFrame, n *parse.Node, name string, p []string, ctx string, b int) {
	if name == "" {
		return
	}
	fr.f.Uses = append(fr.f.Uses, facts.RsEntryUse{Name: name, Path: p, Ctx: ctx, Block: b, Span: rspan(n)})
}

// exprNamed walks an expression whose closure, if it is one, initialises
// the binding name.
func (c *entryCapture) exprNamed(fr *entryFrame, n *parse.Node, b int, u, ctx, name string) {
	x := unwrapParen(n)
	if x != nil && (x.Kind == "closure_expression" || x.Kind == "async_block") {
		c.closure(fr, x, b, entryUse{use: u, name: name})
		return
	}
	c.expr(fr, n, b, u, ctx)
}

// decidedBool reports a condition that is a boolean literal deciding it
// (grammar rows RSG-21, RSG-172, RSG-176): `true`, `false`, `!` of one,
// in parentheses. Names, constants and `cfg!(..)` are decided by the link
// pass from the recorded conditions.
func decidedBool(n *parse.Node) (value, ok bool) {
	n = unwrapParen(n)
	if n == nil {
		return false, false
	}
	switch n.Kind {
	case "boolean_literal":
		return strings.TrimSpace(n.Text) == "true", true
	case "unary_expression":
		if len(n.Tokens) == 1 && n.Tokens[0] == "!" {
			if v, ok := decidedBool(firstExpr(n)); ok {
				return !v, true
			}
		}
	}
	return false, false
}

// expr walks one expression of a record's body in block b: u is how a
// closure or async block written there is used, ctx the occurrence
// context of a name there.
func (c *entryCapture) expr(fr *entryFrame, n *parse.Node, b int, u, ctx string) {
	if n == nil {
		return
	}
	switch n.Kind {
	case "identifier", "self":
		c.use(fr, n, entryIdent(n.Text), nil, ctx, b)
	case "scoped_identifier", "generic_function":
		c.use(fr, n, pathText(n), nil, ctx, b)
	case "super", "crate", "metavariable":
		c.use(fr, n, n.Text, nil, ctx, b)
	case "field_expression":
		c.chain(fr, n, b, ctx)
	case "call_expression":
		c.call(fr, n, b, ctx)
	case "macro_invocation":
		c.macro(fr, n, b, facts.RsMacroExpr)
	case "closure_expression", "async_block":
		c.closure(fr, n, b, entryUse{use: u})
	case "block":
		c.plainBlock(fr, n, b, facts.RsBlockBlock)
	case "unsafe_block":
		c.refuse(fr, n, b)
		if body := firstOfKind(n, "block"); body != nil {
			c.plainBlock(fr, body, b, facts.RsBlockUnsafe)
			c.blocks[n] = c.blocks[body]
		}
	case "if_expression":
		c.ifExpr(fr, n, b)
	case "match_expression":
		c.matchExpr(fr, n, b)
	case "loop_expression", "while_expression", "for_expression":
		c.loop(fr, n, b)
	case "let_condition", "let_chain":
		// Outside an if or while condition (a parse the grammar allows
		// in other positions): bound in the enclosing block.
		c.condition(fr, n, b, b, facts.RsBindIfLet)
	case "binary_expression":
		c.binary(fr, n, b, ctx)
	case "return_expression", "break_expression", "continue_expression":
		c.jump(fr, n, b)
	case "try_expression":
		inner := firstExpr(n)
		if x := unwrapParen(inner); x != nil && x.Kind == "call_expression" {
			c.tried[x] = true
		}
		c.expr(fr, inner, b, facts.RsUseOther, ctx)
		fr.f.Tries = append(fr.f.Tries, facts.RsEntryValue{Value: c.reducePtr(fr, inner), Block: b, Span: rspan(n)})
		c.tryRef[n] = len(fr.f.Tries)
	case "await_expression":
		inner := firstExpr(n)
		if x := unwrapParen(inner); x != nil {
			switch x.Kind {
			case "call_expression":
				c.awaited[x] = true
			}
		}
		c.expr(fr, inner, b, facts.RsUseAwaited, ctx)
		fr.f.Suspends = append(fr.f.Suspends, facts.RsEntryValue{Value: c.reducePtr(fr, inner), Block: b, Span: rspan(n)})
	case "assignment_expression", "compound_assignment_expr":
		left, right := n.Fields["left"], n.Fields["right"]
		op := "="
		if n.Kind == "compound_assignment_expr" {
			op = strings.Join(n.Tokens, "")
		}
		c.expr(fr, right, b, facts.RsUseStored, facts.RsCtxRead)
		c.expr(fr, left, b, facts.RsUseOther, facts.RsCtxTarget)
		fr.f.Stores = append(fr.f.Stores, facts.RsEntryStore{Target: c.reduce(fr, left), Op: op, Value: c.reducePtr(fr, right), Block: b, Span: rspan(n)})
	case "struct_expression":
		c.structLit(fr, n, b)
	case "parenthesized_expression":
		for _, ch := range n.Children {
			c.expr(fr, ch, b, u, ctx)
		}
	case "reference_expression", "unary_expression", "type_cast_expression", "index_expression", "range_expression",
		"tuple_expression", "array_expression", "arguments":
		eu := facts.RsUseOther
		if n.Kind == "tuple_expression" || n.Kind == "array_expression" {
			eu = facts.RsUseStored
		}
		for _, ch := range n.Children {
			if n.Kind == "type_cast_expression" && ch == n.Fields["type"] {
				continue
			}
			c.expr(fr, ch, b, eu, facts.RsCtxRead)
		}
	case "string_literal", "raw_string_literal", "char_literal", "integer_literal", "boolean_literal",
		"negative_literal", "label", "mutable_specifier", "escape_sequence", "string_content":
		// Literals hold no occurrence.
	default:
		switch entryDispatch(n.Kind) {
		case entrySkip:
			return
		case entryRefuse:
			c.refuse(fr, n, b)
		}
		// A refused kind is walked for the names it holds; a read kind
		// without a case of its own here (types, patterns in a
		// position the walker does not expect) is walked likewise.
		if isTypeKind(n.Kind) {
			return
		}
		c.walkChildren(fr, n, b)
	}
}

// isTypeKind reports the type kinds: no value occurrence in them.
func isTypeKind(kind string) bool {
	switch kind {
	case "type_identifier", "scoped_type_identifier", "generic_type", "generic_type_with_turbofish", "type_arguments",
		"reference_type", "pointer_type", "array_type", "tuple_type", "function_type", "dynamic_type", "abstract_type",
		"never_type", "bracketed_type", "qualified_type", "type_binding", "type_parameters", "type_parameter":
		return true
	}
	return false
}

// plainBlock walks a block expression as a block of kind inside b.
func (c *entryCapture) plainBlock(fr *entryFrame, n *parse.Node, b int, kind string) int {
	x := c.newBlock(fr, kind, b, n)
	if l := firstOfKind(n, "label"); l != nil {
		fr.f.Blocks[x].Label = labelName(l)
	}
	c.blocks[n] = x + 1
	c.blockContents(fr, n, x, false)
	return x
}

func labelName(l *parse.Node) string {
	if l == nil {
		return ""
	}
	return entryIdent(strings.TrimPrefix(strings.TrimSpace(l.Text), "'"))
}

// chain walks a field access chain `a.b.c`: one occurrence of its base
// name with the path read through it, or the base expression walked.
func (c *entryCapture) chain(fr *entryFrame, n *parse.Node, b int, ctx string) {
	var p []string
	base := n
	for base != nil && base.Kind == "field_expression" {
		p = append([]string{entryIdent(facts.Text(base.Fields["field"]))}, p...)
		base = unwrapParen(base.Fields["value"])
	}
	switch {
	case base == nil:
	case base.Kind == "identifier" || base.Kind == "self":
		c.use(fr, base, entryIdent(base.Text), p, ctx, b)
	case base.Kind == "scoped_identifier":
		c.use(fr, base, pathText(base), p, ctx, b)
	default:
		c.expr(fr, base, b, facts.RsUseReceiver, "")
	}
}

// call records one call or method call: its callee or receiver walked
// first, then its entry, then its arguments, then its tree.
func (c *entryCapture) call(fr *entryFrame, n *parse.Node, b int, ctx string) {
	fn := n.Fields["function"]
	callee := fn
	if callee != nil && callee.Kind == "generic_function" && callee.Fields["function"] != nil && callee.Fields["function"].Kind == "field_expression" {
		callee = callee.Fields["function"]
	}
	method := ""
	if callee != nil && callee.Kind == "field_expression" {
		method = entryIdent(facts.Text(callee.Fields["field"]))
		c.chain(fr, callee.Fields["value"], b, facts.RsCtxRecv)
		if v := unwrapParen(callee.Fields["value"]); v != nil && v.Kind == "field_expression" {
			// chain already recorded the base with the path.
		}
	} else if x := unwrapParen(fn); x != nil && (x.Kind == "closure_expression" || x.Kind == "async_block") {
		c.closure(fr, x, b, entryUse{use: facts.RsUseCalled})
	} else {
		c.expr(fr, fn, b, facts.RsUseOther, facts.RsCtxCallee)
	}
	index := len(fr.f.Calls)
	fr.f.Calls = append(fr.f.Calls, facts.RsEntryCall{Block: b, Statement: c.stmt[n], Awaited: c.awaited[n], Tried: c.tried[n], Span: rspan(n),
		Hash: contract.ContentHash(c.source[n.Start:n.End])})
	if args := n.Fields["arguments"]; args != nil {
		i := 0
		for _, a := range args.Children {
			if trivia(a) || a.Kind == "attribute_item" {
				continue
			}
			x := unwrapParen(a)
			if x != nil && (x.Kind == "closure_expression" || x.Kind == "async_block") {
				c.closure(fr, x, b, entryUse{use: facts.RsUseArgument, call: index + 1, arg: i})
			} else {
				c.expr(fr, a, b, facts.RsUseArgument, facts.RsCtxArg)
			}
			i++
		}
	}
	if method != "" {
		if k := entryExitMethods[method]; k != "" {
			fr.f.Exits = append(fr.f.Exits, facts.RsEntryExit{Kind: k, Name: method, Block: b, Span: rspan(n)})
		}
	} else if name := pathText(unwrapParen(fn)); name != "" && unwrapParen(fn) != nil && isPathKind(unwrapParen(fn).Kind) {
		last := name
		if i := strings.LastIndex(name, "::"); i >= 0 {
			last = name[i+2:]
		}
		if k := entryExitCalls[last]; k != "" {
			fr.f.Exits = append(fr.f.Exits, facts.RsEntryExit{Kind: k, Name: name, Block: b, Span: rspan(n)})
		}
	}
	saved := c.self
	c.self = n
	fr.f.Calls[index].Call = c.reduce(fr, n)
	c.self = saved
	c.callRef[n] = index + 1
}

func isPathKind(kind string) bool {
	return kind == "identifier" || kind == "scoped_identifier" || kind == "generic_function"
}

// binary walks a binary expression: `&&` and `||` evaluate their right
// operand lazily (grammar row RSG-170), in a block of its own; a boolean
// literal on the left that decides the operator makes it a never block.
func (c *entryCapture) binary(fr *entryFrame, n *parse.Node, b int, ctx string) {
	left, right := n.Fields["left"], n.Fields["right"]
	op := strings.Join(n.Tokens, "")
	c.expr(fr, left, b, facts.RsUseOther, facts.RsCtxRead)
	switch op {
	case "&&", "||":
		kind := facts.RsBlockAnd
		if op == "||" {
			kind = facts.RsBlockOr
		}
		if v, ok := decidedBool(left); ok && (v == (op == "||")) {
			kind = facts.RsBlockNever
		}
		x := c.newBlock(fr, kind, b, right)
		c.expr(fr, right, x, facts.RsUseOther, facts.RsCtxRead)
	default:
		c.expr(fr, right, b, facts.RsUseOther, facts.RsCtxRead)
	}
}

// jump records a return, break or continue and walks its value.
func (c *entryCapture) jump(fr *entryFrame, n *parse.Node, b int) {
	j := facts.RsEntryJump{Kind: facts.RsJumpReturn, Block: b, Span: rspan(n)}
	switch n.Kind {
	case "break_expression":
		j.Kind = facts.RsJumpBreak
	case "continue_expression":
		j.Kind = facts.RsJumpContinue
	}
	var value *parse.Node
	for _, ch := range n.Children {
		switch {
		case ch.Kind == "label":
			j.Label = labelName(ch)
		case !trivia(ch):
			value = ch
		}
	}
	if value != nil {
		c.expr(fr, value, b, facts.RsUseReturned, "")
		j.Value = c.reducePtr(fr, value)
	}
	fr.f.Jumps = append(fr.f.Jumps, j)
}

// structLit walks a struct literal: field values in source order, the base
// last (grammar rows RSG-130, RSG-17, RSG-52).
func (c *entryCapture) structLit(fr *entryFrame, n *parse.Node, b int) {
	c.use(fr, n.Fields["name"], pathText(n.Fields["name"]), nil, facts.RsCtxStruct, b)
	if body := n.Fields["body"]; body != nil {
		for _, f := range body.Children {
			switch f.Kind {
			case "field_initializer":
				c.exprNamed(fr, f.Fields["value"], b, facts.RsUseStored, "", "")
			case "shorthand_field_initializer":
				c.walkChildren(fr, f, b)
			case "base_field_initializer":
				c.walkChildren(fr, f, b)
			default:
				c.expr(fr, f, b, facts.RsUseOther, "")
			}
		}
	}
	fr.f.Structs = append(fr.f.Structs, facts.RsEntryValue{Value: c.reducePtr(fr, n), Block: b, Span: rspan(n)})
}

// ifExpr walks an if expression: its condition in b (let conditions and
// let chains bind in the then block), the consequence in a then block and
// the alternative in an else block; a boolean literal condition makes the
// branch it rules out a never block (grammar rows RSG-71, RSG-172,
// RSG-175, RSG-79, RSG-78).
func (c *entryCapture) ifExpr(fr *entryFrame, n *parse.Node, b int) {
	cond, cons, alt := n.Fields["condition"], n.Fields["consequence"], n.Fields["alternative"]
	thenKind, elseKind := facts.RsBlockThen, facts.RsBlockElse
	if v, ok := decidedBool(cond); ok {
		if v {
			elseKind = facts.RsBlockNever
		} else {
			thenKind = facts.RsBlockNever
		}
	}
	span := cons
	if span == nil {
		span = n
	}
	t := c.newBlock(fr, thenKind, b, span)
	c.blocks[n] = t + 1
	c.condition(fr, cond, b, t, facts.RsBindIfLet)
	if cond != nil {
		fr.f.Blocks[t].Cond = c.reducePtr(fr, cond)
	}
	if cons != nil {
		c.blocks[cons] = t + 1
		c.blockContents(fr, cons, t, false)
	}
	if alt != nil {
		e := c.newBlock(fr, elseKind, b, alt)
		c.blocks[alt] = e + 1
		for _, ch := range alt.Children {
			switch ch.Kind {
			case "block":
				c.blocks[ch] = e + 1
				c.blockContents(fr, ch, e, false)
			case "if_expression":
				c.ifExpr(fr, ch, e)
			default:
				c.expr(fr, ch, e, facts.RsUseOther, "")
			}
		}
	}
}

// condition walks an if or while condition in b: a let condition's value
// is evaluated there and its pattern binds in scope; a let chain's later
// operands are evaluated lazily (each in an and block inside the
// previous one), binding in scope too.
func (c *entryCapture) condition(fr *entryFrame, n *parse.Node, b, scope int, kind string) {
	if n == nil {
		return
	}
	switch n.Kind {
	case "let_condition":
		pat, value := n.Fields["pattern"], n.Fields["value"]
		c.expr(fr, value, b, facts.RsUseOther, "")
		bind := facts.RsBinding{Kind: kind, Block: b, Scope: scope, Span: rspan(n)}
		if pat != nil {
			pe := c.pattern(fr, pat, b)
			bind.Pattern = &pe
			bind.Names, bind.Mut = entryPatternNames(pat)
		}
		bind.Value = c.reducePtr(fr, value)
		fr.f.Bindings = append(fr.f.Bindings, bind)
	case "let_chain":
		cur := b
		first := true
		for _, ch := range n.Children {
			if trivia(ch) {
				continue
			}
			if !first {
				cur = c.newBlock(fr, facts.RsBlockAnd, cur, ch)
			}
			first = false
			c.condition(fr, ch, cur, scope, kind)
		}
	default:
		c.expr(fr, n, b, facts.RsUseOther, "")
	}
}

// matchExpr walks a match: the scrutinee in b, then each arm in an arm
// block inside the match block (tried in order), its guard in a guard
// block inside the arm (grammar rows RSG-88..RSG-91, RSG-179..RSG-182).
func (c *entryCapture) matchExpr(fr *entryFrame, n *parse.Node, b int) {
	value := n.Fields["value"]
	c.expr(fr, value, b, facts.RsUseOther, "")
	m := c.newBlock(fr, facts.RsBlockMatch, b, n)
	c.blocks[n] = m + 1
	fr.f.Blocks[m].Cond = c.reducePtr(fr, value)
	entry := facts.RsEntryMatch{Value: c.reduce(fr, value), Block: b, Span: rspan(n)}
	var pending []facts.RsAttr
	if body := n.Fields["body"]; body != nil {
		for _, arm := range body.Children {
			switch arm.Kind {
			case "attribute_item":
				pending = append(pending, c.attribute(fr, arm, m, false))
				continue
			case "match_arm":
			default:
				if !trivia(arm) {
					if entryDispatch(arm.Kind) == entryRefuse {
						c.refuse(fr, arm, m)
					}
					c.walkChildren(fr, arm, m)
				}
				continue
			}
			a := c.newBlock(fr, facts.RsBlockArm, m, arm)
			mp := arm.Fields["pattern"]
			var pat, guard *parse.Node
			if mp != nil {
				guard = mp.Fields["condition"]
				for _, ch := range mp.Children {
					if ch != guard && !trivia(ch) {
						pat = ch
						break
					}
				}
			}
			ea := facts.RsEntryArm{Arm: a, Attrs: pending, Span: rspan(arm)}
			c.markAttrs(fr, pending, m)
			pending = nil
			if pat != nil {
				ea.Pattern = c.pattern(fr, pat, a)
				names, muts := entryPatternNames(pat)
				fr.f.Bindings = append(fr.f.Bindings, facts.RsBinding{Kind: facts.RsBindArm, Names: names, Mut: muts, Pattern: &ea.Pattern, Block: a, Scope: a, Span: rspan(pat)})
				p := ea.Pattern
				fr.f.Blocks[a].Cond = &p
			} else {
				// `_` written as the match_pattern's own token.
				ea.Pattern = facts.RsExpr{Kind: facts.RsWild}
				p := ea.Pattern
				fr.f.Blocks[a].Cond = &p
			}
			if guard != nil {
				g := c.newBlock(fr, facts.RsBlockGuard, a, guard)
				ea.GuardBlock = g
				c.condition(fr, guard, g, a, facts.RsBindIfLet)
				ea.Guard = c.reducePtr(fr, guard)
			}
			fr.f.Blocks[a].Irrefutable = guard == nil && irrefutable(ea.Pattern)
			if v := arm.Fields["value"]; v != nil {
				c.exprNamed(fr, v, a, facts.RsUseOther, "", "")
				ea.Value = c.reducePtr(fr, v)
			}
			entry.Arms = append(entry.Arms, ea)
		}
	}
	fr.f.Matches = append(fr.f.Matches, entry)
}

// irrefutable reports a pattern that always matches: a binding name (a
// bare name may be a unit variant or constant, which link time checks), a
// wildcard, a binding of one, a tuple of such, an or pattern holding one.
func irrefutable(p facts.RsExpr) bool {
	switch p.Kind {
	case facts.RsWild, facts.RsBind, facts.RsRest:
		return true
	case facts.RsAt:
		return p.Object == nil || irrefutable(*p.Object)
	case facts.RsTuple:
		for _, a := range p.Args {
			if !irrefutable(a) {
				return false
			}
		}
		return true
	case facts.RsOr:
		for _, a := range p.Args {
			if irrefutable(a) {
				return true
			}
		}
	}
	return false
}

// loop walks a loop, while or for expression (grammar rows RSG-84, RSG-168,
// RSG-56, RSG-176..RSG-178): a while condition and a for iterator are
// evaluated in b (the first time at least), the body in a block of its
// own; `while false` makes the body a never block.
func (c *entryCapture) loop(fr *entryFrame, n *parse.Node, b int) {
	body := n.Fields["body"]
	kind := map[string]string{"loop_expression": facts.RsBlockLoop, "while_expression": facts.RsBlockWhile, "for_expression": facts.RsBlockFor}[n.Kind]
	if n.Kind == "while_expression" {
		if v, ok := decidedBool(n.Fields["condition"]); ok && !v {
			kind = facts.RsBlockNever
		}
	}
	span := body
	if span == nil {
		span = n
	}
	x := c.newBlock(fr, kind, b, span)
	fr.f.Blocks[x].Label = labelName(firstOfKind(n, "label"))
	c.blocks[n] = x + 1
	switch n.Kind {
	case "while_expression":
		cond := n.Fields["condition"]
		c.condition(fr, cond, b, x, facts.RsBindWhileLet)
		if cond != nil {
			fr.f.Blocks[x].Cond = c.reducePtr(fr, cond)
		}
	case "for_expression":
		value := n.Fields["value"]
		c.expr(fr, value, b, facts.RsUseOther, "")
		fr.f.Blocks[x].Cond = c.reducePtr(fr, value)
		if pat := n.Fields["pattern"]; pat != nil {
			pe := c.pattern(fr, pat, x)
			names, muts := entryPatternNames(pat)
			bind := facts.RsBinding{Kind: facts.RsBindFor, Names: names, Mut: muts, Value: c.reducePtr(fr, value), Block: b, Scope: x, Span: rspan(pat)}
			if pat.Kind != "identifier" {
				bind.Pattern = &pe
			}
			fr.f.Bindings = append(fr.f.Bindings, bind)
		}
	}
	if body != nil {
		c.blocks[body] = x + 1
		c.blockContents(fr, body, x, false)
	}
}
