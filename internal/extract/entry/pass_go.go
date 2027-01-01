package entry

import (
	"fmt"
	"maps"
	"path"
	"reflect"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/golang"
)

// GoTable is the claim contract for cobra and the Go MCP SDKs, section
// "Claim contract" of docs/contract/claims/entry-go.md (rows ECB-, EMG-).
var GoTable = Table{
	Name:    "go",
	Doc:     "docs/contract/claims/entry-go.md",
	Section: "## Claim contract",
	Rows: []string{
		"ECB-K1", "ECB-K2", "ECB-K3", "ECB-K4", "ECB-R1", "ECB-R2", "ECB-C1", "ECB-C2", "ECB-H1", "ECB-H2", "ECB-H3", "ECB-P1", "ECB-P2", "ECB-U1", "ECB-D",
		"EMG-K1", "EMG-R1", "EMG-R2", "EMG-R3", "EMG-C1", "EMG-H1", "EMG-P1", "EMG-P2", "EMG-U1", "EMG-D",
	},
}

// The Go family is merged: its pass reads cobra commands (transport cli)
// and go-sdk and mcp-go tools (transport mcp), so the views count the
// records of repositories with Go files instead of answering
// not_extracted (rows EF-30, EF-36).
func init() {
	MarkTransportRead("go", TransportCLI, TransportMCP)
}

// GoInferred is the inferred tier table of the Go families (claim file
// sections "Inferred tier confidence", "Inferred tier adjudication" and
// "Inferred tier families"): one row per family and assumption set its
// records can name, with the adjudication's counts (the T104 task
// records). Each row emits inferred records in the
// evidence band its count gives (InferredFamily.Band: checked, limited or
// unchecked), unless an adjudicated claim was wrong; a record is inferred
// only when every set it names has a row of its family, at the lowest
// confidence and the weakest band of those rows; a part of a record that
// rests on a set without a row stays as the fact tier states it. The sets
// are counted per family: the checks EA-3 covers, the middleware EA-4
// covers and the registration patterns EA-5 covers are each library
// specific.
var GoInferred = []InferredFamily{
	{Family: "cobra", Set: "EA-2", Adjudicated: 0, Wrong: 0},
	{Family: "cobra", Set: "EA-3", Adjudicated: 4, Wrong: 0},
	{Family: "cobra", Set: "EA-5", Adjudicated: 146, Wrong: 0},
	{Family: "cobra", Set: "EA-6", Adjudicated: 19, Wrong: 0},
	{Family: "go-sdk", Set: "EA-2", Adjudicated: 0, Wrong: 0},
	{Family: "go-sdk", Set: "EA-3", Adjudicated: 13, Wrong: 0},
	{Family: "go-sdk", Set: "EA-4", Adjudicated: 6, Wrong: 0},
	{Family: "go-sdk", Set: "EA-5", Adjudicated: 2, Wrong: 0},
	{Family: "mcp-go", Set: "EA-2", Adjudicated: 0, Wrong: 0},
	{Family: "mcp-go", Set: "EA-3", Adjudicated: 148, Wrong: 0},
	{Family: "mcp-go", Set: "EA-4", Adjudicated: 170, Wrong: 0},
	{Family: "mcp-go", Set: "EA-5", Adjudicated: 36, Wrong: 0},
}

// goFamily names the inferred tier family of a framework or library.
func goFamily(lib string) string {
	switch lib {
	case goLibGo:
		return "go-sdk"
	case goLibM3:
		return "mcp-go"
	}
	return "cobra"
}

// goSetAdmitted reports an assumption set admitted for a family's inferred
// records (a GoInferred row that passes the rule, or the test override);
// never in the builder's fact run (Builder.FactTier).
func (p *goPass) goSetAdmitted(family, set string) bool {
	_, ok := p.b.admitted(GoInferred, family, set)
	return ok
}

