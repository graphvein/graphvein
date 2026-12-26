package entry

import (
	"bytes"
	"fmt"
	"path"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// The Python evaluator (claim file section "Proof rules"): a program runs
// in evaluation order over the captured syntax; nothing is executed. A
// module body runs once per program, where its first import runs; a call
// of a repository function runs its body at the call site; values are
// abstract (literals, library objects, repository functions and modules,
// unknown).

// pyValKind is the kind of an abstract value.
type pyValKind int

const (
	pvUnknown pyValKind = iota
	pvNone
	pvStr
	pvBool
	pvNum
	pvLib    // a library module or member, s the dotted path ("click.command")
	pvStd    // a standard-library module or member ("sys.exit", "builtins.print")
	pvModule // a repository module (file)
	pvFunc   // a repository function, lambda or class record (file, rec)
	pvObj    // a library object (obj)
	pvBound  // an attribute of a library object (obj, s the member)
	pvDeco   // a library decorator bound to its arguments (deco)
	pvAnnot  // tool annotations (attrs)
	pvParam  // a typer.Option or typer.Argument value (args)
	pvTuple  // a tuple of literal numbers (sys.version_info comparisons)
)

// pyVal is an abstract value.
type pyVal struct {
	k    pyValKind
	s    string
	b    bool
	file string
	rec  int
	obj  *pyObj
	deco *pyDeco
	// fn holds what decorators did to a function value.
	fn    *pyFnInfo
	attrs map[string]pyVal
	args  *pyArgs
	nums  []int
	// mkey is the module instance a function value was defined in.
	mkey string
	// toolOf is the server of a fastmcp tool decorator's return value.
	toolOf *pyObj
	// external marks an unknown value that comes from code outside the
	// repository (a dependency): handing a library object to it is EA-5.
	external bool
}

// pyFnInfo is what the decorators applied so far did to a function: a
// decorator outside the read list may replace it (wrapped: its name and
// identity are not known); click's parameter decorators keep it and add
// startup checks (ECK-E3).
type pyFnInfo struct {
	wrapped      bool
	checkUnknown bool
	// through marks a function passed through a repository decorator of
	// the inlined-helper row (EPY-W1: plain or EA-5); runs says how the
	// wrapper runs it, wAsync and fAsync whether the wrapper and the
	// function are coroutine functions, wrapsAt the wrapper's record.
	through        string
	runs           string
	wAsync, fAsync bool
	wrapsAt        int
}

// replaced reports a function value a decorator replaced or wrapped: the
// code that runs when it is called is not its own body.
func (v pyVal) replaced() bool {
	return v.fn != nil && (v.fn.wrapped || v.fn.through != "")
}

// pyArgs are the evaluated arguments of a call.
type pyArgs struct {
	pos   []pyVal
	posX  []facts.PyExpr
	kw    map[string]pyVal
	kwX   map[string]facts.PyExpr
	order []string
	splat bool
}

// pySite is where a registration or object is written.
type pySite struct {
	f    *pyFile
	span facts.PySpan
	hash string
}

// pyDeco is a library decorator with its arguments, applied to the
// definition below it (bottom-up, PYG-262).
type pyDeco struct {
	kind string
	obj  *pyObj
	args *pyArgs
	site pySite
}

// Library object kinds.
const (
	pyKClick   = "click-command" // a click Command or Group
	pyKTyper   = "typer-app"     // a typer.Typer
	pyKTyperC  = "typer-command" // a command registered on a typer app
	pyKMCP     = "mcp-server"    // mcp FastMCP (1.x) or MCPServer (2.x)
	pyKFastMCP = "fastmcp-server"
)

// pyObj is one library object of a program.
type pyObj struct {
	kind  string
	lib   string
	group bool
	site  pySite
	// fn is the callback function value (click command, typer command).
	fn pyVal
	// name is the object's own name (click: literal or derived; typer
	// app: Typer(name=)), nameKnown whether it is known.
	name      string
	nameKnown bool
	nameGiven bool // typer: a name argument was given (None counts)
	hidden    pyTri
	deprec    pyTri
	invokeWO  pyTri
	// callback is a typer group's callback with its priority (3
	// add_typer, 2 @callback, 1 Typer(callback=)), set per source.
	callbacks map[int]pyVal
	regs      []*pyReg
	tools     []*pyToolReg
	opaque    bool
	why       string
	ea5       bool
	checkUnk  bool
	runtime   bool // a use in a handler may change the tools at run time
	root      *pyRoot
	ver       pyVer
	cond      bool
	// createdAfterUnknown: made after a call the pass cannot follow.
	createdAfterUnknown bool
	nameUnknown         bool
	nameNone            bool
	nameLit             int
	fnName              string
	// cbHidden, cbDeprec and cbInvoke are a typer @callback's flags.
	cbHidden, cbDeprec, cbInvoke pyTri
	cbSet                        bool
	// lifespan is a server's lifespan function (runs while serving).
	lifespan pyVal
	// noEffect are the audit rows of each no-effect method called on the
	// object; each must cover the program's line (emit).
	noEffect [][]pyMember
}

// pyTri is a literal flag: unset (the default), a literal, or unknown.
type pyTri struct {
	set, val, unknown bool
}

// pyReg is one child registration on a click group or typer app.
type pyReg struct {
	child     *pyObj
	name      string
	nameKnown bool
	cond      bool
	ea5c      bool
	site      pySite
	typer     bool // an add_typer registration (typer: sub apps after commands)
	order     int
	// own: the child is registered under its own name (click).
	own       bool
	nameGiven bool
	nameNone  bool
	addArgs   *pyArgs
	platform  bool
	// branch: conditional by a branch, loop, try or a conditional caller,
	// not only by an earlier step that may end the program.
	branch bool
}

// pyToolReg is one tool registration on a server.
type pyToolReg struct {
	name                  string
	nameKnown             bool
	fn                    pyVal
	title                 string
	readOnly, destructive *bool
	cond, ea5c            bool
	checkUnk              bool
	site                  pySite
	order                 int
	disabled              bool
	titleUnknown          bool
	annotTitle            string
	annotUnknown          bool
	fnName                string
	platform              bool
}

// pyRoot is a program's root event on an object: the parse of a command
// tree or the run of a server.
type pyRoot struct {
	cond, ea5c bool
	argsBad    bool
	site       pySite
	program    string
	single     *pyObj // typer.run: the one command
}

// pyMod is one executed module of a program.
type pyMod struct {
	f       *pyFile
	env     map[string]pyVal
	running bool
	name    string
	main    bool
	key     string
}

// pyRun is the evaluation of one program.
type pyRun struct {
	// tree lists the commands of the program emitCLI emits up to
	// commandLimit; merged answers typerChildren for it.
	tree     *commandTree[*pyObj]
	merged   *graphQuery[*pyObj, pyMerged]
	p        *pyPass
	prog     pyProgram
	mods     map[string]*pyMod
	objs     []*pyObj
	consumed map[string]bool
	ended    bool
	crashed  bool
	maybe    bool // a step that may end the program ran
	ea5      bool // a call the pass cannot follow ran
	dynamic  bool
	steps    int
	depth    int
	order    int
	executed map[string]map[int]bool
	handlers map[string]map[int]bool
	bound    map[string]map[string][]*pyObj
	modules  map[string]map[string]string
	tainted  map[string]bool // a library whose classes the program writes
	active   map[string]bool // function records on the call stack
	argv     bool            // the program writes its arguments (GPY-34)
	// checkUnk: a startup check of the program the pass cannot decide (a
	// failing check anywhere ends the program at import or at the parse).
	checkUnk bool
	// guardUnknown: a process-entry test the rows do not decide ran.
	guardUnknown bool
	// platform: the step being evaluated runs under a platform test.
	platform bool
	// ambig: the binding being run is in a block of its record that may
	// not run (its value may be the previous one).
	ambig bool
	// ctxReach: the program imports a library member that hands back the
	// server or the request context (tools may change while serving).
	ctxReach map[string]bool
	// quiet > 0 while a value is read only to decide a condition (no
	// reflective reach is recorded).
	quiet int
	// branch: the step being evaluated is conditional by its blocks or its
	// frame (not only by a step that may end the program).
	branch bool
	// ea1 lists the reflective forms on targets the pass cannot identify
	// that put every record of the program on EA-1 (rows EPY-R1..EPY-R4).
	ea1 []string
	// importer is the file whose code first imported a file (GPY-10);
	// fileNames the absolute module name the program first imported a
	// file under.
	importer  map[string]string
	fileNames map[string]string
	// attrReach marks records whose evaluation reached `sys.modules`
	// through an attribute chain (placed by their refusals' verdict).
	attrReach map[string]pyAttrReach
	// hooks are the meta-path finders and path hooks the program installs.
	hooks []pyHook
	// depends caches claimFiles; verdicts the records' classification.
	depends  map[string]bool
	verdicts map[string]reflectVerdict
}

// pyAttrReach is a record whose evaluation read `sys.modules` through an
// attribute chain.
type pyAttrReach struct {
	f   *pyFile
	rec int
	why string
}

// pyFrame is one running record.
type pyFrame struct {
	f       *pyFile
	rec     int
	mod     *pyMod
	env     map[string]pyVal // nil for the module body
	cond    bool
	ea5     bool
	results map[int]pyVal
	ret     pyVal
	retSet  bool
	done    bool
	args    map[string]pyVal
}

// pyMaxSteps bounds the events one program evaluates; pyMaxDepth the
// depth of followed calls.
const (
	pyMaxSteps = 200000
	pyMaxDepth = 12
)

// runProgram evaluates one program and emits its records.
func (p *pyPass) runProgram(prog pyProgram) {
	r := &pyRun{p: p, prog: prog, mods: map[string]*pyMod{}, consumed: map[string]bool{}, executed: map[string]map[int]bool{},
		handlers: map[string]map[int]bool{}, bound: map[string]map[string][]*pyObj{}, modules: map[string]map[string]string{},
		tainted: map[string]bool{}, active: map[string]bool{}, ctxReach: map[string]bool{}, importer: map[string]string{}, fileNames: map[string]string{},
		attrReach: map[string]pyAttrReach{}, verdicts: map[string]reflectVerdict{}}
	if prog.module != "" {
		// GPY-4, GPY-5: the parent packages of the module run first.
		parts := strings.Split(prog.module, ".")
		for i := 1; i < len(parts); i++ {
			if file := r.p.moduleFile(prog.dir, strings.Join(parts[:i], ".")); file != "" {
				r.importFile(file, false, false)
			}
		}
	}
	if prog.module != "" {
		r.fileNames[prog.file] = prog.module
	}
	main := r.importFile(prog.file, prog.kind == pyProgModule, false)
	if prog.kind == pyProgScript && main != nil && !r.ended && !r.crashed {
		// GPY-4: the wrapper imports the module and calls attr().
		v := main.env[prog.target[0]]
		for _, a := range prog.target[1:] {
			v = r.attr(nil, v, a)
		}
		site := pySite{f: main.f, span: main.f.e.Funcs[0].Span, hash: ""}
		switch {
		case v.k == pvObj && (v.obj.kind == pyKClick || v.obj.kind == pyKTyper):
			r.rootEvent(v.obj, &pyArgs{kw: map[string]pyVal{}}, site, r.maybe, r.ea5, prog.name)
		case v.k == pvFunc:
			r.callFunc(nil, v, &pyArgs{kw: map[string]pyVal{}}, r.maybe)
		}
	}
	r.closedWorld()
	r.emit()
}

// importFile runs a repository module once per program (GPY-10) and
// returns it; a module whose body is running returns partially
// initialised (GPY-11).
func (r *pyRun) importFile(file string, main, cond bool) *pyMod {
	key := file
	if main {
		// PYG-334: the main module is a module of its own; an import of
		// its name runs the file again as another module.
		key = "__main__\x00" + file
	}
	if m, ok := r.mods[key]; ok {
		return m
	}
	f := r.p.file(file)
	if f == nil {
		return nil
	}
	m := &pyMod{f: f, env: map[string]pyVal{}, running: true, main: main, key: key}
	r.mods[key] = m
	r.p.loaded[file] = true
	r.markRefusals(f)
	fr := &pyFrame{f: f, rec: 0, mod: m, cond: cond, results: map[int]pyVal{}}
	r.exec(fr)
	m.running = false
	return m
}

// Refusal rows that reach every module or object of the program (the
// namespace, frames, the object graph, code built at run time); every
// other refusal makes the objects its file binds unread.
var pyGlobalRefusals = map[string]bool{"PYG-305": true, "PYG-306": true, "PYG-308": true, "PYG-309": true, "PYG-310": true, "PYG-313": true,
	"PYG-320": true}

// markRefusals is decided at the end of the program (globalRefusals):
// which records ran is known only then.
func (r *pyRun) markRefusals(f *pyFile) {}

// globalRefusals applies the refusals that reach the whole program: one in
// code the program ran or may run (a module body outside a block no
// instance runs, a function the evaluator ran) makes every object unread;
// one in a function the evaluator did not run is reached only through
// calls it cannot follow (EA-5: conditional in the fact tier).
func (r *pyRun) globalRefusals() {
	seen := map[string]bool{}
	for _, m := range r.mods {
		f := m.f
		if seen[f.path] {
			continue
		}
		seen[f.path] = true
		for _, ref := range f.e.Refusals {
			if !pyGlobalRefusals[ref.Row] || r.boundedReach(f, ref) {
				continue
			}
			rec := ref.Func - 1
			if rec < 0 || rec >= len(f.e.Funcs) {
				r.setDynamic(ref.Row + " " + ref.Kind + " at " + f.path)
				continue
			}
			if r.executed[f.path][rec] {
				if !r.neverIn(f, rec, ref.Block) {
					if pyTrace != nil {
						pyTrace(fmt.Sprintf("  reflective %s %s at %s:%d (record %d)", ref.Row, ref.Kind, f.path, ref.Span[0], rec))
					}
					r.reflective(f, rec, ref)
				}
				continue
			}
			if r.neverIn(f, rec, ref.Block) {
				continue
			}
			for _, o := range r.objs {
				o.createdAfterUnknown = true
			}
		}
	}
	for _, a := range r.attrReach {
		// sys.modules read through an attribute chain in a record whose
		// own refusals did not place it (an alias, no marker).
		if v, ok := r.verdicts[a.f.path+"\x00"+strconv.Itoa(a.rec)]; !ok || v.refuse {
			r.setDynamic(a.why)
		}
	}
	for _, h := range r.hooks {
		if c, ok := r.hookAffects(h); ok {
			r.setDynamic(fmt.Sprintf("an import hook at %s naming %q, a module the claims depend on", h.site, c))
			continue
		}
		r.ea1 = append(r.ea1, "an import hook at "+h.site)
		if pyTrace != nil {
			pyTrace("  EA-1: an import hook at " + h.site)
		}
	}
}

// reflective classifies a refusal that reaches the whole program in code
// the program ran: one of the forms rows EPY-R1..EPY-R4 bound is read
// under EA-1 unless its record's verdict refuses; any other makes every
// object unread.
func (r *pyRun) reflective(f *pyFile, rec int, ref facts.PyEntryRefusal) {
	if !pyEA1Rows[ref.Row] || ref.Row == "PYG-308" && !pyEA1Kinds[ref.Kind] {
		r.dynamic = true
		return
	}
	key := f.path + "\x00" + strconv.Itoa(rec)
	_, seen := r.verdicts[key]
	v := r.reflectRecord(f, rec)
	if seen {
		return
	}
	if v.refuse {
		r.setDynamic(v.why)
		return
	}
	r.ea1 = append(r.ea1, v.why)
	if pyTrace != nil {
		pyTrace("  EA-1: reflective forms on unidentified targets in " + v.why)
	}
}

// pyFreshObjects are the standard-library callables whose call returns a
// new object holding only its arguments (the reach row of PYG-308 for
// `__dict__`): its namespace reaches nothing of the program when every
// argument is a literal.
var pyFreshObjects = map[string]bool{"logging.makeLogRecord": true, "logging.LogRecord": true, "types.SimpleNamespace": true,
	"argparse.Namespace": true}

// boundedReach reports a refusal of a reflective form whose reach is
// bounded (the reach rows of PYG-308 and PYG-309): an import by a literal
// absolute module name the resolver proves outside the repository and no
// admitted library (`importlib.import_module("exceptiongroup")`), read as
// the plain import (an imported dependency's code is a call the pass
// cannot follow, EA-5); the `__dict__` of a pyFreshObjects call whose
// arguments are all literals (`logging.makeLogRecord({}).__dict__`). Any
// other form, a relative or computed name, a repository module or an
// admitted library, an argument that is no literal, reaches the program.
func (r *pyRun) boundedReach(f *pyFile, ref facts.PyEntryRefusal) bool {
	switch {
	case ref.Row == "PYG-309" && (ref.Kind == "importlib.import_module" || ref.Kind == "import_module" || ref.Kind == "__import__"):
		for _, imp := range f.e.Imports {
			if imp.Kind != facts.PyImportDynamic || imp.Span != ref.Span {
				continue
			}
			if imp.Module == "" || strings.HasPrefix(imp.Module, ".") || facts.PyEntryLibrary(imp.Module) != "" || imp.Module == "__main__" {
				return false
			}
			return r.p.in.PyModules.Resolve(f.path, imp.Module).External
		}
	case ref.Row == "PYG-308" && ref.Kind == "__dict__":
		rec := ref.Func - 1
		if rec < 0 || rec >= len(f.e.Funcs) {
			return false
		}
		src := r.p.in.Sources[f.path]
		start, end := pyOffset(src, ref.Span[0], ref.Span[1]), pyOffset(src, ref.Span[2], ref.Span[3])
		if start < 0 || end < start || end > len(src) {
			return false
		}
		for _, c := range f.e.Funcs[rec].Calls {
			cs, ce := pyOffset(src, c.Span[0], c.Span[1]), pyOffset(src, c.Span[2], c.Span[3])
			if cs != start || ce < cs || ce >= end || strings.TrimSpace(string(src[ce:end])) != ".__dict__" {
				continue
			}
			return r.freshCall(f, rec, &c.Call)
		}
	}
	return false
}

// freshCall reports a call of a pyFreshObjects callable, named through
// the module's bindings of a standard-library module or function, whose
// arguments are all literals.
func (r *pyRun) freshCall(f *pyFile, rec int, call *facts.PyExpr) bool {
	if call.Kind != facts.PyCall || call.Object == nil || !pyFreshObjects[r.stdCallee(f, rec, call.Object)] {
		return false
	}
	for i := range call.Args {
		if !pyLiteralExpr(&call.Args[i]) {
			return false
		}
	}
	return true
}

// stdCallee is the name a callee chain gives a module outside the
// repository through a plain module-level import of its first name
// ("logging.makeLogRecord" for `import logging` and
// `logging.makeLogRecord`), or "" when it names anything else or the
// record binds the name locally.
func (r *pyRun) stdCallee(f *pyFile, rec int, e *facts.PyExpr) string {
	switch e.Kind {
	case facts.PyIdent:
		if f.locals[rec][e.Name] && rec != 0 || !pyPlainImport(f, e.Name) || facts.PyEntryLibrary(e.Name) != "" {
			return ""
		}
		if !r.p.in.PyModules.Resolve(f.path, e.Name).External {
			return ""
		}
		return e.Name
	case facts.PyAttr:
		if e.Object != nil {
			if base := r.stdCallee(f, rec, e.Object); base != "" {
				return base + "." + e.Name
			}
		}
	}
	return ""
}

// pyPlainImport reports a module-level name the file binds only by plain
// imports of that module (`import logging`, `import logging.handlers`)
// and no record declares global: whenever the module's code reads it, it
// is that module.
func pyPlainImport(f *pyFile, name string) bool {
	n := 0
	for i, fn := range f.e.Funcs {
		if i > 0 && f.globals[i][name] {
			return false
		}
		if i > 0 {
			continue
		}
		for _, b := range fn.Bindings {
			for _, x := range b.Names {
				if x != name {
					continue
				}
				if b.Kind != facts.PyBindImport || b.Import < 1 || b.Import > len(f.e.Imports) {
					return false
				}
				imp := f.e.Imports[b.Import-1]
				if imp.Kind != facts.PyImport {
					return false
				}
				for _, in := range imp.Names {
					if top, _, _ := strings.Cut(in.Name, "."); in.Local == name && top != name {
						return false
					}
				}
				n++
			}
		}
	}
	return n > 0
}

// pyLiteralExpr reports a literal: a string, bytes, number, boolean,
// None or ellipsis, a keyword argument with a literal value, or a list,
// tuple, set or dictionary of literals.
func pyLiteralExpr(e *facts.PyExpr) bool {
	switch e.Kind {
	case facts.PyString, facts.PyBytes, facts.PyNumber, facts.PyBool, facts.PyNone, facts.PyEllipsis:
		return true
	case facts.PyKeyword:
		return e.Object != nil && pyLiteralExpr(e.Object)
	case facts.PyList, facts.PyTuple, facts.PySet, facts.PyDict, facts.PyPair:
		for i := range e.Args {
			if !pyLiteralExpr(&e.Args[i]) {
				return false
			}
		}
		return true
	}
	return false
}

// pyEvent is one step of a record's body.
type pyEvent struct {
	span  facts.PySpan
	kind  int
	index int
	block int
}

const (
	pyEvCall = iota
	pyEvBinding
	pyEvStore
	pyEvRaise
	pyEvReturn
)

// events lists a record's steps in source order (a call before the
// binding or statement it is part of when both start at one position).
func (f *pyFile) events(rec int) []pyEvent {
	r := f.e.Funcs[rec]
	var out []pyEvent
	for i, c := range r.Calls {
		out = append(out, pyEvent{c.Span, pyEvCall, i, c.Block})
	}
	for i, b := range r.Bindings {
		out = append(out, pyEvent{b.Span, pyEvBinding, i, b.Block})
	}
	for i, s := range r.Stores {
		out = append(out, pyEvent{s.Span, pyEvStore, i, s.Block})
	}
	for i, x := range r.Raises {
		out = append(out, pyEvent{x.Span, pyEvRaise, i, x.Block})
	}
	for i, x := range r.Returns {
		out = append(out, pyEvent{x.Span, pyEvReturn, i, x.Block})
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i].span, out[j].span
		if a[0] != b[0] {
			return a[0] < b[0]
		}
		if a[1] != b[1] {
			return a[1] < b[1]
		}
		// A binding's value is evaluated before the binding.
		return out[i].kind < out[j].kind
	})
	return out
}

