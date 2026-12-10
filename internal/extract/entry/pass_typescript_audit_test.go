package entry_test

import (
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/entry"
)

// tsClaimSection returns a section of entry-typescript.md.
func tsClaimSection(t *testing.T, heading string) string {
	t.Helper()
	data, err := os.ReadFile("../../../docs/contract/claims/entry-typescript.md")
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	i := strings.Index(s, "\n"+heading+"\n")
	if i < 0 {
		t.Fatalf("entry-typescript.md has no %q", heading)
	}
	s = s[i+len(heading)+2:]
	level := strings.Count(strings.Fields(heading)[0], "#")
	for _, line := range regexp.MustCompile(`(?m)^#+ `).FindAllStringIndex(s, -1) {
		if line[1]-line[0]-1 <= level {
			return s[:line[0]]
		}
	}
	return s
}

// TestEntryInferredTableTS keeps the inferred tier table of the
// TypeScript families 1:1 with the claim file: every family and set with
// its counts (the adjudication of unit TC), band and confidence by the
// rule.
func TestEntryInferredTableTS(t *testing.T) {
	rows := tableRows(tsClaimSection(t, "### Inferred tier confidence"))
	if len(rows) != len(entry.TypeScriptInferred) {
		t.Fatalf("claim file %d rows, code %d", len(rows), len(entry.TypeScriptInferred))
	}
	for i, f := range entry.TypeScriptInferred {
		r := rows[i]
		n, _ := strconv.Atoi(r[2])
		w, _ := strconv.Atoi(r[3])
		if r[0] != f.Family || r[1] != f.Set || n != f.Adjudicated || w != f.Wrong {
			t.Errorf("row %d: claim file %v, code %+v", i, r, f)
		}
		c, band, ok := f.Band()
		if !ok {
			t.Errorf("%s %s: the row is withheld by the rule", f.Family, f.Set)
		}
		if want := strconv.FormatFloat(c, 'f', 2, 64); r[4] != band || r[5] != want {
			t.Errorf("%s %s: %q %q in the claim file, %q %q by the rule", f.Family, f.Set, r[4], r[5], band, want)
		}
	}
}

// TestEntryInferredAdjudicationTS keeps the inferred tier table in step
// with the claim file's adjudication, as TestEntryInferredAdjudicationGo
// does for Go: per family and assumption set the bound, band and
// confidence follow from the counts by the rule, TypeScriptInferred has a
// row exactly for each set the rule admits, with its counts, and the
// families table lists the sets each family can name and those withheld.
// The counts are checked against the per-claim record by the private
// audit test.
func TestEntryInferredAdjudicationTS(t *testing.T) {
	type key struct{ family, set string }
	admitted, listed := map[key]entry.InferredFamily{}, map[key]bool{}
	for _, r := range tableRows(tsClaimSection(t, "### Inferred tier adjudication")) {
		if len(r) < 9 {
			t.Fatalf("set row %v", r)
		}
		k := key{r[0], r[1]}
		if listed[k] {
			t.Errorf("%s %s listed twice", r[0], r[1])
		}
		listed[k] = true
		n, _ := strconv.Atoi(r[2])
		correct, _ := strconv.Atoi(r[3])
		held, _ := strconv.Atoi(r[4])
		want := []string{"-", "withheld", "none (no inferred records)"}
		if n > 0 {
			want[0] = strconv.FormatFloat(entry.WilsonLower(correct, n), 'f', 4, 64)
		}
		f := entry.InferredFamily{Family: r[0], Set: r[1], Adjudicated: n, Wrong: n - correct}
		if c, band, ok := f.Band(); ok && held == 0 {
			want[1], want[2] = band, strconv.FormatFloat(c, 'f', 2, 64)
			admitted[k] = f
		}
		if !slices.Equal(r[5:8], want) {
			t.Errorf("%s %s: claim file %v, rule %v", r[0], r[1], r[5:8], want)
		}
	}
	inTable := map[key]bool{}
	for _, f := range entry.TypeScriptInferred {
		k := key{f.Family, f.Set}
		inTable[k] = true
		if a, ok := admitted[k]; !ok || a != f {
			t.Errorf("TypeScriptInferred %+v: the adjudication admits %+v (%v)", f, a, ok)
		}
	}
	for k := range admitted {
		if !inTable[k] {
			t.Errorf("%s %s is admitted, but TypeScriptInferred has no row", k.family, k.set)
		}
	}
	families := tableRows(tsClaimSection(t, "### Inferred tier families"))
	if len(families) != 3 {
		t.Fatalf("claim file %d families, want commander, yargs and mcp-typescript", len(families))
	}
	for _, r := range families {
		var missing []string
		for _, id := range strings.Split(r[1], ", ") {
			if _, ok := entry.AssumptionText(id); !ok || !listed[key{r[0], id}] {
				t.Errorf("%s: set %s is no assumption with an adjudication row of the family", r[0], id)
			}
			if _, ok := admitted[key{r[0], id}]; !ok {
				missing = append(missing, id)
			}
		}
		want := strings.Join(missing, ", ")
		if want == "" {
			want = "-"
		}
		if r[2] != want {
			t.Errorf("%s: claim file lists %q withheld, the rule %q", r[0], r[2], want)
		}
	}
}

