// Package localdeps finds the dependencies that a manifest takes from a folder
// of the repository (`path = "vendor/es"`, `file:vendor/thing`,
// `replace x => ./x`). An import of one whose files Graphvein doesn't read
// has no file to lead to, and it is no package from outside either, so nothing
// is stated for it (docs/extract/local-dependencies.md).
//
// It runs after every pass that asks which library a file imports: a library
// with a local copy is still that library.
package localdeps

import (
	"encoding/json"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/cargotoml"
	"github.com/graphvein/graphvein/internal/lang/golang"
)

// Rows are the rows of the claim table, in order (TestContract).
var Rows = []string{"LD-1", "LD-2", "LD-3", "LD-4", "LD-5", "LD-6", "LD-U"}

// claimTag is a test-only hook: every branch reports its row.
var claimTag func(row string)

func tag(row string) {
	if claimTag != nil {
		claimTag(row)
	}
}

// local holds, per ecosystem and folder of a manifest, the names it takes from
// the repository.
type local struct {
	// below holds for every file below the manifest: patches, overrides and
	// the sources of a workspace.
	below map[string]map[string]map[string]bool
	// own are the names a manifest declares itself, true for one it takes from
	// the repository. A manifest without any is held too.
	own map[string]map[string]map[string]bool
}

func set(in map[string]map[string]map[string]bool, ecosystem, dir string) map[string]bool {
	if in[ecosystem] == nil {
		in[ecosystem] = map[string]map[string]bool{}
	}
	if in[ecosystem][dir] == nil {
		in[ecosystem][dir] = map[string]bool{}
	}
	return in[ecosystem][dir]
}

func (l local) addBelow(ecosystem, dir, name string) {
	set(l.below, ecosystem, dir)[plain(ecosystem, name)] = true
}

// declare notes a name of a manifest; one table that takes it from the
// repository is enough.
func (l local) declare(ecosystem, dir, name string, held bool) {
	names := set(l.own, ecosystem, dir)
	name = plain(ecosystem, name)
	names[name] = names[name] || held
}

// holds reports that the file's manifests take the package name from the
// repository.
func (l local) holds(ecosystem, file, name string) bool {
	names := []string{plain(ecosystem, name)}
	if ecosystem == "go" {
		// The import path of a package of the module.
		for n := name; strings.Contains(n, "/"); names = append(names, n) {
			n = path.Dir(n)
		}
	}
	decided := false
	for dir := path.Dir(file); ; dir = path.Dir(dir) {
		own, manifest := l.own[ecosystem][dir]
		for i, n := range names {
			if l.below[ecosystem][dir][n] {
				return true
			}
			held, declared := own[n]
			if held && !decided {
				return true
			}
			decided = decided || declared
			if declared {
				// The longest module path that is required has the import.
				names = names[:i+1]
				break
			}
		}
		// Node looks for a package in the folders above as well; a crate and a
		// Go module have one manifest.
		decided = decided || manifest && ecosystem != "npm"
		if dir == "." || dir == "/" {
			return false
		}
	}
}

// plain is a name as an import writes it: Cargo and Python names have `_` for
// `-`, Python ones also for `.`.
func plain(ecosystem, name string) string {
	switch ecosystem {
	case "cargo":
		return strings.ReplaceAll(name, "-", "_")
	case "pypi":
		return strings.ToLower(strings.NewReplacer("-", "_", ".", "_").Replace(name))
	}
	return name
}

// Code is the info diagnostic of a file with an import that Drop removed.
const Code = "local_dependency_not_followed"

// Drop removes the edges to packages from outside that lead to a folder of
// the repository, and the package nodes nothing else leads to. Each file that
// loses one gets a diagnostic. at is a place in the list of edges; it is
// returned as it stands in the shorter one.
func Drop(sources map[string][]byte, nodes []contract.Node, edges []contract.Edge, at int) ([]contract.Node, []contract.Edge, int, []contract.Diagnostic) {
	found := read(sources)
	packages := map[string][2]string{}
	for _, n := range nodes {
		if n.Kind == "external" {
			ecosystem, _ := n.Attributes["ecosystem"].(string)
			packages[n.Identity] = [2]string{ecosystem, n.Name}
		}
	}
	dropped, kept := map[string]bool{}, map[string]bool{}
	files := map[string][]string{}
	i, before := -1, at
	edges = slices.DeleteFunc(edges, func(e contract.Edge) bool {
		i++
		p, ok := packages[e.Target]
		if !ok {
			return false
		}
		if len(e.Evidence) > 0 && !slices.ContainsFunc(e.Evidence, func(v contract.Evidence) bool { return !found.holds(p[0], v.File, p[1]) }) {
			dropped[e.Target] = true
			if file := e.Evidence[0].File; !slices.Contains(files[file], p[1]) {
				files[file] = append(files[file], p[1])
			}
			if i < before {
				at--
			}
			return true
		}
		kept[e.Target] = true
		return false
	})
	var diagnostics []contract.Diagnostic
	for _, file := range slices.Sorted(maps.Keys(files)) {
		names := files[file]
		slices.Sort(names)
		diagnostics = append(diagnostics, contract.Diagnostic{Type: "diagnostic", File: file, Severity: "info", Code: Code,
			Message: file + " imports " + strings.Join(names, ", ") + " from a folder of this repository. Graphvein doesn't follow this import."})
	}
	return slices.DeleteFunc(nodes, func(n contract.Node) bool { return dropped[n.Identity] && !kept[n.Identity] }), edges, at, diagnostics
}

