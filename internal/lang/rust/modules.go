package rust

import (
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/cargotoml"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

type rustCrate struct {
	tree       *crate
	name, root string
	// manifest is the Cargo.toml that declared a library crate; it gives
	// crate-level diagnostics a real repository file to attach to.
	manifest string
	// pkg is the package the crate belongs to: the declaring manifest for a
	// root it reads, the nearest read package above the file for a file no
	// root reaches (orphan), nil when there is none.
	pkg *cargoPackage
	// orphan marks a crate rooted at a file no manifest root reaches.
	orphan bool
	// library marks the package's library crate, build its build script.
	library, build bool
	// modItems records, per outlined `mod` item walked in this crate (keyed
	// by modItemKey), the file it loads: "" when no candidate exists,
	// ambiguousModule when several do (rows RS-M2, RS-M3).
	modItems map[string][]string
}

// ambiguousModule marks a `mod` item whose module file is ambiguous
// (rustc E0761) in crate.modItems.
const ambiguousModule = "\x00ambiguous"

// modItemKey keys a `mod` item by its file and span start.
func modItemKey(file string, span contract.Span) string {
	return fmt.Sprintf("%s:%d:%d", file, span.StartLine, span.StartColumn)
}

// cargoPackage is what import edges (rows RS-I2..RS-I4) read from one
// scanned Cargo.toml with a [package] table.
type cargoPackage struct {
	manifest, dir string
	// edition is "2015", "2018", "2021" or "2024"; "" when it cannot be read
	// (an unread value, or a workspace-inherited edition with no workspace
	// root edition).
	edition string
	// lib is the package's library crate, libName its extern name.
	lib     *rustCrate
	libName string
	// deps maps each declared dependency's extern name to its source, over
	// the package's dependency tables other than build-dependencies;
	// buildDeps does the same for its build script.
	deps, buildDeps map[string]crateDep
	raw             manifest
}

// crateDep is a declared dependency: Source "path" (Dir is the dependency's
// package directory), "registry", "git", "unknown" (a value Graphvein does
// not read) or "conflict" (one extern name declared with different sources).
// Crate names the external crate an import edge points to (row RS-I3): the
// package name (the `package` key of a renamed dependency, else the key),
// `-` read as `_`.
type crateDep struct {
	Source, Dir, Crate string
}

// crateRoot is one crate root Graphvein reads from a manifest (row RS-M1).
type crateRoot struct {
	// Manifest is the declaring Cargo.toml, File the root file, Kind the
	// cargo target kind ("lib", "bin", "test", "example", "bench",
	// "custom-build").
	Manifest, File, Kind string
}

// Binding retains the terminal scanned declaration or external crate path.
// It is rebuilt each pass and is shared by imports, calls and Axum consumers.
type Binding struct {
	File, Identity, Name, External string
	Scope                          int
	Constant, IsModule, Ambiguous  bool
	Value                          facts.RustExpr
	crate                          *rustCrate
	module                         string
	cycle                          bool
	declared                       bool
	// refused names the default-branch form (docs/lang/rust-structure.md)
	// of an import leaf that claims nothing; set only by import resolution.
	refused string
	// depPkg is, for an external crate, the directory of the package whose
	// dependency table named it (T113 Revision 2: a listed derive's
	// feature proof holds only for the package's own dependency); set only
	// by import resolution, and empty when resolutions through several
	// packages agree on the crate.
	depPkg string
	// alternatives are the qualified names of the cfg alternatives of a
	// module name (several `mod` items with one name in one scope); set
	// only by import resolution, which resolves the rest of the path in
	// each.
	alternatives []string
	// namespaces are the modules (crate root file "#" qualified name) in
	// which import resolution found the binding's last segment among
	// candidates of several sources that reach different targets (row
	// RS-I1, namespace_candidates); set only by import resolution, which
	// refuses the leaf for an importer outside any of them.
	namespaces []string
}

// ModuleResolver resolves only current scanned inventory; no Cargo execution is used.
type ModuleResolver struct {
	files map[string]facts.Facts
	// named holds the methods of all files by name, in the order of the files
	// and of their nodes, made when follow first asks.
	named       map[string][]namedMethod
	crates      []*rustCrate
	libraries   map[string][]*rustCrate
	members     map[string][]*rustCrate
	memo        map[string]Binding
	seen        map[string]bool
	diagnostics []contract.Diagnostic
	// strict selects import-edge resolution (rows RS-I1..RS-I5): globs of
	// external crates bind no name, first segments reach only declared
	// dependencies and sysroot crates, and refusals are reported. Calls and
	// the framework consumers resolve with strict unset.
	strict     bool
	strictMemo map[string]Binding
	packages   map[string]*cargoPackage
	// aliases holds, per crate root file, the names `extern crate x as y`
	// items of the crate's files bind.
	aliases map[string]map[string]bool
	// roots are the crate roots read from manifests, in manifest order.
	roots []crateRoot
	// locks holds, per directory, the packages of its Cargo.lock; a nil
	// entry is a lockfile that could not be read (T109 Revision 1: the
	// reviewed external macros are exempt only at the versions read).
	locks map[string][]cargotoml.LockedPackage
	// manifests are the read manifests by directory (T109 Revision 3: the
	// workspace root that owns the lockfile), unreadManifests the
	// directories whose manifest could not be read (Revision 4).
	manifests       map[string]manifest
	unreadManifests map[string]bool
	// cargoConfigs marks the directories holding a cargo configuration
	// file that may change what cargo compiles (T109 Revision 5), and
	// repositoryRoot reports that the indexed root holds `.git`.
	cargoConfigs   map[string]bool
	repositoryRoot bool
	// tomlManifests are the manifests read whole with the TOML reader by
	// directory, nil for one it does not read; cargoEnv marks the
	// directories whose cargo configuration sets `[env]` (T109 Revision 7,
	// rows CA-28 and CA-9).
	tomlManifests map[string]cargotoml.Table
	cargoEnv      map[string][]string
	// unconfigured selects the resolution of the Rust method-call rules
	// (T113 Revision 4, docs/lang/rust-method-calls.md "Configured
	// code"): a step that reads an item, a `use` or a module carrying
	// `#[cfg(..)]`/`#[cfg_attr(..)]` refuses (configuredOut), except a
	// module that encloses the site, module siteModule of crate site
	// (it exists whenever the site does). Import edges and the other
	// consumers resolve with it unset (the cfg union).
	unconfigured bool
	site         *rustCrate
	siteModule   string
	// siteFile and siteScope are the file and lexical scope of a path
	// call in unconfigured resolution (T113 Revision 6: the traits in
	// scope at the call); siteScope is -1 when unknown.
	siteFile  string
	siteScope int
	// fallbackOnly selects, with unconfigured, the import-edge check of
	// T113 Revision 6 (row RS-I1, `configured_fallback`): a step through
	// configured code refuses only when a candidate of lower precedence
	// could supply the name without it; otherwise it is read as the cfg
	// union reads it.
	fallbackOnly bool
	// blanket holds, per method name, the scanned blanket trait impl
	// methods (RustMethods.Blanket: file and identity), built on first use.
	blanket map[string][][2]string
	// lexicalStep tells lookup that it resolves a lexical first segment
	// (only there do the preludes answer a name), and leafSpan is the `use`
	// declaration whose leaf the import-edge check resolves (its own cfg
	// does not decide whether its target exists); both are read only with
	// fallbackOnly (T113 Revision 6).
	lexicalStep bool
	leafFile    string
	leafSpan    contract.Span
	// methods is the link pass's method resolver, set once it is built
	// (T113 Revision 7): the module rule's item macros, the unseen
	// inherent candidates and the reviewed macros it reads. While it is
	// being built, a trait candidate of `Type::m` refuses and no glob is
	// refused for the module rule (macroModule).
	methods *methodResolver
	// assocConsts are the associated const names of the scanned inherent
	// impls, and variants the variant names by enum identity (T113
	// Revision 7, review finding K4), built on first use.
	assocConsts map[string]bool
	variants    map[string]map[string]bool
}

// configuredOut is the refusal of a resolution step through configured
// code (T113 Revision 4); set only with ModuleResolver.unconfigured.
const configuredOut = "configured_out"

// configuredModule reports, in unconfigured resolution, whether module q
// of crate c may be configured out while the site exists: it carries a
// cfg and does not enclose the site.
func (r *ModuleResolver) configuredModule(c *rustCrate, q string) bool {
	if !r.unconfigured {
		return false
	}
	m, ok := c.tree.modules[q]
	if !ok || m.cfg == "" {
		return false
	}
	if c == r.site && (q == "" || r.siteModule == q || strings.HasPrefix(r.siteModule, q+".")) {
		r.tag("CF-10")
		return false
	}
	r.tag(m.cfg)
	return true
}

// tag reports a configured-code row of the method-call rules; the
// import-edge check (fallbackOnly) reports none.
func (r *ModuleResolver) tag(row string) {
	if !r.fallbackOnly {
		configuredTag(row)
	}
}

// configuredChain reports, in unconfigured resolution, whether module q of
// crate c or a module enclosing it may be configured out while the site
// exists (a candidate method's impl in it may not exist).
func (r *ModuleResolver) configuredChain(c *rustCrate, q string) bool {
	for {
		if r.configuredModule(c, q) {
			return true
		}
		if q == "" {
			return false
		}
		if i := strings.LastIndex(q, "."); i >= 0 {
			q = q[:i]
		} else {
			q = ""
		}
	}
}

// agreeOut is agree, except that in unconfigured resolution a refusal for
// configured code refuses the whole.
func (r *ModuleResolver) agreeOut(a, b Binding) Binding {
	if r.unconfigured && (a.refused == configuredOut || b.refused == configuredOut) {
		return Binding{refused: configuredOut}
	}
	return agree(a, b)
}

// ResolveUnconfigured is Resolve for the method-call rules (T113 Revision
// 4): no step reads configured code.
func (r *ModuleResolver) ResolveUnconfigured(file string, scope int, text string) Binding {
	r.unconfigured, r.siteFile, r.siteScope = true, file, scope
	defer func() { r.unconfigured, r.site, r.siteModule, r.siteFile, r.siteScope = false, nil, "", "", -1 }()
	return r.Resolve(file, scope, text)
}

// ResolveImportUnconfigured is ResolveImport for the method-call rules
// (T113 Revision 4): no step reads configured code.
func (r *ModuleResolver) ResolveImportUnconfigured(file string, scope int, text string) Binding {
	r.unconfigured, r.siteFile, r.siteScope = true, file, scope
	defer func() { r.unconfigured, r.site, r.siteModule, r.siteFile, r.siteScope = false, nil, "", "", -1 }()
	return r.ResolveImport(file, scope, text)
}

// ResolveImportFallback is ResolveImport for the import-edge check of T113
// Revision 6 (rows RS-I1 to RS-I3, `configured_fallback`): it refuses
// (configuredOut) when a step reads configured code that a candidate of
// lower precedence could replace, and otherwise resolves as the cfg union.
func (r *ModuleResolver) ResolveImportFallback(file string, scope int, text string, leaf contract.Span) Binding {
	r.fallbackOnly, r.leafFile, r.leafSpan = true, file, leaf
	defer func() { r.fallbackOnly, r.leafFile, r.leafSpan = false, "", contract.Span{} }()
	return r.ResolveImportUnconfigured(file, scope, text)
}

// ownLeaf reports whether imp is the `use` declaration whose leaf the
// import-edge check resolves.
func (r *ModuleResolver) ownLeaf(file string, imp facts.Import) bool {
	return r.fallbackOnly && file == r.leafFile && imp.Span == r.leafSpan
}

// Sources of a name in a scope in the order rustc prefers them, for the
// fall-back check (T113 Revision 6).
const (
	fallItem = iota
	fallModule
	fallExplicit
	fallGlob
)

// stdPrelude are the names the standard library prelude of rustc 1.97
// (editions 2021 and 2024) binds: types, traits, functions, variants and
// macros. A configured candidate of one of these names has the prelude
// as its fall-back (T113 Revision 6).
var stdPrelude = map[string]bool{
	"Copy": true, "Send": true, "Sized": true, "Sync": true, "Unpin": true, "Drop": true, "Fn": true,
	"FnMut": true, "FnOnce": true, "AsMut": true, "AsRef": true, "From": true, "Into": true,
	"DoubleEndedIterator": true, "ExactSizeIterator": true, "Extend": true, "IntoIterator": true,
	"Iterator": true, "Option": true, "Some": true, "None": true, "Result": true, "Ok": true, "Err": true,
	"Clone": true, "Default": true, "Eq": true, "Ord": true, "PartialEq": true, "PartialOrd": true,
	"Hash": true, "Debug": true, "ToOwned": true, "Box": true, "String": true, "ToString": true, "Vec": true,
	"TryFrom": true, "TryInto": true, "FromIterator": true, "Future": true, "IntoFuture": true, "drop": true,
	"size_of": true, "size_of_val": true, "align_of": true, "align_of_val": true,
	"bool": true, "char": true, "str": true, "u8": true, "u16": true, "u32": true, "u64": true, "u128": true,
	"usize": true, "i8": true, "i16": true, "i32": true, "i64": true, "i128": true, "isize": true, "f32": true, "f64": true,
	"assert": true, "assert_eq": true, "assert_ne": true, "debug_assert": true, "debug_assert_eq": true,
	"debug_assert_ne": true, "cfg": true, "column": true, "compile_error": true, "concat": true, "dbg": true,
	"env": true, "eprint": true, "eprintln": true, "file": true, "format": true, "format_args": true,
	"include": true, "include_bytes": true, "include_str": true, "line": true, "matches": true,
	"module_path": true, "option_env": true, "panic": true, "print": true, "println": true,
	"stringify": true, "todo": true, "unimplemented": true, "unreachable": true, "vec": true, "write": true,
	"writeln": true, "derive": true, "test": true,
}

// preludeName reports whether name is bound by the extern prelude of crate
// c (a sysroot crate, a scanned library, a declared dependency, an
// `extern crate` alias) or by the standard library prelude.
func (r *ModuleResolver) preludeName(c *rustCrate, q, name string) bool {
	if r.preludeless(c, q) {
		// T113 Revision 7 (K2): the preludes there are not the ones read.
		return true
	}
	switch name {
	case "std", "core", "alloc", "proc_macro", "test":
		return true
	}
	if stdPrelude[name] || len(r.libraries[name]) > 0 || r.aliases[c.root][name] {
		return true
	}
	if c.pkg != nil {
		if _, ok := c.pkg.deps[name]; ok {
			return true
		}
		if _, ok := c.pkg.buildDeps[name]; ok {
			return true
		}
	}
	return false
}

// fallback reports, for the import-edge check, whether name in scope of
// file (module q of crate c) has a candidate of lower precedence than the
// configured candidate picked from source from (target key the key of
// the candidate, "" when unknown) that could supply it when the
// configured one is off. A block scope always may (an outer scope answers
// then); the preludes answer only a lexical first segment.
func (r *ModuleResolver) fallback(file string, scope int, c *rustCrate, q, name string, from int, key string, local, lexical bool) bool {
	if local {
		return true
	}
	s := r.files[file].Rust.Scopes[scope]
	if from < fallModule {
		if m := r.moduleBinding(c, facts.Join(q, name)); m.File != "" {
			return true
		}
	}
	if from < fallExplicit {
		for _, imp := range s.Imports {
			if _, ok := imp.Bindings[name]; ok && name != "_" && name != "*" {
				return true
			}
		}
	}
	if from < fallGlob {
		// The globs of the scope (configured ones too: either may be on);
		// several globs that supply the name agree in the union, so a
		// configured glob's own fall-back is never another glob.
		unconfigured := r.unconfigured
		r.unconfigured = false
		v, found := r.globImport(file, scope, c, q, name, editionRefusal(c))
		r.unconfigured = unconfigured
		if found && (v.Ambiguous || bindingKey(v) != key) || !found && v.refused != "" {
			return true
		}
	}
	return lexical && r.preludeName(c, q, name)
}

// ConfiguredAt reports whether module q of crate c, or a module enclosing
// it, may be configured out while a site exists (T113 Revision 4): for
// every crate and module holding the site's position, as Resolve reads
// them.
func (r *ModuleResolver) ConfiguredAt(file string, span contract.Span, c *rustCrate, q string) bool {
	f := r.files[file].Rust
	if f == nil {
		return true
	}
	s := f.Scopes[r.ScopeAt(file, span)]
	r.unconfigured = true
	defer func() { r.unconfigured, r.site, r.siteModule = false, nil, "" }()
	for _, sc := range r.members[file] {
		for _, sq := range moduleNames(sc.tree, file, s.Module, s.Span) {
			r.site, r.siteModule = sc, sq
			if r.configuredChain(c, q) {
				return true
			}
		}
	}
	return false
}

// pathUnconfigured is path from module q of crate c as the site, for the
// method-call rules (T113 Revision 4).
func (r *ModuleResolver) pathUnconfigured(c *rustCrate, q string, scope int, file, text string) Binding {
	r.unconfigured, r.site, r.siteModule = true, c, q
	defer func() { r.unconfigured, r.site, r.siteModule = false, nil, "" }()
	return r.path(c, q, scope, file, text)
}

// CargoConfigDirs returns the directories whose `.cargo/config` and
// `.cargo/config.toml` the lockfile rule reads (T109 Revision 6, row
// CA-22): every directory from a manifest's up to the indexed root. The
// caller reads them from disk, whatever the ignore rules, and passes them
// to WithCargoConfig.
func CargoConfigDirs(sources map[string][]byte) []string {
	seen := map[string]bool{}
	var out []string
	for file := range sources {
		if path.Base(file) != "Cargo.toml" {
			continue
		}
		for d := path.Dir(file); ; d = path.Dir(d) {
			if !seen[d] {
				seen[d] = true
				out = append(out, d)
			}
			if d == "." || d == "" || d == "/" {
				break
			}
		}
	}
	sort.Strings(out)
	return out
}

// WithCargoConfig records a cargo configuration file read from disk in
// dir (T109 Revision 6); readable is false for one that could not be read.
func (r *ModuleResolver) WithCargoConfig(dir, content string, readable bool) *ModuleResolver {
	changes, env := cargoConfigEffects(content)
	if !readable || changes {
		r.cargoConfigs[dir] = true
	}
	r.cargoEnv[dir] = append(r.cargoEnv[dir], env...)
	return r
}

// WithRepositoryRoot records whether the indexed root is a repository
// root (it holds `.git`; T109 Revision 5): only then does a package with
// no workspace manifest above it inside the indexed folder own its
// lockfile.
func (r *ModuleResolver) WithRepositoryRoot(root bool) *ModuleResolver {
	r.repositoryRoot = root
	return r
}

func (r *ModuleResolver) diagnostic(file, code, message string) {
	r.diagnostics = append(r.diagnostics, contract.Diagnostic{Type: "diagnostic", File: file, Code: code, Severity: "warning", Message: message})
}

// NewModuleResolver rereads scanned Cargo metadata so metadata-only edits relink.
func NewModuleResolver(files map[string]facts.Facts, sources map[string][]byte) *ModuleResolver {
	r := &ModuleResolver{files: files, libraries: map[string][]*rustCrate{}, members: map[string][]*rustCrate{}, memo: map[string]Binding{}, seen: map[string]bool{}, strictMemo: map[string]Binding{}, packages: map[string]*cargoPackage{}, aliases: map[string]map[string]bool{}}
	var manifests []string
	r.locks = map[string][]cargotoml.LockedPackage{}
	r.cargoConfigs = map[string]bool{}
	r.cargoEnv = map[string][]string{}
	r.tomlManifests = map[string]cargotoml.Table{}
	for file := range sources {
		if dir := path.Dir(file); path.Base(dir) == ".cargo" && (path.Base(file) == "config" || path.Base(file) == "config.toml") {
			r.WithCargoConfig(path.Dir(dir), string(sources[file]), true)
		}
		if path.Base(file) == "Cargo.toml" {
			manifests = append(manifests, file)
			t, err := cargotoml.Parse(string(sources[file]))
			if err != nil {
				t = nil
			}
			r.tomlManifests[path.Dir(file)] = t
		}
		if path.Base(file) == "Cargo.lock" {
			packages, err := cargotoml.ReadLock(string(sources[file]))
			if err != nil {
				packages = nil
			}
			r.locks[path.Dir(file)] = packages
		}
	}
	sort.Strings(manifests)
	read := map[string]manifest{}
	r.manifests = read
	unread := map[string]bool{}
	r.unreadManifests = unread
	for _, file := range manifests {
		m, err := readManifest(string(sources[file]))
		if err != nil {
			// Row RS-M1, open point O-S4-5 (a): a manifest Graphvein cannot
			// read gives no crate root and no package.
			structureTag("RS-M1")
			r.diagnostic(file, "config_parse_error", err.Error())
			unread[path.Dir(file)] = true
			continue
		}
		read[path.Dir(file)] = m
	}
	// dropped holds packages whose targets cargo cannot locate: like an
	// unread manifest, they give no crate root and no package.
	dropped := map[string]bool{}
	for _, file := range manifests {
		dir := path.Dir(file)
		m, ok := read[dir]
		if !ok || !m.packageTable {
			continue
		}
		structureTag("RS-M1")
		root, _, hasRoot := workspaceRoot(dir, read, unread)
		pkg := &cargoPackage{manifest: file, dir: dir, raw: m, edition: packageEdition(m, root, hasRoot)}
		roots, err := packageRoots(dir, m, pkg.edition, files)
		if err != nil {
			r.diagnostic(file, "config_parse_error", err.Error())
			dropped[dir] = true
			continue
		}
		r.packages[dir] = pkg
		name := m.libName
		if name == "" {
			name = strings.ReplaceAll(m.name, "-", "_")
		}
		pkg.libName = name
		for _, root := range roots {
			root.Manifest = file
			r.roots = append(r.roots, root)
			if root.Kind == "lib" {
				c := r.build(root.File, name, true)
				c.manifest = file
				c.pkg, c.library = pkg, true
				pkg.lib = c
				if name != "" {
					r.libraries[name] = append(r.libraries[name], c)
				}
				continue
			}
			c := r.build(root.File, "", true)
			c.pkg, c.build = pkg, root.Kind == "custom-build"
		}
	}
	for _, pkg := range r.packages {
		pkg.deps = packageDeps(pkg, false, read, unread, r.packages)
		pkg.buildDeps = packageDeps(pkg, true, read, unread, r.packages)
	}
	var names []string
	for name := range r.libraries {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if len(r.libraries[name]) > 1 {
			// One diagnostic per declaring manifest, in manifest order (the
			// crates were appended while walking sorted manifests), so each
			// crate's Cargo.toml carries the warning on a valid file path.
			var roots []string
			for _, c := range r.libraries[name] {
				roots = append(roots, c.root)
			}
			for _, c := range r.libraries[name] {
				r.diagnostic(c.manifest, "duplicate_crate_name", name+": "+strings.Join(roots, ", "))
			}
		}
	}
	for d := range dropped {
		unread[d] = true
	}
	for _, file := range facts.Paths(files) {
		if len(r.members[file]) == 0 {
			c := r.build(file, "", false)
			c.orphan = true
			c.pkg = enclosingPackage(path.Dir(file), r.packages, unread)
		}
	}
	for _, c := range r.crates {
		seen := map[string]bool{}
		for _, m := range c.tree.modules {
			if seen[m.file] {
				continue
			}
			seen[m.file] = true
			if f := r.files[m.file].Rust; f != nil {
				for _, alias := range f.ExternAliases {
					if r.aliases[c.root] == nil {
						r.aliases[c.root] = map[string]bool{}
					}
					r.aliases[c.root][alias] = true
				}
			}
		}
	}
	return r
}

// packageRoots returns a package's crate roots as cargo 1.97 discovers its
// targets (row RS-M1): the library ([lib] path or src/lib.rs, unless
// autolib = false and no [lib] table), the explicit [[bin]], [[test]],
// [[example]] and [[bench]] targets (a path as written, or a name found
// among the discoverable files of that kind), the auto-discovered targets
// of each kind (src/main.rs and src/bin for binaries, tests/, examples/,
// benches/: `<name>.rs` and `<name>/main.rs`) unless the kind's auto key is
// false, or, unset, the package is edition 2015 (or of an unknown edition)
// and declares targets of that kind; an auto-discovered target whose name
// or path an explicit one takes is dropped, as cargo drops it; and the
// build script (`build` as written, build.rs unless `build = false`). Only
// files in the scanned inventory are roots. A target cargo cannot locate (a
// name with no file, a name two files take) is an error: cargo refuses the
// manifest, and so does Graphvein.
func packageRoots(dir string, m manifest, edition string, files map[string]facts.Facts) ([]crateRoot, error) {
	exists := func(p string) bool { _, ok := files[p]; return ok }
	var out []crateRoot
	autolib, set := m.auto["autolib"]
	if m.lib || !set || autolib {
		lib := m.libPath
		if lib == "" {
			lib = "src/lib.rs"
		}
		if p := path.Join(dir, lib); exists(p) {
			out = append(out, crateRoot{File: p, Kind: "lib"})
		}
	}
	// discoverable lists, per target name, the files cargo would discover
	// for a kind.
	discoverable := func(kind, sub string) map[string][]string {
		found := map[string][]string{}
		if kind == "bin" && exists(path.Join(dir, "src/main.rs")) {
			found[m.name] = append(found[m.name], path.Join(dir, "src/main.rs"))
		}
		base := path.Join(dir, sub) + "/"
		for _, p := range facts.Paths(files) {
			rel := strings.TrimPrefix(p, base)
			if rel == p || !strings.HasSuffix(rel, ".rs") {
				continue
			}
			switch parts := strings.Split(rel, "/"); {
			case len(parts) == 1:
				name := strings.TrimSuffix(rel, ".rs")
				found[name] = append(found[name], p)
			case len(parts) == 2 && parts[1] == "main.rs":
				found[parts[0]] = append(found[parts[0]], p)
			}
		}
		return found
	}
	for _, k := range targetKinds {
		found := discoverable(k.kind, k.dir)
		explicitNames, explicitPaths := map[string]bool{}, map[string]bool{}
		var roots []string
		for _, t := range m.targets[k.kind] {
			p := ""
			switch {
			case t.path != "":
				p = path.Join(dir, t.path)
			case t.name != "" && len(found[t.name]) == 1:
				p = found[t.name][0]
			default:
				return nil, fmt.Errorf("%s: cannot locate %s target %q", path.Join(dir, "Cargo.toml"), k.kind, t.name)
			}
			explicitNames[t.name] = true
			explicitPaths[p] = true
			roots = append(roots, p)
		}
		auto, set := m.auto[k.auto]
		if !set {
			auto = edition != "2015" && edition != "" || len(m.targets[k.kind]) == 0
		}
		if auto {
			var names []string
			for name := range found {
				names = append(names, name)
			}
			sort.Strings(names)
			for _, name := range names {
				if len(found[name]) > 1 {
					return nil, fmt.Errorf("%s: two %s targets named %q", path.Join(dir, "Cargo.toml"), k.kind, name)
				}
				if p := found[name][0]; !explicitNames[name] && !explicitPaths[p] {
					roots = append(roots, p)
				}
			}
		}
		sort.Strings(roots)
		for _, p := range roots {
			if exists(p) {
				out = append(out, crateRoot{File: p, Kind: k.kind})
			}
		}
	}
	build := "build.rs"
	switch m.build {
	case "false":
		build = ""
	case "", "true":
	default:
		build = m.build
	}
	if p := path.Join(dir, build); build != "" && exists(p) {
		out = append(out, crateRoot{File: p, Kind: "custom-build"})
	}
	return out, nil
}

// Roots returns the crate roots the resolver read from manifests (row
// RS-M1), in manifest order; the structure oracle compares them with the
// targets `cargo metadata` reports.
func (r *ModuleResolver) Roots() []crateRoot {
	return append([]crateRoot(nil), r.roots...)
}

// workspaceRoot returns the manifest of the workspace a package directory
// belongs to: the nearest read manifest at or above it with a [workspace]
// table. ok is false when there is none, or when an unread manifest lies
// on the way.
func workspaceRoot(dir string, read map[string]manifest, unread map[string]bool) (root manifest, rootDir string, ok bool) {
	for d := dir; ; d = path.Dir(d) {
		if unread[d] {
			return manifest{}, "", false
		}
		if m, ok := read[d]; ok && m.workspace {
			return m, d, true
		}
		if d == "." || d == "/" || d == "" {
			return manifest{}, "", false
		}
	}
}

// packageEdition reads a package's edition (row RS-I4): the [package]
// value, the workspace root's [workspace.package] value for
// `edition.workspace = true`, or 2015 when the key is absent, as cargo
// does. "" means it cannot be read.
func packageEdition(m manifest, root manifest, hasRoot bool) string {
	edition := m.edition
	switch {
	case m.editionUnread:
		return ""
	case m.editionWorkspace:
		if !hasRoot {
			return ""
		}
		edition = root.workspaceEdition
	case edition == "":
		return "2015"
	}
	switch edition {
	case "2015", "2018", "2021", "2024":
		return edition
	}
	return ""
}

// packageDeps maps every dependency of a package, over its build-dependencies
// tables (build) or all its other dependency tables, to its extern name and
// source (rows RS-I2, RS-I3). The extern name is the dependency key for a
// renamed dependency (`package = ...`), the library name of the package a
// path dependency names, else the key; `-` reads as `_`.
func packageDeps(pkg *cargoPackage, build bool, read map[string]manifest, unread map[string]bool, packages map[string]*cargoPackage) map[string]crateDep {
	root, rootDir, hasRoot := workspaceRoot(pkg.dir, read, unread)
	out := map[string]crateDep{}
	keys := pkg.raw.dependencies(build)
	var names []string
	for key := range keys {
		names = append(names, key)
	}
	sort.Strings(names)
	for _, key := range names {
		for _, d := range keys[key] {
			base := pkg.dir
			if d.Source == "workspace" {
				w, ok := root.workspaceDeps[key]
				if !hasRoot || !ok || w.Source == "workspace" {
					d = dependency{Source: "unknown"}
				} else {
					d = w
					base = rootDir
				}
			}
			crateName := key
			if d.Package != "" {
				crateName = d.Package
			}
			dep := crateDep{Source: d.Source, Crate: strings.ReplaceAll(crateName, "-", "_")}
			extern := key
			if d.Source == "path" {
				dep.Dir = path.Join(base, d.Path)
				if target := packages[dep.Dir]; target != nil && d.Package == "" && target.libName != "" {
					extern = target.libName
				}
			}
			extern = strings.ReplaceAll(extern, "-", "_")
			if d.Source == "unknown" {
				// A value Graphvein does not read may hold a `package`
				// key: the crate is named by its extern name only.
				dep.Crate = extern
			}
			if prior, ok := out[extern]; ok && prior != dep {
				dep = crateDep{Source: "conflict", Crate: extern}
			}
			out[extern] = dep
		}
	}
	return out
}

// enclosingPackage returns the nearest read package at or above dir, or nil
// when there is none or an unread manifest comes first.
func enclosingPackage(dir string, packages map[string]*cargoPackage, unread map[string]bool) *cargoPackage {
	for d := dir; ; d = path.Dir(d) {
		if unread[d] {
			return nil
		}
		if p := packages[d]; p != nil {
			return p
		}
		if d == "." || d == "/" || d == "" {
			return nil
		}
	}
}

// build walks a crate's module tree from its root. Every `mod` item is
// resolved from its own `#[path]` attribute and the directory of the module
// instance holding it (rows RS-M2, RS-M3), and its result recorded in
// modItems. Several `mod` items with one name in one scope (cfg
// alternatives) are all kept: the first under the qualified name, the
// others under `<name>#2`, `#3`, ..., counted in tree.alts.
func (r *ModuleResolver) build(root, name string, outlined bool) *rustCrate {
	c := &rustCrate{tree: &crate{modules: map[string]module{}, alts: map[string][]string{}}, name: name, root: root, modItems: map[string][]string{}}
	r.crates = append(r.crates, c)
	var walk func(string, module, map[string]bool)
	walk = func(q string, m module, seen map[string]bool) {
		key := m.file + "#" + m.scope + "#" + modItemKey(m.file, m.span)
		if seen[key] {
			return
		}
		seen[key] = true
		defer delete(seen, key)
		if _, exists := c.tree.modules[q]; exists {
			n := len(c.tree.alts[q]) + 1
			if n == 1 {
				n = 2
				c.tree.alts[q] = []string{q}
			}
			alt := fmt.Sprintf("%s#%d", q, n)
			c.tree.alts[q] = append(c.tree.alts[q], alt)
			q = alt
		}
		c.tree.add(q, m)
		found := false
		for _, prior := range r.members[m.file] {
			found = found || prior == c
		}
		if !found {
			r.members[m.file] = append(r.members[m.file], c)
		}
		for _, d := range r.files[m.file].Modules {
			if d.Scope != m.scope || m.inline && !within(d.Span, m.span) {
				continue
			}
			child := facts.Join(q, d.Name)
			if d.Inline {
				dir := path.Join(m.dir, fileName(d.Name))
				if d.Path != "" {
					base := m.dir
					if m.scope == "" {
						base = path.Dir(m.file)
					}
					dir = path.Join(base, d.Path)
				}
				walk(child, module{file: m.file, scope: facts.Join(m.scope, d.Name), dir: dir, inline: true, span: d.Span, cfg: cfgRow(d.Cfg, false), noPrelude: d.NoPrelude}, seen)
				continue
			}
			if !outlined {
				continue
			}
			item := modItemKey(m.file, d.Span)
			candidates := []string{path.Join(m.dir, fileName(d.Name)+".rs"), path.Join(m.dir, fileName(d.Name), "mod.rs")}
			if d.Path != "" {
				base := m.dir
				if m.scope == "" {
					base = path.Dir(m.file)
				}
				candidates = []string{path.Join(base, d.Path)}
			}
			var available []string
			for _, p := range candidates {
				if _, ok := r.files[p]; ok {
					available = append(available, p)
				}
			}
			if len(available) > 1 {
				r.diagnostic(m.file, "ambiguous_module", d.Name+": "+strings.Join(available, ", "))
				c.modItems[item] = append(c.modItems[item], ambiguousModule)
				continue
			}
			if len(available) == 0 {
				c.modItems[item] = append(c.modItems[item], "")
				continue
			}
			p := available[0]
			c.modItems[item] = append(c.modItems[item], p)
			// rustc treats a file loaded through #[path] as a mod-rs file
			// (row RS-M3): its own `mod` items load from its directory.
			dir := strings.TrimSuffix(p, ".rs")
			if path.Base(p) == "mod.rs" || d.Path != "" {
				dir = path.Dir(p)
			}
			walk(child, module{file: p, dir: dir, cfg: cfgRow(d.Cfg, fileCfg(r.files[p])), noPrelude: d.NoPrelude || fileNoPrelude(r.files[p])}, seen)
		}
	}
	walk("", module{file: root, dir: path.Dir(root), cfg: cfgRow(false, fileCfg(r.files[root])), noPrelude: fileNoPrelude(r.files[root])}, map[string]bool{})
	return c
}

// cfgRow is the configured-code row of a module whose `mod` item (or
// inline body) carries a cfg (item) or whose file does (file).
func cfgRow(item, file bool) string {
	switch {
	case item:
		return "CF-4"
	case file:
		return "CF-5"
	}
	return ""
}

// fileCfg reports whether a file carries an inner `#![cfg(..)]` or
// `#![cfg_attr(..)]` attribute (T113 Revision 4).
func fileCfg(f facts.Facts) bool { return f.Rust != nil && f.Rust.Cfg }

// fileNoPrelude reports whether a file carries an inner
// `#![no_implicit_prelude]` (T113 Revision 7).
func fileNoPrelude(f facts.Facts) bool { return f.Rust != nil && f.Rust.NoPrelude }

// preludeless reports whether the preludes of module q of crate c are not
// the ones Graphvein reads (T113 Revision 7, review finding K2): the crate
// root carries `no_std` (the `core` prelude only), or q or a module
// enclosing it carries `no_implicit_prelude` (no prelude).
func (r *ModuleResolver) preludeless(c *rustCrate, q string) bool {
	if c == nil {
		return true
	}
	if root, ok := c.tree.modules[""]; !ok || r.files[root.file].Rust == nil || r.files[root.file].Rust.NoStd {
		return true
	}
	for {
		if m, ok := c.tree.modules[q]; ok && m.noPrelude {
			return true
		}
		if q == "" {
			return false
		}
		if i := strings.LastIndex(q, "."); i >= 0 {
			q = q[:i]
		} else {
			q = ""
		}
	}
}

// fileName is a module name as rustc spells its file and directory: a raw
// identifier (`mod r#impl;`) without its `r#` prefix. The module tree keeps
// the name as written, so `use r#impl::X` follows it; a path that spells the
// other form (`foo` for `mod r#foo;`) finds no module, and the check of
// declared module names (scopeName) compares file names, so it shadows the
// extern prelude instead of reaching a crate (an omission, never an edge).
func fileName(name string) string { return strings.TrimPrefix(name, "r#") }

// within reports whether span inner lies inside span outer.
func within(inner, outer contract.Span) bool {
	after := inner.StartLine > outer.StartLine || inner.StartLine == outer.StartLine && inner.StartColumn >= outer.StartColumn
	before := inner.EndLine < outer.EndLine || inner.EndLine == outer.EndLine && inner.EndColumn <= outer.EndColumn
	return after && before
}

func (r *ModuleResolver) moduleBinding(c *rustCrate, q string) Binding {
	m, ok := c.tree.modules[q]
	if !ok {
		return Binding{}
	}
	scope := 0
	if f := r.files[m.file].Rust; f != nil {
		for i, s := range f.Scopes {
			if s.Module == m.scope && s.Function == "" && (!m.inline || within(s.Span, m.span)) {
				scope = i
				break
			}
		}
	}
	return Binding{File: m.file, Scope: scope, IsModule: true, crate: c, module: q}
}

func bindingKey(b Binding) string {
	if b.Identity != "" {
		return b.Identity
	}
	if b.External != "" {
		return "external:" + b.External + "::" + b.Name
	}
	if b.File != "" {
		return fmt.Sprintf("%s#%s:%d:%s", b.File, b.module, b.Scope, b.Name)
	}
	return ""
}

func agree(a, b Binding) Binding {
	if a.Ambiguous || b.Ambiguous {
		return Binding{Ambiguous: true}
	}
	if bindingKey(a) == "" {
		b.cycle = b.cycle || a.cycle
		return b
	}
	if bindingKey(b) == "" {
		a.cycle = a.cycle || b.cycle
		return a
	}
	if bindingKey(a) != bindingKey(b) {
		return Binding{Ambiguous: true, cycle: a.cycle || b.cycle}
	}
	a.cycle = a.cycle || b.cycle
	a.namespaces = mergeNamespaces(a.namespaces, b.namespaces)
	if a.depPkg != b.depPkg {
		a.depPkg = ""
	}
	return a
}

// mergeNamespaces returns the union of two namespaces lists.
func mergeNamespaces(a, b []string) []string {
	out := append([]string(nil), a...)
	for _, m := range b {
		found := false
		for _, n := range out {
			found = found || n == m
		}
		if !found {
			out = append(out, m)
		}
	}
	return out
}

func (r *ModuleResolver) library(name string) Binding {
	list := r.libraries[name]
	if len(list) > 1 {
		return Binding{Ambiguous: true}
	}
	if len(list) == 1 {
		if r.configuredModule(list[0], "") && !r.fallbackOnly {
			return Binding{refused: configuredOut}
		}
		return r.moduleBinding(list[0], "")
	}
	return Binding{External: name}
}

// externCrate resolves a first path segment from the extern prelude. Outside
// import resolution it is library: any scanned library of that name, else an
// external crate. For import edges (r.strict) it follows rows RS-I2 and
// RS-I3: a sysroot crate; the package's own library for its other targets
// (not its build script); a declared dependency (the build script's
// build-dependencies, the other targets' other dependencies), which is the
// scanned library of a path dependency and otherwise an external crate named
// by its package (never a scanned library of the same name: precision stop
// PS-S4-6). `extern crate ... as` aliases, macro_rules! names and undeclared
// names claim nothing.
func (r *ModuleResolver) externCrate(c *rustCrate, file, name string) Binding {
	if !r.strict {
		if !r.unconfigured {
			return r.library(name)
		}
		if r.aliases[c.root][name] {
			// T113 Revision 6 (rows RM-E1, RM-E2): an `extern crate .. as`
			// item of the crate binds the name (in the crate root: the
			// extern prelude, crate-wide); aliases are not followed.
			return Binding{refused: configuredOut}
		}
		// T113 Revision 7 (review finding K7): the extern prelude is the
		// package's dependency table, read as import edges read it.
	}
	if r.aliases[c.root][name] {
		return Binding{refused: unreadExternAlias}
	}
	for _, n := range r.files[file].Nodes {
		if n.Kind == "macro" && n.Name == name && !localNode(n) {
			return Binding{refused: unreadMacroName}
		}
	}
	switch name {
	case "std", "core", "alloc", "proc_macro", "test":
		return Binding{External: name}
	}
	pkg := c.pkg
	if pkg == nil {
		return Binding{refused: unreadUndeclaredCrate}
	}
	if !c.library && !c.orphan && !c.build && pkg.lib != nil && name == pkg.libName {
		if r.configuredModule(pkg.lib, "") && !r.fallbackOnly {
			return Binding{refused: configuredOut}
		}
		return r.moduleBinding(pkg.lib, "")
	}
	deps := pkg.deps
	if c.build {
		deps = pkg.buildDeps
	}
	dep, ok := deps[name]
	if !ok {
		return Binding{refused: unreadUndeclaredCrate}
	}
	switch dep.Source {
	case "path":
		if target := r.packages[dep.Dir]; target != nil && target.lib != nil {
			if r.configuredModule(target.lib, "") && !r.fallbackOnly {
				return Binding{refused: configuredOut}
			}
			return r.moduleBinding(target.lib, "")
		}
		return Binding{External: dep.Crate, depPkg: pkg.dir}
	case "registry", "git":
		return Binding{External: dep.Crate, depPkg: pkg.dir}
	}
	if len(r.libraries[name]) > 0 {
		return Binding{refused: unreadUndecidedCrate}
	}
	return Binding{External: dep.Crate, depPkg: pkg.dir}
}

// editionRefusal returns the default-branch form for following a `use`
// declaration of crate c in import resolution (row RS-I4): edition 2015
// paths and paths of a crate whose edition cannot be read are not modelled,
// so a leaf whose resolution passes through such an import claims nothing.
func editionRefusal(c *rustCrate) string {
	switch {
	case c.pkg == nil || c.pkg.edition == "":
		return unreadEditionUnknown
	case c.pkg.edition == "2015":
		return unreadEdition2015
	}
	return ""
}

// ResolveImport resolves one `use` leaf for an import edge (rows
// RS-I1..RS-I5). It is Resolve with r.strict set, and a leaf that any crate
// holding the file refuses (an edition 2015 or unknown crate, row RS-I4, or
// a refusal on the way) returns only the refusal form.
func (r *ModuleResolver) ResolveImport(file string, scope int, text string) Binding {
	f := r.files[file].Rust
	if f == nil || scope < 0 || scope >= len(f.Scopes) {
		return Binding{}
	}
	r.strict = true
	defer func() { r.strict = false }()
	var result Binding
	refused := ""
	for _, c := range r.members[file] {
		for _, q := range moduleNames(c.tree, file, f.Scopes[scope].Module, f.Scopes[scope].Span) {
			if form := editionRefusal(c); form != "" {
				refused = form
				continue
			}
			if r.unconfigured {
				r.site, r.siteModule = c, q
			}
			b := r.path(c, q, scope, file, text)
			if b.refused == "" && !visibleCandidates(c, q, b.namespaces) {
				b = Binding{refused: unreadNamespaces}
			}
			if b.refused != "" {
				refused = b.refused
				continue
			}
			result = agree(result, b)
		}
	}
	if refused != "" {
		return Binding{refused: refused}
	}
	return result
}

// visibleCandidates reports whether an importer in module q of crate c may
// see every candidate of the modules in which import resolution found the
// leaf's last segment in several sources (row RS-I1, T097). A `use` leaf
// imports the name in each of Rust's namespaces (type, value, macro) where
// it is visible from the importer; rustc ignores a candidate the importer
// cannot see. Graphvein does not read visibility, so it proves visibility
// only for the module itself and its descendants, which see its private
// items too.
func visibleCandidates(c *rustCrate, q string, namespaces []string) bool {
	for _, m := range namespaces {
		root, mod, _ := strings.Cut(m, "#")
		if root != c.root || mod != "" && q != mod && !strings.HasPrefix(q, mod+".") {
			return false
		}
	}
	return true
}

// candidateTarget is the target an import edge would name for a candidate
// binding of a name: "" when the source supplies nothing, "?" when it
// supplies something Graphvein cannot place (an ambiguous name).
func candidateTarget(b Binding) string {
	switch {
	case b.Ambiguous:
		return "?"
	case b.External != "":
		return "external:" + b.External
	case b.File != "":
		return "file:" + b.File
	case b.refused != "":
		return "?"
	}
	return ""
}

func (r *ModuleResolver) lookup(c *rustCrate, q, name string) Binding {
	lexical := r.lexicalStep
	r.lexicalStep = false
	key := fmt.Sprintf("%s#%s::%s", c.root, q, name)
	memo := r.memo
	if r.strict {
		memo = r.strictMemo
		key = "strict:" + key
	}
	// Cycles are detected on the name alone, whatever the mode (T113
	// Revision 6): the candidates read on the cfg union inside a
	// resolution without configured code (markNamespaces) meet the cycles
	// the union meets.
	seen := key
	if r.unconfigured {
		// The result depends on the site (configuredModule).
		key = fmt.Sprintf("unconfigured:%t:%t:%s:%v:%p#%s:", r.fallbackOnly, lexical, r.leafFile, r.leafSpan, r.site, r.siteModule) + key
	}
	if r.seen[seen] {
		// Checked before the memo: a union result memoized earlier must
		// not stand in for a lookup the fall-back check has in progress.
		return Binding{cycle: true}
	}
	if b, ok := memo[key]; ok {
		return b
	}
	r.seen[seen] = true
	defer delete(r.seen, seen)
	b := r.moduleBinding(c, q)
	if b.File == "" {
		return Binding{}
	}
	r.lexicalStep = lexical
	result, found := r.scopeName(b.File, b.Scope, c, q, name, false)
	if !found {
		result = Binding{refused: result.refused}
	}
	result.declared = found
	if !result.cycle {
		memo[key] = result
	}
	return result
}

func (r *ModuleResolver) scopeName(file string, scope int, c *rustCrate, q, name string, local bool) (Binding, bool) {
	lexical := r.lexicalStep || local
	r.lexicalStep = false
	if local {
		key := fmt.Sprintf("local:%s:%d:%s", file, scope, name)
		if r.seen[key] {
			return Binding{cycle: true}, true
		}
		r.seen[key] = true
		defer delete(r.seen, key)
	}
	f := r.files[file].Rust
	if f == nil || scope < 0 || scope >= len(f.Scopes) {
		return Binding{}, false
	}
	s := f.Scopes[scope]
	if items, ok := s.Items[name]; ok {
		if r.unconfigured {
			// T113 Revision 4: an item that may be configured out.
			for _, it := range items {
				if !it.Cfg {
					continue
				}
				if r.fallbackOnly && len(items) == 1 && !r.fallback(file, scope, c, q, name, fallItem, it.Identity, local, lexical) {
					// T113 Revision 6: no candidate replaces it, so a
					// build without it does not compile.
					break
				}
				r.tag("CF-3")
				return Binding{refused: configuredOut}, true
			}
		}
		if len(items) != 1 {
			return Binding{Ambiguous: true}, true
		}
		v := items[0]
		b := Binding{File: file, Scope: scope, Identity: v.Identity, Name: name, Constant: v.Constant, Value: v.Value, crate: c, module: q}
		if r.strict && !local {
			r.markNamespaces(&b, file, scope, c, q, name, fromItem)
		}
		return b, true
	}
	if !local {
		child := facts.Join(q, name)
		if m := r.moduleBinding(c, child); m.File != "" {
			configured := r.configuredModule(c, child)
			for _, alt := range c.tree.alts[child] {
				configured = r.configuredModule(c, alt) || configured
			}
			if configured && (!r.fallbackOnly || r.fallback(file, scope, c, q, name, fallModule, bindingKey(m), false, lexical)) {
				// T113 Revision 4: a module that may be configured out
				// (Revision 6, import edges: one a candidate of lower
				// precedence could replace).
				return Binding{refused: configuredOut}, true
			}
			if alts := c.tree.alts[child]; r.strict && len(alts) > 1 {
				// Several `mod` items with this name (cfg alternatives):
				// import resolution continues in each.
				m.alternatives = alts
			}
			if r.strict {
				r.markNamespaces(&m, file, scope, c, q, name, fromModule)
			}
			return m, true
		}
		// Missing/ambiguous declared modules shadow external crate names.
		for _, d := range r.files[file].Modules {
			if d.Scope == s.Module && fileName(d.Name) == fileName(name) {
				return Binding{}, true
			}
		}
	}
	follow := ""
	if r.strict {
		// Row RS-I4: following an import of an edition 2015 or
		// unknown-edition crate claims nothing.
		follow = editionRefusal(c)
	}
	if follow != "" {
		for _, imp := range s.Imports {
			if _, ok := imp.Bindings[name]; ok && name != "_" && name != "*" {
				return Binding{refused: follow}, true
			}
		}
	}
	r.lexicalStep = lexical
	if explicit, found := r.explicitImport(file, scope, c, q, name, false); found {
		if r.strict && !local {
			r.markNamespaces(&explicit, file, scope, c, q, name, fromExplicit)
		}
		return explicit, true
	}
	r.lexicalStep = lexical
	glob, found := r.globImport(file, scope, c, q, name, follow)
	if found && !local && (r.strict || r.unconfigured) && (bindingKey(glob) != "" || glob.Ambiguous) && r.macroModule(c, q) {
		// T113 Revision 7 (review finding K5): an item a macro of the
		// module expands may shadow the glob.
		if r.strict {
			return Binding{refused: unreadMacroGlob}, true
		}
		return Binding{refused: configuredOut}, true
	}
	return glob, found
}

// macroModule reports whether module q of crate c has an item macro (the
// module rule of docs/lang/rust-method-calls.md). The method resolver's
// own construction reads the module rule as T109 does (its type paths
// through such a glob refuse by globShadowable); the memos are dropped
// once it is built.
func (r *ModuleResolver) macroModule(c *rustCrate, q string) bool {
	return r.methods != nil && r.methods.itemMacros[c.root+"#"+q]
}

// explicitImport resolves name through the explicit (non-glob) `use`
// bindings of a scope. An import whose path starts with the name it binds
// (`use same::same`) cannot provide its own first segment: the resolver
// reads that segment from the extern prelude, or, with child set (the scope
// has a child module of that name, which Rust's paths reach first), as that
// module.
func (r *ModuleResolver) explicitImport(file string, scope int, c *rustCrate, q, name string, child bool) (Binding, bool) {
	s := r.files[file].Rust.Scopes[scope]
	lexical := r.lexicalStep
	r.lexicalStep = false
	if r.unconfigured {
		// T113 Revision 4: a `use` binding the name may be configured out
		// (a glob or an outer name then supplies it).
		for _, imp := range s.Imports {
			if _, ok := imp.Bindings[name]; ok && imp.Cfg && name != "_" && name != "*" && !r.ownLeaf(file, imp) {
				if r.fallbackOnly && !r.fallback(file, scope, c, q, name, fallExplicit, "", false, lexical) {
					// T113 Revision 6 (import edges): nothing replaces it.
					break
				}
				r.tag("CF-1")
				return Binding{refused: configuredOut}, true
			}
		}
	}
	var explicit Binding
	found := false
	for _, imp := range s.Imports {
		if target, ok := imp.Bindings[name]; ok && name != "_" && name != "*" {
			// The import currently being defined cannot provide its own first
			// segment (notably the macro import async_trait::async_trait).
			switch {
			case child && strings.HasPrefix(target, name+"::"):
				target = "self::" + target
			case target == name || strings.HasPrefix(target, name+"::"):
				target = "::" + target
			}
			explicit = r.agreeOut(explicit, r.path(c, q, scope, file, target))
			found = true
		}
	}
	return explicit, found
}

// Sources of a name in a module scope, in the order the resolver reads
// them (markNamespaces).
const (
	fromItem = iota
	fromModule
	fromExplicit
)

// markNamespaces records, for import resolution (row RS-I1, T097), that
// name has candidates in several sources of module q that reach different
// targets. Rust keeps a module's names in three namespaces (type, value,
// macro): an item, a child module, explicit imports and glob imports of one
// name may coexist when they fill different namespaces, and a `use` leaf
// imports each one the importer can see. b is the candidate the resolver
// picks (an item, a child module, or the explicit imports); the sources
// after it in that order are the others. Cycles add no candidate (a glob
// cycle brings back the same names).
func (r *ModuleResolver) markNamespaces(b *Binding, file string, scope int, c *rustCrate, q, name string, from int) {
	// The candidates of every namespace are read on the cfg union.
	unconfigured := r.unconfigured
	r.unconfigured = false
	defer func() { r.unconfigured = unconfigured }()
	targets := map[string]bool{}
	if t := candidateTarget(*b); t != "" {
		targets[t] = true
	}
	add := func(v Binding) {
		if v.cycle && bindingKey(v) == "" {
			return
		}
		if t := candidateTarget(v); t != "" {
			targets[t] = true
		}
	}
	if from == fromItem {
		add(r.moduleBinding(c, facts.Join(q, name)))
	}
	if from == fromItem || from == fromModule {
		if v, found := r.explicitImport(file, scope, c, q, name, from == fromModule); found {
			add(v)
		}
	}
	if v, found := r.globImport(file, scope, c, q, name, editionRefusal(c)); found {
		add(v)
	}
	if len(targets) < 2 {
		return
	}
	// The importer sees the picked candidate where its visibility reaches:
	// the least visible of the declarations behind it.
	sc := r.files[file].Rust.Scopes[scope]
	var mods []string
	switch from {
	case fromItem:
		for _, it := range sc.Items[name] {
			mods = append(mods, it.Visibility)
		}
	case fromModule:
		for _, d := range r.files[file].Modules {
			if d.Scope == sc.Module && fileName(d.Name) == fileName(name) {
				mods = append(mods, d.Visibility)
			}
		}
	case fromExplicit:
		for _, imp := range sc.Imports {
			if _, ok := imp.Bindings[name]; ok {
				mods = append(mods, imp.Visibility)
			}
		}
	}
	within, everywhere := "", len(mods) > 0
	if len(mods) == 0 {
		within = q
	}
	for _, v := range mods {
		m, all := visibleWithin(v, q)
		if !all {
			if everywhere || len(m) > len(within) {
				within = m
			}
			everywhere = false
		}
	}
	if !everywhere {
		b.namespaces = mergeNamespaces(b.namespaces, []string{c.root + "#" + within})
	}
}

// visibleWithin returns the module (qualified name in the crate) whose
// descendants a declaration of module q with visibility modifier vis (as
// facts store it, without white space) is visible to, or everywhere for
// `pub`. `pub(in path)` is read only for a `crate::` path; any other form
// counts as private (visible within q), which no declaration is less than.
func visibleWithin(vis, q string) (string, bool) {
	switch {
	case vis == "pub":
		return "", true
	case vis == "pub(crate)" || vis == "crate":
		return "", false
	case vis == "pub(super)":
		if i := strings.LastIndex(q, "."); i >= 0 {
			return q[:i], false
		}
		return "", false
	case strings.HasPrefix(vis, "pub(incrate") && strings.HasSuffix(vis, ")"):
		path := strings.TrimSuffix(strings.TrimPrefix(vis, "pub(incrate"), ")")
		if path == "" {
			return "", false
		}
		if strings.HasPrefix(path, "::") {
			m := strings.ReplaceAll(strings.TrimPrefix(path, "::"), "::", ".")
			if q == m || strings.HasPrefix(q, m+".") {
				return m, false
			}
		}
	}
	return q, false
}

// globImport resolves name through the glob `use` declarations of a scope.
// follow is the edition refusal of following them (row RS-I4).
func (r *ModuleResolver) globImport(file string, scope int, c *rustCrate, q, name, follow string) (Binding, bool) {
	s := r.files[file].Rust.Scopes[scope]
	lexical := r.lexicalStep
	r.lexicalStep = false
	var glob Binding
	opaque := ""
	for _, imp := range s.Imports {
		if r.unconfigured && imp.Cfg && (strings.HasSuffix(imp.Module, "::*") || strings.HasSuffix(imp.Module, "*")) && !r.ownLeaf(file, imp) {
			if r.fallbackOnly && !r.fallback(file, scope, c, q, name, fallGlob, "", false, lexical) {
				// T113 Revision 6 (import edges): nothing replaces it.
				break
			}
			// T113 Revision 4: a glob import that may be configured out.
			r.tag("CF-2")
			return Binding{refused: configuredOut}, true
		}
	}
	for _, imp := range s.Imports {
		if !strings.HasSuffix(imp.Module, "::*") && !strings.HasSuffix(imp.Module, "*") {
			continue
		}
		if follow != "" {
			return Binding{refused: follow}, true
		}
		base := r.path(c, q, scope, file, strings.TrimSuffix(strings.TrimSuffix(imp.Module, "*"), "::"))
		if base.refused == configuredOut {
			return base, true
		}
		v := Binding{}
		if base.refused != "" && r.strict {
			opaque = base.refused
			continue
		}
		if base.IsModule {
			v = r.lookup(base.crate, base.module, name)
			if v.refused == configuredOut {
				// T113 Revision 5: the glob's module supplies the name
				// only through configured code; without it the glob
				// supplies nothing and an outer name (the extern
				// prelude) would be read instead, so the step refuses.
				return v, true
			}
			if v.refused != "" && bindingKey(v) == "" {
				opaque = v.refused
			}
		} else if base.External != "" && r.strict {
			// Rows RS-I1, RS-I3 (precision stop PS-S4-4): the glob of an
			// unscanned crate has no export inventory, so it binds no name;
			// a name only it could supply goes to D.
			opaque = unreadExternalGlob
			continue
		} else if base.External != "" {
			// An opaque external glob has no scanned export inventory proving
			// that it shadows a crate name. Qualified crate paths must still
			// reach the extern prelude; scanned glob declarations do shadow it.
			if name == base.External || len(r.libraries[name]) != 0 {
				continue
			}
			v = base
			v.Name = strings.TrimPrefix(base.Name+"::"+name, "::")
		}
		glob = r.agreeOut(glob, v)
	}
	if bindingKey(glob) != "" || glob.Ambiguous || glob.cycle {
		return glob, true
	}
	return Binding{refused: opaque}, false
}

func (r *ModuleResolver) path(c *rustCrate, q string, scope int, file, text string) Binding {
	text = strings.TrimSpace(text)
	if text == "" {
		return Binding{}
	}
	absoluteExtern := strings.HasPrefix(text, "::")
	parts := strings.Split(strings.TrimPrefix(text, "::"), "::")
	var b Binding
	if absoluteExtern {
		b = r.externCrate(c, file, parts[0])
		parts = parts[1:]
	} else {
		switch parts[0] {
		case "crate":
			if r.strict && c.orphan {
				// A file no manifest root reaches is not known to be a crate
				// root, so `crate::` names no known module.
				return Binding{refused: unreadUnrootedCrate}
			}
			b = r.moduleBinding(c, "")
			parts = parts[1:]
		case "self":
			b = r.moduleBinding(c, q)
			parts = parts[1:]
		case "super":
			for len(parts) > 0 && parts[0] == "super" {
				if q == "" {
					return Binding{}
				}
				if i := strings.LastIndex(q, "."); i >= 0 {
					q = q[:i]
				} else {
					q = ""
				}
				parts = parts[1:]
			}
			b = r.moduleBinding(c, q)
		default:
			found := false
			f := r.files[file].Rust
			if f != nil {
				for i := scope; i >= 0 && i < len(f.Scopes); i = f.Scopes[i].Parent {
					if f.Scopes[i].Module != f.Scopes[scope].Module {
						break
					}
					if f.Scopes[i].Function == "" {
						break
					}
					b, found = r.scopeName(file, i, c, q, parts[0], true)
					if found {
						break
					}
				}
			}
			if !found {
				r.lexicalStep = true
				b = r.lookup(c, q, parts[0])
				found = bindingKey(b) != "" || b.Ambiguous || b.cycle || b.declared
			}
			if !found {
				b = r.externCrate(c, file, parts[0])
			}
			parts = parts[1:]
		}
	}
	return r.follow(b, parts)
}

// namedMethod is a method node of a file.
type namedMethod struct {
	file string
	node contract.Node
}

// methodsNamed returns the methods of all files that have a name, without the
// items of function bodies.
func (r *ModuleResolver) methodsNamed(name string) []namedMethod {
	if r.named == nil {
		r.named = map[string][]namedMethod{}
		for _, p := range facts.Paths(r.files) {
			for _, node := range r.files[p].Nodes {
				if node.Kind == "method" && !localNode(node) {
					r.named[node.Name] = append(r.named[node.Name], namedMethod{p, node})
				}
			}
		}
	}
	return r.named[name]
}

// follow resolves the remaining segments of a path from binding b.
func (r *ModuleResolver) follow(b Binding, parts []string) Binding {
	for i := 0; ; i++ {
		if len(b.alternatives) > 0 {
			return r.followAlternatives(b, parts[i:])
		}
		if i == len(parts) {
			return b
		}
		name := parts[i]
		if b.Ambiguous || b.cycle || b.refused != "" {
			return b
		}
		// Only the last segment's candidates count (row RS-I1).
		b.namespaces = nil
		if b.External != "" {
			b.Name = strings.TrimPrefix(b.Name+"::"+name, "::")
			continue
		}
		if b.IsModule {
			b = r.lookup(b.crate, b.module, name)
			continue
		}
		// Retain existing method identities, without instance type inference.
		if b.Identity != "" {
			var inherent, traits []Binding
			for _, method := range r.methodsNamed(name) {
				p, node := method.file, method.node
				mqs := moduleNames(b.crate.tree, p, attribute(node, "module"), contract.Span{})
				if len(mqs) == 0 {
					continue
				}
				mq := mqs[0]
				ms := r.moduleBinding(b.crate, mq).Scope
				var receiver Binding
				if r.unconfigured {
					// T113 Revision 4: the impl's self type read from
					// the impl's module (its own site), and an impl in
					// a module that may be configured out while the
					// site exists refuses.
					site, siteModule := r.site, r.siteModule
					r.site, r.siteModule = b.crate, mq
					receiver = r.path(b.crate, mq, ms, p, attribute(node, "receiver_path"))
					r.site, r.siteModule = site, siteModule
					if receiver.refused == configuredOut {
						return Binding{refused: configuredOut}
					}
					if receiver.Identity == b.Identity && r.configuredChain(b.crate, mq) {
						r.tag("CF-7")
						return Binding{refused: configuredOut}
					}
					if receiver.Identity == b.Identity && r.configuredMethod(p, node.Identity) {
						// T113 Revision 5 (row CF-6): a candidate
						// method that may be configured out (another
						// candidate is taken then).
						r.tag("CF-6")
						return Binding{refused: configuredOut}
					}
				} else {
					receiver = r.path(b.crate, mq, ms, p, attribute(node, "receiver_path"))
				}
				if receiver.Identity != b.Identity {
					continue
				}
				v := Binding{File: p, Identity: node.Identity, Name: node.Name, crate: b.crate, module: mq, Scope: ms}
				if attribute(node, "trait") == "" {
					if r.unconfigured && !r.strict && !r.methodAccessible(b, v) {
						// T113 Revision 6 (review finding J7): rustc
						// skips an inherent candidate the call cannot
						// access; the step refuses.
						return Binding{refused: configuredOut}
					}
					inherent = append(inherent, v)
				} else {
					traits = append(traits, v)
				}
			}
			if r.unconfigured && !r.strict && r.assocShadow(b.Identity, name) {
				// T113 Revision 7 (review finding K4): an inherent
				// associated const or an enum variant of the name is a
				// candidate the method nodes do not show.
				return Binding{refused: configuredOut}
			}
			if r.unconfigured && !r.strict && len(inherent) == 0 && len(traits) == 1 && (r.methods == nil || r.methods.unseenInherent(b, name)) {
				// T113 Revision 7 (review findings K1 and K3): a derived
				// trait of the name, or an inherent impl the scan has no
				// method node for, may answer first.
				return Binding{refused: configuredOut}
			}
			if r.unconfigured && !r.strict && len(inherent) == 0 && len(traits) == 1 && (!r.traitInScope(traits[0]) || r.blanketOther(name, r.implTraitKey(traits[0].File, traits[0].Identity))) {
				// T113 Revision 6 (review finding J6): a trait candidate
				// needs its trait in scope at the call, and no blanket
				// impl that could supply the name.
				return Binding{refused: configuredOut}
			}
			if len(inherent) == 1 {
				b = inherent[0]
			} else if len(inherent) == 0 && len(traits) == 1 {
				b = traits[0]
			} else {
				return Binding{}
			}
		} else {
			return Binding{}
		}
	}
}

// assocShadow reports whether a path `Type::name` with Type the type id may
// name an associated const of an inherent impl (of any type: the impls'
// self types are not read here) or a variant of the enum id (T113
// Revision 7, review finding K4).
func (r *ModuleResolver) assocShadow(id, name string) bool {
	if r.assocConsts == nil {
		r.assocConsts, r.variants = map[string]bool{}, map[string]map[string]bool{}
		for _, p := range facts.Paths(r.files) {
			f := r.files[p].Rust
			if f == nil || f.Methods == nil {
				continue
			}
			for _, c := range f.Methods.AssocConsts {
				r.assocConsts[c] = true
			}
			for e, vs := range f.Methods.Variants {
				if r.variants[e] == nil {
					r.variants[e] = map[string]bool{}
				}
				for _, v := range vs {
					r.variants[e][v] = true
				}
			}
		}
	}
	return r.assocConsts[name] || r.variants[id][name]
}

// configuredMethod reports whether method id of file carries a cfg, or
// its impl block or trait does (T113 Revisions 4 and 5, row CF-6).
func (r *ModuleResolver) configuredMethod(file, id string) bool {
	f := r.files[file].Rust
	if f == nil || f.Methods == nil {
		return false
	}
	if f.Methods.Methods[id].Cfg {
		return true
	}
	for _, m := range f.Methods.CfgMethods {
		if m == id {
			return true
		}
	}
	return false
}

// methodAccessible reports whether inherent candidate v of type b is
// accessible from the call site of unconfigured resolution (T113 Revision
// 6, RM-1's rule): `pub`; `pub(crate)` from the same crate; private and
// restricted ones only from the impl's module or a module inside it. A
// trait's own methods are public. A method the extractor did not record
// is not proven accessible.
func (r *ModuleResolver) methodAccessible(b, v Binding) bool {
	if identityKind(b.Identity) == "trait" {
		return true
	}
	f := r.files[v.File].Rust
	if f == nil || f.Methods == nil || r.site == nil {
		return false
	}
	m, ok := f.Methods.Methods[v.Identity]
	switch {
	case !ok:
		return false
	case m.Visibility == "pub":
		return true
	case r.site.root != v.crate.root:
		return false
	case m.Visibility == "crate":
		return true
	}
	within := v.module
	if m.Visibility == "super" {
		// `pub(super)`: the impl module's parent and the modules inside it.
		within = ""
		if i := strings.LastIndex(v.module, "."); i >= 0 {
			within = v.module[:i]
		}
	}
	return within == "" || r.siteModule == within || strings.HasPrefix(r.siteModule, within+".")
}

// traitKey is the key a trait path resolves to: its identity, or its
// external path; "" when it does not resolve to one.
func traitKey(b Binding) string {
	if b.Ambiguous || b.refused != "" {
		return ""
	}
	if b.Identity != "" {
		return b.Identity
	}
	if b.External != "" {
		return "external:" + strings.TrimSuffix(b.External+"::"+b.Name, "::")
	}
	return ""
}

// preludeTraits maps each trait of the standard library prelude to its
// module and the first edition whose prelude holds it (rustc 1.97).
var preludeTraits = map[string]struct{ module, edition string }{
	"Copy": {"marker", "2015"}, "Send": {"marker", "2015"}, "Sized": {"marker", "2015"}, "Sync": {"marker", "2015"},
	"Unpin": {"marker", "2015"}, "Drop": {"ops", "2015"}, "Fn": {"ops", "2015"}, "FnMut": {"ops", "2015"},
	"FnOnce": {"ops", "2015"}, "AsMut": {"convert", "2015"}, "AsRef": {"convert", "2015"}, "From": {"convert", "2015"},
	"Into": {"convert", "2015"}, "DoubleEndedIterator": {"iter", "2015"}, "ExactSizeIterator": {"iter", "2015"},
	"Extend": {"iter", "2015"}, "IntoIterator": {"iter", "2015"}, "Iterator": {"iter", "2015"},
	"Clone": {"clone", "2015"}, "Default": {"default", "2015"}, "Eq": {"cmp", "2015"}, "Ord": {"cmp", "2015"},
	"PartialEq": {"cmp", "2015"}, "PartialOrd": {"cmp", "2015"}, "ToOwned": {"borrow", "2015"},
	"ToString": {"string", "2015"}, "TryFrom": {"convert", "2021"}, "TryInto": {"convert", "2021"},
	"FromIterator": {"iter", "2021"}, "Future": {"future", "2024"}, "IntoFuture": {"future", "2024"},
}

// preludeTrait reports whether trait path tp, which resolved to t from
// its impl, is a trait of the standard library prelude of the call's crate
// (in scope everywhere): a bare name no scope binds, or its path under
// `std`, `core` or `alloc`.
func (r *ModuleResolver) preludeTrait(t Binding, tp string) bool {
	last := tp[strings.LastIndex(tp, ":")+1:]
	p, ok := preludeTraits[last]
	if !ok || t.External == "" || r.site == nil || r.site.pkg == nil || r.site.pkg.edition < p.edition {
		return false
	}
	full := strings.TrimSuffix(t.External+"::"+t.Name, "::")
	if full == last {
		return true
	}
	for _, root := range []string{"std", "core", "alloc"} {
		if full == root+"::"+p.module+"::"+last {
			return true
		}
	}
	return false
}

// traitInScope reports whether the trait of trait impl method v is in
// scope at the call site of unconfigured resolution (T113 Revision 6,
// review finding J6): a trait of the standard library prelude; an item or
// `use` (explicit, `as _`, glob) of the site's block scopes or module
// binding it; or the site is inside an impl of that trait. The impl's
// trait path is read on the cfg union (it names one trait); what binds it
// at the site is read without configured code (T113 Revision 7, review
// finding K1: a configured `use` can be off), and the prelude proves
// nothing in a `no_std` crate or a `no_implicit_prelude` module (K2).
func (r *ModuleResolver) traitInScope(v Binding) bool {
	f := r.files[v.File].Rust
	if f == nil || f.Methods == nil || r.siteFile == "" || r.site == nil {
		return false
	}
	tp := f.Methods.TraitPaths[v.Identity]
	if tp == "" {
		return false
	}
	unconfigured := r.unconfigured
	r.unconfigured = false
	defer func() { r.unconfigured = unconfigured }()
	// A bare prelude name that no scope binds falls through to the extern
	// prelude on the cfg union (import mode refuses it there).
	if !r.preludeless(r.site, r.siteModule) && (r.preludeTrait(r.path(v.crate, v.module, v.Scope, v.File, tp), tp) || r.preludeTrait(r.strictPath(v.crate, v.module, v.Scope, v.File, tp), tp)) {
		return true
	}
	key := r.traitPathKey(v.crate, v.module, v.Scope, v.File, tp)
	if key == "" {
		return false
	}
	last := tp[strings.LastIndex(tp, ":")+1:]
	sf := r.files[r.siteFile].Rust
	if sf == nil || r.siteScope < 0 || r.siteScope >= len(sf.Scopes) {
		return false
	}
	module := sf.Scopes[r.siteScope].Module
	for i := r.siteScope; i >= 0 && i < len(sf.Scopes); i = sf.Scopes[i].Parent {
		s := sf.Scopes[i]
		if s.Module != module {
			break
		}
		for _, it := range s.Items[last] {
			if it.Identity == key && !it.Cfg {
				return true
			}
		}
		for _, imp := range s.Imports {
			if imp.Cfg {
				// T113 Revision 7 (K1): a configured `use` can be off.
				continue
			}
			for name, target := range imp.Bindings {
				var u Binding
				if name == "*" {
					base := r.sitePath(i, strings.TrimSuffix(strings.TrimSuffix(target, "*"), "::"))
					switch {
					case base.refused != "":
					case base.IsModule:
						u = r.siteLookup(base.crate, base.module, last)
					case base.External != "":
						u = base
						u.Name = strings.TrimPrefix(base.Name+"::"+last, "::")
					}
				} else {
					if target == name || strings.HasPrefix(target, name+"::") {
						target = "::" + target
					}
					if r.siteTraitKey(i, target) == key {
						return true
					}
					continue
				}
				if traitKey(u) == key {
					return true
				}
			}
		}
		if s.Function != "" && r.implTrait(r.siteFile, s.Function) == key {
			return true
		}
		if s.Function == "" {
			break
		}
	}
	return false
}

// sitePath is path from the call site of unconfigured resolution in
// import mode, without configured code (T113 Revision 7, K1).
func (r *ModuleResolver) sitePath(scope int, text string) Binding {
	strict, unconfigured := r.strict, r.unconfigured
	r.strict, r.unconfigured = true, true
	defer func() { r.strict, r.unconfigured = strict, unconfigured }()
	return r.path(r.site, r.siteModule, scope, r.siteFile, text)
}

// siteLookup is lookup in import mode without configured code, for the
// call site of unconfigured resolution (T113 Revision 7, K1).
func (r *ModuleResolver) siteLookup(c *rustCrate, q, name string) Binding {
	strict, unconfigured := r.strict, r.unconfigured
	r.strict, r.unconfigured = true, true
	defer func() { r.strict, r.unconfigured = strict, unconfigured }()
	return r.lookup(c, q, name)
}

// siteTraitKey is traitPathKey from the call site, the path read without
// configured code (T113 Revision 7, K1).
func (r *ModuleResolver) siteTraitKey(scope int, text string) string {
	b := r.sitePath(scope, text)
	if b.External != "" && !b.Ambiguous && b.refused == "" {
		t := strings.TrimPrefix(text, "::")
		first, _, _ := strings.Cut(t, "::")
		if first == "std" || first == "core" || first == "alloc" {
			return "external:" + t
		}
	}
	return traitKey(b)
}

// implTrait is the key of the trait whose impl holds method id of file,
// "" when it is no trait impl method.
func (r *ModuleResolver) implTrait(file, id string) string {
	return r.implTraitKey(file, id)
}

// implTraitKey resolves the trait path of trait impl method id of file
// from the impl's module, on the cfg union.
func (r *ModuleResolver) implTraitKey(file, id string) string {
	f := r.files[file].Rust
	if f == nil || f.Methods == nil || f.Methods.TraitPaths[id] == "" {
		return ""
	}
	unconfigured := r.unconfigured
	r.unconfigured = false
	defer func() { r.unconfigured = unconfigured }()
	for _, node := range r.files[file].Nodes {
		if node.Identity != id {
			continue
		}
		for _, c := range r.members[file] {
			mqs := moduleNames(c.tree, file, attribute(node, "module"), contract.Span{})
			if len(mqs) == 0 {
				continue
			}
			m := r.moduleBinding(c, mqs[0])
			return r.traitPathKey(c, mqs[0], m.Scope, file, f.Methods.TraitPaths[id])
		}
	}
	return ""
}

// traitPathKey is the key of a trait path written in scope of file:
// traitKey of its resolution in import mode (an external crate's glob
// binds no name there), except that a path placed outside the scanned
// code whose first segment is `std`, `core` or `alloc` is keyed by its
// text.
// strictPath is path in import mode on the cfg union.
func (r *ModuleResolver) strictPath(c *rustCrate, q string, scope int, file, text string) Binding {
	strict, unconfigured := r.strict, r.unconfigured
	r.strict, r.unconfigured = true, false
	defer func() { r.strict, r.unconfigured = strict, unconfigured }()
	return r.path(c, q, scope, file, text)
}

func (r *ModuleResolver) traitPathKey(c *rustCrate, q string, scope int, file, text string) string {
	b := r.strictPath(c, q, scope, file, text)
	if b.External != "" && !b.Ambiguous && b.refused == "" {
		t := strings.TrimPrefix(text, "::")
		first, _, _ := strings.Cut(t, "::")
		if first == "std" || first == "core" || first == "alloc" {
			return "external:" + t
		}
	}
	return traitKey(b)
}

// blanketOther reports whether a scanned blanket trait impl of a trait
// other than key (RustMethods.Blanket) declares a method named name: rustc
// would consider it too. A blanket impl of the candidate's own trait is no
// other candidate (coherence keeps it from overlapping the type's impl).
func (r *ModuleResolver) blanketOther(name, key string) bool {
	if r.blanket == nil {
		r.blanket = map[string][][2]string{}
		for _, p := range facts.Paths(r.files) {
			f := r.files[p].Rust
			if f == nil || f.Methods == nil {
				continue
			}
			for _, id := range f.Methods.Blanket {
				_, _, q, _ := contract.ParseIdentity(id)
				q, _, _ = strings.Cut(q, "@")
				n := q[strings.LastIndex(q, ".")+1:]
				r.blanket[n] = append(r.blanket[n], [2]string{p, id})
			}
		}
	}
	for _, b := range r.blanket[name] {
		if k := r.implTraitKey(b[0], b[1]); k == "" || k != key {
			return true
		}
	}
	return false
}

// followAlternatives resolves the rest of a path in every cfg alternative
// of a module name (import resolution only). The alternatives agree when
// each reaches the same file or the same external crate: the first one's
// result stands for all. Otherwise the leaf claims nothing: a refusal on the
// way stays, anything else goes to D as cfg_module_alternatives (row RS-I1).
func (r *ModuleResolver) followAlternatives(b Binding, rest []string) Binding {
	var first Binding
	target := ""
	for i, q := range b.alternatives {
		v := r.follow(r.moduleBinding(b.crate, q), rest)
		if v.refused != "" {
			return Binding{refused: v.refused}
		}
		if v.Ambiguous || v.cycle {
			return v
		}
		t := ""
		switch {
		case v.External != "":
			t = "external:" + v.External
		case v.File != "":
			t = "file:" + v.File
		}
		if i == 0 {
			first, target = v, t
			continue
		}
		if t != target {
			return Binding{refused: unreadCfgModule}
		}
	}
	return first
}

// Resolve follows a Rust path from its lexical syntax scope to one declaration.
func (r *ModuleResolver) Resolve(file string, scope int, text string) Binding {
	f := r.files[file].Rust
	if f == nil || scope < 0 || scope >= len(f.Scopes) {
		return Binding{}
	}
	var result Binding
	for _, c := range r.members[file] {
		for _, q := range moduleNames(c.tree, file, f.Scopes[scope].Module, f.Scopes[scope].Span) {
			if r.unconfigured {
				r.site, r.siteModule = c, q
			}
			result = r.agreeOut(result, r.path(c, q, scope, file, text))
		}
	}
	return result
}

// unconfiguredCall reports whether path call call, which the cfg union
// resolves to b, resolves to the same target without configured code
// (T113 Revision 5: rows RM-E1 and RM-E2 under rows CF-1 to CF-10). A
// call refused here claims no edge and counts as an unresolved call.
func (r *ModuleResolver) unconfiguredCall(file string, call facts.Call, b Binding) bool {
	u := r.ResolveUnconfigured(file, r.ScopeAt(file, call.Span), call.Name)
	return !u.Ambiguous && u.refused == "" && u.Identity == b.Identity
}

// lexicalPath reports whether a path's first segment is looked up in the
// lexical scopes (not `crate::`, `self::`, `super::` or `::`): a block item
// may shadow it (T113 Revision 7, review finding K5).
func lexicalPath(text string) bool {
	if strings.HasPrefix(text, "::") {
		return false
	}
	first, _, _ := strings.Cut(text, "::")
	switch first {
	case "crate", "self", "super":
		return false
	}
	return true
}

// ScopeAt selects the smallest lexical block containing a source call.
func (r *ModuleResolver) ScopeAt(file string, span contract.Span) int {
	best := 0
	f := r.files[file].Rust
	if f == nil {
		return best
	}
	for i, s := range f.Scopes {
		start := s.Span.StartLine < span.StartLine || s.Span.StartLine == span.StartLine && s.Span.StartColumn <= span.StartColumn
		end := s.Span.EndLine > span.EndLine || s.Span.EndLine == span.EndLine && s.Span.EndColumn >= span.EndColumn
		if start && end && s.End-s.Start <= f.Scopes[best].End-f.Scopes[best].Start {
			best = i
		}
	}
	return best
}

// Prefix proves only literal strings or const/static &str literal initializers.
func (r *ModuleResolver) Prefix(file string, e facts.RustExpr) (string, string, bool) {
	if e.Kind == "literal" {
		return e.Name, "literal", true
	}
	if e.Kind == "path" {
		b := r.Resolve(file, e.Scope, e.Name)
		if b.Constant && !b.Ambiguous {
			return b.Value.Name, "constant", true
		}
	}
	return "", "", false
}

// LinkWithResolver gives calls and routes the same current Rust name resolution.
func LinkWithResolver(files map[string]facts.Facts, r *ModuleResolver) ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
	nodes := map[string]contract.Node{}
	var edges []contract.Edge
	diagnostics := append([]contract.Diagnostic{}, r.diagnostics...)
	methods := newMethodResolver(r)
	for _, file := range facts.Paths(files) {
		f := files[file]
		f.UnknownSites = nil
		edges = append(edges, f.Edges...)
		unread := map[string]int{}
		if f.Rust != nil {
			for form, n := range f.Rust.Unread {
				unread[form] += n
			}
		}
		for _, imp := range f.Imports {
			name := strings.TrimSuffix(imp.Module, "::*")
			scope := r.ScopeAt(file, imp.Span)
			b := r.ResolveImport(file, scope, name)
			if b.refused == "" && !b.Ambiguous && (b.File != "" || b.External != "") {
				// T113 Revision 6 (rows RS-I1 to RS-I3): a step through
				// configured code that a candidate of lower precedence
				// could replace refuses the leaf.
				if u := r.ResolveImportFallback(file, scope, name, imp.Span); u.refused != "" || u.Ambiguous || candidateTarget(u) != candidateTarget(b) {
					b = Binding{refused: unreadConfiguredFallback}
				}
			}
			switch {
			case b.refused != "":
				if b.refused == unreadEdition2015 || b.refused == unreadEditionUnknown {
					structureTag("RS-I4")
				}
				structureSite("D", siteUse, file, imp.Span)
				unread[b.refused]++
			case b.File != "" && !b.Ambiguous:
				if r.sameCrate(file, b.crate) {
					structureTag("RS-I1")
				} else {
					structureTag("RS-I2")
				}
				structureSite("", siteClaimedUse, file, imp.Span)
				edges = append(edges, facts.Edge("imports", facts.ID("file", file, file), facts.ID("file", b.File, b.File), file, imp.Span))
			case b.External != "" && !b.Ambiguous:
				structureTag("RS-I3")
				structureSite("", siteClaimedUse, file, imp.Span)
				edges = append(edges, facts.Edge("imports", facts.ID("file", file, file), facts.External(nodes, "cargo", b.External), file, imp.Span))
			default:
				structureSite("RS-I5", siteUse, file, imp.Span)
				diagnostics = append(diagnostics, contract.Diagnostic{Type: "diagnostic", File: file, Severity: "warning", Code: "unresolved_import", Message: "in-crate import " + imp.Module + " is unavailable"})
			}
		}
		diagnostics = append(diagnostics, unreadDiagnostic(file, unread)...)
		for _, d := range f.Modules {
			if d.Inline {
				structureTag("RS-M4")
				continue
			}
			row := "RS-M2"
			if d.Path != "" {
				row = "RS-M3"
			}
			// Each `mod` item resolves from its own attributes and
			// directory in every crate (and module instance) holding it;
			// an edge only when they all name one file.
			targets := map[string]bool{}
			for _, c := range r.members[file] {
				for _, t := range c.modItems[modItemKey(file, d.Span)] {
					targets[t] = true
				}
			}
			target := ""
			for t := range targets {
				target = t
			}
			switch {
			case len(targets) == 1 && target != "" && target != ambiguousModule:
				structureTag(row)
				edges = append(edges, facts.Edge("imports", facts.ID("file", file, file), facts.ID("file", target, target), file, d.Span))
			case len(targets) == 1 && target == ambiguousModule:
				// Both candidates exist (rustc E0761): the ambiguous_module
				// warning was reported while building the tree.
				structureSite(row, siteMod, file, d.Span)
			default:
				structureSite(row, siteMod, file, d.Span)
				diagnostics = append(diagnostics, contract.Diagnostic{Type: "diagnostic", File: file, Severity: "warning", Code: "unresolved_module", Message: "module " + d.Name + " is unavailable"})
			}
		}
		ext, unknown := 0, 0
		for _, call := range f.Calls {
			b := Binding{}
			if call.Name != "" && !call.Shadowed {
				b = r.Resolve(file, r.ScopeAt(file, call.Span), call.Name)
			}
			kind, _, _, _ := contract.ParseIdentity(b.Identity)
			if (kind == "function" || kind == "method") && !b.Ambiguous && r.unconfiguredCall(file, call, b) && !(lexicalPath(call.Name) && methods.blockMacro(file, call.Span)) && (existingCallRow(call) != "RM-E1" || methods.selfCall(file, call, b.Identity)) {
				methodTag(existingCallRow(call))
				edges = append(edges, facts.Edge("calls", call.Source, b.Identity, file, call.Span))
			} else if id := methods.resolve(file, call); id != "" {
				edges = append(edges, facts.Edge("calls", call.Source, id, file, call.Span))
			} else if b.External != "" && (b.External != call.Name || strings.Contains(call.Name, "::")) || (!call.Shadowed && facts.Builtin(strings.Split(call.Name, "::")[0], "std core alloc drop size_of size_of_val align_of align_of_val Some Ok Err Vec String Box Option Result")) {
				ext++
			} else {
				unknown++
				f.UnknownSites = append(f.UnknownSites, facts.Unknown(call))
			}
		}
		files[file] = f
		diagnostics = append(diagnostics, facts.Unresolved(file, ext, unknown)...)
	}
	n, edges := facts.Finish(nodes, edges)
	return n, edges, diagnostics
}
