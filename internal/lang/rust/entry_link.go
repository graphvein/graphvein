package rust

import (
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/cargotoml"
)

// The link-time reading the Rust entry pass of T104 needs from the module
// resolver (internal/extract/entry/pass_rust*.go, docs/contract/claims/
// entry-rust.md): the binary targets and the files each compiles (toolchain
// rows GRS-3..GRS-5, GRS-11), the external crate a path names, the locked
// releases of a library chain under the lockfile rules of T109 (rows
// CA-1..CA-29, GRS-26), the derive feature (DF rows) and path resolution
// without configured code (CF rows). Nothing here reads source text.

// EntryProgram is one binary target of a read package (toolchain row
// GRS-3): Name is the binary's name, File its crate root, Dir the package
// directory, Package the package name, and RequiredFeatures marks a
// `[[bin]]` that cargo builds only when listed features are on (GRS-5).
type EntryProgram struct {
	Manifest, Dir, Package, Name, File string
	RequiredFeatures                   bool
	// Unread marks a target whose `[[bin]]` entry the TOML reader does
	// not read whole (its required features are unknown).
	Unread bool
}

// EntryPrograms returns the binary targets the resolver read from the
// manifests (row RS-M1: auto-discovered and declared, as cargo 1.97
// discovers them), sorted by crate root.
func (r *ModuleResolver) EntryPrograms() []EntryProgram {
	var out []EntryProgram
	for _, root := range r.roots {
		if root.Kind != "bin" {
			continue
		}
		dir := path.Dir(root.Manifest)
		m := r.manifests[dir]
		p := EntryProgram{Manifest: root.Manifest, Dir: dir, Package: m.name, File: root.File}
		for _, t := range m.targets["bin"] {
			if t.path != "" && path.Join(dir, t.path) == root.File || t.path == "" && t.name != "" && binFile(dir, t.name, root.File) {
				p.Name = t.name
			}
		}
		if p.Name == "" {
			switch rel := strings.TrimPrefix(root.File, dir+"/"); {
			case rel == "src/main.rs":
				p.Name = m.name
			case strings.HasPrefix(rel, "src/bin/") && strings.HasSuffix(rel, "/main.rs"):
				p.Name = strings.TrimSuffix(strings.TrimPrefix(rel, "src/bin/"), "/main.rs")
			case strings.HasPrefix(rel, "src/bin/"):
				p.Name = strings.TrimSuffix(strings.TrimPrefix(rel, "src/bin/"), ".rs")
			}
		}
		p.RequiredFeatures, p.Unread = r.binRequiredFeatures(dir, p.Name)
		out = append(out, p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].File < out[j].File })
	return out
}

// binFile reports whether a declared target name locates file (cargo's
// default `src/bin/<name>.rs`, `src/bin/<name>/main.rs`, or `src/main.rs`
// for the package's own name).
func binFile(dir, name, file string) bool {
	return file == path.Join(dir, "src/bin", name+".rs") || file == path.Join(dir, "src/bin", name, "main.rs") || file == path.Join(dir, "src/main.rs")
}

// binRequiredFeatures reads the `required-features` of the `[[bin]]` of a
// name from the manifest read whole (row GRS-5).
func (r *ModuleResolver) binRequiredFeatures(dir, name string) (required, unread bool) {
	t := r.tomlManifests[dir]
	if t == nil {
		return false, true
	}
	raw, ok := t["bin"]
	if !ok {
		return false, false
	}
	list, ok := raw.([]any)
	if !ok {
		return false, true
	}
	for _, e := range list {
		bt, ok := e.(cargotoml.Table)
		if !ok {
			return false, true
		}
		if n, _ := bt["name"].(string); n != name {
			continue
		}
		if rf, has := bt["required-features"]; has {
			fl, ok := rf.([]any)
			if !ok {
				return false, true
			}
			return len(fl) > 0, false
		}
	}
	return false, false
}

// EntryCrateFiles returns the files of the crate rooted at root, each
// mapped to whether every module holding it may be configured out (a `mod`
// item, an inline module or the file itself carries `#[cfg]`/`#[cfg_attr]`
// on the way from the root: rows CF-4, CF-5, GRS-13).
func (r *ModuleResolver) EntryCrateFiles(root string) map[string]bool {
	out := map[string]bool{}
	for _, c := range r.crates {
		if c.root != root || c.orphan {
			continue
		}
		for q, m := range c.tree.modules {
			configured := r.chainCfg(c, q)
			if prior, seen := out[m.file]; seen {
				out[m.file] = prior && configured
				continue
			}
			out[m.file] = configured
		}
	}
	return out
}

