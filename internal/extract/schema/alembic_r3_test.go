package schema

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
)

// TestAlembicFormsRevision3 checks the forms of ADR 0111 Revision 3 that
// the oracle does not run: literal SQL whose code may change the schema
// (AL-O11 with AL-O8 and AL-O9), a sequence OWNED BY a column (AL-O8),
// helpers the pass does not follow (AL-C6), loops it does not unroll
// (AL-C5), a name guard on a table with a generated constraint name
// (AL-C4) and the shared Column reader's nullability of a nullable primary
// key.
func TestAlembicFormsRevision3(t *testing.T) {
	nodes, _, _ := alembicLinkRoot(t, filepath.Join("testdata", "alembic-forms", "r3"))
	tables := map[string]contract.Node{}
	columns := map[string]contract.Node{}
	for _, n := range nodes {
		switch n.Kind {
		case "table":
			tables[n.QualifiedName] = n
		case "column":
			columns[n.QualifiedName] = n
		}
	}
	type want struct {
		state string
		rows  []string
		text  string
	}
	for name, w := range map[string]want{
		"codeddl_t":       {"partial", []string{"AL-O8"}, "a data statement (SELECT) may run a function or trigger"},
		"trigger_t":       {"partial", []string{"AL-O9"}, "op.bulk_insert may run a function or trigger"},
		"owned_t":         {"partial", []string{"AL-O8"}, "literal SQL (op.execute)"},
		"rundefault_t":    {"partial", []string{"AL-O3"}, "may run function rundefault_next"},
		"helperdefault_t": {"partial", []string{"AL-C6"}, "a parameter with a default"},
		"helpertwo_t":     {"partial", []string{"AL-C6"}, "it calls _add"},
		"loop_break":      {"partial", []string{"AL-C1"}, "with break or continue"},
		"loop_list":       {"partial", []string{"AL-C1"}, "not a tuple constant"},
		"seam_t":          {"partial", []string{"AL-C1"}, "\"uq_seam_code\" not in seam_uniques"},
		"seam_pk":         {"complete", nil, ""},
	} {
		n, ok := tables[name]
		if !ok {
			t.Errorf("table %s not emitted", name)
			continue
		}
		var rows, texts []string
		if list, ok := n.Attributes["reasons"].([]any); ok {
			for _, r := range list {
				m := r.(map[string]any)
				rows = append(rows, m["row"].(string))
				texts = append(texts, m["reason"].(string))
			}
		}
		slices.Sort(rows)
		rows = slices.Compact(rows)
		if n.Attributes["state"] != w.state || !slices.Equal(rows, w.rows) || !strings.Contains(strings.Join(texts, "\n"), w.text) {
			t.Errorf("%s: state %v rows %v reasons %q, want %s %v containing %q", name, n.Attributes["state"], rows, texts, w.state, w.rows, w.text)
		}
	}
	// The shared Column reader: a primary key written nullable=True is not
	// null on Postgres and nullable on SQLite, so its nullability is unknown.
	if c, ok := columns["seam_pk.id"]; !ok || c.Attributes["nullable"] != nil {
		t.Errorf("seam_pk.id: nullable %v, want unknown (the shared reader's per-dialect rule)", c.Attributes["nullable"])
	}
	if _, ok := columns["seam_t.guarded"]; ok {
		t.Errorf("seam_t.guarded was claimed from an undecided unique-constraint name guard")
	}
}

