package scan

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// TestLinksThatHideNothing: a link to a file or folder the walk reads under
// its own path is no gap; one that leads outside, nowhere, to what is left out
// or to an ignored file is.
func TestLinksThatHideNothing(t *testing.T) {
	outside, root := t.TempDir(), t.TempDir()
	for name, text := range map[string]string{"src/a.go": "package a\n", "src/sub/b.go": "package b\n", "secret.txt": "x\n", "node_modules/c/c.js": "1\n", "own/picture.bin": "\x00\x01", ".gitignore": "secret.txt\n"} {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(outside, "d.go"), []byte("package d\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for link, target := range map[string]string{
		"to-file.go": "src/a.go", "to-folder": "src/sub", "aa-before": "src", "src/up": "../own", "twice": "to-folder", "picture": "own/picture.bin",
		"gap-outside": outside, "gap-nowhere": "missing", "gap-left-out": "node_modules/c", "gap-ignored": "secret.txt", "gap-loop": "gap-loop",
	} {
		if err := os.Symlink(target, filepath.Join(root, filepath.FromSlash(link))); err != nil {
			t.Skip(err)
		}
	}
	result, err := Walk(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	var gaps []string
	for _, d := range result.Diagnostics {
		if d.Code == "symlink" {
			gaps = append(gaps, d.File)
		}
	}
	slices.Sort(gaps)
	if want := []string{"gap-ignored", "gap-left-out", "gap-loop", "gap-nowhere", "gap-outside"}; !slices.Equal(gaps, want) {
		t.Errorf("gaps %v, want %v", gaps, want)
	}
	// The link itself stays an entry that was not read.
	if !slices.Contains(result.Skipped, "to-folder/") {
		t.Errorf("skipped %v", result.Skipped)
	}
}
