package schema

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file scopes the reasons of statements the pass does not read (T101
// unit ALE, ADR 0111 Revision 4, row AL-C7 of
// docs/extract/schema-alembic.md): what such a statement can change is
// proven from its forms (the scope audit below), so a reason makes partial
// only the tables, and the kind of their records, that it can change. Only
// a statement that may touch a table the pass cannot name (a computed name,
// literal SQL on an unknown target, code the pass does not follow) keeps a
// set-level reason. The file also reads the session statements that change
// where unqualified names land (AL-O8) and the SQL a bind executes.

// Scope levels of a table a statement may change, from the narrowest:
// column attributes only (nullability, type, default), keys and indexes
// (and attributes), or anything (its column list too). They are the three
// levels of the reflection guards (partialAttrs, partialKeys, partial).
const (
	scopeAttrs = 1
	scopeKeys  = 2
	scopeAny   = 3
)

// alembicOpScope is the level at which each audited operation changes the
// table it names (the scope audit's operation rows; TestAlembicScopeAudit
// keeps it and the contract page 1:1). alter_column with new_column_name
// renames a column (scopeAny); batch_alter_table is the block's own level
// (its operations add theirs).
var alembicOpScope = map[string]int{
	"alter_column":             scopeAttrs,
	"batch_alter_table":        scopeAttrs,
	"create_index":             scopeKeys,
	"drop_index":               scopeKeys,
	"create_unique_constraint": scopeKeys,
	"create_foreign_key":       scopeKeys,
	"create_check_constraint":  scopeKeys,
	"create_primary_key":       scopeKeys,
	"drop_constraint":          scopeKeys,
	"add_column":               scopeAny,
	"drop_column":              scopeAny,
	"create_table":             scopeAny,
	"drop_table":               scopeAny,
	"rename_table":             scopeAny,
}

// alembicNoDatabaseCalls are the functions, resolved through the module's
// imports, that the scope audit proves cannot reach the migration's
// connection: the Python standard library's warnings filters and clocks.
// Calls of them change nothing the pass claims.
var alembicNoDatabaseCalls = []string{
	"warnings.catch_warnings", "warnings.filterwarnings", "warnings.simplefilter", "warnings.warn",
	"time.time", "time.perf_counter", "time.monotonic",
	"json.loads", "json.dumps", "re.compile", "re.match", "re.search", "re.fullmatch", "re.sub", "re.findall", "uuid.uuid4", "uuid.UUID",
}

// alembicScopeForms is the scope audit: every statement form the scope
// walker reads, with what it can change (TestAlembicScopeAudit keeps this
// table and the contract page 1:1). Anything else may change any table.
var alembicScopeForms = []struct{ Form, Scope string }{
	{"`op.<operation>(...)` with a literal table name (AL-O1..AL-O7, AL-O10)", "that table at the operation's level; a drop or rename also no longer claims what it may remove"},
	{"`op.<operation>(...)` of the levels below with a computed table name", "every held table at the operation's level; `create_table`, `drop_table`, `rename_table`, `add_column`, `drop_column` and an `alter_column` rename: any table"},
	{"`op.execute`, and `execute`, `scalar`, `scalars` or `exec_driver_sql` of the bind, with literal SQL (a literal, an AL-K4 f-string, `sa.text(...)`, `.bindparams(...)`, or a local bound to `sa.text(\"<literal>\")`)", "per statement: a data statement or another session setting none (every table once the set defined code that may run DDL); `COMMENT`, `GRANT`, `REVOKE` none; `CREATE INDEX ... ON <t>` the keys of t; `CREATE STATISTICS ... FROM <t>` the attributes of t; `ALTER INDEX` and `DROP INDEX` without `CASCADE` the keys of the tables that index name may be on (every table when the set never named it); `ALTER TABLE <t>` as AL-O8 reads it t; a change of `search_path`, role or session authorization any table and the schema of later names; any other statement any table"},
	{"`op.get_bind`, `op.get_context` (and its `autocommit_block`), `op.f`, `op.inline_literal`, `op.bulk_insert`, an inspector's `get_*` and `has_table`, `sqlalchemy.inspect`, an AL-C2 guard helper, the methods that read a result (`fetchall`, `scalar`, `all`, ...)", "none (`op.bulk_insert`: any table once the set defined code that may run DDL)"},
	{"`print`, `logging.*`, a module `logging.getLogger(...)` logger, the module's imported `logger` (AL-C3), a local bound to such a logger's method", "none"},
	{"SQLAlchemy and SQLModel constructors and their generative methods, the expression functions of `sqlalchemy`, `create(<bind>)` of a local bound to an `Enum` (CREATE TYPE), pure builtins, str, dict and list methods", "none"},
	{"`warnings.catch_warnings`, `warnings.filterwarnings`, `warnings.simplefilter`, `warnings.warn`, `time.time`, `time.perf_counter`, `time.monotonic`, `json.loads`, `json.dumps`, `re.compile`, `re.match`, `re.search`, `re.fullmatch`, `re.sub`, `re.findall`, `uuid.uuid4`, `uuid.UUID`", "none"},
	{"a call of a function the revision module defines (gate AI), up to three levels, no recursion", "the scope of its body, its parameters bound to the call's literal and `op.f` arguments and to the bind, inspector, context, sql and enum locals it is passed; the others unknown"},
	{"a call of the application's own code (a stable module-level import resolving to a module of the repository) with literal arguments, in an `if` or `while` condition", "none under AL-A3: every record of the set rests on it; the module names it may rebind are no longer read (AL-K4)"},
	{"literal, name, tuple, list, dict, f-string and operator values; `import`, `pass`, `break`, `continue`, `raise`, `return`; an assignment, a tuple or augmented assignment of such values", "none (the calls they hold are scoped)"},
	{"`if`, `while` and `for` over conditions and iterables of the forms above; `try`; `with` the autocommit block, a batch block or a call of the forms above", "the scope of their blocks; a `for` over a list or tuple written inline or a module tuple constant once per element, the target bound to the element's literal parts"},
}

// alembicInval are the facts of one table a statement the pass did not
// apply may have removed or changed: those facts are no longer claimed.
type alembicInval struct {
	cols, attrs, indexes          map[string]bool
	allCols, allAttrs, allIndexes bool
	// keys: the primary key, unique constraints and foreign keys; gone:
	// the table itself may have been dropped or renamed (every fact).
	keys, gone bool
	// dropped is set with gone when a drop or a rename of the table is
	// among the statements: the table may not exist under its name.
	dropped bool
}

func (v *alembicInval) col(set *map[string]bool, name string) {
	if *set == nil {
		*set = map[string]bool{}
	}
	(*set)[name] = true
}

func (v *alembicInval) merge(o *alembicInval) {
	if o == nil {
		return
	}
	for n := range o.cols {
		v.col(&v.cols, n)
	}
	for n := range o.attrs {
		v.col(&v.attrs, n)
	}
	for n := range o.indexes {
		v.col(&v.indexes, n)
	}
	v.allCols, v.allAttrs, v.allIndexes = v.allCols || o.allCols, v.allAttrs || o.allAttrs, v.allIndexes || o.allIndexes
	v.keys, v.gone, v.dropped = v.keys || o.keys, v.gone || o.gone, v.dropped || o.dropped
}

// invalidate stops claiming the facts of t a statement the pass did not
// apply may have removed or changed: columns it may have dropped or
// renamed are no longer emitted, attributes it may have changed are
// unknown, indexes it may have dropped are no longer emitted, and keys it
// may have dropped are unknown.
func (r *alembicRun) invalidate(t *table, v *alembicInval) {
	if v.gone {
		v = &alembicInval{allCols: true, allAttrs: true, allIndexes: true, keys: true}
	}
	for _, c := range t.columns {
		if v.allCols || v.cols[c.name] {
			r.info(c).existUnknown = true
		}
		if v.allCols || v.cols[c.name] || v.allAttrs || v.attrs[c.name] {
			i := r.info(c)
			i.nullUnknown, i.typeText = true, nil
		}
	}
	for _, ix := range t.indexes {
		if v.allIndexes || v.allCols || ix.name != nil && v.indexes[*ix.name] {
			ix.mayBeGone = true
		}
		for _, c := range ix.columns {
			if c != nil && v.cols[c.name] {
				ix.mayBeGone = true
			}
		}
	}
	if v.keys || v.allCols || len(v.cols) > 0 {
		r.loseForeignKeys(t)
		t.uniques, t.keysUnknown = nil, true
		if t.primaryKey != nil {
			t.primaryKey, t.pkMaybe = nil, true
		}
	}
}

// alembicScope is what a statement the pass does not read can change.
type alembicScope struct {
	// tables are the literal table names and their levels.
	tables map[string]int
	// allLevel is the level at which every held table may change (0:
	// none); all is set when a statement may change any table the pass
	// cannot name, the table list included (a set-level reason).
	allLevel int
	all      bool
	why      string
	// path is set when a statement may change where unqualified names land.
	path bool
	// assumed are the application calls of conditions read under AL-A3.
	assumed []string
	// inval are the facts each named table may have lost; allInval those
	// of every held table (an operation on a computed name).
	inval    map[string]*alembicInval
	allInval *alembicInval
	// rebinds is set when the statement runs a call the pass does not
	// read: it may rebind a module name (AL-K4).
	rebinds bool
	// reads are the names its conditions and inspector reads mention.
	reads []string
	// opens says why the set may hold tables the pass does not list.
	opens []string
	// mutates are the names of locals a call the pass does not read is
	// made on or given: what they hold is unknown after it.
	mutates []string
	// touches is what its operations and literal SQL may write (row
	// AL-K1).
	touches alembicTouches
}

// lose records facts of a named table the scope may remove ("" for every
// held table).
func (s *alembicScope) lose(name string) *alembicInval {
	if name == "" {
		if s.allInval == nil {
			s.allInval = &alembicInval{}
		}
		return s.allInval
	}
	if s.inval == nil {
		s.inval = map[string]*alembicInval{}
	}
	if s.inval[name] == nil {
		s.inval[name] = &alembicInval{}
	}
	return s.inval[name]
}

func (s *alembicScope) add(name string, level int) {
	if s.tables == nil {
		s.tables = map[string]int{}
	}
	if level > s.tables[name] {
		s.tables[name] = level
	}
}

// merge adds another scope.
func (s *alembicScope) merge(o alembicScope) {
	for n, l := range o.tables {
		s.add(n, l)
	}
	if o.allLevel > s.allLevel {
		s.allLevel = o.allLevel
	}
	if o.all {
		s.any(o.why)
	}
	s.path = s.path || o.path
	s.rebinds = s.rebinds || o.rebinds
	s.reads = append(s.reads, o.reads...)
	s.opens = append(s.opens, o.opens...)
	s.mutates = append(s.mutates, o.mutates...)
	s.touches.merge(o.touches)
	s.assumed = append(s.assumed, o.assumed...)
	for n, v := range o.inval {
		s.lose(n).merge(v)
	}
	if o.allInval != nil {
		s.lose("").merge(o.allInval)
	}
}

// empty reports a scope that changes nothing the pass claims.
func (s alembicScope) empty() bool {
	return len(s.tables) == 0 && s.allLevel == 0 && !s.all && !s.path && !s.rebinds && len(s.assumed) == 0
}

func (s *alembicScope) any(why string) {
	if !s.all {
		s.all, s.why = true, why
	}
}

// code records code the walk does not read: it may change any table and
// rebind the module's names, so the rest of the walk reads no constant.
func (w *scopeWalker) code(why string) {
	w.sc.any(why)
	w.open()
}

func (w *scopeWalker) open() {
	w.sc.rebinds = true
	w.r.globalsOpen = true
}

// end forgets what the walk knew of names a statement binds. The walk never
// gives a name a new literal value: a block it reads may not run.
func (w *scopeWalker) end(names []string) {
	for _, n := range names {
		delete(w.r.bound, n)
		delete(w.r.local, n)
		delete(w.aliases, n)
		w.r.shadowed[n] = true
	}
}

// scopeWalker carries the batch aliases and the helper depth of a walk.
type scopeWalker struct {
	r       *alembicRun
	sc      *alembicScope
	aliases map[string]string
	depth   int
	// condition is set while a condition's calls are walked (AL-A3).
	condition bool
	// arguments is set while an applied operation's arguments are walked.
	arguments bool
}

// scopeHelperDepth bounds the module functions the walker follows inside
// each other (no recursion: a function already being followed is refused).
const scopeHelperDepth = 3

// scopeOf returns the scope of a statement list read in a batch block.
func (r *alembicRun) scopeOf(list []facts.PythonAlembicStmt, batch string) alembicScope {
	return r.walkScope(batch, false, func(w *scopeWalker) { w.stmts(list) })
}

func (r *alembicRun) walkScope(batch string, arguments bool, walk func(w *scopeWalker)) alembicScope {
	var sc alembicScope
	w := &scopeWalker{r: r, sc: &sc, aliases: map[string]string{}, arguments: arguments}
	if b, ok := r.batches[batch]; ok {
		w.aliases[batch] = b.table
	}
	// The block's own binds, inspectors and contexts join the locals the
	// walk reads, and the names it binds lose their values (restored
	// after).
	local, bound, shadowed, open := r.local, r.bound, r.shadowed, r.globalsOpen
	r.local, r.bound, r.shadowed = maps.Clone(r.local), maps.Clone(r.bound), maps.Clone(r.shadowed)
	if r.local == nil {
		r.local = map[string]alembicLocal{}
	}
	if r.bound == nil {
		r.bound = map[string]facts.PythonModelExpr{}
	}
	if r.shadowed == nil {
		r.shadowed = map[string]bool{}
	}
	walk(w)
	r.local, r.bound, r.shadowed, r.globalsOpen = local, bound, shadowed, open
	return sc
}

func (w *scopeWalker) stmts(list []facts.PythonAlembicStmt) {
	for _, st := range list {
		w.stmt(st)
	}
}

func (w *scopeWalker) stmt(st facts.PythonAlembicStmt) {
	r := w.r
	if st.Truncated {
		w.code("a statement nested deeper than the payload keeps")
		return
	}
	if why := r.unreadWrite(st); why != "" {
		w.code(why)
		w.end(boundNames([]facts.PythonAlembicStmt{st}))
		return
	}
	switch st.Kind {
	case "if", "for", "while", "try", "with":
	default:
		// The statement's own names lose their values once it has run.
		defer w.end(st.Binds)
	}
	switch st.Kind {
	case "pass", "docstring":
	case "return":
		if st.Value != nil && !r.readOnlyText(st.Test) {
			w.expr(*st.Value)
		}
	case "other":
		switch {
		case importStmt(st), st.Detail == "break_statement", st.Detail == "continue_statement", st.Detail == "raise_statement":
		case (st.Detail == "tuple_assignment" || st.Detail == "augmented_assignment") && st.Value != nil:
			if !r.readOnlyText(st.Test) {
				w.expr(*st.Value)
			}
			w.end(writtenRoots(st))
		case st.Value != nil && (st.Detail == "decorated_definition" || st.Detail == "function_definition" || st.Detail == "class_definition"):
			// A module-level def or class: the calls the statement runs.
			w.expr(*st.Value)
		default:
			w.code("a " + strings.TrimSuffix(st.Detail, "_statement") + " statement")
		}
	case "call":
		if st.Call == nil {
			w.code("a call the payload does not reduce")
			return
		}
		w.expr(*st.Call)
	case "assign":
		w.sc.reads = append(w.sc.reads, r.namesIn(st.Test)...)
		// The value may read the target's old value.
		defer func(old alembicLocal, had bool) {
			now, set := r.local[st.Target]
			w.end([]string{st.Target})
			if set && !(had && sameLocal(now, old)) {
				r.local[st.Target] = now
			}
		}(r.local[st.Target], r.local[st.Target].kind != "")
		switch {
		case st.Call != nil && w.local(st.Target, *st.Call):
		case st.Call == nil && st.Value != nil && r.loggerValue(*st.Value, w):
			r.local[st.Target] = alembicLocal{kind: "logger"}
		case st.Test != "" && r.readOnlyText(st.Test):
			// A comprehension, builtin or expression over reads (AL-C1).
		case st.Call != nil:
			w.expr(*st.Call)
		case st.Value == nil:
			w.code("an assignment the payload does not reduce")
		default:
			w.expr(*st.Value)
		}
	case "if", "while":
		inner := boundNames(append(slices.Clone(st.Body), st.Else...))
		if st.Kind == "while" {
			// A later round reads what the body bound.
			w.end(inner)
		}
		w.sc.reads = append(w.sc.reads, r.namesIn(st.Test)...)
		switch {
		case r.readOnlyText(strings.ReplaceAll(st.Test, "op.get_context()", "context")):
		case st.Value != nil:
			w.condition = true
			w.expr(*st.Value)
			w.condition = false
		default:
			w.code("a condition the payload does not reduce (" + st.Test + ")")
		}
		w.end(st.Binds)
		w.branches(st.Body, st.Else)
		w.end(inner)
	case "for":
		if st.Value == nil {
			w.code("a for statement whose iterable the payload does not keep")
			return
		}
		if elems, names, ok := r.unrollable(st); ok {
			// A sequence written inline or a module tuple constant: the
			// body once per element, the target's names bound to the
			// element's literal parts (the others unknown).
			for _, e := range elems {
				w.expr(e)
			}
			w.end(st.Binds)
			w.end(boundNames(st.Body))
			saved := r.bound
			for _, e := range elems {
				r.bound = maps.Clone(saved)
				vals := []facts.PythonModelExpr{e}
				if len(names) > 1 {
					vals = e.Args
				}
				for j, n := range names {
					if v := r.substitute(vals[j]); literalTree(v) {
						r.bound[n] = v
					} else {
						delete(r.bound, n)
						r.shadowed[n] = true
					}
				}
				w.stmts(st.Body)
			}
			r.bound = saved
			w.stmts(st.Else)
			w.end(boundNames([]facts.PythonAlembicStmt{st}))
			return
		}
		w.expr(*st.Value)
		w.end(st.Binds)
		w.end(boundNames(st.Body))
		w.stmts(st.Body)
		w.stmts(st.Else)
		w.end(boundNames([]facts.PythonAlembicStmt{st}))
	case "try":
		w.stmts(st.Body)
		w.end(st.Binds)
		w.branches(nil, st.Else)
		w.end(boundNames([]facts.PythonAlembicStmt{st}))
	case "with":
		norm := strings.ReplaceAll(st.Test, " ", "")
		as := st.Binds
		switch {
		case r.autocommitBlock(norm):
		case st.Call != nil && r.resolve(st.Call.Name) == "alembic.op.batch_alter_table":
			c := r.substitute(*st.Call)
			name, _, ok := r.tableArg(c, 0, "table_name")
			switch {
			case !ok || splat(c):
				w.sc.any("a batch block on a table name that is not a literal")
			default:
				level := scopeAttrs
				for _, k := range c.Keywords {
					if k.Name != "schema" && k.Name != "recreate" && !litNone(k.Value) {
						level = scopeAny
						w.sc.lose(name).gone = true
					}
				}
				w.sc.add(name, level)
				w.end(as)
				as = nil
				if st.Target != "" && st.Target != "?" {
					w.aliases[st.Target] = name
				}
			}
		case st.Call != nil:
			w.expr(*st.Call)
		default:
			w.code("a with statement whose context the pass does not read")
		}
		w.end(as)
		w.stmts(st.Body)
	default:
		w.code("a " + st.Kind + " statement")
	}
}

// expr adds the scope of evaluating an expression: its calls.
func (w *scopeWalker) expr(e facts.PythonModelExpr) {
	r := w.r
	switch e.Kind {
	case "literal", "name", "lambda":
		return
	case "fstring", "format", "operator", "tuple", "list", "dict", "union", "subscript":
		for _, a := range e.Keys {
			w.expr(a)
		}
		for _, a := range e.Args {
			w.expr(a)
		}
		return
	case "call":
	default:
		w.code("an expression the payload does not reduce")
		return
	}
	if e.Object != nil {
		w.chained(e)
		return
	}
	for _, a := range e.Args {
		w.expr(a)
	}
	for _, k := range e.Keywords {
		if k.Name == "" {
			if !w.arguments {
				w.sc.any("a **keyword argument")
			}
			w.expr(k.Value)
			continue
		}
		w.expr(k.Value)
	}
	c := r.substitute(e)
	full := r.resolve(c.Name)
	first, method, dotted := strings.Cut(c.Name, ".")
	switch {
	case strings.HasPrefix(full, "alembic.op."):
		w.operation(strings.TrimPrefix(full, "alembic.op."), c, "")
	case dotted && w.aliases[first] != "" && method != "" && !strings.Contains(method, "."):
		w.operation(method, c, w.aliases[first])
	case r.readOnly(c), r.moduleLoggerCall(c), r.guardHelper(c.Name):
	case noDatabaseCall(full):
	case r.entityConstructor(c) != nil && r.alembicUtilsRead():
		// An alembic_utils entity: its constructor runs no SQL (AL-U2).
	case sqlaPure(r, full):
	case pureMethods[lastSegmentOf(c.Name)] && (dotted || !r.bindsName(c.Name)):
	case !dotted && scopePureBuiltins[c.Name] && !r.bindsName(c.Name):
	case dotted && r.local[first].kind == "bind" && bindSQLMethods[method]:
		w.sql(c)
	case dotted && r.local[first].kind == "enum" && method == "create" && len(c.Args) == 1 && r.isBind(c.Args[0]):
		// CREATE TYPE: no table, column, key or index.
	case !dotted && r.local[c.Name].kind == "logger":
	case w.condition && r.applicationCall(c):
		// An application function a condition calls (AL-A3): assumed to run
		// no SQL.
		w.sc.assumed = append(w.sc.assumed, c.Name)
		w.open()
	case !dotted && !(full != "" && r.harmlessCall(c.Name)):
		w.mutates(c)
		w.helper(c)
	case r.harmlessCall(c.Name):
		w.mutates(c)
		w.sc.any("a call the pass does not read (" + c.Name + ")")
	default:
		w.mutates(c)
		w.code("a call the pass does not read (" + c.Name + ")")
	}
}

// mutates records the locals a call the pass does not read is made on or
// given: a list of names it holds may be another after it (AL-C1).
func (w *scopeWalker) mutates(c facts.PythonModelExpr) {
	first, _, dotted := strings.Cut(c.Name, ".")
	if dotted {
		w.sc.mutates = append(w.sc.mutates, first)
	}
	for _, a := range c.Args {
		w.sc.mutates = append(w.sc.mutates, a.Name)
	}
	for _, k := range c.Keywords {
		w.sc.mutates = append(w.sc.mutates, k.Value.Name)
	}
}

// branches walks alternative blocks: each is entered with what was known
// before the statement.
func (w *scopeWalker) branches(blocks ...[]facts.PythonAlembicStmt) {
	r := w.r
	local, bound, shadowed, aliases := r.local, r.bound, r.shadowed, w.aliases
	for _, b := range blocks {
		r.local, r.bound, r.shadowed, w.aliases = maps.Clone(local), maps.Clone(bound), maps.Clone(shadowed), maps.Clone(aliases)
		w.stmts(b)
	}
	r.local, r.bound, r.shadowed, w.aliases = local, bound, shadowed, aliases
}

// sameLocal compares two locals by what the walk reads of them.
func sameLocal(a, b alembicLocal) bool {
	return a.kind == b.kind && a.text == b.text && a.entity == b.entity
}

// noDatabaseCall reports an audited function that reaches neither the
// migration's connection nor the module's names.
func noDatabaseCall(full string) bool {
	return slices.Contains(alembicNoDatabaseCalls, full)
}

// applicationCall reports a call of the application's own code (AL-A3):
// its first name is a stable, unconditional module-level import that
// resolves to a module of the repository, and its arguments are literals.
func (r *alembicRun) applicationCall(c facts.PythonModelExpr) bool {
	if r.modules == nil || splat(c) || len(c.Keywords) > 0 {
		return false
	}
	for _, a := range c.Args {
		if !literalTree(r.substitute(a)) {
			return false
		}
	}
	first, _, _ := strings.Cut(c.Name, ".")
	b, ok := r.names[first]
	if !ok || b.Import == nil || !b.Stable || b.Guarded || b.Count != 1 {
		return false
	}
	if _, bound := r.bound[first]; bound || r.shadowed[first] || r.local[first].kind != "" {
		return false
	}
	ib := r.modules.ImportBinding(r.rev.file, *b.Import, first)
	return !ib.External && ib.File != ""
}

// chained scopes a method called on a call's result: the SQL a bind
// executes (op.get_bind().execute(...), .scalar(...)) or a pure method.
func (w *scopeWalker) chained(e facts.PythonModelExpr) {
	method := strings.TrimPrefix(e.Text, ".")
	recv := *e.Object
	switch {
	case w.r.isBind(recv) && bindSQLMethods[method]:
		w.sql(e)
	case resultMethods[method] && recv.Kind == "call":
		// Reading a result: the call that made it is scoped.
		w.expr(recv)
		for _, a := range e.Args {
			w.expr(a)
		}
	case recv.Kind == "call" && sqlaName(w.r.resolve(recv.Name), "inspect") && len(recv.Args) == 1 && w.r.isBind(recv.Args[0]) && (strings.HasPrefix(method, "get_") || method == "has_table"):
		// A fresh inspector's read.
		for _, a := range e.Args {
			w.expr(a)
		}
	case pureMethods[method], sqlaGenerative[method] && recv.Kind == "call" && (sqlaPure(w.r, w.r.resolve(recv.Name)) || recv.Object != nil && sqlaGenerative[strings.TrimPrefix(recv.Text, ".")]):
		w.expr(recv)
		for _, a := range e.Args {
			w.expr(a)
		}
		for _, k := range e.Keywords {
			w.expr(k.Value)
		}
	default:
		w.code("a call the pass does not read (" + method + " on a call's result)")
	}
}

// operation adds an op method's scope on the table it names (named
// already for a batch method).
func (w *scopeWalker) operation(method string, c facts.PythonModelExpr, named string) {
	r := w.r
	switch method {
	case "get_bind", "get_context", "f", "inline_literal":
		return
	case "execute":
		w.sql(c)
		return
	case "bulk_insert":
		if r.definesCode {
			w.sc.any("op.bulk_insert may run a function or trigger the set defined")
		}
		r.scopeCalls(r.constructCalls(c), w.sc)
		return
	}
	w.sc.touches.merge(r.operationTouches(method, c, named))
	level, ok := alembicOpScope[method]
	if !ok || method == "batch_alter_table" {
		w.code("op." + method + " is not an operation the scope audit lists")
		return
	}
	if _, renamed := keyword(c, "new_column_name"); renamed && method == "alter_column" {
		level = scopeAny
	}
	defer w.losses(method, c, named)
	name := named
	if name == "" {
		n, lit := r.opTable(method, c)
		switch {
		case lit && n != "":
			name = n
		case method == "drop_index":
			if ix, _, lit := r.objectName(firstArg(c)); lit && len(c.Args) > 0 {
				if found := r.indexTables(ix); found != nil {
					for _, t := range found {
						w.sc.add(t.q.name, level)
					}
					return
				}
			}
		}
	}
	if name == "" {
		// A computed table name: the operation's kind of record on every
		// table (a create_table or rename may make any table).
		if level == scopeAny {
			w.sc.any("op." + method + " on a table name that is not a literal")
			return
		}
		if level > w.sc.allLevel {
			w.sc.allLevel = level
		}
		return
	}
	w.sc.add(name, level)
	if method == "create_index" || method == "drop_index" {
		if t := r.table(name, nil); t != nil {
			ix, none, lit := r.objectName(argOr(c, 0, "index_name"))
			if !lit || none {
				ix = ""
			}
			r.mentionIndex(ix, t)
		}
	}
	if method == "rename_table" {
		if n, lit := litStr(argOr(c, 1, "new_table_name")); lit {
			w.sc.add(n, scopeAny)
		} else {
			w.sc.any("rename_table to a name that is not a literal")
		}
	}
}

// losses records the facts an operation the pass does not apply may
// remove or change (the table named, or every held table for a computed
// name): drops and renames remove, alter_column changes attributes; the
// create operations only add.
func (w *scopeWalker) losses(method string, c facts.PythonModelExpr, named string) {
	r := w.r
	name := named
	if name == "" {
		if n, lit := r.opTable(method, c); lit {
			name = n
		}
	}
	colArg := func(i int, kw string) (string, bool) {
		return litStr(argOr(c, i, kw))
	}
	pos := 0
	if named != "" {
		pos = -1 // a batch method has no table argument
	}
	switch method {
	case "alter_column":
		v := w.sc.lose(name)
		col, lit := colArg(pos+1, "column_name")
		_, renamed := keyword(c, "new_column_name")
		switch {
		case !lit && renamed:
			v.allCols = true
		case !lit:
			v.allAttrs = true
		case renamed:
			v.col(&v.cols, col)
		default:
			v.col(&v.attrs, col)
		}
	case "drop_column":
		v := w.sc.lose(name)
		if col, lit := colArg(pos+1, "column_name"); lit {
			v.col(&v.cols, col)
		} else {
			v.allCols = true
		}
	case "drop_table", "rename_table":
		v := w.sc.lose(name)
		v.gone, v.dropped = true, true
	case "drop_index":
		ix, none, lit := r.objectName(argOr(c, 0, "index_name"))
		if !lit || none {
			w.sc.lose(name).allIndexes = true
			return
		}
		if name != "" {
			v := w.sc.lose(name)
			v.col(&v.indexes, ix)
			return
		}
		found := r.indexTables(ix)
		if found == nil {
			v := w.sc.lose("")
			v.col(&v.indexes, ix)
		}
		for _, t := range found {
			v := w.sc.lose(t.q.name)
			v.col(&v.indexes, ix)
		}
	case "drop_constraint":
		v := w.sc.lose(name)
		v.keys, v.allIndexes = true, true
	case "create_primary_key":
		w.sc.lose(name).allAttrs = true
	}
}

func argOr(c facts.PythonModelExpr, i int, kw string) facts.PythonModelExpr {
	a, _ := arg(c, i, kw)
	return a
}

// sql adds the scope of the literal SQL an execute call runs.
func (w *scopeWalker) sql(c facts.PythonModelExpr) {
	for _, a := range c.Args {
		w.expr(a)
	}
	for _, k := range c.Keywords {
		w.expr(k.Value)
	}
	text, ok := w.r.sqlText(c)
	if !ok {
		w.sc.any("SQL that is not a literal")
		return
	}
	statements, failure := lexStatements([]byte(text))
	if failure != nil {
		w.sc.any("literal SQL the lexer cannot read")
		return
	}
	for _, st := range statements {
		w.r.statementScope(st, []byte(text), w.sc)
	}
}

// helper adds the scope of a call of a function the revision module
// defines (gate AI), one level: its body read with its parameters
// unknown.
func (w *scopeWalker) helper(c facts.PythonModelExpr) {
	r := w.r
	f, _ := r.helperFunction(c.Name)
	if f.Name == "" || f.Async || f.Decorated || f.Conditional {
		w.code("a call the pass does not read (" + c.Name + ")")
		return
	}
	if w.depth >= scopeHelperDepth || w.r.fnName == f.Name {
		w.code("a call of " + c.Name + " deeper than the functions the scope walker follows")
		return
	}
	saved := struct {
		local    map[string]alembicLocal
		shadowed map[string]bool
		bound    map[string]facts.PythonModelExpr
		fn       string
		aliases  map[string]string
		body     []facts.PythonAlembicStmt
		params   []string
	}{r.local, r.shadowed, r.bound, r.fnName, w.aliases, r.body, r.params}
	bound, locals := r.helperArgs(f, c)
	r.local, r.shadowed, r.bound, r.fnName, w.aliases = locals, map[string]bool{}, bound, f.Name, map[string]string{}
	r.body, r.params = f.Body, nil
	for _, p := range helperParamNames(f) {
		r.params = append(r.params, paramName(p))
		r.shadowed[paramName(p)] = true
	}
	assignedNames(f.Body, r.shadowed)
	w.depth++
	w.stmts(f.Body)
	w.depth--
	r.local, r.shadowed, r.bound, r.fnName, w.aliases, r.body, r.params = saved.local, saved.shadowed, saved.bound, saved.fn, saved.aliases, saved.body, saved.params
}

// local records an assignment of the bind, an inspector of it or the
// migration context inside a walked block (they change nothing).
func (w *scopeWalker) local(name string, c facts.PythonModelExpr) bool {
	r := w.r
	full := r.resolve(c.Name)
	switch {
	case c.Object != nil:
		return false
	case full == "alembic.op.get_bind" && len(c.Args) == 0:
		r.local[name] = alembicLocal{kind: "bind"}
	case full == "alembic.op.get_context" && len(c.Args) == 0:
		r.local[name] = alembicLocal{kind: "context"}
	case sqlaName(full, "inspect") && len(c.Args) == 1 && r.isBind(c.Args[0]):
		r.local[name] = alembicLocal{kind: "inspector"}
	default:
		if l, ok := r.valueLocal(c); ok {
			r.local[name] = l
			return true
		}
		return false
	}
	return true
}

// valueLocal reads a value the pass follows into a local (Revision 4):
// sa.text("<literal>") (kind sql: its text for an execute of the local)
// and a SQLAlchemy Enum constructor (kind enum: its create method runs
// CREATE TYPE only, sqlalchemy.Enum.create at 2.0).
func (r *alembicRun) valueLocal(c facts.PythonModelExpr) (alembicLocal, bool) {
	if c.Kind != "call" || c.Object != nil {
		return alembicLocal{}, false
	}
	full := r.resolve(c.Name)
	if sqlaName(full, "text") && len(c.Args) == 1 && len(c.Keywords) == 0 {
		if text, ok := litStr(r.substitute(c.Args[0])); ok {
			return alembicLocal{kind: "sql", text: text}, true
		}
	}
	if full == "sqlalchemy.Enum" || full == "sqlalchemy.types.Enum" || full == "sqlalchemy.dialects.postgresql.ENUM" {
		return alembicLocal{kind: "enum"}, true
	}
	return alembicLocal{}, false
}

// guardHelper reports a call of a guard helper of AL-C2's closed forms: an
// inspector read.
func (r *alembicRun) guardHelper(callee string) bool {
	h, file, ok := r.helper(callee)
	if !ok {
		return false
	}
	_, ok = r.helperForm(file, h)
	return ok
}

// statementScope adds the scope of one literal SQL statement.
func (r *alembicRun) statementScope(st statement, src []byte, sc *alembicScope) {
	toks := st.tokens
	if len(toks) == 0 {
		return
	}
	if why := r.sessionChange(st, src); why != "" {
		sc.any(why)
		sc.path = true
		return
	}
	first := ""
	if toks[0].kind == tokIdent {
		first = toks[0].value
	}
	switch first {
	case "insert", "update", "delete", "select", "analyze", "values", "with", "table":
		if (first == "select" || first == "with") && selectInto(toks) {
			break
		}
		if r.definesCode {
			sc.any("a data statement may run a function or trigger the set defined")
		}
		r.scopeCalls(r.unauditedCalls(toks), sc)
		return
	case "vacuum", "notify", "set", "reset", "comment", "grant", "revoke":
		a := analyze(st, src, r.functions, false)
		if a.class == classNoEffect && a.reason == "" {
			return
		}
	case "create":
		if t := r.indexTarget(toks); t != nil {
			r.mentionIndex(createdIndexName(toks), t)
			sc.add(t.q.name, scopeKeys)
			return
		}
		if t := r.statisticsTarget(toks); t != nil {
			sc.add(t.q.name, scopeAttrs)
			return
		}
	case "alter":
		if t := r.alterTableTarget(toks); t != nil {
			sc.add(t.q.name, scopeAny)
			alterLoss(toks, sc.lose(t.q.name))
			return
		}
	}
	if tables, ok := r.indexStatement(toks); ok {
		if tables == nil {
			if scopeKeys > sc.allLevel {
				sc.allLevel = scopeKeys
			}
			sc.lose("").allIndexes = true
		}
		for _, t := range tables {
			sc.add(t.q.name, scopeKeys)
			sc.lose(t.q.name).allIndexes = true
		}
		return
	}
	sc.any("literal SQL the pass does not apply while the dialect is unknown")
}

// sessionChange reports a literal SQL statement that may change where
// later unqualified names land (the SQL front end's U3 forms: SET or RESET
// of search_path, role or session authorization, SET SCHEMA, RESET ALL,
// DISCARD ALL, set_config of search_path) or how later SQL is lexed; ""
// otherwise. The setting lasts for the session: Alembic runs every
// revision of one invocation on one connection (MigrationContext.
// run_migrations at 1.18.5, 1.19.2 and 1.20.1), so it reaches the later
// revisions too, and SET LOCAL reaches the end of the transaction, which
// spans every revision unless transaction_per_migration is set.
func (r *alembicRun) sessionChange(st statement, src []byte) string {
	if len(st.tokens) == 0 || st.tokens[0].kind != tokIdent {
		return ""
	}
	switch st.tokens[0].value {
	case "set", "reset", "discard", "select", "values", "with", "table":
	default:
		return ""
	}
	a := analyze(st, src, r.functions, false)
	switch {
	case a.searchPath:
		return "a session statement that may change where later unqualified names land (" + a.reason + ")"
	case a.opaqueKind == "lexing_setting":
		return "a session statement that may change how later SQL is read (" + a.reason + ")"
	}
	return ""
}

// bindSQLMethods are the methods of the migration's connection that run
// SQL (SQLAlchemy 2.0 Connection.execute, scalar, scalars,
// exec_driver_sql).
var bindSQLMethods = map[string]bool{"execute": true, "scalar": true, "scalars": true, "exec_driver_sql": true}

// sqlText reads the SQL an execute call runs: its first argument, a
// literal (after the substitutions of AL-K4) or sa.text("<literal>").
func (r *alembicRun) sqlText(c facts.PythonModelExpr) (string, bool) {
	c = r.substitute(c)
	a, ok := arg(c, 0, "sqltext")
	if !ok {
		a, ok = arg(c, 0, "statement")
	}
	if !ok {
		return "", false
	}
	if text, lit := litStr(a); lit {
		return text, true
	}
	if a.Kind == "name" && r.local[a.Name].kind == "sql" {
		return r.local[a.Name].text, true
	}
	if a.Kind == "call" && a.Object != nil && a.Text == ".bindparams" {
		// sa.text("<literal>").bindparams(...): the same text, its
		// parameters bound (TextClause.bindparams runs no SQL).
		a = *a.Object
	}
	if a.Kind == "call" && sqlaName(r.resolve(a.Name), "text") && len(a.Args) == 1 && len(a.Keywords) == 0 {
		return litStr(r.substitute(a.Args[0]))
	}
	return "", false
}

// bindSQL reports a call that runs SQL on the migration's connection:
// op.get_bind().execute(...) (or scalar, scalars, exec_driver_sql), or the
// same method of a local bound to op.get_bind().
func (r *alembicRun) bindSQL(c facts.PythonModelExpr) bool {
	if c.Object != nil {
		return r.isBind(*c.Object) && bindSQLMethods[strings.TrimPrefix(c.Text, ".")]
	}
	first, method, ok := strings.Cut(c.Name, ".")
	return ok && r.local[first].kind == "bind" && bindSQLMethods[method]
}

// moduleLoggerCall reports a call of a logging method on a module-level
// logger: a name bound to logging.getLogger(...), or the module's import
// of a name logger (AL-C3, Revision 4).
func (r *alembicRun) moduleLoggerCall(c facts.PythonModelExpr) bool {
	obj, method, ok := strings.Cut(c.Name, ".")
	if !ok || strings.Contains(method, ".") || !logMethods[method] {
		return false
	}
	if _, bound := r.bound[obj]; bound || r.shadowed[obj] || r.local[obj].kind != "" {
		return false
	}
	b, bound := r.names[obj]
	if !bound || b.Count != 1 || !b.Stable || b.Guarded {
		return false
	}
	if b.Import != nil {
		return b.Imported == "logger"
	}
	return b.Value.Kind == "call" && loggerCall(r, b.Value)
}

// sqlaPure reports a SQLAlchemy (or SQLModel) callable that builds an
// expression, a type or metadata without running SQL: the constructors of
// pureConstructors, and a class of the public sqlalchemy or sqlmodel
// packages (a capitalised last segment: types, Column, Table, Enum, ...).
// sqlalchemy.event is excluded (a listener may run SQL later).
func sqlaPure(r *alembicRun, full string) bool {
	for _, n := range pureConstructors {
		if sqlaName(full, n) {
			return true
		}
	}
	if strings.HasPrefix(full, "sqlalchemy.func.") || sqlaExpressionFunctions[lastSegmentOf(full)] && (full == "sqlalchemy."+lastSegmentOf(full) || full == "sqlalchemy.sql."+lastSegmentOf(full) || full == "sqlalchemy.sql.expression."+lastSegmentOf(full)) {
		return true
	}
	if !strings.HasPrefix(full, "sqlalchemy.") && !strings.HasPrefix(full, "sqlmodel.") || strings.HasPrefix(full, "sqlalchemy.event.") {
		return false
	}
	last := lastSegmentOf(full)
	return last != "" && last[0] >= 'A' && last[0] <= 'Z'
}

// sqlaExpressionFunctions are the expression constructors of the public
// sqlalchemy namespace (sqlalchemy/sql/expression.py at 2.0): they build
// SQL expressions and run nothing.
var sqlaExpressionFunctions = map[string]bool{"false": true, "true": true, "null": true, "literal": true, "cast": true, "case": true, "exists": true, "not_": true, "and_": true, "or_": true, "tuple_": true, "type_coerce": true, "desc": true, "asc": true, "distinct": true, "extract": true, "between": true, "collate": true, "over": true, "within_group": true, "funcfilter": true, "union": true, "union_all": true, "intersect": true, "except_": true, "lateral": true, "outerjoin": true, "join": true, "values": true, "insert": true, "update": true, "delete": true, "select": true, "text": true, "column": true, "table": true, "literal_column": true, "bindparam": true, "nulls_first": true, "nulls_last": true, "all_": true, "any_": true}

// sqlaGenerative are the generative methods of SQLAlchemy constructs
// (TextClause, Select, Insert, Update, Delete, ...): they return a new
// construct and run no SQL.
var sqlaGenerative = map[string]bool{"bindparams": true, "columns": true, "where": true, "values": true, "returning": true, "order_by": true, "limit": true, "offset": true, "group_by": true, "having": true, "select_from": true, "join": true, "outerjoin": true, "label": true, "alias": true, "subquery": true, "cte": true, "scalar_subquery": true, "with_only_columns": true, "filter": true, "filter_by": true, "distinct": true}

// resultMethods read a SQLAlchemy Result (or CursorResult) the call before
// them returned: they fetch rows and run no SQL of their own.
var resultMethods = map[string]bool{"fetchall": true, "fetchone": true, "fetchmany": true, "first": true, "one": true, "one_or_none": true, "scalar": true, "scalar_one": true, "scalar_one_or_none": true, "scalars": true, "all": true, "mappings": true, "keys": true}

// scopePureBuiltins are builtins that compute from their arguments only
// (the scope walker's addition to pureMethods; a name the module or the
// function binds is not the builtin).
var scopePureBuiltins = map[string]bool{"range": true, "enumerate": true, "zip": true, "int": true, "float": true, "repr": true, "round": true, "abs": true, "sum": true, "reversed": true, "frozenset": true, "format": true}

func lastSegmentOf(name string) string {
	if i := strings.LastIndex(name, "."); i >= 0 {
		return name[i+1:]
	}
	return name
}

// fstringValue evaluates an f-string whose replacement fields are all
// literals, module constants (AL-K4) or names bound to literals (AL-C5
// loop targets, AL-C6 parameters): str values as they are, int literals
// written in plain decimal as their digits (Python's str of an int).
// False for any other field.
func (r *alembicRun) fstringValue(e facts.PythonModelExpr) (string, bool) {
	var b strings.Builder
	for _, p := range e.Args {
		v := r.substitute(p)
		switch {
		case v.Kind == "literal" && v.LitKind == "str":
			b.WriteString(v.Literal)
		case v.Kind == "literal" && v.LitKind == "int" && plainDecimal.MatchString(v.Literal):
			b.WriteString(v.Literal)
		default:
			return "", false
		}
	}
	return b.String(), true
}

var plainDecimal = regexp.MustCompile(`^-?(0|[1-9][0-9]*)$`)

// applyScope applies a refusal's scope: each named table partial at its
// level (a name not held may be a table the block created: the table list
// open), every held table at allLevel, and the whole set when the scope may
// touch a table the pass cannot name.
func (r *alembicRun) applyScope(sc alembicScope, why string) {
	if len(sc.assumed) > 0 && !sc.all && !sc.path {
		r.assumes["AL-A3"] = true
		r.appCalls = append(r.appCalls, fmt.Sprintf("%s:%d (%s)", r.m.file, r.line, strings.Join(sc.assumed, ", ")))
	}
	if sc.rebinds {
		r.openGlobals()
	}
	for _, n := range sc.mutates {
		switch r.local[n].kind {
		case "bind", "context", "logger", "inspector", "sql", "enum", "entity":
			// The pass reads nothing of them a call may change.
		default:
			delete(r.local, n)
		}
	}
	for _, why := range sc.opens {
		r.listOpen = append(r.listOpen, r.m.file+": "+why)
	}
	if sc.path {
		r.pathChanged(why + "; " + sc.why)
		return
	}
	if sc.all {
		r.setPartial(why + "; it may run an operation on a table the pass cannot name (" + sc.why + ")")
		return
	}
	names := make([]string, 0, len(sc.tables))
	for n := range sc.tables {
		names = append(names, n)
	}
	slices.Sort(names)
	for n, v := range sc.inval {
		if t := r.table(n, nil); t != nil {
			r.invalidate(t, v)
		}
	}
	if sc.allInval != nil {
		for _, t := range r.tables {
			r.invalidate(t, sc.allInval)
		}
	}
	for _, n := range names {
		t := r.table(n, nil)
		if t == nil {
			r.uncertain[n] = true
			r.listOpen = append(r.listOpen, fmt.Sprintf("%s: %s may create table %s", r.m.file, why, n))
			continue
		}
		text := why + "; its operations on this table are not applied"
		if v := sc.inval[n]; v != nil && v.dropped {
			text += ", so the table may have been dropped or renamed"
			r.mayBeGone[t], r.uncertain[n] = true, true
		}
		// Whether it alters the table is unknown: no alters edge (the
		// reason names the migration).
		r.partialAt(t, sc.tables[n], text)
		r.touch(n)
	}
	if sc.allLevel > 0 {
		for _, t := range slices.Clone(r.tables) {
			r.partialAt(t, sc.allLevel, why+"; it may change the "+levelWords(sc.allLevel)+" of a table it names by a computed name")
		}
	}
}

// partialAll makes every held table partial at a level (AL-C7): an index,
// constraint or attribute operation on a table the pass cannot name.
func (r *alembicRun) partialAll(level int, lost *alembicInval, text string) {
	r.applyScope(alembicScope{allLevel: level, allInval: lost}, text)
}

func (r *alembicRun) partialAt(t *table, level int, text string) {
	switch level {
	case scopeAttrs:
		r.partialAttrs(t, text)
	case scopeKeys:
		r.partialKeys(t, text)
	default:
		r.partial(t, text)
	}
}

func levelWords(level int) string {
	switch level {
	case scopeAttrs:
		return "column attributes"
	case scopeKeys:
		return "keys, indexes or column attributes"
	}
	return "columns"
}

// pathChanged applies a session statement that may change where later
// unqualified names land (AL-O8, Revision 4): every later operation's
// table is in an unknown schema, so the set is partial from here and the
// later operations of the set are not applied (the setting lasts for the
// rest of the invocation, which may span every later revision).
func (r *alembicRun) pathChanged(why string) {
	r.setPartial(why)
	r.pathUnknown = true
}

// autocommitBlock reports a with context (its text without spaces) that is
// the migration context's autocommit_block(): op.get_context().
// autocommit_block() or the method on a local bound to op.get_context().
func (r *alembicRun) autocommitBlock(norm string) bool {
	if head, ok := strings.CutSuffix(norm, ".get_context().autocommit_block()"); ok && r.resolve(head) == "alembic.op" {
		return true
	}
	head, ok := strings.CutSuffix(norm, ".autocommit_block()")
	return ok && r.local[head].kind == "context"
}

// fstringConstant evaluates a module constant bound to an f-string whose
// fields are themselves module constants or literals (AL-K4, Revision 4):
// the payload's one unconditional binding of the name; a constant that
// refers back to itself is not read.
func (r *alembicRun) fstringConstant(name string) (string, bool) {
	p := r.python[r.rev.file]
	if p == nil || p.Alembic == nil || r.evaluating[name] {
		return "", false
	}
	var found []facts.PythonAlembicBinding
	if r.globalsOpen {
		return "", false
	}
	for _, c := range p.Alembic.Constants {
		if c.Name == name {
			found = append(found, c)
		}
	}
	if len(found) != 1 || found[0].Conditional || found[0].Value.Kind != "fstring" {
		return "", false
	}
	if r.evaluating == nil {
		r.evaluating = map[string]bool{}
	}
	r.evaluating[name] = true
	defer delete(r.evaluating, name)
	// Module constants only: the function's bindings do not reach the
	// module's assignment.
	saved := r.bound
	r.bound = nil
	defer func() { r.bound = saved }()
	return r.fstringValue(found[0].Value)
}

// loggerValue reports a value that is a logging method of a module logger
// (logger.debug), or a conditional expression choosing between two such
// methods whose condition the walker scopes: calling the local it is bound
// to logs.
func (r *alembicRun) loggerValue(e facts.PythonModelExpr, w *scopeWalker) bool {
	switch {
	case e.Kind == "name":
		return r.moduleLoggerCall(facts.PythonModelExpr{Kind: "call", Name: e.Name})
	case e.Kind == "operator" && e.Name == "conditional_expression" && len(e.Args) == 3:
		if !r.loggerValue(e.Args[0], w) || !r.loggerValue(e.Args[2], w) {
			return false
		}
		w.expr(e.Args[1])
		return true
	}
	return false
}

func helperParamNames(f facts.PythonAlembicHelper) []string {
	if len(f.ParamNames) > 0 {
		return f.ParamNames
	}
	return f.Params
}

// helperArgs binds the arguments of a call of a module function the
// scope walker follows: a literal argument (after AL-K4) binds its
// parameter to the literal, a local the pass follows (the bind, an
// inspector, the context, a sql or enum local) passes on its kind; any
// other parameter, and one left to its default, stays unknown.
func (r *alembicRun) helperArgs(f facts.PythonAlembicHelper, c facts.PythonModelExpr) (map[string]facts.PythonModelExpr, map[string]alembicLocal) {
	bound, locals := map[string]facts.PythonModelExpr{}, map[string]alembicLocal{}
	var positional []string
	keyword := map[string]bool{}
	star := false
	for _, p := range helperParamNames(f) {
		switch {
		case p == "/" || p == "?" || strings.HasPrefix(p, "**"):
		case strings.HasPrefix(p, "*"):
			star = true
		default:
			name := strings.TrimSuffix(p, "=")
			keyword[name] = true
			if !star {
				positional = append(positional, name)
			}
		}
	}
	bind := func(name string, a facts.PythonModelExpr) {
		if v := r.substitute(a); literalTree(v) {
			bound[name] = v
			return
		}
		if n, none, ok := r.objectName(a); ok && !none {
			// op.f("<name>") is the name verbatim (AL-O5).
			bound[name] = facts.PythonModelExpr{Kind: "literal", LitKind: "str", Literal: n}
			return
		}
		if a.Kind == "name" {
			switch l := r.local[a.Name]; l.kind {
			case "bind", "inspector", "context", "sql", "enum", "logger":
				locals[name] = l
			}
		}
	}
	for i, a := range c.Args {
		if i < len(positional) {
			bind(positional[i], a)
		}
	}
	for _, k := range c.Keywords {
		if k.Name != "" && keyword[k.Name] {
			bind(k.Name, k.Value)
		}
	}
	return bound, locals
}

// unrollable reads a for statement the scope walker unrolls: an iterable
// written as a list or tuple, or a module tuple constant (one unconditional
// binding), whose elements all unpack into the target's names.
func (r *alembicRun) unrollable(st facts.PythonAlembicStmt) ([]facts.PythonModelExpr, []string, bool) {
	names, ok := loopTarget(st.Target)
	if !ok || st.Value == nil {
		return nil, nil, false
	}
	var elems []facts.PythonModelExpr
	switch v := st.Value; v.Kind {
	case "list", "tuple":
		elems = v.Args
	case "name":
		if _, ok := r.moduleName(v.Name); !ok {
			return nil, nil, false
		}
		p := r.python[r.rev.file]
		if p == nil || p.Alembic == nil {
			return nil, nil, false
		}
		var found []facts.PythonAlembicBinding
		for _, c := range p.Alembic.Constants {
			if c.Name == v.Name {
				found = append(found, c)
			}
		}
		if len(found) != 1 || found[0].Conditional || found[0].Value.Kind != "tuple" {
			return nil, nil, false
		}
		elems = found[0].Value.Args
	default:
		return nil, nil, false
	}
	for _, e := range elems {
		if len(names) > 1 && ((e.Kind != "tuple" && e.Kind != "list") || len(e.Args) != len(names)) {
			return nil, nil, false
		}
	}
	return elems, names, true
}
