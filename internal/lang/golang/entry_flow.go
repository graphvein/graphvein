package golang

import (
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// The control-flow graph of a captured body (GoEntryFunc.Flow; grammar
// rows GG-56, GG-57, GG-70..GG-97 of the Go grammar audit): the language's
// own control flow, so that the link pass can tell a statement no run
// reaches (claimed nowhere) from one some run may reach (conditional at
// most). Calls that end the program (panic, os.Exit, a root event, a
// module function that always exits) depend on names and are decided at
// link time on top of this graph: a node holding one passes control to
// no successor there.

// flowTarget is one statement a break or continue may target.
type flowTarget struct {
	label string
	// loop marks a for statement (a continue target); header is its
	// header node.
	loop   bool
	header int
	// breaks are the break nodes that leave the statement.
	breaks []int
}

type flowBuilder struct {
	nodes  []facts.GoFlow
	labels map[string]int
	gotos  []flowGoto
	stack  []*flowTarget
	// falls are the fallthrough nodes of the case being built: they pass
	// control to the next case's body.
	falls []int
}

type flowGoto struct {
	node  int
	label string
}

// entryFlow builds the control-flow graph of a function body.
func entryFlow(body *parse.Node) []facts.GoFlow {
	b := &flowBuilder{labels: map[string]int{}}
	entry := b.node(contract.Span{})
	b.stmt(body, []int{entry}, "")
	for _, g := range b.gotos {
		if to, ok := b.labels[g.label]; ok {
			b.edge([]int{g.node}, to)
		}
	}
	return b.nodes
}

func (b *flowBuilder) node(span contract.Span) int {
	b.nodes = append(b.nodes, facts.GoFlow{Span: span})
	return len(b.nodes) - 1
}

func (b *flowBuilder) edge(from []int, to int) {
	for _, f := range from {
		b.nodes[f].Next = append(b.nodes[f].Next, to)
	}
}

// simple adds a node for a statement control passes through.
func (b *flowBuilder) simple(span contract.Span, preds []int) []int {
	n := b.node(span)
	b.edge(preds, n)
	return []int{n}
}

// between is the span from a node's start to another's start (a
// statement's header before its body).
func between(n, until *parse.Node) contract.Span {
	s := facts.Span(n)
	if until != nil {
		u := facts.Span(until)
		s.EndLine, s.EndColumn = u.StartLine, u.StartColumn
	}
	return s
}

// stmt adds the graph of a statement reached from preds and returns the
// nodes after which control falls through to the next statement (none
// when it never does). label is the label naming the statement, if any.
func (b *flowBuilder) stmt(n *parse.Node, preds []int, label string) []int {
	if n == nil {
		return preds
	}
	switch n.Kind {
	case "comment", "empty_statement":
		return preds
	case "block", "statement_list":
		for _, ch := range n.Children {
			preds = b.stmt(ch, preds, "")
		}
		return preds
	case "labeled_statement":
		name := facts.Text(n.Fields["label"])
		l := b.node(facts.Span(n.Fields["label"]))
		b.edge(preds, l)
		b.labels[name] = l
		out := []int{l}
		for _, ch := range n.Children {
			if ch != n.Fields["label"] {
				out = b.stmt(ch, out, name)
			}
		}
		return out
	case "if_statement":
		h := b.node(between(n, n.Fields["consequence"]))
		b.edge(preds, h)
		out := b.stmt(n.Fields["consequence"], []int{h}, "")
		if alt := n.Fields["alternative"]; alt != nil {
			out = append(out, b.stmt(alt, []int{h}, "")...)
		} else {
			out = append(out, h)
		}
		return out
	case "for_statement":
		body := n.Fields["body"]
		h := b.node(between(n, body))
		b.edge(preds, h)
		t := &flowTarget{label: label, loop: true, header: h}
		b.stack = append(b.stack, t)
		b.edge(b.stmt(body, []int{h}, ""), h)
		b.stack = b.stack[:len(b.stack)-1]
		out := t.breaks
		if loopEnds(n) {
			out = append(out, h)
		}
		return out
	case "expression_switch_statement", "type_switch_statement":
		return b.switchStmt(n, preds, label)
	case "select_statement":
		return b.selectStmt(n, preds, label)
	case "return_statement":
		b.simple(facts.Span(n), preds)
		return nil
	case "goto_statement":
		g := b.simple(facts.Span(n), preds)[0]
		b.gotos = append(b.gotos, flowGoto{node: g, label: labelOf(n)})
		return nil
	case "break_statement":
		x := b.simple(facts.Span(n), preds)[0]
		if t := b.target(labelOf(n), false); t != nil {
			t.breaks = append(t.breaks, x)
		}
		return nil
	case "continue_statement":
		x := b.simple(facts.Span(n), preds)[0]
		if t := b.target(labelOf(n), true); t != nil {
			b.edge([]int{x}, t.header)
		}
		return nil
	case "fallthrough_statement":
		x := b.simple(facts.Span(n), preds)[0]
		b.falls = append(b.falls, x)
		return nil
	}
	// Any other statement (an expression, assignment, declaration, send,
	// inc/dec, go or defer statement, or a kind outside the audit, which
	// the link pass refuses anyway) passes control on.
	return b.simple(facts.Span(n), preds)
}

// target finds the statement a break (any breakable) or continue (a loop)
// targets: the innermost one, or the one the label names.
func (b *flowBuilder) target(label string, loop bool) *flowTarget {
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
		return t
	}
	return nil
}