// Block states.
const (
	pyCertain = iota
	pyCond
	pyNever
)

// blockState decides whether a block of a running record runs for sure,
// may run, or never runs.
func (r *pyRun) blockState(fr *pyFrame, block int) int {
	rec := fr.f.e.Funcs[fr.rec]
	if fr.f.never[fr.rec][block] {
		return pyNever
	}
	state := pyCertain
	for b := block; b > 0 && b < len(rec.Blocks); {
		blk := rec.Blocks[b]
		switch blk.Kind {
		case facts.PyBlockBody, facts.PyBlockDecorator, facts.PyBlockDefault, facts.PyBlockIf:
		case facts.PyBlockThen, facts.PyBlockElse:
			parent := rec.Blocks[blk.Parent]
			d := r.decide(fr, parent.Cond)
			switch {
			case d == 0 && pyGuardLike(parent.Cond):
				// A process-entry test outside the forms the rows decide
				// (`__spec__`, `sys.modules["__main__"]`, ...): which
				// program runs the block is not known; the program claims
				// nothing.
				r.guardUnknown = true
				state = pyCond
			case d == 0:
				state = pyCond
				if pyPlatformLike(parent.Cond) {
					// GPY-20: no platform is standing; what the branch
					// registers is not claimed.
					r.platform = true
				}
			case (d > 0) != (blk.Kind == facts.PyBlockThen):
				return pyNever
			}
		case facts.PyBlockNever, facts.PyBlockAnnotation:
			return pyNever
		default:
			state = pyCond
		}
		if blk.Parent >= b {
			break
		}
		b = blk.Parent
	}
	return state
}

