package rust

import (
	"strings"

	"github.com/graphvein/graphvein/internal/extract/cargotoml"
)

// The lockfile rules of T109 Revisions 6 and 7 (rows CA-7, CA-9, CA-10,
// CA-11, CA-14 to CA-20 and CA-28 of docs/lang/rust-method-calls.md) read
// manifests and cargo configurations whole with the TOML reader of
// internal/extract/cargotoml: a construct it does not read refuses.

// buildScriptEnv holds, for each crate read (row CA-9), the environment
// names its build script reads at the versions read; nil for a crate
// without a build script (`build = false`). A crate not listed was not
// read.
var buildScriptEnv = map[string][]string{
	"log": nil, "tracing": nil, "tracing_attributes": nil, "insta": nil, "claims": nil,
	"serde_derive": nil, "tokio_macros": nil, "utoipa_gen": nil, "clap": nil, "clap_derive": nil,
	"anyhow": {"RUSTC", "RUSTC_BOOTSTRAP", "RUSTC_STAGE", "RUSTC_WRAPPER", "RUSTC_WORKSPACE_WRAPPER", "TARGET", "OUT_DIR",
		"CARGO_ENCODED_RUSTFLAGS"},
	"serde_json": {"CARGO_CFG_TARGET_ARCH", "CARGO_CFG_TARGET_POINTER_WIDTH"},
	"serde":      {"RUSTC", "OUT_DIR", "CARGO_PKG_VERSION_PATCH"},
}

