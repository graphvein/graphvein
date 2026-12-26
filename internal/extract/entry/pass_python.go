package entry

import (
	"path"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/cargotoml"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/python"
	"github.com/graphvein/graphvein/internal/testscope"
)

// PythonTable is the claim contract for click, typer (typer-slim), the
// Python MCP SDK and fastmcp (fastmcp-slim), section "Claim contract" of
// docs/contract/claims/entry-python.md (rows ECK-, ETY-, EMC-, EMF-, and
// the recovery rows EPY- of the startup reflection, inlined helpers and
// parameter forms shared by the families).
var PythonTable = Table{
	Name:    "python",
	Doc:     "docs/contract/claims/entry-python.md",
	Section: "## Claim contract",
	Rows: []string{
		"ECK-V1", "ECK-K1", "ECK-K2", "ECK-R1", "ECK-C1", "ECK-C2", "ECK-H1", "ECK-P1", "ECK-E3", "ECK-U1", "ECK-D",
		"ETY-V1", "ETY-K1", "ETY-K2", "ETY-R1", "ETY-R2", "ETY-R3", "ETY-R4", "ETY-R5", "ETY-H1", "ETY-P1", "ETY-E2", "ETY-U1", "ETY-D",
		"EMC-V1", "EMC-K1", "EMC-K2", "EMC-R1", "EMC-R2", "EMC-H1", "EMC-P1", "EMC-P3", "EMC-U1", "EMC-D",
		"EMF-V1", "EMF-K1", "EMF-K2", "EMF-R1", "EMF-R2", "EMF-H1", "EMF-P1", "EMF-P3", "EMF-U1", "EMF-D",
		"EPY-R1", "EPY-R2", "EPY-R3", "EPY-R4", "EPY-W1", "EPY-P1", "EPY-P2", "EPY-P3", "EPY-P4", "EPY-D",
	},
}

// The Python family is merged: its pass reads click and typer commands
// (transport cli) and MCP SDK and fastmcp tools (transport mcp).
func init() {
	MarkTransportRead("python", TransportCLI, TransportMCP)
}

// PythonInferred is the inferred tier table of the Python families (claim
// file sections "Inferred tier confidence", "Inferred tier adjudication"
// and "Inferred tier families"): one row per family and assumption set
// its records can name (design record D3, keyed as GoInferred), with the
// counts of the adjudication of langflow, polar, fastapi and six further
// public repositories (the T104 task records). Each row emits inferred
// records in the evidence band its count gives (InferredFamily.Band); a
// record takes the lowest confidence and the weakest band of the sets it
// names. EA-3 and EA-7 are named by every record while the Python fact
// tier is off (PythonStanding).
var PythonInferred = []InferredFamily{
	{Family: "click", Set: "EA-1"}, {Family: "click", Set: "EA-2"}, {Family: "click", Set: "EA-3", Adjudicated: 3}, {Family: "click", Set: "EA-5"},
	{Family: "click", Set: "EA-6"}, {Family: "click", Set: "EA-7", Adjudicated: 3},
	{Family: "typer", Set: "EA-1"}, {Family: "typer", Set: "EA-2"}, {Family: "typer", Set: "EA-3", Adjudicated: 159},
	{Family: "typer", Set: "EA-5", Adjudicated: 145}, {Family: "typer", Set: "EA-6", Adjudicated: 35}, {Family: "typer", Set: "EA-7", Adjudicated: 159},
	{Family: "mcp-python", Set: "EA-1", Adjudicated: 104}, {Family: "mcp-python", Set: "EA-2"}, {Family: "mcp-python", Set: "EA-3", Adjudicated: 104},
	{Family: "mcp-python", Set: "EA-5"}, {Family: "mcp-python", Set: "EA-6"}, {Family: "mcp-python", Set: "EA-7", Adjudicated: 104},
	{Family: "fastmcp", Set: "EA-1"}, {Family: "fastmcp", Set: "EA-2"}, {Family: "fastmcp", Set: "EA-3"}, {Family: "fastmcp", Set: "EA-5"},
	{Family: "fastmcp", Set: "EA-6"}, {Family: "fastmcp", Set: "EA-7"},
}

