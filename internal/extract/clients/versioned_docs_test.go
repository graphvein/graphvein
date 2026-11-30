package clients

import (
	"os"
	"slices"
	"strings"
	"testing"
)

// TestVDContract keeps the versioned documentation claim contract table
// of docs/extract/clients.md and VersionedDocsRows 1:1 (T096 D): same
// rows in the same order, the default branch last, and a tagged branch
// for every row.
func TestVDContract(t *testing.T) {
	data, err := os.ReadFile("../../../docs/extract/clients.md")
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	const heading = "\n### Versioned documentation claim contract\n"
	i := strings.Index(text, heading)
	if i < 0 {
		t.Fatal("no versioned documentation claim contract table")
	}
	var rows []string
	started := false
	for _, line := range strings.Split(text[i+len(heading):], "\n") {
		if !strings.HasPrefix(line, "|") {
			if started {
				break
			}
			continue
		}
		started = true
		if strings.HasPrefix(line, "| Row |") || strings.HasPrefix(line, "|---") {
			continue
		}
		rows = append(rows, strings.TrimSpace(strings.Split(line, "|")[1]))
	}
	if !slices.Equal(rows, VersionedDocsRows) {
		t.Errorf("docs rows %v, code rows %v", rows, VersionedDocsRows)
	}
	if n := strings.Count(text, "| VD-"); n != len(VersionedDocsRows) {
		t.Errorf("docs/extract/clients.md has %d VD rows, the code table %d", n, len(VersionedDocsRows))
	}
	if last := VersionedDocsRows[len(VersionedDocsRows)-1]; last != "VD-U" {
		t.Errorf("the default branch must come last, got %s", last)
	}
	source, err := os.ReadFile("versioned_docs.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range VersionedDocsRows {
		if !strings.Contains(string(source), `vdTag("`+row+`")`) {
			t.Errorf("no branch reports %s", row)
		}
	}
}

// TestVersionedDocsFolder checks row VD-1's path reading against the
// forms row VD-U lists.
func TestVersionedDocsFolder(t *testing.T) {
	for _, c := range []struct {
		file, folder, version string
	}{
		{"docs/versioned_docs/version-1.9.0/API-Reference/a.js", "docs/versioned_docs/version-1.9.0", "1.9.0"},
		{"versioned_docs/version-next/a.js", "versioned_docs/version-next", "next"},
		{"a/versioned_docs/version-1/b/versioned_docs/version-2/c.js", "a/versioned_docs/version-1", "1"},
		{"docs/versioned_docs/list.js/version-1/a.js", "", ""},
		{"docs/docs/a.js", "", ""},
		{"docs/blog_versioned_docs/version-1.0.0/a.js", "", ""},
		{"docs/Versioned_Docs/version-1.0.0/a.js", "", ""},
		{"docs/versioned_docs/Version-1.0.0/a.js", "", ""},
		{"docs/version-1.0.0/a.js", "", ""},
		{"docs/versioned_docs/version-/a.js", "", ""},
		{"docs/versioned_docs/a.js", "", ""},
		{"docs/versioned_docs/version-3.0.0.js", "", ""},
	} {
		folder, version, ok := versionedDocsFolder(c.file)
		if folder != c.folder || version != c.version || ok != (c.folder != "") {
			t.Errorf("%s: %q %q %v, want %q %q", c.file, folder, version, ok, c.folder, c.version)
		}
	}
}
