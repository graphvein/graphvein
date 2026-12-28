// Package scantest makes Git checkouts of committed fixtures for tests: the
// scanner asks Git which files belong to a project (ADR 0144).
package scantest

import (
	"context"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/scan"
)

// names are the inert names fixtures store folders under, because this
// repository's own ignore rules match the real ones (AGENTS.md).
var names = map[string]string{"_build": "build", "_dist": "dist", "_vendor": "vendor", "_agents": ".agents", "_repos": ".repos", "_graphveinignore": ".graphveinignore"}

// Checkout copies the fixture folder into a new Git checkout, with the real
// folder names restored and every file tracked, and returns its folder.
func Checkout(t testing.TB, fixture string) string {
	t.Helper()
	root := t.TempDir()
	source := os.DirFS(fixture)
	err := fs.WalkDir(source, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(source, p)
		if err != nil {
			return err
		}
		parts := strings.Split(p, "/")
		for i, part := range parts {
			if name, ok := names[part]; ok {
				parts[i] = name
			}
		}
		full := filepath.Join(root, filepath.FromSlash(path.Join(parts...)))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			return err
		}
		return os.WriteFile(full, data, 0o644)
	})
	if err != nil {
		t.Fatalf("copying %s: %v", fixture, err)
	}
	for _, args := range [][]string{{"init", "-q"}, {"add", "-f", "."}} {
		if out, err := scan.GitCommand(context.Background(), root, args...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	return root
}
