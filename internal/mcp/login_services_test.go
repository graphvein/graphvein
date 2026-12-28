package mcp

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/graphvein/graphvein/internal/store"
)

// TestLoginAcrossServicesAnswers: an agent gets the sentences of the page:
// what a login check asks another service, what it rests on, and who calls a
// route that has none.
func TestLoginAcrossServicesAnswers(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := copyFixtureTest(t, "../../testdata/fixtures/login-check-hub", nil)
		indexRepository(t, root, w, "hub")
		answer := func(tool string, a map[string]any) string {
			got := runSession(t, Options{Root: root, Repository: "hub", Store: s, Version: "test", Now: fixedNow, FreshnessReuse: time.Hour}, root, []toolCall{{tool, a}})
			data, err := json.Marshal(got)
			if err != nil {
				t.Fatal(err)
			}
			return strings.ReplaceAll(string(data), `\"`, `"`)
		}
		has := func(name, body string, want ...string) {
			for _, x := range want {
				if !strings.Contains(body, x) {
					t.Errorf("%s does not say %q:\n%s", name, x, body)
				}
			}
		}
		has("endpoint /b-remote", answer("endpoint", args("target", "GET /b-remote")),
			"remote_login asks GET /verify of users (orchestrator/main.py:21) and answers 401 when that refuses.", "{USERS_URL}/verify reaches GET /verify of users")
		has("endpoint /orders", answer("endpoint", args("target", "GET /orders")),
			"Called by 4 routes of orchestrator: 3 with a login check, 1 without: GET /d-open.", "docker-compose.yml publishes no port of orders.")
		has("endpoints", answer("endpoints", args()), `"front":"called by 4 routes of orchestrator, 1 without a login check"`)
	})
}
