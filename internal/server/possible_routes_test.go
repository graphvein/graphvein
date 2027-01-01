package server

import (
	"maps"
	"os"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/store"
)

// TestPossibleRouteGroup checks row PR-2: the counts, the list and the reasons
// of the calls without a link that a route may answer, apart from "unmatched".
func TestPossibleRouteGroup(t *testing.T) {
	backends(t, func(t *testing.T, w, s store.Store) {
		root := t.TempDir()
		if err := os.CopyFS(root, os.DirFS("../../testdata/fixtures/possible-routes")); err != nil {
			t.Fatal(err)
		}
		indexRoot(t, root, w)
		opt := testOptions(root, s)
		counts := notReadBody[struct {
			Transports []struct {
				Calls struct {
					ByStatus map[string]int `json:"by_status"`
				} `json:"calls"`
			} `json:"transports"`
		}](t, opt, "/api/v0/api/endpoints").Transports[0].Calls.ByStatus
		if want := map[string]int{"possible_route": 5, "unmatched": 3, "external": 1}; !maps.Equal(counts, want) {
			t.Errorf("counts %v, want %v", counts, want)
		}
		type row struct {
			reasons string
			routes  int
		}
		for status, want := range map[string]map[string]row{
			"possible_route": {
				"web/calls.ts:7":  {"possible_route_call: Graphvein can't read the start of this address. The rest fits GET /reports/daily\n", 1},
				"web/calls.ts:10": {"possible_route_call: Graphvein can't read the start of this address. The rest fits 2 routes\n", 2},
				"web/calls.ts:14": {"possible_route_both: Graphvein can't read the start of this address. The rest fits GET …/teams, whose start isn't known either\n", 1},
				"web/calls.ts:27": {"possible_route_route: GET …/projects fits, but the start of its path isn't known\n", 1},
				"web/calls.ts:28": {"possible_route_route: GET …/projects fits, but the start of its path isn't known\n", 1},
			},
			"unmatched": {
				"web/calls.ts:18": {"no_matching_route: No route matches this method and path\nbase_unresolved: Graphvein can't read the start of this URL\n", 0},
				"web/calls.ts:21": {"no_matching_route: No route matches this method and path\nbase_unresolved: Graphvein can't read the start of this URL\n", 0},
				"web/calls.ts:30": {"no_matching_route: No route matches this method and path\n", 0},
			},
		} {
			got := map[string]row{}
			for _, c := range notReadBody[callsResponse](t, opt, "/api/v0/api/calls?transport=http&status="+status).Calls {
				if c.Node.Attributes["status"] != status {
					t.Errorf("%s has the status %v", c.Node.Identity, c.Node.Attributes["status"])
				}
				r := row{routes: len(c.PossibleRoutes)}
				for _, x := range c.Reasons {
					r.reasons += x.Code + ": " + x.Text + "\n"
				}
				got[c.Node.File+":"+itoa(c.Node.Span.StartLine)] = r
			}
			if !maps.Equal(got, want) {
				t.Errorf("%s: got %+v\nwant %+v", status, got, want)
			}
		}
	})
}

// TestPossibleRoutesOfAnEarlierIndex reads the attribute that indexes have from
// before the names were kept.
func TestPossibleRoutesOfAnEarlierIndex(t *testing.T) {
	for _, c := range []struct {
		ids  []any
		text string
	}{
		{nil, ""},
		{[]any{"route:a"}, "Graphvein can't read the start of this address. The rest fits 1 route"},
		{[]any{"route:a", "route:b"}, "Graphvein can't read the start of this address. The rest fits 2 routes"},
	} {
		entry := map[string]any{"status": "unmatched"}
		want := "unmatched"
		if c.ids != nil {
			entry["routes_without_base"] = c.ids
			want = clients.StatusPossible
		}
		if got := clients.PossibleOf(entry).Text(); got != c.text {
			t.Errorf("%v: %q", c.ids, got)
		}
		if got := clients.GroupStatus(map[string]any{"status": "unmatched", "paths": []any{entry}}); got != want {
			t.Errorf("%v: group %s", c.ids, got)
		}
	}
}
