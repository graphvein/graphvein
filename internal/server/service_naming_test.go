package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/store"
)

// TestServiceNaming previews, writes and removes a service name through
// the Settings edit on both backends (rows RS-11..RS-15): the presets with
// their evidence, the routes that move, the views right after the write
// without a new index run, the contradiction with Compose and the name
// another service has.
func TestServiceNaming(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		root := indexServices(t, write)
		f := serveTryFixture(t, root, read, "")
		presets := func(folder string) nameResponse {
			t.Helper()
			var out nameResponse
			decodeStrict(t, f.do(http.MethodGet, serviceNamePath+"?folder="+folder, nil), 200, &out)
			return out
		}
		preview := func(folder, service, action string) namePreview {
			t.Helper()
			var out namePreview
			decodeStrict(t, f.do(http.MethodPost, serviceNamePath, nameRequest{Folder: folder, Service: service, Action: action}), 200, &out)
			return out
		}
		labels := func(list []movedRoutes) string {
			data, _ := json.Marshal(list)
			return string(data)
		}
		save := func(p namePreview) {
			t.Helper()
			if p.Text == nil {
				t.Fatalf("refused: %v", *p.Refused)
			}
			var cfg struct{ Token string }
			if err := json.Unmarshal(f.do(http.MethodGet, configPath, nil).Body.Bytes(), &cfg); err != nil {
				t.Fatal(err)
			}
			auth := func(r *http.Request) { r.Header.Set(tokenHeader, cfg.Token) }
			var step configEditResponse
			decodeStrict(t, f.do(http.MethodPost, configPath, configEditRequest{BaseHash: p.BaseHash, Text: p.Text}, auth), 200, &step)
			if step.Diff != p.Diff || step.ReindexNeeded {
				t.Fatalf("the edit differs from the preview or asks for an index run: %+v", step)
			}
			decodeStrict(t, f.do(http.MethodPost, configPath, configEditRequest{BaseHash: p.BaseHash, Text: p.Text, Apply: true, ResultHash: step.ResultHash}, auth), 200, &step)
		}
		services := func() string {
			var out servicesResponse
			decodeStrict(t, f.do(http.MethodGet, servicesPath, nil), 200, &out)
			var keys []string
			for _, s := range out.Services {
				keys = append(keys, s.Key)
			}
			return strings.Join(keys, " ")
		}

		legacy := presets("legacy")
		if legacy.Routes != 4 || fmt.Sprint(legacy.Choices) != "[{. 15} {legacy/admin 2}]" || legacy.Owner.Key != "folder:legacy" || legacy.Current != nil {
			t.Errorf("legacy: %+v", legacy)
		}
		var values []string
		for _, p := range legacy.Presets {
			values = append(values, p.Value)
		}
		// reports and reports-dev share a folder, so neither is joined; db
		// runs a database image; the manifest and the folder have one name.
		if got := strings.Join(values, " "); got != "compose:reports compose:reports-dev legacy" {
			t.Errorf("presets: %s", got)
		}
		if got := presets("reports").Presets[0]; !strings.HasSuffix(got.Label, ", built from this folder") || got.File == nil {
			t.Errorf("reports' first preset: %+v", got)
		}
		if p := legacy.Presets[2]; p.Label != "legacy (from package.json)" {
			t.Errorf("manifest preset: %+v", p)
		}
		if p := presets("tools").Presets; p[len(p)-1].Label != "tools (folder name)" {
			t.Errorf("folder preset: %+v", p)
		}
		wantError(t, f.do(http.MethodGet, serviceNamePath+"?folder=../x", nil), 400, "bad_request")
		wantError(t, f.do(http.MethodGet, serviceNamePath+"?folder=nope", nil), 404, "not_found")

		// Nothing is written by a preview.
		p := preview("legacy", "billing", "")
		if p.Moves != 4 || labels(p.From) != `[{"key":"folder:legacy","label":"legacy/","known":false,"routes":4}]` || p.Label != "billing" || len(p.Notices) != 0 {
			t.Errorf("preview: %+v", p)
		}
		if _, err := os.Stat(filepath.Join(root, "graphvein.yaml")); err == nil {
			t.Fatal("the preview wrote graphvein.yaml")
		}
		save(p)
		if got := services(); got != "billing cart jobs pay user folder:reports folder:tools" {
			t.Errorf("services after naming: %s", got)
		}
		if rec := f.do(http.MethodGet, openapiPath+"?service=billing", nil); !strings.Contains(rec.Body.String(), `"rule": "declared"`) {
			t.Errorf("billing's document does not say it is declared: %.700s", rec.Body)
		}
		if c := presets("legacy").Current; c == nil || c.Service != "billing" {
			t.Errorf("current: %+v", c)
		}
		// A deeper service keeps its routes.
		save(preview("legacy/admin", "compose:db", ""))
		if p := preview("legacy", "kubernetes:prod/billing", ""); p.Moves != 0 || labels(p.Kept) != `[{"key":"db","label":"db","known":true,"routes":2}]` {
			t.Errorf("changing the reference moves routes: %+v", p)
		}
		// The name of a Compose service: apart, with a notice, and the
		// Compose service keeps its key and so its address.
		p = preview("tools", "cart", "")
		if p.Label != "cart (tools/)" || len(p.Notices) != 1 || !strings.Contains(p.Notices[0], "Another service has this name. They stay apart and are shown as cart (cart/) and cart (tools/).") || p.Moves != 1 {
			t.Errorf("same name: %+v", p)
		}
		// A reference to nothing, an address that loses its service and a
		// layout the write changes are said.
		if p := preview("tools", "compose:nosuch", ""); p.Refused != nil || strings.Join(p.Notices, "|") != "No indexed Compose file has a service nosuch." {
			t.Errorf("unknown reference: %+v", p)
		}
		if p := preview("tools", "kubernetes:prod/api", ""); strings.Join(p.Notices, "|") != "No indexed Kubernetes manifest has a Service prod/api." {
			t.Errorf("unknown reference: %+v", p)
		}
		saved, err := os.ReadFile(filepath.Join(root, "graphvein.yaml"))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, "graphvein.yaml"), []byte(string(saved)+"tryit:\n    environments:\n        - {name: dev, label: local, base_urls: {\"compose:cart@cart\": \"http://h:1\", \"folder:tools@tools\": \"http://h:2\"}}\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if p := preview("tools", "compose:cart", ""); p.Moves != 1 || strings.Join(p.Notices, "|") != "Try it: the address of cart in dev is not used until you confirm it again.|Try it: the address of tools/ in dev is not used until you confirm it again.|Saving also puts graphvein.yaml in Graphvein's layout (two spaces, LF line ends). Removing the name later does not bring the old layout back." {
			t.Errorf("addresses: %+v", p)
		}
		if err := os.WriteFile(filepath.Join(root, "graphvein.yaml"), saved, 0o644); err != nil {
			t.Fatal(err)
		}
		// Contradicting Compose is said before it is written, and shown.
		p = preview("cart", "basket", "")
		if len(p.Notices) != 1 || !strings.Contains(p.Notices[0], "Compose gives this folder another name: cart (compose.yaml:2)") || labels(p.To) != `[{"key":"folder:cart","label":"cart/","known":false,"routes":3}]` {
			t.Errorf("contradiction: %+v", p)
		}
		save(p)
		o := presets("cart").Owner
		if o.Known || len(o.Conflict) != 1 || o.Conflict[0].Name != "cart" || len(o.Declared) != 1 || o.Declared[0].Service != "basket" {
			t.Errorf("owner: %+v", o)
		}
		save(preview("cart", "", "remove"))
		save(preview("legacy/admin", "", "remove"))
		p = preview("legacy", "", "remove")
		if labels(p.To) != `[{"key":"folder:legacy","label":"legacy/","known":false,"routes":4}]` {
			t.Errorf("removal: %+v", p)
		}
		save(p)
		if got := services(); got != "cart jobs pay user folder:legacy folder:reports folder:tools" {
			t.Errorf("services after removing: %s", got)
		}
		for _, tc := range [][3]string{{"nope", "x", ""}, {"legacy", "a b", ""}, {"legacy", "member:other", ""}, {"legacy/", "x", ""}, {"legacy", "", "remove"}} {
			if p := preview(tc[0], tc[1], tc[2]); p.Refused == nil || p.Text != nil {
				t.Errorf("%v is not refused: %+v", tc, p)
			}
		}
		// Naming creates no link and changes no record.
		if n, err := read.EdgesOfKind(t.Context(), "fixture", "calls_route"); err != nil || len(n) != 0 {
			t.Errorf("links: %v %v", n, err)
		}
	})
}
