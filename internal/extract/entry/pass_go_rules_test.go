package entry

import (
	"testing"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// TestGoExported checks the exported-identifier rule (Go specification,
// "Exported identifiers": a Unicode upper-case first letter; T104
// verification VF, A1).
func TestGoExported(t *testing.T) {
	for name, want := range map[string]bool{
		"Q": true, "Éq": true, "Ü": true, "Σx": true, "q": false, "éq": false, "_Q": false, "": false, "ǅx": false, "1x": false,
	} {
		if got := goExported(name); got != want {
			t.Errorf("goExported(%q) = %v, want %v", name, got, want)
		}
	}
}

// TestGoModReplace checks which replace applies to a selected version (Go
// modules reference, "replace directive"; VF B2).
func TestGoModReplace(t *testing.T) {
	const cobra = "github.com/spf13/cobra"
	cases := []struct {
		mod, required string
		applies       bool
		release       string
	}{
		{"replace " + cobra + " v1.10.2 => " + cobra + " v1.8.1", "v1.10.2", true, "v1.8.1"},
		{"replace " + cobra + " v1.9.0 => " + cobra + " v1.8.1", "v1.10.2", false, ""},
		{"replace " + cobra + " => " + cobra + " v1.8.1", "v1.10.2", true, "v1.8.1"},
		{"replace " + cobra + " => ./fork", "v1.10.2", true, ""},
		{"replace (\n\t" + cobra + " => ./fork\n\t" + cobra + " v1.10.2 => " + cobra + " v1.9.1\n)", "v1.10.2", true, "v1.9.1"},
		{"replace " + cobra + " v1.10.2 => example.com/fork v1.0.0", "v1.10.2", true, ""},
	}
	for _, c := range cases {
		m := parseGoMod("module x\n\ngo 1.24\n\nrequire " + cobra + " " + c.required + "\n\n" + c.mod + "\n")
		r, ok := m.effective(cobra, c.required)
		if ok != c.applies {
			t.Errorf("%q: applies %v, want %v", c.mod, ok, c.applies)
			continue
		}
		v, release := r.release(cobra)
		if !release {
			v = ""
		}
		if ok && v != c.release {
			t.Errorf("%q: release %q, want %q", c.mod, v, c.release)
		}
	}
}

// TestGoWalkLazy checks the package-level reading of the deciding
// literals of && and || (Go specification, "Logical operators"; VF A6).
func TestGoWalkLazy(t *testing.T) {
	call := func(name string) facts.GoExpr {
		return facts.GoExpr{Kind: facts.GoCall, Callee: &facts.GoExpr{Kind: facts.GoIdentifier, Name: name}}
	}
	lit := func(v string) *facts.GoExpr { return &facts.GoExpr{Kind: facts.GoBoolean, Value: v} }
	bin := func(op string, l *facts.GoExpr, r facts.GoExpr) facts.GoExpr {
		return facts.GoExpr{Kind: facts.GoBinary, Value: op, Left: l, Right: &r}
	}
	a, b, c, d := call("a"), call("b"), call("c"), call("d")
	inner := bin("&&", lit("false"), c)
	exprs := []facts.GoExpr{
		bin("&&", lit("false"), a),        // a never runs
		bin("||", lit("true"), b),         // b never runs
		bin("||", &d, inner),              // c never runs, d runs
		bin("&&", lit("true"), call("e")), // e may run
	}
	never := map[string]bool{}
	for i := range exprs {
		goWalkLazy(&exprs[i], false, func(e *facts.GoExpr, n bool) {
			if e.Kind == facts.GoCall && n {
				never[e.Callee.Name] = true
			}
		})
	}
	for name, want := range map[string]bool{"a": true, "b": true, "c": true, "d": false, "e": false} {
		if never[name] != want {
			t.Errorf("%s: never %v, want %v", name, never[name], want)
		}
	}
}
