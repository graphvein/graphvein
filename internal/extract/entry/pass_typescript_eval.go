package entry

import (
	"bytes"
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file is the evaluator of the TypeScript pass: it runs each program
// (an entry file and its module graph, GTS-4..GTS-13) over the captured
// payload in evaluation order (ECMAScript module evaluation, hoisting,
// lazily evaluated operands, calls of repository functions inlined at
// their call sites) and records what the library objects the rows read
// see before the program's root event (commander parse, yargs parse, MCP
// connect). What it cannot follow it marks: a library object that flows
// where no row reads it becomes opaque, a call it cannot follow makes the
// registrations after it conditional in the fact tier (EA-5 in the
// inferred tier). Section "Rules of JavaScript and Node implemented by
// hand" of the claim file lists the rules with their references.

// tsStepBudget bounds the record invocations one program's evaluation
// may make (inlined calls included).
const tsStepBudget = 50000

// tsVK is the kind of an abstract value.
type tsVK int

const (
	vUnknown tsVK = iota
	vUndef
	vNull
	vBool
	vNum
	vStr
	vFunc
	vObjLit
	vArr
	vLib    // a value of an admitted library's module (lib, s = export path)
	vObj    // a tracked library object (obj)
	vArgv   // process.argv
	vArgs   // the program's arguments (hideBin(process.argv), process.argv.slice(2))
	vGlobal // a global or built-in module object (s = its name)
	vNS     // a repository module's namespace or CommonJS exports
	vShort  // an optional chain that short-circuited (undefined)
	vInert  // a value known to be no library object (a no-effect library result)
)

// tsVal is an abstract value.
type tsVal struct {
	k    tsVK
	s    string
	lib  string // vLib: the module key; vObj: unused
	file string // vLib: the file that imported it (version selection)
	fn   *tsFuncVal
	ol   *tsObjLit
	arr  []tsVal
	obj  *tsObj
	mod  *tsMod
	// strKnown marks a vStr whose value is s; truthy is the known
	// truthiness of a value whose content is not known.
	strKnown bool
	truthy   int8 // 0 unknown, 1 truthy, -1 falsy
	// soft marks a vUndef read from a key an object literal does not
	// write: code the pass does not evaluate may have set it since, so a
	// step on it is not proven to throw. absent marks a soft undefined
	// the pass proved (olOpen false): only such a value decides a branch
	// (review TF2 follow-up).
	soft, absent bool
	// open marks a vArr with elements the pass does not know (a spread of
	// an unknown value); srcs are the module-level const bindings whose
	// array literals it is built from (arraySettled).
	open bool
	srcs []tsArrSrc
	// react is the reaction a promise's then or finally recorded when its
	// callback always ends the process (tsEndJob): a catch on this value
	// handles its rejection.
	react *tsEndJob
}

// tsArrSrc is a const binding of a module body holding an array literal.
type tsArrSrc struct{ file, name string }

var tsUnknownVal = tsVal{k: vUnknown}

func tsStr(s string) tsVal { return tsVal{k: vStr, s: s, strKnown: true} }

// truth returns the known truthiness of v: 1, -1 or 0 (unknown).
func (v tsVal) truth() int8 {
	switch v.k {
	case vUndef:
		if v.soft && !v.absent {
			return 0
		}
		return -1
	case vNull, vShort:
		return -1
	case vBool:
		if v.s == "true" {
			return 1
		}
		return -1
	case vNum:
		if v.s == "0" || v.s == "0.0" || v.s == "NaN" {
			return -1
		}
		if v.s != "" {
			return 1
		}
	case vStr:
		if v.strKnown {
			if v.s == "" {
				return -1
			}
			return 1
		}
		return v.truthy
	case vFunc, vObjLit, vArr, vObj, vArgv, vArgs, vNS:
		return 1
	}
	return v.truthy
}

// nullish returns 1 when v is null or undefined, -1 when it is not, 0
// when unknown.
func (v tsVal) nullish() int8 {
	switch v.k {
	case vUndef:
		if v.soft && !v.absent {
			return 0
		}
		return 1
	case vNull, vShort:
		return 1
	case vUnknown, vGlobal, vLib, vInert:
		return 0
	}
	return -1
}

// tsFuncVal is a function value: a record and the environment it closes
// over.
type tsFuncVal struct {
	f   *tsFile
	rec int
	env *tsEnv
}

// tsObjLit is an evaluated object literal: its keys with their values.
type tsObjLit struct {
	f    *tsFile
	idx  int
	vals map[string]tsVal
	// order lists the keys as written; bad marks a spread, __proto__,
	// computed key or accessor (the library may read any key).
	order []string
	bad   bool
	// handed marks a literal handed to code the pass cannot follow (EA-5):
	// a key it lacks may have been added there. exposed marks one held by
	// a value that escaped (an array, another literal): code the pass does
	// not read may write it through that holder.
	handed, exposed bool
	// accessors are the keys defined by get or set.
	accessors map[string]bool
	span      facts.TSSpan
}

// tsEnv is one invocation's bindings.
type tsEnv struct {
	f      *tsFile
	rec    int
	slots  map[tsSlotKey]*tsSlot
	parent *tsEnv
}

type tsSlotKey struct {
	scope int
	name  string
}

// tsSlot is one binding of an invocation.
type tsSlot struct {
	val   tsVal
	init  bool
	konst bool
	f     *tsFile
	rec   int
	scope int
	name  string
	// imp is the import a module binding reads (live binding).
	imp *tsImport
	// tracked marks a slot that held a library object or a function that
	// used one (closed world).
	tracked bool
	held    map[*tsObj]bool
	writes  int
}

// tsImport is what an import binding names.
type tsImport struct {
	mod  *tsMod // a repository module
	lib  string // an admitted library's module key
	pkg  bool   // another package or an unknown module
	file string // the importing file
	name string // the export name ("" for a namespace or a CommonJS default)
	// spec is the specifier of an admitted library's module as written.
	spec string
	// pending is the load of a module compiled to CommonJS by TypeScript
	// that has not run yet (GTS-51): the binding reads throw before it.
	pending *tsPendingLoad
}

// tsPendingLoad is an import that TypeScript's CommonJS emit turns into a
// require written where the import declaration is (GTS-51): it runs when
// the module body reaches that position.
type tsPendingLoad struct {
	span   facts.TSSpan
	target string
	done   bool
}

// tsMod is one module instance of a program.
type tsMod struct {
	f     *tsFile
	env   *tsEnv
	state int // 0 not evaluated, 1 evaluating, 2 done
	// exports maps an export name to the local binding it reads.
	exports map[string]string
	// reexports maps an export name to another module's export.
	reexports map[string]tsImport
	stars     []tsImport
	defaultV  *tsVal
	// cjs is the module.exports value once replaced; cjsProps the
	// properties assigned to exports or module.exports.
	cjs      *tsVal
	cjsProps map[string]tsVal
	esm      bool
	// viaRequire: the program loads the module first with require()
	// (module.parent is the requiring module, GTS-47); load is the step
	// that loads it first (its branch decides the module body's).
	viaRequire bool
	load       tsCtx
	// pending are the imports that run in place (GTS-51), in source order.
	pending []*tsPendingLoad
}

// tsExportKey is one export name of one module, as an export is being
// resolved (exportOf).
type tsExportKey struct{ file, name string }

// tsProg is the state of one program run.
type tsProg struct {
	// resolving are the exports exportOf is resolving now (a re-export
	// cycle reads unknown instead of looping).
	resolving map[tsExportKey]bool
	// nodeRelative: relative specifiers resolve as plain node resolves
	// them (resolveRuntime).
	nodeRelative bool
	entry        string
	mods         map[string]*tsMod
	clock        int
	// dead: the program ended (an uncaught throw or exit outside any
	// branch); nothing after runs. endAt is the clock when an
	// unconditional throw or exit ended it (0: it did not): a server
	// connected before never serves.
	dead  bool
	endAt int
	// cut is a try block whose body a step of the running event always
	// throws out of (throwAt; runEvents skips the rest of that body).
	cut *tsCut
	// cutRegions are the parts of try blocks no run reaches (after an
	// always-throwing step): the closed world does not count their
	// occurrences.
	cutRegions []tsCutRegion
	// unknownSeen: a call the pass cannot follow ran earlier (fact tier:
	// the registrations after it may not run; EA-5 in the inferred tier).
	unknownSeen bool
	// unlisted: a step outside the closed list of startup forms ran
	// earlier (rows TSS-*, pass_typescript_shape.go): it may throw or end
	// the program, so what is registered or served after it rests on EA-3
	// (fact tier: not claimed). unlistedWhy names the first such step.
	unlisted    bool
	unlistedWhy string
	// ended: a step that may end the program ran (a conditional throw or
	// exit): what follows is conditional.
	ended bool
	objs  []*tsObj
	slots []*tsSlot
	// consumed holds, per expression owner, name and role, how many
	// occurrences the evaluator read (closed world).
	consumed map[tsConsKey]int
	counting map[tsConsOwner]map[tsConsKey]int
	// recObjs holds the library objects each record's evaluation read.
	recObjs map[tsRecKey]map[*tsObj]bool
	// evaluated marks the records whose body ran at least once; post the
	// handler records that run only after the root event.
	evaluated map[tsRecKey]bool
	post      map[tsRecKey]bool
	stack     map[tsRecKey]int
	depth     int
	// argvWritten: the program writes the arguments it parses (GTS-28);
	// argvNames the names, per file, of the bindings that held
	// process.argv (checked in code the evaluator did not run).
	argvWritten bool
	argvNames   map[string]map[string]bool
	// loadsUnknown: a require or import() whose specifier is not a
	// literal, or of a module the pass cannot read.
	loadsUnknown bool
	// loadsHole: a module of the program loads a relative specifier that
	// names no repository file (GTS-39, EA-5).
	loadsHole bool
	programs  map[string]*tsObj
	files     map[string]bool
	// pre holds, per invocation, the values of the subexpressions an
	// event holding the first await evaluated before the suspension
	// (prefixEvent): its continuation reads them instead of evaluating
	// them again.
	pre     map[*tsEnv]map[*facts.TSExpr]tsVal
	preSpan facts.TSSpan
	// taken marks, per invocation, the calls already evaluated as the
	// operand of an await whose tree does not hold them.
	taken map[*tsEnv]map[int]bool
	// emitted holds the records already emitted (fmtKey).
	emitted map[string]bool
	// deferred are the continuations of async calls not awaited; inJob
	// marks the evaluation of one (after the synchronous code).
	deferred []tsContinuation
	inJob    bool
	// endJobs are the callbacks handed to the event loop or a promise
	// that end the process whenever they run (pass_typescript_jobs.go).
	endJobs []*tsEndJob
	// steps counts the record invocations; past tsStepBudget the program
	// is not followed further (every object opaque).
	steps int
	// ea1: code built at run time (eval, Function) in the program's
	// files: every claim rests on EA-1. decorated: decorators run code the
	// pass does not follow at class definitions (EA-5).
	ea1, decorated bool
	// ea5: every claim rests on EA-5 too: a built-in constructor is
	// handed to a call the pass does not follow (row TSS-B4).
	ea5 bool
	// ea7: every claim rests on EA-7 (the program runs as its source
	// reads): its bin runs output a build step the rows do not read
	// writes (stemMapped), a way of starting it the rows do not read
	// (launchOf: l.unread), or a second runner would matter for its order
	// or format (launchEA7, orderUnproven).
	ea7, launchEA7 bool
	errors         []tsProgError
	// mode is the module format the scripts and compiler options prove
	// (GTS-22, GTS-44); singletons the yargs 17.x singleton per installed
	// copy (EYA-K3).
	mode       tsCJSMode
	singletons map[string]*tsSingleton
	// builtBy maps a module loaded through mapped compiled output to that
	// output (GTS-46, loadSpec).
	builtBy map[string]string
	// serves: the program reaches an MCP SDK module; dispatches are the
	// commands whose handlers a later run evaluates, dispatch the one this
	// run evaluates (EMT-K4).
	serves     bool
	dispatches []*tsDispatch
	dispatch   *tsDispatch
}

// tsProgError is a startup throw the evaluator proved (CodeRegistrationError).
type tsProgError struct {
	file, msg string
	obj       *tsObj
}

type tsRecKey struct {
	file string
	rec  int
}

type tsConsKey struct {
	file  string
	rec   int
	owner int
	name  string
	role  string
}

// tsConsOwner is what resetCounting counts anew.
type tsConsOwner struct {
	file       string
	rec, owner int
}

// tsCtx is the context of one evaluation step.
type tsCtx struct {
	f   *tsFile
	rec int
	env *tsEnv
	// block is the block the expression is written in.
	block int
	// cond marks a step that may not run (a branch, a lazily evaluated
	// operand, after a conditional return); loop one that may run more
	// than once.
	cond, loop bool
	// owner is the expression owner (tsOwnerSpan index) being evaluated.
	owner int
	// seq marks an invocation whose suspensions are awaited in sequence
	// (the module body, an awaited async call).
	seq bool
	// refuse marks a step in a branch on the process entry that the pass
	// cannot decide in a program loading the module (GTS-43,
	// GTS-47..GTS-49): a library object it creates or uses is opaque.
	refuse bool
	// firmTry is the innermost try block of the running record that the
	// step lies in with no branch, loop or lazily evaluated operand
	// between them (0: none): a step there that always throws ends the
	// try block's body (its catch clause runs instead).
	firmTry int
	// catchable marks a step whose throw may not end the program: inside
	// a try or finally block of the running record or of a caller, in an
	// async function (a throw rejects its promise), in a continuation, or
	// in a function a library calls (GTS-41).
	catchable bool
}

// Event kinds of a record body.
const (
	evBind = iota
	evCall
	evStore
	evReturn
	evThrow
	evExportDefault
	// evShape is a statement outside the closed list of startup forms
	// (TSEntryFunc.Shapes, rows TSS-*).
	evShape
)

type tsEvent struct {
	kind  int
	idx   int
	span  facts.TSSpan
	block int
}

// tsOwnerSpan is one expression owner of a record (closed world): an
// occurrence of a name belongs to the smallest owner holding it.
type tsOwnerSpan struct {
	kind, idx int
	span      facts.TSSpan
}

// release drops the per-record tables prepare built; the next prepare
// builds them again from the payload, identical.
func (f *tsFile) release() {
	f.decl, f.events, f.reach, f.owners, f.referenced, f.tdz, f.freeReads = nil, nil, nil, nil, nil, nil, nil
	f.prepared = false
}

// prepare builds the per-record tables of a file once (until release).
func (f *tsFile) prepare() {
	if f.prepared {
		return
	}
	f.prepared = true
	n := len(f.e.Funcs)
	f.decl = make([]map[string][]int, n)
	f.events = make([][]tsEvent, n)
	f.reach = make([]map[int]bool, n)
	f.owners = make([][]tsOwnerSpan, n)
	f.referenced = make([]map[int]bool, n)
	f.tdz = make([]map[tsSlotKey]bool, n)
	f.freeReads = make([][]int, n)
	for i := range f.e.Funcs {
		r := &f.e.Funcs[i]
		decl := map[string][]int{}
		for _, b := range r.Bindings {
			if b.Kind == facts.TSBindAssign {
				continue
			}
			for _, name := range b.Names {
				decl[name] = append(decl[name], b.Scope)
				if b.TDZ {
					if f.tdz[i] == nil {
						f.tdz[i] = map[tsSlotKey]bool{}
					}
					f.tdz[i][tsSlotKey{b.Scope, name}] = true
				}
			}
		}
		for _, prm := range r.Params {
			for _, name := range prm.Names {
				decl[name] = append(decl[name], 0)
			}
		}
		if r.Kind != facts.TSFuncModule && r.Kind != facts.TSFuncArrow {
			decl["arguments"] = append(decl["arguments"], 0)
		}
		f.decl[i] = decl
		ref := map[int]bool{}
		mark := func(e *facts.TSExpr) { tsRefs(e, ref) }
		for _, c := range r.Calls {
			mark(&c.Call)
		}
		for _, b := range r.Bindings {
			mark(b.Iterable)
			mark(b.Pattern)
			mark(b.Value)
		}
		for _, s := range r.Stores {
			mark(&s.Target)
			mark(s.Value)
		}
		for _, v := range r.Returns {
			mark(v.Value)
		}
		for _, v := range r.Throws {
			mark(v.Value)
		}
		for _, prm := range r.Params {
			mark(prm.Default)
			mark(prm.Pattern)
		}
		f.referenced[i] = ref
		f.reach[i] = tsReachable(r.Flow)
	}
	// Object literal values and class heritage hold references into the
	// record they are written in.
	for oi := range f.e.Objects {
		rec := f.recordAt(f.e.Objects[oi].Span)
		for _, k := range f.e.Objects[oi].Keys {
			tsRefs(k.Value, f.referenced[rec])
			tsRefs(k.Key, f.referenced[rec])
		}
	}
	for _, c := range f.e.Classes {
		if c.Func > 0 {
			tsRefs(c.Heritage, f.referenced[c.Func-1])
		}
	}
	for _, m := range f.e.Modules {
		if m.Func > 0 && m.Func <= n {
			tsRefs(m.Value, f.referenced[m.Func-1])
		}
	}
	for i := range f.e.Funcs {
		r := &f.e.Funcs[i]
		var ev []tsEvent
		var owners []tsOwnerSpan
		// Statements outside the startup list first: the same span sorts
		// them before the events they hold (rows TSS-*).
		for j, sh := range r.Shapes {
			ev = append(ev, tsEvent{evShape, j, sh.Span, sh.Block})
		}
		// Calls first: an occurrence in a call and a binding of the same
		// span belongs to the call.
		for j, c := range r.Calls {
			owners = append(owners, tsOwnerSpan{evCall, j, c.Span})
			if !f.referenced[i][j+1] {
				ev = append(ev, tsEvent{evCall, j, c.Span, c.Block})
			}
		}
		for j, b := range r.Bindings {
			owners = append(owners, tsOwnerSpan{evBind, j, b.Span})
			if b.Kind == facts.TSBindImport || b.Kind == facts.TSBindFunction && b.Hoisted {
				continue
			}
			ev = append(ev, tsEvent{evBind, j, b.Span, b.Block})
		}
		for j, s := range r.Stores {
			owners = append(owners, tsOwnerSpan{evStore, j, s.Span})
			ev = append(ev, tsEvent{evStore, j, s.Span, s.Block})
		}
		for j, v := range r.Returns {
			owners = append(owners, tsOwnerSpan{evReturn, j, v.Span})
			ev = append(ev, tsEvent{evReturn, j, v.Span, v.Block})
		}
		for j, v := range r.Throws {
			owners = append(owners, tsOwnerSpan{evThrow, j, v.Span})
			ev = append(ev, tsEvent{evThrow, j, v.Span, v.Block})
		}
		if i == 0 {
			for j, m := range f.e.Modules {
				if m.Kind == facts.TSModExportDefault && m.Func <= 1 {
					owners = append(owners, tsOwnerSpan{evExportDefault, j, m.Span})
					ev = append(ev, tsEvent{evExportDefault, j, m.Span, m.Block})
				}
			}
		}
		sort.SliceStable(ev, func(a, b int) bool {
			if ev[a].span[0] != ev[b].span[0] || ev[a].span[1] != ev[b].span[1] {
				return tsSpanBefore(ev[a].span, ev[b].span)
			}
			// The same start: the wider event first (a binding before the
			// call that starts its value).
			return tsPosLE(ev[b].span[2], ev[b].span[3], ev[a].span[2], ev[a].span[3]) && ev[a].span != ev[b].span
		})
		// Smallest first: an owner holding another sorts after it.
		sort.SliceStable(owners, func(a, b int) bool {
			sa, sb := owners[a].span, owners[b].span
			la, lb := sa[2]-sa[0], sb[2]-sb[0]
			if la != lb {
				return la < lb
			}
			return sa[3]-sa[1] < sb[3]-sb[1]
		})
		f.events[i] = ev
		f.owners[i] = owners
		// The reads no event evaluates (a condition, a switch
		// discriminant, a loop's iterable): checked for the temporal dead
		// zone as the body runs past them (freeReadsBefore).
		var free []int
		for ui, u := range r.Uses {
			if f.tdzName(i, u.Block, u.Name) < 0 {
				continue
			}
			inside := false
			for _, o := range owners {
				if tsSpanWithin(u.Span, o.span) {
					inside = true
					break
				}
			}
			if !inside {
				free = append(free, ui)
			}
		}
		sort.SliceStable(free, func(a, b int) bool { return tsSpanBefore(r.Uses[free[a]].Span, r.Uses[free[b]].Span) })
		f.freeReads[i] = free
	}
}

// tdzSlot reports whether the binding name of scope in rec is a let,
// const, class or using binding (TSBinding.TDZ).
func (f *tsFile) tdzSlot(rec, scope int, name string) bool {
	f.prepare()
	return rec < len(f.tdz) && f.tdz[rec][tsSlotKey{scope, name}]
}

// tdzName returns the record declaring a name as seen from a block of rec
// when that declaration is a let, const, class or using binding, or -1.
func (f *tsFile) tdzName(rec, block int, name string) int {
	r, scope, ok := f.resolveName(rec, block, name)
	if !ok || r >= len(f.tdz) || !f.tdz[r][tsSlotKey{scope, name}] {
		return -1
	}
	return r
}

// freeReadsBefore checks the reads no event evaluates, written before
// span in the running invocation (from index *next on): one of a binding
// still in its temporal dead zone throws there (grammar rows TSG-103,
// TSG-230; review RT A1).
func (p *tsPass) freeReadsBefore(ctx tsCtx, next *int, span facts.TSSpan) {
	f := ctx.f
	f.prepare()
	r := &f.e.Funcs[ctx.rec]
	free := f.freeReads[ctx.rec]
	for *next < len(free) && !p.prog.dead {
		u := r.Uses[free[*next]]
		if !tsSpanBefore(u.Span, span) {
			return
		}
		*next++
		never, def, cond, loop, _ := p.blockState(f, ctx.rec, u.Block)
		if never || def || f.flowDead(ctx.rec, u.Span) {
			continue
		}
		rec, scope, _ := f.resolveName(ctx.rec, u.Block, u.Name)
		s := ctx.env.slot(rec, scope, u.Name)
		if s == nil || s.init {
			continue
		}
		uctx := ctx
		uctx.block = u.Block
		uctx.cond = ctx.cond || cond || p.prog.ended
		uctx.loop = ctx.loop || loop
		p.throwAt(uctx, "a read in the temporal dead zone")
	}
}

// recordAt returns the smallest record holding the span.
func (f *tsFile) recordAt(s facts.TSSpan) int {
	best := 0
	for i := 1; i < len(f.e.Funcs); i++ {
		if tsSpanWithin(s, f.e.Funcs[i].Span) && tsSpanWithin(f.e.Funcs[i].Span, f.e.Funcs[best].Span) {
			best = i
		}
	}
	return best
}

func tsRefs(e *facts.TSExpr, out map[int]bool) {
	if e == nil {
		return
	}
	if e.Kind == facts.TSRef {
		out[e.Ref] = true
	}
	tsRefs(e.Object, out)
	tsRefs(e.Index, out)
	for i := range e.Args {
		tsRefs(&e.Args[i], out)
	}
}

// tsReachable returns the flow nodes reachable from the entry.
func tsReachable(flow []facts.TSFlow) map[int]bool {
	seen := map[int]bool{0: true}
	stack := []int{0}
	for len(stack) > 0 {
		n := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, x := range flow[n].Next {
			if !seen[x] {
				seen[x] = true
				stack = append(stack, x)
			}
		}
	}
	return seen
}

// flowDead reports a span of a record that no control path reaches: the
// smallest flow node holding its start is unreachable.
func (f *tsFile) flowDead(rec int, s facts.TSSpan) bool {
	f.prepare()
	flow := f.e.Funcs[rec].Flow
	best := -1
	for i := 1; i < len(flow); i++ {
		fs := flow[i].Span
		if tsPosLE(fs[0], fs[1], s[0], s[1]) && tsPosLE(s[0], s[1], fs[2], fs[3]) {
			if best < 0 || tsSpanWithin(fs, flow[best].Span) {
				best = i
			}
		}
	}
	return best > 0 && !f.reach[rec][best]
}

// newEnv makes the environment of one invocation of a record.
func newEnv(f *tsFile, rec int, parent *tsEnv) *tsEnv {
	return &tsEnv{f: f, rec: rec, slots: map[tsSlotKey]*tsSlot{}, parent: parent}
}

// resolveName finds the record and scope that declare name as seen from
// block of rec (lexical scoping, TSG rows of bindings); ok false for a
// global.
func (f *tsFile) resolveName(rec, block int, name string) (int, int, bool) {
	f.prepare()
	for r := rec; ; {
		blocks := f.e.Funcs[r].Blocks
		scopes := f.decl[r][name]
		if len(scopes) > 0 {
			for b := block; ; b = blocks[b].Parent {
				for _, s := range scopes {
					if s == b {
						return r, b, true
					}
				}
				if b == 0 {
					break
				}
			}
		}
		if r == 0 {
			return 0, 0, false
		}
		block = f.e.Funcs[r].Block
		r = f.e.Funcs[r].Parent - 1
		if r < 0 {
			return 0, 0, false
		}
	}
}

// slot returns the slot of a resolved name in the environment chain,
// creating it uninitialised when the declaration has not run yet.
func (env *tsEnv) slot(rec, scope int, name string) *tsSlot {
	e := env
	for e != nil && e.rec != rec {
		e = e.parent
	}
	if e == nil {
		return nil
	}
	k := tsSlotKey{scope, name}
	s := e.slots[k]
	if s == nil {
		s = &tsSlot{f: e.f, rec: rec, scope: scope, name: name}
		e.slots[k] = s
	}
	return s
}

// lookup returns the slot of a name at the context's block, or nil for a
// global.
func (p *tsPass) lookup(ctx tsCtx, name string) *tsSlot {
	rec, scope, ok := ctx.f.resolveName(ctx.rec, ctx.block, name)
	if !ok {
		return nil
	}
	return ctx.env.slot(rec, scope, name)
}

// note records that the evaluator read one occurrence of name in the
// current owner with a role (closed world).
func (p *tsPass) note(ctx tsCtx, name, role string) {
	if ctx.owner < 0 {
		return
	}
	k := tsConsKey{ctx.f.path, ctx.rec, ctx.owner, name, role}
	owner := tsConsOwner{k.file, k.rec, k.owner}
	counting := p.prog.counting[owner]
	if counting == nil {
		counting = map[tsConsKey]int{}
		p.prog.counting[owner] = counting
	}
	counting[k]++
	if counting[k] > p.prog.consumed[k] {
		p.prog.consumed[k] = counting[k]
	}
}

// track marks a slot as holding a value the closed world checks.
func (p *tsPass) track(s *tsSlot, v tsVal) {
	if s == nil {
		return
	}
	objs := p.objsOf(v)
	if len(objs) == 0 && !(v.k == vFunc && p.funcUses(v.fn)) {
		return
	}
	if !s.tracked {
		s.tracked = true
		s.held = map[*tsObj]bool{}
		p.prog.slots = append(p.prog.slots, s)
	}
	for _, o := range objs {
		s.held[o] = true
	}
}

// objsOf returns the library objects a value is or holds.
func (p *tsPass) objsOf(v tsVal) []*tsObj {
	switch v.k {
	case vObj:
		return []*tsObj{v.obj}
	case vLib:
		if v.s == tsYargsSingleton {
			if sg := p.prog.singletons[p.singletonKey(v.file)]; sg != nil {
				return append([]*tsObj(nil), sg.all...)
			}
		}
		return nil
	case vArr:
		var out []*tsObj
		for _, x := range v.arr {
			out = append(out, p.objsOf(x)...)
		}
		return out
	case vObjLit:
		var out []*tsObj
		for _, k := range v.ol.order {
			out = append(out, p.objsOf(v.ol.vals[k])...)
		}
		return out
	}
	return nil
}

// funcUses reports a function whose record (or a record inside it) read
// a library object when it ran, or that names one it has not run yet.
func (p *tsPass) funcUses(fn *tsFuncVal) bool {
	if fn == nil {
		return false
	}
	for k, objs := range p.prog.recObjs {
		if k.file == fn.f.path && len(objs) > 0 && (k.rec == fn.rec || fn.f.inside(k.rec, fn.rec)) {
			return true
		}
	}
	return false
}

// inside reports record r nested in record outer.
func (f *tsFile) inside(r, outer int) bool {
	for r > 0 {
		r = f.e.Funcs[r].Parent - 1
		if r == outer {
			return true
		}
	}
	return false
}

// assign writes a value to a slot; a slot that held a library object and
// now holds something else, or a conditional write, makes the object
// uncertain (opaque).
func (p *tsPass) assign(ctx tsCtx, s *tsSlot, v tsVal, cond bool) {
	if s == nil {
		p.escape(v, "a write of a global")
		return
	}
	s.writes++
	p.noteArgv(s, v)
	if s.init && cond {
		v = p.merge(s.val, v)
	} else if s.init && s.val.k == vObj && (v.k != vObj || v.obj != s.val.obj) {
		p.opaque(s.val.obj, "the binding holding it is written")
	}
	s.val, s.init = v, true
	p.track(s, v)
}

// merge returns a value that is a or b; a library object that may be
// either becomes opaque.
func (p *tsPass) merge(a, b tsVal) tsVal {
	if a.k == vObj && b.k == vObj && a.obj == b.obj {
		return a
	}
	if a.k == b.k && a.k != vObj && a.k != vFunc && a.k != vObjLit && a.k != vArr && a.s == b.s && a.strKnown == b.strKnown && a.lib == b.lib {
		return a
	}
	if tsTrace != nil && (len(p.objsOf(a)) > 0 || len(p.objsOf(b)) > 0) {
		tsTrace(fmt.Sprintf("merge %d %d", a.k, b.k))
	}
	p.escape(a, "a value that may be another")
	p.escape(b, "a value that may be another")
	return tsUnknownVal
}

// escape marks the library objects a value holds opaque: they reach a
// place no row reads.
func (p *tsPass) escape(v tsVal, why string) {
	if v.k == vObjLit {
		// An object literal handed on may be changed before a row reads
		// it (Object.assign, a property write): it is no longer read.
		v.ol.bad = true
	}
	p.expose(v)
	for _, o := range p.objsOf(v) {
		p.opaque(o, why)
	}
	if v.k == vFunc {
		p.escapeFunc(v.fn, why)
	}
}

// escapeFunc marks the objects a function's records read opaque.
func (p *tsPass) escapeFunc(fn *tsFuncVal, why string) {
	for k, objs := range p.prog.recObjs {
		if k.file == fn.f.path && (k.rec == fn.rec || fn.f.inside(k.rec, fn.rec)) {
			for o := range objs {
				p.opaque(o, why)
			}
		}
	}
}

// escapeEA5 marks the objects a value holds as passed to a call the pass
// cannot follow: opaque in the fact tier, kept under EA-5.
func (p *tsPass) escapeEA5(v tsVal) {
	p.handOn(v)
	for _, o := range p.objsOf(v) {
		if !o.opaque {
			o.ea5 = true
		}
	}
	if v.k == vFunc {
		p.escapeFunc(v.fn, "a function handed to code the pass cannot follow")
	}
}

// handOn marks the object literals a value is or holds as handed to code
// the pass cannot follow.
func (p *tsPass) handOn(v tsVal) {
	switch v.k {
	case vObjLit:
		if v.ol.handed {
			return
		}
		v.ol.handed = true
		for _, k := range v.ol.order {
			p.handOn(v.ol.vals[k])
		}
	case vArr:
		for _, x := range v.arr {
			p.handOn(x)
		}
	}
}

// opaque marks a library object (and what hangs from it) as not read.
func (p *tsPass) opaque(o *tsObj, why string) {
	if o == nil || o.opaque {
		return
	}
	o.opaque, o.why = true, why
}

// unknownCall records a call the pass cannot follow (EA-5).
func (p *tsPass) unknownCall(ctx tsCtx, args []tsVal) {
	p.prog.unknownSeen = true
	p.unlistedAt("a call the pass does not follow")
	for _, a := range args {
		p.escapeEA5(a)
	}
}

// repoCallUnfollowed records a call of repository code the pass does not
// follow (a recursive call, a call through call/apply): what it does to
// process.argv handed to it is visible in the repository but not read
// (GTS-28). Code outside the repository reaches process.argv anyway; what
// it does to it is EA-6.
func (p *tsPass) repoCallUnfollowed(ctx tsCtx, args []tsVal) {
	for _, a := range args {
		if p.holdsArgv(a) {
			p.argvWrite("a repository function the pass does not follow is handed process.argv")
		}
	}
	p.unknownCall(ctx, args)
}

// --- programs and modules ---

// runProgram evaluates one entry file as its own process and emits its
// commands and tools.
func (p *tsPass) runProgram(entry string) {
	p.startProgram(entry)
	if tsTrace != nil {
		tsTrace(fmt.Sprintf("program %s cjs=%v", entry, p.prog.mode.cjs))
	}
	p.evalModule(entry)
	p.runDeferred()
	if tsTrace != nil && len(p.prog.objs) == 0 {
		p.emit()
	}
	if len(p.prog.objs) == 0 {
		return
	}
	p.closedWorld()
	p.emit()
	// The servers a command's handler starts (EMT-K4): one more run of the
	// program per command, in which the parse runs that handler.
	dispatches := p.prog.dispatches
	for i, d := range dispatches {
		if i >= tsDispatchBudget {
			break
		}
		p.runDispatch(entry, d)
	}
}

// tsDispatchBudget bounds the handler runs of one program (EMT-K4).
const tsDispatchBudget = 64

// tsDispatch is a command whose handler a program run evaluates (EMT-K4):
// the index of its root among the program's objects, its path, its
// record's identity and assumptions.
type tsDispatch struct {
	rootIdx     int
	path        []string
	id          string
	assumes     map[string]bool
	versionRead string
	// ran: the parse dispatched to the handler; start is the clock
	// before it ran.
	ran   bool
	start int
}

// runDispatch runs the program again; at its root event the parse calls
// the command's handler (commander's `_dispatchSubcommand` and yargs'
// `runCommand` call it during `parse`, before the parse returns): what
// that handler builds and connects is a server of the process when the
// command runs (EMT-K4).
func (p *tsPass) runDispatch(entry string, d *tsDispatch) {
	p.startProgram(entry)
	p.prog.dispatch = d
	if tsTrace != nil {
		tsTrace(fmt.Sprintf("dispatch %s %v", entry, d.path))
	}
	p.evalModule(entry)
	p.runDeferred()
	if !d.ran {
		return
	}
	p.closedWorld()
	p.emitDispatch(d)
}

// startProgram resets the program state for a run of entry.
func (p *tsPass) startProgram(entry string) {
	p.prog = &tsProg{entry: entry, mods: map[string]*tsMod{}, consumed: map[tsConsKey]int{}, counting: map[tsConsOwner]map[tsConsKey]int{},
		recObjs: map[tsRecKey]map[*tsObj]bool{}, taken: map[*tsEnv]map[int]bool{}, emitted: map[string]bool{}, evaluated: map[tsRecKey]bool{}, post: map[tsRecKey]bool{}, stack: map[tsRecKey]int{},
		programs: map[string]*tsObj{}, files: map[string]bool{}, singletons: map[string]*tsSingleton{}}
	p.prog.mode = p.cjsMode(entry)
	if p.mappedEntry[entry] {
		// The bin runs compiled output of the entry (GTS-16, GTS-46): its
		// format is the build's (GTS-51). A runner that compiles the
		// source another way too leaves the order unproven.
		switch bm := p.builtMode(entry); {
		case p.prog.mode == (tsCJSMode{}):
			p.prog.mode = bm
		case p.prog.mode.cjs != bm.cjs || bm.refused || bm.unproven:
			p.prog.mode.unproven = true
		}
	}
	if p.stemMapped[entry] {
		// The bin runs output a build step the rows do not read writes,
		// mapped by its stem (stemTarget): every claim rests on EA-7.
		p.prog.ea7 = true
	}
	p.prog.serves = p.servesMCP(entry)
	l := p.launchOf(entry)
	// Relative specifiers resolve as Node resolves them in a program
	// plain node runs as written (GTS-52); tsx, ts-node, other runners
	// and bundles add extensions their own way.
	p.prog.nodeRelative = !p.prog.mode.cjs && !p.mappedEntry[entry] && !p.stemMapped[entry]
	for r := range l.runners {
		if r != "node" {
			p.prog.nodeRelative = false
		}
	}
	if l.unread || len(l.runners) > 1 || l.preload {
		// Closed list 3d: the ways the repository starts the entry do not
		// prove one format and one order (orderUnproven, formatDependent).
		if tsTrace != nil {
			tsTrace("launch unread: " + l.why)
		}
		if l.unread {
			// A runner, option, loader or environment whose effect on the
			// code's meaning the rows do not read starts the program
			// (babel-node and any runner with a transform configuration
			// present or possible, an unread loader, a ts-node or tsx
			// option outside the read list): every claim rests on EA-7,
			// also where the order and format do not matter; a fact needs
			// ways the rows read completely (closed list 3d).
			p.prog.ea7 = true
		}
		switch mode, ok := p.launchReading(entry, l); {
		case l.preload:
			// A repository preload runs first and may write the
			// arguments: dispatch unproven, every claim on EA-3.
			p.prog.mode.unproven = true
			p.argvWrite("a repository preload")
			p.unlistedAt("a repository preload")
		case ok:
			// The ways the rows read agree: the program is read as they
			// read it, and where the order or format matters its claims
			// rest on EA-7 (the ways not read, or the other runners, start
			// it without changing the order or meaning of its code;
			// orderUnproven).
			if mode != p.prog.mode {
				// Read another way than every way together gave (a ts-node
				// reading beside a way not read): EA-7 in any case.
				p.prog.ea7 = true
			}
			p.prog.mode = mode
			p.prog.launchEA7 = true
		default:
			p.prog.mode.unproven = true
		}
	}
	if p.prog.mode.refused {
		// ts-node compiles it with a TypeScript release whose emit the
		// rows did not confirm (GTS-51): not claimed.
		p.prog.dead = true
	}
	if why := p.compilationDiffers(entry); why != "" {
		// The runner compiles the program with a configuration that is
		// not the one the resolver reads for its files (unit TF3).
		if tsTrace != nil {
			tsTrace("compiled with another configuration: " + why)
		}
		p.b.Tag("GTS-44")
		p.prog.dead = true
	}
	if m := p.mappedBy[entry]; p.mappedEntry[entry] && tsBundler(m.by) {
		if why := p.bundleDrops(entry); why != "" {
			// The bundle may leave out code the sources run (review TV2
			// A9): not claimed.
			if tsTrace != nil {
				tsTrace("bundle drops code: " + why)
			}
			p.b.Tag("GTS-46")
			p.prog.dead = true
		}
	}
	if p.linkFails(entry) {
		// The static import graph does not link (GTS-10): nothing runs.
		if tsTrace != nil {
			tsTrace("link error in the static import graph of " + entry)
		}
		p.prog.dead = true
	}
	if p.prog.mode.preloaded {
		// A package preloaded by the runner (`ts-node -r <package>`) runs
		// before the program, code the pass cannot follow (GTS-29: EA-5).
		p.prog.unknownSeen = true
	}
}

// servesMCP reports a program whose files (every module record, dynamic
// imports included) reach a module importing an MCP SDK's server modules
// (`@modelcontextprotocol/server`, `@modelcontextprotocol/sdk/server/...`):
// only such a program's command handlers can start a server (EMT-K4).
func (p *tsPass) servesMCP(entry string) bool {
	for f := range p.closureOf(entry) {
		for _, m := range p.files[f].e.Modules {
			if facts.TSEntryLibrary(m.Source) == tsServer || strings.HasPrefix(m.Source, tsSDK+"/server/") {
				return true
			}
		}
	}
	return false
}

// runDeferred runs the continuations of async calls nobody awaited, in
// the order they were left, after the program's synchronous code (they
// are later jobs). Two continuations pending at once may interleave at
// their awaits: their steps are conditional.
func (p *tsPass) runDeferred() {
	p.prog.inJob = true
	for len(p.prog.deferred) > 0 && !p.prog.dead {
		c := p.prog.deferred[0]
		p.prog.deferred = p.prog.deferred[1:]
		if tsTrace != nil {
			tsTrace(fmt.Sprintf("continuation %s rec %d from %d dead=%v steps=%d", c.ctx.f.path, c.ctx.rec, c.from, p.prog.dead, p.prog.steps))
		}
		if len(p.prog.deferred) > 0 {
			c.ctx.cond = true
		}
		// A throw in a later job rejects a promise or reaches the event
		// loop after the synchronous code (GTS-41).
		c.ctx.catchable = true
		if c.factory != nil {
			p.runFactory(c)
			continue
		}
		p.runEvents(c.ctx, c.from, c.condAfter, false, facts.TSSpan{})
	}
}

// module returns the program's instance of a file's module.
func (p *tsPass) module(file string) *tsMod {
	m := p.prog.mods[file]
	if m == nil {
		f := p.files[file]
		f.prepare()
		m = &tsMod{f: f, env: newEnv(f, 0, nil), exports: map[string]string{}, reexports: map[string]tsImport{}, cjsProps: map[string]tsVal{}}
		p.prog.mods[file] = m
		p.prog.files[file] = true
	}
	return m
}

// evalModule evaluates a module once per program: its static imports
// first, in order (post-order, GTS-10), then its body. A module reached
// again while it evaluates (a cycle) is left as it is.
func (p *tsPass) evalModule(file string) *tsMod {
	return p.evalModuleAt(file, tsCtx{})
}

// evalModuleAt evaluates a module first loaded by the step at: its body
// runs where it is loaded, so it is conditional, repeated or refused
// when that step is (a require in a branch).
func (p *tsPass) evalModuleAt(file string, at tsCtx) *tsMod {
	m := p.module(file)
	if m.state != 0 {
		return m
	}
	m.load = tsCtx{cond: at.cond, loop: at.loop, refuse: at.refuse, catchable: at.catchable || at.f != nil && at.f.inTry(at.rec, at.block)}
	m.state = 1
	f := m.f
	// Link: imports and re-exports, their modules evaluated first (ES
	// module order, GTS-10); in a program TypeScript compiles to CommonJS
	// (ts-node, GTS-44) each import is a require where it is written, and
	// `import x = require()` is one in every program (GTS-51).
	inPlace := p.prog.mode.cjs
	for i, rec := range f.e.Modules {
		switch rec.Kind {
		case facts.TSModImport, facts.TSModExportFrom, facts.TSModImportEquals:
			m.esm = m.esm || rec.Kind != facts.TSModImportEquals
			if rec.TypeOnly {
				continue
			}
			if rec.Func > 1 {
				continue
			}
			p.link(m, i, rec, inPlace || rec.Kind == facts.TSModImportEquals)
		case facts.TSModExport, facts.TSModExportDecl, facts.TSModExportDefault:
			m.esm = true
			for _, n := range rec.Names {
				local := n.Local
				if local == "" {
					local = n.Name
				}
				if !n.TypeOnly && !rec.TypeOnly {
					m.exports[n.Name] = local
				}
			}
		}
	}
	m.esm = m.esm || p.runtimeESM(f)
	p.runRecord(tsCtx{f: f, rec: 0, env: m.env, seq: true, owner: -1, cond: m.load.cond, loop: m.load.loop, refuse: m.load.refuse, catchable: m.load.catchable}, nil, nil)
	m.state = 2
	return m
}

// link binds the import bindings of one module record and evaluates the
// module it names (static imports run first).
func (p *tsPass) link(m *tsMod, i int, rec facts.TSEntryModule, inPlace bool) {
	f := m.f
	kind, target := p.loadSpec(f.path, rec.Source)
	imp := tsImport{file: f.path}
	switch kind {
	case tsModRepo:
		if inPlace {
			pl := &tsPendingLoad{span: rec.Span, target: target}
			m.pending = append(m.pending, pl)
			imp.mod, imp.pending = p.module(target), pl
			break
		}
		imp.mod = p.evalModuleAt(target, m.load)
		if rec.Kind == facts.TSModImport || rec.Kind == facts.TSModExportFrom {
			p.checkLinkListed(imp.mod, rec)
		}
	case tsModLibrary:
		imp.lib, imp.spec = tsLibKey(target), target
	case tsModData:
		if tsRuntimeImport(rec) {
			p.unlistedAt("a load of a data module")
		}
		imp.pkg = true
	default:
		if tsRuntimeImport(rec) {
			// Neither a repository module nor a read library (TSS-1).
			p.unlistedAt("a load of a module no row lists (" + rec.Source + ")")
		}
		imp.pkg = true
		if kind == tsModBuiltin {
			imp.lib = "node:" + target
		}
		if kind == tsModUnknown && rec.Source == "" {
			p.prog.loadsUnknown = true
		} else if kind == tsModUnknown && strings.HasPrefix(rec.Source, ".") {
			p.missingModule()
		}
	}
	if rec.Kind == facts.TSModExportFrom {
		if rec.Star && rec.Namespace == "" {
			m.stars = append(m.stars, imp)
			return
		}
		if rec.Namespace != "" {
			x := imp
			x.name = ""
			m.reexports[rec.Namespace] = x
			return
		}
		for _, n := range rec.Names {
			if n.TypeOnly {
				continue
			}
			x := imp
			x.name = n.Name
			m.reexports[n.Local] = x
			if n.Local == "" {
				m.reexports[n.Name] = x
			}
		}
		return
	}
	// Import bindings: TSBindImport bindings of the module body name the
	// record (Import = 1 + i).
	for _, b := range f.e.Funcs[0].Bindings {
		if b.Kind != facts.TSBindImport || b.Import != i+1 {
			continue
		}
		_ = b
	}
	bind := func(local, name string) {
		s := m.env.slot(0, 0, local)
		x := imp
		x.name = name
		s.imp, s.init, s.konst = &x, true, true
	}
	if rec.Namespace != "" {
		bind(rec.Namespace, "")
	}
	for _, n := range rec.Names {
		if n.TypeOnly {
			continue
		}
		local := n.Local
		if local == "" {
			local = n.Name
		}
		name := n.Name
		if rec.Kind == facts.TSModImportEquals {
			name = ""
		}
		bind(local, name)
	}
}

// tsLibKey normalises an admitted library specifier to its module key.
func tsLibKey(spec string) string {
	switch {
	case spec == "yargs/yargs":
		return "yargs"
	case strings.HasPrefix(spec, tsSDK+"/") && !strings.HasSuffix(spec, ".js"):
		return spec + ".js"
	}
	return spec
}

// tsLibOf returns the admitted library of a module key.
func tsLibOf(key string) string { return facts.TSEntryLibrary(key) }

// readImport returns the value an import binding reads now.
func (p *tsPass) readImport(imp *tsImport) tsVal {
	switch {
	case imp.mod != nil:
		if imp.name == "" {
			return tsVal{k: vNS, mod: imp.mod}
		}
		if imp.name == "default" && !imp.mod.esm {
			return p.cjsValue(imp.mod)
		}
		return p.exportOf(imp.mod, imp.name, 0)
	case imp.lib == tsYargs && imp.spec == "yargs/yargs" && (imp.name == "default" || imp.name == ""):
		// module.exports of yargs/yargs is the factory, also in CommonJS
		// (17.x `yargs` file: module.exports = Yargs), never the
		// singleton of index.cjs (EYA-K3).
		return tsVal{k: vLib, lib: tsYargs, s: "default", file: imp.file}
	case imp.lib != "" && !strings.HasPrefix(imp.lib, "node:"):
		return p.libExport(imp.lib, imp.file, imp.name)
	case strings.HasPrefix(imp.lib, "node:"):
		return tsVal{k: vGlobal, s: strings.TrimPrefix(imp.lib, "node:") + p.dotName(imp.name)}
	}
	return tsUnknownVal
}

func (p *tsPass) dotName(name string) string {
	if name == "" || name == "default" {
		return ""
	}
	return "." + name
}

// exportOf reads an export of a repository module (live binding).
func (p *tsPass) exportOf(m *tsMod, name string, depth int) tsVal {
	if depth > 16 {
		return tsUnknownVal
	}
	// A name whose resolution comes back to itself through re-exports
	// (review TV2 X1: Node's link fails, linkFails; the evaluator only
	// must not loop): unknown.
	key := tsExportKey{m.f.path, name}
	if p.prog.resolving[key] {
		return tsUnknownVal
	}
	if p.prog.resolving == nil {
		p.prog.resolving = map[tsExportKey]bool{}
	}
	p.prog.resolving[key] = true
	defer delete(p.prog.resolving, key)
	if !m.esm {
		if v, ok := m.cjsProps[name]; ok && m.cjs == nil {
			return v
		}
		if m.cjs != nil {
			return p.member(tsCtx{owner: -1}, *m.cjs, name)
		}
		return tsUnknownVal
	}
	if name == "default" && m.defaultV != nil {
		return *m.defaultV
	}
	if local, ok := m.exports[name]; ok {
		if rec, scope, ok := m.f.resolveName(0, 0, local); ok {
			s := m.env.slot(rec, scope, local)
			if s.imp != nil {
				return p.readImport(s.imp)
			}
			if !s.init {
				if tsTrace != nil {
					tsTrace(fmt.Sprintf("exportOf %s %s: not initialised (state %d)", m.f.path, name, m.state))
				}
				return tsUnknownVal
			}
			return s.val
		}
		return tsUnknownVal
	}
	if x, ok := m.reexports[name]; ok {
		return p.readImport(&x)
	}
	for _, star := range m.stars {
		if star.mod != nil {
			if v := p.exportOf(star.mod, name, depth+1); v.k != vUnknown {
				return v
			}
		} else if star.lib != "" {
			return p.libExport(star.lib, star.file, name)
		}
	}
	return tsUnknownVal
}

// cjsValue is what require() of a module returns.
func (p *tsPass) cjsValue(m *tsMod) tsVal {
	if m.cjs != nil {
		return *m.cjs
	}
	return tsVal{k: vNS, mod: m}
}

// --- records ---

// runRecord runs one invocation of a record: hoisted declarations, then
// its events in order. It returns the returned value and whether the
// invocation surely returned normally.
func (p *tsPass) runRecord(ctx tsCtx, args []tsVal, argProvided []bool) tsVal {
	f := ctx.f
	f.prepare()
	r := &f.e.Funcs[ctx.rec]
	key := tsRecKey{f.path, ctx.rec}
	p.prog.evaluated[key] = true
	p.prog.steps++
	if p.prog.steps > tsStepBudget {
		if tsTrace != nil && !p.prog.dead {
			tsTrace(fmt.Sprintf("budget at %s rec %d", ctx.f.path, ctx.rec))
		}
		if !p.prog.dead {
			for _, o := range p.prog.objs {
				p.opaque(o, "the program is too large to follow")
			}
		}
		p.prog.dead = true
		return tsUnknownVal
	}
	env := ctx.env
	// Hoisting (TSG-66, TSG-103): function declarations are bound at
	// entry, var bindings are undefined.
	for _, b := range r.Bindings {
		switch {
		case b.Kind == facts.TSBindFunction && b.Hoisted && b.Func > 0:
			for _, name := range b.Names {
				s := env.slot(ctx.rec, b.Scope, name)
				v := tsVal{k: vFunc, fn: &tsFuncVal{f: f, rec: b.Func - 1, env: env}}
				s.val, s.init = v, true
			}
		case b.Kind == facts.TSBindVar || b.Kind == facts.TSBindLoop && b.Decl == "var":
			for _, name := range b.Names {
				s := env.slot(ctx.rec, b.Scope, name)
				if !s.init {
					s.val, s.init = tsVal{k: vUndef}, true
				}
			}
		}
	}
	// A function that reads `arguments` may change its parameters
	// through it (sloppy mode, TSG-231) or hand them on: its arguments
	// are not followed.
	if ctx.rec > 0 && r.Kind != facts.TSFuncArrow {
		for _, u := range r.Uses {
			if u.Name == "arguments" {
				for _, a := range args {
					p.escape(a, "the arguments object of the function it is passed to")
				}
				break
			}
		}
	}
	// Parameters: an argument, or the default when it is missing or
	// undefined (TSG rows of defaults).
	for i, prm := range r.Params {
		var v tsVal
		provided := i < len(args) && (argProvided == nil || argProvided[i])
		if provided {
			v = args[i]
		}
		if prm.Rest {
			var rest []tsVal
			if i < len(args) {
				rest = append(rest, args[i:]...)
			}
			v = tsVal{k: vArr, arr: rest}
		} else if (!provided || v.k == vUndef) && prm.Default != nil {
			dctx := ctx
			dctx.block = prm.Block
			dctx.owner = -1
			if provided || len(args) <= i {
				v = p.eval(dctx, prm.Default)
			}
		} else if !provided {
			v = tsVal{k: vUndef}
		}
		if prm.Pattern != nil || len(prm.Names) != 1 {
			for _, name := range prm.Names {
				s := env.slot(ctx.rec, 0, name)
				s.val, s.init = tsUnknownVal, true
			}
			p.escape(v, "a destructured parameter")
			continue
		}
		s := env.slot(ctx.rec, 0, prm.Names[0])
		s.val, s.init = v, true
		p.noteArgv(s, v)
		p.track(s, v)
	}
	if r.Generator {
		// A generator call runs nothing (TSG-71).
		return tsUnknownVal
	}
	// The first suspension in evaluation order (grammar rows TSG-24,
	// TSG-206): an await suspends once its operand is evaluated, at the
	// end of its span, so the first to suspend is the one that ends first
	// (the inner of two nested awaits, the left of two in sequence). A
	// `for await` suspends at its first iteration: its span starts it.
	firstSuspend := facts.TSSpan{}
	hasSuspend := false
	if r.Async && !ctx.seq {
		for _, s := range r.Suspends {
			sp := s.Span
			if s.Kind != facts.TSSuspendAwait {
				sp = facts.TSSpan{sp[0], sp[1], sp[0], sp[1]}
			}
			if !hasSuspend || tsPosLE(sp[2], sp[3], firstSuspend[2], firstSuspend[3]) && !(sp[2] == firstSuspend[2] && sp[3] == firstSuspend[3] && tsSpanWithin(firstSuspend, sp)) {
				firstSuspend, hasSuspend = sp, true
			}
		}
	}
	return p.runEvents(ctx, 0, false, hasSuspend, firstSuspend)
}

// tsContinuation is what follows the first await of an async call that
// its caller does not await: it runs after the synchronous code of the
// program (a later job), in order.
//
// A factory job (factory set) is the call the server v2 stdio entry makes
// of the factory a program passed to serveStdio (EMT-K3): it runs after
// the program's synchronous code, when the connection's first message
// arrives, and connects the server the factory returns.
type tsContinuation struct {
	ctx       tsCtx
	from      int
	condAfter bool
	factory   *tsFuncVal
	ci        *tsCallInfo
}

// runEvents runs a record's events from index from on. An async
// invocation its caller does not await stops at its first suspension and
// leaves the rest as a continuation (runDeferred).
func (p *tsPass) runEvents(ctx tsCtx, from int, condAfter, hasSuspend bool, firstSuspend facts.TSSpan) tsVal {
	f := ctx.f
	r := &f.e.Funcs[ctx.rec]
	ret := tsVal{k: vUndef}
	returned := false
	var mod *tsMod
	if ctx.rec == 0 {
		if m := p.prog.mods[f.path]; m != nil && m.env == ctx.env && len(m.pending) > 0 {
			mod = m
		}
	}
	// The reads no event evaluates are checked only in an invocation
	// that runs from its start without suspending.
	checkFree := from == 0 && !hasSuspend
	nextFree := 0
	skipTo := 0
	// cuts are the try blocks whose body an always-throwing step ended.
	var cuts []int
	defer func() {
		if c := p.prog.cut; c != nil && c.env == ctx.env && c.rec == ctx.rec {
			p.prog.cut = nil
		}
	}()
	for i, ev := range f.events[ctx.rec] {
		if i < from || i <= skipTo && skipTo > 0 {
			continue
		}
		if i > from && p.prog.pre[ctx.env] != nil {
			// The resumed event is done: its prefix values are spent.
			delete(p.prog.pre, ctx.env)
		}
		if mod != nil {
			p.loadPending(mod, ev.span)
		}
		if checkFree {
			p.freeReadsBefore(ctx, &nextFree, ev.span)
		}
		if p.prog.dead {
			break
		}
		// The first await suspends once its operand is evaluated (ECMA-262
		// evaluation order, review TF2 follow-up): an event that ends
		// before the await or lies inside its operand runs before the
		// suspension; an event holding the await runs its operands up to
		// the await and the await's operand now (prefix), the rest of it
		// (the call itself, later operands) in the continuation; every
		// later event is the continuation.
		if hasSuspend && !tsSpanEndsBefore(ev.span, firstSuspend) && !tsSpanWithin(ev.span, firstSuspend) {
			if ev.kind == evShape {
				p.unlistedAt("a statement outside the startup list (" + r.Shapes[ev.idx].Form + ")")
			}
			if tsSpanWithin(firstSuspend, ev.span) {
				if ectx, ok := p.eventCtx(ctx, ev, condAfter); ok {
					p.prefixEvent(ectx, ev)
					if p.prog.dead {
						break
					}
				}
			}
			cont := ctx
			cont.seq = true
			p.prog.deferred = append(p.prog.deferred, tsContinuation{ctx: cont, from: i, condAfter: condAfter})
			// The caller gets a promise.
			return tsUnknownVal
		}
		block := ev.block
		if ev.kind == evBind {
			// A logical assignment's binding sits in its value's lazy
			// block: the assignment itself runs where the statement is.
			if b := r.Bindings[ev.idx]; b.Kind == facts.TSBindAssign && (b.Op == "&&=" || b.Op == "||=" || b.Op == "??=") {
				if k := r.Blocks[block].Kind; block > 0 && (k == facts.TSBlockAnd || k == facts.TSBlockOr || k == facts.TSBlockNullish) {
					block = r.Blocks[block].Parent
				}
			}
		}
		never, def, cond, loop, refuse := p.blockState(f, ctx.rec, block)
		if never || def || f.flowDead(ctx.rec, ev.span) || tsCutHolds(f, ctx.rec, cuts, ev.block) {
			continue
		}
		if cond {
			// A branch, lazy operand or loop the pass does not decide (row
			// TSS-13): what runs in it, and after it, is no startup form.
			p.unlistedAt("a branch the pass does not decide")
		}
		ectx := ctx
		ectx.block = ev.block
		ectx.cond = ctx.cond || cond || condAfter || p.prog.ended
		ectx.loop = ctx.loop || loop
		ectx.refuse = ctx.refuse || refuse
		ectx.owner = p.ownerIndex(f, ctx.rec, ev.kind, ev.idx)
		ectx.firmTry = f.firmTryOf(ctx.rec, ev.block)
		ectx.catchable = ctx.catchable || f.inTry(ctx.rec, ev.block)
		if i != from || p.prog.pre[ctx.env] == nil {
			// A resumed event keeps the occurrences its prefix counted.
			p.resetCounting(f, ctx.rec, ectx.owner)
		}
		switch ev.kind {
		case evShape:
			p.unlistedAt("a statement outside the startup list (" + r.Shapes[ev.idx].Form + ")")
		case evBind:
			if b := &r.Bindings[ev.idx]; b.Kind == facts.TSBindLoop && b.Iterable != nil {
				if n := p.forOf(ctx, i, b); n > 0 {
					skipTo = i + n
					continue
				}
			}
			p.evalBinding(ectx, &r.Bindings[ev.idx])
		case evCall:
			if p.prog.taken[ctx.env][ev.idx] {
				continue
			}
			p.evalCallEntry(ectx, ev.idx)
		case evStore:
			p.evalStore(ectx, &r.Stores[ev.idx])
		case evReturn:
			var v tsVal
			if r.Returns[ev.idx].Value != nil {
				v = p.valueOf(ectx, r.Returns[ev.idx].Value, r.Returns[ev.idx].Span)
			} else {
				v = tsVal{k: vUndef}
			}
			// Whether this invocation returns here depends on its own
			// branches only (the caller's conditions apply to the call).
			if !(cond || condAfter) {
				if returned {
					ret = p.merge(ret, v)
				} else {
					ret = v
				}
				return ret
			}
			if returned {
				ret = p.merge(ret, v)
			} else {
				ret, returned = v, true
			}
			condAfter = true
		case evThrow:
			if r.Throws[ev.idx].Value != nil {
				v := p.eval(ectx, r.Throws[ev.idx].Value)
				p.escape(v, "a thrown value")
			}
			if f.caught(ctx.rec, ev.block) {
				// Caught by its own try's catch clause: the program goes on
				// after the try statement (the catch's own steps decide
				// whether it ends; review RT C3); a throw the try block's
				// body always reaches ends that body.
				if ectx.firmTry > 0 && f.tryOf(ctx.rec, ev.block) == ectx.firmTry {
					cuts = append(cuts, ectx.firmTry)
					p.prog.cutRegions = append(p.prog.cutRegions, tsCutRegion{f.path, ctx.rec, ectx.firmTry, ev.span})
				}
				continue
			}
			p.end(ectx, false)
			if p.prog.dead {
				return tsUnknownVal
			}
		case evExportDefault:
			mrec := f.e.Modules[ev.idx]
			if mrec.Value != nil {
				v := p.eval(ectx, mrec.Value)
				if m := p.prog.mods[f.path]; m != nil {
					m.defaultV = &v
					if v.k == vObj || v.k == vFunc {
						// An export default value is read by importers only
						// through their bindings (checked there).
						_ = m
					}
				}
			}
		}
		if c := p.prog.cut; c != nil && c.env == ctx.env && c.rec == ctx.rec {
			// A step of this event always throws inside a try block's
			// body (throwAt): the rest of that body does not run.
			cuts = append(cuts, c.block)
			p.prog.cutRegions = append(p.prog.cutRegions, tsCutRegion{f.path, ctx.rec, c.block, ev.span})
			p.prog.cut = nil
		}
	}
	if mod != nil && !p.prog.dead {
		p.loadPending(mod, facts.TSSpan{1 << 30, 0, 1 << 30, 0})
	}
	if checkFree && !p.prog.dead {
		p.freeReadsBefore(ctx, &nextFree, facts.TSSpan{1 << 30, 0, 1 << 30, 0})
	}
	if returned {
		// Some path returned: the value is uncertain unless every path did.
		if tsTrace != nil && len(p.objsOf(ret)) > 0 {
			tsTrace(fmt.Sprintf("returned-merge %s rec %d", ctx.f.path, ctx.rec))
		}
		return p.merge(ret, tsVal{k: vUndef})
	}
	return ret
}

// loadPending runs the in-place imports of a module written before the
// event at span (GTS-51): each loads its module as require() does.
func (p *tsPass) loadPending(m *tsMod, span facts.TSSpan) {
	for _, pl := range m.pending {
		if pl.done || !tsSpanBefore(pl.span, span) || p.prog.dead {
			continue
		}
		pl.done = true
		if p.prog.mods[pl.target] == nil || p.prog.mods[pl.target].state == 0 {
			p.module(pl.target).viaRequire = true
		}
		p.evalModuleAt(pl.target, m.load)
	}
}

// forOf runs a `for ... of` loop whose binding is event i of the running
// record: the iterable is evaluated where the loop starts (its outer
// block); a loop over an array the evaluator knows completely, settled in
// the program (built from array literals, never written, handed on or
// aliased where the pass does not read it), whose body cannot leave an
// iteration early, is unrolled: the body's events run once per element,
// in order, with the loop binding set to it (ECMA-262 ForIn/OfBodyEvaluation
// over an array's iterator; review RT recoverable losses, umami). It
// returns the number of body events it ran (0: the loop is read as a loop
// by the caller, the iterable already evaluated and escaped).
func (p *tsPass) forOf(ctx tsCtx, i int, b *facts.TSBinding) int {
	f := ctx.f
	r := &f.e.Funcs[ctx.rec]
	loopBlock := b.Block
	outer := r.Blocks[loopBlock].Parent
	never, _, cond, loop, refuse := p.blockState(f, ctx.rec, outer)
	if never {
		return 0
	}
	octx := ctx
	octx.block = outer
	octx.cond = ctx.cond || cond || p.prog.ended
	octx.loop = ctx.loop || loop
	octx.refuse = ctx.refuse || refuse
	octx.owner = p.ownerIndex(f, ctx.rec, evBind, i)
	it := p.eval(octx, b.Iterable)
	// The body's events: those after the binding inside the loop block.
	events := f.events[ctx.rec]
	n := 0
	for j := i + 1; j < len(events); j++ {
		if !f.blockWithin(ctx.rec, events[j].block, loopBlock) {
			break
		}
		n++
	}
	if tsTrace != nil {
		tsTrace(fmt.Sprintf("for-of %s: iterable kind=%d open=%v n=%d srcs=%v jumps=%v", f.path, it.k, it.open, len(it.arr), it.srcs, b.Jumps))
	}
	unroll := it.k == vArr && !it.open && !b.Jumps && b.Pattern == nil && len(b.Names) == 1 && (b.Decl == "const" || b.Decl == "let") &&
		len(it.arr) <= 64 && p.arraySettled(it, f, b)
	if !unroll {
		p.escape(it, "a loop's iterable")
		return 0
	}
	for _, el := range it.arr {
		if p.prog.dead {
			break
		}
		s := ctx.env.slot(ctx.rec, b.Scope, b.Names[0])
		s.val, s.init, s.konst = el, true, b.Decl == "const"
		s.writes++
		p.track(s, el)
		for j := i + 1; j <= i+n; j++ {
			if p.prog.dead {
				break
			}
			p.runBodyEvent(octx, j, loopBlock)
		}
	}
	return n
}

// blockWithin reports block inner inside block outer (or equal).
func (f *tsFile) blockWithin(rec, inner, outer int) bool {
	blocks := f.e.Funcs[rec].Blocks
	for b := inner; ; b = blocks[b].Parent {
		if b == outer {
			return true
		}
		if b == 0 {
			return false
		}
	}
}

// runBodyEvent runs one event of an unrolled loop body (a binding, call
// or store: the body holds no return or throw, Jumps) in the loop's
// outer context, with the conditions of its own blocks inside the loop.
func (p *tsPass) runBodyEvent(octx tsCtx, j, loopBlock int) {
	f := octx.f
	r := &f.e.Funcs[octx.rec]
	ev := f.events[octx.rec][j]
	// The blocks inside the loop decide; the loop block itself adds no
	// condition here: the iteration runs.
	never, def, cond, loop, refuse := p.blockStateBelow(f, octx.rec, ev.block, loopBlock)
	if never || def || f.flowDead(octx.rec, ev.span) {
		return
	}
	ectx := octx
	ectx.block = ev.block
	ectx.cond = octx.cond || cond
	ectx.loop = octx.loop || loop
	ectx.refuse = octx.refuse || refuse
	ectx.owner = p.ownerIndex(f, octx.rec, ev.kind, ev.idx)
	p.resetCounting(f, octx.rec, ectx.owner)
	switch ev.kind {
	case evBind:
		p.evalBinding(ectx, &r.Bindings[ev.idx])
	case evCall:
		if !p.prog.taken[octx.env][ev.idx] {
			p.evalCallEntry(ectx, ev.idx)
		}
	case evStore:
		p.evalStore(ectx, &r.Stores[ev.idx])
	}
}

// arraySettled reports an array whose every source binding (a const of a
// module body bound to an array literal, tsVal.srcs) occurs, in every
// file of the program, only where it cannot be written or aliased: as a
// spread operand, under typeof or in a comparison, as the receiver of a
// method that only reads an array, a property read of it, or inside the
// iterable of the loop being unrolled (also through the local names of
// the imports that bring it into another file).
func (p *tsPass) arraySettled(v tsVal, loopFile *tsFile, loop *facts.TSBinding) bool {
	if len(v.srcs) == 0 {
		return false
	}
	type origin struct{ file, name string }
	names := map[string]map[string]bool{} // file -> local names
	for _, src := range v.srcs {
		if names[src.file] == nil {
			names[src.file] = map[string]bool{}
		}
		names[src.file][src.name] = true
	}
	// The local names of imports of a source in the program's files.
	for file := range p.prog.files {
		f := p.files[file]
		for _, m := range f.e.Modules {
			if m.Kind != facts.TSModImport && m.Kind != facts.TSModExportFrom {
				continue
			}
			target := p.resolveRepo(file, m.Source)
			for _, src := range v.srcs {
				if target != src.file {
					continue
				}
				if m.Namespace != "" || m.Star {
					return false
				}
				for _, nm := range m.Names {
					if nm.Name == src.name {
						local := nm.Local
						if local == "" {
							local = nm.Name
						}
						if names[file] == nil {
							names[file] = map[string]bool{}
						}
						names[file][local] = true
					}
				}
			}
		}
	}
	for file, local := range names {
		f := p.files[file]
		if f == nil {
			return false
		}
		for ri := range f.e.Funcs {
			for _, u := range f.e.Funcs[ri].Uses {
				if !local[u.Name] {
					continue
				}
				if f == loopFile && loop.IterSpan != nil && tsSpanWithin(u.Span, *loop.IterSpan) {
					continue
				}
				switch {
				case u.Ctx == facts.TSCtxSpread || u.Ctx == facts.TSCtxTypeof || u.Ctx == facts.TSCtxCompare:
				case u.Ctx == facts.TSCtxCallee && len(u.Path) == 1 && tsArgvReads[u.Path[0]]:
				case u.Ctx == facts.TSCtxRead && len(u.Path) > 0:
				default:
					return false
				}
			}
		}
	}
	return true
}

// ownerIndex returns the index of an event's expression owner.
func (p *tsPass) ownerIndex(f *tsFile, rec, kind, idx int) int {
	f.prepare()
	for i, o := range f.owners[rec] {
		if o.kind == kind && o.idx == idx {
			return i
		}
	}
	return -1
}

// resetCounting starts a new evaluation of an owner: its occurrence
// counts restart (the maximum over evaluations is kept).
func (p *tsPass) resetCounting(f *tsFile, rec, owner int) {
	delete(p.prog.counting, tsConsOwner{f.path, rec, owner})
}

// valueOf evaluates a binding's or return's value. An await whose tree
// lost its operand (the capture keeps the awaited call as a call of its
// own) is the awaited call inside the span.
func (p *tsPass) valueOf(ctx tsCtx, e *facts.TSExpr, span facts.TSSpan) tsVal {
	if e != nil && e.Kind == facts.TSAwait && e.Object == nil {
		r := &ctx.f.e.Funcs[ctx.rec]
		for i, c := range r.Calls {
			if c.Awaited && tsSpanWithin(c.Span, span) && !ctx.f.referenced[ctx.rec][i+1] && !p.prog.taken[ctx.env][i] {
				if p.prog.taken[ctx.env] == nil {
					p.prog.taken[ctx.env] = map[int]bool{}
				}
				p.prog.taken[ctx.env][i] = true
				v := p.evalCallEntry(ctx, i)
				if v.k == vObj || v.k == vNS || v.k == vLib {
					return v
				}
				return tsUnknownVal
			}
		}
	}
	return p.eval(ctx, e)
}

// evalBinding runs one declaration or assignment of names.
func (p *tsPass) evalBinding(ctx tsCtx, b *facts.TSBinding) {
	switch b.Kind {
	case facts.TSBindAssign:
		if len(b.Names) != 1 || b.Pattern != nil {
			if b.Value != nil {
				p.escape(p.eval(ctx, b.Value), "a destructuring assignment")
			}
			for _, name := range b.Names {
				p.note(ctx, name, "target")
				p.assign(ctx, p.lookup(ctx, name), tsUnknownVal, true)
			}
			return
		}
		name := b.Names[0]
		s := p.lookup(ctx, name)
		p.note(ctx, name, "target")
		if s == nil && name == "process" {
			// The global process replaced (GTS-28).
			p.argvWrite("eval:2")
		}
		cur := tsUnknownVal
		if s != nil && s.init {
			cur = s.val
		}
		// The block of a logical assignment is its value's lazy block: the
		// assignment itself runs where the statement is.
		bctx := ctx
		switch b.Op {
		case "&&=", "||=", "??=":
			if s != nil && s.init {
				p.note(ctx, name, "read")
			}
			var decide int8
			switch b.Op {
			case "&&=":
				decide = cur.truth()
			case "||=":
				decide = -cur.truth()
			case "??=":
				decide = cur.nullish()
			}
			if decide == -1 {
				return
			}
			if decide == 0 {
				bctx.cond = true
				bctx.firmTry = 0
			}
			v := p.eval(bctx, b.Value)
			p.assign(ctx, s, v, bctx.cond)
			return
		case "=":
			v := p.eval(ctx, b.Value)
			p.assign(ctx, s, v, ctx.cond)
			return
		}
		if b.Value != nil {
			p.escape(p.eval(ctx, b.Value), "a compound assignment")
		}
		p.escape(cur, "a compound assignment")
		p.assign(ctx, s, tsUnknownVal, ctx.cond)
	case facts.TSBindVar, facts.TSBindLet, facts.TSBindConst, facts.TSBindUsing, facts.TSBindAwaitUsing:
		v := tsVal{k: vUndef}
		if b.Value != nil {
			v = p.valueOf(ctx, b.Value, b.Span)
		}
		if b.Pattern != nil || len(b.Names) != 1 {
			p.destructure(ctx, b, v)
			return
		}
		s := ctx.env.slot(ctx.rec, b.Scope, b.Names[0])
		if b.Kind == facts.TSBindVar && s.init && s.writes > 0 {
			p.assign(ctx, s, v, ctx.cond)
			return
		}
		if ctx.loop {
			p.escape(v, "a binding in a loop")
		}
		s.konst = b.Kind == facts.TSBindConst
		if b.Kind != facts.TSBindConst && b.Kind != facts.TSBindVar {
			s.konst = false
		}
		if v.k == vArr && s.konst && ctx.rec == 0 && b.Value != nil && b.Value.Kind == facts.TSArray && !ctx.loop {
			// A const of the module body bound to an array literal: its
			// occurrences decide whether a loop over it may be unrolled.
			v.srcs = append(append([]tsArrSrc(nil), v.srcs...), tsArrSrc{ctx.f.path, b.Names[0]})
		}
		s.val, s.init = v, true
		s.writes++
		p.noteArgv(s, v)
		p.track(s, v)
	case facts.TSBindClass:
		for _, name := range b.Names {
			s := ctx.env.slot(ctx.rec, b.Scope, name)
			s.val, s.init = tsUnknownVal, true
		}
	case facts.TSBindLoop, facts.TSBindCatch, facts.TSBindEnum, facts.TSBindNamespace:
		if b.Value != nil {
			p.escape(p.eval(ctx, b.Value), "a loop or catch binding")
		}
		for _, name := range b.Names {
			s := ctx.env.slot(ctx.rec, b.Scope, name)
			s.val, s.init = tsUnknownVal, true
		}
	case facts.TSBindFunction:
		// A function declaration that is not hoisted (block level in
		// strict code): bound where it is.
		for _, name := range b.Names {
			s := ctx.env.slot(ctx.rec, b.Scope, name)
			if b.Func > 0 {
				s.val, s.init = tsVal{k: vFunc, fn: &tsFuncVal{f: ctx.f, rec: b.Func - 1, env: ctx.env}}, true
			}
		}
	}
}

// destructure binds the names of a pattern. Properties of a library
// namespace (`const { Command } = require("commander")`) and of object
// literals are read; anything else binds unknown values.
func (p *tsPass) destructure(ctx tsCtx, b *facts.TSBinding, v tsVal) {
	props := map[string]string{} // local -> key
	plain := b.Pattern != nil && b.Pattern.Kind == facts.TSObjectPattern
	if b.Pattern != nil && b.Pattern.Kind == facts.TSObjectPattern {
		for _, a := range b.Pattern.Args {
			if a.Kind == facts.TSPatternProp && a.Name != "" && a.Object != nil && a.Object.Kind == facts.TSIdent && len(a.Args) == 0 {
				props[a.Object.Name] = a.Name
			} else {
				plain = false
			}
		}
	}
	if plain && v.k == vObj && len(props) == len(b.Names) && len(props) > 0 {
		// `const { argv } = y`: each key is a property read of the object
		// in pattern order (ECMA-262 PropertyBindingInitialization): the
		// read rows decide (yargs `argv` parses, EYA-K1); a key no row
		// reads makes the object opaque (objMember).
		for _, a := range b.Pattern.Args {
			val := p.member(ctx, v, a.Name)
			s := ctx.env.slot(ctx.rec, b.Scope, a.Object.Name)
			s.val, s.init, s.konst = val, true, b.Kind == facts.TSBindConst
			s.writes++
			p.track(s, val)
		}
		return
	}
	if !plain || v.k != vLib && v.k != vNS && v.k != vObjLit {
		// Only a plain pattern over a library, a module namespace or an
		// object literal is a startup form (TSS-5): any other value may be
		// null or undefined (a TypeError) or run a getter.
		p.unlistedAt("a destructuring the pass does not read")
	}
	for _, name := range b.Names {
		s := ctx.env.slot(ctx.rec, b.Scope, name)
		val := tsUnknownVal
		if key, ok := props[name]; ok && (v.k == vLib || v.k == vNS || v.k == vObjLit || v.k == vGlobal) {
			val = p.member(ctx, v, key)
		}
		s.val, s.init, s.konst = val, true, b.Kind == facts.TSBindConst
		s.writes++
		p.track(s, val)
	}
	if v.k == vObj || v.k == vArr || v.k == vObjLit {
		p.escape(v, "a destructured value")
	}
}

// evalStore runs a write to a property or a delete.
func (p *tsPass) evalStore(ctx tsCtx, s *facts.TSEntryStore) {
	var v tsVal
	if s.Value != nil {
		v = p.eval(ctx, s.Value)
	}
	t := &s.Target
	// CommonJS exports (GTS-11): module.exports = v, exports.x = v,
	// module.exports.x = v.
	if p.runtimeESM(ctx.f) {
		// No store is a startup form in an ES module (`exports` and
		// `module` are not defined there; TSS-18).
		p.unlistedAt("a store in an ES module")
	}
	if m := p.prog.mods[ctx.f.path]; m != nil && s.Op == "=" {
		if t.Kind == facts.TSMember && t.Name == "exports" && tsIsName(t.Object, "module") && p.lookup(ctx, "module") == nil {
			vv := v
			m.cjs = &vv
			p.trackExport(v)
			return
		}
		if t.Kind == facts.TSMember && (tsIsName(t.Object, "exports") && p.lookup(ctx, "exports") == nil ||
			t.Object != nil && t.Object.Kind == facts.TSMember && t.Object.Name == "exports" && tsIsName(t.Object.Object, "module") && p.lookup(ctx, "module") == nil) {
			if m.cjs != nil && t.Object.Kind == facts.TSMember && p.storeMayRunCode(*m.cjs, t.Name) {
				// module.exports was replaced by an object whose key may
				// be an accessor: the store runs its setter (review TV2
				// A5): no startup form.
				p.unlistedAt("a store on module.exports that may run a setter")
			}
			m.cjsProps[t.Name] = v
			p.trackExport(v)
			return
		}
	}
	// A write of the arguments the program parses (GTS-28): through
	// process.argv or a binding holding it (`argv[2] = ..`,
	// `argv.length = 0`), of process.argv itself (`process.argv = ..`,
	// through an alias of process or globalThis.process), or a store of
	// process.argv where the pass does not read it.
	if base, ok := p.storeBase(ctx, t.Object); ok {
		if base.k == vArgv || base.k == vGlobal && base.s == "process" && tsMemberName(t) == "argv" {
			p.argvWrite("eval:3")
		}
	}
	if p.holdsArgv(v) {
		p.argvWrite("eval:4")
	}
	// A write through a library object, or of one, is not read.
	if root := tsRootExpr(t); root != nil && root.Kind == facts.TSIdent {
		sl := p.lookup(ctx, root.Name)
		switch {
		case t.Object == root && sl != nil && sl.init && sl.imp == nil && tsNullishKnown(sl.val),
			t.Object == root && sl == nil && root.Name == "undefined":
			// A property write on null or undefined: a TypeError (review
			// RT A11).
			p.throwAt(ctx, "a property write on null or undefined")
			return
		case sl != nil && !sl.init && sl.f != nil && sl.f.tdzSlot(sl.rec, sl.scope, sl.name),
			sl == nil && p.undeclared(root.Name):
			// The object is read in its temporal dead zone, or names no
			// binding at all: a ReferenceError.
			p.throwAt(ctx, "a write through a name that is not initialised")
			return
		}
		if sl != nil && sl.init {
			p.escape(sl.val, "a property of it is written")
		} else if sl == nil && root.Name == "process" && t.Object != nil && t.Object.Kind == facts.TSMember && t.Object.Name == "argv" ||
			sl == nil && root.Name == "process" && t.Kind == facts.TSMember && t.Name == "argv" {
			p.argvWrite("eval:5")
		}
	} else {
		p.escape(p.eval(ctx, t.Object), "a property of it is written")
	}
	p.escape(v, "stored in a property")
}

// argvWrite records a write of the program's arguments (GTS-28).
func (p *tsPass) argvWrite(why string) {
	if tsTrace != nil && !p.prog.argvWritten {
		tsTrace("argv written: " + why)
	}
	p.prog.argvWritten = true
}

// storeBase returns the value of a store target's object without noting
// occurrences or throwing: a name's current value or global, and the
// properties read from it (member reads the pass models).
func (p *tsPass) storeBase(ctx tsCtx, e *facts.TSExpr) (tsVal, bool) {
	if e == nil {
		return tsVal{}, false
	}
	switch e.Kind {
	case facts.TSIdent:
		s := p.lookup(ctx, e.Name)
		if s == nil {
			switch e.Name {
			case "process", "globalThis", "global":
				return tsVal{k: vGlobal, s: e.Name}, true
			}
			return tsVal{}, false
		}
		if s.imp != nil {
			return p.readImport(s.imp), true
		}
		if !s.init {
			return tsVal{}, false
		}
		return s.val, true
	case facts.TSMember, facts.TSIndex:
		base, ok := p.storeBase(ctx, e.Object)
		if !ok {
			return tsVal{}, false
		}
		name := tsMemberName(e)
		if name == "" {
			if base.k == vArgv {
				return tsVal{k: vInert}, true
			}
			return tsVal{}, false
		}
		switch base.k {
		case vGlobal, vObjLit, vNS:
			return p.member(tsCtx{f: ctx.f, rec: ctx.rec, env: ctx.env, owner: -1}, base, name), true
		case vArgv:
			return tsVal{k: vInert}, true
		}
	}
	return tsVal{}, false
}

// tsMemberName is the property a member or literal index expression
// names ("" for a computed one).
func tsMemberName(e *facts.TSExpr) string {
	if e == nil {
		return ""
	}
	if e.Kind == facts.TSMember {
		return e.Name
	}
	if e.Kind == facts.TSIndex && e.Index != nil && (e.Index.Kind == facts.TSString || e.Index.Kind == facts.TSNumber) {
		return e.Index.Value
	}
	return ""
}

// holdsArgv reports a value that is process.argv, holds it (an array or
// object literal element) or is process itself (its argv may be replaced
// through it).
func (p *tsPass) holdsArgv(v tsVal) bool {
	return p.holdsArgvArray(v) || v.k == vGlobal && (v.s == "process" || v.s == "globalThis" || v.s == "global")
}

// holdsArgvArray reports process.argv itself or a literal holding it.
func (p *tsPass) holdsArgvArray(v tsVal) bool {
	switch v.k {
	case vArgv:
		return true
	case vArr:
		for _, x := range v.arr {
			if p.holdsArgvArray(x) {
				return true
			}
		}
	case vObjLit:
		for _, k := range v.ol.order {
			if p.holdsArgvArray(v.ol.vals[k]) {
				return true
			}
		}
	}
	return false
}

// noteArgv records a binding that holds process.argv (or process): its
// occurrences in code the evaluator did not run are checked (argvEscapes).
func (p *tsPass) noteArgv(s *tsSlot, v tsVal) {
	if s == nil || s.f == nil || !p.holdsArgv(v) {
		return
	}
	if p.prog.argvNames == nil {
		p.prog.argvNames = map[string]map[string]bool{}
	}
	if p.prog.argvNames[s.f.path] == nil {
		p.prog.argvNames[s.f.path] = map[string]bool{}
	}
	p.prog.argvNames[s.f.path][s.name] = true
}

// tsArgvReads are the methods of an array that only read it.
var tsArgvReads = map[string]bool{"slice": true, "includes": true, "indexOf": true, "lastIndexOf": true, "at": true, "find": true, "findIndex": true,
	"findLast": true, "findLastIndex": true, "some": true, "every": true, "filter": true, "map": true, "join": true, "entries": true, "keys": true,
	"values": true, "forEach": true, "concat": true, "flat": true, "flatMap": true, "reduce": true, "reduceRight": true, "toString": true, "toSorted": true,
	"toReversed": true, "toSpliced": true, "with": true}

// argvEscapes reports an occurrence, in code of the program the evaluator
// did not run before the root event (a function handed to code the pass
// cannot follow, a callback it schedules), that may write the arguments:
// process.argv (or process) aliased, passed on, written or called with a
// writing method, or a binding that held it used so (GTS-28: any escape
// of process.argv to code the pass does not read refuses).
func (p *tsPass) argvEscapes() bool {
	for _, file := range tsSortedKeys(p.prog.files) {
		f := p.files[file]
		// A module the program loads later (import()) is not prepared by
		// an evaluation.
		f.prepare()
		names := p.prog.argvNames[file]
		for i := range f.e.Funcs {
			if p.prog.evaluated[tsRecKey{file, i}] || p.postRecord(f, i) || p.deadRecord(f, i) {
				continue
			}
			for _, u := range f.e.Funcs[i].Uses {
				path := u.Path
				switch {
				case u.Name == "globalThis" || u.Name == "global":
					if len(path) == 0 || path[0] != "process" {
						continue
					}
					path = path[1:]
				case u.Name == "process":
					if _, _, ok := f.resolveName(i, u.Block, "process"); ok {
						continue
					}
				case names[u.Name]:
					path = append([]string{"argv"}, path...)
				default:
					continue
				}
				if tsArgvUseWrites(path, u.Ctx) {
					return true
				}
			}
		}
	}
	return false
}

// tsArgvUseWrites reports an occurrence of process with a property path
// that may change process.argv: process itself or process.argv handed
// on or aliased, a write or delete through it, a method call that writes.
func tsArgvUseWrites(path []string, ctx string) bool {
	if len(path) == 0 {
		// process itself: only replacing it (or deleting the binding)
		// changes process.argv here; code outside the repository reaches
		// it anyway (EA-6).
		return ctx == facts.TSCtxTarget || ctx == facts.TSCtxDelete
	}
	if path[0] != "argv" {
		return false
	}
	switch ctx {
	case facts.TSCtxTarget, facts.TSCtxDelete:
		return true
	case facts.TSCtxCallee:
		return len(path) < 2 || !tsArgvReads[path[1]]
	case facts.TSCtxCompare, facts.TSCtxTypeof, facts.TSCtxSpread:
		return false
	}
	// A read: process.argv itself aliased or handed on; an element or
	// length read is no write.
	return len(path) == 1
}

// trackExport records a value a CommonJS module exports: an object or a
// function using one stays proven only through its importers' bindings.
func (p *tsPass) trackExport(v tsVal) {}

// tsRootExpr returns the innermost object of a member chain.
func tsRootExpr(e *facts.TSExpr) *facts.TSExpr {
	for e != nil && (e.Kind == facts.TSMember || e.Kind == facts.TSIndex || e.Kind == facts.TSCall) && e.Object != nil {
		e = e.Object
	}
	return e
}

func tsIsName(e *facts.TSExpr, name string) bool {
	return e != nil && e.Kind == facts.TSIdent && e.Name == name
}

// evalCallEntry evaluates one recorded call (a top event or a reference).
func (p *tsPass) evalCallEntry(ctx tsCtx, idx int) tsVal {
	r := &ctx.f.e.Funcs[ctx.rec]
	c := &r.Calls[idx]
	cctx := ctx
	cctx.owner = p.ownerIndex(ctx.f, ctx.rec, evCall, idx)
	if cctx.owner != ctx.owner {
		p.resetCounting(ctx.f, ctx.rec, cctx.owner)
	}
	// A referenced call inherits its tree's laziness; its own block adds
	// what the capture decided (never, a default).
	never, _, _, _, _ := p.blockState(ctx.f, ctx.rec, c.Block)
	if never {
		return tsVal{k: vUndef}
	}
	ci := &tsCallInfo{f: ctx.f, rec: ctx.rec, idx: idx, span: c.Span, hash: c.Hash, awaited: c.Awaited, statement: c.Statement}
	return p.evalCall(cctx, &c.Call, ci)
}

// tsCallInfo is the recorded call being evaluated.
type tsCallInfo struct {
	f         *tsFile
	rec, idx  int
	span      facts.TSSpan
	hash      string
	awaited   bool
	statement bool
}

// eval evaluates an expression tree.
func (p *tsPass) eval(ctx tsCtx, e *facts.TSExpr) tsVal {
	if e == nil {
		return tsVal{k: vUndef}
	}
	if p.stopped() {
		return tsUnknownVal
	}
	if pre := p.prog.pre[ctx.env]; pre != nil {
		// Evaluated before the suspension (prefixEvent).
		if v, ok := pre[e]; ok {
			return v
		}
	}
	switch e.Kind {
	case facts.TSIdent:
		return p.ident(ctx, e.Name, "read")
	case facts.TSThis:
		return tsUnknownVal
	case facts.TSString:
		return tsStr(e.Value)
	case facts.TSNumber:
		return tsVal{k: vNum, s: e.Value}
	case facts.TSBool:
		return tsVal{k: vBool, s: e.Value}
	case facts.TSNull:
		return tsVal{k: vNull}
	case facts.TSRegex:
		return tsVal{k: vInert, truthy: 1}
	case facts.TSTemplate:
		for i := range e.Args {
			p.escape(p.eval(ctx, &e.Args[i]), "a template substitution")
		}
		return tsVal{k: vStr}
	case facts.TSRef:
		return p.evalCallEntry(ctx, e.Ref-1)
	case facts.TSCall, facts.TSNew, facts.TSImportCall:
		return p.evalCall(ctx, e, nil)
	case facts.TSMember, facts.TSIndex:
		return p.evalMember(ctx, e, "read")
	case facts.TSFunc:
		if e.Func > 0 {
			return tsVal{k: vFunc, fn: &tsFuncVal{f: ctx.f, rec: e.Func - 1, env: ctx.env}}
		}
		return tsUnknownVal
	case facts.TSClass:
		return tsVal{k: vInert, truthy: 1}
	case facts.TSObject:
		return p.evalObject(ctx, e.Obj-1)
	case facts.TSArray:
		var out []tsVal
		open := false
		var srcs []tsArrSrc
		for i := range e.Args {
			a := &e.Args[i]
			if a.Kind == facts.TSSpread {
				// A spread of a known array is its elements (ECMA-262
				// ArrayAccumulation over the array's iterator).
				v := p.eval(ctx, a.Object)
				if v.k == vArr && !v.open {
					out = append(out, v.arr...)
					srcs = append(srcs, v.srcs...)
					if len(v.srcs) == 0 {
						open = true
					}
					continue
				}
				p.escape(v, "spread")
				out = append(out, tsUnknownVal)
				open = true
				continue
			}
			out = append(out, p.eval(ctx, a))
		}
		return tsVal{k: vArr, arr: out, open: open, srcs: srcs}
	case facts.TSSpread:
		v := p.eval(ctx, e.Object)
		p.escape(v, "spread")
		return tsUnknownVal
	case facts.TSAwait:
		v := p.eval(ctx, e.Object)
		if v.k == vObj || v.k == vArr || v.k == vObjLit || v.k == vNS || v.k == vLib {
			return v
		}
		return tsUnknownVal
	case facts.TSUnary:
		if e.Name == "typeof" && e.Object != nil && e.Object.Kind == facts.TSIdent && p.lookup(ctx, e.Object.Name) == nil {
			// typeof of an unresolvable name is "undefined", no throw.
			return tsVal{k: vStr, truthy: 1}
		}
		v := p.eval(ctx, e.Object)
		switch e.Name {
		case "!":
			if t := v.truth(); t != 0 {
				return tsVal{k: vBool, s: map[bool]string{true: "false", false: "true"}[t == 1]}
			}
			return tsVal{k: vInert}
		case "void":
			return tsVal{k: vUndef}
		case "typeof":
			return tsVal{k: vStr, truthy: 1}
		}
		p.escape(v, "an operand")
		return tsVal{k: vInert}
	case facts.TSBinary:
		var vs []tsVal
		for i := range e.Args {
			vs = append(vs, p.eval(ctx, &e.Args[i]))
		}
		switch e.Name {
		case "===", "!==", "==", "!=", "<", ">", "<=", ">=", "instanceof", "in":
			return tsVal{k: vBool}
		}
		for _, v := range vs {
			p.escape(v, "an operand")
		}
		return tsVal{k: vInert}
	case facts.TSLogical:
		if len(e.Args) != 2 {
			return tsUnknownVal
		}
		l := p.eval(ctx, &e.Args[0])
		var decide int8
		switch e.Name {
		case "&&":
			decide = l.truth()
		case "||":
			decide = -l.truth()
		case "??":
			decide = l.nullish()
		}
		if decide == -1 {
			return l
		}
		rctx := ctx
		if decide == 0 {
			rctx.cond = true
			rctx.firmTry = 0
		}
		rv := p.eval(rctx, &e.Args[1])
		if decide == 1 {
			return rv
		}
		return p.merge(l, rv)
	case facts.TSCond:
		if len(e.Args) != 3 {
			return tsUnknownVal
		}
		c := p.eval(ctx, &e.Args[0])
		switch c.truth() {
		case 1:
			return p.eval(ctx, &e.Args[1])
		case -1:
			return p.eval(ctx, &e.Args[2])
		}
		bctx := ctx
		bctx.cond = true
		bctx.firmTry = 0
		a := p.eval(bctx, &e.Args[1])
		b := p.eval(bctx, &e.Args[2])
		return p.merge(a, b)
	case facts.TSAssign:
		if len(e.Args) == 2 {
			v := p.eval(ctx, &e.Args[1])
			if t := &e.Args[0]; t.Kind == facts.TSIdent && e.Name == "=" {
				p.note(ctx, t.Name, "target")
				p.assign(ctx, p.lookup(ctx, t.Name), v, ctx.cond)
				return v
			}
			p.escape(v, "an assignment")
		}
		return tsUnknownVal
	case facts.TSUpdate:
		return tsVal{k: vNum}
	case facts.TSSequence:
		v := tsVal{k: vUndef}
		for i := range e.Args {
			v = p.eval(ctx, &e.Args[i])
		}
		return v
	case facts.TSYield:
		p.escape(p.eval(ctx, e.Object), "yielded")
		return tsUnknownVal
	case facts.TSJSX:
		for i := range e.Args {
			p.escape(p.eval(ctx, &e.Args[i]), "a JSX attribute")
		}
		return tsUnknownVal
	}
	return tsUnknownVal
}

// ident reads a name: a binding, an import, or a global.
func (p *tsPass) ident(ctx tsCtx, name, role string) tsVal {
	s := p.lookup(ctx, name)
	if s == nil {
		if !p.listedFree(ctx, name) {
			p.unlistedAt("a read of a free name (" + name + ")")
		}
		switch name {
		case "undefined":
			return tsVal{k: vUndef}
		case "process", "console", "JSON", "Object", "Array", "Promise", "Reflect", "Math", "Number", "String", "Boolean",
			"globalThis", "require", "module", "exports", "setTimeout", "setInterval", "setImmediate", "queueMicrotask", "Error",
			"TypeError", "Symbol", "Date", "Map", "Set", "WeakMap", "WeakSet", "parseInt", "parseFloat", "Buffer", "structuredClone",
			"Function", "eval", "Proxy", "URL", "fetch", "__dirname", "__filename", "import.meta",
			"RangeError", "ReferenceError", "SyntaxError", "EvalError", "URIError", "AggregateError":
			return tsVal{k: vGlobal, s: name}
		}
		if p.undeclared(name) {
			// No scope declares the name and the global object does not
			// have it: the read throws a ReferenceError (review RT B2).
			p.throwAt(ctx, "a read of an undeclared name")
		}
		return tsUnknownVal
	}
	p.note(ctx, name, role)
	var v tsVal
	switch {
	case s.imp != nil:
		if s.imp.pending != nil && !s.imp.pending.done {
			// The require TypeScript writes for the import has not run:
			// its binding is not initialised (a const in the temporal dead
			// zone, or undefined whose member read throws; GTS-51).
			p.throwAt(ctx, "an import read before its require ran")
			return tsUnknownVal
		}
		v = p.readImport(s.imp)
		p.track(s, v)
	case !s.init:
		if s.f != nil && s.f.tdzSlot(s.rec, s.scope, s.name) {
			// A let, const, class or using binding read before its
			// declaration ran (grammar rows TSG-103, TSG-32, TSG-230): the
			// read throws a ReferenceError, nothing after it on this path
			// runs. A runner that compiles the binding to a var (a target
			// below ES2015) reads undefined instead: what follows is then
			// not claimed either.
			p.throwAt(ctx, "a read in the temporal dead zone")
		}
		return tsUnknownVal
	default:
		v = s.val
	}
	if objs := p.objsOf(v); len(objs) > 0 {
		k := tsRecKey{ctx.f.path, ctx.rec}
		if p.prog.recObjs[k] == nil {
			p.prog.recObjs[k] = map[*tsObj]bool{}
		}
		for _, o := range objs {
			p.prog.recObjs[k][o] = true
		}
	}
	return v
}

// throwAt records a step that always throws when it runs (ECMA-262: a
// ReferenceError or TypeError the evaluation of the step itself raises):
// an unconditional one ends the program (nothing after it runs: an
// uncaught throw, GTS-41), a conditional one only makes what follows
// conditional, as a conditional throw statement does.
func (p *tsPass) throwAt(ctx tsCtx, why string) {
	p.unlistedAt("a step that throws (" + why + ")")
	if tsTrace != nil && ctx.f != nil {
		tsTrace(fmt.Sprintf("throws at %s rec %d: %s (cond=%v)", ctx.f.path, ctx.rec, why, ctx.cond))
	}
	if ctx.f != nil && ctx.f.caught(ctx.rec, ctx.block) {
		// Caught by its own try's catch clause: when the step runs
		// whenever the try block's body reaches it, the rest of that body
		// never runs (review TF2 follow-up); the program goes on after the
		// try statement.
		if ctx.firmTry > 0 && ctx.f.tryOf(ctx.rec, ctx.block) == ctx.firmTry {
			p.prog.cut = &tsCut{env: ctx.env, rec: ctx.rec, block: ctx.firmTry}
		}
		return
	}
	p.end(ctx, false)
}

// end records a step that ends the program when it runs (an uncaught
// throw, exit is true for process.exit and its kin, GTS-41). An
// unconditional one ends it: nothing after runs, and a server already
// connected never serves (its connection is read in a later job). A
// conditional one makes what follows conditional, unless it ends the
// process before any root event wherever it runs: those runs serve
// nothing, so the registrations after it are made in every run that
// serves (the Go family's rule; review TF2 follow-up): an exit, or a
// throw no try, async function, continuation or library callback may
// catch, in a program whose code the pass follows completely so far and
// that installs no uncaughtException or unhandledRejection listener.
func (p *tsPass) end(ctx tsCtx, exit bool) {
	p.unlistedAt("a step that ends the program")
	g := p.prog
	if !ctx.cond {
		g.dead = true
		if g.endAt == 0 {
			g.endAt = g.clock + 1
		}
		return
	}
	if (exit || !ctx.catchable && !p.listensUncaught()) && !g.unknownSeen && !g.rooted() {
		if tsTrace != nil {
			tsTrace("a conditional end before every root event: what follows stays as it is")
		}
		return
	}
	g.mayEnd()
}

// rooted reports a root event of the program (a parse or a connect).
func (g *tsProg) rooted() bool {
	for _, o := range g.objs {
		if o.root != nil {
			return true
		}
	}
	return false
}

// listensUncaught reports a repository file that names an event or
// function that keeps a process alive after an uncaught throw
// (`uncaughtException`, `unhandledRejection`,
// setUncaughtExceptionCaptureCallback; GTS-41).
func (p *tsPass) listensUncaught() bool {
	if p.uncaughtSeen == 0 {
		p.uncaughtSeen = -1
		for _, src := range p.in.Sources {
			if bytes.Contains(src, []byte("uncaughtException")) || bytes.Contains(src, []byte("unhandledRejection")) || bytes.Contains(src, []byte("UncaughtExceptionCapture")) {
				p.uncaughtSeen = 1
				break
			}
		}
	}
	return p.uncaughtSeen == 1
}

// tsCut is a try block whose body an always-throwing step ended: the
// rest of its events in the invocation do not run.
type tsCut struct {
	env   *tsEnv
	rec   int
	block int
}

// tryOf returns the nearest try block holding block in rec (0: none),
// with no catch or finally block between.
func (f *tsFile) tryOf(rec, block int) int {
	blocks := f.e.Funcs[rec].Blocks
	for b := block; b > 0; b = blocks[b].Parent {
		switch blocks[b].Kind {
		case facts.TSBlockCatch, facts.TSBlockFinally:
			return 0
		case facts.TSBlockTry:
			return b
		}
	}
	return 0
}

// firmTryOf returns the innermost try block holding block in rec with
// no block between them that makes a step conditional (0: none).
func (f *tsFile) firmTryOf(rec, block int) int {
	blocks := f.e.Funcs[rec].Blocks
	for b := block; b > 0; b = blocks[b].Parent {
		if blocks[b].Guard != "" {
			return 0
		}
		switch blocks[b].Kind {
		case facts.TSBlockTry:
			return b
		case facts.TSBlockThen, facts.TSBlockElse, facts.TSBlockCase, facts.TSBlockTest, facts.TSBlockCatch, facts.TSBlockFinally,
			facts.TSBlockAnd, facts.TSBlockOr, facts.TSBlockNullish, facts.TSBlockLoop, facts.TSBlockStep, facts.TSBlockNever, facts.TSBlockDefault:
			return 0
		}
	}
	return 0
}

// inTry reports a block of rec inside a try or finally block.
func (f *tsFile) inTry(rec, block int) bool {
	blocks := f.e.Funcs[rec].Blocks
	for b := block; b > 0; b = blocks[b].Parent {
		if k := blocks[b].Kind; k == facts.TSBlockTry || k == facts.TSBlockFinally {
			return true
		}
	}
	return false
}

// caught reports a step in block of rec that a catch clause of the same
// record catches: the nearest enclosing try block (no catch or finally
// block between) has a catch clause.
func (f *tsFile) caught(rec, block int) bool {
	blocks := f.e.Funcs[rec].Blocks
	for b := block; b > 0; b = blocks[b].Parent {
		switch blocks[b].Kind {
		case facts.TSBlockCatch, facts.TSBlockFinally:
			return false
		case facts.TSBlockTry:
			parent := blocks[b].Parent
			for j := b + 1; j < len(blocks); j++ {
				if f.blockWithin(rec, j, b) {
					continue
				}
				return blocks[j].Parent == parent && blocks[j].Kind == facts.TSBlockCatch
			}
			return false
		}
	}
	return false
}

// evalObject evaluates an object literal: every value in order.
func (p *tsPass) evalObject(ctx tsCtx, idx int) tsVal {
	if idx < 0 || idx >= len(ctx.f.e.Objects) {
		return tsVal{k: vInert, truthy: 1}
	}
	o := &ctx.f.e.Objects[idx]
	ol := &tsObjLit{f: ctx.f, idx: idx, vals: map[string]tsVal{}, accessors: map[string]bool{}, span: o.Span}
	for _, k := range o.Keys {
		switch k.Kind {
		case facts.TSKeyProperty:
			if k.Computed && k.Key != nil {
				p.escape(p.eval(ctx, k.Key), "a computed key")
				ol.bad = true
			}
			v := p.eval(ctx, k.Value)
			if k.Name == "" {
				p.escape(v, "a computed key's value")
				ol.bad = true
				continue
			}
			if _, dup := ol.vals[k.Name]; !dup {
				ol.order = append(ol.order, k.Name)
			}
			ol.vals[k.Name] = v
		case facts.TSKeyShorthand:
			v := p.ident(ctx, k.Name, "shorthand")
			if _, dup := ol.vals[k.Name]; !dup {
				ol.order = append(ol.order, k.Name)
			}
			ol.vals[k.Name] = v
		case facts.TSKeyMethod:
			if k.Func > 0 && k.Name != "" {
				if _, dup := ol.vals[k.Name]; !dup {
					ol.order = append(ol.order, k.Name)
				}
				ol.vals[k.Name] = tsVal{k: vFunc, fn: &tsFuncVal{f: ctx.f, rec: k.Func - 1, env: ctx.env}}
			} else {
				ol.bad = true
			}
		case facts.TSKeyGetter, facts.TSKeySetter:
			ol.accessors[k.Name] = true
			if k.Name == "" {
				ol.bad = true
			}
		case facts.TSKeySpread:
			v := p.eval(ctx, k.Value)
			if v.k == vObjLit && !v.ol.bad {
				for _, name := range v.ol.order {
					if _, dup := ol.vals[name]; !dup {
						ol.order = append(ol.order, name)
					}
					ol.vals[name] = v.ol.vals[name]
				}
				for a := range v.ol.accessors {
					ol.accessors[a] = true
				}
				continue
			}
			p.escape(v, "spread")
			ol.bad = true
		case facts.TSKeyProto:
			p.escape(p.eval(ctx, k.Value), "__proto__")
			ol.bad = true
		}
	}
	return tsVal{k: vObjLit, ol: ol}
}

// evalMember reads a property (not as a callee).
func (p *tsPass) evalMember(ctx tsCtx, e *facts.TSExpr, role string) tsVal {
	var obj tsVal
	if e.Object != nil && e.Object.Kind == facts.TSIdent {
		obj = p.ident(ctx, e.Object.Name, "member")
	} else {
		obj = p.eval(ctx, e.Object)
	}
	if obj.k == vShort || e.Optional && obj.nullish() == 1 {
		return tsVal{k: vShort}
	}
	if tsNullishKnown(obj) {
		// A property read of null or undefined throws a TypeError
		// (ECMA-262 GetValue on RequireObjectCoercible; review RT A11).
		p.throwAt(ctx, "a property of null or undefined")
		return tsUnknownVal
	}
	if e.Kind == facts.TSIndex {
		if e.Index != nil && (e.Index.Kind == facts.TSString || e.Index.Kind == facts.TSNumber) {
			return p.member(ctx, obj, e.Index.Value)
		}
		p.unlistedAt("a computed member")
		p.eval(ctx, e.Index)
		p.escape(obj, "a computed member")
		return tsUnknownVal
	}
	return p.member(ctx, obj, e.Name)
}

// member reads property name of a value.
func (p *tsPass) member(ctx tsCtx, obj tsVal, name string) tsVal {
	switch obj.k {
	case vLib:
		if obj.s == tsYargsSingleton {
			return p.objMember(ctx, p.singleton(ctx, obj, nil), name)
		}
		if obj.s == tsRequireMark {
			if name == "default" {
				// require() of an admitted library: module.exports has no
				// `default` (GTS-12; yargs 18.x: the factory function).
				return tsVal{k: vUndef}
			}
			return p.libExport(obj.lib, obj.file, name)
		}
		return p.libExport(obj.lib, obj.file, tsJoin(obj.s, name))
	case vNS:
		if obj.mod != nil {
			return p.exportOf(obj.mod, name, 0)
		}
	case vObjLit:
		if obj.ol.bad || obj.ol.accessors[name] {
			p.unlistedAt("a member of an object literal the pass does not know")
			return tsUnknownVal
		}
		if v, ok := obj.ol.vals[name]; ok {
			return v
		}
		p.unlistedAt("a key an object literal lacks")
		if tsObjectPrototype[name] || name == "constructor" {
			// Inherited from Object.prototype (runtime audit).
			return tsUnknownVal
		}
		return tsVal{k: vUndef, soft: true, absent: !p.olOpen(obj.ol)}
	case vGlobal:
		if listed := obj.s+"."+name == "process.argv" || tsListedRuntime[obj.s+"."+name] || obj.s == "module" && name == "exports" || obj.s == "exports" || obj.s == "module.exports"; !listed {
			// Only process.argv is a listed member of a global (TSS-9).
			p.unlistedAt("a member of a global (" + obj.s + "." + name + ")")
		}
		if obj.s == "globalThis" || obj.s == "global" {
			// A property of the global object: the global of that name
			// (`globalThis.process` is process).
			switch name {
			case "process", "console", "JSON", "Object", "Reflect", "globalThis", "global":
				return tsVal{k: vGlobal, s: name}
			}
		}
		switch obj.s + "." + name {
		case "process.argv":
			return tsVal{k: vArgv}
		case "process.env":
			return tsVal{k: vGlobal, s: "process.env"}
		}
		if obj.s == "process.env" {
			// An environment read (GTS-31): a run-time input.
			return tsVal{k: vStr}
		}
		return tsVal{k: vGlobal, s: obj.s + "." + name}
	case vObj:
		return p.objMember(ctx, obj.obj, name)
	case vArr:
		p.unlistedAt("a member of an array")
		if name == "length" {
			return tsVal{k: vNum}
		}
		p.escape(obj, "an array element read")
	case vArgv, vArgs:
		p.unlistedAt("an element of the arguments")
		return tsVal{k: vInert}
	}
	p.unlistedAt("a member of a value no row lists")
	return tsUnknownVal
}

// tsNullishKnown reports a value proven null or undefined (a soft
// undefined, read from a key an object literal lacks, is not proven).
func tsNullishKnown(v tsVal) bool {
	return v.k == vNull || v.k == vUndef && !v.soft
}

// tsPrimitiveType names the type of a primitive value ("" for others).
func tsPrimitiveType(v tsVal) string {
	switch v.k {
	case vStr:
		return "string"
	case vNum:
		return "number"
	case vBool:
		return "boolean"
	}
	return ""
}

func tsJoin(a, b string) string {
	if a == "" {
		return b
	}
	return a + "." + b
}

// evalCall evaluates a call, new expression or dynamic import.
func (p *tsPass) evalCall(ctx tsCtx, e *facts.TSExpr, ci *tsCallInfo) tsVal {
	if e.Kind == facts.TSImportCall {
		return p.dynamicImport(ctx, e, ci != nil && ci.awaited)
	}
	if e.Kind == facts.TSJSX {
		// A JSX element runs no repository code where it is written (its
		// component renders later): its attributes and children are read.
		for i := range e.Args {
			p.escape(p.eval(ctx, &e.Args[i]), "a JSX attribute")
		}
		return tsVal{k: vInert, truthy: 1}
	}
	callee := e.Object
	// A step of the call that throws (a read in the temporal dead zone, a
	// member of null) ends the call there: the call itself never runs.
	wasDead := p.prog.dead
	// The receiver and the method, evaluated before the arguments.
	var recv, fn tsVal
	method := ""
	hasRecv := false
	if callee != nil && (callee.Kind == facts.TSMember || callee.Kind == facts.TSIndex && callee.Index != nil && callee.Index.Kind == facts.TSString) {
		hasRecv = true
		method = callee.Name
		if callee.Kind == facts.TSIndex {
			method = callee.Index.Value
		}
		if callee.Object != nil && callee.Object.Kind == facts.TSIdent {
			recv = p.ident(ctx, callee.Object.Name, "callee")
		} else if callee.Object != nil && (callee.Object.Kind == facts.TSMember) && callee.Object.Object != nil && callee.Object.Object.Kind == facts.TSIdent {
			inner := p.ident(ctx, callee.Object.Object.Name, "callee")
			recv = p.member(ctx, inner, callee.Object.Name)
			if inner.k == vObj && recv.k != vObj {
				p.opaque(inner.obj, "a property of it is read")
			}
		} else {
			recv = p.eval(ctx, callee.Object)
		}
		if recv.k == vShort || callee.Optional && recv.nullish() == 1 {
			return tsVal{k: vShort}
		}
	} else if callee != nil && callee.Kind == facts.TSIdent {
		fn = p.ident(ctx, callee.Name, "callee")
	} else {
		fn = p.eval(ctx, callee)
		if fn.k == vShort {
			return fn
		}
	}
	if e.Optional && !hasRecv && fn.nullish() == 1 {
		return tsVal{k: vShort}
	}
	args := make([]tsVal, len(e.Args))
	for i := range e.Args {
		a := &e.Args[i]
		if a.Kind == facts.TSIdent {
			args[i] = p.ident(ctx, a.Name, "arg")
		} else {
			args[i] = p.eval(ctx, a)
		}
	}
	if p.prog.dead && !wasDead || p.prog.cut != nil {
		return tsUnknownVal
	}
	isNew := e.Kind == facts.TSNew
	for _, a := range args {
		// process.argv is listed only as an argument of a library call
		// (closed list 3a).
		if a.k == vArgv && !(hasRecv && (recv.k == vObj || recv.k == vLib || method == "parse" || method == "parseAsync" || method == "parseSync") || !hasRecv && fn.k == vLib) {
			p.argvWrite("TSS argv: process.argv handed to a call no row lists")
		}
	}
	if hasRecv {
		return p.callMethod(ctx, recv, method, args, e, ci, isNew)
	}
	return p.callValue(ctx, fn, args, e, ci, isNew)
}

// callMethod calls recv.method(args). A callback handed to a promise or
// an emitter that always ends the process is recorded (methodJob).
func (p *tsPass) callMethod(ctx tsCtx, recv tsVal, method string, args []tsVal, e *facts.TSExpr, ci *tsCallInfo, isNew bool) tsVal {
	var job *tsEndJob
	if recv.k != vObj && recv.k != vLib && recv.k != vGlobal && !isNew {
		job = p.methodJob(ctx, recv, method, args)
	}
	v := p.callMethodOf(ctx, recv, method, args, e, ci, isNew)
	if job != nil && v.k == vUnknown {
		v.react = job
	}
	return v
}

// callMethodOf calls recv.method(args) by the receiver's kind.
func (p *tsPass) callMethodOf(ctx tsCtx, recv tsVal, method string, args []tsVal, e *facts.TSExpr, ci *tsCallInfo, isNew bool) tsVal {
	switch recv.k {
	case vObj:
		return p.objCall(ctx, recv.obj, method, args, e, ci)
	case vLib:
		if recv.s == tsYargsSingleton && !isNew {
			return p.objCall(ctx, p.singleton(ctx, recv, ci), method, args, e, ci)
		}
		if recv.s == tsRequireMark {
			return p.callValue(ctx, p.member(ctx, recv, method), args, e, ci, isNew)
		}
		return p.callValue(ctx, p.libExport(recv.lib, recv.file, tsJoin(recv.s, method)), args, e, ci, isNew)
	case vNS:
		return p.callValue(ctx, p.member(ctx, recv, method), args, e, ci, isNew)
	case vObjLit:
		fn := p.member(ctx, recv, method)
		if fn.k == vUndef && fn.soft && p.literalSettled(ctx, recv.ol, e) && !tsTagged(e) {
			// A method the object literal does not have, on a literal no
			// code the pass does not evaluate can reach: a TypeError (review
			// RT A11, B2).
			p.throwAt(ctx, "a method an object literal does not have")
			return tsUnknownVal
		}
		return p.callValue(ctx, fn, args, e, ci, isNew)
	case vArgv:
		if method != "slice" {
			p.unlistedAt("a method of process.argv")
		}
		switch method {
		case "slice":
			if len(args) == 1 && args[0].k == vNum && args[0].s == "2" {
				return tsVal{k: vArgs}
			}
			return tsVal{k: vInert}
		case "includes", "indexOf", "at", "find", "some", "every", "filter", "map", "join", "lastIndexOf", "findIndex", "entries", "keys", "values":
			for _, a := range args {
				if a.k == vFunc {
					p.unknownCall(ctx, []tsVal{a})
				}
			}
			return tsVal{k: vInert}
		}
		// push, splice, sort, ... write the program's arguments (GTS-28).
		p.argvWrite("eval:6")
		return tsVal{k: vInert}
	case vGlobal:
		return p.callGlobal(ctx, recv.s+"."+method, args, ci)
	case vStr, vNum, vBool:
		p.unlistedAt("a method of a primitive value")
		if !tsPrimitiveMethods[tsPrimitiveType(recv)+"."+method] && method != "constructor" && !p.prototypesWritten() && !tsTagged(e) {
			// A method no prototype of the value has (runtime audit: the
			// primitive prototypes and Object.prototype): a TypeError
			// (review RT A11).
			p.throwAt(ctx, "a method a "+tsPrimitiveType(recv)+" does not have")
			return tsUnknownVal
		}
		for _, a := range args {
			if a.k == vFunc {
				p.unknownCall(ctx, []tsVal{a})
			}
			p.escape(a, "an argument of a built-in method")
		}
		return tsVal{k: vInert}
	case vUndef, vNull:
		if tsNullishKnown(recv) && !tsTagged(e) {
			// A method call on null or undefined: a TypeError.
			p.throwAt(ctx, "a method of null or undefined")
			return tsUnknownVal
		}
	case vFunc:
		// fn.call / apply / bind: not followed.
		p.repoCallUnfollowed(ctx, append([]tsVal{recv}, args...))
		return tsUnknownVal
	}
	if recv.k == vArr {
		p.escape(recv, "an array method")
	}
	p.unknownCall(ctx, args)
	return tsUnknownVal
}

// callValue calls a function value.
func (p *tsPass) callValue(ctx tsCtx, fn tsVal, args []tsVal, e *facts.TSExpr, ci *tsCallInfo, isNew bool) tsVal {
	switch fn.k {
	case vFunc:
		if isNew {
			p.unknownCall(ctx, args)
			return tsUnknownVal
		}
		awaited := ci != nil && ci.awaited
		return p.inline(ctx, fn.fn, args, awaited)
	case vLib:
		return p.libCall(ctx, fn, args, e, ci, isNew)
	case vGlobal:
		return p.callGlobal(ctx, fn.s, args, ci)
	case vObj:
		p.opaque(fn.obj, "called as a function")
	case vNull, vUndef, vStr, vNum, vBool, vObjLit, vArr:
		// A tagged template whose tag is no function is what a parser
		// that lost its place in a template literal reads (the lexer
		// takes comment text for template strings): not proven to throw.
		if (fn.k != vUndef || !fn.soft) && !tsTagged(e) {
			// A value that is no function: calling it is a TypeError
			// (ECMA-262 Call, IsCallable; review RT A11).
			why := "a call of a value that is no function"
			if tsTrace != nil && e != nil && e.Object != nil {
				why += fmt.Sprintf(" (kind %d, callee %s %s)", fn.k, e.Object.Kind, e.Object.Name)
			}
			p.throwAt(ctx, why)
			return tsUnknownVal
		}
	}
	p.unknownCall(ctx, args)
	return tsUnknownVal
}

// undeclared reports a name no scope declares whose read throws a
// ReferenceError in this program: the global object of Node v24.22.2 does
// not have it (runtime audit, tsNodeGlobals), no repository file writes
// it to the global object or assigns it as an implicit global, and the
// program is not compiled output a bundler may have rewritten (GTS-17,
// GTS-46: a `define` replaces names).
func (p *tsPass) undeclared(name string) bool {
	if tsNodeGlobals[name] || p.prog == nil || p.mappedEntry[p.prog.entry] || len(p.prog.builtBy) > 0 {
		return false
	}
	switch name {
	case "require", "module", "exports", "__filename", "__dirname", "arguments", "undefined", "this", "import.meta", "":
		return false
	}
	g := p.globalNames()
	return !g[name] && !g["*"]
}

// globalNames returns the names the repository's files may add to the
// global object: properties written on globalThis, global, window or self
// ("*" for a computed one or a global object handed to a call) and
// assignments to names no scope declares (sloppy-mode implicit globals).
func (p *tsPass) globalNames() map[string]bool {
	if p.globalWrites != nil {
		return p.globalWrites
	}
	g := map[string]bool{}
	isGlobal := func(e *facts.TSExpr) bool {
		return e != nil && e.Kind == facts.TSIdent && (e.Name == "globalThis" || e.Name == "global" || e.Name == "window" || e.Name == "self")
	}
	for _, f := range p.files {
		f.prepare()
		for i := range f.e.Funcs {
			r := &f.e.Funcs[i]
			for _, st := range r.Stores {
				t := &st.Target
				for x := t; x != nil && (x.Kind == facts.TSMember || x.Kind == facts.TSIndex); x = x.Object {
					if isGlobal(x.Object) {
						if x.Kind == facts.TSMember {
							g[x.Name] = true
						} else if x.Index != nil && x.Index.Kind == facts.TSString {
							g[x.Index.Value] = true
						} else {
							g["*"] = true
						}
					}
				}
			}
			for _, b := range r.Bindings {
				if b.Kind != facts.TSBindAssign {
					continue
				}
				for _, name := range b.Names {
					if _, _, ok := f.resolveName(i, b.Block, name); !ok {
						g[name] = true
					}
				}
			}
			for _, c := range r.Calls {
				for j := range c.Call.Args {
					if isGlobal(&c.Call.Args[j]) {
						g["*"] = true
					}
				}
			}
		}
	}
	p.globalWrites = g
	return g
}

// tsTagged reports a tagged template (a call the capture marks).
func tsTagged(e *facts.TSExpr) bool { return e != nil && e.Kind == facts.TSCall && e.Name == "`" }

// literalSettled reports an object literal whose keys the evaluator knows
// at a call through it: written in place as the call's receiver, or bound
// to a const whose every occurrence in its file is in a record the
// evaluator ran, never handed to code it cannot follow, never changed in
// a way it does not read.
func (p *tsPass) literalSettled(ctx tsCtx, ol *tsObjLit, e *facts.TSExpr) bool {
	if ol.bad || ol.handed || len(ol.accessors) > 0 || e == nil || e.Object == nil {
		return false
	}
	recv := e.Object.Object
	if recv == nil {
		return false
	}
	if recv.Kind == facts.TSObject {
		return true
	}
	if recv.Kind != facts.TSIdent {
		return false
	}
	s := p.lookup(ctx, recv.Name)
	if s == nil || !s.konst || s.writes != 1 || s.f != ctx.f {
		return false
	}
	f := ctx.f
	for i := range f.e.Funcs {
		for _, u := range f.e.Funcs[i].Uses {
			if u.Name == recv.Name && !p.prog.evaluated[tsRecKey{f.path, i}] {
				return false
			}
		}
	}
	return true
}

// prototypesWritten reports a repository file that writes a property of
// a built-in prototype or hands one to a call (String.prototype.x = ..,
// Object.defineProperty(Number.prototype, ..)): a primitive may then have
// a method the runtime audit does not list.
func (p *tsPass) prototypesWritten() bool {
	if p.protoWrites == 0 {
		p.protoWrites = -1
		isProto := func(e *facts.TSExpr) bool {
			for x := e; x != nil; x = x.Object {
				if (x.Kind == facts.TSMember && x.Name == "prototype" || x.Kind == facts.TSMember && x.Name == "__proto__") && x.Object != nil {
					return true
				}
			}
			return false
		}
		var walk func(e *facts.TSExpr) bool
		walk = func(e *facts.TSExpr) bool {
			if e == nil {
				return false
			}
			if isProto(e) {
				return true
			}
			for i := range e.Args {
				if walk(&e.Args[i]) {
					return true
				}
			}
			return walk(e.Index)
		}
	files:
		for _, f := range p.files {
			for i := range f.e.Funcs {
				r := &f.e.Funcs[i]
				for _, st := range r.Stores {
					if isProto(&st.Target) {
						p.protoWrites = 1
						break files
					}
				}
				for _, c := range r.Calls {
					for j := range c.Call.Args {
						if walk(&c.Call.Args[j]) {
							p.protoWrites = 1
							break files
						}
					}
				}
			}
		}
	}
	return p.protoWrites == 1
}

// inline runs a repository function at its call site with the arguments.
func (p *tsPass) inline(ctx tsCtx, fn *tsFuncVal, args []tsVal, awaited bool) tsVal {
	key := tsRecKey{fn.f.path, fn.rec}
	r := &fn.f.e.Funcs[fn.rec]
	if p.prog.stack[key] > 0 || p.prog.depth > 24 || fn.f.e.Rejected {
		// Recursion: not followed.
		p.escapeFunc(fn, "a recursive call")
		p.repoCallUnfollowed(ctx, args)
		return tsUnknownVal
	}
	p.prog.stack[key]++
	p.prog.depth++
	defer func() {
		p.prog.stack[key]--
		p.prog.depth--
	}()
	env := newEnv(fn.f, fn.rec, fn.env)
	sub := tsCtx{f: fn.f, rec: fn.rec, env: env, cond: ctx.cond, loop: ctx.loop, refuse: ctx.refuse, owner: -1, seq: !r.Async || awaited && ctx.seq,
		catchable: ctx.catchable || r.Async || ctx.f != nil && ctx.f.inTry(ctx.rec, ctx.block)}
	v := p.runRecord(sub, args, nil)
	if r.Async && p.mayBeThenable(v) {
		// An async function's promise resolves with what it returns: a
		// thenable's `then` runs in a later job, and may never settle,
		// throw or end the process (review TV2 A2): no startup form.
		p.unlistedAt("an async function returning a value that may be a thenable")
	}
	if r.Async && !awaited && (v.k == vUndef || v.k == vNull) {
		// An async call returns a promise, never undefined itself.
		return tsUnknownVal
	}
	return v
}

// storeMayRunCode reports a store of key on obj that may run user code:
// an object literal with an accessor for the key (or one whose keys are
// not all known: a spread, a computed key, a literal handed to code the
// pass does not read), or a value the pass does not know.
func (p *tsPass) storeMayRunCode(obj tsVal, key string) bool {
	if obj.k != vObjLit || obj.ol == nil {
		return obj.k == vUnknown
	}
	ol := obj.ol
	return ol.bad || ol.handed || ol.exposed || ol.accessors[key]
}

// mayBeThenable reports a value whose resolution may call user code
// through a `then` key: an object literal with a `then` key, an accessor,
// a spread or computed key, or keys code the pass does not read may have
// added; a module namespace that exports `then` or whose exports are not
// all known; a function value. Primitives, arrays and the library's
// objects are not thenables (a write to a built-in prototype refuses,
// row TSS-B); an unknown value comes from a step that is already no
// startup form.
func (p *tsPass) mayBeThenable(v tsVal) bool {
	switch v.k {
	case vObjLit:
		ol := v.ol
		if ol == nil || ol.bad || ol.handed || ol.exposed || len(ol.accessors) > 0 {
			return true
		}
		_, ok := ol.vals["then"]
		return ok
	case vNS:
		m := v.mod
		if m == nil || len(m.stars) > 0 || !m.esm {
			return true
		}
		_, ok := m.exports["then"]
		_, re := m.reexports["then"]
		return ok || re
	case vFunc:
		return true
	}
	return false
}

// dynamicImport handles import(): the module evaluates after the
// synchronous code (GTS-13): it is not followed here, and what it
// registers is not part of the program's registrations.
func (p *tsPass) dynamicImport(ctx tsCtx, e *facts.TSExpr, awaited bool) tsVal {
	p.unlistedAt("an import()")
	if len(e.Args) == 0 {
		p.prog.loadsUnknown = true
		return tsUnknownVal
	}
	spec := e.Args[0].Value
	if e.Args[0].Kind != facts.TSString {
		// A name bound to a string literal is that specifier (GTS-13: it
		// resolves like a static import); any other value is unknown.
		v := tsUnknownVal
		if e.Args[0].Kind == facts.TSIdent {
			v = p.ident(ctx, e.Args[0].Name, "arg")
		}
		if v.k != vStr || !v.strKnown {
			p.prog.loadsUnknown = true
			return tsUnknownVal
		}
		spec = v.s
	}
	kind, target := p.loadSpec(ctx.f.path, spec)
	if tsTrace != nil {
		tsTrace(fmt.Sprintf("import() %s %q kind=%d awaited=%v seq=%v", ctx.f.path, spec, kind, awaited, ctx.seq))
	}
	if kind == tsModUnknown && strings.HasPrefix(spec, ".") {
		p.missingModule()
	}
	if kind == tsModRepo && awaited && ctx.seq {
		// `await import(x)` in code that runs in sequence: the module is
		// evaluated before what follows the await (GTS-13).
		return tsVal{k: vNS, mod: p.evalModuleAt(target, ctx)}
	}
	if kind == tsModLibrary && awaited && ctx.seq {
		return tsVal{k: vLib, lib: tsLibKey(target), file: ctx.f.path}
	}
	if kind == tsModRepo {
		p.prog.files[target] = true
		p.markDeferredModule(target, map[string]bool{})
	}
	return tsUnknownVal
}

// markDeferredModule records a module loaded later (dynamic import): its
// files belong to the program's closure (closed world) without running.
func (p *tsPass) markDeferredModule(file string, seen map[string]bool) {
	if seen[file] {
		return
	}
	seen[file] = true
	p.prog.files[file] = true
	f := p.files[file]
	for _, m := range f.e.Modules {
		if k, t := p.resolveSpec(file, m.Source); k == tsModRepo {
			p.markDeferredModule(t, seen)
		}
	}
}

// missingModule handles a load of a relative specifier that names no
// file of the repository: a generated file the build writes (GTS-39,
// present under the standing environment row GTS-30). Its code runs where
// it is loaded and is not read: a call the pass cannot follow (EA-5), which
// may use what the program's modules export (those objects are kept under
// EA-5 in the inferred tier, opaque in the fact tier).
// loadSpec resolves a specifier a module of the program loads. Compiled
// output mapped to its source (GTS-46) is its own set of module
// instances: the source's import closure, loaded through that output
// (a bundle inlines its modules; tsc's outputs import each other). A
// module of the set that the program also loads another way, before or
// after, would be a second instance the evaluator does not keep apart:
// that load is a module the pass does not read (GTS-39).
func (p *tsPass) loadSpec(importer, spec string) (tsModKind, string) {
	kind, target := p.resolveSpec(importer, spec)
	if kind != tsModRepo {
		return kind, target
	}
	if p.prog.builtBy == nil {
		p.prog.builtBy = map[string]string{}
	}
	if _, _, viaNode := p.resolveRuntime(importer, spec); !viaNode && (strings.HasPrefix(spec, "./") || strings.HasPrefix(spec, "../")) && p.in.Modules != nil && p.in.Modules.Resolve(importer, spec).File == "" {
		// Compiled output a read build writes (GTS-46): the target is its
		// source.
		out := path.Clean(path.Join(path.Dir(importer), spec))
		closure := p.closureOf(target)
		for f := range closure {
			if by := p.prog.builtBy[f]; p.prog.mods[f] != nil && by != out {
				return tsModUnknown, ""
			}
		}
		for f := range closure {
			p.prog.builtBy[f] = out
		}
		return kind, target
	}
	if by := p.prog.builtBy[target]; by != "" && p.prog.builtBy[importer] != by {
		return tsModUnknown, ""
	}
	return kind, target
}

func (p *tsPass) missingModule() {
	p.prog.unknownSeen = true
	p.prog.loadsHole = true
}

// requireCall handles require(<literal>) (GTS-11): a repository module
// evaluates where the call runs, once per program.
func (p *tsPass) requireCall(ctx tsCtx, args []tsVal) tsVal {
	if len(args) != 1 || args[0].k != vStr || !args[0].strKnown {
		p.unlistedAt("a require of no literal")
		p.prog.loadsUnknown = true
		return tsUnknownVal
	}
	kind, target := p.loadSpec(ctx.f.path, args[0].s)
	if kind != tsModRepo && kind != tsModLibrary {
		p.unlistedAt("a require of a module no row lists (" + args[0].s + ")")
	}
	switch kind {
	case tsModRepo:
		if p.prog.mods[target] == nil && p.nodeESM(target) && !p.prog.mode.cjs && p.graphLinkFails(target, map[string]bool{}) {
			// require() of an ES module whose graph does not link throws
			// where the call runs (GTS-10, GTS-12).
			p.throwAt(ctx, "require of an ES module that does not link")
			return tsUnknownVal
		}
		if p.prog.mods[target] == nil {
			// module.parent of a module require() loads first is the
			// requiring module (GTS-47).
			p.module(target).viaRequire = true
		}
		m := p.evalModuleAt(target, ctx)
		if m.esm {
			return tsVal{k: vNS, mod: m}
		}
		return p.cjsValue(m)
	case tsModLibrary:
		if target == tsYargs && p.commonJS(ctx.f.path) && p.yargs17(ctx.f.path) {
			// require("yargs") loads the CommonJS entry: the singleton
			// (EYA-K3).
			return tsVal{k: vLib, lib: tsYargs, s: tsYargsSingleton, file: ctx.f.path}
		}
		// module.exports of the library's CommonJS entry (or, for an ES
		// module, its "module.exports" export: yargs 18.x exports its
		// factory so, GTS-12): its properties are the named exports, and
		// none of the admitted libraries has a `default` property there
		// (toolchain row GTS-12; the API audit's export rows).
		return tsVal{k: vLib, lib: tsLibKey(target), s: tsRequireMark, file: ctx.f.path}
	case tsModBuiltin:
		return tsVal{k: vGlobal, s: target}
	case tsModUnknown:
		if strings.HasPrefix(args[0].s, ".") {
			p.missingModule()
		}
	}
	return tsUnknownVal
}

// eventCtx returns the context an event of the running invocation is
// evaluated in (its blocks' conditions), or false when it never runs.
func (p *tsPass) eventCtx(ctx tsCtx, ev tsEvent, condAfter bool) (tsCtx, bool) {
	f := ctx.f
	r := &f.e.Funcs[ctx.rec]
	block := ev.block
	if ev.kind == evBind {
		if b := r.Bindings[ev.idx]; b.Kind == facts.TSBindAssign && (b.Op == "&&=" || b.Op == "||=" || b.Op == "??=") {
			if k := r.Blocks[block].Kind; block > 0 && (k == facts.TSBlockAnd || k == facts.TSBlockOr || k == facts.TSBlockNullish) {
				block = r.Blocks[block].Parent
			}
		}
	}
	never, def, cond, loop, refuse := p.blockState(f, ctx.rec, block)
	if never || def || f.flowDead(ctx.rec, ev.span) {
		return tsCtx{}, false
	}
	ectx := ctx
	ectx.block = ev.block
	ectx.cond = ctx.cond || cond || condAfter || p.prog.ended
	ectx.loop = ctx.loop || loop
	ectx.refuse = ctx.refuse || refuse
	ectx.owner = p.ownerIndex(f, ctx.rec, ev.kind, ev.idx)
	ectx.firmTry = f.firmTryOf(ctx.rec, ev.block)
	ectx.catchable = ctx.catchable || f.inTry(ctx.rec, ev.block)
	return ectx, true
}

// prefixEvent evaluates the part of an event that runs before the first
// await of its invocation suspends (ECMA-262 evaluation order: the
// operands to the left of the await, left to right, then the await's
// operand; the operation holding the await, a call included, completes
// in the continuation). Each subexpression it evaluates keeps its value
// for the continuation (tsProg.pre), which evaluates the event again
// without running them a second time.
func (p *tsPass) prefixEvent(ctx tsCtx, ev tsEvent) {
	r := &ctx.f.e.Funcs[ctx.rec]
	p.resetCounting(ctx.f, ctx.rec, ctx.owner)
	if p.prog.pre == nil {
		p.prog.pre = map[*tsEnv]map[*facts.TSExpr]tsVal{}
	}
	if p.prog.pre[ctx.env] == nil {
		p.prog.pre[ctx.env] = map[*facts.TSExpr]tsVal{}
	}
	p.prog.preSpan = ev.span
	if ev.kind == evCall && tsExprAny(ctx.f, ctx.rec, &r.Calls[ev.idx].Call, func(x *facts.TSExpr) bool { return x.Optional }) {
		// An optional chain around the await: the prefix may not run at
		// all (TSG-127); the order is no startup form (review TV A9).
		p.unlistedAt("an await under an optional chain")
		return
	}
	switch ev.kind {
	case evCall:
		p.prefix(ctx, &r.Calls[ev.idx].Call, true)
	case evBind:
		b := &r.Bindings[ev.idx]
		if b.Iterable != nil {
			p.prefix(ctx, b.Iterable, false)
		} else if b.Value != nil {
			p.prefix(ctx, b.Value, false)
		}
	case evStore:
		s := &r.Stores[ev.idx]
		// The target's object, then its key, then the value (ECMA-262
		// AssignmentExpression: the left-hand reference first).
		if p.prefix(ctx, s.Target.Object, false) || p.prefix(ctx, s.Target.Index, false) {
			return
		}
		p.prefix(ctx, s.Value, false)
	case evReturn:
		p.prefix(ctx, r.Returns[ev.idx].Value, false)
	case evThrow:
		p.prefix(ctx, r.Throws[ev.idx].Value, false)
	case evExportDefault:
		p.prefix(ctx, ctx.f.e.Modules[ev.idx].Value, false)
	}
}

// prefix evaluates e up to its first await in evaluation order and
// reports whether it reached one: a subexpression without an await is
// evaluated whole (only one that may have an effect: a call, new,
// assignment or update in it; names and literals are read again in the
// continuation) and its value kept; one with an await has its operands
// before the await evaluated, then the await's operand. root marks the
// event's own call tree (not a reference).
func (p *tsPass) prefix(ctx tsCtx, e *facts.TSExpr, root bool) bool {
	if e == nil || p.prog.dead {
		return false
	}
	f := ctx.f
	if !p.holdsAwait(f, ctx.rec, e) {
		if p.mayAct(f, ctx.rec, e) {
			p.prog.pre[ctx.env][e] = p.eval(ctx, e)
		}
		return false
	}
	switch e.Kind {
	case facts.TSAwait:
		if e.Object == nil {
			// The capture kept the awaited call as a call of its own: the
			// one valueOf takes (its value is the await's).
			p.prog.pre[ctx.env][e] = p.valueOf(ctx, e, p.prog.preSpan)
			return true
		}
		if p.holdsAwait(f, ctx.rec, e.Object) {
			// The inner await suspends first.
			return p.prefix(ctx, e.Object, false)
		}
		p.prog.pre[ctx.env][e.Object] = p.eval(ctx, e.Object)
		return true
	case facts.TSRef:
		c := &f.e.Funcs[ctx.rec].Calls[e.Ref-1]
		return p.prefix(ctx, &c.Call, true)
	case facts.TSCall, facts.TSNew, facts.TSImportCall:
		if callee := e.Object; callee != nil && (callee.Kind == facts.TSMember || callee.Kind == facts.TSIndex) {
			if p.prefix(ctx, callee.Object, false) || p.prefix(ctx, callee.Index, false) {
				return true
			}
		} else if p.prefix(ctx, callee, false) {
			return true
		}
		for i := range e.Args {
			if p.prefix(ctx, &e.Args[i], false) {
				return true
			}
		}
		return true
	case facts.TSMember, facts.TSIndex:
		return p.prefix(ctx, e.Object, false) || p.prefix(ctx, e.Index, false)
	case facts.TSAssign:
		if len(e.Args) == 2 {
			if t := &e.Args[0]; t.Kind == facts.TSMember || t.Kind == facts.TSIndex {
				if p.prefix(ctx, t.Object, false) || p.prefix(ctx, t.Index, false) {
					return true
				}
			}
			return p.prefix(ctx, &e.Args[1], false)
		}
		return true
	case facts.TSLogical, facts.TSCond:
		// The first operand decides whether the others run: only it is
		// evaluated before; the await in a lazy operand is read as the
		// suspension (what follows is the continuation).
		if len(e.Args) > 0 {
			p.prefix(ctx, &e.Args[0], false)
		}
		return true
	case facts.TSObject:
		if e.Obj > 0 && e.Obj <= len(f.e.Objects) {
			for _, k := range f.e.Objects[e.Obj-1].Keys {
				if p.prefix(ctx, k.Key, false) || p.prefix(ctx, k.Value, false) {
					return true
				}
			}
		}
		return true
	case facts.TSUnary, facts.TSSpread, facts.TSYield:
		return p.prefix(ctx, e.Object, false)
	}
	for i := range e.Args {
		if p.prefix(ctx, &e.Args[i], false) {
			return true
		}
	}
	return true
}

// holdsAwait reports an await in e (through the calls it references and
// the object literals it writes; not in the functions it holds).
func (p *tsPass) holdsAwait(f *tsFile, rec int, e *facts.TSExpr) bool {
	return tsExprAny(f, rec, e, func(x *facts.TSExpr) bool { return x.Kind == facts.TSAwait })
}

// mayAct reports a subexpression whose evaluation may have an effect: it
// holds a call, new, dynamic import, assignment or update.
func (p *tsPass) mayAct(f *tsFile, rec int, e *facts.TSExpr) bool {
	return tsExprAny(f, rec, e, func(x *facts.TSExpr) bool {
		switch x.Kind {
		case facts.TSRef, facts.TSCall, facts.TSNew, facts.TSImportCall, facts.TSAssign, facts.TSUpdate, facts.TSJSX, facts.TSAwait:
			return true
		}
		return false
	})
}

// tsExprAny reports a node of e satisfying is (through referenced calls
// of rec and object literals).
func tsExprAny(f *tsFile, rec int, e *facts.TSExpr, is func(*facts.TSExpr) bool) bool {
	if e == nil {
		return false
	}
	if is(e) {
		return true
	}
	switch e.Kind {
	case facts.TSRef:
		if e.Ref > 0 && e.Ref <= len(f.e.Funcs[rec].Calls) {
			return tsExprAny(f, rec, &f.e.Funcs[rec].Calls[e.Ref-1].Call, is)
		}
		return false
	case facts.TSObject:
		if e.Obj > 0 && e.Obj <= len(f.e.Objects) {
			for _, k := range f.e.Objects[e.Obj-1].Keys {
				if tsExprAny(f, rec, k.Key, is) || tsExprAny(f, rec, k.Value, is) {
					return true
				}
			}
		}
		return false
	case facts.TSFunc, facts.TSClass:
		return false
	}
	if tsExprAny(f, rec, e.Object, is) || tsExprAny(f, rec, e.Index, is) {
		return true
	}
	for i := range e.Args {
		if tsExprAny(f, rec, &e.Args[i], is) {
			return true
		}
	}
	return false
}

// tsSpanEndsBefore reports a span that ends where b starts or before.
func tsSpanEndsBefore(a, b facts.TSSpan) bool {
	return tsPosLE(a[2], a[3], b[0], b[1])
}

// tsCutRegion is the rest of a try block's body after the event whose
// step always throws there.
type tsCutRegion struct {
	file       string
	rec, block int
	after      facts.TSSpan
}

// cutAway reports a use in a part of a try block no run reaches.
func (p *tsPass) cutAway(f *tsFile, rec, block int, span facts.TSSpan) bool {
	for _, c := range p.prog.cutRegions {
		if c.file == f.path && c.rec == rec && (block == c.block || f.blockWithin(rec, block, c.block)) && tsSpanEndsBefore(c.after, span) {
			return true
		}
	}
	return false
}

// tsCutHolds reports a block inside one of the cut try blocks.
func tsCutHolds(f *tsFile, rec int, cuts []int, block int) bool {
	for _, c := range cuts {
		if block == c || f.blockWithin(rec, block, c) {
			return true
		}
	}
	return false
}

// stopped reports an evaluation that must not go on in the current
// event: the program ended, or a step always threw inside a try block's
// body (the rest of the statement does not run).
func (p *tsPass) stopped() bool {
	return p.prog.dead || p.prog.cut != nil
}

// expose marks the object literals a value is or holds (array elements,
// literal values, transitively) as exposed: code the pass does not read
// may write them through it.
func (p *tsPass) expose(v tsVal) {
	switch v.k {
	case vObjLit:
		if v.ol.exposed {
			return
		}
		v.ol.exposed = true
		for _, k := range v.ol.order {
			p.expose(v.ol.vals[k])
		}
	case vArr:
		for _, x := range v.arr {
			p.expose(x)
		}
	}
}

// olOpen reports an object literal whose absent keys the pass cannot
// prove absent (review TF2 follow-up): a key it lacks reads undefined
// only when the prototype chain cannot supply it and no write the pass
// cannot exclude may have added it: not a literal with a spread, computed
// key, __proto__ or accessor (bad), not handed to code the pass cannot
// follow, not held by a value that escaped, and no repository file may
// write Object.prototype (objectPrototypeWritten). The members of
// Object.prototype itself are read as unknown (member). A write to
// Object.prototype by code outside the repository is EA-5.
func (p *tsPass) olOpen(ol *tsObjLit) bool {
	return ol == nil || ol.bad || ol.handed || ol.exposed || p.objectPrototypeWritten()
}

// objectPrototypeWritten reports a repository file that may write
// Object.prototype, the prototype of every object literal: a store
// through `Object.prototype` (or `globalThis.Object.prototype`), any
// `__proto__`, `getPrototypeOf` or `setPrototypeOf` in a store, call or
// binding, or `Object.prototype` itself handed to a call or bound to a
// name (Object.defineProperty(Object.prototype, ..), an alias). A read
// through it (`Object.prototype.hasOwnProperty.call(..)`) writes nothing.
func (p *tsPass) objectPrototypeWritten() bool {
	if p.objProtoWrites != 0 {
		return p.objProtoWrites == 1
	}
	p.objProtoWrites = -1
	isObjProto := func(e *facts.TSExpr) bool {
		if e == nil || e.Kind != facts.TSMember || e.Name != "prototype" || e.Object == nil {
			return false
		}
		o := e.Object
		if o.Kind == facts.TSMember && o.Name == "Object" && o.Object != nil && o.Object.Kind == facts.TSIdent && (o.Object.Name == "globalThis" || o.Object.Name == "global") {
			return true
		}
		return o.Kind == facts.TSIdent && o.Name == "Object"
	}
	mentions := func(e *facts.TSExpr) bool {
		return e != nil && (e.Kind == facts.TSMember && (e.Name == "__proto__" || e.Name == "getPrototypeOf" || e.Name == "setPrototypeOf") ||
			e.Kind == facts.TSIndex && e.Index != nil && e.Index.Kind == facts.TSString && e.Index.Value == "__proto__")
	}
	// held reports Object.prototype itself in e outside the object of a
	// member read (an argument, an element, a value), or any mention.
	var held func(e *facts.TSExpr, top bool) bool
	held = func(e *facts.TSExpr, top bool) bool {
		if e == nil {
			return false
		}
		if mentions(e) || top && isObjProto(e) {
			return true
		}
		switch e.Kind {
		case facts.TSMember, facts.TSIndex:
			// Object.prototype.x: a read of x.
			return held(e.Object, false) || held(e.Index, true)
		}
		if held(e.Object, true) || held(e.Index, true) {
			return true
		}
		for i := range e.Args {
			if held(&e.Args[i], true) {
				return true
			}
		}
		return false
	}
	inChain := func(e *facts.TSExpr) bool {
		for x := e; x != nil; x = x.Object {
			if isObjProto(x) || mentions(x) {
				return true
			}
		}
		return false
	}
	for _, f := range p.files {
		for i := range f.e.Funcs {
			r := &f.e.Funcs[i]
			for _, st := range r.Stores {
				if inChain(&st.Target) || held(st.Value, true) {
					p.objProtoWrites = 1
					return true
				}
			}
			for _, c := range r.Calls {
				if held(&c.Call, false) {
					p.objProtoWrites = 1
					return true
				}
			}
			for _, b := range r.Bindings {
				if held(b.Value, true) {
					p.objProtoWrites = 1
					return true
				}
			}
		}
		for _, o := range f.e.Objects {
			for _, k := range o.Keys {
				if k.Kind == facts.TSKeyProto || held(k.Value, true) {
					p.objProtoWrites = 1
					return true
				}
			}
		}
	}
	return false
}
