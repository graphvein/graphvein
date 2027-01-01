package electron

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/parse"
)

const fixtures = "../../../testdata/fixtures/electron-ipc"

// input reads the files of a repository into what Link gets.
func input(t *testing.T, files map[string]string) Input {
	t.Helper()
	in := Input{TypeScript: map[string]facts.Facts{}, Sources: map[string][]byte{}}
	for name, source := range files {
		in.Sources[name] = []byte(source)
		in.TypeScript[name] = facts.Facts{Exports: map[string]string{}}
		if !scriptFile(name) {
			continue
		}
		results, err := parse.Batch(context.Background(), []parse.Job{{Language: languageOf(name), Source: []byte(source)}}, parse.Options{})
		if err != nil {
			t.Fatal(err)
		}
		if results[0].Err != nil || results[0].SyntaxError {
			t.Fatalf("%s: %v, syntax error %v", name, results[0].Err, results[0].SyntaxError)
		}
		in.TypeScript[name] = typescript.Extract(name, in.Sources[name], results[0].Root)
	}
	in.Modules = typescript.NewModuleResolver(in.TypeScript, in.Sources)
	return in
}

func fixture(t *testing.T, project string) Input {
	t.Helper()
	files := map[string]string{}
	root := filepath.Join(fixtures, project)
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := os.ReadFile(p)
		rel, _ := filepath.Rel(root, p)
		files[filepath.ToSlash(rel)] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return input(t, files)
}

func attr(n contract.Node, name string) string {
	s, _ := n.Attributes[name].(string)
	return s
}

// linked are the texts "file:line channel" of the handlers each call leads
// to, by the call's node.
func linked(r Result) map[string][]string {
	at := map[string]contract.Node{}
	for _, n := range r.Nodes {
		at[n.Identity] = n
	}
	out := map[string][]string{}
	for _, e := range r.Edges {
		if e.Kind == "invokes_command" {
			to := at[e.Target]
			out[e.Source] = append(out[e.Source], fmt.Sprintf("%s:%d %s", to.File, to.Span.StartLine, attr(to, "command")))
		}
	}
	return out
}

// TestOracle compares the links with what a released Electron does with the
// app fixture: which handler answers each function whose name starts with
// "call" (scripts/oracle/electron-ipc).
func TestOracle(t *testing.T) {
	data, err := os.ReadFile(filepath.Join(fixtures, "oracle", "app.json"))
	if err != nil {
		t.Fatal(err)
	}
	var want struct {
		Calls map[string]struct {
			Hits []struct {
				Channel string
				At      []string
			}
			Failure string
		}
		Heard []struct{ Channel string }
	}
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	r := Link(fixture(t, "app"))
	targets := linked(r)
	// What is said not to be known, with the reason in its status.
	unknown := map[string]string{
		"src/page/app.ts#callBoth": statusSeveral, "src/page/app.ts#callLater": statusBridgeUnread, "src/preload/index.ts#callShell": statusAmbiguous,
	}
	compared, seen := 0, map[string]bool{}
	for _, n := range r.Nodes {
		if n.Kind != "ipc_call" || attr(n, "direction") != "to_main" {
			continue
		}
		owner, _, _ := strings.Cut(n.QualifiedName, ".")
		id := n.File + "#" + owner
		w, ok := want.Calls[id]
		if !ok {
			continue
		}
		seen[id] = true
		if status := unknown[id]; status != "" {
			if attr(n, "status") != status || len(targets[n.Identity]) > 0 {
				t.Errorf("%s: status %q, links %v; want %q and none", id, attr(n, "status"), targets[n.Identity], status)
			}
			continue
		}
		var hits []string
		for _, h := range w.Hits {
			found := ""
			for _, target := range targets[n.Identity] {
				place, channel, _ := strings.Cut(target, " ")
				file, _, _ := strings.Cut(place, ":")
				if channel == h.Channel && (slices.Contains(h.At, place) || slices.ContainsFunc(h.At, func(a string) bool { return strings.HasPrefix(a, file+":") })) && (found == "" || slices.Contains(h.At, place)) {
					found = target
				}
			}
			if found == "" {
				t.Errorf("%s: Electron runs the handler of %s at %v, links %v", id, h.Channel, h.At, targets[n.Identity])
				continue
			}
			if !slices.Contains(hits, found) {
				hits = append(hits, found)
			}
		}
		for _, target := range targets[n.Identity] {
			if !slices.Contains(hits, target) {
				t.Errorf("%s: linked to %s, which Electron does not run", id, target)
			}
		}
		if (w.Failure != "") != (len(w.Hits) == 0) && attr(n, "status") == statusLinked && len(w.Hits) == 0 {
			t.Errorf("%s: linked, but no handler ran", id)
		}
		compared++
	}
	for id, w := range want.Calls {
		if !seen[id] && len(w.Hits) > 0 {
			t.Errorf("%s: no record, but Electron runs %v", id, w.Hits)
		}
	}
	if compared < 24 {
		t.Errorf("compared %d functions, want 24 or more", compared)
	}
	for _, h := range want.Heard {
		found := false
		for id, list := range targets {
			found = found || strings.Contains(id, "updates") && slices.ContainsFunc(list, func(s string) bool { return strings.HasSuffix(s, " "+h.Channel) })
		}
		if !found {
			t.Errorf("the page hears %s, but no message is linked to its listener", h.Channel)
		}
	}
}

