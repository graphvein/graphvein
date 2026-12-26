package python

import (
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
)

// TestPythonCallScopes: in the fixture's callscope.py a function calls run
// or A.go only when it is named right_*; everywhere else the function binds
// the name itself (docs/lang/python-resolution.md).
func TestPythonCallScopes(t *testing.T) {
	run := runStructure(t, copyStructureFixture(t))
	want := map[string]bool{}
	for _, n := range run.nodes {
		if n.File == "callscope.py" && strings.HasPrefix(n.Name, "right_") {
			want[n.QualifiedName] = true
		}
	}
	if len(want) != 4 {
		t.Fatalf("right_* functions: %v", want)
	}
	for _, e := range run.edges {
		if e.Kind != "calls" || e.Target != "function:callscope.py#run" && e.Target != "method:callscope.py#A.go" {
			continue
		}
		_, _, from, _ := contract.ParseIdentity(e.Source)
		if !want[from] {
			t.Errorf("%s has a calls edge to %s", from, e.Target)
		}
		delete(want, from)
	}
	if len(want) > 0 {
		t.Errorf("no calls edge from %v", want)
	}
}