// labelOf is the label a goto, break or continue names ("" none).
func labelOf(n *parse.Node) string {
	for _, ch := range n.Children {
		if ch.Kind == "label_name" {
			return ch.Text
		}
	}
	return ""
}

// loopEnds reports a for statement that ends by its own clause: a
// condition or a range (a loop without either ends only by a break, a
// goto, a return or an exit).
func loopEnds(n *parse.Node) bool {
	for _, ch := range n.Children {
		switch {
		case ch == n.Fields["body"], ch.Kind == "comment":
		case ch.Kind == "for_clause":
			if ch.Fields["condition"] != nil {
				return true
			}
		default:
			// A range clause or a bare condition.
			return true
		}
	}
	return false
}

// caseHead is the span of a case clause's header: the clause up to its
// first statement (its expressions, types or communication are
// evaluated there).
func caseHead(c *parse.Node) contract.Span {
	for _, ch := range c.Children {
		if ch.Kind == "statement_list" {
			return between(c, ch)
		}
	}
	return facts.Span(c)
}

// caseBody is the statement list of a case clause (nil when empty).
func caseBody(c *parse.Node) *parse.Node {
	for _, ch := range c.Children {
		if ch.Kind == "statement_list" {
			return ch
		}
	}
	return nil
}

// switchStmt builds an expression or type switch: the header, then each
// case's expressions in source order until one matches, then the
// default clause (wherever it is written) or, without one, the end of
// the switch; a fallthrough passes to the next clause's body.
func (b *flowBuilder) switchStmt(n *parse.Node, preds []int, label string) []int {
	var cases []*parse.Node
	for _, ch := range n.Children {
		switch ch.Kind {
		case "expression_case", "default_case", "type_case":
			cases = append(cases, ch)
		}
	}
	var h int
	if len(cases) > 0 {
		h = b.node(between(n, cases[0]))
	} else {
		h = b.node(facts.Span(n))
	}
	b.edge(preds, h)
	t := &flowTarget{label: label}
	b.stack = append(b.stack, t)
	// The clauses' headers in evaluation order, and each clause's body
	// entry (a join node, so that a fallthrough can reach it).
	heads := make([]int, len(cases))
	joins := make([]int, len(cases))
	prev := []int{h}
	def := -1
	for i, c := range cases {
		heads[i] = b.node(caseHead(c))
		joins[i] = b.node(contract.Span{})
		b.edge([]int{heads[i]}, joins[i])
		if c.Kind == "default_case" {
			def = i
			continue
		}
		b.edge(prev, heads[i])
		prev = []int{heads[i]}
	}
	var out []int
	if def >= 0 {
		b.edge(prev, heads[def])
	} else {
		out = append(out, prev...)
	}
	saved := b.falls
	for i, c := range cases {
		b.falls = nil
		out = append(out, b.stmt(caseBody(c), []int{joins[i]}, "")...)
		if i+1 < len(cases) {
			b.edge(b.falls, joins[i+1])
		}
	}
	b.falls = saved
	b.stack = b.stack[:len(b.stack)-1]
	return append(out, t.breaks...)
}

// selectStmt builds a select: one of its clauses runs; a select without
// clauses blocks forever.
func (b *flowBuilder) selectStmt(n *parse.Node, preds []int, label string) []int {
	var cases []*parse.Node
	for _, ch := range n.Children {
		switch ch.Kind {
		case "communication_case", "default_case":
			cases = append(cases, ch)
		}
	}
	var h int
	if len(cases) > 0 {
		h = b.node(between(n, cases[0]))
	} else {
		h = b.node(facts.Span(n))
	}
	b.edge(preds, h)
	t := &flowTarget{label: label}
	b.stack = append(b.stack, t)
	var out []int
	for _, c := range cases {
		head := b.node(caseHead(c))
		b.edge([]int{h}, head)
		out = append(out, b.stmt(caseBody(c), []int{head}, "")...)
	}
	b.stack = b.stack[:len(b.stack)-1]
	return append(out, t.breaks...)
}
