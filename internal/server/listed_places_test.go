package server

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"

	"github.com/graphvein/graphvein/internal/query"
)

// TestListedPlacesHaveLinks: the places that lists of the app name come with
// their editor links: the entry points that share code with a route and the
// calls that could not be followed, the routes and hops without a known path,
// and the sources of an address suggested for Try it.
func TestListedPlacesHaveLinks(t *testing.T) {
	type place struct {
		File, Repository string
		Line             int
	}
	served := func(t *testing.T, fixture string) func(path string, into any) {
		t.Helper()
		read, write := sqliteStores(t)
		var root string
		if fixture == "entry-shared" {
			root = ingestSharedFixture(t, write)
		} else {
			root = fixtureCopy(t, "../../testdata/fixtures/"+fixture)
			indexRoot(t, root, write)
		}
		opt := testOptions(root, read)
		if fixture == "entry-shared" {
			opt.Repository = sharedRepo
		}
		return func(path string, into any) {
			t.Helper()
			rec := get(t, opt, http.MethodGet, path, nil)
			if err := json.Unmarshal(rec.Body.Bytes(), into); err != nil || rec.Code != http.StatusOK {
				t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
			}
		}
	}
	linked := func(t *testing.T, links map[string]*query.IDELink, list []place) (n int) {
		t.Helper()
		for _, p := range list {
			if p.File == "" || p.Line == 0 || p.Repository != "" {
				continue
			}
			n++
			if l := links[shapeLinkKey(p.File, p.Line)]; l == nil || l.Line != p.Line {
				t.Errorf("%s:%d has the link %v", p.File, p.Line, l)
			}
		}
		return n
	}

	for _, c := range []struct{ fixture, what string }{{"entry-shared", "shares"}, {"uncalled-routes", "calls"}} {
		t.Run(c.what, func(t *testing.T) {
			ask := served(t, c.fixture)
			var answer struct {
				Transports []struct{ Endpoints []struct{ ID string } }
			}
			ask("/api/v0/api/endpoints?transport=all&tier=all&scope=all", &answer)
			list := answer.Transports[0]
			for _, t := range answer.Transports[1:] {
				list.Endpoints = append(list.Endpoints, t.Endpoints...)
			}
			n := 0
			for _, e := range list.Endpoints {
				var body struct {
					Links  map[string]*query.IDELink `json:"shape_links"`
					Shares struct{ Entries []place } `json:"shares_code"`
					Calls  struct {
						Possible []place `json:"possible_callers"`
						Unknown  []place `json:"unknown_address_calls"`
					} `json:"uncalled"`
				}
				ask("/api/v0/api/endpoint?scope=all&tier=all&id="+url.QueryEscape(e.ID), &body)
				if c.what == "shares" {
					n += linked(t, body.Links, body.Shares.Entries)
				} else {
					n += linked(t, body.Links, append(body.Calls.Possible, body.Calls.Unknown...))
				}
			}
			if n == 0 {
				t.Errorf("no place among %d endpoints", len(list.Endpoints))
			}
		})
	}
	t.Run("path values", func(t *testing.T) {
		var body struct {
			Links              map[string]*query.IDELink `json:"place_links"`
			Unresolved, Mounts []place
		}
		served(t, "mount-hops")("/api/v0/explorer/path-values?editor=zed", &body)
		if linked(t, body.Links, body.Unresolved) == 0 || linked(t, body.Links, body.Mounts) == 0 {
			t.Errorf("%d routes and %d hops", len(body.Unresolved), len(body.Mounts))
		}
	})
	t.Run("suggestions", func(t *testing.T) {
		var body struct {
			Links       map[string]*query.IDELink `json:"place_links"`
			Suggestions []place
		}
		served(t, "tryit")("/api/v0/tryit/suggestions", &body)
		if linked(t, body.Links, body.Suggestions) == 0 {
			t.Errorf("%d suggestions", len(body.Suggestions))
		}
	})
}