// goInference returns the inference of a record of family that rests on
// the assumptions (in id order, each once) at the lowest confidence of
// their sets, or the zero Inference (a fact) when there are none; false
// when a set is not admitted for the family.
func (p *goPass) goInference(family string, assumes map[string]bool, versionRead string) (Inference, bool) {
	if len(assumes) == 0 {
		return Inference{}, true
	}
	var ids []string
	for id := range assumes {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	band, ok := p.b.admitted(GoInferred, family, ids...)
	if !ok {
		return Inference{}, false
	}
	in := Inference{Assumes: ids, Confidence: band.confidence, Evidence: band.evidence, Adjudicated: band.adjudicated}
	if assumes["EA-2"] {
		in.VersionRead = versionRead
	}
	return in, true
}

// The library import paths the Go rows read.
const (
	goCobra     = "github.com/spf13/cobra"
	goSDK       = "github.com/modelcontextprotocol/go-sdk/mcp"
	goM3Server  = "github.com/mark3labs/mcp-go/server"
	goM3MCP     = "github.com/mark3labs/mcp-go/mcp"
	goLibGo     = "mcp_go"
	goLibM3     = "mcp_go_mark3labs"
	goMaxDepth  = 24
	goFieldUse  = "Use"
	goFieldRun  = "Run"
	goFieldRunE = "RunE"
)

// goExecute are cobra's execute methods with their argument counts.
var goExecute = map[string]int{"Execute": 0, "ExecuteC": 0, "ExecuteContext": 1, "ExecuteContextC": 1}

// passGo reads the cached Go entry syntax (GoFacts.Entry) and claims cobra
// commands and Go MCP SDK tools through b (docs/contract/claims/entry-go.md).
func passGo(in Input, b *Builder) error {
	p := newGoPass(in, b)
	if len(p.order) == 0 {
		return nil
	}
	p.scan()
	p.cobra()
	p.mcp()
	return nil
}

// goRec is one captured function record.
type goRec struct {
	file   string
	index  int
	f      *facts.GoEntryFunc
	parent *goRec
	// decl is the enclosing declaration (itself for a declaration).
	decl *goRec
	// declares are the names the record declares (parameters, receiver,
	// bindings other than plain assignments).
	declares map[string]bool
	// constrained marks a record of a file only some build configurations
	// select (P3: its registrations are conditional).
	constrained bool
	// exits are the statements after which the rest of the body does not
	// run: returns and calls of panic, os.Exit and log.Fatal* / log.Panic*
	// (P3). For cobra, the root event Execute* is one too (cobraExits).
	exits []goExit
	// terms are the exits that end the program or the goroutine (not
	// returns): an exit for the caller too (A6).
	terms []goExit
	// mays are the statements after which the rest of the body may not
	// run although they are no exit the rows prove (grammar rows GG-100,
	// GG-147, GG-150, GG-151): calls the pass cannot follow (code outside
	// the repository and the audited libraries, function values,
	// interface methods; ext: the inferred tier takes them to return
	// under EA-5), calls of module code the payload does not hold, cobra's
	// CheckErr, receives, selects and loops that may block. What follows
	// one is conditional, never dead.
	mays []goExit
	// checks are the calls of audited dependencies that panic only when
	// a startup check fails (goCallCheck).
	checks []goCheck
	// noOrder marks a body without a proven statement order (a goto or a
	// kind the grammar audit refuses, GG-92): nothing in it runs
	// straight-line; only its flow graph decides what is dead.
	noOrder bool
	// boolShadow marks a record where true or false may not be the
	// universe's (goPass.boolShadowed): its GoBlockNever blocks may run.
	boolShadow bool
	// lite marks a record of a file captured for its callee syntax only
	// (GoEntry.Lite): read to classify calls of it (exitDecl), never as
	// part of the closed world (funcDecl does not return it).
	lite bool
	// reachMemo memoizes the flow graph's reached nodes per set of
	// nodes that end paths (flowDead).
	reachMemo map[string][]bool
	// atOnce are the function literals of the body called where they are
	// written, outside go and defer statements (`func() { ... }()`): their
	// exits are followed like a call's (GG-21, GG-100).
	atOnce []goLitCall
	// recoverFree marks a body no deferred call can recover a panic in:
	// main (of package main) or an init function without a defer
	// statement. A panic there ends the program (GG-140).
	recoverFree bool
}

// goLitCall is one call of a function literal where it is written.
type goLitCall struct {
	lit   *goRec
	block int
	span  contract.Span
}

// How an exit ends the program on the paths it does not return on
// (goExit.ending): a run that ends so before the root event is no serving
// run, so it makes no later registration conditional (grammar rows
// GG-70, GG-140..GG-147).
const (
	// goEndsNot: a return, a wait, a block, or code that may go on.
	goEndsNot = iota
	// goEndsAlways: os.Exit, syscall.Exit (no deferred call runs).
	goEndsAlways
	// goEndsUnrecovered: panic, log.Fatal*, log.Panic*, the same
	// methods of *log.Logger, cobra.CheckErr: the program ends unless a
	// deferred call recovers (the record is recoverFree).
	goEndsUnrecovered
)

// goExit is one exit statement of a record: its block and span. may
// marks a call of a module function that exits only on some paths (A6):
// what follows it is conditional, not dead.
type goExit struct {
	block int
	span  contract.Span
	may   bool
	// ext marks a call the pass cannot follow (GG-100, GG-150): code
	// outside the repository and the audited libraries, a function value,
	// an interface method, a method of a value of no stated type:
	// conditional after it in the fact tier, ignored under EA-5
	// (goPass.ea5).
	ext bool
	// hold marks a statement the flow graph models itself (a loop
	// nothing ends, select {}): it marks no flow node as an end.
	hold bool
	// waits marks an exit after which the goroutine never goes on while
	// the program keeps running its other goroutines: a loop nothing
	// ends, select {}, runtime.Goexit (grammar rows GG-75, GG-87, GG-145;
	// goPass.waits).
	waits bool
	// ending says how the exit ends the program where it does not
	// return (goEndsNot, goEndsAlways, goEndsUnrecovered; goRec.ends).
	ending int
}

// goAt is a position: a record (nil at package level) and a block, in a file.
type goAt struct {
	file  string
	rec   *goRec
	block int
	// pos is where the registration or store is written (zero when not
	// a statement position).
	pos contract.Span
}

type goImport struct {
	path  string
	files []string // module package files; nil for other imports
}

type goPass struct {
	in      Input
	b       *Builder
	files   map[string]facts.Facts
	modules map[string]string
	// order lists the gated files, sorted; liteOrder the files captured
	// for their callee syntax only (GoEntry.Lite).
	order     []string
	liteOrder []string
	records   map[string][]*goRec
	// decls maps a file and a declared name (F or T.M) to its record.
	decls   map[string]map[string]*goRec
	imports map[string]map[string]goImport
	// packages are the folders read so far (packageOf).
	packages map[string]golang.GoPackage
	// unnamedImport marks a file importing a package of its module whose
	// name the pass cannot tell (importsOf fills it).
	unnamedImport map[string]bool
	own           map[string][]string
	// ownIDs numbers the distinct own file lists (ownID); varMemo and
	// varTypeMemo memoize packageVar and packageVarType per list and name:
	// both read every binding of a package, and a large module asks them
	// for the same few names once per call.
	ownIDs      map[string]int
	ownFileIDs  map[string]int
	varMemo     map[goOwnName]goVarResult
	varTypeMemo map[goOwnName]goVarTypeResult
	// naming maps a used name to the files that use it (filesNaming).
	naming map[string][]string
	// factories memoizes ECB-K2 per declaration record.
	factories map[*goRec]*goObj
	visiting  map[*goRec]bool
	objects   map[string]*goObj
	// roots are the root functions of the conditional rule, per kind.
	// rootFuncs maps a root function to the position of its root event
	// (the object or server creation, the Execute call); reach maps every
	// reached declaration to the position from which an early return
	// counts (zero: the whole body).
	rootFuncs map[string]map[*goRec]contract.Span
	reach     map[string]map[*goRec]contract.Span
	// late are, per kind, the declarations called only after an exit of a
	// reached function's straight-line part (P3: not claimed).
	late map[string]map[*goRec]bool
	// executes are the Execute* calls of each record (cobra's root events,
	// exits for the cobra rows).
	executes map[*goRec][]goExit
	// instances are the objects of factory calls, one per call expression
	// (P2), in creation order.
	instances     map[*facts.GoExpr]*goObj
	instanceOrder []*goObj
	// occ indexes the occurrences of names (P1', pass_go_occ.go);
	occ map[string][]goOcc
	// asideMemo holds the answers of argsAside, uses the repository's use
	// counts.
	asideMemo map[goParamRef]bool
	uses      *goUseCount
	// localTypeMemo holds the locals read for the question localType
	// answers; noCommandMemo the answers of noCommandByValue.
	localTypeMemo map[goBoundName]goTypeAt
	noCommandMemo map[string]bool
	// repoPackages holds the packages of the repository by import path.
	repoPackages map[string]goRepoPackage
	// closing answers closed per class and key.
	closing *graphQuery[string, bool]
	// exitMemo memoizes exitsOf per kind and declaration; mcpEvents are
	// the MCP root events of each record (A7).
	exitMemo  map[string][2]bool
	mcpEvents map[*goRec][]goExit
	toolsMemo map[string]bool
	// origins answers which constructions a server parameter, result or
	// struct field may come from (EMG-K1).
	origins *graphQuery[goOriginKey, goOriginEntry]
	// kindExitMemo memoizes kindExits per kind and record; it is filled
	// only after the kind's root events are known.
	kindExitMemo map[string][]goExit
	// ea5 switches the placement rules to the inferred tier's reading of
	// EA-5: calls the pass cannot follow return (their exits are
	// ignored). noMays ignores every exit on some paths that is no
	// return (goRec.mays): a call that exits or blocks ends the program
	// or keeps it from serving, so a registration after it still runs on
	// every run that serves; the panic and guard verdicts read this mode
	// (a failing registration that only such calls make conditional
	// still fails every serving run). The memos are kept per mode.
	ea5, noMays bool
	// flagProofs memoizes pflag's definition checks per guard scope;
	// checkMemo the startup checks per kind and guard scope (guardScope).
	flagProofs map[string]*goFlagProof
	checkMemo  map[string]string
	// runners answers recordRuns; sites and siteNames index the calls
	// of declarations (callSites).
	runners   *graphQuery[*goRec, bool]
	sites     map[*goRec][]goCallSite
	siteNames map[string][]goCallSite
	// programs maps a package directory to the main packages whose
	// import closure reaches it (guardScope); closures memoizes those
	// closures, byDir the non-test Go files of each directory.
	programs map[string][]string
	closures map[string]map[string]bool
	byDir    map[string][]string
	// runs is the run analysis (pass_go_runs.go: entry points of every
	// declaration); eventEntryMemo the entry points that may run a root
	// event, per kind; cobraServing the records holding an Execute* that
	// serves a root.
	runs           *goRuns
	eventEntryMemo map[string]map[string]bool
	cobraServing   map[*goRec]bool
}

// goOwnName is a package-level name as the files of one own file list
// (goPass.ownFiles) see it.
type goOwnName struct {
	files int
	name  string
}

// goVarResult is one result of goPass.packageVar.
type goVarResult struct {
	value *facts.GoExpr
	at    goAt
	index int
	ok    bool
}

// goVarTypeResult is one result of goPass.packageVarType.
type goVarTypeResult struct {
	t  goType
	ok bool
}

func newGoPass(in Input, b *Builder) *goPass {
	p := &goPass{in: in, b: b, files: in.Go, modules: golang.ModulePaths(in.Sources), records: map[string][]*goRec{}, decls: map[string]map[string]*goRec{},
		imports: map[string]map[string]goImport{}, packages: map[string]golang.GoPackage{}, unnamedImport: map[string]bool{}, own: map[string][]string{},
		ownIDs: map[string]int{}, ownFileIDs: map[string]int{}, varMemo: map[goOwnName]goVarResult{}, varTypeMemo: map[goOwnName]goVarTypeResult{},
		factories: map[*goRec]*goObj{}, visiting: map[*goRec]bool{},
		objects: map[string]*goObj{}, rootFuncs: map[string]map[*goRec]contract.Span{}, reach: map[string]map[*goRec]contract.Span{},
		late: map[string]map[*goRec]bool{}, executes: map[*goRec][]goExit{}, instances: map[*facts.GoExpr]*goObj{},
		asideMemo: map[goParamRef]bool{}, localTypeMemo: map[goBoundName]goTypeAt{}, noCommandMemo: map[string]bool{}, repoPackages: map[string]goRepoPackage{}, closing: newGraphQuery[string, bool](), exitMemo: map[string][2]bool{}, mcpEvents: map[*goRec][]goExit{}, toolsMemo: map[string]bool{}, origins: newGraphQuery[goOriginKey, goOriginEntry](), kindExitMemo: map[string][]goExit{},
		flagProofs: map[string]*goFlagProof{}, checkMemo: map[string]string{}, runners: newGraphQuery[*goRec, bool](),
		eventEntryMemo: map[string]map[string]bool{}, cobraServing: map[*goRec]bool{}}
	// Every captured file of a module counts (P2': the module is read
	// whole); a test file only when it imports a library, for its own
	// test-scope claims (P6).
	usable := func(f facts.Facts) bool {
		return f.Go != nil && f.Go.Entry != nil && !f.Go.Rejected && !f.Go.LoneCR
	}
	for file, f := range in.Go {
		if !usable(f) {
			continue
		}
		if _, module := golang.ModuleAt(file, p.modules); module == "" {
			continue
		}
		if goTest(file) && !golang.EntryGated(f.Imports) || !goBuilt(file, f) {
			continue
		}
		if f.Go.Entry.Lite {
			p.liteOrder = append(p.liteOrder, file)
			continue
		}
		p.order = append(p.order, file)
	}
	sort.Strings(p.order)
	sort.Strings(p.liteOrder)
	return p
}

// scan indexes the records and declarations of every gated file.
func (p *goPass) scan() {
	all := append(append([]string(nil), p.order...), p.liteOrder...)
	for _, file := range all {
		entry := p.files[file].Go.Entry
		var list []*goRec
		for i := range entry.Funcs {
			f := &entry.Funcs[i]
			r := &goRec{file: file, index: i, f: f, declares: map[string]bool{}, lite: entry.Lite}
			if f.Parent > 0 && f.Parent <= len(list) {
				r.parent = list[f.Parent-1]
				r.decl = r.parent.decl
			} else {
				r.decl = r
			}
			if f.Receiver != nil && f.Receiver.Name != "" {
				r.declares[f.Receiver.Name] = true
			}
			for _, prm := range append(append([]facts.GoParam(nil), f.Params...), f.Results...) {
				if prm.Name != "" {
					r.declares[prm.Name] = true
				}
			}
			for _, bnd := range f.Bindings {
				if bnd.Kind != facts.GoBindAssign && bnd.Kind != facts.GoBindRangeAssign && bnd.Kind != facts.GoBindHandler {
					for _, n := range bnd.Names {
						if n != "" {
							r.declares[n] = true
						}
					}
				}
			}
			list = append(list, r)
			if f.Name != "" && f.Parent == 0 {
				name := f.Name
				if f.Receiver != nil {
					name = goBaseType(f.Receiver.Type) + "." + name
				}
				if p.decls[file] == nil {
					p.decls[file] = map[string]*goRec{}
				}
				p.decls[file][name] = r
			}
		}
		p.records[file] = list
	}
	for _, file := range all {
		// A cgo file is left out of builds without cgo (A13).
		constrained := golang.BuildConditional(file, p.files[file].Go.Build) || goImportsC(p.files[file].Imports)
		for _, r := range p.records[file] {
			r.constrained = constrained
			r.boolShadow = p.boolShadowed(file, r)
			if r.parent == nil && r.f.Receiver == nil && (r.f.Name == "init" || r.f.Name == "main" && p.files[file].Package == "main") {
				r.recoverFree = true
				for _, b := range r.f.Blocks {
					if b.Kind == facts.GoBlockDefer {
						r.recoverFree = false
					}
				}
			}
			for _, ret := range r.f.Returns {
				r.exits = append(r.exits, goExit{block: ret.Block, span: ret.Span})
			}
			for i := range r.f.Calls {
				c := &r.f.Calls[i]
				at := r.atPos(c.Block, c.Span)
				if p.terminates(at, callee(c.Call)) {
					x := goExit{block: c.Block, span: c.Span, waits: p.isLib(at, callee(c.Call), "runtime", "Goexit")}
					x.ending = p.ending(at, c)
					r.exits = append(r.exits, x)
					r.terms = append(r.terms, x)
					continue
				}
				switch class, check := p.callExit(at, c); class {
				case goCallExternal, goCallUnresolved:
					r.mays = append(r.mays, goExit{block: c.Block, span: c.Span, may: true, ext: true})
				case goCallOpaque:
					r.mays = append(r.mays, goExit{block: c.Block, span: c.Span, may: true, ending: p.ending(at, c)})
				case goCallCheck:
					r.checks = append(r.checks, goCheck{call: c, check: check, block: c.Block, span: c.Span})
				}
			}
			for _, h := range r.f.Holds {
				x := goExit{block: h.Block, span: h.Span}
				switch h.Kind {
				case facts.GoHoldForever:
					// select {} or a loop nothing ends: what follows
					// never runs, also for a caller (GG-75, GG-87).
					x.hold, x.waits = true, true
					r.exits = append(r.exits, x)
					r.terms = append(r.terms, x)
				case facts.GoHoldMayBlock:
					if lit := r.literalAt(p.records[file], h.Span); lit != nil && r.asyncBlock(h.Block) == "" {
						// A literal called where it is written: its
						// record's exits decide (exitsOf).
						r.atOnce = append(r.atOnce, goLitCall{lit: lit, block: h.Block, span: h.Span})
						continue
					}
					x.may = true
					r.mays = append(r.mays, x)
				case facts.GoHoldCall:
					// A call of an unknown function value, which may be
					// repository code the pass cannot follow: it may
					// exit or block in the fact tier and returns under
					// EA-5 in the inferred tier.
					x.may, x.ext = true, true
					r.mays = append(r.mays, x)
				default:
					// A goto or a refused kind (GG-92).
					r.noOrder = true
				}
			}
		}
	}
}

// Call classes for the placement rules (goPass.callExit).
const (
	goCallNone = iota
	goCallExternal
	goCallOpaque
	// goCallUnresolved: a call the pass cannot resolve to repository code
	// (a function value, a field holding one, an interface method, a
	// method of a value of no stated type): it may exit or block in the
	// fact tier and returns under EA-5 in the inferred tier, like
	// goCallExternal.
	goCallUnresolved
	// goCallCheck: an audited call that panics only when a startup check
	// fails; it returns for the placement rules (P5, EA-3).
	goCallCheck
)

// goCheck is a call of an audited dependency that panics only when a
// startup check fails (the dependency audit's may-panic rows).
type goCheck struct {
	call  *facts.GoEntryCall
	check string
	block int
	span  contract.Span
}

// goBuiltins are Go's predeclared functions other than panic: calls of
// the language, not of code outside the repository.
var goBuiltins = map[string]bool{"append": true, "cap": true, "clear": true, "close": true, "complex": true, "copy": true, "delete": true,
	"imag": true, "len": true, "make": true, "max": true, "min": true, "new": true, "print": true, "println": true, "real": true, "recover": true}

// goBuiltinFuncs are every predeclared function, panic included.
var goBuiltinFuncs = map[string]bool{"panic": true}

func init() {
	for name := range goBuiltins {
		goBuiltinFuncs[name] = true
	}
}

// universe reports a predeclared identifier (a builtin function, a basic
// type, a predeclared constant) that means the universe block's at at:
// no local of the record chain (a parameter, variable or constant, a type
// declared in the body or a type parameter) and no package-level
// declaration of any kind (a var, const, type or func in any file of the
// package some build selects; GoFacts.Predeclared) has that name. The
// universe block encloses the package block, so either shadows it (Go
// specification, "Declarations and scope"; T104 verification VF2, A1): a
// call of len in a package declaring `var len = ...` runs that function,
// and `cap(os.Args)` in one declaring `type cap []string` is a conversion.
// A file of the package without a payload decides nothing: the name is
// not the universe's.
func (p *goPass) universe(at goAt, name string) bool {
	if at.declared(name) {
		return false
	}
	if at.rec != nil && p.localTypes(at.rec)[name] {
		return false
	}
	if p.pkgDeclares(at.file, name) {
		return false
	}
	return p.callable(p.ownFiles(at.file), name, "function") == "" && !p.ownType(at.file, name)
}

// pkgDeclares reports a predeclared identifier some file of file's
// package (test files included for a test file) declares at package level
// (GoFacts.Predeclared), or a file of the package without a payload: the
// name may not be the universe's there (VF2 A1).
func (p *goPass) pkgDeclares(file, name string) bool {
	for _, f := range p.ownFiles(file) {
		g := p.files[f].Go
		if g == nil || slices.Contains(g.Predeclared, name) {
			return true
		}
	}
	return false
}

// builtin reports a call of the predeclared function name at at (one of
// goBuiltinFuncs that universe leaves the universe's).
func (p *goPass) builtin(at goAt, name string) bool {
	return goBuiltinFuncs[name] && p.universe(at, name)
}

// goConstNames are the predeclared constants and the zero value (Go
// specification, "Predeclared identifiers"): the payload reduces each
// written in an expression to a literal (GoBoolean, GoNil; iota to an
// identifier), whatever it names there.
var goConstNames = map[string]bool{"true": true, "false": true, "nil": true, "iota": true}

// isNil reports e the universe's nil at at: a GoNil whose name no local,
// type parameter or package-level declaration shadows (universe; Go
// specification, "Predeclared identifiers", "Declarations and scope";
// T104 GF9). A shadowed nil names a variable, constant, type or function
// of the program whose value the pass does not read: the site reads it as
// it reads any unknown value.
func (p *goPass) isNil(at goAt, e *facts.GoExpr) bool {
	return e != nil && e.Kind == facts.GoNil && p.universe(at, "nil")
}

// boolOf reads a boolean literal: true or false the universe's at at
// (isNil's rule); a shadowed true or false is not read.
func (p *goPass) boolOf(at goAt, e *facts.GoExpr) (bool, bool) {
	if e != nil && e.Kind == facts.GoBoolean && p.universe(at, e.Value) {
		return e.Value == "true", true
	}
	return false, false
}

// literal reports e a literal whose value the syntax states: a string or
// number literal, or true, false or nil the universe's at at (isNil's
// rule).
func (p *goPass) literal(at goAt, e *facts.GoExpr) bool {
	if e == nil {
		return false
	}
	switch e.Kind {
	case facts.GoString, facts.GoNumber:
		return true
	case facts.GoBoolean:
		return p.universe(at, e.Value)
	case facts.GoNil:
		return p.universe(at, "nil")
	}
	return false
}

// boolShadowed reports true or false declared other than by the universe
// somewhere a record's chain or its package can see (a local, parameter or
// type parameter of the record or an enclosing one, a package-level
// declaration): the capture's deciding literal (GoBlockNever, a package
// var initializer's && and ||) may then be that declaration, and the
// right operand may run (T104 GF9). Conservative: a declaration anywhere
// in the chain counts, whatever its block.
func (p *goPass) boolShadowed(file string, r *goRec) bool {
	for _, name := range []string{"true", "false"} {
		if p.pkgDeclares(file, name) || p.callable(p.ownFiles(file), name, "function") != "" || p.ownType(file, name) {
			return true
		}
		if r == nil {
			continue
		}
		if p.localTypes(r)[name] {
			return true
		}
		for x := r; x != nil; x = x.parent {
			if x.declares[name] {
				return true
			}
		}
	}
	return false
}

// goLibPaths are the import paths of the audited libraries.
var goLibPaths = map[string]bool{goCobra: true, goSDK: true, goM3Server: true, goM3MCP: true}

// callExit classifies a call that is no proven exit (grammar rows GG-100,
// GG-147, GG-149, GG-150, and the dependency audit): goCallNone for a
// module function or method the payload holds (exitsOf follows it), a
// builtin or a conversion to a module or predeclared type, and a call of
// an audited dependency (the standard library, pflag, the read packages)
// that returns and whose arguments hold no repository code where it may
// run them; goCallCheck for such a call that panics only when a startup
// check fails (check names it: the rows evaluate it, or the inferred tier
// takes it to pass under EA-3); goCallExternal for a function of a
// package outside the repository and the audit, a method of a value whose
// stated type is such a package's, and an audited call that may run
// repository code it is given (conditional after it in the fact tier,
// EA-5 in the inferred tier); goCallUnresolved for a call the pass cannot
// resolve to repository code (a local function value, a field holding one,
// an interface method, a method of a value whose type the syntax does not
// state, a name of a read package the audit does not list: conditional
// after it in the fact tier, EA-5 in the inferred tier); goCallOpaque for
// an audited call that may exit or block (the audit shows it: no
// assumption covers it) and a call of module code the payload does not
// hold (a module function or method the pass resolves but does not
// read): it may exit or block in both tiers.
func (p *goPass) callExit(at goAt, c *facts.GoEntryCall) (int, string) {
	cl := callee(c.Call)
	if cl == nil {
		return goCallExternal, ""
	}
	switch cl.Kind {
	case facts.GoIdentifier:
		if at.declared(cl.Name) {
			// A local function value: it may hold repository code the
			// pass cannot follow (EA-5 in the inferred tier).
			return goCallUnresolved, ""
		}
		own := p.ownFiles(at.file)
		switch {
		case p.exitDecl(at, cl) != nil:
			return goCallNone, ""
		case len(p.declsOf(at, cl)) > 1:
			// Declared in several files different builds select (VF
			// A2): which body runs depends on the build, so the call
			// may exit or block in both tiers.
			return goCallOpaque, ""
		case p.callable(own, cl.Name, "function") != "":
			return goCallOpaque, ""
		case (goPredeclared[cl.Name] || goBuiltins[cl.Name]) && p.universe(at, cl.Name) || p.ownType(at.file, cl.Name):
			// A builtin or a conversion to a predeclared or module type
			// (a package-level var named like a builtin holds a function
			// value: VF2 A1).
			return goCallNone, ""
		}
		return goCallExternal, ""
	case facts.GoSelector:
		if imp, ok := p.pkg(at, cl.Object); ok {
			switch {
			case goLibPaths[imp.path]:
				if imp.path == goCobra && cl.Name == "CheckErr" && len(c.Call.Args) == 1 && p.isNil(at, &c.Call.Args[0]) {
					// A literal nil never exits.
					return goCallNone, ""
				}
				return p.depCall(at, c, imp.path, cl.Name, true)
			case imp.files != nil:
				if p.exitDecl(at, cl) != nil || p.moduleTypeIn(imp.files, cl.Name) {
					return goCallNone, ""
				}
				return goCallOpaque, ""
			}
			return p.depCall(at, c, imp.path, cl.Name, false)
		}
		if p.exitDecl(at, cl) != nil {
			return goCallNone, ""
		}
		if t, ok := p.depType(at, cl.Object, 0); ok {
			if t.lib == "" {
				if p.dispatches(at, t, cl.Name) {
					// An interface method or a field holding a function
					// value: the pass cannot follow it (EA-5).
					return goCallUnresolved, ""
				}
				// A method of a module type the payload does not hold.
				return goCallOpaque, ""
			}
			return p.depCall(at, c, t.lib, t.name+"."+cl.Name, goLibPaths[t.lib])
		}
		if p.libValue(at, cl.Object) {
			return goCallNone, ""
		}
		// A method of a value whose type the syntax does not state: an
		// interface or a call result may dispatch to repository code the
		// pass cannot follow (EA-5).
		return goCallUnresolved, ""
	}
	return goCallUnresolved, ""
}

// dispatches reports a call x.name on a value of a module type that the
// pass cannot resolve to one function: an interface type's method, or a
// struct field (a function value).
func (p *goPass) dispatches(at goAt, t goType, name string) bool {
	for _, f := range t.files {
		g := p.files[f].Go
		if g == nil {
			continue
		}
		for i := range g.Types {
			if g.Types[i].Name == t.name && g.Types[i].Type.Kind == facts.GoInterface {
				return true
			}
		}
		for i := range g.Structs {
			if g.Structs[i].Name != t.name {
				continue
			}
			for _, fd := range g.Structs[i].Fields {
				for _, n := range fd.Names {
					if n == name {
						return true
					}
				}
			}
		}
	}
	return false
}

// depCall classifies a call of a dependency's function or method by the
// dependency audit (callExit). lib marks one of the packages the rows
// read: a name of it the audit does not list (an interface method, a
// field of function type) may hold repository code.
func (p *goPass) depCall(at goAt, c *facts.GoEntryCall, path, symbol string, lib bool) (int, string) {
	d, ok := p.dep(at.file, path, symbol)
	if !ok {
		if lib {
			// A name of a read package the audit does not list: an
			// interface method or a field of function type, which may
			// hold repository code the pass cannot follow (EA-5).
			return goCallUnresolved, ""
		}
		return goCallExternal, ""
	}
	switch d.Class {
	case DepExits, DepMayExit, DepBlocks, DepMayBlock:
		return goCallOpaque, ""
	}
	if d.Params == "x" {
		return goCallExternal, ""
	}
	if !lib {
		// A function or interface argument may be repository code the
		// call runs (a callback, a String method).
		for i := range c.Call.Args {
			switch d.paramKind(i) {
			case 'i', 'f':
				if !p.inertArg(at, &c.Call.Args[i], 0) {
					return goCallExternal, ""
				}
			}
		}
	}
	if d.Class == DepMayPanic {
		return goCallCheck, d.Check
	}
	return goCallNone, ""
}

// goBasicTypes are the predeclared types without methods.
var goBasicTypes = map[string]bool{"bool": true, "byte": true, "complex64": true, "complex128": true, "float32": true, "float64": true, "int": true,
	"int8": true, "int16": true, "int32": true, "int64": true, "rune": true, "string": true, "uint": true, "uint8": true, "uint16": true,
	"uint32": true, "uint64": true, "uintptr": true}

// inertArg reports an argument that holds no repository code: a literal,
// a string constant, a value of a predeclared basic type or of a type of
// an audited dependency, the result of an audited call that returns and
// is itself given no repository code, a dependency's variable.
func (p *goPass) inertArg(at goAt, e *facts.GoExpr, depth int) bool {
	if e == nil || depth > goMaxDepth {
		return false
	}
	switch e.Kind {
	case facts.GoString, facts.GoNumber:
		return true
	case facts.GoBoolean, facts.GoNil:
		// A shadowed true, false or nil may hold repository code (GF9).
		return p.literal(at, e)
	case facts.GoBinary:
		return p.inertArg(at, e.Left, depth+1) && p.inertArg(at, e.Right, depth+1)
	case facts.GoUnary:
		return e.Value != "&" && p.inertArg(at, e.Object, depth+1)
	case facts.GoCall:
		cl := callee(*e)
		if cl == nil {
			return false
		}
		if cl.Kind == facts.GoIdentifier && goBasicTypes[cl.Name] && p.universe(at, cl.Name) && len(e.Args) == 1 {
			// A conversion to a basic type.
			return p.inertArg(at, &e.Args[0], depth+1)
		}
		class, _ := p.callExit(at, &facts.GoEntryCall{Call: *e})
		if class != goCallNone {
			return false
		}
		t, ok := p.depType(at, e, depth+1)
		return ok && t.lib != "" && !goLibPaths[t.lib]
	case facts.GoIdentifier:
		switch e.Name {
		case "true", "false", "nil", "iota":
			if p.universe(at, e.Name) {
				return true
			}
		}
		if _, ok := p.stringOf(at, e, 0); ok {
			return true
		}
		if t, ok := p.declaredBasic(at, e.Name); ok {
			return t
		}
		if t, ok := p.depType(at, e, depth+1); ok && t.lib != "" && !goLibPaths[t.lib] && goStdPath(t.lib) {
			return true
		}
		if v, vat, idx, ok := p.value(at, e.Name); ok && idx == 0 && v != nil {
			return p.inertArg(vat, v, depth+1)
		}
	case facts.GoSelector:
		if _, ok := p.stringOf(at, e, 0); ok {
			return true
		}
		if imp, ok := p.pkg(at, e.Object); ok && imp.files == nil {
			_, ok := p.dep(at.file, imp.path, e.Name)
			return ok
		}
	}
	return false
}

// declaredBasic reports a parameter or var of a declared predeclared
// basic type (true), or of another declared type (false, ok).
func (p *goPass) declaredBasic(at goAt, name string) (bool, bool) {
	if r := at.scope(name); r != nil {
		var t *facts.GoExpr
		for i := range r.f.Params {
			if r.f.Params[i].Name == name && !r.f.Params[i].Variadic {
				t = &r.f.Params[i].Type
			}
		}
		for _, bnd := range r.f.Bindings {
			for _, n := range bnd.Names {
				if n == name && bnd.Kind == facts.GoBindVar && bnd.Type != nil {
					t = bnd.Type
				}
			}
		}
		if t == nil {
			return false, false
		}
		return t.Kind == facts.GoIdentifier && goBasicTypes[t.Name] && p.universe(at, t.Name), true
	}
	return false, false
}

// depType states the type of a value as typeOf does, and also the result
// type of a call of an audited dependency (the dependency audit's result
// column), of a name bound once to such a call, and of a dependency's
// variable.
func (p *goPass) depType(at goAt, e *facts.GoExpr, depth int) (goType, bool) {
	if e == nil || depth > goMaxDepth {
		return goType{}, false
	}
	if t, ok := p.typeOf(at, e, 0); ok {
		return t, true
	}
	switch e.Kind {
	case facts.GoCall:
		cl := callee(*e)
		if cl == nil || cl.Kind != facts.GoSelector {
			return goType{}, false
		}
		var d GoDep
		var ok bool
		if imp, isPkg := p.pkg(at, cl.Object); isPkg {
			if imp.files != nil {
				return goType{}, false
			}
			d, ok = p.dep(at.file, imp.path, cl.Name)
		} else if t, typed := p.depType(at, cl.Object, depth+1); typed && t.lib != "" {
			d, ok = p.dep(at.file, t.lib, t.name+"."+cl.Name)
		}
		if !ok || d.Result == "" {
			return goType{}, false
		}
		i := strings.LastIndex(d.Result, ".")
		return goType{name: d.Result[i+1:], lib: d.Result[:i]}, true
	case facts.GoIdentifier:
		if at.declared(e.Name) {
			if v, vat, idx, ok := p.value(at, e.Name); ok && idx == 0 && v != nil && v.Kind == facts.GoCall {
				return p.depType(vat, v, depth+1)
			}
		}
	case facts.GoSelector:
		if imp, ok := p.pkg(at, e.Object); ok && imp.files == nil {
			if d, ok := p.dep(at.file, imp.path, e.Name); ok && d.Result != "" {
				i := strings.LastIndex(d.Result, ".")
				return goType{name: d.Result[i+1:], lib: d.Result[:i]}, true
			}
		}
	}
	return goType{}, false
}

// libValue reports a name bound once to a value an audited library
// constructs (a constructor call or a literal of a library type).
func (p *goPass) libValue(at goAt, e *facts.GoExpr) bool {
	if e == nil || e.Kind != facts.GoIdentifier {
		return false
	}
	if p.rangeTableVar(at, e.Name) != nil {
		// The value variable of a range over a table literal of cobra
		// commands holds one of its elements (T126).
		return true
	}
	v, vat, idx, ok := p.value(at, e.Name)
	if !ok || idx != 0 || v == nil {
		return false
	}
	switch v.Kind {
	case facts.GoCall:
		if c := callee(*v); c != nil && c.Kind == facts.GoSelector {
			imp, ok := p.pkg(vat, c.Object)
			return ok && goLibPaths[imp.path]
		}
	case facts.GoUnary, facts.GoComposite:
		if t, ok := p.typeOfValue(vat, v, 0); ok {
			return goLibPaths[t.lib]
		}
	}
	return false
}

// moduleTypeIn reports a type name declared in a module package's files
// (a call of it is a conversion).
func (p *goPass) moduleTypeIn(files []string, name string) bool {
	for _, f := range files {
		g := p.files[f].Go
		if g == nil {
			continue
		}
		for _, st := range g.Structs {
			if st.Name == name {
				return true
			}
		}
		for _, t := range g.Types {
			if t.Name == name {
				return true
			}
		}
	}
	return false
}

// goBuilt reports a file the go command builds for some configuration:
// not under a testdata directory, not named with a leading "_" or ".",
// and selected by its build constraint, file name suffix and cgo use in
// some configuration (golang.BuildSelected: `//go:build ignore`, a
// constraint no configuration satisfies, a file importing "C" whose
// constraint excludes cgo are never built; T104 verification VF2, C1). A
// file it never builds is not part of the program (clause 2 of the
// Revision 2 addition): neither what it registers nor what it declares
// or names. A constraint the rows cannot decide counts as built.
func goBuilt(file string, f facts.Facts) bool {
	for _, elem := range strings.Split(file, "/") {
		if elem == "testdata" || strings.HasPrefix(elem, "_") || strings.HasPrefix(elem, ".") {
			return false
		}
	}
	if f.Go == nil {
		return true
	}
	for _, line := range f.Go.Build {
		w := strings.Fields(strings.TrimPrefix(strings.TrimPrefix(line, "//go:build"), "// +build"))
		if len(w) == 1 && w[0] == "ignore" {
			return false
		}
	}
	selected, known := golang.BuildSelected(file, f.Go.Build, goImportsC(f.Imports))
	return selected || !known
}

// goImportsC reports a file importing "C" (cgo).
func goImportsC(imports []facts.Import) bool {
	for _, imp := range imports {
		if imp.Module == "C" {
			return true
		}
	}
	return false
}

// terminates reports a call after which its function does not go on:
// panic (the builtin), os.Exit, log.Fatal* and log.Panic*.
func (p *goPass) terminates(at goAt, c *facts.GoExpr) bool {
	if c == nil {
		return false
	}
	if c.Kind == facts.GoIdentifier {
		return c.Name == "panic" && p.builtin(at, "panic")
	}
	if p.isLib(at, c, "os", "Exit") || p.isLib(at, c, "syscall", "Exit") || p.isLib(at, c, "runtime", "Goexit") {
		// runtime.Goexit ends the goroutine: nothing after it in the
		// function runs (GG-145, GG-146).
		return true
	}
	for _, name := range []string{"Fatal", "Fatalf", "Fatalln", "Panic", "Panicf", "Panicln"} {
		if p.isLib(at, c, "log", name) {
			return true
		}
		// The same methods on a value whose stated type is *log.Logger
		// (GG-144).
		if c.Kind == facts.GoSelector && c.Name == name && p.logger(at, c.Object) {
			return true
		}
	}
	return false
}

// ending classifies how a call that may end the program ends it where it
// does not return (goExit.ending): os.Exit and syscall.Exit always;
// panic, log.Fatal*, log.Panic*, the same methods of *log.Logger and
// cobra.CheckErr (it prints the error, then calls os.Exit; printing may
// run repository code) unless a deferred call recovers. Calls inside a go
// or defer statement do not end the statement where they are written.
func (p *goPass) ending(at goAt, c *facts.GoEntryCall) int {
	cl := callee(c.Call)
	if cl == nil || at.rec == nil || at.rec.asyncBlock(c.Block) != "" {
		return goEndsNot
	}
	switch {
	case p.isLib(at, cl, "os", "Exit"), p.isLib(at, cl, "syscall", "Exit"):
		return goEndsAlways
	case p.isLib(at, cl, "runtime", "Goexit"):
		return goEndsNot
	case p.isLib(at, cl, goCobra, "CheckErr"):
		return goEndsUnrecovered
	case p.terminates(at, cl):
		return goEndsUnrecovered
	}
	return goEndsNot
}

// ends reports an exit of r that ends the program on every path it does
// not return on (goExit.ending): a run that takes it before the root
// event is no serving run.
func (r *goRec) ends(x goExit) bool {
	return x.ending == goEndsAlways || x.ending == goEndsUnrecovered && r.recoverFree
}

// logger reports a value of the stated type *log.Logger: a parameter,
// var or field declared with it, a name bound once to log.New(..) or
// log.Default(), or such a call itself.
func (p *goPass) logger(at goAt, e *facts.GoExpr) bool {
	if e == nil {
		return false
	}
	if e.Kind == facts.GoCall {
		cl := callee(*e)
		return p.isLib(at, cl, "log", "New") || p.isLib(at, cl, "log", "Default")
	}
	if t, ok := p.typeOf(at, e, 0); ok {
		return t.lib == "log" && t.name == "Logger"
	}
	if e.Kind == facts.GoIdentifier {
		if v, vat, idx, ok := p.value(at, e.Name); ok && idx == 0 && v != nil && v.Kind == facts.GoCall {
			return p.logger(vat, v)
		}
	}
	return false
}

// packageOf reads the package of a folder once.
func (p *goPass) packageOf(dir string) golang.GoPackage {
	pkg, ok := p.packages[dir]
	if !ok {
		pkg = golang.Package(dir, p.files)
		p.packages[dir] = pkg
	}
	return pkg
}

// importsOf binds a file's imports: library imports by path, module
// packages with their files.
func (p *goPass) importsOf(file string) map[string]goImport {
	if m, ok := p.imports[file]; ok {
		return m
	}
	out := map[string]goImport{}
	base, module := golang.ModuleAt(file, p.modules)
	for _, imp := range p.files[file].Imports {
		if golang.CheckImportPath(imp.Module) != nil {
			continue
		}
		name := path.Base(imp.Module)
		var files []string
		if dir, ok := golang.ModuleImportDir(base, module, imp.Module); ok {
			n, targets, refusal := p.packageOf(dir).ImportedBy(file, dir, p.files)
			if refusal != "" || n == "" {
				p.unnamedImport[file] = true
				continue
			}
			name, files = n, p.builtOnly(targets)
		} else if strings.HasPrefix(path.Base(imp.Module), "v") && goMajorPath(imp.Module) {
			name = path.Base(path.Dir(imp.Module))
		}
		for alias := range imp.Bindings {
			if !imp.ExplicitAlias {
				alias = name
			}
			if alias != "_" && alias != "." && alias != "" {
				out[alias] = goImport{path: imp.Module, files: files}
			}
		}
	}
	p.imports[file] = out
	return out
}

// dotImports lists the audited library paths a file imports with a dot
// (`import . "github.com/spf13/cobra"`, grammar row GG-14).
func (p *goPass) dotImports(file string) map[string]bool {
	out := map[string]bool{}
	for _, imp := range p.files[file].Imports {
		if _, dot := imp.Bindings["."]; dot && goLibPaths[imp.Module] {
			out[imp.Module] = true
		}
	}
	return out
}

// goMajorPath reports an import path ending in a major version element.
func goMajorPath(importPath string) bool {
	elem := path.Base(importPath)
	if len(elem) < 2 || elem[0] != 'v' {
		return false
	}
	_, err := strconv.Atoi(elem[1:])
	return err == nil
}

// ownFiles are the files of file's package.
func (p *goPass) ownFiles(file string) []string {
	if files, ok := p.own[file]; ok {
		return files
	}
	files := p.builtOnly(golang.OwnPackageFiles(file, p.packageOf(path.Dir(file)), p.files))
	p.own[file] = files
	return files
}

// ownID numbers file's own file list: files of one package that see the
// same files share it.
func (p *goPass) ownID(file string) int {
	if id, ok := p.ownFileIDs[file]; ok {
		return id
	}
	key := strings.Join(p.ownFiles(file), "\x00")
	id, ok := p.ownIDs[key]
	if !ok {
		id = len(p.ownIDs)
		p.ownIDs[key] = id
	}
	p.ownFileIDs[file] = id
	return id
}

// builtOnly drops the files no build selects (goBuilt: //go:build ignore,
// testdata, a leading "_" or "."): a declaration there is in no program,
// exactly as a registration there is not (toolchain rows GT-3, GT-4; T104
// verification VF, A2).
func (p *goPass) builtOnly(files []string) []string {
	out := files[:0:0]
	for _, f := range files {
		if g := p.files[f].Go; g != nil && !goBuilt(f, p.files[f]) {
			continue
		}
		out = append(out, f)
	}
	return out
}

// declared reports a name declared by the record chain in scope at at.
func (at goAt) declared(name string) bool {
	return at.scope(name) != nil
}

// scope returns the innermost record of the chain at at that declares
// name in scope there (Go specification, "Declarations and scope";
// grammar rows GG-56, GG-124): a parameter, receiver or result of the
// record, or a local whose declaration ends before the position and
// whose block's span holds it. In an enclosing record the position is
// where the function literal is written. Without a position, any
// declaration in the record counts.
func (at goAt) scope(name string) *goRec {
	pos := at.pos
	for r := at.rec; r != nil; r = r.parent {
		if r.inScope(name, pos) {
			return r
		}
		pos = r.f.Span
	}
	return nil
}

// inScope reports name declared by r in scope at pos.
func (r *goRec) inScope(name string, pos contract.Span) bool {
	if !r.declares[name] {
		return false
	}
	if pos == (contract.Span{}) || len(r.f.BlockSpans) != len(r.f.Blocks) {
		return true
	}
	f := r.f
	if f.Receiver != nil && f.Receiver.Name == name {
		return true
	}
	for _, prm := range f.Params {
		if prm.Name == name {
			return true
		}
	}
	for _, prm := range f.Results {
		if prm.Name == name {
			return true
		}
	}
	for _, b := range f.Bindings {
		if b.Kind == facts.GoBindAssign || b.Kind == facts.GoBindRangeAssign || b.Kind == facts.GoBindHandler {
			continue
		}
		if b.Block < 0 || b.Block >= len(f.BlockSpans) || !slices.Contains(b.Names, name) {
			continue
		}
		bs := f.BlockSpans[b.Block]
		if goEndsBefore(b.Span, pos) && !goBefore(pos, bs) && goBefore(pos, goSpanEnd(bs)) {
			return true
		}
	}
	return false
}

// pkg returns the import an expression names (a package alias the record
// chain does not shadow).
func (p *goPass) pkg(at goAt, e *facts.GoExpr) (goImport, bool) {
	if e == nil || e.Kind != facts.GoIdentifier || at.declared(e.Name) {
		return goImport{}, false
	}
	imp, ok := p.importsOf(at.file)[e.Name]
	return imp, ok
}

// isLib reports a selector lib.Name of the library at importPath.
func (p *goPass) isLib(at goAt, e *facts.GoExpr, importPath, name string) bool {
	if e == nil || e.Kind != facts.GoSelector || e.Name != name {
		return false
	}
	imp, ok := p.pkg(at, e.Object)
	if ok && imp.path == importPath && apiHook != nil && goLibPaths[importPath] {
		apiHook(at.file, importPath, name)
	}
	return ok && imp.path == importPath
}

// callee strips an instantiation (f[T]) from a call's callee.
func callee(call facts.GoExpr) *facts.GoExpr {
	c := call.Callee
	if c != nil && c.Kind == facts.GoIndex && c.Object != nil {
		c = c.Object
	}
	return c
}

// at returns the position of a record's block.
func (r *goRec) at(block int) goAt { return goAt{file: r.file, rec: r, block: block} }

// atPos returns the position of a statement in a record's block.
func (r *goRec) atPos(block int, pos contract.Span) goAt {
	return goAt{file: r.file, rec: r, block: block, pos: pos}
}

// straight reports a statement that always runs when the record's body
// runs and is reached: its block is the body, a plain block, an if header
// or a switch header, and no exit in a branch, loop or case of the body
// precedes it (an early return may skip it), and no exit of the
// straight-line part precedes it (dead code).
func (r *goRec) straight(block int, pos contract.Span) bool {
	straight, dead := r.placement(block, pos, contract.Span{}, nil)
	return straight && !dead
}

// placement places a statement in its record: straight is false when it is
// not in the straight-line part or an exit in a branch, loop or case after
// from (a root event: an exit before the object or server exists skips
// the whole program part, not the registration alone) precedes it, unless
// that exit ends the program wherever it does not return (goRec.ends: a
// run that ends there serves nothing); dead is true when an exit of the
// straight-line part precedes it (P3: it never runs). extra are further
// exits (cobra's Execute*).
func (r *goRec) placement(block int, pos, from contract.Span, extra []goExit) (straight, dead bool) {
	straight = r.straightBlock(block)
	check := func(x goExit) {
		// An exit counts when it ends before the statement starts (a
		// return evaluates its own operands first).
		if !goEndsBefore(x.span, pos) {
			return
		}
		switch {
		case r.straightBlock(x.block) && !x.may:
			dead = true
		case r.ends(x):
			// A run that ends there is no serving run: it makes no
			// later statement conditional (GG-70, GG-140..GG-147).
		case !goBefore(x.span, from):
			straight = false
		}
	}
	for _, x := range r.exits {
		check(x)
	}
	for _, x := range extra {
		check(x)
	}
	// No path of the body's flow graph reaches it (after a goto, a
	// return or exit in every branch, a loop nothing ends, ...): it
	// never runs (grammar rows GG-70..GG-97); nor does the right operand
	// of `false && ..` or `true || ..` (GG-116).
	if !dead && (r.flowDead(pos, extra) || r.neverBlock(block)) {
		dead = true
	}
	return straight, dead
}

// neverBlock reports a block inside the right operand of && or || whose
// left operand is the literal that decides the result (GG-116): nothing
// in it ever runs. None where true or false may be shadowed (boolShadow).
func (r *goRec) neverBlock(block int) bool {
	if r.boolShadow {
		return false
	}
	for b := block; b > 0 && b < len(r.f.Blocks); b = r.f.Blocks[b].Parent {
		if r.f.Blocks[b].Kind == facts.GoBlockNever {
			return true
		}
	}
	return false
}

// neverAt reports a position inside the right operand of && or || whose
// left operand is the literal that decides the result (by the spans of
// the record's GoBlockNever blocks): a function literal reduced with its
// statement (a binding's value) carries the statement's block, not the
// operand's (VF A5).
func (r *goRec) neverAt(pos contract.Span) bool {
	if r.boolShadow || len(r.f.BlockSpans) != len(r.f.Blocks) {
		return false
	}
	for i, b := range r.f.Blocks {
		if b.Kind == facts.GoBlockNever && goSpanWithin(pos, r.f.BlockSpans[i]) {
			return true
		}
	}
	return false
}

// goSpanWithin reports a span inside another (bounds included).
func goSpanWithin(inner, outer contract.Span) bool {
	starts := outer.StartLine < inner.StartLine || outer.StartLine == inner.StartLine && outer.StartColumn <= inner.StartColumn
	ends := inner.EndLine < outer.EndLine || inner.EndLine == outer.EndLine && inner.EndColumn <= outer.EndColumn
	return starts && ends
}

// goEndsBefore reports a span ending before another's start.
func goEndsBefore(a, b contract.Span) bool {
	return a.EndLine < b.StartLine || a.EndLine == b.StartLine && a.EndColumn <= b.StartColumn
}

// goBefore reports a span starting before another's start.
func goBefore(a, b contract.Span) bool {
	return a.StartLine < b.StartLine || a.StartLine == b.StartLine && a.StartColumn < b.StartColumn
}

// straightBlock reports a block that runs whenever the body runs.
func (r *goRec) straightBlock(block int) bool {
	if r.noOrder {
		return false
	}
	for b := block; ; {
		if b < 0 || b >= len(r.f.Blocks) {
			return false
		}
		switch r.f.Blocks[b].Kind {
		case facts.GoBlockBody:
			return true
		case facts.GoBlockPlain, facts.GoBlockIf, facts.GoBlockSwitch:
			b = r.f.Blocks[b].Parent
		default:
			return false
		}
	}
}

// binding finds the one binding of name in the record chain that proves a
// value: the innermost declaring record must declare it exactly once (a
// define, var or const with a value) and no record of the file assigns it
// in that record or a literal inside it. It returns the value paired
// with the name and the record and block it is written in.
func (p *goPass) binding(at goAt, name string) (*facts.GoExpr, goAt, int, bool) {
	owner := at.scope(name)
	if owner == nil {
		return nil, goAt{}, 0, false
	}
	f := owner.f
	if f.Receiver != nil && f.Receiver.Name == name {
		return nil, goAt{}, 0, false
	}
	for _, prm := range append(append([]facts.GoParam(nil), f.Params...), f.Results...) {
		if prm.Name == name {
			return nil, goAt{}, 0, false
		}
	}
	var found *facts.GoBinding
	index := 0
	for i := range f.Bindings {
		bnd := &f.Bindings[i]
		for j, n := range bnd.Names {
			if n != name {
				continue
			}
			if found != nil || bnd.Kind != facts.GoBindDefine && bnd.Kind != facts.GoBindVar && bnd.Kind != facts.GoBindConst {
				return nil, goAt{}, 0, false
			}
			found, index = bnd, j
		}
	}
	if found == nil || p.assignedIn(owner, name) {
		return nil, goAt{}, 0, false
	}
	switch {
	case len(found.Values) == len(found.Names):
		return &found.Values[index], owner.atPos(found.Block, found.Span), 0, true
	case len(found.Values) == 1:
		return &found.Values[0], owner.atPos(found.Block, found.Span), index, true
	}
	return nil, goAt{}, 0, false
}

// assignedIn reports a plain assignment to name in rec or in a literal
// nested in it that does not declare the name itself.
func (p *goPass) assignedIn(rec *goRec, name string) bool {
	for _, r := range p.records[rec.file] {
		inside := false
		for x := r; x != nil; x = x.parent {
			if x == rec {
				inside = true
				break
			}
			if x.declares[name] {
				break
			}
		}
		if !inside {
			continue
		}
		for _, bnd := range r.f.Bindings {
			if bnd.Kind == facts.GoBindAssign || bnd.Kind == facts.GoBindRangeAssign {
				for _, n := range bnd.Names {
					if n == name {
						return true
					}
				}
			}
		}
	}
	return false
}

// packageVar finds a package-level var of file's package declared once with
// a value and assigned in no captured record of the package.
func (p *goPass) packageVar(file, name string) (*facts.GoExpr, goAt, int, bool) {
	key := goOwnName{p.ownID(file), name}
	v, ok := p.varMemo[key]
	if !ok {
		v.value, v.at, v.index, v.ok = p.findPackageVar(file, name)
		p.varMemo[key] = v
	}
	return v.value, v.at, v.index, v.ok
}

func (p *goPass) findPackageVar(file, name string) (*facts.GoExpr, goAt, int, bool) {
	var found *facts.GoEntryVar
	var foundFile string
	index := 0
	for _, f := range p.ownFiles(file) {
		g := p.files[f].Go
		if g == nil || g.Entry == nil {
			continue
		}
		for i := range g.Entry.Vars {
			v := &g.Entry.Vars[i]
			for j, n := range v.Names {
				if n == name {
					if found != nil {
						return nil, goAt{}, 0, false
					}
					found, foundFile, index = v, f, j
				}
			}
		}
		for _, r := range p.records[f] {
			for _, bnd := range r.f.Bindings {
				if bnd.Kind != facts.GoBindAssign && bnd.Kind != facts.GoBindRangeAssign {
					continue
				}
				for _, n := range bnd.Names {
					if n == name && !(goAt{file: f, rec: r}).declared(name) {
						return nil, goAt{}, 0, false
					}
				}
			}
		}
	}
	if found == nil {
		return nil, goAt{}, 0, false
	}
	at := goAt{file: foundFile}
	switch {
	case len(found.Values) == len(found.Names):
		return &found.Values[index], at, 0, true
	case len(found.Values) == 1:
		return &found.Values[0], at, index, true
	}
	return nil, goAt{}, 0, false
}

// value resolves a name to the value it is bound to (a local, then a
// package-level var) with the result index of a multi-value call.
func (p *goPass) value(at goAt, name string) (*facts.GoExpr, goAt, int, bool) {
	if at.declared(name) {
		return p.binding(at, name)
	}
	return p.packageVar(at.file, name)
}

// stringOf resolves a string literal or a string constant of the own
// package or of a module package, or + of those.
func (p *goPass) stringOf(at goAt, e *facts.GoExpr, depth int) (string, bool) {
	if e == nil || depth > goMaxDepth {
		return "", false
	}
	switch e.Kind {
	case facts.GoString:
		return e.Value, true
	case facts.GoBinary:
		if e.Value != "+" {
			return "", false
		}
		l, ok := p.stringOf(at, e.Left, depth+1)
		if !ok {
			return "", false
		}
		r, ok := p.stringOf(at, e.Right, depth+1)
		return l + r, ok
	case facts.GoIdentifier:
		if at.declared(e.Name) {
			v, vat, idx, ok := p.binding(at, e.Name)
			if !ok || idx != 0 {
				return "", false
			}
			return p.stringOf(vat, v, depth+1)
		}
		return p.constOf(p.ownFiles(at.file), e.Name, depth)
	case facts.GoSelector:
		if imp, ok := p.pkg(at, e.Object); ok && imp.files != nil {
			return p.constOf(imp.files, e.Name, depth)
		}
	}
	return "", false
}

// constOf resolves a package-level string constant declared once in files.
func (p *goPass) constOf(files []string, name string, depth int) (string, bool) {
	var found *facts.GoConst
	var file string
	for _, f := range files {
		g := p.files[f].Go
		if g == nil {
			continue
		}
		for i := range g.Consts {
			if g.Consts[i].Name == name {
				if found != nil {
					return "", false
				}
				found, file = &g.Consts[i], f
			}
		}
	}
	if found == nil {
		return "", false
	}
	return p.stringOf(goAt{file: file}, &found.Value, depth+1)
}

// funcDecl resolves a call's callee to a function declaration record: f
// of the own package (not shadowed) or pkg.F of a module package.
func (p *goPass) funcDecl(at goAt, c *facts.GoExpr) *goRec {
	return p.declOf(at, c, false)
}

// exitDecl is funcDecl that also returns a record of a file captured for
// its callee syntax only (GoEntry.Lite): for the rules that follow a
// call into its callee to see whether it may exit or block, or reaches
// further calls (grammar row GG-149), never for the closed world.
func (p *goPass) exitDecl(at goAt, c *facts.GoExpr) *goRec {
	return p.declOf(at, c, true)
}

func (p *goPass) declOf(at goAt, c *facts.GoExpr, lite bool) *goRec {
	all := p.declsOf(at, c)
	if len(all) != 1 {
		return nil
	}
	if all[0].lite && !lite {
		return nil
	}
	return all[0]
}

// declsOf lists every declaration a call's callee may name: one per file
// that declares it. Several are in files different builds select (a build
// constraint, a file name suffix, cgo): a rule that needs the one callee
// (declOf) reads none of them, the run analysis follows all (VF A2).
func (p *goPass) declsOf(at goAt, c *facts.GoExpr) []*goRec {
	if c == nil {
		return nil
	}
	var files []string
	var name string
	switch c.Kind {
	case facts.GoIdentifier:
		if at.declared(c.Name) {
			return nil
		}
		files, name = p.ownFiles(at.file), c.Name
	case facts.GoSelector:
		if imp, ok := p.pkg(at, c.Object); ok && imp.files != nil {
			files, name = imp.files, c.Name
		} else if t, ok := p.typeOf(at, c.Object, 0); ok && t.lib == "" {
			// x.M() with x's type stated by the syntax.
			files, name = t.files, t.name+"."+c.Name
		}
	}
	if name == "" {
		return nil
	}
	var found []*goRec
	for _, f := range files {
		if r := p.decls[f][name]; r != nil {
			found = append(found, r)
		}
	}
	return found
}

// shadowedBelow reports a name redeclared in the chain between at's record
// and the declaration d.
func (p *goPass) shadowedBelow(at goAt, d *goRec, name string) bool {
	for r := at.rec; r != nil && r != d; r = r.parent {
		if r.declares[name] {
			return true
		}
	}
	for _, bnd := range d.f.Bindings {
		for _, n := range bnd.Names {
			if n == name {
				return true
			}
		}
	}
	return false
}

// owner returns the identity and qualified name of the function or method
// node of a declaration record ("" at file level).
func (p *goPass) owner(r *goRec) (string, string) {
	if r == nil {
		return "", ""
	}
	d := r.decl
	for _, n := range p.files[d.file].Nodes {
		if (n.Kind == "function" || n.Kind == "method") && n.Span != nil && *n.Span == d.f.Span {
			return n.Identity, n.QualifiedName
		}
	}
	return "", ""
}

// callable returns the identity of the one function or method node named
// qualified in files.
func (p *goPass) callable(files []string, qualified, kind string) string {
	identity := ""
	for _, f := range files {
		for _, n := range p.files[f].Nodes {
			if n.Kind == kind && n.QualifiedName == qualified {
				if identity != "" {
					return ""
				}
				identity = n.Identity
			}
		}
	}
	return identity
}

// goType is a named type: its name and its package's files.
type goType struct {
	name  string
	files []string
	// lib is the library import path for a library type.
	lib string
}

// namedType resolves a type expression T, *T, pkg.T or *pkg.T.
func (p *goPass) namedType(at goAt, t *facts.GoExpr) (goType, bool) {
	if t == nil {
		return goType{}, false
	}
	if t.Kind == facts.GoPointer {
		t = t.Object
	}
	if t == nil {
		return goType{}, false
	}
	if t.Kind == facts.GoIndex && t.Object != nil {
		t = t.Object
	}
	switch t.Kind {
	case facts.GoIdentifier:
		if p.localTypeName(at, t.Name) {
			// A type parameter or a type of the function hides the
			// package's type of that name (T147).
			return goType{}, false
		}
		return goType{name: t.Name, files: p.ownFiles(at.file)}, true
	case facts.GoSelector:
		if imp, ok := p.pkg(at, t.Object); ok {
			if imp.files != nil {
				return goType{name: t.Name, files: imp.files}, true
			}
			return goType{name: t.Name, lib: imp.path}, true
		}
	}
	return goType{}, false
}

// typeOf states the type of a value from the syntax: the receiver, a
// parameter or var of a declared type, a local bound to T{..}, &T{..},
// new(T) or a call whose single declared result is a named type, a field
// of a struct of a stated type.
func (p *goPass) typeOf(at goAt, e *facts.GoExpr, depth int) (goType, bool) {
	if e == nil || depth > goMaxDepth {
		return goType{}, false
	}
	switch e.Kind {
	case facts.GoIdentifier:
		if r := at.scope(e.Name); r != nil {
			f := r.f
			if f.Receiver != nil && f.Receiver.Name == e.Name {
				if p.shadowedBelow(at, r, e.Name) {
					return goType{}, false
				}
				return p.namedType(r.at(0), &f.Receiver.Type)
			}
			for _, prm := range f.Params {
				if prm.Name == e.Name && !prm.Variadic {
					return p.namedType(r.at(0), &prm.Type)
				}
			}
			for _, bnd := range f.Bindings {
				for _, n := range bnd.Names {
					if n == e.Name && bnd.Kind == facts.GoBindVar && bnd.Type != nil {
						return p.namedType(r.at(bnd.Block), bnd.Type)
					}
				}
			}
		}
		v, vat, idx, ok := p.value(at, e.Name)
		if !ok || idx != 0 {
			if !at.declared(e.Name) {
				return p.packageVarType(at.file, e.Name)
			}
			return goType{}, false
		}
		return p.typeOfValue(vat, v, depth+1)
	case facts.GoSelector:
		owner, ok := p.typeOf(at, e.Object, depth+1)
		if !ok || owner.lib != "" {
			return goType{}, false
		}
		return p.fieldType(owner, e.Name)
	}
	return goType{}, false
}

// typeOfValue states the type a value expression creates.
func (p *goPass) typeOfValue(at goAt, v *facts.GoExpr, depth int) (goType, bool) {
	if v == nil {
		return goType{}, false
	}
	switch v.Kind {
	case facts.GoUnary:
		if v.Value == "&" && v.Object != nil && v.Object.Kind == facts.GoComposite {
			return p.namedType(at, v.Object.Type)
		}
	case facts.GoComposite:
		return p.namedType(at, v.Type)
	case facts.GoCall:
		c := callee(*v)
		if c != nil && c.Kind == facts.GoIdentifier && c.Name == "new" && len(v.Args) == 1 && p.builtin(at, "new") {
			return p.namedType(at, &v.Args[0])
		}
		return p.resultType(at, c)
	case facts.GoIdentifier, facts.GoSelector:
		return p.typeOf(at, v, depth+1)
	}
	return goType{}, false
}

// resultType states the single declared named result of a called function
// (GoFacts.Signatures of the own or a module package).
func (p *goPass) resultType(at goAt, c *facts.GoExpr) (goType, bool) {
	if c == nil {
		return goType{}, false
	}
	var files []string
	var name string
	switch c.Kind {
	case facts.GoIdentifier:
		if at.declared(c.Name) {
			return goType{}, false
		}
		files, name = p.ownFiles(at.file), c.Name
	case facts.GoSelector:
		imp, ok := p.pkg(at, c.Object)
		if !ok || imp.files == nil {
			return goType{}, false
		}
		files, name = imp.files, c.Name
	default:
		return goType{}, false
	}
	var found *facts.GoSignature
	var file string
	for _, f := range files {
		g := p.files[f].Go
		if g == nil {
			continue
		}
		for i := range g.Signatures {
			if g.Signatures[i].Name == name {
				if found != nil {
					return goType{}, false
				}
				found, file = &g.Signatures[i], f
			}
		}
	}
	if found == nil {
		return goType{}, false
	}
	return p.namedType(goAt{file: file}, &found.Result)
}

// packageVarType states a package-level var's declared type.
func (p *goPass) packageVarType(file, name string) (goType, bool) {
	key := goOwnName{p.ownID(file), name}
	v, ok := p.varTypeMemo[key]
	if !ok {
		v.t, v.ok = p.findPackageVarType(file, name)
		p.varTypeMemo[key] = v
	}
	return v.t, v.ok
}

func (p *goPass) findPackageVarType(file, name string) (goType, bool) {
	var found *facts.GoExpr
	foundFile := ""
	for _, f := range p.ownFiles(file) {
		g := p.files[f].Go
		if g == nil || g.Entry == nil {
			continue
		}
		for _, v := range g.Entry.Vars {
			for _, n := range v.Names {
				if n != name {
					continue
				}
				if found != nil || v.Type == nil {
					// Declared in several files different builds select
					// (VF A2), or without a stated type.
					return goType{}, false
				}
				found, foundFile = v.Type, f
			}
		}
	}
	if found == nil {
		return goType{}, false
	}
	return p.namedType(goAt{file: foundFile}, found)
}

// fieldType states the declared type of a named field of a struct type
// the builds declare once (typeDecls; VF A2).
func (p *goPass) fieldType(t goType, field string) (goType, bool) {
	cands := p.typeDecls(t)
	if len(cands) != 1 || cands[0].s == nil {
		return goType{}, false
	}
	for _, fl := range cands[0].s.Fields {
		for _, n := range fl.Names {
			if n == field {
				if goNamesType(&fl.Type, goNameSet(cands[0].s.TypeParams), 0) {
					return goType{}, false
				}
				return p.namedType(goAt{file: cands[0].file}, &fl.Type)
			}
		}
	}
	return goType{}, false
}

// handler resolves a handler value (the shared proof rules): a function of
// the own or a module package, or a method value of a stated type.
func (p *goPass) handler(at goAt, h *facts.GoExpr, row string) Handler {
	if h == nil {
		return Handler{Kind: HandlerUnproven}
	}
	switch h.Kind {
	case facts.GoFuncLit:
		return Handler{Kind: HandlerInline}
	case facts.GoIdentifier:
		if !at.declared(h.Name) {
			if id := p.callable(p.ownFiles(at.file), h.Name, "function"); id != "" {
				p.b.Tag(row)
				return Handler{Kind: HandlerFunction, Identity: id}
			}
		}
	case facts.GoSelector:
		if imp, ok := p.pkg(at, h.Object); ok {
			if imp.files != nil {
				if id := p.callable(imp.files, h.Name, "function"); id != "" {
					p.b.Tag(row)
					return Handler{Kind: HandlerFunction, Identity: id}
				}
			}
			break
		}
		if t, ok := p.typeOf(at, h.Object, 0); ok && t.lib == "" {
			if id := p.callable(t.files, t.name+"."+h.Name, "method"); id != "" {
				p.b.Tag(row)
				return Handler{Kind: HandlerFunction, Identity: id}
			}
		}
	}
	return Handler{Kind: HandlerUnproven}
}

// moduleOf names the Go module a file belongs to.
func (p *goPass) moduleOf(file string) string {
	base, _ := golang.ModuleAt(file, p.modules)
	return base
}

// test reports a _test.go file.
func goTest(file string) bool { return strings.HasSuffix(file, "_test.go") }

// goBaseType is the type name of a receiver type T, *T or T[P].
func goBaseType(t facts.GoExpr) string {
	if t.Kind == facts.GoPointer && t.Object != nil {
		t = *t.Object
	}
	if t.Kind == facts.GoIndex && t.Object != nil {
		t = *t.Object
	}
	if t.Kind == facts.GoIdentifier {
		return t.Name
	}
	return ""
}

// site returns a composite literal's span and hash.
func (p *goPass) site(file string, e *facts.GoExpr) (facts.GoEntrySite, bool) {
	if e == nil || e.Site == 0 {
		return facts.GoEntrySite{}, false
	}
	sites := p.files[file].Go.Entry.Sites
	if e.Site > len(sites) {
		return facts.GoEntrySite{}, false
	}
	return sites[e.Site-1], true
}

// element returns a composite literal's keyed element value.
func element(c *facts.GoExpr, key string) (*facts.GoExpr, bool) {
	if c == nil {
		return nil, false
	}
	for i := range c.Elements {
		el := &c.Elements[i]
		if el.Key != nil && el.Key.Kind == facts.GoIdentifier && el.Key.Name == key {
			return &el.Value, true
		}
	}
	return nil, false
}

// composite strips & from a composite literal.
func composite(e *facts.GoExpr) *facts.GoExpr {
	if e != nil && e.Kind == facts.GoUnary && e.Value == "&" {
		e = e.Object
	}
	if e != nil && e.Kind == facts.GoComposite {
		return e
	}
	return nil
}

// kindExits are a record's further exits for kind: its root events
// (cobra's Execute*, an MCP server's serving calls: what follows does not
// run before the program ends) and its calls of module functions that
// reach an exit or a root event (A6, A7): an exit when the callee's
// straight-line part holds one, an exit on some paths (may) otherwise.
func (p *goPass) kindExits(kind string, r *goRec) []goExit {
	key := p.mode(kind) + "\x00" + r.file + "#" + strconv.Itoa(r.index)
	if out, ok := p.kindExitMemo[key]; ok {
		return out
	}
	out := append([]goExit(nil), p.events(kind, r)...)
	for _, x := range r.mays {
		if !p.noMays && (!x.ext || !p.ea5) {
			out = append(out, x)
		}
	}
	for _, c := range r.f.Calls {
		d := p.exitDecl(r.atPos(c.Block, c.Span), callee(c.Call))
		if d == nil {
			continue
		}
		always, may := p.exitsOf(kind, d)
		if always || may {
			x := goExit{block: c.Block, span: c.Span, may: !always}
			if r.asyncBlock(c.Block) == "" && p.endsOnly(kind, d, r.recoverFree, map[*goRec]bool{}) {
				x.ending = goEndsAlways
			}
			out = append(out, x)
		}
	}
	for _, l := range r.atOnce {
		if always, may := p.exitsOf(kind, l.lit); always || may {
			x := goExit{block: l.block, span: l.span, may: !always}
			if p.endsOnly(kind, l.lit, r.recoverFree, map[*goRec]bool{}) {
				x.ending = goEndsAlways
			}
			out = append(out, x)
		}
	}
	p.kindExitMemo[key] = out
	return out
}

// endsOnly reports a module function every exit of which, other than a
// return, ends the program (goRec.ends): os.Exit anywhere, and a panic,
// log.Fatal* or cobra.CheckErr when no deferred call on the way can
// recover (free: the caller is recoverFree, and no function on the way
// defers a call), transitively through the module functions it calls; no
// root event, no wait or block, no call that may go on elsewhere. A call
// of it ends the program wherever it does not return (grammar row
// GG-149).
func (p *goPass) endsOnly(kind string, d *goRec, free bool, visiting map[*goRec]bool) bool {
	if visiting[d] || len(p.events(kind, d)) > 0 {
		return false
	}
	visiting[d] = true
	defer delete(visiting, d)
	for _, b := range d.f.Blocks {
		if b.Kind == facts.GoBlockDefer {
			free = false
		}
	}
	ends := func(x goExit) bool {
		return x.ending == goEndsAlways || x.ending == goEndsUnrecovered && free
	}
	for _, x := range d.terms {
		if !ends(x) {
			return false
		}
	}
	for _, x := range d.mays {
		if p.noMays || x.ext && p.ea5 {
			// Taken to return in this mode (exitsOf).
			continue
		}
		if !ends(x) {
			return false
		}
	}
	for _, c := range d.f.Calls {
		f := p.exitDecl(d.atPos(c.Block, c.Span), callee(c.Call))
		if f == nil || f == d {
			continue
		}
		if always, may := p.exitsOf(kind, f); !always && !may {
			continue
		}
		if d.asyncBlock(c.Block) != "" || !p.endsOnly(kind, f, free, visiting) {
			return false
		}
	}
	for _, l := range d.atOnce {
		if always, may := p.exitsOf(kind, l.lit); (always || may) && !p.endsOnly(kind, l.lit, free, visiting) {
			return false
		}
	}
	return true
}

// eventCallers makes a function a root function of kind when its
// straight-line part calls a module function that always reaches a root
// event (A6: run() executing the root makes main's registrations before
// it run on every run), with the call as the root event's position.
func (p *goPass) eventCallers(kind string) {
	for changed := true; changed; {
		changed = false
		for _, file := range p.order {
			if goTest(file) {
				continue
			}
			for _, r := range p.records[file] {
				if r != r.decl || r.constrained {
					continue
				}
				if _, ok := p.rootFuncs[kind][r]; ok {
					continue
				}
				for _, c := range r.f.Calls {
					d := p.exitDecl(r.atPos(c.Block, c.Span), callee(c.Call))
					if d == nil || d == r || !r.straightBlock(c.Block) {
						continue
					}
					if _, ok := p.rootFuncs[kind][d]; ok && p.eventAlways(kind, d) {
						p.addRootFunc(kind, r, c.Span)
						changed = true
						break
					}
				}
			}
		}
	}
}

// eventAlways reports a declaration whose straight-line part holds a root
// event of kind, directly or through calls.
func (p *goPass) eventAlways(kind string, d *goRec) bool {
	for _, x := range p.events(kind, d) {
		if d.straightBlock(x.block) {
			return true
		}
	}
	for _, c := range d.f.Calls {
		f := p.exitDecl(d.atPos(c.Block, c.Span), callee(c.Call))
		if f != nil && f != d && d.straightBlock(c.Block) {
			if _, ok := p.rootFuncs[kind][f]; ok && p.eventAlways(kind, f) {
				return true
			}
		}
	}
	return false
}

// events are the root events of kind in a record.
func (p *goPass) events(kind string, r *goRec) []goExit {
	if kind == "cobra" {
		return p.executes[r]
	}
	return p.mcpEvents[r]
}

// exitsOf reports whether a declaration always exits (an exit of the
// program or a root event of kind in its straight-line part, directly or
// through a call) and whether it may (anywhere), transitively; a cycle
// counts as no exit.
func (p *goPass) exitsOf(kind string, d *goRec) (always, may bool) {
	key := p.mode(kind) + "\x00" + d.file + "#" + strconv.Itoa(d.index)
	if v, ok := p.exitMemo[key]; ok {
		return v[0], v[1]
	}
	p.exitMemo[key] = [2]bool{}
	note := func(x goExit, a bool) {
		if d.straightBlock(x.block) && a {
			always = true
		}
		may = true
	}
	for _, x := range d.terms {
		note(x, true)
	}
	for _, x := range d.mays {
		if !p.noMays && (!x.ext || !p.ea5) {
			note(x, false)
		}
	}
	for _, x := range p.events(kind, d) {
		note(x, true)
	}
	for _, c := range d.f.Calls {
		f := p.exitDecl(d.atPos(c.Block, c.Span), callee(c.Call))
		if f == nil || f == d {
			continue
		}
		a, m := p.exitsOf(kind, f)
		if a || m {
			note(goExit{block: c.Block, span: c.Span}, a)
		}
	}
	for _, l := range d.atOnce {
		if a, m := p.exitsOf(kind, l.lit); a || m {
			note(goExit{block: l.block, span: l.span}, a)
		}
	}
	p.exitMemo[key] = [2]bool{always, may}
	return always, may
}

// unconditional reports a registration of kind that runs on every run of
// the program: in the straight-line part of a root function or of a
// declaration called straight-line from one, transitively, not in a
// build-constrained file (P3).
func (p *goPass) unconditional(kind string, at goAt) bool {
	if at.rec == nil {
		return true
	}
	if p.initOrder(kind, at.rec) != goOrderNone {
		// An init function's root event ran before it (A3).
		return false
	}
	from, ok := p.reachable(kind)[at.rec]
	if !ok || at.rec != at.rec.decl {
		return false
	}
	straight, dead := at.rec.placement(at.block, at.pos, from, p.kindExits(kind, at.rec))
	return straight && !dead
}

// live reports a registration of kind that may run before the program's
// root event: not after an exit of its function's straight-line part
// (dead code), not after cobra's Execute*, and not in a declaration called
// only from such places (P3: such a registration is not claimed).
func (p *goPass) live(kind string, at goAt) bool {
	if at.rec == nil {
		return true
	}
	// No run executes it (A6), or it runs only after an init function's
	// root event and no later root event may serve it (A3).
	if !p.mayRun(at.rec) || p.initOrder(kind, at.rec) == goOrderDead {
		return false
	}
	// A deferred registration (or one in a deferred function literal) of
	// a function whose straight-line part holds a root event runs when
	// that function returns, after the event (VF A7).
	if p.deferredAfterEvent(kind, at.rec, at.block) {
		return false
	}
	p.reachable(kind)
	if p.late[p.mode(kind)][at.rec.decl] {
		return false
	}
	_, dead := at.rec.placement(at.block, at.pos, contract.Span{}, p.kindExits(kind, at.rec))
	// A function literal written where its record's flow never goes
	// does not run.
	return !dead && !at.rec.literalDead(func(r *goRec) []goExit { return p.kindExits(kind, r) })
}

// deferredAfterEvent reports a statement inside a defer statement of a
// function whose straight-line part holds a root event of kind, directly
// or through a helper (eventAlways): the deferred call runs when that
// function returns, after the event, so the event never serves what it
// registers (proof rule "A registration no run makes"; VF A7). A function
// literal called where it is written, or itself deferred, passes the
// question to its enclosing record; one started by a go statement or
// handed on does not.
func (p *goPass) deferredAfterEvent(kind string, r *goRec, block int) bool {
	for x, b := r, block; x != nil; b, x = x.f.Block, x.parent {
		switch x.asyncBlock(b) {
		case facts.GoBlockDefer:
			if p.eventAlways(kind, x) {
				return true
			}
		case facts.GoBlockGo:
			return false
		}
		if x.parent == nil || !x.calledAtOnce() && x.parent.asyncBlock(x.f.Block) != facts.GoBlockDefer {
			return false
		}
	}
	return false
}

// reachable computes the root functions of kind and the declarations
// called straight-line from them; declarations called only after an exit
// of the straight-line part go to p.late. A record of a build-constrained
// file is no root and reaches nothing (P3).
func (p *goPass) reachable(kind string) map[*goRec]contract.Span {
	if r, ok := p.reach[p.mode(kind)]; ok {
		return r
	}
	out := map[*goRec]contract.Span{}
	var work []*goRec
	var roots []*goRec
	for r := range p.rootFuncs[kind] {
		if !r.constrained {
			roots = append(roots, r)
		}
	}
	sort.Slice(roots, func(i, j int) bool {
		if roots[i].file != roots[j].file {
			return roots[i].file < roots[j].file
		}
		return roots[i].index < roots[j].index
	})
	for _, r := range roots {
		out[r] = p.rootFuncs[kind][r]
		work = append(work, r)
	}
	for _, file := range p.order {
		for _, r := range p.records[file] {
			if !r.constrained && r.f.Parent == 0 && r.f.Receiver == nil && (r.f.Name == "init" || r.f.Name == "main" && p.files[file].Package == "main") {
				if _, root := out[r]; root {
					// main holding the root event: only exits after it
					// count (its run ends before serving otherwise).
					continue
				}
				out[r] = contract.Span{}
				work = append(work, r)
			}
		}
	}
	// A helper is reached from the whole-body position: every early
	// return in it counts.
	late := map[*goRec]bool{}
	for len(work) > 0 {
		r := work[0]
		work = work[1:]
		// A deferred call runs when the function returns, after a root
		// event its straight-line part holds: what it registers is never
		// served by that event (T104 review RG, A6 class).
		eventFirst := p.eventAlways(kind, r)
		for _, c := range r.f.Calls {
			if eventFirst && r.asyncBlock(c.Block) == facts.GoBlockDefer {
				if d := p.exitDecl(r.atPos(c.Block, c.Span), callee(c.Call)); d != nil {
					late[d] = true
				}
				continue
			}
			straight, dead := r.placement(c.Block, c.Span, out[r], p.kindExits(kind, r))
			if dead {
				if d := p.exitDecl(r.atPos(c.Block, c.Span), callee(c.Call)); d != nil {
					late[d] = true
				}
				continue
			}
			if !straight {
				continue
			}
			d := p.exitDecl(r.atPos(c.Block, c.Span), callee(c.Call))
			if d == nil || d.constrained {
				continue
			}
			if from, seen := out[d]; !seen || from != (contract.Span{}) {
				out[d] = contract.Span{}
				work = append(work, d)
			}
		}
	}
	for d := range late {
		if _, reached := out[d]; reached {
			delete(late, d)
		}
	}
	p.reach[p.mode(kind)] = out
	p.late[p.mode(kind)] = late
	return out
}

// mode is the memo key of a kind in the current placement mode (the fact
// tier, or EA-5 for the inferred tier).
func (p *goPass) mode(kind string) string {
	switch {
	case p.noMays:
		return kind + "\x00runs"
	case p.ea5:
		return kind + "\x00EA-5"
	}
	return kind
}

// underNoMays runs f with the exits on some paths that are no return
// ignored (goPass.noMays) and restores the mode.
func (p *goPass) underNoMays(f func()) {
	saved := p.noMays
	p.noMays = true
	defer func() { p.noMays = saved }()
	f()
}

// underEA5 runs f in the inferred tier's placement mode (GG-150: calls of
// code outside the repository return) and restores the fact mode.
func (p *goPass) underEA5(f func()) {
	saved := p.ea5
	p.ea5 = true
	defer func() { p.ea5 = saved }()
	f()
}

// addRootFunc records a root function of kind with its root event's
// position (the earliest event counts when there are several).
func (p *goPass) addRootFunc(kind string, r *goRec, event contract.Span) {
	if r == nil {
		return
	}
	if r != r.decl {
		event = contract.Span{}
	}
	if p.rootFuncs[kind] == nil {
		p.rootFuncs[kind] = map[*goRec]contract.Span{}
	}
	if old, ok := p.rootFuncs[kind][r.decl]; ok && goBefore(old, event) {
		return
	}
	p.rootFuncs[kind][r.decl] = event
}

// ---------------------------------------------------------------- cobra

// goObj is one cobra command object: an ECB-K1 literal, or the object one
// factory call makes (P2: a call's result is a new object per call; base
// is the factory's literal object, whose children, stores and removals
// made inside the factory every call's object shares).
type goObj struct {
	key  string
	file string
	lit  *facts.GoExpr
	at   goAt
	site facts.GoEntrySite
	// base is the factory literal of a call's object; made is where the
	// call is evaluated.
	base *goObj
	made goAt
	// name is "" when not proven (ECB-K1 refusal).
	name                string
	aliases             []string
	hidden, deprecated  bool
	unknown             map[string]bool
	runField, runEField *facts.GoExpr
	stores              []goStore
	completionDisabled  int // 0 no, 1 yes, -1 unknown
	setHelp             bool
	removes             bool
	children            []goChild
	isChild             bool
	// holders are the variable keys of the names bound to the object
	// (P1': each must be closed); escape memoizes the check (0 not yet,
	// 1 closed, -1 escaped).
	holders map[string]bool
	escape  int
	// group is the literal GroupID ("" none); groupUnknown marks a
	// non-literal or stored one (P5). groups are the IDs of the literal
	// groups AddGroup adds in the creating function, groupsUnread marks
	// any other AddGroup.
	group        string
	groupUnknown bool
	groups       []string
	groupsUnread bool
	// fixedArgs marks SetArgs on the object: as a root it runs a fixed
	// argument list, not the program's.
	fixedArgs bool
	// escapedAt says where and how the rows lose the object, when known.
	escapedAt string
}

type goStore struct {
	field string
	value *facts.GoExpr
	at    goAt
	// obj is the object the store is written on (a call's object or its
	// factory's literal).
	obj *goObj
}

type goChild struct {
	obj         *goObj // nil: not proven
	at          goAt
	span        contract.Span
	conditional bool
	// dead marks a registration that does not run before the program's
	// root event (P3: not claimed).
	dead bool
	self bool
	// condEA5 is conditional in the inferred tier's reading of EA-5
	// (calls of code outside the repository return, GG-150); mayNotRun is
	// conditional when calls that exit or block are taken to return
	// (goPass.noMays): a registration that runs on every serving run
	// has mayNotRun false.
	condEA5, mayNotRun bool
}

// created returns where an object comes into being: a literal's site, a
// factory call's evaluation.
func (o *goObj) created() (goAt, contract.Span) {
	if o.base != nil {
		return o.made, o.made.pos
	}
	return o.at, o.site.Span
}

// lineage is the object and, for a call's object, its factory literal
// first (what the factory did happens before what the caller does).
func (o *goObj) lineage() []*goObj {
	if o.base != nil {
		return []*goObj{o.base, o}
	}
	return []*goObj{o}
}

// escaped reports an object some name of which has an occurrence the
// audit does not list (P1'), or a call's object whose factory literal
// escapes: no claim is made for it.
func (p *goPass) escaped(o *goObj) bool {
	if o.base != nil && p.escaped(o.base) {
		return true
	}
	if o.escape != 0 {
		return o.escape < 0
	}
	o.escape = 1
	for _, key := range slices.Sorted(maps.Keys(o.holders)) {
		if !p.closed("cobra", key, p.cobraOcc) {
			o.escape = -1
			o.escapedAt = p.openPlace(key)
			break
		}
	}
	return o.escape < 0
}

func (o *goObj) allChildren() []goChild {
	var out []goChild
	for _, x := range o.lineage() {
		out = append(out, x.children...)
	}
	return out
}

// allStoresOrNil is allStores of a possibly nil object.
func (o *goObj) allStoresOrNil() []goStore {
	if o == nil {
		return nil
	}
	return o.allStores()
}

func (o *goObj) allStores() []goStore {
	var out []goStore
	for _, x := range o.lineage() {
		out = append(out, x.stores...)
	}
	return out
}

func (o *goObj) removed() bool {
	for _, x := range o.lineage() {
		if x.removes {
			return true
		}
	}
	return false
}

func (o *goObj) helpSet() bool {
	for _, x := range o.lineage() {
		if x.setHelp {
			return true
		}
	}
	return false
}

func (o *goObj) completion() int {
	v := 0
	for _, x := range o.lineage() {
		switch {
		case x.completionDisabled < 0:
			return -1
		case x.completionDisabled > 0:
			v = 1
		}
	}
	return v
}

// cobraLiteral returns the object of an ECB-K1 literal.
func (p *goPass) cobraLiteral(at goAt, e *facts.GoExpr) *goObj {
	c := composite(e)
	if c == nil || !p.isLib(at, c.Type, goCobra, "Command") {
		return nil
	}
	s, ok := p.site(at.file, c)
	if !ok {
		return nil
	}
	key := fmt.Sprintf("%s#%d", at.file, c.Site)
	if o := p.objects[key]; o != nil {
		return o
	}
	o := &goObj{key: key, file: at.file, lit: c, at: at, site: s, unknown: map[string]bool{}, holders: map[string]bool{}}
	if g, ok := element(c, "GroupID"); ok {
		if g.Kind == facts.GoString {
			o.group = g.Value
		} else {
			o.groupUnknown = true
		}
	}
	if use, ok := element(c, goFieldUse); ok && use.Kind == facts.GoString {
		name := use.Value
		if i := strings.Index(name, " "); i >= 0 {
			name = name[:i]
		}
		o.name = name
	}
	if v, ok := element(c, "Aliases"); ok {
		if lit := composite(v); lit != nil && lit.Type != nil && lit.Type.Kind == facts.GoSlice && lit.Type.Object != nil && lit.Type.Object.Kind == facts.GoIdentifier && lit.Type.Object.Name == "string" && p.universe(at, "string") {
			for _, el := range lit.Elements {
				if el.Key != nil || el.Value.Kind != facts.GoString {
					o.unknown["aliases"] = true
					o.aliases = nil
					break
				}
				o.aliases = append(o.aliases, el.Value.Value)
			}
		} else if !p.isNil(at, v) {
			o.unknown["aliases"] = true
		}
	}
	if v, ok := element(c, "Hidden"); ok {
		if b, ok := p.boolOf(at, v); ok {
			o.hidden = b
		} else {
			o.unknown["hidden"] = true
		}
	}
	if v, ok := element(c, "Deprecated"); ok {
		if v.Kind == facts.GoString {
			o.deprecated = v.Value != ""
		} else {
			o.unknown["deprecated"] = true
		}
	}
	if v, ok := element(c, goFieldRunE); ok && !p.isNil(at, v) {
		o.runEField = v
	}
	if v, ok := element(c, goFieldRun); ok && !p.isNil(at, v) {
		o.runField = v
	}
	if v, ok := element(c, "CompletionOptions"); ok {
		o.completionDisabled = -1
		if opts := composite(v); opts != nil && p.isLib(at, opts.Type, goCobra, "CompletionOptions") {
			o.completionDisabled = 0
			if d, ok := element(opts, "DisableDefaultCmd"); ok {
				if b, ok := p.boolOf(at, d); ok {
					if b {
						o.completionDisabled = 1
					}
				} else {
					o.completionDisabled = -1
				}
			}
		}
	}
	p.objects[key] = o
	return o
}

// command evaluates a value to a command object (ECB-K1, ECB-K2 and the
// shared value rules).
func (p *goPass) command(at goAt, e *facts.GoExpr, depth int) *goObj {
	if e == nil || depth > goMaxDepth {
		return nil
	}
	if o := p.cobraLiteral(at, e); o != nil {
		return o
	}
	switch e.Kind {
	case facts.GoIdentifier:
		v, vat, idx, ok := p.value(at, e.Name)
		if !ok {
			return nil
		}
		if idx > 0 {
			return nil
		}
		o := p.command(vat, v, depth+1)
		if o != nil {
			// The name holds the object: its occurrences must be closed
			// (P1').
			o.holders[p.declaringKey(at, e.Name)] = true
		}
		return o
	case facts.GoCall:
		d := p.funcDecl(at, callee(*e))
		if d == nil || d.f.Receiver != nil && callee(*e).Kind != facts.GoSelector {
			return nil
		}
		base := p.factory(d, depth+1)
		if base == nil {
			return nil
		}
		return p.instance(base, at, e)
	}
	return nil
}

// instance returns the object of one factory call expression (P2): a copy
// of the factory literal's fields with its own children, stores and
// removals.
func (p *goPass) instance(base *goObj, at goAt, e *facts.GoExpr) *goObj {
	if o := p.instances[e]; o != nil {
		return o
	}
	o := &goObj{key: fmt.Sprintf("%s@%s:%d:%d#%d", base.key, at.file, at.pos.StartLine, at.pos.StartColumn, len(p.instanceOrder)), file: base.file, lit: base.lit, at: base.at, site: base.site,
		base: base, made: at, name: base.name, aliases: base.aliases, hidden: base.hidden, deprecated: base.deprecated, unknown: base.unknown,
		runField: base.runField, runEField: base.runEField, holders: map[string]bool{}, group: base.group, groupUnknown: base.groupUnknown}
	p.instances[e] = o
	p.instanceOrder = append(p.instanceOrder, o)
	return o
}

// factory applies ECB-K2 to a declaration.
func (p *goPass) factory(d *goRec, depth int) *goObj {
	if o, ok := p.factories[d]; ok {
		return o
	}
	if p.visiting[d] || depth > goMaxDepth {
		return nil
	}
	p.visiting[d] = true
	defer delete(p.visiting, d)
	var o *goObj
	ok := len(d.f.Results) > 0
	if ok {
		r := d.f.Results[0].Type
		ok = r.Kind == facts.GoPointer && p.isLib(d.at(0), r.Object, goCobra, "Command")
	}
	if ok {
		direct := 0
		for _, ret := range d.f.Returns {
			if len(ret.Values) != len(d.f.Results) {
				ok = false
				break
			}
			v := &ret.Values[0]
			if p.isNil(d.at(ret.Block), v) {
				continue
			}
			var x *goObj
			if lit := p.cobraLiteral(d.at(ret.Block), v); lit != nil {
				x = lit
				direct++
			} else if v.Kind == facts.GoIdentifier && d.declares[v.Name] {
				val, vat, idx, bound := p.binding(d.at(ret.Block), v.Name)
				if bound && idx == 0 {
					x = p.cobraLiteral(vat, val)
					if x != nil {
						x.holders[p.declaringKey(d.at(ret.Block), v.Name)] = true
					}
				}
			}
			if x == nil || o != nil && o != x {
				ok = false
				break
			}
			o = x
		}
		if direct > 0 && len(d.f.Returns) != 1 {
			ok = false
		}
	}
	if !ok {
		o = nil
	}
	if len(d.f.Results) > 0 {
		p.b.Tag("ECB-K2")
	}
	p.factories[d] = o
	return o
}

// provenOther reports a value whose type the syntax proves to be a module
// type that embeds nothing from outside the module, so no command (P1: a
// store or removal on any other value that is not one proven object may
// change any command of the module).
func (p *goPass) provenOther(at goAt, e *facts.GoExpr) bool {
	t, ok := p.typeOfValue(at, e, 0)
	return ok && t.lib == "" && p.moduleOnly(t, 0)
}

// moduleOnly reports a module type whose fields can hold no library value
// that a selector reaches: a struct whose embedded fields are such types,
// or a named type over a non-library type.
func (p *goPass) moduleOnly(t goType, depth int) bool {
	return p.typeOnce("module", t, func() bool { return p.moduleOnlyRead(t, depth) })
}

func (p *goPass) moduleOnlyRead(t goType, depth int) bool {
	if depth > goMaxDepth {
		return false
	}
	if t.lib == "" && goPredeclared[t.name] && len(t.files) > 0 && p.universe(goAt{file: t.files[0]}, t.name) {
		return true
	}
	if t.lib != "" {
		return false
	}
	// Every declaration the builds may select must be such a type (VF A2).
	cands := p.typeDecls(t)
	if len(cands) == 0 {
		return false
	}
	for _, c := range cands {
		if !p.moduleOnlyDecl(t, c, depth) {
			return false
		}
	}
	return true
}

// moduleOnlyDecl is moduleOnly for one declaration of the type.
func (p *goPass) moduleOnlyDecl(t goType, c goTypeDecl, depth int) bool {
	f := c.file
	if c.s != nil {
		for _, fl := range c.s.Fields {
			if !fl.Embedded {
				continue
			}
			ft, ok := p.namedType(goAt{file: f}, &fl.Type)
			if !ok || ft.lib != "" || !p.moduleOnly(ft, depth+1) {
				return false
			}
		}
		return true
	}
	nt := c.u
	if nt.Kind == facts.GoIdentifier && goPredeclared[nt.Name] && p.universe(goAt{file: f}, nt.Name) {
		// A named type over a predeclared type (protobuf enums).
		return true
	}
	if ft, ok := p.namedType(goAt{file: f}, nt); ok {
		return ft.lib == "" && ft.name != t.name && p.moduleOnly(ft, depth+1)
	}
	// An interface value may hold any command or server (A3).
	k := nt.Kind
	return k != facts.GoSelector && k != facts.GoPointer && k != facts.GoIdentifier && k != facts.GoIndex && k != facts.GoInterface
}

// cobra links the command trees of every module.
func (p *goPass) cobra() {
	// Module-wide marks (P1, P2': ECB-K1, ECB-R1, ECB-R2, ECB-H3, ECB-C1
	// refusals; ECB-U1): a field written, children removed or added, the
	// help or completion command changed, a group added, on a value that
	// is not one proven object, anywhere in the module's non-test files.
	unproven := map[string]map[string]bool{}
	marks := map[string][]goModuleMark{}
	add := func(module string, m goModuleMark) {
		if unproven[module] == nil {
			unproven[module] = map[string]bool{}
		}
		unproven[module][m.what] = true
		marks[module] = append(marks[module], m)
	}
	// here is the place the loops below read, for the notices.
	var here goModuleMark
	mark := func(module string, what ...string) {
		for _, w := range what {
			m := here
			m.what = w
			add(module, m)
		}
	}
	matching := map[string]bool{}
	type execute struct {
		obj *goObj
		at  goAt
	}
	var executes []execute
	// lost are the Execute* calls on a command the rows cannot name.
	var lost []goModuleMark
	var disables []goStore
	var groupAdds []goGroupAdd
	var helps []goHelpSet
	// The Execute* calls first: they are the cobra rows' exits (P3). Test
	// files are not part of the program (P6).
	for _, file := range p.order {
		if goTest(file) {
			continue
		}
		for _, r := range p.records[file] {
			for i := range r.f.Calls {
				c := &r.f.Calls[i]
				cl := callee(c.Call)
				if cl == nil || cl.Kind != facts.GoSelector {
					continue
				}
				if n, ok := goExecute[cl.Name]; !ok || len(c.Call.Args) != n {
					continue
				}
				at := r.atPos(c.Block, c.Span)
				o := p.command(at, cl.Object, 0)
				if o == nil && p.provenOther(at, cl.Object) {
					continue
				}
				p.executes[r] = append(p.executes[r], goExit{block: c.Block, span: c.Span})
				if o != nil {
					executes = append(executes, execute{o, at})
				} else if t, tat, ok := p.staticType(at, cl.Object, 0); ok && t.Kind == facts.GoPointer && p.isLib(tat, t.Object, goCobra, "Command") {
					lost = append(lost, goModuleMark{file: file, line: c.Span.StartLine, what: goExprText(cl.Object)})
				}
			}
		}
	}
	// what each read method on a value that is not one proven object
	// changes, module-wide.
	methodMarks := map[string][]string{
		"RemoveCommand": {"children"}, "ResetCommands": {"children"}, "SetHelpCommand": {"help"}, "InitDefaultHelpCmd": {"help"},
		"InitDefaultCompletionCmd": {"help"}, "AddCommand": {"unseen"}, "AddGroup": {"groups"},
		"SetHelpCommandGroupID": {"implicitgroup"}, "SetCompletionCommandGroupID": {"implicitgroup"}, "SetArgs": {"args"},
	}
	allFields := []string{goFieldUse, "Aliases", "Hidden", "Deprecated", goFieldRun, goFieldRunE, "completion", "children", "help", "unseen", "group"}
	// A dot import of cobra makes its names unqualified: every library
	// form of the file is unread and may write to any command (GG-14),
	// so the module's commands are refused.
	for _, file := range p.order {
		if !goTest(file) && p.dotImports(file)[goCobra] {
			here = goModuleMark{file: file, line: 1, does: "imports cobra with a dot, so its names cannot be told apart from the package's own"}
			mark(p.moduleOf(file), append(append([]string(nil), allFields...), "args")...)
		}
	}
	for _, file := range p.order {
		if goTest(file) {
			continue
		}
		module := p.moduleOf(file)
		// Occurrences that are not calls or selector stores: method
		// values, addresses of read fields, reads of shared fields.
		uses := func(at goAt, list []facts.GoEntryUse) {
			for i := range list {
				u := &list[i]
				for j, f := range u.Path {
					recv := goChain(u.Name, u.Path[:j])
					uat := at
					uat.pos = u.Span
					last := j == len(u.Path)-1
					var what []string
					switch {
					case last && !u.Call && cobraReadMethods[f]:
						what = methodMarks[f]
						if f == "SetGlobalNormalizationFunc" {
							if p.command(uat, recv, 0) != nil || !p.provenOther(uat, recv) {
								p.b.Tag("ECB-U1")
								matching[module] = true
							}
							continue
						}
					case f == "Aliases":
						what = []string{"Aliases"}
					case u.Addr && last && (f == goFieldUse || f == "Hidden" || f == "Deprecated" || f == goFieldRun || f == goFieldRunE || f == "GroupID"):
						what = []string{f}
						if f == "GroupID" {
							what = []string{"group"}
						}
					case u.Addr && f == "CompletionOptions":
						what = []string{"completion"}
					}
					if len(what) == 0 {
						continue
					}
					if p.command(uat, recv, 0) == nil && !p.provenOther(uat, recv) {
						here = goModuleMark{file: file, line: u.Span.StartLine, rec: at.rec, store: u.Addr || f == "Aliases", does: fmt.Sprintf("uses %s of a value that may be this command", f)}
						mark(module, what...)
					}
				}
			}
		}
		uses(goAt{file: file}, p.files[file].Go.Entry.Uses)
		// The address of a field of a value that is no name, such as
		// &x.Root().Use: the uses hold names only (T147 review, A6).
		addresses := func(at goAt, line int, e *facts.GoExpr) {
			for _, a := range goFieldAddresses(e, nil, 0) {
				if p.command(at, a.of, 0) == nil && !p.provenOther(at, a.of) && !p.staticOther(at, a.of) {
					here = goModuleMark{file: file, line: line, rec: at.rec, store: true, does: fmt.Sprintf("takes the address of %s of a value that may be this command", a.field)}
					mark(module, a.what)
				}
			}
		}
		for _, v := range p.files[file].Go.Entry.Vars {
			for i := range v.Values {
				addresses(goAt{file: file}, v.Span.StartLine, &v.Values[i])
			}
		}
		for _, r := range p.records[file] {
			p.recordExprs(r, func(at goAt, e *facts.GoExpr) { addresses(at, at.pos.StartLine, e) })
		}
		if p.argsShared(file) {
			// os.Args written or shared where a write may follow (RG2
			// A1): the parsed list is not proven the program's.
			here = goModuleMark{file: file, line: 1, does: "changes os.Args"}
			mark(module, "args")
		}
		for _, r := range p.records[file] {
			uses(r.at(0), r.f.Uses)
			for i := range r.f.Stores {
				s := &r.f.Stores[i]
				at := r.atPos(s.Block, s.Span)
				t := &s.Target
				here = goModuleMark{file: file, line: s.Span.StartLine, rec: r, store: true, does: "stores through a pointer that may point to this command"}
				if t.Kind != facts.GoUnary {
					here.does = fmt.Sprintf("sets %s on a value that may be this command", goFieldOf(t))
				}
				switch {
				case t.Kind == facts.GoUnary && t.Value == "*":
					// *p = v writes a whole command when p may point to
					// one (A1); *p += v and *p++ need a type with that
					// operator, which no struct has.
					if s.Op == "=" && p.command(at, t.Object, 0) == nil && !p.pointeeNoCommand(at, t.Object) && !p.provenOtherValue(at, &s.Value) && !p.pointsAside(at, t.Object) {
						mark(module, allFields...)
					}
					continue
				case t.Kind == facts.GoIndex:
					// x.Aliases[i] = v (an index into a shared field).
					if o := t.Object; o != nil && o.Kind == facts.GoSelector && o.Name == "Aliases" {
						if p.command(at, o.Object, 0) == nil && !p.provenOther(at, o.Object) {
							mark(module, "Aliases")
						}
					}
					continue
				case t.Kind != facts.GoSelector:
					continue
				}
				if p.isLib(at, t, "os", "Args") {
					// os.Args rewritten: the parsed list is not the program's.
					mark(module, "args")
					continue
				}
				if p.isLib(at, t, goCobra, "EnablePrefixMatching") || p.isLib(at, t, goCobra, "EnableCaseInsensitive") {
					p.b.Tag("ECB-U1")
					matching[module] = true
					continue
				}
				field, obj := t.Name, t.Object
				if obj != nil && obj.Kind == facts.GoSelector && obj.Name == "CompletionOptions" {
					// Only DisableDefaultCmd decides whether the completion
					// command exists (completions.go:745-749).
					if field != "DisableDefaultCmd" {
						continue
					}
					if os, ok := p.commandsAt(at, obj.Object); ok {
						value := s.Value
						if s.Op != "=" {
							value = facts.GoExpr{Kind: facts.GoUnknown}
						}
						for _, o := range os {
							disables = append(disables, goStore{field: field, value: &value, at: at, obj: o})
						}
					} else if !p.provenOther(at, obj.Object) {
						mark(module, "completion")
					}
					continue
				}
				switch field {
				case "CompletionOptions":
					// A whole-struct store is not read (R5).
					if os, ok := p.commandsAt(at, obj); ok {
						for _, o := range os {
							o.completionDisabled = -1
						}
					} else if !p.provenOther(at, obj) {
						mark(module, "completion")
					}
					continue
				case "GroupID":
					if os, ok := p.commandsAt(at, obj); ok {
						for _, o := range os {
							o.groupUnknown = true
						}
					} else if !p.provenOther(at, obj) {
						mark(module, "group")
					}
					continue
				case goFieldUse, "Aliases", "Hidden", "Deprecated", goFieldRun, goFieldRunE:
				default:
					continue
				}
				if os, ok := p.commandsAt(at, obj); ok {
					value := s.Value
					for _, o := range os {
						o.stores = append(o.stores, goStore{field: field, value: &value, at: at, obj: o})
					}
					continue
				}
				if !p.provenOther(at, obj) {
					mark(module, field)
				}
			}
			for i := range r.f.Calls {
				c := &r.f.Calls[i]
				at := r.atPos(c.Block, c.Span)
				cl := callee(c.Call)
				if cl == nil || cl.Kind != facts.GoSelector {
					continue
				}
				here = goModuleMark{file: file, line: c.Span.StartLine, rec: r, does: fmt.Sprintf("calls %s on a value that may be this command", cl.Name)}
				switch cl.Name {
				case "AddCommand":
					parents, ok := p.commandsAt(at, cl.Object)
					if !ok {
						// Arguments added to a value that may be a command
						// are children, never roots; the command they are
						// added to has children the rows do not see.
						if !p.provenOther(at, cl.Object) {
							mark(module, "unseen")
							for j := range c.Call.Args {
								if o := p.command(at, &c.Call.Args[j], 0); o != nil {
									o.isChild = true
								}
							}
						}
						continue
					}
					for _, parent := range parents {
						for j := range c.Call.Args {
							a := &c.Call.Args[j]
							if a.Kind != facts.GoSpread && p.command(at, a, 0) == nil {
								// A range variable over a table: one child per
								// element the call may run for (T126).
								if kids, ok := p.commandsAt(at, a); ok {
									for _, k := range kids {
										ch := goChild{at: at, span: c.Span, obj: k, self: k == parent}
										k.isChild = k.isChild || !ch.self
										parent.children = append(parent.children, ch)
									}
									continue
								}
							}
							ch := goChild{at: at, span: c.Span}
							if a.Kind != facts.GoSpread {
								ch.obj = p.command(at, a, 0)
							}
							if ch.obj != nil {
								ch.self = ch.obj == parent
								ch.obj.isChild = ch.obj.isChild || !ch.self
							}
							parent.children = append(parent.children, ch)
						}
					}
				case "AddGroup":
					// P5: the literal groups of a proven object in its
					// creating function; anything else is unread.
					o := p.command(at, cl.Object, 0)
					if o == nil {
						if !p.provenOther(at, cl.Object) {
							mark(module, "groups")
						}
						continue
					}
					groupAdds = append(groupAdds, goGroupAdd{obj: o, at: at, call: c})
				case "SetHelpCommandGroupID", "SetCompletionCommandGroupID":
					if p.command(at, cl.Object, 0) != nil || !p.provenOther(at, cl.Object) {
						mark(module, "implicitgroup")
					}
				case "RemoveCommand", "ResetCommands":
					if os, ok := p.commandsAt(at, cl.Object); ok {
						for _, o := range os {
							o.removes = true
						}
					} else if !p.provenOther(at, cl.Object) {
						mark(module, "children")
					}
				case "SetHelpCommand", "InitDefaultHelpCmd", "InitDefaultCompletionCmd":
					if os, ok := p.commandsAt(at, cl.Object); ok {
						for _, o := range os {
							o.setHelp = true
						}
						if cl.Name == "SetHelpCommand" && len(c.Call.Args) == 1 && !p.isNil(at, &c.Call.Args[0]) {
							helps = append(helps, goHelpSet{roots: os, help: p.command(at, &c.Call.Args[0], 0), module: module, mark: here})
						}
					} else if !p.provenOther(at, cl.Object) {
						mark(module, "help")
					}
				case "SetGlobalNormalizationFunc":
					if p.command(at, cl.Object, 0) != nil || !p.provenOther(at, cl.Object) {
						p.b.Tag("ECB-U1")
						matching[module] = true
					}
				case "SetArgs":
					// A fixed argument list: the program does not parse its
					// own arguments (clause 1 of the Revision 2 addition).
					if os, ok := p.commandsAt(at, cl.Object); ok {
						for _, o := range os {
							o.fixedArgs = true
						}
					} else if !p.provenOther(at, cl.Object) {
						mark(module, "args")
					}
				}
			}
		}
	}
	// T147: cobra adds a custom help command last, so it hides no other
	// command, and then checks its group like any child's. With a group
	// stated or stored, the command it is set on is not claimed; with a
	// help command the rows do not read, the check is unproven.
	for _, h := range helps {
		if h.help == nil {
			here = h.mark
			mark(h.module, "implicitgroup")
			continue
		}
		for _, x := range h.help.lineage() {
			if x.group == "" && !x.groupUnknown {
				continue
			}
			for _, o := range h.roots {
				o.escape = -1
				o.escapedAt = fmt.Sprintf("%s sets a help command with a group, which cobra may refuse on every run", h.mark.place())
			}
		}
	}
	p.crossMarks(marks, add)
	// os.Args written by another module of the repository that the
	// module's build compiles (a nested module a replace names by its
	// directory, a module of the go.work: T104 verification VF2, A3): a
	// write visible in the repository, so the module's dispatch is
	// unproven in both tiers, as for a write in the module itself. EA-6
	// covers only code outside the repository.
	writers := map[string]bool{}
	for module, what := range unproven {
		if what["args"] {
			writers[module] = true
		}
	}
	if len(writers) > 0 {
		for _, module := range p.sortedModules() {
			for _, other := range p.buildModules(module) {
				if writers[other] {
					mark(module, "args")
				}
			}
		}
	}
	// Roots: the objects Execute* is called on that are no child; one root
	// per factory literal.
	var roots []*goObj
	seenRoot := map[*goObj]bool{}
	for _, x := range executes {
		ident := x.obj
		if ident.base != nil {
			ident = ident.base
		}
		if x.obj.isChild {
			continue
		}
		// An Execute no path reaches, or one that runs only in work the
		// program may not wait for (a go or defer statement, a function
		// value handed on), serves nothing (GG-21, GG-96, GG-97).
		_, dead := x.at.rec.placement(x.at.block, x.at.pos, contract.Span{}, nil)
		if dead || x.at.rec.literalDead(func(*goRec) []goExit { return nil }) || !p.eventServes(x.at) {
			continue
		}
		p.cobraServing[x.at.rec] = true
		if seenRoot[ident] {
			continue
		}
		seenRoot[ident] = true
		roots = append(roots, x.obj)
		p.addRootFunc("cobra", x.at.rec, x.at.pos)
	}
	p.eventCallers("cobra")
	// A registration is unconditional in the straight-line part of a
	// function reached from a root function, or of the function that
	// creates its parent after the creation; it is dead after an exit of
	// its function's straight-line part or the root's Execute* (P3).
	var all []*goObj
	for _, o := range p.objects {
		all = append(all, o)
	}
	all = append(all, p.instanceOrder...)
	for _, o := range all {
		for i := range o.children {
			ch := &o.children[i]
			ch.conditional = !p.afterCreation(o, ch.at) && !p.unconditional("cobra", ch.at)
			ch.dead = !p.live("cobra", ch.at)
			ch.condEA5, ch.mayNotRun = ch.conditional, ch.conditional
			if p.goSetAdmitted("cobra", "EA-5") && ch.conditional {
				p.underEA5(func() { ch.condEA5 = !p.afterCreation(o, ch.at) && !p.unconditional("cobra", ch.at) })
			}
			if ch.conditional {
				p.underNoMays(func() { ch.mayNotRun = !p.afterCreation(o, ch.at) && !p.unconditional("cobra", ch.at) })
			}
		}
	}
	// P5: the literal groups a proven object adds where it runs on every
	// run before the root event; any other AddGroup is unread.
	// Both read "runs on every serving run": a call that exits or blocks
	// before it keeps the program from serving (goPass.noMays).
	for _, g := range groupAdds {
		var read bool
		p.underNoMays(func() {
			read = (p.afterCreation(g.obj, g.at) || p.unconditional("cobra", g.at)) && p.live("cobra", g.at)
		})
		for j := range g.call.Call.Args {
			lit := composite(&g.call.Call.Args[j])
			var id *facts.GoExpr
			if lit != nil && p.isLib(g.at, lit.Type, goCobra, "Group") {
				id, _ = element(lit, "ID")
			}
			if !read || id == nil || id.Kind != facts.GoString {
				g.obj.groupsUnread = true
				continue
			}
			g.obj.groups = append(g.obj.groups, id.Value)
		}
	}
	for _, d := range disables {
		o := d.obj
		b, ok := p.boolOf(d.at, d.value)
		var runs bool
		p.underNoMays(func() { runs = p.live("cobra", d.at) && (p.afterCreation(o, d.at) || p.unconditional("cobra", d.at)) })
		switch {
		case ok && b && runs:
			if o.completionDisabled == 0 {
				o.completionDisabled = 1
			}
		case !ok || b:
			o.completionDisabled = -1
		}
	}
	sort.Slice(roots, func(i, j int) bool { return roots[i].key < roots[j].key })
	// Said only where no command of the module is known to run: elsewhere
	// the call may run a program that is shown, or refused with a reason of
	// its own.
	known := map[string]bool{}
	for _, o := range roots {
		known[p.moduleOf(o.file)] = true
	}
	for _, l := range lost {
		p.b.Tag("ECB-K3")
		if !known[p.moduleOf(l.file)] {
			p.b.Diagnose(l.file, "info", CodeCommandNameDynamic, fmt.Sprintf("Graphvein cannot tell which command %s is at line %d, so a program run there may be missing", l.what, l.line))
		}
	}
	p.emitCommands(roots, unproven, matching, marks)
}

// whyDynamic says why a command's name is not read, with the place of the
// code that decides it when there is one.
func (p *goPass) whyDynamic(o *goObj, marks []goModuleMark) string {
	if p.escaped(o) {
		for _, x := range o.lineage() {
			if x.escapedAt != "" {
				return x.escapedAt
			}
		}
		return "Graphvein cannot follow every use of it"
	}
	if o.name == "" {
		return "it has no Use with a plain text name"
	}
	for _, s := range o.allStores() {
		if s.field == goFieldUse {
			return fmt.Sprintf("%s line %d sets its Use", s.at.file, s.at.pos.StartLine)
		}
	}
	if m := firstMark(marks, goFieldUse); m != nil {
		return m.place() + " " + m.does
	}
	return "its name may change"
}

// firstMark is the first mark of a part of a command, in file order.
func firstMark(marks []goModuleMark, what string) *goModuleMark {
	var out *goModuleMark
	for i := range marks {
		m := &marks[i]
		if m.what == what && (out == nil || m.file < out.file || m.file == out.file && m.line < out.line) {
			out = m
		}
	}
	return out
}

// openPlace says where a name that holds a command is first used in a way
// the closed world does not list, following a function's parameter.
func (p *goPass) openPlace(key string) string {
	seen := map[string]bool{}
	for !seen[key] {
		seen[key] = true
		next := ""
		for _, o := range p.occurrences()[key] {
			if p.cobraOcc(o) {
				continue
			}
			if o.kind == "arg" && len(o.path) == 0 {
				if d := p.funcDecl(o.at, callee(o.call.Call)); d != nil {
					if k, ok := paramKey(d, o.arg); ok && k != "" {
						next = k
						break
					}
				}
				return fmt.Sprintf("%s line %d passes it to a function Graphvein does not follow", o.at.file, o.at.pos.StartLine)
			}
			return fmt.Sprintf("%s line %d uses it in a way Graphvein does not follow, such as a copy or its address", o.at.file, o.at.pos.StartLine)
		}
		if next == "" {
			break
		}
		key = next
	}
	return ""
}

// goFieldOf is the field a store writes, for a notice.
func goFieldOf(t *facts.GoExpr) string {
	for t != nil && t.Kind == facts.GoIndex {
		t = t.Object
	}
	if t == nil || t.Name == "" {
		return "a field"
	}
	return t.Name
}

// goExprText writes a receiver for a notice: a name, a selector or a call.
func goExprText(e *facts.GoExpr) string {
	if e != nil {
		switch e.Kind {
		case facts.GoIdentifier:
			return e.Name
		case facts.GoSelector:
			if x := goExprText(e.Object); x != "it" {
				return x + "." + e.Name
			}
		case facts.GoCall:
			if x := goExprText(callee(*e)); x != "it" {
				return x + "()"
			}
		}
	}
	return "it"
}

// goHelpSet is one SetHelpCommand call on proven objects; help is nil when
// its argument is not proven.
type goHelpSet struct {
	roots  []*goObj
	help   *goObj
	module string
	mark   goModuleMark
}

// goGroupAdd is one AddGroup call on a proven object.
type goGroupAdd struct {
	obj  *goObj
	at   goAt
	call *facts.GoEntryCall
}

// goChain builds the expression name.path[0].path[1]...
func goChain(name string, path []string) *facts.GoExpr {
	e := &facts.GoExpr{Kind: facts.GoIdentifier, Name: name}
	for _, f := range path {
		e = &facts.GoExpr{Kind: facts.GoSelector, Name: f, Object: e}
	}
	return e
}

// pointeeNoCommand reports a pointer whose pointee the syntax states to
// hold no cobra Command by value: `*p = v` then writes no command. The
// pointee is stated by a parameter's or var's declared type (a slice, map,
// channel, function, pointer or interface type, a predeclared type, a
// library type other than Command, a module type holding no Command by
// value) or by the value it is bound to.
func (p *goPass) pointeeNoCommand(at goAt, ptr *facts.GoExpr) bool {
	if ptr == nil {
		return false
	}
	if t, tat, ok := p.staticType(at, ptr, 0); ok {
		return p.typeNoCommand(tat, t, 0)
	}
	if ptr.Kind == facts.GoIdentifier {
		if r := at.scope(ptr.Name); r != nil {
			prms := append(append([]facts.GoParam(nil), r.f.Params...), r.f.Results...)
			if r.f.Receiver != nil {
				prms = append(prms, *r.f.Receiver)
			}
			for _, prm := range prms {
				if prm.Name == ptr.Name {
					// A block declares the name again, with a value whose
					// type staticType does not read.
					return false
				}
			}
			for _, b := range r.f.Bindings {
				for i, n := range b.Names {
					if n != ptr.Name {
						continue
					}
					if b.Kind == facts.GoBindVar && b.Type != nil {
						return p.typeNoCommand(r.at(b.Block), b.Type, 0)
					}
					// T126: x := new(T), x := &T{...} or x := (*T)(v)
					// declares x of type *T for its whole scope (Go's
					// static types), so a later write to x cannot make it
					// point to another type.
					if (b.Kind == facts.GoBindDefine || b.Kind == facts.GoBindVar) && len(b.Values) == len(b.Names) {
						if t := goNewOrAddr(&b.Values[i]); t != nil && (b.Values[i].Callee == nil || b.Values[i].Callee.Kind != facts.GoIdentifier || p.builtin(r.at(b.Block), "new")) {
							return p.typeNoCommand(r.at(b.Block), &facts.GoExpr{Kind: facts.GoPointer, Object: t}, 0)
						}
						// (*pkg.T)(v) with pkg a standard library import:
						// a conversion to *pkg.T, or a call through a
						// package variable; either way a type of the
						// standard library, which never imports cobra.
						if v := &b.Values[i]; v.Kind == facts.GoCall && v.Callee != nil && v.Callee.Kind == facts.GoUnary && v.Callee.Value == "*" && v.Callee.Object != nil && v.Callee.Object.Kind == facts.GoSelector {
							if nt, ok := p.namedType(r.at(b.Block), v.Callee.Object); ok && nt.lib != "" && !strings.Contains(strings.SplitN(nt.lib, "/", 2)[0], ".") {
								if _, _, held := p.repoPackage(nt.lib); held {
									return false
								}
								return true
							}
						}
					}
				}
			}
			// T126: a range variable bound once in the record, over a
			// table literal: its static type is the table's element
			// type.
			if ts, ats, ok := p.rangeVarTypes(r, ptr.Name); ok {
				for k, t := range ts {
					if !p.typeNoCommand(ats[k], t, 0) {
						return false
					}
				}
				return true
			}
		}
	}
	if ptr.Kind == facts.GoSelector && ptr.Object != nil && ptr.Object.Kind == facts.GoIdentifier {
		// T126: a field of a range variable over a table of anonymous
		// structs (payload version 26 keeps their fields).
		if r := at.scope(ptr.Object.Name); r != nil {
			if ts, ats, ok := p.rangeVarTypes(r, ptr.Object.Name); ok {
				proven := true
				for k, t := range ts {
					found := false
					if t.Kind == facts.GoStructType {
						for _, el := range t.Elements {
							if el.Key != nil && el.Key.Name == ptr.Name {
								found = p.typeNoCommand(ats[k], &el.Value, 0)
							}
						}
					}
					proven = proven && found
				}
				if proven {
					return true
				}
			}
		}
	}
	if ptr.Kind == facts.GoSelector {
		if owner, ok := p.typeOf(at, ptr.Object, 0); ok && owner.lib == "" {
			// The struct the builds declare once (VF A2).
			// A field of a generic struct has the type its instance gives it,
			// whatever the package calls a type of the parameter's name.
			if cands := p.typeDecls(owner); len(cands) == 1 && cands[0].s != nil && len(cands[0].s.TypeParams) == 0 {
				for _, fl := range cands[0].s.Fields {
					for _, n := range fl.Names {
						if n == ptr.Name {
							return p.typeNoCommand(goAt{file: cands[0].file}, &fl.Type, 0)
						}
					}
				}
			}
		}
	}
	return p.provenOther(at, ptr)
}

// rangeVarTypes are the static types of name in record r when every
// binding of name in r (at least one; no parameter, result or receiver of
// that name) is the value variable of `for k, v := range e` over a table:
// e a slice, array or map composite literal with its type written, or a
// local bound exactly once in r to one. Each type is the literal's element
// (map: value) type, with where it is written. A caller proves its rule
// for every one: whichever binding is in scope, the rule holds.
func (p *goPass) rangeVarTypes(r *goRec, name string) ([]*facts.GoExpr, []goAt, bool) {
	prms := append(append([]facts.GoParam(nil), r.f.Params...), r.f.Results...)
	if r.f.Receiver != nil {
		prms = append(prms, *r.f.Receiver)
	}
	for _, prm := range prms {
		if prm.Name == name {
			return nil, nil, false
		}
	}
	all := func(n string) ([]*facts.GoBinding, []int) {
		var bs []*facts.GoBinding
		var is []int
		for k := range r.f.Bindings {
			b := &r.f.Bindings[k]
			for i, x := range b.Names {
				if x == n {
					bs, is = append(bs, b), append(is, i)
				}
			}
		}
		return bs, is
	}
	bs, is := all(name)
	if len(bs) == 0 {
		return nil, nil, false
	}
	var types []*facts.GoExpr
	var ats []goAt
	for k, b := range bs {
		if b.Kind != facts.GoBindRange || is[k] != 1 || len(b.Values) != 1 {
			return nil, nil, false
		}
		table := &b.Values[0]
		if table.Kind == facts.GoIdentifier {
			tbs, tis := all(table.Name)
			if len(tbs) != 1 {
				return nil, nil, false
			}
			tb, ti := tbs[0], tis[0]
			if tb.Kind != facts.GoBindDefine && tb.Kind != facts.GoBindVar || len(tb.Values) != len(tb.Names) || tb.Type != nil {
				return nil, nil, false
			}
			table = &tb.Values[ti]
		}
		if table.Kind != facts.GoComposite || table.Type == nil {
			return nil, nil, false
		}
		var t *facts.GoExpr
		switch tt := table.Type; tt.Kind {
		case facts.GoSlice, facts.GoArray:
			t = tt.Object
		case facts.GoMap:
			t = tt.Right
		}
		if t == nil {
			return nil, nil, false
		}
		types, ats = append(types, t), append(ats, r.at(b.Block))
	}
	return types, ats, true
}

// goNewOrAddr returns T of new(T), &T{...} or the conversion (*T)(v),
// nil for any other expression.
func goNewOrAddr(v *facts.GoExpr) *facts.GoExpr {
	switch {
	case v.Kind == facts.GoCall && v.Callee != nil && v.Callee.Kind == facts.GoPointer && v.Callee.Object != nil && len(v.Args) == 1:
		return v.Callee.Object
	case v.Kind == facts.GoCall && v.Callee != nil && v.Callee.Kind == facts.GoIdentifier && v.Callee.Name == "new" && len(v.Args) == 1:
		return &v.Args[0]
	case v.Kind == facts.GoUnary && v.Value == "&" && v.Object != nil && v.Object.Kind == facts.GoComposite && v.Object.Type != nil:
		return v.Object.Type
	}
	return nil
}

// typeNoCommand reports a pointer type whose pointee holds no cobra
// Command by value.
func (p *goPass) typeNoCommand(at goAt, t *facts.GoExpr, depth int) bool {
	if t == nil || t.Kind != facts.GoPointer || t.Object == nil || depth > goMaxDepth {
		return false
	}
	x := t.Object
	switch x.Kind {
	case facts.GoSlice, facts.GoMap, facts.GoChan, facts.GoFuncType, facts.GoPointer, facts.GoInterface, facts.GoArray:
		return x.Kind != facts.GoArray
	case facts.GoIdentifier:
		if (goPredeclared[x.Name] || x.Name == "error" || x.Name == "any") && p.universe(at, x.Name) {
			return true
		}
	}
	nt, ok := p.namedType(at, x)
	if !ok {
		return p.outsideType(at, x)
	}
	if nt.lib != "" {
		return p.libNoCommand(nt, depth+1)
	}
	if x.Kind == facts.GoIndex {
		return p.exprNoCommandByValue(at, x, depth+1)
	}
	// A module type declared over another type: an interface, a
	// reference type or a non-Command type holds no Command by value.
	if u, uat, ok := p.underlying(at, x); ok {
		switch u.Kind {
		case facts.GoInterface, facts.GoSlice, facts.GoMap, facts.GoChan, facts.GoFuncType, facts.GoPointer:
			return true
		}
		return p.typeNoCommand(uat, &facts.GoExpr{Kind: facts.GoPointer, Object: u}, depth+1)
	}
	return p.noCommandByValue(nt, depth+1)
}

// provenOtherValue reports a stored value that is no command: a string,
// number or boolean literal, nil, an address, a slice, map or array
// literal, a builtin's result (append, make, new, len), a conversion to a
// module type, or a value of a type the syntax states that is not cobra's
// Command.
func (p *goPass) provenOtherValue(at goAt, v *facts.GoExpr) bool {
	switch v.Kind {
	case facts.GoString, facts.GoNumber, facts.GoBinary:
		return true
	case facts.GoBoolean, facts.GoNil:
		// A shadowed true, false or nil may name a command (GF9).
		return p.literal(at, v)
	case facts.GoUnary:
		if v.Value == "&" || v.Value == "-" || v.Value == "!" {
			return true
		}
	case facts.GoComposite:
		if v.Type != nil && (v.Type.Kind == facts.GoSlice || v.Type.Kind == facts.GoMap || v.Type.Kind == facts.GoArray) {
			return true
		}
	case facts.GoCall:
		if c := callee(*v); c != nil && c.Kind == facts.GoIdentifier && !at.declared(c.Name) {
			switch c.Name {
			case "append", "make", "new", "len", "cap", "min", "max":
				if p.builtin(at, c.Name) {
					return true
				}
			}
			if p.ownType(at.file, c.Name) && !p.localTypeName(at, c.Name) {
				t := goType{name: c.Name, files: p.ownFiles(at.file)}
				return p.noCommandByValue(t, 0)
			}
		}
	}
	if t, tat, ok := p.staticType(at, v, 0); ok && p.exprNoCommandByValue(tat, t, 0) {
		return true
	}
	t, ok := p.typeOfValue(at, v, 0)
	if ok && t.lib != "" {
		return p.libNoCommand(t, 0)
	}
	return ok && p.noCommandByValue(t, 0)
}

// noCommandByValue reports a module type whose values hold no cobra
// Command by value (T126), so that writing a whole value of it (`*p = v`)
// changes no command the rows read: every declaration the builds may
// select is a reference type (pointer, slice, map, channel, function,
// interface: the value refers to commands, never holds one), a
// predeclared type, a library type other than cobra's Command, an array of
// such a type, a named type over one, or a struct whose every field,
// embedded or not, is one. Any other type (cobra's Command, a type
// parameter) may hold one.
//
// A library type is safe whatever its own fields are, as it already is as
// the pointee itself (typeNoCommand): a command the rows prove is a whole
// literal held by names only (closed), never a part of another value, so
// overwriting a library value cannot rewrite one (T147). Every message
// type protoc-gen-go writes has such fields (protoimpl.MessageState) and a
// Reset method that stores `*x = T{}`: refusing them refused every command
// of any program with generated protobuf code.
func (p *goPass) noCommandByValue(t goType, depth int) bool {
	return p.typeOnce("value", t, func() bool { return p.noCommandByValueRead(t, depth) })
}

// typeOnce keeps a question's answer about a module type, so that types
// holding each other in many ways are read once each.
func (p *goPass) typeOnce(question string, t goType, read func() bool) bool {
	if len(t.files) == 0 {
		return read()
	}
	key := question + "\x00" + t.files[0] + "\x00" + t.lib + "\x00" + t.name
	if v, ok := p.noCommandMemo[key]; ok {
		return v
	}
	goStep()
	v := read()
	p.noCommandMemo[key] = v
	return v
}

func (p *goPass) noCommandByValueRead(t goType, depth int) bool {
	if depth > goMaxDepth || t.lib != "" {
		return false
	}
	if goPredeclared[t.name] && len(t.files) > 0 && p.universe(goAt{file: t.files[0]}, t.name) {
		return true
	}
	cands := p.typeDecls(t)
	if len(cands) == 0 {
		return false
	}
	for _, c := range cands {
		at := goAt{file: c.file}
		if c.s != nil {
			for i := range c.s.Fields {
				if !p.exprNoCommandByValue(at, &c.s.Fields[i].Type, depth+1) {
					return false
				}
			}
			continue
		}
		if !p.exprNoCommandByValue(at, c.u, depth+1) {
			return false
		}
	}
	return true
}

// exprNoCommandByValue is noCommandByValue for a type expression written
// at at.
func (p *goPass) exprNoCommandByValue(at goAt, e *facts.GoExpr, depth int) bool {
	if e == nil || depth > goMaxDepth {
		return false
	}
	switch e.Kind {
	case facts.GoPointer, facts.GoSlice, facts.GoMap, facts.GoChan, facts.GoFuncType, facts.GoInterface:
		return true
	case facts.GoArray:
		return p.exprNoCommandByValue(at, e.Object, depth+1)
	case facts.GoStructType:
		for i := range e.Elements {
			if !p.exprNoCommandByValue(at, &e.Elements[i].Value, depth+1) {
				return false
			}
		}
		return true
	case facts.GoIndex:
		// An instantiated generic type (atomic.Pointer[T]): it may hold its
		// type arguments by value.
		for i := range e.Args {
			if !p.exprNoCommandByValue(at, &e.Args[i], depth+1) {
				return false
			}
		}
		nt, ok := p.namedType(at, e)
		switch {
		case len(e.Args) == 0:
			return false
		case !ok:
			return p.outsideType(at, e.Object)
		case nt.lib == "":
			return p.genericNoCommand(nt, depth+1)
		}
		return p.libNoCommand(nt, depth+1)
	case facts.GoIdentifier:
		if (goPredeclared[e.Name] || e.Name == "error" || e.Name == "any") && p.universe(at, e.Name) {
			return true
		}
	case facts.GoSelector:
	default:
		return false
	}
	nt, ok := p.namedType(at, e)
	if !ok {
		return p.outsideType(at, e)
	}
	if nt.lib != "" {
		return p.libNoCommand(nt, depth+1)
	}
	return p.noCommandByValue(nt, depth)
}

// genericNoCommand is noCommandByValue for a generic struct of the module
// whose type arguments hold no command by value: a field of a type
// parameter's type holds none then.
func (p *goPass) genericNoCommand(t goType, depth int) bool {
	return p.typeOnce("generic", t, func() bool { return p.genericNoCommandRead(t, depth) })
}

func (p *goPass) genericNoCommandRead(t goType, depth int) bool {
	cands := p.typeDecls(t)
	for _, c := range cands {
		if c.s == nil {
			return false
		}
		for i := range c.s.Fields {
			f := &c.s.Fields[i].Type
			if f.Kind == facts.GoIdentifier && slices.Contains(c.s.TypeParams, f.Name) {
				continue
			}
			if !p.exprNoCommandByValue(goAt{file: c.file}, f, depth+1) {
				return false
			}
		}
	}
	return len(cands) > 0
}

// outsideType reports a type X.T whose qualifier X no import of the file is
// known to bind: a package outside the module whose name is not its path's
// last element (yaml of gopkg.in/yaml.v3). It is not cobra, whose name is
// its path's last element, and no package of the module, whose names the
// pass reads (every module import of the file is bound).
func (p *goPass) outsideType(at goAt, e *facts.GoExpr) bool {
	if e == nil || e.Kind != facts.GoSelector || e.Object == nil || e.Object.Kind != facts.GoIdentifier || at.declared(e.Object.Name) {
		return false
	}
	if _, bound := p.importsOf(at.file)[e.Object.Name]; bound || p.unnamedImport[at.file] {
		return false
	}
	// A package of another module of the repository whose name is not its
	// path's last element either: its own declaration decides.
	for _, imp := range p.files[at.file].Imports {
		name, files, held := p.repoPackage(imp.Module)
		if held && (name == "" || name == e.Object.Name) {
			t := goType{name: e.Name, files: files}
			return p.noCommandByValue(t, 0) || p.genericNoCommand(t, 0)
		}
	}
	return true
}

// afterCreation reports a statement placed in the straight-line part of
// the function that creates o, after the creation, in a file every build
// selects (its parent object exists, so it runs).
func (p *goPass) afterCreation(o *goObj, at goAt) bool {
	made, span := o.created()
	if made.rec == nil || at.rec == nil || at.rec != made.rec.decl || at.rec.constrained {
		return false
	}
	straight, dead := at.rec.placement(at.block, at.pos, span, p.kindExits("cobra", at.rec))
	return straight && !dead
}

// goCmdNode is one command node to emit.
type goCmdNode struct {
	obj         *goObj
	path        []string
	program     string
	conditional bool
	duplicate   bool
	parent      *goCmdNode
	edgeAt      goAt
	edgeSpan    contract.Span
	root        bool
	identity    string
	// uncertain marks a child with a sibling whose name or aliases are not
	// proven (or children the rows do not see): it may share its name
	// (ECB-P1 cannot be excluded); prog is the node's program.
	uncertain bool
	prog      *goProg
	// condEA5 is conditional under EA-5 (goChild.condEA5); mayNotRun
	// is conditional with calls that exit or block taken to return
	// (goChild.mayNotRun).
	condEA5, mayNotRun bool
	// flagClash marks a command whose flag set merge panics (pflag's
	// AddFlagSet on a shorthand two of its flags use); mergeUnproven one
	// whose merge may panic through flags that may each run (not
	// evaluated: EA-3).
	flagClash, mergeUnproven bool
}

// goArgsReaders are the calls that only read a []string argument (a
// builtin of the length, or a standard library function that reads its
// argument and keeps no reference to it): os.Args passed to them is read.
var goArgsReaders = map[string]map[string]bool{
	"":        {"len": true, "cap": true},
	"fmt":     {"Print": true, "Println": true, "Printf": true, "Sprint": true, "Sprintln": true, "Sprintf": true, "Fprint": true, "Fprintln": true, "Fprintf": true, "Errorf": true},
	"strings": {"Join": true},
	"slices":  {"Contains": true, "Index": true},
}

// argsShared reports a use of os.Args in a non-test file other than a
// read (T104 second review RG2, A1; stdlib audit row GS-3879): cobra's
// ExecuteC parses os.Args[1:] (command.go), so the program's dispatch is
// proven only when os.Args is read and never written. Reads are an index
// whose element is read (os.Args[i] not assigned to or addressed), len
// and cap, a range over it, a comparison, and os.Args passed to a call of
// goArgsReaders. Every other use writes it or may: an element store
// (os.Args[i] = v, also in a tuple), copy or any other call it is passed
// to (also spread), a slice of it (it shares the backing array), a
// binding of it or a slice of it to a name, its address, a conversion, a
// send, a return, an element of a composite, a dot import of os. A store
// to os.Args itself is read by the caller.
func (p *goPass) argsShared(file string) bool {
	g := p.files[file].Go
	if g == nil || g.Entry == nil {
		return false
	}
	for _, imp := range p.files[file].Imports {
		if _, dot := imp.Bindings["."]; dot && imp.Module == "os" {
			// Args unqualified: its uses are not told apart.
			return true
		}
	}
	isArgs := func(at goAt, e *facts.GoExpr) bool {
		return e != nil && p.isLib(at, e, "os", "Args")
	}
	use := func(at goAt, list []facts.GoEntryUse) bool {
		for i := range list {
			u := &list[i]
			if len(u.Path) != 1 || u.Path[0] != "Args" {
				continue
			}
			uat := at
			uat.pos = u.Span
			x := facts.GoExpr{Kind: facts.GoSelector, Name: "Args", Object: &facts.GoExpr{Kind: facts.GoIdentifier, Name: u.Name}}
			if isArgs(uat, &x) && !u.Read && !u.Cmp {
				return true
			}
		}
		return false
	}
	if use(goAt{file: file}, g.Entry.Uses) {
		return true
	}
	for _, r := range p.records[file] {
		if use(r.at(0), r.f.Uses) {
			return true
		}
		for i := range r.f.Stores {
			st := &r.f.Stores[i]
			at := r.atPos(st.Block, st.Span)
			for t := &st.Target; t != nil && t.Kind == facts.GoIndex; t = t.Object {
				if isArgs(at, t.Object) {
					return true
				}
			}
		}
		for i := range r.f.Calls {
			c := &r.f.Calls[i]
			at := r.atPos(c.Block, c.Span)
			cl := callee(c.Call)
			reader := false
			if cl != nil {
				switch cl.Kind {
				case facts.GoIdentifier:
					reader = goArgsReaders[""][cl.Name] && p.builtin(at, cl.Name)
				case facts.GoSelector:
					if cl.Object != nil && cl.Object.Kind == facts.GoIdentifier {
						for path, names := range goArgsReaders {
							if path != "" && names[cl.Name] && p.isLib(at, cl, path, cl.Name) {
								reader = true
							}
						}
					}
				}
			}
			for j := range c.Call.Args {
				if a := &c.Call.Args[j]; isArgs(at, a) && !reader || a.Kind == facts.GoSpread && isArgs(at, a.Object) {
					return true
				}
			}
		}
		for i := range r.f.Returns {
			ret := &r.f.Returns[i]
			at := r.atPos(ret.Block, ret.Span)
			for j := range ret.Values {
				if isArgs(at, &ret.Values[j]) {
					return true
				}
			}
		}
	}
	return false
}

// goProg is one program's state during emission: fatal when a group
// check fails on every serving run (cobra panics in Execute: nothing is
// claimed), failed when a check of a registration that may run (a group
// check, a self-add) fails on every run that reaches it (every handler
// unproven in both tiers), unproven when one that may run is not
// evaluated (every handler unproven; EA-3 in the inferred tier).
type goProg struct {
	fatal, failed, unproven bool
	// tree lists the program's commands up to commandLimit.
	tree *commandTree[*goObj]
	// fixed marks a program that parses a fixed argument list (SetArgs,
	// a store to os.Args): every handler unproven in both tiers. ea5Unsafe
	// marks a program with a conditional registration proven to panic
	// when it runs (a self-add, a group ID its parent does not add): under
	// EA-5 it would run on every run, so no claim of the program rests on
	// EA-5.
	fixed, ea5Unsafe bool
	// checks is the outcome of the startup checks of audited calls on
	// the program's module (goPass.startupChecks); flags is its pflag
	// definition proof.
	checks string
	flags  *goFlagProof
}

// emitCommands walks every root's tree and emits the nodes in source
// order, then the subcommand edges.
func (p *goPass) emitCommands(roots []*goObj, unproven map[string]map[string]bool, matching map[string]bool, marks map[string][]goModuleMark) {
	var nodes []*goCmdNode
	type diag struct {
		file, severity, code, message string
	}
	var diags []diag
	reported := map[string]bool{}
	report := func(file, severity, code, message string) {
		key := file + "\x00" + code + "\x00" + message
		if !reported[key] {
			reported[key] = true
			diags = append(diags, diag{file, severity, code, message})
		}
	}
	nameOK := func(o *goObj) bool {
		if o.name == "" || p.escaped(o) {
			return false
		}
		if unproven[p.moduleOf(o.file)][goFieldUse] {
			return false
		}
		for _, s := range o.allStores() {
			if s.field == goFieldUse {
				return false
			}
		}
		return true
	}
	// A self-add panics only when it runs: unconditional and live (P3,
	// R11); a conditional one claims no panic. One that may run (live)
	// fails on every run that reaches it: the program's handlers are
	// refused in both tiers.
	selfAdded := func(o *goObj) (always, serving, may bool) {
		for _, ch := range o.allChildren() {
			if ch.self && !ch.dead {
				// A self-add that runs on every serving run (only calls
				// that exit or block make it conditional) refuses the
				// object too, without claiming a panic.
				always = always || !ch.conditional
				serving = serving || !ch.mayNotRun
				may = true
			}
		}
		return always, serving, may
	}
	aliasesKnown := func(o *goObj) bool {
		if o.unknown["aliases"] || unproven[p.moduleOf(o.file)]["Aliases"] {
			return false
		}
		for _, s := range o.allStores() {
			if s.field == "Aliases" {
				return false
			}
		}
		return true
	}
	dynamic := func(o *goObj) string {
		return fmt.Sprintf("the cobra command at line %d is not read: %s", o.site.Span.StartLine, p.whyDynamic(o, marks[p.moduleOf(o.file)]))
	}

	// groupCheck decides cobra's group check of a child on its parent
	// (P5, command.go:1205-1213): "pass", "fail" or "unknown".
	groupCheck := func(parent, child *goObj) string {
		marks := unproven[p.moduleOf(child.file)]
		group, unknown := child.group, child.groupUnknown
		if child.base != nil {
			unknown = unknown || child.base.groupUnknown
		}
		if unknown || marks["group"] {
			return "unknown"
		}
		if group == "" {
			return "pass"
		}
		if v, ok := p.requirement(child.file, goCobra); !ok || v == "v1.6.0" {
			// cobra v1.6.0 (line C3) checks the group in AddCommand
			// itself, so a group added after the child fails there; the
			// rows do not order AddGroup against AddCommand.
			return "unknown"
		}
		read := marks["groups"]
		for _, x := range parent.lineage() {
			read = read || x.groupsUnread
			for _, g := range x.groups {
				if g == group {
					return "pass"
				}
			}
		}
		if read {
			return "unknown"
		}
		return "fail"
	}
	var walk func(n *goCmdNode, onPath map[*goObj]bool)
	var walkOne func(n *goCmdNode, onPath map[*goObj]bool)
	walk = func(n *goCmdNode, onPath map[*goObj]bool) {
		n.prog.tree.visit(n.obj, func() { walkOne(n, onPath) })
	}
	walkOne = func(n *goCmdNode, onPath map[*goObj]bool) {
		o := n.obj
		always, serving, may := selfAdded(o)
		if may {
			p.b.Tag("ECB-P2")
			n.prog.failed = true
		}
		if serving && !always {
			p.b.Tag("ECB-P2")
			report(o.file, "info", CodeChildUnproven, fmt.Sprintf("cobra command %q may be added as its own child on every run (cobra panics then); it and its children are not claimed", o.name))
			return
		} else if always {
			// ECB-P2: AddCommand panics; the object and its subtree are
			// not claimed.
			p.b.Tag("ECB-P2")
			message := fmt.Sprintf("cobra command %q is added as its own child (cobra panics); it and its children are not claimed", o.name)
			if v, ok := p.requirement(o.file, goCobra); !ok || goAdmitOutside(goCobra, v) {
				message = fmt.Sprintf("cobra command %q is added as its own child (cobra v1.0.0 to v1.10.2 panic; the module's cobra version is not among them); it and its children are not claimed", o.name)
			}
			report(o.file, "warning", CodeRegistrationError, message)
			return
		}
		if n.prog.flags != nil && n.prog.flags.status == goCheckPass {
			switch n.prog.flags.mergeClash(n) {
			case goCheckFail:
				p.b.Tag("ECB-H1")
				n.flagClash = true
			case goCheckUnproven:
				p.b.Tag("ECB-H1")
				n.mergeUnproven = true
			}
		}
		nodes = append(nodes, n)
		n.prog.tree.add()
		children := o.allChildren()
		if o.removed() || unproven[p.moduleOf(o.file)]["children"] {
			if len(children) > 0 {
				p.b.Tag("ECB-C1")
				why := "RemoveCommand or ResetCommands is called on it"
				if m := firstMark(marks[p.moduleOf(o.file)], "children"); !o.removed() && m != nil {
					why = m.place() + " " + m.does
				}
				report(o.file, "info", CodeChildUnproven, fmt.Sprintf("the children of cobra command %q are not read: %s", strings.Join(append([]string{n.program}, n.path...), " "), why))
			}
			return
		}
		// Duplicate names among the proven children (ECB-P1); a sibling
		// whose name or aliases are not proven, or children the rows do
		// not see, may share any name.
		words := map[string]int{}
		// With a matching mode (ECB-U1) two children whose names or
		// aliases differ only in case may take the same word (cobra's
		// findNext under EnableCaseInsensitive): duplicates are judged on
		// the folded words (VF A4).
		word := func(w string) string {
			if matching[p.moduleOf(o.file)] {
				return strings.ToLower(w)
			}
			return w
		}
		unseen := unproven[p.moduleOf(o.file)]["unseen"]
		uncertainCount := 0
		isUncertain := func(ch goChild) bool {
			return ch.obj == nil || !nameOK(ch.obj) || !aliasesKnown(ch.obj)
		}
		for _, ch := range children {
			if ch.self || ch.dead {
				continue
			}
			if isUncertain(ch) {
				uncertainCount++
			}
			if ch.obj == nil || !nameOK(ch.obj) {
				continue
			}
			seen := map[string]bool{}
			for _, w := range append([]string{ch.obj.name}, ch.obj.aliases...) {
				w = word(w)
				if !seen[w] {
					seen[w] = true
					words[w]++
				}
			}
		}
		for _, ch := range children {
			switch {
			case ch.self, ch.dead:
				continue
			case ch.obj == nil:
				p.b.Tag("ECB-C1")
				report(ch.at.file, "info", CodeChildUnproven, fmt.Sprintf("a child of cobra command %q at line %d is not proven", strings.Join(append([]string{n.program}, n.path...), " "), ch.span.StartLine))
				continue
			case !nameOK(ch.obj):
				p.b.Tag("ECB-K1")
				report(ch.obj.file, "info", CodeCommandNameDynamic, dynamic(ch.obj))
				continue
			case strings.HasPrefix(ch.obj.name, "-"):
				// cobra's Find drops every argument starting with "-"
				// before matching a child (stripFlags, command.go at
				// v1.0.0 to v1.10.2): no argument vector reaches it,
				// or its children (ECB-C1).
				p.b.Tag("ECB-C1")
				report(ch.obj.file, "info", CodeChildUnproven, fmt.Sprintf("cobra command %q at line %d is named with a leading \"-\": cobra's argument parsing never routes a word to it, so it and its children are not claimed", ch.obj.name, ch.obj.site.Span.StartLine))
				continue
			case onPath[ch.obj]:
				n.prog.tree.more = true
				continue
			}
			p.b.Tag("ECB-C1")
			child := &goCmdNode{obj: ch.obj, path: append(append([]string(nil), n.path...), ch.obj.name), program: n.program, conditional: n.conditional || ch.conditional,
				parent: n, edgeAt: ch.at, edgeSpan: ch.span, prog: n.prog, condEA5: n.condEA5 || ch.condEA5,
				mayNotRun: n.mayNotRun || ch.mayNotRun}
			// A conditional registration whose group check is proven to
			// fail would run on every run under EA-5: the program would
			// serve nothing. One not evaluated guards the program's
			// handlers already (EA-3, below), whether it runs on every
			// run or only on some.
			check := groupCheck(o, ch.obj)
			if ch.conditional && check == "fail" {
				n.prog.ea5Unsafe = true
			}
			// Another sibling whose name or aliases are not proven may
			// share this one's name.
			others := uncertainCount
			if isUncertain(ch) {
				others--
			}
			child.uncertain = unseen || others > 0
			if ch.conditional {
				p.b.Tag("ECB-C2")
			}
			switch check {
			case "fail":
				p.b.Tag("ECB-P2")
				where := strings.Join(append([]string{n.program}, n.path...), " ")
				if child.conditional && !(n.mayNotRun || ch.mayNotRun) {
					// It runs on every serving run (only calls that exit
					// or block make it conditional): the program is not
					// claimed, no panic is claimed.
					n.prog.fatal = true
					report(ch.at.file, "info", CodeChildUnproven, fmt.Sprintf("cobra command %q has a group ID its parent %q does not add and may be added on every run (cobra panics then): the program is not claimed", ch.obj.name, where))
				} else if !child.conditional {
					n.prog.fatal = true
					report(ch.at.file, "warning", CodeRegistrationError, fmt.Sprintf("cobra command %q has a group ID its parent %q does not add; cobra panics on every Execute (command.go:1209): the program is not claimed", ch.obj.name, where))
				} else {
					// It may run on some serving run and fails on every
					// run that reaches it: the program's handlers are
					// refused in both tiers.
					n.prog.failed = true
					report(ch.at.file, "warning", CodeRegistrationError, fmt.Sprintf("cobra command %q has a group ID its parent %q does not add; cobra panics on every run that adds it (command.go:1209): it is not claimed, the handlers of its program are not claimed", ch.obj.name, where))
				}
				continue
			case "unknown":
				// It may run on some serving run: it guards the program.
				p.b.Tag("ECB-H1")
				n.prog.unproven = true
			}
			dup := words[word(ch.obj.name)] > 1
			for _, a := range ch.obj.aliases {
				dup = dup || words[word(a)] > 1
			}
			if dup {
				p.b.Tag("ECB-P1")
				child.duplicate = true
				report(ch.at.file, "warning", CodeCommandDuplicate, fmt.Sprintf("cobra command %q shares a name or alias with another child of %q; which one runs is not fixed", ch.obj.name, strings.Join(append([]string{n.program}, n.path...), " ")))
			}
			onPath[ch.obj] = true
			walk(child, onPath)
			delete(onPath, ch.obj)
		}
	}
	// below are the children walk goes on to, for commands only counted.
	below := func(o *goObj) []*goObj {
		if o.removed() || unproven[p.moduleOf(o.file)]["children"] {
			return nil
		}
		var out []*goObj
		for _, ch := range o.allChildren() {
			if ch.self || ch.dead || ch.obj == nil || !nameOK(ch.obj) || strings.HasPrefix(ch.obj.name, "-") || groupCheck(o, ch.obj) == "fail" {
				continue
			}
			out = append(out, ch.obj)
		}
		return out
	}
	for _, o := range roots {
		if !nameOK(o) {
			p.b.Tag("ECB-K1")
			report(o.file, "info", CodeCommandNameDynamic, strings.Replace(dynamic(o), "cobra command", "cobra root command", 1))
			continue
		}
		p.b.Tag("ECB-K3")
		fixed := unproven[p.moduleOf(o.file)]["args"]
		for _, x := range o.lineage() {
			fixed = fixed || x.fixedArgs
		}
		prog := &goProg{tree: newCommandTree(below), unproven: unproven[p.moduleOf(o.file)]["implicitgroup"], fixed: fixed}
		prog.checks = p.startupChecks("cobra", o.file, matching[p.moduleOf(o.file)])
		if prog.checks != goCheckPass {
			p.b.Tag("ECB-H1")
		}
		prog.flags = p.flagProof("cobra", o.file, matching[p.moduleOf(o.file)])
		for _, x := range o.lineage() {
			for _, ch := range x.allChildren() {
				prog.ea5Unsafe = prog.ea5Unsafe || ch.self && ch.conditional
			}
		}
		walk(&goCmdNode{obj: o, program: o.name, root: true, prog: prog}, map[*goObj]bool{o: true})
		if text := prog.tree.notice(o.name); text != "" && !prog.fatal {
			report(o.file, "warning", CodeChildUnproven, text)
		}
	}
	// A program whose group check fails on every run claims nothing.
	kept := nodes[:0]
	for _, n := range nodes {
		if !n.prog.fatal {
			kept = append(kept, n)
		}
	}
	nodes = kept
	reached := map[*goObj]bool{}
	for _, n := range nodes {
		reached[n.obj] = true
		if n.obj.base != nil {
			reached[n.obj.base] = true
		}
	}
	for _, o := range p.objects {
		if !reached[o] {
			p.b.Tag("ECB-D")
		}
	}
	sort.SliceStable(nodes, func(i, j int) bool {
		a, b := nodes[i], nodes[j]
		if a.obj.file != b.obj.file {
			return a.obj.file < b.obj.file
		}
		as, bs := a.obj.site.Span, b.obj.site.Span
		if as.StartLine != bs.StartLine {
			return as.StartLine < bs.StartLine
		}
		if as.StartColumn != bs.StartColumn {
			return as.StartColumn < bs.StartColumn
		}
		return strings.Join(a.path, " ") < strings.Join(b.path, " ")
	})
	for _, n := range nodes {
		n.identity = p.emitCommand(n, unproven, matching)
	}
	sort.SliceStable(nodes, func(i, j int) bool {
		a, b := nodes[i], nodes[j]
		if a.edgeAt.file != b.edgeAt.file {
			return a.edgeAt.file < b.edgeAt.file
		}
		if a.edgeSpan.StartLine != b.edgeSpan.StartLine {
			return a.edgeSpan.StartLine < b.edgeSpan.StartLine
		}
		return a.edgeSpan.StartColumn < b.edgeSpan.StartColumn
	})
	for _, n := range nodes {
		if n.parent != nil && n.parent.identity != "" && n.identity != "" {
			p.b.Subcommand(n.parent.identity, n.identity, n.edgeAt.file, n.edgeSpan)
		}
	}
	sort.SliceStable(diags, func(i, j int) bool {
		if diags[i].file != diags[j].file {
			return diags[i].file < diags[j].file
		}
		return diags[i].message < diags[j].message
	})
	for _, d := range diags {
		p.b.Diagnose(d.file, d.severity, d.code, d.message)
	}
}

// emitCommand claims one command node.
func (p *goPass) emitCommand(n *goCmdNode, unproven map[string]map[string]bool, matching map[string]bool) string {
	o := n.obj
	module := p.moduleOf(o.file)
	// Library code the repository holds or names (a vendor directory, a
	// replace): every claim rests on EA-2, or none is made (RG A4).
	subRead, sub := p.substituted(o.file, goCobra)
	if sub && (subRead == "" || !p.goSetAdmitted("cobra", "EA-2")) {
		return ""
	}
	ownerID, ownerName := p.owner(o.at.rec)
	c := Command{Site: Site{File: o.file, Owner: ownerID, OwnerName: ownerName, Span: o.site.Span, Hash: o.site.Hash}, Row: "ECB-K1", Path: n.path,
		Framework: "cobra", Program: n.program, Conditional: n.conditional, Extra: map[string]any{}}
	// Attributes (ECB-R1).
	unknown := map[string]bool{}
	for k, v := range o.unknown {
		unknown[k] = v
	}
	for _, s := range o.allStores() {
		switch s.field {
		case "Aliases":
			unknown["aliases"] = true
		case "Hidden":
			unknown["hidden"] = true
		case "Deprecated":
			unknown["deprecated"] = true
		}
	}
	for _, f := range []string{"Aliases", "Hidden", "Deprecated"} {
		if unproven[module][f] {
			unknown[strings.ToLower(f)] = true
		}
	}
	if len(o.aliases) > 0 || o.hidden || o.deprecated || len(unknown) > 0 {
		p.b.Tag("ECB-R1")
	}
	if !unknown["aliases"] {
		c.Aliases = o.aliases
	}
	c.Hidden = o.hidden && !unknown["hidden"]
	c.Deprecated = o.deprecated && !unknown["deprecated"]
	for _, k := range []string{"aliases", "hidden", "deprecated"} {
		if unknown[k] {
			c.Extra[k+"_unknown"] = true
		}
	}
	// Handler (ECB-H1..H3).
	var runnableUnknown bool
	c.Handler, c.Runnable, runnableUnknown = p.commandHandler(o, unproven[module][goFieldRun] || unproven[module][goFieldRunE])
	if runnableUnknown {
		c.Extra["runnable_unknown"] = true
	}
	rootAssumes, rootRead := map[string]bool{}, ""
	if n.root {
		if matching[module] {
			c.Extra["matching_unread"] = true
		}
		p.defaultCommands(o, &c, unproven[module], rootAssumes, &rootRead, matching[module])
	}
	// The inferred tier (EA-5): a registration conditional only through
	// calls of code outside the repository is unconditional under EA-5.
	// A startup check the rows do not evaluate (a group check whose
	// inputs they do not trace, an audited call's check: P5) leaves the
	// handler unproven in the fact tier and holds under EA-3 in the
	// inferred tier; a check proven to fail refuses in both tiers.
	assumes := map[string]bool{}
	handler, runnable := c.Handler, c.Runnable
	refused := n.duplicate || n.uncertain || n.flagClash || n.prog != nil && (n.prog.fixed || n.prog.failed || n.prog.checks == goCheckFail)
	checked := n.mergeUnproven || n.prog != nil && (n.prog.unproven || n.prog.checks == goCheckUnproven)
	if refused {
		handler = Handler{Kind: HandlerUnproven}
	}
	// Dispatch (EA-6; T104 verification VF2, B1; developer decision
	// 2026-12-08, as for TypeScript): which function runs for a command's
	// path, and whether the command runs anything, rest on cobra parsing
	// the arguments the program's user gave. Code outside the repository
	// may rewrite os.Args before Execute*, so the fact tier claims the
	// command's existence, path, aliases, hidden and deprecated flags and
	// conditionality only (`handler: unproven`, `runnable_unknown`). The
	// inferred tier states `runnable` and the handler under EA-6 (a
	// handler a startup check the rows do not evaluate guards also under
	// EA-3; a check proven to fail, or a write of the arguments visible in
	// the repository, refuses the handler in both tiers). Each part is
	// claimed in the inferred tier only when its sets are admitted for
	// cobra (D3); otherwise it stays as the fact tier states it.
	c.Handler, c.Runnable = Handler{Kind: HandlerUnproven}, false
	c.Extra["runnable_unknown"] = true
	ea6 := p.goSetAdmitted("cobra", "EA-6")
	stateRunnable := ea6 && !runnableUnknown
	stateHandler := ea6 && handler.Kind != HandlerUnproven && (!checked || p.goSetAdmitted("cobra", "EA-3"))
	if stateRunnable || stateHandler {
		assumes["EA-6"] = true
	}
	if stateHandler && checked {
		assumes["EA-3"] = true
	}
	if n.conditional && !n.condEA5 && (n.prog == nil || !n.prog.ea5Unsafe) && p.goSetAdmitted("cobra", "EA-5") {
		assumes["EA-5"] = true
	}
	if rootAssumes["EA-2"] {
		if p.goSetAdmitted("cobra", "EA-2") {
			assumes["EA-2"] = true
		} else {
			// The fact tier: the implicit commands are not claimed.
			delete(c.Extra, "default_commands")
			c.VersionBasis = BasisUnknown
		}
	}
	if sub {
		assumes["EA-2"], rootRead = true, subRead
	}
	if in, ok := p.goInference("cobra", assumes, rootRead); ok {
		c.Inference = in
		if assumes["EA-5"] {
			c.Conditional = false
		}
		if stateRunnable {
			c.Runnable = runnable
			delete(c.Extra, "runnable_unknown")
		}
		if stateHandler {
			c.Handler = handler
		}
	} else if assumes["EA-2"] {
		// Not reached: every set named above is admitted.
		delete(c.Extra, "default_commands")
		c.VersionBasis = BasisUnknown
	}
	if len(c.Extra) == 0 {
		c.Extra = nil
	}
	return p.b.Command(c)
}

// commandHandler decides the handler of an object and whether it is
// runnable; a handler store the pass cannot place (outside the creating
// function's straight-line part after the creation, or after the root
// event) leaves the handler unproven and runnability unknown (runnable
// then says whether the literal sets a handler).
func (p *goPass) commandHandler(o *goObj, unprovenStore bool) (Handler, bool, bool) {
	at := o.at
	runE, run := o.runEField, o.runField
	unproven := unprovenStore
	for _, s := range o.allStores() {
		if s.field != goFieldRun && s.field != goFieldRunE {
			continue
		}
		p.b.Tag("ECB-H3")
		made, span := s.obj.created()
		placed := false
		if s.at.rec != nil && made.rec != nil && s.at.rec == made.rec {
			straight, dead := s.at.rec.placement(s.at.block, s.at.pos, span, p.kindExits("cobra", s.at.rec))
			placed = straight && !dead
		}
		if !placed {
			unproven = true
			continue
		}
		v := s.value
		if p.isNil(s.at, v) {
			v = nil
		}
		if s.field == goFieldRunE {
			runE = v
		} else {
			run = v
		}
		at = s.at
	}
	value := runE
	if value == nil {
		value = run
	}
	switch {
	case unproven:
		return Handler{Kind: HandlerUnproven}, o.runEField != nil || o.runField != nil, true
	case value == nil:
		p.b.Tag("ECB-H1")
		return Handler{Kind: HandlerNone}, false, false
	case value.Kind == facts.GoFuncLit:
		p.b.Tag("ECB-H2")
		return Handler{Kind: HandlerInline}, true, false
	}
	h := p.handler(at, value, "ECB-H1")
	if h.Kind != HandlerFunction {
		p.b.Tag("ECB-H1")
	}
	return h, true, false
}

// defaultCommands applies ECB-R2 to a root (marks are the module's P1
// marks). cobra adds help when the root has subcommands (v1.0.0 and
// later); the completion command from v1.2.0 when the root has
// subcommands and from v1.9.0 also on demand without (P5: versions read
// v1.0.0 to v1.10.2).
//
// With a matching mode the module may enable (ECB-U1: prefix matching,
// case-insensitive matching, a normalization function) a word may reach
// a child whose name or alias differs from it: cobra's findNext matches
// names and aliases with strings.EqualFold under EnableCaseInsensitive
// (command.go:1928 at v1.10.2) and InitDefaultCompletionCmd tests
// aliases the same way, so a child whose name or alias equals help or
// completion only up to case leaves that implicit command unknown (T104
// verification VF, A4). Prefix matching tries exact names and aliases
// first, so it changes no word that names a command exactly.
func (p *goPass) defaultCommands(o *goObj, c *Command, marks map[string]bool, assumes map[string]bool, versionRead *string, folded bool) {
	p.b.Tag("ECB-R2")
	if o.helpSet() || o.removed() || o.completion() < 0 || marks["help"] || marks["completion"] || marks["children"] || marks["unseen"] {
		return
	}
	version, known := p.requirement(o.file, goCobra)
	status, read := goAdmit(goCobra, version)
	if !known || status == goOutside {
		c.VersionBasis = BasisUnknown
		return
	}
	hasChild, unprovenChild, completion, help := false, false, false, false
	// A child whose name or aliases are not proven, or a conditional one
	// named or aliased completion (or help), decides the completion
	// command (or which command the word help reaches) in some runs (A8;
	// RG A5: a user child named or aliased help is found first by
	// cobra's findNext, so the implicit help is unreachable).
	completionUnknown := marks[goFieldUse] || marks["Aliases"]
	helpUnknown := completionUnknown
	for _, ch := range o.allChildren() {
		if !ch.dead && !ch.self {
			switch {
			case ch.obj == nil || ch.obj.name == "" || p.escaped(ch.obj) || ch.obj.unknown["aliases"]:
				completionUnknown = true
			case ch.conditional && (ch.obj.name == "completion" || slices.Contains(ch.obj.aliases, "completion")):
				completionUnknown = true
			}
			switch {
			case ch.obj == nil || ch.obj.name == "" || p.escaped(ch.obj) || ch.obj.unknown["aliases"]:
				helpUnknown = true
			case ch.conditional && (ch.obj.name == "help" || slices.Contains(ch.obj.aliases, "help")):
				helpUnknown = true
			}
			for _, s := range ch.obj.allStoresOrNil() {
				if s.field == goFieldUse || s.field == "Aliases" {
					completionUnknown, helpUnknown = true, true
				}
			}
			if folded && ch.obj != nil {
				for _, w := range append([]string{ch.obj.name}, ch.obj.aliases...) {
					if w != "help" && strings.EqualFold(w, "help") {
						helpUnknown = true
					}
					if w != "completion" && strings.EqualFold(w, "completion") {
						completionUnknown = true
					}
				}
			}
		}
		switch {
		case ch.dead:
		case ch.obj == nil || ch.self:
			unprovenChild = true
		case ch.conditional:
			unprovenChild = true
		default:
			hasChild = true
			if ch.obj.name == "completion" {
				completion = true
			}
			for _, a := range ch.obj.aliases {
				completion = completion || a == "completion"
			}
			help = help || ch.obj.name == "help" || slices.Contains(ch.obj.aliases, "help")
		}
	}
	if !hasChild && unprovenChild {
		return
	}
	var list []any
	if hasChild {
		if helpUnknown {
			return
		}
		if !help {
			list = append(list, "help")
		}
	}
	if o.completion() == 0 && !completion && (goVersionIn(version, 1, 9, 1, 11) || hasChild && goVersionIn(version, 1, 2, 1, 9)) {
		if completionUnknown {
			return
		}
		list = append(list, "completion")
	}
	if list == nil {
		list = []any{}
	}
	c.Extra["default_commands"] = list
	c.VersionBasis = BasisManifestRange
	if status == goInLine {
		// A release inside an audited line that was not read: the
		// implicit commands hold under EA-2 (versionRead), or are not
		// claimed.
		assumes["EA-2"], *versionRead = true, read
	}
}

// goVersionIn reports vMAJOR.MINOR... at least lo and below hi
// (major.minor pairs).
func goVersionIn(v string, loMajor, loMinor, hiMajor, hiMinor int) bool {
	parts := strings.SplitN(strings.TrimPrefix(v, "v"), ".", 3)
	if len(parts) < 2 {
		return false
	}
	ma, err1 := strconv.Atoi(parts[0])
	mi, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return false
	}
	atLeast := ma > loMajor || ma == loMajor && mi >= loMinor
	below := ma < hiMajor || ma == hiMajor && mi < hiMinor
	return atLeast && below
}

