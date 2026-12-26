package entry

import (
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/testscope"
)

// TypeScriptTable is the claim contract for commander (and
// @commander-js/extra-typings), yargs and the TypeScript MCP SDK v1 and
// v2, section "Claim contract" of docs/contract/claims/entry-typescript.md
// (rows ECM-, EYA-, EMT-).
var TypeScriptTable = Table{
	Name:    "typescript",
	Doc:     "docs/contract/claims/entry-typescript.md",
	Section: "## Claim contract",
	Rows: []string{
		"ECM-K1", "ECM-K2", "ECM-K3", "ECM-R1", "ECM-R2", "ECM-R3", "ECM-R4", "ECM-R5", "ECM-C1", "ECM-H1", "ECM-H2", "ECM-P1", "ECM-P2",
		"ECM-U1", "ECM-U2", "ECM-U3", "ECM-U4", "ECM-D",
		"EYA-K1", "EYA-K2", "EYA-K3", "EYA-R1", "EYA-R3", "EYA-R4", "EYA-R5", "EYA-R6", "EYA-C1", "EYA-C2", "EYA-H1", "EYA-P1", "EYA-P2", "EYA-P3",
		"EYA-U1", "EYA-U2", "EYA-U3", "EYA-D",
		"EMT-K1", "EMT-K2", "EMT-K3", "EMT-K4", "EMT-R1", "EMT-R2", "EMT-R3", "EMT-C1", "EMT-C2", "EMT-H1", "EMT-P1", "EMT-P2", "EMT-P3", "EMT-U1", "EMT-U2",
		"EMT-U3", "EMT-U4", "EMT-D",
	},
}

// The TypeScript family is merged: its pass reads commander and yargs
// commands (transport cli) and MCP SDK tools (transport mcp), for files of
// the languages typescript, tsx and javascript (familyLanguages).
func init() {
	MarkTransportRead("typescript", TransportCLI, TransportMCP)
}

// TypeScriptInferred is the inferred tier table of the TypeScript
// families (claim file sections "Inferred tier confidence", "Inferred tier
// adjudication" and "Inferred tier families"): one row per family and
// assumption set its records can name (design record D3, keyed as
// GoInferred), with the counts of the adjudication of the corpora by
// units TC, TF3, TS2, TS3 and TS4 (the T104 task records). Each row emits inferred records in the evidence
// band its count gives (InferredFamily.Band), unless an adjudicated claim
// was wrong; a record is inferred only when every set it names has a row
// of its family, at the lowest confidence and the weakest band of those
// rows.
var TypeScriptInferred = []InferredFamily{
	{Family: "commander", Set: "EA-1", Adjudicated: 30, Wrong: 0},
	{Family: "commander", Set: "EA-2", Adjudicated: 46, Wrong: 0},
	{Family: "commander", Set: "EA-3", Adjudicated: 118, Wrong: 0},
	{Family: "commander", Set: "EA-5", Adjudicated: 50, Wrong: 0},
	{Family: "commander", Set: "EA-6", Adjudicated: 73, Wrong: 0},
	{Family: "commander", Set: "EA-7", Adjudicated: 118, Wrong: 0},
	{Family: "yargs", Set: "EA-1", Adjudicated: 36, Wrong: 0},
	{Family: "yargs", Set: "EA-2", Adjudicated: 39, Wrong: 0},
	{Family: "yargs", Set: "EA-3", Adjudicated: 82, Wrong: 0},
	{Family: "yargs", Set: "EA-5", Adjudicated: 73, Wrong: 0},
	{Family: "yargs", Set: "EA-6", Adjudicated: 28, Wrong: 0},
	{Family: "yargs", Set: "EA-7", Adjudicated: 82, Wrong: 0},
	{Family: "mcp-typescript", Set: "EA-1", Adjudicated: 0, Wrong: 0},
	{Family: "mcp-typescript", Set: "EA-2", Adjudicated: 33, Wrong: 0},
	{Family: "mcp-typescript", Set: "EA-3", Adjudicated: 75, Wrong: 0},
	{Family: "mcp-typescript", Set: "EA-5", Adjudicated: 7, Wrong: 0},
	{Family: "mcp-typescript", Set: "EA-6", Adjudicated: 7, Wrong: 0},
	{Family: "mcp-typescript", Set: "EA-7", Adjudicated: 75, Wrong: 0},
}

