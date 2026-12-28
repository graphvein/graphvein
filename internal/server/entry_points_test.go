package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"

	entrypoint "github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/extract/entry/entrytest"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/ingest"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
	"github.com/graphvein/graphvein/internal/store"
)

// entryRepo is the repository of the T104 EF plumbing fixture.
const entryRepo = "entry"

// entryFixtureRoot copies testdata/fixtures/entry-manifests to a
// temporary repository.
func entryFixtureRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/entry-manifests")); err != nil {
		t.Fatal(err)
	}
	return root
}

// ingestEntryFixture indexes the fixture as repository entry and adds the
// synthetic records to the stream before ingesting it.
func ingestEntryFixture(t *testing.T, root string, s store.Store) {
	t.Helper()
	ctx := context.Background()
	var stream bytes.Buffer
	opt := index.Options{Repository: entryRepo, Parser: parse.Options{Workers: 1, CacheDir: parsetest.CacheDir(t)}}
	summary, err := index.Emit(ctx, root, s, &stream, opt)
	if err != nil {
		t.Fatal(err)
	}
	out, err := entrytest.WithFixtureRecords(&stream, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := ingest.Stream(ctx, out, store.WithRunOptions(s, store.RunOptions{Settings: summary.Settings.Record()})); err != nil {
		t.Fatal(err)
	}
}

// entryCases are the T104 EF goldens.
func entryCases() []apiCase {
	return []apiCase{
		{"api-endpoints-cli", entryRepo, "/api/v0/api/endpoints?transport=cli"},
		{"api-endpoints-mcp", entryRepo, "/api/v0/api/endpoints?transport=mcp&scope=all"},
		{"api-endpoint-cli", entryRepo, "/api/v0/api/endpoint?id=" + url.QueryEscape("cli_command:go/main.go#newRoot.CLI%20serve")},
	}
}

// TestEntryPointGoldens serves the CLI and MCP plumbing (rows EF-20..EF-29;
// CK8 and CK9 are architecture_test.go's cases) from the fixture on both
// backends, as a merged language family would: the fixture's synthetic
// records stand for a family's, so both transports are marked read.
func TestEntryPointGoldens(t *testing.T) {
	defer entrypoint.SetTransportsRead(entrypoint.TransportCLI, entrypoint.TransportMCP)()
	var mu sync.Mutex
	bodies := map[string]map[string]string{}
	backends(t, func(t *testing.T, w, s store.Store) {
		root := entryFixtureRoot(t)
		ingestEntryFixture(t, root, w)
		opt := testOptions(root, s)
		opt.Repository = entryRepo
		got := map[string]string{}
		for _, tc := range entryCases() {
			rec := get(t, opt, http.MethodGet, tc.path, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s: status %d %s", tc.path, rec.Code, rec.Body.String())
			}
			v := normalizeAPI(t, rec.Body.Bytes())
			golden.CheckRoot(t, filepath.Join("testdata", tc.name+".golden.json"), v, root)
			data, err := json.Marshal(v)
			if err != nil {
				t.Fatal(err)
			}
			got[tc.name] = golden.ReplaceRoot(string(data), filepath.ToSlash(root))
		}
		// Row EF-22: the calls view refuses a transport without calls.
		for _, transport := range []string{"cli", "mcp"} {
			if rec := get(t, opt, http.MethodGet, "/api/v0/api/calls?transport="+transport+"&status=linked", nil); rec.Code != http.StatusBadRequest {
				t.Errorf("calls of %s: status %d", transport, rec.Code)
			}
		}
		mu.Lock()
		bodies[filepath.Base(t.Name())] = got
		mu.Unlock()
	})
	if bodies["sqlite"] != nil && bodies["postgres"] != nil {
		for name := range bodies["sqlite"] {
			if bodies["sqlite"][name] != bodies["postgres"][name] {
				t.Errorf("%s: SQLite and Postgres bodies differ", name)
			}
		}
	}
}

// TestEntryNotExtracted is row EF-30: while no language family reads CLI
// commands or MCP tools (the override hides the merged Go family),
// transport=all leaves both out and transport=cli or mcp answers
// not_extracted with a null count and no rows, even with records in the
// store, never a count of 0. With the Go, TypeScript, Python and Rust
// families merged, a repository with code of none of their languages
// answers the same, with the reason naming the languages that are read.
func TestEntryNotExtracted(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := entryFixtureRoot(t)
		ingestEntryFixture(t, root, w)
		opt := testOptions(root, s)
		opt.Repository = entryRepo
		restore := entrypoint.SetTransportsRead()
		defer restore()
		checkEntryTransports(t, opt, []string{"http", "tauri_ipc", "server_action", "rpc"})
		for _, name := range []string{"cli", "mcp"} {
			path := "/api/v0/api/endpoints?transport=" + name + "&scope=all"
			rec := get(t, opt, http.MethodGet, path, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s: status %d %s", path, rec.Code, rec.Body.String())
			}
			golden.CheckRoot(t, filepath.Join("testdata", "api-endpoints-"+name+"-not-extracted.golden.json"), normalizeAPI(t, rec.Body.Bytes()), root)
		}
		restore()

		// The Go, TypeScript, Python and Rust families are merged; a
		// repository without Go, TypeScript, JavaScript, Python or Rust
		// code.
		noGo := t.TempDir()
		if err := os.CopyFS(noGo, os.DirFS("../../testdata/fixtures/entry-manifests")); err != nil {
			t.Fatal(err)
		}
		for _, dir := range []string{"go", "js", "py", "rs"} {
			if err := os.RemoveAll(filepath.Join(noGo, dir)); err != nil {
				t.Fatal(err)
			}
		}
		const repo = "entry-nogo"
		indexRepository(t, noGo, w, repo)
		opt = testOptions(noGo, s)
		opt.Repository = repo
		checkEntryTransports(t, opt, []string{"http", "tauri_ipc", "server_action", "rpc"})
		for _, name := range []string{"cli", "mcp"} {
			path := "/api/v0/api/endpoints?transport=" + name + "&scope=all"
			rec := get(t, opt, http.MethodGet, path, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s: status %d %s", path, rec.Code, rec.Body.String())
			}
			golden.CheckRoot(t, filepath.Join("testdata", "api-endpoints-"+name+"-not-extracted-no-go.golden.json"), normalizeAPI(t, rec.Body.Bytes()), noGo)
		}
	})
}

