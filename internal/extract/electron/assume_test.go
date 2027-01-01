package electron

import (
	"strings"
	"testing"
)

// TestAssumptionsOfSeveralHandlers sends one message to two listeners, of
// which one is registered when its module loads and the other by code whose
// way was not read. Each link has its own assumptions, and a text says which
// handler it is about.
func TestAssumptionsOfSeveralHandlers(t *testing.T) {
	files := map[string]string{
		"package.json": `{"main":"main.ts","devDependencies":{"electron":"45.8.1"}}`,
		"main.ts":      "import { app, ipcMain } from \"electron\";\nimport \"./late\";\napp.on(\"activate\", () => {\n  ipcMain.on(\"close\", () => 1);\n});\n",
		"late.ts":      "import { ipcMain } from \"electron\";\nipcMain.on(\"close\", () => 2);\n",
		"pre.ts":       "import { ipcRenderer } from \"electron\";\nipcRenderer.send(\"close\");\n",
	}
	check := func(r Result, want map[string]float64, texts string) {
		t.Helper()
		place := map[string]string{}
		said := ""
		for _, n := range r.Nodes {
			place[n.Identity] = n.File
			if list, ok := n.Attributes["assumption_texts"].([]string); ok {
				said += strings.Join(list, "|")
			}
		}
		if said != texts {
			t.Errorf("the texts are %q, want %q", said, texts)
		}
		for _, e := range r.Edges {
			if e.Kind != "invokes_command" {
				continue
			}
			if c, ok := want[place[e.Target]]; !ok || c != e.Confidence || (e.Provenance == "fact") != (c == 1) {
				t.Errorf("the link to %s is %s with %v, want %v", place[e.Target], e.Provenance, e.Confidence, c)
			}
			delete(want, place[e.Target])
		}
		if len(want) > 0 {
			t.Errorf("no link to %v", want)
		}
	}
	check(Link(input(t, files)), map[string]float64{"late.ts": 1, "main.ts": 0.9},
		"The link to the handler at main.ts:4 assumes that the code at main.ts:4, which registers this handler, runs.")
	// From a page both also assume the preload script: the lowest counts.
	files["pre.ts"] = "import { contextBridge, ipcRenderer } from \"electron\";\ncontextBridge.exposeInMainWorld(\"api\", { close: () => ipcRenderer.send(\"close\") });\n"
	files["page.ts"] = "window.api.close();\n"
	var of Result
	r := Link(input(t, files))
	pages := map[string]bool{}
	for _, n := range r.Nodes {
		if n.File == "page.ts" {
			pages[n.Identity] = true
		}
		if n.File != "pre.ts" {
			of.Nodes = append(of.Nodes, n)
		}
	}
	for _, e := range r.Edges {
		if pages[e.Source] {
			of.Edges = append(of.Edges, e)
		}
	}
	check(of, map[string]float64{"late.ts": 0.6, "main.ts": 0.6},
		"The link assumes that the page loads the preload script pre.ts, the only one that sets window.api.|The link to the handler at main.ts:4 assumes that the code at main.ts:4, which registers this handler, runs.")
	// With one handler the text needs no name.
	delete(files, "late.ts")
	files["main.ts"] = strings.Replace(files["main.ts"], "import \"./late\";\n", "", 1)
	files["pre.ts"] = "import { ipcRenderer } from \"electron\";\nipcRenderer.send(\"close\");\n"
	delete(files, "page.ts")
	check(Link(input(t, files)), map[string]float64{"main.ts": 0.9},
		"The link assumes that the code at main.ts:3, which registers this handler, runs.")
}