// The library specifiers the rows read (facts.TSEntryLibraries).
const (
	tsCommander = "commander"
	tsExtra     = "@commander-js/extra-typings"
	tsYargs     = "yargs"
	tsSDK       = "@modelcontextprotocol/sdk"
	tsServer    = "@modelcontextprotocol/server"
)

// tsFamily names the inferred tier family of a library.
func tsFamily(lib string) string {
	switch lib {
	case tsCommander, tsExtra:
		return "commander"
	case tsYargs:
		return "yargs"
	}
	return "mcp-typescript"
}

// tsFile is one TypeScript or JavaScript file with an entry payload.
type tsFile struct {
	path  string
	e     *facts.TSEntry
	nodes []contract.Node
	test  bool
	// The per-record tables below are built once (prepare).
	decl       []map[string][]int
	events     [][]tsEvent
	reach      []map[int]bool
	owners     [][]tsOwnerSpan
	referenced []map[int]bool
	// tdz marks, per record, the bindings a read before their declaration
	// runs throws on (let, const, class, using: TSBinding.TDZ).
	tdz []map[tsSlotKey]bool
	// freeReads are, per record, the indexes of the Uses no event
	// evaluates that name a tdz binding, in source order.
	freeReads [][]int
	prepared  bool
}

// tsPass is the TypeScript entry pass over one index.
type tsPass struct {
	// tree lists the commands of the program emitProgram emits up to
	// commandLimit.
	tree      *commandTree[*tsObj]
	in        Input
	b         *Builder
	files     map[string]*tsFile
	order     []string
	manifests map[string]tsManifest
	versions  map[string]tsVersion
	// importers maps a file to the files that load it (any module record).
	importers map[string][]string
	prog      *tsProg
	// built maps compiled output the repository does not hold to its
	// source (GTS-46, buildOutputs).
	built map[string]*tsBuilt
	// mappedEntry marks a program entry a bin target names through
	// compiled output (GTS-16, GTS-46): the process's entry file is the
	// output, which may inline the modules the source imports.
	mappedEntry map[string]bool
	// mappedBy is how each mapped entry's bin target is written
	// (pass_typescript_format.go).
	mappedBy map[string]tsMapped
	// stemMapped marks a program entry a bin target names through output
	// a build step the rows do not read writes, mapped by the target's
	// stem (stemTarget): every claim of the program rests on EA-7.
	stemMapped map[string]bool
	// protoWrites: 0 not computed, 1 a file writes a built-in prototype,
	// -1 none does (prototypesWritten); globalWrites the global names the
	// repository's files write (globalNames).
	protoWrites int
	// objProtoWrites: 0 not computed, 1 a file may write Object.prototype
	// (objectPrototypeWritten), -1 none does.
	objProtoWrites int
	globalWrites   map[string]bool
	// uncaughtSeen: 0 not computed, 1 a file names an uncaught-exception
	// listener or capture callback, -1 none does (listensUncaught).
	uncaughtSeen int
	// launched are the files the repository runs as a process entry
	// outside `bin` (launchedFiles, GTS-50).
	launched map[string]bool
	// nodeCache memoises resolveRuntime per file, specifier and runtime.
	nodeCache map[string]tsResolved
}

// passTypeScript reads the cached TypeScript and JavaScript entry syntax
// (TypeScriptFacts.Entry) and claims commander and yargs commands and MCP
// SDK tools through b (docs/contract/claims/entry-typescript.md).
func passTypeScript(in Input, b *Builder) error {
	p := &tsPass{in: in, b: b, files: map[string]*tsFile{}, manifests: map[string]tsManifest{}, versions: map[string]tsVersion{},
		importers: map[string][]string{}, mappedEntry: map[string]bool{}, mappedBy: map[string]tsMapped{}}
	gated := false
	for file, fx := range in.TypeScript {
		if fx.TypeScript == nil || fx.TypeScript.Entry == nil || !fx.TypeScript.EntryValid() {
			continue
		}
		if tsDeclarationFile(file) {
			// GTS-3: declaration files are never evaluated.
			continue
		}
		f := &tsFile{path: file, e: fx.TypeScript.Entry, test: testscope.Classify(file, in.Tests) == testscope.Test}
		for _, n := range fx.Nodes {
			if n.Kind == "function" || n.Kind == "method" || n.Kind == "class" {
				f.nodes = append(f.nodes, n)
			}
		}
		p.files[file] = f
		p.order = append(p.order, file)
		gated = gated || f.e.Gate == facts.TSGateImport
	}
	if !gated {
		return nil
	}
	sort.Strings(p.order)
	for _, file := range p.order {
		f := p.files[file]
		for _, m := range f.e.Modules {
			if m.Source == "" {
				continue
			}
			if r := p.resolveRepo(file, m.Source); r != "" {
				p.importers[r] = append(p.importers[r], file)
			}
		}
	}
	for _, entry := range p.entries() {
		p.runProgram(entry)
		p.release()
	}
	return nil
}

