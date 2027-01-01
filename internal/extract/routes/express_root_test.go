package routes_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/golden"
)

// TestExpressUnreadMounts indexes programs that mount an app in a form that is
// read, that is not read, or not at all (row EX-R1). A route below a mount that
// is not read has no path, and its login check is not known.
func TestExpressUnreadMounts(t *testing.T) {
	const fixture = "../../../testdata/fixtures/express-unread-mounts"
	snapshot, _ := expressIndexShapeFixture(t, fixture, 0)
	type answer struct {
		Paths []string         `json:"paths"`
		State logincheck.State `json:"state"`
		Why   string           `json:"why"`
	}
	got := map[string]answer{}
	for _, n := range snapshot.Nodes {
		if n.Kind != "route" {
			continue
		}
		r, err := logincheck.Read(n.Attributes, "express")
		if err != nil {
			t.Fatal(err)
		}
		a := answer{State: r.State, Why: r.Why(), Paths: []string{}}
		data, _ := json.Marshal(n.Attributes["paths"])
		var paths []struct{ Template string }
		if err := json.Unmarshal(data, &paths); err != nil {
			t.Fatal(err)
		}
		for _, p := range paths {
			a.Paths = append(a.Paths, p.Template)
		}
		folder, _, _ := strings.Cut(n.File, "/")
		got[folder] = a
	}
	served := map[string]bool{"serverless": true, "server-file": true, "setup-call": true, "lone": true, "late-start": true,
		"start-function": true, "start-options": true, "start-http": true, "start-spdy": true, "start-firebase": true, "start-list": true, "start-values": true}
	for folder, a := range got {
		path, state := "", logincheck.NotKnown
		switch {
		case folder == "read":
			// The program may serve the app on its own too.
			path = "/admin/db"
		case served[folder]:
			path, state = "/db", logincheck.NoneSeen
		case folder == "exported-function" || folder == "inline-require":
			// Read since rows CJ-E6 and EF-5.
			path, state = "/admin/db", logincheck.NoneSeen
		}
		if strings.Join(a.Paths, " ") != path || a.State != state {
			t.Errorf("%s: %v, %s, want %q, %s", folder, a.Paths, a.State, path, state)
		}
	}
	golden.Check(t, fixture+".golden.json", got)
}