// ---------------------------------------------------------------- MCP

// goSDKModule names the module of each SDK library.
var goSDKModule = map[string]string{
	goLibGo: "github.com/modelcontextprotocol/go-sdk",
	goLibM3: "github.com/mark3labs/mcp-go",
}

// goJSONSchema is the schema package go-sdk tools use.
const goJSONSchema = "github.com/google/jsonschema-go/jsonschema"

// goServer is a proven server value: its library and, for a call site or
// a declared value, a key ("" when the identity is not proven). A key
// starting "name:" is a creation site (a local or var bound once to a
// constructor call); panics marks a constructor call that panics.
type goServer struct {
	lib    string
	key    string
	panics bool
	// holder is the variable key (or "field:"+name) of the name holding
	// the server, whose occurrences must be closed (P1').
	holder string
	goOrigin
}

// goOrigin is what the pass reads of the constructions a server value may
// come from (EMG-K1: every path that proves a server reads the options of
// the constructions it proves, joined). unchecked marks a go-sdk
// constructor whose checks are not proven to pass (P5); middleware and
// hooks mark options that may change the handler that runs or the
// listing (P8); optionsUnread marks a mark3labs option of the server
// package the audit does not list (it may do anything: no assumption
// covers it). A construction the pass does not prove, or options it does
// not read (a spread, a value that is no call of a server option), leave
// middleware and hooks unknown: both set (EMG-H1: handler unproven in the
// fact tier, EA-4 in the inferred tier), and for go-sdk the checks.
type goOrigin struct {
	unchecked, middleware, hooks, optionsUnread bool
}

