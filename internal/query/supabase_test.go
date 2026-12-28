package query

import "testing"

// TestWalkKinds pins what callers and impact follow from every node: the
// edge function that runs a function counts as its caller, the one whose
// entry file changed only for impact.
func TestWalkKinds(t *testing.T) {
	has := func(command, kind string) bool {
		for _, k := range walkKinds(command) {
			if k == kind {
				return true
			}
		}
		return false
	}
	for _, c := range []struct {
		command, kind string
		want          bool
	}{{"callers", "calls", true}, {"callers", "runs_function", true}, {"callers", "runs_module", false}, {"callers", "imports", false}, {"impact", "runs_module", true}, {"impact", "imports", true}} {
		if has(c.command, c.kind) != c.want {
			t.Errorf("%s follows %s: want %v", c.command, c.kind, c.want)
		}
	}
}
