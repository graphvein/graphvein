package entry

import (
	"path"
	"regexp"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file holds what the library methods the API audit reads do to the
// objects (rows ECM-, EYA-, EMT- of docs/contract/claims/entry-typescript.md),
// as the audited sources do it (the API audit's behaviour lines).

// tsAPIEntry is one audited member or export (pass_typescript_api.go).
type tsAPIEntry struct {
	Class  string
	Lo, Hi string
	This   bool
	ID     string
}

// Object kinds the evaluator tracks.
const (
	tsKCmd    = "command" // a commander Command
	tsKYargs  = "yargs"   // a yargs instance (or a builder's level)
	tsKServer = "server"  // an McpServer
	tsKHandle = "handle"  // a RegisteredTool
	tsKInner  = "inner"   // srv.server (the low-level server of an McpServer)
	tsKExp    = "experimental"
	tsKTasks  = "tasks"
	tsKLow    = "lowlevel" // a low-level Server
	tsKModule = "module"   // a yargs CommandModule literal
)

// tsSite is where something is written.
type tsSite struct {
	f    *tsFile
	rec  int
	span facts.TSSpan
	hash string
}

func (p *tsPass) site(ctx tsCtx, ci *tsCallInfo) tsSite {
	if ci == nil {
		return tsSite{f: ctx.f, rec: ctx.rec}
	}
	return tsSite{f: ci.f, rec: ci.rec, span: ci.span, hash: ci.hash}
}

// tsStep is a timed, possibly conditional step of a program.
type tsStep struct {
	time int
	// cond: a branch, lazy operand, loop or possible earlier exit; ea5c:
	// a call the pass cannot follow ran before (conditional in the fact
	// tier only); loop: inside a loop.
	cond, ea5c, loop bool
	// shape: a step outside the closed list of startup forms ran before
	// (EA-3; rows TSS-*).
	shape bool
	site  tsSite
}

func (p *tsPass) step(ctx tsCtx, ci *tsCallInfo) tsStep {
	p.prog.clock++
	return tsStep{time: p.prog.clock, cond: ctx.cond, ea5c: p.prog.unknownSeen, loop: ctx.loop, shape: p.prog.unlisted, site: p.site(ctx, ci)}
}

// tsReg is one registration of a child command.
type tsReg struct {
	tsStep
	child *tsObj
	// row is the claim row of the registration form.
	row string
}

// tsAct is an action or handler setting.
type tsAct struct {
	tsStep
	val tsVal
}

// tsRoot is a root event: a parse or a connect.
type tsRoot struct {
	tsStep
	argsOK bool
	// job: made in a job after the program's synchronous code (an async
	// continuation, a serveStdio factory).
	job bool
}

// tsTool is one tool registration.
type tsTool struct {
	tsStep
	server       *tsObj
	name         string
	nameKnown    bool
	title        string
	titleUnknown bool
	ro, de       *bool
	handler      tsVal
	handlerSet   bool
	task         bool
	row          string
	// changed: a handle method changes it at run time; handlerChanged:
	// update replaces its callback or name.
	changed, handlerChanged, handleOpaque bool
	handle                                *tsObj
	checkUnknown                          bool
	// removed is the step of an unconditional remove() (0: none).
	removed int
}

// tsObj is one library object of a program.
type tsObj struct {
	kind   string
	lib    string
	ver    tsVersion
	file   string
	site   tsSite
	opaque bool
	why    string
	// ea5: passed to a call the pass cannot follow (kept under EA-5).
	ea5 bool
	tsStep
	// commander and yargs
	name                       string
	nameKnown                  bool
	aliases                    []string
	aliasesUnknown             bool
	hidden, hiddenUnknown      bool
	deprecated                 bool
	deprecatedUnknown          bool
	regs                       []*tsReg
	actions                    []*tsAct
	hooked                     bool
	executable                 bool
	childUnknown               bool
	hasDefault, defaultUnknown bool
	parent                     *tsObj
	root                       *tsRoot
	checkUnknown               bool
	// condFail: a startup check the pass decides throws on a path some
	// runs take (fail): the program's handlers rest on EA-3.
	condFail     bool
	options      []string
	argsVariadic bool
	// yargs
	scriptName        string
	helpWords         []string
	helpUnknown       bool
	completion        string
	completionUnknown bool
	defaultHandler    *tsAct
	argsOK            bool
	handlerVal        tsVal
	handlerSet        bool
	module            bool
	// mcp
	tools                  []*tsTool
	capsTools, capsUnknown bool
	prompts                map[string]int
	promptUnknown          bool
	unread, runtimeUnknown bool
	// condServe: a later step of the program throws on some runs before
	// the server can serve (EMT-P2 after connect, conditional).
	condServe bool
	// lowCapsTools: registerCapabilities on the low-level server named
	// tools; manualTools: a hand-written tools handler was set before any
	// tool registration (toolsHandlerCheck).
	lowCapsTools, manualTools bool
	owner                     *tsObj
	tool                      *tsTool
	promptCaps                map[string]bool
}

// newObj makes a library object of the current program.
func (p *tsPass) newObj(ctx tsCtx, ci *tsCallInfo, kind, lib, file string) *tsObj {
	o := &tsObj{kind: kind, lib: lib, file: file, site: p.site(ctx, ci), tsStep: p.step(ctx, ci), nameKnown: true}
	if ctx.refuse {
		p.opaque(o, tsGuardRefused)
	}
	if lib != "" {
		o.ver = p.tsLibVersion(lib, file)
	}
	o.helpWords = []string{"help"}
	o.prompts = map[string]int{}
	o.promptCaps = map[string]bool{}
	p.prog.objs = append(p.prog.objs, o)
	return o
}

// apiKey is the audit's library and object name of an object's members.
func (o *tsObj) apiKey() string {
	switch o.kind {
	case tsKCmd:
		return "commander|Command|"
	case tsKYargs:
		return "yargs|YargsInstance|"
	case tsKServer:
		return o.lib + "|McpServer|"
	case tsKHandle:
		return o.lib + "|RegisteredTool|"
	}
	return ""
}

// member returns the audit row of a member of the object.
func (o *tsObj) member(name string) (tsAPIEntry, bool) {
	k := o.apiKey()
	if k == "" {
		return tsAPIEntry{}, false
	}
	e, ok := tsAPIMembers[k+name]
	return e, ok
}

// available reports whether every release the object's version admits
// has the member (all), and whether some does (some).
func (o *tsObj) available(e tsAPIEntry) (all, some bool) {
	lo, ok1 := tsParseSemver(e.Lo)
	hi, ok2 := tsParseSemver(e.Hi)
	if !ok1 || !ok2 {
		return false, false
	}
	switch o.ver.Status {
	case tsVerFact:
		v, _ := tsParseSemver(o.ver.Read)
		in := !v.less(lo) && !hi.less(v)
		return in, in
	case tsVerLine:
		a, b := o.ver.Line.Lo, o.ver.Line.Hi
		all = !a.less(lo) && !hi.less(b)
		some = !b.less(lo) && !hi.less(a)
		return all, some
	}
	return true, true
}

// atLeast reports whether every release the object's version admits is
// at or after v (false when unknown).
func (o *tsObj) atLeast(v tsSemver) bool {
	switch o.ver.Status {
	case tsVerFact:
		r, _ := tsParseSemver(o.ver.Read)
		return !r.less(v)
	case tsVerLine:
		return !o.ver.Line.Lo.less(v)
	}
	return false
}

// before reports whether every admitted release is before v.
func (o *tsObj) before(v tsSemver) bool {
	switch o.ver.Status {
	case tsVerFact:
		r, _ := tsParseSemver(o.ver.Read)
		return r.less(v)
	case tsVerLine:
		return o.ver.Line.Hi.less(v)
	}
	return false
}

// rooted reports that the program the object belongs to has had its root
// event.
func (o *tsObj) rooted() bool {
	for x := o; x != nil; x = x.parent {
		if x.root != nil {
			return true
		}
	}
	return false
}

// fail records a startup throw the evaluator proved at an unconditional
// step; a conditional one only makes what follows conditional.
func (p *tsPass) fail(ctx tsCtx, o *tsObj, msg string) {
	if ctx.cond {
		p.end(ctx, false)
		if o != nil && (o.kind == tsKCmd || o.kind == tsKYargs) {
			// A check the pass decides, on a path some runs take: their
			// handlers rest on EA-3 as before, the commands' existence does
			// not (only an undecided check moves it, unit TF3).
			o.condFail = true
		} else if o != nil {
			o.checkUnknown = true
		}
		return
	}
	file := ""
	if ctx.f != nil {
		file = ctx.f.path
	}
	p.prog.errors = append(p.prog.errors, tsProgError{file: file, msg: msg, obj: o})
	p.end(ctx, false)
}

// mayEnd records a step that may end the program: what follows is
// conditional.
func (g *tsProg) mayEnd() { g.ended = true }

// --- library exports ---

// libExport returns an export of an admitted library's module, read by
// file (the program singletons are created here).
func (p *tsPass) libExport(lib, file, name string) tsVal {
	if lib == tsYargs && (name == "default" && p.prog.mode.cjs || name == "" && p.commonJS(file)) && p.yargs17(file) {
		// The default import of yargs compiled to CommonJS with
		// esModuleInterop, or `import x = require("yargs")` in a CommonJS
		// module: module.exports of index.cjs, the singleton (EYA-K3).
		return tsVal{k: vLib, lib: tsYargs, s: tsYargsSingleton, file: file}
	}
	switch lib {
	case tsCommander, tsExtra:
		if name == "program" || name == "default.program" {
			return tsVal{k: vObj, obj: p.programOf(lib, file)}
		}
	}
	return tsVal{k: vLib, lib: lib, s: strings.TrimPrefix(name, "default."), file: file}
}

// tsRequireMark marks the vLib value require() returns for an admitted
// library: module.exports of its CommonJS entry (GTS-12).
const tsRequireMark = "\x00required"

// tsYargsSingleton marks the vLib value that is module.exports of yargs
// 17.x index.cjs: the function `Argv` whose properties are the methods of
// the current singleton instance, bound to it (EYA-K3).
const tsYargsSingleton = "\x00singleton"

// tsSingleton is the yargs singleton of one installed copy in a program:
// cur is the instance the export's methods are bound to now, all every
// instance it has been bound to.
type tsSingleton struct {
	cur *tsObj
	all []*tsObj
}

// singletonKey is the installed copy of yargs a file loads.
func (p *tsPass) singletonKey(file string) string {
	return p.tsLibVersion(tsYargs, file).Manifest
}

// singletonOf returns the singleton record of the copy file loads.
func (p *tsPass) singletonOf(file string) *tsSingleton {
	key := p.singletonKey(file)
	sg := p.prog.singletons[key]
	if sg == nil {
		sg = &tsSingleton{}
		p.prog.singletons[key] = sg
	}
	return sg
}

// singleton returns the instance the singleton export's members are bound
// to (EYA-K3; yargs 17.7.x index.cjs: requiring it runs
// Argv(processArgv.hideBin(process.argv)), whose instance singletonify
// binds to the export). The first is made at the first use, with the
// program's arguments; ci, when known, is its site. A version that may be
// 18.x (no CommonJS entry, no singleton) makes it opaque.
func (p *tsPass) singleton(ctx tsCtx, v tsVal, ci *tsCallInfo) *tsObj {
	sg := p.singletonOf(v.file)
	if sg.cur == nil {
		p.b.Tag("EYA-K3")
		o := p.newObj(ctx, ci, tsKYargs, tsYargs, v.file)
		o.argsOK = true
		if ci == nil {
			o.site = tsSite{}
		}
		if !o.before(tsSemver{18, 0, 0}) {
			p.opaque(o, "the yargs singleton of a release that may be 18.x")
		}
		sg.cur = o
		sg.all = append(sg.all, o)
	}
	p.refused(ctx, sg.cur)
	return sg.cur
}

// tsPropertyWriters are the runtime functions that write properties of
// their first argument.
var tsPropertyWriters = map[string]bool{"Object.assign": true, "Object.defineProperty": true, "Object.defineProperties": true,
	"Object.setPrototypeOf": true, "Reflect.set": true, "Reflect.defineProperty": true, "Reflect.deleteProperty": true,
	"Reflect.setPrototypeOf": true}

// tsArgvReadOnly are the runtime functions that read an array argument
// without writing it (runtime audit: no callback, no write of the
// argument).
var tsArgvReadOnly = map[string]bool{"Array.isArray": true, "Array.from": true, "JSON.stringify": true, "Object.keys": true, "Object.values": true,
	"Object.entries": true, "Object.getOwnPropertyNames": true, "String": true, "util.inspect": true, "util.format": true, "util.parseArgs": true,
	"console.log": true, "console.error": true, "console.warn": true, "console.info": true, "console.debug": true, "console.dir": true,
	"console.table": true, "console.trace": true}

// tsGuardRefused is why an object used in a refused guarded branch is
// opaque.
const tsGuardRefused = "used in a branch on the process entry the pass cannot decide for this program"

// refused makes a library object (and the object it belongs to) opaque
// when a step of a refused guarded branch uses it (GTS-43,
// GTS-47..GTS-49): what the branch registers is not claimed for a program
// that loads the module.
func (p *tsPass) refused(ctx tsCtx, o *tsObj) {
	if !ctx.refuse || o == nil {
		return
	}
	p.opaque(o, tsGuardRefused)
	p.opaque(o.owner, tsGuardRefused)
}

// yargs17 reports a yargs version for file whose every admitted release
// is a 17.x one, which has the CommonJS entry and its singleton (18.x has
// neither: a CommonJS load gets the ES module's namespace, whose default
// export is the factory).
func (p *tsPass) yargs17(file string) bool {
	v := p.tsLibVersion(tsYargs, file)
	switch v.Status {
	case tsVerFact:
		r, _ := tsParseSemver(v.Read)
		return r.less(tsSemver{18, 0, 0})
	case tsVerLine:
		return v.Line.Hi.less(tsSemver{18, 0, 0})
	}
	return false
}

// commonJS reports a module the program evaluates as CommonJS: one
// without ESM syntax, or any module of a program ts-node runs as
// CommonJS (GTS-22, GTS-44).
func (p *tsPass) commonJS(file string) bool {
	if p.prog.mode.cjs {
		return true
	}
	switch path.Ext(file) {
	case ".cjs", ".cts":
		return true
	case ".mjs", ".mts":
		return false
	}
	if dir, ok := p.packageDir(file); ok {
		if m, _ := p.manifest(path.Join(dir, "package.json")); m.typ == "module" {
			return false
		}
	}
	m := p.prog.mods[file]
	return m != nil && !m.esm && !p.files[file].e.Module
}

// programOf returns the program a package's `program` export is: one
// object per process and installed copy (ECM-K1). extra-typings 9.4.0 to
// 14.0.0 exports its own program; 15.x re-exports commander's.
func (p *tsPass) programOf(lib, file string) *tsObj {
	v := p.tsLibVersion(lib, file)
	key := lib
	if lib == tsExtra && v.Status != tsVerUnknown && !v.Line.Lo.less(tsSemver{15, 0, 0}) {
		key = tsCommander
	}
	if lib == tsExtra && v.Status != tsVerUnknown && v.Line.Lo.less(tsSemver{15, 0, 0}) && !v.Line.Hi.less(tsSemver{15, 0, 0}) {
		key = "unknown"
	}
	key += "\x00" + v.Manifest
	if o := p.prog.programs[key]; o != nil {
		return o
	}
	o := p.newObj(tsCtx{f: p.files[file], owner: -1}, nil, tsKCmd, lib, file)
	o.nameKnown = false // the name comes from the script path at parse
	o.site = tsSite{}
	if key[:7] == "unknown" {
		p.opaque(o, "the program export of a range spanning extra-typings 14 and 15")
	}
	p.prog.programs[key] = o
	return o
}

// libCall calls or constructs a library export.
func (p *tsPass) libCall(ctx tsCtx, fn tsVal, args []tsVal, e *facts.TSExpr, ci *tsCallInfo, isNew bool) tsVal {
	lib := tsLibOf(fn.lib)
	if fn.s == tsRequireMark {
		// The value require() returns, called: the module itself.
		fn.s = ""
	}
	switch {
	case (lib == tsCommander || lib == tsExtra) && (fn.s == "Command" && isNew || fn.s == "createCommand" && !isNew):
		p.b.Tag("ECM-K1")
		o := p.newObj(ctx, ci, tsKCmd, lib, fn.file)
		o.name = ""
		if len(args) > 0 {
			switch {
			case args[0].k == vStr && args[0].strKnown:
				o.name = args[0].s
			case args[0].k == vUndef:
			default:
				o.nameKnown = false
			}
		}
		return tsVal{k: vObj, obj: o}
	case lib == tsYargs && fn.lib == "yargs" && (fn.s == "default" || fn.s == "" || fn.s == tsYargsSingleton) && !isNew:
		p.b.Tag("EYA-K1")
		o := p.newObj(ctx, ci, tsKYargs, lib, fn.file)
		if fn.s == tsYargsSingleton {
			// Argv(processArgs) of index.cjs: a new instance that becomes
			// the singleton (singletonify rebinds the export's methods).
			p.b.Tag("EYA-K3")
			sg := p.singletonOf(fn.file)
			sg.cur = o
			sg.all = append(sg.all, o)
		}
		if len(args) > 0 && args[0].k == vArgs {
			o.argsOK = true
		}
		for _, a := range args {
			if a.k != vArgs {
				p.escape(a, "a yargs factory argument")
			}
		}
		return tsVal{k: vObj, obj: o}
	case lib == tsYargs && fn.lib == "yargs/helpers" && fn.s == "hideBin":
		if len(args) == 1 && args[0].k == vArgv {
			return tsVal{k: vArgs}
		}
		return tsVal{k: vInert}
	case (lib == tsSDK && fn.lib == tsSDK+"/server/mcp.js" || lib == tsServer && fn.lib == tsServer) && fn.s == "McpServer" && isNew:
		p.b.Tag("EMT-K1")
		p.serverInfoListed(args)
		o := p.newObj(ctx, ci, tsKServer, lib, fn.file)
		if len(args) > 1 {
			p.serverOptions(o, args[1])
		}
		for _, a := range args {
			p.escape(a, "a server option")
		}
		return tsVal{k: vObj, obj: o}
	case lib == tsServer && fn.lib == tsServer+"/stdio" && fn.s == "serveStdio" && !isNew:
		return p.serveStdio(ctx, args, ci)
	case (lib == tsSDK && fn.lib == tsSDK+"/server/index.js" || lib == tsServer && fn.lib == tsServer) && fn.s == "Server" && isNew:
		p.serverInfoListed(args)
		o := p.newObj(ctx, ci, tsKLow, lib, fn.file)
		return tsVal{k: vObj, obj: o}
	}
	entry, listed := tsAPIExports[fn.lib+"|"+fn.s]
	if (lib == tsExtra) && !listed {
		entry, listed = tsAPIExports["commander|"+fn.s]
	}
	if listed && entry.Class == "no-effect" {
		for _, a := range args {
			p.escape(a, "an argument of a library function no row reads")
		}
		return tsVal{k: vInert, truthy: 1}
	}
	if listed && entry.Class == "refuse" {
		// createMcpHandler, legacyStatelessFallback and the other refused
		// exports (EMT-U4): what they run is not read.
		p.b.Tag("EMT-U4")
	}
	for _, a := range args {
		p.escape(a, "an argument of a library function no row reads")
	}
	p.unknownCall(ctx, nil)
	return tsUnknownVal
}

// serverInfoListed checks what a server's constructor keeps to send in
// its initialize result (review TV2 A12): the server info (the first
// argument) and the options' `capabilities` and `instructions` are
// serialised when a client connects, so a method or accessor there
// (`toJSON`, a getter) runs then. Unless they are plain data
// (tsPlainData) the construction is no startup form (EA-3).
func (p *tsPass) serverInfoListed(args []tsVal) {
	if len(args) > 0 && !tsPlainData(args[0], 0) {
		p.unlistedAt("a server info that is not plain data")
	}
	if len(args) < 2 {
		return
	}
	switch o := args[1]; {
	case o.k == vObjLit && o.ol != nil && !o.ol.bad && len(o.ol.accessors) == 0:
		for _, k := range []string{"capabilities", "instructions"} {
			if v, ok := o.ol.vals[k]; ok && !tsPlainData(v, 0) {
				p.unlistedAt("server options that are not plain data")
			}
		}
	case o.k == vUndef && !o.soft:
	default:
		p.unlistedAt("server options the pass does not read")
	}
}

// serveStdio reads serveStdio(factory, options?) of the server v2 stdio
// entry (EMT-K3; stdio.mjs serveStdio and connectInstance, 2.0.0 to
// 2.4.0): the entry serves one stdio connection, and at the connection's
// first message (after the program's synchronous code) calls the factory
// with the connection's context, awaits the server it returns and
// connects it (a probe instance may be replaced by a second call for a
// 2025-era client: each call builds the server the same function builds,
// so one evaluation with an unknown context reads both; what depends on
// the context is conditional). A factory that is no function: nothing is
// read (EMT-U4).
func (p *tsPass) serveStdio(ctx tsCtx, args []tsVal, ci *tsCallInfo) tsVal {
	p.b.Tag("EMT-K3")
	if len(args) > 1 {
		for _, a := range args[1:] {
			p.escape(a, "a serveStdio option")
		}
	}
	if len(args) == 0 || args[0].k != vFunc {
		p.b.Tag("EMT-U4")
		if len(args) > 0 {
			p.escape(args[0], "a serveStdio factory that is no function")
		}
		p.unknownCall(ctx, nil)
		return tsVal{k: vInert, truthy: 1}
	}
	job := ctx
	job.owner = -1
	job.seq = true // the entry awaits the factory's result
	p.prog.deferred = append(p.prog.deferred, tsContinuation{ctx: job, factory: args[0].fn, ci: ci})
	return tsVal{k: vInert, truthy: 1}
}

// runFactory runs a serveStdio factory job (EMT-K3): the factory with an
// unknown context, awaited; the server it returns is connected there.
func (p *tsPass) runFactory(c tsContinuation) {
	v := p.inline(c.ctx, c.factory, []tsVal{tsUnknownVal}, true)
	if v.k == vObj && v.obj.kind == tsKServer {
		p.b.Tag("EMT-P2")
		p.rootEvent(c.ctx, v.obj, c.ci, true)
		return
	}
	if v.k == vObj && v.obj.kind == tsKLow {
		// A low-level Server: its tools are its request handlers (EMT-U2).
		return
	}
	p.escape(v, "a serveStdio factory's result that is no server")
}

// toolsHandlerCheck decides the startup checks of a hand-written tools
// request handler on an McpServer's low-level server (EMT-U2 with
// EMT-P1..P3; sdk 1.x `Server.assertRequestHandlerCapability`, API audit
// MS-L1): without the tools capability (no truthy capabilities.tools
// option, no earlier registerCapabilities with tools, no earlier tool
// registration) it throws "Server does not support tools"; with it, a
// later first tool registration throws (setToolRequestHandlers:
// assertCanSetRequestHandler, the handler already exists). What the pass
// cannot decide (server 2.x, an unread option, a conditional step) is an
// undecided startup check.
func (p *tsPass) toolsHandlerCheck(ctx tsCtx, srv *tsObj) {
	if srv.lib != tsSDK {
		srv.checkUnknown = true
		return
	}
	earlier, earlierCond := false, false
	for _, t := range srv.tools {
		if t.cond {
			earlierCond = true
		} else {
			earlier = true
		}
	}
	switch {
	case earlier:
		// The capability is registered; the hand-written handler replaces
		// the SDK's (setRequestHandler does not check for one).
	case ctx.cond || earlierCond || srv.capsUnknown:
		srv.checkUnknown = true
	case srv.capsTools || srv.lowCapsTools:
		srv.manualTools = true
	default:
		p.b.Tag("EMT-P3")
		p.fail(ctx, srv, "Server does not support tools")
	}
}

// serverOptions reads the capabilities option of new McpServer(info, opts)
// (EMT-P2): capabilities.tools set makes the tool handlers exist from
// construction (sdk 1.32.2, server 2.x).
func (p *tsPass) serverOptions(o *tsObj, opts tsVal) {
	switch opts.k {
	case vUndef:
		return
	case vObjLit:
		if p.olOpen(opts.ol) || opts.ol.accessors["capabilities"] {
			o.capsUnknown = true
			return
		}
		caps, ok := opts.ol.vals["capabilities"]
		if !ok || caps.k == vUndef {
			return
		}
		if caps.k != vObjLit || p.olOpen(caps.ol) {
			o.capsUnknown = true
			return
		}
		// The constructor tests `options?.capabilities?.tools` (and
		// prompts, resources) for truthiness (sdk 1.32.2, server 2.x).
		for _, k := range []string{"tools", "prompts", "resources"} {
			if caps.ol.accessors[k] {
				o.capsUnknown = true
				continue
			}
			v, ok := caps.ol.vals[k]
			if !ok {
				continue
			}
			switch v.truth() {
			case 1:
				if k == "tools" {
					o.capsTools = true
				}
				o.promptCaps[k] = true
			case 0:
				o.capsUnknown = true
			}
		}
		return
	}
	o.capsUnknown = true
}

// --- members and methods of tracked objects ---

// objMember reads a property of a tracked object (not a call).
func (p *tsPass) objMember(ctx tsCtx, o *tsObj, name string) tsVal {
	p.refused(ctx, o)
	switch {
	case o.kind == tsKYargs && name == "argv":
		p.b.Tag("EYA-K1")
		p.rootEvent(ctx, o, nil, o.argsOK)
		return tsVal{k: vInert}
	case o.kind == tsKServer && name == "server":
		return tsVal{k: vObj, obj: p.inner(o, tsKInner)}
	case o.kind == tsKServer && name == "experimental" && o.lib == tsSDK:
		return tsVal{k: vObj, obj: p.inner(o, tsKExp)}
	case o.kind == tsKExp && name == "tasks":
		return tsVal{k: vObj, obj: p.inner(o.owner, tsKTasks)}
	}
	if e, ok := o.member(name); ok && e.Class == "no-effect" && !e.This {
		return tsVal{k: vInert}
	}
	p.opaque(o, "a property no row reads ("+name+")")
	return tsUnknownVal
}

// inner returns the server's low-level or experimental view.
func (p *tsPass) inner(o *tsObj, kind string) *tsObj {
	if o == nil {
		return nil
	}
	return &tsObj{kind: kind, lib: o.lib, ver: o.ver, owner: o, nameKnown: true}
}

// objCall calls a method of a tracked object.
func (p *tsPass) objCall(ctx tsCtx, o *tsObj, method string, args []tsVal, e *facts.TSExpr, ci *tsCallInfo) tsVal {
	if o == nil {
		p.unknownCall(ctx, args)
		return tsUnknownVal
	}
	p.refused(ctx, o)
	switch o.kind {
	case tsKInner, tsKLow:
		return p.lowLevelCall(ctx, o, method, args)
	case tsKExp:
		p.opaque(o.owner, "an experimental member no row reads")
		return tsUnknownVal
	case tsKTasks:
		if method == "registerToolTask" {
			return p.registerTool(ctx, o.owner, args, ci, "EMT-R3", true)
		}
		p.opaque(o.owner, "an experimental member no row reads")
		return tsUnknownVal
	case tsKModule:
		p.opaque(o, "a method of a command module")
		return tsUnknownVal
	}
	entry, ok := o.member(method)
	if (!ok || entry.Class == "refuse") && (o.kind == tsKCmd || o.kind == tsKYargs) && o.rooted() {
		// After the program's root event the dispatch has run: a method
		// no row reads changes nothing the claims state (a further parse
		// is a read member and refuses below).
		for _, a := range args {
			p.escape(a, "an argument of a method no row reads")
		}
		return tsUnknownVal
	}
	if !ok || entry.Class == "refuse" {
		if o.kind == tsKCmd {
			p.b.Tag("ECM-U2")
		} else if o.kind == tsKYargs {
			p.b.Tag("EYA-U2")
		} else {
			p.b.Tag("EMT-U3")
		}
		if !ok && (o.kind == tsKServer && method == "tool" || o.ver.Status == tsVerFact) {
			// A method no admitted release has: a TypeError at the call.
			p.fail(ctx, o, method+" is not a function")
		}
		p.opaque(o, "a method no row reads ("+method+")")
		for _, a := range args {
			p.escape(a, "an argument of a method no row reads")
		}
		return tsUnknownVal
	}
	all, some := o.available(entry)
	if !all {
		if !some && o.ver.Status == tsVerFact {
			p.fail(ctx, o, method+" is not a function")
		}
		p.opaque(o, "a method missing in a release the version admits ("+method+")")
		return tsUnknownVal
	}
	switch o.kind {
	case tsKCmd:
		return p.commanderCall(ctx, o, method, args, entry, ci)
	case tsKYargs:
		return p.yargsCall(ctx, o, method, args, entry, ci)
	case tsKServer:
		return p.serverCall(ctx, o, method, args, entry, ci)
	case tsKHandle:
		return p.handleCall(ctx, o, method, args)
	}
	return tsUnknownVal
}

// --- commander ---

var tsFlagRe = regexp.MustCompile(`[ |,]+`)

// commanderCall is a method of a commander Command (rows ECM-*).
func (p *tsPass) commanderCall(ctx tsCtx, o *tsObj, method string, args []tsVal, entry tsAPIEntry, ci *tsCallInfo) tsVal {
	self := tsVal{k: vObj, obj: o}
	v12 := tsSemver{12, 0, 0}
	switch method {
	case "command":
		return p.commanderCommand(ctx, o, args, ci)
	case "addCommand":
		p.b.Tag("ECM-R3")
		if len(args) == 0 || args[0].k != vObj || args[0].obj.kind != tsKCmd {
			p.b.Tag("ECM-U2")
			o.childUnknown = true
			if len(args) > 0 {
				p.escape(args[0], "an addCommand argument that is no command")
			}
			return self
		}
		child := args[0].obj
		if len(args) > 1 {
			hidden, hu, def, du := p.commandOpts(args[1])
			if hidden {
				child.hidden = true
			}
			child.hiddenUnknown = child.hiddenUnknown || hu
			o.hasDefault = o.hasDefault || def
			o.defaultUnknown = o.defaultUnknown || du
		}
		if o.atLeast(v12) && child.nameKnown && child.name == "" {
			p.fail(ctx, o, "Command passed to .addCommand() must have a name")
		}
		p.register(ctx, o, child, ci, "ECM-R3")
		return self
	case "alias", "aliases":
		p.b.Tag("ECM-R4")
		if len(args) == 0 {
			return tsVal{k: vInert}
		}
		target := o
		if n := len(o.regs); n > 0 && o.regs[n-1].child.executable {
			target = o.regs[n-1].child
		}
		var words []string
		known := true
		if method == "alias" {
			if args[0].k == vStr && args[0].strKnown {
				words = []string{args[0].s}
			} else {
				known = false
			}
		} else if args[0].k == vArr {
			for _, a := range args[0].arr {
				if a.k == vStr && a.strKnown {
					words = append(words, a.s)
				} else {
					known = false
				}
			}
		} else {
			known = false
		}
		if !known || ctx.cond {
			target.aliasesUnknown = true
			if o.atLeast(v12) || !o.before(v12) {
				target.checkUnknown = true
			}
			return self
		}
		for _, w := range words {
			if target.nameKnown && w == target.name {
				p.fail(ctx, target, "Command alias can't be the same as its name")
				return self
			}
			// The clash check looks at the receiver's parent, whatever the
			// alias's target (alias(), 12.0.0+).
			if o.parent != nil && !o.before(v12) {
				if !o.atLeast(v12) {
					target.checkUnknown = true
				} else if p.wordTaken(o.parent, w, nil) {
					p.fail(ctx, target, "cannot add alias '"+w+"' to command")
					return self
				}
			}
			target.aliases = append(target.aliases, w)
		}
		return self
	case "name":
		p.b.Tag("ECM-R4")
		if len(args) == 0 {
			return tsVal{k: vStr}
		}
		if args[0].k == vStr && args[0].strKnown && !ctx.cond {
			o.name, o.nameKnown = args[0].s, true
		} else {
			o.nameKnown = false
		}
		return self
	case "nameFromFilename":
		p.b.Tag("ECM-R4")
		o.nameKnown = false
		return self
	case "action":
		p.b.Tag("ECM-H1")
		if len(args) == 0 {
			return self
		}
		st := p.step(ctx, ci)
		o.actions = append(o.actions, &tsAct{tsStep: st, val: args[0]})
		p.markPost(args[0])
		return self
	case "hook":
		p.b.Tag("ECM-U3")
		o.hooked = true
		if len(args) > 0 {
			ok := args[0].k == vStr && args[0].strKnown && (args[0].s == "preAction" || args[0].s == "postAction" ||
				args[0].s == "preSubcommand" && o.atLeast(tsSemver{9, 4, 0}))
			if !ok && args[0].k == vStr && args[0].strKnown && args[0].s != "preSubcommand" {
				p.fail(ctx, o, "Unexpected value for event passed to hook")
			} else if !ok {
				o.checkUnknown = true
			}
		}
		for _, a := range args[1:] {
			p.markPost(a)
		}
		return self
	case "helpCommand", "addHelpCommand":
		p.b.Tag("ECM-R5")
		for _, a := range args {
			if a.k == vObj {
				p.opaque(a.obj, "a help command object")
			}
		}
		return self
	case "executableDir":
		p.b.Tag("ECM-U1")
		return self
	case "parse", "parseAsync":
		p.b.Tag("ECM-K2")
		ok := len(args) == 0
		if len(args) >= 1 && args[0].k == vArgv {
			ok = true
			if len(args) > 1 {
				ok = false
				if args[1].k == vObjLit && !args[1].ol.bad && len(args[1].ol.order) == 1 {
					if from, has := args[1].ol.vals["from"]; has && from.k == vStr && from.strKnown && from.s == "node" {
						ok = true
					}
				}
			}
		} else if len(args) == 1 && args[0].k == vUndef {
			ok = true
		}
		p.rootEvent(ctx, o, ci, ok)
		if method == "parseAsync" {
			return tsVal{k: vInert, truthy: 1}
		}
		return self
	case "option", "requiredOption", "version":
		p.b.Tag("ECM-P2")
		flags := ""
		known := false
		if method == "version" {
			if len(args) == 0 {
				return tsVal{k: vStr}
			}
			flags, known = "-V, --version", true
			if len(args) > 1 {
				if args[1].k == vStr && args[1].strKnown {
					flags = args[1].s
				} else if args[1].k != vUndef {
					known = false
				}
			}
		} else if len(args) > 0 && args[0].k == vStr && args[0].strKnown {
			flags, known = args[0].s, true
		}
		if !known {
			o.checkUnknown = true
			return self
		}
		var names []string
		for _, tok := range tsFlagRe.Split(flags, -1) {
			if strings.HasPrefix(tok, "-") {
				names = append(names, strings.TrimPrefix(tok, "--no-"))
			}
		}
		if o.atLeast(v12) {
			for _, n := range names {
				for _, have := range o.options {
					if have == n {
						if ctx.cond {
							o.condFail = true
						} else {
							p.fail(ctx, o, "Cannot add option '"+flags+"' due to conflicting flag")
						}
						return self
					}
				}
			}
		} else if !o.before(v12) {
			o.checkUnknown = true
		}
		o.options = append(o.options, names...)
		return self
	case "addOption", "addArgument", "passThroughOptions":
		p.b.Tag("ECM-P2")
		o.checkUnknown = true
		for _, a := range args {
			p.escape(a, "an option object")
		}
		return self
	case "argument", "arguments":
		p.b.Tag("ECM-P2")
		if len(args) == 0 || args[0].k != vStr || !args[0].strKnown {
			o.checkUnknown = true
			return self
		}
		if method == "argument" && len(args) > 2 {
			o.checkUnknown = true
		}
		p.argumentsCheck(ctx, o, args[0].s)
		return self
	case "configureHelp", "configureOutput":
		return p.configureCall(o, method, args, ci)
	case "addHelpText":
		p.b.Tag("ECM-P2")
		if len(args) > 0 && args[0].k == vStr && args[0].strKnown {
			switch args[0].s {
			case "beforeAll", "before", "after", "afterAll":
			default:
				p.fail(ctx, o, "Unexpected value for position to addHelpText")
			}
		} else {
			o.checkUnknown = true
		}
		return self
	}
	for _, a := range args {
		if a.k == vFunc {
			p.markPost(a)
			continue
		}
		p.escape(a, "an argument of a method no row reads")
	}
	if entry.This {
		return self
	}
	return tsVal{k: vInert}
}

// configureCall reads configureHelp(<object literal>) and
// configureOutput(<object literal>) (ECM-U4): commander keeps the object
// and reads it only when it prints help, an error or its suggestion
// (`createHelp`, `_outputConfiguration`), during the parse; children made
// later by command() copy it. Its functions run there, after the root
// event (handlers, as actions). A configureHelp object with a
// `visibleCommands` key changes which commands help lists (what `hidden`
// means), and one that is no object literal written at the call, or the
// call without an argument (it returns the configuration to change),
// may: the command is opaque (ECM-U2).
func (p *tsPass) configureCall(o *tsObj, method string, args []tsVal, ci *tsCallInfo) tsVal {
	self := tsVal{k: vObj, obj: o}
	if len(args) == 0 {
		if method == "configureHelp" {
			p.b.Tag("ECM-U2")
			p.opaque(o, "configureHelp() hands its configuration back")
		}
		return tsVal{k: vInert, truthy: 1}
	}
	cfg := args[0]
	inPlace := cfg.k == vObjLit && !cfg.ol.bad && ci != nil && tsSpanWithin(cfg.ol.span, ci.span)
	visible := false
	if inPlace {
		_, visible = cfg.ol.vals["visibleCommands"]
		visible = visible || cfg.ol.accessors["visibleCommands"]
	}
	if method == "configureHelp" && (!inPlace || visible) {
		p.b.Tag("ECM-U2")
		p.opaque(o, "a Help configuration the rows do not read")
		for _, a := range args {
			p.escape(a, "an argument of configureHelp")
		}
		return self
	}
	p.b.Tag("ECM-U4")
	if !inPlace {
		// configureOutput with another value: output routing only.
		for _, a := range args {
			p.escape(a, "an argument of configureOutput")
		}
		return self
	}
	for _, k := range cfg.ol.order {
		v := cfg.ol.vals[k]
		if v.k == vFunc {
			p.markPost(v)
			continue
		}
		p.escape(v, "a value of a help or output configuration")
	}
	for _, a := range args[1:] {
		p.escape(a, "an argument of "+method)
	}
	return self
}

// argumentsCheck applies commander's argument checks to a literal
// argument list: only the last argument may be variadic.
func (p *tsPass) argumentsCheck(ctx tsCtx, o *tsObj, spec string) {
	for _, tok := range strings.Fields(spec) {
		if o.argsVariadic {
			p.fail(ctx, o, "only the last argument can be variadic")
			return
		}
		if strings.HasSuffix(strings.TrimRight(tok, ">]"), "...") {
			o.argsVariadic = true
		}
	}
}

// commandOpts reads the options object of command() or addCommand():
// hidden or noHelp, isDefault.
func (p *tsPass) commandOpts(v tsVal) (hidden, hiddenUnknown, def, defUnknown bool) {
	switch v.k {
	case vUndef, vNull:
		return
	case vObjLit:
		if p.olOpen(v.ol) {
			return false, true, false, true
		}
		for _, k := range []string{"hidden", "noHelp"} {
			if v.ol.accessors[k] {
				hiddenUnknown = true
			}
			if x, ok := v.ol.vals[k]; ok {
				switch x.truth() {
				case 1:
					hidden = true
				case 0:
					hiddenUnknown = true
				}
			}
		}
		if v.ol.accessors["isDefault"] {
			defUnknown = true
		}
		if x, ok := v.ol.vals["isDefault"]; ok {
			switch x.truth() {
			case 1:
				def = true
			case 0:
				defUnknown = true
			}
		}
		return
	}
	return false, true, false, true
}

// commanderCommand is command(nameAndArgs, descOrOpts?, opts?) (ECM-R1,
// ECM-R2): the first word names a child; a truthy description makes an
// executable child and returns the receiver.
func (p *tsPass) commanderCommand(ctx tsCtx, o *tsObj, args []tsVal, ci *tsCallInfo) tsVal {
	self := tsVal{k: vObj, obj: o}
	if len(args) == 0 || args[0].k != vStr || !args[0].strKnown {
		p.b.Tag("ECM-R1")
		o.childUnknown = true
		o.checkUnknown = true
		p.b.Diagnose(ctx.f.path, "warning", CodeCommandNameDynamic, "a commander command name that is not a literal is not read")
		return tsUnknownVal
	}
	var desc, opts tsVal = tsVal{k: vUndef}, tsVal{k: vUndef}
	if len(args) > 1 {
		desc = args[1]
	}
	if len(args) > 2 {
		opts = args[2]
	}
	if desc.k == vObjLit {
		opts, desc = desc, tsVal{k: vNull}
	}
	exec := false
	switch desc.truth() {
	case 1:
		exec = true
	case 0:
		p.b.Tag("ECM-U2")
		o.childUnknown = true
		p.b.Diagnose(ctx.f.path, "warning", CodeChildUnproven, "a commander command() whose description is not a literal is not read")
		return tsUnknownVal
	}
	// The first run of non-space characters (`/([^ ]+) *(.*)/`).
	spec := strings.TrimLeft(args[0].s, " ")
	name, rest, _ := strings.Cut(spec, " ")
	if name == "" {
		p.fail(ctx, o, "command() needs a name")
		return tsUnknownVal
	}
	child := p.newObj(ctx, ci, tsKCmd, o.lib, o.file)
	child.ver = o.ver
	child.name = name
	child.executable = exec
	hidden, hu, def, du := p.commandOpts(opts)
	child.hidden, child.hiddenUnknown = hidden, hu
	o.hasDefault = o.hasDefault || def
	o.defaultUnknown = o.defaultUnknown || du
	if strings.TrimSpace(rest) != "" {
		p.argumentsCheck(ctx, child, rest)
	}
	row := "ECM-R1"
	if exec {
		row = "ECM-R2"
	}
	p.b.Tag(row)
	p.register(ctx, o, child, ci, row)
	if exec {
		return self
	}
	return tsVal{k: vObj, obj: child}
}

// register adds a child registration; from commander 12 a word clash with
// a sibling throws at registration (ECM-P1).
func (p *tsPass) register(ctx tsCtx, o, child *tsObj, ci *tsCallInfo, row string) {
	v12 := tsSemver{12, 0, 0}
	if o.kind == tsKCmd && !o.before(v12) {
		words := append([]string{child.name}, child.aliases...)
		for _, w := range words {
			if !child.nameKnown || p.wordTaken(o, w, child) {
				switch {
				case !o.atLeast(v12) || !child.nameKnown:
					o.checkUnknown = true
				case ctx.cond || p.condWord(o, w):
					// The clash is decided; whether both registrations run
					// is not (the runs where they do throw).
					o.condFail = true
				default:
					p.b.Tag("ECM-P1")
					p.fail(ctx, o, "cannot add command '"+w+"' as already have command")
					return
				}
			}
		}
	}
	if ctx.loop {
		p.opaque(child, "registered in a loop")
	}
	child.parent = o
	o.regs = append(o.regs, &tsReg{tsStep: p.step(ctx, ci), child: child, row: row})
}

// wordTaken reports a sibling (other than self) named or aliased w.
func (p *tsPass) wordTaken(o *tsObj, w string, self *tsObj) bool {
	for _, r := range o.regs {
		c := r.child
		if c == self {
			continue
		}
		if c.nameKnown && c.name == w {
			return true
		}
		for _, a := range c.aliases {
			if a == w {
				return true
			}
		}
	}
	return false
}

// condWord reports that the sibling holding w was registered
// conditionally.
func (p *tsPass) condWord(o *tsObj, w string) bool {
	for _, r := range o.regs {
		c := r.child
		if c.nameKnown && c.name == w || tsContains(c.aliases, w) {
			if r.cond {
				return true
			}
		}
	}
	return false
}

func tsContains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// markPost records a handler function: it runs at dispatch, after the
// root event, so what it does to the objects is not part of the
// registrations (closed world: its occurrences of command objects are
// read; of servers, they may change the tools at run time).
func (p *tsPass) markPost(v tsVal) {
	if v.k == vFunc {
		p.prog.post[tsRecKey{v.fn.f.path, v.fn.rec}] = true
	}
}

// rootEvent records a parse or connect (the first only).
func (p *tsPass) rootEvent(ctx tsCtx, o *tsObj, ci *tsCallInfo, argsOK bool) {
	if o.root != nil {
		return
	}
	o.root = &tsRoot{tsStep: p.step(ctx, ci), argsOK: argsOK, job: p.prog.inJob}
	if ci == nil {
		o.root.site = tsSite{f: ctx.f, rec: ctx.rec}
	}
	if d := p.prog.dispatch; d != nil && !d.ran && (o.kind == tsKCmd || o.kind == tsKYargs) && p.objIndex(o) == d.rootIdx {
		p.dispatchHandler(ctx, o, d, ci != nil && ci.awaited)
	}
}

// objIndex returns the index of an object among the program's objects.
func (p *tsPass) objIndex(o *tsObj) int {
	for i, x := range p.prog.objs {
		if x == o {
			return i
		}
	}
	return -1
}

// dispatchHandler runs, at the parse, the handler of the command at the
// dispatch's path below root (EMT-K4): commander calls the action of the
// command the arguments name inside `parse` (and `parseAsync` awaits
// it); yargs runs the command's handler inside the parse. The handler's
// arguments (the parsed arguments, options and command) are unknown.
func (p *tsPass) dispatchHandler(ctx tsCtx, root *tsObj, d *tsDispatch, awaited bool) {
	d.ran = true
	o := root
	for _, name := range d.path {
		var next *tsObj
		for _, k := range p.children(o, root.root.time) {
			if k.reg.child.nameKnown && k.reg.child.name == name && !k.reg.child.opaque {
				next = k.reg.child
			}
		}
		if next == nil {
			d.ran = false
			return
		}
		o = next
	}
	v, ok := p.commandHandlerVal(o, root.root.time)
	if !ok || v.k != vFunc {
		d.ran = false
		return
	}
	d.start = p.prog.clock
	hctx := ctx
	hctx.owner = -1
	hctx.catchable = true
	args := make([]tsVal, len(v.fn.f.e.Funcs[v.fn.rec].Params)+1)
	for i := range args {
		args[i] = tsUnknownVal
	}
	p.inline(hctx, v.fn, args, awaited)
}

// --- yargs ---

// yargsCall is a method of a yargs instance (rows EYA-*).
func (p *tsPass) yargsCall(ctx tsCtx, o *tsObj, method string, args []tsVal, entry tsAPIEntry, ci *tsCallInfo) tsVal {
	self := tsVal{k: vObj, obj: o}
	switch method {
	case "command", "commands":
		p.yargsCommand(ctx, o, args, ci)
		return self
	case "usage":
		p.b.Tag("EYA-R4")
		if len(args) > 1 {
			if args[0].k == vStr && args[0].strKnown && (strings.HasPrefix(args[0].s, "$0 ") || args[0].s == "$0") {
				p.yargsCommand(ctx, o, args, ci)
			} else {
				p.opaque(o, "a usage() with a description whose message is not read")
			}
		}
		return self
	case "help":
		p.b.Tag("EYA-R6")
		if len(args) == 0 {
			o.helpWords = []string{"help"}
			return self
		}
		switch {
		case args[0].k == vBool && args[0].s == "false":
			o.helpWords = nil
		case args[0].k == vBool && args[0].s == "true":
			o.helpWords = []string{"help"}
		case args[0].k == vStr && args[0].strKnown:
			o.helpWords = []string{args[0].s}
		default:
			o.helpUnknown = true
		}
		return self
	case "completion":
		p.b.Tag("EYA-R5")
		if len(args) == 0 || args[0].k == vUndef {
			o.completion = "completion"
		} else if args[0].k == vStr && args[0].strKnown {
			o.completion = args[0].s
		} else {
			o.completionUnknown = true
		}
		for i, a := range args {
			if i > 0 {
				p.markPost(a)
			}
		}
		return self
	case "middleware":
		p.b.Tag("EYA-U3")
		o.hooked = true
		for _, a := range args {
			p.markPost(a)
		}
		return self
	case "commandDir":
		p.b.Tag("EYA-U1")
		o.childUnknown = true
		return self
	case "scriptName":
		p.b.Tag("EYA-K1")
		if len(args) > 0 && args[0].k == vStr && args[0].strKnown {
			o.scriptName = args[0].s
		}
		return self
	case "parse", "parseAsync", "parseSync":
		p.b.Tag("EYA-K1")
		ok := o.argsOK && (len(args) == 0 || args[0].k == vUndef)
		if len(args) > 0 && args[0].k == vArgs {
			ok = true
		}
		for _, a := range args {
			if a.k == vFunc {
				p.markPost(a)
			}
		}
		p.rootEvent(ctx, o, ci, ok)
		return tsVal{k: vInert, truthy: 1}
	}
	for _, a := range args {
		if a.k == vFunc {
			p.markPost(a)
			continue
		}
		p.escape(a, "an argument of a yargs method")
	}
	if strings.HasPrefix(method, "get") || method == "terminalWidth" {
		return tsVal{k: vInert}
	}
	return self
}

var tsYargsBracket = regexp.MustCompile(`\.*[\][<>]`)

// yargsExtractDesc reads a CommandModule's description as yargs'
// `extractDesc` does at every admitted release (17.7.x and 18.x
// `build/lib/command.js`): the first of `describe`, `description`, `desc`
// whose value is a string or `false` is the description; `true` throws
// (`assertNotStrictEqual`, EYA-P3); any other value (absent, undefined,
// null, a number, an object) is skipped; none: `false` (hidden). A value
// whose type the pass does not know (or an accessor) leaves it unknown.
func yargsExtractDesc(m *tsObjLit) tsVal {
	for _, k := range []string{"describe", "description", "desc"} {
		if m.accessors[k] {
			return tsUnknownVal
		}
		v, ok := m.vals[k]
		if !ok {
			continue
		}
		switch v.k {
		case vStr:
			return v
		case vBool:
			if v.s == "true" || v.s == "false" {
				return v
			}
			return tsUnknownVal
		case vUndef, vNull, vNum, vObjLit, vArr, vFunc:
			continue
		}
		return tsUnknownVal
	}
	return tsVal{k: vBool, s: "false"}
}

// yargsName is parseCommand's first token (EYA-R1).
func yargsName(cmd string) (string, bool) {
	if cmd == "" || cmd[0] == ' ' || cmd[0] == '\t' {
		return "", false
	}
	cmd = regexp.MustCompile(`\s{2,}`).ReplaceAllString(cmd, " ")
	first := strings.Fields(cmd)
	if len(first) == 0 {
		return "", false
	}
	return tsYargsBracket.ReplaceAllString(first[0], ""), true
}

// yargsCommand registers a command on a yargs level (EYA-R1, EYA-R3,
// EYA-R4, EYA-C1, EYA-H1, EYA-P3).
func (p *tsPass) yargsCommand(ctx tsCtx, o *tsObj, args []tsVal, ci *tsCallInfo) {
	if len(args) == 0 {
		return
	}
	var names []string
	var desc, builder, handler, deprecated tsVal = tsVal{k: vUndef}, tsVal{k: vUndef}, tsVal{k: vUndef}, tsVal{k: vUndef}
	middlewares := false
	row := "EYA-R1"
	known := true
	switch first := args[0]; {
	case first.k == vArr && len(args) == 1:
		for _, m := range first.arr {
			p.yargsCommand(ctx, o, []tsVal{m}, ci)
		}
		return
	case first.k == vObjLit:
		row = "EYA-R3"
		m := first.ol
		if m.bad {
			p.b.Tag("EYA-U2")
			o.childUnknown = true
			p.b.Diagnose(ctx.f.path, "warning", CodeChildUnproven, "a yargs command module with a spread, computed key or __proto__ is not read")
			return
		}
		cmdv, has := m.vals["command"]
		switch {
		case m.accessors["command"]:
			known = false
		case !has:
			// 17.x names it by its file; 18.x throws (EYA-P3).
			if o.atLeast(tsSemver{18, 0, 0}) {
				p.fail(ctx, o, "No command name given for module")
				return
			}
			known = false
		case cmdv.k == vStr && cmdv.strKnown:
			names = []string{cmdv.s}
		case cmdv.k == vArr:
			for _, x := range cmdv.arr {
				if x.k == vStr && x.strKnown {
					names = append(names, x.s)
				} else {
					known = false
				}
			}
		default:
			known = false
		}
		if al, ok := m.vals["aliases"]; ok {
			switch {
			case al.k == vStr && al.strKnown:
				names = append(names, al.s)
			case al.k == vArr:
				for _, x := range al.arr {
					if x.k == vStr && x.strKnown {
						names = append(names, x.s)
					} else {
						known = false
					}
				}
			default:
				known = false
			}
		}
		if m.accessors["aliases"] {
			known = false
		}
		desc = yargsExtractDesc(m)
		builder, handler, deprecated = m.vals["builder"], m.vals["handler"], m.vals["deprecated"]
		if _, ok := m.vals["builder"]; !ok {
			builder = tsVal{k: vUndef}
		}
		if _, ok := m.vals["handler"]; !ok {
			handler = tsVal{k: vUndef}
		}
		if _, ok := m.vals["deprecated"]; !ok {
			deprecated = tsVal{k: vUndef}
		}
		if m.accessors["builder"] || m.accessors["handler"] || m.accessors["deprecated"] {
			builder = tsUnknownVal
		}
		_, middlewares = m.vals["middlewares"]
	case first.k == vStr && first.strKnown || first.k == vArr:
		if first.k == vStr {
			names = []string{first.s}
		} else {
			for _, x := range first.arr {
				if x.k == vStr && x.strKnown {
					names = append(names, x.s)
				} else {
					known = false
				}
			}
		}
		if len(args) > 1 {
			desc = args[1]
		}
		if len(args) > 2 {
			builder = args[2]
		}
		if len(args) > 3 {
			handler = args[3]
		}
		if len(args) > 4 {
			middlewares = args[4].k != vUndef
		}
		if len(args) > 5 {
			deprecated = args[5]
		}
		// A builder definition: { builder, handler } as the third argument.
		if builder.k == vObjLit && !builder.ol.bad {
			if b, ok := builder.ol.vals["builder"]; ok && b.truth() == 1 {
				if h, ok := builder.ol.vals["handler"]; ok && h.k == vFunc {
					handler = h
					if d, ok := builder.ol.vals["deprecated"]; ok {
						deprecated = d
					}
					if _, ok := builder.ol.vals["middlewares"]; ok {
						middlewares = true
					}
					builder = b
				}
			}
		}
	default:
		known = false
	}
	if !known || len(names) == 0 {
		p.b.Tag("EYA-R1")
		o.childUnknown = true
		p.b.Diagnose(ctx.f.path, "warning", CodeCommandNameDynamic, "a yargs command name that is not a literal is not read")
		return
	}
	// describe: true throws (EYA-P3, extractDesc).
	if desc.k == vBool && desc.s == "true" {
		p.b.Tag("EYA-P3")
		p.fail(ctx, o, "describe: true")
		return
	}
	var parsed []string
	for _, n := range names {
		w, ok := yargsName(n)
		if !ok {
			p.b.Tag("EYA-P3")
			o.childUnknown = true
			o.checkUnknown = true
			return
		}
		parsed = append(parsed, w)
	}
	isDefault := false
	var words []string
	for _, w := range parsed {
		if strings.HasPrefix(w, "*") || strings.HasPrefix(w, "$0") {
			isDefault = true
			continue
		}
		words = append(words, w)
	}
	p.b.Tag(row)
	st := p.step(ctx, ci)
	if isDefault {
		p.b.Tag("EYA-R4")
		act := &tsAct{tsStep: st, val: handler}
		o.defaultHandler = act
		if middlewares {
			o.hooked = true
		}
		p.markPost(handler)
		if len(words) == 0 {
			return
		}
	}
	child := p.newObj(ctx, ci, tsKYargs, o.lib, o.file)
	child.ver = o.ver
	child.name = words[0]
	child.aliases = words[1:]
	child.module = row == "EYA-R3"
	child.hooked = middlewares
	switch {
	case desc.k == vBool && desc.s == "false":
		child.hidden = true
	case desc.k == vStr || desc.k == vUndef:
	default:
		child.hiddenUnknown = true
	}
	switch {
	case deprecated.k == vUndef || deprecated.k == vBool && deprecated.s == "false":
	case deprecated.k == vBool && deprecated.s == "true" || deprecated.k == vStr && deprecated.strKnown:
		child.deprecated = true
	default:
		child.deprecatedUnknown = true
	}
	if isDefault {
		child.hasDefault = true
	}
	child.handlerVal, child.handlerSet = handler, true
	p.b.Tag("EYA-H1")
	p.markPost(handler)
	if handler.k != vUndef && handler.k != vFunc {
		p.escape(handler, "a yargs handler that is no function")
	}
	if ctx.loop {
		p.opaque(child, "registered in a loop")
	}
	child.parent = o
	o.regs = append(o.regs, &tsReg{tsStep: st, child: child, row: row})
	// The builder runs at dispatch with the level's instance (EYA-C1).
	switch builder.k {
	case vUndef, vObjLit:
	case vFunc:
		p.b.Tag("EYA-C1")
		bctx := ctx
		bctx.catchable = true
		p.inline(bctx, builder.fn, []tsVal{{k: vObj, obj: child}}, false)
	default:
		child.childUnknown = true
		p.escape(builder, "a builder that is no function")
	}
}

// --- MCP ---

// serverCall is a method of an McpServer (rows EMT-*).
func (p *tsPass) serverCall(ctx tsCtx, o *tsObj, method string, args []tsVal, entry tsAPIEntry, ci *tsCallInfo) tsVal {
	switch method {
	case "registerTool":
		return p.registerTool(ctx, o, args, ci, "EMT-R1", false)
	case "tool":
		return p.registerTool(ctx, o, args, ci, "EMT-R2", false)
	case "registerPrompt", "prompt", "registerResource", "resource":
		p.b.Tag("EMT-P3")
		kind := "prompts"
		if strings.Contains(strings.ToLower(method), "resource") {
			kind = "resources"
		}
		name := ""
		if len(args) > 0 && args[0].k == vStr && args[0].strKnown {
			name = args[0].s
			if method == "registerResource" || method == "resource" {
				if len(args) > 1 && args[1].k == vStr && args[1].strKnown {
					name += "\x00" + args[1].s
				} else {
					name = ""
				}
			}
		}
		for _, a := range args[1:] {
			if a.k == vFunc {
				p.markPost(a)
			} else {
				p.escape(a, "a prompt or resource argument")
			}
		}
		if name == "" {
			o.checkUnknown = true
			return tsVal{k: vInert}
		}
		if o.prompts[kind+"\x00"+name] > 0 && !ctx.cond {
			p.fail(ctx, o, kind+" "+name+" is already registered")
		} else if o.prompts[kind+"\x00"+name] > 0 {
			o.checkUnknown = true
		}
		if o.root != nil && !o.promptCaps[kind] && o.prompts[kind] == 0 {
			if o.capsUnknown || ctx.cond {
				o.checkUnknown = true
			} else {
				p.fail(ctx, o, "Cannot register capabilities after connecting to transport")
			}
		}
		o.prompts[kind+"\x00"+name]++
		o.prompts[kind]++
		return tsVal{k: vInert}
	case "connect":
		p.b.Tag("EMT-P2")
		p.rootEvent(ctx, o, ci, true)
		return tsVal{k: vInert, truthy: 1}
	}
	for _, a := range args {
		if a.k == vFunc {
			p.markPost(a)
			continue
		}
		p.escape(a, "an argument of a server method")
	}
	return tsVal{k: vInert}
}

// registerTool reads registerTool(name, config, cb), tool(name, ..., cb)
// and registerToolTask(name, config, handler) (EMT-R1..R3, EMT-P1, EMT-P2).
func (p *tsPass) registerTool(ctx tsCtx, o *tsObj, args []tsVal, ci *tsCallInfo, row string, task bool) tsVal {
	p.b.Tag(row)
	t := &tsTool{tsStep: p.step(ctx, ci), server: o, row: row, task: task}
	if len(args) > 0 && args[0].k == vStr && args[0].strKnown {
		t.name, t.nameKnown = args[0].s, true
	}
	switch row {
	case "EMT-R2":
		p.toolArgs(ctx, o, t, args)
	default:
		if len(args) > 1 {
			p.toolConfig(t, args[1])
		} else {
			t.checkUnknown = true
		}
		if len(args) > 2 {
			t.handler, t.handlerSet = args[2], true
		}
		for _, a := range args[1:] {
			if a.k != vFunc && a.k != vObjLit {
				p.escape(a, "a tool argument")
			}
		}
	}
	if t.handlerSet {
		if t.handler.k == vFunc {
			p.markPost(t.handler)
		} else if task && t.handler.k == vObjLit {
			for _, k := range t.handler.ol.order {
				p.markPost(t.handler.ol.vals[k])
			}
		}
	}
	if !t.nameKnown {
		p.b.Diagnose(ctx.f.path, "warning", CodeToolNameDynamic, "an MCP tool name that is not a literal is not read")
		o.checkUnknown = true
		o.childUnknown = true
		return tsUnknownVal
	}
	if o.manualTools && len(o.tools) == 0 {
		// The first tool registration sets the SDK's tools handlers, which
		// a hand-written handler already holds: it throws.
		if ctx.cond {
			o.checkUnknown = true
		} else {
			p.b.Tag("EMT-P3")
			p.fail(ctx, o, "A request handler for tools/list already exists, which would be overridden")
			return tsUnknownVal
		}
	}
	// A repeated name throws (registerTool, tool; EMT-P1).
	for _, prev := range o.tools {
		if prev.name == t.name && prev.removed == 0 && prev.handlerChanged {
			// An update() may have renamed it: the clash is not decided.
			t.checkUnknown = true
			continue
		}
		if prev.name == t.name && prev.removed == 0 {
			if ctx.cond || prev.cond || task || prev.task {
				t.handlerChanged, prev.handlerChanged = true, true
				p.b.Diagnose(ctx.f.path, "warning", CodeToolDuplicate, "MCP tool "+t.name+" is registered twice where the pass cannot prove both run")
			} else {
				p.b.Tag("EMT-P1")
				p.fail(ctx, o, "Tool "+t.name+" is already registered")
				return tsUnknownVal
			}
		}
	}
	// After connect, the capability registration throws unless an earlier
	// registration or the capabilities option set the handlers (EMT-P2).
	if o.root != nil {
		earlier := false
		for _, prev := range o.tools {
			earlier = earlier || prev.time < o.root.time && !prev.cond
		}
		// The capabilities option sets the tool handlers at construction
		// from sdk 1.32.2 and at every server 2.x release (API audit MS-L4);
		// before 1.32.2 it changes nothing. A low-level
		// registerCapabilities never sets them (setToolRequestHandlers
		// registers the capability again at the first tool).
		optionCounts := o.lib == tsServer || o.atLeast(tsSemver{1, 32, 2})
		optionIgnored := o.lib == tsSDK && o.before(tsSemver{1, 32, 2})
		switch {
		case earlier || optionCounts && o.capsTools:
		case !optionIgnored && !optionCounts || o.capsUnknown && !optionIgnored || o.root.cond:
			// The release, the option or whether connect ran is not known.
			t.checkUnknown = true
		case ctx.cond:
			// The registration throws whenever it runs: the program may end
			// there, so the server serves only on the runs where it does
			// not (its tools conditional); the tool itself never exists.
			p.b.Tag("EMT-P2")
			p.prog.mayEnd()
			o.condServe = true
			return tsUnknownVal
		default:
			p.b.Tag("EMT-P2")
			p.fail(ctx, o, "Cannot register capabilities after connecting to transport")
			return tsUnknownVal
		}
	}
	if ctx.loop {
		p.opaque(o, "a tool registered in a loop")
	}
	o.tools = append(o.tools, t)
	h := p.newObj(ctx, ci, tsKHandle, o.lib, o.file)
	h.ver = o.ver
	h.tool = t
	t.handle = h
	return tsVal{k: vObj, obj: h}
}

// toolConfig reads a registerTool config literal: title and the
// annotations' read-only and destructive hints (EMT-R1); the schemas are
// a startup check (EA-3 unless decided).
func (p *tsPass) toolConfig(t *tsTool, cfg tsVal) {
	if cfg.k != vObjLit || cfg.ol.bad {
		t.titleUnknown = true
		if cfg.k == vUndef || cfg.k == vNull {
			t.checkUnknown = true
		} else {
			t.checkUnknown = true
		}
		return
	}
	m := cfg.ol
	if m.accessors["title"] {
		t.titleUnknown = true
	} else if v, ok := m.vals["title"]; ok {
		if v.k == vStr && v.strKnown {
			t.title = v.s
		} else if v.k != vUndef {
			t.titleUnknown = true
		}
	}
	if m.accessors["annotations"] {
		return
	}
	if ann, ok := m.vals["annotations"]; ok && ann.k == vObjLit && !ann.ol.bad {
		read := func(k string) *bool {
			if ann.ol.accessors[k] {
				return nil
			}
			if v, ok := ann.ol.vals[k]; ok && v.k == vBool {
				b := v.s == "true"
				return &b
			}
			return nil
		}
		t.ro, t.de = read("readOnlyHint"), read("destructiveHint")
	}
	for _, k := range []string{"inputSchema", "outputSchema"} {
		if m.accessors[k] {
			t.checkUnknown = true
			continue
		}
		v, ok := m.vals[k]
		if !ok || v.k == vUndef {
			continue
		}
		if v.k == vObjLit && !v.ol.bad {
			for _, x := range v.ol.order {
				if xv := v.ol.vals[x]; xv.k != vUnknown && xv.k != vInert {
					// A value that is a literal is no schema: unknown.
					t.checkUnknown = true
				}
			}
			continue
		}
		if v.k != vUnknown && v.k != vInert {
			t.checkUnknown = true
		}
	}
}

// toolArgs classifies the middle arguments of tool() as the SDK does at
// run time (EMT-R2): a description string, a raw shape, annotations, the
// callback last; from 1.28.0 an object it cannot classify throws.
func (p *tsPass) toolArgs(ctx tsCtx, o *tsObj, t *tsTool, args []tsVal) {
	if o.lib != tsSDK {
		return
	}
	if len(args) < 2 {
		t.checkUnknown = true
		return
	}
	t.handler, t.handlerSet = args[len(args)-1], true
	rest := args[1 : len(args)-1]
	if len(rest) > 0 && rest[0].k == vStr {
		rest = rest[1:]
	}
	primitive := func(v tsVal) bool {
		return v.k == vStr || v.k == vNum || v.k == vBool || v.k == vNull || v.k == vUndef
	}
	if len(rest) > 0 && rest[0].k == vObjLit && !rest[0].ol.bad {
		allLit, anyLit := true, false
		for _, k := range rest[0].ol.order {
			if primitive(rest[0].ol.vals[k]) {
				anyLit = true
			} else {
				allLit = false
			}
		}
		if len(rest[0].ol.order) > 0 && allLit {
			rest = rest[1:]
			if len(rest) == 0 {
				return
			}
		} else if !anyLit {
			// A raw shape (empty, or values that are no literals).
			rest = rest[1:]
			if len(rest) > 0 && rest[0].k == vObjLit && !rest[0].ol.bad {
				rest = rest[1:]
			}
		}
	}
	if len(rest) == 0 {
		return
	}
	// Something tool() cannot classify (a schema object such as z.object):
	// annotations up to 1.27.x, a throw from 1.28.0 (MS-L3).
	switch {
	case o.atLeast(tsSemver{1, 28, 0}):
		p.fail(ctx, o, "Tool "+t.name+" expected a Zod schema or ToolAnnotations")
	case o.before(tsSemver{1, 28, 0}):
	default:
		t.checkUnknown = true
	}
}

// handleCall is a method of a tool handle (EMT-U1).
func (p *tsPass) handleCall(ctx tsCtx, o *tsObj, method string, args []tsVal) tsVal {
	p.b.Tag("EMT-U1")
	t := o.tool
	if t == nil {
		return tsVal{k: vInert}
	}
	switch method {
	case "update":
		t.changed = true
		if len(args) == 0 || args[0].k != vObjLit || args[0].ol.bad {
			t.handlerChanged = true
		} else {
			for _, k := range []string{"callback", "name", "handler"} {
				if _, ok := args[0].ol.vals[k]; ok {
					t.handlerChanged = true
				}
			}
			for _, k := range args[0].ol.order {
				p.markPost(args[0].ol.vals[k])
			}
		}
	case "remove", "disable", "enable":
		t.changed = true
		if method == "remove" && !ctx.cond && t.removed == 0 {
			p.prog.clock++
			t.removed = p.prog.clock
		}
	}
	return tsVal{k: vInert}
}

// lowLevelCall is a method of srv.server or of a low-level Server
// (EMT-U2): a tools/call or tools/list handler makes the tools unread.
func (p *tsPass) lowLevelCall(ctx tsCtx, o *tsObj, method string, args []tsVal) tsVal {
	srv := o.owner
	switch method {
	case "setRequestHandler":
		p.b.Tag("EMT-U2")
		tools := true
		if len(args) > 0 {
			a := args[0]
			switch {
			case a.k == vStr && a.strKnown:
				tools = strings.HasPrefix(a.s, "tools/")
			case a.k == vLib:
				tools = strings.HasPrefix(a.s, "CallTool") || strings.HasPrefix(a.s, "ListTools")
			}
		}
		for _, a := range args[1:] {
			p.markPost(a)
		}
		if tools {
			p.b.Diagnose(ctx.f.path, "info", CodeToolsUnread, "a hand-written MCP tools handler: its tools are not read")
			if srv != nil {
				srv.unread = true
				p.toolsHandlerCheck(ctx, srv)
			}
		}
		return tsVal{k: vInert}
	case "connect":
		if o.kind == tsKLow {
			return tsVal{k: vInert, truthy: 1}
		}
	case "registerCapabilities", "sendToolListChanged", "sendLoggingMessage", "notification", "close", "onclose", "onerror", "oninitialized":
		if srv != nil && method == "registerCapabilities" && srv.root == nil {
			// Merged into the server's capabilities: a later hand-written
			// tools handler passes the capability check (EMT-U2).
			if len(args) > 0 && args[0].k == vObjLit && !p.olOpen(args[0].ol) {
				if v, ok := args[0].ol.vals["tools"]; ok {
					switch v.truth() {
					case 1:
						srv.lowCapsTools = true
					case 0:
						srv.capsUnknown = true
					}
				}
			} else {
				srv.capsUnknown = true
			}
		}
		if srv != nil && method == "registerCapabilities" && srv.root != nil {
			// After connect it throws at every admitted release (API audit
			// TA-817, Server.registerCapabilities: `if (this.transport)`);
			// before, it merges capabilities and sets no tool handler
			// (EMT-P2).
			p.b.Tag("EMT-P2")
			if srv.root.cond {
				srv.checkUnknown = true
			} else {
				p.fail(ctx, srv, "Cannot register capabilities after connecting to transport")
			}
		}
		return tsVal{k: vInert}
	}
	if srv != nil {
		p.opaque(srv, "a member of its low-level server no row reads ("+method+")")
	}
	return tsUnknownVal
}

// callGlobal calls a global or built-in module function by name (the
// runtime audit's classes).
func (p *tsPass) callGlobal(ctx tsCtx, name string, args []tsVal, ci *tsCallInfo) tsVal {
	if name != "require" && !tsListedRuntime[name] {
		// No row lists a runtime function (TSS-10).
		p.unlistedAt("a runtime function (" + name + ")")
	} else if tsListedRuntime[name] && !tsConsoleArgsListed(args) {
		// A console writer runs user code through its arguments: a
		// format specifier calls String, Number or JSON.stringify on its
		// value, util.inspect calls a custom inspect method (review TV2
		// A1): listed only with plain data arguments (TSS-10).
		p.unlistedAt("a console writer with arguments that may run code (" + name + ")")
	}
	switch name {
	case "require":
		return p.requireCall(ctx, args)
	case "eval", "Function", "globalThis.eval":
		// TSG-196, TSG-197: code built at run time (EA-1), also where the
		// syntax does not show it (`const g = globalThis; g.eval(s)`).
		p.prog.ea1 = true
		p.unknownCall(ctx, args)
		return tsUnknownVal
	}
	if strings.HasPrefix(name, "vm.") {
		// TSG-197: the vm module's functions run code built at run time.
		p.prog.ea1 = true
		p.unknownCall(ctx, args)
		return tsUnknownVal
	}
	if !tsArgvReadOnly[name] {
		for i, a := range args {
			// process.argv handed to a runtime function that may write it;
			// process (or the global object) as the target of one that
			// writes properties (Object.defineProperty(process, "argv", ..)).
			if p.holdsArgvArray(a) || i == 0 && p.holdsArgv(a) && tsPropertyWriters[strings.TrimPrefix(name, "globalThis.")] {
				// process.argv (or process) handed to a runtime function
				// that may write it (Object.assign, Reflect.set,
				// Object.defineProperty, ...): GTS-28.
				p.argvWrite("lib:1")
			}
		}
	}
	key := name
	if !strings.Contains(name, ".") {
		key = "global." + name
	}
	key = strings.TrimPrefix(key, "globalThis.")
	p.scheduleGlobal(ctx, key, args)
	cls, known := tsRuntime[key]
	if !known {
		if _, ok := tsRuntime["global."+name]; ok {
			cls, known = tsRuntime["global."+name], true
		}
	}
	switch {
	case known && cls[0] == "exits":
		p.end(ctx, true)
		return tsUnknownVal
	case known && cls[0] == "defers":
		// The callbacks run later (timers, nextTick, listeners): not now.
		for _, a := range args {
			if a.k != vFunc {
				p.escape(a, "an argument of a runtime function")
			}
		}
		return tsVal{k: vInert, truthy: 1}
	case known && cls[0] == "returns" && cls[1] != "sync":
		if !strings.HasPrefix(name, "console.") {
			for _, a := range args {
				p.escape(a, "an argument of a runtime function")
			}
		}
		return tsVal{k: vInert}
	}
	p.unknownCall(ctx, args)
	return tsUnknownVal
}

// tsConsoleArgsListed reports console writer arguments that run no user
// code (row TSS-10, review TV2 A1): every argument plain data
// (tsPlainData: literals, and object and array literals of literals with
// no method, accessor, spread or computed key), and, when a string that
// may hold a format specifier (`%s`, `%d`, `%i`, `%f`, `%j`, `%o`, `%O`,
// `%c`) comes first with more arguments after it, those arguments
// primitive literals only.
func tsConsoleArgsListed(args []tsVal) bool {
	for _, a := range args {
		if !tsPlainData(a, 0) {
			return false
		}
	}
	if len(args) < 2 || args[0].k != vStr {
		return true
	}
	if args[0].strKnown && !strings.Contains(args[0].s, "%") {
		return true
	}
	for _, a := range args[1:] {
		switch a.k {
		case vStr, vNum, vBool, vNull, vUndef:
		default:
			return false
		}
	}
	return true
}

// tsPlainData reports a value whose inspection or conversion runs no
// user code: a primitive (a string, a number, a boolean, null,
// undefined) or an object or array literal of such values
// whose keys are all written plainly (no method, accessor, spread,
// computed key or __proto__) and that no code the pass does not read
// may have changed.
func tsPlainData(v tsVal, depth int) bool {
	if depth > 8 {
		return false
	}
	switch v.k {
	case vStr, vNum, vBool, vNull:
		// A primitive (a string of unknown content included) runs no
		// code when it is converted or serialised.
		return true
	case vUndef:
		return !v.soft
	case vObjLit:
		ol := v.ol
		if ol == nil || ol.bad || ol.handed || ol.exposed || len(ol.accessors) > 0 {
			return false
		}
		for _, k := range ol.order {
			if !tsPlainData(ol.vals[k], depth+1) {
				return false
			}
		}
		return true
	case vArr:
		if v.open {
			return false
		}
		for _, x := range v.arr {
			if !tsPlainData(x, depth+1) {
				return false
			}
		}
		return true
	}
	return false
}