// release drops the evaluator's working state once a program is emitted:
// the program's module instances, values and control-flow data (p.prog)
// and every file's per-record tables, which the next program that
// evaluates the file builds again (tsFile.prepare). Only what the pass
// reads across programs stays: the parsed manifests and versions, the
// import graph, the repository-wide answers (global writes, prototype
// writes, uncaught listeners, launched files, build outputs) and the
// resolution memo. A program's records are already in the builder.
func (p *tsPass) release() {
	p.prog = nil
	for _, f := range p.files {
		f.release()
	}
}

func tsDeclarationFile(file string) bool {
	return strings.HasSuffix(file, ".d.ts") || strings.HasSuffix(file, ".d.mts") || strings.HasSuffix(file, ".d.cts")
}

// resolveRepo resolves a specifier of file to a repository file with an
// entry payload, or "".
func (p *tsPass) resolveRepo(file, spec string) string {
	if k, target := p.resolveSpec(file, spec); k == tsModRepo {
		return target
	}
	return ""
}

// tsModKind is what a module specifier names.
type tsModKind int

const (
	tsModUnknown tsModKind = iota
	tsModRepo
	tsModLibrary
	tsModPackage // another package: its code is outside the repository
	tsModBuiltin
	tsModData // a repository file that runs nothing
)

// resolveSpec classifies a specifier of file: a repository file, an
// admitted library (with its entry module key), another package, a Node
// built-in or unknown (GTS-7, GTS-13, GTS-23). Where Node's resolution
// (nodeResolve, GTS-52) names a repository file, that is the module the
// program loads; otherwise the TypeScript resolver's reading stands.
func (p *tsPass) resolveSpec(file, spec string) (tsModKind, string) {
	kind, target := p.resolveSpecTS(file, spec)
	if kind == tsModBuiltin || kind == tsModLibrary || p.in.Modules == nil || spec == "" {
		return kind, target
	}
	if nk, nt, ok := p.resolveRuntime(file, spec); ok {
		if (nk != kind || nt != target) && tsTrace != nil {
			tsTrace(fmt.Sprintf("node resolution %s %q: %s kind %d (the TypeScript resolver: %s kind %d)", file, spec, nt, nk, target, kind))
		}
		return nk, nt
	}
	return kind, target
}

