package index_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/store"
)

// projectEffectHTTP keeps the requests of Effect's HTTP client and the outside
// systems they reach.
func projectEffectHTTP(t *testing.T, s store.Store) effectProjection {
	t.Helper()
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	p := effectProjection{Nodes: []contract.Node{}, Edges: []contract.Edge{}, Diagnostics: []contract.Diagnostic{}}
	mine := map[string]bool{}
	for _, n := range snapshot.Nodes {
		if n.Attributes["library"] == "effect" || n.Attributes["framework"] == "effect" || n.Attributes["framework"] == "nextjs" || n.Kind == "external_system" {
			p.Nodes, mine[n.Identity] = append(p.Nodes, n), true
		}
	}
	for _, e := range snapshot.Edges {
		if mine[e.Source] || mine[e.Target] {
			p.Edges = append(p.Edges, e)
		}
	}
	for _, d := range snapshot.Diagnostics {
		if strings.HasPrefix(d.Code, "effect_http_") || d.Code == "framework_not_read" {
			p.Diagnostics = append(p.Diagnostics, d)
		}
	}
	return p
}

// TestEffectHTTP indexes the fixtures of Effect's HTTP client and servers (ADR
// 0153). An unchanged second index must give the same records from the cached
// payload.
func TestEffectHTTP(t *testing.T) {
	out := map[string]effectProjection{}
	for _, project := range []string{"v4", "v3", "beta"} {
		root := t.TempDir()
		if err := os.CopyFS(root, os.DirFS(filepath.Join("../../testdata/fixtures/effect-http", project))); err != nil {
			t.Fatal(err)
		}
		s, o := open(t), options(t)
		first, _, _ := emit(t, root, s, o)
		out[project] = projectEffectHTTP(t, s)
		second, summary, _ := emit(t, root, s, o)
		if string(first) != string(second) {
			t.Errorf("%s: an unchanged index gives other records", project)
		}
		if summary.Dropped != 0 {
			t.Errorf("%s: dropped %d", project, summary.Dropped)
		}
	}
	for _, project := range []string{"v4", "v3", "next", "adverse", "layered"} {
		root := t.TempDir()
		if err := os.CopyFS(root, os.DirFS(filepath.Join("../../testdata/fixtures/effect-servers", project))); err != nil {
			t.Fatal(err)
		}
		s, o := open(t), options(t)
		first, _, _ := emit(t, root, s, o)
		out["servers "+project] = projectEffectHTTP(t, s)
		second, summary, _ := emit(t, root, s, o)
		if string(first) != string(second) || summary.Dropped != 0 {
			t.Errorf("servers %s: an unchanged index gives other records, or drops %d", project, summary.Dropped)
		}
	}
	links := map[string]string{}
	for _, e := range out["servers adverse"].Edges {
		if e.Kind == "calls_route" {
			links[e.Source] = e.Target
			if e.Provenance != "inferred" || e.Confidence >= 0.9 {
				t.Errorf("%s: the base is not known, the link says %s %v", e.Source, e.Provenance, e.Confidence)
			}
		}
	}
	if len(links) != 1 || links["client_call:src/calls.ts#explore.GET%20%22%2Fregistry%2Fexplore%22"] != "route:src/routes.ts#GET%20%2Fregistry%2Fexplore" {
		t.Errorf("links %v", links)
	}
	golden.Check(t, "../../testdata/fixtures/effect-http.golden.json", out)
}

// TestEffectCommands indexes the commands and tools of Effect programs (ADR
// 0153).
func TestEffectCommands(t *testing.T) {
	out := map[string]effectProjection{}
	for _, project := range []string{"commands/v4", "commands/v3", "commands/given", "tools/v4"} {
		root := t.TempDir()
		if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/effect-"+project)); err != nil {
			t.Fatal(err)
		}
		s, o := open(t), options(t)
		first, _, _ := emit(t, root, s, o)
		snapshot, err := s.Dump(context.Background(), "fixture")
		if err != nil {
			t.Fatal(err)
		}
		p := effectProjection{Nodes: []contract.Node{}, Edges: []contract.Edge{}, Diagnostics: []contract.Diagnostic{}}
		for _, n := range snapshot.Nodes {
			if n.Kind == "cli_command" || n.Kind == "mcp_tool" {
				p.Nodes = append(p.Nodes, n)
			}
		}
		for _, e := range snapshot.Edges {
			if strings.HasPrefix(e.Target, "cli_command:") || strings.HasPrefix(e.Target, "mcp_tool:") {
				p.Edges = append(p.Edges, e)
			}
		}
		for _, d := range snapshot.Diagnostics {
			if d.Code == "entry_registrations_unread" || d.Code == "entry_record_refused" || d.Code == "framework_not_read" {
				p.Diagnostics = append(p.Diagnostics, d)
			}
		}
		out[project] = p
		second, summary, _ := emit(t, root, s, o)
		if string(first) != string(second) || summary.Dropped != 0 {
			t.Errorf("%s: an unchanged index gives other records, or drops %d", project, summary.Dropped)
		}
	}
	golden.Check(t, "../../testdata/fixtures/effect-commands.golden.json", out)
}
