package mcp

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/graphvein/graphvein/internal/config"
	entrypoint "github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/projectlink"
	"github.com/graphvein/graphvein/internal/scan/scantest"
	"github.com/graphvein/graphvein/internal/store"
)

const (
	changeFixture  = "../../testdata/fixtures/change-impact"
	heroTable      = "table:models/app/models.py#Hero"
	itemsTable     = "table:db/migrations/0001_items.sql#items"
	formatRow      = "function:server/items.ts#formatRow"
	projectFixture = "../../testdata/fixtures/projectimpact"
	usersManifest  = "version: 1\nname: users\nmembers:\n  - repository: frontend\n    path: frontend\n  - repository: backend\n    path: backend\n"
	usersRoute     = "route:src/server.ts#GET%20%2Ft022b7%2Fusers"
	usersHandler   = "function:src/server.ts#listUsers"
	tieRoute       = "route:server/app.ts#GET%20%2Ft016d-tie"
)

// toolCall is one tools/call of a golden session.
type toolCall struct {
	Name      string         `json:"name"`
	Arguments map[string]any `json:"arguments"`
}

// exchange is one recorded tools/call: the call, isError and the envelope.
type exchange struct {
	Call     toolCall `json:"call"`
	IsError  bool     `json:"is_error"`
	Envelope any      `json:"envelope"`
}

// transcript is a golden session: the initialize result, the tool list
// and every call.
type transcript struct {
	Initialize any        `json:"initialize"`
	Tools      any        `json:"tools"`
	Calls      []exchange `json:"calls"`
}

// runSession runs calls in one session and returns the transcript. It
// checks that the text block is the same JSON as structuredContent (D5,
// EncodingBoth) and normalizes what a test cannot fix: run finish times
// and the temporary root.
func runSession(t *testing.T, opt Options, root string, calls []toolCall) transcript {
	t.Helper()
	c := startSession(t, opt)
	var out transcript
	out.Initialize = c.initialize()
	out.Tools = c.call("tools/list", map[string]any{})["tools"]
	for _, call := range calls {
		res := c.call("tools/call", map[string]any{"name": call.Name, "arguments": call.Arguments})
		if _, ok := res["error"]; ok {
			t.Fatalf("%s: protocol error %v", call.Name, res["error"])
		}
		content, _ := res["content"].([]any)
		if len(content) != 1 {
			t.Fatalf("%s: %d content blocks", call.Name, len(content))
		}
		text, _ := content[0].(map[string]any)["text"].(string)
		var fromText any
		dec := json.NewDecoder(strings.NewReader(text))
		dec.UseNumber()
		if err := dec.Decode(&fromText); err != nil {
			t.Fatalf("%s: text block is not JSON: %v", call.Name, err)
		}
		if !reflect.DeepEqual(fromText, res["structuredContent"]) {
			t.Fatalf("%s: text block and structuredContent differ", call.Name)
		}
		isError, _ := res["isError"].(bool)
		out.Calls = append(out.Calls, exchange{Call: call, IsError: isError, Envelope: res["structuredContent"]})
	}
	c.close()
	return normalize(t, out, root)
}

// runIDs and commits are the run identities and git commits a test
// cannot fix; normalize numbers them in order of appearance.
var (
	runIDs  = regexp.MustCompile(`\b[A-Z2-7]{26}\b`)
	commits = regexp.MustCompile(`\b[0-9a-f]{40}\b`)
)

// normalize replaces the temporary root, every finish time, run identity,
// git commit and change-view cursor.
func normalize(t *testing.T, v transcript, root string) transcript {
	t.Helper()
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	raw = bytes.ReplaceAll(raw, []byte(filepath.ToSlash(root)), []byte("{ROOT}"))
	for _, re := range []struct {
		re   *regexp.Regexp
		name string
	}{{runIDs, "run"}, {commits, "commit"}} {
		seen := map[string]string{}
		raw = re.re.ReplaceAllFunc(raw, func(m []byte) []byte {
			if _, ok := seen[string(m)]; !ok {
				seen[string(m)] = fmt.Sprintf("<%s-%d>", re.name, len(seen)+1)
			}
			return []byte(seen[string(m)])
		})
	}
	var out transcript
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&out); err != nil {
		t.Fatal(err)
	}
	var walk func(any)
	walk = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, val := range x {
				if k == "finished_at" || k == "created_at" {
					x[k] = "<" + k + ">"
					continue
				}
				if cur, ok := val.(string); ok && k == "next_cursor" && strings.Trim(cur, "0123456789") != "" {
					// A change view's cursor encodes its comparison.
					x[k] = "<cursor>"
					continue
				}
				walk(val)
			}
		case []any:
			for _, val := range x {
				walk(val)
			}
		}
	}
	for _, c := range out.Calls {
		walk(c.Envelope)
	}
	return out
}

