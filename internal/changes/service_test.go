package changes

import (
	"reflect"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/store"
)

// TestServiceFilter: items keep the ones with a side in the service's
// files, a move between two services belongs to both, an item without a
// file is always kept, and the summary counts the same items.
func TestServiceFilter(t *testing.T) {
	at := func(file string) *State { return &State{File: file} }
	item := func(id, group, change string, before, after *State) Item {
		return Item{Record: store.RecordNode, Identity: id, Group: group, Change: change, Kind: "route", Before: before, After: after}
	}
	c := &Comparison{items: []Item{
		item("a", "routes", "added", nil, at("cart/a.js")),
		item("b", "routes", "removed", at("user/a.js"), nil),
		item("c", "routes", "changed", at("cart/a.js"), at("user/a.js")),
		item("d", "links", "added", nil, &State{}),
	}, impacts: map[string]*ImpactResult{}}
	c.Summary = Summary{Total: 4, Groups: []GroupCount{{Group: "routes", Items: 3, Moves: 2, Changes: map[string]int{"added": 1, "removed": 1, "changed": 1}}, {Group: "links", Items: 1}}}
	for service, want := range map[string][]string{"cart/": {"a", "c", "d"}, "user/": {"b", "c", "d"}, "web/": {"d"}} {
		keep := func(f string) bool { return strings.HasPrefix(f, service) }
		page, err := c.Items(Filter{Service: service, File: keep}, Page{})
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		for _, it := range page.Items {
			got = append(got, it.Identity)
		}
		s := c.SummaryOf(keep)
		if !reflect.DeepEqual(got, want) || s.Total != len(want) || s.Groups[0].Items != len(want)-1 || s.Groups[0].Moves != 2 {
			t.Errorf("%s: items %v summary %+v", service, got, s)
		}
	}
	if c.Summary.Total != 4 || c.Summary.Groups[0].Changes["removed"] != 1 {
		t.Error("the comparison's own summary changed")
	}
	first, _ := c.Items(Filter{Service: "a", File: func(string) bool { return true }}, Page{Limit: 1})
	if _, err := c.Items(Filter{Service: "b", File: func(string) bool { return true }}, Page{Limit: 1, Cursor: *first.Next}); err != ErrCursorMismatch {
		t.Errorf("a cursor of another service: %v", err)
	}
}
