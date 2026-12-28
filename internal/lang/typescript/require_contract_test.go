package typescript_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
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

const (
	requireFixture    = "../../../testdata/fixtures/commonjs-require"
	requireGoldenPath = "../../../testdata/fixtures/commonjs-require.golden.json"
)

var requireRowID = regexp.MustCompile(`^\|\s*((?:RQ|MA)-[0-9]+)\s*\|`)

// copyRequireFixture copies the CommonJS require fixture to a temporary
// directory and restores its inert names (its README).
func copyRequireFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(requireFixture)); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(root, "app", "lib", "_vendor"), filepath.Join(root, "app", "lib", "vendor")); err != nil {
		t.Fatal(err)
	}
	return root
}

// emitRequireFixture indexes the fixture through the indexer (the
// production path) and returns the stream.
func emitRequireFixture(t *testing.T, root string) []byte {
	t.Helper()
	ctx := context.Background()
	s, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	var stream bytes.Buffer
	opt := index.Options{Repository: "fixture", GeneratedAt: "2026-12-20T00:00:00Z", Parser: parse.Options{Workers: 2, CacheDir: parsetest.CacheDir(t)}}
	if _, err := index.Emit(ctx, root, s, &stream, opt); err != nil {
		t.Fatal(err)
	}
	return stream.Bytes()
}

// TestCommonJSRequireContract keeps the CommonJS require and module-alias
// rows 1:1: the row ids of the "CommonJS require sites" section of
// docs/lang/typescript-structure.md and requireRows in the same order,
// every default-branch form the rows add named in the "Default branch D"
// section and counted by the fixture, and every row reached when the
// indexer indexes testdata/fixtures/commonjs-require.
func TestCommonJSRequireContract(t *testing.T) {
	data, err := os.ReadFile(structureDoc)
	if err != nil {
		t.Fatal(err)
	}
	doc := strings.ReplaceAll(string(data), "\r\n", "\n")
	var ids []string
	for _, line := range strings.Split(doc, "\n") {
		if m := requireRowID.FindStringSubmatch(line); m != nil {
			ids = append(ids, m[1])
		}
	}
	var code []string
	rows := map[string]bool{}
	for _, row := range typescript.RequireRows {
		code = append(code, row.ID)
		rows[row.ID] = true
		if row.Claim == "" {
			t.Errorf("row %s has no claim", row.ID)
		}
	}
	if strings.Join(ids, " ") != strings.Join(code, " ") {
		t.Errorf("document rows %v, requireRows %v", ids, code)
	}
	_, section, ok := strings.Cut(doc, "\n## Default branch D\n")
	if !ok {
		t.Fatal(`the document has no "## Default branch D" section`)
	}
	section, _, _ = strings.Cut(section, "\n## ")
	for _, form := range typescript.RequireUnreadForms {
		if !strings.Contains(section, "`"+form+"`") {
			t.Errorf("default branch section does not name form %s", form)
		}
	}

	var mu sync.Mutex
	reached := map[string]bool{}
	typescript.SetRequireTagHook(func(row string) {
		mu.Lock()
		defer mu.Unlock()
		reached[row] = true
	})
	defer typescript.SetRequireTagHook(nil)
	stream := emitRequireFixture(t, copyRequireFixture(t))
	for _, row := range typescript.RequireRows {
		if !reached[row.ID] {
			t.Errorf("row %s: no fixture case reaches it", row.ID)
		}
	}
	for id := range reached {
		if !rows[id] {
			t.Errorf("a branch reports %q, which is not a require row", id)
		}
	}
	counted := map[string]bool{}
	for _, line := range bytes.Split(stream, []byte("\n")) {
		var d struct{ Type, Code, Message string }
		if json.Unmarshal(line, &d) != nil || d.Type != "diagnostic" || d.Code != "ts_structure_unread" {
			continue
		}
		for _, form := range typescript.RequireUnreadForms {
			if strings.Contains(d.Message, form+"=") {
				counted[form] = true
			}
		}
	}
	for _, form := range typescript.RequireUnreadForms {
		if !counted[form] {
			t.Errorf("form %s: no fixture case counts it", form)
		}
	}
}

// TestCommonJSRequireGolden indexes testdata/fixtures/commonjs-require and
// checks its imports and calls edges and its import diagnostics
// (ts_structure_unread, unresolved_import) against the golden file; every
// require of the fixture is commented with its row and expected outcome.
func TestCommonJSRequireGolden(t *testing.T) {
	stream := emitRequireFixture(t, copyRequireFixture(t))
	type record struct {
		Type, Kind, Source, Target, Code, File, Message, Provenance string
		Confidence                                                  float64
		Evidence                                                    []struct {
			Span struct {
				StartLine int `json:"start_line"`
			}
		}
	}
	var out []string
	for _, line := range bytes.Split(stream, []byte("\n")) {
		var r record
		if json.Unmarshal(line, &r) != nil {
			continue
		}
		switch {
		case r.Type == "edge" && (r.Kind == "imports" || r.Kind == "calls"):
			var lines []string
			for _, e := range r.Evidence {
				lines = append(lines, strconv.Itoa(e.Span.StartLine))
			}
			tier := ""
			if r.Provenance != "fact" {
				tier = " " + r.Provenance + " " + strconv.FormatFloat(r.Confidence, 'f', -1, 64)
			}
			out = append(out, r.Kind+" "+r.Source+" -> "+r.Target+" @"+strings.Join(lines, ",")+tier)
		case r.Type == "diagnostic" && (r.Code == "ts_structure_unread" || r.Code == "unresolved_import"):
			out = append(out, r.Code+" "+r.File+": "+r.Message)
		}
	}
	sort.Strings(out)
	golden.Check(t, requireGoldenPath, out)
}
