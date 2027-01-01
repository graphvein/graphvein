package index_test

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/localdeps"
	"github.com/graphvein/graphvein/internal/golden"
)

// TestLocalDependencies indexes the local-dependencies fixture: no import of a
// dependency from a folder of the repository leads to a package from outside.
func TestLocalDependencies(t *testing.T) {
	const fixture = "../../testdata/fixtures/local-dependencies"
	root := t.TempDir()
	err := filepath.WalkDir(fixture, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, err := filepath.Rel(fixture, p)
		if err != nil {
			return err
		}
		to := filepath.Join(root, strings.ReplaceAll(filepath.ToSlash(rel), "_vendor", "vendor"))
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(to, data, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	s, opt := open(t), options(t)
	emit(t, root, s, opt)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]string{"imports": {}, "outside": {}, "diagnostics": {}}
	for _, n := range snapshot.Nodes {
		if n.Kind == "external" {
			got["outside"] = append(got["outside"], n.QualifiedName)
		}
	}
	for _, e := range snapshot.Edges {
		if e.Kind == "imports" {
			got["imports"] = append(got["imports"], e.Source+" -> "+e.Target)
		}
	}
	for _, d := range snapshot.Diagnostics {
		if d.Code == localdeps.Code {
			got["diagnostics"] = append(got["diagnostics"], d.Message)
		}
	}
	golden.Check(t, fixture+".golden.json", got)
}

// TestManyLocalDependencies: a project that imports little else than its own
// folders loses more edges than the later passes add.
func TestManyLocalDependencies(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"package.json":             `{"name":"a","dependencies":{"near":"file:vendor/near"}}`,
		"vendor/near/package.json": `{"name":"near","main":"index.js"}`,
		"vendor/near/index.js":     "export const x = 1;\n",
	}
	for i := range 50 {
		files[fmt.Sprintf("src/f%d.ts", i)] = "import { x } from \"near\";\nx;\n"
	}
	for name, text := range files {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(root, name)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	s, opt := open(t), options(t)
	emit(t, root, s, opt)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	told := 0
	for _, d := range snapshot.Diagnostics {
		if d.Code == localdeps.Code {
			told++
		}
	}
	if told != 50 {
		t.Errorf("%d files with a dropped import, want 50", told)
	}
	for _, e := range snapshot.Edges {
		if e.Kind == "imports" {
			t.Errorf("import %s of a folder of the project is kept", e.Target)
		}
	}
}
