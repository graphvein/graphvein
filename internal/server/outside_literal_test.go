package server

import (
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/store"
)

// TestOutsideSystemsAgree checks that the map, Security and the API page give
// one answer about a written public host, whoever sends the request (row CE9).
func TestOutsideSystemsAgree(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := t.TempDir()
		writeFiles(t, root, map[string]string{
			"go.mod": "module example.com/shop\n\ngo 1.26\n",
			"check.go": `package shop

import "net/http"

type lazy struct{}

func (lazy) Value() *http.Client { return http.DefaultClient }

var client lazy

func Check() {
	req, _ := http.NewRequest("POST", "https://challenges.cloudflare.com/verify", nil)
	client.Value().Do(req)
}

func Known() { http.Get("https://hcaptcha.com/verify") }
`,
			"tools/labels.ts": "export const labels = () => fetch(\"https://api.github.com/labels\");\n",
			"web/own.ts":      "export const own = () => fetch(\"/api/items\");\n",
		})
		indexRoot(t, root, w)
		opt := testOptions(root, s)
		arch := notReadBody[struct {
			ExternalSystems []archExternal `json:"external_systems"`
		}](t, opt, "/api/v0/architecture")
		var hosts []string
		for _, x := range arch.ExternalSystems {
			hosts = append(hosts, x.Host)
			if want := x.Host == "challenges.cloudflare.com"; (x.Inferred > 0) != want {
				t.Errorf("%s: inferred %d", x.Host, x.Inferred)
			}
		}
		if got := strings.Join(hosts, " "); got != "api.github.com challenges.cloudflare.com hcaptcha.com" {
			t.Errorf("the map shows %s", got)
		}
		for _, k := range notReadBody[securityResponse](t, opt, "/api/v0/security").Kinds {
			if k.Kind == outsideKind && k.Count != len(hosts) {
				t.Errorf("security counts %d, the map %d", k.Count, len(hosts))
			}
		}
		calls := notReadBody[struct {
			Transports []struct {
				Transport string `json:"transport"`
				Calls     struct {
					ByStatus map[string]int `json:"by_status"`
				} `json:"calls"`
			} `json:"transports"`
		}](t, opt, "/api/v0/api/endpoints").Transports[0].Calls.ByStatus
		if calls["external"] != 3 || calls["unplaced"] != 0 || calls["unmatched"] != 1 {
			t.Errorf("calls %v", calls)
		}
	})
}