// pyFile is one Python file with an entry payload.
type pyFile struct {
	path string
	// e is the payload; nil while a lazy file is not loaded (pyPass.file).
	e *facts.PyEntry
	// lazy marks a payload read through Input.PyEntry: it is loaded when a
	// program first runs the file and released after a program ends unless
	// it is among the most recently run within pyResidentBudget (release).
	// size is the encoded size Input.PyEntry reported, used the last
	// program that ran the file.
	lazy bool
	size int
	used int
	// lite, rejected and run are the payload's gates the program list
	// reads (PyEntry.Lite, Rejected, and Main, Guard or Script).
	lite, rejected, run bool
	nodes               []contract.Node
	test                bool
	// locals holds, per record, the names it binds (its local scope);
	// globals the names a record declares global or nonlocal.
	locals  []map[string]bool
	globals []map[string]bool
	// never marks, per record, the blocks that never run (a never block
	// and the blocks below it).
	never []map[int]bool
}

// pyPass is the Python entry pass over one index.
type pyPass struct {
	in       Input
	b        *Builder
	files    map[string]*pyFile
	order    []string
	projects map[string]*pyProject
	locks    map[string]*pyLock
	versions map[string]pyVer
	// imported holds every name a non-star import of a file in files
	// imports (PyEntryName.Name), read by unreferenced.
	imported map[string]bool
	// held lists the lazy files whose payload is loaded (release); run
	// counts the programs started.
	held []*pyFile
	run  int
	// loaded are the files some program ran (row EF-19).
	loaded map[string]bool
}

// pyResidentBudget bounds the encoded bytes of the lazy payloads kept
// loaded between programs: a repository's programs often import the same
// modules, and reading a payload again for each program costs more time
// than it saves memory. The payloads kept are those of the most recently
// run files; a program loads whatever else it runs and the rest is
// released after it. Tests set it (SetPythonResidentBudget).
var pyResidentBudget = 64 << 20

// SetPythonResidentBudget sets pyResidentBudget for a test and returns a
// function that restores it.
func SetPythonResidentBudget(n int) (restore func()) {
	prev := pyResidentBudget
	pyResidentBudget = n
	return func() { pyResidentBudget = prev }
}

// passPython reads the cached Python entry syntax (PythonFacts.Entry) and
// claims click and typer commands and MCP SDK and fastmcp tools through b
// (docs/contract/claims/entry-python.md).
func passPython(in Input, b *Builder) error {
	p := &pyPass{in: in, b: b, files: map[string]*pyFile{}, projects: map[string]*pyProject{}, locks: map[string]*pyLock{},
		versions: map[string]pyVer{}, imported: map[string]bool{}, loaded: map[string]bool{}}
	found := &pyRegistrar{names: map[string]map[string]pyRegName{}, ownClass: map[string]string{}, external: func(file, module string) (bool, string) {
		if in.PyModules == nil {
			return true, ""
		}
		m := in.PyModules.Resolve(file, module)
		return m.External, m.File
	}}
	defer func() { b.registrations = found.set(p.loaded) }()
	paths := make([]string, 0, len(in.Python))
	for file := range in.Python {
		paths = append(paths, file)
	}
	sort.Strings(paths)
	gated := false
	for _, file := range paths {
		fx := in.Python[file]
		if fx.Python == nil || strings.HasSuffix(file, ".pyi") {
			// GPY-1: a stub is never run.
			continue
		}
		e, lazy := fx.Python.Entry, false
		if e == nil && in.PyEntry != nil {
			// The index left the payload in the fact cache: it is read
			// here once for the checks and the program list, and again
			// by each program that runs the file.
			e, _ = in.PyEntry(file)
			lazy = true
		}
		if e == nil || !(&facts.PythonFacts{EntryVersion: fx.Python.EntryVersion, Entry: e}).EntryValid() {
			continue
		}
		f := &pyFile{path: file, e: e, lazy: lazy, lite: e.Lite, rejected: e.Rejected, run: e.Main || e.Guard || e.Script,
			test: testscope.Classify(file, in.Tests) == testscope.Test}
		for _, n := range fx.Nodes {
			if n.Kind == "function" || n.Kind == "method" || n.Kind == "class" {
				f.nodes = append(f.nodes, n)
			}
		}
		for _, imp := range e.Imports {
			if imp.Kind == facts.PyImportStar {
				continue
			}
			for _, n := range imp.Names {
				p.imported[n.Name] = true
			}
		}
		gated = gated || e.Gate == facts.PyGateImport
		found.read(file, e)
		if lazy {
			f.e = nil
		}
		p.files[file] = f
		p.order = append(p.order, file)
	}
	if !gated || in.PyModules == nil {
		return nil
	}
	for _, prog := range p.programs() {
		p.run++
		p.runProgram(prog)
		p.release()
	}
	return nil
}