// resolveRuntime resolves a specifier of file as the runtime that runs
// the current program does (GTS-52): Node's condition set for the sites
// that load it (require() and `import x = require()`, or a program ts-node
// compiles to CommonJS: "require"; other imports: "import"), esbuild's in
// a bundle, and relative specifiers only in a program plain node runs.
// ok false when Node's rules name no repository file; a module loaded by
// both kinds of site that resolve apart is unknown.
func (p *tsPass) resolveRuntime(file, spec string) (tsModKind, string, bool) {
	relative, bundle, allRequire := false, false, false
	if g := p.prog; g != nil {
		relative = g.nodeRelative
		bundle = len(g.builtBy) > 0 || tsBundler(p.mappedBy[g.entry].by) && p.mappedEntry[g.entry]
		allRequire = g.mode.cjs
	}
	key := fmt.Sprintf("%s\x00%s\x00%v%v%v", file, spec, relative, bundle, allRequire)
	if r, ok := p.nodeCache[key]; ok {
		return r.kind, r.target, r.ok
	}
	req, imp := false, false
	if f := p.files[file]; f != nil {
		for _, m := range f.e.Modules {
			if m.Source != spec {
				continue
			}
			switch m.Kind {
			case facts.TSModRequire, facts.TSModImportEquals:
				req = true
			default:
				imp = true
			}
		}
	}
	if allRequire {
		req, imp = req || imp, false
	}
	if !req && !imp {
		imp = true
	}
	conds := func(require bool) map[string]bool {
		switch {
		case bundle && require:
			return tsBundleRequireConds
		case bundle:
			return tsBundleImportConds
		case require:
			return tsNodeRequireConds
		}
		return tsNodeImportConds
	}
	var out tsResolved
	var got []tsNodeRes
	if req {
		got = append(got, p.nodeResolve(file, spec, true, relative, conds(true)))
	}
	if imp {
		got = append(got, p.nodeResolve(file, spec, false, relative && !bundle, conds(false)))
	}
	switch {
	case len(got) == 2 && got[0] != got[1] && (got[0].decided || got[1].decided):
		out = tsResolved{kind: tsModUnknown, ok: true}
	case got[0].decided:
		out = tsResolved{kind: tsModData, target: got[0].file, ok: true}
		if _, ok := p.files[got[0].file]; ok {
			out.kind = tsModRepo
		}
	}
	if p.nodeCache == nil {
		p.nodeCache = map[string]tsResolved{}
	}
	p.nodeCache[key] = out
	return out.kind, out.target, out.ok
}

// tsResolved is a cached outcome of resolveRuntime.
type tsResolved struct {
	kind   tsModKind
	target string
	ok     bool
}

// resolveSpecTS is resolveSpec as the TypeScript resolver reads it.
func (p *tsPass) resolveSpecTS(file, spec string) (tsModKind, string) {
	if p.in.Modules == nil || spec == "" {
		return tsModUnknown, ""
	}
	if strings.HasPrefix(spec, "node:") || tsBuiltinModules[spec] {
		return tsModBuiltin, strings.TrimPrefix(spec, "node:")
	}
	r := p.in.Modules.Resolve(file, spec)
	if r.File != "" {
		if _, ok := p.files[r.File]; ok {
			return tsModRepo, r.File
		}
		// A repository file without an entry payload: data (JSON, an
		// asset) or code with nothing the capture keeps (no function,
		// call, store, throw, class or module record): it runs nothing.
		return tsModData, r.File
	}
	if r.Package() {
		if lib := facts.TSEntryLibrary(spec); lib != "" {
			return tsModLibrary, spec
		}
		return tsModPackage, spec
	}
	if strings.HasPrefix(spec, "./") || strings.HasPrefix(spec, "../") {
		// Compiled output the build writes from a committed source
		// (GTS-46).
		if src := p.builtSource(path.Clean(path.Join(path.Dir(file), spec))); src != "" {
			return tsModRepo, src
		}
	}
	return tsModUnknown, ""
}

// tsBuiltinModules are the Node built-in modules the runtime audit lists
// by bare name, and vm (grammar row TSG-197).
var tsBuiltinModules = map[string]bool{"fs": true, "fs/promises": true, "path": true, "os": true, "url": true, "util": true, "events": true,
	"child_process": true, "process": true, "module": true, "timers": true, "timers/promises": true, "worker_threads": true, "vm": true}

// entries returns the program entry files (GTS-4..GTS-6, GTS-15): every
// file a package.json bin names, every non-test file with a full capture
// that no non-test file of the repository loads, and every non-test file
// with a branch on the process entry (a "run as main" guard) that a
// package script runs with a runner the rows read (GTS-50). Each runs as
// its own process.
func (p *tsPass) entries() []string {
	seen := map[string]bool{}
	var out []string
	binPackages := map[string]bool{}
	for _, src := range p.manifestFiles() {
		m, _ := p.manifest(src)
		for _, target := range m.bin {
			binPackages[path.Dir(src)] = true
			t := p.binTarget(path.Dir(src), target)
			if f, ok := p.files[t]; ok && !f.test && !seen[t] {
				seen[t] = true
				out = append(out, t)
			}
			if t != path.Clean(path.Join(path.Dir(src), target)) {
				p.mappedEntry[t] = true
			}
		}
	}
	for _, file := range p.order {
		f := p.files[file]
		if f.test || f.e.Lite || seen[file] || f.e.Gate == facts.TSGateBuild {
			continue
		}
		if p.launchedFiles()[file] {
			// A package script, a literal child process or a workflow step
			// of the repository runs the module as the process's entry: its
			// own program, where its guards are decided (GTS-50).
			seen[file] = true
			out = append(out, file)
			continue
		}
		// A package with a bin field runs its bin targets (GTS-4): its
		// other files are programs only when a bin reaches them.
		if dir, ok := p.packageDir(file); ok && binPackages[dir] {
			continue
		}
		// Loaded by a non-test file outside its own import closure (a
		// module of an import cycle with it is still its own program).
		loaded := false
		var closure map[string]bool
		for _, imp := range p.importers[file] {
			if p.files[imp].test {
				continue
			}
			if closure == nil {
				closure = p.closureOf(file)
			}
			if !closure[imp] {
				loaded = true
				break
			}
		}
		if !loaded {
			seen[file] = true
			out = append(out, file)
		}
	}
	sort.Strings(out)
	return out
}