// join adds the options of another construction the value may come from.
func (o *goOrigin) join(x goOrigin) {
	o.unchecked = o.unchecked || x.unchecked
	o.middleware = o.middleware || x.middleware
	o.hooks = o.hooks || x.hooks
	o.optionsUnread = o.optionsUnread || x.optionsUnread
}

// goUnknownOrigin is the origin of a server of lib whose construction is
// not proven.
func goUnknownOrigin(lib string) goOrigin {
	return goOrigin{unchecked: lib == goLibGo, middleware: true, hooks: true}
}

// tooDeep reports the depth limit of the server rules: an origin read there
// is not kept, since it may be known when asked from nearer.
func (p *goPass) tooDeep(depth int) bool {
	if depth > goMaxDepth {
		p.origins.cut = true
		return true
	}
	return false
}

// server evaluates a value to a server (EMG-K1).
func (p *goPass) server(at goAt, e *facts.GoExpr, depth int) (goServer, bool) {
	if e == nil || p.tooDeep(depth) {
		return goServer{}, false
	}
	switch e.Kind {
	case facts.GoCall:
		// A call site is one server; its key is the name bound to it
		// (set by the caller), "" for a call used in place.
		c := callee(*e)
		if p.isLib(at, c, goSDK, "NewServer") {
			// NewServer panics on a nil Implementation (server.go:233);
			// its other checks pass only for the literal forms P5 reads.
			s := goServer{lib: goLibGo, panics: len(e.Args) > 0 && p.isNil(at, &e.Args[0])}
			s.unchecked = !p.newServerChecked(at, e)
			return s, true
		}
		if p.isLib(at, c, goM3Server, "NewMCPServer") {
			s := goServer{lib: goLibM3}
			s.goOrigin = p.m3Options(at, e)
			return s, true
		}
		return goServer{}, false
	case facts.GoIdentifier:
		if r := at.scope(e.Name); r != nil {
			for j, prm := range r.f.Params {
				if prm.Name == e.Name {
					if lib := p.serverType(r.at(0), &prm.Type); lib != "" {
						s := goServer{lib: lib, key: fmt.Sprintf("param:%s#%d:%s", r.file, r.index, e.Name), holder: p.declaringKey(at, e.Name)}
						k, origin, known := p.paramOrigin(r, j, lib, depth)
						switch {
						case known && !p.assignedIn(r, e.Name):
							// Every call passes a proven server; one
							// creation site when k is set.
							s.goOrigin = origin
							if k != "" {
								s.key = k
							}
						default:
							s.goOrigin = goUnknownOrigin(lib)
						}
						return s, true
					}
					return goServer{}, false
				}
			}
			if r.f.Receiver != nil && r.f.Receiver.Name == e.Name {
				return goServer{}, false
			}
		}
		v, vat, idx, bound := p.value(at, e.Name)
		if bound && idx == 0 {
			if s, ok := p.server(vat, v, depth+1); ok {
				if s.key == "" && v.Kind == facts.GoCall {
					s.key = "name:" + p.declaringKey(at, e.Name)
				}
				if s.holder == "" {
					s.holder = p.declaringKey(at, e.Name)
				}
				return s, true
			}
		}
		if t, ok := p.typeOf(at, e, depth+1); ok && t.lib != "" {
			if lib := goServerLib(t); lib != "" {
				s := goServer{lib: lib, holder: p.declaringKey(at, e.Name)}
				// A local or var bound to the result of a module function:
				// the constructions its returns prove; any other value (a
				// var declared without one, a dependency's result): not
				// proven.
				s.goOrigin = goUnknownOrigin(lib)
				if bound && idx == 0 && v.Kind == facts.GoCall {
					if origin, known := p.returnOrigin(vat, v, lib, depth+1); known {
						s.goOrigin = origin
					}
				}
				return s, true
			}
		}
	case facts.GoSelector:
		if owner, ok := p.typeOf(at, e.Object, depth+1); ok && owner.lib == "" {
			if t, ok := p.fieldType(owner, e.Name); ok {
				if lib := goServerLib(t); lib != "" {
					// A field is one server only through one proven owner
					// value (P2, R9), and only between stores to it (A10).
					s := goServer{lib: lib, holder: "field:" + e.Name}
					if key := p.ownerKey(at, e.Object); key != "" {
						s.key = p.fieldGeneration(at, e, "field:"+key+"."+e.Name)
					}
					s.goOrigin = goUnknownOrigin(lib)
					if origin, known := p.fieldOrigin(at, owner, e.Name, lib, depth+1); known {
						s.goOrigin = origin
					}
					return s, true
				}
			}
		}
	}
	return goServer{}, false
}

