package server

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/helpkind"
	"github.com/graphvein/graphvein/internal/store"
)

// TestLeaveOutHoldsOnlyOutput indexes a server with one bundle deep in its own
// folder, a folder of bundles and one of versioned documentation (rows HR-29 and
// HR-30): no line that is offered takes out a file that doesn't look like
// build output, and the text counts every file it takes out.
func TestLeaveOutHoldsOnlyOutput(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		root := t.TempDir()
		for p, text := range map[string]string{
			"package.json":                           `{"name":"x","dependencies":{"express":"4.21.1"}}`,
			"server/core/app.js":                     "const app = require('express')();\napp.get('/x', (req, res) => res.json([]));\napp.listen(1);\n",
			"server/core/public/menu/menu.min.js":    "function a(){}\n",
			"server/core/public/menu/menu.js":        "function menu() {}\n",
			"assets/js/one.min.js":                   "function b(){}\n",
			"assets/js/more/two.min.js":              "function c(){}\n",
			"site/versioned_docs/version-1/intro.md": "# One\n",
			"site/versioned_docs/version-2/intro.md": "# Two\n",
			"rag/ingest/chunks/split.py":             "def split(text):\n    return text\n",
			"rag/ingest/chunks/join.py":              "def join(parts):\n    return parts\n",
			"web/[id]/w.min.js":                      "function w(){}\n",
			"web/i/page.js":                          "export const i = 1;\n",
			"site/src/index.js":                      "export const site = 1;\n",
		} {
			if err := os.MkdirAll(filepath.Join(root, filepath.Dir(p)), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(root, p), []byte(text), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		hs := newHelpServerAt(t, root, write, read)
		files, err := read.Files(context.Background(), "fixture")
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]helpkind.Question{}
		for _, q := range hs.questions("").Questions.Items {
			if q.Kind != helpkind.IgnoreFolder {
				continue
			}
			got[q.Key] = q
			gone := 0
			for _, f := range files {
				if f.Path == q.Key || strings.HasSuffix(q.Key, "/") && strings.HasPrefix(f.Path, q.Key) {
					gone++
					if !bundleName.MatchString(f.Path) {
						t.Errorf("the line /%s takes out %s", q.Key, f.Path)
					}
				}
			}
			if q.Gain.Parts["files"] != gone {
				t.Errorf("%s: says %d files, the line takes out %d", q.Key, q.Gain.Parts["files"], gone)
			}
		}
		if q := got["web/[id]/"]; q.Question != "Should Graphvein leave out `web/[id]/`? Its only file looks like a bundled file (.min.js, chunks/, _next/static/)." {
			t.Errorf("one file: %q", q.Question)
		}
		_, brackets, _ := hs.preview(`{"kind":"ignore_folder","key":"web/[id]/","preset":"yes"}`)
		if brackets.Text == nil || *brackets.Text != "/web/\\[id]/\n" {
			t.Errorf("preview %+v", brackets)
		}
		if len(got) != 4 {
			t.Fatalf("questions %v", got)
		}
		single := got["server/core/public/menu/menu.min.js"]
		if single.Question != "Should Graphvein leave out `server/core/public/menu/menu.min.js`? It looks like a bundled file (.min.js, chunks/, _next/static/)." || single.Answer.Result != "the next index run skips server/core/public/menu/menu.min.js and no other file" {
			t.Errorf("single file: %q, %q", single.Question, single.Answer.Result)
		}
		if q := got["assets/js/"]; q.Question != "Should Graphvein leave out `assets/js/`? Its 2 files look like bundled files (.min.js, chunks/, _next/static/)." {
			t.Errorf("folder: %q", q.Question)
		}
		if q := got["site/versioned_docs/"]; q.Answer.Result != "the next index run skips the 2 files in site/versioned_docs/" {
			t.Errorf("documentation: %q", q.Answer.Result)
		}
		_, p, _ := hs.preview(`{"kind":"ignore_folder","key":"server/core/public/menu/menu.min.js","preset":"yes"}`)
		if p.Text == nil || *p.Text != "/server/core/public/menu/menu.min.js\n" {
			t.Errorf("preview %+v", p)
		}
	})
}
