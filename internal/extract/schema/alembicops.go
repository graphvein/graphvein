package schema

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/models"
	"github.com/graphvein/graphvein/internal/extract/models/sqlalchemy"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/python"
)

// This file is the Alembic operation front end (T101 unit ALB, ADR 0111,
// rows AL-K2 to AL-D of docs/extract/schema-alembic.md). It applies the
// reduced upgrade() bodies of an ordered set, revision by revision, to the
// shared schema records (table, column, index, key and foreignKey of
// state.go) and hands them to the shared emitter. The dialect of every
// corpus set is unknown (assumption AL-V3: the URL is set at run time), so
// only dialect-independent facts are claimed: table and column names, keys
// and indexes with their written names, written types as text and
// nullability as written. Generated names, rendered defaults and type
// mapping stay unknown.
//
// A migration that a dialect refuses (an inline foreign key to a later table
// on Postgres, F9; ALTER of constraints outside a batch on SQLite, F11) is
// reported, and the facts are those of the dialects on which it succeeds:
// under AL-V2 every revision ran, so the database is not one that refuses
// it.

// Assumption texts, approved by the developer on 2026-12-20 unless a comment
// says otherwise (AL-V2's last clause is Revision 5's, approved
// 2026-12-22). They are shown with the records (the migration record's
// assumptions list).
var alembicAssumptionText = map[string]string{
	"AL-V1": "the Alembic version the project locks is 1.18.x, 1.19.x or 1.20.x",
	"AL-V2": "the database is at the set's heads after running every revision in Alembic's order from an empty database, and nothing outside the revisions (such as an extension's functions or event triggers) changes the schema",
	"AL-V3": "the dialect is unknown (the URL is set at run time); only dialect-independent facts are claimed",
	"AL-V4": "env.py is read only for the literal options of context.configure and does not change what the upgrade() bodies do",
	"AL-V5": "Alembic runs from the directory that holds %s, so the relative script_location %s names %s",
	"AL-V6": "migrations run online, not as an offline SQL script",
	// AL-A2 (row AL-C3), approved by the developer 2026-12-20.
	"AL-A2": "the statements in the try block at %s ran without error",
	"AL-A1": "the database holds the schema the earlier revisions of this set leave when this revision runs, so a guard that checks it takes the branch that schema implies",
	// AL-A3 (row AL-C7): approved 2026-12-21.
	"AL-A3": "the application functions that the conditions at %s call run no SQL and change no session setting",
}

