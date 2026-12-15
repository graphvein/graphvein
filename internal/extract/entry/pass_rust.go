package entry

import (
	"bytes"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/rust"
)

// RustTable is the claim contract for clap (derive and builder) and rmcp,
// section "Claim contract" of docs/contract/claims/entry-rust.md (rows
// ECL-, EMR-). The pass reads only the Rust entry payload (facts.RsEntry,
// unit RB1) through the shared Rust module resolver; no source text is
// scanned (the source is read only to hash a registration's span).
var RustTable = Table{
	Name:    "rust",
	Doc:     "docs/contract/claims/entry-rust.md",
	Section: "## Claim contract",
	Rows: []string{
		"ECL-V1", "ECL-K1", "ECL-A1", "ECL-K2", "ECL-R1", "ECL-R2", "ECL-R3", "ECL-R4", "ECL-R5", "ECL-R6", "ECL-S1", "ECL-U1", "ECL-C2",
		"ECL-B1", "ECL-B2", "ECL-B3", "ECL-B4", "ECL-C1", "ECL-H1", "ECL-H2", "ECL-P1", "ECL-P2", "ECL-D",
		"EMR-V1", "EMR-K1", "EMR-R1", "EMR-R2", "EMR-C1", "EMR-H1", "EMR-P1", "EMR-P2", "EMR-U1", "EMR-D",
	},
}

func init() {
	MarkTransportRead("rust", TransportCLI, TransportMCP)
}

// RustInferred is the inferred tier table of the Rust family (row EF-17):
// per library family and assumption, the adjudicated claims (claim file
// sections "Inferred tier confidence" and "Inferred tier adjudication").
// The counts are those of evidence batches 01 and 02 (14 and 52 claims of
// kftray, rust-docs-mcp-server, llmfit, crates.io, vibe-kanban and zoxide,
// all correct, judged against the source at the pinned commits; batch 02's
// 28 rmcp claims are fact-tier records, counted in no set): clap EA-3 31
// and EA-5 32 are checked (0.85), clap EA-1 27 and rmcp EA-2 6 limited
// (0.60); clap EA-2 (4), rmcp EA-3 (3) and every other set stay unchecked
// (0.3).
var RustInferred = []InferredFamily{
	{Family: "clap", Set: "EA-1", Adjudicated: 27}, {Family: "clap", Set: "EA-2", Adjudicated: 4}, {Family: "clap", Set: "EA-3", Adjudicated: 31},
	{Family: "clap", Set: "EA-5", Adjudicated: 32}, {Family: "clap", Set: "EA-6"}, {Family: "clap", Set: "EA-7"},
	{Family: "rmcp", Set: "EA-1"}, {Family: "rmcp", Set: "EA-2", Adjudicated: 6}, {Family: "rmcp", Set: "EA-3", Adjudicated: 3},
	{Family: "rmcp", Set: "EA-5"},
}

// rsFile is one Rust file with an entry payload.
type rsFile struct {
	path  string
	e     *facts.RsEntry
	nodes []contract.Node
	// ids holds the node identity of each item (by index), "" when none.
	ids []string
}

// rsItemRef names one item of one file.
type rsItemRef struct {
	f *rsFile
	i int
}

// rsPass is one run of the Rust pass.
type rsPass struct {
	in    Input
	b     *Builder
	r     *rust.ModuleResolver
	files map[string]*rsFile
	order []string
	// byID maps a node identity to its item.
	byID map[string]rsItemRef
	// prod are the files a program compiles (its crate and the libraries
	// it links), mapped to whether every module holding the file may be
	// configured out (GRS-11, GRS-13).
	prod map[string]bool
	// versions caches the version decision per file and library.
	versions map[string]rsVer
	// deriveCache caches the derives of an item (rsItemKey).
	deriveCache map[string]rsDerive
	// featureDefault: a derive read for the current derive tree rests on
	// row DF-10 (the package's default feature, EA-7).
	featureDefault bool
	// trees numbers the builder trees read (rsCmd.builderID).
	trees int
	// fieldRouters are the routers read, for the field form of EMR-C1.
	fieldRouters []*rsRouter
	// cur is the program being read; failMemo (failsVisibly) and drops
	// (dropImpls) are its per-program state, released when the next
	// program starts.
	cur      *rsProgram
	failMemo map[string]bool
	drops    map[string][]rsFn
}

