package access

import (
	"slices"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/logincheck"
)

func stepAt(name, file string, line int, place logincheck.Place) logincheck.Step {
	return logincheck.Step{Name: name, File: file, Line: line, Place: place}
}

// routeWith is a stored route; mounts are the paths its steps were registered
// with, by their line.
func routeWith(id, path string, r logincheck.Result, mounts map[int]string) contract.Node {
	n := contract.Node{Identity: id, Kind: "route", Attributes: map[string]any{}}
	if path != "" {
		n.Attributes["paths"] = []any{map[string]any{"template": path, "scope": "production"}}
	}
	var mounted []any
	for line, prefix := range mounts {
		mounted = append(mounted, map[string]any{"file": "index.ts", "prefix": prefix, "span": map[string]any{"start_line": line}})
	}
	n.Attributes["mounted_middleware"] = mounted
	logincheck.Store(n.Attributes, r)
	return n
}

// TestStandsFor holds the words of row LC-46 for which routes a check stands.
func TestStandsFor(t *testing.T) {
	mounted := stepAt("auth()", "index.ts", 9, logincheck.PlaceRouter)
	own := stepAt("auth(Permission.A)", "retry.ts", 4, logincheck.PlaceRoute)
	inHandler := stepAt("load", "retry.ts", 7, logincheck.PlaceHandler)
	result := func(steps ...logincheck.Step) logincheck.Result { return logincheck.Result{Steps: steps} }
	at := map[int]string{9: "/request"}
	first := routeWith("a", "/api/request/{id}/retry", result(mounted, own, inHandler), at)
	second := routeWith("b", "/api/request", result(mounted), at)
	elsewhere := routeWith("c", "/api/requests", result(), nil)
	for name, c := range map[string]struct {
		others []contract.Node
		step   logincheck.Step
		want   string
	}{
		"registered path":             {[]contract.Node{second, elsewhere}, mounted, "all routes under /api/request"},
		"in this registration only":   {[]contract.Node{second, elsewhere}, own, "only this route"},
		"in the handler":              {[]contract.Node{second, elsewhere}, inHandler, ""},
		"every route":                 {[]contract.Node{second}, mounted, "all routes"},
		"an exception under the path": {[]contract.Node{second, routeWith("d", "/api/request/public", result(), nil)}, mounted, ""},
		"a path that is not known":    {[]contract.Node{second, routeWith("d", "", result(), nil)}, mounted, ""},
		"a mount with one route":      {[]contract.Node{elsewhere}, mounted, ""},
		"not decided for one of them": {[]contract.Node{second, routeWith("d", "/api/request/x", logincheck.Result{Steps: []logincheck.Step{mounted}, Reasons: []logincheck.Reason{{Cause: logincheck.CauseCondition, Name: mounted.Name, File: mounted.File, Line: mounted.Line}}}, at)}, mounted, ""},
		"some ways of one of them":    {[]contract.Node{second, routeWith("d", "/api/request/x", logincheck.Result{Steps: []logincheck.Step{mounted}, SeveralWays: true}, at)}, mounted, ""},
		"the call at a second route":  {[]contract.Node{second, elsewhere, routeWith("d", "/other", result(own), nil)}, own, ""},
		"a second path of an outsider": {[]contract.Node{second, func() contract.Node {
			n := routeWith("d", "/other", result(), nil)
			n.Attributes["paths"] = append(n.Attributes["paths"].([]any), map[string]any{"template": "/api/request/y", "scope": "production"})
			return n
		}()}, mounted, ""},
	} {
		var all []passed
		for _, n := range append([]contract.Node{first}, c.others...) {
			all = append(all, passedBy(&n))
		}
		if got := standsFor(c.step, routeOf(&first), all, mountOf(&first, c.step)); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	// Without a stored path only one that holds every route of the check.
	all := []passed{passedBy(&first), passedBy(&second), passedBy(&elsewhere)}
	if got := standsFor(mounted, routeOf(&first), all, ""); got != "all routes under /api/request" {
		t.Errorf("no stored path: %q", got)
	}
	far := routeWith("d", "/other", result(mounted), nil)
	if got := standsFor(mounted, routeOf(&first), append(all, passedBy(&far)), ""); got != "" {
		t.Errorf("no stored path and a route elsewhere: %q", got)
	}
}

// TestAlsoAsksFor: a role or permission is named only when the call names one
// constant of a group.
func TestAlsoAsksFor(t *testing.T) {
	for name, want := range map[string]string{
		"isAuthenticated(Permission.MANAGE_REQUESTS)":                 "Permission.MANAGE_REQUESTS",
		"isAuthenticated([Permission.MANAGE_BLOCKLIST],{type:'or',})": "Permission.MANAGE_BLOCKLIST",
		"isAuthenticated([Permission.A,Permission.B],{type:'or',})":   asksRight,
		"requirePermission(ctx.user)":                                 asksRight,
		"checkPermission(req.App)":                                    asksRight,
		"adminProcedure":                                              asksRight,
		"authentication.RequireAdmin":                                 asksRight,
	} {
		c := logincheck.Check{Step: stepAt(name, "a.ts", 3, logincheck.PlaceRoute), Further: []logincheck.Condition{{Text: name, File: "a.ts", Line: 3}}}
		if got := alsoAsksFor(c); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
		c.Further[0].Line = 8
		if got := alsoAsksFor(c); got != "" {
			t.Errorf("%s at another line: %q", name, got)
		}
	}
}

// TestSeveralChecks: the words of a row, its order and its export.
func TestSeveralChecks(t *testing.T) {
	a, b := stepAt("auth()", "index.ts", 9, logincheck.PlaceRouter), stepAt("auth(Permission.A)", "retry.ts", 4, logincheck.PlaceRoute)
	checks := []logincheck.Check{{Step: b, StandsFor: "only this route", AlsoAsksFor: "Permission.A", Further: []logincheck.Condition{{Text: b.Name, File: b.File, Line: b.Line}, {Text: "isOwner(x)", File: "retry.ts", Line: 8}}}, {Step: a}}
	inOrder(checks, []logincheck.Step{a, b})
	if checks[0].Step != a || checks[1].Step != b {
		t.Errorf("order: %+v", checks)
	}
	if got := FurtherTexts(checks); !slices.Equal(got, []string{"also asks for Permission.A (retry.ts:4)", "isOwner(x) (retry.ts:8)"}) {
		t.Errorf("further: %q", got)
	}
	if got := StandTexts(checks); !slices.Equal(got, []string{"not known", "only this route"}) {
		t.Errorf("stands for: %q", got)
	}
	if got := StandTexts(checks[1:]); got != nil {
		t.Errorf("one check: %q", got)
	}
	for n, want := range map[int]string{1: "", 2: "2 checks, one after the other"} {
		if got := checksText(n, false); got != want {
			t.Errorf("%d: %q", n, got)
		}
	}
	if got := checksText(3, true); got != "3 checks. Each way to this route has at least one." {
		t.Error(got)
	}
}
