package server

import (
	"reflect"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
)

func expressRoute(attrs map[string]any) routeMiddleware {
	attrs["framework"] = "express"
	return middlewareOf(contract.Node{Attributes: attrs}, true, nil, contract.Node{}, false)
}

func TestMiddlewareListPutsDeclaredLoginsFirst(t *testing.T) {
	mounted := func(name, prefix string, declares any) map[string]any {
		m := map[string]any{"name": name, "prefix": prefix}
		if declares != nil {
			m["declares"] = declares
		}
		return m
	}
	unread := map[string]any{"reason": "computed", "file": "app.js"}
	a := expressRoute(map[string]any{
		"middleware":                 []any{"() => next()", "() => log()"},
		"mounted_middleware":         []any{mounted("logger", "/", nil), mounted("limit", "/tts", nil)},
		"mounted_middleware_unknown": []any{unread, map[string]any{"reason": "earlier route handler app.js:3"}},
	})
	b := expressRoute(map[string]any{
		"middleware":                 []any{},
		"mounted_middleware":         []any{mounted("logger", "/", nil), mounted("passport.authenticate('jwt')", "/", map[string]any{"library": "passport"})},
		"mounted_middleware_unknown": []any{unread},
	})
	got := mergeMiddleware([]routeMiddleware{a, b, expressRoute(map[string]any{"middleware": []any{}}), expressRoute(map[string]any{})})
	want := &cellMiddleware{
		Items: []middlewareItem{
			{Name: "passport.authenticate('jwt')", Login: true, Calls: 1},
			{Name: "logger", Calls: 2},
			{Name: "inline function", Calls: 1, Times: 2},
			{Name: "limit", At: "/tts", Calls: 1},
		},
		Calls: 4, None: 1, Unknown: 1, Unread: 1, Earlier: 1, Documented: []string{},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v\nwant %+v", got, want)
	}
}

func TestMiddlewareListKeepsDocumentedApart(t *testing.T) {
	r := middlewareOf(contract.Node{}, true, [][]string{{"API key"}, {}}, contract.Node{}, false)
	got := mergeMiddleware([]routeMiddleware{r})
	if len(got.Items) != 0 || got.Unknown != 0 || !reflect.DeepEqual(got.Documented, []string{"API key", "none"}) {
		t.Errorf("got %+v", got)
	}
}
