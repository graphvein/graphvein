package mcp

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/graphvein/graphvein/internal/store"
)

// TestMCPUnknowns checks the unknowns tool (row MC-45, claim row HR-31) on
// the help-read-more fixture: the questions of the couldn't-read panel in
// rank order with their presets and the kind's assumption id, no hidden
// value, and no write.
func TestMCPUnknowns(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := t.TempDir()
		if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/help-read-more")); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"production", "development"} {
			if err := os.Rename(filepath.Join(root, "web", "_env."+name), filepath.Join(root, "web", ".env."+name)); err != nil {
				t.Fatal(err)
			}
		}
		indexRepository(t, root, w, "help")
		out := runSession(t, Options{Root: root, Repository: "help", Store: s, Version: "test", Now: fixedNow, FreshnessReuse: time.Hour}, root, []toolCall{
			{"unknowns", args()},
			{"unknowns", args("kind", "env_base")},
		})
		data, _ := json.Marshal(out.Calls)
		if strings.Contains(string(data), "demo:demo") || strings.Contains(string(data), "planted-hrm-token") {
			t.Error("a hidden value reached the MCP answer")
		}
		all, _ := out.Calls[0].Envelope.(map[string]any)
		results, _ := all["results"].([]any)
		if len(results) != 4 {
			t.Fatalf("results %v", all)
		}
		first, _ := results[0].(map[string]any)
		if first["kind"] != "route_prefix" || first["assumption"] != "user_declared_route_prefix" {
			t.Errorf("first question %v", first)
		}
		one, _ := out.Calls[1].Envelope.(map[string]any)
		if r, _ := one["results"].([]any); len(r) != 1 {
			t.Errorf("kind filter %v", one["results"])
		}
	})
}
