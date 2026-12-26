package index_test

import (
	"context"
	"fmt"
	"maps"
	"os"
	"testing"

	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/store"
)

// TestBaseJoins checks row OB-A11 for every language: a configured base
// that ends in `/`, put beside a path that starts with `/`, sends `//` and
// links nothing; a library that joins the two itself links the call. The
// page's calls check a "." base and a "./" path.
func TestBaseJoins(t *testing.T) {
	const fixture = "../../testdata/fixtures/base-joins"
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS(fixture)); err != nil {
		t.Fatal(err)
	}
	s, opt := open(t), options(t)
	emit(t, root, s, opt)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	golden.Check(t, fixture+".golden.json", store.Snapshot{Nodes: snapshot.Nodes, Edges: snapshot.Edges, Diagnostics: snapshot.Diagnostics})
	const charge, refund = "route:billing/server.js#POST%20%2Fcharge", "route:billing/server.js#POST%20%2Fapi%2Frefund"
	// The linked route, else the unplaced reason.
	want := map[string]string{
		"pycaller/main.py:15":     "path_double_slash", // f-string
		"pycaller/main.py:19":     "path_double_slash", // concatenation
		"pycaller/main.py:23":     "path_double_slash", // str.format
		"pycaller/main.py:27":     charge,              // the base has no slash
		"pycaller/main.py:31":     charge,              // urljoin
		"pycaller/main.py:35":     refund,              // httpx base_url
		"pycaller/main.py:39":     "gateway_not_read",  // through nginx, which merges slashes by a setting
		"gocaller/main.go:11":     "path_double_slash", // concatenation
		"gocaller/main.go:15":     "path_double_slash", // fmt.Sprintf
		"gocaller/main.go:19":     charge,
		"gocaller/main.go:24":     refund,              // url.JoinPath
		"tscaller/server.js:14":   "path_double_slash", // template literal
		"tscaller/server.js:15":   "base_not_read",     // a base this pass does not read
		"tscaller/server.js:16":   "path_double_slash", // axios, whole URL
		"tscaller/server.js:17":   charge,
		"tscaller/server.js:18":   "path_double_slash", // the code's default
		"tscaller/server.js:19":   refund,              // axios baseURL
		"tscaller/server.js:20":   refund,              // got prefixUrl
		"tscaller/server.js:21":   refund,              // ky prefix
		"tscaller/server.js:22":   charge,              // ky baseUrl
		"page/src/api.js:5":       charge,              // axios baseURL ".": relative to the page
		"page/src/api.js:6":       refund,              // "./" names the page's own folder
		"page/src/api.js:7":       "path_dot_segment",  // above the page
		"rscaller/src/main.rs:6":  "path_double_slash", // format!
		"rscaller/src/main.rs:11": charge,
		"rscaller/src/main.rs:16": charge, // Url::join
	}
	targets := map[string]string{}
	for _, e := range snapshot.Edges {
		if e.Kind == "calls_route" {
			targets[e.Source] += e.Target
		}
	}
	got := map[string]string{}
	for _, n := range snapshot.Nodes {
		if n.Kind != "client_call" {
			continue
		}
		key := fmt.Sprintf("%s:%d", n.File, n.Span.StartLine)
		got[key] = targets[n.Identity]
		if n.Attributes["status"] == "unplaced" {
			got[key] += fmt.Sprint(n.Attributes["unplaced_reason"])
		}
	}
	if !maps.Equal(got, want) {
		for k := range want {
			if got[k] != want[k] {
				t.Errorf("%s: %q, want %q", k, got[k], want[k])
			}
		}
		if len(got) != len(want) {
			t.Errorf("%d calls, want %d", len(got), len(want))
		}
	}
}