func args(kv ...any) map[string]any {
	out := map[string]any{}
	for i := 0; i+1 < len(kv); i += 2 {
		out[kv[i].(string)] = kv[i+1]
	}
	return out
}

// TestSessionGoldens is the MCP-1 gate on both backends: one session over
// the api-section fixture (every MCP-1 tool, paging, refusals, near
// misses, ends and caps) and one over the projectimpact project (project
// links with their assumption, member freshness and the link pass). The
// transcripts are golden, and together with the MC-D unit case they reach
// every row of the claim contract.
func TestSessionGoldens(t *testing.T) {
	var mu sync.Mutex
	tags := map[string]bool{}
	rowTag = func(row string) {
		mu.Lock()
		tags[row] = true
		mu.Unlock()
	}
	defer func() { rowTag = nil }()
	backends(t, func(t *testing.T, w, s store.Store) {
		root := apiFixtureRoot(t)
		indexRepository(t, root, w, "api")
		single := runSession(t, Options{Root: root, Repository: "api", Store: s, Version: "test", Now: fixedNow, FreshnessReuse: time.Hour}, root, []toolCall{
			{"status", args()},
			{"find", args("term", "ambiguous")},
			{"find", args("term", "GET '/t016d-items'", "limit", 1)},
			{"find", args("term", "noSuchName")},
			{"endpoints", args("limit", 3)},
			{"endpoints", args("limit", 3, "cursor", "3")},
			{"endpoints", args("method", "POST")},
			{"endpoint", args("target", "GET /t016d-tie")},
			{"endpoint", args("target", "GET /t016d-items")},
			{"endpoint", args("target", tieRoute)},
			{"source", args("target", "ambiguous", "context", 2)},
			{"callers", args("target", tieRoute)},
			{"callers", args("target", "GET /t016d-items")},
			{"callers", args("target", "ambiguous")},
			{"callers", args("target", "ambiguous", "depth", 11)},
			{"callers", args("target", "noSuchName")},
			{"impact", args("target", "listItems", "depth", 1)},
			{"impact", args("target", "listItems")},
			{"callers", args("target", "GET /t016d-items", "scope", "all")},
			{"impact", args("target", "listItems", "scope", "all", "limit", 3)},
			{"callers", args("target", "ambiguous", "scope", "test")},
			{"link_changes", args()},
		})
		golden.Check(t, filepath.Join("testdata", "session-api.golden.json"), single)

		// Decision records (MC-58, ADR 0138).
		droot := t.TempDir()
		if err := os.CopyFS(droot, os.DirFS("../decision/testdata/records")); err != nil {
			t.Fatal(err)
		}
		indexRepository(t, droot, w, "decisions")
		decisionSession := runSession(t, Options{Root: droot, Repository: "decisions", Store: s, Version: "test", Now: fixedNow, FreshnessReuse: time.Hour}, droot, []toolCall{
			{"decisions", args()},
			{"decisions", args("limit", 2, "cursor", "2")},
			{"decisions", args("status", "accepted")},
			{"decisions", args("names", "services/orders/store.go")},
			{"decisions", args("names", "GET /api/orders/:id")},
			{"decisions", args("folder", "docs/adr", "status", "proposed")},
			{"decisions", args("record", "docs/adr/0001-keep-orders-in-postgres.md")},
			{"decisions", args("record", "docs/adr/0002-send-mail-from-a-queue.md")},
			{"decisions", args("record", "docs/adr/README.md")},
			{"decisions", args("record", "docs/adr/0001-keep-orders-in-postgres.md", "status", "accepted")},
			{"decisions", args("status", "done")},
			{"decisions", args("left_out", true, "limit", 2)},
			{"decisions", args("left_out", true, "status", "accepted")},
		})
		golden.Check(t, filepath.Join("testdata", "session-decisions.golden.json"), decisionSession)

		// Folders left out because of their name (MC-59, ADR 0144).
		lroot := scantest.Checkout(t, "../../testdata/fixtures/left-out-folders")
		indexRepository(t, lroot, w, "left-out")
		leftOutSession := runSession(t, Options{Root: lroot, Repository: "left-out", Store: s, Version: "test", Now: fixedNow, FreshnessReuse: time.Hour}, lroot, []toolCall{
			{"unresolved", args()},
			{"unresolved", args("file", "static/")},
		})
		golden.Check(t, filepath.Join("testdata", "session-left-out.golden.json"), leftOutSession)
		// The security overview (MC-60, ADR 0142).
		sroot := t.TempDir()
		if err := os.CopyFS(sroot, os.DirFS("../../testdata/fixtures/security-overview")); err != nil {
			t.Fatal(err)
		}
		for from, to := range map[string]string{"_compose.yml": "compose.yml", "_env": ".env", "_Dockerfile": "Dockerfile", "_github": ".github", "stack/_compose.yml": "stack/compose.yml"} {
			if err := os.Rename(filepath.Join(sroot, from), filepath.Join(sroot, to)); err != nil {
				t.Fatal(err)
			}
		}
		indexRepository(t, sroot, w, "security")
		securitySession := runSession(t, Options{Root: sroot, Repository: "security", Store: s, Version: "test", Now: fixedNow, FreshnessReuse: time.Hour}, sroot, []toolCall{
			{"security", args()},
			{"security", args("kind", "passwords", "limit", 5)},
			{"security", args("kind", "passwords", "limit", 1, "cursor", "5", "detail", "full")},
			{"security", args("kind", "ports", "limit", 4)},
			{"security", args("kind", "login_checks")},
			{"security", args("kind", "login_checks", "state", "all", "limit", 1, "detail", "full")},
			{"security", args("kind", "secrets")},
			{"security", args("state", "seen")},
			{"security", args("kind", "login_checks", "state", "open")},
			{"security", args("kind", "login_checks", "tests", true)},
		})
		golden.Check(t, filepath.Join("testdata", "session-security.golden.json"), securitySession)

		// T104 EF: CLI commands and MCP tools (MC-34..MC-37) on the entry
		// point fixture's synthetic records, served as a merged language
		// family would serve them.
		eroot := indexEntryFixture(t, w, "entry")
		restore := entrypoint.SetTransportsRead(entrypoint.TransportCLI, entrypoint.TransportMCP)
		defer restore()
		entrySession := runSession(t, Options{Root: eroot, Repository: "entry", Store: s, Version: "test", Now: fixedNow, FreshnessReuse: time.Hour}, eroot, []toolCall{
			{"endpoints", args("transport", "cli")},
			{"endpoints", args("transport", "mcp", "detail", "full")},
			{"unresolved", args("transport", "cli")},
			{"endpoint", args("target", "CLI serve")},
			{"endpoint", args("target", "mcp_tool:py/entry_py/server.py#TOOL%20search")},
			{"impact", args("target", "runServe")},
			{"unknowns", args()},
			{"overview", args()},
		})
		restore()
		golden.Check(t, filepath.Join("testdata", "session-entry.golden.json"), entrySession)
		// T104 tiers (MC-38, MC-39): the synthetic inferred records.
		troot := indexTieredEntryFixture(t, w, "entrytiers")
		restore = entrypoint.SetTransportsRead(entrypoint.TransportCLI, entrypoint.TransportMCP)
		tierSession := runSession(t, Options{Root: troot, Repository: "entrytiers", Store: s, Version: "test", Now: fixedNow, FreshnessReuse: time.Hour}, troot, []toolCall{
			{"endpoints", args("transport", "cli", "tier", "all")},
			{"endpoints", args("transport", "mcp", "tier", "inferred", "scope", "all")},
			{"endpoints", args("transport", "cli")},
			{"endpoints", args("transport", "mcp", "scope", "all")},
			{"endpoints", args("transport", "cli", "tier", "facts")},
			{"endpoints", args("transport", "http", "tier", "all")},
			{"endpoint", args("target", "CLI serve debug")},
			{"chain", args("target", "CLI serve debug")},
			{"chain", args("target", "runServe", "direction", "up")},
			{"endpoint", args("target", "CLI serve debug", "depth", 2)},
			{"endpoint", args("target", "CLI serve", "depth", 11)},
		})
		restore()
		golden.Check(t, filepath.Join("testdata", "session-entry-tiers.golden.json"), tierSession)
		// MC-41, MC-42: a repository whose every command and tool is
		// inferred: the fact answers are empty and name what they leave
		// out; the overview has the inferred component kinds (CK10, CK11).
		oroot := indexInferredOnlyEntryFixture(t, w, "entryinferred")
		restore = entrypoint.SetTransportsRead(entrypoint.TransportCLI, entrypoint.TransportMCP)
		inferredOnly := runSession(t, Options{Root: oroot, Repository: "entryinferred", Store: s, Version: "test", Now: fixedNow, FreshnessReuse: time.Hour}, oroot, []toolCall{
			{"endpoints", args("transport", "cli")},
			{"endpoints", args("transport", "mcp", "tier", "all")},
			{"overview", args()},
		})
		restore()
		golden.Check(t, filepath.Join("testdata", "session-entry-inferred-only.golden.json"), inferredOnly)
		checkEntryImpactStep(t)
		// API row EF-30: with no family merged (the override hides the
		// merged Go family), the same store answers not_extracted for both
		// transports, never 0.
		restore = entrypoint.SetTransportsRead()
		notExtracted := runSession(t, Options{Root: eroot, Repository: "entry", Store: s, Version: "test", Now: fixedNow, FreshnessReuse: time.Hour}, eroot, []toolCall{
			{"endpoints", args("transport", "cli")},
			{"endpoints", args("transport", "mcp")},
			{"unresolved", args("transport", "mcp")},
		})
		restore()
		golden.Check(t, filepath.Join("testdata", "session-entry-not-extracted.golden.json"), notExtracted)
		// API row EF-36 with the Go family merged: the fixture holds Go
		// code beside Python, Rust and JavaScript code, so the answers list
		// the records and add the unknown languages_not_read (MC-34..MC-36).
		mixed := runSession(t, Options{Root: eroot, Repository: "entry", Store: s, Version: "test", Now: fixedNow, FreshnessReuse: time.Hour}, eroot, []toolCall{
			{"endpoints", args("transport", "cli")},
			{"unresolved", args("transport", "mcp")},
		})
		golden.Check(t, filepath.Join("testdata", "session-entry-mixed.golden.json"), mixed)

		// The change-impact fixture: schema (a sqlx migration set and a
		// SQLModel model), code-to-table access (fact, inferred and
		// mapped, a built query, a may-also-use site), unlinked calls and
		// two runs with a pin, so the second step's tools answer from a
		// change set; the second revision is committed to git so a ref
		// base without a stored snapshot is refused (D9).
		croot := t.TempDir()
		copyTreeTest(t, changeFixture+"/rev1", croot)
		indexRepository(t, croot, w, "fixture")
		runs, err := w.ChangeRuns(t.Context(), "fixture")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Pin(t.Context(), "fixture", runs[len(runs)-1].Seq, "rev1", 0); err != nil {
			t.Fatal(err)
		}
		copyTreeTest(t, changeFixture+"/rev2", croot)
		gitIn(t, croot, "init", "-q")
		gitIn(t, croot, "add", "-A")
		gitIn(t, croot, "commit", "-q", "-m", "rev2")
		gitIn(t, croot, "tag", "rev2")
		indexRepository(t, croot, w, "fixture")
		schema := runSession(t, Options{Root: croot, Repository: "fixture", Store: s, Version: "test", Now: fixedNow, FreshnessReuse: time.Hour}, croot, schemaCalls)
		golden.Check(t, filepath.Join("testdata", "session-schema.golden.json"), schema)

		proot := t.TempDir()
		if err := os.CopyFS(proot, os.DirFS(projectFixture)); err != nil {
			t.Fatal(err)
		}
		if err := os.Rename(filepath.Join(proot, "frontend", "openapi.yaml.fixture"), filepath.Join(proot, "frontend", "openapi.yaml")); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(proot, config.ProjectFile), []byte(usersManifest), 0o644); err != nil {
			t.Fatal(err)
		}
		project, err := config.LoadProject(proot)
		if err != nil {
			t.Fatal(err)
		}
		indexRepository(t, filepath.Join(proot, "frontend"), w, "frontend")
		indexRepository(t, filepath.Join(proot, "backend"), w, "backend")
		if _, _, err := projectlink.Run(t.Context(), w, project, projectlink.ManifestHash(project)); err != nil {
			t.Fatal(err)
		}
		calls := []toolCall{
			{"status", args()},
			{"find", args("term", "listUsers", "repository", "backend")},
			{"endpoints", args("repository", "backend")},
			{"endpoint", args("target", usersRoute, "repository", "backend")},
			{"callers", args("target", usersRoute, "repository", "backend")},
			{"callers", args("target", "listUsers")},
			{"impact", args("target", usersHandler, "repository", "backend", "depth", 4)},
			{"source", args("target", usersHandler)},
			{"chain", args("target", usersRoute, "repository", "backend")},
			{"chain", args("target", usersRoute)},
			{"unresolved", args("repository", "frontend")},
			{"unresolved", args("repository", "backend")},
			{"overview", args("repository", "backend")},
			{"changes", args("repository", "frontend")},
			{"table", args("target", "table:src/db/schema.ts#users", "repository", "backend")},
		}
		projectRun := runSession(t, Options{Project: &project, Store: s, Version: "test", Now: fixedNow, FreshnessReuse: time.Hour}, proot, calls)
		// The frontend indexed again without a link pass: links stale. The
		// backend's handler body changes, so its change impact crosses
		// the stale link into the frontend.
		indexRepository(t, filepath.Join(proot, "frontend"), w, "frontend")
		server := filepath.Join(proot, "backend", "src", "server.ts")
		src, err := os.ReadFile(server)
		if err != nil {
			t.Fatal(err)
		}
		src = bytes.Replace(src, []byte("  res.json(await db.select().from(users));"), []byte("  const rows = await db.select().from(users);\n  res.json(rows);"), 1)
		if err := os.WriteFile(server, src, 0o644); err != nil {
			t.Fatal(err)
		}
		indexRepository(t, filepath.Join(proot, "backend"), w, "backend")
		stale := runSession(t, Options{Project: &project, Store: s, Version: "test", Now: fixedNow, FreshnessReuse: time.Hour}, proot, []toolCall{
			{"callers", args("target", usersRoute, "repository", "backend")},
			{"changes", args("repository", "frontend")},
			{"changes", args("repository", "backend")},
			{"change_impact", args("id", usersHandler, "repository", "backend", "depth", 4)},
			{"change_impact", args("group", "client_calls", "repository", "frontend")},
			{"change_impact", args("id", usersRoute, "repository", "backend", "base", "ref:main")},
		})
		golden.Check(t, filepath.Join("testdata", "session-project.golden.json"), map[string]any{"linked": projectRun, "stale": stale.Calls})

		// A second link pass over the re-indexed members, so the link
		// journal keeps two passes to compare (MC-32). Before it, the
		// journal kept one: the linked session's answer is no_comparison.
		before := runSession(t, Options{Project: &project, Store: s, Version: "test", Now: fixedNow, FreshnessReuse: time.Hour}, proot, []toolCall{
			{"link_changes", args()},
		})
		// The frontend's calls change before it: one call moves down a
		// line (its link's evidence changes), the POST becomes a PUT no
		// route serves (its link is removed) and a new call is linked.
		api := filepath.Join(proot, "frontend", "src", "api.ts")
		srcAPI := "export function listUsers() {\n  // moved down one line\n  return fetch(`${import.meta.env.VITE_API}/t022b7/users`);\n}\n" +
			"export function createUser() {\n  return fetch(`${import.meta.env.VITE_API}/t022b7/users`, { method: 'PUT' });\n}\n" +
			"export function reloadUsers() {\n  return fetch(`${import.meta.env.VITE_API}/t022b7/users`);\n}\n"
		if err := os.WriteFile(api, []byte(srcAPI), 0o644); err != nil {
			t.Fatal(err)
		}
		indexRepository(t, filepath.Join(proot, "frontend"), w, "frontend")
		if _, _, err := projectlink.Run(t.Context(), w, project, projectlink.ManifestHash(project)); err != nil {
			t.Fatal(err)
		}
		after := runSession(t, Options{Project: &project, Store: s, Version: "test", Now: fixedNow, FreshnessReuse: time.Hour}, proot, []toolCall{
			{"link_changes", args()},
			{"link_changes", args("base", "pass:1", "limit", 1)},
			{"link_changes", args("base", "pass:1", "limit", 1, "cursor", "1")},
			{"link_changes", args("base", "pass:2")},
			{"link_changes", args("base", "pass:99")},
			{"link_changes", args("base", "yesterday")},
		})
		golden.Check(t, filepath.Join("testdata", "session-link-changes.golden.json"), map[string]any{"one_pass": before.Calls, "two_passes": after.Calls})

		// T124: documentation scope, the unresolved file filter and the
		// frameworks found, not read (MC-46..MC-48).
		answerScopeSession(t, w, s)
		// Text search, answers without a match, names of a few nodes and
		// places in the code (MC-53..MC-57).
		textSession(t, w, s)
		// The verdicts of routes without a linked caller (MC-49..MC-51).
		uncalledSession(t, w, s)
		// The service of a route (MC-52).
		servicesSession(t, w, s)
		serviceAddressSession(t, w, s)
	})
	// Row MC-D: a field and a label value the contract does not name are
	// passed on as unknowns, never dropped.
	e := newEnvelope("probe")
	node := compactNode(e, map[string]any{"identity": "function:a.go#f", "kind": "function", "novel_field": 1})
	e.label("provenance", "guessed")
	if _, ok := node["novel_field"]; ok || len(e.Unknowns) != 2 || e.Unknowns[0].Row != "MC-D" || e.Unknowns[1].Row != "MC-D" || e.Unknowns[0].Data != 1 {
		t.Errorf("MC-D: node %v unknowns %+v", node, e.Unknowns)
	}
	var missed []string
	for _, r := range claimRows {
		if !tags[r.ID] {
			missed = append(missed, r.ID)
		}
	}
	for tag := range tags {
		found := false
		for _, r := range claimRows {
			found = found || r.ID == tag
		}
		if !found {
			missed = append(missed, "unknown tag "+tag)
		}
	}
	sort.Strings(missed)
	if len(missed) > 0 {
		t.Errorf("claim rows not reached by the sessions: %v", missed)
	}
}