// decide evaluates a condition the rows decide: 1 true, -1 false, 0 not
// decided (the main guard PYG-282 / GPY-7, TYPE_CHECKING PYG-297 /
// GPY-15, literals, sys.version_info at 3.14 GPY-20).
func (r *pyRun) decide(fr *pyFrame, x *facts.PyExpr) int {
	if x == nil {
		return 0
	}
	switch x.Kind {
	case facts.PyBool:
		return map[bool]int{true: 1, false: -1}[x.Value == "True"]
	case facts.PyNone:
		return -1
	case facts.PyNumber:
		if x.Value == "0" {
			return -1
		}
		return 1
	case facts.PyNot:
		return -r.decide(fr, x.Object)
	case facts.PyIdent, facts.PyAttr:
		v := r.evalQuiet(fr, x)
		if v.k == pvStd && v.s == "typing.TYPE_CHECKING" {
			return -1
		}
		if v.k == pvBool {
			return map[bool]int{true: 1, false: -1}[v.b]
		}
	case facts.PyCompare:
		if len(x.Args) != 2 {
			return 0
		}
		if x.Name == "in" || x.Name == "not in" {
			// A membership test yields a bool: `x in sys.modules` reaches
			// no module (the reach row of PYG-308).
			r.quiet++
			defer func() { r.quiet-- }()
		}
		a, b := r.evalQuiet(fr, &x.Args[0]), r.evalQuiet(fr, &x.Args[1])
		switch {
		case a.k == pvStr && b.k == pvStr && (x.Name == "==" || x.Name == "!="):
			eq := a.s == b.s
			if (x.Name == "==") == eq {
				return 1
			}
			return -1
		case a.k == pvTuple && b.k == pvTuple:
			c := pyCmpInts(a.nums, b.nums)
			ok := map[string]bool{"<": c < 0, "<=": c <= 0, ">": c > 0, ">=": c >= 0, "==": c == 0, "!=": c != 0}
			if res, known := ok[x.Name]; known {
				if res {
					return 1
				}
				return -1
			}
		}
	}
	return 0
}

