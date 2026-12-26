package schema

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// alembicDocTable reads the rows of the Markdown table under a "## title"
// heading of the Alembic contract page: first cell -> cells.
func alembicDocTable(t *testing.T, title string) map[string][]string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "..", "docs", "extract", "schema-alembic.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	start := strings.Index(text, "\n## "+title+"\n")
	if start < 0 {
		t.Fatalf("no %q section", title)
	}
	section := text[start+1:]
	if end := strings.Index(section[3:], "\n## "); end >= 0 {
		section = section[:end+3]
	}
	rows := map[string][]string{}
	header := true
	for _, line := range strings.Split(section, "\n") {
		if !strings.HasPrefix(line, "| ") {
			continue
		}
		if header {
			header = false
			continue
		}
		cells := strings.Split(strings.ReplaceAll(line, `\|`, "\x00"), "|")
		cells = cells[1 : len(cells)-1]
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		if _, dup := rows[cells[0]]; dup {
			t.Fatalf("%s: duplicate row %s", title, cells[0])
		}
		rows[cells[0]] = cells
	}
	return rows
}

// TestAlembicContract keeps the contract rows, their status and the
// operations audit 1:1 between docs/extract/schema-alembic.md and the Go
// tables, and checks that every audited method maps to a contract row.
func TestAlembicContract(t *testing.T) {
	rows := alembicDocTable(t, "Claim contract")
	for id, cells := range rows {
		status, ok := alembicRows[id]
		if !ok {
			t.Errorf("row %s is on the page but not in alembicRows", id)
			continue
		}
		if got := cells[len(cells)-1]; got != status {
			t.Errorf("row %s: page status %q, Go status %q", id, got, status)
		}
	}
	for id := range alembicRows {
		if _, ok := rows[id]; !ok {
			t.Errorf("row %s is in alembicRows but not on the page", id)
		}
	}
	audit := alembicDocTable(t, "Operations audit")
	for method, cells := range audit {
		entry, ok := alembicAudit[method]
		if !ok {
			t.Errorf("audited method %s is on the page but not in alembicAudit", method)
			continue
		}
		if cells[1] != entry.On || cells[2] != entry.Row {
			t.Errorf("audited method %s: page %v, Go %+v", method, cells[1:], entry)
		}
	}
	for method, entry := range alembicAudit {
		if _, ok := audit[method]; !ok {
			t.Errorf("audited method %s is in alembicAudit but not on the page", method)
		}
		if _, ok := alembicRows[entry.Row]; !ok {
			t.Errorf("audited method %s maps to %s, which is not a contract row", method, entry.Row)
		}
	}
}

// TestAlembicRefusalRows: every refusal the discovery emits names a
// contract row that is implemented for it.
func TestAlembicRefusalRows(t *testing.T) {
	for _, row := range []string{"AL-K1", "AL-P1"} {
		if !strings.HasPrefix(alembicRows[row], "implemented") {
			t.Errorf("discovery refuses under %s, whose status is %q", row, alembicRows[row])
		}
	}
}

// TestAlembicUtilsAudit keeps the alembic_utils audit 1:1 between the page
// and alembicUtilsAudit, and checks that the fixtures construct every
// audited class in a form the front end reads.
func TestAlembicUtilsAudit(t *testing.T) {
	page := alembicDocTable(t, "alembic_utils audit")
	effect := func(cell string) string { return strings.SplitN(cell, " ", 2)[0] }
	for _, e := range alembicUtilsAudit {
		cells, ok := page[e.Class]
		if !ok {
			t.Errorf("audited class %s is not on the page", e.Class)
			continue
		}
		if cells[1] != e.Module || effect(cells[2]) != e.Create || effect(cells[3]) != e.Replace || effect(cells[4]) != e.Drop {
			t.Errorf("audited class %s: page %v, Go %+v", e.Class, cells[1:], e)
		}
	}
	if len(page) != len(alembicUtilsAudit) {
		t.Errorf("page lists %d classes, Go %d", len(page), len(alembicUtilsAudit))
	}
	read := map[string]bool{}
	for _, root := range []string{filepath.Join("testdata", "alembic", "utils"), filepath.Join("testdata", "alembic-forms", "utils")} {
		in := alembicLinkInput(t, root)
		for _, p := range in.Python {
			if p == nil || p.Alembic == nil || len(p.Alembic.Upgrades) == 0 {
				continue
			}
			r := &alembicRun{names: p.Scopes[0].Bindings, local: map[string]alembicLocal{}}
			var walk func(e facts.PythonModelExpr)
			walk = func(e facts.PythonModelExpr) {
				if ent := r.entityConstructor(e); ent != nil {
					read[ent.class.Class] = true
				}
				for _, a := range e.Args {
					walk(a)
				}
			}
			for _, st := range p.Alembic.Upgrades[0].Body {
				if st.Call != nil {
					walk(*st.Call)
				}
			}
		}
	}
	for _, e := range alembicUtilsAudit {
		if !read[e.Class] {
			t.Errorf("no fixture constructs %s in a form the front end reads", e.Class)
		}
	}
}