// schemaCalls is the change-impact session: every tool of the second step
// with its refusals, compact and full detail, and paging.
var schemaCalls = []toolCall{
	{"status", args()},
	{"overview", args()},
	{"overview", args("detail", "full")},
	{"chain", args("target", "Hero")},
	{"chain", args("target", heroTable, "direction", "up")},
	{"chain", args("target", formatRow, "direction", "up", "depth", 1, "limit", 2)},
	{"chain", args("target", "db")},
	{"chain", args("target", formatRow, "depth", 11)},
	{"table", args("target", heroTable)},
	{"table", args("target", itemsTable, "detail", "full")},
	{"changes", args("limit", 3)},
	{"changes", args("group", "model_tables", "detail", "full")},
	{"changes", args("base", "pin:rev1", "group", "migration_tables")},
	{"changes", args("base", "pin:nope")},
	{"changes", args("base", "ref:rev2..rev2")},
	{"change_impact", args("id", formatRow, "depth", 1)},
	{"change_impact", args("id", "column:models/app/models.py#Hero.age")},
	{"change_impact", args("id", formatRow, "depth", 11)},
	{"change_impact", args("id", "function:server/none.ts#nothing")},
	{"unresolved", args()},
	{"unresolved", args("detail", "full")},
	{"unresolved", args("transport", "tauri_ipc")},
	{"endpoints", args()},
	{"endpoint", args("target", "GET /api/items")},
	{"endpoint", args("target", "GET /api/items", "detail", "full")},
	{"callers", args("target", "formatRow")},
	{"chain", args("target", "component:db")},
}

// gitIn runs git in dir with a fixed identity, as the change fixture's own
// golden test does (no configuration is changed).
func gitIn(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=fixture", "-c", "user.email=fixture@example.invalid", "-c", "core.autocrlf=false", "-c", "commit.gpgsign=false", "-c", "tag.gpgsign=false", "-C", dir}, args...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// TestInstructionsShort keeps the server instructions within the budget a
// client pays in every session (the session goldens fix the text itself):
// 600 bytes for the questions and the envelope, and 200 bytes per layer
// line (row MC-43).
func TestInstructionsShort(t *testing.T) {
	if n := len(instructionsBase); n > 600 {
		t.Errorf("server instructions are %d bytes before the layers, want at most 600", n)
	}
	for _, l := range instructionLayers {
		if len(l) > 200 {
			t.Errorf("layer line %q is %d bytes, want at most 200", l, len(l))
		}
	}
	if n, want := len(instructions), 700+200*len(instructionLayers); n > want {
		t.Errorf("server instructions are %d bytes, want at most %d", n, want)
	}
}
