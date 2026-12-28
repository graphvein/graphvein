package server

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/scan/scantest"
	"github.com/graphvein/graphvein/internal/store"
)

// TestUnreadConfigs: row CR-60. A TypeScript configuration that builds on a
// package outside the repository is a cause of its own, with the imports it
// leaves without a target, and names that package while its file is as indexed.
func TestUnreadConfigs(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := scantest.Checkout(t, "../../testdata/fixtures/tsconfig-outside")
		indexRoot(t, root, w)
		opt := testOptions(root, s)
		page := causesGet(t, opt, unreadCausesPath)
		c := causeByID(t, page.Causes, causeConfigs)
		if c.Title != "1 TypeScript configuration isn't read" || c.Meaning != "3 imports have no target. Links may be missing." || c.Count != 1 || c.All != nil ||
			c.About != "It builds on a package outside the repository whose settings Graphvein doesn't know. So imports that don't start with ./ or ../ have no target in the files it applies to." {
			t.Errorf("the words: %+v", c)
		}
		var rows []string
		for _, g := range c.First.Groups {
			for _, it := range g.Items {
				rows = append(rows, strings.Join([]string{g.Title, g.Code, it.Code, it.Text, it.Right}, "|"))
				if it.Source == "" || it.IDE == nil {
					t.Errorf("no way to look at %s", it.Code)
				}
			}
		}
		if want := []string{
			"||tsconfig.json|It builds on @acme/tsconfig/base.json, which is not in the repository|3 imports",
			"2 files with imports that have no target|ts_structure_unread|src/app.ts||2 imports",
			"2 files with imports that have no target|ts_structure_unread|packages/web/page.ts||1 import",
		}; !reflect.DeepEqual(rows, want) {
			t.Errorf("rows\n got %q\nwant %q", rows, want)
		}
		for _, c := range page.Causes {
			if c.ID == causeSourceInPart {
				t.Errorf("the same imports are in %q too", c.Title)
			}
		}

		if err := os.WriteFile(filepath.Join(root, "tsconfig.json"), []byte(`{"extends": "@other/base"}`), 0o644); err != nil {
			t.Fatal(err)
		}
		if c = causeByID(t, causesGet(t, opt, unreadCausesPath).Causes, causeConfigs); c.Title != "The TypeScript configuration of 2 files isn't read" || !strings.HasPrefix(c.Meaning, "3 imports ") || len(c.First.Groups) != 1 {
			t.Errorf("a configuration that has changed is still named: %+v", c)
		}
	})
}

func TestUnreadConfigWords(t *testing.T) {
	file := func(n string) unreadFile {
		return unreadFile{File: "a.ts", Message: "x (config_unread=" + n + ", dynamic_import=1)"}
	}
	build := func(imports string, configs ...unreadConfig) []pageCause {
		b := &causeBuilder{all: &unreadAll{structure: []unreadFile{file(imports)}, configs: configs}, limit: 10}
		b.configs()
		return b.out
	}
	at := func(list []pageCause) int {
		return slices.IndexFunc(list, func(c pageCause) bool { return c.ID == causeConfigs })
	}
	own := unreadConfig{typescript.UnreadConfig{File: "tsconfig.json", Reason: "circular extends"}, 1}
	generated := unreadConfig{typescript.UnreadConfig{File: "web/tsconfig.json", Extends: "./.out/tsconfig.json"}, 1}
	for _, c := range []struct {
		list  []unreadConfig
		about string
	}{
		{[]unreadConfig{own}, "Each row says why."},
		{[]unreadConfig{generated}, "It builds on settings that are not in the repository"},
		{[]unreadConfig{own, generated}, "Each row says why."},
	} {
		list := build("1", c.list...)
		if got := list[at(list)].About; !strings.HasPrefix(got, c.about) {
			t.Errorf("%+v: %q", c.list, got)
		}
	}
	n := func(n int) *int { return &n }
	// The files, not the imports, decide where it stands: 3 files here.
	for _, c := range []struct{ folder, languages, want int }{{9, 1, 2}, {2, 1, 1}, {9, 9, 3}, {3, 1, 2}} {
		b := &causeBuilder{all: &unreadAll{structure: []unreadFile{file("30"), file("1"), file("2")}, folders: []leftOutFolder{{Counted: true, SourceFiles: n(c.folder)}, {SourceFiles: n(99)}}},
			out: []pageCause{{ID: causeRoutesMissing, Count: 1}, {ID: causeLeftOut, Count: 1}, {ID: causePathsNotOpened, Count: 50}, {ID: causeLanguages, Count: c.languages}}, limit: 10}
		b.configs()
		b.out = append(b.out, pageCause{ID: causeClientCalls, Count: 900})
		b.orderFiles()
		if got := at(b.out); got != c.want || b.out[0].ID != causeRoutesMissing || b.out[4].ID != causePathsNotOpened || b.out[5].ID != causeClientCalls {
			t.Errorf("%+v: %d of %+v", c, got, b.out)
		}
	}
	if text, places := structureText(file("4").Message); text != "Not read: imports made while the program runs" || places != 1 {
		t.Errorf("the rest of the file: %q %d", text, places)
	}
}
