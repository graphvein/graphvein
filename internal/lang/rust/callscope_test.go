package rust

import (
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
)

// TestRustCallScopes: in the fixture's app24 a function calls the module's
// run or A::new only when it is named right_*; everywhere else a nearer
// binding has the name (row RM-E2, "Names bound around a path call").
func TestRustCallScopes(t *testing.T) {
	const file = "app24/src/lib.rs"
	run, _ := runMethodFixture(t)
	want := map[string]bool{"right_value": true, "right_else": true, "right_other_arm": true, "right_path": true}
	for _, e := range run.edges {
		if e.Kind != "calls" || e.Target != "function:"+file+"#run" && e.Target != "method:"+file+"#A.new" {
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
