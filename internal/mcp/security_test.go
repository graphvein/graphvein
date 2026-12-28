package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/server"
	"github.com/graphvein/graphvein/internal/store"
)

// TestSecurityLogins checks row MC-60 on routes, procedures and server
// actions: the order is the view's, a check has its place, a reason stands
// once, and the first list names the entries by identities other tools take.
func TestSecurityLogins(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := copyFixtureTest(t, "../../testdata/fixtures/login-checks", nil)
		indexRepository(t, root, w, "logins")
		opt := Options{Root: root, Repository: "logins", Store: s, Version: "test", Now: fixedNow}
		c := startSession(t, opt)
		defer c.close()
		c.initialize()
		reader := server.NewReader(server.Options{Root: root, Repository: "logins", Store: s, Version: "test"})
		defer reader.Close()
		view := func(path string) map[string]any {
			t.Helper()
			raw, err := reader.Read(t.Context(), path, nil)
			if err != nil {
				t.Fatal(err)
			}
			v, err := decode(raw)
			if err != nil {
				t.Fatal(err)
			}
			return v
		}
		ids := func(rows any, key string) []string {
			var out []string
			for _, raw := range listOf(rows) {
				m, _ := raw.(map[string]any)
				out = append(out, str(m[key]))
			}
			return out
		}
		all := callEnvelope(t, c, "security", map[string]any{"kind": "login_checks", "state": "all", "limit": 500})
		if got, want := ids(all["results"], "id"), ids(view("/api/v0/access")["rows"], "id"); len(want) < 100 || !reflect.DeepEqual(got, want) {
			t.Errorf("%d rows, want the view's %d in its order", len(got), len(want))
		}
		first := callEnvelope(t, c, "security", map[string]any{})
		if got, want := ids(first["results"], "id"), ids(view("/api/v0/security")["first"], "id"); len(want) == 0 || !reflect.DeepEqual(got, want) {
			t.Errorf("first %v, want %v", got, want)
		}
		kinds := map[string]bool{}
		for _, raw := range listOf(all["results"]) {
			m, _ := raw.(map[string]any)
			kinds[str(m["kind"])] = true
			switch state := m["state"]; {
			case state == "seen" && (len(listOf(m["checks"])) == 0 || m["reason_id"] != nil):
				t.Errorf("a check seen without its place: %v", m)
			case state == "not_known" && m["reason_id"] == nil && m["why"] == nil:
				t.Errorf("not known without a reason: %v", m)
			case state == "none_seen" && m["checks"] != nil:
				t.Errorf("none seen with a check: %v", m)
			}
		}
		if !kinds[""] || !kinds["server_action"] || !kinds["rpc_procedure"] {
			t.Errorf("kinds %v", kinds)
		}
		none := callEnvelope(t, c, "security", map[string]any{"kind": "login_checks"})
		for _, raw := range listOf(none["results"]) {
			if m, _ := raw.(map[string]any); m["state"] != "none_seen" {
				t.Errorf("the default lists %v", m)
			}
		}
		data, err := json.Marshal(all)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), filepath.Dir(root)) {
			t.Error("the answer holds a path of the machine")
		}
	})
}

// TestSecurityOutsidePaths: a file a Compose file names outside the
// repository is counted, and its path is in no answer.
func TestSecurityOutsidePaths(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := t.TempDir()
		compose := "include:\n  - ../private-infra/compose.yml\n  - /srv/private-infra/more.yml\n  - missing/compose.yml\nservices:\n  db:\n    image: postgres:18\n    ports: [\"5432:5432\"]\n"
		if err := os.WriteFile(filepath.Join(root, "compose.yml"), []byte(compose), 0o644); err != nil {
			t.Fatal(err)
		}
		indexRepository(t, root, w, "outside")
		c := startSession(t, Options{Root: root, Repository: "outside", Store: s, Version: "test", Now: fixedNow})
		defer c.close()
		c.initialize()
		for _, a := range []map[string]any{{}, {"detail": "full"}, {"kind": "ports"}, {"kind": "ports", "detail": "full"}} {
			env := callEnvelope(t, c, "security", a)
			data, err := json.Marshal(env)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Contains(string(data), "private-infra") || strings.Contains(string(data), root) {
				t.Errorf("%v names a path outside the repository: %s", a, data)
			}
			if a["detail"] == "full" && !strings.Contains(string(data), `"files":["compose.yml"]`) {
				t.Errorf("%v does not name the file that names them: %s", a, data)
			}
		}
	})
}

// TestSecurityOutsideSystems checks row MC-60 on the kinds outside_systems and
// uncalled_routes: a system has its calls and routes as numbers and names, a call
// without a known address follows, and an assumption stands once.
func TestSecurityOutsideSystems(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := copyFixtureTest(t, "../../testdata/fixtures/security-outside", nil)
		if err := os.Rename(filepath.Join(root, "_compose.yml"), filepath.Join(root, "compose.yml")); err != nil {
			t.Fatal(err)
		}
		indexRepository(t, root, w, "outside")
		c := startSession(t, Options{Root: root, Repository: "outside", Store: s, Version: "test", Now: fixedNow})
		defer c.close()
		c.initialize()
		env := callEnvelope(t, c, "security", map[string]any{"kind": "outside_systems"})
		byHost, unknown := map[string]map[string]any{}, 0
		for _, raw := range listOf(env["results"]) {
			m, _ := raw.(map[string]any)
			if m["address"] == "not known" {
				unknown++
				continue
			}
			byHost[str(m["host"])] = m
		}
		if len(byHost) != 9 || unknown != 10 {
			t.Errorf("%d systems and %d calls: %v", len(byHost), unknown, env["results"])
		}
		if m := byHost["status.planted-page.com"]; m["encryption"] != "mixed" || str(m["calls"]) != "2" || m["at"] != "src/calls.ts:5" || m["places"] != nil {
			t.Errorf("a system called both ways: %v", m)
		}
		if m := byHost["maps.planted-tiles.com"]; m["provenance"] != "inferred" || m["assumption"] != "outside.base_class" {
			t.Errorf("a system through a base class: %v", m)
		}
		data, err := json.Marshal(env)
		if err != nil {
			t.Fatal(err)
		}
		for text, want := range map[string]int{"Graphvein assumes that the base class": 1, "planted-query": 0, "planted-password": 0, "vscode://": 0} {
			if got := strings.Count(string(data), text); got != want {
				t.Errorf("%q stands %d times, want %d", text, got, want)
			}
		}
		full, err := json.Marshal(callEnvelope(t, c, "security", map[string]any{"kind": "outside_systems", "detail": "full"}))
		if err != nil || !strings.Contains(string(full), "http://status.planted-page.com") || strings.Contains(string(full), "vscode://") {
			t.Errorf("full: %v %s", err, full)
		}
		routes := callEnvelope(t, c, "security", map[string]any{"kind": "uncalled_routes"})
		for _, raw := range listOf(routes["results"]) {
			if m, _ := raw.(map[string]any); m["known"] != false || str(m["verdict"]) == "" || str(m["at"]) == "" {
				t.Errorf("a route whose callers are not known: %v", m)
			}
		}
		if len(listOf(routes["results"])) != 4 {
			t.Errorf("%d routes", len(listOf(routes["results"])))
		}
	})
}
