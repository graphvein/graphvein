package entry

import (
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// Control flow and goroutines (Go grammar audit, rows GG-21, GG-70..GG-97
// and GG-140..GG-151; claim file section "Grammar audit").
//
// A statement no path of its body's control-flow graph reaches (the
// capture's GoEntryFunc.Flow, with the nodes holding an exit of the
// program, a root event or a call of a module function that always exits
// passing control nowhere) never runs: a registration there claims
// nothing, in either tier. A statement some path reaches is at most
// conditional unless the straight-line rules prove it runs.
//
// Work handed to a go statement, deferred, or held in a function value
// (a function literal or a declaration taken as a value: a callback handed
// to any API) may never run before the program ends: a root event reached
// only through such code serves nothing (no root is claimed from it)
// unless the pass proves the goroutine holding it is waited for.

// flowStops marks the flow nodes of r that hold an exit: a node whose span
// holds the start of a terminal exit (not one on some paths, not a loop
// or select the graph models itself, not a call inside a go or defer
// statement, which does not end the statement) passes control nowhere.
func (r *goRec) flowStops(exits []goExit) map[int]bool {
	stops := map[int]bool{}
	for _, x := range exits {
		if x.may || x.hold || r.asyncBlock(x.block) != "" {
			continue
		}
		if n := r.flowNode(x.span); n >= 0 {
			stops[n] = true
		}
	}
	return stops
}

// flowNode returns the flow node of r whose span holds the start of pos,
// or -1.
func (r *goRec) flowNode(pos contract.Span) int {
	if pos == (contract.Span{}) {
		return -1
	}
	for i, n := range r.f.Flow {
		if n.Span == (contract.Span{}) {
			continue
		}
		if !goBefore(pos, n.Span) && goBefore(pos, goSpanEnd(n.Span)) {
			return i
		}
	}
	return -1
}

// goSpanEnd is the zero-width span at a span's end.
func goSpanEnd(s contract.Span) contract.Span {
	return contract.Span{StartLine: s.EndLine, StartColumn: s.EndColumn, EndLine: s.EndLine, EndColumn: s.EndColumn}
}

// flowDead reports a position of r that no path of its flow graph reaches
// when the nodes holding the record's exits and the extra ones (a kind's
// root events and module calls that always exit) end every path through
// them. A position outside every node (or a body without a graph) is
// not dead.
func (r *goRec) flowDead(pos contract.Span, extra []goExit) bool {
	if len(r.f.Flow) == 0 {
		return false
	}
	at := r.flowNode(pos)
	if at < 0 {
		return false
	}
	stops := r.flowStops(append(append([]goExit(nil), r.exits...), extra...))
	var keys []int
	for n := range stops {
		keys = append(keys, n)
	}
	sort.Ints(keys)
	var key strings.Builder
	for _, n := range keys {
		key.WriteString(strconv.Itoa(n))
		key.WriteByte(',')
	}
	if r.reachMemo == nil {
		r.reachMemo = map[string][]bool{}
	}
	reached, ok := r.reachMemo[key.String()]
	if !ok {
		reached = make([]bool, len(r.f.Flow))
		reached[0] = true
		work := []int{0}
		for len(work) > 0 {
			n := work[len(work)-1]
			work = work[:len(work)-1]
			if stops[n] {
				continue
			}
			for _, m := range r.f.Flow[n].Next {
				if m >= 0 && m < len(reached) && !reached[m] {
					reached[m] = true
					work = append(work, m)
				}
			}
		}
		r.reachMemo[key.String()] = reached
	}
	return !reached[at]
}

// asyncBlock returns the kind of the go or defer statement a block of r
// lies in ("" none).
func (r *goRec) asyncBlock(block int) string {
	for b := block; b > 0 && b < len(r.f.Blocks); b = r.f.Blocks[b].Parent {
		switch k := r.f.Blocks[b].Kind; k {
		case facts.GoBlockGo, facts.GoBlockDefer:
			return k
		}
	}
	return ""
}

// literalDead reports a function literal written where no path of its
// enclosing record reaches (its body never runs), transitively; exits
// gives each enclosing record's extra exits.
func (r *goRec) literalDead(exits func(*goRec) []goExit) bool {
	for x := r; x.parent != nil; x = x.parent {
		if x.parent.neverBlock(x.f.Block) || x.parent.neverAt(x.f.Span) || x.parent.flowDead(x.f.Span, exits(x.parent)) {
			return true
		}
	}
	return false
}

// literalAt returns the function literal of r (among the records of its
// file) whose span starts where pos starts, or nil.
func (r *goRec) literalAt(records []*goRec, pos contract.Span) *goRec {
	for _, x := range records {
		if x.parent == r && x.f.Span.StartLine == pos.StartLine && x.f.Span.StartColumn == pos.StartColumn {
			return x
		}
	}
	return nil
}

// calledAtOnce reports a function literal of r's parent that is called
// where it is written (`func() { ... }()`): its body runs on the parent's
// goroutine then.
func (r *goRec) calledAtOnce() bool {
	if r.parent == nil {
		return false
	}
	for _, h := range r.parent.f.Holds {
		if h.Kind == facts.GoHoldMayBlock && h.Span.StartLine == r.f.Span.StartLine && h.Span.StartColumn == r.f.Span.StartColumn {
			return true
		}
	}
	return false
}

// waits reports a record that, after the position after, never goes on
// while the program keeps running its other goroutines: the first exit,
// call that may exit or block, or call of a module function that may end
// it after that position is a loop nothing ends, select {} or
// runtime.Goexit in its straight-line part (a go statement before it is
// then waited for). Exits inside go and defer statements do not count.
func (p *goPass) waits(r *goRec, after contract.Span) bool {
	if r.noOrder {
		return false
	}
	var first *goExit
	consider := func(x goExit) {
		if !goEndsBefore(after, x.span) || r.asyncBlock(x.block) != "" {
			return
		}
		if first == nil || goBefore(x.span, first.span) {
			y := x
			first = &y
		}
	}
	for _, x := range r.exits {
		consider(x)
	}
	for _, x := range r.mays {
		consider(x)
	}
	for _, c := range r.f.Calls {
		d := p.exitDecl(r.atPos(c.Block, c.Span), callee(c.Call))
		if d == nil || d == r {
			continue
		}
		always, may := p.exitsOf("cobra", d)
		if always || may {
			consider(goExit{block: c.Block, span: c.Span, may: !always})
		}
	}
	for _, l := range r.atOnce {
		if always, may := p.exitsOf("cobra", l.lit); always || may {
			consider(goExit{block: l.block, span: l.span, may: !always})
		}
	}
	return first != nil && first.waits && !first.may && r.straightBlock(first.block)
}

// eventServes reports a root event (cobra's Execute*) that runs on a
// goroutine the program waits for: written outside go and defer
// statements (or in a go statement its record then waits for), in a
// record whose body runs on such a goroutine (recordRuns).
func (p *goPass) eventServes(at goAt) bool {
	r := at.rec
	if r == nil {
		return false
	}
	switch r.asyncBlock(at.block) {
	case facts.GoBlockDefer:
		return false
	case facts.GoBlockGo:
		if !p.waits(r, at.pos) {
			return false
		}
	}
	return p.recordRuns(r)
}

// recordRuns reports a record whose body runs on a goroutine the program
// waits for whenever its declaration runs, and whose declaration may run
// so: a function literal only when it is called where it is written (or
// in a go statement its record waits for), never when it is a value
// handed on (a callback may run later, elsewhere, or never); a
// declaration when it is main or init, an exported function or method of
// a package other than main (code outside the module may call it), or
// called from a record that runs so, outside go and defer statements
// (or in a go statement that record waits for), where its flow graph
// reaches. A declaration only taken as a value is a callback.
func (p *goPass) recordRuns(r *goRec) bool {
	for r.parent != nil {
		par := r.parent
		switch par.asyncBlock(r.f.Block) {
		case facts.GoBlockDefer:
			return false
		case facts.GoBlockGo:
			if !p.waits(par, r.f.Span) {
				return false
			}
		default:
			if !r.calledAtOnce() {
				return false
			}
		}
		r = par
	}
	return p.runners.ask(r, false, func(v bool) bool { return v }, func() bool { return p.declarationRuns(r) })
}

// declarationRuns is recordRuns for a declaration: Go starts it, code
// outside the module may call it, or a function that runs calls it.
func (p *goPass) declarationRuns(r *goRec) bool {
	name := r.f.Name
	main := p.files[r.file].Package == "main"
	runs := r.f.Receiver == nil && (name == "init" || name == "main" && main)
	if !runs && !main && goExported(name) {
		runs = true
	}
	if !runs {
		for _, site := range p.callSites(r) {
			x := site.rec
			switch x.asyncBlock(site.call.Block) {
			case facts.GoBlockDefer:
				continue
			case facts.GoBlockGo:
				if !p.waits(x, site.call.Span) {
					continue
				}
			}
			if x.flowDead(site.call.Span, nil) || x.literalDead(func(*goRec) []goExit { return nil }) {
				continue
			}
			if p.recordRuns(x) {
				runs = true
				break
			}
		}
	}
	return runs
}

// goCallSite is one call of a declaration.
type goCallSite struct {
	rec  *goRec
	call *facts.GoEntryCall
}

// repoDecl resolves pkg.F to the one declaration of F in a package that
// another module of the repository holds.
func (p *goPass) repoDecl(at goAt, c *facts.GoExpr) *goRec {
	if c == nil || c.Kind != facts.GoSelector {
		return nil
	}
	imp, ok := p.pkg(at, c.Object)
	if !ok || imp.files != nil {
		return nil
	}
	var found *goRec
	_, files, _ := p.repoPackage(imp.path)
	for _, f := range files {
		if r := p.decls[f][c.Name]; r != nil {
			if found != nil {
				return nil
			}
			found = r
		}
	}
	return found
}

// callSites lists the calls of a declaration in the repository's non-test
// records: calls the pass resolves to it, in its module or as pkg.F from
// another module of the repository, and for a method every call of a
// selector with its name (the receiver may be of its type).
func (p *goPass) callSites(d *goRec) []goCallSite {
	if p.sites == nil {
		p.sites = map[*goRec][]goCallSite{}
		p.siteNames = map[string][]goCallSite{}
		for _, file := range append(append([]string(nil), p.order...), p.liteOrder...) {
			if goTest(file) {
				continue
			}
			for _, x := range p.records[file] {
				for i := range x.f.Calls {
					c := &x.f.Calls[i]
					cl := callee(c.Call)
					site := goCallSite{rec: x, call: c}
					if cl != nil && cl.Kind == facts.GoSelector {
						p.siteNames[cl.Name] = append(p.siteNames[cl.Name], site)
					}
					at := x.atPos(c.Block, c.Span)
					t := p.exitDecl(at, cl)
					if t == nil {
						t = p.repoDecl(at, cl)
					}
					if t != nil {
						p.sites[t] = append(p.sites[t], site)
					}
				}
			}
		}
	}
	if d.f.Receiver != nil {
		return append(append([]goCallSite(nil), p.sites[d]...), p.siteNames[d.f.Name]...)
	}
	return p.sites[d]
}
