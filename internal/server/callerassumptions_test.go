package server

import (
	"reflect"
	"testing"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/query"
)

// TestCallerAssumptions states an assumption two callers share once, a
// second one of the same row under its own id, and all its places.
func TestCallerAssumptions(t *testing.T) {
	call := func(object string, places ...any) contract.Node {
		return contract.Node{Attributes: map[string]any{"unread_rewrites": []any{map[string]any{"object": object, "places": places}}, "document_base": []any{"src/api.ts:7"}, "assumes": []any{"BU-V1"}}}
	}
	var c callerAssumptions
	a := c.of(call("axios", "a.js:1", "b.js:2"), "")
	b := c.of(call("axios", "a.js:1", "b.js:2"), "")
	d := c.of(call("the axios instance created at src/http.ts:9", "c.js:3"), "")
	if !reflect.DeepEqual(a, b) || reflect.DeepEqual(a, d) || len(c.list) != 3 {
		t.Fatalf("ids %v, %v, %v of %+v", a, b, d, c.list)
	}
	short := map[string]string{}
	places := map[string][]string{}
	for _, x := range c.list {
		short[x.ID], places[x.ID] = x.Short, x.Places
	}
	want := map[string]string{"AX-V1": "2 places Graphvein couldn't follow don't change where axios sends requests", "BU-V1": "the server serves the API under the path in the page's <base href>",
		"AX-V1.2": "1 place Graphvein couldn't follow doesn't change the address of requests sent through src/http.ts"}
	if !reflect.DeepEqual(short, want) {
		t.Errorf("short texts %v", short)
	}
	if !reflect.DeepEqual(places["AX-V1"], []string{"a.js:1", "b.js:2"}) || !reflect.DeepEqual(places["BU-V1"], []string{"src/api.ts:7"}) {
		t.Errorf("places %v", places)
	}
}

// TestAssumptionPlaceLinks gives every place with a line its editor link,
// beside the links already there, and Flow, Architecture and Changes the
// places themselves.
func TestAssumptionPlaceLinks(t *testing.T) {
	call := contract.Node{Attributes: map[string]any{"unread_rewrites": []any{map[string]any{"object": "axios", "places": []any{"a.js:1", "b.js"}}}, "document_base": []any{"src/api.ts:7"}, "assumes": []any{"BU-V1"}}}
	p := &presenter{ide: ideStatus{Available: true}, p: query.NewPresenter(t.TempDir(), config.DefaultIDE())}
	var c callerAssumptions
	c.of(call, "")
	had := &query.IDELink{Link: "kept"}
	links := c.placeLinks(p, map[string]*query.IDELink{"src/api.ts:7": had})
	if len(links) != 2 || links["src/api.ts:7"] != had || links["a.js:1"] == nil || links["a.js:1"].Line != 1 {
		t.Errorf("links %v", links)
	}
	if got := (&callerAssumptions{}).placeLinks(p, nil); got != nil {
		t.Errorf("no assumption, links %v", got)
	}
	places := map[string][]string{}
	for _, a := range linkAssumptions(call, "") {
		places[a.ID] = a.Places
	}
	if want := map[string][]string{"AX-V1": {"a.js:1", "b.js"}, "BU-V1": {"src/api.ts:7"}}; !reflect.DeepEqual(places, want) {
		t.Errorf("places %v, want %v", places, want)
	}
}