// passRust reads the cached Rust entry payloads and claims through b.
func passRust(in Input, b *Builder) error {
	if in.RustModules == nil {
		return nil
	}
	p := &rsPass{in: in, b: b, r: in.RustModules, files: map[string]*rsFile{}, byID: map[string]rsItemRef{}, prod: map[string]bool{},
		versions: map[string]rsVer{}, deriveCache: map[string]rsDerive{}}
	gated := false
	for file, fx := range in.Rust {
		if fx.Rust == nil || fx.Rust.Entry == nil || fx.Rust.Entry.Rejected || !fx.Rust.EntryValid() {
			continue
		}
		f := &rsFile{path: file, e: fx.Rust.Entry}
		for _, n := range fx.Nodes {
			if n.Span != nil && n.Level == 4 {
				f.nodes = append(f.nodes, n)
			}
		}
		f.ids = make([]string, len(f.e.Items))
		for i, it := range f.e.Items {
			if id := f.nodeOf(it); id != "" {
				f.ids[i] = id
				p.byID[id] = rsItemRef{f, i}
			}
		}
		p.files[file] = f
		p.order = append(p.order, file)
		gated = gated || len(f.e.Libraries) > 0
	}
	if !gated {
		return nil
	}
	sort.Strings(p.order)
	programs := p.r.EntryPrograms()
	for _, prog := range programs {
		for file, configured := range p.r.EntryCrateFiles(prog.File) {
			p.markProd(file, configured)
		}
		for _, lib := range p.r.EntryLibraries(prog.File) {
			for file, configured := range p.r.EntryCrateFiles(lib) {
				p.markProd(file, configured)
			}
		}
	}
	for _, prog := range programs {
		p.runProgram(prog)
	}
	p.runRmcp()
	return nil
}

func (p *rsPass) markProd(file string, configured bool) {
	if prior, seen := p.prod[file]; seen {
		p.prod[file] = prior && configured
		return
	}
	p.prod[file] = configured
}

// rsNodeKinds are the node kinds an item of each payload kind has.
var rsNodeKinds = map[string][]string{
	facts.RsItemFn: {"function", "method"}, facts.RsItemStruct: {"struct"}, facts.RsItemEnum: {"enum"},
	facts.RsItemTrait: {"trait"}, facts.RsItemType: {"type_alias"}, facts.RsItemUnion: {"union"},
}

// nodeOf returns the identity of the node the structure extractor made for
// an item: the node of a kind of the item's kind with the item's name whose
// span starts where the item's does (outer attributes are siblings of the
// item in the syntax tree). A local item (in a function body) has none.
func (f *rsFile) nodeOf(it facts.RsEntryItem) string {
	kinds := rsNodeKinds[it.Kind]
	if len(kinds) == 0 || it.Func != 0 {
		return ""
	}
	found := ""
	for _, n := range f.nodes {
		if !slices.Contains(kinds, n.Kind) || n.Name != it.Name {
			continue
		}
		if n.Span.StartLine == int(it.Span[0]) && n.Span.StartColumn == int(it.Span[1]) {
			if found != "" && found != n.Identity {
				return ""
			}
			found = n.Identity
		}
	}
	return found
}

// hash is the content hash of a span of a file's source.
func (p *rsPass) hash(file string, s facts.RsSpan) string {
	src := p.in.Sources[file]
	start, end := rsOffset(src, int(s[0]), int(s[1])), rsOffset(src, int(s[2]), int(s[3]))
	if start < 0 || end < start || end > len(src) {
		return ""
	}
	return contract.ContentHash(src[start:end])
}

func rsOffset(src []byte, line, col int) int {
	off := 0
	for l := 1; l < line; l++ {
		i := bytes.IndexByte(src[off:], '\n')
		if i < 0 {
			return -1
		}
		off += i + 1
	}
	return off + col
}