// read reads the manifests. One that can't be read says nothing (LD-U).
func read(sources map[string][]byte) local {
	out := local{below: map[string]map[string]map[string]bool{}, own: map[string]map[string]map[string]bool{}}
	crates := map[string]cargotoml.Table{}
	for file, source := range sources {
		dir := path.Dir(file)
		switch base := path.Base(file); {
		case base == "Cargo.toml":
			if doc, err := cargotoml.Parse(string(source)); err == nil {
				crates[dir] = doc
			} else {
				tag("LD-U")
				set(out.own, "cargo", dir)
			}
		case base == "package.json":
			npm(out, dir, source)
		case base == "go.mod" || base == "go.work":
			goMod(out, dir, base, string(source), sources)
		case base == "pyproject.toml":
			pyproject(out, dir, string(source))
		case strings.HasPrefix(base, "requirements") && strings.HasSuffix(base, ".txt"):
			requirements(out, dir, string(source))
		}
	}
	for dir := range crates {
		cargo(out, dir, crates)
	}
	return out
}

// inside reports a path, relative to dir, that is a folder of the repository.
// An absolute path, one that leaves the repository, and an archive are not.
func inside(dir, to string) bool {
	to = strings.ReplaceAll(to, `\`, "/")
	if to == "" || strings.HasPrefix(to, "/") || strings.Contains(to, ":") || archive.MatchString(to) {
		return false
	}
	at := path.Join(dir, to)
	return at != ".." && !strings.HasPrefix(at, "../")
}

var archive = regexp.MustCompile(`(?i)\.(tgz|tar|tar\.\w+|zip|whl|egg|crate)$`)

// text is a string of a table. A boolean is a cargotoml.Scalar.
func text(v any, key string) string {
	t, _ := v.(cargotoml.Table)
	s, _ := t[key].(string)
	return s
}

func table(t cargotoml.Table, keys ...string) cargotoml.Table {
	for _, k := range keys {
		t, _ = t[k].(cargotoml.Table)
	}
	return t
}

// cargo reads a Cargo.toml: `path` in a dependency table, or in the
// `[workspace.dependencies]` a dependency inherits (LD-1), and `[patch.*]` and
// `[replace]`, which hold for every package below (LD-2).
func cargo(out local, dir string, crates map[string]cargotoml.Table) {
	doc := crates[dir]
	set(out.own, "cargo", dir)
	for _, deps := range cargotoml.AllDependencyTables(doc) {
		for name, v := range deps {
			entry, at := v, dir
			if t, _ := v.(cargotoml.Table); t["workspace"] == cargotoml.Scalar("true") {
				entry, at = inherited(dir, name, crates)
			}
			held := inside(at, text(entry, "path"))
			if held {
				tag("LD-1")
			}
			out.declare("cargo", dir, name, held)
			if p := text(entry, "package"); p != "" {
				out.declare("cargo", dir, p, held)
			}
		}
	}
	patch := func(deps cargotoml.Table) {
		for name, v := range deps {
			if !inside(dir, text(v, "path")) {
				continue
			}
			tag("LD-2")
			// A key of `[replace]` is a package ID: "name:1.0.0".
			name, _, _ = strings.Cut(name, ":")
			if p := text(v, "package"); p != "" {
				name = p
			}
			out.addBelow("cargo", dir, name)
		}
	}
	for registry := range table(doc, "patch") {
		patch(table(doc, "patch", registry))
	}
	patch(table(doc, "replace"))
}

// inherited is the entry of the nearest workspace at or above dir, and the
// folder its path starts from.
func inherited(dir, name string, crates map[string]cargotoml.Table) (any, string) {
	for at := dir; ; at = path.Dir(at) {
		if workspace, ok := crates[at]["workspace"].(cargotoml.Table); ok {
			return table(workspace, "dependencies")[name], at
		}
		if at == "." || at == "/" {
			return nil, at
		}
	}
}

// npm reads a package.json (LD-3): a dependency or an override whose value is
// a folder (`file:`, `link:`, `portal:` or a relative path) or `workspace:`.
func npm(out local, dir string, source []byte) {
	var doc map[string]any
	if json.Unmarshal(source, &doc) != nil {
		tag("LD-U")
		return
	}
	pnpm, _ := doc["pnpm"].(map[string]any)
	for i, section := range []any{doc["dependencies"], doc["devDependencies"], doc["optionalDependencies"], doc["peerDependencies"], doc["overrides"], doc["resolutions"], pnpm["overrides"]} {
		deps, _ := section.(map[string]any)
		for name, v := range deps {
			value, _ := v.(string)
			held := strings.HasPrefix(value, "workspace:")
			for _, scheme := range []string{"file:", "link:", "portal:"} {
				if to, ok := strings.CutPrefix(value, scheme); ok {
					held = inside(dir, to)
				}
			}
			if strings.HasPrefix(value, "./") || strings.HasPrefix(value, "../") {
				held = inside(dir, value)
			}
			if held {
				tag("LD-3")
			}
			switch {
			case i < 4:
				out.declare("npm", dir, name, held)
			case held:
				out.addBelow("npm", dir, name)
			}
		}
	}
}

// goMod reads a go.mod or go.work: a `replace` by a folder (LD-4), and the
// modules a go.work uses (LD-5).
func goMod(out local, dir, base, source string, sources map[string][]byte) {
	mod := golang.ParseModFile(source)
	if base == "go.mod" {
		set(out.own, "go", dir)
		for module := range mod.Require {
			out.declare("go", dir, module, false)
		}
	}
	for module, list := range mod.Replaced {
		if slices.ContainsFunc(list, func(r golang.ModReplace) bool {
			if want := mod.Require[module]; r.Version != "" && want != "" && r.Version != want {
				return false
			}
			return (strings.HasPrefix(r.Target, "./") || strings.HasPrefix(r.Target, "../")) && inside(dir, r.Target)
		}) {
			tag("LD-4")
			if base == "go.mod" {
				out.declare("go", dir, module, true)
			} else {
				out.addBelow("go", dir, module)
			}
		}
	}
	if base != "go.work" {
		return
	}
	for _, use := range mod.Use {
		at := path.Join(dir, use)
		if s, ok := sources[path.Join(at, "go.mod")]; ok && inside(dir, use) {
			if module := golang.ModulePaths(map[string][]byte{"go.mod": s})["."]; module != "" {
				tag("LD-5")
				out.addBelow("go", dir, module)
			}
		}
	}
}

// pyproject reads a pyproject.toml (LD-6): `[tool.uv.sources]` and Poetry
// dependencies with a `path`, and uv's `workspace = true`.
func pyproject(out local, dir, source string) {
	doc, err := cargotoml.Parse(source)
	if err != nil {
		tag("LD-U")
		return
	}
	take := func(deps cargotoml.Table, uv bool) {
		for name, v := range deps {
			list, several := v.([]any)
			if !several {
				list = []any{v}
			}
			for _, one := range list {
				t, _ := one.(cargotoml.Table)
				if inside(dir, text(one, "path")) || uv && t["workspace"] == cargotoml.Scalar("true") {
					tag("LD-6")
					out.addBelow("pypi", dir, name)
				}
			}
		}
	}
	take(table(doc, "tool", "uv", "sources"), true)
	poetry := table(doc, "tool", "poetry")
	take(table(poetry, "dependencies"), false)
	take(table(poetry, "dev-dependencies"), false)
	for group := range table(poetry, "group") {
		take(table(poetry, "group", group, "dependencies"), false)
	}
}

var (
	// requirementFolder is a requirement that is a folder: `-e ./libs/x`,
	// `./libs/x[extra]`, `file:libs/x`.
	requirementFolder = regexp.MustCompile(`^(?:-e\s+|--editable[ =]\s*)?(?:file:)?((?:\.{1,2}/)?[\w./-]*/[\w./-]+?)/?(?:\[[^\]]*\])?\s*(?:[;#].*)?$`)
	// requirementNamed is `x @ file:libs/x`.
	requirementNamed = regexp.MustCompile(`^([\w.-]+)\s*(?:\[[^\]]*\])?\s*@\s*file:([^\s;#]+)`)
)

// requirements reads a requirements file (LD-6). A folder without a name is
// known by its last part.
func requirements(out local, dir, source string) {
	for _, line := range strings.Split(source, "\n") {
		line = strings.TrimSpace(line)
		if m := requirementNamed.FindStringSubmatch(line); m != nil {
			if inside(dir, m[2]) {
				tag("LD-6")
				out.addBelow("pypi", dir, m[1])
			}
		} else if m := requirementFolder.FindStringSubmatch(line); m != nil && inside(dir, m[1]) {
			tag("LD-6")
			out.addBelow("pypi", dir, path.Base(m[1]))
		}
	}
}
