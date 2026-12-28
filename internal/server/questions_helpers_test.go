package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/helpkind"
	"github.com/graphvein/graphvein/internal/store"
)

func (hs *helpServer) helpers(query string) (int, helpersResponse, string) {
	hs.t.Helper()
	rec := hs.do(http.MethodGet, helpersPath+query, "", nil)
	var out helpersResponse
	if rec.Code == 200 {
		if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
			hs.t.Fatal(err)
		}
	}
	return rec.Code, out, rec.Body.String()
}

// TestQuestionsHelpers: rows HR-24 to HR-26 and HR-48 to HR-50 on the fixture
// help-helpers. A function is asked about with its callers and an example, a
// text in front of the path is suggested, any other function is chosen from
// the list, and the answers link the calls at the next index run.
func TestQuestionsHelpers(t *testing.T) {
	backends(t, func(t *testing.T, write, read store.Store) {
		root := t.TempDir()
		if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/help-helpers")); err != nil {
			t.Fatal(err)
		}
		hs := newHelpServerAt(t, root, write, read)
		asked := map[string]helpkind.Question{}
		for _, q := range hs.questions("?kind=client_wrapper").Questions.Items {
			asked[q.Key] = q
		}
		get, load, save := asked["function:web/http.ts#get"], asked["function:web/http.ts#load"], asked["function:web/http.ts#save"]
		if len(asked) != 3 || get.Key == "" || save.Key == "" || load.Key == "" {
			t.Fatalf("questions about get, load and save, got %d: %+v", len(asked), asked)
		}
		if want := "Does `get` send a request to the path it is given? 2 places call it, for example with `/users`."; get.Question != want {
			t.Errorf("question %q, want %q", get.Question, want)
		}
		if get.Presets[0].ID != "argument:0.url:GET" || get.Presets[0].Label != "Yes: the path is the property url of argument 1; method: always GET" {
			t.Errorf("get presets %+v", get.Presets)
		}
		if load.Answer.Prefix == nil || load.Answer.Prefix.Suggested != "/api/v1" || load.Answer.Prefix.Evidence == nil || load.Presets[0].ID != "argument:0:GET" {
			t.Errorf("load suggests its text: %+v %+v", load.Answer, load.Presets)
		}
		// The text stands in a function that builds the address with a package,
		// and a caller gives the method.
		if get.Answer.Prefix.Suggested != "/api/v1" || save.Answer.Prefix.Suggested != "/api/v1" || save.Presets[0].ID != "argument:0:method1" {
			t.Errorf("get and save: %+v %+v %+v", get.Answer.Prefix, save.Answer.Prefix, save.Presets)
		}

		// The list has every function that is given something; a search
		// narrows it, and callers with a path come first.
		_, list, _ := hs.helpers("")
		names := map[string]helperDoc{}
		for _, h := range list.Helpers.Items {
			names[h.Name] = h
			if p := list.Places[placeKey(h.File, h.Line)]; p.Source == "" || p.IDE == nil || h.Line != nil && p.IDE.Line != *h.Line {
				t.Errorf("no way to look at %s: %+v", h.Name, p)
			}
		}
		if h := names["useQuery"]; h.Callers != 1 || h.Example != "/users" || h.Component {
			t.Errorf("useQuery in the list: %+v", h)
		}
		if h := names["Field"]; h.Callers != 1 || h.Example != "/settings/name" || !h.Component {
			t.Errorf("Field in the list: %+v", h)
		}
		if h, ok := names["request"]; ok {
			t.Errorf("a function that is not exported cannot be declared: %+v", h)
		}
		for _, name := range []string{"version", "again"} {
			if h, ok := names[name]; ok {
				t.Errorf("%s returns the function that is given the path: %+v", name, h)
			}
		}
		if h := names["idle"]; h.Name == "" || h.Example != "" {
			t.Errorf("idle has no path: %+v", h)
		}
		if _, found, _ := hs.helpers("?q=usequ"); found.Helpers.Total != 1 {
			t.Errorf("search %+v", found.Helpers)
		}
		for query, code := range map[string]int{"?limit=0": 400, "?x=1": 400, "?function=function:web/http.ts%23request": 404, "?function=function:none.ts%23f": 404, "?function=function:web/http.ts%23version": 404} {
			if got, _, body := hs.helpers(query); got != code {
				t.Errorf("%s: %d %s, want %d", query, got, body, code)
			}
		}

		answer := func(key, preset, prefix string) previewResponse {
			t.Helper()
			body, _ := json.Marshal(map[string]string{"kind": "client_wrapper", "key": key, "preset": preset, "prefix": prefix})
			code, p, text := hs.preview(string(body))
			if code != 200 {
				t.Fatalf("%s: %d %s", key, code, text)
			}
			return p
		}
		if p := answer(get.Key, "argument:0.url:GET", "api/v1"); p.Refused == nil {
			t.Errorf("a text that is no path is refused: %+v", p)
		}
		p := answer(get.Key, "argument:0.url:GET", "/api/v1/")
		if p.Text == nil || !strings.Contains(*p.Text, "prefix: /api/v1\n") || p.Summary["calls_added"] != 2 || p.Items.Items[0].Name != "GET /api/v1/users" || p.Items.Items[1].Name != "GET /api/v1/users/{id}" {
			t.Fatalf("preview of get %+v", p)
		}
		hs.confirm(p)
		hs.confirm(answer(load.Key, "argument:0:GET", "/api/v1"))
		hs.confirm(answer(save.Key, "argument:0:method1", "/api/v1"))
		for name, preset := range map[string]string{"useQuery": "argument:0.path:GET", "Field": "attribute:apiPath:POST"} {
			code, chosen, body := hs.helpers("?function=" + url.QueryEscape(names[name].Function))
			if code != 200 || chosen.Question == nil {
				t.Fatalf("%s: %d %s", name, code, body)
			}
			hs.confirm(answer(names[name].Function, preset, "/api/v1"))
		}
		indexRoot(t, hs.root, hs.write)
		calls, err := read.Nodes(context.Background(), "fixture", store.Query{Kind: "client_call", File: "web/pages.tsx"})
		if err != nil {
			t.Fatal(err)
		}
		linked := map[int]bool{}
		for _, c := range calls {
			linked[c.Span.StartLine] = c.Attributes["declared_wrapper"] != nil && c.Attributes["status"] == "linked"
		}
		for _, line := range []int{5, 6, 7, 9, 10, 12} {
			if !linked[line] {
				t.Errorf("web/pages.tsx:%d is not linked after the answers: %v", line, linked)
			}
		}
		// Answered functions stay listed and can be removed (row HR-36).
		answered := map[string]string{}
		for _, q := range hs.questions("?kind=client_wrapper").Questions.Items {
			if q.Declared == nil || q.Declared.Reason != nil {
				t.Errorf("%s is answered: %+v", q.Key, q.Declared)
				continue
			}
			answered[q.Key] = q.Declared.Value
		}
		if len(answered) != 5 || answered["function:web/Field.tsx#Field"] != "the URL is the attribute apiPath, behind /api/v1; method: POST" {
			t.Errorf("answered %v", answered)
		}
		_, removed, body := hs.preview(`{"kind":"client_wrapper","key":"` + names["useQuery"].Function + `","action":"remove"}`)
		if removed.Text == nil || strings.Contains(*removed.Text, "useQuery.ts") || removed.Summary["calls_removed"] != 1 {
			t.Errorf("removing useQuery: %s", body)
		}
	})
}

// TestShownPath: a path of a caller is shown without its query and without a
// part that looks like a credential (row HR-8), and other text is no path.
func TestShownPath(t *testing.T) {
	token := "ghp_" + strings.Repeat("aB3dE6gH9", 4)
	for text, want := range map[string]string{
		"/users/{id}":            "/users/{id}",
		"/users?token=abc":       "/users",
		"/hooks/" + token:        "/hooks/{redacted}",
		"/hooks/" + token + "/x": "/hooks/{redacted}/x",
	} {
		if got := shownPath(text); got != want {
			t.Errorf("%s is shown as %s, want %s", text, got, want)
		}
	}
	for text, want := range map[string]bool{"/users": true, "users/list": true, "users": false, "/": false, "https://example.com/users": false, "//cdn/x": false, "../x": false, "abc+/d=": false, "a b/c": false} {
		if got := writesAPath(text); got != want {
			t.Errorf("%q is a path: %t, want %t", text, got, want)
		}
	}
}