// TestElectronContract keeps the code's rows, the claim table and the public
// table the same, and asks that a fixture reaches every row.
func TestElectronContract(t *testing.T) {
	var ids []string
	for _, r := range Contract {
		ids = append(ids, r.ID)
	}
	row := regexp.MustCompile(`(?m)^\| (EL-[A-Z0-9]+) \|`)
	var tables []string
	for _, doc := range []string{"../../../docs/contract/claims/electron-ipc.md", "../../../docs/extract/electron-ipc.md"} {
		data, err := os.ReadFile(doc)
		if err != nil {
			t.Fatal(err)
		}
		var got, lines []string
		for _, line := range strings.Split(string(data), "\n") {
			if m := row.FindStringSubmatch(line); m != nil {
				got, lines = append(got, m[1]), append(lines, line)
			}
		}
		if !slices.Equal(got, ids) {
			t.Errorf("%s lists %v, the code %v", doc, got, ids)
		}
		tables = append(tables, strings.Join(lines, "\n"))
	}
	if tables[0] != tables[1] {
		t.Error("the two tables differ")
	}
	reached := map[string]bool{}
	SetTagHook(func(id string) { reached[id] = true })
	defer SetTagHook(nil)
	for _, project := range []string{"app", "workspace", "unread"} {
		Link(fixture(t, project))
	}
	for _, name := range caseNames(t) {
		Link(input(t, caseFiles(t, name)))
	}
	for _, id := range ids {
		if !reached[id] {
			t.Errorf("no fixture reaches %s", id)
		}
		delete(reached, id)
	}
	for id := range reached {
		t.Errorf("the code reports %s, which is no row", id)
	}
}

// statuses gives every call as "name: status", with its links.
func statuses(r Result) []string {
	targets := linked(r)
	var out []string
	for _, n := range r.Nodes {
		if n.Kind == "ipc_call" {
			text := n.Name + ": " + attr(n, "status")
			for _, to := range targets[n.Identity] {
				text += " " + path.Base(to)
			}
			out = append(out, text)
		}
	}
	return out
}

