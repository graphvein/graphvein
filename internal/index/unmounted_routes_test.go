package index_test

import (
	"context"
	"fmt"
	"os"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/uncalled"
)

// TestUnmountedRoutes checks row UP-27: a call of a path that only test routes
// have is unmatched, not test_only, where a production route that nothing
// readable mounts may serve it, and that route lists the call as a possible
// caller (row UC-R4).
func TestUnmountedRoutes(t *testing.T) {
	root := t.TempDir()
	if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/unmounted-routes")); err != nil {
		t.Fatal(err)
	}
	reached := false
	clients.SetUnknownPrefixTagHook(func(row string) { reached = reached || row == "UP-27" })
	s, opt := open(t), options(t)
	emit(t, root, s, opt)
	clients.SetUnknownPrefixTagHook(nil)
	if !reached {
		t.Error("row UP-27 is not reached")
	}
	ctx := context.Background()
	snapshot, err := s.Dump(ctx, "fixture")
	if err != nil {
		t.Fatal(err)
	}
	facts, err := uncalled.Read(ctx, s, uncalled.Options{Repository: "fixture"})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]map[string]string{"calls": {}, "routes": {}}
	for _, n := range snapshot.Nodes {
		switch {
		case n.Kind == "client_call":
			got["calls"][fmt.Sprintf("%s:%d", n.File, n.Span.StartLine)] = fmt.Sprint(n.Attributes["status"])
		case n.Kind == "route" && n.Attributes["scope"] != "test":
			r := facts.Route(uncalled.RouteOf(n))
			text := r.Verdict
			for _, c := range r.Possible {
				text += fmt.Sprintf("; %s:%d %s", c.File, c.Line, c.Text)
			}
			got["routes"][n.Identity] = text
		}
	}
	golden.Check(t, "../../testdata/fixtures/unmounted-routes.golden.json", got)
}
