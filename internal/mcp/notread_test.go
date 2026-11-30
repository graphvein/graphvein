package mcp

import (
	"os"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/store"
)

// TestOverviewFrameworksNotRead checks the overview tool's T084 field: the
// architecture answer's frameworks_not_read in the summary, and one unknown
// naming the count, declared only, never used.
func TestOverviewFrameworksNotRead(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := t.TempDir()
		if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/frameworks-not-read")); err != nil {
			t.Fatal(err)
		}
		indexRepository(t, root, w, "fnr")
		c := startSession(t, Options{Root: root, Repository: "fnr", Store: s, Version: "test", Now: fixedNow})
		defer c.close()
		c.initialize()
		env := callEnvelope(t, c, "overview", map[string]any{})
		summary, _ := env["summary"].(map[string]any)
		fnr, _ := summary["frameworks_not_read"].(map[string]any)
		list, _ := fnr["frameworks"].([]any)
		if known, _ := fnr["known"].(bool); !known || len(list) != 10 {
			t.Fatalf("frameworks_not_read %v", fnr)
		}
		found := false
		for _, u := range env["unknowns"].([]any) {
			m, _ := u.(map[string]any)
			if m["kind"] == "frameworks_not_read" {
				found = true
				text, _ := m["text"].(string)
				if !strings.HasPrefix(text, "10 frameworks declared") || !strings.Contains(text, "does not say they are used") {
					t.Errorf("unknown text %q", text)
				}
			}
		}
		if !found {
			t.Errorf("no frameworks_not_read unknown in %v", env["unknowns"])
		}
	})
}
