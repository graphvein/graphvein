package server

import (
	"encoding/json"
	"net/http"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/store"
)

const notReadTable = "../../docs/extract/frameworks-not-read.md"

// TestNotReadServerContract keeps notReadRows equal to the server rows of
// the claim table, in order, and checks that each names a test that
// exists in this package.
func TestNotReadServerContract(t *testing.T) {
	data, err := os.ReadFile(notReadTable)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	start := strings.Index(text, "\n## Server rows\n")
	if start < 0 {
		t.Fatal("no server rows")
	}
	var doc []string
	for _, line := range strings.Split(text[start:], "\n") {
		if strings.HasPrefix(line, "| FN-S") {
			doc = append(doc, strings.TrimSpace(strings.Split(line, "|")[1]))
		}
	}
	var code []string
	for _, r := range notReadRows {
		code = append(code, r.ID)
	}
	if !reflect.DeepEqual(doc, code) {
		t.Errorf("table rows %v, code rows %v", doc, code)
	}
	src, err := os.ReadFile("notread_test.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range notReadRows {
		if !strings.Contains(string(src), "func "+r.Test+"(") {
			t.Errorf("row %s names test %s, which does not exist", r.ID, r.Test)
		}
	}
}

// TestNotReadServerKnown is row FN-S1.
func TestNotReadServerKnown(t *testing.T) {
	run := func(name, version string) *lastRun {
		return &lastRun{Indexer: contract.Indexer{Name: name, Version: version}}
	}
	for _, c := range []struct {
		last   *lastRun
		known  bool
		reason string
	}{
		{nil, false, reasonNotIndexed},
		{run("other", "extractors-70"), false, reasonExternalIndexer},
		{run(builtinIndexer, "dev"), false, reasonVersionUnreadable},
		{run(builtinIndexer, "extractors-064"), false, reasonVersionUnreadable},
		{run(builtinIndexer, "extractors-64"), false, reasonBeforePass},
		// T104: a run of extractors-65 read three of the five areas.
		{run(builtinIndexer, "extractors-65"), false, reasonBeforePass},
		{run(builtinIndexer, "extractors-66"), true, ""},
		{run(builtinIndexer, "extractors-120"), true, ""},
	} {
		known, reason := notReadKnown(c.last)
		if known != c.known || reason != c.reason {
			t.Errorf("%+v: known %v reason %q", c.last, known, reason)
		}
	}
	// Malformed entries are not shown (row FN-SD).
	got := notReadEntries([]any{
		map[string]any{"package": "hono", "framework": "Hono", "area": "http_routes"},
		map[string]any{"package": "x", "framework": "X", "area": "graphql"},
		map[string]any{"package": "", "framework": "Y", "area": "orm"},
		map[string]any{"package": "z", "framework": 3, "area": "orm"},
		"text",
	})
	if len(got) != 1 || got[0].Package != "hono" {
		t.Errorf("entries %v", got)
	}
	if notReadEntries("not a list") != nil {
		t.Error("a non-list value has entries")
	}
}

// TestNotReadServerItems indexes the frameworks-not-read fixture and
// checks the architecture answer's frameworks_not_read in both scopes
// against the golden (rows FN-S2..FN-S5): grouped per framework, the
// test-scope manifest only under scope=all, no import or use claimed.
func TestNotReadServerItems(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := t.TempDir()
		if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/frameworks-not-read")); err != nil {
			t.Fatal(err)
		}
		indexRoot(t, root, w)
		opt := testOptions(root, s)
		out := map[string]any{}
		for _, scope := range []string{"production", "all"} {
			rec := get(t, opt, http.MethodGet, "/api/v0/architecture?scope="+scope, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s: %d %s", scope, rec.Code, rec.Body.String())
			}
			var body map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			out[scope] = body["frameworks_not_read"]
		}
		golden.Check(t, "testdata/architecture-frameworks-not-read.golden.json", out)
		raw, _ := json.Marshal(out)
		for _, word := range []string{"import", "used", "uses"} {
			if strings.Contains(string(raw), `"`+word) {
				t.Errorf("the answer has a key or value starting with %q", word)
			}
		}
	})
}
