package changes_test

import (
	"context"
	"testing"

	"github.com/graphvein/graphvein/internal/changes"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
)

// TestIPCFramework names the framework of the group of IPC records, by which
// a page calls them channels and messages (ADR 0155). Tauri's have none.
func TestIPCFramework(t *testing.T) {
	const electron = "const { app, ipcMain } = require(\"electron\");\napp.whenReady();\nipcMain.handle(\"save\", () => 1);\n"
	const tauri = "import { invoke } from \"@tauri-apps/api/core\";\nexport const load = () => invoke(\"load\");\n"
	manifest := `{"name":"a","main":"m.js","devDependencies":{"electron":"45"},"dependencies":{"@tauri-apps/api":"2"}}`
	for _, c := range []struct {
		want  string
		files map[string]string
	}{
		{"electron", map[string]string{"m.js": electron}},
		{"", map[string]string{"t.ts": tauri}},
		{"mixed", map[string]string{"m.js": electron, "t.ts": tauri}},
	} {
		backends(t, func(t *testing.T, b backend) {
			ctx := context.Background()
			s, err := b.open(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer s.Close()
			root, cache := t.TempDir(), parsetest.CacheDir(t)
			writeFiles(t, root, map[string]string{"package.json": manifest, "a.js": "export const a = 1;\n"})
			indexInto(t, ctx, s, root, cache)
			writeFiles(t, root, c.files)
			indexInto(t, ctx, s, root, cache)
			got := compare(t, ctx, s, "previous", root)
			for _, g := range got.Summary.Groups {
				if g.Group == changes.GroupIPC && (g.Items == 0 || g.Framework != c.want) {
					t.Errorf("%d records of %q, want %q", g.Items, g.Framework, c.want)
				}
			}
		})
	}
}
