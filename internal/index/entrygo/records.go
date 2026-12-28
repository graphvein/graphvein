package entrygo

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/ingest"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/store/sqlite"
)

// RepoRoot returns the repository's root: the nearest directory above the
// test's working directory (its package directory) that holds go.mod, so
// that test packages at any depth find the fixtures.
func RepoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("no go.mod above the test's working directory")
		}
		dir = parent
	}
}

// Records indexes a Go entry fixture (T104 EGO, a directory under
// testdata/fixtures) and returns its
// cli_command and mcp_tool nodes, the edges touching them and the entry
// diagnostics, in stream order.
func Records(t *testing.T, fixture string) ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(filepath.Join(RepoRoot(t), "testdata/fixtures", fixture))); err != nil {
		t.Fatal(err)
	}
	return RecordsAt(t, root)
}

// Shipped makes RecordsAt read the inferred tier table as
// shipped (entry.GoInferred) instead of the fact tier.
var Shipped bool

// RecordsAt indexes a directory and returns its entry records as
// Records does: the fact tier (no assumption set admitted), unless
// the test override switches the inferred tier on or Shipped asks
// for the table as shipped.
func RecordsAt(t *testing.T, root string) ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
	t.Helper()
	if !Shipped {
		defer entry.SetFactOnly()()
	}
	data, _, _ := emit(t, root, open(t), options(t))
	var nodes []contract.Node
	var edges []contract.Edge
	var diags []contract.Diagnostic
	for _, line := range bytes.Split(bytes.TrimSpace(data), []byte("\n")) {
		var head struct {
			Type string `json:"type"`
			Kind string `json:"kind"`
			Code string `json:"code"`
		}
		if err := json.Unmarshal(line, &head); err != nil {
			t.Fatal(err)
		}
		switch {
		case head.Type == "node" && (head.Kind == entry.KindCommand || head.Kind == entry.KindTool):
			var n contract.Node
			if err := json.Unmarshal(line, &n); err != nil {
				t.Fatal(err)
			}
			nodes = append(nodes, n)
		case head.Type == "edge":
			var e contract.Edge
			if err := json.Unmarshal(line, &e); err != nil {
				t.Fatal(err)
			}
			if strings.HasPrefix(e.Target, entry.KindCommand+":") || strings.HasPrefix(e.Target, entry.KindTool+":") {
				edges = append(edges, e)
			}
		case head.Type == "diagnostic" && slices.Contains(entry.DiagnosticCodes, head.Code):
			var d contract.Diagnostic
			if err := json.Unmarshal(line, &d); err != nil {
				t.Fatal(err)
			}
			diags = append(diags, d)
		}
	}
	return nodes, edges, diags
}

// The index helpers of internal/index's tests (index_test.go), for the
// Go entry point tests that run in test packages of their own (so that no
// test package runs near go test's default time limit).

func options(t *testing.T) index.Options {
	return index.Options{Repository: "fixture", GeneratedAt: "2026-10-05T00:00:00Z", Parser: parse.Options{Workers: 4, CacheDir: parsetest.CacheDir(t)}}
}

func open(t *testing.T) store.Store {
	t.Helper()
	s, err := sqlite.Open(context.Background(), filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	return s
}

func emit(t *testing.T, root string, s store.Store, opt index.Options) ([]byte, index.Summary, store.Writes) {
	t.Helper()
	var b bytes.Buffer
	summary, err := index.Emit(context.Background(), root, s, &b, opt)
	if err != nil {
		t.Fatal(err)
	}
	writes, err := ingest.StreamWithWrites(context.Background(), bytes.NewReader(b.Bytes()), s)
	if err != nil {
		t.Fatal(err)
	}
	return b.Bytes(), summary, writes
}
