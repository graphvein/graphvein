package sqlalchemy

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/python"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
)

const fixtureDir = "../../../../testdata/fixtures/sqlalchemy-models"

// dirSources reads every file of a fixture directory.
func dirSources(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		out[filepath.ToSlash(rel)] = string(b)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// linkSources parses the Python sources and links them as the index does.
func linkSources(t testing.TB, sources map[string]string) Result {
	t.Helper()
	files, raw := parseSources(t, sources)
	return Link(Input{Python: files, Resolver: newResolver(files, raw), Sources: raw})
}

func newResolver(files map[string]facts.Facts, raw map[string][]byte) *python.ModuleResolver {
	return python.NewModuleResolver(files, raw)
}

// parseSources parses the Python sources and extracts their facts.
func parseSources(t testing.TB, sources map[string]string) (map[string]facts.Facts, map[string][]byte) {
	t.Helper()
	files, raw := map[string]facts.Facts{}, map[string][]byte{}
	var paths []string
	for f, s := range sources {
		raw[f] = []byte(s)
		if strings.HasSuffix(f, ".py") {
			paths = append(paths, f)
		}
	}
	sort.Strings(paths)
	jobs := make([]parse.Job, len(paths))
	for i, f := range paths {
		jobs[i] = parse.Job{Language: "python", Source: raw[f]}
	}
	err := parse.Consume(context.Background(), jobs, parse.Options{Workers: 2, CacheDir: parsetest.CacheDir(t)}, func(i int, r parse.Result) {
		if r.Err != nil || r.Root == nil {
			t.Fatalf("%s: %v", paths[i], r.Err)
		}
		files[paths[i]] = python.Extract(paths[i], raw[paths[i]], r.Root)
	})
	if err != nil {
		t.Fatal(err)
	}
	return files, raw
}
