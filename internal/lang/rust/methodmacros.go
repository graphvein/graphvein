package rust

import (
	"path"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/cargotoml"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// Reviewed external macros and listed derives (T109 Revision 1, section
// "Macros and attributes" of docs/lang/rust-method-calls.md; kept 1:1 with
// its table by TestRustReviewedMacrosContract).

// reviewedCrate is one row of the reviewed external macro table: the
// versions whose definitions were read and the macros found to put no item
// in the caller's block and no caller identifier in a binding position.
type reviewedCrate struct {
	versions []string
	macros   []string
}

// reviewedMacros are the reviewed external macros by crate.
var reviewedMacros = map[string]reviewedCrate{
	"log":        {[]string{"0.4.34", "0.4.35"}, []string{"log", "error", "warn", "info", "debug", "trace", "log_enabled"}},
	"tracing":    {[]string{"0.1.44"}, []string{"event", "error", "warn", "info", "debug", "trace"}},
	"serde_json": {[]string{"1.0.154"}, []string{"json"}},
	"anyhow":     {[]string{"1.0.104"}, []string{"anyhow", "bail"}},
	"insta":      {[]string{"1.49.0"}, []string{"assert_snapshot", "assert_debug_snapshot", "assert_compact_debug_snapshot", "assert_json_snapshot", "assert_display_snapshot"}},
	"claims":     {[]string{"0.8.0"}, []string{"assert_ok", "assert_err", "assert_some", "assert_none", "assert_some_eq", "assert_ok_eq", "assert_gt"}},
}

func (c reviewedCrate) has(macro string) bool {
	for _, m := range c.macros {
		if m == macro {
			return true
		}
	}
	return false
}

// listedDerive is one row of the listed derive table (T109 Revision 1,
// T113; section "Macros and attributes" of docs/lang/rust-method-calls.md,
// kept 1:1 by TestRustListedDerivesContract): the crates a derive path may
// resolve to, the defining proc-macro crate whose locked versions were
// read, the derives with their helper attributes, and the method names of
// the traits the derives implement. The source read shows that each derive
// emits trait impls for its type only (no inherent method with a self
// parameter, no other item in the type's module), so it is a standard
// derive for RM-2 with those method names refused, and its helper
// attributes are no macros on an item that carries it.
type listedDerive struct {
	crates   []string
	versions []string
	derives  map[string][]string
	methods  []string
	// reexports are the row's crates other than the defining one (T113
	// Revision 1, section "Derive feature rows"): the versions whose
	// re-export of the derives was read and the features that enable it.
	reexports map[string]reexport
}

// reexport is a crate that re-exports a listed derive behind a feature
// (`#[cfg(feature = ..)] pub use ..`): the versions read (row DF-3) and the
// features of its own that enable the re-export (row DF-4).
type reexport struct {
	versions []string
	features []string
}

// listedDerives are the listed derives by defining crate.
var listedDerives = map[string]listedDerive{
	// serde_derive 1.0.229: one `const _: () = { .. };` holding the trait
	// impl (and, with `#[serde(remote = ..)]`, inherent associated
	// functions without a self parameter).
	"serde_derive": {
		crates:   []string{"serde", "serde_derive"},
		versions: []string{"1.0.229"},
		derives:  map[string][]string{"Serialize": {"serde"}, "Deserialize": {"serde"}},
		methods:  []string{"serialize", "deserialize", "deserialize_in_place"},
		// serde 1.0.229: `#[cfg(feature = "serde_derive")] pub use
		// serde_derive::{Deserialize, Serialize};`, the optional
		// dependency's implicit feature, which `derive = ["serde_derive"]`
		// enables.
		reexports: map[string]reexport{"serde": {[]string{"1.0.229"}, []string{"derive", "serde_derive"}}},
	},
	// clap_derive 4.5.28, 4.6.4, 4.6.7, 4.6.9 (T113): impls of clap's
	// `Parser`, `CommandFactory`, `FromArgMatches`, `Args`, `Subcommand`
	// and `ValueEnum` at module level; helper expressions end up in the
	// impls' method bodies. The method names are those of the traits in
	// clap_builder 4.5.27, 4.6.2 and 4.6.7.
	"clap_derive": {
		crates:   []string{"clap", "clap_derive"},
		versions: []string{"4.5.28", "4.6.4", "4.6.7", "4.6.9"},
		derives: map[string][]string{
			"Parser":     {"clap", "structopt", "command", "arg", "group"},
			"Args":       {"clap", "command", "arg", "group"},
			"Subcommand": {"clap", "command", "arg", "group"},
			"ValueEnum":  {"clap", "value"},
		},
		methods: []string{"parse", "try_parse", "parse_from", "try_parse_from", "update_from", "try_update_from",
			"command", "command_for_update", "from_arg_matches", "from_arg_matches_mut", "update_from_arg_matches",
			"update_from_arg_matches_mut", "group_id", "augment_args", "augment_args_for_update", "augment_subcommands",
			"augment_subcommands_for_update", "has_subcommand", "value_variants", "from_str", "to_possible_value"},
		// clap 4.5.28 to 4.5.31, 4.6.4 to 4.6.7, 4.6.9 and 4.6.10 (every
		// version pinning a clap_derive version read): `#[cfg(feature =
		// "derive")] pub use clap_derive::{self, Args, Parser, Subcommand,
		// ValueEnum};`. The re-export is gated on the `derive` feature
		// alone (T113 Revision 2): `unstable-markdown` enables clap_derive
		// without it, and `unstable-doc`, which enables `derive`, is not
		// read (an under-claim).
		reexports: map[string]reexport{"clap": {[]string{"4.5.28", "4.5.29", "4.5.30", "4.5.31", "4.6.4", "4.6.5", "4.6.6", "4.6.7", "4.6.9", "4.6.10"}, []string{"derive"}}},
	},
}

// enclosingImports returns the `use` declarations of the scopes enclosing
// a position, within its module (T109 Revision 3: a block's `use` counts
// only inside its block; an inline module has its own).
func (m *methodResolver) enclosingImports(file string, span contract.Span) []facts.Import {
	f := m.r.files[file].Rust
	if f == nil {
		return nil
	}
	scope := m.r.ScopeAt(file, span)
	if scope < 0 || scope >= len(f.Scopes) {
		return nil
	}
	var out []facts.Import
	for i := scope; i >= 0 && i < len(f.Scopes); i = f.Scopes[i].Parent {
		if f.Scopes[i].Module != f.Scopes[scope].Module {
			break
		}
		out = append(out, f.Scopes[i].Imports...)
		if f.Scopes[i].Parent == i {
			break
		}
	}
	return out
}

func globImport(imp facts.Import) bool {
	return strings.HasSuffix(imp.Module, "*")
}

func globBase(imp facts.Import) string {
	return strings.TrimSuffix(strings.TrimSuffix(imp.Module, "*"), "::")
}

// externalPath resolves a macro or derive path to an external crate and
// the name in it (rule 1 of the section): a path whose first segment
// import resolution reads as a dependency, or a bare name every `use` of
// the enclosing scopes binding it imports from one crate. found reports
// whether such a `use` binds a bare name.
func (m *methodResolver) externalPath(file string, span contract.Span, p string) (crate, name string, found, ok bool) {
	bare := strings.TrimPrefix(p, "::")
	if strings.Contains(bare, "::") {
		b := m.r.ResolveImportUnconfigured(file, m.r.ScopeAt(file, span), p)
		if b.refused != "" || b.Ambiguous || b.External == "" || strings.Contains(b.Name, "::") || b.Name == "" {
			return "", "", true, false
		}
		return b.External, b.Name, true, true
	}
	for _, imp := range m.enclosingImports(file, span) {
		target, has := imp.Bindings[bare]
		if !has {
			continue
		}
		if imp.Cfg {
			// T113 Revision 4 (row CF-1): the `use` may be configured out.
			configuredTag("CF-1")
			return "", "", true, false
		}
		b := m.r.ResolveImportUnconfigured(file, m.r.ScopeAt(file, imp.Span), target)
		if b.refused != "" || b.Ambiguous || b.External == "" || b.Name != bare || found && b.External != crate {
			return "", "", true, false
		}
		crate, name, found = b.External, bare, true
	}
	return crate, name, found, found
}

// cratesIO reports whether a lockfile source is the crates.io registry.
func cratesIO(source string) bool {
	return source == "registry+https://github.com/rust-lang/crates.io-index" || source == "sparse+https://index.crates.io/"
}

func lockName(n string) string { return strings.ReplaceAll(n, "-", "_") }

// cargoLock returns the lockfile cargo uses for a package directory (T109
// Revision 3): the one next to the nearest manifest at or above it with a
// `[workspace]` table that does not exclude it, else the package's own; an
// exclude value this reader does not read gives none.
func (m *methodResolver) cargoLock(dir string, chain []string) ([]cargotoml.LockedPackage, string, map[string]bool, bool) {
	if own, ok := m.r.manifests[dir]; !ok || own.packageWorkspace {
		// T109 Revision 4: an explicit package.workspace key is not read.
		return nil, "", nil, false
	}
	if p, ok := m.r.tomlManifests[dir]["package"].(cargotoml.Table); !ok || p["workspace"] != nil {
		// T109 Revision 7 (row CA-28): read whole, the same.
		return nil, "", nil, false
	}
	// T109 Revisions 5 to 7: from the package up to the indexed root, a
	// cargo configuration that changes what cargo compiles, `[env]` for a
	// chain with a build script (row CA-9), and a manifest the TOML
	// reader does not read whole (row CA-28) or that replaces a crate
	// (row CA-11) refuse; the names it patches are returned for the
	// checked closure (rows CA-10, CA-29).
	patched := map[string]bool{}
	for d := dir; ; d = path.Dir(d) {
		if m.r.cargoConfigs[d] || len(m.r.cargoEnv[d]) > 0 && envRefuses(m.r.cargoEnv[d], chain) {
			return nil, "", nil, false
		}
		if t, present := m.r.tomlManifests[d]; present && !m.manifestClean(d, t, patched) {
			return nil, "", nil, false
		}
		if d == "." || d == "" || d == "/" {
			break
		}
	}
	root := dir
	found := false
	for d := dir; ; d = path.Dir(d) {
		if m.r.unreadManifests[d] {
			// T109 Revision 4: an unread manifest on the way may be the
			// workspace root.
			return nil, "", nil, false
		}
		if mf, ok := m.r.manifests[d]; ok && mf.workspace {
			if mf.workspaceExcludeUnread {
				return nil, "", nil, false
			}
			// T109 Revision 7 (row CA-28): the exclude paths read whole.
			ws, _ := m.r.tomlManifests[d]["workspace"].(cargotoml.Table)
			var exclude []string
			if raw, has := ws["exclude"]; has {
				list, ok := raw.([]any)
				if !ok {
					return nil, "", nil, false
				}
				for _, e := range list {
					es, ok := e.(string)
					if !ok {
						return nil, "", nil, false
					}
					exclude = append(exclude, es)
				}
			}
			for _, e := range append(exclude, mf.workspaceExclude...) {
				x := path.Clean(path.Join(d, e))
				if dir == x || strings.HasPrefix(dir, x+"/") {
					// T109 Revision 4: cargo continues to an outer root,
					// and a members entry overrides exclude; not modelled.
					return nil, "", nil, false
				}
			}
			root, found = d, true
			break
		}
		if d == "." || d == "" || d == "/" {
			break
		}
	}
	if !found && !m.r.repositoryRoot {
		// T109 Revision 5: a manifest above the indexed folder may own the
		// package.
		return nil, "", nil, false
	}
	lock, ok := m.r.locks[root]
	return lock, root, patched, ok && lock != nil
}

// lockDep returns the locked package that a locked package's dependency
// entry named name points to: by name, and by version and source when the
// entry gives them; nil unless exactly one matches.
func lockDep(lock []cargotoml.LockedPackage, from cargotoml.LockedPackage, name string) *cargotoml.LockedPackage {
	var found *cargotoml.LockedPackage
	entries := 0
	for _, e := range from.DependencyEntries {
		fields := strings.Fields(e)
		if len(fields) == 0 || lockName(fields[0]) != name {
			continue
		}
		entries++
		var match *cargotoml.LockedPackage
		n := 0
		for i := range lock {
			p := &lock[i]
			if lockName(p.Name) != name || len(fields) > 1 && p.Version != fields[1] {
				continue
			}
			if len(fields) > 2 && "("+p.Source+")" != strings.Join(fields[2:], " ") {
				continue
			}
			match, n = p, n+1
		}
		if n != 1 {
			return nil
		}
		found = match
	}
	if entries != 1 {
		return nil
	}
	return found
}

// versionsRead reports whether, for every crate holding file, the chain of
// locked packages from the package's own lock entry through the names of
// chain (the dependency, then the crate defining its macros) ends at a
// crates.io package of a version read (rule 3, T109 Revision 3), and the
// chain's checked closure, its whole locked dependency closure, is clean
// (T109 Revision 9, row CA-29).
func (m *methodResolver) versionsRead(file string, chain []string, read []string) bool {
	return m.chainVersionsRead(file, chain, map[string][]string{chain[len(chain)-1]: read})
}

// chainVersionsRead is versionsRead with the versions read given per crate
// of the chain (T113 Revision 1, row DF-3: a re-exporting crate's version
// too); a crate the map does not name is not checked.
func (m *methodResolver) chainVersionsRead(file string, chain []string, reads map[string][]string) bool {
	crates := m.r.members[file]
	if len(crates) == 0 {
		return false
	}
	for _, c := range crates {
		if c.pkg == nil || c.pkg.raw.name == "" {
			return false
		}
		lock, root, patched, ok := m.cargoLock(c.pkg.dir, chain)
		if !ok {
			return false
		}
		var cur *cargotoml.LockedPackage
		for i := range lock {
			if lock[i].Source == "" && lock[i].Name == c.pkg.raw.name {
				if cur != nil {
					return false
				}
				cur = &lock[i]
			}
		}
		var entries []*cargotoml.LockedPackage
		for i, name := range chain {
			if cur == nil {
				return false
			}
			// T109 Revision 6: a lock entry with `replace =` (row CA-12).
			if cur = lockDep(lock, *cur, name); cur == nil || !cratesIO(cur.Source) || cur.Replace != "" {
				return false
			}
			if i == 0 && !m.requirementsMet(c.pkg.dir, root, name, cur.Version) {
				return false
			}
			if read, checked := reads[name]; checked && !slices.Contains(read, cur.Version) {
				return false
			}
			entries = append(entries, cur)
		}
		// T109 Revision 9 (row CA-29): every package the chain's lock
		// entries reach (a proc macro's proc-macro2, quote and syn decide
		// what it emits) is a crates.io package nothing patches.
		closure, ok := lockClosure(lock, entries)
		if !ok || !closureClean(closure, patched) {
			return false
		}
	}
	return true
}

// requirementsMet reports whether every version requirement the package's
// manifest writes for the dependency on crate, in every dependency table
// (normal, dev, build, and their `[target.<cfg>]` forms; `workspace = true`
// read from the workspace root's `[workspace.dependencies]`), is read and
// met by the locked version (T109 Revisions 6 and 7, row CA-7: cargo
// unifies them, and ignores a lock entry one does not meet).
func (m *methodResolver) requirementsMet(dir, root, crate, version string) bool {
	pkg := m.r.tomlManifests[dir]
	if pkg == nil {
		return false
	}
	var tables []cargotoml.Table
	add := func(t cargotoml.Table) {
		for _, k := range []string{"dependencies", "dev-dependencies", "dev_dependencies", "build-dependencies", "build_dependencies"} {
			if v, ok := t[k]; ok {
				d, ok := v.(cargotoml.Table)
				if !ok {
					tables = append(tables, nil)
					continue
				}
				tables = append(tables, d)
			}
		}
	}
	add(pkg)
	if targets, ok := pkg["target"]; ok {
		tt, ok := targets.(cargotoml.Table)
		if !ok {
			return false
		}
		for _, v := range tt {
			t, ok := v.(cargotoml.Table)
			if !ok {
				return false
			}
			add(t)
		}
	}
	var wsDeps cargotoml.Table
	if ws, ok := m.r.tomlManifests[root]["workspace"].(cargotoml.Table); ok {
		wsDeps, _ = ws["dependencies"].(cargotoml.Table)
	}
	found := false
	for _, t := range tables {
		if t == nil {
			return false
		}
		for key, v := range t {
			req, name, ok := dependencyRequirement(key, v, wsDeps)
			if !ok {
				if lockName(name) == crate || name == "" {
					return false
				}
				continue
			}
			if lockName(name) != crate {
				continue
			}
			if match, read := reqMatches(req, version); !read || !match {
				return false
			}
			found = true
		}
	}
	return found
}

// crateMacroRules reports whether a file of a crate holding file defines a
// `macro_rules!` named name (rule 2).
func (m *methodResolver) crateMacroRules(file, name string) bool {
	for _, c := range m.r.members[file] {
		if m.macroRules[c.root][name] {
			return true
		}
	}
	return false
}

// exemptMacro reports whether a macro invocation is a reviewed external
// macro (T109 Revision 1).
func (m *methodResolver) exemptMacro(file string, mc facts.RustMacro) bool {
	crate, name, found, ok := m.externalPath(file, mc.Span, mc.Path)
	if !found {
		crate, name, ok = m.macroUse(file, mc.Path, mc.Span)
	}
	if !ok {
		return false
	}
	rc, listed := reviewedMacros[crate]
	if !listed || !rc.has(name) || m.crateMacroRules(file, name) {
		return false
	}
	return m.versionsRead(file, []string{crate}, rc.versions)
}

// tableExports are the macro names each table crate exports at the
// versions read (every `#[macro_export]` macro and macro re-export; T109
// Revision 3): another `#[macro_use]` crate of the table that lacks a name
// cannot shadow it.
var tableExports = map[string][]string{
	"log": {"__log", "__log_enabled", "__log_key", "__log_logger", "__log_value", "__log_value_error", "__log_value_serde", "__log_value_sval",
		"as_debug", "as_display", "as_error", "as_serde", "as_sval", "debug", "error", "info", "log", "log_enabled", "trace", "warn"},
	"tracing": {"__tracing_log", "__tracing_stringify", "callsite", "callsite2", "debug", "debug_span", "enabled", "error", "error_span", "event",
		"event_enabled", "fieldset", "if_log_enabled", "info", "info_span", "level_enabled", "level_to_log", "record_all", "span", "span_enabled",
		"trace", "trace_span", "valueset", "valueset_all", "warn", "warn_span", "instrument"},
	"serde_json": {"json", "json_expect_expr_comma", "json_internal", "json_internal_vec", "json_unexpected"},
	"anyhow":     {"__anyhow", "__fallback_ensure", "__fancy_ensure", "__parse_ensure", "anyhow", "bail", "ensure", "format_err"},
	"insta": {"_assert_serialized_snapshot", "_assert_snapshot_base", "_function_name", "_get_workspace_root", "_prepare_snapshot_for_redaction",
		"allow_duplicates", "assert_binary_snapshot", "assert_compact_debug_snapshot", "assert_compact_json_snapshot", "assert_csv_snapshot",
		"assert_debug_snapshot", "assert_display_snapshot", "assert_json_snapshot", "assert_ron_snapshot", "assert_snapshot", "assert_toml_snapshot",
		"assert_yaml_snapshot", "elog", "glob", "with_settings"},
	"claims": {"assert_err", "assert_err_eq", "assert_ge", "assert_gt", "assert_le", "assert_lt", "assert_matches", "assert_none", "assert_ok",
		"assert_ok_eq", "assert_pending", "assert_ready", "assert_ready_eq", "assert_ready_err", "assert_ready_ok", "assert_some", "assert_some_eq",
		"debug_assert_err", "debug_assert_err_eq", "debug_assert_ge", "debug_assert_gt", "debug_assert_le", "debug_assert_lt", "debug_assert_matches",
		"debug_assert_none", "debug_assert_ok", "debug_assert_ok_eq", "debug_assert_pending", "debug_assert_ready", "debug_assert_ready_eq",
		"debug_assert_ready_err", "debug_assert_ready_ok", "debug_assert_some", "debug_assert_some_eq"},
}

func exports(crate, name string) bool {
	for _, n := range tableExports[crate] {
		if n == name {
			return true
		}
	}
	return false
}

// macroUseCrates returns the packages the `#[macro_use] extern crate`
// items of a crate root name (import resolution: a renamed dependency
// names its package); ok is false when one does not resolve.
func (m *methodResolver) macroUseCrates(root string) ([]string, bool) {
	f := m.r.files[root].Rust
	if f == nil || f.Methods == nil {
		return nil, true
	}
	var out []string
	for _, x := range f.Methods.MacroUse {
		b := m.r.ResolveImport(root, 0, x)
		switch {
		case b.refused != "" || b.Ambiguous:
			return nil, false
		case b.External != "" && b.Name == "":
			out = append(out, b.External)
		default:
			// A scanned crate: it exports what the scan cannot list.
			out = append(out, "\x00scanned")
		}
	}
	return out, true
}

// macroUse resolves a bare macro name through `#[macro_use] extern crate`
// items of the crate roots (rule 1): exactly one table crate exporting the
// name, every other `#[macro_use]` crate the standard library or a table
// crate whose read exports lack it (T109 Revision 3), and no glob import of
// the enclosing scopes other than of the standard library or of a table
// crate at a version read.
func (m *methodResolver) macroUse(file, p string, span contract.Span) (string, string, bool) {
	if strings.Contains(p, "::") {
		return "", "", false
	}
	crate := ""
	for _, c := range m.r.members[file] {
		if f := m.r.files[c.root].Rust; f != nil && f.Methods != nil && len(f.Methods.MacroUseCfg) > 0 {
			// T113 Revision 4 (row CF-9): a `#[macro_use] extern crate`
			// that may be configured out.
			configuredTag("CF-9")
			return "", "", false
		}
		list, ok := m.macroUseCrates(c.root)
		if !ok {
			return "", "", false
		}
		found := ""
		for _, x := range list {
			rc, table := reviewedMacros[x]
			switch {
			case stdCrate(x):
			case table && rc.has(p):
				if found != "" && found != x {
					return "", "", false
				}
				found = x
			case table && !exports(x, p):
			default:
				return "", "", false
			}
		}
		if found == "" || crate != "" && crate != found {
			return "", "", false
		}
		crate = found
	}
	if crate == "" {
		return "", "", false
	}
	for _, imp := range m.enclosingImports(file, span) {
		if !globImport(imp) {
			continue
		}
		b := m.r.ResolveImport(file, m.r.ScopeAt(file, imp.Span), globBase(imp))
		if b.refused != "" || b.Ambiguous || b.External == "" {
			return "", "", false
		}
		head := strings.Split(b.External, "::")[0]
		if stdCrate(head) {
			continue
		}
		rc, table := reviewedMacros[head]
		if !table || !m.versionsRead(file, []string{head}, rc.versions) {
			return "", "", false
		}
	}
	return crate, p, true
}

// builtinShadowable are the names that a `use` or a `#[macro_use]` crate
// can shadow: the standard library's `test` attribute and derives.
func builtinShadowable(name string) bool {
	return name == "test" || name == "derive" || stdDerives[name]
}

// toolFree reports whether a tool attribute prefix (`rustfmt`, `clippy`)
// names nothing at a position (T109 Revision 4): no item, module, import,
// glob-supplied name or extern crate of that name, so the attribute is the
// tool's.
func (m *methodResolver) toolFree(file string, span contract.Span, prefix string) bool {
	scope := m.r.ScopeAt(file, span)
	// Import resolution reads first segments as items, modules, imports
	// and declared dependencies only; an undeclared crate is nothing.
	if b := m.r.ResolveImport(file, scope, prefix); bindingKey(b) != "" || b.Ambiguous || b.declared || b.refused != "" && b.refused != unreadUndeclaredCrate {
		return false
	}
	for _, imp := range m.enclosingImports(file, span) {
		if _, ok := imp.Bindings[prefix]; ok {
			return false
		}
		if globImport(imp) {
			b := m.r.ResolveImport(file, m.r.ScopeAt(file, imp.Span), globBase(imp))
			switch {
			case b.External != "" && stdCrate(b.External):
			case b.IsModule && b.crate != nil:
				if v := m.r.lookup(b.crate, b.module, prefix); bindingKey(v) != "" || v.declared {
					return false
				}
			default:
				return false
			}
		}
	}
	return true
}

// builtinShadowed reports whether a built-in attribute or derive name may
// name another macro at a position (T109 Revision 3): a `use` of an
// enclosing scope binds it, a glob import of such a scope may supply it
// (a scanned module that binds it, any crate outside the standard
// library), or a `#[macro_use]` crate of the crate root other than the
// standard library or a table crate lacking it may export it.
func (m *methodResolver) builtinShadowed(file string, span contract.Span, name string) bool {
	for _, imp := range m.enclosingImports(file, span) {
		if _, ok := imp.Bindings[name]; ok {
			return true
		}
		if !globImport(imp) {
			continue
		}
		b := m.r.ResolveImport(file, m.r.ScopeAt(file, imp.Span), globBase(imp))
		switch {
		case b.refused != "" || b.Ambiguous:
			return true
		case b.External != "":
			if !stdCrate(b.External) {
				return true
			}
		case b.IsModule && b.crate != nil:
			if v := m.r.lookup(b.crate, b.module, name); bindingKey(v) != "" || v.declared {
				return true
			}
		default:
			return true
		}
	}
	for _, c := range m.r.members[file] {
		list, ok := m.macroUseCrates(c.root)
		if !ok {
			return true
		}
		for _, x := range list {
			if _, table := reviewedMacros[x]; !stdCrate(x) && (!table || exports(x, name)) {
				return true
			}
		}
	}
	return false
}

// listedDerive resolves a derive path to a listed derive (rule 1 for the
// path, rule 3 for the defining crate's locked versions): its row and its
// name in the defining crate. Through a crate that re-exports the derive
// behind a feature (T113 Revisions 1 and 2, section "Derive feature
// rows"), that crate's locked version must be one read (row DF-3); a path
// naming the crate directly (row DF-2) needs no more, and every other form
// (a bare name, a `self::`, `super::`, `crate::` or module-relative path, a
// path through a local re-export) needs the resolution to end at the crate
// as a dependency of the file's own package and the feature proven on
// (rows DF-4 to DF-9, DF-D): without the feature the `use` binds the trait
// alone, and the derive name is looked up elsewhere. A path or name
// through the defining crate (row DF-1) needs no proof.
func (m *methodResolver) listedDerive(file string, span contract.Span, p string) (listedDerive, string, bool) {
	crate, name, direct, own, ok := m.derivePath(file, span, p)
	if !ok {
		return listedDerive{}, "", false
	}
	for lock, row := range listedDerives {
		if _, derive := row.derives[name]; !derive || !slices.Contains(row.crates, crate) {
			continue
		}
		if crate == lock {
			if !m.versionsRead(file, []string{lock}, row.versions) {
				return listedDerive{}, "", false
			}
			return row, name, true
		}
		re, known := row.reexports[crate]
		chain := []string{crate, lock}
		if !known || !m.chainVersionsRead(file, chain, map[string][]string{crate: re.versions, lock: row.versions}) {
			return listedDerive{}, "", false
		}
		if !direct && (!own || !m.featureOn(file, chain, re.features)) {
			return listedDerive{}, "", false
		}
		return row, name, true
	}
	return listedDerive{}, "", false
}

// derivePath resolves a derive path as externalPath does (rule 1) and
// classifies it (T113 Revision 2, rows DF-2 and DF-4): direct reports a
// path of two segments whose first is the crate's extern name, unshadowed
// (`clap::Parser`, `::serde::Serialize`: import resolution reads that
// segment alone as the crate's root, from the file's own package), so the
// derive is looked up in the crate's root; own reports that every
// resolution ends at the crate as a dependency of the package of every
// crate holding the file (not through another package's re-export, which
// may name another version built with other features).
func (m *methodResolver) derivePath(file string, span contract.Span, p string) (crate, name string, direct, own, ok bool) {
	scope := m.r.ScopeAt(file, span)
	absolute := strings.HasPrefix(p, "::")
	segs := strings.Split(strings.TrimPrefix(p, "::"), "::")
	if len(segs) > 1 {
		// T113 Revision 4: no step reads configured code.
		b := m.r.ResolveImportUnconfigured(file, scope, p)
		if b.refused != "" || b.Ambiguous || b.External == "" || strings.Contains(b.Name, "::") || b.Name == "" {
			return "", "", false, false, false
		}
		crate, name, own = b.External, b.Name, m.ownDependency(file, b)
		if len(segs) == 2 && own && segs[0] != "self" && segs[0] != "super" && segs[0] != "crate" {
			first := segs[0]
			if absolute {
				first = "::" + first
			}
			f := m.r.ResolveImportUnconfigured(file, scope, first)
			direct = f.refused == "" && !f.Ambiguous && f.External == crate && f.Name == "" && m.ownDependency(file, f)
		}
		return crate, name, direct, own, true
	}
	found := false
	own = true
	for _, imp := range m.enclosingImports(file, span) {
		target, has := imp.Bindings[segs[0]]
		if !has {
			continue
		}
		if imp.Cfg {
			// T113 Revision 4 (row CF-1): the `use` may be configured out.
			configuredTag("CF-1")
			return "", "", false, false, false
		}
		b := m.r.ResolveImportUnconfigured(file, m.r.ScopeAt(file, imp.Span), target)
		if b.refused != "" || b.Ambiguous || b.External == "" || b.Name != segs[0] || found && b.External != crate {
			return "", "", false, false, false
		}
		crate, name, found = b.External, segs[0], true
		own = own && m.ownDependency(file, b)
	}
	return crate, name, false, own, found
}

// ownDependency reports whether import resolution named an external crate
// through the dependency table of the package of every crate holding file
// (T113 Revision 2).
func (m *methodResolver) ownDependency(file string, b Binding) bool {
	crates := m.r.members[file]
	for _, c := range crates {
		if c.pkg == nil || b.depPkg == "" || c.pkg.dir != b.depPkg {
			return false
		}
	}
	return len(crates) > 0
}

// featureOn reports whether, for every crate holding file, the package's
// own manifest enables one of features of the chain's first crate in every
// build (T113 Revision 1, rows DF-4 to DF-7 and DF-D).
func (m *methodResolver) featureOn(file string, chain []string, features []string) bool {
	return m.featureOnCrates(file, chain, features, false)
}

// featureDefaultCrates reports row DF-10 for every crate holding file
// (programs only, as featureOnCrates with programs): each crate's package
// proves the feature by rows DF-4 to DF-6, or reaches it from its own
// `default` feature (deriveFeatureDefault), and at least one by DF-10.
func (m *methodResolver) featureDefaultCrates(file string, chain []string, features []string) bool {
	crates := m.r.members[file]
	read, viaDefault := 0, false
	for _, c := range crates {
		if c.pkg != nil && c.build {
			continue
		}
		read++
		if c.pkg == nil {
			return false
		}
		_, root, _, ok := m.cargoLock(c.pkg.dir, chain)
		if !ok {
			return false
		}
		var wsDeps cargotoml.Table
		if ws, ok := m.r.tomlManifests[root]["workspace"].(cargotoml.Table); ok {
			wsDeps, _ = ws["dependencies"].(cargotoml.Table)
		}
		pkg := m.r.tomlManifests[c.pkg.dir]
		if _, on := deriveFeature(pkg, wsDeps, chain[0], features); on {
			continue
		}
		if !deriveFeatureDefault(pkg, chain[0], features) {
			return false
		}
		viaDefault = true
	}
	return read > 0 && viaDefault
}

// featureOnCrates is featureOn; with programs, a build script's crate
// holding the file is left out (a build script is no program: the
// feature proof of a program's commands needs the program's crates only),
// and at least one other crate must hold the file.
func (m *methodResolver) featureOnCrates(file string, chain []string, features []string, programs bool) bool {
	crates := m.r.members[file]
	if len(crates) == 0 {
		return false
	}
	read := 0
	for _, c := range crates {
		if programs && c.pkg != nil && c.build {
			continue
		}
		read++
		if c.pkg == nil || c.build {
			// Row DF-7: a build script's dependencies resolve their
			// features apart (resolver 2); no package is no proof.
			return false
		}
		_, root, _, ok := m.cargoLock(c.pkg.dir, chain)
		if !ok {
			return false
		}
		var wsDeps cargotoml.Table
		if ws, ok := m.r.tomlManifests[root]["workspace"].(cargotoml.Table); ok {
			wsDeps, _ = ws["dependencies"].(cargotoml.Table)
		}
		if _, on := deriveFeature(m.r.tomlManifests[c.pkg.dir], wsDeps, chain[0], features); !on {
			return false
		}
	}
	return read > 0
}

// reviewedAttr is one row of the reviewed attribute macro table (T109
// Revision 2): the crate the path resolves to, the defining proc-macro
// crate whose locked versions were read, the attributes, and whether the
// output is the function alone.
type reviewedAttr struct {
	lock     string
	versions []string
	names    []string
	onlyFn   bool
}

// reviewedAttrs are the reviewed attribute macros by crate.
var reviewedAttrs = map[string]reviewedAttr{
	"tokio":   {"tokio_macros", []string{"2.7.2"}, []string{"test", "main"}, true},
	"tracing": {"tracing_attributes", []string{"0.1.31"}, []string{"instrument"}, true},
	"utoipa":  {"utoipa_gen", []string{"6.0.1"}, []string{"path"}, false},
}

// attrCondition is the table's condition column: the arguments and body
// names under which the attribute keeps the body's properties.
func attrCondition(crate string, a facts.RustMacroAttr, bodyNames []string) bool {
	switch crate {
	case "tokio":
		// `crate = ..` names the path of the `pin!` invoked in the
		// function's scope.
		for _, w := range strings.FieldsFunc(a.Args, func(r rune) bool {
			return !(r == '_' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9')
		}) {
			if w == "crate" {
				return false
			}
		}
	case "tracing":
		for _, n := range bodyNames {
			if strings.HasPrefix(n, "__tracing_") {
				return false
			}
		}
	}
	return true
}

// reviewedAttribute reports whether an attribute on a function is a
// reviewed attribute macro whose condition holds, and whether its output
// is the function alone.
func (m *methodResolver) reviewedAttribute(file string, span contract.Span, a facts.RustMacroAttr, bodyNames []string) (bool, bool) {
	if a.Path == "test" && a.Args == "" {
		// T109 Revision 3: the built-in test attribute, unless shadowed.
		return !m.builtinShadowed(file, span, "test"), true
	}
	if a.Path == "derive" {
		// T109 Revision 4: a derive attribute on an item that is no type is
		// an attribute macro, or an error.
		return false, false
	}
	for _, tool := range []string{"rustfmt", "clippy"} {
		if strings.HasPrefix(a.Path, tool+"::") {
			// T109 Revision 4: the tool's attribute, unless the prefix
			// names something in scope.
			return m.toolFree(file, span, tool), true
		}
	}
	crate, name, _, ok := m.externalPath(file, span, a.Path)
	if !ok {
		return false, false
	}
	ra, listed := reviewedAttrs[crate]
	if !listed || !attrCondition(crate, a, bodyNames) {
		return false, false
	}
	in := false
	for _, n := range ra.names {
		in = in || n == name
	}
	if !in || !m.versionsRead(file, []string{crate, ra.lock}, ra.versions) {
		return false, false
	}
	if crate == "tokio" {
		// The output names `tokio` at the function: it must be the
		// dependency there.
		if b := m.r.ResolveImportUnconfigured(file, m.r.ScopeAt(file, span), "tokio"); b.External != "tokio" || b.Name != "" {
			return false, false
		}
	}
	return true, ra.onlyFn
}

// macroItem reports whether a module-level item's attributes or derives
// hold a macro (T109 Revision 1): an attribute outside the built-in list
// that is no helper of a listed derive on the item, or a derive outside
// the standard and listed ones; or whether it lies in an inline module
// carrying an attribute macro (T113 Revision 1).
func (m *methodResolver) macroItem(file string, it facts.RustMacroItem) bool {
	if m.inAttributedModule(file, it) {
		return true
	}
	helpers, unlisted := m.listedHelpers(file, it)
	if unlisted {
		return true
	}
	for _, a := range it.Attrs {
		if helpers[a.Path] {
			continue
		}
		if it.Kind == "function_item" {
			// T109 Revision 2: a reviewed attribute macro whose output is
			// the function alone emits no item.
			if ok, onlyFn := m.reviewedAttribute(file, it.Span, a, nil); ok && onlyFn {
				continue
			}
		}
		return true
	}
	return false
}

// typeMacro reports whether a module-level type carries an attribute
// macro other than a helper of a listed derive on it (T109 Revision 2: a
// derive does not change its item), or lies in an inline module carrying
// an attribute macro (T113 Revision 1).
func (m *methodResolver) typeMacro(file string, it facts.RustMacroItem) bool {
	if m.inAttributedModule(file, it) {
		return true
	}
	helpers, _ := m.listedHelpers(file, it)
	for _, a := range it.Attrs {
		if !helpers[a.Path] {
			return true
		}
	}
	return false
}

// listedHelpers returns the helper attributes the listed derives on an
// item declare (T113: only those of the derives it carries; clap's
// `value` is ValueEnum's alone), and whether a derive on it is no listed
// derive.
func (m *methodResolver) listedHelpers(file string, it facts.RustMacroItem) (map[string]bool, bool) {
	helpers := map[string]bool{}
	unlisted := false
	for _, d := range it.Derives {
		row, name, ok := m.listedDerive(file, it.Span, d)
		if !ok {
			unlisted = true
			continue
		}
		for _, h := range row.derives[name] {
			helpers[h] = true
		}
	}
	return helpers, unlisted
}

// inAttributedModule reports whether a module-level item lies in an inline
// module carrying an attribute macro (T113 Revision 1, review finding F1).
// The extractor appends such a module's attributes to the Attrs of the
// structs, enums and unions inside (T109 Revision 3), but derive helpers
// apply only to the derived item itself and its fields and variants, so an
// inherited attribute is never a helper. The cached syntax keeps the
// origin: the extractor records the module's body span in ItemMacros
// exactly when it carries an attribute macro, and the only other spans
// there are module-level macro invocations, which hold no item.
func (m *methodResolver) inAttributedModule(file string, it facts.RustMacroItem) bool {
	f := m.r.files[file].Rust
	if f == nil || f.Methods == nil {
		return false
	}
	for _, s := range f.Methods.ItemMacros {
		if s != it.Span && within(it.Span, s) {
			return true
		}
	}
	return false
}
