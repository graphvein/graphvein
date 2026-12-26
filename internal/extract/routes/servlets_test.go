package routes_test

import (
	"sync"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/notread"
	"github.com/graphvein/graphvein/internal/extract/routes"
	"github.com/graphvein/graphvein/internal/golden"
)

// TestServletsFixture checks what the servlets fixture stores: the files
// that hold a servlet or are a JSP page, by the rows FN-E1 to FN-E5, and no
// route.
func TestServletsFixture(t *testing.T) {
	var mu sync.Mutex
	reached := map[string]bool{}
	routes.SetSpringTag(func(row string) { mu.Lock(); reached[row] = true; mu.Unlock() })
	defer routes.SetSpringTag(nil)
	snapshot := indexSpring(t, "../../../testdata/fixtures/servlets")
	files := map[string]any{}
	var diagnostics []contract.Diagnostic
	for _, n := range snapshot.Nodes {
		if n.Kind == "route" {
			t.Errorf("route %s", n.Name)
		}
		if v := n.Attributes[notread.Attribute]; v != nil {
			files[n.File] = v
		}
	}
	for _, d := range snapshot.Diagnostics {
		if d.Code == notread.Code || d.Code == "client_not_read" {
			diagnostics = append(diagnostics, d)
		}
	}
	golden.Check(t, "../../../testdata/fixtures/servlets.golden.json", map[string]any{"files": files, "diagnostics": diagnostics})
	for _, row := range notread.CodeRows[:4] {
		if !reached[row] {
			t.Errorf("row %s is not reached", row)
		}
	}
}
