package index_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/graphvein/graphvein/internal/golden"
)

// TestGoIgnoredFile checks row OB-GO4: a package variable is not read where
// the folder holds a Go file that Git ignores, which may set it.
func TestGoIgnoredFile(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/go-ignored-file")); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root, "_gitignore"), filepath.Join(root, ".gitignore")); err != nil {
		t.Fatal(err)
	}
	s, opt := open(t), options(t)
	emit(t, root, s, opt)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]any{}
	for _, n := range snapshot.Nodes {
		if n.Kind == "client_call" {
			got[n.File] = n.Attributes
		}
	}
	golden.Check(t, "../../testdata/fixtures/go-ignored-file.golden.json", got)
}
