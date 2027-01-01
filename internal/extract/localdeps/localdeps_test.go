package localdeps

import (
	"os"
	"regexp"
	"slices"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// TestContract keeps Rows and the table of docs/extract/local-dependencies.md
// equal, and checks every row: which imports stay packages from outside.
func TestContract(t *testing.T) {
	data, err := os.ReadFile("../../../docs/extract/local-dependencies.md")
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, m := range regexp.MustCompile(`(?m)^\| (LD-\w+) \|`).FindAllStringSubmatch(string(data), -1) {
		ids = append(ids, m[1])
	}
	if !slices.Equal(ids, Rows) {
		t.Errorf("document rows %v, code rows %v", ids, Rows)
	}
	reached := map[string]bool{}
	claimTag = func(row string) { reached[row] = true }
	defer func() { claimTag = nil }()
	cases := []struct {
		name                 string
		sources              map[string]string
		ecosystem, file, pkg string
		outside              bool
	}{
		{"LD-1 path", map[string]string{"a/Cargo.toml": "[dependencies]\nedit-session = { path = \"../vendor/es\" }"}, "cargo", "a/src/main.rs", "edit_session", false},
		{"LD-1 renamed", map[string]string{"Cargo.toml": "[target.'cfg(unix)'.dependencies]\nes = { path = \"vendor/es\", package = \"edit-session\" }"}, "cargo", "src/main.rs", "edit_session", false},
		{"LD-1 inherited", map[string]string{"Cargo.toml": "[workspace.dependencies]\nes = { path = \"vendor/es\" }", "a/Cargo.toml": "[dependencies]\nes.workspace = true"}, "cargo", "a/src/main.rs", "es", false},
		{"LD-1 not inherited", map[string]string{"Cargo.toml": "[workspace.dependencies]\nes = { path = \"vendor/es\" }", "a/Cargo.toml": "[dependencies]\nes = \"1\""}, "cargo", "a/src/main.rs", "es", true},
		{"LD-1 of the crate above", map[string]string{"Cargo.toml": "[dependencies]\nes = { path = \"vendor/es\" }", "a/Cargo.toml": "[package]\nname = \"a\""}, "cargo", "a/src/main.rs", "es", true},
		{"LD-2", map[string]string{"Cargo.toml": "[patch.crates-io]\nes = { path = \"vendor/es\" }", "a/Cargo.toml": "[dependencies]\nes = \"1\""}, "cargo", "a/src/main.rs", "es", false},
		{"LD-2 git", map[string]string{"Cargo.toml": "[patch.crates-io]\nes = { git = \"https://example.com/es\" }"}, "cargo", "src/main.rs", "es", true},
		{"LD-3 file", map[string]string{"package.json": `{"dependencies":{"@a/b":"file:./vendor/b"}}`}, "npm", "src/x.ts", "@a/b", false},
		{"LD-3 workspace", map[string]string{"p/package.json": `{"devDependencies":{"b":"workspace:*"}}`}, "npm", "p/x.ts", "b", false},
		{"LD-3 override", map[string]string{"package.json": `{"pnpm":{"overrides":{"b":"link:vendor/b"}}}`, "p/package.json": `{"dependencies":{"b":"^1"}}`}, "npm", "p/x.ts", "b", false},
		{"LD-3 nearer version", map[string]string{"package.json": `{"dependencies":{"b":"file:vendor/b"}}`, "p/package.json": `{"dependencies":{"b":"^1"}}`}, "npm", "p/x.ts", "b", true},
		{"LD-3 from above", map[string]string{"package.json": `{"dependencies":{"b":"file:vendor/b"}}`, "p/package.json": `{}`}, "npm", "p/x.ts", "b", false},
		{"LD-U archive", map[string]string{"package.json": `{"dependencies":{"b":"file:vendor/b-1.0.0.tgz"}}`}, "npm", "x.ts", "b", true},
		{"LD-U outside", map[string]string{"package.json": `{"dependencies":{"b":"file:../b"}}`}, "npm", "x.ts", "b", true},
		{"LD-U not JSON", map[string]string{"package.json": `{`}, "npm", "x.ts", "b", true},
		{"LD-4", map[string]string{"go.mod": "module m\nreplace example.com/x v1.0.0 => ./third/x"}, "go", "cmd/main.go", "example.com/x/sub", false},
		{"LD-4 other module", map[string]string{"go.mod": "module m\nreplace example.com/x => ./third/x", "tool/go.mod": "module t"}, "go", "tool/main.go", "example.com/x", true},
		{"LD-4 other version", map[string]string{"go.mod": "module m\nrequire example.com/x v1.1.0\nreplace example.com/x v1.0.0 => ./third/x"}, "go", "main.go", "example.com/x", true},
		{"LD-4 longer path", map[string]string{"go.mod": "module m\nrequire example.com/x v1.0.0\nrequire example.com/x/sub v1.0.0\nreplace example.com/x => ./third/x"}, "go", "main.go", "example.com/x/sub", true},
		{"LD-4 by a module", map[string]string{"go.mod": "module m\nreplace example.com/x => example.com/fork v1.0.0"}, "go", "main.go", "example.com/x", true},
		{"LD-5", map[string]string{"go.work": "use (\n\t./a\n\t./b\n)", "a/go.mod": "module example.com/a", "b/go.mod": "module example.com/b"}, "go", "a/main.go", "example.com/b/api", false},
		{"LD-6 uv", map[string]string{"pyproject.toml": "[tool.uv.sources]\nmy-dep = { path = \"vendor/dep\" }"}, "pypi", "app/x.py", "my_dep", false},
		{"LD-6 uv workspace", map[string]string{"pyproject.toml": "[tool.uv.sources]\ndep = { workspace = true }"}, "pypi", "x.py", "dep", false},
		{"LD-6 uv list", map[string]string{"pyproject.toml": "[tool.uv.sources]\ndep = [{ path = \"libs/dep\", marker = \"sys_platform == 'linux'\" }, { index = \"cpu\" }]"}, "pypi", "x.py", "dep", false},
		{"LD-6 uv index", map[string]string{"pyproject.toml": "[tool.uv.sources]\ntorch = { index = \"cpu\" }"}, "pypi", "app/x.py", "torch", true},
		{"LD-6 poetry", map[string]string{"pyproject.toml": "[tool.poetry.group.dev.dependencies]\ndep = { path = \"../dep\", develop = true }"}, "pypi", "x.py", "dep", true},
		{"LD-6 poetry inside", map[string]string{"a/pyproject.toml": "[tool.poetry.dependencies]\ndep = { path = \"../dep\" }"}, "pypi", "a/x.py", "dep", false},
		{"LD-6 editable", map[string]string{"requirements-dev.txt": "requests\n-e ./libs/dep[test]  # local"}, "pypi", "x.py", "dep", false},
		{"LD-6 named", map[string]string{"requirements.txt": "dep @ file:libs/x"}, "pypi", "x.py", "dep", false},
		{"LD-U include", map[string]string{"requirements.txt": "-r base/dep\ngit+https://example.com/dep"}, "pypi", "x.py", "dep", true},
	}
	for _, c := range cases {
		sources := map[string][]byte{}
		for p, s := range c.sources {
			sources[p] = []byte(s)
		}
		nodes := map[string]contract.Node{}
		target := facts.External(nodes, c.ecosystem, c.pkg)
		edge := facts.Edge("imports", facts.ID("file", c.file, c.file), target, c.file, contract.Span{StartLine: 1, EndLine: 1})
		gotNodes, gotEdges, at, diagnostics := Drop(sources, []contract.Node{nodes[target]}, []contract.Edge{edge}, 1)
		if at != len(gotEdges) {
			t.Errorf("%s: the place behind the last edge is %d of %d", target, at, len(gotEdges))
		}
		if outside := len(gotEdges) == 1; outside != c.outside || outside != (len(gotNodes) == 1) || outside != (len(diagnostics) == 0) {
			t.Errorf("%s: outside %v, nodes %d, diagnostics %v", c.name, outside, len(gotNodes), diagnostics)
		}
	}
	for _, row := range Rows {
		if !reached[row] {
			t.Errorf("no case reaches %s", row)
		}
	}
}