func pyCmpInts(a, b []int) int {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			if a[i] < b[i] {
				return -1
			}
			return 1
		}
	}
	return len(a) - len(b)
}

// exec runs a record's body.
func (r *pyRun) exec(fr *pyFrame) {
	r.mark(fr.f, fr.rec)
	rec := fr.f.e.Funcs[fr.rec]
	for _, ev := range fr.f.events(fr.rec) {
		if r.ended || r.crashed || fr.done {
			return
		}
		r.steps++
		if r.steps > pyMaxSteps {
			r.crashed = true
			return
		}
		r.platform = false
		state := r.blockState(fr, ev.block)
		if state == pyNever {
			continue
		}
		cond := fr.cond || state == pyCond || r.maybe
		savedBranch := r.branch
		r.branch = fr.cond || state == pyCond
		switch ev.kind {
		case pyEvCall:
			r.call(fr, ev.index)
		case pyEvBinding:
			// A step before that may end the program makes what follows
			// conditional, not ambiguous: a binding in this record's
			// straight-line code holds its value when it runs.
			r.ambig = state == pyCond
			r.binding(fr, rec.Bindings[ev.index], cond)
			r.ambig = false
		case pyEvStore:
			r.store(fr, rec.Stores[ev.index])
		case pyEvRaise:
			x := rec.Raises[ev.index]
			if x.Kind == facts.PyAssert && x.Value != nil && r.decide(fr, x.Value) > 0 {
				continue
			}
			if cond || x.Kind == facts.PyAssert {
				r.maybe = true
			} else {
				r.crashed = true
			}
		case pyEvReturn:
			x := rec.Returns[ev.index]
			if fr.rec > 0 {
				v := pyVal{k: pvNone}
				if x.Value != nil {
					v = r.eval(fr, x.Value)
					r.consumeIn(fr, x.Span, "")
				}
				if cond {
					fr.ret = pyVal{}
					fr.retSet = true
				} else {
					if !fr.retSet {
						fr.ret = v
					}
					fr.retSet = true
					fr.done = true
				}
			}
		}
		r.branch = savedBranch
	}
}

func (r *pyRun) mark(f *pyFile, rec int) {
	if r.executed[f.path] == nil {
		r.executed[f.path] = map[int]bool{}
	}
	r.executed[f.path][rec] = true
}