// TestRefusals checks forms that must not give a link.
func TestRefusals(t *testing.T) {
	const manifest = `{"main":"main.ts","devDependencies":{"electron":"45.8.1"}}`
	for _, c := range []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{"an own object with the same methods", map[string]string{
			"main.ts": "import { app } from \"electron\";\nconst ipcMain = { handle(name: string, run: () => void) {} };\nipcMain.handle(\"a\", () => app.quit());\n",
			"pre.ts":  "import { ipcRenderer } from \"electron\";\nipcRenderer.invoke(\"a\");\n",
		}, []string{"INVOKE a: unmatched"}},
		{"a similar name", map[string]string{
			"main.ts": "import { ipcMain } from \"electron\";\nipcMain.handle(\"note:save\", () => 1);\n",
			"pre.ts":  "import { ipcRenderer } from \"electron\";\nipcRenderer.invoke(\"notes:save\");\nipcRenderer.invoke(\"note:Save\");\n",
		}, []string{"INVOKE note:Save: unmatched", "INVOKE notes:save: unmatched"}},
		{"a name that gets several values", map[string]string{
			"main.ts": "import { ipcMain } from \"electron\";\nipcMain.handle(\"a\", () => 1);\n",
			"pre.ts":  "import { ipcRenderer } from \"electron\";\nlet channel = \"a\";\nif (Math.random() > 1) channel = \"b\";\nipcRenderer.invoke(channel);\n",
		}, []string{"INVOKE channel: dynamic"}},
		{"a table that a statement changes", map[string]string{
			"main.ts": "import { ipcMain } from \"electron\";\nipcMain.handle(\"a\", () => 1);\n",
			"pre.ts":  "import { ipcRenderer } from \"electron\";\nconst names: Record<string, string> = { x: \"a\" };\nnames.x = \"b\";\nipcRenderer.invoke(names.x);\n",
		}, []string{"INVOKE names.x: dynamic"}},
		{"a registrar of the project behind ipcMain's name", map[string]string{
			"register.ts": "import { ipcMain } from \"electron\";\nexport function register(ipc = ipcMain) {\n  ipc.handle(\"a\", () => 1);\n}\n",
			"main.ts":     "import { register } from \"./register\";\nconst kept = new Map();\nregister({ handle: (name: string, run: unknown) => void kept.set(name, run) } as any);\n",
			"pre.ts":      "import { ipcRenderer } from \"electron\";\nipcRenderer.invoke(\"a\");\n",
		}, []string{"INVOKE a: unmatched"}},
		{"two preload scripts with the same name of window", map[string]string{
			"main.ts": "import { ipcMain } from \"electron\";\nipcMain.handle(\"a\", () => 1);\nipcMain.handle(\"b\", () => 2);\n",
			"one.ts":  "import { contextBridge, ipcRenderer } from \"electron\";\ncontextBridge.exposeInMainWorld(\"api\", { run: () => ipcRenderer.invoke(\"a\"), only: () => ipcRenderer.invoke(\"a\") });\n",
			"two.ts":  "import { contextBridge, ipcRenderer } from \"electron\";\ncontextBridge.exposeInMainWorld(\"api\", { run: () => ipcRenderer.invoke(\"b\") });\n",
			"page.ts": "window.api.run();\nwindow.api.only();\n",
		}, []string{"INVOKE a: linked main.ts:2 a", "INVOKE a: linked main.ts:2 a", "INVOKE a: linked main.ts:2 a", "INVOKE window.api.run: several_channels", "INVOKE b: linked main.ts:3 b"}},
		{"a page's own object with the name", map[string]string{
			"main.ts": "import { ipcMain } from \"electron\";\nipcMain.handle(\"a\", () => 1);\n",
			"pre.ts":  "import { contextBridge, ipcRenderer } from \"electron\";\ncontextBridge.exposeInMainWorld(\"api\", { run: () => ipcRenderer.invoke(\"a\") });\n",
			"page.ts": "const api = { run() {} };\napi.run();\n",
		}, []string{"INVOKE a: linked main.ts:2 a"}},
		{"listeners of a message in two scripts", map[string]string{
			"main.ts": "import { BrowserWindow } from \"electron\";\nexport const tell = (w: BrowserWindow) => w.webContents.send(\"a\");\n",
			"one.ts":  "import { ipcRenderer } from \"electron\";\nipcRenderer.on(\"a\", () => {});\n",
			"two.ts":  "import { ipcRenderer } from \"electron\";\nipcRenderer.on(\"a\", () => {});\n",
		}, []string{"SEND a: ambiguous"}},
		{"a listener for every message of a page", map[string]string{
			"main.ts": "import { BrowserWindow } from \"electron\";\nexport const watch = (w: BrowserWindow) => w.webContents.on(\"ipc-message\", (_e, channel) => console.log(channel));\n",
			"pre.ts":  "import { ipcRenderer } from \"electron\";\nipcRenderer.send(\"a\");\nipcRenderer.invoke(\"b\");\n",
		}, []string{"INVOKE b: unmatched", "SEND a: handler_unread"}},
		{"pages of a folder with a script that starts Electron, too", map[string]string{
			"package.json":              `{"private":true}`,
			"apps/desktop/package.json": manifest,
			"apps/desktop/main.ts":      "import { app, ipcMain } from \"electron\";\napp.whenReady();\nipcMain.handle(\"a\", () => 1);\n",
			"apps/desktop/pre.ts":       "import { contextBridge, ipcRenderer } from \"electron\";\ncontextBridge.exposeInMainWorld(\"api\", { run: () => ipcRenderer.invoke(\"a\") });\n",
			"apps/page/package.json":    `{"name":"page"}`,
			"apps/page/measure.ts":      "import { app } from \"electron\";\napp.whenReady();\n",
			"apps/page/page.ts":         "window.api.run();\n",
		}, []string{"INVOKE a: linked main.ts:3 a", "INVOKE a: linked main.ts:3 a"}},
		{"an app of whose code another folder uses a part", map[string]string{
			"package.json":       `{"main":"./out/main/index.js","devDependencies":{"electron":"45.8.1"}}`,
			"src/main/index.ts":  "import { app, ipcMain } from \"electron\";\nimport { log } from \"./log\";\napp.whenReady().then(log);\nipcMain.handle(\"a\", () => 1);\n",
			"src/main/log.ts":    "import { app } from \"electron\";\nexport const log = () => app.getPath(\"logs\");\n",
			"src/preload.ts":     "import { ipcRenderer } from \"electron\";\nipcRenderer.invoke(\"a\");\n",
			"tools/package.json": `{"name":"tools"}`,
			"tools/measure.ts":   "import { BrowserWindow } from \"electron\";\nimport { log } from \"../src/main/log\";\nlog();\nexport const all = () => BrowserWindow.getAllWindows();\n",
		}, []string{"INVOKE a: linked index.ts:4 a"}},
		{"a channel of another app whose code this one uses", map[string]string{
			"package.json":     `{"private":true}`,
			"one/package.json": `{"main":"main.ts","devDependencies":{"electron":"45.8.1"}}`,
			"one/main.ts":      "import { app } from \"electron\";\nimport \"../two/bus\";\napp.whenReady();\n",
			"one/pre.ts":       "import { ipcRenderer } from \"electron\";\nipcRenderer.invoke(\"a\");\n",
			"two/package.json": `{"main":"main.ts","devDependencies":{"electron":"45.8.1"}}`,
			"two/main.ts":      "import { app } from \"electron\";\nimport \"./bus\";\napp.whenReady();\n",
			"two/bus.ts":       "import { ipcMain } from \"electron\";\nipcMain.handle(\"a\", () => 1);\n",
		}, []string{"INVOKE a: app_unknown"}},
		{"one of two closed lists of channels", map[string]string{
			"names.ts": "export const FEW = [\"a\"] as const;\nexport const ALL = [\"a\", \"b\"] as const;\n",
			"main.ts":  "import { ipcMain } from \"electron\";\nimport { start } from \"package\";\nimport { ALL, FEW } from \"./names\";\nconst channels = process.env.ALL ? ALL : FEW;\nstart(channels);\nfor (const c of channels) ipcMain.handle(c, () => 1);\n",
			"pre.ts":   "import { ipcRenderer } from \"electron\";\nipcRenderer.invoke(\"b\");\n",
		}, []string{"INVOKE b: linked main.ts:6 b"}},
		{"a page written as a text", map[string]string{
			"main.ts": "import { BrowserWindow } from \"electron\";\nconst w = new BrowserWindow();\nw.loadURL(\"data:text/html,<script>require('electron').ipcRenderer.on('a', show)</script>\");\nw.webContents.send(\"a\");\n",
		}, []string{"SEND a: handler_unread"}},
		{"a plugin folder beside the only app", map[string]string{
			"package.json":        `{"private":true}`,
			"app/package.json":    manifest,
			"app/main.ts":         "import { app, ipcMain } from \"electron\";\napp.whenReady();\nipcMain.handle(\"a\", () => 1);\nipcMain.handle(\"b\", () => 1);\n",
			"plugin/package.json": `{"name":"plugin"}`,
			"plugin/index.ts":     "import { ipcMain, ipcRenderer } from \"electron\";\nipcRenderer.invoke(\"a\");\nipcRenderer.invoke(\"c\");\nipcMain.handle(\"b\", () => 2);\n",
			"app/pre.ts":          "import { ipcRenderer } from \"electron\";\nipcRenderer.invoke(\"b\");\n",
		}, []string{"INVOKE b: linked main.ts:4 b", "INVOKE a: linked main.ts:3 a", "INVOKE c: app_unknown"}},
		{"the path of Electron's program", map[string]string{
			"main.ts": "import { ipcMain } from \"electron\";\nimport program from \"electron\";\nimport { spawn, fork } from \"node:child_process\";\nspawn(program, [\".\"]);\nfork(\"./a.js\", [], { execPath: program as any });\nipcMain.handle(\"b\", () => 1);\n",
			"pre.ts":  "import { ipcRenderer } from \"electron\";\nipcRenderer.invoke(\"a\");\n",
		}, []string{"INVOKE a: unmatched"}},
		{"Electron itself as another argument of spawn", map[string]string{
			"main.ts": "import * as electron from \"electron\";\nimport { spawn } from \"child_process\";\nspawn(\"node\", electron as any);\n",
			"pre.ts":  "import { ipcRenderer } from \"electron\";\nipcRenderer.invoke(\"a\");\n",
		}, []string{"INVOKE a: handler_unread"}},
		{"a script that Node runs beside the app", map[string]string{
			"package.json":   `{"main":"main.ts","scripts":{"dev":"cd electron && node scripts/dev.ts"},"devDependencies":{"electron":"45.8.1"}}`,
			"main.ts":        "import { ipcMain } from \"electron\";\nipcMain.handle(\"b\", () => 1);\n",
			"scripts/dev.ts": "import program from \"electron\";\nimport \"./made/when-built\";\nprocess.env.ELECTRON ||= program as any;\n",
			"pre.ts":         "import { ipcRenderer } from \"electron\";\nipcRenderer.invoke(\"a\");\n",
		}, []string{"INVOKE a: unmatched"}},
		{"such a script with the name of another file", map[string]string{
			"main.ts":             "import { ipcMain } from \"electron\";\nimport \"./config.js\";\nipcMain.handle(\"b\", () => 1);\n",
			"config.js":           "export const a = 1;\n",
			"tools/dev/config.js": "import program from \"electron\";\nprocess.env.ELECTRON ||= program;\n",
			"note.ts":             "// See `tools/dev/config.js`.\nexport const b = \"next.config.js\";\n",
			"package.json":        `{"main":"main.ts","scripts":{"dev":"bun run --cwd electron config"},"devDependencies":{"electron":"45.8.1"}}`,
			"pre.ts":              "import { ipcRenderer } from \"electron\";\nipcRenderer.invoke(\"a\");\n",
		}, []string{"INVOKE a: unmatched"}},
		{"such a script that other code runs by its path", map[string]string{
			"main.ts":        "import { ipcMain, utilityProcess } from \"electron\";\nutilityProcess.fork(__dirname + \"/scripts/dev.js\");\nipcMain.handle(\"b\", () => 1);\n",
			"scripts/dev.js": "import * as electron from \"electron\";\nimport { start } from \"package\";\nstart(electron);\n",
			"pre.ts":         "import { ipcRenderer } from \"electron\";\nipcRenderer.invoke(\"a\");\n",
		}, []string{"INVOKE a: handler_unread"}},
		{"an import with a word for the bundler", map[string]string{
			"main.ts":   "import { ipcMain } from \"electron\";\nimport worker from \"./worker?modulePath\";\nipcMain.handle(\"b\", () => worker);\n",
			"worker.ts": "export const a = 1;\n",
			"pre.ts":    "import { ipcRenderer } from \"electron\";\nipcRenderer.invoke(\"a\");\n",
		}, []string{"INVOKE a: unmatched"}},
		{"such a script that the app loads", map[string]string{
			"main.ts":        "import { ipcMain } from \"electron\";\nimport \"./scripts/dev\";\nipcMain.handle(\"b\", () => 1);\n",
			"scripts/dev.ts": "import * as electron from \"electron\";\nimport { start } from \"package\";\nstart(electron);\n",
			"pre.ts":         "import { ipcRenderer } from \"electron\";\nipcRenderer.invoke(\"a\");\n",
		}, []string{"INVOKE a: handler_unread"}},
		{"such a script that Electron runs", map[string]string{
			"package.json":   `{"main":"main.ts","scripts":{"start":"electron scripts/dev.ts"},"devDependencies":{"electron":"45.8.1"}}`,
			"main.ts":        "import { ipcMain } from \"electron\";\nipcMain.handle(\"b\", () => 1);\n",
			"scripts/dev.ts": "import * as electron from \"electron\";\nimport { start } from \"package\";\nstart(electron);\n",
			"pre.ts":         "import { ipcRenderer } from \"electron\";\nipcRenderer.invoke(\"a\");\n",
		}, []string{"INVOKE a: handler_unread"}},
		{"such pages where two apps set the name", map[string]string{
			"package.json":           `{"private":true}`,
			"apps/one/package.json":  manifest,
			"apps/one/main.ts":       "import { app, ipcMain } from \"electron\";\napp.whenReady();\nipcMain.handle(\"a\", () => 1);\n",
			"apps/one/pre.ts":        "import { contextBridge, ipcRenderer } from \"electron\";\ncontextBridge.exposeInMainWorld(\"api\", { run: () => ipcRenderer.invoke(\"a\") });\n",
			"apps/two/package.json":  manifest,
			"apps/two/main.ts":       "import { app, ipcMain } from \"electron\";\napp.whenReady();\nipcMain.handle(\"a\", () => 1);\n",
			"apps/two/pre.ts":        "import { contextBridge, ipcRenderer } from \"electron\";\ncontextBridge.exposeInMainWorld(\"api\", { run: () => ipcRenderer.invoke(\"a\") });\n",
			"apps/page/package.json": `{"name":"page"}`,
			"apps/page/measure.ts":   "import { app } from \"electron\";\napp.whenReady();\n",
			"apps/page/page.ts":      "window.api.run();\n",
		}, []string{"INVOKE a: linked main.ts:3 a", "INVOKE a: linked main.ts:3 a"}},
		{"a message to a window in a file that does not name Electron", map[string]string{
			"main.ts": "import { BrowserWindow } from \"electron\";\nimport { tell } from \"./tell\";\ntell(new BrowserWindow());\n",
			"tell.ts": "export const tell = (w: any) => w.webContents.send(\"a\");\n",
			"pre.ts":  "import { ipcRenderer } from \"electron\";\nipcRenderer.on(\"a\", () => {});\n",
		}, []string{"SEND a: linked pre.ts:2 a"}},
		{"a script in a page that may add a listener", map[string]string{
			"main.ts":   "import { BrowserWindow } from \"electron\";\nexport const tell = (w: BrowserWindow) => w.webContents.send(\"a\");\n",
			"page.html": "<script>\nconst { ipcRenderer } = require(\"electron\");\nregister(ipcRenderer);\n</script>\n",
		}, []string{"SEND a: handler_unread"}},
		{"listeners in a chain", map[string]string{
			"main.ts": "import { ipcMain } from \"electron\";\nipcMain.on(\"b\", () => 1).on(\"a\", () => 1);\n",
			"pre.ts":  "import { ipcRenderer } from \"electron\";\nipcRenderer.send(\"a\");\n",
		}, []string{"SEND a: linked main.ts:2 a"}},
		{"ipcMain exported under another name", map[string]string{
			"bus.ts":   "export { ipcMain as bus } from \"electron\";\n",
			"index.ts": "export { bus as main } from \"./bus\";\n",
			"main.ts":  "import { main } from \"./index\";\nmain.handle(\"a\", () => 1);\n",
			"pre.ts":   "import { ipcRenderer } from \"electron\";\nipcRenderer.invoke(\"a\");\n",
		}, []string{"INVOKE a: linked main.ts:2 a"}},
		{"a module that holds ipcMain given away", map[string]string{
			"bus.ts":  "import { ipcMain } from \"electron\";\nexport const bus = ipcMain;\n",
			"main.ts": "import * as all from \"./bus\";\nimport { start } from \"package\";\nstart(all);\n",
			"pre.ts":  "import { ipcRenderer } from \"electron\";\nipcRenderer.invoke(\"a\");\n",
		}, []string{"INVOKE a: handler_unread"}},
		{"ipcMain through arguments and a getter", map[string]string{
			"main.ts": "import { ipcMain } from \"electron\";\nfunction start(_ipc: unknown) {\n  arguments[0].handle(\"a\", () => 1);\n}\nstart(ipcMain);\n",
			"get.ts":  "import { ipcMain } from \"electron\";\nexport class Bus {\n  get ipc() {\n    return ipcMain;\n  }\n}\n",
			"pre.ts":  "import { ipcRenderer } from \"electron\";\nipcRenderer.invoke(\"a\");\nipcRenderer.send(\"a\");\n",
		}, []string{"INVOKE a: handler_unread", "SEND a: handler_unread"}},
		{"a type alone", map[string]string{
			"main.ts": "import type { IpcMain } from \"electron\";\nexport function register(ipc: IpcMain) {\n  ipc.handle(\"a\", () => 1);\n}\n",
			"pre.ts":  "import { ipcRenderer } from \"electron\";\nipcRenderer.invoke(\"a\");\n",
		}, []string{"INVOKE a: handler_unread"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			if c.files["package.json"] == "" {
				c.files["package.json"] = manifest
			}
			if got := statuses(Link(input(t, c.files))); !slices.Equal(got, c.want) {
				t.Errorf("got %q\nwant %q", got, c.want)
			}
		})
	}
}
