package entry_test

import (
	"testing"

	"github.com/graphvein/graphvein/internal/extract/entry"
)

// TestGoRangeSwitchAudit keeps the range and switch audit of the command
// table rows (T126 class 3b) 1:1 with entry-go.md, section "Range tables
// and switches": the same forms in the same order, each read or refused.
func TestGoRangeSwitchAudit(t *testing.T) {
	forms := entry.GoRangeSwitchAudit()
	seen := map[string]bool{}
	for _, f := range forms {
		if seen[f[0]] {
			t.Errorf("form %q listed twice", f[0])
		}
		seen[f[0]] = true
		if f[1] != "read" && f[1] != "refused" {
			t.Errorf("form %q: disposition %q", f[0], f[1])
		}
	}
	rows := tableRows(goClaimSection(t, "### Range tables and switches"))
	if len(rows) != len(forms) {
		t.Errorf("the contract lists %d forms, the code %d", len(rows), len(forms))
	}
	for i, row := range rows {
		if i >= len(forms) || len(row) < 3 {
			break
		}
		if row[0] != forms[i][0] || row[1] != forms[i][1] {
			t.Errorf("row %d: the contract lists %q (%s), the code %q (%s)", i+1, row[0], row[1], forms[i][0], forms[i][1])
		}
	}
}