// site builds the registration site of a span in a file, owned by the node
// owner (an identity of the file; "" for file level).
func (p *rsPass) site(f *rsFile, s facts.RsSpan, owner string) Site {
	st := Site{File: f.path, Span: s.Contract(), Hash: p.hash(f.path, s)}
	if owner != "" {
		for _, n := range f.nodes {
			if n.Identity == owner {
				st.Owner, st.OwnerName = n.Identity, n.QualifiedName
			}
		}
	}
	return st
}

// rsSpanBefore reports whether span a starts before span b.
func rsSpanBefore(a, b facts.RsSpan) bool {
	return a[0] < b[0] || a[0] == b[0] && a[1] < b[1]
}

// rsWithin reports whether inner lies inside outer.
func rsWithin(inner, outer facts.RsSpan) bool {
	return (outer[0] < inner[0] || outer[0] == inner[0] && outer[1] <= inner[1]) &&
		(inner[2] < outer[2] || inner[2] == outer[2] && inner[3] <= outer[3])
}

// rsInertAttrs are rustc's built-in attributes that change no item's
// meaning for the rows (documentation, lints, inlining, diagnostics,
// layout; grammar row RSG-196: anything else is an attribute macro, a
// derive helper or a configuration attribute the rows decide).
var rsInertAttrs = map[string]bool{
	"doc": true, "allow": true, "warn": true, "deny": true, "forbid": true, "expect": true, "inline": true, "cold": true,
	"must_use": true, "deprecated": true, "track_caller": true, "non_exhaustive": true, "repr": true, "automatically_derived": true,
	"used": true, "derive": true,
}

// rsAttrInert reports an attribute the rows read as inert: a built-in
// attribute of rsInertAttrs or a tool attribute (`rustfmt::`, `clippy::`,
// `diagnostic::`).
func rsAttrInert(a facts.RsAttr) bool {
	return rsInertAttrs[a.Path] || strings.HasPrefix(a.Path, "rustfmt::") || strings.HasPrefix(a.Path, "clippy::") ||
		strings.HasPrefix(a.Path, "diagnostic::")
}

// rsCfgState sums the configuration attributes of a list: cfg (the item
// exists only in some builds), test (`#[cfg(test)]`, `#[test]`: test code
// by compilation, GRS-12) and cfgAttr (`#[cfg_attr]`, which the rows do not
// read on registrations).
type rsCfgState struct {
	cfg, test, cfgAttr bool
}

func rsCfgOf(attrs []facts.RsAttr) rsCfgState {
	var st rsCfgState
	for _, a := range attrs {
		switch a.Path {
		case "cfg":
			st.cfg = true
			if rsCfgTest(a.Cfg) {
				st.test = true
			}
		case "cfg_attr":
			st.cfgAttr = true
		case "test", "bench":
			st.test = true
		}
	}
	return st
}

func (s rsCfgState) or(t rsCfgState) rsCfgState {
	return rsCfgState{s.cfg || t.cfg, s.test || t.test, s.cfgAttr || t.cfgAttr}
}

// rsCfgTest reports a predicate that holds only under `test` (`test`,
// `all(test, ..)`).
func rsCfgTest(c *facts.RsCfg) bool {
	if c == nil {
		return false
	}
	switch c.Kind {
	case facts.RsCfgOption:
		return c.Name == "test" && c.Value == ""
	case facts.RsCfgAll:
		for i := range c.Args {
			if rsCfgTest(&c.Args[i]) {
				return true
			}
		}
	}
	return false
}

// itemCfg sums the configuration of an item, the items around it (impl,
// trait, inline module) and the file's inner attributes.
func (f *rsFile) itemCfg(i int) rsCfgState {
	st := rsCfgOf(f.e.Inner)
	for j := i; j >= 0 && j < len(f.e.Items); j = f.e.Items[j].Parent - 1 {
		st = st.or(rsCfgOf(f.e.Items[j].Attrs))
	}
	return st
}

// itemMacroAttrs reports whether an item or one around it carries an
// attribute that is neither inert, a configuration attribute nor one of
// allowed (the attribute macro rows: RSG-196).
func (f *rsFile) itemMacroAttrs(i int, allowed func(a facts.RsAttr) bool) bool {
	for j := i; j >= 0 && j < len(f.e.Items); j = f.e.Items[j].Parent - 1 {
		for _, a := range f.e.Items[j].Attrs {
			if rsAttrInert(a) || a.Path == "cfg" || a.Path == "cfg_attr" || a.Path == "test" || allowed != nil && allowed(a) {
				continue
			}
			return true
		}
	}
	return false
}

