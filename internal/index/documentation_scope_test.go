package index_test

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/testscope"
)

// TestDocumentationScope checks row DS-L1 (T124) on the answer-scope
// fixture: the calls in documentation folders (DS-1, DS-2, DS-3) carry
// scope "documentation", the others none, and labelling changes no link:
// the same fixture with docs.exclude of every path gives the same call
// edges, statuses, matches and confidences, without the label.
func TestDocumentationScope(t *testing.T) {
	reached := map[string]bool{}
	testscope.SetDocTagHook(func(row string) { reached[row] = true })
	defer testscope.SetDocTagHook(nil)
	index := func(config string) (map[string]contract.Node, []contract.Edge) {
		root := t.TempDir()
		if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/answer-scope")); err != nil {
			t.Fatal(err)
		}
		if config != "" {
			if err := os.WriteFile(filepath.Join(root, "graphvein.yaml"), []byte(config), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		s, opt := open(t), options(t)
		emit(t, root, s, opt)
		snapshot, err := s.Dump(context.Background(), "fixture")
		if err != nil {
			t.Fatal(err)
		}
		calls := map[string]contract.Node{}
		for _, n := range snapshot.Nodes {
			if n.Kind == "client_call" {
				calls[n.Identity] = n
			}
		}
		var edges []contract.Edge
		for _, e := range snapshot.Edges {
			if e.Kind == "calls_route" {
				edges = append(edges, e)
			}
		}
		sort.Slice(edges, func(i, j int) bool { return edges[i].Source+edges[i].Target < edges[j].Source+edges[j].Target })
		return calls, edges
	}
	labelled, edges := index("")
	documentation := map[string]bool{
		"docs/docs/api/delete-flow.js":                       true,
		"docs/docs/api/export.js":                            true,
		"docs/docs/api/archive.js":                           true,
		"site/versioned_docs/version-1.0/api/delete-flow.js": true,
		"website/docs/get-flow.js":                           true,
	}
	files := map[string]bool{}
	for _, n := range labelled {
		files[n.File] = true
		got := n.Attributes["scope"] == "documentation"
		if got != documentation[n.File] {
			t.Errorf("%s:%d: scope %v, want documentation %v", n.File, n.Span.StartLine, n.Attributes["scope"], documentation[n.File])
		}
	}
	// Row DS-P (review finding F4): a service in a documentation folder
	// that Compose builds (docs/server), a doc folder that registers a
	// route (doc/tools) and a docs folder a docker build command builds
	// an image from (docs/worker, an image_build record) keep their calls
	// production.
	for _, file := range []string{"docs/server/index.js", "doc/tools/preview.js", "docs/worker/sync.js"} {
		documentation[file] = false
	}
	for file := range documentation {
		if !files[file] {
			t.Errorf("no client call in %s", file)
		}
	}
	plain, plainEdges := index("version: 1\nrepository: fixture\ndocs:\n  exclude: ['**']\n")
	if !reflect.DeepEqual(edges, plainEdges) {
		t.Errorf("labelling changed the call edges:\n%v\n%v", edges, plainEdges)
	}
	if len(edges) == 0 {
		t.Error("the fixture links no call")
	}
	for id, n := range labelled {
		p, ok := plain[id]
		if !ok {
			t.Errorf("%s: missing without the label", id)
			continue
		}
		if p.Attributes["scope"] != nil {
			t.Errorf("%s: docs.exclude ['**'] still labels %v", id, p.Attributes["scope"])
		}
		attrs := map[string]any{}
		for k, v := range n.Attributes {
			if k != "scope" || v != "documentation" {
				attrs[k] = v
			}
		}
		if !reflect.DeepEqual(attrs, p.Attributes) {
			t.Errorf("%s: attributes other than the label differ:\n%v\n%v", id, attrs, p.Attributes)
		}
	}
	for _, row := range []string{"DS-1", "DS-2", "DS-3", "DS-X", "DS-P", "DS-U", "DS-L1"} {
		if !reached[row] {
			t.Errorf("row %s is not reached by the fixture", row)
		}
	}
}
