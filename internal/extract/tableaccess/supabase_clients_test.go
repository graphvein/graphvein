package tableaccess

import (
	"strings"
	"testing"
)

// TestSupabaseClientNames reads the names of the clients fixture: every call
// in a function or method named yes... is linked, none in one named no... .
func TestSupabaseClientNames(t *testing.T) { checkNames(t, supabaseClientsRoot, 60) }

// TestSupabaseArgumentNames reads the names of the arguments fixture the
// same way.
func TestSupabaseArgumentNames(t *testing.T) { checkNames(t, supabaseArgumentsRoot, 50) }

func checkNames(t *testing.T, root string, atLeast int) {
	t.Helper()
	in := loadRoot(t, root)
	a := analyze(in)
	linked, open := map[string]int{}, map[string][]string{}
	name := func(owner string) string {
		n := owner[strings.LastIndexAny(owner, "#.")+1:]
		return n
	}
	for _, s := range a.sites {
		if s.unknown != nil {
			open[name(s.owner)] = append(open[name(s.owner)], s.unknown.Reason)
		} else {
			linked[name(s.owner)]++
		}
	}
	for _, s := range a.calls {
		linked[name(s.owner)]++
	}
	for owner, list := range a.unknowns {
		for _, u := range list {
			if u.Row != "D" {
				open[name(owner)] = append(open[name(owner)], u.Reason)
			}
		}
	}
	for _, u := range a.callUnknowns {
		open[name(u.owner)] = append(open[name(u.owner)], u.entry.Reason)
	}
	seen := 0
	for file, f := range in.TypeScript {
		for _, n := range f.Nodes {
			if n.Kind != "function" && n.Kind != "method" && n.Kind != "variable" {
				continue
			}
			got := name(n.Identity)
			switch {
			case strings.HasPrefix(got, "yes"):
				seen++
				if linked[got] == 0 || len(open[got]) > 0 {
					t.Errorf("%s: %s: %d links, open %q", file, got, linked[got], open[got])
				}
			case strings.HasPrefix(got, "no") && got != "noop":
				seen++
				if linked[got] > 0 || len(open[got]) == 0 {
					t.Errorf("%s: %s: %d links, open %q", file, got, linked[got], open[got])
				}
			}
			if testing.Verbose() && len(open[got]) > 0 {
				t.Logf("%s: %q", got, open[got])
			}
		}
	}
	if seen < atLeast {
		t.Errorf("only %d named functions", seen)
	}
}
