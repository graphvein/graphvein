package routes_test

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/routes"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/store"
)

const factoryFixture = "../../../testdata/fixtures/fastapi-router-factory"

// indexFactoryFixture indexes the router-factory fixture (twice: a cached
// replay must equal the fresh index) and returns the FR tags it reached.
func indexFactoryFixture(t *testing.T) (store.Snapshot, map[string]bool) {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(factoryFixture)); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	tags := map[string]bool{}
	routes.SetFactoryTag(func(tag string) {
		mu.Lock()
		tags[tag] = true
		mu.Unlock()
	})
	t.Cleanup(func() { routes.SetFactoryTag(nil) })
	snapshot, _ := indexAuthFixture(t, root)
	return snapshot, tags
}

// factoryPath is one stored path of a route, as the fixture test and the
// oracle compare it.
type factoryPath struct {
	Method, Path string
	Conditional  bool
	Scope        string
}

func factoryPaths(s store.Snapshot) []factoryPath {
	var out []factoryPath
	for _, n := range s.Nodes {
		if n.Kind != "route" {
			continue
		}
		method, _ := n.Attributes["method"].(string)
		entries, _ := n.Attributes["paths"].([]any)
		for _, e := range entries {
			m, _ := e.(map[string]any)
			path, _ := m["template"].(string)
			if slash, _ := m["trailing_slash"].(bool); slash {
				path += "/"
			}
			conditional, _ := m["conditional"].(bool)
			scope, _ := m["scope"].(string)
			out = append(out, factoryPath{method, path, conditional, scope})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Path != out[j].Path {
			return out[i].Path < out[j].Path
		}
		return out[i].Method < out[j].Method
	})
	return out
}