// paramOrigin reads a declaration's parameter j of a server type of lib
// through the calls of the declaration (EMG-K1): known when there is at
// least one call, every call of the declaration's name in the module
// (GoFacts.Names: a function's name in its package and through its
// package's import path, a method's selector name anywhere) is one the
// pass resolves to the declaration, no other use of the name exists (a
// function or method value), and every call passes a proven server of lib;
// the origin joins theirs. key is the creation site every call passes (""
// when they pass different ones or a value of unproven identity). The
// calls are those of the module's non-test files, and for a declaration of
// a test file also those of the test files of its directory (its test
// build).
func (p *goPass) paramOrigin(r *goRec, j int, lib string, depth int) (key string, origin goOrigin, known bool) {
	if r != r.decl || r.f.Name == "" || p.tooDeep(depth) {
		return "", origin, false
	}
	// A cycle through the parameter adds no construction.
	a := p.origins.ask(goOriginKey{rec: r, param: j + 1, lib: lib}, goOriginEntry{known: true}, goNever, func() goOriginEntry {
		key, origin, known := p.readParamOrigin(r, j, lib, depth)
		return goOriginEntry{key: key, origin: origin, known: known}
	})
	return a.key, a.origin, a.known
}

// readParamOrigin is paramOrigin's reading of the calls.
func (p *goPass) readParamOrigin(r *goRec, j int, lib string, depth int) (key string, origin goOrigin, known bool) {
	inBuild := func(file string) bool {
		return !goTest(file) || goTest(r.file) && path.Dir(file) == path.Dir(r.file)
	}
	// The calls and other uses of the name in the module (every Go file,
	// captured or not).
	base := p.moduleOf(r.file)
	importPath := ""
	if b, module := golang.ModuleAt(r.file, p.modules); module != "" {
		importPath = module
		if rel := strings.TrimPrefix(strings.TrimPrefix(path.Dir(r.file), b), "/"); rel != "" && path.Dir(r.file) != "." {
			importPath += "/" + rel
		}
	}
	total := 0
	for file, f := range p.files {
		if f.Go == nil || !strings.HasSuffix(file, ".go") || !inBuild(file) || p.moduleOf(file) != base || !goBuilt(file, f) {
			continue
		}
		var keys []string
		switch {
		case r.f.Receiver != nil:
			keys = []string{"." + r.f.Name}
		case path.Dir(file) == path.Dir(r.file):
			keys = []string{r.f.Name}
		default:
			keys = []string{"imp:" + importPath + "." + r.f.Name}
		}
		for _, k := range keys {
			if u, ok := f.Go.Names[k]; ok {
				if u.Values > 0 {
					return "", origin, false
				}
				total += u.Calls
			}
		}
	}
	single, calls := true, 0
	for _, file := range p.order {
		if !inBuild(file) {
			continue
		}
		for _, x := range p.records[file] {
			for i := range x.f.Calls {
				c := &x.f.Calls[i]
				at := x.atPos(c.Block, c.Span)
				if p.funcDecl(at, callee(c.Call)) != r {
					continue
				}
				if j >= len(c.Call.Args) || c.Call.Args[len(c.Call.Args)-1].Kind == facts.GoSpread {
					return "", origin, false
				}
				srv, ok := p.server(at, &c.Call.Args[j], depth+1)
				if !ok || srv.lib != lib {
					return "", origin, false
				}
				calls++
				origin.join(srv.goOrigin)
				if !strings.HasPrefix(srv.key, "name:") || key != "" && key != srv.key {
					single = false
				}
				key = srv.key
			}
		}
	}
	if calls == 0 || calls != total {
		return "", origin, false
	}
	if !single || r.f.Receiver != nil {
		// A method's parameter proves the construction only, not one
		// server.
		key = ""
	}
	return key, origin, true
}