// packageDir returns the directory of the nearest package.json above a
// file (GTS-1).
func (p *tsPass) packageDir(file string) (string, bool) {
	for d := path.Dir(file); ; d = path.Dir(d) {
		mf := path.Join(d, "package.json")
		if _, ok := p.manifest(mf); ok {
			return d, true
		}
		if d == "." || d == "/" {
			return "", false
		}
	}
}

// binTarget resolves a bin target of the package in dir: the file itself
// when the repository holds it, else (GTS-16) the one source file a
// compiler output path maps to (dist/x.js from src/x.ts or x.ts).
func (p *tsPass) binTarget(dir, target string) string {
	t := path.Clean(path.Join(dir, target))
	if _, ok := p.files[t]; ok {
		return t
	}
	if src := p.builtSource(t); src != "" {
		// The package's build writes the target from src (GTS-46).
		b := p.buildOutputs()[t]
		p.noteMapped(src, tsMapped{by: b.by, cfg: b.cfg})
		return src
	}
	if m, ok := p.manifest(path.Join(dir, "package.json")); ok && p.buildRead(dir, m) {
		// GTS-46 read the package's build and it does not write the
		// target: no program (GTS-16 maps only where no build is read).
		return t
	}
	// GTS-16: no build the pass reads. A package without any build script
	// is mapped by the tsconfig.json tsc finds from its directory, when it
	// emits (no noEmit, emitDeclarationOnly, outFile or composite) to an
	// outDir from an explicit rootDir: its outDir, rootDir, include and
	// files map the target to its source, or there is no program.
	if m, _ := p.manifest(path.Join(dir, "package.json")); p.in.Modules != nil && (!tsHasBuildScript(m) || tsTscConfig(dir, m) != "") {
		// Without a build script: the tsconfig.json tsc finds. With build
		// scripts GTS-46 does not read completely but a `tsc` command in
		// them naming one configuration: that configuration's mapping
		// (unit TS1: the shapes of closed list 3e decide it exactly).
		cfg := p.tsconfigFrom(dir)
		if tsHasBuildScript(m) {
			cfg = tsTscConfig(dir, m)
			if _, ok := p.in.Sources[cfg]; !ok {
				return t
			}
		}
		if cfg == "" {
			return p.stemTarget(dir, target, t)
		}
		outs, why := p.in.Modules.CompiledOutputs(cfg)
		if why == "" {
			if src, ok := outs[t]; ok {
				if _, ok := p.files[src]; ok {
					p.noteMapped(src, tsMapped{by: "tsc", cfg: cfg})
					return src
				}
			}
		}
		// A tsconfig.json that writes no output, writes it elsewhere or
		// does not state its shape (noEmit, emitDeclarationOnly, outFile,
		// composite, no outDir or rootDir): no program (closed list 3e;
		// review TV A16), unless a build step the rows do not read may
		// write the target (stemTarget, EA-7).
		return p.stemTarget(dir, target, t)
	}
	// No build or tsconfig.json the pass reads maps the target: no
	// program in the fact tier (closed list 3e: the stem of a missing
	// target names no source; review RT A6, TV A16); a build step the
	// rows do not read may write it (stemTarget, EA-7).
	return p.stemTarget(dir, target, t)
}

