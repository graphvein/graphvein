package entry

import (
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// Which functions a run of the program may execute, and in which order
// (T104 review RG, findings A3 and A6; claim file, proof rules "A
// registration no run makes" and "Initialization order"; grammar row
// GG-21, toolchain row GT-9).
//
// A registration in a function, method or function literal that no run
// calls claims nothing (precision-safe): a declaration is run only from
// an entry point (main of package main, an init function, code outside
// the module: an exported function or method, a method a library may
// call through an interface, a function or method taken as a value
// anywhere, a call the payload does not hold) and from the calls of code
// that runs; a function literal only when it is called where it is
// written, started by a go or defer statement, or handed on (bound to a
// local that is called or used as a value, passed, stored, returned).
//
// Go initializes package variables, then runs the init functions of each
// package (imported packages first; within a package in the order the go
// command presents its files, by name, and in declaration order), then
// main. A root event in an init function serves only what was registered
// before it: a registration every entry of which runs after such an init
// is never served by it, and claims nothing when no root event may run
// after it.

// goEntryExt names the entry point "code outside the module or the
// payload" in the entries of a declaration.
const goEntryExt = "ext"

// goRuns is the run analysis of one pass, computed once per kind after
// the kind's root events are known.
type goRuns struct {
	// entries maps a declaration to the entry points that may run it.
	entries map[*goRec]map[string]bool
	// inits are the init entry points by id, mains the main ones.
	inits map[string]*goRec
	mains map[string]*goRec
	// events are the entry points that may run a root event of the kind.
	events map[string]bool
}

// entryID names an entry point declaration.
func entryID(r *goRec) string {
	return r.file + "#" + strconv.Itoa(r.index)
}

// mayRun reports a record that some run may execute (A6): its
// declaration has an entry point and, for a function literal, every
// enclosing literal is used (goPass.literalUsed).
func (p *goPass) mayRun(r *goRec) bool {
	if r == nil || goTest(r.file) {
		// A test file's own records run under go test (their claims are
		// test-scoped, P6).
		return true
	}
	runs := p.runAnalysis()
	if len(runs.entries[r.decl]) == 0 {
		return false
	}
	for x := r; x.parent != nil; x = x.parent {
		if !p.literalUsed(x) {
			return false
		}
	}
	return true
}

// runAnalysis computes the entry points of every declaration (memoized:
// it reads only the syntax, never a kind's events).
func (p *goPass) runAnalysis() *goRuns {
	if p.runs != nil {
		return p.runs
	}
	runs := &goRuns{entries: map[*goRec]map[string]bool{}, inits: map[string]*goRec{}, mains: map[string]*goRec{}}
	p.runs = runs
	var decls []*goRec
	for _, file := range append(append([]string(nil), p.order...), p.liteOrder...) {
		if goTest(file) {
			continue
		}
		for _, r := range p.records[file] {
			if r == r.decl {
				decls = append(decls, r)
			}
		}
	}
	sort.Slice(decls, func(i, j int) bool {
		if decls[i].file != decls[j].file {
			return decls[i].file < decls[j].file
		}
		return decls[i].index < decls[j].index
	})
	// Methods by name, for calls the pass does not resolve to one
	// declaration (an interface, a value of no stated type).
	methods := map[string][]*goRec{}
	for _, d := range decls {
		if d.f.Receiver != nil {
			methods[d.f.Name] = append(methods[d.f.Name], d)
		}
	}
	// The declarations a declaration's body may call, each once: every
	// entry point that reaches it walks the same ones.
	calls := map[*goRec][]*goRec{}
	callsOf := func(d *goRec) []*goRec {
		if out, ok := calls[d]; ok {
			return out
		}
		var out []*goRec
		seen := map[*goRec]bool{}
		add := func(ts []*goRec) {
			for _, t := range ts {
				if !seen[t] {
					seen[t] = true
					out = append(out, t)
				}
			}
		}
		for _, x := range p.records[d.file] {
			if x.decl != d || x != d && !p.literalChainUsed(x) {
				continue
			}
			for i := range x.f.Calls {
				c := &x.f.Calls[i]
				if x.neverBlock(c.Block) || x.flowDead(c.Span, nil) {
					continue
				}
				cl := callee(c.Call)
				// Every declaration of the name: several are in
				// files different builds select, and each runs in
				// the builds that select it (VF A2).
				if ts := p.declsOf(x.atPos(c.Block, c.Span), cl); len(ts) > 0 {
					add(ts)
					continue
				}
				if cl != nil && cl.Kind == facts.GoSelector {
					add(methods[cl.Name])
				}
			}
		}
		calls[d] = out
		return out
	}
	visit := func(id string, start *goRec) {
		work := []*goRec{start}
		for len(work) > 0 {
			d := work[len(work)-1]
			work = work[:len(work)-1]
			if runs.entries[d] == nil {
				runs.entries[d] = map[string]bool{}
			}
			if runs.entries[d][id] {
				continue
			}
			runs.entries[d][id] = true
			for _, t := range callsOf(d) {
				if !runs.entries[t][id] {
					work = append(work, t)
				}
			}
		}
	}
	for _, d := range decls {
		switch {
		case p.isInit(d):
			runs.inits[entryID(d)] = d
			visit(entryID(d), d)
		case p.isMain(d):
			runs.mains[entryID(d)] = d
			visit(entryID(d), d)
		}
	}
	for _, d := range decls {
		if p.external(d) {
			visit(goEntryExt, d)
		}
	}
	return runs
}

// literalChainUsed reports a function literal whose enclosing literals,
// and itself, are used (goPass.literalUsed).
func (p *goPass) literalChainUsed(r *goRec) bool {
	for x := r; x.parent != nil; x = x.parent {
		if !p.literalUsed(x) {
			return false
		}
	}
	return true
}

// isInit reports an init function of a non-test file.
func (p *goPass) isInit(d *goRec) bool {
	return d.parent == nil && d.f.Receiver == nil && d.f.Name == "init" && !goTest(d.file)
}

// isMain reports main of package main.
func (p *goPass) isMain(d *goRec) bool {
	return d.parent == nil && d.f.Receiver == nil && d.f.Name == "main" && p.files[d.file].Package == "main" && !goTest(d.file)
}

// external reports a declaration code outside the module or the payload
// may call: a package-level function literal (a value stored in a
// variable), an exported function of a package other than main, an
// exported method (a library may call it through an interface), a
// function or method taken as a value in a non-test file, and one called
// where the payload keeps no call (a package variable's initializer, a
// file without functions).
func (p *goPass) external(d *goRec) bool {
	name := d.f.Name
	if name == "" {
		// A package-level function literal runs when the initializer
		// that holds it runs, unless it is behind the literal that
		// decides && or || there (VF A6).
		return !p.packageLiteralNever(d)
	}
	if name == "init" || name == "_" {
		return false
	}
	exported := goExported(name)
	if d.f.Receiver != nil {
		if exported {
			return true
		}
		return p.namedElsewhere(d, "."+name, true)
	}
	if exported && p.files[d.file].Package != "main" {
		return true
	}
	return p.namedElsewhere(d, name, false)
}

// filesNaming lists the non-test Go files some build selects that use a
// name (GoFacts.Names), indexed once for the pass.
func (p *goPass) filesNaming(key string) []string {
	if p.naming == nil {
		p.naming = map[string][]string{}
		for file, f := range p.files {
			if f.Go == nil || !strings.HasSuffix(file, ".go") || goTest(file) || !goBuilt(file, f) {
				continue
			}
			for name := range f.Go.Names {
				p.naming[name] = append(p.naming[name], file)
			}
		}
	}
	return p.naming[key]
}

// namedElsewhere reports a name used as a value (GoFacts.Names) in a
// non-test Go file of the declaration's package (a method: of the module),
// or called where the payload keeps no call record: a file without
// captured functions that calls it, or a file that calls it more often
// than its function records do (a package variable's initializer).
func (p *goPass) namedElsewhere(d *goRec, key string, method bool) bool {
	module := p.moduleOf(d.file)
	dir := path.Dir(d.file)
	for _, file := range p.filesNaming(key) {
		if method {
			if p.moduleOf(file) != module {
				continue
			}
		} else if path.Dir(file) != dir {
			continue
		}
		u := p.files[file].Go.Names[key]
		if u.Values > 0 {
			return true
		}
		if u.Calls == 0 {
			continue
		}
		recs, captured := p.records[file]
		if !captured {
			return true
		}
		// Calls behind the literal that decides && or || in a package
		// variable's initializer never run (GG-116; VF A6): they count
		// as kept.
		kept := p.packageNeverCalls(file, key, method)
		for _, r := range recs {
			for i := range r.f.Calls {
				cl := callee(r.f.Calls[i].Call)
				switch {
				case cl == nil:
				case method && cl.Kind == facts.GoSelector && cl.Name == key[1:]:
					kept++
				case !method && cl.Kind == facts.GoIdentifier && cl.Name == key:
					kept++
				}
			}
		}
		if u.Calls > kept {
			return true
		}
	}
	return false
}

// literalUsed reports a function literal that its enclosing record may
// run: one called where it is written, started by a go or defer
// statement, or handed on in any way other than being bound to a local
// name that is never called and never used as a value but in blank
// assignments (`never := func() {..}; _ = never`).
func (p *goPass) literalUsed(lit *goRec) bool {
	par := lit.parent
	if par == nil {
		return true
	}
	if par.neverBlock(lit.f.Block) || par.neverAt(lit.f.Span) {
		// Written behind the literal that decides && or || (GG-116):
		// neither called nor handed on, also when called where it is
		// written (VF A5).
		return false
	}
	if lit.calledAtOnce() || par.asyncBlock(lit.f.Block) != "" {
		return true
	}
	name := ""
	for _, b := range par.f.Bindings {
		for i, v := range b.Values {
			if v.Kind != facts.GoFuncLit || v.Func != lit.index+1 {
				continue
			}
			if b.Kind != facts.GoBindDefine && b.Kind != facts.GoBindVar || len(b.Values) != len(b.Names) {
				return true
			}
			name = b.Names[i]
		}
	}
	if name == "" || name == "_" {
		// Passed, stored, returned or in a composite: handed on.
		return true
	}
	u, ok := p.files[lit.file].Go.Names[name]
	if !ok {
		return false
	}
	if u.Calls > 0 {
		return true
	}
	// Every value use must be a blank assignment of the name.
	blank := 0
	for _, r := range p.records[lit.file] {
		for _, b := range r.f.Bindings {
			for i, v := range b.Values {
				if v.Kind == facts.GoIdentifier && v.Name == name && i < len(b.Names) && b.Names[i] == "_" && len(b.Names) == len(b.Values) {
					blank++
				}
			}
		}
	}
	return u.Values > blank
}

// initOrder places a registration of kind by Go's initialization order
// (A3): goOrderNone when it is not after an init function's root event
// on every entry, goOrderDead when it is and no root event may run after
// it (no run serves it), goOrderConditional when a later root event may
// serve it (the init's serving run lacks it).
func (p *goPass) initOrder(kind string, r *goRec) int {
	if r == nil {
		return goOrderNone
	}
	runs := p.runAnalysis()
	events := p.eventEntries(kind)
	entries := runs.entries[r.decl]
	if len(entries) == 0 || entries[goEntryExt] {
		return goOrderNone
	}
	for e := range entries {
		preceded := false
		for id := range runs.inits {
			if events[id] && p.precedes(id, e) {
				preceded = true
				break
			}
		}
		if !preceded {
			return goOrderNone
		}
	}
	for e := range events {
		later := false
		for x := range entries {
			// Only a root event of a program that runs the entry may
			// serve it: the initialization order is per program (the
			// main package and its imports), never module-wide (VF A8).
			if p.sameProgram(e, x) && !p.precedes(e, x) {
				later = true
				break
			}
		}
		if later {
			return goOrderConditional
		}
	}
	return goOrderDead
}

// programsOf lists the main packages (by directory) whose programs run
// an entry point: a main function's own package; for an init function,
// every main package of the module whose import closure holds its
// package. nil means not known (code outside the module, or a package no
// main package of the module imports: a program outside may import it).
func (p *goPass) programsOf(e string) map[string]bool {
	runs := p.runAnalysis()
	if m, ok := runs.mains[e]; ok {
		return map[string]bool{path.Dir(m.file): true}
	}
	i, ok := runs.inits[e]
	if !ok {
		return nil
	}
	dir := path.Dir(i.file)
	out := map[string]bool{}
	for _, m := range runs.mains {
		if mdir := path.Dir(m.file); p.closure(mdir)[dir] {
			out[mdir] = true
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// sameProgram reports two entry points one program may run both of (or
// may, when either's programs are not known).
func (p *goPass) sameProgram(a, b string) bool {
	pa, pb := p.programsOf(a), p.programsOf(b)
	if pa == nil || pb == nil {
		return true
	}
	for d := range pa {
		if pb[d] {
			return true
		}
	}
	return false
}

// Placements by initialization order (goPass.initOrder).
const (
	goOrderNone = iota
	goOrderConditional
	goOrderDead
)

// eventEntries are the entry points that may run a serving root event of
// kind (memoized per kind once the events are known).
func (p *goPass) eventEntries(kind string) map[string]bool {
	if out, ok := p.eventEntryMemo[kind]; ok {
		return out
	}
	runs := p.runAnalysis()
	out := map[string]bool{}
	for d, ids := range runs.entries {
		if !p.servesEvent(kind, d) {
			continue
		}
		for id := range ids {
			out[id] = true
		}
	}
	p.eventEntryMemo[kind] = out
	return out
}

// servesEvent reports a declaration that holds a root event of kind that
// serves (in itself or in its used function literals).
func (p *goPass) servesEvent(kind string, d *goRec) bool {
	for _, x := range p.records[d.file] {
		if x.decl != d {
			continue
		}
		if kind == "cobra" {
			if p.cobraServing[x] {
				return true
			}
		} else if len(p.mcpEvents[x]) > 0 {
			return true
		}
	}
	return false
}

// precedes reports an init entry point that runs before another entry
// point on every run: before main of a program whose import closure
// holds its package, and before an init of a package that imports its
// package (transitively), or of its own package written later (the files
// without cgo by name, then the cgo files by name, then declaration
// order).
func (p *goPass) precedes(initID, e string) bool {
	runs := p.runAnalysis()
	i, ok := runs.inits[initID]
	if !ok || initID == e {
		return false
	}
	idir := path.Dir(i.file)
	if m, ok := runs.mains[e]; ok {
		return p.closure(path.Dir(m.file))[idir]
	}
	o, ok := runs.inits[e]
	if !ok {
		return false
	}
	odir := path.Dir(o.file)
	if odir == idir {
		// The go command presents a package's files to the compiler
		// as its GoFiles, then its CgoFiles (the files importing "C",
		// built only with cgo), each sorted by name (T104 second review
		// RG2, A2; toolchain row GT-9).
		ic, oc := goImportsC(p.files[i.file].Imports), goImportsC(p.files[o.file].Imports)
		if ic != oc {
			return oc
		}
		if path.Base(i.file) != path.Base(o.file) {
			return path.Base(i.file) < path.Base(o.file)
		}
		return i.index < o.index
	}
	return p.closure(odir)[idir]
}

// goWalkLazy visits an expression of a package-level initializer, the
// payload's only record of it, with whether each part is behind the
// literal that decides && or || (Go specification, "Logical operators":
// the right operand is evaluated conditionally; GG-116): never is true
// there, and nothing in it runs.
func goWalkLazy(e *facts.GoExpr, never bool, visit func(*facts.GoExpr, bool)) {
	if e == nil {
		return
	}
	visit(e, never)
	if e.Kind == facts.GoBinary && (e.Value == "&&" || e.Value == "||") {
		goWalkLazy(e.Left, never, visit)
		goWalkLazy(e.Right, never || goDecidesExpr(e.Left, e.Value), visit)
		return
	}
	goWalkLazy(e.Callee, never, visit)
	goWalkLazy(e.Object, never, visit)
	goWalkLazy(e.Type, never, visit)
	goWalkLazy(e.Left, never, visit)
	goWalkLazy(e.Right, never, visit)
	for i := range e.Args {
		goWalkLazy(&e.Args[i], never, visit)
	}
	for i := range e.Elements {
		goWalkLazy(e.Elements[i].Key, never, visit)
		goWalkLazy(&e.Elements[i].Value, never, visit)
	}
}

// goDecidesExpr reports a left operand of && (the literal false) or ||
// (the literal true) that decides the result: the capture's rule
// (golang.decides) on the reduced expression (parentheses are reduced
// away).
func goDecidesExpr(left *facts.GoExpr, op string) bool {
	return left != nil && left.Kind == facts.GoBoolean && (op == "&&" && left.Value == "false" || op == "||" && left.Value == "true")
}

// packageNeverCalls counts the calls of a name (a function, or ".M" a
// method) in the package-level var initializers of a file that are behind
// a deciding literal (VF A6).
func (p *goPass) packageNeverCalls(file, key string, method bool) int {
	g := p.files[file].Go
	if g == nil || g.Entry == nil || p.boolShadowed(file, nil) {
		// Where true or false may be shadowed, no literal decides (GF9).
		return 0
	}
	n := 0
	for i := range g.Entry.Vars {
		for j := range g.Entry.Vars[i].Values {
			goWalkLazy(&g.Entry.Vars[i].Values[j], false, func(e *facts.GoExpr, never bool) {
				if !never || e.Kind != facts.GoCall || e.Callee == nil {
					return
				}
				cl := e.Callee
				switch {
				case method && cl.Kind == facts.GoSelector && cl.Name == key[1:]:
					n++
				case !method && cl.Kind == facts.GoIdentifier && cl.Name == key:
					n++
				}
			})
		}
	}
	return n
}

// packageLiteralNever reports a package-level function literal written
// behind a deciding literal in a package variable's initializer: it never
// runs (VF A6).
func (p *goPass) packageLiteralNever(d *goRec) bool {
	g := p.files[d.file].Go
	if g == nil || g.Entry == nil || p.boolShadowed(d.file, nil) {
		return false
	}
	found := false
	for i := range g.Entry.Vars {
		for j := range g.Entry.Vars[i].Values {
			goWalkLazy(&g.Entry.Vars[i].Values[j], false, func(e *facts.GoExpr, never bool) {
				if never && e.Kind == facts.GoFuncLit && e.Func == d.index+1 {
					found = true
				}
			})
		}
	}
	return found
}
