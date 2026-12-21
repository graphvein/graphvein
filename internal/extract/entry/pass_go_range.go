package entry

import (
	"fmt"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// Command tables (T126 class 3b, ADR 0103 Revision 8, rows of the proof
// rules in docs/contract/claims/entry-go.md): a range over a composite
// literal of command pointers, `for _, c := range []*cobra.Command{a, b}`,
// read element by element. The literal is evaluated once before the
// loop, and each iteration binds the value variable to a copy of one
// element (Go specification, "For statements with range clause"): a
// copy of a pointer, so a write through the variable is a write of that
// element's command. A switch on the variable whose case values are
// proven commands runs a clause only for the elements its values match
// (Go specification, "Expression switches": the tag is compared with each
// case value in source order, the first match runs, default only when
// none matches; a fallthrough passes to the next clause).

// goRangeTable is one range clause over a table of commands.
type goRangeTable struct {
	rec     *goRec
	binding *facts.GoBinding
	// name is the value variable ("" when none or "_").
	name  string
	elems []*facts.GoExpr
}

// rangeTableAt returns the range clause of record r whose span holds pos
// and whose operand is a composite literal of `*cobra.Command` (a slice,
// an array or `[...]`), declared with `:=`.
func (p *goPass) rangeTableAt(r *goRec, pos contract.Span) (*goRangeTable, bool) {
	for i := range r.f.Bindings {
		b := &r.f.Bindings[i]
		if b.Kind != facts.GoBindRange || len(b.Values) != 1 || !goSpanHolds(b.Span, pos) {
			continue
		}
		return p.rangeTable(r, b)
	}
	return nil, false
}

// rangeTable reads one range binding as a table of commands.
func (p *goPass) rangeTable(r *goRec, b *facts.GoBinding) (*goRangeTable, bool) {
	lit := &b.Values[0]
	if b.Kind != facts.GoBindRange || lit.Kind != facts.GoComposite || lit.Type == nil {
		return nil, false
	}
	t := lit.Type
	if t.Kind != facts.GoSlice && t.Kind != facts.GoArray || t.Object == nil || t.Object.Kind != facts.GoPointer ||
		!p.isLib(r.at(b.Block), t.Object.Object, goCobra, "Command") {
		return nil, false
	}
	tab := &goRangeTable{rec: r, binding: b}
	for i := range lit.Elements {
		el := &lit.Elements[i]
		if el.Key != nil {
			// An indexed element ([...]T{2: x}): the order is not the
			// source order; not read.
			return nil, false
		}
		tab.elems = append(tab.elems, &el.Value)
	}
	if len(b.Names) > 1 && b.Names[1] != "_" {
		tab.name = b.Names[1]
		if !p.boundOnce(r, tab.name) {
			return nil, false
		}
	}
	return tab, true
}

// boundOnce reports a name with exactly one binding in r and no binding
// in a function literal r encloses that does not declare it itself (an
// assignment to r's variable from a closure).
func (p *goPass) boundOnce(r *goRec, name string) bool {
	n := 0
	for _, b := range r.f.Bindings {
		for _, x := range b.Names {
			if x == name {
				n++
			}
		}
	}
	if n != 1 {
		return false
	}
	for _, x := range p.records[r.file] {
		inner := false
		for q := x.parent; q != nil; q = q.parent {
			if q == r {
				inner = true
			}
		}
		if !inner {
			continue
		}
		shadowed := false
		for q := x; q != r; q = q.parent {
			shadowed = shadowed || q.declares[name]
		}
		if shadowed {
			continue
		}
		for _, b := range x.f.Bindings {
			for _, y := range b.Names {
				if y == name {
					return false
				}
			}
		}
	}
	return true
}

// varKey is the variable key of the table's value variable.
func (t *goRangeTable) varKey() string {
	return fmt.Sprintf("%s#%d.%s", t.rec.file, t.rec.index, t.name)
}

// rangeElemOcc classifies an occurrence of a command name as an element
// of a range table: closed when the value variable (if any) is itself
// closed.
func (p *goPass) rangeElemOcc(o goOcc) bool {
	if o.at.rec == nil {
		return false
	}
	t, ok := p.rangeTableAt(o.at.rec, o.use.Span)
	if !ok {
		return false
	}
	if t.name == "" || p.closed("cobra", t.varKey(), p.cobraOcc) {
		p.b.Tag("ECB-K4")
		return true
	}
	return false
}

// switchOcc classifies the tag occurrence of an expression switch: the
// switch is recorded (a tag that is a name, no initializer) and every
// case value is a proven command object. Anything else keeps the
// occurrence unread.
func (p *goPass) switchOcc(o goOcc) bool {
	r := o.at.rec
	if r == nil {
		return false
	}
	for i := range r.f.Switches {
		sw := &r.f.Switches[i]
		if sw.TagSpan != o.use.Span {
			continue
		}
		for _, cl := range sw.Clauses {
			for j := range cl.Values {
				if p.command(r.atPos(sw.Block, sw.Span), &cl.Values[j], 0) == nil {
					return false
				}
			}
		}
		return true
	}
	return false
}

// commandsAt returns the command objects e may denote at at: one proven
// object, or, for the value variable of a range table whose every
// element is a proven object, the elements for which the statement at at
// runs (the clauses of switches on the variable). ok is false when e
// denotes no proven object.
func (p *goPass) commandsAt(at goAt, e *facts.GoExpr) ([]*goObj, bool) {
	if o := p.command(at, e, 0); o != nil {
		return []*goObj{o}, true
	}
	if e == nil || e.Kind != facts.GoIdentifier || at.rec == nil {
		return nil, false
	}
	tab := p.rangeTableVar(at, e.Name)
	if tab == nil {
		return nil, false
	}
	owner := tab.rec
	elemAt := owner.atPos(tab.binding.Block, tab.binding.Span)
	var objs []*goObj
	for _, el := range tab.elems {
		o := p.command(elemAt, el, 0)
		if o == nil {
			return nil, false
		}
		objs = append(objs, o)
	}
	// The clauses enclosing the statement, in the variable's record.
	rec, block := at.rec, at.block
	for rec != owner {
		if rec.parent == nil {
			return nil, false
		}
		block = rec.f.Block
		rec = rec.parent
	}
	var out []*goObj
	for _, o := range objs {
		if p.clausesRun(owner, tab, block, o, objs) {
			out = append(out, o)
		}
	}
	return out, true
}

// clausesRun reports whether a statement in block of the table's record
// may run in the iteration bound to o: every switch on the variable that
// encloses the block runs a clause holding it for o.
func (p *goPass) clausesRun(r *goRec, tab *goRangeTable, block int, o *goObj, objs []*goObj) bool {
	blocks := r.f.Blocks
	for b := block; b > 0 && b < len(blocks); b = blocks[b].Parent {
		if blocks[b].Kind != facts.GoBlockCase {
			continue
		}
		sw := p.switchOn(r, tab, blocks[b].Parent)
		if sw == nil {
			continue
		}
		run, ok := p.switchRuns(r, sw, o)
		if !ok {
			// A case value that is no proven object: the clause may run
			// (the tag's occurrence is refused anyway, switchOcc).
			continue
		}
		if !run[b] {
			return false
		}
	}
	return true
}

// switchOn returns the recorded switch of block sb whose tag is the
// table's variable (the switch inside the loop).
func (p *goPass) switchOn(r *goRec, tab *goRangeTable, sb int) *facts.GoEntrySwitch {
	if tab.name == "" {
		return nil
	}
	inside := false
	for b := sb; b > 0 && b < len(r.f.Blocks); b = r.f.Blocks[b].Parent {
		if b == tab.binding.Block {
			inside = true
			break
		}
	}
	if !inside {
		return nil
	}
	for i := range r.f.Switches {
		if sw := &r.f.Switches[i]; sw.Block == sb && sw.Tag == tab.name {
			return sw
		}
	}
	return nil
}

// switchRuns returns the clause blocks that run when the tag is o
// (goSwitchRuns). ok is false when a case value is no proven object.
func (p *goPass) switchRuns(r *goRec, sw *facts.GoEntrySwitch, o *goObj) (map[int]bool, bool) {
	at := r.atPos(sw.Block, sw.Span)
	clauses := make([]goClause, len(sw.Clauses))
	for i, cl := range sw.Clauses {
		clauses[i] = goClause{def: cl.Default, falls: cl.Fallthrough}
		for j := range cl.Values {
			v := p.command(at, &cl.Values[j], 0)
			if v == nil {
				return nil, false
			}
			clauses[i].matches = clauses[i].matches || v == o
		}
	}
	run := map[int]bool{}
	for _, i := range goSwitchRuns(clauses) {
		run[sw.Clauses[i].Block] = true
	}
	return run, true
}

// goClause is one clause of a switch for one value of the tag: whether
// one of its case values equals the tag, whether it is the default
// clause, and whether it ends in a fallthrough.
type goClause struct {
	matches, def, falls bool
}

// goSwitchRuns returns the indexes of the clauses an expression switch
// runs (Go specification, "Expression switches", "Fallthrough
// statements"): the first clause in source order with a case value equal
// to the tag, or the default clause wherever it is written when none is,
// then each next clause in source order while the clause before ends in
// a fallthrough. A switch with neither runs no clause.
func goSwitchRuns(clauses []goClause) []int {
	taken := -1
	for i, cl := range clauses {
		if cl.matches {
			taken = i
			break
		}
	}
	if taken < 0 {
		for i, cl := range clauses {
			if cl.def {
				taken = i
			}
		}
	}
	var out []int
	for i := taken; i >= 0 && i < len(clauses); i++ {
		out = append(out, i)
		if !clauses[i].falls {
			break
		}
	}
	return out
}

// rangeTableVar returns the table whose value variable name denotes at
// at (nil when it is no such variable).
func (p *goPass) rangeTableVar(at goAt, name string) *goRangeTable {
	if at.rec == nil {
		return nil
	}
	owner := at.scope(name)
	if owner == nil {
		return nil
	}
	for i := range owner.f.Bindings {
		b := &owner.f.Bindings[i]
		if b.Kind == facts.GoBindRange && len(b.Names) > 1 && b.Names[1] == name {
			// rangeTable checks that this is the name's only binding.
			if t, ok := p.rangeTable(owner, b); ok {
				return t
			}
			return nil
		}
	}
	return nil
}

// goSpanHolds reports a span outer that holds inner.
func goSpanHolds(outer, inner contract.Span) bool {
	return !goBefore(inner, outer) && !goBefore(goSpanEnd(outer), goSpanEnd(inner))
}

// goRangeSwitchAudit is the audit of the range and switch forms the
// command table rows meet (Go specification, "For statements with range
// clause", "Composite literals", "Expression switches", "Fallthrough
// statements", "Comparison operators"; Go 1.27.5): each form is read
// (rangeTable, commandsAt, goSwitchRuns) or refused (the elements stay
// unproven, the Revision 2 refusal). The table in entry-go.md, section
// "Range tables and switches", lists the same forms in the same order
// (TestGoRangeSwitchAudit).
var goRangeSwitchAudit = []struct{ form, disposition string }{
	{"`for k, v := range []*cobra.Command{a, b}`", "read"},
	{"`for k, v := range [N]*cobra.Command{..}`, `[...]*cobra.Command{..}`", "read"},
	{"`for k := range ..`, `for range ..`, `for _, _ := range ..`", "read"},
	{"an element with an index key (`[...]T{2: x}`)", "refused"},
	{"an operand that is no composite literal (a name, a call, `append`, a slice or conversion, `&[N]T{..}`)", "refused"},
	{"an element type other than `*cobra.Command` (`[]any`, `[]cobra.Command`, a map literal)", "refused"},
	{"a string, integer, channel or function operand", "refused"},
	{"`for k, v = range ..` (outer variables assigned)", "refused"},
	{"the value variable bound or assigned again in its function or a function literal", "refused"},
	{"an occurrence of the value variable the closed world does not list (an address, a copy, a store into another value)", "refused"},
	{"`switch v { case a, b: .. }` on the value variable with proven command case values", "read"},
	{"`default` clause, written anywhere", "read"},
	{"`fallthrough`", "read"},
	{"a switch with an initializer (`switch x := ..; v {}`)", "refused"},
	{"a case value that is no proven command object", "refused"},
	{"a switch without a tag (`switch { case v == a: }`), an `if v == a`", "read"},
}
