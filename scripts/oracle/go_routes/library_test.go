package goroutes

import (
	"encoding/json"
	_ "expvar"
	"net/http"
	"net/http/httptest"
	_ "net/http/pprof"
	"net/rpc"
	"os"
	"path/filepath"
	"strings"
	"testing"

	_ "golang.org/x/net/trace"
)

// TestGoDefaultMuxLibrary checks the DefaultServeMux library patterns
// Graphvein states (row GR-C7, T126) against the real DefaultServeMux of
// this test binary, which links net/http/pprof, expvar and
// golang.org/x/net/trace (v0.62.0, both go.mod files) and calls net/rpc's
// HandleHTTP: every stated pattern is the pattern the real mux
// matches for a request of it (a GET for a pattern without a method).
func TestGoDefaultMuxLibrary(t *testing.T) {
	dir := os.Getenv("GRAPHVEIN_GO_ROUTES_GRAPHS")
	if dir == "" {
		t.Skip("GRAPHVEIN_GO_ROUTES_GRAPHS is not set")
	}
	files, err := filepath.Glob(filepath.Join(dir, "*.json"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no graphs in %s: %v", dir, err)
	}
	rpc.HandleHTTP()
	checked := 0
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		var g graph
		if err := json.Unmarshal(data, &g); err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for _, o := range g.Objects {
			for _, p := range o.Library {
				method, path, found := strings.Cut(p, " ")
				if !found {
					method, path = http.MethodGet, p
				}
				req := httptest.NewRequest(method, "http://example.org"+path, nil)
				if _, got := http.DefaultServeMux.Handler(req); got != p {
					t.Errorf("%s: %s: the real DefaultServeMux matches %q", filepath.Base(f), p, got)
				}
				checked++
			}
		}
	}
	t.Logf("%d library patterns checked against the real DefaultServeMux", checked)
}