// TestFastAPIRouterFactoryFixture checks the fixture's paths by hand, that
// the fixture reaches every tag of the claim table, and the golden view.
func TestFastAPIRouterFactoryFixture(t *testing.T) {
	snapshot, tags := indexFactoryFixture(t)
	var missing []string
	for _, row := range routes.FastAPIFactoryContract {
		for _, tag := range row.Tags {
			if !tags[tag] {
				missing = append(missing, tag)
			}
		}
	}
	for _, row := range routes.FastAPIStartContract {
		for _, tag := range row.Tags {
			if !tags[tag] {
				missing = append(missing, tag)
			}
		}
	}
	if len(missing) > 0 {
		t.Errorf("the fixture reaches no case of %v", missing)
	}
	got := map[string]factoryPath{}
	for _, p := range factoryPaths(snapshot) {
		got[p.Method+" "+p.Path] = p
	}
	want := map[string]bool{ // path: conditional
		"GET /v1/items": false, "GET /v1/items/{item_id}": false,
		"GET /other": false, "GET /other/{item_id}": false,
		"GET /const": false, "GET /const/{item_id}": false,
		"POST /api/v2/workflows": false, "GET /api/v2/workflows": false, "POST /api/v2/workflows/stop": false,
		"POST /workflows":   false,
		"GET /flags/a-true": false, "GET /flags/not-b": false, "GET /flags/or-true": false,
		"GET /flags/unknown": true, "GET /flags/chain-if": true, "GET /flags/chain-else": true,
		"GET /reassigned/x": true,
		"GET /order/{name}": false, "GET /order/fixed": false,
		// T092 (review.py, module_conditional.py): routers bound to an
		// APIRouter call only, an own raise folded false, loops, match
		// arms and try parts unknown, module-level conditional
		// registrations.
		"GET /namespace/x": false, "GET /alias/x": false, "GET /raise-guarded/x": false,
		"GET /empty-loop/x": true, "GET /while-false/x": true, "GET /loop-once/x": true,
		"GET /try-body/x": true, "GET /try-body/except": true,
		"GET /match/a": true, "GET /match/other": true,
		"GET /false-in-loop/y": false,
		"GET /module/if":       true, "GET /module/else": true, "GET /module/loop": true,
		"GET /module/except": true, "GET /module/try": false, "GET /module/plain": false,
		// T092 Revision 1 (function_bodies.py, review.py): registrations
		// in function bodies are unconditional only in a called ADR 0019
		// helper or a class body at module level; an assert folded false.
		// setup() is started at module level (T092 Revision 3, FS-1).
		"GET /bodies/never": true, "GET /bodies/setup": false, "GET /bodies/installed": false,
		"GET /bodies/nested": true, "GET /bodies/class-body": false,
		"GET /again/bodies/never": true, "GET /again/bodies/setup": false, "GET /again/bodies/installed": false,
		"GET /again/bodies/nested": true, "GET /again/bodies/class-body": false,
		"GET /local-app": true, "GET /assert-guarded/x": false,
		// T092 Revision 2 (app_factory.py): includes in function bodies
		// and class bodies under a conditional statement.
		"GET /built/x": true, "GET /built/hidden-class": true, "GET /built/looped-class": true,
		"GET /helper-built/built/x": false, "GET /helper-built/built/hidden-class": true, "GET /helper-built/built/looped-class": true,
		"GET /setup-built/built/x": false, "GET /setup-built/built/hidden-class": true, "GET /setup-built/built/looped-class": true,
		// T092 Revision 3 (app_starts.py, starts_pkg/factory.py,
		// starts_launch.py): started functions (FS-1 to FS-3) and calls
		// no row starts.
		"GET /s1-local": false, "GET /s1/started/x": false, "GET /s3-if/started/x": true,
		"GET /s2/started/x": false, "GET /s2-guarded/started/x": true, "GET /s4/started/x": false,
		"GET /s5-async/started/x": true, "GET /s5-generator/started/x": true, "GET /s5-decorated/started/x": true,
		"GET /s5-lambda/started/x": true, "GET /s5-and/started/x": true, "GET /s5-comprehension/started/x": true,
		"GET /s5-if/started/x": true, "GET /s5-needs-argument/started/x": true, "GET /s5-proven-argument/started/x": true,
		"GET /s5-method/started/x": true,
		"GET /s6/launched/x":       false, "GET /s7/launched/x": false, "GET /s8-no-flag/launched/x": true,
		"GET /s9-needs-argument/launched/x": true, "GET /s10-generator/launched/x": true,
		// T092 Revision 4 (cmd/): command-line starts (FS-4), K1 to K8
		// started, N1 to N14 not.
		"GET /cmd/sh": false, "GET /cmd/compose": false, "GET /cmd/docker": false, "GET /cmd/make": false,
		"GET /cmd/procfile": false, "GET /cmd/npm": false, "GET /cmd/poe": false, "GET /cmd/gunicorn": false, "GET /cmd/named": false,
		"GET /cmd/neg-nofactory": true, "GET /cmd/neg-fastapi": true, "GET /cmd/neg-option": true,
		"GET /cmd/neg-config": true, "GET /cmd/neg-worker": true, "GET /cmd/neg-subst": true,
		"GET /cmd/neg-env": true, "GET /cmd/neg-attr": true, "GET /cmd/neg-module": true,
		"GET /cmd/neg-ambiguous": true, "GET /cmd/neg-async": true, "GET /cmd/neg-needs": true,
		"GET /cmd/neg-position": true, "GET /cmd/neg-orpos": true, "GET /cmd/neg-entry": true,
		"GET /cmd/neg-abbrev": true,
		// T108 B8: N15, a start after a cd in an if block (not followed).
		"GET /cmd/neg-lost": true,
		// T092 Revision 4 (lazy_helpers.py): helper calls in positions
		// that may not run are conditional; the direct call is not.
		"GET /lazy/direct/x": false, "GET /lazy/lambda/x": true, "GET /lazy/and/x": true,
		"GET /lazy/or/x": true, "GET /lazy/comprehension/x": true, "GET /lazy/ternary-yes/x": true,
		"GET /lazy/ternary-no/x": true, "GET /lazy/assert/x": true,
		// T096 (local_prefix.py, star_*.py): local literal prefixes and
		// star-imported factories; the refused cases claim no path.
		"GET /t096/local/x": false, "GET /t096/annotated/x": false,
		"GET /t096/star/x": false, "GET /t096/listed/x": false, "GET /t096/listed-private/x": false,
		// T125 FXD (rebound_receivers.py): only registrations after the
		// last, unconditional binding of their receiver are read.
		"GET /fx-router/v2/b": false, "GET /fx-second/x": false, "GET /fx-after": false,
	}
	for key, conditional := range want {
		p, ok := got[key]
		if !ok {
			t.Errorf("missing path %s", key)
			continue
		}
		if p.Conditional != conditional {
			t.Errorf("%s: conditional=%v, want %v", key, p.Conditional, conditional)
		}
	}
	for key := range got {
		if _, ok := want[key]; !ok {
			t.Errorf("unexpected path %s", key)
		}
	}
	if p := got["POST /workflows"]; p.Scope != "test" {
		t.Errorf("POST /workflows: scope %q, want test", p.Scope)
	}
	golden.Check(t, factoryFixture+".golden.json", factoryView(snapshot))
}