// consumeIn marks the uses of a record inside span as read by the
// evaluator: the callee chain and direct arguments of a call (ctx
// "call"), or every use inside the span (ctx "").
func (r *pyRun) consumeIn(fr *pyFrame, span facts.PySpan, mode string) {
	rec := fr.f.e.Funcs[fr.rec]
	var inner []facts.PySpan
	if mode == "call" || mode == "args" {
		for _, c := range rec.Calls {
			if c.Span != span && pySpanWithin(c.Span, span) {
				inner = append(inner, c.Span)
			}
		}
	}
	for i, u := range rec.Uses {
		if !pySpanWithin(u.Span, span) {
			continue
		}
		if mode == "call" || mode == "args" {
			if u.Ctx != facts.PyCtxArg && (mode == "args" || u.Ctx != facts.PyCtxCallee) {
				continue
			}
			nested := false
			for _, s := range inner {
				if pySpanWithin(u.Span, s) {
					nested = true
				}
			}
			if nested {
				continue
			}
		}
		r.consumed[r.useKey(fr.f, fr.rec, i)] = true
	}
}

func (r *pyRun) useKey(f *pyFile, rec, i int) string {
	return f.path + "\x00" + strconv.Itoa(rec) + "\x00" + strconv.Itoa(i)
}

// lookup resolves a name in a frame.
func (r *pyRun) lookup(fr *pyFrame, name string) pyVal {
	if fr != nil && fr.env != nil && fr.f.locals[fr.rec][name] && !fr.f.globals[fr.rec][name] {
		return fr.env[name]
	}
	if fr != nil {
		if v, ok := fr.mod.env[name]; ok {
			return v
		}
		if name == "__name__" {
			// GPY-7: "__main__" exactly in the module the program runs as
			// its main module; an imported module's own name otherwise
			// (a console script imports its module: false there too).
			if fr.mod.main {
				return pyVal{k: pvStr, s: "__main__"}
			}
			return pyVal{k: pvStr, s: "<imported module " + fr.f.path + ">"}
		}
	}
	switch name {
	case "True", "False":
		return pyVal{k: pvBool, b: name == "True"}
	case "None":
		return pyVal{k: pvNone}
	}
	return pyVal{k: pvStd, s: "builtins." + name}
}

// set binds a name in a frame (module scope unless the record binds it).
func (r *pyRun) set(fr *pyFrame, name string, v pyVal, cond bool) {
	env := fr.mod.env
	module := true
	if fr.env != nil && !fr.f.globals[fr.rec][name] {
		env, module = fr.env, false
	}
	if module && v.k == pvObj {
		if r.bound[fr.f.path] == nil {
			r.bound[fr.f.path] = map[string][]*pyObj{}
		}
		r.bound[fr.f.path][name] = append(r.bound[fr.f.path][name], v.obj)
	}
	if cond && (r.ambig || module && fr.env != nil && fr.cond) {
		// A value that may be one of two is no proven object.
		v = pyVal{}
	}
	env[name] = v
	if module && v.k == pvModule {
		if r.modules[fr.f.path] == nil {
			r.modules[fr.f.path] = map[string]string{}
		}
		r.modules[fr.f.path][name] = v.file
	}
}

// binding runs one binding.
func (r *pyRun) binding(fr *pyFrame, bd facts.PyBinding, cond bool) {
	switch bd.Kind {
	case facts.PyBindAssign, facts.PyBindWalrus:
		if bd.Value == nil {
			return
		}
		v := r.eval(fr, bd.Value)
		if bd.Value.Kind == facts.PyIdent || bd.Value.Kind == facts.PyAttr {
			r.consumeIn(fr, bd.Span, "")
		} else {
			r.consumeTargets(fr, bd.Span, bd.Names)
		}
		if len(bd.Names) == 1 && bd.Op == "=" && bd.Pattern == nil {
			r.set(fr, bd.Names[0], v, cond)
			return
		}
		if bd.Op != "=" && v.k == pvObj {
			r.opaque(v.obj, "an augmented assignment")
		}
		for _, n := range bd.Names {
			r.set(fr, n, pyVal{}, cond)
		}
	case facts.PyBindImport, facts.PyBindStar:
		r.importBinding(fr, bd, cond)
	case facts.PyBindFunction:
		v := pyVal{k: pvFunc, file: fr.f.path, rec: bd.Func - 1, fn: &pyFnInfo{}, mkey: fr.mod.key}
		v = r.decorate(fr, fr.f.e.Funcs[bd.Func-1].Decorators, v, cond)
		r.consumeTargets(fr, bd.Span, bd.Names)
		for _, n := range bd.Names {
			r.set(fr, n, v, cond)
		}
	case facts.PyBindClass:
		cls := fr.f.e.Classes[bd.Class-1]
		v := pyVal{k: pvFunc, file: fr.f.path, rec: cls.Body - 1}
		if len(cls.Decorators) > 0 {
			v = r.decorate(fr, cls.Decorators, pyVal{}, cond)
		}
		if cls.Body > 0 {
			// A class body runs at definition (PYG-285).
			body := &pyFrame{f: fr.f, rec: cls.Body - 1, mod: fr.mod, env: map[string]pyVal{}, cond: cond, results: map[int]pyVal{}}
			r.exec(body)
		}
		for _, n := range bd.Names {
			r.set(fr, n, v, cond)
		}
	case facts.PyBindGlobal, facts.PyBindNonlocal, facts.PyBindAnnotation, facts.PyBindTypeParam, facts.PyBindComprehend:
	default:
		for _, n := range bd.Names {
			r.set(fr, n, pyVal{}, cond)
		}
	}
}

// consumeTargets marks the target uses of a binding as read.
func (r *pyRun) consumeTargets(fr *pyFrame, span facts.PySpan, names []string) {
	rec := fr.f.e.Funcs[fr.rec]
	for i, u := range rec.Uses {
		if u.Ctx == facts.PyCtxTarget && pySpanWithin(u.Span, span) {
			r.consumed[r.useKey(fr.f, fr.rec, i)] = true
		}
	}
}

// importBinding runs an import statement's binding (GPY-10, PYG-279).
func (r *pyRun) importBinding(fr *pyFrame, bd facts.PyBinding, cond bool) {
	if bd.Import <= 0 || bd.Import > len(fr.f.e.Imports) {
		return
	}
	imp := fr.f.e.Imports[bd.Import-1]
	r.consumeTargets(fr, bd.Span, bd.Names)
	switch imp.Kind {
	case facts.PyImport:
		for _, n := range imp.Names {
			local := n.Local
			if local == "" {
				local, _, _ = strings.Cut(n.Name, ".")
			}
			top, _, _ := strings.Cut(n.Name, ".")
			if local == top {
				// `import a.b` runs a and a.b and binds a.
				r.moduleValue(fr, n.Name, cond)
				r.set(fr, local, r.moduleValue(fr, top, cond), cond)
				continue
			}
			r.set(fr, local, r.moduleValue(fr, n.Name, cond), cond)
		}
	case facts.PyImportFrom:
		mod := r.moduleValue(fr, imp.Module, cond)
		for _, n := range imp.Names {
			local := n.Local
			if local == "" {
				local = n.Name
			}
			v := r.attr(fr, mod, n.Name)
			if mod.k == pvLib && pyContextReach[n.Name] {
				r.ctxReach[pyLibOf(mod.s)] = true
			}
			if mod.k == pvModule && v.k == pvUnknown {
				// A submodule (`from pkg import mod`).
				sub := imp.Module + "." + n.Name
				if strings.HasSuffix(imp.Module, ".") {
					sub = imp.Module + n.Name
				}
				if sm := r.moduleValue(fr, sub, cond); sm.k == pvModule {
					v = sm
				}
			}
			r.set(fr, local, v, cond)
		}
	case facts.PyImportStar:
		mod := r.moduleValue(fr, imp.Module, cond)
		if mod.k == pvModule {
			m := r.mods[mod.file]
			if m == nil {
				return
			}
			for name, v := range m.env {
				if v.k == pvObj {
					// A star import copies the object under a name the
					// rows do not follow.
					r.opaque(v.obj, "a star import of its module")
				}
				_ = name
			}
		}
	}
}

