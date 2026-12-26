package golang

import (
	"path"
	"regexp"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file says which copy of a module of the repository a build uses: the
// folder in the repository, or another copy. It reads the committed go.mod,
// go.work and build files only (docs/lang/go-calls-audit.md, "Modules of one
// repository"). The call rows and the router constants (row GR-P3 of
// docs/contract/claims/go-http-routers.md) read it.

// Relations of an importing module to another one of the repository, as the
// go command reads them.
const (
	// ModuleNone: not named, or replaced by something else.
	ModuleNone = ""
	// ModuleWork and ModuleReplace: built from the folder.
	ModuleWork    = "go.work"
	ModuleReplace = "replace"
	// ModuleRequired: built from the required version, or from a copy.
	ModuleRequired = "required version"
)

// moduleRank orders the relations by what they prove.
var moduleRank = map[string]int{ModuleNone: 0, ModuleRequired: 1, ModuleReplace: 2, ModuleWork: 2}

// FromFolder reports a relation under which the folder is what is built.
func FromFolder(relation string) bool { return moduleRank[relation] == 2 }

// ModuleCopies answers for one repository. Vendor holds the
// vendor/modules.txt of each module or workspace directory.
type ModuleCopies struct {
	files    map[string]facts.Facts
	sources  map[string][]byte
	vendor   map[string][]byte
	modules  map[string]string
	replaced map[string][]string
	programs map[string][]string
	modFiles map[string]ModFile
	settings *buildSettings
	memo     map[[3]string]string
}

// buildSettings are what the repository's build files set for the go command.
type buildSettings struct{ workOff, modFile bool }

// NewModuleCopies reads modules (ModulePaths) and the retained sources.
func NewModuleCopies(files map[string]facts.Facts, sources, vendor map[string][]byte, modules map[string]string) *ModuleCopies {
	return &ModuleCopies{files: files, sources: sources, vendor: vendor, modules: modules, replaced: ModuleReplaces(sources, modules), modFiles: map[string]ModFile{}, memo: map[[3]string]string{}}
}

// Replaced are the module paths a replace leads to a folder (ModuleReplaces).
func (c *ModuleCopies) Replaced() map[string][]string { return c.replaced }

var (
	workOffSetting = regexp.MustCompile(`\bGOWORK["']?\s*[:=]{1,2}\s*["']?off\b["']?`)
	modFileSetting = regexp.MustCompile(`(?:^|[\s"'=])-{1,2}modfile[= ]["']?([^\s"']+)`)
	// goCommand is a go command after the variables set for it alone.
	goCommand = regexp.MustCompile(`^(?:\s+\w+=\S*)*\s+(?:go|\$\(GO\)|\$\{GO\}|\$GO)\s+(?:-C\s+\S+\s+)?(\w+)([^\n;&|]*)`)
)

// workOff reports GOWORK=off for a command that may build a program of the
// repository. Set in front of `go mod`, `go list` or another command that
// builds nothing, of `go install x@v`, or of a build with a go.mod of its own
// for a tool, it changes no program.
func (c *ModuleCopies) workOff(source []byte) bool {
	for _, at := range workOffSetting.FindAllIndex(source, -1) {
		rest := source[at[1]:]
		m := goCommand.FindSubmatch(rest)
		if m == nil || !strings.HasPrefix(string(source[at[0]:at[1]]), "GOWORK=") {
			return true
		}
		arguments := string(m[2])
		switch string(m[1]) {
		case "build", "run", "test", "install":
			if strings.Contains(arguments, "@") || modFileSetting.MatchString(arguments) && !c.otherModFile([]byte(arguments)) {
				continue
			}
			return true
		}
	}
	return false
}

// otherModFile reports a -modfile that may stand for the go.mod of a module of
// the repository: the file it names states one of their paths, or is not
// found. A module's own go.mod changes nothing, and a file that names another
// module (a tool's) builds no package of theirs.
func (c *ModuleCopies) otherModFile(source []byte) bool {
	for _, m := range modFileSetting.FindAllSubmatch(source, -1) {
		// What follows a variable or a ../ is a path in the repository.
		words := strings.Split(string(m[1]), "/")
		for i := len(words) - 1; i >= 0; i-- {
			if words[i] == ".." || words[i] == "." || strings.ContainsAny(words[i], "$`{(") {
				words = words[i+1:]
				break
			}
		}
		name := strings.Join(words, "/")
		if name == "" || name == "go.mod" {
			return true
		}
		found := false
		for p, text := range c.sources {
			if p != name && !strings.HasSuffix(p, "/"+name) {
				continue
			}
			found = true
			module := statedModule(text)
			for dir, own := range c.modules {
				if module == own && p != path.Join(dir, "go.mod") {
					return true
				}
			}
		}
		if !found {
			return true
		}
	}
	return false
}

// statedModule is the path of a module directive.
func statedModule(source []byte) string {
	for line := range strings.SplitSeq(string(source), "\n") {
		if words := strings.Fields(line); len(words) >= 2 && words[0] == "module" {
			return strings.Trim(words[1], "\"`")
		}
	}
	return ""
}

// isBuildScript reports a file that may run the go command: a Makefile, a
// Dockerfile, a shell script, a YAML file, a task runner's file or an
// environment file.
func isBuildScript(p string) bool {
	name := strings.ToLower(path.Base(p))
	switch path.Ext(name) {
	case ".mk", ".sh", ".bash", ".yml", ".yaml", ".env", ".dockerfile", ".bat", ".ps1", ".cmd":
		return true
	}
	for _, start := range []string{"makefile", "gnumakefile", "dockerfile", "containerfile", "justfile", "taskfile", "magefile", ".env", "earthfile", "jenkinsfile"} {
		if strings.HasPrefix(name, start) {
			return true
		}
	}
	return false
}

func (c *ModuleCopies) build() buildSettings {
	if c.settings == nil {
		c.settings = &buildSettings{}
		for p, source := range c.sources {
			if !isBuildScript(p) {
				continue
			}
			c.settings.workOff = c.settings.workOff || c.workOff(source)
			c.settings.modFile = c.settings.modFile || c.otherModFile(source)
		}
	}
	return *c.settings
}

// file parses a retained go.mod or go.work once; ok is false when the
// repository has none at the path.
func (c *ModuleCopies) file(p string) (ModFile, bool) {
	if f, ok := c.modFiles[p]; ok {
		return f, true
	}
	source, ok := c.sources[p]
	if !ok {
		return ModFile{}, false
	}
	c.modFiles[p] = ParseModFile(string(source))
	return c.modFiles[p], true
}

// relation is how a build that starts in the module at base builds the module
// other, whose path is name. Where build files turn the workspace off, both
// ways of building count, the weaker one deciding (audit rows W8, W9).
func (c *ModuleCopies) relation(base, other, name string) string {
	key := [3]string{base, other, name}
	if r, ok := c.memo[key]; ok {
		return r
	}
	out := c.relationIn(base, other, name, true)
	if FromFolder(out) {
		set := c.build()
		if set.workOff {
			if without := c.relationIn(base, other, name, false); moduleRank[without] < moduleRank[out] {
				out = without
			}
		}
		if set.modFile && FromFolder(out) {
			out = ModuleRequired
		}
	}
	c.memo[key] = out
	return out
}

func (c *ModuleCopies) relationIn(base, other, name string, workspace bool) string {
	mod, ok := c.file(path.Join(base, "go.mod"))
	if !ok {
		return ModuleNone
	}
	// A vendor directory holds its own copy.
	_, vendored := c.vendor[base]
	fact := func(relation string) string {
		if vendored {
			return ModuleRequired
		}
		return relation
	}
	replaces := append([]ModReplace(nil), mod.Replaced[name]...)
	from := base
	for dir := base; workspace; dir = path.Dir(dir) {
		// The go command uses the nearest go.work above the module.
		if work, ok := c.file(path.Join(dir, "go.work")); ok {
			uses := func(d string) bool {
				for _, u := range work.Use {
					if path.Join(dir, u) == d {
						return true
					}
				}
				return false
			}
			if uses(base) {
				if _, v := c.vendor[dir]; v {
					vendored = true
				}
				if uses(other) {
					return fact(ModuleWork)
				}
				if r := work.Replaced[name]; len(r) > 0 {
					// A go.work replace overrides the modules' own.
					replaces, from = r, dir
				}
			}
			break
		}
		if dir == "." || dir == "/" {
			break
		}
	}
	version, required := mod.Require[name]
	// A replace of the required version comes before one of every version,
	// whatever their order (T126 review 4, Y2).
	for _, want := range []string{version, ""} {
		for _, r := range replaces {
			if r.Version != want {
				continue
			}
			if r.local() && path.Join(from, r.Target) == other {
				return fact(ModuleReplace)
			}
			return ModuleNone
		}
	}
	if required {
		return ModuleRequired
	}
	return ModuleNone
}

// Relation is how the builds that hold file, of the module at base, build
// the module other. The go command reads the replace directives of the main
// module only, so each program that holds the file decides by its own module,
// and the weakest answer counts (T126 review 3, W5). A program whose module
// does not name the other one, and a package no program of the repository
// holds, prove no more than a required version.
func (c *ModuleCopies) Relation(file, base, other string) string {
	name := c.modules[other]
	own := c.relation(base, other, name)
	if strings.HasSuffix(file, "_test.go") {
		// go test builds the package's own module.
		return own
	}
	if c.programs == nil {
		c.programs = Programs(c.files, c.modules, c.replaced)
	}
	mains := c.programs[file]
	if len(mains) == 0 {
		// A program outside the repository reads neither the replace lines
		// nor the go.work of a library it builds (T126 review 4, Y3).
		if FromFolder(own) {
			return ModuleRequired
		}
		return own
	}
	out := own
	for i, dir := range mains {
		at, _ := ModuleAt(path.Join(dir, "main.go"), c.modules)
		r := own
		if at != base {
			r = c.relation(at, other, name)
			if mod, _ := c.file(path.Join(at, "go.mod")); r == ModuleNone && mod.Require[name] == "" && len(mod.Replaced[name]) == 0 && own != ModuleNone {
				r = ModuleRequired
			}
		}
		if i == 0 || moduleRank[r] < moduleRank[out] {
			out = r
		}
	}
	return out
}

// ImportDir is the folder of an import of file that names a package of
// another module of the repository, with the relation it is built by. The
// longest module path that holds the import path has it, as for the go
// command; two folders with one path, a folder inside a further module, and a
// longer module path that some go.mod requires and no folder has decide
// nothing (audit rows W13 to W15).
func (c *ModuleCopies) ImportDir(file, importPath string) (dir, relation string) {
	base, module := ModuleAt(file, c.modules)
	if module == "" {
		return "", ModuleNone
	}
	best, copies := "", 0
	for other, name := range c.modules {
		d, ok := ModuleImportDir(other, name, importPath)
		if other == base || !ok {
			continue
		}
		switch {
		case copies == 0 || len(name) > len(c.modules[best]):
			best, dir, copies = other, d, 1
		case len(name) == len(c.modules[best]):
			copies++
		}
	}
	if copies != 1 {
		return "", ModuleNone
	}
	if at, _ := ModuleAt(path.Join(dir, "x.go"), c.modules); at != best {
		return "", ModuleNone
	}
	if relation = c.Relation(file, base, best); relation == ModuleNone {
		return "", relation
	}
	if FromFolder(relation) && c.longerRequired(importPath, c.modules[best]) {
		return "", ModuleNone
	}
	return dir, relation
}

func (c *ModuleCopies) longerRequired(importPath, name string) bool {
	for dir := range c.modules {
		mod, _ := c.file(path.Join(dir, "go.mod"))
		for required := range mod.Require {
			if len(required) > len(name) && (importPath == required || strings.HasPrefix(importPath, required+"/")) {
				return true
			}
		}
	}
	return false
}
