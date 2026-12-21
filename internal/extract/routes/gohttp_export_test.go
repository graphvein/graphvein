package routes

import (
	"encoding/json"
	"os"
	"sort"
	"testing"
)

// TestGoRoutesCorpusExport links one checkout's Go files as an index run
// would and writes its route nodes (identity, method, pattern, paths with
// their assumptions) and route diagnostics as JSON, for before/after
// comparisons of a corpus or a held-out repository (opt-in: the checkout
// in GRAPHVEIN_GO_ROUTES_EXPORT_DIR, the output file in
// GRAPHVEIN_GO_ROUTES_EXPORT_OUT). No code of the checkout is built or
// run.
func TestGoRoutesCorpusExport(t *testing.T) {
	dir, out := os.Getenv("GRAPHVEIN_GO_ROUTES_EXPORT_DIR"), os.Getenv("GRAPHVEIN_GO_ROUTES_EXPORT_OUT")
	if dir == "" || out == "" {
		t.Skip("GRAPHVEIN_GO_ROUTES_EXPORT_DIR and GRAPHVEIN_GO_ROUTES_EXPORT_OUT are not set")
	}
	l := goCorpusRun(t, dir)
	nodes := l.nodes
	type route struct {
		Identity string         `json:"identity"`
		Line     int            `json:"line"`
		Attrs    map[string]any `json:"attributes"`
	}
	var routes []route
	for _, n := range nodes {
		if n.Kind == "route" {
			routes = append(routes, route{n.Identity, n.Span.StartLine, n.Attributes})
		}
	}
	sort.Slice(routes, func(i, j int) bool { return routes[i].Identity < routes[j].Identity })
	var diags []string
	for _, d := range l.diagnostics {
		diags = append(diags, d.File+": "+d.Code+": "+d.Message)
	}
	sort.Strings(diags)
	data, err := json.MarshalIndent(map[string]any{"routes": routes, "diagnostics": diags}, "", " ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(out, data, 0o644); err != nil {
		t.Fatal(err)
	}
}
