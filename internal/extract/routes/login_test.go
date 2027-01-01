package routes_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/golden"
)

const loginFixture = "../../../testdata/fixtures/login-checks"

// TestLoginCheckFixture indexes the login-checks fixture. The first part of
// each route's path says the state it must have, so a wrong state fails
// whatever the golden holds.
func TestLoginCheckFixture(t *testing.T) {
	lines, counts := loginStates(t, loginFixture)
	// The line of a check in the handler is the handler's own, not one of
	// the helper that refuses.
	if c := lines["nextjs GET /api/seen/helper"]["checks"].([]string); len(c) != 1 || !strings.Contains(c[0], "seen/helper/route.ts:4 ") {
		t.Errorf("a check through a helper: %q, want line 4", c)
	}
	for _, f := range []string{"gin", "chi", "express", "nextjs", "fastapi", "axum", "echo", "net/http", "trpc", "server action"} {
		if counts[f+" seen"] == 0 || counts[f+" none_seen"] == 0 || counts[f+" not_known"] == 0 {
			t.Errorf("%s: a state has no route: %v", f, counts)
		}
	}
	// Each form of row LC-43 has a route of its own.
	given := map[string]string{"function": "sealed", "response": "instance", "flag": "flag", "union": "union", "tuple": "tuple", "members": "members", "error": "thrown"}
	if len(given) != len(logincheck.Given) {
		t.Errorf("%d forms with a route, want %d", len(given), len(logincheck.Given))
	}
	for _, form := range logincheck.Given {
		if line, ok := lines["nextjs GET /api/seen/"+given[form]]; !ok || line["state"] != logincheck.Seen {
			t.Errorf("form %s: route %q is %v", form, given[form], line["state"])
		}
	}
	golden.Check(t, loginFixture+".golden.json", lines)
}

// TestLoginRefusalFixture does the same for refusals that code which is not
// read makes, and for code that several callers use (rows LC-47..LC-50).
func TestLoginRefusalFixture(t *testing.T) {
	const fixture = "../../../testdata/fixtures/login-check-refusals"
	lines, counts := loginStates(t, fixture)
	for _, f := range []string{"trpc", "axum", "gin", "chi", "echo", "net/http", "express", "nextjs", "fastapi"} {
		if counts[f+" not_known"] == 0 {
			t.Errorf("%s: no route is not known: %v", f, counts)
		}
	}
	golden.Check(t, fixture+".golden.json", lines)
}

// TestLoginAwaits compares the states with what the programs of the fixture
// answered without a login (rows LC-51 and LC-52).
func TestLoginAwaits(t *testing.T) {
	const fixture = "../../../testdata/fixtures/login-check-awaits"
	data, err := os.ReadFile(filepath.Join(fixture, "answers.json"))
	if err != nil {
		t.Fatal(err)
	}
	var answers map[string]map[string]int
	if err := json.Unmarshal(data, &answers); err != nil {
		t.Fatal(err)
	}
	snapshot, _ := expressIndexShapeFixture(t, fixture, 0)
	got, compared := map[string]string{}, 0
	for _, n := range snapshot.Nodes {
		if n.Kind != "route" && n.Kind != "rpc_procedure" {
			continue
		}
		framework, _ := n.Attributes["framework"].(string)
		r, err := logincheck.Read(n.Attributes, framework)
		if err != nil {
			t.Fatal(err)
		}
		folder, _, _ := strings.Cut(n.File, "/")
		name, _ := n.Attributes["pattern"].(string)
		if n.Kind == "rpc_procedure" {
			name, _ = n.Attributes["path"].(string)
		}
		answer, ok := answers[folder][name]
		if !ok {
			t.Errorf("%s %s: no answer", folder, name)
			continue
		}
		compared++
		if r.State == logincheck.Seen && answer != 401 || r.State == logincheck.NoneSeen && answer == 401 {
			t.Errorf("%s %s answers %d without a login and is %s", folder, name, answer, r.State)
		}
		got[folder+" "+name] = string(r.State)
	}
	want := 0
	for _, a := range answers {
		want += len(a)
	}
	if compared != want {
		t.Errorf("%d routes compared, want %d", compared, want)
	}
	golden.Check(t, fixture+".golden.json", got)
}

// TestLoginByPath reads the state of each path of the routes that several
// mounts or calls lead to (row LC-53).
func TestLoginByPath(t *testing.T) {
	const fixture = "../../../testdata/fixtures/login-check-by-path"
	snapshot, _ := expressIndexShapeFixture(t, fixture, 0)
	got := map[string]string{}
	for _, n := range snapshot.Nodes {
		framework, _ := n.Attributes["framework"].(string)
		if n.Kind != "route" && n.Kind != "rpc_procedure" || strings.HasPrefix(framework, "nextjs") {
			continue
		}
		all, err := logincheck.Read(n.Attributes, framework)
		if err != nil || all.State != logincheck.NotKnown {
			t.Errorf("%s: all paths together are %s, %v", n.Identity, all.State, err)
		}
		by, err := logincheck.ByPath(n.Attributes)
		if err != nil || len(by) != 2 {
			t.Errorf("%s: %d paths, %v", n.Identity, len(by), err)
		}
		for path, attrs := range by {
			r, err := logincheck.Read(attrs, framework)
			if err != nil {
				t.Fatal(err)
			}
			want := logincheck.NoneSeen
			if strings.Contains(path, "seen") {
				want = logincheck.Seen
			}
			if r.State != want {
				t.Errorf("%s %s: %s, %v", framework, path, r.State, r.Reasons)
			}
			got[framework+" "+path] = string(r.State)
		}
	}
	golden.Check(t, fixture+".golden.json", got)
}

