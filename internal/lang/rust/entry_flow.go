package rust

import (
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// The control-flow graph of a captured body (RsEntryFunc.Flow; grammar
// rows RSG-19, RSG-24, RSG-34, RSG-56, RSG-71, RSG-77, RSG-84, RSG-88,
// RSG-116, RSG-142, RSG-168, RSG-172, RSG-176, RSG-177, RSG-182, RSG-184):
// the language's own control flow, so that the link pass can tell a
// statement no run reaches from one some run may reach. A node is a
// statement, the header of an if, match, loop, while or for, a match arm,
// a `?` (Early: it may return) or a return, break or continue. Lazily
// evaluated operands are blocks (RsEntryFunc.Blocks), not nodes, unless
// they hold control flow of their own; closures and async blocks are
// records of their own. Calls that end the program (process::exit, a
// panic, a `-> !` function) are decided at link time on top of this graph.

// rsLoop is a loop or labelled block a break or continue targets.
type rsLoop struct {
	label  string
	head   int
	breaks []int
	// block marks a labelled block (a continue never targets it).
	block bool
}

type rsFlowBuilder struct {
	nodes []facts.RsFlow
	loops []*rsLoop
}

// entryFlow builds the control-flow graph of a body (a block or an
// expression).
func entryFlow(body *parse.Node) []facts.RsFlow {
	b := &rsFlowBuilder{}
	entry := b.node(facts.RsSpan{})
	if body == nil {
		return b.nodes
	}
	if body.Kind == "block" {
		b.blockStmts(body, []int{entry})
	} else {
		b.statement(body, []int{entry})
	}
	return b.nodes
}

func (b *rsFlowBuilder) node(s facts.RsSpan) int {
	b.nodes = append(b.nodes, facts.RsFlow{Span: s})
	return len(b.nodes) - 1
}

func (b *rsFlowBuilder) edge(from []int, to int) {
	for _, f := range from {
		next := b.nodes[f].Next
		dup := false
		for _, x := range next {
			if x == to {
				dup = true
				break
			}
		}
		if !dup {
			b.nodes[f].Next = append(next, to)
		}
	}
}

// joined is where control can come from when it can come from either: each node
// once. Without that a chain of `a && b && c` doubles the list at every operand.
func joined(a, b []int) []int {
	out := make([]int, 0, len(a)+len(b))
	seen := make(map[int]bool, len(a)+len(b))
	for _, list := range [][]int{a, b} {
		for _, n := range list {
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	return out
}

func (b *rsFlowBuilder) simple(s facts.RsSpan, preds []int) []int {
	n := b.node(s)
	b.edge(preds, n)
	return []int{n}
}

// rsBetween is the span from n's start to until's start (a header).
func rsBetween(n, until *parse.Node) facts.RsSpan {
	s := rspan(n)
	if until != nil {
		u := rspan(until)
		s[2], s[3] = u[0], u[1]
	}
	return s
}

// blockStmts adds the statements of a block and returns the nodes after
// which control falls through.
func (b *rsFlowBuilder) blockStmts(n *parse.Node, preds []int) []int {
	for _, st := range n.Children {
		switch {
		case trivia(st) || st.Kind == "label" || st.Kind == "attribute_item" || st.Kind == "inner_attribute_item" || itemKind(st.Kind):
			continue
		case st.Kind == "let_declaration":
			if v := st.Fields["value"]; v != nil {
				preds = b.expr(v, preds)
			}
			let := b.simple(rspan(st), preds)
			if alt := st.Fields["alternative"]; alt != nil {
				// The else block runs when the pattern does not match; it
				// must diverge (rustc), so nothing falls through from it.
				b.blockStmts(alt, let)
			}
			preds = let
		case st.Kind == "expression_statement":
			e := firstExpr(st)
			if e == nil {
				continue
			}
			preds = b.statement(e, preds)
		default:
			// The tail expression (or a kind the walker refused).
			preds = b.statement(st, preds)
		}
	}
	return preds
}

// statement adds an expression in statement or tail position: control
// expressions are their own nodes, any other expression one statement
// node after the control flow inside it.
func (b *rsFlowBuilder) statement(e *parse.Node, preds []int) []int {
	if e == nil {
		return preds
	}
	switch unwrapParen(e).Kind {
	case "if_expression", "match_expression", "loop_expression", "while_expression", "for_expression", "block",
		"unsafe_block", "return_expression", "break_expression", "continue_expression":
		return b.expr(e, preds)
	}
	out := b.expr(e, preds)
	return b.simple(rspan(e), out)
}

// expr adds the control flow inside an expression reached from preds and
// returns the nodes after which it completes (none when it never does).
func (b *rsFlowBuilder) expr(n *parse.Node, preds []int) []int {
	if n == nil {
		return preds
	}
	switch n.Kind {
	case "closure_expression", "async_block", "const_block", "macro_invocation":
		// Records of their own, or tokens (a macro's expansion is
		// decided at link time).
		return preds
	case "block":
		if l := firstOfKind(n, "label"); l != nil {
			lp := &rsLoop{label: labelName(l), block: true}
			b.loops = append(b.loops, lp)
			out := b.blockStmts(n, preds)
			b.loops = b.loops[:len(b.loops)-1]
			return append(out, lp.breaks...)
		}
		return b.blockStmts(n, preds)
	case "unsafe_block":
		return b.expr(firstOfKind(n, "block"), preds)
	case "if_expression":
		return b.ifExpr(n, preds)
	case "match_expression":
		return b.matchExpr(n, preds)
	case "loop_expression", "while_expression", "for_expression":
		return b.loop(n, preds)
	case "return_expression":
		preds = b.children(n, preds)
		b.simple(rspan(n), preds)
		return nil
	case "break_expression", "continue_expression":
		preds = b.children(n, preds)
		x := b.simple(rspan(n), preds)[0]
		label := labelName(firstOfKind(n, "label"))
		for i := len(b.loops) - 1; i >= 0; i-- {
			l := b.loops[i]
			if label == "" && l.block || label != "" && l.label != label {
				continue
			}
			if n.Kind == "break_expression" {
				l.breaks = append(l.breaks, x)
			} else if !l.block {
				b.edge([]int{x}, l.head)
			}
			break
		}
		return nil
	case "try_expression":
		preds = b.expr(firstExpr(n), preds)
		x := b.simple(rspan(n), preds)
		b.nodes[x[0]].Early = true
		return x
	case "binary_expression":
		left, right := n.Fields["left"], n.Fields["right"]
		preds = b.expr(left, preds)
		op := ""
		for _, t := range n.Tokens {
			op += t
		}
		if op == "&&" || op == "||" {
			if v, ok := decidedBool(left); ok && v == (op == "||") {
				// The right operand never runs.
				b.expr(right, nil)
				return preds
			}
			out := b.expr(right, preds)
			return joined(preds, out)
		}
		return b.expr(right, preds)
	case "let_chain":
		// Later operands run only when the earlier ones matched.
		var out []int
		cur := preds
		for _, ch := range n.Children {
			if trivia(ch) {
				continue
			}
			cur = b.expr(ch, cur)
			out = joined(out, cur)
		}
		return out
	case "let_condition":
		return b.expr(n.Fields["value"], preds)
	}
	return b.children(n, preds)
}

// children adds the control flow of a node's operands, left to right.
func (b *rsFlowBuilder) children(n *parse.Node, preds []int) []int {
	for _, ch := range n.Children {
		if trivia(ch) || ch.Kind == "label" || isTypeKind(ch.Kind) {
			continue
		}
		preds = b.expr(ch, preds)
	}
	return preds
}

// ifExpr adds an if: the condition, a header node, the consequence, and
// the alternative (or the header's fall-through). A boolean literal
// condition decides which branch any run takes.
func (b *rsFlowBuilder) ifExpr(n *parse.Node, preds []int) []int {
	cond, cons, alt := n.Fields["condition"], n.Fields["consequence"], n.Fields["alternative"]
	preds = b.expr(cond, preds)
	h := b.simple(rsBetween(n, cons), preds)
	v, decided := decidedBool(cond)
	var out []int
	if !decided || v {
		out = b.expr(cons, h)
	} else {
		b.expr(cons, nil)
	}
	elseRuns := !decided || !v
	var entry []int
	if elseRuns {
		entry = h
	}
	if alt != nil {
		for _, ch := range alt.Children {
			if !trivia(ch) {
				out = append(out, b.expr(ch, entry)...)
			}
		}
	} else {
		out = append(out, entry...)
	}
	return out
}

// matchExpr adds a match: the scrutinee, a header, then the arms tried in
// order (an arm node is reached from the header or from the previous arm
// when that one did not match); an irrefutable arm without a guard ends
// the tests. A match whose arms all diverge completes no run.
func (b *rsFlowBuilder) matchExpr(n *parse.Node, preds []int) []int {
	preds = b.expr(n.Fields["value"], preds)
	body := n.Fields["body"]
	h := b.simple(rsBetween(n, body), preds)
	var out []int
	tests := h
	if body == nil {
		return h
	}
	for _, arm := range body.Children {
		if arm.Kind != "match_arm" {
			continue
		}
		a := b.simple(rsBetween(arm, arm.Fields["value"]), tests)
		matched := a
		guarded := false
		if mp := arm.Fields["pattern"]; mp != nil {
			if g := mp.Fields["condition"]; g != nil {
				guarded = true
				matched = b.expr(g, a)
			}
		}
		out = append(out, b.statement(arm.Fields["value"], matched)...)
		if !guarded && irrefutableArm(arm) {
			tests = nil
		} else {
			tests = a
		}
	}
	return out
}

// irrefutableArm reports an arm whose pattern always matches (a binding
// name, `_`, or an or pattern holding one).
func irrefutableArm(arm *parse.Node) bool {
	mp := arm.Fields["pattern"]
	if mp == nil {
		return false
	}
	var pat *parse.Node
	for _, ch := range mp.Children {
		if ch != mp.Fields["condition"] && !trivia(ch) {
			pat = ch
			break
		}
	}
	if pat == nil {
		// `_` is the match_pattern's own token.
		return len(mp.Tokens) == 1 && mp.Tokens[0] == "_"
	}
	var ok func(p *parse.Node) bool
	ok = func(p *parse.Node) bool {
		switch p.Kind {
		case "identifier":
			return true
		case "or_pattern":
			for _, ch := range p.Children {
				if !trivia(ch) && ok(ch) {
					return true
				}
			}
		case "captured_pattern", "mut_pattern", "ref_pattern":
			for _, ch := range p.Children {
				if ch.Kind != "identifier" && ch.Kind != "mutable_specifier" && !trivia(ch) {
					return ok(ch)
				}
			}
			return true
		}
		return false
	}
	return ok(pat)
}

// loop adds a loop, while or for: a head node (after a while condition or
// a for iterator is evaluated), the body back to the head, breaks after
// it. `loop` ends only by a break; `while true` likewise; `while false`
// never runs its body.
func (b *rsFlowBuilder) loop(n *parse.Node, preds []int) []int {
	body := n.Fields["body"]
	if n.Kind == "for_expression" {
		preds = b.expr(n.Fields["value"], preds)
	}
	h := b.node(rsBetween(n, body))
	b.edge(preds, h)
	head := []int{h}
	mayEnd, mayRun := n.Kind != "loop_expression", true
	if n.Kind == "while_expression" {
		cond := n.Fields["condition"]
		head = b.expr(cond, head)
		if v, ok := decidedBool(cond); ok {
			mayEnd, mayRun = !v, v
		}
	}
	l := &rsLoop{label: labelName(firstOfKind(n, "label")), head: h}
	b.loops = append(b.loops, l)
	var entry []int
	if mayRun {
		entry = head
	}
	b.edge(b.expr(body, entry), h)
	b.loops = b.loops[:len(b.loops)-1]
	out := l.breaks
	if mayEnd {
		out = append(out, head...)
	}
	return out
}
