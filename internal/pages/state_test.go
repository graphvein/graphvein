package pages

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestDocumentLines: the lines a page may show of a document are the ones that
// were handed out, masked and without characters that do not show.
func TestDocumentLines(t *testing.T) {
	root := t.TempDir()
	key := "AKIA" + "Z7QW3NBX5LRT2VKD"
	write := func(s string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, "README.md"), []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("# shop\n\nIt takes orders.\u202e\naws_key = \"" + key + "\"\n" + strings.Repeat("é", maxShownLine) + "\n\nThe next paragraph.\n")
	d := newDisk(root)
	run := d.read("README.md")[2:5]
	was := Place{Kind: KindDocument, File: "README.md", Name: "README.md", Line: 9, Excerpt: &Excerpt{Lines: 3, Hash: hashLines(run), Roll: rollLines(run)}}
	x := &Index{facts: &facts{disk: d}}
	got := x.document(was)
	if got.State != Current || got.Now.Line != 3 || len(got.Lines) != 3 || got.Lines[0] != "It takes orders." || strings.Contains(got.Lines[1], key) || !strings.HasSuffix(got.Lines[2], "é …") || len(got.Lines[2]) > maxShownLine+8 {
		t.Errorf("%+v", got)
	}
	x.Refresh()
	write("# shop\n\nIt takes returns.\n")
	if got := x.document(was); got.State != Changed || got.Lines != nil {
		t.Errorf("%+v", got)
	}
	was.File = "../README.md"
	if got := x.document(was); got.State != Gone || got.Lines != nil {
		t.Errorf("%+v", got)
	}
}

// TestUnreadUsesMarkNothing: a page written before the places named the uses
// that were not read stays as it is, and so does one whose number of them changes;
// a use that was read since marks the statement.
func TestUnreadUsesMarkNothing(t *testing.T) {
	before := []string{"handled by update_item", "reads item (inferred)"}
	for _, unread := range []string{"may use tables in other ways", "may use tables", "may be used at more places", "there may be more"} {
		for _, n := range []int{1, 2} {
			if now := append(slices.Clone(before), unreadUses(unread, n)); !slices.Equal(firm(now), before) {
				t.Errorf("%q", firm(now))
			}
		}
	}
	if slices.Equal(firm(append(slices.Clone(before), "writes item (inferred)")), before) {
		t.Error("a use that was read since is not seen")
	}
}
