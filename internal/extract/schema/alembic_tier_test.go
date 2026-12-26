package schema

import (
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// TestAlembicOperationTouches holds what every audited operation touches
// (row AL-K1), as an op call and as a batch method: a method added to the
// audit without an entry here fails.
func TestAlembicOperationTouches(t *testing.T) {
	str := func(s string) facts.PythonModelExpr {
		return facts.PythonModelExpr{Kind: "literal", LitKind: "str", Literal: s}
	}
	list := func(names ...string) facts.PythonModelExpr {
		e := facts.PythonModelExpr{Kind: "list"}
		for _, n := range names {
			e.Args = append(e.Args, str(n))
		}
		return e
	}
	call := func(name string, args ...facts.PythonModelExpr) facts.PythonModelExpr {
		return facts.PythonModelExpr{Kind: "call", Name: name, Args: args}
	}
	column := call("sa.Column", str("c"), call("sa.Integer"), call("sa.ForeignKey", str("far.id")))
	rename := []facts.PythonModelKeyword{{Name: "new_column_name", Value: str("d")}}
	unique := call("sa.UniqueConstraint", str("c"))
	unique.Keywords = []facts.PythonModelKeyword{{Name: "name", Value: str("uq")}}
	reads := "nothing"
	for method, want := range map[string]struct {
		// args are those of the op form; a batch method has them without the
		// table argument at position at.
		args  []facts.PythonModelExpr
		kw    []facts.PythonModelKeyword
		at    int
		touch string
	}{
		"create_table":              {[]facts.PythonModelExpr{str("t"), column, unique}, nil, -1, "tables t; whole t; refs far; index uq:t"},
		"drop_table":                {[]facts.PythonModelExpr{str("t")}, nil, -1, "tables t; whole t"},
		"rename_table":              {[]facts.PythonModelExpr{str("t"), str("u")}, nil, -1, "tables t u; whole t u; renames t>u"},
		"add_column":                {[]facts.PythonModelExpr{str("t"), column}, nil, 0, "tables t; cols t.c; refs far"},
		"drop_column":               {[]facts.PythonModelExpr{str("t"), str("c")}, nil, 0, "tables t; cols t.c"},
		"alter_column":              {[]facts.PythonModelExpr{str("t"), str("c")}, rename, 0, "tables t; cols t.c t.d"},
		"create_index":              {[]facts.PythonModelExpr{str("ix"), str("t"), list("c")}, nil, 1, "tables t; uses t.c; index ix:t"},
		"drop_index":                {[]facts.PythonModelExpr{str("ix")}, []facts.PythonModelKeyword{{Name: "table_name", Value: str("t")}}, -1, "tables t; index ix:t"},
		"create_unique_constraint":  {[]facts.PythonModelExpr{str("uq"), str("t"), list("c")}, nil, 1, "tables t; uses t.c; index uq:t"},
		"create_primary_key":        {[]facts.PythonModelExpr{str("pk"), str("t"), list("c")}, nil, 1, "tables t; uses t.c; index pk:t"},
		"create_foreign_key":        {[]facts.PythonModelExpr{str("fk"), str("t"), str("far"), list("c"), list("id")}, nil, 1, "tables t; uses t.c; refs far"},
		"create_check_constraint":   {[]facts.PythonModelExpr{str("ck"), str("t"), str("c > 0")}, nil, 1, "tables t"},
		"drop_constraint":           {[]facts.PythonModelExpr{str("uq"), str("t")}, nil, 1, "tables t; index uq:t"},
		"bulk_insert":               {touch: reads},
		"execute":                   {touch: reads},
		"f":                         {touch: reads},
		"get_bind":                  {touch: reads},
		"get_context":               {touch: reads},
		"inline_literal":            {touch: reads},
		"batch_alter_table":         {touch: "block"},
		"context":                   {touch: "unread"},
		"create_exclude_constraint": {touch: "unread"},
		"create_module_class_proxy": {touch: "unread"},
		"create_table_comment":      {touch: "unread"},
		"drop_table_comment":        {touch: "unread"},
		"implementation_for":        {touch: "unread"},
		"invoke":                    {touch: "unread"},
		"register_operation":        {touch: "unread"},
		"run_async":                 {touch: "unread"},
	} {
		if _, ok := alembicAudit[method]; !ok {
			t.Errorf("%s is not in the audit", method)
		}
		r := newAlembicRun(&alembicSet{rows: map[string]int{}}, &migrationSet{})
		imported := func(module, name string) facts.PythonBinding {
			return facts.PythonBinding{Count: 1, Stable: true, Imported: name, Import: &facts.Import{Module: module, From: module != name}}
		}
		r.names = map[string]facts.PythonBinding{"op": imported("alembic", "op"), "sa": imported("sqlalchemy", "sqlalchemy")}
		forms := map[string]facts.PythonModelExpr{"op." + method: {Kind: "call", Name: "op." + method, Args: want.args, Keywords: want.kw}}
		if strings.Contains(alembicAudit[method].On, "B") && want.at >= 0 && want.args != nil {
			forms["batch."+method] = facts.PythonModelExpr{Kind: "call", Name: "batch." + method, Args: slices.Delete(slices.Clone(want.args), want.at, want.at+1), Keywords: want.kw}
		}
		for form, c := range forms {
			named := ""
			if strings.HasPrefix(form, "batch.") {
				named = "t"
			}
			got := describeTouches(r.operationTouches(method, c, named))
			sc := r.walkScope("", false, func(w *scopeWalker) {
				if named != "" {
					w.aliases["batch"] = named
				}
				w.expr(c)
			})
			switch want.touch {
			case "unread":
				if !sc.all {
					t.Errorf("%s: the scope %+v is not every table", form, sc)
				}
			case "block", reads:
				if got != "" {
					t.Errorf("%s touches %q, want nothing", form, got)
				}
			default:
				if got != want.touch || describeTouches(sc.touches) != want.touch {
					t.Errorf("%s touches %q (in a scope %q), want %q", form, got, describeTouches(sc.touches), want.touch)
				}
			}
		}
	}
	if len(alembicAudit) != 29 {
		t.Errorf("the audit has %d methods, this test 29", len(alembicAudit))
	}
}

func describeTouches(x alembicTouches) string {
	var out []string
	add := func(what string, names []string) {
		if len(names) > 0 {
			slices.Sort(names)
			out = append(out, what+" "+strings.Join(names, " "))
		}
	}
	pairs := func(m map[string]map[string]bool, sep string) []string {
		var names []string
		for a, set := range m {
			for b := range set {
				names = append(names, a+sep+b)
			}
		}
		return names
	}
	add("tables", slices.Collect(maps.Keys(x.tables)))
	add("whole", slices.Collect(maps.Keys(x.whole)))
	add("cols", pairs(x.cols, "."))
	add("uses", pairs(x.uses, "."))
	add("refs", slices.Collect(maps.Keys(x.refs)))
	add("index", pairs(x.index, ":"))
	for _, r := range x.renames {
		out = append(out, "renames "+r[0]+">"+r[1])
	}
	return strings.Join(out, "; ")
}

// TestAlembicBand gives a record the band of its assumption set:
// AL-A3 is checked, AL-A1, AL-A2 and every combination are not.
func TestAlembicBand(t *testing.T) {
	for _, tc := range []struct {
		ids        string
		confidence float64
		label      string
	}{
		{"AL-A1", 0.3, "checked on 2 claims"}, {"AL-A3", 0.9, "checked on 93 claims"},
		{"AL-A2", 0.3, "not yet checked on real code"}, {"AL-A1 AL-A3", 0.3, "checked on 2 claims"}, {"AL-A1 AL-A2", 0.3, "not yet checked on real code"},
	} {
		c, band, n := alembicBand(strings.Fields(tc.ids))
		if c != tc.confidence || entry.EvidenceLabel(band, n) != tc.label {
			t.Errorf("%s: %v %q, want %v %q", tc.ids, c, entry.EvidenceLabel(band, n), tc.confidence, tc.label)
		}
	}
}

// TestAlembicMergeKeepsTier merges a set's emitter into the shared one: an
// edge keeps its provenance, and the weaker of two of one key stays.
func TestAlembicMergeKeepsTier(t *testing.T) {
	set, out := newEmitter(), newEmitter()
	set.edge("contains", "a", "b", contract.Evidence{File: "x"})
	set.edges["contains\x00a\x00b"].Provenance, set.edges["contains\x00a\x00b"].Confidence = "inferred", 0.3
	set.edge("contains", "a", "c")
	out.edge("contains", "a", "b")
	out.merge(set)
	got := ""
	for _, k := range out.order {
		ed := out.edges[k]
		got += fmt.Sprintf("%s %s %v; ", ed.Target, ed.Provenance, ed.Confidence)
	}
	if got != "b inferred 0.3; c fact 1; " {
		t.Errorf("merged edges: %s", got)
	}
}

// TestAlembicCatalogue keeps the served rows and assumptions 1:1 with the
// page.
func TestAlembicCatalogue(t *testing.T) {
	rows := alembicDocTable(t, "Claim contract")
	seen := map[string]bool{}
	for _, r := range AlembicContract() {
		seen[r.ID] = true
		cells, ok := rows[r.ID]
		if !ok {
			t.Errorf("row %s is not on the page", r.ID)
			continue
		}
		var ids []string
		for _, id := range strings.FieldsFunc(cells[len(cells)-2], func(c rune) bool { return c == ',' || c == ';' || c == ' ' }) {
			if id != "-" {
				ids = append(ids, id)
			}
		}
		slices.Sort(ids)
		if !slices.Equal(ids, r.Assumptions) {
			t.Errorf("%s rests on %v, the page says %v", r.ID, r.Assumptions, ids)
		}
	}
	for id := range rows {
		if !seen[id] {
			t.Errorf("row %s is not in the catalogue", id)
		}
	}
	if n := len(AlembicAssumptions()); n != len(alembicAssumptionText) {
		t.Errorf("%d assumptions served, %d written", n, len(alembicAssumptionText))
	}
	for _, a := range AlembicAssumptions() {
		if strings.Contains(a.Text, "%") || a.Text == "" {
			t.Errorf("%s: text %q", a.ID, a.Text)
		}
	}
}

// TestAlembicPartsMarked marks the single facts an operation under a guard
// changes on a table it did not create.
func TestAlembicPartsMarked(t *testing.T) {
	in := alembicLinkInput(t, filepath.Join("..", "..", "..", "testdata", "fixtures", "alembic-tiers"))
	for _, set := range alembicDiscover(in.Sources, in.Python, nil, nil) {
		if set.ini != "guards/alembic.ini" {
			continue
		}
		var diags []contract.Diagnostic
		run := alembicPrepare(set, in, &diags)
		run.run()
		var got []string
		for rec, parts := range run.inferredParts {
			name := ""
			switch x := rec.(type) {
			case *table:
				name = x.q.name
			case *column:
				name = "column " + x.name
			}
			for fact, ids := range parts {
				got = append(got, name+" "+fact+" "+strings.Join(slices.Sorted(maps.Keys(ids)), ","))
			}
		}
		slices.Sort(got)
		want := []string{"column k nullable AL-A1", "column k unique AL-A1", "column ref references AL-A1", "p columns AL-A1", "q indexes AL-A1", "t unique_keys AL-A1"}
		if !slices.Equal(got, want) {
			t.Errorf("marked %q, want %q", got, want)
		}
		return
	}
	t.Error("no set guards")
}
