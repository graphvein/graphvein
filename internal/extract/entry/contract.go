package entry

// Table is one claim contract table of the entry points: the public file
// and section it lives in and its row ids in table order (a family's
// default row last). Each family declares its own Table in its pass file
// and lists it in Tables; TestEntryTables keeps every table with a Doc 1:1
// with its document (entrytest.SectionRows) and checks that no row id is
// in two tables.
type Table struct {
	// Name is the family ("foundation", "typescript", ...).
	Name string
	// Doc is the table's file from the repository root; "" while the
	// family has no table yet (a stub claims nothing).
	Doc string
	// Section is the heading line the rows are under, e.g.
	// "### Index rows"; the rows of every table under it, up to the next
	// heading of the same or a higher level, are the table's.
	Section string
	Rows    []string
}

// Foundation is the index side of docs/contract/claims/entry-points.md:
// the rows the builders tag (EF-1..EF-11, the tier rows EF-13..EF-18, the command limit EF-20) and
// the default EF-D. The
// manifest targets (EF-12) are internal/extract/packages' and the server
// and web rows are internal/server's and web/'s.
var Foundation = Table{
	Name:    "foundation",
	Doc:     "docs/contract/claims/entry-points.md",
	Section: "### Index rows",
	Rows:    []string{"EF-1", "EF-2", "EF-3", "EF-4", "EF-5", "EF-6", "EF-7", "EF-8", "EF-9", "EF-10", "EF-11", "EF-13", "EF-14", "EF-15", "EF-16", "EF-17", "EF-18", "EF-19", "EF-20", "EF-D"},
}

// Tables lists the foundation table and each family's table.
var Tables = []*Table{&Foundation, &TypeScriptTable, &EffectTable, &PythonTable, &GoTable, &RustTable, &DeclaredTable}

var tagHook func(row string)

// SetTagHook installs (or, with nil, removes) the hook every branch that
// decides an entry point fact, or refuses one, reports its row to. Tests
// only; linking is single-threaded, and tests that set it must not run in
// parallel with other entry point tests.
func SetTagHook(hook func(row string)) { tagHook = hook }

// tag reports that a branch of row ran.
func tag(row string) {
	if tagHook != nil {
		tagHook(row)
	}
}