// moduleValue resolves a module name of the running file and runs a
// repository module (once per program).
func (r *pyRun) moduleValue(fr *pyFrame, name string, cond bool) pyVal {
	if name == "" {
		return pyVal{}
	}
	if name == "__main__" {
		// The main module reached by its name (PYG-308's reach).
		r.setDynamic("import __main__ in " + fr.f.path)
		return pyVal{}
	}
	if !strings.HasPrefix(name, ".") {
		if lib := facts.PyEntryLibrary(name); lib != "" {
			m := r.p.in.PyModules.Resolve(fr.f.path, name)
			if m.External {
				return pyVal{k: pvLib, s: name}
			}
			if m.File == "" && len(m.Dirs) == 0 {
				return pyVal{}
			}
			// GPY-32: library code inside the repository is not the
			// audited library.
		}
	}
	if !strings.HasPrefix(name, ".") && strings.Contains(name, ".") && facts.PyEntryLibrary(name) == "" {
		// GPY-10: the parent packages run first.
		parts := strings.Split(name, ".")
		for i := 1; i < len(parts); i++ {
			r.moduleValue(fr, strings.Join(parts[:i], "."), cond)
		}
	}
	m := r.p.in.PyModules.Resolve(fr.f.path, name)
	switch {
	case m.File != "":
		if strings.HasPrefix(name, ".") || facts.PyEntryLibrary(name) == "" {
			if _, ok := r.p.files[m.File]; ok {
				if _, run := r.mods[m.File]; !run && r.importer[m.File] == "" && m.File != fr.f.path {
					r.importer[m.File] = fr.f.path
				}
				if _, named := r.fileNames[m.File]; !named && !strings.HasPrefix(name, ".") {
					r.fileNames[m.File] = name
				}
				r.importFile(m.File, false, cond || fr.cond)
			}
			// A module without an entry payload runs nothing the rows
			// read (an empty package `__init__.py`).
			return pyVal{k: pvModule, file: m.File}
		}
		return pyVal{}
	case len(m.Dirs) > 0:
		return pyVal{k: pvModule, file: ""}
	case m.External:
		if pyStdlib(name) {
			return pyVal{k: pvStd, s: name}
		}
		return pyVal{external: true}
	}
	if pyStdlib(name) {
		return pyVal{k: pvStd, s: name}
	}
	r.unresolved(fr, name)
	return pyVal{}
}

// unresolved handles an import the module resolver refuses or cannot find:
// a repository module it may name that this program already runs is
// reached by a binding the evaluator cannot follow, so every object that
// module binds is unread (the closed world cannot see the reach).
func (r *pyRun) unresolved(fr *pyFrame, name string) {
	rel := strings.ReplaceAll(strings.TrimLeft(name, "."), ".", "/")
	if rel == "" {
		return
	}
	for d := path.Dir(fr.f.path); ; d = path.Dir(d) {
		for _, cand := range []string{path.Join(d, rel+".py"), path.Join(d, rel, "__init__.py")} {
			for _, objs := range r.bound[path.Clean(cand)] {
				for _, o := range objs {
					r.opaque(o, "reached through an import the resolver does not decide: "+name)
				}
			}
			if dirPrefix := path.Join(d, rel) + "/"; true {
				for file, names := range r.bound {
					if strings.HasPrefix(file, dirPrefix) {
						for _, objs := range names {
							for _, o := range objs {
								r.opaque(o, "reached through an import the resolver does not decide: "+name)
							}
						}
					}
				}
			}
		}
		if d == "." || d == "/" {
			return
		}
	}
}

// attr reads an attribute of a value.
func (r *pyRun) attr(fr *pyFrame, v pyVal, name string) pyVal {
	switch v.k {
	case pvLib:
		return pyVal{k: pvLib, s: v.s + "." + name}
	case pvStd:
		if name == "modules" && (v.s == "sys" || strings.HasSuffix(v.s, ".sys")) || name == "__dict__" {
			// PYG-308 reached through an attribute chain.
			where := ""
			if fr != nil {
				where = fmt.Sprintf(" in %s record %d (%s)", fr.f.path, fr.rec, fr.f.e.Funcs[fr.rec].Name)
			}
			if name == "modules" && fr != nil && r.quiet == 0 {
				// Placed by the verdict of the record's refusals (rows
				// EPY-R1, EPY-R3) at the end of the program.
				r.attrReach[fr.f.path+"\x00"+strconv.Itoa(fr.rec)] = pyAttrReach{f: fr.f, rec: fr.rec, why: v.s + "." + name + where}
			} else {
				r.setDynamic(v.s + "." + name + where)
			}
		}
		return pyVal{k: pvStd, s: v.s + "." + name}
	case pvModule:
		if m := r.mods[v.file]; m != nil {
			if x, ok := m.env[name]; ok {
				return x
			}
		}
		return pyVal{}
	case pvObj:
		return pyVal{k: pvBound, obj: v.obj, s: name}
	case pvFunc:
		if v.toolOf != nil {
			r.opaque(v.toolOf, "the value its tool decorator returned is used")
		}
	}
	return pyVal{external: v.external}
}

// evalQuiet evaluates an expression without side effects on calls (a
// condition: calls are evaluated by their own events).
func (r *pyRun) evalQuiet(fr *pyFrame, x *facts.PyExpr) pyVal {
	if x == nil {
		return pyVal{}
	}
	switch x.Kind {
	case facts.PyIdent:
		return r.lookup(fr, x.Name)
	case facts.PyAttr:
		base := r.evalQuiet(fr, x.Object)
		if base.k == pvStd && base.s == "sys" && x.Name == "version_info" {
			return pyVal{k: pvTuple, nums: []int{3, 14}}
		}
		return r.attr(fr, base, x.Name)
	case facts.PyIndex:
		r.evalQuiet(fr, x.Object)
		return pyVal{}
	case facts.PyTuple:
		var nums []int
		for _, a := range x.Args {
			if a.Kind != facts.PyNumber {
				return pyVal{}
			}
			n, err := strconv.Atoi(a.Value)
			if err != nil {
				return pyVal{}
			}
			nums = append(nums, n)
		}
		return pyVal{k: pvTuple, nums: nums}
	}
	return r.literal(x)
}

func (r *pyRun) literal(x *facts.PyExpr) pyVal {
	switch x.Kind {
	case facts.PyString:
		return pyVal{k: pvStr, s: x.Value}
	case facts.PyBool:
		return pyVal{k: pvBool, b: x.Value == "True"}
	case facts.PyNone:
		return pyVal{k: pvNone}
	case facts.PyNumber:
		return pyVal{k: pvNum, s: x.Value}
	}
	return pyVal{}
}