// TestLoginPrograms writes the state of every route of small programs, by path
// where the paths differ.
func TestLoginPrograms(t *testing.T) {
	const fixture = "../../../testdata/fixtures/login-check-programs"
	folders, err := os.ReadDir(fixture)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]string{}
	for _, d := range folders {
		if !d.IsDir() {
			continue
		}
		snapshot, _ := expressIndexShapeFixture(t, filepath.Join(fixture, d.Name()), 0)
		for _, n := range snapshot.Nodes {
			if n.Kind != "route" && n.Kind != "rpc_procedure" && n.Kind != "server_action" {
				continue
			}
			framework, _ := n.Attributes["framework"].(string)
			by, err := logincheck.ByPath(n.Attributes)
			if err != nil {
				t.Fatal(err)
			}
			if len(by) == 0 {
				by = map[string]map[string]any{"": n.Attributes}
			}
			for path, attrs := range by {
				r, err := logincheck.Read(attrs, framework)
				if err != nil {
					t.Fatal(err)
				}
				got[strings.TrimSpace(d.Name()+" "+n.Identity+" "+path)] = string(r.State)
			}
		}
	}
	golden.Check(t, fixture+".golden.json", got)
}

// loginStates indexes a fixture whose paths name the state each route must
// have.
func loginStates(t *testing.T, fixture string) (map[string]map[string]any, map[string]int) {
	t.Helper()
	snapshot, _ := expressIndexShapeFixture(t, fixture, 0)
	want := map[string]logincheck.State{"seen": logincheck.Seen, "none": logincheck.NoneSeen, "unknown": logincheck.NotKnown}
	lines := map[string]map[string]any{}
	counts := map[string]int{}
	for _, n := range snapshot.Nodes {
		if n.Kind != "route" && n.Kind != "rpc_procedure" && n.Kind != "server_action" {
			continue
		}
		framework, _ := n.Attributes["framework"].(string)
		if n.Kind == "server_action" {
			framework = "server action"
		}
		r, err := logincheck.Read(n.Attributes, framework)
		if err != nil {
			t.Fatal(err)
		}
		pattern, _ := n.Attributes["pattern"].(string)
		data, _ := json.Marshal(n.Attributes["paths"])
		full := pattern + string(data)
		switch n.Kind {
		case "rpc_procedure":
			// The first keys of the path: seen.admin.
			full = "/" + strings.ReplaceAll(n.Attributes["path"].(string), ".", "/")
		case "server_action":
			// The file, or the start of an inline action's name.
			full = strings.TrimSuffix(n.File, ".ts") + "/"
			if name, _ := n.Attributes["action"].(string); strings.HasSuffix(name, "Inline") {
				full = "/" + strings.TrimSuffix(name, "Inline") + "/"
			}
		}
		state := logincheck.State("")
		for word, s := range want {
			if strings.Contains(full, "/"+word+"/") {
				state = s
			}
		}
		name := framework + " " + n.Name
		if n.Kind == "rpc_procedure" {
			name = framework + " " + n.File + " " + n.Attributes["path"].(string)
		}
		if name == "express ANY *" || name == "express GET /unknown/:kind/list" {
			// Registered as a guard of later routes: it asks for a login.
			state = logincheck.Seen
		}
		if strings.Contains(full, "/api/trpc/") {
			// It hands the request to the procedures.
			state = logincheck.NotKnown
		}
		if state == "" {
			t.Errorf("%s: the path names no state", name)
		}
		var checks, reasons []string
		for _, c := range r.Checks {
			checks = append(checks, fmt.Sprintf("%s %s:%d %s %s %s", c.Name, c.File, c.Line, c.Place, c.Rule, strings.Join(c.Answers, "/")))
			for _, a := range c.Assumptions {
				checks = append(checks, fmt.Sprintf("  assuming %s: %s (%.1f)", a.ID, a.Text, c.Confidence))
			}
		}
		for _, x := range r.Reasons {
			reasons = append(reasons, string(x.Cause)+": "+x.Text)
		}
		if r.State != state {
			t.Errorf("%s: %s, want %s\n  checks %q\n  reasons %q", name, r.State, state, checks, reasons)
		}
		counts[framework+" "+string(r.State)]++
		var steps []string
		for _, s := range r.Steps {
			steps = append(steps, s.Name)
		}
		lines[name] = map[string]any{"state": r.State, "why": r.Why(), "checks": checks, "reasons": reasons, "steps": steps}
	}
	return lines, counts
}

// TestLoginFixtureHasNoIgnoredPath keeps the fixture's names tracked.
func TestLoginFixtureHasNoIgnoredPath(t *testing.T) {
	var bad []string
	err := filepath.WalkDir(loginFixture, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if n := d.Name(); n == "node_modules" || n == ".gitignore" || n == "dist" || n == "build" || n == "target" {
			bad = append(bad, p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(bad)
	if len(bad) > 0 {
		t.Errorf("ignored names: %v", bad)
	}
}