type factoryRoute struct {
	Identity                         string
	Pattern, Paths, Mounts, Unknowns any
}

type factoryGolden struct {
	Routes      []factoryRoute
	Diagnostics []string
}

func factoryView(s store.Snapshot) factoryGolden {
	out := factoryGolden{Routes: []factoryRoute{}, Diagnostics: []string{}}
	for _, n := range s.Nodes {
		if n.Kind == "route" {
			out.Routes = append(out.Routes, factoryRoute{n.Identity, n.Attributes["pattern"], n.Attributes["paths"], n.Attributes[routes.MountAttribute], n.Attributes[routes.UnknownPrefixAttribute]})
		}
	}
	sort.Slice(out.Routes, func(i, j int) bool { return out.Routes[i].Identity < out.Routes[j].Identity })
	for _, d := range s.Diagnostics {
		if strings.HasPrefix(d.Code, "route_") {
			out.Diagnostics = append(out.Diagnostics, fmt.Sprintf("%s %s %s: %s", d.File, d.Severity, d.Code, d.Message))
		}
	}
	sort.Strings(out.Diagnostics)
	return out
}

// TestFastAPIRouterFactoryOracle compares the fixture's stored paths with
// the method and path pairs FastAPI 0.161.1 serves for every app of the
// fixture (scripts/oracle/fastapi_paths.sh). Opt-in, never run by CI:
// GRAPHVEIN_FASTAPI_PATH_ORACLE names the oracle's JSON output.
//
// Zero disagreement: every unconditional stored path is served; the
// conditional stored paths FastAPI does not serve are exactly oracle.json's
// conditional_not_served; the served pairs no path claims are exactly its
// not_claimed (the refused instances); every module oracle.json lists as
// raising raised.
func TestFastAPIRouterFactoryOracle(t *testing.T) {
	output := os.Getenv("GRAPHVEIN_FASTAPI_PATH_ORACLE")
	if output == "" {
		t.Skip("set GRAPHVEIN_FASTAPI_PATH_ORACLE (scripts/oracle/fastapi_paths.sh)")
	}
	var oracle struct {
		Versions map[string]string `json:"versions"`
		Served   []struct{ Module, App, Method, Path string }
		Raised   map[string]string
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &oracle); err != nil {
		t.Fatal(err)
	}
	var plan struct {
		Modules              []string
		Raising              []string
		ConditionalNotServed []string `json:"conditional_not_served"`
		NotClaimed           []string `json:"not_claimed"`
	}
	data, err = os.ReadFile(factoryFixture + "/oracle.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &plan); err != nil {
		t.Fatal(err)
	}
	t.Logf("oracle versions %v", oracle.Versions)
	for _, m := range plan.Raising {
		if oracle.Raised[m] == "" {
			t.Errorf("module %s did not raise", m)
		}
	}
	for m, why := range oracle.Raised {
		t.Logf("module %s raised: %s", m, why)
	}
	served := map[string]bool{}
	for _, s := range oracle.Served {
		served[s.Method+" "+s.Path] = true
	}
	snapshot, _ := indexFactoryFixture(t)
	claimed := map[string]bool{}
	var condNotServed []string
	for _, p := range factoryPaths(snapshot) {
		key := p.Method + " " + p.Path
		claimed[key] = true
		if served[key] {
			continue
		}
		if !p.Conditional {
			t.Errorf("unconditional %s is not served by FastAPI", key)
			continue
		}
		condNotServed = append(condNotServed, key)
	}
	var notClaimed []string
	for key := range served {
		if !claimed[key] {
			notClaimed = append(notClaimed, key)
		}
	}
	sort.Strings(condNotServed)
	sort.Strings(notClaimed)
	sort.Strings(plan.ConditionalNotServed)
	sort.Strings(plan.NotClaimed)
	if strings.Join(condNotServed, "\n") != strings.Join(plan.ConditionalNotServed, "\n") {
		t.Errorf("conditional paths not served:\n%s\nwant\n%s", strings.Join(condNotServed, "\n"), strings.Join(plan.ConditionalNotServed, "\n"))
	}
	if strings.Join(notClaimed, "\n") != strings.Join(plan.NotClaimed, "\n") {
		t.Errorf("served and not claimed:\n%s\nwant\n%s", strings.Join(notClaimed, "\n"), strings.Join(plan.NotClaimed, "\n"))
	}
	t.Logf("served %d, claimed %d (conditional not served %d, not claimed %d)", len(served), len(claimed), len(condNotServed), len(notClaimed))
}
