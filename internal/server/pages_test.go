package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/pages"
	"github.com/graphvein/graphvein/internal/store"
)

// shopRoot is a copy of the overview page's fixture, indexed as "fixture".
func shopRoot(t *testing.T, s store.Store) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../pages/testdata/shop")); err != nil {
		t.Fatal(err)
	}
	indexRoot(t, root, s)
	return root
}

// TestOverviewPage follows a page through its states: not written, written,
// outdated after an index run, written again, unreadable and ruled out.
func TestOverviewPage(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		root := shopRoot(t, write)
		path := filepath.Join(t.TempDir(), "overview-page.json")
		opt := testOptions(root, read)
		opt.Program = "/opt/graph vein/graphvein"
		opt.PageFile = func(member string) (string, error) {
			if member != "" {
				t.Errorf("member %q", member)
			}
			return path, nil
		}
		handler := NewHandler(opt, testHosts)
		read1 := func(query string) overviewPageResponse {
			t.Helper()
			rec := getFrom(t, handler, overviewPagePath+query)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s: %d %s", query, rec.Code, rec.Body)
			}
			var out overviewPageResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
				t.Fatal(err)
			}
			return out
		}

		got := read1("?package=true")
		if got.State != pageNone || !got.Allowed || got.Written != nil || got.Package == nil || *got.Characters != len([]rune(*got.Package)) {
			t.Fatalf("%+v", got)
		}
		if want := pages.Instruction(pages.Program(opt.Program), pages.Folder(root)); *got.Instruction != want {
			t.Errorf("%s", *got.Instruction)
		}
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Error("a GET wrote the page file")
		}

		file := pages.File{Path: path, Repository: "fixture", Now: fixedNow}
		submit := func(text string) {
			t.Helper()
			src, err := PageSource(opt, "fixture")
			if err != nil {
				t.Fatal(err)
			}
			p, err := pages.Build(t.Context(), src)
			if err != nil {
				t.Fatal(err)
			}
			if err := file.HandOut(p); err != nil {
				t.Fatal(err)
			}
			number := func(kind, name string) string {
				for id, place := range p.Places {
					if place.Kind == kind && place.Name == name {
						return id
					}
				}
				t.Fatalf("no %s %s in\n%s", kind, name, p.Text)
				return ""
			}
			answer := fmt.Sprintf(`{"form": 1, "package": %q, "sections": [
				{"id": "start", "statements": [{"text": "Read `+"`createOrder`"+` first.", "refs": [%q, %q]}]},
				{"id": "purpose", "statements": [{"text": %q, "refs": [%q]}]}]}`, p.ID,
				number("code", "createOrder"), number("document", "docs/orders.md"), text, number("part", "orders-service"))
			if _, err := file.Submit([]byte(answer), "Codex", ""); err != nil {
				t.Fatalf("%v %+v", err, err)
			}
		}
		submit("`orders-service` takes orders with 3 routes.")
		// The time of the run and the folder change with every test.
		page := read1("")
		page.Index, page.Instruction = nil, nil
		golden.CheckRoot(t, "testdata/overview-page.golden.json", page, root)
		// The lines of a document come with the page that refers to them, as
		// they stand on the disk, and leave it when they changed.
		ref := page.Sections[1].Statements[0].Refs[1]
		if len(page.Documents) != 1 || ref.Document == nil || *ref.Document != 0 || page.Documents[0].File != "docs/orders.md" || page.Documents[0].FirstLine != *ref.Line {
			t.Errorf("%+v %+v", ref, page.Documents)
		}
		if page.Sections[1].Statements[0].Refs[0].Document != nil {
			t.Error("a function refers to a document")
		}
		orders := filepath.Join(root, "docs", "orders.md")
		before, err := os.ReadFile(orders)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(orders, []byte(strings.ReplaceAll(string(before), "order", "ORDER")), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := read1(""); len(got.Documents) != 0 || got.Sections[1].Statements[0].Refs[1].Document != nil || got.Sections[1].Statements[0].Refs[1].State != pages.Changed {
			t.Errorf("%+v", got)
		}
		if err := os.WriteFile(orders, before, 0o644); err != nil {
			t.Fatal(err)
		}
		// Whether there is a page is answered without making the package.
		if got := read1("?only=state"); got.State != pageWritten || !got.Allowed || got.Written == nil || got.Characters != nil || got.Instruction != nil || len(got.Sections) != 0 {
			t.Errorf("%+v", got)
		}

		app := filepath.Join(root, "services", "orders", "src", "app.ts")
		data, err := os.ReadFile(app)
		if err != nil {
			t.Fatal(err)
		}
		text := strings.Replace(string(data), "// Stores the order first", "app.delete('/api/orders/:id', showOrder);\n\n// Stores the order first", 1)
		if err := os.WriteFile(app, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := read1(""); got.Changed != 0 {
			t.Errorf("marked before the index was made again: %+v", got.Sections)
		}
		indexRoot(t, root, write)
		got = read1("")
		if got.Changed != 1 || got.Total != 2 || *got.Sections[0].Statements[0].Reason != "orders-service now has 4 routes; it had 3 when this was written." || got.Sections[1].Statements[0].State != pages.Current {
			t.Errorf("%+v", got)
		}
		if len(got.Reasons) != 1 || got.Reasons[0].Statements != 1 || got.Reasons[0].Text != *got.Sections[0].Statements[0].Reason {
			t.Errorf("%+v", got.Reasons)
		}
		if line := *got.Sections[1].Statements[0].Refs[0].Line; line != 24 {
			t.Errorf("createOrder is linked at line %d", line)
		}

		submit("`orders-service` takes orders with 4 routes.")
		if got := read1(""); got.Changed != 0 || !got.HasPrevious {
			t.Errorf("%+v", got)
		}
		if got := read1("?version=previous"); !strings.Contains(got.Sections[0].Statements[0].Text, "3 routes") || got.Changed != 1 {
			t.Errorf("%+v", got)
		}
		for _, query := range []string{"?version=older", "?package=yes", "?only=page"} {
			if rec := getFrom(t, handler, overviewPagePath+query); rec.Code != http.StatusBadRequest {
				t.Errorf("%s: %d", query, rec.Code)
			}
		}

		opt.PageLeftAside = func() string { return filepath.Join(root, ".graphvein", "overview-page.json") }
		rec := getFrom(t, NewHandler(opt, testHosts), overviewPagePath)
		if want := `"left_aside":".graphvein/overview-page.json was left aside: Graphvein shows only pages that were handed in on this computer."`; !strings.Contains(rec.Body.String(), want) {
			t.Errorf("%s", rec.Body)
		}
		if err := os.WriteFile(path, []byte("{"), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := read1(""); got.State != pageUnreadable || !strings.HasPrefix(*got.Reason, "The page in overview-page.json cannot be read (line 1: invalid JSON).") || len(got.Sections) != 0 || got.Instruction == nil || got.NoInstruction != nil {
			t.Errorf("%+v", got)
		}
		// A newer version's file is not replaced, so no page is asked for.
		if err := os.WriteFile(path, []byte(`{"format": 9}`), 0o600); err != nil {
			t.Fatal(err)
		}
		if got := read1(""); got.State != pageUnreadable || got.Instruction != nil || *got.NoInstruction != "Your agent can write a new page once "+path+" is moved away." {
			t.Errorf("%+v", got)
		}
		if err := os.WriteFile(filepath.Join(root, "graphvein.yaml"), []byte("version: 1\nrepository: fixture\nunderstanding: {allow: off}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if got := read1(""); got.Allowed || got.Instruction != nil || !strings.Contains(*got.Reason, "graphvein.yaml line 3 rules out") {
			t.Errorf("%+v", got)
		}
	})
}

// TestOverviewPageNotIndexed: nothing is handed out without an index.
func TestOverviewPageNotIndexed(t *testing.T) {
	backends(t, func(t *testing.T, _, read store.Store) {
		opt := testOptions(t.TempDir(), read)
		var got overviewPageResponse
		rec := getFrom(t, NewHandler(opt, testHosts), overviewPagePath)
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || rec.Code != http.StatusOK || got.State != pageNone || got.Index != nil || got.Instruction != nil || got.Characters != nil || *got.NoInstruction != "This server has no place to keep an overview page." {
			t.Errorf("%d %s %v", rec.Code, rec.Body, err)
		}
	})
}

func getFrom(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Host = testHost
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// TestOverviewPageWithoutIndex: a page that was written stays known when the
// index is gone.
func TestOverviewPageWithoutIndex(t *testing.T) {
	backends(t, func(t *testing.T, _, read store.Store) {
		path := filepath.Join(t.TempDir(), "overview-page.json")
		page := `{"format": 1, "repository": "fixture", "handed_out": [], "page": {"package": "5f0c1a2b", "at": "2026-11-03T14:40:00Z", "agent": "Codex", "model": "", "known": [],
			"places": {"p1": {"kind": "part", "key": "part:.", "name": "orders"}},
			"sections": [{"id": "purpose", "statements": [{"text": "It takes orders.", "refs": ["p1"]}]}]}}`
		if err := os.WriteFile(path, []byte(page), 0o600); err != nil {
			t.Fatal(err)
		}
		opt := testOptions(t.TempDir(), read)
		opt.PageFile = func(string) (string, error) { return path, nil }
		var got overviewPageResponse
		rec := getFrom(t, NewHandler(opt, testHosts), overviewPagePath)
		if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil || got.State != pageWritten || got.Written == nil || got.Index != nil || len(got.Sections) != 0 || got.Instruction != nil || *got.NoInstruction != "Your agent can write a page once fixture is indexed." {
			t.Errorf("%d %s %v", rec.Code, rec.Body, err)
		}
	})
}
