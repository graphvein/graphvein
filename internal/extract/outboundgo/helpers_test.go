package outboundgo

import (
	"context"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/routes"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/golang"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
)

// loadFixture extracts every Go file of a fixture directory as the index
// does, and reads its go.mod files.
func loadFixture(t *testing.T, dir string) (map[string]facts.Facts, map[string][]byte) {
	t.Helper()
	files := map[string]facts.Facts{}
	sources := map[string][]byte{}
	var jobs []parse.Job
	var names []string
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || !d.Type().IsRegular() {
			return err
		}
		rel, _ := filepath.Rel(dir, p)
		rel = filepath.ToSlash(rel)
		src, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		sources[rel] = src
		if strings.HasSuffix(rel, ".go") {
			jobs = append(jobs, parse.Job{Language: "go", Source: src})
			names = append(names, rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	results, err := parse.Batch(context.Background(), jobs, parse.Options{CacheDir: parsetest.CacheDir(t)})
	if err != nil {
		t.Fatal(err)
	}
	for i, r := range results {
		if r.Err != nil {
			t.Fatal(r.Err)
		}
		files[names[i]] = golang.Extract(names[i], sources[names[i]], r.Root)
	}
	return files, sources
}

// fixtureRoutes runs the Go route linker on a fixture's facts.
func fixtureRoutes(t *testing.T, files map[string]facts.Facts, sources map[string][]byte) []contract.Node {
	t.Helper()
	nodes, _, _, _ := routes.LinkGoCounted(files, sources, nil, 0)
	return nodes
}
