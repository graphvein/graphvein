package routes_test

import (
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/golden"
	"github.com/graphvein/graphvein/internal/store"
)

// springLoginApps are the applications of the fixture.
var springLoginApps = []string{"chains", "older", "nochain", "forms", "guest", "library", "loose", "twins", "lists", "kotlin"}

func springLoginsOf(t *testing.T, snapshot store.Snapshot) map[string]logincheck.Result {
	t.Helper()
	out := map[string]logincheck.Result{}
	for _, n := range snapshot.Nodes {
		if n.Kind != "route" {
			continue
		}
		r, err := logincheck.Read(n.Attributes, "Spring")
		if err != nil {
			t.Fatalf("%s: %v", n.Name, err)
		}
		out[n.Name] = r
	}
	return out
}

// TestSpringLoginFixture checks the login check of every route of the
// fixture against the golden.
func TestSpringLoginFixture(t *testing.T) {
	for _, app := range springLoginApps {
		snapshot := indexSpring(t, "../../../testdata/fixtures/login-check-spring/"+app)
		for _, d := range snapshot.Diagnostics {
			if d.Code == "login_check_failed" {
				t.Errorf("%s: %s", app, d.Message)
			}
		}
		results := springLoginsOf(t, snapshot)
		for name, r := range results {
			// The word in the path says what the route must be.
			for word, want := range map[string]logincheck.State{"seen": logincheck.Seen, "none": logincheck.NoneSeen, "unknown": logincheck.NotKnown, "assumed": logincheck.Seen} {
				if strings.Contains(name, "/"+word+"/") && r.State != want {
					t.Errorf("%s: %s is %s, want %s: %+v", app, name, r.State, want, r)
				}
				if word == "assumed" && strings.Contains(name, "/assumed/") && (len(r.Checks) == 0 || r.Checks[0].Confidence != logincheck.UnjudgedConfidence) {
					t.Errorf("%s: %s rests on no assumption", app, name)
				}
			}
		}
		golden.Check(t, "../../../testdata/fixtures/login-check-spring."+app+".golden.json", results)
	}
}