// alembicRun is the front end's state for one set.
type alembicRun struct {
	set *alembicSet
	ms  *migrationSet
	// tables are the held tables, in creation order.
	tables []*table
	rev    *alembicRevision
	m      *migration
	names  map[string]facts.PythonBinding
	at     byteSpan
	// row is the contract row of the operation being applied.
	row string
	// setReasons make every table of the set partial (a computed name, an
	// unread form): "the set partial from here".
	setReasons []reason
	// uncertain are table names an unread block may have created.
	uncertain map[string]bool
	// listOpen are reasons the set may hold tables the pass does not list.
	listOpen []string
	// inferred holds the assumptions of the inferred tier while the
	// operations of a branch they decided run (AL-A1; AL-A2 for a try body
	// whose handlers only log); inferredRecords marks the records they created or
	// changed with those assumptions.
	inferred        []string
	inferredRecords map[any]map[string]bool
	// inferredParts are the single facts of records that rest on
	// assumptions (alembictier.go), alteredUnder the assumptions of the
	// alterations every operation of which does.
	inferredParts map[any]map[string]map[string]bool
	alteredUnder  map[*alteration]map[string]bool
	// touched records which parallel revisions touched a table name
	// (AL-K1), no-ops and guard reads included; colTouched those that
	// changed a column's attributes.
	touched    map[string][]*alembicRevision
	colTouched map[*column][]*alembicRevision
	orderedMem map[[2]*alembicRevision]bool
	// classes link the names of one table (AL-K1): a name's parent in its
	// class, "" for the root; nil when no revision is parallel.
	classes map[string]string
	// sourcesInput is the pass's input (the convention reader's).
	sourcesInput Input
	// conventions are the naming conventions of env.py's target_metadata
	// (alembicnaming.go).
	conventions alembicConventions
	// written are the names written for constraints and indexes whose
	// database name is unknown.
	written map[any]string
	// positionsUnknown are the tables whose column order depends on the
	// dialect or on the order of parallel revisions.
	positionsUnknown map[*table]bool
	// fkUnknown are the foreign keys whose target column may not be the
	// one written, with the reason.
	fkUnknown map[*foreignKey]string
	// mayBeGone are the held tables a statement the pass did not apply may
	// have dropped or renamed.
	mayBeGone map[*table]bool
	// batch is the batch block of the operation being applied.
	batch *alembicBatch
	// globalsOpen is set, for the rest of the revision, once a call the
	// pass does not read ran: it may have rebound a module name (AL-K4).
	globalsOpen bool
	// body and params are the statements and parameter names of the
	// function being read.
	body   []facts.PythonAlembicStmt
	params []string
	// failed is set at a provable failure (AL-P1): the later revisions are
	// not applied.
	failed bool
	// online is set once an `if not op.get_context().as_sql` branch was
	// read under AL-V6.
	online bool
	// assumes counts the assumptions the set's facts rest on.
	assumes map[string]bool
	// counts are per revision: operations read, inferred, unread.
	counts map[*alembicRevision]*alembicCounts
	// local are the upgrade body's local bindings the guards read.
	local map[string]alembicLocal
	// pending are the foreign keys of the current revision (F9).
	pending []alembicPending
	// versionTables are the literal version_table names of env.py (AL-K3).
	versionTables       []string
	versionTableUnknown bool
	// batches are the open batch blocks by as-name.
	batches map[string]alembicBatch
	// extra are the column facts the shared record has no field for.
	extra map[*column]*alembicColumnInfo
	// python are the cached Python facts (helper modules included) and
	// columns is the shared SQLAlchemy Column reader (ADR 0110), made on
	// first use.
	columns *sqlalchemy.ColumnReader
	// modules the resolver of the names a revision calls (AL-C2).
	python  map[string]*facts.PythonFacts
	modules *python.ModuleResolver
	// shadowed are the names the current upgrade() body assigns (AL-K4).
	shadowed map[string]bool
	// stopped is set when upgrade() ends (a return the reading reaches, or a
	// block that may end it); restAssumes are the assumptions the rest of
	// the body rests on (a decided guard whose other branch ends upgrade()).
	stopped     bool
	restAssumes []string
	// tryAt are the file:line places of the try blocks read under AL-A2.
	tryAt []string
	// outside is set once AL-K5 found the set's base outside its
	// revisions; targetMetadata is the text of env.py's target_metadata=.
	outside        bool
	targetMetadata string
	// utilsPin caches whether the set's lock pins alembic_utils 0.8.x
	// (AL-U2).
	utilsPin *bool
	// views are the names of relations other than tables the set created:
	// views and materialized views of alembic_utils entities (AL-U2),
	// sequences of literal SQL (AL-O11).
	views map[string]bool
	// definesCode is set once the set defined a function or trigger
	// (AL-O11, AL-U2); functions are the defined function names, lower case.
	definesCode bool
	// extensions are those the set created with literal SQL (AL-O8).
	extensions []string
	functions  map[string]bool
	// colsOpen are the tables with a reason that may have changed their
	// column list (partial; partialKeys leaves it alone): a column guard
	// on them is not decided (AL-C2, AL-C4).
	colsOpen map[*table]bool
	// keysOpen are the tables with a reason that may have changed their
	// unique constraints or indexes (partial and partialKeys).
	keysOpen map[*table]bool
	// bound are the names a for loop (AL-C5) or a helper call (AL-C6)
	// binds to literal values while its body is read; helperDepth counts
	// the helper calls being read (one level), fnName is the function
	// whose body is read ("" for upgrade()) and checking the helper body
	// being checked.
	bound       map[string]facts.PythonModelExpr
	helperDepth int
	fnName      string
	checking    []facts.PythonAlembicStmt
	// pathUnknown is set once a session statement may have changed where
	// unqualified names land (AL-O8, Revision 4): the later operations of
	// the set are not applied.
	pathUnknown bool
	// evaluating are the module constants whose f-string is being
	// evaluated (AL-K4).
	evaluating map[string]bool
	// appCalls are the file:line (callee) places of the application calls
	// in conditions read under AL-A3; every record of the set rests on it.
	appCalls []string
	// line is the first line of the statement being read.
	line int
	// indexMentions are the tables each index name may be on; anonIndex
	// the tables with an index whose name the pass does not know (AL-C7).
	indexMentions map[string][]*table
	anonIndex     map[*table]bool
	// rest are the statements after the one being read, per enclosing
	// list with its batch block: a block that may end upgrade() makes
	// what they may change partial (AL-C7).
	rest []alembicRest
	// afterRevision, when set, sees the held tables after each revision
	// (the oracle comparison).
	afterRevision func(r *alembicRevision, tables []*table, setPartial bool)
}

type alembicRest struct {
	list  []facts.PythonAlembicStmt
	batch string
	// ends are the names whose values are unknown there (a loop's target
	// and what its body binds).
	ends []string
}

type alembicCounts struct {
	operations, inferred, unread int
}