// file returns the file with its payload and per-record scope tables,
// loaded and built at the first use (most files' payloads are never run
// by a program), or nil. A lazy payload the index can no longer read is
// a file without a payload here; the index fails the run with the read
// error.
func (p *pyPass) file(path string) *pyFile {
	f := p.files[path]
	if f == nil {
		return nil
	}
	if f.e == nil {
		if f.e, f.size = p.in.PyEntry(path); f.e == nil {
			return nil
		}
		p.held = append(p.held, f)
	}
	f.used = p.run
	if f.locals == nil {
		f.prepare()
	}
	return f
}

// release keeps the lazy payloads (and scope tables) of the most recently
// run files within pyResidentBudget and drops the others: a program's
// state is local to runProgram, so a dropped payload is read again only
// by a later program that runs its file. Payloads are immutable, so
// keeping one changes no output.
func (p *pyPass) release() {
	sort.SliceStable(p.held, func(i, j int) bool { return p.held[i].used > p.held[j].used })
	kept, total := p.held[:0], 0
	for _, f := range p.held {
		if total+f.size <= pyResidentBudget {
			total += f.size
			kept = append(kept, f)
			continue
		}
		f.e, f.locals, f.globals, f.never = nil, nil, nil, nil
	}
	for i := len(kept); i < len(p.held); i++ {
		p.held[i] = nil
	}
	p.held = kept
}

// prepare builds the per-record scope tables.
func (f *pyFile) prepare() {
	n := len(f.e.Funcs)
	f.locals = make([]map[string]bool, n)
	f.globals = make([]map[string]bool, n)
	f.never = make([]map[int]bool, n)
	for i, r := range f.e.Funcs {
		f.locals[i], f.globals[i], f.never[i] = map[string]bool{}, map[string]bool{}, map[int]bool{}
		for _, bd := range r.Bindings {
			switch bd.Kind {
			case facts.PyBindGlobal, facts.PyBindNonlocal:
				for _, name := range bd.Names {
					f.globals[i][name] = true
				}
			case facts.PyBindComprehend, facts.PyBindTypeParam:
			default:
				for _, name := range bd.Names {
					f.locals[i][name] = true
				}
			}
		}
		for _, prm := range r.Params {
			f.locals[i][prm.Name] = true
		}
		for bi := range r.Blocks {
			for b := bi; ; b = r.Blocks[b].Parent {
				if r.Blocks[b].Kind == facts.PyBlockNever {
					f.never[i][bi] = true
					break
				}
				if b == 0 || r.Blocks[b].Parent == b {
					break
				}
			}
		}
	}
}

// moduleScope reports whether a use of name in record rec resolves to the
// module's binding: no record from rec up to the module binds it locally
// (a class body binds only for its own body).
func (f *pyFile) moduleScope(rec int, name string) bool {
	for r := rec; r > 0; {
		if f.globals[r][name] {
			return true
		}
		if f.locals[r][name] && (r == rec || f.e.Funcs[r].Kind != facts.PyFuncClass) {
			return false
		}
		parent := f.e.Funcs[r].Parent - 1
		if parent < 0 || parent >= r {
			break
		}
		r = parent
	}
	return true
}

// inRecord reports whether record rec is inner or nested inside it.
func (f *pyFile) inRecord(inner, rec int) bool {
	for r := inner; r > 0; {
		if r == rec {
			return true
		}
		parent := f.e.Funcs[r].Parent - 1
		if parent < 0 || parent >= r {
			return false
		}
		r = parent
	}
	return inner == rec
}

// handlerOf returns the node identity of the function a def record is,
// or "".
func (f *pyFile) handlerOf(rec int) string {
	r := f.e.Funcs[rec]
	best := ""
	for _, n := range f.nodes {
		if n.Kind != "function" && n.Kind != "method" || n.Span == nil {
			continue
		}
		s := facts.PySpanOf(*n.Span)
		if s[2] == r.Span[2] && s[3] == r.Span[3] && pySpanWithin(r.Span, s) {
			if best != "" && best != n.Identity {
				return ""
			}
			best = n.Identity
		}
	}
	return best
}

// owner returns the smallest function, method or class node holding the
// span (the registration's emitted owner).
func (f *pyFile) owner(s facts.PySpan) (string, string) {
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
		if identity == "" || pySpanWithin(ns, best) {
			best, identity, name = ns, n.Identity, n.QualifiedName
		}
	}
	return identity, name
}

func pySpanWithin(inner, outer facts.PySpan) bool {
	return pyPosLE(outer[0], outer[1], inner[0], inner[1]) && pyPosLE(inner[2], inner[3], outer[2], outer[3])
}

func pyPosLE(l1, c1, l2, c2 int32) bool { return l1 < l2 || l1 == l2 && c1 <= c2 }

