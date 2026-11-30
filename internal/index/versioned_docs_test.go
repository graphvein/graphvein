package index_test

import (
	"context"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/golden"
)

// TestVersionedDocs checks the versioned-docs fixture (T096 D): every row
// of the versioned documentation claim contract is reached, calls in a
// Docusaurus versioned docs folder carry the versioned_docs attribute and
// link as the same call elsewhere does (same match and confidence), each
// link carrying the versioned_docs assumption last, calls in every other
// layout carry neither, and the golden of every client_call with its
// route edges and link assumptions.
func TestVersionedDocs(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/versioned-docs")); err != nil {
		t.Fatal(err)
	}
	tags := map[string]int{}
	clients.SetVersionedDocsTagHook(func(row string) { tags[row]++ })
	defer clients.SetVersionedDocsTagHook(nil)
	s, opt := open(t), options(t)
	emit(t, root, s, opt)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	edges := map[string][]contract.Edge{}
	for _, e := range snapshot.Edges {
		if e.Kind == "calls_route" {
			edges[e.Source] = append(edges[e.Source], e)
		}
	}
	versioned := map[string]bool{
		"docs/versioned_docs/version-1.0.0/examples/list.js": true,
		"docs/versioned_docs/version-1.0.0/examples/gone.js": true,
		"docs/versioned_docs/version-2.0.0-beta/list.js":     true,
	}
	var projection []map[string]any
	seen := map[string]bool{}
	for _, n := range snapshot.Nodes {
		if n.Kind != "client_call" {
			continue
		}
		seen[n.File] = true
		key := fmt.Sprintf("%s:%d", n.File, n.Span.StartLine)
		_, marked := n.Attributes["versioned_docs"]
		if marked != versioned[n.File] {
			t.Errorf("%s: versioned_docs attribute %v, want %v", key, marked, versioned[n.File])
		}
		var assumptions []clients.LinkAssumption
		for _, e := range edges[n.Identity] {
			if e.Confidence != 0.9 {
				t.Errorf("%s: link confidence %v, want 0.9 as the same call outside a copy", key, e.Confidence)
			}
			list := clients.LinkAssumptions(n.Attributes, e.Target)
			hasVD := slices.ContainsFunc(list, func(a clients.LinkAssumption) bool { return a.ID == clients.AssumeVersionedDocs })
			if hasVD != versioned[n.File] {
				t.Errorf("%s: link assumptions %v", key, list)
			}
			if hasVD && (list[len(list)-1].ID != clients.AssumeVersionedDocs || !strings.Contains(list[len(list)-1].Text, n.File[:strings.Index(n.File, "/version-")+len("/version-")])) {
				t.Errorf("%s: the versioned_docs assumption comes last and names the copy: %v", key, list)
			}
			assumptions = append(assumptions, list...)
		}
		status, _ := n.Attributes["status"].(string)
		wantLinked := !strings.HasSuffix(n.File, "gone.js")
		if (status == "linked") != wantLinked || (len(edges[n.Identity]) == 1) != wantLinked {
			t.Errorf("%s: status %s with %d links", key, status, len(edges[n.Identity]))
		}
		projection = append(projection, map[string]any{"identity": n.Identity, "attributes": n.Attributes, "edges": edges[n.Identity], "link_assumptions": assumptions})
	}
	for _, file := range []string{
		"docs/versioned_docs/version-1.0.0/examples/list.js", "docs/versioned_docs/version-1.0.0/examples/gone.js",
		"docs/versioned_docs/version-2.0.0-beta/list.js", "docs/docs/examples/list.js",
		"docs/blog_versioned_docs/version-1.0.0/list.js", "docs/site/Versioned_Docs/version-1.0.0/list.js",
		"docs/other/versioned_docs/Version-1.0.0/list.js", "docs/version-1.0.0/list.js",
		"docs/versioned_docs/version-/list.js", "docs/versioned_docs/list.js", "docs/versioned_docs/version-3.0.0.js",
	} {
		if !seen[file] {
			t.Errorf("%s has no client call", file)
		}
	}
	sort.Slice(projection, func(i, j int) bool {
		return projection[i]["identity"].(string) < projection[j]["identity"].(string)
	})
	golden.Check(t, "../../testdata/fixtures/versioned-docs.golden.json", map[string]any{"client_calls": projection})
	for _, row := range clients.VersionedDocsRows {
		if tags[row] == 0 {
			t.Errorf("the fixture reaches no %s branch", row)
		}
	}
	for row := range tags {
		if !slices.Contains(clients.VersionedDocsRows, row) {
			t.Errorf("a branch reports %s, which is not a versioned documentation row", row)
		}
	}
}