// alembicLocal is a name bound in an upgrade() body that a guard may read:
// the bind (op.get_bind()), an inspector of it, or the table names an
// inspector returned (with the state's answer at that point).
type alembicLocal struct {
	kind string // bind, inspector, tables, entity, context, sql, enum, logger
	// text is the literal SQL of a sql local (sa.text("<literal>")).
	text string
	// entity is an alembic_utils entity constructor bound to the name
	// (AL-U2).
	entity *alembicEntity
	// tables is the snapshot of held table names; certain is false when the
	// state could not tell (an unread block, a partial set).
	tables  map[string]bool
	certain bool
	// uncertain are the names an unread block may have created by then.
	uncertain map[string]bool
	// created is the snapshot generation of an inspector (has_table answers
	// are cached per inspector).
	created int
	// snap is an inspector's view of each held table's catalog when it was
	// made (reflection): a later read of a table whose catalog changed
	// since may come from the inspector's cache, so it is not decided.
	snap map[string]string
	// names are the column, unique-constraint or index names an AL-C4
	// local holds; other the names the other list holds (some dialects
	// list a name in both); namesUnknown is set when a constraint or
	// index of the table has a name the dialect generates.
	names, other map[string]bool
	namesUnknown bool
	// uniqueCols, indexCols and uniqueIndexCols are the column lists of
	// the table's unique constraints, indexes and unique indexes (AL-C4).
	uniqueCols, indexCols, uniqueIndexCols []string
}

func newAlembicRun(set *alembicSet, ms *migrationSet) *alembicRun {
	return &alembicRun{set: set, ms: ms, uncertain: map[string]bool{}, inferredRecords: map[any]map[string]bool{}, inferredParts: map[any]map[string]map[string]bool{}, alteredUnder: map[*alteration]map[string]bool{}, touched: map[string][]*alembicRevision{}, colTouched: map[*column][]*alembicRevision{}, orderedMem: map[[2]*alembicRevision]bool{}, written: map[any]string{}, positionsUnknown: map[*table]bool{}, fkUnknown: map[*foreignKey]string{}, mayBeGone: map[*table]bool{},

		assumes: map[string]bool{"AL-V1": true, "AL-V2": true, "AL-V3": true, "AL-V4": true}, counts: map[*alembicRevision]*alembicCounts{}, extra: map[*column]*alembicColumnInfo{}, batches: map[string]alembicBatch{}, views: map[string]bool{}}
}

// diag reports at the current operation.
func (r *alembicRun) diag(severity, code, message string) {
	r.ms.diagnostic(r.m, r.at, severity, code, message)
}

// resolve returns the module path a dotted name refers to through the
// file's module-level imports ("op.create_table" -> "alembic.op.create_table"),
// or "" when the first segment is not a stable import.
func (r *alembicRun) resolve(dotted string) string {
	first, rest, _ := strings.Cut(dotted, ".")
	b, ok := r.names[first]
	if !ok || b.Import == nil || !b.Stable || b.Guarded || b.Count != 1 {
		return ""
	}
	if star, ok := r.names["*"]; ok && (star.Import == nil || star.Import.Span.StartLine > b.Import.Span.StartLine) {
		// A later star import may rebind the name.
		return ""
	}
	if r.shadowed[first] && !r.sameImport(first, b) {
		// The function binds the name: it is not the module's import.
		return ""
	}
	base := b.Imported
	if b.Import.From {
		base = b.Import.Module + "." + b.Imported
	}
	if rest != "" {
		return base + "." + rest
	}
	return base
}

// sameImport reports a name the function being read binds only by the
// import the module binds it by.
func (r *alembicRun) sameImport(name string, module facts.PythonBinding) bool {
	if r.rev == nil {
		return false
	}
	p := r.python[r.rev.file]
	sc := r.upgradeScope()
	if p == nil || sc <= 0 {
		return false
	}
	b, ok := p.Scopes[sc].Bindings[name]
	return ok && b.Import != nil && b.Stable && !b.Guarded && b.Count == 1 && b.Imported == module.Imported && b.Import.From == module.Import.From && b.Import.Module == module.Import.Module
}

// sqlaNames are the public SQLAlchemy module paths a construct may be
// imported from.
func sqlaName(full string, names ...string) bool {
	for _, n := range names {
		for _, mod := range []string{"sqlalchemy.", "sqlalchemy.schema.", "sqlalchemy.sql.schema.", "sqlalchemy.sql."} {
			if full == mod+n {
				return true
			}
		}
	}
	return false
}

func litStr(e facts.PythonModelExpr) (string, bool) {
	if e.Kind == "literal" && e.LitKind == "str" {
		return e.Literal, true
	}
	return "", false
}

func litBool(e facts.PythonModelExpr) (bool, bool) {
	if e.Kind == "literal" && e.LitKind == "bool" {
		return e.Literal == "True", true
	}
	return false, false
}

func litNone(e facts.PythonModelExpr) bool { return e.Kind == "literal" && e.LitKind == "none" }

