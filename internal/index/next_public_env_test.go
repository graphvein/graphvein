package index_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/store"
)

// nextEnvFixture is the fixture of the Next.js public env rows
// (docs/extract/clients.md, "Next.js public env values (T125 NE)").
const nextEnvFixture = "../../testdata/fixtures/client-next-public-env"

// nextEnvExpected is the expected outcome of every fixture call: row,
// method, status, edge target and confidence (0.9 under NE-V1, the
// checked band; 0.3 under NE-V2, not yet checked on real code), and the
// inlined key ("" for none).
func nextEnvExpected() map[string]struct {
	want clientPrecisionWant
	key  string
} {
	route := func(method, path string) string {
		return "route:backend.ts#" + method + "%20" + strings.ReplaceAll(path, "/", "%2F")
	}
	type w = struct {
		want clientPrecisionWant
		key  string
	}
	linked := func(row, method, path, key string) w {
		confidence := 0.9
		if row == "NE-3" {
			confidence = 0.3
		}
		return w{clientPrecisionWant{row, method, "linked", route(method, path), confidence}, key}
	}
	dynamic := func(row string) w { return w{clientPrecisionWant{row: row, method: "GET", status: "dynamic"}, ""} }
	ambiguous := func(row string) w { return w{clientPrecisionWant{row: row, method: "GET", status: "ambiguous"}, ""} }
	// assumed is an unresolved base whose variable an environment file gives
	// a path (row AB-2).
	assumed := func(row string) w {
		return w{clientPrecisionWant{row, "GET", "linked", route("GET", "/api/items"), clients.OpenPathBand()}, ""}
	}
	return map[string]w{
		// NE-1: the owncast shape (an exported const alias, a template
		// joined without a slash), GET and POST.
		"app/pages/index.jsx:4": linked("NE-1", "GET", "/api/admin/status", "NEXT_PUBLIC_API_HOST"),
		"app/pages/index.jsx:5": linked("NE-1", "POST", "/api/admin/config", "NEXT_PUBLIC_API_HOST"),
		// NE-2: a key only `.env` defines; NE-3: a key the ignored
		// `.env.local` defines.
		"app/pages/index.jsx:6": linked("NE-2", "GET", "/api/items", "NEXT_PUBLIC_BASE"),
		"app/pages/index.jsx:7": linked("NE-3", "GET", "/local/items", "NEXT_PUBLIC_LOCAL"),
		// NE-R6 origin, NE-R2 spaces, NE-R5 secret-looking key, NE-R2
		// defined twice and NE-R1 named by the Dockerfile (both joined
		// with a slash: the existing unresolved base), NE-R6 a relative
		// value, NE-R3 optional chain, NE-D an undefined key.
		"app/pages/index.jsx:8":  dynamic("NE-R6"),
		"app/pages/index.jsx:9":  dynamic("NE-R2"),
		"app/pages/index.jsx:10": dynamic("NE-R5"),
		"app/pages/index.jsx:11": ambiguous("NE-R2"),
		"app/pages/index.jsx:12": ambiguous("NE-R1"),
		"app/pages/index.jsx:13": dynamic("NE-R6"),
		"app/pages/index.jsx:14": dynamic("NE-R3"),
		"app/pages/index.jsx:15": dynamic("NE-D"),
		// NE-R4: a file no page imports; NE-R1: an app whose
		// next.config has an env key.
		"app/utils/unbuilt.js:3":    dynamic("NE-R4"),
		"refused/pages/index.jsx:3": dynamic("NE-R1"),
		// T125 review fixes. cuc-A1: a config that requires or spreads a
		// repository module, or exports a function whose local call
		// builds it, refuses the app (NE-R1); a phase function of the
		// read config forms does not (NE-1).
		"cfgrequire/pages/index.jsx:3": assumed("NE-R1"),
		"cfgspread/pages/index.jsx:3":  assumed("NE-R1"),
		"cfgfunc/pages/index.jsx:3":    assumed("NE-R1"),
		"cfgphase/pages/index.jsx:3":   linked("NE-1", "GET", "/api/items", "NEXT_PUBLIC_BASE"),
		// cuc-A2: an env file that is no regular file refuses the app
		// (NE-R2); cuc-B1: an ignored .env.production is read from the
		// working tree as a local file (NE-3, NE-V2).
		"envlink/pages/index.jsx:3":        assumed("NE-R2"),
		"envuncommitted/pages/index.jsx:3": linked("NE-3", "GET", "/other/items", "NEXT_PUBLIC_BASE"),
	}
}

