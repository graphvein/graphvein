package openapi

import (
	"encoding/json"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/javabuild"
	"github.com/graphvein/graphvein/internal/lang/golang"
)

// tomlPath matches a dependency that a Cargo.toml or pyproject.toml names by
// its folder: core = { path = "../core" }.
var tomlPath = regexp.MustCompile(`\bpath\s*=\s*["']([^"'\n]+)["']`)

// tomlWorkspace matches one that it takes from the workspace by its name:
// core = { workspace = true }, core.workspace = true.
var tomlWorkspace = regexp.MustCompile(`(?m)^\s*["']?([\w.-]+?)["']?\s*(?:=\s*\{[^}\n]*\bworkspace|\.workspace)\s*=\s*true`)

// tomlName matches the name of a package.
var tomlName = regexp.MustCompile(`(?m)^\s*name\s*=\s*["']([^"'\n]+)["']`)

// packagesOf are the folders of the packages of this repository that the
// manifest in a folder names as dependencies, directly or through one of them
// (row OA-R2).
func (p *pass) packagesOf(dir string) map[string]bool {
	if p.packages == nil {
		p.packages = readPackages(p.sources)
	}
	out := map[string]bool{}
	next := []string{dir}
	for len(next) > 0 {
		at := next[0]
		next = next[1:]
		for _, to := range p.packages[at] {
			if to != dir && !out[to] {
				out[to] = true
				next = append(next, to)
			}
		}
	}
	return out
}

// readPackages reads which package of the repository names which other one as a
// dependency, by folder.
func readPackages(sources map[string][]byte) map[string][]string {
	out := map[string][]string{}
	add := func(from, to string) {
		if from != to && !slices.Contains(out[from], to) {
			out[from] = append(out[from], to)
		}
	}
	type npm struct {
		Name                                                                  string
		Dependencies, DevDependencies, PeerDependencies, OptionalDependencies map[string]any
	}
	manifests := map[string]npm{}
	// folders are the folders of the packages by ecosystem and name.
	folders := map[string][]string{}
	for file, source := range sources {
		dir := path.Dir(file)
		switch path.Base(file) {
		case "package.json":
			var m npm
			if json.Unmarshal(source, &m) != nil {
				continue
			}
			manifests[dir] = m
			if m.Name != "" {
				folders["npm "+m.Name] = append(folders["npm "+m.Name], dir)
			}
		case "Cargo.toml", "pyproject.toml":
			if m := tomlName.FindSubmatch(source); m != nil {
				key := path.Base(file) + " " + string(m[1])
				folders[key] = append(folders[key], dir)
			}
		}
	}
	// A name that two folders have names neither.
	named := func(from, key string) {
		if at := folders[key]; len(at) == 1 {
			add(from, at[0])
		}
	}
	for dir, m := range manifests {
		for _, list := range []map[string]any{m.Dependencies, m.DevDependencies, m.PeerDependencies, m.OptionalDependencies} {
			for name := range list {
				named(dir, "npm "+name)
			}
		}
	}
	modules := golang.ModulePaths(sources)
	for dir, module := range modules {
		folders["go "+module] = append(folders["go "+module], dir)
	}
	for file, source := range sources {
		dir := path.Dir(file)
		switch base := path.Base(file); base {
		case "go.mod":
			for _, line := range strings.Split(string(source), "\n") {
				line, _, _ = strings.Cut(line, "//")
				words := strings.Fields(strings.TrimPrefix(strings.TrimSpace(line), "require "))
				if len(words) == 2 && strings.HasPrefix(words[1], "v") {
					named(dir, "go "+words[0])
				}
			}
		case "Cargo.toml", "pyproject.toml":
			for _, m := range tomlPath.FindAllSubmatch(source, -1) {
				to := path.Join(dir, string(m[1]))
				if _, ok := sources[path.Join(to, base)]; ok {
					add(dir, to)
				}
			}
			for _, m := range tomlWorkspace.FindAllSubmatch(source, -1) {
				named(dir, base+" "+string(m[1]))
			}
		}
	}
	builds := javabuild.Read(sources).Modules
	for _, m := range builds {
		if m.Name != "" {
			folders["java "+m.Name] = append(folders["java "+m.Name], m.Dir)
		}
	}
	for _, m := range builds {
		for _, to := range m.Projects {
			add(m.Dir, to)
		}
		for _, name := range m.Names() {
			named(m.Dir, "java "+name)
		}
	}
	return out
}