func litStrs(e facts.PythonModelExpr) ([]string, bool) {
	if e.Kind != "list" && e.Kind != "tuple" {
		return nil, false
	}
	var out []string
	for _, a := range e.Args {
		s, ok := litStr(a)
		if !ok {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

func keyword(e facts.PythonModelExpr, name string) (facts.PythonModelExpr, bool) {
	for _, k := range e.Keywords {
		if k.Name == name {
			return k.Value, true
		}
	}
	return facts.PythonModelExpr{}, false
}

func splat(e facts.PythonModelExpr) bool {
	for _, k := range e.Keywords {
		if k.Name == "" {
			return true
		}
	}
	return false
}

// arg returns the i-th positional argument, or the keyword name.
func arg(e facts.PythonModelExpr, i int, name string) (facts.PythonModelExpr, bool) {
	if i >= 0 && i < len(e.Args) {
		return e.Args[i], true
	}
	return keyword(e, name)
}

// objectName reads a name argument: a literal, or op.f("<name>") taken
// verbatim (AL-O5). none reports a literal None.
func (r *alembicRun) objectName(e facts.PythonModelExpr) (name string, none, ok bool) {
	name, _, none, ok = r.objectNameForm(e)
	return name, none, ok
}

// objectNameForm is objectName with the form: verbatim reports op.f, whose
// name no naming convention rewrites.
func (r *alembicRun) objectNameForm(e facts.PythonModelExpr) (name string, verbatim, none, ok bool) {
	if s, ok := litStr(e); ok {
		return s, false, false, true
	}
	if litNone(e) {
		return "", false, true, true
	}
	batchF := false
	if head, ok := strings.CutSuffix(e.Name, ".f"); ok {
		// <batch>.f("<name>"): BatchOperations.f, the same method (AL-O5).
		_, batchF = r.batches[head]
	}
	if e.Kind == "call" && len(e.Args) == 1 && len(e.Keywords) == 0 && (batchF || strings.HasSuffix(r.resolve(e.Name), "alembic.op.f")) {
		if s, ok := litStr(e.Args[0]); ok {
			return s, true, false, true
		}
	}
	return "", false, false, false
}

// span converts a statement's line range to a byte span of the revision file.
func (r *alembicRun) span(line, end int) byteSpan {
	r.m.position(0)
	if line < 1 || line > len(r.m.lines) {
		return byteSpan{}
	}
	start := r.m.lines[line-1]
	stop := len(r.m.source)
	if end < len(r.m.lines) {
		stop = r.m.lines[end] - 1
	}
	if stop < start {
		stop = start
	}
	return byteSpan{start, stop}
}

// --- state helpers ------------------------------------------------------

func (r *alembicRun) table(name string, schema *string) *table {
	for _, t := range r.tables {
		if t.q.name == name && sameSchema(t.q.schema, schema) {
			return t
		}
	}
	return nil
}

// partial makes one table partial at the current operation.
func (r *alembicRun) partial(t *table, text string) {
	for _, old := range t.reasons {
		if old.text == text && old.migration == r.m {
			return
		}
	}
	t.reasons = append(t.reasons, reason{migration: r.m, span: r.at, text: text, row: r.row})
	if r.colsOpen == nil {
		r.colsOpen, r.keysOpen = map[*table]bool{}, map[*table]bool{}
	}
	r.colsOpen[t] = true
	r.keysOpen[t] = true
}

// setPartial makes every table of the set partial from here on, and the
// table list open.
func (r *alembicRun) setPartial(text string) {
	// Any held table may have changed in any way: none of its facts so
	// far is known any more (Revision 4).
	for _, t := range r.tables {
		r.invalidate(t, &alembicInval{gone: true})
	}
	r.setReasons = append(r.setReasons, reason{migration: r.m, span: r.at, text: text, row: r.row})
	r.listOpen = append(r.listOpen, fmt.Sprintf("%s: %s", r.m.file, text))
}

// alter records the current revision as altering t.
func (r *alembicRun) alter(t *table) {
	r.touch(t.q.name)
	if t.creator == r.m {
		return
	}
	for _, a := range t.alterations {
		if a.migration == r.m {
			a.spans = append(a.spans, r.at)
			if ids := r.inferenceIDs(); len(ids) == 0 {
				delete(r.alteredUnder, a)
			} else if r.alteredUnder[a] != nil {
				for _, id := range ids {
					r.alteredUnder[a][id] = true
				}
			}
			return
		}
	}
	a := &alteration{migration: r.m, spans: []byteSpan{r.at}}
	t.alterations = append(t.alterations, a)
	for _, id := range r.inferenceIDs() {
		if r.alteredUnder[a] == nil {
			r.alteredUnder[a] = map[string]bool{}
		}
		r.alteredUnder[a][id] = true
	}
}

func (r *alembicRun) mark(rec any) {
	r.markWith(rec, r.inferred...)
	r.markWith(rec, r.restAssumes...)
}

// markWith marks a record inferred under the given assumptions.
func (r *alembicRun) markWith(rec any, ids ...string) {
	if len(ids) == 0 {
		return
	}
	if r.inferredRecords[rec] == nil {
		r.inferredRecords[rec] = map[string]bool{}
	}
	for _, id := range ids {
		r.inferredRecords[rec][id] = true
	}
}

// inferring runs f with the inferred tier under assumption id.
func (r *alembicRun) inferring(id string, f func()) {
	r.assumes[id] = true
	was := r.inferred
	r.inferred = append(slices.Clone(was), id)
	before := r.counts[r.rev].operations
	f()
	if len(was) == 0 {
		r.counts[r.rev].inferred += r.counts[r.rev].operations - before
	}
	r.inferred = was
}

func (r *alembicRun) claim(c *column, facts ...string) {
	if c.claims == nil {
		c.claims = map[string]claim{}
	}
	for _, f := range facts {
		c.claims[f] = claim{row: r.row, m: r.m, at: r.at}
	}
}

// failOn applies AL-P1 to an operation on a named table, unless the table
// is contested by parallel revisions (AL-K1): in the order alembic applies
// them the operation may succeed, so the table is partial instead.
func (r *alembicRun) failOn(name, text string) {
	if r.contested(name) {
		r.contest(name, "an operation ("+text+") that succeeds only in another order")
		return
	}
	if t := r.table(name, nil); t != nil && len(r.setReasons) == 0 && (r.mayBeGone[t] || len(t.reasons) > 0) {
		// The table may not be what the state holds: under AL-V2 the
		// operation succeeded, so the state is not what it ran on.
		r.counts[r.rev].unread++
		r.invalidate(t, &alembicInval{gone: true})
		r.partial(t, "an operation ("+text+") on a table an earlier statement the pass does not read may have changed")
		return
	}
	r.fail(text)
}

// fail applies AL-P1: an operation the state proves fails. Alembic stops the
// upgrade there; under AL-V2 the set's later state is unknown, so every
// table is partial and no later revision is applied.
//
// Once a statement that was not applied may have changed any table, the
// state proves no failure: the operation is only not applied.
func (r *alembicRun) fail(text string) {
	if len(r.setReasons) > 0 {
		r.counts[r.rev].unread++
		r.setPartial("an operation that depends on statements the pass does not read (" + text + ")")
		return
	}
	r.row = "AL-P1"
	r.set.rows["AL-P1"]++
	if slices.Contains(r.inferred, "AL-A2") {
		// A handler that only logs swallows the error: the upgrade goes on.
		r.diag("warning", "schema_migration_failure", text+"; the enclosing try statement catches the error, so every table of the set is partial from here")
		r.counts[r.rev].unread++
		r.setPartial("an operation fails inside a try statement that catches the error: " + text)
		return
	}
	r.diag("warning", "schema_migration_failure", text+"; alembic stops the upgrade here, so the later revisions are not applied and every table of the set is partial")
	r.setPartial("the upgrade fails at this operation: " + text)
	r.failed = true
}

// target finds the table an operation names; a name the state does not hold
// is a provable failure unless an unread block may have created it.
func (r *alembicRun) target(name string, schema *string, what string) *table {
	if t := r.table(name, schema); t != nil {
		return t
	}
	if r.uncertain[name] || len(r.setReasons) > 0 {
		return nil
	}
	if what != "create_table" && r.baseOutside([]string{name}) {
		return nil
	}
	r.failOn(name, fmt.Sprintf("%s names table %s, which the set does not hold at this point", what, name))
	return nil
}

// --- columns (the one seam for SQLAlchemy Column reading) --------------

// alembicColumnSpec is what the pass reads of a Column(...) expression.
type alembicColumnSpec struct {
	name string
	// typeText is the written type (nil when absent or not read).
	typeText *string
	// nullable is the nullability SQLAlchemy gives the column (nullable=,
	// else not primary_key); nullKnown is false when it is not a literal or
	// depends on the dialect.
	nullable, nullKnown bool
	primaryKey          bool
	unique, index       bool
	serverDefault       bool
	fks                 []referenceDef
	// unread names an argument the pass does not read (the column then
	// makes its table partial).
	unread string
	// typeArg is the position of the type argument (1), -1 for type_=, 0
	// for none.
	typeArg int
}

// alembicColumn reads one Column(...) call (rows AL-O1, AL-O3). The
// shared SQLAlchemy Column reader (ADR 0110, sqlalchemy.ColumnReader)
// decides the column's facts: its name, nullability, primary key, unique
// and index flags, server default and foreign keys, by the rules the model
// front end applies to a Core table's column. The written type is kept as
// text (AL-V3: the dialect is unknown, so the type a dialect maps it to is
// not claimed), so the reader is given the call without its type argument.
// Without a module resolver (no index) the local syntax reading stands.
func (r *alembicRun) alembicColumn(e facts.PythonModelExpr) (alembicColumnSpec, string) {
	c, why := r.alembicColumnSyntax(e)
	if why != "" || r.modules == nil {
		return c, why
	}
	if r.columns == nil {
		files := make(map[string]facts.Facts, len(r.python))
		for path, p := range r.python {
			files[path] = facts.Facts{Python: p}
		}
		r.columns = sqlalchemy.NewColumnReader(sqlalchemy.Input{Python: files, Resolver: r.modules, Sources: r.ms.sourceLookup}, "")
	}
	rc, rwhy := r.columns.Column(r.rev.file, r.upgradeScope(), r.withoutKeyNames(withoutType(e, c.typeArg)))
	if rc == nil {
		c.unread = "the shared SQLAlchemy Column reader does not read it (" + rwhy + ")"
		return c, ""
	}
	return r.sharedColumn(c, rc), ""
}

// withoutType returns the Column call without its type argument (the i-th
// positional argument, or the type_ keyword when i < 0).
func withoutType(e facts.PythonModelExpr, i int) facts.PythonModelExpr {
	out := e
	if i > 0 && i < len(e.Args) {
		out.Args = append(append([]facts.PythonModelExpr{}, e.Args[:i]...), e.Args[i+1:]...)
	}
	if i < 0 {
		out.Keywords = nil
		for _, k := range e.Keywords {
			if k.Name != "type_" {
				out.Keywords = append(out.Keywords, k)
			}
		}
	}
	return out
}

// withoutKeyNames drops name= from the ForeignKey arguments of a Column
// call: the shared reader leaves a named key unread, and the names are read
// here (a literal or op.f("<name>"), AL-O5).
func (r *alembicRun) withoutKeyNames(e facts.PythonModelExpr) facts.PythonModelExpr {
	e.Args = slices.Clone(e.Args)
	for i, a := range e.Args {
		if a.Kind != "call" || !sqlaName(r.resolve(a.Name), "ForeignKey") {
			continue
		}
		a.Keywords = slices.DeleteFunc(slices.Clone(a.Keywords), func(k facts.PythonModelKeyword) bool {
			_, _, _, ok := r.objectNameForm(k.Value)
			return k.Name == "name" && ok
		})
		e.Args[i] = a
	}
	return e
}

// sharedColumn takes the facts of the shared reader's record over the
// syntax reading: a fact the reader leaves unclaimed is unknown, and a
// foreign key list it leaves unknown makes the column unread.
func (r *alembicRun) sharedColumn(c alembicColumnSpec, rc *models.Column) alembicColumnSpec {
	claimed := func(fact string) (any, bool) {
		if _, ok := rc.Claims[fact]; !ok {
			return nil, false
		}
		return rc.Attributes[fact], true
	}
	c.name = rc.Name
	if v, ok := claimed("primary_key"); ok {
		c.primaryKey, _ = v.(bool)
	} else {
		c.unread = "the shared SQLAlchemy Column reader leaves primary_key unknown"
	}
	if v, ok := claimed("nullable"); ok {
		c.nullable, _ = v.(bool)
		c.nullKnown = true
	} else {
		c.nullKnown = false
	}
	c.unique, c.index = false, false
	if v, ok := claimed("unique"); ok {
		c.unique, _ = v.(bool)
	}
	if v, ok := claimed("index"); ok {
		c.index, _ = v.(bool)
	}
	c.serverDefault = false
	for _, facts := range rc.ByDialect {
		if v, ok := facts["server_default"].(bool); ok && v {
			c.serverDefault = true
		}
	}
	if rc.ForeignKeysUnknown {
		c.unread = "the shared SQLAlchemy Column reader leaves the foreign keys unknown"
		c.fks = nil
		return c
	}
	var fks []referenceDef
	for _, fk := range rc.ForeignKeys {
		ref := referenceDef{local: []string{c.name}, table: qname{name: fk.Table, schema: fk.Schema}, columns: []string{fk.Column}, name: fk.Name}
		if s, ok := fk.OnDelete.(string); ok {
			s = strings.ToUpper(s)
			ref.onDelete = &s
		}
		if s, ok := fk.OnUpdate.(string); ok {
			s = strings.ToUpper(s)
			ref.onUpdate = &s
		}
		fks = append(fks, ref)
	}
	if len(fks) != len(c.fks) {
		c.unread, c.fks = "the two readings of its foreign keys differ", nil
		return c
	}
	for i := range fks {
		// The names are the syntax reading's (withoutKeyNames).
		fks[i].name, fks[i].writtenName = c.fks[i].name, c.fks[i].writtenName
	}
	c.fks = fks
	return c
}

// alembicColumnSyntax reads one Column(...) call with the reducer's output:
// the name, the written type and the flags as written (the reading without
// a module resolver, and the written type with one).
func (r *alembicRun) alembicColumnSyntax(e facts.PythonModelExpr) (alembicColumnSpec, string) {
	var c alembicColumnSpec
	if e.Kind != "call" || !sqlaName(r.resolve(e.Name), "Column") {
		return c, "not a SQLAlchemy Column(...) call"
	}
	if splat(e) || len(e.Args) == 0 {
		return c, "a Column without a literal name"
	}
	name, ok := litStr(e.Args[0])
	if !ok {
		return c, "a Column whose name is not a literal string"
	}
	c.name = name
	for i, a := range e.Args[1:] {
		switch {
		case a.Kind == "call" && sqlaName(r.resolve(a.Name), "ForeignKey"):
			target, ok := litStr(firstArg(a))
			parts := strings.Split(target, ".")
			if !ok || len(parts) < 2 || len(parts) > 3 || splat(a) {
				c.unread = "a ForeignKey target that is not a literal \"table.column\""
				continue
			}
			ref := referenceDef{local: []string{name}, table: qname{name: parts[len(parts)-2]}, columns: []string{parts[len(parts)-1]}}
			if len(parts) == 3 {
				ref.table.schema = &parts[0]
			}
			if !r.fkOptions(a, &ref) {
				c.unread = "a ForeignKey option the pass does not read"
			}
			c.fks = append(c.fks, ref)
		case i == 0 && (a.Kind == "call" || a.Kind == "name"):
			text := typeText(a)
			c.typeText = &text
			c.typeArg = 1
		default:
			c.unread = "a Column argument the pass does not read"
		}
	}
	pk, nullable, nullRead := false, (*bool)(nil), true
	for _, k := range e.Keywords {
		switch k.Name {
		case "primary_key":
			b, ok := litBool(k.Value)
			if !ok {
				c.unread = "primary_key is not a literal"
			}
			pk = b
		case "nullable":
			b, ok := litBool(k.Value)
			nullable, nullRead = &b, ok
		case "unique", "index":
			b, ok := litBool(k.Value)
			if !ok && !litNone(k.Value) {
				c.unread = k.Name + " is not a literal"
			}
			if k.Name == "unique" {
				c.unique = b
			} else {
				c.index = b
			}
		case "server_default":
			c.serverDefault = !litNone(k.Value)
		case "default", "onupdate", "comment", "doc", "info", "key", "autoincrement", "quote", "system", "insert_default", "sort_order":
			// Python-side or dialect-rendered options: no dialect-independent
			// fact (comment and autoincrement render per dialect).
		case "type_":
			if c.typeText == nil && (k.Value.Kind == "call" || k.Value.Kind == "name") {
				text := typeText(k.Value)
				c.typeText = &text
				c.typeArg = -1
			}
		default:
			c.unread = "Column keyword " + k.Name + " is not read"
		}
	}
	c.primaryKey = pk
	c.nullKnown = true
	switch {
	case nullable != nil:
		c.nullable, c.nullKnown = *nullable, nullRead
	default:
		// SQLAlchemy: nullable defaults to not primary_key.
		c.nullable = !pk
	}
	return c, ""
}

// typeText is a type expression as written: the reducer's compacted text
// when it kept one, else the dotted name with its literal arguments
// ("(...)" when an argument is not a literal).
func typeText(e facts.PythonModelExpr) string {
	if e.Text != "" && e.Object == nil {
		return e.Text
	}
	if e.Kind != "call" {
		return e.Name
	}
	var parts []string
	lit := func(v facts.PythonModelExpr) (string, bool) {
		if v.Kind != "literal" {
			return "", false
		}
		switch v.LitKind {
		case "str":
			return strconv.Quote(v.Literal), true
		case "none":
			return "None", true
		}
		return v.Literal, true
	}
	for _, a := range e.Args {
		t, ok := lit(a)
		if !ok {
			return e.Name + "(...)"
		}
		parts = append(parts, t)
	}
	for _, k := range e.Keywords {
		t, ok := lit(k.Value)
		if !ok || k.Name == "" {
			return e.Name + "(...)"
		}
		parts = append(parts, k.Name+"="+t)
	}
	return e.Name + "(" + strings.Join(parts, ", ") + ")"
}

func firstArg(e facts.PythonModelExpr) facts.PythonModelExpr {
	if len(e.Args) > 0 {
		return e.Args[0]
	}
	return facts.PythonModelExpr{}
}

// fkOptions reads ondelete, onupdate and name of a ForeignKey or
// foreign key operation; false when another option is set.
func (r *alembicRun) fkOptions(e facts.PythonModelExpr, ref *referenceDef) bool {
	ok := true
	for _, k := range e.Keywords {
		switch k.Name {
		case "ondelete", "onupdate":
			s, lit := litStr(k.Value)
			if !lit {
				if !litNone(k.Value) {
					ok = false
				}
				continue
			}
			s = strings.ToUpper(s)
			if k.Name == "ondelete" {
				ref.onDelete = &s
			} else {
				ref.onUpdate = &s
			}
		case "name", "constraint_name":
			// A literal or op.f("<name>"), taken verbatim (AL-O5).
			if s, verbatim, none, lit := r.objectNameForm(k.Value); !lit {
				ok = false
			} else if !none {
				ref.name = r.claimName("fk", s, verbatim)
				ref.writtenName = s
			}
		case "source_schema", "referent_schema", "use_alter", "info", "comment", "link_to_name":
			if !litNone(k.Value) && k.Name != "use_alter" && k.Name != "info" && k.Name != "comment" {
				ok = false
			}
		default:
			ok = false
		}
	}
	return ok
}

// addColumn adds a read column to t (create_table, add_column).
func (r *alembicRun) addColumn(t *table, spec alembicColumnSpec) *column {
	c := &column{name: spec.name, file: r.m.file, span: r.at, nullable: spec.nullable}
	if spec.typeText != nil {
		c.typ = *spec.typeText
	}
	t.columns = append(t.columns, c)
	r.claim(c, "exists")
	r.extra[c] = &alembicColumnInfo{typeText: spec.typeText, nullUnknown: !spec.nullKnown, defaultUnknown: spec.serverDefault}
	if spec.nullKnown {
		r.claim(c, "nullable")
	}
	r.mark(c)
	return c
}

// alembicColumnInfo holds the column facts the shared column record has no
// field for: the written type and the facts the dialect decides.
type alembicColumnInfo struct {
	typeText       *string
	nullUnknown    bool
	defaultUnknown bool
	// existUnknown is set when a statement the pass did not apply may
	// have dropped or renamed the column (AL-C7): it is not emitted.
	existUnknown bool
	// refsUnknown is set when a foreign key of the column was withheld:
	// its references are unknown.
	refsUnknown bool
}

func (r *alembicRun) info(c *column) *alembicColumnInfo {
	if i := r.extra[c]; i != nil {
		return i
	}
	i := &alembicColumnInfo{}
	r.extra[c] = i
	return i
}

// addForeignKey records a foreign key; its target resolves at emission.
func (r *alembicRun) addForeignKey(t *table, ref referenceDef, cols []*column) {
	fk := &foreignKey{name: ref.name, local: cols, written: ref, onDelete: ref.onDelete, onUpdate: ref.onUpdate, file: r.m.file, span: r.at}
	t.foreignKeys = append(t.foreignKeys, fk)
	if ref.name == nil && ref.writtenName != "" {
		r.written[fk] = ref.writtenName
	}
	for _, c := range cols {
		r.info(c).refsUnknown = false
		r.claim(c, "references")
	}
	r.mark(fk)
}

// addIndex records an index with its written name.
func (r *alembicRun) addIndex(t *table, name *string, cols []*column, unique bool) *index {
	ix := &index{name: name, unique: unique, file: r.m.file, span: r.at, claims: map[string]claim{}}
	for _, c := range cols {
		n := c.name
		ix.elements = append(ix.elements, indexElement{text: n, column: &n})
		ix.columns = append(ix.columns, c)
	}
	for _, f := range []string{"exists", "elements", "unique", "name"} {
		ix.claims[f] = claim{row: r.row, m: r.m, at: r.at}
	}
	t.indexes = append(t.indexes, ix)
	r.mark(ix)
	return ix
}

// columnsNamed returns t's columns of the given names; nil when one is not
// held.
func columnsNamed(t *table, names []string) []*column {
	var out []*column
	for _, n := range names {
		c := t.column(n)
		if c == nil {
			return nil
		}
		out = append(out, c)
	}
	return out
}

// tableArgs reads the table name and schema= of an operation.
func (r *alembicRun) tableArg(e facts.PythonModelExpr, i int, kw string) (string, *string, bool) {
	a, ok := arg(e, i, kw)
	if !ok {
		return "", nil, false
	}
	name, lit := litStr(a)
	if !lit {
		return "", nil, false
	}
	var schema *string
	if s, ok := keyword(e, "schema"); ok && !litNone(s) {
		v, lit := litStr(s)
		if !lit {
			return "", nil, false
		}
		schema = &v
	}
	return name, schema, true
}

// sort helper for deterministic reasons.
func sortReasons(list []reason) {
	sort.SliceStable(list, func(i, j int) bool { return list[i].text < list[j].text })
}
