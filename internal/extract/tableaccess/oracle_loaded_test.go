package tableaccess

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/golden"
)

// The oracle of rows CT-P7 and CT-P8 (scripts/oracle/sql_tables_loaded.sh).
// Never run by CI. Each function of app/loaded.py in the SQLModel and the
// SQLAlchemy fixture is one case: phase requests writes the tables the rows
// claim that it writes, and the script's Python half runs the function on
// sqlite and compares the tables of the INSERT, UPDATE and DELETE statements
// the session sends.
//
//	GRAPHVEIN_LOADED_ORACLE_REQUESTS=<file>

type loadedRequest struct {
	Fixture    string   `json:"fixture"`
	Function   string   `json:"function"`
	Rows       []string `json:"rows"`
	Writes     []string `json:"writes"`
	Assumes    []string `json:"assumes"`
	Fact       bool     `json:"fact"`
	Partial    bool     `json:"partial"`
	Candidates []string `json:"candidates"`
	Reasons    []string `json:"reasons"`
}

func loadedRequests(t testing.TB) []loadedRequest {
	out := []loadedRequest{}
	for _, root := range []string{sqlmodelFixtureRoot, sqlalchemyFixtureRoot} {
		in := loadRoot(t, filepath.FromSlash(root))
		names := map[string]string{}
		for _, n := range in.Models {
			if n.Kind == "table" {
				names[n.Identity], _ = n.Attributes["name"].(string)
			}
		}
		by := map[string]*loadedRequest{}
		for _, n := range in.Python["app/loaded.py"].Nodes {
			if n.Kind != "function" && n.Kind != "method" {
				continue
			}
			by[n.Identity] = &loadedRequest{Fixture: filepath.Base(root), Function: n.Identity[strings.LastIndex(n.Identity, "#")+1:], Fact: true}
		}
		sets := map[string]map[string]map[string]bool{}
		add := func(owner, field string, values ...string) {
			if sets[owner] == nil {
				sets[owner] = map[string]map[string]bool{}
			}
			if sets[owner][field] == nil {
				sets[owner][field] = map[string]bool{}
			}
			for _, v := range values {
				sets[owner][field][v] = true
			}
		}
		for _, s := range analyze(in).sites {
			r := by[s.owner]
			if r == nil || s.row != "CT-P4" && s.row != "CT-P7" && s.row != "CT-P8" {
				continue
			}
			add(s.owner, "rows", s.row)
			for id, ops := range s.writes {
				add(s.owner, "writes", names[id]+":"+strings.Join(sortedSet(ops), "+"))
				r.Fact = r.Fact && s.fact
				add(s.owner, "assumes", s.assumes...)
			}
			unknowns := append([]Unknown{}, s.extra...)
			if s.unknown != nil {
				unknowns = append(unknowns, *s.unknown)
			}
			for _, u := range unknowns {
				r.Partial = r.Partial || u.Partial
				add(s.owner, "reasons", u.Reason)
				for _, id := range u.Candidates {
					add(s.owner, "candidates", names[id])
				}
			}
		}
		for owner, r := range by {
			list := func(field string) []string { return append([]string{}, sortedSet(sets[owner][field])...) }
			r.Rows, r.Writes, r.Assumes, r.Candidates, r.Reasons = list("rows"), list("writes"), list("assumes"), list("candidates"), list("reasons")
			r.Fact = r.Fact && len(r.Writes) > 0
			out = append(out, *r)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Fixture != out[j].Fixture {
			return out[i].Fixture > out[j].Fixture
		}
		return out[i].Function < out[j].Function
	})
	return out
}

// TestLoadedObjectClaims checks every function of app/loaded.py against the
// golden the oracle compared, and writes the oracle's requests.
func TestLoadedObjectClaims(t *testing.T) {
	requests := loadedRequests(t)
	golden.Check(t, filepath.FromSlash("../../../testdata/fixtures/table-access-loaded.golden.json"), requests)
	for _, r := range requests {
		if strings.HasPrefix(r.Function, "refused_") && len(r.Writes) > 0 {
			t.Errorf("%s claims %v", r.Function, r.Writes)
		}
	}
	if file := os.Getenv("GRAPHVEIN_LOADED_ORACLE_REQUESTS"); file != "" {
		data, err := json.MarshalIndent(requests, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		write(t, file, string(data)+"\n")
	}
}