// stemTarget maps a missing bin target to its source under EA-7 ("The
// program runs as its source reads: its build steps, module loading and
// launchers do not change which code runs or in what order"; closed list
// 3e, row GTS-16): only when the
// package's own scripts run a build step the rows do not read (a
// repository script, a bundler or writer tool GTS-46 does not read, a
// tsup configuration it does not read completely: packageOutputs fails),
// to the one TypeScript source of the target's stem at the package root
// or under src/ (`dist/cli.js`: `cli.ts` or `src/cli.ts`, also `.mts`,
// `.cts`, `.tsx`). A package without any such step has nothing that
// writes the target (every run fails: no program), and a build the rows
// read that does not write it proves the same (binTarget returns before).
// Every claim of the program rests on EA-7 (stemMapped).
func (p *tsPass) stemTarget(dir, target, t string) string {
	m, ok := p.manifest(path.Join(dir, "package.json"))
	if !ok {
		return t
	}
	if _, read := p.packageOutputs(dir, m); read {
		return t
	}
	rel := strings.TrimPrefix(path.Clean(target), "./")
	if strings.HasPrefix(rel, "../") {
		return t
	}
	stem := strings.TrimSuffix(rel, path.Ext(rel))
	base := stem
	if parts := strings.SplitN(stem, "/", 2); len(parts) == 2 {
		base = parts[1]
	}
	var cands []string
	for _, root := range []string{"", "src/"} {
		for _, ext := range []string{".ts", ".mts", ".cts", ".tsx"} {
			c := path.Join(dir, root+base+ext)
			if f, ok := p.files[c]; ok && !f.test && !tsContains(cands, c) {
				cands = append(cands, c)
			}
		}
	}
	if len(cands) != 1 || p.launchedFiles()[cands[0]] {
		// No one source, or one the repository already runs as its own
		// process entry (a package script, GTS-50): that program is read
		// as it is run, without the bin's output.
		return t
	}
	if p.stemMapped == nil {
		p.stemMapped = map[string]bool{}
	}
	p.stemMapped[cands[0]] = true
	p.noteMapped(cands[0], tsMapped{by: tsByStem})
	return cands[0]
}

// tsconfigFrom returns the tsconfig.json tsc finds from a directory (it
// and its parents), or "".
func (p *tsPass) tsconfigFrom(dir string) string {
	for d := dir; ; d = path.Dir(d) {
		c := path.Join(d, "tsconfig.json")
		if d == "." || d == "" {
			c = "tsconfig.json"
		}
		if _, ok := p.in.Sources[c]; ok {
			return c
		}
		if d == "." || d == "/" || d == "" {
			return ""
		}
	}
}

// tsHasBuildScript reports a package script that runs a compiler or
// bundler (the tools GTS-46 reads or refuses).
func tsHasBuildScript(m tsManifest) bool {
	for _, script := range m.scripts {
		cmds, ok := tsShellCommands(script)
		if !ok {
			for _, w := range strings.FieldsFunc(script, func(r rune) bool { return r == ' ' || r == '`' || r == '(' || r == ')' }) {
				if w == "tsc" || w == "tsup" || w == "esbuild" || tsWriterTools[w] {
					return true
				}
			}
			continue
		}
		for _, words := range cmds {
			if tool, _ := tsCommandTool(words); tool == "tsc" || tool == "tsup" || tool == "esbuild" || tsWriterTools[tool] {
				return true
			}
		}
	}
	return false
}

// buildRead reports a package whose scripts GTS-46 reads completely and
// that runs a compiler or bundler the rows read (tsc, tsup, esbuild).
func (p *tsPass) buildRead(dir string, m tsManifest) bool {
	if _, ok := p.packageOutputs(dir, m); !ok {
		return false
	}
	for _, script := range m.scripts {
		cmds, ok := tsShellCommands(script)
		if !ok {
			continue
		}
		for _, words := range cmds {
			if tool, _ := tsCommandTool(words); tool == "tsc" || tool == "tsup" || tool == "esbuild" {
				return true
			}
		}
	}
	return false
}

// closureOf returns the repository files a file loads, transitively.
func (p *tsPass) closureOf(file string) map[string]bool {
	seen := map[string]bool{file: true}
	stack := []string{file}
	for len(stack) > 0 {
		f := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, m := range p.files[f].e.Modules {
			if t := p.resolveRepo(f, m.Source); t != "" && !seen[t] {
				seen[t] = true
				stack = append(stack, t)
			}
		}
	}
	return seen
}