// serverValue reads a value written where a server of lib is held (a
// field, a return, an argument): a proven server, or a call of a module
// function or method whose returns are (returnOrigin).
func (p *goPass) serverValue(at goAt, v *facts.GoExpr, lib string, depth int) (goOrigin, bool) {
	if srv, ok := p.server(at, v, depth); ok {
		return srv.goOrigin, srv.lib == lib
	}
	if v.Kind == facts.GoCall {
		return p.returnOrigin(at, v, lib, depth)
	}
	return goOrigin{}, false
}

// returnOrigin reads the result of a call of a module function or method
// whose first declared result is a server of lib (EMG-K1): known when
// every return of the declaration (outside its function literals) returns
// a proven server of lib or nil, and at least one returns a server; the
// origin joins theirs.
func (p *goPass) returnOrigin(at goAt, call *facts.GoExpr, lib string, depth int) (goOrigin, bool) {
	var origin goOrigin
	d := p.funcDecl(at, callee(*call))
	if d == nil || d != d.decl || len(d.f.Results) == 0 || p.serverType(d.at(0), &d.f.Results[0].Type) != lib || p.tooDeep(depth) {
		return origin, false
	}
	a := p.origins.ask(goOriginKey{rec: d, lib: lib}, goOriginEntry{known: true}, goNever, func() goOriginEntry {
		origin, known := p.readReturnOrigin(d, lib, depth)
		return goOriginEntry{origin: origin, known: known}
	})
	return a.origin, a.known
}

// readReturnOrigin is returnOrigin's reading of a declaration's returns.
func (p *goPass) readReturnOrigin(d *goRec, lib string, depth int) (goOrigin, bool) {
	var origin goOrigin
	servers := 0
	for i := range d.f.Returns {
		ret := &d.f.Returns[i]
		if len(ret.Values) == 0 || len(ret.Values) != len(d.f.Results) {
			// A bare return of named results, or a call returning them.
			return origin, false
		}
		v := &ret.Values[0]
		if p.isNil(d.atPos(ret.Block, ret.Span), v) {
			continue
		}
		o, ok := p.serverValue(d.atPos(ret.Block, ret.Span), v, lib, depth+1)
		if !ok {
			return origin, false
		}
		servers++
		origin.join(o)
	}
	return origin, servers > 0
}

// fieldOrigin reads a struct field of a module type holding a server of
// lib through its writes (EMG-K1): every selector store to a field of
// that name (any owner: conservative) and every keyed element of that name
// in a literal of the struct type (or of an elided type), in the module's
// non-test files, and for a test file's value also in the test files of
// its directory. Known when there is at least one write, every write is a
// proven server of lib or nil, no literal of the struct type has
// positional elements, the field's address is never taken, and no file the
// payload does not capture names the field (GoFacts.Names); the origin
// joins the writes'.
func (p *goPass) fieldOrigin(at goAt, owner goType, field, lib string, depth int) (goOrigin, bool) {
	var origin goOrigin
	if len(owner.files) == 0 || p.tooDeep(depth) {
		return origin, false
	}
	dir := path.Dir(owner.files[0])
	testDir := ""
	if goTest(at.file) {
		testDir = path.Dir(at.file)
	}
	// A cycle through the field adds no construction.
	a := p.origins.ask(goOriginKey{lib: lib, field: strings.Join([]string{dir, owner.name, field, testDir}, "\x00")}, goOriginEntry{known: true}, goNever, func() goOriginEntry {
		origin, known := p.readFieldOrigin(owner, dir, testDir, field, lib, depth)
		return goOriginEntry{origin: origin, known: known}
	})
	return a.origin, a.known
}

// readFieldOrigin is fieldOrigin's reading of the module's writes.
func (p *goPass) readFieldOrigin(owner goType, dir, testDir, field, lib string, depth int) (goOrigin, bool) {
	var origin goOrigin
	known, writes := true, 0
	add := func(wat goAt, v *facts.GoExpr) {
		if !known || p.isNil(wat, v) {
			return
		}
		o, ok := p.serverValue(wat, v, lib, depth+1)
		if !ok {
			known = false
			return
		}
		writes++
		origin.join(o)
	}
	sameType := func(wat goAt, t *facts.GoExpr) bool {
		nt, ok := p.namedType(wat, t)
		return ok && nt.lib == "" && nt.name == owner.name && len(nt.files) > 0 && path.Dir(nt.files[0]) == dir
	}
	var walk func(wat goAt, x *facts.GoExpr, d int)
	walk = func(wat goAt, x *facts.GoExpr, d int) {
		if x == nil || !known || d > 64 {
			return
		}
		switch x.Kind {
		case facts.GoUnary:
			if x.Value == "&" && x.Object != nil && x.Object.Kind == facts.GoSelector && x.Object.Name == field {
				known = false
				return
			}
		case facts.GoComposite:
			ours := x.Type != nil && sameType(wat, x.Type)
			for i := range x.Elements {
				el := &x.Elements[i]
				switch {
				case ours && el.Key == nil:
					known = false
					return
				case (ours || x.Type == nil) && el.Key != nil && el.Key.Kind == facts.GoIdentifier && el.Key.Name == field:
					add(wat, &el.Value)
				}
			}
		}
		walk(wat, x.Object, d+1)
		walk(wat, x.Callee, d+1)
		walk(wat, x.Left, d+1)
		walk(wat, x.Right, d+1)
		for i := range x.Args {
			walk(wat, &x.Args[i], d+1)
		}
		for i := range x.Elements {
			walk(wat, &x.Elements[i].Value, d+1)
		}
	}
	for file, f := range p.files {
		if f.Go == nil || f.Go.Entry != nil && !f.Go.Entry.Lite || goTest(file) || !strings.HasSuffix(file, ".go") || !goBuilt(file, f) {
			continue
		}
		if base, module := golang.ModuleAt(file, p.modules); module == "" || base != p.moduleOf(owner.files[0]) {
			continue
		}
		if u, ok := f.Go.Names["."+field]; ok && u.Values > 0 {
			known = false
		}
	}
	for _, file := range p.order {
		if !known {
			break
		}
		if goTest(file) && path.Dir(file) != testDir {
			continue
		}
		fat := goAt{file: file}
		for _, v := range p.files[file].Go.Entry.Vars {
			for i := range v.Values {
				walk(fat, &v.Values[i], 0)
			}
		}
		for _, u := range p.files[file].Go.Entry.Uses {
			if u.Addr && len(u.Path) > 0 && u.Path[len(u.Path)-1] == field {
				known = false
			}
		}
		for _, r := range p.records[file] {
			for i := range r.f.Stores {
				s := &r.f.Stores[i]
				sat := r.atPos(s.Block, s.Span)
				if s.Target.Kind == facts.GoSelector && s.Target.Name == field {
					add(sat, &s.Value)
				}
				walk(sat, &s.Target, 0)
				walk(sat, &s.Value, 0)
			}
			for i := range r.f.Bindings {
				b := &r.f.Bindings[i]
				for j := range b.Values {
					walk(r.atPos(b.Block, b.Span), &b.Values[j], 0)
				}
			}
			for i := range r.f.Calls {
				c := &r.f.Calls[i]
				walk(r.atPos(c.Block, c.Span), &c.Call, 0)
			}
			for i := range r.f.Returns {
				ret := &r.f.Returns[i]
				for j := range ret.Values {
					walk(r.atPos(ret.Block, ret.Span), &ret.Values[j], 0)
				}
			}
			for _, u := range r.f.Uses {
				if u.Addr && len(u.Path) > 0 && u.Path[len(u.Path)-1] == field {
					known = false
				}
				if u.Key == field && len(u.Path) == 0 && u.Type != nil && sameType(r.atPos(0, u.Span), u.Type) {
					add(r.atPos(0, u.Span), &facts.GoExpr{Kind: facts.GoIdentifier, Name: u.Name})
				}
			}
		}
	}
	return origin, known && writes > 0
}

// goOriginKey is what may hold a server of lib: a declaration's result, its
// parameter (param is 1 + its index) or a struct field.
type goOriginKey struct {
	rec        *goRec
	param      int
	field, lib string
}

// goOriginEntry is the answer about one: the creation site when every call
// passes the same (a parameter), and the constructions it may come from.
type goOriginEntry struct {
	key    string
	origin goOrigin
	known  bool
}

// goNever keeps no origin before its question is answered: one read at the
// depth limit may be known when asked from nearer.
func goNever(goOriginEntry) bool { return false }

// fieldGeneration keys a field holding a server by the stores to it in the
// registering function before the registration (A10: a store ends the
// identity, as a rebinding ends a local's). A store of a constructor call
// in the straight-line part is a new creation site; a store in a branch
// leaves the identity unproven ("").
func (p *goPass) fieldGeneration(at goAt, e *facts.GoExpr, base string) string {
	if at.rec == nil {
		return base
	}
	n := 0
	created := false
	for _, r := range p.records[at.file] {
		inside := false
		for x := r; x != nil; x = x.parent {
			inside = inside || x == at.rec
		}
		if !inside {
			continue
		}
		for i := range r.f.Stores {
			s := &r.f.Stores[i]
			t := s.Target
			if t.Kind != facts.GoSelector || t.Name != e.Name || !goSameExpr(t.Object, e.Object) || !goEndsBefore(s.Span, at.pos) {
				continue
			}
			if r != at.rec || !r.straight(s.Block, s.Span) {
				return ""
			}
			n++
			c := callee(s.Value)
			created = s.Value.Kind == facts.GoCall && (p.isLib(r.at(s.Block), c, goSDK, "NewServer") || p.isLib(r.at(s.Block), c, goM3Server, "NewMCPServer"))
		}
	}
	if n == 0 {
		return base
	}
	if created {
		return fmt.Sprintf("name:%s#%d", base, n)
	}
	return fmt.Sprintf("%s#%d", base, n)
}

// goSameExpr reports two names or selector chains written alike.
func goSameExpr(a, b *facts.GoExpr) bool {
	for a != nil && b != nil {
		if a.Kind != b.Kind || a.Name != b.Name {
			return false
		}
		if a.Kind == facts.GoIdentifier {
			return true
		}
		if a.Kind != facts.GoSelector {
			return false
		}
		a, b = a.Object, b.Object
	}
	return false
}

// newServerChecked reports a go-sdk NewServer call whose checks are
// proven to pass (P5, server.go:231-292): a literal Implementation and
// options nil or a literal without PageSize (or a non-negative literal),
// with both or neither of the subscribe handlers, without
// SupportedProtocolVersions.
func (p *goPass) newServerChecked(at goAt, e *facts.GoExpr) bool {
	if len(e.Args) != 2 {
		return false
	}
	lit := func(x *facts.GoExpr, typ string) (*facts.GoExpr, goAt, bool) {
		xat := at
		if x.Kind == facts.GoIdentifier {
			v, vat, idx, ok := p.value(at, x.Name)
			if !ok || idx != 0 || !p.closed("literal", p.declaringKey(at, x.Name), func(o goOcc) bool { return o.kind == "arg" }) {
				return nil, at, false
			}
			x, xat = v, vat
		}
		if p.isNil(xat, x) {
			return nil, xat, true
		}
		c := composite(x)
		if c == nil || x.Kind != facts.GoUnary || !p.isLib(xat, c.Type, goSDK, typ) {
			return nil, xat, false
		}
		return c, xat, true
	}
	impl, _, ok := lit(&e.Args[0], "Implementation")
	if !ok || impl == nil {
		return false
	}
	opts, _, ok := lit(&e.Args[1], "ServerOptions")
	if !ok {
		return false
	}
	if opts == nil {
		return true
	}
	_, sub := element(opts, "SubscribeHandler")
	_, unsub := element(opts, "UnsubscribeHandler")
	if sub != unsub {
		return false
	}
	if _, ok := element(opts, "SupportedProtocolVersions"); ok {
		return false
	}
	if v, ok := element(opts, "PageSize"); ok && (v.Kind != facts.GoNumber || strings.HasPrefix(v.Value, "-")) {
		return false
	}
	return true
}

// goM3HarmlessOptions are the NewMCPServer options that change neither
// the listed tools nor the handler that runs (the T104 source audit, internal;
// Revision 2).
var goM3HarmlessOptions = func() map[string]bool {
	m := map[string]bool{}
	for _, n := range strings.Fields(`WithRecovery WithInputSchemaValidation WithStrictInputSchemaDefault WithOutputSchemaValidation
		WithToolResultSizeLimit WithPaginationLimit WithCacheHints WithMethodCacheHints WithToolCapabilities WithPromptCapabilities
		WithResourceCapabilities WithTaskCapabilities WithTaskHooks WithMaxConcurrentTasks WithLogging WithElicitation WithRoots
		WithInstructions WithCompletions WithExperimental WithExtensions WithIcons WithTitle WithDescription WithWebsiteURL
		WithLegacyServerInitiatedRequests WithPromptCompletionProvider WithResourceCompletionProvider WithResourceHandlerMiddleware
		WithResourceRecovery WithPromptHandlerMiddleware WithToolFilter`) {
		m[n] = true
	}
	return m
}()

// m3Options reads a NewMCPServer call's options (P8, EMG-K1): tool
// handler middleware changes the handler; hooks may change the listing
// and the handler; a function of the server package the audit does not
// list may do anything (optionsUnread: refused in both tiers). Options the
// pass does not read (a spread, a value that is no call of a function of
// the server package) leave middleware and hooks unknown (EMG-H1: EA-4 in
// the inferred tier). WithToolFilter is EMG-U1.
func (p *goPass) m3Options(at goAt, e *facts.GoExpr) goOrigin {
	var o goOrigin
	for i := 2; i < len(e.Args); i++ {
		x := &e.Args[i]
		c := callee(*x)
		if x.Kind != facts.GoCall || c == nil || c.Kind != facts.GoSelector {
			o.join(goUnknownOrigin(goLibM3))
			continue
		}
		imp, ok := p.pkg(at, c.Object)
		switch {
		case !ok || imp.path != goM3Server:
			o.join(goUnknownOrigin(goLibM3))
		case c.Name == "WithToolHandlerMiddleware":
			o.middleware = true
		case c.Name == "WithHooks":
			o.middleware, o.hooks = true, true
		case !goM3HarmlessOptions[c.Name]:
			o.middleware, o.hooks, o.optionsUnread = true, true, true
		}
	}
	return o
}

// ownerKey names one proven value holding a struct: the receiver of one
// method record, one parameter of one function record, or a local or
// package var bound once; "" otherwise.
func (p *goPass) ownerKey(at goAt, e *facts.GoExpr) string {
	if e == nil || e.Kind != facts.GoIdentifier {
		return ""
	}
	if r := at.scope(e.Name); r != nil {
		if r.f.Receiver != nil && r.f.Receiver.Name == e.Name {
			if p.shadowedBelow(at, r, e.Name) || p.assignedIn(r, e.Name) {
				return ""
			}
			return fmt.Sprintf("recv:%s#%d", r.file, r.index)
		}
		for _, prm := range r.f.Params {
			if prm.Name == e.Name {
				if p.assignedIn(r, e.Name) {
					return ""
				}
				return fmt.Sprintf("param:%s#%d:%s", r.file, r.index, e.Name)
			}
		}
	}
	if _, _, idx, ok := p.value(at, e.Name); ok && idx == 0 {
		return "value:" + p.declaringKey(at, e.Name)
	}
	return ""
}

// declaringKey names the declaration of a name: the innermost record of
// the chain declaring it, else the package of the file.
func (p *goPass) declaringKey(at goAt, name string) string {
	if r := at.scope(name); r != nil {
		return fmt.Sprintf("%s#%d.%s", r.file, r.index, name)
	}
	return path.Dir(at.file) + "." + name
}

// serverType reports the library of a declared server type.
func (p *goPass) serverType(at goAt, t *facts.GoExpr) string {
	nt, ok := p.namedType(at, t)
	if !ok || t == nil || t.Kind != facts.GoPointer {
		return ""
	}
	return goServerLib(nt)
}

func goServerLib(t goType) string {
	switch {
	case t.lib == goSDK && t.name == "Server":
		return goLibGo
	case t.lib == goM3Server && t.name == "MCPServer":
		return goLibM3
	}
	return ""
}

// goTool is one tool registration.
type goTool struct {
	// inferPanics marks a go-sdk generic registration whose schema
	// inference is proven to fail (inferFails).
	inferPanics bool
	// buildPanics marks one whose inference fails only in the builds
	// that select a failing declaration of a type it reaches (VF A2).
	buildPanics bool
	// schemaRepo marks a go-sdk registration in a module whose build
	// takes jsonschema-go from a module of the repository (the main
	// module or a workspace module carries its path: VF2 A4): the schema
	// checks run code no audited release names, refused in both tiers.
	schemaRepo  bool
	at          goAt
	call        *facts.GoEntryCall
	server      goServer
	module      string
	name        string
	title       string
	readOnly    *bool
	destructive *bool
	handler     Handler
	task        bool
	row         string
	conditional bool
	shadowed    bool
	duplicate   bool
	// errored marks a registration whose program panics at startup (no
	// handler serves it); panicNote is the diagnostic of the registration
	// that panics.
	errored   bool
	panicNote string
	// clashUnread marks a mark3labs registration an unread registration
	// of the other kind may clash with (EMG-P2: handler unproven).
	clashUnread bool
	// candidate marks an EMG-P2 form (a go-sdk registration that panics
	// when it runs).
	candidate bool
	runtime   bool
	// runtimeMay marks a tool whose listing may change at run time
	// through code the rows do not prove harmless (hooks, listing
	// middleware, an escaped server, an unread library form): unknown.
	runtimeMay bool
	// outside marks a module whose SDK requirement is outside the
	// versions read (P5).
	outside bool
	order   int
	// test marks a registration in a test file (P6). unchecked marks a
	// registration-time check not proven passed (P5); escaped a server
	// with an occurrence the audit does not list (P1'); middleware and
	// hooks a server whose handler or listing they may change (P8);
	// unread a server with a registration whose name is not read.
	test, unchecked, escaped, middleware, hooks, unread bool
	// optionsUnread: a server option the audit does not list; guardErrored:
	// an unconditional registration of the server provably panics;
	// condEA5: conditional under EA-5 (GG-150); guardErroredEA5: as
	// guardErrored when the registrations are placed under EA-5.
	optionsUnread, guardErrored, condEA5, guardErroredEA5, mayNotRun bool
	// checkFail: an audited startup check of the module is proven to
	// fail (pflag's definition check).
	checkFail bool
	// versionRead is the audited release an EA-2 record reads (a selected
	// release inside an audited line that was not read).
	versionRead string
}

// toolSpec is a tool definition read from syntax.
type toolSpec struct {
	name                  string
	ok                    bool
	title                 string
	readOnly, destructive *bool
	// schema is the literal input schema: "absent" (no field or nil),
	// "object" (passes go-sdk's checks, P5), "panics" (fails them) or ""
	// (not proven); output is "absent", "ok" or "" likewise.
	schema, output string
	// headerUnknown marks a mark3labs definition whose options may carry
	// an x-mcp-header annotation (P5: AddTools panics on an invalid one).
	headerUnknown bool
}

// goSDKTool reads a go-sdk tool argument (EMG-R1).
func (p *goPass) goSDKTool(at goAt, e *facts.GoExpr) toolSpec {
	var lit *facts.GoExpr
	var litAt goAt
	if c := composite(e); c != nil && p.isLib(at, c.Type, goSDK, "Tool") && e.Kind == facts.GoUnary {
		lit, litAt = c, at
	} else if e.Kind == facts.GoIdentifier {
		if v, vat, idx, ok := p.binding(at, e.Name); ok && idx == 0 {
			if c := composite(v); c != nil && v.Kind == facts.GoUnary && p.isLib(vat, c.Type, goSDK, "Tool") && p.toolClosed(at, e.Name) {
				lit, litAt = c, vat
			}
		}
	}
	if lit == nil {
		return toolSpec{}
	}
	spec := toolSpec{}
	if v, ok := element(lit, "Name"); ok {
		spec.name, spec.ok = p.stringOf(litAt, v, 0)
	}
	spec.schema, spec.output = "absent", "absent"
	if v, ok := element(lit, "InputSchema"); ok {
		spec.schema = p.schemaCheck(litAt, v, true)
	}
	if v, ok := element(lit, "OutputSchema"); ok {
		spec.output = p.schemaCheck(litAt, v, false)
		if spec.output == "object" {
			spec.output = "ok"
		}
	}
	// Tool.Title first (clients prefer it), else Annotations.Title; a
	// non-literal Title leaves the title unknown.
	titleKnown := true
	if v, ok := element(lit, "Title"); ok {
		if v.Kind == facts.GoString {
			spec.title = v.Value
		} else {
			titleKnown = false
		}
	}
	if v, ok := element(lit, "Annotations"); ok {
		if a := composite(v); a != nil && v.Kind == facts.GoUnary && p.isLib(litAt, a.Type, goSDK, "ToolAnnotations") {
			if t, ok := element(a, "Title"); ok && t.Kind == facts.GoString && spec.title == "" && titleKnown {
				spec.title = t.Value
			}
			if r, ok := element(a, "ReadOnlyHint"); ok {
				if b, ok := p.boolOf(litAt, r); ok {
					spec.readOnly = &b
				}
			}
			if d, ok := element(a, "DestructiveHint"); ok && d.Kind == facts.GoCall {
				c := callee(*d)
				if c != nil && c.Kind == facts.GoIdentifier && c.Name == "new" && len(d.Args) == 1 && p.builtin(litAt, "new") {
					arg := d.Args[0]
					if arg.Kind == facts.GoIdentifier && arg.Name == "bool" && p.universe(litAt, "bool") {
						// new(bool) points to the zero value, false (RG2 C1).
						arg = facts.GoExpr{Kind: facts.GoBoolean, Value: "false"}
					}
					if b, ok := p.boolOf(litAt, &arg); ok {
						spec.destructive = &b
					}
				}
			}
		}
	}
	if !titleKnown {
		spec.title = ""
	}
	return spec
}

// goPredeclared are the predeclared non-interface types: no command or
// server.
var goPredeclared = map[string]bool{
	"string": true, "bool": true, "byte": true, "rune": true, "int": true, "int8": true, "int16": true, "int32": true, "int64": true,
	"uint": true, "uint8": true, "uint16": true, "uint32": true, "uint64": true, "uintptr": true, "float32": true, "float64": true,
	"complex64": true, "complex128": true,
}

// goScalarTypes are the predeclared types whose JSON schema is not an
// object (a generic go-sdk AddTool with such an input type panics, R8).
var goScalarTypes = map[string]bool{
	"string": true, "bool": true, "byte": true, "rune": true, "int": true, "int8": true, "int16": true, "int32": true, "int64": true,
	"uint": true, "uint8": true, "uint16": true, "uint32": true, "uint64": true, "uintptr": true, "float32": true, "float64": true,
}

// Provided schemas (go-sdk S1; T104 second review RG2, A3..A5): a tool
// literal's InputSchema or OutputSchema is evaluated only in a closed list
// of accepted shapes, each reproduced exactly at go-sdk v1.8.0-pre.1 to
// v1.9.1 with jsonschema-go v0.4.3 (the release every admitted go-sdk
// requires, goJSONSchemaRead):
//
//   - a `map[string]any` (or `map[string]interface{}`) literal whose every
//     key is a string literal (no constant, no concatenation) of
//     goSchemaKeywords and whose every value is a literal of the JSON type
//     that keyword takes (nested schema maps the same, recursively);
//   - a `&jsonschema.Schema{..}` literal whose every element is keyed by a
//     field of goSchemaFields with a literal value of its type (nested
//     schemas `&jsonschema.Schema{..}`, or `{..}` in a
//     `map[string]*jsonschema.Schema` literal).
//
// On these shapes every registration-time step passes: Server.AddTool's
// marshal of a map schema (server.go:358, 372: strings, numbers that are
// no imaginary literal, booleans, nil and nested maps and slices of such
// encode), its type check of the input schema (type "object",
// server.go:342-366), its x-mcp-header check (no keyword names one,
// streamable_headers.go:312-365) and, on the generic mcp.AddTool path,
// setSchema's decode into *jsonschema.Schema (server.go:584-593: every
// listed key is the JSON name of a Schema field of that type, so the case-
// insensitive match of encoding/json and the Extra map are never reached,
// schema.go:380-507) and Resolve with ValidateDefaults (resolve.go:150-
// 330, validate.go:50-72): no listed keyword is a reference, an identifier,
// an anchor, a pattern, a default, a dependency or $schema, the only
// inputs of its checks. A keyword outside the list (`pattern`, `$ref`,
// `default`, `minLength`, `x-` extensions, ...), a value of another kind,
// or a key that is no string literal leaves the schema not evaluated:
// the fact tier gives the guarded handlers `handler: unproven`, the
// inferred tier rests them on EA-3. A startup panic is claimed only when
// it is proven: an input schema that is nil, or a literal of either form
// whose every key is a literal, whose every value is a literal (nothing
// is evaluated that could end the program first) and whose type is
// absent or another string literal: every path then panics (the decode,
// Resolve and the marshal panic too when they fail, server.go:593, 631).
//
// goSchemaKeywords maps each accepted keyword to the kind of its value.
var goSchemaKeywords = map[string]string{
	"type": "string", "title": "string", "description": "string", "format": "string",
	"required": "strings", "enum": "scalars", "properties": "schemas", "items": "schema",
	"additionalProperties": "schema-or-bool", "minimum": "number", "maximum": "number",
}

// goSchemaFields maps each accepted jsonschema.Schema field to the kind
// of its value (the fields of goSchemaKeywords whose Go type takes a
// literal; Minimum and Maximum are pointers and need a call).
var goSchemaFields = map[string]string{
	"Type": "string", "Title": "string", "Description": "string", "Format": "string",
	"Required": "strings", "Enum": "scalars", "Properties": "schemas", "Items": "schema",
	"AdditionalProperties": "schema",
}

// schemaCheck reads a go-sdk tool's provided schema (input or output):
// "absent" (no field, or nil), "object" (an accepted shape: it passes
// every registration-time step; an input schema of type "object"),
// "panics" (proven: an input schema of an evaluated form whose type is
// absent or not "object") or "" (not evaluated).
func (p *goPass) schemaCheck(at goAt, v *facts.GoExpr, input bool) string {
	if v == nil || p.isNil(at, v) {
		return "absent"
	}
	c := composite(v)
	if c == nil {
		return ""
	}
	var typ *facts.GoExpr
	accepted := false
	switch {
	case v.Kind == facts.GoUnary && p.isLib(at, c.Type, goJSONSchema, "Schema"):
		for i := range c.Elements {
			el := &c.Elements[i]
			if el.Key == nil || el.Key.Kind != facts.GoIdentifier || !p.pureLiteral(at, &el.Value, 0) {
				return ""
			}
			if el.Key.Name == "Type" {
				typ = &el.Value
			}
		}
		accepted = p.structSchema(at, c, 0)
	case v.Kind == facts.GoComposite && goStringMap(at, p, c.Type, true):
		for i := range c.Elements {
			el := &c.Elements[i]
			if el.Key == nil || el.Key.Kind != facts.GoString || !p.pureLiteral(at, &el.Value, 0) {
				return ""
			}
			if el.Key.Value == "type" {
				typ = &el.Value
			}
		}
		accepted = p.mapSchema(at, c, 0)
	default:
		return ""
	}
	switch {
	case !input:
		if accepted {
			return "object"
		}
		return ""
	case typ == nil:
		return "panics"
	case typ.Kind != facts.GoString:
		return ""
	case typ.Value != "object":
		return "panics"
	case accepted:
		return "object"
	}
	return ""
}

