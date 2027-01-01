package electron

import (
	"slices"
	"testing"
)

// TestUncalled says that nothing calls a function only where nothing outside
// of tests names it.
func TestUncalled(t *testing.T) {
	const head = "import { ipcMain } from \"electron\";\n"
	for _, c := range []struct {
		name  string
		files map[string]string
		want  string
	}{
		{"exported and never named", map[string]string{"main.ts": head + "export function unused() {\n  ipcMain.handle(\"a\", () => 1);\n}\n"}, AssumeUncalled},
		{"called by a test only", map[string]string{"main.ts": head + "export function unused() {\n  ipcMain.handle(\"a\", () => 1);\n}\n", "main.test.ts": "import { unused } from \"./main\";\nunused();\n"}, AssumeUncalled},
		{"imported, not called", map[string]string{"main.ts": head + "import { start } from \"./start\";\nipcMain.handle(\"b\", () => 1);\n", "start.ts": head + "export function start() {\n  ipcMain.handle(\"a\", () => 1);\n}\n"}, AssumeUncalled},
		{"inside another function", map[string]string{"main.ts": head + "function start() {\n  function inner() {\n    ipcMain.handle(\"a\", () => 1);\n  }\n}\nstart();\n"}, AssumeUncalled},
		{"handed on", map[string]string{"main.ts": head + "import { app } from \"electron\";\nfunction start() {\n  ipcMain.handle(\"a\", () => 1);\n}\napp.on(\"activate\", start);\n"}, AssumeRegistered},
		{"called on a module that is handed on", map[string]string{
			"main.ts":  head + "import { run } from \"./run\";\nimport(\"./hub\").then((hub) => run({ hub }));\n",
			"hub.ts":   "export { start } from \"./start\";\n",
			"start.ts": head + "export function start() {\n  ipcMain.handle(\"a\", () => 1);\n}\n",
			"run.ts":   "export function run(all: any) {\n  all.hub.start();\n}\n",
		}, AssumeRegistered},
		{"a method called on something unread", map[string]string{"main.ts": head + "class Bus {\n  start() {\n    ipcMain.handle(\"a\", () => 1);\n  }\n}\nimport { make } from \"package\";\nmake(Bus).start();\n"}, AssumeRegistered},
		{"a method that nothing names", map[string]string{"main.ts": head + "class Bus {\n  start() {\n    ipcMain.handle(\"a\", () => 1);\n  }\n}\nnew Bus();\n"}, AssumeUncalled},
	} {
		c.files["package.json"] = `{"main":"main.ts","devDependencies":{"electron":"45.8.1"}}`
		c.files["pre.ts"] = "import { ipcRenderer } from \"electron\";\nipcRenderer.invoke(\"a\");\n"
		var got []string
		for _, n := range Link(input(t, c.files)).Nodes {
			list, _ := n.Attributes["assumes"].([]string)
			got = append(got, list...)
		}
		if !slices.Equal(got, []string{c.want}) {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// TestOutwards visits every script once, the nearest folders first.
func TestOutwards(t *testing.T) {
	l := &linker{in: Input{Sources: map[string][]byte{}}}
	for _, f := range []string{"a.ts", "src/b.ts", "src/main/c.ts", "src/main/d/e.ts", "src/main-x/f.ts", "src/main0.ts", "src/z.ts", "test/g.ts", "note.md"} {
		l.in.Sources[f] = nil
	}
	for file, want := range map[string][]string{
		"src/main/c.ts":   {"src/main/c.ts", "src/main/d/e.ts", "src/b.ts", "src/main-x/f.ts", "src/main0.ts", "src/z.ts", "a.ts", "test/g.ts"},
		"src/main/d/e.ts": {"src/main/d/e.ts", "src/main/c.ts", "src/b.ts", "src/main-x/f.ts", "src/main0.ts", "src/z.ts", "a.ts", "test/g.ts"},
		"a.ts":            {"a.ts", "src/b.ts", "src/main-x/f.ts", "src/main/c.ts", "src/main/d/e.ts", "src/main0.ts", "src/z.ts", "test/g.ts"},
	} {
		var got []string
		l.outwards(file, func(f string) bool {
			got = append(got, f)
			return true
		})
		if !slices.Equal(got, want) {
			t.Errorf("from %s: %q, want %q", file, got, want)
		}
	}
}
