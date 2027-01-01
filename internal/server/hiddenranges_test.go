package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/shownhash"
	"github.com/graphvein/graphvein/internal/store"
)

// guessFixture is a repository with two hidden values.
func guessFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	for file, text := range map[string]string{
		"src/two.ts": "export const password = 'zebra7quartz'\nexport const port = 8080\n" + strings.Repeat("export const line = 'plain'\n", 200),
		"app.env":    "DB_PASSWORD=zebra7quartz\nPORT=8080\n",
		"plain.ts":   "export const colour = 'blue'\n",
	} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, file)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, file), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// TestSearchDoesTheSameWorkForEveryGuess: HM-6. A search that guesses a hidden
// text right compares as many lines, and reads as many files, as one that
// guesses wrong. The work is counted, because a clock would pass by luck.
func TestSearchDoesTheSameWorkForEveryGuess(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		root := guessFixture(t)
		indexRoot(t, root, write)
		hidden := hiddenOf(read, "fixture")
		work := func(q TextQuery) (lines int64, made int, found int) {
			t.Helper()
			q.Scope = TextAll
			before, computed := hidden.looked.Load(), hidden.computed
			out, err := SearchText(context.Background(), root, "fixture", read, q)
			if err != nil {
				t.Fatal(err)
			}
			for _, c := range out.ByCategory {
				found += c.Lines
			}
			return hidden.looked.Load() - before, hidden.computed - computed, found
		}
		for _, q := range [][2]TextQuery{
			{{Pattern: "zebra7"}, {Pattern: "zebra8"}},
			{{Pattern: "z"}, {Pattern: "Q"}},
			{{Pattern: "ZEBRA7QUARTZ"}, {Pattern: "zebra7quarts"}},
			{{Pattern: "zeb.a7", Regexp: true}, {Pattern: "zeb.a8", Regexp: true}},
			{{Pattern: "[y-z]ebra", Regexp: true}, {Pattern: "[w-x]ebra", Regexp: true}},
			{{Pattern: "password = '(?:zebra7quartz)", Regexp: true}, {Pattern: "password = '(?:zebra8quartz)", Regexp: true}},
		} {
			right, made, found := work(q[0])
			wrong, madeWrong, foundWrong := work(q[1])
			if right != wrong || found != 0 || foundWrong != 0 || made != 0 || madeWrong != 0 {
				t.Errorf("%q compares %d lines and finds %d, %q compares %d and finds %d; files read for their ranges %d and %d", q[0].Pattern, right, found, q[1].Pattern, wrong, foundWrong, made, madeWrong)
			}
		}
		if _, _, found := work(TextQuery{Pattern: "password"}); found == 0 {
			t.Error("the name of the password is not found")
		}
		// A file changed since the run is read once, by the first search.
		if err := os.WriteFile(filepath.Join(root, "src/two.ts"), []byte("export const password = 'zebra9marble'\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, made, found := work(TextQuery{Pattern: "zebra9"}); made != 1 || found != 0 {
			t.Errorf("the first search of a changed file reads %d files and finds %d", made, found)
		}
		if _, made, _ := work(TextQuery{Pattern: "zebra7"}); made != 0 {
			t.Errorf("the second one reads %d again", made)
		}
	})
}

// TestShownHashes: HM-6. No answer holds the hash of a file's text, and one
// that shows a hidden line says so.
func TestShownHashes(t *testing.T) {
	defer shownhash.Keyed()()
	backends(t, func(t *testing.T, write, read store.Store) {
		root := guessFixture(t)
		indexRoot(t, root, write)
		files, err := read.Nodes(context.Background(), "fixture", store.Query{Kind: "file"})
		if err != nil || len(files) == 0 {
			t.Fatalf("%d files, error %v", len(files), err)
		}
		opt := testOptions(root, read)
		if err := os.WriteFile(filepath.Join(root, "src/two.ts"), []byte("export const password = 'zebra9marble'\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		indexRoot(t, root, write)
		paths := []string{"/api/v0/changes/summary", "/api/v0/changes/items", "/api/v0/changes/items?raw=true", "/api/v0/search?q=two", "/api/v0/openapi", securityPath}
		for _, n := range files {
			paths = append(paths, "/api/v0/source?from=1&id="+url.QueryEscape(n.Identity))
		}
		now, err := read.Nodes(context.Background(), "fixture", store.Query{})
		if err != nil {
			t.Fatal(err)
		}
		keyed := false
		for _, path := range paths {
			rec := get(t, opt, http.MethodGet, path, nil)
			body := rec.Body.String()
			if rec.Code != http.StatusOK {
				t.Errorf("%s: %d %s", path, rec.Code, body)
			}
			keyed = keyed || strings.Contains(body, `"keyed:`)
			for _, n := range append(files, now...) {
				if n.ContentHash != "" && strings.Contains(body, n.ContentHash) {
					t.Errorf("%s holds the hash of %s", path, n.Identity)
				}
			}
		}
		if !keyed {
			t.Error("no answer holds a keyed hash")
		}
		for file, want := range map[string]bool{"src/two.ts": true, "plain.ts": false} {
			for _, n := range now {
				if n.Kind != "file" || n.File != file {
					continue
				}
				var out struct{ Source struct{ Hidden bool } }
				if err := json.Unmarshal(get(t, opt, http.MethodGet, "/api/v0/source?from=1&id="+url.QueryEscape(n.Identity), nil).Body.Bytes(), &out); err != nil || out.Source.Hidden != want {
					t.Errorf("%s: hidden %v, error %v", file, out.Source.Hidden, err)
				}
			}
		}
	})
}