// pureLiteral reports an expression whose evaluation runs no code and
// whose value the syntax states: a string, number, boolean or nil literal
// (true, false and nil the universe's at at: literal), a signed number,
// or a composite literal of such.
func (p *goPass) pureLiteral(at goAt, e *facts.GoExpr, depth int) bool {
	if e == nil || depth > goMaxDepth {
		return false
	}
	switch e.Kind {
	case facts.GoString, facts.GoNumber, facts.GoBoolean, facts.GoNil:
		return p.literal(at, e)
	case facts.GoUnary:
		if e.Value == "&" {
			return e.Object != nil && e.Object.Kind == facts.GoComposite && p.pureLiteral(at, e.Object, depth+1)
		}
		return (e.Value == "-" || e.Value == "+") && e.Object != nil && e.Object.Kind == facts.GoNumber
	case facts.GoComposite:
		for i := range e.Elements {
			el := &e.Elements[i]
			if el.Key != nil && el.Key.Kind != facts.GoIdentifier && !p.pureLiteral(at, el.Key, depth+1) {
				return false
			}
			if !p.pureLiteral(at, &el.Value, depth+1) {
				return false
			}
		}
		return true
	}
	return false
}

// goStringMap reports a map type keyed by the predeclared string whose
// values are any (`map[string]any`, `map[string]interface{}`); with
// anyValue false any value type is accepted.
func goStringMap(at goAt, p *goPass, t *facts.GoExpr, anyValue bool) bool {
	if t == nil || t.Kind != facts.GoMap || t.Left == nil || t.Right == nil {
		return false
	}
	if t.Left.Kind != facts.GoIdentifier || t.Left.Name != "string" || !p.universe(at, "string") {
		return false
	}
	return !anyValue || p.goAnyType(at, t.Right) || t.Right.Kind == facts.GoInterface
}

// goJSONNumber reports a number literal JSON encodes (no imaginary
// literal), signed or not.
func goJSONNumber(e *facts.GoExpr) bool {
	if e != nil && e.Kind == facts.GoUnary && (e.Value == "-" || e.Value == "+") {
		e = e.Object
	}
	return e != nil && e.Kind == facts.GoNumber && !strings.HasSuffix(e.Value, "i")
}

// jsonScalar reports a string, number, boolean or nil literal (true,
// false and nil the universe's at at: literal).
func (p *goPass) jsonScalar(at goAt, e *facts.GoExpr) bool {
	switch {
	case e == nil:
		return false
	case e.Kind == facts.GoString:
		return true
	case e.Kind == facts.GoBoolean, e.Kind == facts.GoNil:
		return p.literal(at, e)
	}
	return goJSONNumber(e)
}

// goSliceLiteral reports a `[]string` or `[]any` literal of positional
// elements that each pass ok.
func (p *goPass) goSliceLiteral(at goAt, e *facts.GoExpr, ok func(*facts.GoExpr) bool) bool {
	if e == nil || e.Kind != facts.GoComposite || e.Type == nil || e.Type.Kind != facts.GoSlice || e.Type.Object == nil {
		return false
	}
	elem := e.Type.Object
	switch {
	case elem.Kind == facts.GoIdentifier && elem.Name == "string" && p.universe(at, "string"):
	case p.goAnyType(at, elem), elem.Kind == facts.GoInterface:
	default:
		return false
	}
	for i := range e.Elements {
		el := &e.Elements[i]
		if el.Key != nil || !ok(&el.Value) {
			return false
		}
	}
	return true
}

// mapSchema reports a map literal schema of the accepted shape: every key
// a string literal of goSchemaKeywords, every value of its keyword's kind.
func (p *goPass) mapSchema(at goAt, c *facts.GoExpr, depth int) bool {
	if depth > goMaxDepth || c == nil || c.Kind != facts.GoComposite || !goStringMap(at, p, c.Type, true) {
		return false
	}
	for i := range c.Elements {
		el := &c.Elements[i]
		if el.Key == nil || el.Key.Kind != facts.GoString {
			return false
		}
		v := &el.Value
		ok := false
		switch goSchemaKeywords[el.Key.Value] {
		case "string":
			ok = v.Kind == facts.GoString
		case "number":
			ok = goJSONNumber(v)
		case "strings":
			ok = p.goSliceLiteral(at, v, func(x *facts.GoExpr) bool { return x.Kind == facts.GoString })
		case "scalars":
			ok = p.goSliceLiteral(at, v, func(x *facts.GoExpr) bool { return p.jsonScalar(at, x) })
		case "schema":
			ok = p.mapSchema(at, v, depth+1)
		case "schema-or-bool":
			_, isBool := p.boolOf(at, v)
			ok = isBool || p.mapSchema(at, v, depth+1)
		case "schemas":
			ok = v.Kind == facts.GoComposite && goStringMap(at, p, v.Type, true)
			for j := range v.Elements {
				pe := &v.Elements[j]
				ok = ok && pe.Key != nil && pe.Key.Kind == facts.GoString && p.mapSchema(at, &pe.Value, depth+1)
			}
		}
		if !ok {
			return false
		}
	}
	return true
}

// structSchema reports a jsonschema.Schema literal of the accepted shape:
// every element keyed by a field of goSchemaFields with a value of its
// kind.
func (p *goPass) structSchema(at goAt, c *facts.GoExpr, depth int) bool {
	if depth > goMaxDepth || c == nil {
		return false
	}
	nested := func(v *facts.GoExpr, elided bool) bool {
		n := composite(v)
		if n == nil {
			return false
		}
		if elided && v.Kind == facts.GoComposite && n.Type == nil {
			return p.structSchema(at, n, depth+1)
		}
		return v.Kind == facts.GoUnary && p.isLib(at, n.Type, goJSONSchema, "Schema") && p.structSchema(at, n, depth+1)
	}
	for i := range c.Elements {
		el := &c.Elements[i]
		if el.Key == nil || el.Key.Kind != facts.GoIdentifier {
			return false
		}
		v := &el.Value
		ok := false
		switch goSchemaFields[el.Key.Name] {
		case "string":
			ok = v.Kind == facts.GoString
		case "strings":
			// Required is a []string, Enum a []any: the compiler admits
			// only literals of those types.
			ok = p.goSliceLiteral(at, v, func(x *facts.GoExpr) bool { return x.Kind == facts.GoString })
		case "scalars":
			ok = p.goSliceLiteral(at, v, func(x *facts.GoExpr) bool { return p.jsonScalar(at, x) })
		case "schema":
			ok = nested(v, false)
		case "schemas":
			// map[string]*jsonschema.Schema{"q": {..}} or {"q": &jsonschema.Schema{..}}.
			m := v.Type
			ok = v.Kind == facts.GoComposite && goStringMap(at, p, m, false) && m.Right.Kind == facts.GoPointer && p.isLib(at, m.Right.Object, goJSONSchema, "Schema")
			for j := range v.Elements {
				pe := &v.Elements[j]
				ok = ok && pe.Key != nil && pe.Key.Kind == facts.GoString && nested(&pe.Value, true)
			}
		}
		if !ok {
			return false
		}
	}
	return true
}

// handlerDecl resolves a generic go-sdk handler to its declaration: a
// function of the own package or of a module package.
func (p *goPass) handlerDecl(at goAt, h *facts.GoExpr) *goRec {
	if h == nil {
		return nil
	}
	if h.Kind == facts.GoFuncLit {
		// A function literal: its own record.
		if list := p.records[at.file]; h.Func > 0 && h.Func <= len(list) {
			return list[h.Func-1]
		}
		return nil
	}
	var files []string
	name := ""
	switch h.Kind {
	case facts.GoIdentifier:
		if !at.declared(h.Name) {
			files, name = p.ownFiles(at.file), h.Name
		}
	case facts.GoSelector:
		if imp, ok := p.pkg(at, h.Object); ok {
			if imp.files != nil {
				files, name = imp.files, h.Name
			}
		} else if t, ok := p.typeOf(at, h.Object, 0); ok && t.lib == "" {
			// A method value of a stated type.
			files, name = t.files, t.name+"."+h.Name
		}
	}
	var d *goRec
	for _, f := range files {
		if r := p.decls[f][name]; r != nil {
			if d != nil {
				return nil
			}
			d = r
		}
	}
	return d
}

// inferCheck decides the generic AddTool's inferred schemas (go-sdk S1;
// T104 second review RG2, A6) in a closed list of accepted shapes,
// reproduced exactly at go-sdk v1.8.0-pre.1 to v1.9.1 with jsonschema-go
// v0.4.3 (goJSONSchemaRead): toolForErr gives an In of exactly `any` the
// object schema (server.go:392-394); setSchema strips one pointer from
// In and Out and infers the rest with jsonschema.ForType, then resolves it
// (server.go:535-593; infer.go:118-360), and Server.AddTool requires the
// input schema's type "object" (server.go:342-355). in is "object" (In is
// exactly any, or a module struct type T or *T of the accepted shape,
// goAcceptedStruct), "panics" (proven: *any or a pointer to an interface,
// whose schema has no type; a predeclared scalar, a slice or an array, or
// a module type over one, nonObject; or the inference fails, inferFails,
// with tag set) or "" (not evaluated: every other type, a type the
// handler's own or an enclosing function's type parameters or local
// types may name); out is "ok" (Out is exactly any, which infers nothing
// at server.go:410, or an accepted module struct T or *T), "panics" (its
// inference fails) or "". Either is "build" when the inference fails in
// the builds that select one declaration of a type it reaches and not in
// others (VF A2): the registration panics in some builds, which no claim
// states for every build.
func (p *goPass) inferCheck(at goAt, h *facts.GoExpr) (in, out string, tag bool) {
	d := p.handlerDecl(at, h)
	if d == nil || len(d.f.Params) != 3 || len(d.f.Results) != 3 || !p.goJSONSchemaRead(at.file) {
		return "", "", false
	}
	dat := d.at(0)
	local := p.localTypes(d)
	inType := d.f.Params[2].Type
	outType := d.f.Results[1].Type
	if !goNamesType(&inType, local, 0) {
		stripped := inType
		if inType.Kind == facts.GoPointer && inType.Object != nil {
			stripped = *inType.Object
		}
		switch {
		case p.goAnyType(dat, &inType):
			in = "object"
		case inType.Kind == facts.GoPointer && (p.goAnyType(dat, &stripped) || stripped.Kind == facts.GoInterface):
			// *any: the any special case tests the unstripped In; the
			// stripped interface infers the empty schema (RG2 A6).
			in = "panics"
		case p.nonObject(dat, &stripped, 0):
			in = "panics"
		case p.inferFails(dat, &stripped, map[string]bool{}, 0, true):
			in, tag = "panics", true
		case p.inferFails(dat, &stripped, map[string]bool{}, 0, false):
			in = "build"
		case p.goAcceptedStruct(dat, &stripped, map[string]bool{}, 0):
			in = "object"
		}
	}
	if !goNamesType(&outType, local, 0) {
		stripped := outType
		if outType.Kind == facts.GoPointer && outType.Object != nil {
			stripped = *outType.Object
		}
		switch {
		case p.goAnyType(dat, &outType):
			out = "ok"
		case p.inferFails(dat, &stripped, map[string]bool{}, 0, true):
			out = "panics"
		case p.inferFails(dat, &stripped, map[string]bool{}, 0, false):
			out = "build"
		case p.goAcceptedStruct(dat, &stripped, map[string]bool{}, 0):
			out = "ok"
		}
	}
	return in, out, tag
}

// localTypeName reports a type name the record at at, or one enclosing it,
// declares (localTypes, without building the set).
func (p *goPass) localTypeName(at goAt, name string) bool {
	if at.rec == nil {
		return false
	}
	list := p.records[at.rec.file]
	for x, n := at.rec, 0; x != nil && n <= len(list); n++ {
		if slices.Contains(x.f.LocalTypes, name) {
			return true
		}
		if x.f.Parent <= 0 || x.f.Parent > len(list) {
			break
		}
		x = list[x.f.Parent-1]
	}
	return false
}

// localTypes returns the type names a record and the records enclosing it
// declare (GoEntryFunc.LocalTypes: type parameters, types declared in a
// body): a name among them in the record's signature may not be the
// package's type.
func (p *goPass) localTypes(r *goRec) map[string]bool {
	out := map[string]bool{}
	list := p.records[r.file]
	for x, n := r, 0; x != nil && n <= len(list); n++ {
		for _, name := range x.f.LocalTypes {
			out[name] = true
		}
		if x.f.Parent <= 0 || x.f.Parent > len(list) {
			break
		}
		x = list[x.f.Parent-1]
	}
	return out
}

// goNamesType reports a type expression that names one of the given type
// names anywhere.
func goNamesType(t *facts.GoExpr, names map[string]bool, depth int) bool {
	if t == nil || len(names) == 0 {
		return false
	}
	if depth > goMaxDepth {
		return true
	}
	if t.Kind == facts.GoIdentifier && names[t.Name] {
		return true
	}
	for _, x := range []*facts.GoExpr{t.Object, t.Left, t.Right} {
		if goNamesType(x, names, depth+1) {
			return true
		}
	}
	for i := range t.Args {
		if goNamesType(&t.Args[i], names, depth+1) {
			return true
		}
	}
	return false
}

// goJSONSchemaModule is the module of jsonschema-go; goJSONSchemaRelease
// the release the inference and decode rows read: every admitted go-sdk
// release (v1.8.0-pre.1 to v1.9.1) requires it, and it is the newest
// release of the module (2026-12-08).
const (
	goJSONSchemaModule  = "github.com/google/jsonschema-go"
	goJSONSchemaRelease = "v0.4.3"
)

// goJSONSchemaRead reports a module whose build selects the jsonschema-go
// release the rows read: the main module (or its workspace) requires
// v0.4.3, or does not list the module (the admitted go-sdk releases
// require v0.4.3); a requirement of another release, an exclude, a
// replace with a directory or another module, or vendored code select
// other code: the schema checks that read jsonschema-go are then not
// evaluated (EA-3).
func (p *goPass) goJSONSchemaRead(file string) bool {
	if _, sub := p.substituted(file, goJSONSchemaModule); sub {
		return false
	}
	if v, ok := p.requirement(file, goJSONSchemaModule); ok {
		return v == goJSONSchemaRelease
	}
	base, _ := goModuleAt(file, p)
	prefix := ""
	if base != "." {
		prefix = base + "/"
	}
	mod := parseGoMod(string(p.in.Sources[prefix+"go.mod"]))
	_, listed := mod.require[goJSONSchemaModule]
	return !listed && !mod.excluded[goJSONSchemaModule] && !mod.replaced[goJSONSchemaModule]
}

// goAcceptedStruct reports a type of the accepted inference shape at the
// top of In or Out: a module struct type (no type parameters), directly or
// through a module named type or alias of one, every declaration of which
// the builds select is accepted (VF A2), with no embedded field and every
// exported field (goExported) not omitted by `json:"-"` of an accepted
// field type (goAcceptedField) without a jsonschema tag the inference
// refuses (empty, or matching ^[^ \t\n]*=). jsonschema-go v0.4.3
// infers such a struct as an object (infer.go:245-365): unexported and
// omitted fields are never inferred (util.go:434-456), and a cycle fails
// (infer.go:127-133), so a type reached again is not accepted.
func (p *goPass) goAcceptedStruct(at goAt, t *facts.GoExpr, seen map[string]bool, depth int) bool {
	if depth > goMaxDepth || t == nil || t.Kind != facts.GoIdentifier && t.Kind != facts.GoSelector {
		return false
	}
	nt, ok := p.namedType(at, t)
	if !ok || nt.lib != "" {
		return false
	}
	cands := p.typeDecls(nt)
	if len(cands) == 0 {
		return false
	}
	key := strings.Join(nt.files, ",") + "." + nt.name
	if seen[key] {
		return false
	}
	seen[key] = true
	defer delete(seen, key)
	for _, c := range cands {
		sat := goAt{file: c.file}
		if c.s == nil {
			if c.u == nil || !p.goAcceptedStruct(sat, c.u, seen, depth+1) {
				return false
			}
			continue
		}
		for _, fl := range c.s.Fields {
			if fl.Embedded {
				return false
			}
			exported := false
			for _, n := range fl.Names {
				exported = exported || goExported(n)
			}
			tag := reflect.StructTag(fl.Tag)
			if json, ok := tag.Lookup("json"); ok && json == "-" || !exported {
				continue
			}
			if js, ok := tag.Lookup("jsonschema"); ok && (js == "" || goTagWordEq(js)) {
				return false
			}
			ft := fl.Type
			if !p.goAcceptedField(sat, &ft, seen, depth+1) {
				return false
			}
		}
	}
	return true
}

// goAcceptedField reports a field type of the accepted inference shape
// (jsonschema-go v0.4.3 forType, infer.go:118-360): a predeclared bool,
// string, integer or float type (also byte, rune and uintptr) or any; an
// interface literal (reflect.Interface: no restriction); time.Time (a
// string schema from initialSchemaMap, infer.go:384-396); a pointer, a
// slice or an array of an accepted type; a map whose key is the
// predeclared string with an accepted value; an accepted module struct
// (goAcceptedStruct) or a module named type or alias over an accepted
// type. Every other type (a library or other package's type, a channel, a
// function, a complex number, a map with another key, a generic type) is
// not accepted.
func (p *goPass) goAcceptedField(at goAt, t *facts.GoExpr, seen map[string]bool, depth int) bool {
	if depth > goMaxDepth || t == nil {
		return false
	}
	switch t.Kind {
	case facts.GoPointer, facts.GoSlice, facts.GoArray:
		return t.Object != nil && p.goAcceptedField(at, t.Object, seen, depth+1)
	case facts.GoMap:
		k := t.Left
		return k != nil && k.Kind == facts.GoIdentifier && k.Name == "string" && p.universe(at, "string") && p.goAcceptedField(at, t.Right, seen, depth+1)
	case facts.GoInterface:
		return true
	case facts.GoIdentifier:
		if (t.Name == "any" || goScalarTypes[t.Name]) && p.universe(at, t.Name) {
			return true
		}
	case facts.GoSelector:
		if p.isLib(at, t, "time", "Time") {
			return true
		}
	default:
		return false
	}
	nt, ok := p.namedType(at, t)
	if !ok || nt.lib != "" {
		return false
	}
	cands := p.typeDecls(nt)
	if len(cands) == 0 {
		return false
	}
	for _, c := range cands {
		if c.s != nil {
			if !p.goAcceptedStruct(at, t, seen, depth+1) {
				return false
			}
			continue
		}
		key := strings.Join(nt.files, ",") + "." + nt.name
		if seen[key] || c.u == nil {
			return false
		}
		seen[key] = true
		ok := p.goAcceptedField(goAt{file: c.file}, c.u, seen, depth+1)
		delete(seen, key)
		if !ok {
			return false
		}
	}
	return true
}

// inferFails reports a type whose schema inference is proven to fail
// (jsonschema-go v0.4.3, the only release go-sdk v1.8.0..v1.9.x can
// select, infer.go:329-335 and 399): a module struct the inference
// reaches (through pointers, slices, arrays, map values and named types)
// with an exported field (goExported: a Unicode upper-case first letter,
// as reflect.StructField.IsExported decides), not omitted by `json:"-"`
// and not embedded, whose jsonschema tag is empty or matches
// ^[^ \t\n]*= (RG A2). A field's type is read in the file declaring its
// struct (T104 verification VF, B1). A type declared more than once (in
// files different builds select, VF A2) fails in every build only when
// every declaration fails (all), and in some build when one does (all
// false): goInferAll and goInferSome.
func (p *goPass) inferFails(at goAt, t *facts.GoExpr, seen map[string]bool, depth int, all bool) bool {
	if depth > goMaxDepth || t == nil {
		return false
	}
	switch t.Kind {
	case facts.GoPointer, facts.GoSlice, facts.GoArray:
		return p.inferFails(at, t.Object, seen, depth+1, all)
	case facts.GoMap:
		return p.inferFails(at, t.Right, seen, depth+1, all)
	case facts.GoIdentifier, facts.GoSelector:
	default:
		return false
	}
	nt, ok := p.namedType(at, t)
	if !ok || nt.lib != "" {
		return false
	}
	cands := p.typeDecls(nt)
	if len(cands) == 0 {
		return false
	}
	key := strings.Join(nt.files, ",") + "." + nt.name
	if seen[key] {
		return false
	}
	seen[key] = true
	defer delete(seen, key)
	fails := func(c goTypeDecl) bool {
		if c.alias || c.s == nil {
			return c.u != nil && p.inferFails(goAt{file: c.file}, c.u, seen, depth+1, all)
		}
		sat := goAt{file: c.file}
		for _, fl := range c.s.Fields {
			if fl.Embedded {
				continue
			}
			exported := false
			for _, n := range fl.Names {
				exported = exported || goExported(n)
			}
			tag := reflect.StructTag(fl.Tag)
			if json, ok := tag.Lookup("json"); ok && json == "-" || !exported {
				continue
			}
			if js, ok := tag.Lookup("jsonschema"); ok && (js == "" || goTagWordEq(js)) {
				return true
			}
			ft := fl.Type
			if p.inferFails(sat, &ft, seen, depth+1, all) {
				return true
			}
		}
		return false
	}
	for _, c := range cands {
		f := fails(c)
		if all && !f {
			return false
		}
		if !all && f {
			return true
		}
	}
	return all
}

// goTypeDecl is one package-level declaration of a module type name: a
// struct (s), or a named non-struct type or alias (u, its type).
type goTypeDecl struct {
	file  string
	s     *facts.GoStruct
	u     *facts.GoExpr
	alias bool
}

// typeDecls lists every declaration of a module type name in the files
// the builds select (ownFiles and imports drop the files no build
// selects; generic types are left out). Several declarations of one name
// are in files different builds select (a build constraint, a file name
// suffix, cgo): a rule that depends on which one is built reads all of
// them (T104 verification VF, A2).
func (p *goPass) typeDecls(nt goType) []goTypeDecl {
	var out []goTypeDecl
	for _, f := range nt.files {
		g := p.files[f].Go
		if g == nil {
			continue
		}
		for i := range g.Structs {
			if g.Structs[i].Name == nt.name {
				out = append(out, goTypeDecl{file: f, s: &g.Structs[i]})
			}
		}
		for i := range g.Types {
			if g.Types[i].Name == nt.name && len(g.Types[i].TypeParams) == 0 {
				out = append(out, goTypeDecl{file: f, u: &g.Types[i].Type, alias: g.Types[i].Alias})
			}
		}
	}
	return out
}

// goAnyType reports the predeclared type any (an interface literal is
// not told apart from a non-empty one by the payload).
func (p *goPass) goAnyType(at goAt, t *facts.GoExpr) bool {
	return t.Kind == facts.GoIdentifier && t.Name == "any" && p.universe(at, "any")
}

// nonObject reports a type whose inferred schema is proven not to be an
// object: a predeclared scalar, a slice or array, or a module named type
// over one.
func (p *goPass) nonObject(at goAt, t *facts.GoExpr, depth int) bool {
	if depth > goMaxDepth {
		return false
	}
	switch t.Kind {
	case facts.GoSlice, facts.GoArray:
		return true
	case facts.GoIdentifier:
		if goScalarTypes[t.Name] && p.callable(p.ownFiles(at.file), t.Name, "type") == "" && p.universe(at, t.Name) {
			return true
		}
		if u, uat, ok := p.underlying(at, t); ok {
			return p.nonObject(uat, u, depth+1)
		}
	}
	return false
}

// underlying returns the type a module named non-struct type is declared
// with, when the builds select one declaration of the name (typeDecls).
func (p *goPass) underlying(at goAt, t *facts.GoExpr) (*facts.GoExpr, goAt, bool) {
	nt, ok := p.namedType(at, t)
	if !ok || nt.lib != "" {
		return nil, at, false
	}
	cands := p.typeDecls(nt)
	if len(cands) != 1 || cands[0].u == nil {
		return nil, at, false
	}
	return cands[0].u, goAt{file: cands[0].file}, true
}

// goTagWordEq reports a jsonschema tag the inference refuses as starting
// with WORD= (jsonschema-go v0.4.3 infer.go:399: the regular expression
// ^[^ \t\n]*=, an "=" before any space, tab or newline, also at the
// start).
func goTagWordEq(tag string) bool {
	i := strings.Index(tag, "=")
	return i >= 0 && !strings.ContainsAny(tag[:i], " \t\n")
}

// goExported reports an exported Go identifier: its first character is a
// Unicode upper-case letter (Go specification, "Exported identifiers":
// unicode.IsUpper, character class Lu), as reflect.StructField.IsExported
// and go/token.IsExported decide it. Every rule of the pass that asks
// whether a name is exported uses it (no byte-range check).
func goExported(name string) bool {
	r, _ := utf8.DecodeRuneInString(name)
	return r != utf8.RuneError && unicode.IsUpper(r)
}

// ownType reports a type of the file's package with the given name (a
// declared type shadows a predeclared one).
func (p *goPass) ownType(file, name string) bool {
	for _, f := range p.ownFiles(file) {
		g := p.files[f].Go
		if g == nil {
			continue
		}
		for _, s := range g.Structs {
			if s.Name == name {
				return true
			}
		}
		for _, t := range g.Types {
			if t.Name == name {
				return true
			}
		}
	}
	return false
}

// goM3Inert are the mark3labs tool options that set neither the title nor
// the read-only or destructive hint (mcp/tools.go:1320-1498, 1652-1752,
// schema_cache.go:348-400).
var goM3Inert = map[string]bool{
	"WithDescription": true, "WithDeferLoading": true, "WithToolIcons": true, "WithTaskSupport": true,
	"WithOutputSchema": true, "WithRawOutputSchema": true, "WithIdempotentHintAnnotation": true,
	"WithOpenWorldHintAnnotation": true, "WithSchemaAdditionalProperties": true, "WithString": true, "WithNumber": true,
	"WithInteger": true, "WithBoolean": true, "WithObject": true, "WithArray": true, "WithAny": true,
}

// newTool reads a mark3labs mcp.NewTool(..) value (EMG-R2). Options apply
// in order: the last literal annotation option of each kind decides;
// WithToolAnnotation leaves what it replaces unknown, WithoutDefaultAnnotations
// clears it; any option that is not a call of a known mcp option (an
// identifier, another call, a literal, a spread) may set anything, so the
// title and hints read before it are unknown (P1, R10). WithToolTitle sets
// Tool.Title, which clients prefer over the annotation title.
func (p *goPass) newTool(at goAt, e *facts.GoExpr) toolSpec {
	call := e
	if e.Kind == facts.GoIdentifier {
		v, vat, idx, ok := p.binding(at, e.Name)
		if !ok || idx != 0 || !p.toolClosed(at, e.Name) {
			return toolSpec{}
		}
		call, at = v, vat
	}
	if call == nil || call.Kind != facts.GoCall || !p.isLib(at, callee(*call), goM3MCP, "NewTool") || len(call.Args) == 0 {
		return toolSpec{}
	}
	spec := toolSpec{}
	spec.name, spec.ok = p.stringOf(at, &call.Args[0], 0)
	// Tool.Title: "" none, else a literal; toolTitleUnknown when an option
	// may have set it.
	var annTitle, toolTitle *string
	toolTitleUnknown := false
	unknownAll := func() {
		annTitle, spec.readOnly, spec.destructive = nil, nil, nil
		toolTitle, toolTitleUnknown = nil, true
	}
	for i := range call.Args[1:] {
		o := &call.Args[i+1]
		oc := callee(*o)
		if o.Kind != facts.GoCall || oc == nil || oc.Kind != facts.GoSelector {
			unknownAll()
			spec.headerUnknown = true
			continue
		}
		if imp, ok := p.pkg(at, oc.Object); !ok || imp.path != goM3MCP {
			unknownAll()
			spec.headerUnknown = true
			continue
		}
		var arg *facts.GoExpr
		if len(o.Args) == 1 {
			arg = &o.Args[0]
		}
		switch {
		case oc.Name == "WithTitleAnnotation":
			annTitle = nil
			if arg != nil && arg.Kind == facts.GoString {
				v := arg.Value
				annTitle = &v
			}
		case oc.Name == "WithToolTitle":
			toolTitle, toolTitleUnknown = nil, true
			if arg != nil && arg.Kind == facts.GoString {
				v := arg.Value
				toolTitle, toolTitleUnknown = &v, false
			}
		case oc.Name == "WithReadOnlyHintAnnotation":
			spec.readOnly = nil
			if b, ok := p.boolOf(at, arg); ok {
				spec.readOnly = &b
			}
		case oc.Name == "WithDestructiveHintAnnotation":
			spec.destructive = nil
			if b, ok := p.boolOf(at, arg); ok {
				spec.destructive = &b
			}
		case oc.Name == "WithToolAnnotation", oc.Name == "WithoutDefaultAnnotations":
			annTitle, spec.readOnly, spec.destructive = nil, nil, nil
		case goM3Inert[oc.Name]:
		default:
			unknownAll()
		}
		if !p.m3HeaderSafe(at, o, oc.Name) {
			spec.headerUnknown = true
		}
	}
	switch {
	case toolTitleUnknown:
	case toolTitle != nil && *toolTitle != "":
		spec.title = *toolTitle
	case annTitle != nil:
		spec.title = *annTitle
	}
	return spec
}

// goM3HeaderSafeOptions are the mark3labs tool options that add no
// x-mcp-header annotation to the input schema (P5, server.go:1066, 1143):
// the options that set no schema, and the output schema options.
var goM3HeaderSafeOptions = func() map[string]bool {
	m := map[string]bool{}
	for _, n := range strings.Fields(`WithDescription WithToolTitle WithDeferLoading WithToolIcons WithTaskSupport WithOutputSchema
		WithRawOutputSchema WithoutDefaultAnnotations WithToolAnnotation
		WithTitleAnnotation WithReadOnlyHintAnnotation WithDestructiveHintAnnotation WithIdempotentHintAnnotation
		WithOpenWorldHintAnnotation`) {
		m[n] = true
	}
	return m
}()

// goM3PropertyOptions are the property options whose arguments are
// strings, numbers or booleans (or such property options), so they add
// no x-mcp-header key; goM3Properties the options that add a property.
var goM3PropertyOptions = func() map[string]bool {
	m := map[string]bool{}
	for _, n := range strings.Fields(`Description Required Title DefaultString DefaultNumber DefaultBool Enum MaxLength MinLength Pattern
		Min Max MultipleOf MinItems MaxItems UniqueItems MinProperties MaxProperties WithStringItems WithStringEnumItems
		WithNumberItems WithIntegerItems WithBooleanItems`) {
		m[n] = true
	}
	return m
}()

var goM3Properties = map[string]bool{"WithString": true, "WithNumber": true, "WithInteger": true, "WithBoolean": true, "WithArray": true, "WithObject": true, "WithAny": true}

// m3HeaderSafe reports a NewTool option proven to add no x-mcp-header
// annotation.
func (p *goPass) m3HeaderSafe(at goAt, o *facts.GoExpr, name string) bool {
	if goM3HeaderSafeOptions[name] {
		return true
	}
	if !goM3Properties[name] {
		return false
	}
	var prop func(x *facts.GoExpr, depth int) bool
	prop = func(x *facts.GoExpr, depth int) bool {
		c := callee(*x)
		if depth > goMaxDepth || x.Kind != facts.GoCall || c == nil || c.Kind != facts.GoSelector || !goM3PropertyOptions[c.Name] {
			return false
		}
		if imp, ok := p.pkg(at, c.Object); !ok || imp.path != goM3MCP {
			return false
		}
		for i := range x.Args {
			a := &x.Args[i]
			switch a.Kind {
			case facts.GoString, facts.GoNumber:
			case facts.GoBoolean:
				if !p.literal(at, a) {
					return false
				}
			case facts.GoCall:
				if !prop(a, depth+1) {
					return false
				}
			case facts.GoComposite:
				for _, el := range a.Elements {
					if el.Value.Kind != facts.GoString {
						return false
					}
				}
			default:
				return false
			}
		}
		return true
	}
	for i := 1; i < len(o.Args); i++ {
		if !prop(&o.Args[i], 0) {
			return false
		}
	}
	return len(o.Args) > 0 && o.Args[0].Kind == facts.GoString
}

