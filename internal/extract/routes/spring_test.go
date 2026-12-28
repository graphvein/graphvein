package routes_test

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/extract/routes"
	"github.com/graphvein/graphvein/internal/extract/routeshape"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/ingest"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/parse/parsetest"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/store/sqlite"
)

// indexSpring indexes a copy of a tree twice through the indexer and
// returns the stored snapshot; the second run parses nothing and gives the
// same stream.
func indexSpring(t *testing.T, tree string) store.Snapshot {
	t.Helper()
	ctx := context.Background()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(tree)); err != nil {
		t.Fatal(err)
	}
	s, err := sqlite.Open(ctx, filepath.Join(t.TempDir(), "index.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.Close() })
	opt := index.Options{Repository: "fixture", GeneratedAt: "2026-12-23T00:00:00Z", Parser: parse.Options{Workers: 2, CacheDir: parsetest.CacheDir(t)}}
	var first []byte
	for run := 0; run < 2; run++ {
		var stream bytes.Buffer
		summary, err := index.Emit(ctx, root, s, &stream, opt)
		if err != nil {
			t.Fatal(err)
		}
		data := append([]byte(nil), stream.Bytes()...)
		if _, err := ingest.StreamWithWrites(ctx, &stream, s); err != nil {
			t.Fatal(err)
		}
		if run == 1 && (!bytes.Equal(first, data) || summary.Parsed != 0) {
			t.Fatalf("replay parsed %d files or changed the stream", summary.Parsed)
		}
		first = data
	}
	snapshot, err := s.Dump(ctx, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	return snapshot
}

type springProjection struct {
	Nodes       []contract.Node
	Edges       []contract.Edge
	Diagnostics []contract.Diagnostic
}

// TestSpringFixture checks the routes, the links to them and the listed
// refusals of the fixture against the golden, and that the fixture reaches
// every tagged form of the contract.
func TestSpringFixture(t *testing.T) {
	var mu sync.Mutex
	tags := map[string]bool{}
	routes.SetSpringTag(func(tag string) { mu.Lock(); tags[tag] = true; mu.Unlock() })
	defer routes.SetSpringTag(nil)
	snapshot := indexSpring(t, "../../../testdata/fixtures/spring-mvc")
	var out springProjection
	for _, n := range snapshot.Nodes {
		if n.Kind == "route" || n.Kind == "client_call" {
			// TestSpringShapeFixture holds the shapes, TestSpringLoginFixture
			// the login checks.
			for _, key := range []string{routeshape.AttributeKey, routeshape.FullKey, routeshape.ModelUsesKey, routes.SpringValidationAttribute, logincheck.AttributeKey} {
				delete(n.Attributes, key)
			}
			out.Nodes = append(out.Nodes, n)
		}
	}
	for _, e := range snapshot.Edges {
		if e.Kind == "exposes_route" || e.Kind == "calls_route" || e.Kind == "contains" && strings.HasPrefix(e.Target, "route:") {
			out.Edges = append(out.Edges, e)
		}
	}
	for _, d := range snapshot.Diagnostics {
		if strings.HasPrefix(d.Code, "route_") || d.Code == "spring_routes_failed" || d.Code == "syntax_error" {
			out.Diagnostics = append(out.Diagnostics, d)
		}
	}
	golden.Check(t, "../../../testdata/fixtures/spring-mvc.golden.json", out)
	known := map[string]bool{}
	for _, r := range routes.SpringContract {
		for _, tag := range r.Tags {
			known[tag] = true
			if !tags[tag] {
				t.Errorf("form %s is not reached by the fixture", tag)
			}
		}
	}
	for tag := range tags {
		if !known[tag] {
			t.Errorf("the code reports %s, which the contract does not list", tag)
		}
	}
}

// TestSpringContract keeps the contract document and the code table 1:1:
// the rows in order with the forms they name, and the assumption texts.
func TestSpringContract(t *testing.T) {
	data, err := os.ReadFile("../../../docs/contract/claims/spring-mvc.md")
	if err != nil {
		t.Fatal(err)
	}
	doc := strings.ReplaceAll(string(data), "\r\n", "\n")
	var ids []string
	rows := map[string]string{}
	for _, m := range regexp.MustCompile(`(?m)^\| (SM-[A-Z0-9]+) \| (.*) \|$`).FindAllStringSubmatch(doc, -1) {
		if strings.HasPrefix(m[1], "SM-V") {
			generic := map[string]string{"SM-V1": strings.Replace(m[2], "<file>", "the application's configuration file", 1), "SM-V7": "the app doesn't run with a profile that would put another prefix in front of every path", "SM-V8": "the configuration server the app uses doesn't add a path prefix", "SM-V9": "the settings the app loads from outside the repository don't add a path prefix"}
			text := m[2]
			if g := generic[m[1]]; g != "" {
				text = g
				if m[2] != routes.SpringFilledTexts[m[1]] {
					t.Errorf("%s: document %q, code %q", m[1], m[2], routes.SpringFilledTexts[m[1]])
				}
			}
			if text != routes.PathAssumptionText[m[1]] || !routes.PathAssumptionPending[m[1]] {
				t.Errorf("%s: document %q, code %q", m[1], m[2], routes.PathAssumptionText[m[1]])
			}
			continue
		}
		ids = append(ids, m[1])
		rows[m[1]] = m[2]
	}
	var code []string
	for _, r := range routes.SpringContract {
		code = append(code, r.ID)
		for _, form := range r.Forms {
			if !strings.Contains(rows[r.ID], form) {
				t.Errorf("row %s does not name %q", r.ID, form)
			}
		}
	}
	if strings.Join(ids, " ") != strings.Join(code, " ") {
		t.Errorf("document rows %v\ncode rows %v", ids, code)
	}
}