// Program kinds (GPY-4..GPY-8, GPY-40).
const (
	pyProgScript = "script" // a console or gui script of an installed project
	pyProgModule = "module" // a module run as __main__ (python -m, python file.py)
)

// pyProgram is one process: a console script (GPY-4) whose wrapper imports
// module and calls attr, or a file run as `__main__` (GPY-5, GPY-6,
// GPY-40).
type pyProgram struct {
	kind   string
	name   string // the script name
	file   string // the module the script names, or the file run as __main__
	target []string
	// module and dir are the script's module name and project directory.
	module, dir string
}

// programs lists the programs of the repository in a fixed order: every
// console and gui script of an installed project (GPY-3, GPY-4, GPY-8),
// then every non-test file with a full capture that is run as `__main__`
// (a package's `__main__.py`, a module with a main guard, a PEP 723
// script).
func (p *pyPass) programs() []pyProgram {
	var out []pyProgram
	var dirs []string
	for src := range p.in.Sources {
		if path.Base(src) == "pyproject.toml" {
			dirs = append(dirs, path.Dir(src))
		}
	}
	sort.Strings(dirs)
	for _, dir := range dirs {
		pr := p.pyproject(dir)
		if pr == nil || pr.err != nil || !p.installed(pr) {
			continue
		}
		for _, sc := range p.scripts(pr) {
			name, ref := sc[0], sc[1]
			module, attr, ok := strings.Cut(strings.TrimSpace(ref), ":")
			if i := strings.Index(attr, "["); i >= 0 {
				attr = attr[:i]
			}
			module, attr = strings.TrimSpace(module), strings.TrimSpace(attr)
			if !ok || module == "" || attr == "" {
				continue
			}
			file := p.moduleFile(dir, module)
			if file == "" {
				continue
			}
			out = append(out, pyProgram{kind: pyProgScript, name: name, file: file, target: strings.Split(attr, "."), module: module, dir: dir})
		}
	}
	for _, file := range p.order {
		f := p.files[file]
		if f.test || f.lite || f.rejected {
			continue
		}
		if f.run {
			out = append(out, pyProgram{kind: pyProgModule, file: file})
		}
	}
	return out
}

// installed reports whether a project's scripts are installed (GPY-3):
// under uv `tool.uv.package` decides when set; otherwise the project is
// built by its build system, or by the setuptools fallback (PEP 517) when
// it names none.
func (p *pyPass) installed(pr *pyProject) bool {
	if v, ok := pyTable(pr.doc, "tool", "uv")["package"].(bool); ok {
		return v
	}
	return true
}

// scripts lists a project's console and gui scripts (GPY-4, GPY-8): the
// [project] tables, or Poetry's table only under poetry-core without
// [project] scripts.
func (p *pyPass) scripts(pr *pyProject) [][2]string {
	var out [][2]string
	add := func(t cargotoml.Table) {
		var names []string
		for k := range t {
			names = append(names, k)
		}
		sort.Strings(names)
		for _, k := range names {
			switch v := t[k].(type) {
			case string:
				out = append(out, [2]string{k, v})
			case cargotoml.Table:
				if ref, ok := v["reference"].(string); ok && (v["type"] == nil || v["type"] == "console") {
					out = append(out, [2]string{k, ref})
				}
			}
		}
	}
	project := pyTable(pr.doc, "project")
	if s, g := pyTable(project, "scripts"), pyTable(project, "gui-scripts"); s != nil || g != nil {
		add(s)
		add(g)
		return out
	}
	if backend, _ := pyTable(pr.doc, "build-system")["build-backend"].(string); backend == "poetry.core.masonry.api" {
		add(pyTable(pr.doc, "tool", "poetry", "scripts"))
	}
	return out
}

// moduleFile resolves an absolute module name of a project to the
// repository file the import system loads (GPY-2), or "".
func (p *pyPass) moduleFile(dir, module string) string {
	m := p.in.PyModules.Resolve(path.Join(dir, "pyproject.toml"), module)
	if m.File != "" {
		if _, ok := p.files[m.File]; ok {
			return m.File
		}
	}
	rel := strings.ReplaceAll(module, ".", "/")
	for _, root := range []string{dir, path.Join(dir, "src")} {
		for _, cand := range []string{path.Join(root, rel+".py"), path.Join(root, rel, "__init__.py")} {
			cand = path.Clean(cand)
			if _, ok := p.files[cand]; ok {
				return cand
			}
		}
	}
	return ""
}

// pyStdlib reports a standard-library module name (by its top level).
func pyStdlib(name string) bool {
	top, _, _ := strings.Cut(name, ".")
	return python.StdlibModule(top)
}
