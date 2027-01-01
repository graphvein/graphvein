package index_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/electron"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/store"
)

// electronProjection keeps the records of Electron messages of a snapshot,
// and what their handlers call.
type electronProjection struct {
	Nodes       []contract.Node
	Edges       []contract.Edge
	Diagnostics []contract.Diagnostic
	// NotRead are the files the table of what is not read names for
	// Electron.
	NotRead []string
}

func projectElectron(t *testing.T, s store.Store) electronProjection {
	t.Helper()
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	p := electronProjection{Nodes: []contract.Node{}, Edges: []contract.Edge{}, Diagnostics: []contract.Diagnostic{}, NotRead: []string{}}
	mine := func(identity string) bool { return strings.HasPrefix(identity, "ipc_") }
	for _, n := range snapshot.Nodes {
		if mine(n.Identity) {
			p.Nodes = append(p.Nodes, n)
		}
	}
	for _, e := range snapshot.Edges {
		if mine(e.Source) || mine(e.Target) {
			p.Edges = append(p.Edges, e)
		}
	}
	for _, d := range snapshot.Diagnostics {
		if strings.HasPrefix(d.Code, "electron_") {
			p.Diagnostics = append(p.Diagnostics, d)
		}
		if strings.Contains(d.Message, "Electron (") {
			p.NotRead = append(p.NotRead, d.File)
		}
	}
	return p
}

// TestElectron indexes the fixtures of Electron messages (ADR 0155). An
// unchanged second index must give the same records.
func TestElectron(t *testing.T) {
	out := map[string]electronProjection{}
	for _, project := range []string{"app", "workspace", "unread"} {
		root := t.TempDir()
		if err := os.CopyFS(root, os.DirFS(filepath.Join("../../testdata/fixtures/electron-ipc", project))); err != nil {
			t.Fatal(err)
		}
		s, o := open(t), options(t)
		first, _, _ := emit(t, root, s, o)
		out[project] = projectElectron(t, s)
		second, summary, _ := emit(t, root, s, o)
		if string(first) != string(second) {
			t.Errorf("%s: an unchanged index gives other records", project)
		}
		if summary.Dropped != 0 {
			t.Errorf("%s: dropped %d", project, summary.Dropped)
		}
	}
	golden.Check(t, "../../testdata/fixtures/electron-ipc.golden.json", out)
}

// TestElectronChanges changes one or more files between two runs, in ten
// ways and a few more. A run takes the records of the last one only when they
// rest on none of the changed files; every run must give what a run from
// nothing gives.
func TestElectronChanges(t *testing.T) {
	write := func(t *testing.T, root, file, text string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, file)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, file), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	replace := func(file, old, with string) func(*testing.T, string) {
		return func(t *testing.T, root string) {
			t.Helper()
			data, err := os.ReadFile(filepath.Join(root, file))
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(data), old) {
				t.Fatalf("%s has no %q", file, old)
			}
			write(t, root, file, strings.Replace(string(data), old, with, 1))
		}
	}
	for _, c := range []struct {
		name   string
		change func(*testing.T, string)
		kept   bool
		same   bool
	}{
		{"a file that takes no part", replace("src/lib/sum.ts", "a + b", "b + a"), true, true},
		{"a file that takes no part gets lines", replace("src/lib/sum.ts", "export", "// one\n// two\nexport"), true, true},
		{"a handler's channel", replace("src/main/files.ts", "\"files:", "\"documents:"), false, false},
		{"a constant in a file that never names Electron", replace("src/shared/channels.ts", "\"notes:load\"", "\"notes:read\""), false, false},
		{"lines above a handler", replace("src/main/index.ts", "// Functions with a name", "\n\n// Functions with a name"), false, false},
		{"a page's call", replace("src/page/app.ts", "window.desktop.load(\"1\")", "window.desktop.theme()"), false, false},
		{"a file that takes no part gets a page's call", replace("src/lib/sum.ts", "export", "export const callMore = () => window.desktop.theme();\nexport"), false, false},
		{"a file that takes no part gets a handler", replace("src/lib/sum.ts", "export", "import { ipcMain } from \"electron\";\nipcMain.handle(\"app:missing\", () => 1);\nexport"), false, false},
		{"a file that takes no part changes a list", replace("src/lib/sum.ts", "export", "import { CHANNELS } from \"../shared/channels\";\n(CHANNELS as any).load = \"other\";\nexport"), false, false},
		{"a file that takes no part gets a call of any object", replace("src/lib/sum.ts", "export", "export const more = (bus: any) => bus.handle(\"app:missing\", () => 1);\nexport"), false, true},
		{"a new file", func(t *testing.T, root string) {
			write(t, root, "src/main/more.ts", "import { ipcMain } from \"electron\";\nipcMain.handle(\"app:missing\", () => 1);\n")
		}, false, false},
		{"a file goes", func(t *testing.T, root string) {
			if err := os.Remove(filepath.Join(root, "src/main/files.ts")); err != nil {
				t.Fatal(err)
			}
		}, false, false},
		{"a file that the main file loads", replace("src/lib/start.ts", "export", "// one\nexport"), true, true},
		{"a file that the main file loads gets an import", replace("src/lib/start.ts", "export", "import \"./sum\";\nexport"), false, true},
		{"a manifest", replace("package.json", "\"electron\"", "\"electron-nightly\""), false, true},
		{"tsconfig paths", replace("tsconfig.json", "\"strict\": true", "\"strict\": true, \"paths\": { \"../shared/channels\": [\"./src/lib/sum\"] }"), false, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/electron-ipc/app")); err != nil {
				t.Fatal(err)
			}
			write(t, root, "src/lib/sum.ts", "export const sum = (a: number, b: number) => a + b;\n")
			write(t, root, "src/lib/start.ts", "export const started = true;\n")
			data, err := os.ReadFile(filepath.Join(root, "src/main/index.ts"))
			if err != nil {
				t.Fatal(err)
			}
			write(t, root, "src/main/index.ts", string(data)+"import \"../lib/start\";\n")
			s, o := open(t), options(t)
			emit(t, root, s, o)
			before := projectElectron(t, s)
			c.change(t, root)
			ran := false
			electron.SetTagHook(func(string) { ran = true })
			emit(t, root, s, o)
			electron.SetTagHook(nil)
			if ran == c.kept {
				t.Errorf("the pass ran: %v, want %v", ran, !c.kept)
			}
			after := projectElectron(t, s)
			fresh, fo := open(t), options(t)
			emit(t, root, fresh, fo)
			if want := projectElectron(t, fresh); text(t, after) != text(t, want) {
				t.Errorf("the records differ from those of a run from nothing")
			}
			if (text(t, before) == text(t, after)) != c.same {
				t.Errorf("the records are the same as before: %v, want %v", !c.same, c.same)
			}
			// A third run keeps what the second stored.
			ran = false
			electron.SetTagHook(func(string) { ran = true })
			replace("src/lib/sum.ts", "export", "// again\nexport")(t, root)
			emit(t, root, s, o)
			electron.SetTagHook(nil)
			if again := projectElectron(t, s); text(t, again) != text(t, after) && c.kept {
				t.Error("the third run differs")
			}
			if ran && c.kept {
				t.Error("the third run read all again")
			}
		})
	}
}

func text(t *testing.T, p electronProjection) string {
	t.Helper()
	data, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
