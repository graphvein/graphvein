package index_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/extract/routes"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/store"
)

// copyHelpFixture copies the help-read-more fixture to a temporary root,
// restoring the inert environment file names (_env.* to .env.*).
func copyHelpFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/help-read-more")); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"production", "development"} {
		if err := os.Rename(filepath.Join(root, "web", "_env."+name), filepath.Join(root, "web", ".env."+name)); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// helpDeclarations is a graphvein.yaml answering the fixture's route
// prefix and environment base questions.
const helpDeclarations = `version: 1
routes:
  prefixes:
    - hop: mount:server/api.go#API%20r.Route%28base%29
      value: /api
      registration: sha256:3d172e4a7a760f747c55dfc064d04afef9f4852aea28857fffbb9eef512cbeeb
clients:
  env_bases:
    - expression: import.meta.env.VITE_HRM_API
      environments:
        production: /api
        development: http://localhost:9201/api
      use: production
`

// TestDeclaredPrefixesAndEnvBases checks the declarations layer of ADR
// 0108 (rows HR-15..HR-23): without graphvein.yaml the fixture's routes
// have no full path and its calls link in the unknown-prefix tier
// (suffix 0.6); with the route prefix and environment base declared, a
// warm re-index parses no file, the routes gain full paths carrying
// user_declared_route_prefix, the calls link exactly (0.9, inferred) with
// the assumptions named, and a stale declaration applies to nothing.
func TestDeclaredPrefixesAndEnvBases(t *testing.T) {
	root := copyHelpFixture(t)
	s, opt := open(t), options(t)
	emit(t, root, s, opt)
	before := dumpCalls(t, s)
	for id, c := range before {
		if c.linked && c.confidence != 0.6 {
			t.Errorf("without declarations %s links at %v, want the unknown-prefix tier 0.6", id, c.confidence)
		}
	}
	if err := os.WriteFile(filepath.Join(root, "graphvein.yaml"), []byte(helpDeclarations), 0o644); err != nil {
		t.Fatal(err)
	}
	_, summary, _ := emit(t, root, s, opt)
	if summary.Parsed != 0 {
		t.Errorf("a declaration is a link-time input: the warm run parsed %d files", summary.Parsed)
	}
	snap, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	var projection []map[string]any
	for _, n := range snap.Nodes {
		if n.Kind != "route" {
			continue
		}
		paths := routes.PathAssumptions(n.Attributes)
		if len(paths) != 1 || !strings.HasPrefix(paths[0].Path, "/api/hrm/") || !slices.Contains(paths[0].Assumptions, routes.AssumeDeclaredPrefix) {
			t.Errorf("%s: declared path %+v", n.Identity, paths)
		}
		projection = append(projection, map[string]any{"identity": n.Identity, "paths": n.Attributes["paths"]})
	}
	after := dumpCalls(t, s)
	want := map[string][]string{
		"web/calls.ts:2":  {routes.AssumeDeclaredPrefix},
		"web/calls.ts:3":  {routes.AssumeDeclaredPrefix},
		"web/calls.ts:4":  {routes.AssumeDeclaredPrefix, clients.AssumeUserDeclaredEnvBase},
		"web/calls.ts:5":  {routes.AssumeDeclaredPrefix, clients.AssumeUserDeclaredEnvBase},
		"web/calls.ts:15": {routes.AssumeDeclaredPrefix},
	}
	for site, ids := range want {
		c, ok := after[site]
		if !ok || !c.linked || c.confidence != 0.9 || c.provenance != "inferred" {
			t.Errorf("%s: %+v, want an exact inferred link", site, c)
			continue
		}
		for _, id := range ids {
			if !slices.Contains(c.assumptions, id) {
				t.Errorf("%s: link assumptions %v lack %s", site, c.assumptions, id)
			}
		}
		projection = append(projection, map[string]any{"site": site, "target": c.target, "assumptions": c.assumptions, "confidence": c.confidence})
	}
	sort.Slice(projection, func(i, j int) bool { return fmt.Sprint(projection[i]) < fmt.Sprint(projection[j]) })
	golden.Check(t, "../../testdata/fixtures/help-read-more.golden.json", projection)

	// Row HR-23: an origin answer links by the path part it implies
	// (http://localhost:9201/api is /api for links), so using the
	// development value links the same calls as the production path.
	origin := strings.Replace(helpDeclarations, "use: production", "use: development", 1)
	if err := os.WriteFile(filepath.Join(root, "graphvein.yaml"), []byte(origin), 0o644); err != nil {
		t.Fatal(err)
	}
	emit(t, root, s, opt)
	viaOrigin := dumpCalls(t, s)
	for _, site := range []string{"web/calls.ts:4", "web/calls.ts:5"} {
		if c, want := viaOrigin[site], after[site]; !c.linked || c.target != want.target || c.confidence != 0.9 || !slices.Contains(c.assumptions, clients.AssumeUserDeclaredEnvBase) {
			t.Errorf("%s with the origin answer: %+v, want %+v", site, c, want)
		}
	}

	// Row HR-12: a declaration whose registration changed applies to
	// nothing and says why.
	stale := strings.Replace(helpDeclarations, "sha256:3d17", "sha256:0d17", 1)
	if err := os.WriteFile(filepath.Join(root, "graphvein.yaml"), []byte(stale), 0o644); err != nil {
		t.Fatal(err)
	}
	emit(t, root, s, opt)
	snap, err = s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, d := range snap.Diagnostics {
		found = found || d.Code == routes.DeclaredPrefixDiagnostic && strings.Contains(d.Message, "changed")
	}
	if !found {
		t.Errorf("no %s diagnostic for a stale registration", routes.DeclaredPrefixDiagnostic)
	}
	for _, n := range snap.Nodes {
		if n.Kind == "route" && len(routes.PathAssumptions(n.Attributes)) > 0 {
			t.Errorf("%s keeps a declared path from a stale declaration", n.Identity)
		}
	}
}

type callLink struct {
	linked      bool
	target      string
	confidence  float64
	provenance  string
	assumptions []string
}

// dumpCalls is every fixture client call by file:line, with its one link.
func dumpCalls(t *testing.T, s store.Store) map[string]callLink {
	t.Helper()
	snap, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	edges := map[string]contract.Edge{}
	for _, e := range snap.Edges {
		if e.Kind == "calls_route" {
			edges[e.Source] = e
		}
	}
	out := map[string]callLink{}
	for _, n := range snap.Nodes {
		if n.Kind != "client_call" {
			continue
		}
		c := callLink{}
		if e, ok := edges[n.Identity]; ok {
			c = callLink{linked: true, target: e.Target, confidence: e.Confidence, provenance: e.Provenance}
			for _, a := range clients.LinkAssumptions(n.Attributes, e.Target) {
				c.assumptions = append(c.assumptions, a.ID)
			}
		}
		out[fmt.Sprintf("%s:%d", n.File, n.Span.StartLine)] = c
	}
	return out
}