// TestEntryMixedRepository is row EF-36: a repository with Go,
// JavaScript, Python and Rust code lists its records (here the fixture's
// synthetic ones, which stand for them), counts them in transport=all,
// and, with the Go, TypeScript, Python and Rust families merged, names
// no language its list leaves out (no languages_not_read, not partial).
func TestEntryMixedRepository(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := entryFixtureRoot(t)
		ingestEntryFixture(t, root, w)
		opt := testOptions(root, s)
		opt.Repository = entryRepo
		checkEntryTransports(t, opt, []string{"http", "tauri_ipc", "server_action", "rpc", "cli", "mcp"})
		for _, name := range []string{"cli", "mcp"} {
			path := "/api/v0/api/endpoints?transport=" + name + "&scope=all"
			rec := get(t, opt, http.MethodGet, path, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s: status %d %s", path, rec.Code, rec.Body.String())
			}
			golden.CheckRoot(t, filepath.Join("testdata", "api-endpoints-"+name+"-mixed.golden.json"), normalizeAPI(t, rec.Body.Bytes()), root)
		}
	})
}

// checkEntryTransports checks the transports of transport=all (and of no
// transport parameter).
func checkEntryTransports(t *testing.T, opt Options, want []string) {
	t.Helper()
	for _, path := range []string{"/api/v0/api/endpoints", "/api/v0/api/endpoints?transport=all&scope=all"} {
		rec := get(t, opt, http.MethodGet, path, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s: status %d %s", path, rec.Code, rec.Body.String())
		}
		var body struct {
			Transports []struct {
				Transport string `json:"transport"`
			} `json:"transports"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		var names []string
		for _, tr := range body.Transports {
			names = append(names, tr.Transport)
		}
		if !slices.Equal(names, want) {
			t.Errorf("%s: transports %v, want %v", path, names, want)
		}
	}
}

// TestEntryServerRows keeps the server and web sections of the entry point
// table 1:1 with the code: the server rows with entryServerRows, and every
// web row with a test that names it.
func TestEntryServerRows(t *testing.T) {
	doc := filepath.Join(entrytest.RepoRoot(t), "docs", "contract", "claims", "entry-points.md")
	if got := entrytest.SectionRows(t, doc, "### Server rows"); !slices.Equal(got, entryServerRows) {
		t.Errorf("document server rows %v, code rows %v", got, entryServerRows)
	}
	web, err := os.ReadFile(filepath.Join(entrytest.RepoRoot(t), "web", "src", "sections", "overview", "OverviewSection.test.tsx"))
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range entrytest.SectionRows(t, doc, "### Web rows") {
		if !strings.Contains(string(web), id) {
			t.Errorf("web row %s is named by no web test", id)
		}
	}
	// The API page's CLI and MCP tabs (EF-100..EF-149): every row is named
	// by a test of EntryView.test.tsx, and no test names a row the table
	// does not list.
	tabs, err := os.ReadFile(filepath.Join(entrytest.RepoRoot(t), "web", "src", "sections", "api", "EntryView.test.tsx"))
	if err != nil {
		t.Fatal(err)
	}
	pageRows := entrytest.SectionRows(t, doc, "### API page rows")
	if len(pageRows) == 0 {
		t.Fatal("no API page rows in the document")
	}
	for _, id := range pageRows {
		if !strings.Contains(string(tabs), `"`+id+`:`) {
			t.Errorf("API page row %s is named by no test", id)
		}
	}
	for _, m := range regexp.MustCompile(`"(EF-1[0-4][0-9]):`).FindAllStringSubmatch(string(tabs), -1) {
		if !slices.Contains(pageRows, m[1]) {
			t.Errorf("a web test names %s, which the API page rows do not list", m[1])
		}
	}
}
