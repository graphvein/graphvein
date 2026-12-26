package entry

import (
	"fmt"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// Closed world and records of one Python program (claim file sections
// "Proof rules" and "Claim contract").

// closedWorld checks every occurrence of a name that held a library
// object against what the evaluator read (rows ECK-U1, ETY-U1, EMC-U1,
// EMF-U1): an occurrence the evaluator did not read, in code that runs or
// may run, makes the object unread.
func (r *pyRun) closedWorld() {
	r.globalRefusals()
	if r.dynamic {
		for _, o := range r.objs {
			r.opaque(o, "a reflective form in the program (PYG-305..PYG-313, EA-1 visible)")
		}
	}
	for lib := range r.tainted {
		for _, o := range r.objs {
			if o.lib == lib {
				r.opaque(o, "a store into the library's own objects")
			}
		}
	}
	handlers := map[string][]int{}
	addHandler := func(v pyVal) {
		if v.k == pvFunc && v.rec > 0 {
			handlers[v.file] = append(handlers[v.file], v.rec)
		}
	}
	for _, o := range r.objs {
		addHandler(o.fn)
		for _, cb := range o.callbacks {
			addHandler(cb)
		}
		for _, t := range o.tools {
			addHandler(t.fn)
		}
		addHandler(o.lifespan)
	}
	isHandler := func(f *pyFile, rec int) bool {
		for _, h := range handlers[f.path] {
			if f.inRecord(rec, h) {
				return true
			}
		}
		return false
	}
	var files []string
	for key := range r.mods {
		files = append(files, key)
	}
	sort.Strings(files)
	for _, key := range files {
		f := r.mods[key].f
		file := f.path
		refused := ""
		for _, ref := range f.e.Refusals {
			if !pyGlobalRefusals[ref.Row] && !f.never[pyClamp(ref.Func-1, len(f.e.Funcs))][ref.Block] {
				refused = ref.Row
			}
		}
		check := func(name string, objs []*pyObj, pathObj func(u facts.PyEntryUse) []*pyObj) {
			for ri, rec := range f.e.Funcs {
				for i, u := range rec.Uses {
					if u.Name != name || !f.moduleScope(ri, name) || f.never[ri][u.Block] || r.consumed[r.useKey(f, ri, i)] || r.neverIn(f, ri, u.Block) {
						continue
					}
					targets := objs
					if pathObj != nil {
						if targets = pathObj(u); len(targets) == 0 {
							continue
						}
					}
					if !r.executed[file][ri] {
						if isHandler(f, ri) {
							// Runs after the parse or while serving: a
							// server's tools may change at run time.
							for _, o := range targets {
								o.runtime = true
							}
							continue
						}
						if r.unreferenced(f, ri) {
							continue
						}
					}
					for _, o := range targets {
						r.opaque(o, fmt.Sprintf("%s:%d: an occurrence the rows do not read", file, u.Span[0]))
					}
				}
			}
		}
		var names []string
		for name := range r.bound[file] {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			objs := r.bound[file][name]
			if refused != "" {
				for _, o := range objs {
					r.opaque(o, "a form the grammar audit refuses in its file ("+refused+")")
				}
			}
			check(name, objs, nil)
		}
		for name, target := range r.modules[file] {
			held := r.bound[target]
			if len(held) == 0 {
				continue
			}
			check(name, nil, func(u facts.PyEntryUse) []*pyObj {
				if len(u.Path) == 0 {
					var all []*pyObj
					for _, objs := range held {
						all = append(all, objs...)
					}
					return all
				}
				return held[u.Path[0]]
			})
		}
		// fastmcp: the name a tool decorator returned (a FunctionTool in
		// 2.x, a setting decides in 3.x, the function in 4.x) used later.
		for _, o := range r.objs {
			for _, t := range o.tools {
				if t.fnName != "" && t.site.f == f {
					check(t.fnName, []*pyObj{o}, nil)
				}
			}
		}
	}
}

func pyClamp(i, n int) int {
	if i < 0 || i >= n {
		return 0
	}
	return i
}

// unreferenced reports a record inside a top-level function or class that
// nothing names: no occurrence of its name in its file and no import of
// the name anywhere in the repository (a function no code calls).
func (r *pyRun) unreferenced(f *pyFile, rec int) bool {
	top := rec
	for top > 0 {
		parent := f.e.Funcs[top].Parent - 1
		if parent <= 0 || parent >= top {
			break
		}
		top = parent
	}
	name := f.e.Funcs[top].Name
	if top <= 0 || name == "" || f.e.Funcs[top].Kind == facts.PyFuncLambda {
		return false
	}
	for _, x := range f.e.Funcs {
		for _, u := range x.Uses {
			if u.Name == name && u.Ctx != facts.PyCtxTarget {
				return false
			}
		}
	}
	if r.p.imported[name] {
		return false
	}
	for _, t := range r.prog.target {
		if t == name {
			return false
		}
	}
	return true
}

// pyFamily names the inferred tier family of an object.
func pyFamily(o *pyObj) string {
	switch o.lib {
	case "mcp":
		return "mcp-python"
	}
	return o.lib
}

// pyEmitState carries what a record of a program rests on.
type pyEmitState struct {
	family  string
	ver     pyVer
	assumes map[string]bool
	cond    bool
	ea5c    bool
	argsBad bool
	checkUn bool
	program string
	// hooked: a group callback above runs code that may end the program
	// or run another command before the command's own (dispatch).
	hooked bool
}

func (st pyEmitState) clone() pyEmitState {
	c := st
	c.assumes = map[string]bool{}
	for k := range st.assumes {
		c.assumes[k] = true
	}
	return c
}

// admits reports whether the family's inferred tier admits the sets with
// those already assumed.
func (r *pyRun) admits(family string, have map[string]bool, sets ...string) bool {
	all := pyWithStanding(have)
	for _, s := range sets {
		all[s] = true
	}
	if len(all) == 0 {
		return true
	}
	var ids []string
	for id := range all {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	_, ok := r.p.b.admitted(PythonInferred, family, ids...)
	return ok
}

// inference builds a record's inference from its assumptions.
//
// Without a Python fact tier (PythonFactTier, off as shipped) every record
// also rests on EA-3 and EA-7 (PythonStanding): what the fact tier would
// claim is inferred with the same content.
func (r *pyRun) inference(st pyEmitState, assumes map[string]bool, lib string) Inference {
	assumes = pyWithStanding(assumes)
	if len(assumes) == 0 {
		return Inference{}
	}
	var ids []string
	for id := range assumes {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	band, _ := r.p.b.admitted(PythonInferred, st.family, ids...)
	in := Inference{Assumes: ids, Confidence: band.confidence, Evidence: band.evidence, Adjudicated: band.adjudicated}
	if assumes["EA-2"] {
		in.VersionRead = lib + "@" + st.ver.read
	}
	return in
}

// pyWithStanding returns a copy of the assumptions with, while the Python
// fact tier is off, PythonStanding added.
func pyWithStanding(have map[string]bool) map[string]bool {
	all := make(map[string]bool, len(have)+len(PythonStanding))
	for k := range have {
		all[k] = true
	}
	if !PythonFactTier() {
		for _, id := range PythonStanding {
			all[id] = true
		}
	}
	return all
}

// emit makes the records of the program's roots.
func (r *pyRun) emit() {
	if pyTrace != nil {
		pyTrace(fmt.Sprintf("program %s %s %s: crashed=%v guard=%v ended=%v maybe=%v dynamic=%v ea1=%d checkUnk=%v", r.prog.kind, r.prog.name, r.prog.file,
			r.crashed, r.guardUnknown, r.ended, r.maybe, r.dynamic, len(r.ea1), r.checkUnk))
		for _, o := range r.objs {
			pyTrace(fmt.Sprintf("  obj %s %s root=%v opaque=%v %s ea5=%v runtime=%v", o.kind, o.name, o.root != nil, o.opaque, o.why, o.ea5, o.runtime))
		}
	}
	if r.crashed || r.guardUnknown {
		return
	}
	for _, o := range r.objs {
		// A no-effect method must exist, with no effect, at every release
		// of the program's line; else the call may fail or do otherwise.
		if len(o.noEffect) == 0 {
			continue
		}
		ver := r.p.version(r.prog.file, o.lib)
		for _, rows := range o.noEffect {
			if ver.status == pyVerUnknown || !pyMembersCover(o.lib, ver.line, rows) {
				r.opaque(o, "a no-effect method absent at a release of the program's line")
			}
		}
	}
	for _, o := range r.objs {
		if o.root == nil {
			continue
		}
		switch o.kind {
		case pyKClick, pyKTyper:
			r.emitCLI(o)
		case pyKMCP, pyKFastMCP:
			r.emitServer(o)
		}
	}
}

// base prepares the state of a root: its version (V1 rows) and the
// assumptions of the whole program.
func (r *pyRun) base(o *pyObj, rowV string) (pyEmitState, bool) {
	st := pyEmitState{family: pyFamily(o), assumes: map[string]bool{}, program: r.prog.name}
	st.ver = r.p.version(r.prog.file, o.lib)
	r.p.b.Tag(rowV)
	if pyTrace != nil {
		pyTrace(fmt.Sprintf("  version %s %+v", o.lib, st.ver))
	}
	switch st.ver.status {
	case pyVerUnknown:
		return st, false
	case pyVerLine:
		if !r.admits(st.family, st.assumes, "EA-2") {
			return st, false
		}
		st.assumes["EA-2"] = true
	}
	if o.ea5 {
		if !r.admits(st.family, st.assumes, "EA-5") {
			return st, false
		}
		st.assumes["EA-5"] = true
	}
	if len(r.ea1) > 0 {
		// Rows EPY-R1..EPY-R4: startup reflection on targets the pass
		// cannot identify; every record of the program names EA-1.
		if !r.admits(st.family, st.assumes, "EA-1") {
			return st, false
		}
		st.assumes["EA-1"] = true
	}
	st.cond = o.root.cond || o.cond
	st.ea5c = o.root.ea5c || o.createdAfterUnknown
	st.argsBad = o.root.argsBad || r.argv
	return st, true
}

// conditional resolves a record's conditionality: a step the pass cannot
// follow before it is conditional in the fact tier and assumed under EA-5
// in the inferred tier.
func (r *pyRun) conditional(st pyEmitState, assumes map[string]bool, cond, ea5c bool) bool {
	if cond {
		return true
	}
	if ea5c {
		if r.admits(st.family, assumes, "EA-5") {
			assumes["EA-5"] = true
			return false
		}
		return true
	}
	return false
}

// handler resolves a record's handler: dispatch rests on EA-6 for
// commands (a fact never states which function runs for a command line),
// checks the pass could not decide on EA-3.
func (r *pyRun) handler(st pyEmitState, assumes map[string]bool, fn pyVal, cli, uncertain, checkUnk bool) (Handler, bool) {
	if fn.k != pvFunc || fn.fn != nil && fn.fn.wrapped || uncertain {
		return Handler{Kind: HandlerUnproven}, false
	}
	f := r.p.file(fn.file)
	if f == nil {
		return Handler{Kind: HandlerUnproven}, false
	}
	id := f.handlerOf(fn.rec)
	if id == "" {
		return Handler{Kind: HandlerUnproven}, false
	}
	if checkUnk {
		// A startup check the pass cannot decide: the round-0 probes
		// show checks failing on visible code, so the handler is not
		// claimed in either tier (EA-3 names only checks the program does
		// not show; none is admitted for a handler yet).
		return Handler{Kind: HandlerUnproven}, false
	}
	var need []string
	if cli {
		need = append(need, "EA-6")
	}
	if rec := f.e.Funcs[fn.rec]; cli && (fn.fn == nil || fn.fn.through == "") && (rec.Async || rec.Generator) {
		// click and typer call the callback and drop what it returns: a
		// coroutine or generator function's body never runs (ECK-H1,
		// ETY-H1).
		return Handler{Kind: HandlerUnproven}, false
	}
	if fn.fn != nil && fn.fn.through != "" {
		// EPY-W1: the wrapper must run the function as the library calls
		// it; around other code it rests on EA-5.
		if !pyWrapsRuns(fn.fn, cli) {
			return Handler{Kind: HandlerUnproven}, false
		}
		if fn.fn.through == pyThroughEA5 {
			need = append(need, "EA-5")
		}
	}
	if !r.admits(st.family, assumes, need...) {
		return Handler{Kind: HandlerUnproven}, false
	}
	for _, n := range need {
		assumes[n] = true
	}
	return Handler{Kind: HandlerFunction, Identity: id}, true
}

// hold marks the decorator that made a claimed command: the command's own
// site may be the add_command call that attached it (row EF-19).
func (r *pyRun) hold(o *pyObj) {
	if o.site.f != nil {
		r.p.b.Hold(o.site.f.path, o.site.span.Contract())
	}
}

// site makes a builder site.
func (r *pyRun) site(s pySite) Site {
	s = r.siteHash(s)
	if s.f == nil {
		return Site{}
	}
	owner, name := s.f.ownerOf(s.span)
	return Site{File: s.f.path, Owner: owner, OwnerName: name, Span: s.span.Contract(), Hash: s.hash}
}

// ownerOf is owner without the decorated definition itself (a decorator
// is written outside the body it decorates).
func (f *pyFile) ownerOf(s facts.PySpan) (string, string) {
	identity, name := "", ""
	var best facts.PySpan
	for _, n := range f.nodes {
		if n.Span == nil {
			continue
		}
		ns := facts.PySpanOf(*n.Span)
		if !pySpanWithin(s, ns) {
			continue
		}
		inDecorator := false
		for _, rec := range f.e.Funcs {
			if rec.Kind != facts.PyFuncModule && rec.Span[2] == ns[2] && rec.Span[3] == ns[3] && pyPosLE(s[2], s[3], rec.Span[0], rec.Span[1]) {
				inDecorator = true
			}
		}
		if inDecorator {
			continue
		}
		if identity == "" || pySpanWithin(ns, best) {
			best, identity, name = ns, n.Identity, n.QualifiedName
		}
	}
	return identity, name
}

// tri writes a literal flag: the literal, false when unset, unknown
// marked.
func pyTriVal(t pyTri, extra map[string]any, key string) bool {
	if t.unknown {
		extra[key+"_unknown"] = true
		return false
	}
	return t.set && t.val
}

// pyChild is one entry of a command level after the library built it.
type pyChild struct {
	name      string
	obj       *pyObj
	reg       *pyReg
	uncertain bool // a later registration may replace it
	cond      bool
	ea5c      bool
	// group options from add_typer (typer).
	addArgs *pyArgs
}

// clickChildren builds a click group's commands: `commands[name] = cmd`
// in registration order (ECK-C1, ECK-C2, ECK-P1).
func (r *pyRun) clickChildren(o *pyObj, line string) []pyChild {
	var out []pyChild
	index := map[string]int{}
	for _, reg := range o.regs {
		name, known := reg.name, reg.nameKnown
		if reg.own {
			name, known = pyClickName(reg.child, line)
		}
		if reg.platform {
			known = false
		}
		if !known || name == "" {
			// Any earlier child may be replaced under that name.
			for i := range out {
				out[i].uncertain = true
			}
			continue
		}
		c := pyChild{name: name, obj: reg.child, reg: reg, cond: reg.cond, ea5c: reg.ea5c}
		if i, ok := index[name]; ok {
			prev := out[i]
			if reg.cond || reg.ea5c {
				// The earlier one stays unless this one runs.
				c.uncertain = true
				c.cond = prev.cond && reg.cond
			}
			out[i] = c
			continue
		}
		index[name] = len(out)
		out = append(out, c)
	}
	return out
}

// emitCLI emits a click or typer program (ECK-K2, ETY-K2).
func (r *pyRun) emitCLI(o *pyObj) {
	rowV, rowU := "ECK-V1", "ECK-U1"
	if o.kind == pyKTyper {
		rowV, rowU = "ETY-V1", "ETY-U1"
	}
	st, ok := r.base(o, rowV)
	if !ok {
		return
	}
	if o.opaque {
		r.p.b.Tag(rowU)
		return
	}
	st.checkUn = r.checkUnk || r.anyCheckUnknown(o, map[*pyObj]bool{})
	r.merged = newGraphQuery[*pyObj, pyMerged]()
	r.tree = newCommandTree(func(x *pyObj) []*pyObj {
		var kids []pyChild
		switch {
		case x.opaque:
		case x.kind == pyKTyper:
			kids, _ = r.typerChildren(x, st.ver.line)
		case x.group:
			kids = r.clickChildren(x, st.ver.line)
		}
		var out []*pyObj
		for _, k := range kids {
			if !k.obj.opaque {
				out = append(out, k.obj)
			}
		}
		return out
	})
	if o.kind == pyKClick {
		r.p.b.Tag("ECK-K2")
		r.emitClick(o, nil, "", o.site, st, nil)
	} else {
		r.p.b.Tag("ETY-K2")
		r.emitTyperRoot(o, st)
	}
	if text := r.tree.notice(st.program); text != "" {
		r.p.b.Diagnose(o.site.f.path, "warning", CodeChildUnproven, text)
	}
}

// anyCheckUnknown reports a startup check of the program the pass could
// not decide (EA-3).
func (r *pyRun) anyCheckUnknown(o *pyObj, seen map[*pyObj]bool) bool {
	if o.checkUnk {
		return true
	}
	if seen[o] {
		return false
	}
	seen[o] = true
	goStep()
	for _, reg := range o.regs {
		if r.anyCheckUnknown(reg.child, seen) {
			return true
		}
	}
	return false
}

// emitClick emits a click command and the commands below it.
func (r *pyRun) emitClick(o *pyObj, path []string, parent string, site pySite, st pyEmitState, child *pyChild) {
	r.tree.visit(o, func() { r.listClick(o, path, parent, site, st, child) })
}

func (r *pyRun) listClick(o *pyObj, path []string, parent string, site pySite, st pyEmitState, child *pyChild) {
	assumes := st.clone().assumes
	cond, ea5c := st.cond, st.ea5c
	uncertain := st.argsBad || st.hooked
	if child != nil {
		cond, ea5c = cond || child.cond, ea5c || child.ea5c
		uncertain = uncertain || child.uncertain
	}
	if o.opaque {
		r.p.b.Tag("ECK-U1")
		return
	}
	if o.ea5 {
		if !r.admits(st.family, assumes, "EA-5") {
			return
		}
		assumes["EA-5"] = true
	}
	conditional := r.conditional(st, assumes, cond, ea5c)
	extra := map[string]any{"program_file": r.prog.file}
	hidden := pyTriVal(o.hidden, extra, "hidden")
	deprecated := pyTriVal(o.deprec, extra, "deprecated")
	runnable := !o.group
	handler := Handler{Kind: HandlerNone}
	if o.group && o.invokeWO.unknown {
		uncertain = true
	}
	if !o.group || o.invokeWO.set && o.invokeWO.val {
		runnable = true
		h, ok := r.handler(st, assumes, o.fn, true, uncertain, st.checkUn)
		handler = h
		if !ok {
			extra["runnable_unknown"] = true
		}
	} else if uncertain || st.checkUn || !r.admits(st.family, assumes, "EA-6") {
		handler = Handler{Kind: HandlerUnproven}
		extra["runnable_unknown"] = true
	} else {
		assumes["EA-6"] = true
	}
	if handler.Kind == HandlerUnproven {
		extra["runnable_unknown"] = true
	}
	r.p.b.Tag("ECK-R1")
	row := "ECK-K1"
	if child != nil {
		row = "ECK-C1"
		if child.reg != nil && !child.reg.own {
			row = "ECK-C2"
		}
	}
	if handler.Kind == HandlerFunction {
		r.p.b.Tag("ECK-H1")
	}
	id := r.p.b.Command(Command{Site: r.site(site), Inference: r.inference(st, assumes, "click"), Row: row, Path: path, Framework: "click",
		Program: st.program, Hidden: hidden, Deprecated: deprecated, Conditional: conditional, Runnable: runnable, Handler: handler,
		VersionBasis: st.ver.basis, Extra: extra})
	if id == "" {
		return
	}
	r.hold(o)
	r.tree.add()
	if parent != "" && child != nil {
		r.p.b.Subcommand(parent, id, site.f.path, site.span.Contract())
	}
	if !o.group {
		return
	}
	sub := st.clone()
	sub.cond, sub.ea5c = conditional, ea5c && !assumes["EA-5"]
	sub.hooked = st.hooked || !r.trivialCallback(o.fn)
	for k := range assumes {
		if k == "EA-2" || k == "EA-5" {
			sub.assumes[k] = true
		}
	}
	for _, c := range r.clickChildren(o, st.ver.line) {
		c := c
		if c.uncertain {
			r.p.b.Tag("ECK-P1")
		}
		r.emitClick(c.obj, append(append([]string(nil), path...), c.name), id, c.reg.site, sub, &c)
	}
}

// emitTyperRoot emits a typer program: a single command or a group
// (ETY-R4).
func (r *pyRun) emitTyperRoot(app *pyObj, st pyEmitState) {
	if app.root.single != nil {
		c := app.root.single
		r.emitTyperCommand(c, nil, "", c.site, st, &pyChild{name: c.name, obj: c})
		return
	}
	children, ok := r.typerChildren(app, st.ver.line)
	if !ok {
		r.p.b.Tag("ETY-R4")
		return
	}
	// A registration made after a call the pass cannot follow is settled
	// in the inferred tier under EA-5 (the call registers nothing), as
	// conditional reads it; in the fact tier it leaves the shape open.
	settled := func(c pyChild) bool {
		if c.cond && (c.reg == nil || c.reg.branch || c.reg.typer) {
			// Conditional by a branch: the shape depends on it. A command
			// conditional only by an earlier step that may end the program
			// is registered whenever the program reaches its parse.
			return false
		}
		if c.ea5c {
			if !r.admits(st.family, st.assumes, "EA-5") {
				return false
			}
			st.assumes["EA-5"] = true
		}
		return true
	}
	if r.typerCallback(app, nil).k == pvUnknown && len(children) == 1 && children[0].obj.kind == pyKTyperC && len(app.regs) == 1 &&
		settled(children[0]) && !app.regs[0].typer {
		// One command, no callback, no sub app: the root is that command.
		r.p.b.Tag("ETY-R4")
		c := children[0]
		r.emitTyperCommand(c.obj, nil, "", c.obj.site, st, &c)
		return
	}
	for _, c := range children {
		if !settled(c) {
			// The shape (one command or a group) depends on it.
			if len(app.regs) <= 2 && r.typerCallback(app, nil).k == pvUnknown {
				r.p.b.Tag("ETY-R4")
				return
			}
		}
	}
	r.emitTyperGroup(app, nil, "", app.site, st, nil, children)
}

// typerCallback returns a typer group's callback by typer's priority
// (ETY-R2): add_typer's, then @callback, then Typer(callback=); a value
// given as None counts (no callback: pvNone). pvUnknown: no callback.
func (r *pyRun) typerCallback(app *pyObj, add *pyArgs) pyVal {
	if add != nil {
		if v, ok := add.kw["callback"]; ok {
			return v
		}
	}
	for _, p := range []int{2, 1} {
		if v, ok := app.callbacks[p]; ok {
			if v.k == pvNone {
				return pyVal{}
			}
			return v
		}
	}
	return pyVal{}
}

// typerChildren builds a typer level as get_command does (ETY-R3,
// ETY-P1): commands in registration order, then sub apps in add_typer
// order, a nameless sub app's entries merged at its position (TY-L3..),
// dropped (TY-L2) or named from its callback (TY-L1, not read: unknown).
func (r *pyRun) typerChildren(app *pyObj, line string) ([]pyChild, bool) {
	a := r.merged.ask(app, pyMerged{}, func(pyMerged) bool { return false }, func() pyMerged {
		kids, ok := r.mergeTyperChildren(app, line)
		return pyMerged{kids: kids, ok: ok}
	})
	return a.kids, a.ok
}

// pyMerged is an answer of typerChildren (ok false: an app that holds
// itself).
type pyMerged struct {
	kids []pyChild
	ok   bool
}

func (r *pyRun) mergeTyperChildren(app *pyObj, line string) ([]pyChild, bool) {
	var cmds, subs []*pyReg
	for _, reg := range app.regs {
		if reg.typer {
			subs = append(subs, reg)
		} else {
			cmds = append(cmds, reg)
		}
	}
	var out []pyChild
	index := map[string]int{}
	add := func(c pyChild, known bool) {
		if !known || c.name == "" {
			for i := range out {
				out[i].uncertain = true
			}
			return
		}
		if i, ok := index[c.name]; ok {
			if c.cond || c.ea5c {
				c.uncertain = true
			}
			out[i] = c
			return
		}
		index[c.name] = len(out)
		out = append(out, c)
	}
	for _, reg := range cmds {
		add(pyChild{name: reg.name, obj: reg.child, reg: reg, cond: reg.cond, ea5c: reg.ea5c}, reg.nameKnown && !reg.platform)
	}
	for _, reg := range subs {
		sub := reg.child
		switch {
		case reg.platform:
			add(pyChild{}, false)
		case reg.nameGiven && !reg.nameNone:
			add(pyChild{name: reg.name, obj: sub, reg: reg, cond: reg.cond, ea5c: reg.ea5c, addArgs: reg.addArgs}, reg.nameKnown)
		case !reg.nameGiven && sub.nameGiven && !sub.nameNone:
			add(pyChild{name: sub.name, obj: sub, reg: reg, cond: reg.cond, ea5c: reg.ea5c, addArgs: reg.addArgs}, sub.nameKnown)
		case line == "TY-L3" || line == "TY-L4" || line == "TY-L5":
			inner, ok := r.typerChildren(sub, line)
			if !ok || sub.opaque {
				add(pyChild{}, false)
				continue
			}
			for _, c := range inner {
				c.cond, c.ea5c = c.cond || reg.cond, c.ea5c || reg.ea5c
				add(c, true)
			}
		case line == "TY-L2":
			// Dropped.
		default:
			add(pyChild{}, false)
		}
	}
	return out, true
}

// emitTyperCommand emits one typer command.
func (r *pyRun) emitTyperCommand(c *pyObj, path []string, parent string, site pySite, st pyEmitState, child *pyChild) {
	r.tree.visit(c, func() { r.listTyperCommand(c, path, parent, site, st, child) })
}

func (r *pyRun) listTyperCommand(c *pyObj, path []string, parent string, site pySite, st pyEmitState, child *pyChild) {
	assumes := st.clone().assumes
	cond, ea5c := st.cond, st.ea5c
	uncertain := st.argsBad
	if child != nil {
		cond, ea5c = cond || child.cond, ea5c || child.ea5c
		uncertain = uncertain || child.uncertain
	}
	uncertain = uncertain || st.hooked
	conditional := r.conditional(st, assumes, cond, ea5c)
	extra := map[string]any{"program_file": r.prog.file}
	hidden := pyTriVal(c.hidden, extra, "hidden")
	deprecated := pyTriVal(c.deprec, extra, "deprecated")
	h, ok := r.handler(st, assumes, c.fn, true, uncertain, st.checkUn)
	if !ok {
		extra["runnable_unknown"] = true
	} else {
		r.p.b.Tag("ETY-H1")
	}
	if st.checkUn {
		r.p.b.Tag("ETY-E2")
	}
	r.p.b.Tag("ETY-R5")
	id := r.p.b.Command(Command{Site: r.site(site), Inference: r.inference(st, assumes, "typer"), Row: "ETY-R1", Path: path, Framework: "typer",
		Program: st.program, Hidden: hidden, Deprecated: deprecated, Conditional: conditional, Runnable: true, Handler: h,
		VersionBasis: st.ver.basis, Extra: extra})
	if id != "" {
		r.tree.add()
	}
	if id != "" && parent != "" {
		r.p.b.Subcommand(parent, id, site.f.path, site.span.Contract())
	}
}

// emitTyperGroup emits a typer group and its entries.
func (r *pyRun) emitTyperGroup(app *pyObj, path []string, parent string, site pySite, st pyEmitState, child *pyChild, children []pyChild) {
	r.tree.visit(app, func() { r.listTyperGroup(app, path, parent, site, st, child, children) })
}

func (r *pyRun) listTyperGroup(app *pyObj, path []string, parent string, site pySite, st pyEmitState, child *pyChild, children []pyChild) {
	if app.opaque {
		r.p.b.Tag("ETY-U1")
		return
	}
	assumes := st.clone().assumes
	cond, ea5c := st.cond, st.ea5c
	uncertain := st.argsBad || st.hooked
	var add *pyArgs
	if child != nil {
		cond, ea5c = cond || child.cond, ea5c || child.ea5c
		uncertain = uncertain || child.uncertain
		add = child.addArgs
	}
	if app.ea5 {
		if !r.admits(st.family, assumes, "EA-5") {
			return
		}
		assumes["EA-5"] = true
	}
	conditional := r.conditional(st, assumes, cond, ea5c)
	extra := map[string]any{"program_file": r.prog.file}
	// Group flags by typer's priority: add_typer, @callback, Typer().
	flag := func(key string, cb, own pyTri) pyTri {
		if add != nil {
			if t := pyTriOf(add, key); t.set || t.unknown {
				return t
			}
		}
		if cb.set || cb.unknown {
			return cb
		}
		return own
	}
	hidden := pyTriVal(flag("hidden", app.cbHidden, app.hidden), extra, "hidden")
	deprecated := pyTriVal(flag("deprecated", app.cbDeprec, app.deprec), extra, "deprecated")
	invoke := flag("invoke_without_command", app.cbInvoke, app.invokeWO)
	cb := r.typerCallback(app, add)
	handler := Handler{Kind: HandlerNone}
	runnable := false
	switch {
	case invoke.unknown || cb.k != pvUnknown && cb.k != pvFunc:
		handler = Handler{Kind: HandlerUnproven}
		extra["runnable_unknown"] = true
	case cb.k == pvFunc && invoke.set && invoke.val:
		runnable = true
		h, ok := r.handler(st, assumes, cb, true, uncertain, st.checkUn)
		handler = h
		if !ok {
			extra["runnable_unknown"] = true
		}
	case uncertain || st.checkUn || !r.admits(st.family, assumes, "EA-6"):
		handler = Handler{Kind: HandlerUnproven}
		extra["runnable_unknown"] = true
	default:
		assumes["EA-6"] = true
	}
	r.p.b.Tag("ETY-R2")
	row := "ETY-K1"
	if child != nil {
		row = "ETY-R3"
	}
	id := r.p.b.Command(Command{Site: r.site(site), Inference: r.inference(st, assumes, "typer"), Row: row, Path: path, Framework: "typer",
		Program: st.program, Hidden: hidden, Deprecated: deprecated, Conditional: conditional, Runnable: runnable, Handler: handler,
		VersionBasis: st.ver.basis, Extra: extra})
	if id == "" {
		return
	}
	r.tree.add()
	if parent != "" {
		r.p.b.Subcommand(parent, id, site.f.path, site.span.Contract())
	}
	sub := st.clone()
	sub.cond, sub.ea5c = conditional, ea5c && !assumes["EA-5"]
	sub.hooked = st.hooked || cb.k == pvFunc && !r.trivialCallback(cb) || cb.k != pvFunc && cb.k != pvUnknown
	for k := range assumes {
		if k == "EA-2" || k == "EA-5" {
			sub.assumes[k] = true
		}
	}
	for _, c := range children {
		c := c
		if c.uncertain {
			r.p.b.Tag("ETY-P1")
		}
		p := append(append([]string(nil), path...), c.name)
		if c.obj.kind == pyKTyperC {
			r.emitTyperCommand(c.obj, p, id, c.reg.site, sub, &c)
			continue
		}
		inner, ok := r.typerChildren(c.obj, st.ver.line)
		if !ok {
			continue
		}
		r.emitTyperGroup(c.obj, p, id, c.reg.site, sub, &c, inner)
	}
}

// emitServer emits a served MCP server's tools (EMC-K1, EMF-K1).
func (r *pyRun) emitServer(o *pyObj) {
	fast := o.kind == pyKFastMCP
	rowV, rowU, rowK, rowR, library := "EMC-V1", "EMC-U1", "EMC-K2", "EMC-R1", "mcp_python"
	if fast {
		rowV, rowU, rowK, rowR, library = "EMF-V1", "EMF-U1", "EMF-K2", "EMF-R1", "fastmcp"
	}
	st, ok := r.base(o, rowV)
	if !ok {
		return
	}
	if !fast && (o.name == "MC") != strings.HasPrefix(st.ver.line, "MC-") {
		// `mcp.server.fastmcp` exists only in 1.x, MCPServer only in 2.x:
		// the import fails (MV-L1).
		return
	}
	if o.opaque {
		r.p.b.Tag(rowU)
		return
	}
	r.p.b.Tag(rowK)
	// Names as the server's table keeps them: the first registration
	// (mcp) or the last (fastmcp's default, MF-L*: replace with a
	// warning) wins; any registration of unknown name may take any name.
	type entry struct {
		t         *pyToolReg
		uncertain bool
		cond      bool
	}
	var list []*entry
	index := map[string]int{}
	for _, t := range o.tools {
		if !t.nameKnown || t.platform {
			for _, e := range list {
				e.uncertain = true
			}
			continue
		}
		if i, ok := index[t.name]; ok {
			e := list[i]
			e.uncertain = true
			if !fast {
				r.p.b.Tag("EMC-P1")
				continue
			}
			r.p.b.Tag("EMF-P1")
			e.t = t
			continue
		}
		index[t.name] = len(list)
		list = append(list, &entry{t: t})
	}
	for _, e := range list {
		t := e.t
		assumes := st.clone().assumes
		conditional := r.conditional(st, assumes, st.cond || t.cond, st.ea5c || t.ea5c)
		extra := map[string]any{"program_file": r.prog.file}
		if o.runtime || r.ctxReach[o.lib] {
			extra["runtime_changed_unknown"] = true
		}
		h := Handler{Kind: HandlerUnproven}
		if !e.uncertain && !o.runtime && !r.ctxReach[o.lib] {
			if hh, ok := r.handler(st, assumes, t.fn, false, false, t.checkUnk || r.checkUnk); ok {
				h = hh
				if fast {
					r.p.b.Tag("EMF-H1")
				} else {
					r.p.b.Tag("EMC-H1")
				}
			}
		}
		if t.checkUnk {
			if fast {
				r.p.b.Tag("EMF-P3")
			} else {
				r.p.b.Tag("EMC-P3")
			}
		}
		if t.titleUnknown {
			extra["title_unknown"] = true
		}
		r.p.b.Tag(rowR)
		r.p.b.Tool(Tool{Site: r.site(t.site), Inference: r.inference(st, assumes, o.lib), Row: rowR, Name: t.name, Library: library,
			Title: t.title, ReadOnly: t.readOnly, Destructive: t.destructive, Conditional: conditional, Handler: h,
			VersionBasis: st.ver.basis, Extra: extra})
	}
}

// trivialCallback reports a group callback whose body can neither end the
// program nor run another command before the subcommand: no call other
// than print, no raise, no store, no exit (ECK-H1, ETY-H1).
func (r *pyRun) trivialCallback(fn pyVal) bool {
	if fn.k != pvFunc {
		return fn.k == pvUnknown
	}
	if fn.replaced() {
		return false
	}
	f := r.p.file(fn.file)
	if f == nil || fn.rec <= 0 || fn.rec >= len(f.e.Funcs) {
		return false
	}
	for i, rec := range f.e.Funcs {
		if !f.inRecord(i, fn.rec) {
			continue
		}
		if len(rec.Raises) > 0 || len(rec.Stores) > 0 || len(rec.Exits) > 0 || len(rec.Suspends) > 0 || i != fn.rec {
			return false
		}
		for _, c := range rec.Calls {
			callee := c.Call.Object
			if callee == nil || callee.Kind != facts.PyIdent || callee.Name != "print" || f.locals[fn.rec]["print"] {
				return false
			}
			if m := r.mods[fn.mkey]; m != nil {
				if _, shadowed := m.env["print"]; shadowed {
					return false
				}
			}
		}
	}
	return true
}

// pyTrace, when set, receives a line per program and object at emission
// (tests only).
var pyTrace func(line string)

// SetPythonTrace installs the trace hook of the Python pass and returns
// the previous one restored by the returned function (tests only).
func SetPythonTrace(f func(line string)) (restore func()) {
	prev := pyTrace
	pyTrace = f
	return func() { pyTrace = prev }
}

// neverIn reports a block of a record that no instance of its module in
// the program runs: the block, or the block its record is written in,
// decided never (a main guard in an imported module, GPY-7).
func (r *pyRun) neverIn(f *pyFile, rec, block int) bool {
	seen := false
	for _, m := range r.mods {
		if m.f != f {
			continue
		}
		seen = true
		if !r.neverAt(&pyFrame{f: f, rec: rec, mod: m}, block) {
			return false
		}
	}
	return seen
}

func (r *pyRun) neverAt(fr *pyFrame, block int) bool {
	// Deciding whether a block runs evaluates its conditions quietly: a
	// condition read here is not code the program runs (a reflective
	// name in it, a process-entry or platform test mark nothing).
	guard, platform := r.guardUnknown, r.platform
	r.quiet++
	defer func() { r.guardUnknown, r.platform = guard, platform; r.quiet-- }()
	for {
		if r.blockState(fr, block) == pyNever {
			return true
		}
		if fr.rec == 0 {
			return false
		}
		rec := fr.f.e.Funcs[fr.rec]
		parent := rec.Parent - 1
		if parent < 0 || parent >= fr.rec {
			return false
		}
		block = rec.Block
		fr = &pyFrame{f: fr.f, rec: parent, mod: fr.mod}
	}
}
