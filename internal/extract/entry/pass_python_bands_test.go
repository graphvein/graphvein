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

// pyClaimSection returns a section of entry-python.md.
func pyClaimSection(t *testing.T, heading string) string {
	t.Helper()
	data, err := os.ReadFile("../../../docs/contract/claims/entry-python.md")
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	i := strings.Index(s, "\n"+heading+"\n")
	if i < 0 {
		t.Fatalf("entry-python.md has no %q", heading)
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

// TestEntryInferredTablePy keeps the inferred tier table of the Python
// families 1:1 with the claim file: every family and set with its counts
// (the adjudication of the corpora), band and confidence by the rule.
func TestEntryInferredTablePy(t *testing.T) {
	checkInferredTable(t, pyClaimSection(t, "### Inferred tier confidence"), entry.PythonInferred)
}

// TestEntryInferredAdjudicationPy keeps PythonInferred in step with the
// claim file's adjudication, as TestEntryInferredAdjudicationTS does for
// TypeScript (checkInferredAdjudication). The counts are checked against
// the per-claim record by the private audit test.
func TestEntryInferredAdjudicationPy(t *testing.T) {
	checkInferredAdjudication(t, pyClaimSection, entry.PythonInferred, []string{"click", "typer", "mcp-python", "fastmcp"})
}

// checkInferredTable keeps a family table 1:1 with a claim file's
// "Inferred tier confidence" table: every family and set with its counts,
// band and confidence by the rule, none withheld.
func checkInferredTable(t *testing.T, section string, table []entry.InferredFamily) {
	t.Helper()
	rows := tableRows(section)
	if len(rows) != len(table) {
		t.Fatalf("claim file %d rows, code %d", len(rows), len(table))
	}
	for i, f := range table {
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
		if want := strconv.FormatFloat(c, 'f', 2, 64); len(r) < 6 || r[4] != band || r[5] != want {
			t.Errorf("%s %s: %v in the claim file, %q %q by the rule", f.Family, f.Set, r, band, want)
		}
	}
}

// checkInferredAdjudication keeps a family table in step with the claim
// file's adjudication: per family and assumption set the bound, band and
// confidence follow from the counts by the rule, the table has a row
// exactly for each set the rule admits, with its counts, and the families
// table lists the sets each family can name and those withheld.
func checkInferredAdjudication(t *testing.T, sectionOf func(*testing.T, string) string, table []entry.InferredFamily, families []string) {
	t.Helper()
	type key struct{ family, set string }
	admitted, listed := map[key]entry.InferredFamily{}, map[key]bool{}
	for _, r := range tableRows(sectionOf(t, "### Inferred tier adjudication")) {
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
	for _, f := range table {
		k := key{f.Family, f.Set}
		inTable[k] = true
		if a, ok := admitted[k]; !ok || a != f {
			t.Errorf("table row %+v: the adjudication admits %+v (%v)", f, a, ok)
		}
	}
	for k := range admitted {
		if !inTable[k] {
			t.Errorf("%s %s is admitted, but the table has no row", k.family, k.set)
		}
	}
	rows := tableRows(sectionOf(t, "### Inferred tier families"))
	var names []string
	for _, r := range rows {
		names = append(names, r[0])
	}
	if !slices.Equal(names, families) {
		t.Fatalf("claim file families %v, want %v", names, families)
	}
	for _, r := range rows {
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