// toolEnv reports whether cargo or rustc read an environment name when a
// build script runs or probes rustc (row CA-9 (c); Cargo reference,
// "Environment Variables").
func toolEnv(name string) bool {
	for _, p := range []string{"RUSTC", "RUSTFLAGS", "CARGO", "RUST_", "DYLD_"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	switch name {
	case "RUSTDOCFLAGS", "TARGET", "HOST", "PATH", "LD_LIBRARY_PATH", "LIB", "LIBRARY_PATH", "TMPDIR",
		// T109 Revision 9: the dynamic loader reads them when a build
		// script or rustc starts.
		"LD_PRELOAD", "LD_AUDIT":
		return true
	}
	return false
}

// envRefuses reports whether `[env]` names refuse a chain (row CA-9): a
// crate of the chain with a build script not read, a name a read build
// script of the chain reads, or a name cargo or rustc read.
func envRefuses(names []string, chain []string) bool {
	for _, c := range chain {
		if _, read := buildScriptEnv[c]; !read {
			return true
		}
	}
	for _, n := range names {
		if toolEnv(n) {
			return true
		}
		for _, c := range chain {
			for _, read := range buildScriptEnv[c] {
				if n == read {
					return true
				}
			}
		}
	}
	return false
}

// plainCrateName reports whether a [patch] key is a plain crate name.
func plainCrateName(name string) bool {
	if name == "" {
		return false
	}
	for _, r := range name {
		if !(r == '_' || r == '-' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

// manifestClean reports whether a manifest on the walk, read whole with
// the TOML reader (nil: not read, row CA-28), agrees with the manifest
// reader on `[workspace]`, has no `[replace]` (row CA-11) and only
// `[patch]` keys that are plain crate names (row CA-10). It adds each
// patched name and `package` value, in lockName form, to patched: no
// package of the checked closure may carry one (T109 Revision 9, row
// CA-29).
func (m *methodResolver) manifestClean(dir string, t cargotoml.Table, patched map[string]bool) bool {
	if t == nil {
		return false
	}
	if mf, ok := m.r.manifests[dir]; ok {
		_, ws := t["workspace"]
		if ws != mf.workspace {
			return false
		}
	}
	if _, ok := t["replace"]; ok {
		return false
	}
	raw, ok := t["patch"]
	if !ok {
		return true
	}
	sources, ok := raw.(cargotoml.Table)
	if !ok {
		return false
	}
	for _, v := range sources {
		entries, ok := v.(cargotoml.Table)
		if !ok {
			return false
		}
		for key, e := range entries {
			if !plainCrateName(key) {
				return false
			}
			names := []string{key}
			if et, ok := e.(cargotoml.Table); ok {
				if p, has := et["package"]; has {
					ps, ok := p.(string)
					if !ok || !plainCrateName(ps) {
						return false
					}
					names = append(names, ps)
				}
			} else if _, ok := e.(string); !ok {
				return false
			}
			for _, n := range names {
				patched[lockName(n)] = true
			}
		}
	}
	return true
}

// dependencyRequirement reads one dependency entry: its version
// requirement and the package it names (its `package` value, else its
// key); ok is false for an entry without a readable requirement. A
// `workspace = true` entry is read as cargo reads it (T113 Revision 2, rows
// CA-5 and DF-5 to DF-9): the requirement and the package come from the
// workspace root's `[workspace.dependencies]` entry alone; the member
// entry may carry only the keys cargo reads there (inheritedEntry), and
// any other key refuses (ok false). An inherited entry whose workspace
// entry is missing names no package ("").
func dependencyRequirement(key string, v any, wsDeps cargotoml.Table) (req, name string, ok bool) {
	name = key
	switch e := v.(type) {
	case string:
		return e, name, true
	case cargotoml.Table:
		if e["workspace"] == cargotoml.Scalar("true") {
			inherited, present := wsDeps[key]
			if !present {
				return "", "", false
			}
			r, n, ok := dependencyRequirement(key, inherited, nil)
			return r, n, ok && inheritedEntry(e)
		}
		if p, has := e["package"]; has {
			ps, isString := p.(string)
			if !isString {
				return "", "", false
			}
			name = ps
		}
		if _, has := e["workspace"]; has {
			// `workspace = false` is an error; any other value makes
			// an ordinary entry whose `workspace` key cargo ignores.
			return "", name, false
		}
		r, isString := e["version"].(string)
		return r, name, isString
	}
	return "", name, false
}

// inheritedEntry reports whether a `workspace = true` dependency entry
// carries only the keys cargo reads there, with the types it requires
// (T113 Revision 2, rows DF-5, DF-6, DF-8 and DF-9; cargo 1.97,
// `TomlInheritedDependency`): `workspace`, `features` (an array of
// strings), `optional`, `default-features`, `default_features` and
// `public` (booleans). Cargo ignores every other key with an "unused
// manifest key" warning (`package`, `version`, `path`, `git`, `registry`,
// ...) and rejects a read key of another type; both refuse here.
func inheritedEntry(e cargotoml.Table) bool {
	for k, v := range e {
		switch k {
		case "workspace":
			if v != cargotoml.Scalar("true") {
				return false
			}
		case "features":
			list, ok := v.([]any)
			if !ok {
				return false
			}
			for _, f := range list {
				if _, ok := f.(string); !ok {
					return false
				}
			}
		case "optional", "default-features", "default_features", "public":
			if v != cargotoml.Scalar("true") && v != cargotoml.Scalar("false") {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// cargoConfigEffects reads a cargo configuration whole (row CA-28) and
// reports whether it may change what cargo compiles from the lockfile
// (rows CA-14 to CA-20: `paths`, `patch`, `source`, `include`,
// `unstable`, a rustc or rustc wrapper, a flag naming a crate file or
// library path; or a construct the reader does not read) and whether it
// sets with `[env]` (row CA-9: an entry is a string or a table of
// `value`, `force` and `relative`; any other entry changes too).
func cargoConfigEffects(content string) (changes bool, env []string) {
	t, err := cargotoml.Parse(content)
	if err != nil {
		return true, nil
	}
	for _, k := range []string{"paths", "patch", "source", "include", "unstable"} {
		if _, ok := t[k]; ok {
			return true, nil
		}
	}
	if b, ok := t["build"]; ok {
		bt, ok := b.(cargotoml.Table)
		if !ok {
			return true, nil
		}
		for _, k := range []string{"rustc", "rustc-wrapper", "rustc-workspace-wrapper"} {
			if _, ok := bt[k]; ok {
				return true, nil
			}
		}
	}
	if flagged(t) {
		return true, nil
	}
	if e, ok := t["env"]; ok {
		et, ok := e.(cargotoml.Table)
		if !ok {
			return true, nil
		}
		for name, v := range et {
			switch x := v.(type) {
			case string:
			case cargotoml.Table:
				for k := range x {
					if k != "value" && k != "force" && k != "relative" {
						return true, nil
					}
				}
				if _, ok := x["value"].(string); !ok {
					return true, nil
				}
			default:
				return true, nil
			}
			env = append(env, name)
		}
	}
	return false, env
}

// flagged reports whether a string anywhere in a value holds a flag that
// names a crate file or a library path (row CA-19).
func flagged(v any) bool {
	switch x := v.(type) {
	case string:
		for _, f := range strings.Fields(x) {
			if f == "--extern" || strings.HasPrefix(f, "--extern=") || f == "--sysroot" || strings.HasPrefix(f, "--sysroot=") || strings.HasPrefix(f, "-L") {
				return true
			}
		}
	case []any:
		for _, e := range x {
			if flagged(e) {
				return true
			}
		}
	case cargotoml.Table:
		for _, e := range x {
			if flagged(e) {
				return true
			}
		}
	}
	return false
}

// lockClosure returns the checked closure of a chain (T109 Revision 9, row
// CA-29): the chain's lock entries and every package reachable from them
// through the lockfile's `dependencies` entries, each entry matched by
// name, and by version and source when it writes them. ok is false when
// an entry matches no package or several.
func lockClosure(lock []cargotoml.LockedPackage, start []*cargotoml.LockedPackage) ([]*cargotoml.LockedPackage, bool) {
	byName := map[string][]int{}
	index := map[*cargotoml.LockedPackage]int{}
	for i := range lock {
		byName[lock[i].Name] = append(byName[lock[i].Name], i)
		index[&lock[i]] = i
	}
	seen := map[int]bool{}
	var queue []int
	for _, p := range start {
		i, ok := index[p]
		if !ok {
			return nil, false
		}
		if !seen[i] {
			seen[i] = true
			queue = append(queue, i)
		}
	}
	var closure []*cargotoml.LockedPackage
	for len(queue) > 0 {
		i := queue[0]
		queue = queue[1:]
		closure = append(closure, &lock[i])
		for _, e := range lock[i].DependencyEntries {
			fields := strings.Fields(e)
			if len(fields) == 0 {
				return nil, false
			}
			match, n := -1, 0
			for _, j := range byName[fields[0]] {
				if len(fields) > 1 && lock[j].Version != fields[1] {
					continue
				}
				if len(fields) > 2 && "("+lock[j].Source+")" != strings.Join(fields[2:], " ") {
					continue
				}
				match, n = j, n+1
			}
			if n != 1 {
				return nil, false
			}
			if !seen[match] {
				seen[match] = true
				queue = append(queue, match)
			}
		}
	}
	return closure, true
}

// closureClean reports whether every package of a checked closure comes
// from the crates.io registry (row CA-13), has no `replace` (row CA-12)
// and is named by no `[patch]` key or `package` value on the walk (row
// CA-10). The versions of packages outside the chain are not pinned (row
// CA-29, a stated assumption).
func closureClean(closure []*cargotoml.LockedPackage, patched map[string]bool) bool {
	for _, p := range closure {
		if !cratesIO(p.Source) || p.Replace != "" || patched[lockName(p.Name)] {
			return false
		}
	}
	return true
}

// deriveFeature reports whether a package manifest enables one of features
// of crate in every build of the package (T113 Revisions 1 and 2, section
// "Derive feature rows" of docs/lang/rust-method-calls.md), and the row
// deciding. Features are additive and unified, so only presence is proven:
// every entry of the normal `[dependencies]` table naming crate lists one
// of features, itself (row DF-4, the crate named by its key or `package`
// value) or with the workspace root's `[workspace.dependencies]` entry it
// inherits (row DF-5: the crate named by that entry alone, as cargo reads
// it; row DF-8 when the member entry also carries `default-features` or
// `public`), and none is optional (row DF-6). An inherited entry naming
// crate with a key cargo ignores or rejects there refuses (row DF-9).
// Everything else is no proof (row DF-D): no normal entry (dev, build and
// target tables do not count), an entry without the feature (default
// features, the package's own `[features]` and other packages are not
// read) or with a value this reader does not read.
func deriveFeature(pkg, wsDeps cargotoml.Table, crate string, features []string) (row string, on bool) {
	deps, ok := pkg["dependencies"].(cargotoml.Table)
	if !ok {
		return "DF-D", false
	}
	listed := func(v any) (bool, bool) {
		list, ok := v.([]any)
		if !ok {
			return false, false
		}
		found := false
		for _, f := range list {
			fs, ok := f.(string)
			if !ok {
				return false, false
			}
			for _, want := range features {
				found = found || fs == want
			}
		}
		return found, true
	}
	optional := func(t cargotoml.Table) bool {
		o, has := t["optional"]
		return has && o != cargotoml.Scalar("false")
	}
	row = "DF-D"
	for key, v := range deps {
		name := key
		e, isTable := v.(cargotoml.Table)
		var inherited cargotoml.Table
		switch {
		case isTable && e["workspace"] != nil:
			if e["workspace"] != cargotoml.Scalar("true") {
				return "DF-D", false
			}
			// Row DF-5: the crate is the workspace entry's; a member
			// `package` key is never read (cargo ignores it).
			switch w := wsDeps[key].(type) {
			case string:
			case cargotoml.Table:
				inherited = w
				if p, has := w["package"]; has {
					ps, ok := p.(string)
					if !ok {
						return "DF-D", false
					}
					name = ps
				}
			default:
				return "DF-D", false
			}
		case isTable:
			if p, has := e["package"]; has {
				ps, ok := p.(string)
				if !ok {
					return "DF-D", false
				}
				name = ps
			}
		}
		if lockName(name) != lockName(crate) {
			continue
		}
		if !isTable {
			// A version string enables the default features only.
			return "DF-D", false
		}
		if e["workspace"] != nil && !inheritedEntry(e) {
			return "DF-9", false
		}
		if optional(e) || inherited != nil && optional(inherited) {
			return "DF-6", false
		}
		own, ownRead := false, true
		if f, has := e["features"]; has {
			own, ownRead = listed(f)
		}
		inh, inhRead := false, true
		if f, has := inherited["features"]; has {
			inh, inhRead = listed(f)
		}
		if !ownRead || !inhRead || !own && !inh {
			return "DF-D", false
		}
		switch {
		case e["workspace"] == nil:
			if row == "DF-D" {
				row = "DF-4"
			}
		case e["default-features"] != nil || e["default_features"] != nil || e["public"] != nil:
			row = "DF-8"
		case row != "DF-8":
			row = "DF-5"
		}
	}
	return row, row != "DF-D"
}

// deriveFeatureDefault is row DF-10 (T104 Session 43b, review finding
// RV-C1): the enabling feature is reached from the package's own
// `default` feature through its `[features]` table (`default = ["cli"]`,
// `cli = ["clap/derive"]`; also `clap?/derive`), where crate is a normal,
// non-optional dependency of the package (an entry of `[dependencies]`
// naming it by key: rows DF-4 to DF-6 for the entry's form). Cargo turns
// the default feature on unless the build is run with
// `--no-default-features` (or the package is a dependency built without
// its defaults), a build option the index does not read: the derive is
// on under EA-7, never as a fact. Every value on the way must be a string
// array of feature names, `dep:` entries or `crate/feature` entries;
// anything else, or no path to the feature, is no proof (row DF-D).
func deriveFeatureDefault(pkg cargotoml.Table, crate string, features []string) bool {
	table, ok := pkg["features"].(cargotoml.Table)
	if !ok {
		return false
	}
	deps, ok := pkg["dependencies"].(cargotoml.Table)
	if !ok {
		return false
	}
	// The dependency entry: a table without `optional`, `package`,
	// `workspace` (the dependency is named by its key) or a version string.
	entry, has := deps[crate]
	if !has {
		for k := range deps {
			if lockName(k) == lockName(crate) {
				entry, has = deps[k], true
			}
		}
	}
	if !has {
		return false
	}
	if t, isTable := entry.(cargotoml.Table); isTable {
		if t["optional"] != nil && t["optional"] != cargotoml.Scalar("false") || t["package"] != nil || t["workspace"] != nil {
			return false
		}
	}
	seen := map[string]bool{}
	var reach func(name string, depth int) bool
	reach = func(name string, depth int) bool {
		if seen[name] || depth > 32 {
			return false
		}
		seen[name] = true
		list, ok := table[name].([]any)
		if !ok {
			return false
		}
		found := false
		for _, v := range list {
			s, ok := v.(string)
			if !ok {
				return false
			}
			if dep, feat, isDep := strings.Cut(s, "/"); isDep {
				dep = strings.TrimSuffix(dep, "?")
				if lockName(dep) == lockName(crate) {
					for _, want := range features {
						found = found || feat == want
					}
				}
				continue
			}
			if strings.HasPrefix(s, "dep:") {
				continue
			}
			if _, own := table[s]; own && reach(s, depth+1) {
				found = true
			}
		}
		return found
	}
	return reach("default", 0)
}