// linkEnvFile makes envlink/.env.production a symlink to linked.env in
// the copy at root (Next.js follows it). Where the system refuses a
// symlink it makes a directory of that name instead: either is an env
// file present but not read as a regular file (row NE-R2).
func linkEnvFile(t *testing.T, root string) {
	t.Helper()
	p := filepath.Join(root, "envlink", ".env.production")
	if err := os.Symlink("linked.env", p); err != nil {
		if err := os.Mkdir(p, 0o755); err != nil {
			t.Fatal(err)
		}
	}
}

// indexNextEnvFixture indexes a copy of the fixture with its inert names
// restored and returns the snapshot and the first emit.
func indexNextEnvFixture(t *testing.T, tags map[string]int) (store.Snapshot, string, func() ([]byte, bool)) {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(nextEnvFixture)); err != nil {
		t.Fatal(err)
	}
	restoreInertNames(t, root)
	linkEnvFile(t, root)
	s, opt := open(t), options(t)
	if tags != nil {
		clients.SetNextEnvTagHook(func(row string) { tags[row]++ })
	}
	first, _, _ := emit(t, root, s, opt)
	clients.SetNextEnvTagHook(nil)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	replay := func() ([]byte, bool) {
		warm, summary, writes := emit(t, root, s, opt)
		return warm, string(first) == string(warm) && summary.Parsed == 0 && writes.Files+writes.Nodes+writes.Edges+writes.Deleted == 0
	}
	return snapshot, root, replay
}

// TestNEContract checks the Next.js public env rows: the docs table and
// clients.NextPublicEnvRows are 1:1, every row's branch reports, every
// fixture call has its expected outcome, the golden and the warm replay.
func TestNEContract(t *testing.T) {
	data, err := os.ReadFile("../../docs/extract/clients.md")
	if err != nil {
		t.Fatal(err)
	}
	var rows []string
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, "| NE-") {
			rows = append(rows, strings.TrimSpace(strings.Split(line, "|")[1]))
		}
	}
	if !slices.Equal(rows, clients.NextPublicEnvRows) {
		t.Errorf("docs rows %v, code rows %v", rows, clients.NextPublicEnvRows)
	}
	tags := map[string]int{}
	snapshot, _, replay := indexNextEnvFixture(t, tags)
	for row := range tags {
		if !slices.Contains(clients.NextPublicEnvRows, row) {
			t.Errorf("a branch reports %s, which is not a Next.js public env row", row)
		}
	}
	golden.Check(t, nextEnvFixture+".golden.json", store.Snapshot{Nodes: snapshot.Nodes, Edges: snapshot.Edges, Diagnostics: snapshot.Diagnostics})
	expected := nextEnvExpected()
	edges := map[string][]contract.Edge{}
	for _, e := range snapshot.Edges {
		if e.Kind == "calls_route" {
			edges[e.Source] = append(edges[e.Source], e)
		}
	}
	covered, seen := map[string]bool{}, map[string]bool{}
	for _, n := range snapshot.Nodes {
		if n.Kind != "client_call" {
			continue
		}
		key := fmt.Sprintf("%s:%d", n.File, n.Span.StartLine)
		w, ok := expected[key]
		if !ok {
			t.Errorf("%s: call without a row (%s)", key, n.Identity)
			continue
		}
		seen[key] = true
		covered[w.want.row] = true
		method, _ := n.Attributes["method"].(string)
		if method != w.want.method || n.Attributes["status"] != w.want.status {
			t.Errorf("%s (%s): method %q status %v, want %q %s", key, w.want.row, method, n.Attributes["status"], w.want.method, w.want.status)
		}
		got, confidence := "", 0.0
		if len(edges[n.Identity]) == 1 {
			got, confidence = edges[n.Identity][0].Target, edges[n.Identity][0].Confidence
		}
		if len(edges[n.Identity]) > 1 || got != w.want.target || confidence != w.want.confidence {
			t.Errorf("%s (%s): edges %+v, want %s at %v", key, w.want.row, edges[n.Identity], w.want.target, w.want.confidence)
		}
		var keys []string
		for _, e := range nextEnvList(n.Attributes) {
			keys = append(keys, fmt.Sprint(e["key"]))
		}
		if strings.Join(keys, ",") != w.key {
			t.Errorf("%s (%s): next_public_env keys %v, want %q", key, w.want.row, keys, w.key)
		}
		if w.key != "" && !strings.Contains(fmt.Sprint(n.Attributes["assumes"]), "NE-V") {
			t.Errorf("%s: assumes %v without an NE assumption", key, n.Attributes["assumes"])
		}
		if w.key != "" && len(clients.LinkAssumptions(n.Attributes, got)) == 0 {
			t.Errorf("%s: no shown link assumption", key)
		}
	}
	for key := range expected {
		if !seen[key] {
			t.Errorf("%s: expected call missing", key)
		}
	}
	for _, row := range clients.NextPublicEnvRows {
		if !covered[row] {
			t.Errorf("row %s has no fixture call", row)
		}
		if tags[row] == 0 {
			t.Errorf("row %s: no branch reported it", row)
		}
	}
	if _, same := replay(); !same {
		t.Fatal("Next.js public env replay differs")
	}
}

