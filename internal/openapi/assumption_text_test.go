package openapi

import "testing"

// TestPathEntryAssumptionTexts keeps the text a path entry gives one of its
// assumptions (a Spring path names its file); an assumption without one has
// none, and the reader uses the general text.
func TestPathEntryAssumptionTexts(t *testing.T) {
	const text = "no environment variable changes server.servlet.context-path from app/application.yml"
	entries := readEntries([]any{map[string]any{"template": "/a", "resolution": "literal", "assumptions": []any{"SM-V1", "SM-V5"},
		"assumption_texts": map[string]any{"SM-V1": text}}})
	got := entries[0].stated()
	want := []Assumption{{ID: "SM-V1", From: "path_entry", Text: text}, {ID: "SM-V5", From: "path_entry"}}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("stated %+v, want %+v", got, want)
	}
}
