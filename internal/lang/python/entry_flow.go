package python

import (
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// The control-flow graph of a captured body (PyEntryFunc.Flow; grammar
// rows PYG-16, PYG-18, PYG-30, PYG-41, PYG-42, PYG-47, PYG-49, PYG-58,
// PYG-73, PYG-87, PYG-89, PYG-98, PYG-109, PYG-113, PYG-275..PYG-278,
// PYG-289, PYG-295, PYG-296, PYG-300, PYG-301): the language's own
// statement-level control flow, so that the link pass can tell a statement
// no run reaches (it claims nothing) from one some run may reach. Next
// edges are taken when a statement completes normally; Except edges when
// an exception raised in it reaches an except clause, a finally clause or
// the end of a with statement whose `__exit__` may suppress it. Lazily
// evaluated operands are blocks (PyEntryFunc.Blocks), not nodes; calls
// that end the program (sys.exit, a library's standalone main) are decided
// at link time on top of this graph.

// pyLoop is the loop a break or continue targets.
type pyLoop struct {
	head   int
	breaks []int
}

// pyHandler collects the nodes built inside a try body, a handler or a
// with body: each may raise, passing control to the frame's target.
type pyHandler struct {
	nodes []int
}

type pyFlowBuilder struct {
	nodes    []facts.PyFlow
	loops    []*pyLoop
	handlers []*pyHandler
}

// entryFlow builds the control-flow graph of a body's statements.
func entryFlow(stmts []*parse.Node) []facts.PyFlow {
	b := &pyFlowBuilder{}
	entry := b.node(facts.PySpan{})
	preds := []int{entry}
	for _, st := range stmts {
		preds = b.stmt(st, preds)
	}
	return b.nodes
}

func (b *pyFlowBuilder) node(s facts.PySpan) int {
	b.nodes = append(b.nodes, facts.PyFlow{Span: s})
	n := len(b.nodes) - 1
	for _, h := range b.handlers {
		h.nodes = append(h.nodes, n)
	}
	return n
}

func (b *pyFlowBuilder) edge(from []int, to int) {
	for _, f := range from {
		b.nodes[f].Next = appendUnique(b.nodes[f].Next, to)
	}
}

func (b *pyFlowBuilder) except(from []int, to int) {
	for _, f := range from {
		if f != to {
			b.nodes[f].Except = appendUnique(b.nodes[f].Except, to)
		}
	}
}

func appendUnique(list []int, x int) []int {
	for _, y := range list {
		if y == x {
			return list
		}
	}
	return append(list, x)
}

func (b *pyFlowBuilder) simple(s facts.PySpan, preds []int) []int {
	n := b.node(s)
	b.edge(preds, n)
	return []int{n}
}

// pyBetween is the span from n's start to until's start (a header).
func pyBetween(n, until *parse.Node) facts.PySpan {
	s := pspan(n)
	if until != nil {
		u := pspan(until)
		s[2], s[3] = u[0], u[1]
	}
	return s
}

// body adds the statements of a body node.
func (b *pyFlowBuilder) body(n *parse.Node, preds []int) []int {
	for _, st := range bodyStatements(n) {
		preds = b.stmt(st, preds)
	}
	return preds
}

// stmt adds the graph of a statement reached from preds and returns the
// nodes after which control falls through (none when it never does).
func (b *pyFlowBuilder) stmt(n *parse.Node, preds []int) []int {
	if n == nil {
		return preds
	}
	switch n.Kind {
	case "comment", "line_continuation":
		return preds
	case "block":
		return b.body(n, preds)
	case "if_statement":
		var rest []*parse.Node
		for _, ch := range n.Children {
			if ch.Kind == "elif_clause" || ch.Kind == "else_clause" {
				rest = append(rest, ch)
			}
		}
		return b.ifChain(n, n.Fields["condition"], n.Fields["consequence"], rest, preds)
	case "for_statement", "while_statement":
		body := n.Fields["body"]
		h := b.node(pyBetween(n, body))
		b.edge(preds, h)
		l := &pyLoop{head: h}
		b.loops = append(b.loops, l)
		mayEnd, mayRun := true, true
		if n.Kind == "while_statement" {
			if truthy, ok := decided(n.Fields["condition"]); ok {
				mayEnd, mayRun = !truthy, truthy
			}
		}
		var entry []int
		if mayRun {
			entry = []int{h}
		}
		b.edge(b.body(body, entry), h)
		b.loops = b.loops[:len(b.loops)-1]
		out := l.breaks
		if mayEnd {
			ended := []int{h}
			if alt := n.Fields["alternative"]; alt != nil {
				e := b.node(pyBetween(alt, alt.Fields["body"]))
				b.edge(ended, e)
				ended = b.body(alt.Fields["body"], []int{e})
			}
			out = append(out, ended...)
		} else if alt := n.Fields["alternative"]; alt != nil {
			// The else clause of a loop that never ends normally never runs.
			e := b.node(pyBetween(alt, alt.Fields["body"]))
			b.body(alt.Fields["body"], []int{e})
		}
		return out
	case "try_statement":
		return b.tryStmt(n, preds)
	case "with_statement":
		return b.withStmt(n, preds)
	case "match_statement":
		return b.matchStmt(n, preds)
	case "return_statement", "raise_statement":
		b.simple(pspan(n), preds)
		return nil
	case "break_statement":
		x := b.simple(pspan(n), preds)[0]
		if len(b.loops) > 0 {
			l := b.loops[len(b.loops)-1]
			l.breaks = append(l.breaks, x)
		}
		return nil
	case "continue_statement":
		x := b.simple(pspan(n), preds)[0]
		if len(b.loops) > 0 {
			b.edge([]int{x}, b.loops[len(b.loops)-1].head)
		}
		return nil
	}
	// Any other statement (an expression, an assignment, an import, a def
	// or class, assert, del, global, pass) passes control on.
	return b.simple(pspan(n), preds)
}

// ifChain adds an if statement or elif: a header with the condition, the
// consequence, then the elif and else clauses as an else branch. A literal
// condition decides which branch any run takes.
func (b *pyFlowBuilder) ifChain(n, cond, cons *parse.Node, rest []*parse.Node, preds []int) []int {
	h := b.node(pyBetween(n, cons))
	b.edge(preds, h)
	truthy, ok := decided(cond)
	var out []int
	if !ok || truthy {
		out = b.body(cons, []int{h})
	} else {
		b.body(cons, nil)
	}
	elseRuns := !ok || !truthy
	if len(rest) == 0 {
		if elseRuns {
			out = append(out, h)
		}
		return out
	}
	var from []int
	if elseRuns {
		from = []int{h}
	}
	first := rest[0]
	switch first.Kind {
	case "elif_clause":
		alt := b.ifChain(first, first.Fields["condition"], first.Fields["consequence"], rest[1:], from)
		if elseRuns {
			out = append(out, alt...)
		}
	case "else_clause":
		alt := b.body(first.Fields["body"], from)
		if elseRuns {
			out = append(out, alt...)
		}
	}
	return out
}

// tryStmt adds try/except/else/finally: every node of the try body may
// raise into the first except clause (or, without one, the finally
// clause); an except clause that does not match passes the exception on
// to the next (the last one out of the statement); the else clause runs
// when the body completes; the finally clause runs after every path and
// passes on only when one of them completes normally (PYG-47, PYG-98,
// PYG-277, PYG-278).
func (b *pyFlowBuilder) tryStmt(n *parse.Node, preds []int) []int {
	var body, elseClause, fin *parse.Node
	var handlers []*parse.Node
	for _, ch := range n.Children {
		switch ch.Kind {
		case "block":
			if body == nil {
				body = ch
			}
		case "except_clause":
			handlers = append(handlers, ch)
		case "else_clause":
			elseClause = ch
		case "finally_clause":
			fin = ch
		}
	}
	h := b.node(pyBetween(n, body))
	b.edge(preds, h)
	var finH *pyHandler
	if fin != nil {
		finH = &pyHandler{}
		b.handlers = append(b.handlers, finH)
	}
	tryH := &pyHandler{}
	b.handlers = append(b.handlers, tryH)
	out := b.body(body, []int{h})
	b.handlers = b.handlers[:len(b.handlers)-1]
	if elseClause != nil {
		e := b.node(pyBetween(elseClause, elseClause.Fields["body"]))
		b.edge(out, e)
		out = b.body(elseClause.Fields["body"], []int{e})
	}
	prev := tryH.nodes
	for _, hc := range handlers {
		var hb *parse.Node
		for _, ch := range hc.Children {
			if ch.Kind == "block" {
				hb = ch
			}
		}
		e := b.node(pyBetween(hc, hb))
		b.except(prev, e)
		out = append(out, b.body(hb, []int{e})...)
		// No match: the exception goes on from the clause.
		prev = []int{e}
	}
	if fin == nil {
		return out
	}
	b.handlers = b.handlers[:len(b.handlers)-1]
	var fb *parse.Node
	for _, ch := range fin.Children {
		if ch.Kind == "block" {
			fb = ch
		}
	}
	f := b.node(pyBetween(fin, fb))
	b.edge(out, f)
	if len(handlers) == 0 {
		b.except(tryH.nodes, f)
	}
	b.except(finH.nodes, f)
	finOut := b.body(fb, []int{f})
	if len(out) == 0 {
		// Every path through the body and handlers ends abruptly: after
		// the finally clause the abrupt completion goes on.
		return nil
	}
	return finOut
}

// withStmt adds a with statement: the header enters the context managers,
// then the body; every node of the body may raise into an exit node that
// stands for an `__exit__` suppressing the exception, after which control
// continues after the statement (PYG-113, PYG-289).
func (b *pyFlowBuilder) withStmt(n *parse.Node, preds []int) []int {
	body := n.Fields["body"]
	h := b.node(pyBetween(n, body))
	b.edge(preds, h)
	wh := &pyHandler{}
	b.handlers = append(b.handlers, wh)
	out := b.body(body, []int{h})
	b.handlers = b.handlers[:len(b.handlers)-1]
	if len(wh.nodes) == 0 {
		return out
	}
	x := b.node(pspan(n))
	b.except(wh.nodes, x)
	return append(out, x)
}

// matchStmt adds a match statement: the subject, then each case's test in
// order (a test is tried only when every earlier one failed); a case whose
// pattern is irrefutable and unguarded ends the tests (PYG-20, PYG-301).
func (b *pyFlowBuilder) matchStmt(n *parse.Node, preds []int) []int {
	h := b.node(pyBetween(n, n.Fields["body"]))
	b.edge(preds, h)
	prev := []int{h}
	var out []int
	for _, cs := range matchCases(n) {
		body := cs.Fields["consequence"]
		test := b.node(pyBetween(cs, body))
		b.edge(prev, test)
		out = append(out, b.body(body, []int{test})...)
		prev = []int{test}
		if cs.Fields["guard"] == nil && caseIrrefutable(cs) {
			prev = nil
			break
		}
	}
	return append(out, prev...)
}