// rsAttrs returns the attributes of a list with a path among names.
func rsAttrs(attrs []facts.RsAttr, names ...string) []facts.RsAttr {
	var out []facts.RsAttr
	for _, a := range attrs {
		if slices.Contains(names, a.Path) {
			out = append(out, a)
		}
	}
	return out
}

// rsProgram is one binary target being run.
type rsProgram struct {
	prog rust.EntryProgram
	f    *rsFile
	main int
	// files are the files the program compiles: its crate and the
	// libraries it links from the repository.
	files map[string]bool
	// runner marks a cargo configuration of the repository above the
	// package that names a runner (toolchain row GRS-25): it may change
	// the program's arguments, so no dispatch is claimed.
	runner bool
}

// runnerFor reports a `.cargo/config.toml` (or `.cargo/config`) of the
// repository in the package's directory or above that sets a `runner`
// key (toolchain row GRS-25; read by key name, which can only refuse
// more).
func (p *rsPass) runnerFor(dir string) bool {
	for file, src := range p.in.Sources {
		if !strings.HasSuffix(file, ".cargo/config.toml") && !strings.HasSuffix(file, ".cargo/config") {
			continue
		}
		base := strings.TrimSuffix(strings.TrimSuffix(strings.TrimSuffix(file, ".toml"), "/config"), ".cargo")
		base = strings.TrimSuffix(base, "/")
		if base != "" && dir != base && !strings.HasPrefix(dir, base+"/") {
			continue
		}
		for _, line := range strings.Split(string(src), "\n") {
			line = strings.TrimSpace(line)
			if strings.HasPrefix(line, "runner") || strings.Contains(line, ".runner") {
				tag("ECL-H1")
				return true
			}
		}
	}
	return false
}

// runProgram reads one binary target (toolchain rows GRS-3..GRS-5): its
// `main` (grammar row RSG-200) in its crate root, and the parse reaches
// the walk from it finds (rows ECL-K1, ECL-B4).
func (p *rsPass) runProgram(prog rust.EntryProgram) {
	f := p.files[prog.File]
	if f == nil || prog.Unread {
		return
	}
	for _, a := range f.e.Inner {
		if a.Path == "no_main" || a.Path == "no_std" || a.Path == "feature" {
			// GRS-14: no Rust main, or no std runtime; GRS-2: unstable
			// language features change the language: not read.
			return
		}
	}
	main := -1
	for i, it := range f.e.Items {
		if it.Kind == facts.RsItemFn && it.Name == "main" && it.Parent == 0 && it.Func == 0 && it.Module == "" && it.Record > 0 {
			if main >= 0 {
				return
			}
			main = i
		}
	}
	if main < 0 {
		return
	}
	files := map[string]bool{}
	for file := range p.r.EntryCrateFiles(prog.File) {
		files[file] = true
	}
	for _, lib := range p.r.EntryLibraries(prog.File) {
		for file := range p.r.EntryCrateFiles(lib) {
			files[file] = true
		}
	}
	pr := &rsProgram{prog: prog, f: f, main: main, files: files, runner: p.runnerFor(prog.Dir)}
	p.cur, p.failMemo, p.drops = pr, map[string]bool{}, nil
	defer func() { p.cur, p.failMemo, p.drops = nil, nil, nil }()
	for _, rc := range p.reach(pr) {
		switch rc.kind {
		case rsReachDerive:
			p.runDerive(pr, rc)
		case rsReachBuilder:
			p.runBuilder(pr, rc)
		}
	}
}

// recordOwner is the node identity of the fn a record belongs to (a
// closure's enclosing function), "" when none.
func (f *rsFile) recordOwner(rec int) string {
	for r := rec; r >= 0 && r < len(f.e.Funcs); r = f.e.Funcs[r].Parent - 1 {
		if it := f.e.Funcs[r].Item - 1; it >= 0 && it < len(f.ids) && f.ids[it] != "" {
			return f.ids[it]
		}
	}
	return ""
}
