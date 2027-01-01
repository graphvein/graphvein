package electron

import (
	"slices"
	"testing"
)

// TestCleanup removes a handler in the function that the registering one gives
// back: the link stays as it is. A removal elsewhere takes the fact from it.
func TestCleanup(t *testing.T) {
	const manifest = `{"main":"main.ts","devDependencies":{"electron":"45.8.1"}}`
	const pre = "import { ipcRenderer } from \"electron\";\nipcRenderer.invoke(\"a\");\n"
	for _, c := range []struct {
		name, main string
		removed    bool
	}{
		{"given back", "function start() {\n  ipcMain.handle(\"a\", () => 1);\n  return () => ipcMain.removeHandler(\"a\");\n}\nstart();\n", false},
		{"channels in a list", "function start(names: string[]) {\n  const made: string[] = [];\n  ipcMain.handle(\"a\", () => 1);\n  made.push(...names);\n  return () => made.forEach((n) => ipcMain.removeHandler(n));\n}\nstart([\"a\"]);\n", false},
		{"at once", "function start() {\n  ipcMain.handle(\"a\", () => 1);\n  ipcMain.removeHandler(\"a\");\n}\nstart();\n", true},
		{"elsewhere", "function start() {\n  ipcMain.handle(\"a\", () => 1);\n}\nfunction stop() {\n  ipcMain.removeHandler(\"a\");\n}\nstart();\nstop();\n", true},
	} {
		r := Link(input(t, map[string]string{"package.json": manifest, "main.ts": "import { ipcMain } from \"electron\";\n" + c.main, "pre.ts": pre}))
		found := false
		for _, n := range r.Nodes {
			list, _ := n.Attributes["assumes"].([]string)
			found = found || slices.Contains(list, AssumeRemoved)
		}
		if found != c.removed || len(r.Edges) == 0 {
			t.Errorf("%s: removed is %v, want %v, %d links", c.name, found, c.removed, len(r.Edges))
		}
	}
}

// TestUnreadRemoval removes handlers under a name that is not read: a fact
// becomes electron_registered, and every link says it.
func TestUnreadRemoval(t *testing.T) {
	const said = " stop.ts:3 removes handlers under a name that Graphvein can't read."
	const registered = "The link assumes that the code at main.ts:4, which registers this handler, runs." + said
	in := map[string]string{
		"package.json": `{"main":"main.ts","devDependencies":{"electron":"45.8.1"}}`,
		"main.ts":      "import { ipcMain } from \"electron\";\nimport { stop } from \"./stop\";\nstop();\nipcMain.handle(\"a\", () => 1);\n",
		"stop.ts":      "import { ipcMain } from \"electron\";\nexport function stop() {\n  ipcMain.removeHandler(process.env.NAME ?? \"\");\n}\n",
		"pre.ts":       "import { contextBridge, ipcRenderer } from \"electron\";\ncontextBridge.exposeInMainWorld(\"api\", { run: () => ipcRenderer.invoke(\"a\") });\n",
		"page.ts":      "window.api.run();\n",
	}
	check := func(want map[string]float64, texts map[string][]string) {
		t.Helper()
		r := Link(input(t, in))
		file := map[string]string{}
		for _, n := range r.Nodes {
			file[n.Identity] = n.File
			if got, _ := n.Attributes["assumption_texts"].([]string); n.Kind == "ipc_call" && !slices.Equal(got, texts[n.File]) {
				t.Errorf("%s says %q, want %q", n.File, got, texts[n.File])
			}
		}
		for _, e := range r.Edges {
			if e.Kind == "invokes_command" && e.Confidence != want[file[e.Source]] {
				t.Errorf("the link from %s has %v, want %v", file[e.Source], e.Confidence, want[file[e.Source]])
			}
		}
	}
	const page = "The link assumes that the page loads the preload script pre.ts, the only one that sets window.api."
	check(map[string]float64{"pre.ts": 0.9, "page.ts": 0.6}, map[string][]string{"pre.ts": {registered}, "page.ts": {page + said}})
	// Every handler of `on` goes: that is read.
	in["main.ts"] = "import { ipcMain } from \"electron\";\nipcMain.on(\"a\", () => 1);\n"
	in["stop.ts"] = "import { ipcMain } from \"electron\";\nipcMain.removeAllListeners();\n"
	in["pre.ts"] = "import { ipcRenderer } from \"electron\";\nipcRenderer.send(\"a\");\n"
	delete(in, "page.ts")
	check(map[string]float64{"pre.ts": 0.3}, map[string][]string{"pre.ts": {"stop.ts:2 removes this listener. The link assumes that it is added when the message is sent."}})
}
