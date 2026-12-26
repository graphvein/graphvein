package schema

import (
	"fmt"
	"slices"

	"github.com/graphvein/graphvein/internal/extract/entry"
)

// alembicRows is the claim contract of docs/extract/schema-alembic.md:
// every row id with its status in this release slice ("implemented" or
// "pending"; every row is implemented since unit ALB; rows AL-K4, AL-K5,
// AL-C2, AL-C3 and AL-U2 since unit ALC; AL-O11, AL-C4, AL-C5 and AL-C6
// since unit ALD; AL-C7 since unit ALE). TestAlembicContract keeps it 1:1
// with the page.
var alembicRows = map[string]string{
	"AG":     "implemented",
	"AL-K1":  "implemented",
	"AL-K2":  "implemented",
	"AL-K3":  "implemented",
	"AL-K4":  "implemented",
	"AL-K5":  "implemented",
	"AL-O1":  "implemented",
	"AL-O2":  "implemented",
	"AL-O3":  "implemented",
	"AL-O4":  "implemented",
	"AL-O5":  "implemented",
	"AL-O6":  "implemented",
	"AL-O7":  "implemented",
	"AL-O8":  "implemented",
	"AL-O9":  "implemented",
	"AL-O10": "implemented",
	"AL-O11": "implemented",
	"AL-C1":  "implemented",
	"AL-C2":  "implemented",
	"AL-C3":  "implemented",
	"AL-C4":  "implemented",
	"AL-C5":  "implemented",
	"AL-C6":  "implemented",
	"AL-C7":  "implemented",
	"AL-P1":  "implemented",
	"AL-U1":  "implemented",
	"AL-U2":  "implemented",
	"AL-D":   "implemented",
}

// alembicAudit is the operations audit: every public method of Alembic's
// Operations (O) and BatchOperations (B) at 1.18.5, 1.19.2 and 1.20.1 (the
// same names and parameters in the three releases), with the contract row
// it maps to. A name outside the list on op is a registered plug-in
// (AL-U1).
var alembicAudit = map[string]struct{ On, Row string }{
	"add_column":                {"O, B", "AL-O3"},
	"alter_column":              {"O, B", "AL-O4"},
	"batch_alter_table":         {"O, B", "AL-O10"},
	"bulk_insert":               {"O", "AL-O9"},
	"context":                   {"O, B", "AL-U1"},
	"create_check_constraint":   {"O, B", "AL-O6"},
	"create_exclude_constraint": {"O, B", "AL-D"},
	"create_foreign_key":        {"O, B", "AL-O6"},
	"create_index":              {"O, B", "AL-O5"},
	"create_module_class_proxy": {"O, B", "AL-U1"},
	"create_primary_key":        {"O, B", "AL-O6"},
	"create_table":              {"O", "AL-O1"},
	"create_table_comment":      {"O, B", "AL-D"},
	"create_unique_constraint":  {"O, B", "AL-O6"},
	"drop_column":               {"O, B", "AL-O3"},
	"drop_constraint":           {"O, B", "AL-O7"},
	"drop_index":                {"O, B", "AL-O5"},
	"drop_table":                {"O", "AL-O2"},
	"drop_table_comment":        {"O, B", "AL-D"},
	"execute":                   {"O, B", "AL-O8"},
	"f":                         {"O, B", "AL-O5"},
	"get_bind":                  {"O, B", "AL-C1"},
	"get_context":               {"O, B", "AL-O9"},
	"implementation_for":        {"O, B", "AL-U1"},
	"inline_literal":            {"O, B", "AL-O9"},
	"invoke":                    {"O, B", "AL-U1"},
	"register_operation":        {"O, B", "AL-U1"},
	"rename_table":              {"O", "AL-O2"},
	"run_async":                 {"O, B", "AL-U1"},
}

