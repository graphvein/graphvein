package pycalls

import (
	"testing"

	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// TestCacheKeyDeclarations: the re-index cache key holds graphvein.yaml's
// declarations for server-side calls, order-free, so changing one
// re-links the pass and reordering one does not.
func TestCacheKeyDeclarations(t *testing.T) {
	base := Input{Version: "v"}
	none := cacheKey(base)
	with := base
	with.Declared = outbound.NewDeclarations([]string{"A_URL", "B_URL"}, nil, nil)
	reordered := base
	reordered.Declared = outbound.NewDeclarations([]string{"B_URL", "A_URL"}, nil, nil)
	helper := base
	helper.Declared = outbound.NewDeclarations(nil, nil, []string{"A_URL"})
	if none == cacheKey(with) || cacheKey(with) != cacheKey(reordered) || cacheKey(helper) == cacheKey(with) {
		t.Errorf("cache keys: none %s, with %s, reordered %s, helper %s", none, cacheKey(with), cacheKey(reordered), cacheKey(helper))
	}
}

// TestBindParameter: a declared helper's URL parameter binds by keyword,
// else by position; a splat or more positional arguments than the scope
// lists parameters (a *args it does not list) binds nothing.
func TestBindParameter(t *testing.T) {
	p := &facts.PythonFacts{Scopes: []facts.PythonScope{{Parent: -1}, {Name: "fetch", Parameters: []string{"session", "url"}}}}
	lit := func(s string) facts.RouteExpr { return facts.RouteExpr{Kind: "literal", Name: s} }
	call := func(args []facts.RouteExpr, kw []facts.RouteKeyword) facts.RouteExpr {
		e := facts.RouteExpr{Kind: "call", Args: args}
		if kw != nil {
			e.SetKeywords(kw)
		}
		return e
	}
	if a, ok := bindParameter(p, 1, "url", call([]facts.RouteExpr{lit("s"), lit("http://x/a")}, nil)); !ok || a.Name != "http://x/a" {
		t.Errorf("positional %v %v", a, ok)
	}
	if a, ok := bindParameter(p, 1, "url", call([]facts.RouteExpr{lit("s")}, []facts.RouteKeyword{{Name: "url", Value: lit("http://x/b")}})); !ok || a.Name != "http://x/b" {
		t.Errorf("keyword %v %v", a, ok)
	}
	for name, c := range map[string]facts.RouteExpr{
		"splat":      call([]facts.RouteExpr{{Kind: "list_splat"}, lit("x")}, nil),
		"kwargs":     call([]facts.RouteExpr{lit("s")}, []facts.RouteKeyword{{Value: facts.RouteExpr{Kind: "dictionary_splat"}}}),
		"too many":   call([]facts.RouteExpr{lit("s"), lit("u"), lit("x")}, nil),
		"not passed": call([]facts.RouteExpr{lit("s")}, nil),
	} {
		if _, ok := bindParameter(p, 1, "url", c); ok {
			t.Errorf("%s binds", name)
		}
	}
	// A parameter after a bare `*` binds by keyword only; one before `/`
	// by position only.
	kw := &facts.PythonFacts{Scopes: []facts.PythonScope{{Parent: -1}, {Name: "fetch", Parameters: []string{"session", "url"}, KeywordOnlyAt: 2}}}
	if _, ok := bindParameter(kw, 1, "url", call([]facts.RouteExpr{lit("s"), lit("http://x/a")}, nil)); ok {
		t.Errorf("a positional argument binds a keyword-only parameter")
	}
	if a, ok := bindParameter(kw, 1, "url", call([]facts.RouteExpr{lit("s")}, []facts.RouteKeyword{{Name: "url", Value: lit("http://x/c")}})); !ok || a.Name != "http://x/c" {
		t.Errorf("keyword-only by keyword %v %v", a, ok)
	}
	po := &facts.PythonFacts{Scopes: []facts.PythonScope{{Parent: -1}, {Name: "fetch", Parameters: []string{"url", "session"}, PositionalOnly: 1}}}
	if _, ok := bindParameter(po, 1, "url", call(nil, []facts.RouteKeyword{{Name: "url", Value: lit("http://x/d")}})); ok {
		t.Errorf("a keyword binds a positional-only parameter")
	}
	if s, ok := spanAt([]int{0, 10, 25}, 12); !ok || s.StartLine != 2 || s.StartColumn != 2 {
		t.Errorf("span %+v", s)
	}
}
