package outboundrs

import (
	"context"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/rust"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
)

// load extracts the Rust files of a source map and builds the module
// resolver over its manifests.
func load(t *testing.T, sources map[string]string) (map[string]facts.Facts, *rust.ModuleResolver) {
	t.Helper()
	var paths []string
	for p := range sources {
		if strings.HasSuffix(p, ".rs") {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	var jobs []parse.Job
	for _, p := range paths {
		jobs = append(jobs, parse.Job{Language: "rust", Source: []byte(sources[p])})
	}
	results, err := parse.Batch(context.Background(), jobs, parse.Options{CacheDir: parsetest.CacheDir(t)})
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]facts.Facts{}
	raw := map[string][]byte{}
	for i, p := range paths {
		if results[i].Err != nil || results[i].SyntaxError {
			t.Fatalf("%s: %v", p, results[i].Err)
		}
		files[p] = rust.Extract(p, []byte(sources[p]), results[i].Root)
	}
	for p, s := range sources {
		raw[p] = []byte(s)
	}
	return files, rust.NewModuleResolver(files, raw)
}

// loadDir reads every file of a fixture directory.
func loadDir(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		data, err := os.ReadFile(p)
		out[filepath.ToSlash(rel)] = string(data)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}