// manifestFiles lists the package.json files of the inventory, sorted.
func (p *tsPass) manifestFiles() []string {
	var out []string
	for src := range p.in.Sources {
		if path.Base(src) == "package.json" && !strings.Contains("/"+src, "/node_modules/") {
			if _, ok := p.manifest(src); ok {
				out = append(out, src)
			}
		}
	}
	sort.Strings(out)
	return out
}

// binName returns the bin command name whose target is file, or "".
func (p *tsPass) binName(file string) string {
	var names []string
	for _, src := range p.manifestFiles() {
		m, _ := p.manifest(src)
		for name, target := range m.bin {
			if path.Clean(path.Join(path.Dir(src), target)) == file {
				names = append(names, name)
			}
		}
	}
	if len(names) != 1 {
		return ""
	}
	return names[0]
}

// handlerOf returns the node identity of the function or method a record
// is (its declaration, or the binding or property it initialises), or "".
func (f *tsFile) handlerOf(rec int) string {
	r := f.e.Funcs[rec]
	best := ""
	for _, n := range f.nodes {
		if n.Kind != "function" && n.Kind != "method" || n.Span == nil {
			continue
		}
		s := facts.TSSpanOf(*n.Span)
		if !tsSpanWithin(r.Span, s) {
			continue
		}
		if s[0] == r.Span[0] && s[1] == r.Span[1] || s[2] == r.Span[2] && s[3] == r.Span[3] {
			if best != "" && best != n.Identity {
				return ""
			}
			best = n.Identity
		}
	}
	return best
}

// owner returns the smallest function, method or class node holding the
// span: the registration's emitted owner (identity rules).
func (f *tsFile) owner(s facts.TSSpan) (string, string) {
	identity, name := "", ""
	var best facts.TSSpan
	for _, n := range f.nodes {
		if n.Span == nil {
			continue
		}
		ns := facts.TSSpanOf(*n.Span)
		if !tsSpanWithin(s, ns) {
			continue
		}
		if identity == "" || tsSpanWithin(ns, best) {
			best, identity, name = ns, n.Identity, n.QualifiedName
		}
	}
	return identity, name
}

// tsSpanWithin reports inner within outer.
func tsSpanWithin(inner, outer facts.TSSpan) bool {
	return tsPosLE(outer[0], outer[1], inner[0], inner[1]) && tsPosLE(inner[2], inner[3], outer[2], outer[3])
}

func tsPosLE(l1, c1, l2, c2 int) bool { return l1 < l2 || l1 == l2 && c1 <= c2 }

// tsSpanBefore orders spans by start.
func tsSpanBefore(a, b facts.TSSpan) bool {
	if a[0] != b[0] {
		return a[0] < b[0]
	}
	return a[1] < b[1]
}

// tsTscConfig returns the configuration the package's `tsc` commands
// compile (`tsc`, `tsc -p X`, `tsc --project X`, `tsc -b X`, `tsc
// --build X`, from the package directory), when every such command names
// the same one, else "".
func tsTscConfig(dir string, m tsManifest) string {
	cfg := ""
	for _, script := range m.scripts {
		cmds, ok := tsShellCommands(script)
		if !ok {
			continue
		}
		for _, words := range cmds {
			tool, args := tsCommandTool(words)
			if tool != "tsc" {
				continue
			}
			c := "tsconfig.json"
			writes := true
			for _, a := range args {
				// A type check writes nothing.
				if a == "--noEmit" || a == "--noEmit=true" {
					writes = false
				}
			}
			if !writes {
				continue
			}
			for i := 0; i < len(args); i++ {
				switch a := args[i]; {
				case (a == "-p" || a == "--project" || a == "-b" || a == "--build") && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-"):
					c = args[i+1]
					i++
				case strings.HasPrefix(a, "--project="):
					c = strings.TrimPrefix(a, "--project=")
				case a == "--emitDeclarationOnly" || a == "--outDir" || a == "--rootDir" || a == "--outFile" || a == "--module":
					// The command line changes the emit: not this mapping.
					return ""
				}
			}
			c = tsProjectFile(dir, c)
			if cfg != "" && cfg != c {
				return ""
			}
			cfg = c
		}
	}
	return cfg
}