// eval evaluates an expression of a running record.
func (r *pyRun) eval(fr *pyFrame, x *facts.PyExpr) pyVal {
	if x == nil {
		return pyVal{}
	}
	switch x.Kind {
	case facts.PyIdent, facts.PyAttr, facts.PyTuple:
		if x.Kind == facts.PyAttr && x.Object != nil && x.Object.Kind == facts.PyRef {
			return r.attr(fr, r.eval(fr, x.Object), x.Name)
		}
		return r.evalQuiet(fr, x)
	case facts.PyRef:
		return r.call(fr, x.Ref-1)
	case facts.PyLambda:
		return pyVal{k: pvFunc, file: fr.f.path, rec: x.Func - 1, fn: &pyFnInfo{}, mkey: fr.mod.key}
	case facts.PyDict:
		attrs := map[string]pyVal{}
		for _, a := range x.Args {
			if a.Kind != facts.PyPair || len(a.Args) != 2 || a.Args[0].Kind != facts.PyString {
				return pyVal{}
			}
			attrs[a.Args[0].Value] = r.eval(fr, &a.Args[1])
		}
		return pyVal{k: pvAnnot, attrs: attrs}
	}
	return r.literal(x)
}

// call evaluates call idx of the running record once.
func (r *pyRun) call(fr *pyFrame, idx int) pyVal {
	if v, ok := fr.results[idx]; ok {
		return v
	}
	rec := fr.f.e.Funcs[fr.rec]
	if idx < 0 || idx >= len(rec.Calls) {
		return pyVal{}
	}
	fr.results[idx] = pyVal{}
	c := rec.Calls[idx]
	saved := r.platform
	r.platform = false
	state := r.blockState(fr, c.Block)
	r.platform = r.platform || saved
	if state == pyNever {
		return pyVal{}
	}
	cond := fr.cond || state == pyCond || r.maybe
	savedBranch := r.branch
	r.branch = r.branch || fr.cond || state == pyCond
	defer func() { r.branch = savedBranch }()
	callee := r.eval(fr, c.Call.Object)
	args := r.args(fr, c.Call.Args)
	site := pySite{f: fr.f, span: c.Span, hash: c.Hash}
	if callee.toolOf != nil {
		// fastmcp: the value a tool decorator returned, called or read
		// (a FunctionTool in 2.x, a setting decides in 3.x).
		r.opaque(callee.toolOf, "the value its tool decorator returned is used")
	}
	mode := "call"
	if callee.k == pvUnknown {
		// The callee is no value the rows model: only the arguments
		// handed to it are read (EA-5).
		mode = "args"
	}
	r.consumeIn(fr, c.Span, mode)
	v := r.apply(fr, callee, args, site, cond)
	fr.results[idx] = v
	return v
}

// args evaluates call arguments.
func (r *pyRun) args(fr *pyFrame, xs []facts.PyExpr) *pyArgs {
	a := &pyArgs{kw: map[string]pyVal{}, kwX: map[string]facts.PyExpr{}}
	for i := range xs {
		x := &xs[i]
		switch x.Kind {
		case facts.PyKeyword:
			a.kw[x.Name] = r.eval(fr, x.Object)
			if x.Object != nil {
				a.kwX[x.Name] = *x.Object
			}
			a.order = append(a.order, x.Name)
		case facts.PyStar, facts.PyDoubleStar:
			a.splat = true
			r.eval(fr, x.Object)
		default:
			a.pos = append(a.pos, r.eval(fr, x))
			a.posX = append(a.posX, *x)
		}
	}
	return a
}

// all returns every argument value.
func (a *pyArgs) all() []pyVal {
	out := append([]pyVal(nil), a.pos...)
	for _, k := range a.order {
		out = append(out, a.kw[k])
	}
	return out
}

// apply calls a value.
func (r *pyRun) apply(fr *pyFrame, callee pyVal, a *pyArgs, site pySite, cond bool) pyVal {
	switch callee.k {
	case pvLib:
		return r.libCall(fr, callee.s, a, site, cond)
	case pvStd:
		return r.stdCall(fr, callee.s, a, cond)
	case pvFunc:
		return r.callFunc(fr, callee, a, cond)
	case pvBound:
		return r.method(fr, callee.obj, callee.s, a, site, cond)
	case pvObj:
		return r.callObj(callee.obj, a, site, cond)
	case pvDeco:
		if len(a.pos) == 1 && len(a.kw) == 0 && !a.splat {
			return r.applyDeco(fr, callee.deco, a.pos[0], cond, site)
		}
	}
	r.unknownCall(a, cond)
	return pyVal{external: true}
}

// unknownCall is a call the pass cannot follow (EA-5): what follows may
// not run, and a library object handed to it may be changed.
func (r *pyRun) unknownCall(a *pyArgs, cond bool) {
	r.ea5 = true
	for _, v := range a.all() {
		r.escape(v)
	}
}

// escape hands a value to code the pass does not follow.
func (r *pyRun) escape(v pyVal) {
	switch v.k {
	case pvObj, pvBound:
		v.obj.ea5 = true
	case pvDeco:
		if v.deco.obj != nil {
			v.deco.obj.ea5 = true
		}
	}
}

// stdCall classifies a standard-library call by the runtime audit (rows
// PYR-n).
func (r *pyRun) stdCall(fr *pyFrame, name string, a *pyArgs, cond bool) pyVal {
	module, member := "builtins", strings.TrimPrefix(name, "builtins.")
	if !strings.HasPrefix(name, "builtins.") {
		module, member = pyRuntimeSplit(name)
	}
	if std := strings.TrimPrefix(name, "os."); strings.HasPrefix(std, "sys.argv.") || strings.HasPrefix(std, "sys.orig_argv.") {
		// GPY-34: a list method on the arguments (append, insert, ...).
		r.argvWritten()
		return pyVal{}
	}
	if std := strings.TrimPrefix(name, "os."); strings.HasPrefix(std, "sys.meta_path.") || strings.HasPrefix(std, "sys.path_hooks.") {
		// A meta-path finder or path hook installed (row EPY-R2): EA-1
		// unless it names what the claims depend on (closedWorld).
		r.hook(fr, a)
		return pyVal{}
	}
	class, _ := pyRuntimeClass(module, member)
	switch class {
	case "exits":
		if cond {
			r.maybe = true
		} else {
			r.ended = true
		}
	case "returns", "-":
		for _, v := range a.all() {
			if v.k == pvObj || v.k == pvBound {
				// isinstance, print, id ...: reads it, changes nothing.
				continue
			}
		}
	case "defers":
		// The work runs later, if ever (PYG-291): a function handed over
		// does not run now.
	case "may-raise", "may-block", "unknown":
		r.maybe = true
	case "reflective":
		// The forms by computed name are the grammar audit's refusals
		// (PYG-305..PYG-313, markRefusals); a reflective call with a
		// literal name reads as the plain form: a library object handed
		// to it is unread.
		for _, v := range a.all() {
			switch v.k {
			case pvObj, pvBound:
				r.opaque(v.obj, "handed to "+name)
			case pvModule:
				// A module's namespace reached by name: every object it
				// binds.
				for _, objs := range r.bound[v.file] {
					for _, o := range objs {
						r.opaque(o, "its module is handed to "+name)
					}
				}
			}
		}
	default:
		r.unknownCall(a, cond)
	}
	return pyVal{}
}

