package server

import (
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"testing"

	"github.com/graphvein/graphvein/internal/query"
)

// TestLoginPlacesHaveLinks: every place the evidence of a login check names in
// the page of a route comes with its editor link.
func TestLoginPlacesHaveLinks(t *testing.T) {
	read, write := sqliteStores(t)
	root := fixtureCopy(t, "../../testdata/fixtures/login-checks")
	indexRoot(t, root, write)
	opt := testOptions(root, read)
	var report struct {
		Rows []struct{ ID, State string }
	}
	if err := json.Unmarshal(get(t, opt, http.MethodGet, accessPath, nil).Body.Bytes(), &report); err != nil {
		t.Fatal(err)
	}
	places := 0
	for _, r := range report.Rows {
		if r.State != "seen" {
			continue
		}
		rec := get(t, opt, http.MethodGet, "/api/v0/api/endpoint?id="+url.QueryEscape(r.ID), nil)
		var body struct {
			Links map[string]*query.IDELink `json:"shape_links"`
			Check struct {
				Checks []struct {
					Name, File  string
					Line        int
					DefinedFile string `json:"defined_file"`
					DefinedLine int    `json:"defined_line"`
				}
			} `json:"login_check"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || rec.Code != http.StatusOK {
			t.Fatalf("%s: %d %v", r.ID, rec.Code, err)
		}
		for _, c := range body.Check.Checks {
			for _, at := range []struct {
				file string
				line int
			}{{c.File, c.Line}, {c.DefinedFile, c.DefinedLine}} {
				if at.file == "" {
					continue
				}
				places++
				if key := at.file + ":" + strconv.Itoa(at.line); body.Links[key] == nil {
					t.Errorf("%s: %s of %s has no link", r.ID, key, c.Name)
				}
			}
		}
	}
	if places < 50 {
		t.Errorf("only %d places", places)
	}
}
