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

// The legacy query oracle (row CT-P6; scripts/oracle/sql_tables_legacy.sh).
// Never run by CI. Each function of app/legacy.py and app/statements.py and each classmethod of
// app/library.py is one case: phase requests writes what the row claims for
// it, and the script's Python half runs the function on sqlite and compares
// the tables of the SQL it sends.
//
//	GRAPHVEIN_LEGACY_ORACLE_REQUESTS=<file>

type legacyRequest struct {
	Function   string   `json:"function"`
	Role       []string `json:"role"`
	Reads      []string `json:"reads"`
	Writes     []string `json:"writes"`
	Fact       bool     `json:"fact"`
	Partial    bool     `json:"partial"`
	Candidates []string `json:"candidates"`
	Reasons    []string `json:"reasons"`
}

func legacyRequests(t testing.TB) []legacyRequest {
	in := loadRoot(t, filepath.FromSlash(sqlalchemyFixtureRoot))
	a := analyze(in)
	names := map[string]string{}
	for _, n := range in.Models {
		if n.Kind == "table" {
			names[n.Identity], _ = n.Attributes["name"].(string)
		}
	}
	by := map[string]*legacyRequest{}
	merge := func(list []string, add ...string) []string {
		for _, s := range add {
			if !hasString(list, s) {
				list = append(list, s)
			}
		}
		sort.Strings(list)
		return list
	}
	for _, s := range a.sites {
		if s.file == "app/loaded.py" {
			// Its functions are run by oracle_loaded_test.go.
			continue
		}
		if s.row != "CT-P6" && !strings.Contains(s.owner, "app/statements.py#") {
			continue
		}
		name := s.owner[strings.LastIndex(s.owner, "#")+1:]
		r := by[name]
		if r == nil {
			r = &legacyRequest{Function: name, Role: []string{}, Reads: []string{}, Writes: []string{}, Candidates: []string{}, Reasons: []string{}, Fact: true}
			by[name] = r
		}
		r.Role = merge(r.Role, s.role)
		r.Fact = r.Fact && s.fact
		for id, ops := range s.reads {
			r.Reads = merge(r.Reads, names[id]+":"+strings.Join(sortedSet(ops), "+"))
		}
		for id, ops := range s.writes {
			r.Writes = merge(r.Writes, names[id]+":"+strings.Join(sortedSet(ops), "+"))
		}
		unknowns := append([]Unknown{}, s.extra...)
		if s.unknown != nil {
			unknowns = append(unknowns, *s.unknown)
		}
		for _, u := range unknowns {
			r.Partial = true
			r.Reasons = merge(r.Reasons, u.Reason)
			if u.Candidates == nil {
				r.Candidates = nil
			} else if r.Candidates != nil {
				for _, id := range u.Candidates {
					r.Candidates = merge(r.Candidates, names[id])
				}
			}
		}
	}
	out := []legacyRequest{}
	for _, r := range by {
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Function < out[j].Function })
	return out
}

// TestLegacyQueryClaims checks every CT-P6 case, and every statement of
// app/statements.py, of the fixture against the
// golden the oracle compared, and writes the oracle's requests.
func TestLegacyQueryClaims(t *testing.T) {
	requests := legacyRequests(t)
	golden.Check(t, filepath.FromSlash("../../../testdata/fixtures/table-access-sqlalchemy.legacy.golden.json"), requests)
	for _, r := range requests {
		if r.Function == "not_a_session" || r.Function == "query_shadowed" || r.Function == "with_pens" || r.Function == "tickets" {
			t.Errorf("%s is no legacy query: %+v", r.Function, r)
		}
	}
	if file := os.Getenv("GRAPHVEIN_LEGACY_ORACLE_REQUESTS"); file != "" {
		data, err := json.MarshalIndent(requests, "", "  ")
		if err != nil {
			t.Fatal(err)
		}
		write(t, file, string(data)+"\n")
	}
}
