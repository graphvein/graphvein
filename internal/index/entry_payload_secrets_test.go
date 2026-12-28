package index

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
	"github.com/graphvein/graphvein/internal/scan"
	"github.com/graphvein/graphvein/internal/secretmask/planted"
	"github.com/graphvein/graphvein/internal/store"
)

// TestPayloadRowHoldsNoSecret: neither row of a Python file with planted
// credentials holds one, on either backend, staged facts included
// (ADR 0122, ADR 0006 Revision 3).
func TestPayloadRowHoldsNoSecret(t *testing.T) {
	stagingBackends(t, func(t *testing.T, open func() (store.Store, string)) {
		ctx := context.Background()
		root := t.TempDir()
		values := planted.Write(t, "../../testdata/fixtures/secrets-in-code", root, true)
		const path = "py/app/cli.py"
		source, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		if err != nil {
			t.Fatal(err)
		}
		if len(values.Find(source)) == 0 {
			t.Fatal("cli.py holds no planted value")
		}
		s, repository := open()
		opt := Options{Repository: repository, Parser: parse.Options{Workers: 2, CacheDir: parsetest.CacheDir(t)}}
		if _, err := Emit(ctx, root, s, io.Discard, opt); err != nil {
			t.Fatal(err)
		}
		scanned, err := scan.Walk(ctx, root)
		if err != nil {
			t.Fatal(err)
		}
		version, checked := fmt.Sprintf("%s/max=%d", Version, 2<<20), 0
		for _, f := range scanned.Files {
			if f.Record.Path != path {
				continue
			}
			for _, row := range []string{path, store.EntryCachePath(path)} {
				payload, err := s.FactCache(ctx, repository, row, f.Record.ContentHash, version)
				if err != nil || !bytes.Contains(payload, []byte("<~")) {
					t.Errorf("the row %s has no masked piece (%d bytes): %v", row, len(payload), err)
				}
				if found := values.Find(payload); len(found) > 0 {
					t.Errorf("the row %s holds %v", row, found)
				}
				checked++
			}
		}
		if checked != 2 {
			t.Errorf("%d rows checked", checked)
		}
	})
}
