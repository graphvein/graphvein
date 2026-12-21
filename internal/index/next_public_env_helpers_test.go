package index_test

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// restoreInertNames gives a copied fixture's inert names (`_env.local`,
// `_env.production.local`, `_gitignore`) their real names, as the
// fixture READMEs describe.
func restoreInertNames(t *testing.T, root string) {
	t.Helper()
	var renames [][2]string
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		switch name := d.Name(); {
		case name == "_gitignore":
			renames = append(renames, [2]string{p, filepath.Join(filepath.Dir(p), ".gitignore")})
		case strings.HasPrefix(name, "_env"):
			renames = append(renames, [2]string{p, filepath.Join(filepath.Dir(p), "."+strings.TrimPrefix(name, "_"))})
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range renames {
		if err := os.Rename(r[0], r[1]); err != nil {
			t.Fatal(err)
		}
	}
}