// callFunc runs a repository function's body at the call site.
func (r *pyRun) callFunc(fr *pyFrame, fn pyVal, a *pyArgs, cond bool) pyVal {
	f := r.p.file(fn.file)
	if f == nil || fn.rec <= 0 || fn.rec >= len(f.e.Funcs) {
		r.unknownCall(a, cond)
		return pyVal{}
	}
	rec := f.e.Funcs[fn.rec]
	key := fn.file + "\x00" + strconv.Itoa(fn.rec)
	if rec.Kind == facts.PyFuncClass || rec.Generator || rec.Async || r.active[key] || r.depth >= pyMaxDepth || a.splat {
		// A class call runs code the rows do not follow (EA-5); a
		// generator or coroutine runs nothing until iterated or awaited
		// (PYG-273, PYG-291).
		if rec.Kind == facts.PyFuncClass || r.active[key] || r.depth >= pyMaxDepth || a.splat {
			r.unknownCall(a, cond)
		}
		return pyVal{}
	}
	if fn.replaced() {
		r.unknownCall(a, cond)
		return pyVal{}
	}
	m := r.mods[fn.mkey]
	if m == nil {
		m = r.importFile(fn.file, false, cond)
		if m == nil {
			return pyVal{}
		}
	}
	env := map[string]pyVal{}
	posParams := 0
	for _, prm := range rec.Params {
		switch prm.Kind {
		case facts.PyParamPositionalOnly, facts.PyParamPositional:
			if posParams < len(a.pos) {
				env[prm.Name] = a.pos[posParams]
			} else if v, ok := a.kw[prm.Name]; ok && prm.Kind == facts.PyParamPositional {
				env[prm.Name] = v
			}
			posParams++
		case facts.PyParamKeywordOnly:
			if v, ok := a.kw[prm.Name]; ok {
				env[prm.Name] = v
			}
		}
	}
	if posParams < len(a.pos) {
		// More positional arguments than the function takes: a
		// TypeError the rows do not model.
		r.unknownCall(a, cond)
		return pyVal{}
	}
	r.active[key] = true
	r.depth++
	sub := &pyFrame{f: f, rec: fn.rec, mod: m, env: env, cond: cond, results: map[int]pyVal{}}
	if rec.Kind == facts.PyFuncLambda {
		// A lambda's body is its return value.
		r.exec(sub)
	} else {
		r.exec(sub)
	}
	r.depth--
	delete(r.active, key)
	if sub.retSet {
		return sub.ret
	}
	return pyVal{k: pvNone}
}

// opaque makes an object unread: the rows do not claim it (its command
// and those below it, or every tool of its server).
func (r *pyRun) opaque(o *pyObj, why string) {
	if o != nil && !o.opaque {
		o.opaque, o.why = true, why
	}
}

// store runs an attribute or subscript write: a write to a library
// object or a library's own classes is a change the rows do not model.
func (r *pyRun) store(fr *pyFrame, s facts.PyEntryStore) {
	base := s.Target.Object
	for base != nil && (base.Kind == facts.PyAttr || base.Kind == facts.PyIndex) && base.Object != nil {
		base = base.Object
	}
	v := r.evalQuiet(fr, s.Target.Object)
	switch v.k {
	case pvObj, pvBound:
		r.opaque(v.obj, "a store into it")
	case pvLib:
		lib, _, _ := strings.Cut(v.s, ".")
		r.tainted[lib] = true
	case pvModule:
		// A module attribute rebound from elsewhere (PYG-312).
		if m := r.mods[v.file]; m != nil && s.Target.Kind == facts.PyAttr {
			if old := m.env[s.Target.Name]; old.k == pvObj {
				r.opaque(old.obj, "its module attribute is rebound from another module")
			}
			m.env[s.Target.Name] = pyVal{}
		}
	case pvStd:
		std := strings.TrimPrefix(v.s, "os.")
		if strings.HasPrefix(std, "sys.meta_path") || strings.HasPrefix(std, "sys.path_hooks") ||
			std == "sys" && s.Target.Kind == facts.PyAttr && (s.Target.Name == "meta_path" || s.Target.Name == "path_hooks") {
			// An import hook installed by a store (row EPY-R2).
			r.hook(fr, &pyArgs{})
		}
		if strings.HasPrefix(std, "sys.argv") || std == "sys" && s.Target.Kind == facts.PyAttr && s.Target.Name == "argv" {
			// GPY-34: a visible write of the arguments.
			r.argvWritten()
		}
	}
	_ = base
}

// argvWritten marks every root of the program as parsing changed
// arguments (GPY-34).
func (r *pyRun) argvWritten() {
	for _, o := range r.objs {
		if o.root != nil {
			o.root.argsBad = true
		}
	}
	r.argv = true
}

// pyHash is the content hash of a span of a source.
func pyHash(src []byte, s facts.PySpan) string {
	start, end := pyOffset(src, s[0], s[1]), pyOffset(src, s[2], s[3])
	if start < 0 || end < start || end > len(src) {
		return ""
	}
	return contract.ContentHash(src[start:end])
}

func pyOffset(src []byte, line, col int32) int {
	off := 0
	for l := int32(1); l < line; l++ {
		i := bytes.IndexByte(src[off:], '\n')
		if i < 0 {
			return -1
		}
		off += i + 1
	}
	return off + int(col)
}

// siteHash fills a site's hash from the source when the payload has none.
func (r *pyRun) siteHash(s pySite) pySite {
	if s.hash == "" && s.f != nil {
		s.hash = pyHash(r.p.in.Sources[s.f.path], s.span)
	}
	return s
}

// pyGuardLike reports a condition that tests which module is the
// program's main module by a form decide does not read.
func pyGuardLike(x *facts.PyExpr) bool {
	if x == nil {
		return false
	}
	switch x.Kind {
	case facts.PyIdent:
		return x.Name == "__name__" || x.Name == "__spec__" || x.Name == "__package__" || x.Name == "__main__" || x.Name == "__file__"
	case facts.PyString:
		return x.Value == "__main__"
	case facts.PyAttr:
		return x.Name == "__main__" || x.Name == "main" && x.Object != nil && x.Object.Kind == facts.PyIdent && x.Object.Name == "__main__" ||
			pyGuardLike(x.Object)
	}
	if pyGuardLike(x.Object) || pyGuardLike(x.Index) {
		return true
	}
	for i := range x.Args {
		if pyGuardLike(&x.Args[i]) {
			return true
		}
	}
	return false
}

// pyContextReach are the library members that hand back the running
// server or the request context (API audit: refuse).
var pyContextReach = map[string]bool{"Context": true, "get_server": true, "get_context": true, "CurrentFastMCP": true, "CurrentContext": true,
	"get_http_request": true}

// pyPlatformLike reports a condition reading the platform (sys.platform,
// os.name, platform.*).
func pyPlatformLike(x *facts.PyExpr) bool {
	if x == nil {
		return false
	}
	if x.Kind == facts.PyAttr && x.Object != nil && x.Object.Kind == facts.PyIdent {
		switch {
		case x.Object.Name == "sys" && x.Name == "platform", x.Object.Name == "os" && x.Name == "name", x.Object.Name == "platform":
			return true
		}
	}
	if pyPlatformLike(x.Object) || pyPlatformLike(x.Index) {
		return true
	}
	for i := range x.Args {
		if pyPlatformLike(&x.Args[i]) {
			return true
		}
	}
	return false
}

// setDynamic records a reflective form that reaches every object of the
// program (the trace names it).
func (r *pyRun) setDynamic(why string) {
	if r.quiet > 0 {
		return
	}
	r.dynamic = true
	if pyTrace != nil {
		pyTrace("  reflective " + why)
	}
}
