package entry_test

import (
	"encoding/json"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/entry"
)

// rsClaimSection returns the text of a heading's section of entry-rust.md.
func rsClaimSection(t *testing.T, heading string) string {
	t.Helper()
	data, err := os.ReadFile("../../../docs/contract/claims/entry-rust.md")
	if err != nil {
		t.Fatal(err)
	}
	s := string(data)
	i := strings.Index(s, "\n"+heading+"\n")
	if i < 0 {
		t.Fatalf("entry-rust.md has no %q", heading)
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

// TestEntryInferredTableRust keeps the inferred tier table of the Rust
// families 1:1 with the claim file: every family and set with its counts
// (evidence batch 01), band and confidence by the rule, none withheld.
func TestEntryInferredTableRust(t *testing.T) {
	checkInferredTable(t, rsClaimSection(t, "### Inferred tier confidence"), entry.RustInferred)
}

// TestEntryInferredAdjudicationRust keeps RustInferred in step with the
// claim file's adjudication (checkInferredAdjudication); the counts are
// checked against the per-claim record by the private audit test.
func TestEntryInferredAdjudicationRust(t *testing.T) {
	checkInferredAdjudication(t, rsClaimSection, entry.RustInferred, []string{"clap", "rmcp"})
}

// TestEntryToolchainRust keeps the claim file's toolchain rows equal to
// the toolchain audit's 35 rows, in order, each with a class of the audit.
func TestEntryToolchainRust(t *testing.T) {
	rows := tableRows(rsClaimSection(t, "### Toolchain rows"))
	if len(rows) != 35 {
		t.Fatalf("claim file %d toolchain rows, audit 35", len(rows))
	}
	for i, r := range rows {
		if r[0] != "GRS-"+strconv.Itoa(i+1) || !slices.Contains([]string{"handled", "refused", "environment"}, r[1]) || r[2] == "" {
			t.Errorf("row %d: %v", i, r)
		}
	}
}

// TestRustAdmittedReleases keeps the pass's admitted releases equal to
// the oracle's list (scripts/oracle/entry_rs/admitted.json).
func TestRustAdmittedReleases(t *testing.T) {
	data, err := os.ReadFile("../../../scripts/oracle/entry_rs/admitted.json")
	if err != nil {
		t.Fatal(err)
	}
	var admitted map[string][]string
	if err := json.Unmarshal(data, &admitted); err != nil {
		t.Fatal(err)
	}
	for _, lib := range []string{"clap", "clap_builder", "clap_derive", "rmcp", "rmcp-macros"} {
		if got := entry.RustAdmitted(lib); !slices.Equal(got, admitted[lib]) {
			t.Errorf("%s: pass %v, oracle %v", lib, got, admitted[lib])
		}
	}
	if len(admitted) != 5 {
		t.Errorf("the oracle lists %d libraries", len(admitted))
	}
}

// TestEntryAPIAuditRust checks the API rows the pass reads by name: every
// read row names claim rows of RustTable and every class is one of the
// audit's (the table's equality with the audit's data is checked with the
// audit's own tests).
func TestEntryAPIAuditRust(t *testing.T) {
	rows := entry.RustAPIRows()
	if len(rows) != 318 {
		t.Fatalf("the table holds %d rows, want 318", len(rows))
	}
	known := map[string]bool{}
	for _, id := range entry.RustTable.Rows {
		known[id] = true
	}
	for _, r := range rows {
		if !slices.Contains([]string{"read", "refuse", "no-effect"}, r.Class) {
			t.Errorf("%s: class %q", r.ID, r.Class)
		}
		if r.Class == "read" {
			for _, id := range strings.Split(strings.TrimSuffix(r.Rows, " (proposed)"), ", ") {
				if !known[strings.TrimSuffix(id, " (proposed)")] {
					t.Errorf("%s %s: claim row %q is not in RustTable", r.ID, r.Name, id)
				}
			}
		}
	}
}
