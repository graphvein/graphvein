package typescript

import (
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// The control-flow graph of a captured body (TSEntryFunc.Flow; grammar
// rows TSG-26, TSG-41, TSG-45, TSG-46, TSG-61, TSG-63, TSG-64, TSG-77,
// TSG-102, TSG-148, TSG-160..TSG-163, TSG-171, TSG-173, TSG-192,
// TSG-214..TSG-217): the language's own statement-level control flow, so
// that the link pass can tell a statement no run reaches (it claims
// nothing) from one some run may reach. Lazily evaluated operands are
// blocks (TSEntryFunc.Blocks), not nodes; calls that end the program
// (process.exit, an uncaught throw of a callee) are decided at link time
// on top of this graph.

// tsFlowTarget is one statement a break or continue may target.
type tsFlowTarget struct {
	label string
	// loop marks a loop (a continue target); cont is the node a continue
	// passes to.
	loop bool
	cont int
	// breaks are the nodes that leave the statement by break.
	breaks []int
}

// tsHandler collects the nodes built inside a try block or catch clause:
// each may throw, passing control to the catch clause or the finally
// clause.
type tsHandler struct {
	nodes []int
}

type tsFlowBuilder struct {
	nodes    []facts.TSFlow
	stack    []*tsFlowTarget
	handlers []*tsHandler
}

// entryFlow builds the control-flow graph of a body's statements.
func entryFlow(stmts []*parse.Node) []facts.TSFlow {
	b := &tsFlowBuilder{}
	entry := b.node(facts.TSSpan{})
	preds := []int{entry}
	for _, st := range stmts {
		preds = b.stmt(st, preds, "")
	}
	return b.nodes
}

func (b *tsFlowBuilder) node(s facts.TSSpan) int {
	b.nodes = append(b.nodes, facts.TSFlow{Span: s})
	n := len(b.nodes) - 1
	for _, h := range b.handlers {
		h.nodes = append(h.nodes, n)
	}
	return n
}

func (b *tsFlowBuilder) edge(from []int, to int) {
	for _, f := range from {
		b.nodes[f].Next = append(b.nodes[f].Next, to)
	}
}

func (b *tsFlowBuilder) simple(s facts.TSSpan, preds []int) []int {
	n := b.node(s)
	b.edge(preds, n)
	return []int{n}
}

// tsBetween is the span from n's start to until's start (a header).
func tsBetween(n, until *parse.Node) facts.TSSpan {
	s := tspan(n)
	if until != nil {
		u := tspan(until)
		s[2], s[3] = u[0], u[1]
	}
	return s
}

// stmt adds the graph of a statement reached from preds and returns the
// nodes after which control falls through (none when it never does).
func (b *tsFlowBuilder) stmt(n *parse.Node, preds []int, label string) []int {
	if n == nil {
		return preds
	}
	switch n.Kind {
	case "comment", "empty_statement", "hash_bang_line", "debugger_statement":
		return preds
	case "statement_block", "else_clause":
		if label != "" && n.Kind == "statement_block" {
			t := &tsFlowTarget{label: label}
			b.stack = append(b.stack, t)
			for _, ch := range n.Children {
				preds = b.stmt(ch, preds, "")
			}
			b.stack = b.stack[:len(b.stack)-1]
			return append(preds, t.breaks...)
		}
		for _, ch := range n.Children {
			preds = b.stmt(ch, preds, "")
		}
		return preds
	case "labeled_statement":
		name := text(n.Fields["label"])
		l := b.node(tspan(n.Fields["label"]))
		b.edge(preds, l)
		body := n.Fields["body"]
		switch {
		case body == nil:
			return []int{l}
		case isLoop(body) || body.Kind == "statement_block":
			return b.stmt(body, []int{l}, name)
		default:
			// A labeled statement of another kind: `break L` leaves it.
			t := &tsFlowTarget{label: name}
			b.stack = append(b.stack, t)
			out := b.stmt(body, []int{l}, "")
			b.stack = b.stack[:len(b.stack)-1]
			return append(out, t.breaks...)
		}
	case "if_statement":
		cons := n.Fields["consequence"]
		h := b.node(tsBetween(n, cons))
		b.edge(preds, h)
		truthy, decidedCond := decided(n.Fields["condition"])
		var out []int
		if !decidedCond || truthy {
			out = b.stmt(cons, []int{h}, "")
		} else {
			b.stmt(cons, nil, "")
		}
		if alt := n.Fields["alternative"]; alt != nil {
			if !decidedCond || !truthy {
				out = append(out, b.stmt(alt, []int{h}, "")...)
			} else {
				b.stmt(alt, nil, "")
			}
		} else if !decidedCond || !truthy {
			out = append(out, h)
		}
		return out
	case "for_statement", "for_in_statement", "while_statement":
		body := n.Fields["body"]
		h := b.node(tsBetween(n, body))
		b.edge(preds, h)
		cont := h
		var step *parse.Node
		if n.Kind == "for_statement" {
			step = n.Fields["increment"]
		}
		if step != nil {
			cont = b.node(tspan(step))
			b.edge([]int{cont}, h)
		}
		t := &tsFlowTarget{label: label, loop: true, cont: cont}
		b.stack = append(b.stack, t)
		var entry []int
		mayEnd, mayRun := true, true
		switch n.Kind {
		case "while_statement":
			if truthy, ok := decided(n.Fields["condition"]); ok {
				mayEnd, mayRun = !truthy, truthy
			}
		case "for_statement":
			cond := n.Fields["condition"]
			if cond != nil && cond.Kind == "expression_statement" {
				cond = firstNamed(cond)
			}
			if cond == nil || cond.Kind == "empty_statement" {
				mayEnd = false
			} else if truthy, ok := decided(cond); ok {
				mayEnd, mayRun = !truthy, truthy
			}
		}
		if mayRun {
			entry = []int{h}
		}
		b.edge(b.stmt(body, entry, ""), cont)
		b.stack = b.stack[:len(b.stack)-1]
		out := t.breaks
		if mayEnd {
			out = append(out, h)
		}
		return out
	case "do_statement":
		body := n.Fields["body"]
		join := b.node(facts.TSSpan{})
		b.edge(preds, join)
		cond := b.node(tspan(n.Fields["condition"]))
		t := &tsFlowTarget{label: label, loop: true, cont: cond}
		b.stack = append(b.stack, t)
		b.edge(b.stmt(body, []int{join}, ""), cond)
		b.stack = b.stack[:len(b.stack)-1]
		truthy, ok := decided(n.Fields["condition"])
		if !ok || truthy {
			b.edge([]int{cond}, join)
		}
		out := t.breaks
		if !ok || !truthy {
			out = append(out, cond)
		}
		return out
	case "switch_statement":
		return b.switchStmt(n, preds, label)
	case "try_statement":
		return b.tryStmt(n, preds)
	case "return_statement", "throw_statement":
		b.simple(tspan(n), preds)
		return nil
	case "break_statement":
		x := b.simple(tspan(n), preds)[0]
		if t := b.target(text(n.Fields["label"]), false); t != nil {
			t.breaks = append(t.breaks, x)
		}
		return nil
	case "continue_statement":
		x := b.simple(tspan(n), preds)[0]
		if t := b.target(text(n.Fields["label"]), true); t != nil {
			b.edge([]int{x}, t.cont)
		}
		return nil
	case "with_statement":
		body := n.Fields["body"]
		h := b.node(tsBetween(n, body))
		b.edge(preds, h)
		return b.stmt(body, []int{h}, "")
	}
	// Any other statement (an expression, a declaration, an import or
	// export, a class or function declaration) passes control on.
	return b.simple(tspan(n), preds)
}

func isLoop(n *parse.Node) bool {
	switch n.Kind {
	case "for_statement", "for_in_statement", "while_statement", "do_statement":
		return true
	}
	return false
}

// target finds the statement a break (any breakable) or continue (a loop)
// targets: the innermost one, or the one the label names.
func (b *tsFlowBuilder) target(label string, loop bool) *tsFlowTarget {
	for i := len(b.stack) - 1; i >= 0; i-- {
		t := b.stack[i]
		if label != "" && t.label != label {
			continue
		}
		if loop && !t.loop {
			if label != "" {
				return nil
			}
			continue
		}
		if label == "" && !t.loop && t.label != "" && !t.isSwitch() {
			// An unlabeled break leaves the innermost loop or switch,
			// never a labeled block.
			continue
		}
		return t
	}
	return nil
}

// isSwitch marks a switch target (cont -1).
func (t *tsFlowTarget) isSwitch() bool { return !t.loop && t.cont == -1 }

// switchStmt builds a switch: the discriminant, each case test in source
// order until one matches (a test is evaluated only when every earlier
// one failed), then the default clause wherever it is written or, without
// one, the end; a case body falls through to the next body unless it
// breaks (grammar rows TSG-160..TSG-163).
func (b *tsFlowBuilder) switchStmt(n *parse.Node, preds []int, label string) []int {
	var cases []*parse.Node
	if body := n.Fields["body"]; body != nil {
		for _, ch := range body.Children {
			if ch.Kind == "switch_case" || ch.Kind == "switch_default" {
				cases = append(cases, ch)
			}
		}
	}
	h := b.node(tsBetween(n, n.Fields["body"]))
	b.edge(preds, h)
	t := &tsFlowTarget{label: label, cont: -1}
	b.stack = append(b.stack, t)
	joins := make([]int, len(cases))
	prev := []int{h}
	def := -1
	for i, c := range cases {
		joins[i] = b.node(facts.TSSpan{})
		if c.Kind == "switch_default" {
			def = i
			continue
		}
		test := b.node(tspan(c.Fields["value"]))
		b.edge(prev, test)
		b.edge([]int{test}, joins[i])
		prev = []int{test}
	}
	var out []int
	if def >= 0 {
		b.edge(prev, joins[def])
	} else {
		out = append(out, prev...)
	}
	var fall []int
	for i, c := range cases {
		entry := append([]int{joins[i]}, fall...)
		fall = entry
		for _, st := range c.Children {
			if st == c.Fields["value"] {
				continue
			}
			fall = b.stmt(st, fall, "")
		}
	}
	out = append(out, fall...)
	b.stack = b.stack[:len(b.stack)-1]
	return append(out, t.breaks...)
}

// tryStmt builds try/catch/finally: every node of the try block may pass
// to the catch clause (or, without one, the finally clause); the finally
// clause runs after the try and catch on every path and passes on only
// when one of them completes normally (grammar rows TSG-61, TSG-173).
func (b *tsFlowBuilder) tryStmt(n *parse.Node, preds []int) []int {
	body, handler, fin := n.Fields["body"], n.Fields["handler"], n.Fields["finalizer"]
	h := b.node(tsBetween(n, body))
	b.edge(preds, h)
	tryH := &tsHandler{nodes: []int{h}}
	b.handlers = append(b.handlers, tryH)
	out := b.stmt(body, []int{h}, "")
	b.handlers = b.handlers[:len(b.handlers)-1]
	var abrupt []int
	if handler != nil {
		c := b.node(tsBetween(handler, handler.Fields["body"]))
		b.edge(tryH.nodes, c)
		catchH := &tsHandler{}
		if fin != nil {
			b.handlers = append(b.handlers, catchH)
		}
		out = append(out, b.stmt(handler.Fields["body"], []int{c}, "")...)
		if fin != nil {
			b.handlers = b.handlers[:len(b.handlers)-1]
			abrupt = catchH.nodes
		}
	} else {
		abrupt = tryH.nodes
	}
	if fin == nil {
		return out
	}
	f := b.node(tsBetween(fin, fin.Fields["body"]))
	b.edge(out, f)
	b.edge(abrupt, f)
	finOut := b.stmt(fin.Fields["body"], []int{f}, "")
	if len(out) == 0 {
		// Every path through try and catch ends abruptly: after the
		// finally clause the abrupt completion goes on (return, throw).
		return nil
	}
	return finOut
}
