package golang

import "testing"

// TestGoModuleRelation checks which copy of another module is built:
// the directory a go.work or replace names, the required version,
// or none. TestGoModuleVendor (internal/index) checks vendored copies.
func TestGoModuleRelation(t *testing.T) {
	const app = "module example.com/app\n\nrequire example.com/lib v0.1.0\n"
	const lib = "module example.com/lib\n"
	for _, c := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"required", map[string]string{"app/go.mod": app}, ModuleRequired},
		{"not required", map[string]string{"app/go.mod": "module example.com/app\n"}, ModuleNone},
		{"work", map[string]string{"app/go.mod": app, "go.work": "use (\n\t./app\n\t./lib // the copy\n)\n"}, ModuleWork},
		{"work without the module", map[string]string{"app/go.mod": app, "go.work": "use ./app\n"}, ModuleRequired},
		{"work of others", map[string]string{"app/go.mod": app, "go.work": "use ./lib\n"}, ModuleRequired},
		{"replace", map[string]string{"app/go.mod": app + "replace example.com/lib => ../lib\n"}, ModuleReplace},
		{"replace of that version", map[string]string{"app/go.mod": app + "replace example.com/lib v0.1.0 => ../lib\n"}, ModuleReplace},
		{"replace of another version", map[string]string{"app/go.mod": app + "replace example.com/lib v0.2.0 => ../lib\n"}, ModuleRequired},
		{"replace elsewhere", map[string]string{"app/go.mod": app + "replace example.com/lib => ../fork\n"}, ModuleNone},
		{"replace by a module", map[string]string{"app/go.mod": app + "replace example.com/lib => example.com/fork v1.0.0\n"}, ModuleNone},
		{"replace of that version last", map[string]string{"app/go.mod": app + "replace example.com/lib => ../lib\nreplace example.com/lib v0.1.0 => ../fork\n"}, ModuleNone},
		{"replace of that version last, to the copy", map[string]string{"app/go.mod": app + "replace example.com/lib => ../fork\nreplace example.com/lib v0.1.0 => ../lib\n"}, ModuleReplace},
		{"work replace elsewhere", map[string]string{"app/go.mod": app + "replace example.com/lib => ../lib\n", "go.work": "use ./app\nreplace example.com/lib => ./fork\n"}, ModuleNone},
		{"workspace turned off", map[string]string{"app/go.mod": app, "go.work": "use ./app\nuse ./lib\n", "ci/Makefile": "build:\n\tGOWORK=off go build ./...\n"}, ModuleRequired},
		{"workspace turned off, replaced too", map[string]string{"app/go.mod": app + "replace example.com/lib => ../lib\n", "go.work": "use ./app\nuse ./lib\n", "Dockerfile": "ENV GOWORK=off\n"}, ModuleWork},
		{"workspace turned off in YAML", map[string]string{"app/go.mod": app, "go.work": "use ./app\nuse ./lib\n", "ci.yml": "env:\n  GOWORK: \"off\"\n"}, ModuleRequired},
		{"a workspace named", map[string]string{"app/go.mod": app, "go.work": "use ./app\nuse ./lib\n", "Dockerfile": "ENV GOWORK=/src/go.work\n"}, ModuleWork},
		{"another go.mod", map[string]string{"app/go.mod": app + "replace example.com/lib => ../lib\n", "build.sh": "go build -modfile=ci.mod ./...\n"}, ModuleRequired},
		{"another go.mod of the module", map[string]string{"app/go.mod": app + "replace example.com/lib => ../lib\n", "app/ci.mod": app, "build.sh": "export GOFLAGS=\"-modfile=ci.mod\"\n"}, ModuleRequired},
		{"another go.mod for a tool", map[string]string{"app/go.mod": app + "replace example.com/lib => ../lib\n", "tools/tools.mod": "module _\n", "Makefile": "x:\n\tgo tool -modfile=tools/tools.mod lint\n"}, ModuleReplace},
		{"the go.mod of a tool's module", map[string]string{"app/go.mod": app + "replace example.com/lib => ../lib\n", "tools/gen/go.mod": "module example.com/gen\n", "a.sh": "go tool -modfile ${ROOT}/tools/gen/go.mod gen\n"}, ModuleReplace},
		{"a go.mod somewhere", map[string]string{"app/go.mod": app + "replace example.com/lib => ../lib\n", "a.sh": "go build -modfile \"$TMP/go.mod\" ./...\n"}, ModuleRequired},
		{"workspace off for commands that build nothing here", map[string]string{"app/go.mod": app, "go.work": "use ./app\nuse ./lib\n", "t.mod": "module _\n", "a.sh": "GOWORK=off go mod tidy\nGOWORK=off GOOS=linux $(GO) build -modfile=t.mod -o x example.org/x\nGOWORK=off go install example.org/x@v1.0.0\n"}, ModuleWork},
		{"workspace off for one build", map[string]string{"app/go.mod": app, "go.work": "use ./app\nuse ./lib\n", "a.sh": "GOWORK=off go mod tidy\nGOWORK=off CGO_ENABLED=0 go build ./app\n"}, ModuleRequired},
		{"workspace off for another command", map[string]string{"app/go.mod": app, "go.work": "use ./app\nuse ./lib\n", "Makefile": "x:\n\tGOWORK=off $(MAKE) build\n"}, ModuleRequired},
	} {
		sources := map[string][]byte{"lib/go.mod": []byte(lib)}
		for p, text := range c.files {
			sources[p] = []byte(text)
		}
		if got := NewModuleCopies(nil, sources, nil, ModulePaths(sources)).relation("app", "lib", "example.com/lib"); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}
