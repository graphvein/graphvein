package typescript

import (
	"maps"
	"math/rand/v2"
	"strings"
	"testing"
)

// linkSymbolByName is link as it reads: the qualified name of every level.
func linkSymbolByName(symbols map[string]bool, scope, name string) string {
	for {
		if q := join(scope, name); symbols[q] {
			return q
		}
		if scope == "" {
			return ""
		}
		if i := strings.LastIndex(scope, "."); i >= 0 {
			scope = scope[:i]
		} else {
			scope = ""
		}
	}
}

// TestSymbolTree compares the tree with the names written out.
func TestSymbolTree(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	name := func(most int) string {
		parts := make([]string, r.IntN(most)+1)
		for i := range parts {
			parts[i] = []string{"a", "b", "c", "a", ""}[r.IntN(5)]
		}
		return strings.Join(parts, ".")
	}
	found := 0
	for range 20000 {
		symbols := map[string]bool{}
		for range r.IntN(6) {
			symbols[name(4)] = true
		}
		tree := newSymbolTree(maps.Keys(symbols))
		for range 6 {
			scope, n := name(4), name(2)
			got, want := tree.link(scope, n), linkSymbolByName(symbols, scope, n)
			if got != want {
				t.Fatalf("%v: %q from %q gives %q, want %q", symbols, n, scope, got, want)
			}
			if want != "" {
				found++
			}
		}
	}
	if found < 10000 {
		t.Fatalf("only %d names found", found)
	}
}

// TestSymbolTreeSteps bounds the work for functions nested in each other: a
// few nodes per level, no name written out.
func TestSymbolTreeSteps(t *testing.T) {
	const depth = 400
	symbols, scopes := map[string]bool{}, []string{}
	scope := ""
	for range depth {
		scope = join(scope, "f")
		symbols[scope] = true
		scopes = append(scopes, scope)
	}
	tree := newSymbolTree(maps.Keys(symbols))
	for _, s := range scopes {
		if tree.link(s, "unknown") != "" || tree.link(s, "x.f") != "" || tree.link(s, "f") == "" {
			t.Fatal("wrong name")
		}
	}
	if most := 3 * depth * depth; tree.steps > most {
		t.Errorf("%d steps, want at most %d", tree.steps, most)
	}
}
