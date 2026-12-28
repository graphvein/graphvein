package typescript_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
	"github.com/graphvein/graphvein/internal/store/sqlite"
)

const svelteKitDoc = "../../../docs/lang/typescript-sveltekit.md"

var svelteKitRowID = regexp.MustCompile(`^\|\s*(SK-[0-9U]+)\s*\|`)

// TestSvelteKitContract keeps the SvelteKit generated configuration
// contract 1:1 (the rows of docs/lang/typescript-sveltekit.md and
// svelteKitRows in order), checks that indexing the fixture
// testdata/fixtures/sveltekit-alias reaches every row, and compares the
// fixture's client calls, calls_route and imports edges and SvelteKit
// diagnostics with its golden.
func TestSvelteKitContract(t *testing.T) {
	data, err := os.ReadFile(svelteKitDoc)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		if m := svelteKitRowID.FindStringSubmatch(line); m != nil {
			ids = append(ids, m[1])
		}
	}
	var code []string
	rows := map[string]bool{}
	for _, row := range typescript.SvelteKitRows {
		code = append(code, row.ID)
		rows[row.ID] = true
		if row.Claim == "" {
			t.Errorf("row %s has no claim", row.ID)
		}
	}
	if strings.Join(ids, " ") != strings.Join(code, " ") {
		t.Errorf("document rows %v, svelteKitRows %v", ids, code)
	}

	var mu sync.Mutex
	reached := map[string]bool{}
	typescript.SetSvelteKitTagHook(func(row string) {
		mu.Lock()
		defer mu.Unlock()
		reached[row] = true
	})
	defer typescript.SetSvelteKitTagHook(nil)
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../../testdata/fixtures/sveltekit-alias")); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	s, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	var stream bytes.Buffer
	opt := index.Options{Repository: "fixture", GeneratedAt: "2026-12-14T00:00:00Z", Parser: parse.Options{Workers: 2, CacheDir: parsetest.CacheDir(t)}}
	if _, err := index.Emit(ctx, root, s, &stream, opt); err != nil {
		t.Fatal(err)
	}
	for _, row := range typescript.SvelteKitRows {
		if !reached[row.ID] {
			t.Errorf("row %s: no fixture case reaches it", row.ID)
		}
	}
	for id := range reached {
		if !rows[id] {
			t.Errorf("a branch reports %s, which is not a contract row", id)
		}
	}

	type record struct {
		Type, Kind, Identity, Source, Target, File, Code, Message string
		Attributes                                                map[string]any
		Confidence                                                float64
		Provenance                                                string
	}
	var projected []any
	for _, line := range bytes.Split(stream.Bytes(), []byte("\n")) {
		var r record
		if len(line) == 0 || json.Unmarshal(line, &r) != nil {
			continue
		}
		switch {
		case r.Type == "node" && r.Kind == "client_call":
			projected = append(projected, map[string]any{"identity": r.Identity, "status": r.Attributes["status"], "base": r.Attributes["base"], "paths": r.Attributes["paths"]})
		case r.Type == "edge" && (r.Kind == "calls_route" || r.Kind == "imports" && !strings.Contains(r.Target, "external:")):
			projected = append(projected, map[string]any{"kind": r.Kind, "source": r.Source, "target": r.Target, "confidence": r.Confidence, "provenance": r.Provenance})
		case r.Type == "diagnostic" && (r.Code == "sveltekit_config_unread" || r.Code == "ts_structure_unread"):
			projected = append(projected, map[string]any{"code": r.Code, "file": r.File, "message": r.Message})
		}
	}
	sort.SliceStable(projected, func(i, j int) bool {
		a, _ := json.Marshal(projected[i])
		b, _ := json.Marshal(projected[j])
		return string(a) < string(b)
	})
	golden.Check(t, "../../../testdata/fixtures/sveltekit-alias.golden.json", projected)
}
