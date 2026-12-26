package entry

import (
	"fmt"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file closes the world of a program (every occurrence of a binding
// that held a library object must be one the evaluator read: rows ECM-U2,
// EYA-U2, EMT-U3) and emits its commands and tools through the builder,
// splitting each claim into the parts the audited forms prove (fact) and
// the parts that rest on assumptions (inferred, EA-2, EA-3, EA-5, EA-6).

// closedWorld marks the objects whose bindings occur where the evaluator
// did not read them.
func (p *tsPass) closedWorld() {
	g := p.prog
	// Import bindings of evaluated modules: their current values.
	for _, file := range tsSortedKeys(g.mods) {
		m := g.mods[file]
		for _, s := range m.env.slots {
			if s.imp != nil {
				p.track(s, p.readImport(s.imp))
			}
		}
	}
	// Files of the program that were not evaluated (loaded later) and
	// import an object. An evaluated file, lite or full, keeps the
	// occurrences of its names (payload version 3): the slots below check
	// them.
	for _, file := range tsSortedKeys(g.files) {
		f := p.files[file]
		if m := g.mods[file]; m != nil && m.state == 2 {
			continue
		}
		for _, rec := range f.e.Modules {
			kind, target := p.resolveSpec(file, rec.Source)
			if kind == tsModLibrary {
				// It may use the library's program singletons.
				for _, o := range g.programs {
					if tsLibOf(tsLibKey(target)) == o.lib || o.lib == tsExtra || tsLibOf(tsLibKey(target)) == tsExtra {
						p.opaque(o, "used by a module the program loads later")
					}
				}
				continue
			}
			if kind != tsModRepo {
				continue
			}
			if tm := g.mods[target]; tm != nil {
				// The names it imports (every export for a namespace, a
				// re-export of all, a require or an import()).
				named := (rec.Kind == facts.TSModImport || rec.Kind == facts.TSModExportFrom) && rec.Namespace == "" && !rec.Star
				if !named {
					p.escapeModule(tm)
					continue
				}
				for _, n := range rec.Names {
					p.escape(p.exportOf(tm, n.Name, 0), "imported by code whose occurrences are not captured")
				}
			}
		}
	}
	// Grammar refusals in the program's files (TSG-43, TSG-193, TSG-196,
	// TSG-197, TSG-237, kinds outside the audit, a failed capture).
	for _, file := range tsSortedKeys(g.files) {
		f := p.files[file]
		for _, r := range f.e.Refusals {
			switch r.Row {
			case "TSG-196", "TSG-197":
				g.ea1 = true
			case "TSG-43":
				g.decorated = true
			case "TSG-223", "TSG-224":
				// Object literal keys: read per literal (tsObjLit.bad).
			default:
				p.unreadFile(f, "a form the grammar audit refuses ("+r.Row+")")
			}
		}
		if f.e.Rejected {
			p.unreadFile(f, "a file with a syntax error")
		}
	}
	if g.loadsHole && !g.loadsUnknown {
		for _, file := range tsSortedKeys(g.mods) {
			m := g.mods[file]
			for name := range m.exports {
				p.holeReach(p.exportOf(m, name, 0))
			}
			if m.defaultV != nil {
				p.holeReach(*m.defaultV)
			}
			if m.cjs != nil {
				p.holeReach(*m.cjs)
			}
			for _, v := range m.cjsProps {
				p.holeReach(v)
			}
		}
	}
	if g.loadsUnknown {
		for _, file := range tsSortedKeys(g.mods) {
			p.escapeModule(g.mods[file])
		}
	}
	if !g.argvWritten && p.argvEscapes() {
		p.argvWrite("argvEscapes")
	}
	for _, s := range g.slots {
		if p.slotUnaccounted(s) {
			for o := range s.held {
				p.opaque(o, "the binding "+s.name+" occurs where no row reads it")
			}
			if s.val.k == vFunc {
				p.escapeFunc(s.val.fn, "a function using an object occurs where no row reads it")
			}
		}
	}
}

// holeReach marks what an export may hand a module the pass cannot read
// (GTS-39): the objects it holds, and those a function it holds read,
// are kept under EA-5 (opaque in the fact tier).
func (p *tsPass) holeReach(v tsVal) {
	objs := p.objsOf(v)
	if v.k == vFunc {
		for k, read := range p.prog.recObjs {
			if k.file == v.fn.f.path && (k.rec == v.fn.rec || v.fn.f.inside(k.rec, v.fn.rec)) {
				for o := range read {
					objs = append(objs, o)
				}
			}
		}
	}
	for _, o := range objs {
		if !o.opaque {
			o.ea5 = true
		}
	}
}

// unreadFile handles a file of the program whose code is not read
// reliably (a syntax error, `with`, a kind outside the grammar audit, a
// failed capture): the objects created in it, those it exports and those
// it imports are unread.
func (p *tsPass) unreadFile(f *tsFile, why string) {
	g := p.prog
	for _, o := range g.objs {
		if o.site.f == f || o.file == f.path {
			p.opaque(o, why)
		}
	}
	if m := g.mods[f.path]; m != nil {
		p.escapeModule(m)
	}
	for _, rec := range f.e.Modules {
		if kind, target := p.resolveSpec(f.path, rec.Source); kind == tsModRepo {
			if tm := g.mods[target]; tm != nil {
				p.escapeModule(tm)
			}
		} else if kind == tsModLibrary {
			for _, o := range g.programs {
				p.opaque(o, why)
			}
		}
	}
}

// escapeModule marks the objects a module exports as unread.
func (p *tsPass) escapeModule(m *tsMod) {
	for name := range m.exports {
		p.escape(p.exportOf(m, name, 0), "exported to code the pass does not read")
	}
	if m.defaultV != nil {
		p.escape(*m.defaultV, "exported to code the pass does not read")
	}
	if m.cjs != nil {
		p.escape(*m.cjs, "exported to code the pass does not read")
	}
	for _, v := range m.cjsProps {
		p.escape(v, "exported to code the pass does not read")
	}
}

// slotUnaccounted reports an occurrence of the slot's name that resolves
// to it and that the evaluator did not read in a modelled way.
func (p *tsPass) slotUnaccounted(s *tsSlot) bool {
	f := s.f
	if f == nil {
		return false
	}
	uses := map[tsConsKey]int{}
	for r := range f.e.Funcs {
		rec := &f.e.Funcs[r]
		for _, u := range rec.Uses {
			if u.Name != s.name {
				continue
			}
			rr, scope, ok := f.resolveName(r, u.Block, u.Name)
			if !ok || rr != s.rec || scope != s.scope {
				continue
			}
			if u.Ctx == facts.TSCtxCompare || u.Ctx == facts.TSCtxTypeof {
				continue
			}
			never, _, _, _, _ := p.blockState(f, r, u.Block)
			if never || f.flowDead(r, u.Span) || p.deadRecord(f, r) || p.cutAway(f, r, u.Block, u.Span) {
				continue
			}
			if !p.prog.evaluated[tsRecKey{f.path, r}] {
				if p.postRecord(f, r) {
					// A handler runs after the root event: what it does to a
					// command no longer changes the dispatch that ran it,
					// unless it registers or parses again (a read member).
					again := false
					for o := range s.held {
						if o.kind == tsKServer {
							o.runtimeUnknown = true
						}
						if u.Ctx == facts.TSCtxCallee && len(u.Path) > 0 && (o.kind == tsKCmd || o.kind == tsKYargs) {
							if e, ok := o.member(u.Path[0]); ok && e.Class == "read" {
								again = true
							}
						}
					}
					if !again {
						continue
					}
					return true
				}
				if p.harmlessUse(s, u) {
					continue
				}
				return true
			}
			role := ""
			switch u.Ctx {
			case facts.TSCtxCallee:
				role = "callee"
			case facts.TSCtxArg:
				// An argument that reads a property of the binding
				// (`main(program.args[0])`) is a member read: the evaluator
				// reads it as one (objMember decides what the member does).
				role = "arg"
				if len(u.Path) > 0 {
					role = "member"
				}
			case facts.TSCtxRead, facts.TSCtxSpread:
				role = "read"
				if len(u.Path) > 0 {
					role = "member"
				}
			case facts.TSCtxShorthand:
				role = "shorthand"
			case facts.TSCtxTarget:
				role = "target"
			default:
				return true
			}
			owner := p.useOwner(f, r, u.Span)
			if owner < 0 {
				if p.harmlessUse(s, u) {
					continue
				}
				return true
			}
			uses[tsConsKey{f.path, r, owner, u.Name, role}]++
		}
	}
	for k, n := range uses {
		if p.prog.consumed[k] < n {
			return true
		}
	}
	return false
}

// harmlessUse reports a call of a method the API audit classes no-effect
// that returns no library object: it changes nothing the rows read,
// wherever and whenever it runs.
func (p *tsPass) harmlessUse(s *tsSlot, u facts.TSEntryUse) bool {
	if u.Ctx != facts.TSCtxCallee || len(u.Path) != 1 || len(s.held) == 0 {
		return false
	}
	for o := range s.held {
		e, ok := o.member(u.Path[0])
		if !ok || e.Class != "no-effect" || e.This || o.kind == tsKYargs {
			return false
		}
	}
	return true
}

// useOwner returns the smallest expression owner of a record holding a
// span, or -1.
func (p *tsPass) useOwner(f *tsFile, rec int, s facts.TSSpan) int {
	f.prepare()
	for i, o := range f.owners[rec] {
		if tsSpanWithin(s, o.span) {
			return i
		}
	}
	return -1
}

// postRecord reports a record that runs only as a handler after the root
// event (or inside one).
func (p *tsPass) postRecord(f *tsFile, r int) bool {
	for x := r; x > 0; x = f.e.Funcs[x].Parent - 1 {
		if p.prog.post[tsRecKey{f.path, x}] {
			return true
		}
	}
	return false
}

// deadRecord reports a function no run calls: a declaration whose name
// occurs nowhere in its file and is not exported, an expression statement
// of its own, or a record inside such a one (TS-C dead).
func (p *tsPass) deadRecord(f *tsFile, r int) bool {
	for x := r; x > 0; x = f.e.Funcs[x].Parent - 1 {
		fn := &f.e.Funcs[x]
		switch fn.Use {
		case facts.TSUseDiscarded:
			return true
		case facts.TSUseDeclared:
			if fn.Name == "" || fn.Kind == facts.TSFuncMethod {
				continue
			}
			if !p.nameUsed(f, fn.Name, fn.Parent-1, fn.Block) {
				return true
			}
		}
	}
	return false
}

// nameUsed reports an occurrence or export of a declared name.
func (p *tsPass) nameUsed(f *tsFile, name string, declRec, declBlock int) bool {
	dr, ds, ok := f.resolveName(declRec, declBlock, name)
	if !ok {
		return true
	}
	for _, m := range f.e.Modules {
		for _, n := range m.Names {
			if n.Local == name || n.Name == name && n.Local == "" {
				return true
			}
		}
		if m.Value != nil && tsMentions(m.Value, name) {
			return true
		}
	}
	for r := range f.e.Funcs {
		for _, u := range f.e.Funcs[r].Uses {
			if u.Name != name {
				continue
			}
			if rr, ss, ok := f.resolveName(r, u.Block, name); ok && rr == dr && ss == ds {
				return true
			}
		}
	}
	return false
}

func tsMentions(e *facts.TSExpr, name string) bool {
	if e == nil {
		return false
	}
	if e.Kind == facts.TSIdent && e.Name == name {
		return true
	}
	if tsMentions(e.Object, name) || tsMentions(e.Index, name) {
		return true
	}
	for i := range e.Args {
		if tsMentions(&e.Args[i], name) {
			return true
		}
	}
	return false
}

func tsSortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// --- emission ---

// tsClaim collects the assumptions a record's parts rest on.
type tsClaim struct {
	assumes map[string]bool
}

// inference returns the inference of a record of family resting on the
// assumptions, or false when a set is not admitted.
//
// Without a TypeScript fact tier (TypeScriptFactTier, off as shipped)
// every record also rests on EA-3 and EA-7 (TypeScriptStanding): what the
// fact tier would claim is inferred with the same content.
func (p *tsPass) inference(family string, assumes map[string]bool, versionRead string) (Inference, bool) {
	if !TypeScriptFactTier() {
		all := make(map[string]bool, len(assumes)+len(TypeScriptStanding))
		for k := range assumes {
			all[k] = true
		}
		for _, id := range TypeScriptStanding {
			all[id] = true
		}
		assumes = all
	}
	if len(assumes) == 0 {
		return Inference{}, true
	}
	var ids []string
	for id := range assumes {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	band, ok := p.b.admitted(TypeScriptInferred, family, ids...)
	if !ok {
		return Inference{}, false
	}
	in := Inference{Assumes: ids, Confidence: band.confidence, Evidence: band.evidence, Adjudicated: band.adjudicated}
	if assumes["EA-2"] {
		in.VersionRead = versionRead
	}
	return in, true
}

// admits reports whether the family's records may rest on the sets (in
// addition to those already assumed).
func (p *tsPass) admits(family string, have map[string]bool, sets ...string) bool {
	all := map[string]bool{}
	for k := range have {
		all[k] = true
	}
	for _, s := range sets {
		all[s] = true
	}
	var ids []string
	for id := range all {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	if len(ids) == 0 {
		return true
	}
	_, ok := p.b.admitted(TypeScriptInferred, family, ids...)
	return ok
}

// tsTrace, when set, receives a line per library object of each program
// at emission (tests only).
var tsTrace func(line string)

// emit emits the program's commands and tools.
func (p *tsPass) emit() {
	g := p.prog
	if tsTrace != nil {
		tsTrace(fmt.Sprintf("%s end: steps=%d dead=%v ended=%v unknownSeen=%v deferred=%d", g.entry, g.steps, g.dead, g.ended, g.unknownSeen, len(g.deferred)))
		for _, o := range g.objs {
			tsTrace(g.entry + " " + o.kind + " " + o.name + " opaque=" + map[bool]string{true: "yes", false: "no"}[o.opaque] + " " + o.why +
				" root=" + map[bool]string{true: "yes", false: "no"}[o.root != nil] + " ver=" + o.ver.Status + " " + o.ver.Why)
		}
		for _, e := range g.errors {
			tsTrace(g.entry + " error " + e.msg)
		}
	}
	if use := p.builtinsTouched(); use.refuse != "" {
		// A built-in prototype, constructor or well-known symbol the
		// program may change (startup shapes, closed list 3b, row
		// TSS-B): nothing the library reads is proven, in either tier.
		if tsTrace != nil {
			tsTrace("builtins: " + use.refuse)
		}
		p.b.Tag("TSS-B")
		return
	} else {
		if len(use.ea1) > 0 {
			// A new key on the prototype of a built-in no library object
			// inherits through (row TSS-B1): every claim of the program
			// rests on EA-1 (the program does not change its commands,
			// tools or the library's objects through reflection), the
			// stores cited.
			if tsTrace != nil {
				tsTrace("builtins EA-1: " + strings.Join(use.ea1, ", "))
			}
			p.b.Tag("TSS-B1")
			g.ea1 = true
		}
		if len(use.protoSets) > 0 {
			// setPrototypeOf on a value proven no prototype (row TSS-B2):
			// EA-1 as well, the calls cited.
			if tsTrace != nil {
				tsTrace("builtins EA-1 setPrototypeOf: " + strings.Join(use.protoSets, ", "))
			}
			p.b.Tag("TSS-B2")
			g.ea1 = true
		}
		if len(use.unknown) > 0 {
			// setPrototypeOf, a `__proto__` store or a write to a
			// prototype on a value the pass cannot identify (row TSS-B3):
			// EA-1, the sites cited.
			if tsTrace != nil {
				tsTrace("builtins EA-1 unidentified: " + strings.Join(use.unknown, ", "))
			}
			p.b.Tag("TSS-B3")
			g.ea1 = true
		}
		if len(use.handed) > 0 {
			// A built-in constructor handed to a call of a package the pass
			// does not follow (row TSS-B4): EA-1 and EA-5, the calls cited.
			if tsTrace != nil {
				tsTrace("builtins EA-1 EA-5 handed: " + strings.Join(use.handed, ", "))
			}
			p.b.Tag("TSS-B4")
			g.ea1 = true
			g.ea5 = true
		}
	}
	if why, ok := p.argvUnlisted(); ok {
		// A reference to the arguments outside the listed forms (closed
		// list 3a): dispatch and handlers unproven in both tiers.
		p.argvWrite("TSS argv: " + why)
	}
	if p.orderUnproven() {
		// The output the program runs may evaluate its imports in another
		// order than the one the pass read (GTS-51): not claimed.
		p.b.Tag("GTS-51")
		return
	}
	errored := map[*tsObj]bool{}
	for _, e := range g.errors {
		root := e.obj
		for root != nil && root.parent != nil {
			root = root.parent
		}
		if root != nil && root.kind == tsKHandle {
			root = nil
		}
		errored[root] = true
		p.b.Diagnose(e.file, "error", CodeRegistrationError, "the program throws at startup: "+e.msg)
	}
	for _, o := range g.objs {
		if o.root == nil || o.parent != nil {
			continue
		}
		if len(g.errors) > 0 && (errored[o] || errored[nil] || o.kind == tsKServer) {
			// A startup throw ends the program before it serves.
			continue
		}
		switch o.kind {
		case tsKCmd, tsKYargs:
			if p.endsInJobs(o.root, false) {
				continue
			}
			p.emitProgram(o)
		case tsKServer:
			if p.endsBeforeServing(o) || p.endsInJobs(o.root, true) {
				continue
			}
			p.emitServer(o)
		}
	}
}

// tsCmdState is what a command inherits from the path above it.
type tsCmdState struct {
	path        []string
	cond        bool
	ea5c        bool
	ea5         bool
	hooked      bool
	dispatch    bool // dispatch below is uncertain (an unread sibling, a default)
	self        bool // this command's own dispatch is uncertain (a duplicate)
	checkUnk    bool
	condFail    bool
	shape       bool
	argsBad     bool
	parentIdent string
	program     string
	versionRead string
	assumes     map[string]bool
	rootIdx     int
}

// emitProgram emits one commander or yargs program (ECM-K2, EYA-K1).
func (p *tsPass) emitProgram(root *tsObj) {
	g := p.prog
	family := tsFamily(root.lib)
	if root.ver.Status == tsVerUnknown {
		p.b.Tag(map[bool]string{true: "ECM-K2", false: "EYA-K1"}[root.kind == tsKCmd])
		return
	}
	if root.opaque || root.ea5 && !p.admits(family, nil, "EA-5") {
		p.b.Tag(map[bool]string{true: "ECM-U2", false: "EYA-U2"}[root.kind == tsKCmd])
		return
	}
	st := tsCmdState{assumes: map[string]bool{}, versionRead: root.lib + "@" + root.ver.Read, rootIdx: p.objIndex(root)}
	if g.ea1 {
		if !p.admits(family, nil, "EA-1") {
			return
		}
		st.assumes["EA-1"] = true
	}
	if g.ea7 {
		// The program runs as its source reads (EA-7): its bin runs output
		// of a build step the rows do not read, or a way of starting it
		// they do not read may change its order or format (closed lists
		// 3d, 3e).
		if !p.admits(family, st.assumes, "EA-7") {
			return
		}
		st.assumes["EA-7"] = true
	}
	if root.lib == tsExtra {
		st.versionRead = tsCommander + "@" + root.ver.Read
	}
	if root.ver.Status == tsVerLine {
		if !p.admits(family, nil, "EA-2") {
			return
		}
		st.assumes["EA-2"] = true
	}
	if root.ea5 {
		st.assumes["EA-5"] = true
	}
	if g.ea5 {
		// A built-in handed to a call the pass does not follow (row
		// TSS-B4): the call does not change it (EA-5).
		if !p.admits(family, st.assumes, "EA-5") {
			return
		}
		st.assumes["EA-5"] = true
	}
	st.cond = root.root.cond
	st.ea5c = root.root.ea5c || g.decorated
	st.argsBad = !root.root.argsOK || g.argvWritten
	st.checkUnk = p.anyCheckUnknown(root, false, map[*tsObj]bool{})
	st.shape = root.root.shape
	st.condFail = p.anyCheckUnknown(root, true, map[*tsObj]bool{})
	if root.kind == tsKCmd {
		if root.nameKnown && root.name != "" {
			st.program = root.name
		}
	} else if root.scriptName != "" {
		st.program = root.scriptName
	}
	if st.program == "" {
		st.program = p.binName(g.entry)
	}
	site := root.site
	if site.f == nil || site.hash == "" {
		site = root.root.site
	}
	before := root.root.time
	p.tree = newCommandTree(func(x *tsObj) []*tsObj {
		var out []*tsObj
		for _, k := range p.children(x, before) {
			if c := k.reg.child; !c.opaque && c.nameKnown {
				out = append(out, c)
			}
		}
		return out
	})
	p.emitCommand(root, nil, site, st, before)
	if text := p.tree.notice(st.program); text != "" && site.f != nil {
		p.b.Diagnose(site.f.path, "warning", CodeChildUnproven, text)
	}
}

// anyCheckUnknown reports a startup check of the program the pass could
// not decide (EA-3), or with decided one it proved to throw on a path
// some runs take (condFail).
func (p *tsPass) anyCheckUnknown(o *tsObj, decided bool, seen map[*tsObj]bool) bool {
	if !decided && o.checkUnknown || decided && o.condFail {
		return true
	}
	if seen[o] {
		return false
	}
	seen[o] = true
	goStep()
	for _, r := range o.regs {
		if p.anyCheckUnknown(r.child, decided, seen) {
			return true
		}
	}
	return false
}

// emitCommand emits one command and its children.
func (p *tsPass) emitCommand(o *tsObj, reg *tsReg, site tsSite, st tsCmdState, before int) {
	p.tree.visit(o, func() { p.listCommand(o, reg, site, st, before) })
}

func (p *tsPass) listCommand(o *tsObj, reg *tsReg, site tsSite, st tsCmdState, before int) {
	family := tsFamily(o.lib)
	commander := o.kind == tsKCmd
	assumes := map[string]bool{}
	for k := range st.assumes {
		assumes[k] = true
	}
	cond := st.cond
	ea5c := st.ea5c
	if reg != nil {
		cond = cond || reg.cond
		ea5c = ea5c || reg.ea5c
	}
	if o.ea5 {
		if !p.admits(family, assumes, "EA-5") {
			return
		}
		assumes["EA-5"] = true
	}
	conditional := cond
	if !cond && ea5c {
		if p.admits(family, assumes, "EA-5") {
			assumes["EA-5"] = true
		} else {
			conditional = true
		}
	}
	if st.shape && !st.checkUnk {
		// A step outside the closed list of startup forms ran before the
		// root event (rows TSS-*): it may throw or end the program before
		// the parse, so the command's existence rests on EA-3 (fact tier:
		// not claimed).
		p.b.Tag("TSS-U")
		if !p.admits(family, assumes, "EA-3") {
			return
		}
		assumes["EA-3"] = true
	}
	if st.checkUnk {
		// A startup check of the program the pass could not decide may
		// throw at a registration or the parse: the program may end before
		// it serves, so the command's existence rests on EA-3 (fact tier:
		// not claimed), as an MCP server's tools do (review RT A10; Go
		// precedent GF2; unit TF3).
		if !p.admits(family, assumes, "EA-3") {
			return
		}
		assumes["EA-3"] = true
	}
	// The handler: what runs when the command's path is given (dispatch,
	// EA-6), only when nothing above makes dispatch uncertain.
	handler, hasHandler := p.commandHandler(o, before)
	extra := map[string]any{}
	runnable := false
	hooked := st.hooked || o.hooked
	uncertain := st.dispatch || st.self || hooked || o.childUnknown || o.hasDefault || o.defaultUnknown || st.argsBad
	if !commander && (o.helpUnknown || o.completionUnknown) {
		uncertain = true
	}
	if hasHandler && !uncertain {
		need := []string{"EA-6"}
		if st.condFail && !st.checkUnk {
			need = append(need, "EA-3")
		}
		if p.admits(family, assumes, need...) {
			for _, n := range need {
				assumes[n] = true
			}
			runnable = handler.Kind != HandlerNone
		} else {
			handler = Handler{Kind: HandlerUnproven}
			extra["runnable_unknown"] = true
		}
	} else {
		handler = Handler{Kind: HandlerUnproven}
		extra["runnable_unknown"] = true
	}
	if o.aliasesUnknown {
		extra["aliases_unknown"] = true
	}
	if o.hiddenUnknown {
		extra["hidden_unknown"] = true
	}
	if o.deprecatedUnknown {
		extra["deprecated_unknown"] = true
	}
	extra["program_file"] = p.prog.entry
	p.tagCommand(o, reg, conditional, handler)
	in, ok := p.inference(family, assumes, st.versionRead)
	if !ok {
		return
	}
	framework := "commander"
	row := "ECM-K2"
	if !commander {
		framework, row = "yargs", "EYA-K1"
	}
	if reg != nil {
		row = reg.row
	}
	if site.f == nil {
		return
	}
	dup := fmtKey(site.f.path, site.span, strings.Join(st.path, "\x00"))
	if p.prog.emitted[dup] {
		return
	}
	p.prog.emitted[dup] = true
	owner, ownerName := site.f.owner(site.span)
	hash := site.hash
	if hash == "" {
		hash = "sha256:" + strings.Repeat("0", 64)
	}
	var aliases []string
	if !o.aliasesUnknown {
		aliases = o.aliases
	}
	id := p.b.Command(Command{
		Site:      Site{File: site.f.path, Owner: owner, OwnerName: ownerName, Span: site.span.Contract(), Hash: hash},
		Inference: in, Row: row, Path: st.path, Framework: framework, Program: st.program, Aliases: aliases,
		Hidden: o.hidden && !o.hiddenUnknown, Deprecated: o.deprecated, Conditional: conditional, Runnable: runnable, Handler: handler,
		VersionBasis: map[bool]string{true: BasisManifestRange, false: ""}[o.ver.Status != tsVerUnknown], Extra: extra,
	})
	if id == "" {
		return
	}
	p.tree.add()
	if runnable && (handler.Kind == HandlerFunction || handler.Kind == HandlerInline) && p.prog.serves && p.prog.dispatch == nil {
		// Its handler may start an MCP server (EMT-K4): a later run
		// evaluates it.
		d := &tsDispatch{rootIdx: st.rootIdx, path: append([]string(nil), st.path...), id: id, assumes: map[string]bool{}, versionRead: in.VersionRead}
		for _, a := range in.Assumes {
			d.assumes[a] = true
		}
		p.prog.dispatches = append(p.prog.dispatches, d)
	}
	if st.parentIdent != "" && reg != nil {
		p.b.Subcommand(st.parentIdent, id, reg.site.f.path, reg.site.span.Contract())
	}
	// Children, in registration order, as dispatch sees them before the
	// root event.
	kids := p.children(o, before)
	sub := st
	sub.parentIdent = id
	sub.cond = cond
	sub.ea5c = ea5c
	sub.hooked = hooked
	sub.assumes = st.assumes
	sub.dispatch = st.dispatch || o.childUnknown || st.argsBad
	sub.self = false
	for _, k := range kids {
		c := k.reg.child
		if c.opaque || !c.nameKnown {
			continue
		}
		cst := sub
		cst.path = append(append([]string(nil), st.path...), c.name)
		cst.dispatch = sub.dispatch || k.dup
		cst.self = k.dup
		csite := k.reg.site
		if k.reg.row == "ECM-R3" && c.site.f != nil && c.site.hash != "" {
			csite = c.site
		}
		p.emitCommand(c, k.reg, csite, cst, before)
	}
}

// tagCommand reports the rows a command's claim ran through.
func (p *tsPass) tagCommand(o *tsObj, reg *tsReg, conditional bool, h Handler) {
	commander := o.kind == tsKCmd
	pick := func(c, y string) string {
		if commander {
			return c
		}
		return y
	}
	if conditional {
		p.b.Tag(pick("ECM-C1", "EYA-C2"))
	}
	if o.site.rec > 0 {
		p.b.Tag(pick("ECM-K3", "EYA-C2"))
	}
	if !commander && o.module {
		p.b.Tag("EYA-K2")
	}
	switch h.Kind {
	case HandlerFunction:
		p.b.Tag(pick("ECM-H1", "EYA-H1"))
	case HandlerInline:
		p.b.Tag(pick("ECM-H2", "EYA-H1"))
	}
	if commander && (o.hooked || o.executable) {
		p.b.Tag(map[bool]string{true: "ECM-U3", false: "ECM-R2"}[o.hooked])
	}
}

// tsKid is a child as dispatch sees it.
type tsKid struct {
	reg         *tsReg
	shadowAlias bool
	dup         bool
}

// children returns the children registered before the root event that
// dispatch can reach: commander's first registration of a word wins
// (ECM-P1, 8.x-11.x; 12.x throws at registration), yargs' last
// registration of a name wins and a name beats an alias (EYA-P1, EYA-P2);
// a yargs command named like the help option or the completion command
// never runs (EYA-R5, EYA-R6).
func (p *tsPass) children(o *tsObj, before int) []tsKid {
	var regs []*tsReg
	for _, r := range o.regs {
		if r.time < before {
			regs = append(regs, r)
		}
	}
	var out []tsKid
	if o.kind == tsKCmd {
		taken := map[string]*tsReg{}
		for _, r := range regs {
			c := r.child
			if !c.nameKnown {
				continue
			}
			k := tsKid{reg: r}
			if prev, ok := taken[c.name]; ok {
				if prev.cond || r.cond {
					k.dup = true
				} else {
					p.b.Tag("ECM-P1")
					continue
				}
			}
			for _, a := range c.aliases {
				if _, ok := taken[a]; ok {
					k.shadowAlias = true
					c.aliasesUnknown = true
				}
			}
			taken[c.name] = r
			for _, a := range c.aliases {
				if _, ok := taken[a]; !ok {
					taken[a] = r
				}
			}
			out = append(out, k)
		}
		return out
	}
	last := map[string]int{}
	aliasOwner := map[string]int{}
	for i, r := range regs {
		last[r.child.name] = i
		for _, a := range r.child.aliases {
			aliasOwner[a] = i
		}
	}
	names := map[string]bool{}
	for _, r := range regs {
		names[r.child.name] = true
	}
	condName := map[string]int{}
	countName := map[string]int{}
	for _, r := range regs {
		countName[r.child.name]++
		if r.cond {
			condName[r.child.name]++
		}
	}
	for i, r := range regs {
		c := r.child
		k := tsKid{reg: r}
		if countName[c.name] > 1 && condName[c.name] > 0 {
			k.dup = true
		}
		if last[c.name] != i {
			if regs[last[c.name]].cond || r.cond {
				k.dup = true
			} else {
				p.b.Tag("EYA-P1")
				continue
			}
		}
		if tsContains(o.helpWords, c.name) || o.completion == c.name && c.name != "" {
			p.b.Tag("EYA-R6")
			continue
		}
		for _, a := range c.aliases {
			if names[a] || aliasOwner[a] != i {
				p.b.Tag("EYA-P2")
				k.shadowAlias = true
				c.aliasesUnknown = true
			}
		}
		out = append(out, k)
	}
	return out
}

// commandHandler returns a command's handler (ECM-H1, ECM-H2, EYA-H1),
// false when it is not proven.
func (p *tsPass) commandHandler(o *tsObj, before int) (Handler, bool) {
	if o.kind == tsKCmd {
		if o.executable {
			return Handler{Kind: HandlerExecutable}, true
		}
		var last *tsAct
		for _, a := range o.actions {
			if a.time >= before {
				continue
			}
			if a.cond {
				return Handler{}, false
			}
			last = a
		}
		if last == nil {
			return Handler{Kind: HandlerNone}, true
		}
		return p.handlerOf(last.val)
	}
	if o.parent == nil || o.defaultHandler != nil {
		// The root's handler, and a level whose builder registered a
		// default command (EYA-R4 through EYA-C1: the default's handler
		// runs for the level's path, not the level's own; REVETS F19).
		if o.defaultHandler == nil {
			return Handler{Kind: HandlerNone}, true
		}
		if o.defaultHandler.cond {
			return Handler{}, false
		}
		return p.handlerOf(o.defaultHandler.val)
	}
	if !o.handlerSet || o.handlerVal.k == vUndef {
		return Handler{Kind: HandlerNone}, true
	}
	return p.handlerOf(o.handlerVal)
}

// commandHandlerVal returns the handler value commandHandler classifies.
func (p *tsPass) commandHandlerVal(o *tsObj, before int) (tsVal, bool) {
	if o.kind == tsKCmd {
		if o.executable {
			return tsVal{}, false
		}
		var last *tsAct
		for _, a := range o.actions {
			if a.time >= before {
				continue
			}
			if a.cond {
				return tsVal{}, false
			}
			last = a
		}
		if last == nil {
			return tsVal{}, false
		}
		return last.val, true
	}
	if o.parent == nil || o.defaultHandler != nil {
		if o.defaultHandler == nil || o.defaultHandler.cond {
			return tsVal{}, false
		}
		return o.defaultHandler.val, true
	}
	if !o.handlerSet {
		return tsVal{}, false
	}
	return o.handlerVal, true
}

// handlerOf classifies a handler value: a repository function with its
// node, an inline function, or unproven.
func (p *tsPass) handlerOf(v tsVal) (Handler, bool) {
	if v.k != vFunc || v.fn == nil {
		return Handler{}, false
	}
	fn := v.fn.f.e.Funcs[v.fn.rec]
	if fn.Use == facts.TSUseArgument || fn.Use == facts.TSUseOther || fn.Use == facts.TSUseMember && fn.Owner < 0 {
		if fn.Use == facts.TSUseArgument {
			return Handler{Kind: HandlerInline}, true
		}
	}
	if id := v.fn.f.handlerOf(v.fn.rec); id != "" {
		return Handler{Kind: HandlerFunction, Identity: id}, true
	}
	return Handler{Kind: HandlerInline}, true
}

// emitServer emits the tools of one connected server (EMT-*).
func (p *tsPass) emitServer(o *tsObj) {
	family := tsFamily(o.lib)
	if o.ver.Status == tsVerUnknown {
		p.b.Tag("EMT-K1")
		return
	}
	if o.opaque {
		p.b.Tag("EMT-U3")
		return
	}
	base := map[string]bool{}
	if p.prog.ea1 {
		base["EA-1"] = true
	}
	if p.prog.ea7 {
		base["EA-7"] = true
	}
	if p.prog.ea5 {
		base["EA-5"] = true
	}
	if o.ver.Status == tsVerLine {
		base["EA-2"] = true
	}
	if o.ea5 {
		base["EA-5"] = true
	}
	versionRead := o.lib + "@" + o.ver.Read
	var releasesRead []string
	d := p.prog.dispatch
	if d != nil {
		// A server a command's handler starts (EMT-K4): its tools rest on
		// the command record's assumptions and on EA-6 (the arguments
		// dispatch to that handler); EA-2's release read is the SDK's
		// when the server rests on it, else the command's.
		p.b.Tag("EMT-K4")
		if !base["EA-2"] && d.assumes["EA-2"] {
			versionRead = d.versionRead
		} else if base["EA-2"] && d.assumes["EA-2"] && d.versionRead != versionRead {
			// Both the SDK's and the command library's releases rest on
			// EA-2: every one is listed (releases_read).
			releasesRead = []string{versionRead, d.versionRead}
		}
		for a := range d.assumes {
			base[a] = true
		}
		base["EA-6"] = true
	}
	if !p.admits(family, base) {
		return
	}
	checkUnk := o.checkUnknown || o.promptUnknown
	for _, t := range o.tools {
		checkUnk = checkUnk || t.checkUnknown
	}
	for _, t := range o.tools {
		if !t.nameKnown || t.removed > 0 && t.removed < o.root.time {
			continue
		}
		after := t.time > o.root.time
		assumes := map[string]bool{}
		for k := range base {
			assumes[k] = true
		}
		conditional := t.cond || o.root.cond || d != nil || o.condServe
		if !conditional && (t.ea5c || o.root.ea5c || p.prog.decorated) {
			if p.admits(family, assumes, "EA-5") {
				assumes["EA-5"] = true
			} else {
				conditional = true
			}
		}
		if p.prog.unlisted && !checkUnk {
			// A step outside the closed list of startup forms runs in the
			// program (before or after connect, rows TSS-*): it may throw
			// or end the program before the server serves, so the tool's
			// existence rests on EA-3 (fact tier: not claimed).
			p.b.Tag("TSS-U")
			if !p.admits(family, assumes, "EA-3") {
				continue
			}
			assumes["EA-3"] = true
		}
		if checkUnk {
			// A startup check the pass could not decide may throw at a
			// registration of the server (EMT-P1..P3, a schema the accepted
			// shapes do not cover): the program may end before it serves, so
			// the tool's existence rests on EA-3 with its handler (fact tier:
			// not claimed).
			if !p.admits(family, assumes, "EA-3") {
				continue
			}
			assumes["EA-3"] = true
		}
		handler, ok := p.handlerOf(t.handler)
		if !t.handlerSet || !ok || t.handlerChanged || o.unread || t.handle != nil && t.handle.opaque {
			handler = Handler{Kind: HandlerUnproven}
		}
		extra := map[string]any{"program_file": p.prog.entry}
		if d != nil {
			extra["started_by"] = d.id
		}
		if t.titleUnknown {
			extra["title_unknown"] = true
		}
		changed := t.changed || after
		if o.unread || o.runtimeUnknown || t.handle != nil && t.handle.opaque {
			extra["runtime_changed_unknown"] = true
		}
		in, ok := p.inference(family, assumes, versionRead)
		if !ok {
			continue
		}
		if in.VersionRead != "" {
			in.ReleasesRead = releasesRead
		}
		if conditional {
			p.b.Tag("EMT-C1")
		}
		if t.site.rec > 0 {
			p.b.Tag("EMT-C2")
		}
		if o.site.rec > 0 {
			p.b.Tag("EMT-K2")
		}
		if handler.Kind != HandlerUnproven {
			p.b.Tag("EMT-H1")
		}
		// One registration reached by several runs of its function (two
		// servers a factory made on different paths) is one record.
		dup := fmtKey(t.site.f.path, t.site.span, t.name)
		if p.prog.emitted[dup] {
			continue
		}
		p.prog.emitted[dup] = true
		owner, ownerName := t.site.f.owner(t.site.span)
		ro, de := t.ro, t.de
		if t.titleUnknown {
			ro, de = nil, nil
		}
		p.b.Tool(Tool{
			Site:      Site{File: t.site.f.path, Owner: owner, OwnerName: ownerName, Span: t.site.span.Contract(), Hash: t.site.hash},
			Inference: in, Row: t.row, Name: t.name, Library: "mcp_typescript", Title: t.title, ReadOnly: ro, Destructive: de,
			Conditional: conditional, Handler: handler, RuntimeChanged: changed, Task: t.task, VersionBasis: BasisManifestRange, Extra: extra,
		})
	}
}

// emitDispatch emits the servers a command's handler connected (EMT-K4):
// those whose connect ran after the parse dispatched to the handler. A
// startup throw the run proved ends the handler's process before it
// serves.
func (p *tsPass) emitDispatch(d *tsDispatch) {
	if p.orderUnproven() {
		p.b.Tag("GTS-51")
		return
	}
	if len(p.prog.errors) > 0 {
		for _, e := range p.prog.errors {
			p.b.Diagnose(e.file, "error", CodeRegistrationError, "the program throws at startup: "+e.msg)
		}
		return
	}
	for _, o := range p.prog.objs {
		if o.kind == tsKServer && o.root != nil && o.parent == nil && o.root.time > d.start && !p.endsBeforeServing(o) && !p.endsInJobs(o.root, true) {
			p.emitServer(o)
		}
	}
}

// fmtKey is the key of one record's site and name within a program.
func fmtKey(file string, s facts.TSSpan, name string) string {
	return fmt.Sprintf("%s\x00%v\x00%s", file, s, name)
}

// tsNodeSpan converts a payload span for messages.
func tsNodeSpan(s facts.TSSpan) contract.Span { return s.Contract() }

// endsBeforeServing reports a server whose program ends, on the path the
// evaluator followed, after the connect and before it can serve: an
// unconditional throw or exit (GTS-41) in the synchronous code or a job
// the evaluator ran after the connect ends the process before the
// transport delivers a message (it reads stdin in a later job). Such a
// server serves nothing on any run: its tools claim nothing (review TF2
// follow-up: a registration before a throw on the same path).
func (p *tsPass) endsBeforeServing(o *tsObj) bool {
	if g := p.prog; g.endAt > 0 && o.root.time < g.endAt {
		p.b.Tag("GTS-41")
		return true
	}
	return false
}