// TestEntryAPIAuditTS checks the pass's member and export tables
// (pass_typescript_api.go, generated from the API audit by
// scripts/private/t104audit/ts_api_table.py; the audit's records check the
// table against the audit itself): every class is one of the audit's,
// every member the rows read is in the table with class read, and the
// tables cover the four objects the pass tracks.
func TestEntryAPIAuditTS(t *testing.T) {
	members, exports := entry.TSAPITables()
	for k, e := range members {
		if e.Class != "read" && e.Class != "refuse" && e.Class != "no-effect" {
			t.Errorf("%s: class %q", k, e.Class)
		}
	}
	for _, m := range []string{"commander|Command|command", "commander|Command|addCommand", "commander|Command|action", "commander|Command|alias",
		"commander|Command|parse", "yargs|YargsInstance|command", "yargs|YargsInstance|parse", "@modelcontextprotocol/sdk|McpServer|registerTool",
		"@modelcontextprotocol/sdk|McpServer|tool", "@modelcontextprotocol/server|McpServer|registerTool", "@modelcontextprotocol/server|McpServer|connect"} {
		if members[m].Class != "read" {
			t.Errorf("%s: %+v, want read", m, members[m])
		}
	}
	if len(members) < 390 || len(exports) < 100 {
		t.Errorf("%d members, %d exports", len(members), len(exports))
	}
}

// TestTSVersionSelection checks the version rows GTS-34 and GTS-35: an
// exact pin of an admitted release is a fact, a range inside one line is
// EA-2 with the line's newest admitted release, anything else unknown.
func TestTSVersionSelection(t *testing.T) {
	for _, c := range []struct{ lib, decl, status, read string }{
		{"commander", "15.1.0", "fact", "15.1.0"},
		{"commander", "=15.0.0", "fact", "15.0.0"},
		{"commander", "v14.0.3", "fact", "14.0.3"},
		{"commander", "~15.1.0", "line", "15.1.0"},
		{"commander", "^14.0.0", "line", "15.1.0"},
		{"commander", "^15.0.0", "line", "15.1.0"},
		{"commander", "^13.1.0", "line", "13.1.0"},
		{"commander", "^9.0.0", "unknown", ""},
		{"commander", "^11.0.0", "line", "11.1.0"},
		{"commander", ">=11.0.0", "unknown", ""},
		{"commander", "^2.20.3", "unknown", ""},
		{"commander", "15.2.0", "line", "15.1.0"},
		{"commander", "latest", "unknown", ""},
		{"commander", "*", "unknown", ""},
		{"commander", ">=14.0.0 <15.0.0", "line", "15.1.0"},
		{"commander", "14.x", "line", "15.1.0"},
		{"commander", "12.1.0 || 12.0.0", "line", "12.1.0"},
		{"commander", "12.1.0 || 13.0.0", "unknown", ""},
		{"yargs", "^17.7.2", "line", "17.7.3"},
		{"yargs", "17.7.2", "fact", "17.7.2"},
		{"yargs", "^17.0.0", "unknown", ""},
		{"@modelcontextprotocol/server", "^2.3.1", "line", "2.4.0"},
		{"@modelcontextprotocol/server", "2.4.0", "fact", "2.4.0"},
		{"@modelcontextprotocol/sdk", "^1.32.1", "unknown", ""},
		{"@modelcontextprotocol/sdk", "1.24.3", "fact", "1.24.3"},
		{"@modelcontextprotocol/sdk", "~1.30.0", "line", "1.32.1"},
		{"@modelcontextprotocol/sdk", "1.16.0", "unknown", ""},
	} {
		status, read := entry.TSSelectForTest(c.lib, c.decl)
		if status != c.status || read != c.read {
			t.Errorf("%s %s: %s %s, want %s %s", c.lib, c.decl, status, read, c.status, c.read)
		}
	}
}
