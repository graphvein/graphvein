package outside

import (
	"os"
	"path/filepath"
	"testing"
)

// TestDigestSeesEveryChange: the digest of a recording is the digest of the
// same reads later while nothing has changed, and another one after a change
// of anything a read gave.
func TestDigestSeesEveryChange(t *testing.T) {
	root := t.TempDir()
	put := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	put("a", "one")
	if err := os.Mkdir(filepath.Join(root, "d"), 0o755); err != nil {
		t.Fatal(err)
	}
	r := Record(root + string(filepath.Separator))
	ReadFile(root, "a")
	ReadFile(root, "missing")
	Lstat(root, "a")
	Stat(root, "d")
	ReadDir(root, "d")
	ReadDir(root, "gone")
	r.Stop()
	r.Stop()
	ReadFile(root, "late")
	probes, sum := r.Probes()
	if len(probes) != 6 {
		t.Fatalf("probes %v", probes)
	}
	if Digest(root, probes) != sum {
		t.Fatal("the digest differs although nothing changed")
	}
	for _, change := range []struct {
		name     string
		do, undo func()
	}{
		{"content", func() { put("a", "two") }, func() { put("a", "one") }},
		{"a new file", func() { put("missing", "") }, func() { os.Remove(filepath.Join(root, "missing")) }},
		{"a removed file", func() { os.Remove(filepath.Join(root, "a")) }, func() { put("a", "one") }},
		{"an entry of a folder", func() { put("d/x", "") }, func() { os.Remove(filepath.Join(root, "d", "x")) }},
		{"a new folder", func() { os.Mkdir(filepath.Join(root, "gone"), 0o755) }, func() { os.Remove(filepath.Join(root, "gone")) }},
	} {
		change.do()
		if Digest(root, probes) == sum {
			t.Errorf("%s: the digest is the same", change.name)
		}
		change.undo()
		if Digest(root, probes) != sum {
			t.Errorf("%s: the digest differs after the change was undone", change.name)
		}
	}
}

// TestChangeDuringTheRecording: a file that gives two contents in one
// recording matches no later read.
func TestChangeDuringTheRecording(t *testing.T) {
	root := t.TempDir()
	file := filepath.Join(root, "a")
	os.WriteFile(file, []byte("one"), 0o644)
	r := Record(root)
	defer r.Stop()
	ReadFile(root, "a")
	os.WriteFile(file, []byte("two"), 0o644)
	ReadFile(root, "a")
	probes, sum := r.Probes()
	if Digest(root, probes) == sum {
		t.Fatal("the last content counts as the recorded one")
	}
}
