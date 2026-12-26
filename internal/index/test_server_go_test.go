package index_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/golden"
)

// TestTestServerGo indexes the test-server-go fixture (row GR-C6): a router
// only a net/http/httptest server serves has test-scope paths in any file,
// so no production call links to it; a router that is also served on a port,
// or that a production factory makes, keeps its production paths. The stub's
// catch-all is no candidate: line 1 is unmatched, and line 6 links to the
// production route below a prefix the code does not fix.
func TestTestServerGo(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/test-server-go")); err != nil {
		t.Fatal(err)
	}
	s, opt := open(t), options(t)
	emit(t, root, s, opt)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	type want struct{ status, target string }
	expected := map[int]want{
		1:  {status: "unmatched"},
		2:  {status: "test_only"},
		3:  {status: "test_only"},
		4:  {status: "linked", target: "route:internal/api/api.go#GET%20%2Forders"},
		5:  {status: "linked", target: "route:cmd/app/main.go#GET%20%2Fhealth"},
		6:  {status: "linked", target: "route:cmd/app/main.go#GET%20%2Freports%2Fweekly%2Fsales"},
		7:  {status: "test_only"},
		8:  {status: "test_only"},
		9:  {status: "test_only"},
		10: {status: "linked", target: "route:cmd/app/main.go#GET%20%2Fshared"},
		11: {status: "test_only"},
	}
	targets := map[string]string{}
	var projected []any
	for _, e := range snapshot.Edges {
		if e.Kind == "calls_route" {
			targets[e.Source] = e.Target
			projected = append(projected, e)
		}
	}
	calls := 0
	for _, n := range snapshot.Nodes {
		switch n.Kind {
		case "route":
			projected = append(projected, fmt.Sprintf("%s scope=%s paths=%s", n.Identity, compact(t, n.Attributes["scope"]), compact(t, n.Attributes["paths"])))
		case "client_call":
			calls++
			projected = append(projected, n)
			w := expected[n.Span.StartLine]
			if n.Attributes["status"] != w.status || targets[n.Identity] != w.target {
				t.Errorf("line %d: status %v target %q, want %s %q", n.Span.StartLine, n.Attributes["status"], targets[n.Identity], w.status, w.target)
			}
		}
	}
	if calls != len(expected) {
		t.Errorf("%d calls, want %d", calls, len(expected))
	}
	golden.Check(t, "../../testdata/fixtures/test-server-go.golden.json", projected)
}

// TestTestServerServing indexes the test-server-serving fixture (row GR-C6):
// for gin, echo, chi, gorilla/mux and net/http, a router the program serves,
// hands on or keeps has its production paths although a test server, in a
// _test.go file or beside it, serves it too; only the stubs are in test scope.
func TestTestServerServing(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/test-server-serving")); err != nil {
		t.Fatal(err)
	}
	s, opt := open(t), options(t)
	emit(t, root, s, opt)
	snapshot, err := s.Dump(context.Background(), "fixture")
	if err != nil {
		t.Fatal(err)
	}
	var projected []any
	stubs := 0
	for _, n := range snapshot.Nodes {
		switch n.Kind {
		case "route":
			paths := compact(t, n.Attributes["paths"])
			projected = append(projected, n.Identity+" paths="+paths)
			stub := strings.HasSuffix(n.Identity, "%2Fstub") || strings.HasSuffix(n.Identity, "%2Fstored")
			if stub {
				stubs++
			}
			if strings.Contains(paths, `"scope":"test"`) != stub {
				t.Errorf("%s: paths %s", n.Identity, paths)
			}
		case "client_call":
			projected = append(projected, fmt.Sprintf("%s %v", n.Identity, n.Attributes["status"]))
		}
	}
	if stubs != 10 {
		t.Errorf("%d stub routes, want 10", stubs)
	}
	golden.Check(t, "../../testdata/fixtures/test-server-serving.golden.json", projected)
}
