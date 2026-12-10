package entry_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/lang/typescript"
)

// TestStartupShapesTS keeps the closed list of startup forms 1:1 with
// the claim file (section "Startup shapes", rows TSS-*): every row of the
// table is a row of typescript.StartupShapes in the same order, with the
// same "pass" mark, and every code row admits node kinds or is checked
// by the pass.
func TestStartupShapesTS(t *testing.T) {
	section := tsClaimSection(t, "### Startup shapes")
	var rows [][]string
	for _, r := range tableRows(section) {
		if strings.HasPrefix(r[0], "TSS-") && !strings.HasPrefix(r[0], "TSS-B") {
			rows = append(rows, r)
		}
	}
	if len(rows) != len(typescript.StartupShapes) {
		t.Fatalf("claim file %d rows, code %d", len(rows), len(typescript.StartupShapes))
	}
	owner := map[string]string{}
	for _, s := range typescript.StartupShapes {
		for _, k := range s.Kinds {
			if o, dup := owner[k]; dup {
				t.Errorf("node kind %s in %s and %s", k, o, s.Row)
			}
			owner[k] = s.Row
		}
	}
	for i, s := range typescript.StartupShapes {
		r := rows[i]
		if r[0] != s.Row {
			t.Errorf("row %d: claim file %s, code %s", i, r[0], s.Row)
		}
		if (r[2] == "yes") != s.Pass {
			t.Errorf("%s: claim file pass %q, code %v", s.Row, r[2], s.Pass)
		}
		if len(s.Kinds) == 0 && !s.Pass {
			t.Errorf("%s: no node kind and no pass check", s.Row)
		}
	}
}

// TestBuiltinRowsTS keeps the rows of closed list 3b 1:1 with the claim
// file's table (section "Startup shapes", rows TSS-B*).
func TestBuiltinRowsTS(t *testing.T) {
	section := tsClaimSection(t, "### Startup shapes")
	var rows []string
	for _, r := range tableRows(section) {
		if strings.HasPrefix(r[0], "TSS-B") {
			rows = append(rows, r[0])
		}
	}
	if !slices.Equal(rows, entry.TSBuiltinRows()) {
		t.Errorf("claim file rows %v, code %v", rows, entry.TSBuiltinRows())
	}
}