// chainCfg reports whether a module or one around it carries a cfg.
func (r *ModuleResolver) chainCfg(c *rustCrate, q string) bool {
	for {
		if m, ok := c.tree.modules[q]; ok && m.cfg != "" {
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

// EntryLibraries returns the crate roots of the library crates a binary
// target links from the repository: its own package's library and, through
// `path` dependencies (rows GRS-6, GRS-27), theirs, transitively.
func (r *ModuleResolver) EntryLibraries(root string) []string {
	var pkg *cargoPackage
	for _, c := range r.crates {
		if c.root == root && !c.orphan {
			pkg = c.pkg
		}
	}
	var out []string
	seen := map[string]bool{}
	var walk func(p *cargoPackage)
	walk = func(p *cargoPackage) {
		if p == nil || seen[p.dir] {
			return
		}
		seen[p.dir] = true
		if p.lib != nil {
			out = append(out, p.lib.root)
		}
		var names []string
		for n := range p.deps {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			if d := p.deps[n]; d.Source == "path" {
				walk(r.packages[d.Dir])
			}
		}
	}
	walk(pkg)
	return out
}

// entryMethods returns the method resolver the link pass built, or a new
// one when the entry pass runs alone.
func (r *ModuleResolver) entryMethods() *methodResolver {
	if r.methods == nil {
		newMethodResolver(r)
	}
	return r.methods
}

// EntryExternal resolves a path written at span to an external crate and
// the name in it (rule 1 of docs/lang/rust-method-calls.md, "Reviewed
// macros"): a path import resolution reads, without configured code, as a
// dependency's item, or a bare name every `use` of the enclosing scopes
// binding it imports from one crate. A crate of the repository named like
// the library is not external (rows GRS-29, GRS-30).
func (r *ModuleResolver) EntryExternal(file string, span contract.Span, p string) (crate, name string, ok bool) {
	crate, name, _, ok = r.entryMethods().externalPath(file, span, p)
	return crate, name, ok
}

// EntryOwnDependency reports whether path p, written at span, names an
// external crate through the dependency table of the package of every
// crate holding file (T113 Revision 2): a library proof holds only for the
// package's own dependency.
func (r *ModuleResolver) EntryOwnDependency(file string, span contract.Span, p string) bool {
	b := r.ResolveImportUnconfigured(file, r.ScopeAt(file, span), p)
	return b.External != "" && r.entryMethods().ownDependency(file, b)
}

// EntryFeature reports whether the package of every crate holding file
// that may be a program's (a binary target or a library; a build script
// is no program and its crate is left out) enables one of features of the
// chain's first crate in every build (rows DF-4..DF-6: clap's `derive`;
// row DF-7 refuses the build script's own crate, which runs at build
// time and serves no command).
func (r *ModuleResolver) EntryFeature(file string, chain []string, features []string) bool {
	return r.entryMethods().featureOnCrates(file, chain, features, true)
}

// EntryFeatureDefault reports row DF-10 where EntryFeature fails: the
// package of every crate holding file that may be a program's enables one
// of features of the chain's first crate in every build or through its
// own `default` feature, and at least one only through `default`. The
// derive then resolves to the crate in every build run with the default
// features, under EA-7 (a build with `--no-default-features` is not read).
func (r *ModuleResolver) EntryFeatureDefault(file string, chain []string, features []string) bool {
	return r.entryMethods().featureDefaultCrates(file, chain, features)
}

// EntryLocked returns the release cargo locks for each crate of chain (the
// package's own dependency, then the crates it depends on, by lock name
// with `_` for `-`) for every crate holding file, under the lockfile rules
// of T109 (rows CA-1..CA-29: the workspace's lockfile, every requirement
// met, crates.io sources, nothing patched or replaced, the checked closure
// clean). ok is false when a crate holding file gives another answer or a
// rule refuses.
func (r *ModuleResolver) EntryLocked(file string, chain []string) (versions []string, ok bool) {
	crates := r.members[file]
	if len(crates) == 0 {
		return nil, false
	}
	m := r.entryMethods()
	for _, c := range crates {
		if c.pkg == nil || c.pkg.raw.name == "" {
			return nil, false
		}
		lock, root, patched, found := m.cargoLock(c.pkg.dir, chain)
		if !found {
			return nil, false
		}
		var cur *cargotoml.LockedPackage
		for i := range lock {
			if lock[i].Source == "" && lock[i].Name == c.pkg.raw.name {
				if cur != nil {
					return nil, false
				}
				cur = &lock[i]
			}
		}
		var entries []*cargotoml.LockedPackage
		var got []string
		for i, name := range chain {
			if cur == nil {
				return nil, false
			}
			if cur = lockDep(lock, *cur, name); cur == nil || !cratesIO(cur.Source) || cur.Replace != "" {
				return nil, false
			}
			if i == 0 && !m.requirementsMet(c.pkg.dir, root, name, cur.Version) {
				return nil, false
			}
			entries = append(entries, cur)
			got = append(got, cur.Version)
		}
		closure, closed := lockClosure(lock, entries)
		if !closed || !closureClean(closure, patched) {
			return nil, false
		}
		if versions != nil && !slices.Equal(versions, got) {
			return nil, false
		}
		versions = got
	}
	return versions, true
}

// EntryResolve resolves a path written at span without configured code
// (CF rows) to one scanned declaration: its node identity and file. An
// external crate, a module, an ambiguous or refused path gives ok false.
func (r *ModuleResolver) EntryResolve(file string, span contract.Span, text string) (identity, declFile string, ok bool) {
	b := r.ResolveUnconfigured(file, r.ScopeAt(file, span), text)
	if b.Ambiguous || b.refused != "" || b.External != "" || b.IsModule || b.Identity == "" {
		return "", "", false
	}
	return b.Identity, b.File, true
}

// EntryScanned reports whether a name or path written at span resolves to
// a declaration of the repository (a scanned item or module, also
// through configured code): a prelude or std name it shadows is not the
// library's or the runtime's (grammar rows RSG-117, RSG-203; REVERS3 A4
// s1).
func (r *ModuleResolver) EntryScanned(file string, span contract.Span, text string) bool {
	b := r.Resolve(file, r.ScopeAt(file, span), text)
	return b.Identity != "" || b.IsModule && b.File != "" || b.Ambiguous
}

// EntryStd returns the std path a path written at span names ("env::args"
// for `std::env::args`, `::std::env::args` or `env::args` with `env`
// imported from std), or "" when its first segment is not std's (a module
// of the repository named `std` or `env`, a configured import).
func (r *ModuleResolver) EntryStd(file string, span contract.Span, text string) string {
	text = strings.TrimPrefix(text, "::")
	first, rest, ok := strings.Cut(text, "::")
	if !ok {
		return ""
	}
	if first == "std" {
		if r.EntryScanned(file, span, "std") {
			return ""
		}
		return rest
	}
	b := r.ResolveImportUnconfigured(file, r.ScopeAt(file, span), first)
	if b.refused != "" || b.Ambiguous || b.External != "std" || b.Name == "" || r.EntryScanned(file, span, first) {
		return ""
	}
	return b.Name + "::" + rest
}

// EntryKey returns what the resolver read beyond its facts and sources,
// for the entry pass cache (ADR 0006 Revision 1): the directories whose
// cargo configurations change what the lockfile rules read (WithCargoConfig,
// read from disk), the environment names they set, and whether the
// indexed root is a repository root.
func (r *ModuleResolver) EntryKey() string {
	var b strings.Builder
	dirs := make([]string, 0, len(r.cargoConfigs)+len(r.cargoEnv))
	for d := range r.cargoConfigs {
		dirs = append(dirs, "config "+d)
	}
	for d, env := range r.cargoEnv {
		e := append([]string(nil), env...)
		sort.Strings(e)
		dirs = append(dirs, "env "+d+" "+strings.Join(e, ","))
	}
	sort.Strings(dirs)
	for _, d := range dirs {
		b.WriteString(d)
		b.WriteByte(0)
	}
	if r.repositoryRoot {
		b.WriteString("repository root")
	}
	return b.String()
}