// mcp claims the tools of every captured file.
func (p *goPass) mcp() {
	var tools []*goTool
	type change struct {
		module string
		names  []string
		all    bool
		// may marks a change the rows cannot read (a dot import of a
		// library): the tool set may change (runtime_changed_unknown).
		may bool
	}
	var changes []change
	var unread []*goTool
	// Unread AddTools / SetTools elements may register a tool that clashes
	// with a task tool, unread AddTaskTools elements one that clashes with
	// a tool (EMG-P2): the module's tools of the other kind are unproven.
	unreadPlain, unreadTask := map[string]bool{}, map[string]bool{}
	// Per module and SDK, the server keys ("*": any server) with a
	// registration whose name is not read (it may replace any tool), with
	// tool middleware (the handler may differ) and with hooks or other
	// listing middleware (P8).
	unreadOn, middlewareOn, hooksOn := map[string]map[string]bool{}, map[string]map[string]bool{}, map[string]map[string]bool{}
	// The same, per module, SDK and directory, from the test files: they
	// reach the servers of that directory's test build (P6).
	testMiddlewareOn, testHooksOn := map[string]map[string]bool{}, map[string]map[string]bool{}
	note := func(m map[string]map[string]bool, scope, key string) {
		if key == "" {
			key = "*"
		}
		if m[scope] == nil {
			m[scope] = map[string]bool{}
		}
		m[scope][key] = true
	}
	// A dot import of an SDK package makes its names unqualified: every
	// library form of the file is unread (GG-14): registrations of names
	// the rows do not read on any server, middleware and hooks, and tool
	// set changes, module-wide.
	for _, file := range p.order {
		dots := p.dotImports(file)
		if goTest(file) || !dots[goSDK] && !dots[goM3Server] && !dots[goM3MCP] {
			continue
		}
		module := p.moduleOf(file)
		for _, lib := range []string{goLibGo, goLibM3} {
			scope := module + "\x00" + lib
			note(unreadOn, scope, "*")
			note(middlewareOn, scope, "*")
			note(hooksOn, scope, "*")
		}
		unreadPlain[module], unreadTask[module] = true, true
		changes = append(changes, change{module: module, may: true})
	}
	order := 0
	// Root functions (those creating a server) and root events (A7).
	for _, file := range p.order {
		for _, r := range p.records[file] {
			for i := range r.f.Calls {
				c := &r.f.Calls[i]
				cl := callee(c.Call)
				at := r.atPos(c.Block, c.Span)
				if p.isLib(at, cl, goSDK, "NewServer") || p.isLib(at, cl, goM3Server, "NewMCPServer") {
					p.b.Tag("EMG-K1")
					p.addRootFunc("mcp", r, c.Span)
				}
				if !goTest(file) && p.mcpEvent(at, c) {
					p.mcpEvents[r] = append(p.mcpEvents[r], goExit{block: c.Block, span: c.Span})
				}
			}
		}
	}
	p.eventCallers("mcp")
	// What a method of a server changes when the receiver is not one proven
	// server (or is taken as a method value).
	wide := func(module string, at goAt, name string, recv *facts.GoExpr) {
		for _, lib := range []string{goLibGo, goLibM3} {
			scope := module + "\x00" + lib
			switch name {
			case "AddTool", "AddTaskTool", "AddTools", "AddTaskTools":
				note(unreadOn, scope, "*")
				unreadPlain[module], unreadTask[module] = true, true
			case "Use":
				if lib == goLibM3 {
					note(middlewareOn, scope, "*")
				}
			case "GetHooks":
				if lib == goLibM3 {
					note(middlewareOn, scope, "*")
					note(hooksOn, scope, "*")
				}
			case "AddReceivingMiddleware", "AddSendingMiddleware":
				if lib == goLibGo {
					note(middlewareOn, scope, "*")
					note(hooksOn, scope, "*")
				}
			}
		}
		switch name {
		case "RemoveTools", "DeleteTools", "SetTools", "AddSessionTool", "AddSessionTools", "DeleteSessionTools", "RegisterSession":
			p.b.Tag("EMG-U1")
			changes = append(changes, change{module: module, all: true})
		}
	}
	for _, file := range p.order {
		module := p.moduleOf(file)
		test := goTest(file)
		if !test {
			// Method values of a server's methods (A2): the call with
			// unread arguments.
			for _, r := range append([]*goRec{nil}, p.records[file]...) {
				list := p.files[file].Go.Entry.Uses
				at := goAt{file: file}
				if r != nil {
					list, at = r.f.Uses, r.at(0)
				}
				for i := range list {
					u := &list[i]
					if len(u.Path) == 0 || u.Call {
						continue
					}
					name := u.Path[len(u.Path)-1]
					recv := goChain(u.Name, u.Path[:len(u.Path)-1])
					uat := at
					uat.pos = u.Span
					if _, ok := p.server(uat, recv, 0); ok || p.provenOther(uat, recv) {
						// A proven server's method value is an escape (P1').
						continue
					}
					wide(module, uat, name, recv)
				}
			}
		}
		for _, r := range p.records[file] {
			for i := range r.f.Calls {
				c := &r.f.Calls[i]
				at := r.atPos(c.Block, c.Span)
				cl := callee(c.Call)
				if cl == nil || cl.Kind != facts.GoSelector {
					continue
				}
				args := c.Call.Args
				add := func(t *goTool) {
					order++
					t.order, t.at, t.call, t.module, t.test = order, at, c, module, test
					t.schemaRepo = t.server.lib == goLibGo && p.librarySupplied(at.file, goJSONSchemaModule)
					if t.server.panics || !p.live("mcp", at) {
						// The server's constructor panics, or the
						// registration never runs (P3): not claimed.
						return
					}
					if test && !goTestServer(t.server.key, file) {
						// A test file never changes a production server (P6).
						return
					}
					if t.name == "" && !test {
						note(unreadOn, module+"\x00"+t.server.lib, t.server.key)
					}
					tools = append(tools, t)
				}
				switch {
				case p.isLib(at, cl, goSDK, "AddTool"):
					if len(args) != 3 {
						continue
					}
					srv, _ := p.server(at, &args[0], 0)
					srv.lib = goLibGo
					spec := p.goSDKTool(at, &args[1])
					t := &goTool{server: srv, row: "EMG-R1"}
					p.fillTool(t, spec, at, &args[2], false)
					// The generic function derives a missing schema from
					// the handler's types (server.go:388-400, 534).
					in, out := spec.schema, spec.output
					if !p.goJSONSchemaRead(at.file) {
						// setSchema decodes and resolves a provided schema
						// with jsonschema-go (server.go:584-593): passing
						// is read at its release only.
						if in == "object" {
							in = ""
						}
						if out == "ok" {
							out = ""
						}
					}
					inferIn, inferOut, inferTag := p.inferCheck(at, &args[2])
					if in == "absent" {
						in = inferIn
					}
					if out == "absent" {
						out = inferOut
					}
					t.candidate = spec.ok && (in == "panics" || out == "panics" || in == "build" || out == "build")
					t.inferPanics = spec.schema == "absent" && inferTag || spec.output == "absent" && inferOut == "panics"
					// It panics only in the builds that select a failing
					// declaration (VF A2): refused in both tiers, with no
					// startup panic claimed for every build.
					t.buildPanics = in != "panics" && out != "panics" && (in == "build" || out == "build")
					t.unchecked = in != "object" && in != "panics" || out != "ok"
					add(t)
				case cl.Name == "AddTool" || cl.Name == "AddTaskTool":
					if len(args) != 2 {
						continue
					}
					srv, ok := p.server(at, cl.Object, 0)
					if !ok {
						if !test && !p.provenOther(at, cl.Object) {
							wide(module, at, cl.Name, cl.Object)
						}
						p.b.Tag("EMG-D")
						continue
					}
					switch {
					case srv.lib == goLibGo && cl.Name == "AddTool":
						spec := p.goSDKTool(at, &args[0])
						t := &goTool{server: srv, row: "EMG-R1"}
						p.fillTool(t, spec, at, &args[1], false)
						t.candidate = spec.ok && (spec.schema == "absent" || spec.schema == "panics")
						t.unchecked = spec.schema == "" || spec.output == ""
						add(t)
					case srv.lib == goLibM3:
						spec := p.newTool(at, &args[0])
						row := "EMG-R2"
						if cl.Name == "AddTaskTool" {
							row = "EMG-R3"
						}
						t := &goTool{server: srv, row: row, task: cl.Name == "AddTaskTool"}
						p.fillTool(t, spec, at, &args[1], true)
						t.unchecked = spec.headerUnknown
						add(t)
					}
				case cl.Name == "AddTools" || cl.Name == "AddTaskTools":
					srv, ok := p.server(at, cl.Object, 0)
					if !ok {
						if !test && !p.provenOther(at, cl.Object) {
							wide(module, at, cl.Name, cl.Object)
						}
						continue
					}
					if srv.lib != goLibM3 {
						continue
					}
					task := cl.Name == "AddTaskTools"
					elemType := "ServerTool"
					if task {
						elemType = "ServerTaskTool"
					}
					for j := range args {
						a := &args[j]
						lit := composite(a)
						if a.Kind == facts.GoSpread || lit == nil || !p.isLib(at, lit.Type, goM3Server, elemType) {
							p.b.Tag("EMG-R3")
							unread = append(unread, &goTool{at: at, call: c, task: task})
							if !test {
								note(unreadOn, module+"\x00"+srv.lib, srv.key)
								if task {
									unreadTask[module] = true
								} else {
									unreadPlain[module] = true
								}
							}
							continue
						}
						tv, _ := element(lit, "Tool")
						hv, _ := element(lit, "Handler")
						spec := toolSpec{}
						if tv != nil {
							spec = p.newTool(at, tv)
						}
						t := &goTool{server: srv, row: "EMG-R3", task: task}
						p.fillTool(t, spec, at, hv, true)
						t.unchecked = spec.headerUnknown
						add(t)
					}
				case cl.Name == "RemoveTools" || cl.Name == "DeleteTools" || cl.Name == "SetTools" || cl.Name == "AddSessionTool" || cl.Name == "AddSessionTools" || cl.Name == "DeleteSessionTools" || cl.Name == "RegisterSession":
					// On a proven server of the method's SDK, or on any
					// value not proven to be another type (P1); a test file
					// changes no production tool (P6).
					if test {
						continue
					}
					srv, ok := p.server(at, cl.Object, 0)
					if ok && (cl.Name == "RemoveTools") != (srv.lib == goLibGo) || !ok && p.provenOther(at, cl.Object) {
						continue
					}
					p.b.Tag("EMG-U1")
					ch := change{module: module}
					switch cl.Name {
					case "RemoveTools", "DeleteTools", "DeleteSessionTools":
						first := 0
						if cl.Name == "DeleteSessionTools" {
							first = 1
						}
						for j := first; j < len(args); j++ {
							s, ok := p.stringOf(at, &args[j], 0)
							if !ok || args[j].Kind == facts.GoSpread {
								ch.all = true
								break
							}
							ch.names = append(ch.names, s)
						}
					case "AddSessionTool":
						if len(args) == 3 {
							if spec := p.newTool(at, &args[1]); spec.ok {
								ch.names = []string{spec.name}
								break
							}
						}
						ch.all = true
					case "SetTools":
						unreadPlain[module] = true
						ch.all = true
					default:
						ch.all = true
					}
					changes = append(changes, ch)
				case cl.Name == "AddReceivingMiddleware" || cl.Name == "AddSendingMiddleware" || cl.Name == "Use" || cl.Name == "GetHooks":
					// P8: middleware and hooks. In a test file they reach
					// the servers of its package's test build (P6).
					srv, ok := p.server(at, cl.Object, 0)
					if test {
						sdk := cl.Name == "AddReceivingMiddleware" || cl.Name == "AddSendingMiddleware"
						for _, lib := range []string{goLibGo, goLibM3} {
							if (lib == goLibGo) != sdk || ok && srv.lib != lib || !ok && p.provenOther(at, cl.Object) {
								continue
							}
							key := "*"
							if ok {
								key = srv.key
							}
							scope := module + "\x00" + lib + "\x00" + path.Dir(file)
							note(testMiddlewareOn, scope, key)
							if cl.Name != "Use" {
								note(testHooksOn, scope, key)
							}
						}
						continue
					}
					switch {
					case ok && (srv.lib == goLibGo) == (cl.Name == "AddReceivingMiddleware" || cl.Name == "AddSendingMiddleware"):
						scope := module + "\x00" + srv.lib
						note(middlewareOn, scope, srv.key)
						if cl.Name != "Use" {
							note(hooksOn, scope, srv.key)
						}
					case !ok && !p.provenOther(at, cl.Object):
						wide(module, at, cl.Name, cl.Object)
					}
				case p.isLib(at, cl, goM3Server, "WithToolFilter"):
					if test {
						continue
					}
					p.b.Tag("EMG-U1")
					changes = append(changes, change{module: module, all: true})
				}
			}
		}
	}
	// P1': servers whose holder has an occurrence the audit does not list.
	escapedKey, anyEscape, anyUnchecked, guards := map[string]bool{}, map[string]bool{}, map[string]bool{}, map[string]map[string]bool{}
	for _, file := range p.order {
		if goTest(file) {
			continue
		}
		module := p.moduleOf(file)
		for _, h := range p.serverHolders(file) {
			scope := module + "\x00" + h.server.lib
			if h.server.unchecked && !h.server.panics {
				anyUnchecked[scope] = true
			}
			if !p.closed("server:"+h.server.lib, h.key, func(o goOcc) bool { return p.serverOcc(h.server.lib, o) }) {
				escapedKey[scope+"\x00"+h.key] = true
				anyEscape[scope] = true
			}
		}
	}
	// Versions (P4'), conditional (EMG-C1), run-time changes (EMG-U1),
	// escapes (P1'), checks (P5), middleware (P8).
	for _, t := range tools {
		if t.name != "" {
			// The admitted releases are the audited ones; a release
			// inside an audited line that was not read holds under EA-2
			// (inferred tier) or is outside (fact tier).
			v, ok := p.requirement(t.at.file, goSDKModule[t.server.lib])
			status, read := goAdmit(goSDKModule[t.server.lib], v)
			on := p.goSetAdmitted(goFamily(t.server.lib), "EA-2")
			switch {
			case !ok || status == goOutside:
				t.outside = true
			case status == goInLine && on:
				t.versionRead = read
			case status == goInLine:
				t.outside = true
			}
		}
		t.conditional = !p.unconditional("mcp", t.at)
		t.condEA5, t.mayNotRun = t.conditional, t.conditional
		if t.conditional {
			p.underNoMays(func() { t.mayNotRun = !p.unconditional("mcp", t.at) })
		}
		if p.goSetAdmitted(goFamily(t.server.lib), "EA-5") && t.conditional {
			p.underEA5(func() { t.condEA5 = !p.unconditional("mcp", t.at) })
		}
		if t.conditional {
			p.b.Tag("EMG-C1")
		}
		t.optionsUnread = t.server.optionsUnread
		scope := t.module + "\x00" + t.server.lib
		creation := strings.HasPrefix(t.server.key, "name:")
		if !t.test {
			holder := t.server.holder
			if holder != "" && !p.closed("server:"+t.server.lib, holder, func(o goOcc) bool { return p.serverOcc(t.server.lib, o) }) {
				t.escaped = true
			}
			t.escaped = t.escaped || !creation && anyEscape[scope] || creation && escapedKey[scope+"\x00"+holderOf(t.server.key)]
			for _, ch := range changes {
				if ch.module != t.module {
					continue
				}
				if ch.all {
					t.runtime = true
				}
				if ch.may {
					t.runtimeMay = true
				}
				for _, n := range ch.names {
					t.runtime = t.runtime || n == t.name
				}
			}
			t.unread = goAffected(unreadOn[scope], t.server.key)
			t.middleware = t.server.middleware || t.server.hooks || goAffected(middlewareOn[scope], t.server.key)
			t.hooks = t.server.hooks || goAffected(hooksOn[scope], t.server.key)
			if t.server.lib == goLibGo && (t.server.unchecked || !creation && anyUnchecked[scope]) {
				t.unchecked = true
			}
		} else {
			// A test file's server: its own options, and the middleware
			// and hooks of its test build (the module's non-test files and
			// the test files of its directory).
			dir := scope + "\x00" + path.Dir(t.at.file)
			t.middleware = t.server.middleware || t.server.hooks || goAffected(middlewareOn[scope], t.server.key) || goAffected(testMiddlewareOn[dir], t.server.key)
			t.hooks = t.server.hooks || goAffected(hooksOn[scope], t.server.key) || goAffected(testHooksOn[dir], t.server.key)
		}
		if !t.test && !t.outside {
			switch p.startupChecks("mcp", t.at.file, false) {
			case goCheckFail:
				t.checkFail = true
			case goCheckUnproven:
				t.unchecked = true
			}
		}
		if t.escaped || t.hooks {
			// Hooks, listing middleware or a server used where the rows
			// cannot follow it may change the listed tools: not proven
			// either way (RG D2: runtime_changed_unknown, never true).
			t.runtimeMay = true
		}

		if t.unchecked || t.escaped || t.middleware || t.unread {
			p.b.Tag("EMG-H1")
		}
		if t.server.lib == goLibM3 && (t.task && unreadPlain[t.module] || !t.task && unreadTask[t.module]) {
			t.clashUnread = true
		}
		// EMG-P2 (go-sdk): the registration panics when it runs; only an
		// unconditional one is claimed to (P3, R11).
		if t.candidate && !t.outside {
			p.b.Tag("EMG-P2")
			t.errored = true
			if !t.conditional && !t.buildPanics {
				t.panicNote = fmt.Sprintf("the registration of MCP tool %q at line %d panics at startup (go-sdk: input schema missing or not of type object)", t.name, t.call.Span.StartLine)
				if t.inferPanics {
					t.panicNote = fmt.Sprintf("the registration of MCP tool %q at line %d panics at startup (go-sdk: the schema inferred from the handler's types fails, jsonschema-go refuses a jsonschema tag that is empty or starts with WORD=)", t.name, t.call.Span.StartLine)
				}
			}
		}
	}
	byName := map[string][]*goTool{}
	for _, t := range tools {
		if t.name != "" {
			k := fmt.Sprintf("%s\x00%v\x00%s", t.module, t.test, t.name)
			byName[k] = append(byName[k], t)
		}
	}
	keys := make([]string, 0, len(byName))
	for k := range byName {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		group := byName[k]
		if len(group) < 2 {
			continue
		}
		p.duplicates(group, tools)
	}
	// A registration that may run (every claimed one: a registration no
	// run reaches is not claimed) whose check is not proven to pass, or
	// fails, may end the program when its server is built: it guards every
	// claim of that server (P5). A proven failure fails every run that
	// reaches it and guards in both tiers (guardErrored); under EA-5 a
	// conditional failing registration may run on every run
	// (guardErroredEA5).
	errorGuards, errorGuardsEA5 := map[string]map[string]bool{}, map[string]map[string]bool{}
	for _, t := range tools {
		if !t.test && !t.outside && (t.unchecked || t.errored) {
			note(guards, t.module+"\x00"+t.server.lib, t.server.key)
		}
		if !t.test && !t.outside && t.errored {
			note(errorGuards, t.module+"\x00"+t.server.lib, t.server.key)
			if !t.condEA5 {
				note(errorGuardsEA5, t.module+"\x00"+t.server.lib, t.server.key)
			}
		}
	}
	for _, t := range tools {
		scope := t.module + "\x00" + t.server.lib
		if !t.test && !t.unchecked && goAffected(guards[scope], t.server.key) {
			t.unchecked = true
			p.b.Tag("EMG-H1")
		}
		if !t.test && goAffected(errorGuards[scope], t.server.key) {
			t.guardErrored = true
		}
		if !t.test && goAffected(errorGuardsEA5[scope], t.server.key) {
			t.guardErroredEA5 = true
		}
	}
	sort.SliceStable(tools, func(i, j int) bool {
		a, b := tools[i], tools[j]
		if a.at.file != b.at.file {
			return a.at.file < b.at.file
		}
		if a.call.Span.StartLine != b.call.Span.StartLine {
			return a.call.Span.StartLine < b.call.Span.StartLine
		}
		if a.call.Span.StartColumn != b.call.Span.StartColumn {
			return a.call.Span.StartColumn < b.call.Span.StartColumn
		}
		return a.order < b.order
	})
	for _, t := range tools {
		if t.name == "" {
			p.b.Diagnose(t.at.file, "info", CodeToolNameDynamic, fmt.Sprintf("the tool name of the MCP registration at line %d is not a string literal or constant", t.call.Span.StartLine))
			continue
		}
		ownerID, ownerName := p.owner(t.at.rec)
		lib := t.server.lib
		assumes := map[string]bool{}
		// Library code the repository holds or names (a vendor
		// directory, a replace): every claim rests on EA-2, or none is
		// made (RG A4).
		subRead, sub := p.substituted(t.at.file, goSDKModule[lib])
		if sub && (subRead == "" || !p.goSetAdmitted(goFamily(lib), "EA-2")) {
			continue
		}
		if sub {
			t.versionRead = subRead
		}
		tool := Tool{Site: Site{File: t.at.file, Owner: ownerID, OwnerName: ownerName, Span: t.call.Span, Hash: t.call.Hash}, Row: t.row, Name: t.name, Library: lib,
			Title: t.title, ReadOnly: t.readOnly, Destructive: t.destructive, Conditional: t.conditional, Handler: t.handler, Task: t.task, RuntimeChanged: t.runtime}
		switch {
		case t.outside:
			// Outside the versions read nothing but the name is proven.
			tool.Handler = Handler{Kind: HandlerUnproven}
			tool.VersionBasis = BasisUnknown
		case t.shadowed:
			tool.Handler = Handler{Kind: HandlerNone}
			tool.Extra = map[string]any{"shadowed": true}
		case t.duplicate || t.errored || t.clashUnread || t.escaped || t.unread || t.optionsUnread || t.guardErrored || t.checkFail || t.schemaRepo:
			tool.Handler = Handler{Kind: HandlerUnproven}
		case t.unchecked || t.middleware:
			// The inferred tier: a registration-time or startup check
			// the rows do not evaluate passes (EA-3; one proven to fail
			// refuses above), middleware and hooks pass each call to the
			// registered handler (EA-4).
			switch {
			case t.guardErroredEA5, t.middleware && t.handler.Kind != HandlerFunction:
				tool.Handler = Handler{Kind: HandlerUnproven}
			default:
				if t.unchecked && t.handler.Kind != HandlerUnproven {
					assumes["EA-3"] = true
				}
				if t.middleware {
					assumes["EA-4"] = true
				}
			}
		}
		// A part of the record is claimed in the inferred tier only when
		// every set it rests on is admitted for the family (D3): the
		// handler under EA-3 and EA-4, the registration's running under
		// EA-5; otherwise that part stays as the fact tier states it.
		family := goFamily(lib)
		if assumes["EA-3"] && !p.goSetAdmitted(family, "EA-3") || assumes["EA-4"] && !p.goSetAdmitted(family, "EA-4") {
			tool.Handler = Handler{Kind: HandlerUnproven}
			delete(assumes, "EA-3")
			delete(assumes, "EA-4")
		}
		if t.conditional && !t.condEA5 && !t.guardErroredEA5 && !t.errored && p.goSetAdmitted(family, "EA-5") {
			assumes["EA-5"] = true
		}
		if t.versionRead != "" {
			assumes["EA-2"] = true
		}
		if in, ok := p.goInference(family, assumes, t.versionRead); ok {
			tool.Inference = in
			if assumes["EA-5"] {
				tool.Conditional = false
			}
		} else {
			// Not reached: every set named above is admitted.
			if assumes["EA-3"] || assumes["EA-4"] || assumes["EA-2"] {
				tool.Handler = Handler{Kind: HandlerUnproven}
			}
			if assumes["EA-2"] {
				tool.VersionBasis = BasisUnknown
			}
		}
		// Unknown is absent (EF-2): the change scan reads neither a test
		// file's own servers nor the library outside the read versions, so
		// no change found there is no proof of "unchanged"; hooks, listing
		// middleware and an escaped server may change the listing, which
		// no row proves either way (RG D2).
		if !t.runtime && (t.test || t.outside || t.runtimeMay) {
			if tool.Extra == nil {
				tool.Extra = map[string]any{}
			}
			tool.Extra["runtime_changed_unknown"] = true
		}
		if t.panicNote != "" && !t.outside && t.versionRead == "" {
			// A startup panic is a fact only at an audited release.
			p.b.Diagnose(t.at.file, "warning", CodeRegistrationError, t.panicNote)
		}
		if t.duplicate && !t.shadowed {
			p.b.Diagnose(t.at.file, "warning", CodeToolDuplicate, fmt.Sprintf("MCP tool %q is registered more than once and which registration is served is not proven (line %d)", t.name, t.call.Span.StartLine))
		}
		p.b.Tool(tool)
	}
	for _, u := range unread {
		kind := "AddTools"
		if u.task {
			kind = "AddTaskTools"
		}
		p.b.Diagnose(u.at.file, "info", CodeToolsUnread, fmt.Sprintf("an %s argument at line %d is not a literal server.ServerTool or server.ServerTaskTool; its tools are not read", kind, u.call.Span.StartLine))
	}
}

// goAffected reports whether events on the server keys of one module and
// SDK reach a registration on key: an event on any server ("*") or on a
// server of unproven identity reaches every registration; one on a
// creation site reaches that site's registrations and those of unproven
// identity (the site may flow there).
func goAffected(events map[string]bool, key string) bool {
	if len(events) == 0 {
		return false
	}
	if !strings.HasPrefix(key, "name:") {
		return true
	}
	for k := range events {
		if k == "*" || !strings.HasPrefix(k, "name:") || k == key {
			return true
		}
	}
	return false
}

// holderOf returns the variable key of a creation-site server key.
func holderOf(key string) string {
	return strings.TrimPrefix(key, "name:")
}

// goTestServer reports a server key that names a creation site or a
// parameter in the test file (P6: a test file's registrations are claimed
// only on its own servers).
func goTestServer(key, file string) bool {
	return strings.HasPrefix(key, "name:"+file+"#") || strings.HasPrefix(key, "param:"+file+"#")
}

// goHolder is a name holding a server: a local or package-level var bound
// to a constructor call.
type goHolder struct {
	key    string
	server goServer
}

// serverHolders lists the names of a file bound to a server constructor
// call (their occurrences decide whether the server escapes, P1').
func (p *goPass) serverHolders(file string) []goHolder {
	var out []goHolder
	try := func(at goAt, name string) {
		if name == "" || name == "_" {
			return
		}
		e := &facts.GoExpr{Kind: facts.GoIdentifier, Name: name}
		if s, ok := p.server(at, e, 0); ok && strings.HasPrefix(s.key, "name:") {
			out = append(out, goHolder{key: holderOf(s.key), server: s})
		}
	}
	for _, v := range p.files[file].Go.Entry.Vars {
		for _, n := range v.Names {
			try(goAt{file: file}, n)
		}
	}
	for _, r := range p.records[file] {
		for _, b := range r.f.Bindings {
			if b.Kind != facts.GoBindDefine && b.Kind != facts.GoBindVar {
				continue
			}
			for _, n := range b.Names {
				// Resolved where the name's scope starts.
				try(r.atPos(b.Block, goSpanEnd(b.Span)), n)
			}
		}
	}
	return out
}

// mcpEvent reports an MCP root event (P3', A7): go-sdk Server.Run,
// mark3labs ServeStdio, and Listen or Start on the stdio, SSE or
// streamable HTTP server built from a server.
func (p *goPass) mcpEvent(at goAt, c *facts.GoEntryCall) bool {
	cl := callee(c.Call)
	if cl == nil || cl.Kind != facts.GoSelector {
		return false
	}
	if cl.Name == "Run" && len(c.Call.Args) == 2 {
		s, ok := p.server(at, cl.Object, 0)
		return ok && s.lib == goLibGo
	}
	if p.isLib(at, cl, goM3Server, "ServeStdio") {
		return true
	}
	if cl.Name != "Listen" && cl.Name != "Start" {
		return false
	}
	x, xat := cl.Object, at
	if x != nil && x.Kind == facts.GoIdentifier {
		v, vat, idx, ok := p.value(at, x.Name)
		if !ok || idx != 0 {
			return false
		}
		x, xat = v, vat
	}
	if x == nil || x.Kind != facts.GoCall {
		return false
	}
	xc := callee(*x)
	for _, n := range []string{"NewStdioServer", "NewSSEServer", "NewStreamableHTTPServer"} {
		if p.isLib(xat, xc, goM3Server, n) {
			return true
		}
	}
	return false
}

// fillTool sets a registration's name, hints and handler.
func (p *goPass) fillTool(t *goTool, spec toolSpec, at goAt, h *facts.GoExpr, mark3labs bool) {
	p.b.Tag(t.row)
	if !spec.ok {
		return
	}
	t.name, t.title, t.readOnly, t.destructive = spec.name, spec.title, spec.readOnly, spec.destructive
	if h != nil && mark3labs && h.Kind == facts.GoCall && len(h.Args) == 1 {
		c := callee(*h)
		if p.isLib(at, c, goM3MCP, "NewTypedToolHandler") || p.isLib(at, c, goM3MCP, "NewStructuredToolHandler") {
			h = &h.Args[0]
		}
	}
	t.handler = p.handler(at, h, "EMG-H1")
	if t.handler.Kind != HandlerFunction {
		p.b.Tag("EMG-H1")
	}
}

// goToolSetNames are the method names that may change a server's tool
// set (or its listing and handlers).
var goToolSetNames = map[string]bool{
	"AddTool": true, "AddTools": true, "AddTaskTool": true, "AddTaskTools": true, "SetTools": true, "DeleteTools": true,
	"RemoveTools": true, "AddSessionTool": true, "AddSessionTools": true, "DeleteSessionTools": true, "RegisterSession": true,
	"Use": true, "GetHooks": true, "AddReceivingMiddleware": true, "AddSendingMiddleware": true,
}

// changesBetween reports a call between two registrations in one function
// that may change the tool set (P7, A12): a tool-set method that is not a
// registration of another proven name, a call of a module function that
// reaches one, or a call of a value the rows cannot resolve.
func (p *goPass) changesBetween(a, b *goTool, all []*goTool) bool {
	r := a.at.rec
	for i := range r.f.Calls {
		c := &r.f.Calls[i]
		if !goEndsBefore(a.call.Span, c.Span) || !goEndsBefore(c.Span, b.call.Span) {
			continue
		}
		at := r.atPos(c.Block, c.Span)
		if p.callChangesTools(at, c, a.name, all, 0) {
			return true
		}
		// A field holding the server may be stored by any module
		// function called between (A10).
		if strings.Contains(a.server.key, "field:") && p.funcDecl(at, callee(c.Call)) != nil {
			return true
		}
	}
	return false
}

// callChangesTools reports a call that may change the tool set.
func (p *goPass) callChangesTools(at goAt, c *facts.GoEntryCall, name string, all []*goTool, depth int) bool {
	cl := callee(c.Call)
	if cl == nil || depth > goMaxDepth {
		return true
	}
	if cl.Kind == facts.GoSelector && goToolSetNames[cl.Name] {
		for _, t := range all {
			if t.call == c && t.name != "" && t.name != name {
				return false
			}
		}
		return true
	}
	if d := p.funcDecl(at, cl); d != nil {
		return p.declChangesTools(d, depth+1)
	}
	if cl.Kind == facts.GoSelector {
		if imp, ok := p.pkg(at, cl.Object); ok && imp.files == nil {
			// A library function (the SDKs' own are listed by name).
			return false
		}
		// A method of a value whose type is not stated: any module
		// method of that name.
		for _, f := range p.order {
			for key, d := range p.decls[f] {
				if strings.HasSuffix(key, "."+cl.Name) && p.declChangesTools(d, depth+1) {
					return true
				}
			}
		}
		return false
	}
	// A predeclared function, or a function value (a package-level var
	// named like a builtin holds one: VF2 A1).
	if goBuiltinFuncs[cl.Name] {
		return !p.builtin(at, cl.Name)
	}
	return at.declared(cl.Name)
}

// declChangesTools reports a declaration whose calls (its literals'
// included) may change the tool set.
func (p *goPass) declChangesTools(d *goRec, depth int) bool {
	key := d.file + "#" + strconv.Itoa(d.index)
	if v, ok := p.toolsMemo[key]; ok {
		return v
	}
	p.toolsMemo[key] = false
	v := false
	for _, r := range p.records[d.file] {
		if r.decl != d || v {
			continue
		}
		for i := range r.f.Calls {
			c := &r.f.Calls[i]
			cl := callee(c.Call)
			if cl != nil && cl.Kind == facts.GoSelector && goToolSetNames[cl.Name] {
				v = true
				break
			}
			if f := p.funcDecl(r.atPos(c.Block, c.Span), cl); f != nil && f != d && p.declChangesTools(f, depth+1) {
				v = true
				break
			}
		}
	}
	p.toolsMemo[key] = v
	return v
}

// sameServer reports two registrations proven to be on one server: equal
// non-empty keys. distinctServers reports two proven to be on different
// servers: two creation sites (P2, R9).
func sameServer(a, b *goTool) bool { return a.server.key != "" && a.server.key == b.server.key }

func distinctServers(a, b *goTool) bool {
	return a.server.key != b.server.key && strings.HasPrefix(a.server.key, "name:") && strings.HasPrefix(b.server.key, "name:")
}

// duplicates applies EMG-P1 and EMG-P2 to the registrations of one name in
// one module: registrations on servers proven distinct are independent; on
// one proven server the later wins when both are proven to run in
// straight-line order in one function (P3); a task tool and a tool of one
// name on one server panic when both run; anything else is a duplicate
// whose served registration is not proven.
func (p *goPass) duplicates(group, all []*goTool) {
	sort.SliceStable(group, func(i, j int) bool { return group[i].order < group[j].order })
	for i, a := range group {
		for _, b := range group[i+1:] {
			if !sameServer(a, b) && !distinctServers(a, b) || a.escaped || b.escaped || a.hooks || b.hooks {
				// The identity is not proven: any of them may be served.
				p.b.Tag("EMG-P1")
				for _, t := range group {
					t.duplicate = true
				}
				return
			}
		}
	}
	byKey := map[string][]*goTool{}
	var keys []string
	for _, t := range group {
		if byKey[t.server.key] == nil {
			keys = append(keys, t.server.key)
		}
		byKey[t.server.key] = append(byKey[t.server.key], t)
	}
	for _, k := range keys {
		same := byKey[k]
		if len(same) < 2 {
			continue
		}
		last := same[len(same)-1]
		ordered := last.at.rec != nil && !last.at.rec.constrained
		for _, t := range same {
			ordered = ordered && t.at.rec == last.at.rec && t.at.rec.straight(t.at.block, t.at.pos)
		}
		// P7: no statement between two of them may change the tool set.
		for i := 1; ordered && i < len(same); i++ {
			ordered = !p.changesBetween(same[i-1], same[i], all)
		}
		tasks, plain, allRun, allServe := false, false, true, true
		everyTask, everyPlain := false, false
		for _, t := range same {
			tasks = tasks || t.task
			plain = plain || !t.task
			// A registration whose tool may be deleted at run time is no
			// proven part of a clash (P7).
			allRun = allRun && !t.conditional && !t.runtime && !t.runtimeMay
			allServe = allServe && !t.mayNotRun && !t.runtime && !t.runtimeMay
			if !t.mayNotRun && !t.runtime && !t.runtimeMay {
				everyTask = everyTask || t.task
				everyPlain = everyPlain || !t.task
			}
		}
		for i := 1; allRun && i < len(same); i++ {
			if same[i].at.rec == same[i-1].at.rec && p.changesBetween(same[i-1], same[i], all) {
				allRun = false
			}
		}
		if tasks && plain {
			if !allRun && allServe && same[0].server.lib == goLibM3 {
				// The clash runs on every serving run (only calls that
				// exit or block make it conditional): no panic claimed,
				// the server's claims guarded (errored).
				p.b.Tag("EMG-P2")
				for _, t := range same {
					t.errored, t.duplicate = true, true
				}
				continue
			}
			if !allRun && same[0].server.lib == goLibM3 && (everyTask && plain || everyPlain && tasks) {
				// One kind is registered on every serving run: a run that
				// reaches a registration of the other kind fails (no panic
				// claimed; the server's claims refused in both tiers).
				p.b.Tag("EMG-P2")
				for _, t := range same {
					t.errored, t.duplicate = true, true
				}
				continue
			}
			if !allRun || same[0].server.lib != goLibM3 {
				// A clash that may not happen: not claimed as a panic
				// (P3, R11). On mark3labs it may happen on some serving
				// run: a check the rows do not evaluate, which guards the
				// server (EA-3).
				p.b.Tag("EMG-P1")
				for _, t := range same {
					t.duplicate = true
					if same[0].server.lib == goLibM3 {
						t.unchecked = true
					}
				}
				continue
			}
			p.b.Tag("EMG-P2")
			var lines []string
			for _, t := range same {
				t.errored = true
				lines = append(lines, strconv.Itoa(t.call.Span.StartLine))
			}
			if ordered {
				// The first registration whose kind differs from an
				// earlier one panics (server.go:1138, 1171).
				for _, t := range same[1:] {
					if t.task != same[0].task {
						t.panicNote = fmt.Sprintf("the registration of MCP tool %q at line %d panics at startup (mark3labs: the name is registered both as a task tool and as a tool)", t.name, t.call.Span.StartLine)
						break
					}
				}
			} else {
				same[0].panicNote = fmt.Sprintf("MCP tool %q is registered both as a task tool and as a tool on one server (lines %s): one of these registrations panics at startup", same[0].name, strings.Join(lines, ", "))
			}
			continue
		}
		p.b.Tag("EMG-P1")
		for _, t := range same[:len(same)-1] {
			t.shadowed = ordered
			t.duplicate = !ordered
		}
		last.duplicate = !ordered
	}
}