func nextEnvList(attrs map[string]any) []map[string]any {
	data, _ := json.Marshal(attrs["next_public_env"])
	var out []map[string]any
	_ = json.Unmarshal(data, &out)
	return out
}

// inlinedEntry finds an entry of the fixture's INLINED object whose value
// the compiler replaced with a string literal (an unset key stays a member
// read and matches nothing).
var inlinedEntry = regexp.MustCompile(`\b(API_HOST|BASE|LOCAL|ORIGIN|TWICE|RELATIVE|MISSING):"([^"\\]*)"`)

// nextBuild runs `next build` on a copy of app with the Next.js
// installation install (hard-linked node_modules: Turbopack refuses a
// symlink that leaves the project) in a minimal environment plus extra,
// and returns the values the client bundle shows inlined, by key. The
// copy of the envlink app gets its symlinked .env.production.
func nextBuild(t *testing.T, node, install, app string, extra []string) map[string]string {
	t.Helper()
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(app)); err != nil {
		t.Fatal(err)
	}
	if filepath.Base(app) == "envlink" {
		if err := os.Symlink("linked.env", filepath.Join(dir, ".env.production")); err != nil {
			t.Fatal(err)
		}
	}
	if out, err := exec.Command("cp", "-al", filepath.Join(install, "node_modules"), filepath.Join(dir, "node_modules")).CombinedOutput(); err != nil {
		t.Fatalf("linking node_modules: %v\n%s", err, out)
	}
	// The project's own copy: Next.js and React must resolve from one
	// node_modules.
	cmd := exec.Command(node, filepath.Join(dir, "node_modules", "next", "dist", "bin", "next"), "build")
	cmd.Dir = dir
	path := filepath.Dir(node) + string(os.PathListSeparator) + "/usr/bin" + string(os.PathListSeparator) + "/bin"
	cmd.Env = append([]string{"HOME=" + dir, "PATH=" + path, "NEXT_TELEMETRY_DISABLED=1"}, extra...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("next build (%s, %v): %v\n%s", install, extra, err, out)
	}
	values := map[string]string{}
	err := filepath.WalkDir(filepath.Join(dir, ".next", "static"), func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".js") {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		for _, m := range inlinedEntry.FindAllSubmatch(data, -1) {
			values["NEXT_PUBLIC_"+string(m[1])] = string(m[2])
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(values) == 0 {
		t.Fatalf("no inlined values in the client bundle of %s", install)
	}
	return values
}

// TestNENextBuildOracle runs `next build` on the fixture's app at each
// pinned Next.js installation GRAPHVEIN_NEXT_ORACLE names (directories
// holding node_modules/next, separated by the OS path list separator) and
// compares every value the index inlined with the string the client
// bundle shows Next.js inlined. Readings: a clean build environment
// (every claim must agree), and the key set in the build environment
// (Next.js must then differ: the case assumption NE-V1 names). The builds
// run before the index in this process. Skipped without the variable or
// Node.
func TestNENextBuildOracle(t *testing.T) {
	dirs := os.Getenv("GRAPHVEIN_NEXT_ORACLE")
	if dirs == "" {
		t.Skip("GRAPHVEIN_NEXT_ORACLE is not set")
	}
	node := os.Getenv("GRAPHVEIN_NODE")
	if node == "" {
		found, err := exec.LookPath("node")
		if err != nil {
			t.Skip("node is not on PATH and GRAPHVEIN_NODE is not set")
		}
		node = found
	}
	source := t.TempDir()
	if err := os.CopyFS(source, os.DirFS(nextEnvFixture)); err != nil {
		t.Fatal(err)
	}
	restoreInertNames(t, source)
	installs := filepath.SplitList(dirs)
	// Every app of the fixture with a value to compare; refused maps the
	// apps the rows refuse to the value a reading of the env files alone
	// would give (Next.js must inline another: the refusal is needed).
	apps := []string{"app", "cfgrequire", "cfgspread", "cfgfunc", "cfgphase", "envlink", "envuncommitted"}
	refused := map[string]string{"cfgrequire": "/api", "cfgspread": "/api", "cfgfunc": "/api", "envlink": "/api"}
	clean, set := map[string]map[string]map[string]string{}, map[string]map[string]string{}
	for _, install := range installs {
		clean[install] = map[string]map[string]string{}
		for _, app := range apps {
			clean[install][app] = nextBuild(t, node, install, filepath.Join(source, app), nil)
		}
		set[install] = nextBuild(t, node, install, filepath.Join(source, "app"), []string{"NEXT_PUBLIC_API_HOST=/from-env/"})
	}
	snapshot, _, _ := indexNextEnvFixture(t, nil)
	claims := map[string]map[string]string{}
	count := 0
	for _, n := range snapshot.Nodes {
		if n.Kind != "client_call" {
			continue
		}
		app := strings.SplitN(n.File, "/", 2)[0]
		for _, e := range nextEnvList(n.Attributes) {
			if claims[app] == nil {
				claims[app] = map[string]string{}
			}
			if _, seen := claims[app][fmt.Sprint(e["key"])]; !seen {
				count++
			}
			claims[app][fmt.Sprint(e["key"])] = fmt.Sprint(e["value"])
		}
	}
	if count < 5 {
		t.Fatalf("the index inlined %d keys, want at least 5", count)
	}
	for app := range refused {
		if len(claims[app]) > 0 {
			t.Errorf("%s: refused app inlined %v", app, claims[app])
		}
	}
	for _, install := range installs {
		disagreements := 0
		for app, values := range claims {
			for key, value := range values {
				if got, ok := clean[install][app][key]; !ok || got != value {
					disagreements++
					t.Errorf("%s: %s %s inlined %q, Next.js %q", install, app, key, value, got)
				}
			}
		}
		for app, naive := range refused {
			got := clean[install][app]["NEXT_PUBLIC_BASE"]
			if got == naive {
				t.Errorf("%s: %s: Next.js inlined the env file's value %q, so the refusal is not needed", install, app, got)
			}
			t.Logf("next build oracle %s: refused %s, the env files give %q, Next.js inlines %q", install, app, naive, got)
		}
		if set[install]["NEXT_PUBLIC_API_HOST"] == claims["app"]["NEXT_PUBLIC_API_HOST"] {
			t.Errorf("%s: a set build variable did not change the inlined value", install)
		}
		t.Logf("next build oracle %s: %d inlined keys compared, %d disagreements; Next.js values %v; with the variable set it inlines %q", install, count, disagreements, clean[install], set[install]["NEXT_PUBLIC_API_HOST"])
	}
}
