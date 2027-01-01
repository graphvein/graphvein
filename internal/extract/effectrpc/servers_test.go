package effectrpc

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
)

const serverFixtures = "../../../testdata/fixtures/effect-servers"

// TestRoutes compares the routes of the fixtures with what a server of the
// real library answers: a request is answered when a route has its path, and
// the endpoint that answers is the one the route names.
func TestRoutes(t *testing.T) {
	parameter := regexp.MustCompile(`\\\{\w+\\\}`)
	// Requests that a route answers whose path is not read.
	unread := map[string]bool{"v4 GET /orders/7": true, "adverse GET /things": true, "adverse GET /spread/rest": true, "adverse GET /api/users": true, "adverse GET /m/mounted": true, "adverse GET /second/chosen": true}
	for _, project := range []string{"v4", "v3", "adverse", "layered"} {
		data, err := os.ReadFile(filepath.Join(serverFixtures, "oracle", project+".json"))
		if err != nil {
			t.Fatal(err)
		}
		var oracle struct {
			Served map[string]struct {
				Status int
				Body   string
			}
		}
		if err := json.Unmarshal(data, &oracle); err != nil {
			t.Fatal(err)
		}
		nodes, _, diagnostics := Routes(fixtureAt(t, serverFixtures, project))
		used, conditional := map[string]bool{}, false
		for probe, answer := range oracle.Served {
			method, path, _ := strings.Cut(probe, " ")
			var found *contract.Node
			for i, n := range nodes {
				m := n.Attributes["method"].(string)
				if m != method && m != "ANY" && !(m == "GET" && method == "HEAD") {
					continue
				}
				for _, p := range n.Attributes["paths"].([]map[string]any) {
					re := parameter.ReplaceAllString(regexp.QuoteMeta(p["template"].(string)), "[^/]+")
					if regexp.MustCompile("^"+strings.ReplaceAll(re, `\{\*\}`, ".*")+"$").MatchString(path) && (found == nil || !strings.Contains(p["template"].(string), "{")) {
						found, used[n.Identity], conditional = &nodes[i], true, p["conditional"] == true
					}
				}
			}
			switch {
			case answer.Status == 404 && found != nil && !conditional:
				t.Errorf("%s: %s is claimed by %s; the server has no such route", project, probe, found.Identity)
			case answer.Status == 200 && found == nil && !unread[project+" "+probe]:
				t.Errorf("%s: %s is answered and not read", project, probe)
			case found != nil && found.Attributes["endpoint"] != nil && answer.Body != `"`+found.Attributes["endpoint"].(string)+`"`:
				t.Errorf("%s: %s is answered by %s, not by %v", project, probe, answer.Body, found.Attributes["endpoint"])
			}
		}
		for _, n := range nodes {
			if len(n.Attributes["paths"].([]map[string]any)) > 0 && !used[n.Identity] {
				t.Errorf("%s: no probe asks for %s", project, n.Identity)
			}
		}
		codes := map[string]int{}
		for _, d := range diagnostics {
			codes[d.Code]++
		}
		if project == "v4" && (codes[diagnosticNotServed] != 1 || codes[diagnosticPath] != 1) {
			t.Errorf("diagnostics %+v", diagnostics)
		}
		want := map[string]map[string]string{
			"adverse": {"src/apis.ts effect_http_path_unread": "1 route of an Effect server", "src/apis.ts effect_http_handlers_unread": "could not read the handler of 1 endpoint", "src/routes.ts effect_http_path_unread": "2 routes of an Effect server"},
			"layered": {"src/server.ts effect_http_path_unread": "3 routes in this file are not listed: they are made with HttpRouter of @effect/platform"},
		}[project]
		if want != nil && len(want) != len(diagnostics) {
			t.Errorf("%s: diagnostics %+v", project, diagnostics)
		}
		for _, d := range diagnostics {
			if text, ok := want[d.File+" "+d.Code]; want != nil && (!ok || !strings.Contains(d.Message, text)) {
				t.Errorf("%s: %s: %s", project, d.File, d.Message)
			}
		}
		if t.Failed() {
			for _, n := range nodes {
				t.Logf("%s %s paths %v", project, n.Identity, n.Attributes["paths"])
			}
		}
	}
}
