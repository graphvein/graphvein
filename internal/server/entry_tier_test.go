package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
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

// ingestTieredEntryFixture is ingestEntryFixture with the synthetic
// inferred records of entrytest.TieredFixtureRecords.
func ingestTieredEntryFixture(t *testing.T, root string, s store.Store) {
	t.Helper()
	ctx := context.Background()
	var stream bytes.Buffer
	opt := index.Options{Repository: entryRepo, Parser: parse.Options{Workers: 1, CacheDir: parsetest.CacheDir(t)}}
	summary, err := index.Emit(ctx, root, s, &stream, opt)
	if err != nil {
		t.Fatal(err)
	}
	out, err := entrytest.WithTieredFixtureRecords(&stream, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := ingest.Stream(ctx, out, store.WithRunOptions(s, store.RunOptions{Settings: summary.Settings.Record()})); err != nil {
		t.Fatal(err)
	}
}

const (
	inferredDebug = "cli_command:go/main.go#newRoot.CLI%20serve%20debug"
	inferredFetch = "mcp_tool:py/entry_py/server.py#TOOL%20fetch"
	// refinedLookup is a fact record with a refinement (row EF-18).
	refinedLookup = "mcp_tool:py/entry_py/server.py#TOOL%20lookup"
)

// tierCases are the goldens of rows EF-31..EF-33.
func tierCases() []apiCase {
	return []apiCase{
		{"api-endpoints-cli-tier-all", entryRepo, "/api/v0/api/endpoints?transport=cli&tier=all"},
		{"api-endpoints-mcp-tier-inferred", entryRepo, "/api/v0/api/endpoints?transport=mcp&scope=all&tier=inferred"},
		{"api-endpoint-cli-inferred", entryRepo, "/api/v0/api/endpoint?id=" + url.QueryEscape(inferredDebug)},
		{"api-flow-mcp-inferred", entryRepo, "/api/v0/api/flow?id=" + url.QueryEscape(inferredFetch)},
		{"api-endpoint-mcp-refined", entryRepo, "/api/v0/api/endpoint?id=" + url.QueryEscape(refinedLookup)},
		{"api-endpoint-mcp-refined-fact", entryRepo, "/api/v0/api/endpoint?id=" + url.QueryEscape(refinedLookup) + "&tier=fact"},
	}
}

// endpointsBody is the part of an endpoints answer the tier checks read.
type endpointsBody struct {
	Tier       string `json:"tier"`
	Transports []struct {
		Transport     string           `json:"transport"`
		Frameworks    []string         `json:"frameworks"`
		EndpointCount *int             `json:"endpoint_count"`
		FactCount     *int             `json:"fact_count"`
		InferredCount *int             `json:"inferred_count"`
		RefinedCount  *int             `json:"refined_count"`
		Endpoints     []map[string]any `json:"endpoints"`
	} `json:"transports"`
	Assumptions []assumptionDoc `json:"assumptions"`
}

// TestEntryTiers checks the two tiers in the API views (rows EF-31..EF-33)
// on both backends: a fact answer (the default) holds fact records and
// fact counts only; inferred and all mark every row and list the
// assumptions with their texts; /endpoint and /flow state the tier and
// assumptions first and refuse a record outside the requested tier; an
// invalid tier is a 400.
func TestEntryTiers(t *testing.T) {
	defer entrypoint.SetTransportsRead(entrypoint.TransportCLI, entrypoint.TransportMCP)()
	backends(t, func(t *testing.T, w, s store.Store) {
		root := entryFixtureRoot(t)
		ingestTieredEntryFixture(t, root, w)
		opt := testOptions(root, s)
		opt.Repository = entryRepo
		read := func(path string) endpointsBody {
			t.Helper()
			rec := get(t, opt, http.MethodGet, path, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s: status %d %s", path, rec.Code, rec.Body.String())
			}
			var body endpointsBody
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			return body
		}
		names := func(rows []map[string]any) []string {
			var out []string
			for _, r := range rows {
				out = append(out, r["name"].(string))
			}
			return out
		}
		// Row EF-31: the default is fact; tier=fact is the same answer.
		for _, path := range []string{"/api/v0/api/endpoints?transport=cli&scope=all", "/api/v0/api/endpoints?transport=cli&scope=all&tier=fact"} {
			b := read(path)
			tr := b.Transports[0]
			if got := names(tr.Endpoints); !slices.Equal(got, []string{"CLI", "CLI serve", "CLI serve api"}) {
				t.Errorf("%s: rows %v", path, got)
			}
			if *tr.EndpointCount != 3 || tr.FactCount != nil || tr.InferredCount != nil || b.Assumptions != nil || b.Tier != "fact" {
				t.Errorf("%s: fact answer carries count %d, fact %v, inferred %v, assumptions %v, tier %q", path, *tr.EndpointCount, tr.FactCount, tr.InferredCount, b.Assumptions, b.Tier)
			}
			for _, r := range tr.Endpoints {
				for _, k := range []string{"tier", "assumes", "version_read", "refinement", "refines"} {
					if _, ok := r[k]; ok {
						t.Errorf("%s: fact row %s carries %s", path, r["name"], k)
					}
				}
			}
		}
		// transport=all (the API page's first read) is fact only too.
		for _, tr := range read("/api/v0/api/endpoints?scope=all").Transports {
			for _, r := range tr.Endpoints {
				if r["tier"] != nil || r["name"] == "CLI serve debug" || r["name"] == "TOOL fetch" {
					t.Errorf("transport=all: row %v in a fact answer", r["name"])
				}
			}
		}
		b := read("/api/v0/api/endpoints?transport=cli&scope=all&tier=all")
		tr := b.Transports[0]
		// Row EF-18: the refined fact record "serve api" is one fact row
		// with its refinement attached, counted in fact_count and
		// refined_count, never as an inferred record.
		if *tr.EndpointCount != 5 || *tr.FactCount != 3 || *tr.InferredCount != 2 || tr.RefinedCount == nil || *tr.RefinedCount != 1 {
			t.Errorf("tier=all counts %d, %d fact, %d inferred, refined %v", *tr.EndpointCount, *tr.FactCount, *tr.InferredCount, tr.RefinedCount)
		}
		var ids []string
		for _, a := range b.Assumptions {
			ids = append(ids, a.ID)
			if text, _ := entrypoint.AssumptionText(a.ID); a.Text != text {
				t.Errorf("assumption %s text %q", a.ID, a.Text)
			}
		}
		if !slices.Equal(ids, []string{"EA-2", "EA-3", "EA-5", "EA-6"}) {
			t.Errorf("tier=all assumptions %v", ids)
		}
		for _, r := range tr.Endpoints {
			switch r["name"] {
			case "CLI export":
				if r["tier"] != "inferred" || r["version_read"] != entrytest.CobraRelease {
					t.Errorf("export row %v", r)
				}
			case "CLI serve debug":
				if r["tier"] != "inferred" || len(r["assumes"].([]any)) != 1 {
					t.Errorf("debug row %v", r)
				}
			case "CLI serve api":
				ref, _ := r["refinement"].(map[string]any)
				if r["tier"] != "fact" || r["assumes"] != nil || !slices.Contains(r["flags"].([]any), any("registered_conditionally")) || ref == nil ||
					ref["tier"] != "inferred" || ref["adds"].(map[string]any)["conditional"] != false || slices.Contains(ref["flags"].([]any), any("registered_conditionally")) {
					t.Errorf("refined row %v", r)
				}
			default:
				if r["tier"] != "fact" || r["assumes"] != nil {
					t.Errorf("fact row %v", r)
				}
			}
		}
		// tier=inferred: the inferred records and the refinements of fact
		// records, told apart by refines (row EF-18).
		mb := read("/api/v0/api/endpoints?transport=mcp&scope=all&tier=inferred")
		if got := names(mb.Transports[0].Endpoints); !slices.Equal(got, []string{"TOOL fetch", "TOOL lookup"}) || !slices.Equal(mb.Transports[0].Frameworks, []string{"fastmcp"}) {
			t.Errorf("mcp inferred rows %v, frameworks %v", got, mb.Transports[0].Frameworks)
		}
		for _, r := range mb.Transports[0].Endpoints {
			refines, _ := r["refines"].(string)
			if (r["name"] == "TOOL lookup") != (refines == refinedLookup) || r["tier"] != "inferred" {
				t.Errorf("inferred answer row %v", r)
			}
			if r["name"] == "TOOL lookup" && (r["handler"] != "function" || r["adds"].(map[string]any)["handler"] != "function") {
				t.Errorf("refinement row %v", r)
			}
		}
		fb := read("/api/v0/api/endpoints?transport=mcp&scope=all")
		if got := names(fb.Transports[0].Endpoints); !slices.Contains(got, "TOOL lookup") || slices.Contains(got, "TOOL fetch") {
			t.Errorf("mcp fact rows %v", got)
		}
		// Row EF-33: one named record; EF-31: an invalid tier.
		for path, want := range map[string]int{
			"/api/v0/api/endpoints?transport=cli&tier=facts":                               http.StatusBadRequest,
			"/api/v0/api/endpoint?id=" + url.QueryEscape(inferredDebug) + "&tier=fact":     http.StatusNotFound,
			"/api/v0/api/flow?id=" + url.QueryEscape(inferredFetch) + "&tier=fact":         http.StatusNotFound,
			"/api/v0/api/endpoint?id=" + url.QueryEscape(inferredDebug) + "&tier=inferred": http.StatusOK,
			"/api/v0/api/endpoint?id=" + url.QueryEscape(inferredDebug) + "&tier=x":        http.StatusBadRequest,
			"/api/v0/api/endpoint?id=" + url.QueryEscape(refinedLookup) + "&tier=fact":     http.StatusOK,
			"/api/v0/api/endpoint?id=" + url.QueryEscape(refinedLookup) + "&tier=inferred": http.StatusOK,
		} {
			if rec := get(t, opt, http.MethodGet, path, nil); rec.Code != want {
				t.Errorf("%s: status %d, want %d: %s", path, rec.Code, want, rec.Body.String())
			}
		}
		for _, tc := range tierCases() {
			rec := get(t, opt, http.MethodGet, tc.path, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s: status %d %s", tc.path, rec.Code, rec.Body.String())
			}
			golden.CheckRoot(t, filepath.Join("testdata", tc.name+".golden.json"), normalizeAPI(t, rec.Body.Bytes()), root)
		}
	})
}

// TestEntryTierHead checks that /endpoint names the tier and the
// assumptions before the endpoint itself (row EF-33): the first keys of
// the answer after the request echo.
func TestEntryTierHead(t *testing.T) {
	defer entrypoint.SetTransportsRead(entrypoint.TransportCLI, entrypoint.TransportMCP)()
	backends(t, func(t *testing.T, w, s store.Store) {
		root := entryFixtureRoot(t)
		ingestTieredEntryFixture(t, root, w)
		opt := testOptions(root, s)
		opt.Repository = entryRepo
		rec := get(t, opt, http.MethodGet, "/api/v0/api/endpoint?id="+url.QueryEscape(inferredDebug), nil)
		body := rec.Body.String()
		tier, endpoint := bytes.Index([]byte(body), []byte(`"tier":"inferred"`)), bytes.Index([]byte(body), []byte(`"endpoint":`))
		assumptions := bytes.Index([]byte(body), []byte(`"assumptions":[{"id":"EA-3"`))
		if tier < 0 || assumptions < 0 || endpoint < 0 || tier > endpoint || assumptions > endpoint {
			t.Errorf("tier %d and assumptions %d not before the endpoint %d: %s", tier, assumptions, endpoint, body)
		}
	})
}

// inferredOnlyRepo is the entry point fixture with only the inferred
// records of entrytest.TieredFixtureRecords: every command and tool holds
// only under assumptions (rows CK10 and CK11).
const inferredOnlyRepo = "entryinferred"

// ingestInferredOnlyFixture indexes the fixture at root as
// inferredOnlyRepo with entrytest.WithInferredOnlyRecords.
func ingestInferredOnlyFixture(t *testing.T, root string, s store.Store) {
	t.Helper()
	ctx := context.Background()
	var stream bytes.Buffer
	opt := index.Options{Repository: inferredOnlyRepo, Parser: parse.Options{Workers: 1, CacheDir: parsetest.CacheDir(t)}}
	summary, err := index.Emit(ctx, root, s, &stream, opt)
	if err != nil {
		t.Fatal(err)
	}
	out, err := entrytest.WithInferredOnlyRecords(&stream)
	if err != nil {
		t.Fatal(err)
	}
	if err := ingest.Stream(ctx, out, store.WithRunOptions(s, store.RunOptions{Settings: summary.Settings.Record()})); err != nil {
		t.Fatal(err)
	}
}

// TestEntryTierComponentKinds checks rows CK8 to CK11: a component whose
// commands and tools are all inferred is not called a command-line
// program or an MCP server in its kinds or counts; it has the kind as
// inferred (CK10, CK11) with the union of the records' assumptions, the
// weakest evidence band and the count in words.
func TestEntryTierComponentKinds(t *testing.T) {
	defer entrypoint.SetTransportsRead(entrypoint.TransportCLI, entrypoint.TransportMCP)()
	backends(t, func(t *testing.T, w, s store.Store) {
		root := entryFixtureRoot(t)
		ingestInferredOnlyFixture(t, root, w)
		sopt := testOptions(root, s)
		sopt.Repository = inferredOnlyRepo
		want := map[string]struct {
			kind, row, text, evidence string
			assumes                   []string
		}{
			"go": {"cli", "CK10", "2 commands, all inferred", "unchecked", []string{"EA-2", "EA-3", "EA-6"}},
			"py": {"mcp_server", "CK11", "1 tool, all inferred", "checked", []string{"EA-4"}},
		}
		for id, w := range want {
			rec := get(t, sopt, http.MethodGet, "/api/v0/architecture/component?id="+id, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("component %s: status %d %s", id, rec.Code, rec.Body.String())
			}
			var body struct {
				Component struct {
					Kinds         []string `json:"kinds"`
					Rows          []string `json:"rows"`
					Visibility    string   `json:"visibility"`
					InferredKinds []struct {
						Kind, Row, Tier, Text, Evidence string
						Assumes                         []string
						Assumptions                     []struct{ ID, Text string }
					} `json:"inferred_kinds"`
				} `json:"component"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			c := body.Component
			if slices.Contains(c.Kinds, "cli") || slices.Contains(c.Kinds, "mcp_server") {
				t.Errorf("component %s: kinds %v from inferred records only", id, c.Kinds)
			}
			if len(c.Kinds) == 0 {
				t.Errorf("component %s: no kinds read (response shape changed?): %s", id, rec.Body.String())
			}
			if len(c.InferredKinds) != 1 {
				t.Fatalf("component %s: inferred kinds %+v", id, c.InferredKinds)
			}
			k := c.InferredKinds[0]
			if k.Kind != w.kind || k.Row != w.row || k.Tier != "inferred" || k.Text != w.text || k.Evidence != w.evidence || !slices.Equal(k.Assumes, w.assumes) || len(k.Assumptions) != len(w.assumes) {
				t.Errorf("component %s: inferred kind %+v, want %+v", id, k, w)
			}
			if !slices.Contains(c.Rows, w.row) || c.Visibility != "shown" {
				t.Errorf("component %s: rows %v visibility %s", id, c.Rows, c.Visibility)
			}
		}
		// The same repository with the fact records is a cli and an MCP
		// server without inferred kinds (the architecture-component-cli
		// golden).
	})
}

// sharedRepo is the repository of testdata/fixtures/entry-shared.
const sharedRepo = "entryshared"

// ingestSharedFixture copies testdata/fixtures/entry-shared, indexes it as
// sharedRepo with entrytest.SharedFixtureRecords and returns its root.
func ingestSharedFixture(t *testing.T, s store.Store) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/entry-shared")); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	var stream bytes.Buffer
	opt := index.Options{Repository: sharedRepo, Parser: parse.Options{Workers: 1, CacheDir: parsetest.CacheDir(t)}}
	summary, err := index.Emit(ctx, root, s, &stream, opt)
	if err != nil {
		t.Fatal(err)
	}
	out, err := entrytest.WithSharedFixtureRecords(&stream)
	if err != nil {
		t.Fatal(err)
	}
	if err := ingest.Stream(ctx, out, store.WithRunOptions(s, store.RunOptions{Settings: summary.Settings.Record()})); err != nil {
		t.Fatal(err)
	}
	return root
}

// Identities of the shared fixture.
const (
	sharedTool   = "mcp_tool:main.go#TOOL%20search_docs"
	sharedSearch = "cli_command:main.go#CLI%20docs%20search"
	sharedFind   = "cli_command:main.go#CLI%20docs%20find"
	sharedDocs   = "cli_command:main.go#CLI%20docs"
	sharedFunc   = "function:main.go#search"
	sharedRoute  = "route:main.go#ANY%20%2Fdocs%2Fsearch"
)

// TestEntrySharesCode checks "Shares code with" (rows EF-34, EF-35) on the
// entry-shared fixture, on both backends: the tool and the route list
// each other and the commands through the service function search, the
// inferred command only as inferred with its own assumption (and, from
// the inferred command, its assumption kept as the endpoint's, never on
// the fact entries), the names users type, a fact answer
// (tier=fact) without it, the depth parameter and its default.
func TestEntrySharesCode(t *testing.T) {
	defer entrypoint.SetTransportsRead(entrypoint.TransportCLI, entrypoint.TransportMCP)()
	backends(t, func(t *testing.T, w, s store.Store) {
		root := ingestSharedFixture(t, w)
		opt := testOptions(root, s)
		opt.Repository = sharedRepo
		type entry struct {
			ID               string          `json:"id"`
			Name             string          `json:"name"`
			Tier             string          `json:"tier"`
			EntryTier        string          `json:"entry_tier"`
			SelfAssumptions  []assumptionDoc `json:"self_assumptions"`
			EntryAssumptions []assumptionDoc `json:"entry_assumptions"`
			Shared           sharedFunction  `json:"shared"`
			StepsFromThis    int             `json:"steps_from_this"`
			StepsFromOther   int             `json:"steps_from_other"`
		}
		read := func(path string) (int, []entry) {
			t.Helper()
			rec := get(t, opt, http.MethodGet, path, nil)
			if rec.Code != http.StatusOK {
				t.Fatalf("%s: status %d %s", path, rec.Code, rec.Body.String())
			}
			var body struct {
				SharesCode struct {
					Depth   int     `json:"depth"`
					Entries []entry `json:"entries"`
				} `json:"shares_code"`
			}
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			return body.SharesCode.Depth, body.SharesCode.Entries
		}
		ids := func(list []entry) []string {
			var out []string
			for _, e := range list {
				out = append(out, e.ID+" "+e.Tier)
			}
			return out
		}
		tool := "/api/v0/api/endpoint?id=" + url.QueryEscape(sharedTool)
		depth, got := read(tool)
		want := []string{sharedRoute + " fact", sharedFind + " inferred", sharedSearch + " fact"}
		if depth != 6 || !slices.Equal(ids(got), want) {
			t.Errorf("tool: depth %d entries %v, want %v", depth, ids(got), want)
		}
		for _, e := range got {
			if e.Shared.ID != sharedFunc || e.StepsFromThis != 2 || e.StepsFromOther != 2 {
				t.Errorf("tool: entry %+v", e)
			}
			if e.ID == sharedFind && (len(e.EntryAssumptions) != 1 || e.EntryAssumptions[0].ID != "EA-3" || e.EntryTier != "inferred" || len(e.SelfAssumptions) != 0) {
				t.Errorf("inferred entry without its own assumption: %+v", e)
			}
			if e.ID != sharedFind && (e.EntryTier != "fact" || len(e.EntryAssumptions) != 0) {
				t.Errorf("fact entry marked inferred: %+v", e)
			}
		}
		// Names as the user types or sees them, never the node's
		// internal name (CLI ..., TOOL ...).
		names := map[string]string{sharedRoute: "ANY /docs/search", sharedFind: "docs-tool docs find", sharedSearch: "docs-tool docs search", sharedTool: "search_docs"}
		for _, e := range got {
			if e.Name != names[e.ID] {
				t.Errorf("tool: entry %s named %q, want %q", e.ID, e.Name, names[e.ID])
			}
		}
		// From the inferred command every pair may share, but its own
		// assumption is the endpoint's (self_assumptions), never an
		// entry's: the fact route, command and tool carry none.
		_, fromFind := read("/api/v0/api/endpoint?id=" + url.QueryEscape(sharedFind))
		if len(fromFind) != 3 {
			t.Errorf("inferred command: entries %v", ids(fromFind))
		}
		for _, e := range fromFind {
			if e.Tier != "inferred" || e.EntryTier != "fact" || len(e.EntryAssumptions) != 0 ||
				len(e.SelfAssumptions) != 1 || e.SelfAssumptions[0].ID != "EA-3" || e.Name != names[e.ID] {
				t.Errorf("inferred command: entry %+v", e)
			}
		}
		if _, got := read(tool + "&tier=fact"); slices.Contains(ids(got), sharedFind+" inferred") || len(got) != 2 {
			t.Errorf("tier=fact entries %v", ids(got))
		}
		if depth, got := read(tool + "&depth=1"); depth != 1 || len(got) != 0 {
			t.Errorf("depth=1: %d %v", depth, ids(got))
		}
		if rec := get(t, opt, http.MethodGet, tool+"&depth=11", nil); rec.Code != http.StatusBadRequest {
			t.Errorf("depth=11: status %d", rec.Code)
		}
		golden.CheckRoot(t, filepath.Join("testdata", "api-endpoint-shares-route.golden.json"),
			normalizeAPI(t, get(t, opt, http.MethodGet, "/api/v0/api/endpoint?id="+url.QueryEscape(sharedRoute), nil).Body.Bytes()), root)
		golden.CheckRoot(t, filepath.Join("testdata", "api-endpoint-shares-inferred.golden.json"),
			normalizeAPI(t, get(t, opt, http.MethodGet, "/api/v0/api/endpoint?id="+url.QueryEscape(sharedFind), nil).Body.Bytes()), root)
	})
}