// TestAlembicNoEffectAudit keeps the AL-O11 audit 1:1 between the page and
// alembicNoEffectForms, and checks each form on an example statement the
// SQL front end recognises, and the forms next to it that stay AL-O8.
func TestAlembicNoEffectAudit(t *testing.T) {
	page := alembicDocTable(t, "Literal SQL audit")
	for _, f := range alembicNoEffectForms {
		cells, ok := page[f.Form]
		if !ok {
			t.Errorf("audited form %s is not on the page", f.Form)
			continue
		}
		if cells[1] != f.Production || cells[2] != f.Changes {
			t.Errorf("audited form %s: page %v, Go %+v", f.Form, cells[1:], f)
		}
	}
	if len(page) != len(alembicNoEffectForms) {
		t.Errorf("page lists %d forms, Go %d", len(page), len(alembicNoEffectForms))
	}
	examples := map[string]string{
		"CREATE SEQUENCE":                          "CREATE SEQUENCE s START 10",
		"CREATE [OR REPLACE] FUNCTION":             "CREATE OR REPLACE FUNCTION f() RETURNS int LANGUAGE sql AS $$ SELECT 1 $$",
		"CREATE [OR REPLACE] PROCEDURE":            "CREATE PROCEDURE p() LANGUAGE sql AS $$ SELECT 1 $$",
		"CREATE [OR REPLACE] [CONSTRAINT] TRIGGER": "CREATE TRIGGER tr BEFORE INSERT ON t FOR EACH ROW EXECUTE FUNCTION f()",
		"ALTER TABLE SET (...)":                    "ALTER TABLE t SET (fillfactor = 70, toast.autovacuum_enabled = false)",
		"ALTER TABLE RESET (...)":                  "ALTER TABLE ONLY t RESET (fillfactor), SET (autovacuum_enabled = true)",
		"COMMENT ON":                               "COMMENT ON COLUMN t.c IS 'x'",
		"GRANT":                                    "GRANT SELECT, INSERT ON t TO app",
		"REVOKE":                                   "REVOKE ALL ON t FROM app",
	}
	refused := []string{
		"CREATE SEQUENCE s OWNED BY t.c",
		"CREATE SEQUENCE t",
		"ALTER TABLE t SET DEFAULT 1",
		"ALTER TABLE t ALTER COLUMN c SET DEFAULT 1",
		"ALTER TABLE t SET SCHEMA other",
		"ALTER TABLE t SET (fillfactor = 70) RETURNING",
		"ALTER TABLE other_t SET (fillfactor = 70)",
		"ALTER TABLE t RESET (fillfactor = 1)",
		"COMMENT garbage",
		"GRANT garbage",
		"CREATE STATISTICS s ON a, b FROM t",
		"CREATE TRIGGER garbage here",
	}
	run := func() *alembicRun {
		r := newAlembicRun(&alembicSet{rows: map[string]int{}}, &migrationSet{})
		r.tables = []*table{{q: qname{name: "t"}}}
		r.m, r.rev = &migration{file: "v.py"}, &alembicRevision{}
		return r
	}
	for _, f := range alembicNoEffectForms {
		sql := examples[f.Form]
		sts, failure := lexStatements([]byte(sql))
		if failure != nil || len(sts) != 1 || !run().noEffectDDL(sts[0], []byte(sql)) {
			t.Errorf("%s: the example %q is not read", f.Form, sql)
		}
	}
	for _, sql := range refused {
		sts, failure := lexStatements([]byte(sql))
		if failure == nil && len(sts) == 1 && run().noEffectDDL(sts[0], []byte(sql)) {
			t.Errorf("%q is read as AL-O11, want AL-O8", sql)
		}
	}
	// A routine whose body runs DDL makes data statements code-running.
	r := run()
	body := "CREATE FUNCTION g() RETURNS void LANGUAGE plpgsql AS $$ BEGIN EXECUTE 'DROP TABLE t'; END; $$"
	sts, _ := lexStatements([]byte(body))
	if !r.noEffectDDL(sts[0], []byte(body)) || !r.definesCode {
		t.Errorf("a function whose body runs DDL: definesCode %v", r.definesCode)
	}
	r = run()
	body = "CREATE FUNCTION h() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN NEW.c := 1; RETURN NEW; END; $$"
	trig := "CREATE TRIGGER tr BEFORE INSERT ON t FOR EACH ROW EXECUTE FUNCTION h()"
	for _, sql := range []string{body, trig} {
		sts, _ := lexStatements([]byte(sql))
		r.noEffectDDL(sts[0], []byte(sql))
	}
	if r.definesCode {
		t.Errorf("a trigger on a function whose body runs no DDL made data statements code-running")
	}
}
