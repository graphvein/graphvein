package sqlalchemy

import (
	"slices"

	"github.com/graphvein/graphvein/internal/extract/models"
)

// The catalogue of the SQLAlchemy claim contract for the schema API's
// /api/v0/schema/assumptions (ADR 0055 option 6A): the assumptions
// SA-V1..SA-V7 and the rows of docs/extract/schema-sqlalchemy.md "Claim
// contract", each with the function that holds its claim branch.
// TestSQLAlchemyClaimContract keeps this table and the docs table 1:1.

// columnNameText is SA-V7; a record states it with its own file and line.
const columnNameText = "the call at <file:line>, which Graphvein could not fully read, does not give the column another name"

var assumptions = []models.Assumption{
	{ID: "SA-V1", Title: "Pins", Text: "The SQLAlchemy (and Flask-SQLAlchemy) version the nearest uv.lock, poetry.lock, requirements file or exact pyproject.toml pin names created the tables; 2.0.x and 2.1.x are read with per-major cells, other majors are D, and without a pin the cells that differ by major are unknown."},
	{ID: "SA-V2", Title: "Import succeeds", Text: "The model modules import as the application imports them; failures the source proves are SA-P1."},
	{ID: "SA-V3", Title: "One metadata per base", Text: "Every class mapped from one declarative base registers in that base's metadata; Flask-SQLAlchemy: db.metadata of one SQLAlchemy() instance; __bind_key__ is D."},
	{ID: "SA-V4", Title: "Schema deployed", Text: "The database was made by create_all for the reached classes or by migrations that match them; a migration set of the same repository is compared and reported as overlap, never merged."},
	{ID: "SA-V5", Title: "No runtime type map edits", Text: "type_annotation_map is read only as a literal class attribute of the base; event hooks that resolve types are absent."},
	{ID: "SA-V6", Title: "Dialect", Text: "Facts that differ by dialect are claimed per dialect for sqlite and postgresql only; the dialect is never inferred from the models."},
	{ID: "SA-V7", Title: "Column named after its attribute", Text: columnNameText},
}

// Assumptions returns the contract's assumptions in id order.
func Assumptions() []models.Assumption { return slices.Clone(assumptions) }

// TableAssumptions are the assumptions every SQLAlchemy table states.
func TableAssumptions() []string {
	return []string{"SA-V1", "SA-V2", "SA-V3", "SA-V4", "SA-V5", "SA-V6"}
}

// contractRows is the code side of the claim contract, in the docs
// table's order: row id, the function that holds its branch, and the
// claim as the docs table summarises it.
var contractRows = []models.ContractEntry{
	{ID: "SA-K1", Branch: "classify", Summary: "the group, pins and the reached classes"},
	{ID: "SA-K2", Branch: "typeAnnotationMap", Summary: "annotation types mapped through a literal type_annotation_map"},
	{ID: "SA-K3", Branch: "resolveName", Summary: "db.<Name> as the resolved SQLAlchemy name"},
	{ID: "SA-K4", Branch: "baseOf", Summary: "an audited external mixin or class decorator leaves the mapping unchanged"},
	{ID: "SA-N1", Branch: "scan", Summary: "table name as written"},
	{ID: "SA-N2", Branch: "decide", Summary: "single-table inheritance: the subclass's columns join the mapped base's table"},
	{ID: "SA-N3", Branch: "decide", Summary: "Flask-SQLAlchemy's generated name and __table_cls__"},
	{ID: "SA-M1", Branch: "annotated", Summary: "a column from Mapped[...] with or without mapped_column(...)"},
	{ID: "SA-M2", Branch: "member", Summary: "a column from Column(...) or mapped_column(...) without annotation"},
	{ID: "SA-M3", Branch: "member", Summary: "no column"},
	{ID: "SA-M4", Branch: "scan", Summary: "none; the column set partial"},
	{ID: "SA-M4a", Branch: "method", Summary: "no column"},
	{ID: "SA-M4b", Branch: "mapperArgsRead", Summary: "no table fact"},
	{ID: "SA-M5", Branch: "scan", Summary: "the mixin's columns on each mapped subclass"},
	{ID: "SA-M6", Branch: "scan", Summary: "no member"},
	{ID: "SA-M7", Branch: "columnCallee", Summary: "a column from a functools.partial alias of Column or mapped_column"},
	{ID: "SA-M8", Branch: "readAnnotation", Summary: "the aliased annotation, with the mapped_column of Annotated[...] merged under the class's own call"},
	{ID: "SA-M9", Branch: "helperCall", Summary: "a column from the Column or mapped_column call a one-return module function returns"},
	{ID: "SA-M10", Branch: "unreadPositional", Summary: "the column by name, every fact the unread part may set unknown; a name only assumed is an inferred record (SA-V7)"},
	{ID: "SA-C1", Branch: "annotationType", Summary: "the type the annotation maps to, rendered by T1"},
	{ID: "SA-C2", Branch: "explicitType", Summary: "the explicit type, rendered by T1"},
	{ID: "SA-C2b", Branch: "mutableType", Summary: "the type as_mutable is given, rendered by T1"},
	{ID: "SA-C3", Branch: "record", Summary: "nullability, per dialect for a primary key that is nullable in the metadata"},
	{ID: "SA-C4", Branch: "enumType", Summary: "enum types per dialect"},
	{ID: "SA-C5", Branch: "readColumnCall", Summary: "primary key, index, unique, defaults"},
	{ID: "SA-C6", Branch: "foreignKey", Summary: "a foreign key"},
	{ID: "SA-X1", Branch: "tableArgs", Summary: "constraints, indexes and schema"},
	{ID: "SA-X1b", Branch: "tableOptions", Summary: "no fact; the table stays complete (2.1)"},
	{ID: "SA-X2", Branch: "site", Summary: "none (completeness only)"},
	{ID: "SC-1", Branch: "coreTable", Summary: "a Core table"},
	{ID: "T1", Branch: "renderClass", Summary: "the rendered type per dialect"},
	{ID: "T1b", Branch: "renderT1b", Summary: "the rendered uppercase or postgresql type per dialect"},
	{ID: "SA-L1", Branch: "emit", Summary: "the kit's table and column records"},
	{ID: "SA-L2", Branch: "resolveForeignKeys", Summary: "foreign keys resolved within the group"},
	{ID: "SA-L3", Branch: "compareMigrations", Summary: "overlap with a migration set reported, never merged"},
	{ID: "SA-U1", Branch: "imperative", Summary: "none; a marker"},
	{ID: "SA-P1", Branch: "decide", Summary: "schema_model_import_failure, no table for the class"},
	{ID: "D", Branch: "member", Summary: "nothing; the class or column partial with the reason"},
}

// Contract returns the contract's rows in the docs table's order; every
// row's claims rest on TableAssumptions.
func Contract() []models.ContractEntry {
	out := slices.Clone(contractRows)
	for i := range out {
		out[i].Assumptions = TableAssumptions()
	}
	return out
}

func init() {
	models.Register(models.Catalogue{Tool: Tool, Assumptions: Assumptions(), Rows: Contract()})
}
