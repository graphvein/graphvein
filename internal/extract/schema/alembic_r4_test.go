package schema

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
)

// TestAlembicScopeAudit keeps the scope audit of row AL-C7 1:1 between the
// page and alembicScopeForms, and checks that every audited operation that
// names a table has a scope level.
func TestAlembicScopeAudit(t *testing.T) {
	page := alembicDocTable(t, "Scope audit")
	for _, f := range alembicScopeForms {
		cells, ok := page[f.Form]
		if !ok {
			t.Errorf("scope form %q is not on the page", f.Form)
			continue
		}
		if cells[1] != f.Scope {
			t.Errorf("scope form %q: page %q, Go %q", f.Form, cells[1], f.Scope)
		}
	}
	if len(page) != len(alembicScopeForms) {
		t.Errorf("page lists %d scope forms, Go %d", len(page), len(alembicScopeForms))
	}
	tableRows := map[string]bool{"AL-O1": true, "AL-O2": true, "AL-O3": true, "AL-O4": true, "AL-O5": true, "AL-O6": true, "AL-O7": true, "AL-O10": true}
	for method, a := range alembicAudit {
		_, leveled := alembicOpScope[method]
		if want := tableRows[a.Row] && method != "f"; leveled != want {
			t.Errorf("operation %s (row %s): scope level listed %v, want %v", method, a.Row, leveled, want)
		}
	}
	for method := range alembicOpScope {
		if _, ok := alembicAudit[method]; !ok {
			t.Errorf("scope level for %s, which the operations audit does not list", method)
		}
	}
}

// TestAlembicFormsRevision4 checks the forms of ADR 0111 Revision 4 that
// the oracle does not run: session statements that change where later
// names land (AL-O8), statements that reach other tables or move this one
// (set-level), f-strings with a format specification and f-string module
// constants (AL-K4), the module's imported logger in a try handler
// (AL-C3), an Enum's create method, a foreign key ON DELETE CASCADE and a
// tuple assignment (AL-C7), an attribute operation on a computed table
// name (every table's attributes) and a condition calling the
// application's own code (AL-A3).
func TestAlembicFormsRevision4(t *testing.T) {
	nodes, _, _ := alembicLinkRoot(t, filepath.Join("testdata", "alembic-forms", "r4"))
	tables := map[string]contract.Node{}
	columns := map[string]contract.Node{}
	indexes := map[string]contract.Node{}
	var migrations []contract.Node
	for _, n := range nodes {
		key := n.File[:strings.Index(n.File, "/")] + ":" + n.QualifiedName
		switch n.Kind {
		case "table":
			tables[key] = n
		case "column":
			columns[key] = n
		case "db_index":
			indexes[key] = n
		case "migration":
			migrations = append(migrations, n)
		}
	}
	type want struct {
		state, tier, text string
	}
	for key, w := range map[string]want{
		"scoped:t1":      {"partial", "", "create_index with a name that is not a literal"},
		"scoped:t2":      {"partial", "", "alter_column on a table name that is not a literal"},
		"scoped:t3":      {"partial", "", "alter_column on a table name that is not a literal"},
		"scoped:t4":      {"partial", "", "ALTER TABLE by literal SQL"},
		"scoped:t5":      {"partial", "", "alter_column on a table name that is not a literal"},
		"scoped:t6":      {"partial", "", "alter_column on a table name that is not a literal"},
		"setrole:p1":     {"partial", "", "where later unqualified names land"},
		"resetall:p1":    {"partial", "", "where later unqualified names land"},
		"setconfig:p1":   {"partial", "", "where later unqualified names land"},
		"renameto:p2":    {"partial", "", "literal SQL (op.execute) the pass does not apply"},
		"dropcascade:p2": {"partial", "", "literal SQL (op.execute) the pass does not apply"},
		"appcall:q1":     {"complete", "inferred", ""},
		"appcall:q2":     {"partial", "inferred", "it may end upgrade() early"},
	} {
		n, ok := tables[key]
		if !ok {
			t.Errorf("table %s not emitted", key)
			continue
		}
		var texts []string
		if list, ok := n.Attributes["reasons"].([]any); ok {
			for _, r := range list {
				texts = append(texts, r.(map[string]any)["reason"].(string))
			}
		}
		tier, _ := n.Attributes["tier"].(string)
		if n.Attributes["state"] != w.state || tier != w.tier || !strings.Contains(strings.Join(texts, "\n"), w.text) {
			t.Errorf("%s: state %v tier %q reasons %q, want %s %q containing %q", key, n.Attributes["state"], tier, texts, w.state, w.tier, w.text)
		}
	}
	// The f-string module constant names the index; the session setting,
	// the Enum and the tuple assignment change nothing.
	if _, ok := indexes["scoped:t2.ix_t2_id"]; !ok {
		t.Errorf("index ix_t2_id (an f-string module constant) not claimed")
	}
	// The try handler only logs through the imported logger: AL-A2.
	if c, ok := columns["scoped:t3.d"]; !ok || c.Attributes["tier"] != "inferred" {
		t.Errorf("t3.d: %v, want an inferred column under AL-A2", c.Attributes)
	}
	// After a session statement the later operations are not applied, and
	// the earlier tables' facts are no longer claimed.
	for _, set := range []string{"setrole", "resetall", "setconfig"} {
		if _, ok := columns[set+":p2.late"]; ok {
			t.Errorf("%s: p2.late claimed after a search_path change", set)
		}
		if _, ok := columns[set+":p1.c"]; ok {
			t.Errorf("%s: p1.c still claimed after a search_path change", set)
		}
	}
	// t5 is only referenced by the CASCADE foreign key; its attributes are
	// unknown only through a5's computed alter_column.
	if c, ok := columns["scoped:t5.c"]; !ok || c.Attributes["nullable"] != nil {
		t.Errorf("scoped:t5.c: %v, want its nullability unknown", c.Attributes)
	}
	found := false
	for _, m := range migrations {
		for _, a := range m.Attributes["assumptions"].([]any) {
			if a.(map[string]any)["id"] == "AL-A3" && strings.Contains(a.(map[string]any)["text"].(string), "enabled") {
				found = true
			}
		}
	}
	if !found {
		t.Errorf("no migration lists AL-A3 with the application call")
	}
}