// alembicCatalogueRows are the contract rows as the schema API's catalogue
// serves them, with the assumptions of the page's column
// (TestAlembicCatalogue keeps ids and assumptions 1:1 with it).
var alembicCatalogueRows = []ContractEntry{
	{ID: "AG", Branch: "the revision payload of a file with an alembic import", Summary: "revision bindings, upgrade() and the module's functions, as syntax", Assumptions: []string{}},
	{ID: "AL-K1", Branch: "a script directory an alembic.ini names, and its revision files", Summary: "the revisions and their order; a table two parallel revisions touch is partial", Assumptions: []string{"AL-V1", "AL-V5"}},
	{ID: "AL-K2", Branch: "the module-level def upgrade()", Summary: "its operations, in statement order", Assumptions: []string{"AL-V2", "AL-V4"}},
	{ID: "AL-K3", Branch: "version_table= in env.py", Summary: "the bookkeeping table is no table of the set", Assumptions: []string{"AL-V4"}},
	{ID: "AL-K4", Branch: "a module constant bound once to a literal", Summary: "the name is read as that literal", Assumptions: []string{}},
	{ID: "AL-K5", Branch: "a base schema made outside the revisions", Summary: "none: the set is partial", Assumptions: []string{}},
	{ID: "AL-O1", Branch: "op.create_table", Summary: "the table with its columns, keys and foreign keys", Assumptions: []string{"AL-V3"}},
	{ID: "AL-O2", Branch: "op.drop_table, op.rename_table", Summary: "the drop or the rename", Assumptions: []string{}},
	{ID: "AL-O3", Branch: "op.add_column, op.drop_column", Summary: "the column added or dropped with its keys and indexes", Assumptions: []string{}},
	{ID: "AL-O4", Branch: "op.alter_column", Summary: "the written nullability, type and name", Assumptions: []string{}},
	{ID: "AL-O5", Branch: "op.create_index, op.drop_index", Summary: "the index, with its name where no naming convention may rewrite it", Assumptions: []string{}},
	{ID: "AL-O6", Branch: "op.create_unique_constraint, create_foreign_key, create_check_constraint, create_primary_key", Summary: "the key", Assumptions: []string{}},
	{ID: "AL-O7", Branch: "op.drop_constraint", Summary: "the drop of a key the set holds", Assumptions: []string{"AL-V3"}},
	{ID: "AL-O8", Branch: "op.execute of literal SQL", Summary: "data statements change no schema; other SQL makes what it may change partial", Assumptions: []string{"AL-V3"}},
	{ID: "AL-O9", Branch: "op.bulk_insert, op.get_context and other reads", Summary: "no schema fact", Assumptions: []string{}},
	{ID: "AL-O10", Branch: "op.batch_alter_table", Summary: "its operations, where SQLite's table copy and an ALTER agree", Assumptions: []string{}},
	{ID: "AL-O11", Branch: "literal SQL without effect on the listed records", Summary: "no record changes", Assumptions: []string{"AL-V3"}},
	{ID: "AL-C1", Branch: "an if on the tables an inspector lists", Summary: "the branch the earlier revisions imply", Assumptions: []string{"AL-A1"}},
	{ID: "AL-C2", Branch: "an if on a helper that wraps an inspector read", Summary: "the branch the earlier revisions imply", Assumptions: []string{"AL-A1"}},
	{ID: "AL-C3", Branch: "try statements", Summary: "the body, run to its end", Assumptions: []string{"AL-A2", "AL-V2"}},
	{ID: "AL-C4", Branch: "an if on the columns, keys or indexes an inspector lists", Summary: "the branch the earlier revisions imply", Assumptions: []string{"AL-A1"}},
	{ID: "AL-C5", Branch: "a for loop over a literal sequence", Summary: "its body, once per element", Assumptions: []string{}},
	{ID: "AL-C6", Branch: "a call of a function of the revision module", Summary: "its body, with the arguments bound", Assumptions: []string{}},
	{ID: "AL-C7", Branch: "a statement that is not read", Summary: "the tables its forms may change are partial", Assumptions: []string{"AL-A3"}},
	{ID: "AL-P1", Branch: "an operation that provably fails", Summary: "the set is partial from there", Assumptions: []string{"AL-V2"}},
	{ID: "AL-U1", Branch: "op.invoke and other plug-in calls", Summary: "none: the set is partial", Assumptions: []string{}},
	{ID: "AL-U2", Branch: "alembic_utils entity operations", Summary: "no table, column, key or index changes", Assumptions: []string{}},
	{ID: "AL-D", Branch: "any other form", Summary: "nothing: the set is partial from there", Assumptions: []string{}},
}

// AlembicContract returns the rows of the Alembic contract, for the
// catalogue.
func AlembicContract() []ContractEntry { return slices.Clone(alembicCatalogueRows) }

// alembicAssumptionTitles are the titles of the page, in id order.
var alembicAssumptionTitles = []struct{ id, title string }{
	{"AL-A1", "Schema guards"}, {"AL-A2", "Try blocks"}, {"AL-A3", "Application conditions"},
	{"AL-V1", "Pins"}, {"AL-V2", "Upgrade path"}, {"AL-V3", "Dialect"}, {"AL-V4", "Environment script"}, {"AL-V5", "Working directory"}, {"AL-V6", "Online"},
}

// AlembicAssumptions returns the assumptions of the Alembic contract with
// their approved texts (the places a set's own text names left general) and,
// for the inferred tier, how many claims they were checked on.
func AlembicAssumptions() []Assumption {
	var out []Assumption
	for _, a := range alembicAssumptionTitles {
		text := alembicAssumptionText[a.id]
		switch a.id {
		case "AL-V5":
			text = fmt.Sprintf(text, "the alembic.ini", "it writes", "the folder shown")
		case "AL-A2":
			text = fmt.Sprintf(text, "the file:line shown with the set")
		case "AL-A3":
			text = fmt.Sprintf(text, "the file:line shown with the set")
		}
		if inferredTier[a.id] {
			_, band, n := alembicBand([]string{a.id})
			text += " (inferred; " + entry.EvidenceLabel(band, n) + ")"
		}
		out = append(out, Assumption{ID: a.id, Title: a.title, Text: text})
	}
	return out
}
