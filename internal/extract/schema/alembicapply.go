package schema

import (
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// run applies the revisions of an ordered set in Alembic's order.
func (r *alembicRun) run() {
	r.readTouches()
	for _, rev := range r.set.order {
		r.enter(rev)
		if r.failed {
			// After a provable failure whether a revision ran is unknown.
			continue
		}
		r.counts[rev] = &alembicCounts{}
		r.revision(rev)
		r.forwardReferences()
		if r.afterRevision != nil {
			r.afterRevision(rev, r.tables, len(r.setReasons) > 0)
		}
	}
	r.parallelTables()
}

// enter starts reading a revision file: its module's names, and nothing
// known of its function's.
func (r *alembicRun) enter(rev *alembicRevision) {
	r.rev, r.m = rev, r.ms.migrationFor(rev.file)
	r.names = map[string]facts.PythonBinding{}
	if rev.module != nil {
		r.names = rev.module
	}
	r.local, r.bound, r.shadowed = map[string]alembicLocal{}, nil, map[string]bool{}
	r.body, r.params, r.globalsOpen, r.batch = nil, nil, false, nil
}

// upgradeUnread reports why the module's upgrade is not the last def (row
// AL-K2): another binding of the name, or code that rebinds module names.
func (r *alembicRevision) upgradeUnread() string {
	ups := r.payload.Upgrades
	if r.module != nil && r.module["upgrade"].Count != len(ups) {
		return "upgrade is also bound by a statement other than its def"
	}
	if why := r.otherwiseBound("upgrade"); why != "" {
		return why
	}
	if star, ok := r.module["*"]; ok && (star.Import == nil || star.Import.Span.StartLine > ups[len(ups)-1].Line) {
		return "a star import after upgrade() may rebind it"
	}
	for _, d := range r.payload.Dynamic {
		if d.What != "global" && d.Function != "downgrade" {
			return fmt.Sprintf("line %d uses %s, which may rebind the module's names", d.Line, d.What)
		}
	}
	return ""
}

// revision applies row AL-K2 to one revision file.
func (r *alembicRun) revision(rev *alembicRevision) {
	r.row = "AL-K2"
	r.at = byteSpan{}
	ups := rev.payload.Upgrades
	if len(ups) == 0 {
		r.setPartial("the revision defines no module-level upgrade(); alembic fails on it")
		return
	}
	last := -1
	for i, u := range ups {
		if !u.Conditional {
			last = i
		}
	}
	if last < 0 || last < len(ups)-1 {
		r.setPartial("upgrade() is defined inside a compound statement")
		return
	}
	if why := rev.upgradeUnread(); why != "" {
		r.setPartial(why + "; what upgrade() does is unknown")
		return
	}
	u := ups[last]
	r.at = r.span(u.Line, u.Line)
	switch {
	case u.Async:
		r.setPartial("upgrade() is an async def")
		return
	case u.Decorated:
		r.setPartial("upgrade() is decorated")
		return
	case u.Parameters > 0:
		r.setPartial("upgrade() takes parameters")
		return
	}
	r.set.rows["AL-K2"]++
	if r.scopeOf(rev.payload.Module, "").rebinds {
		// The module runs a call the pass does not read: a constant may be
		// rebound before upgrade() runs (AL-K4).
		r.globalsOpen = true
	}
	r.body = u.Body
	assignedNames(u.Body, r.shadowed)
	r.stopped, r.restAssumes = false, nil
	r.stmts(u.Body, "")
	r.stopped, r.restAssumes = false, nil
}

// stmts applies a statement list; batch is the as-name of an enclosing
// batch_alter_table block and batchTable its table.
func (r *alembicRun) stmts(list []facts.PythonAlembicStmt, batch string) {
	for i, st := range list {
		if r.failed || r.stopped {
			return
		}
		r.rest = append(r.rest, alembicRest{list: list[i+1:], batch: batch})
		r.stmt(st, batch)
		r.rest = r.rest[:len(r.rest)-1]
	}
}

// alembicBatch is an open batch_alter_table block.
type alembicBatch struct {
	table  string
	schema *string
	// recreate is set unless the block writes recreate="never": SQLite's
	// batch then makes a new table and copies the rows.
	recreate bool
	// renamed are the old and new names of the columns the block renamed
	// so far, each with the other; dropped those it dropped that a key,
	// index or foreign key used.
	renamed map[string][]string
	dropped map[string]bool
}

// valueCalls applies what evaluating expressions may change (AL-C7): a
// call in a returned value or in an argument of print or a log call runs
// as it would as a statement.
func (r *alembicRun) valueCalls(what, batch string, list ...facts.PythonModelExpr) {
	sc := r.walkScope(batch, false, func(w *scopeWalker) {
		for _, e := range list {
			w.expr(e)
		}
	})
	if sc.empty() {
		return
	}
	r.row = "AL-C7"
	r.set.rows["AL-C7"]++
	r.counts[r.rev].unread++
	r.applyScope(sc, what+" holds a call the pass does not apply")
}

// quietConstructor reports a constructor whose assignment is read without
// a scope of its own: a SQLAlchemy expression, type or text, or an
// alembic_utils entity.
func (r *alembicRun) quietConstructor(c facts.PythonModelExpr, full string) bool {
	if c.Object != nil {
		return false
	}
	if _, ok := r.valueLocal(c); ok {
		return true
	}
	return slices.ContainsFunc(pureConstructors, func(n string) bool { return sqlaName(full, n) }) || r.entityConstructor(c) != nil
}

func (r *alembicRun) stmt(st facts.PythonAlembicStmt, batch string) {
	r.at, r.line = r.span(st.Line, st.EndLine), st.Line
	if r.pathUnknown {
		// Where the operation's names land is unknown (AL-O8): not applied.
		r.counts[r.rev].unread++
		return
	}
	if st.Truncated {
		r.refuse(st, batch, "a statement nested deeper than the payload keeps")
		return
	}
	if why := r.unreadWrite(st); why != "" {
		r.refuse(st, batch, why)
		return
	}
	switch st.Kind {
	case "if", "for", "try", "with":
		// They end the names they bind themselves.
	default:
		defer r.end(st.Binds)
	}
	switch st.Kind {
	case "pass", "docstring":
		r.row = "AL-K2"
		r.set.rows["AL-K2"]++
	case "call":
		if st.Call == nil {
			r.refuse(st, batch, "a call the payload does not reduce")
			return
		}
		if r.helperCall(st, batch) {
			return
		}
		r.call(*st.Call, batch)
	case "for":
		r.forStmt(st, batch)
	case "assign":
		// A name that holds a literal takes the new literal; any other
		// value, and one an assumed branch gives, ends it.
		var value *facts.PythonModelExpr
		if _, had := r.bound[st.Target]; had && st.Value != nil && len(r.inferred) == 0 && len(r.restAssumes) == 0 {
			if v := r.substitute(*st.Value); literalTree(v) {
				value = &v
			}
		}
		r.assign(st, batch)
		delete(r.bound, st.Target)
		delete(r.batches, st.Target)
		if value != nil {
			delete(r.local, st.Target)
			r.bound[st.Target] = *value
		}
	case "with":
		r.with(st, batch)
	case "if":
		r.ifStmt(st, batch)
	case "try":
		r.tryStmt(st, batch)
	case "return":
		// upgrade() ends here: the statements after it do not run (AL-K2).
		// Its value is evaluated first: a call runs as a call statement does.
		switch {
		case st.Call != nil:
			run := st
			run.Kind, run.Value, run.Test = "call", nil, ""
			r.stmt(run, batch)
		case st.Value != nil && !r.readOnlyText(st.Test):
			r.valueCalls("a returned value", batch, *st.Value)
		}
		r.row = "AL-K2"
		r.set.rows["AL-K2"]++
		r.stopped = true
	case "other":
		if st.Detail == "raise_statement" {
			// Under AL-V2 no revision raised: a raise the reading reaches
			// contradicts the decisions that led to it.
			r.row = "AL-C1"
			r.set.rows["AL-C1"]++
			r.counts[r.rev].unread++
			r.setPartial("a raise statement in upgrade() is reached; the statements after it do not run")
			r.stopped = true
			return
		}
		if (st.Detail == "tuple_assignment" || st.Detail == "augmented_assignment") && st.Value != nil {
			if r.scopeOf([]facts.PythonAlembicStmt{st}, batch).empty() {
				// An assignment whose value changes nothing (AL-C7).
				r.row = "AL-C7"
				r.set.rows["AL-C7"]++
				r.end(writtenRoots(st))
				return
			}
			r.refuse(st, batch, "an assignment whose value the pass does not read")
			return
		}
		if !importStmt(st) {
			r.refuse(st, batch, fmt.Sprintf("a %s statement in upgrade()", st.Kind))
			return
		}
		r.row = "AL-K2"
		r.set.rows["AL-K2"]++
	default:
		r.refuse(st, batch, fmt.Sprintf("a %s statement in upgrade()", st.Kind))
	}
}

// pureConstructors build SQL expressions or metadata without running SQL.
var pureConstructors = []string{"table", "column", "text", "MetaData", "Table", "Column", "literal_column", "bindparam", "select", "update", "insert", "delete", "and_", "or_", "func", "String", "Integer", "Boolean"}

func (r *alembicRun) assign(st facts.PythonAlembicStmt, batch string) {
	r.row = "AL-K2"
	if r.reflectAssign(st) {
		return
	}
	if st.Call == nil {
		if st.Value != nil && (st.Value.Kind == "literal" || st.Value.Kind == "name" || literalTree(*st.Value)) {
			// A literal assignment (AL-K2): no schema effect.
			r.set.rows["AL-K2"]++
			delete(r.local, st.Target)
			return
		}
		if st.Value != nil && (st.Value.Kind == "other" || st.Value.Kind == "operator") && r.readOnlyText(st.Test) {
			// A comprehension over an inspector's reads: no schema effect;
			// the name's value is not followed.
			r.row = "AL-C1"
			r.set.rows["AL-C1"]++
			delete(r.local, st.Target)
			return
		}
		if st.Value != nil && r.scopeOf([]facts.PythonAlembicStmt{st}, batch).empty() {
			// A value whose every call the scope audit proves changes
			// nothing (an f-string, an operator over reads): no schema
			// effect; the name's value is not followed (AL-C7).
			r.row = "AL-C7"
			r.set.rows["AL-C7"]++
			delete(r.local, st.Target)
			return
		}
		r.refuse(st, batch, "an assignment whose value the pass does not read")
		return
	}
	c := *st.Call
	full := r.resolve(c.Name)
	switch {
	case full == "alembic.op.get_bind" && len(c.Args) == 0:
		r.row = "AL-C1"
		r.set.rows["AL-C1"]++
		r.local[st.Target] = alembicLocal{kind: "bind"}
		return
	case full == "alembic.op.get_context" && len(c.Args) == 0:
		// The migration context (AL-O9): its autocommit_block and as_sql
		// are read as op.get_context()'s (Revision 4).
		r.row = "AL-O9"
		r.set.rows["AL-O9"]++
		r.local[st.Target] = alembicLocal{kind: "context"}
		return
	case sqlaName(full, "inspect") && len(c.Args) == 1 && r.isBind(c.Args[0]):
		r.row = "AL-C1"
		r.set.rows["AL-C1"]++
		r.local[st.Target] = r.inspector()
		return
	case strings.HasSuffix(c.Name, ".get_table_names") && len(c.Args) == 0 && len(c.Keywords) == 0 && r.local[strings.TrimSuffix(c.Name, ".get_table_names")].kind == "inspector":
		r.row = "AL-C1"
		r.set.rows["AL-C1"]++
		l := r.local[strings.TrimSuffix(c.Name, ".get_table_names")]
		r.local[st.Target] = alembicLocal{kind: "tables", tables: l.tables, certain: l.certain, uncertain: l.uncertain}
		return
	}
	if r.quietConstructor(c, full) {
		// What its arguments run is accounted for; the constructor runs
		// nothing.
		r.argumentCalls(c, batch)
	}
	l, ok := r.valueLocal(c)
	delete(r.local, st.Target)
	if ok {
		// sa.text("<literal>") or an Enum constructor: no SQL runs; the
		// local is followed (Revision 4).
		r.row = "AL-K2"
		r.set.rows["AL-K2"]++
		r.local[st.Target] = l
		return
	}
	if e := r.entityConstructor(c); e != nil && r.alembicUtilsRead() {
		// An alembic_utils entity: its constructor runs no SQL (AL-U2).
		r.row = "AL-U2"
		r.set.rows["AL-U2"]++
		r.local[st.Target] = alembicLocal{kind: "entity", entity: e}
		return
	}
	for _, n := range pureConstructors {
		if sqlaName(full, n) {
			r.row = "AL-K2"
			r.set.rows["AL-K2"]++
			return
		}
	}
	if st.Test != "" && !strings.Contains(c.Name, ".") && pureMethods[c.Name] && !r.bindsName(c.Name) && r.readOnlyText(st.Test) {
		// A builtin over inspector reads and literals (AL-C1): no schema
		// effect; the name's value is not followed.
		r.row = "AL-C1"
		r.set.rows["AL-C1"]++
		return
	}
	// An operation whose result is bound still runs.
	r.call(c, batch)
}

var callSite = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_.]*)\s*\(`)

// pureMethods are methods of str, dict and list the inspector's results
// are read with.
var pureMethods = map[string]bool{"get": true, "lower": true, "upper": true, "startswith": true, "endswith": true, "strip": true, "keys": true, "values": true, "items": true, "len": true, "set": true, "list": true, "str": true, "sorted": true, "tuple": true, "dict": true,
	// Builtins that read their arguments only (AL-C1).
	"next": true, "isinstance": true, "any": true, "all": true, "min": true, "max": true, "bool": true}

// readOnlyText reports a value text whose every call is an inspector read
// (a local bound to sa.inspect of the bind) or a pure builtin or method.
func (r *alembicRun) readOnlyText(text string) bool {
	if text == "" {
		return true
	}
	if strings.Contains(text, ":=") || strings.Contains(text, "lambda") || strings.Contains(text, "op.") {
		return false
	}
	for _, m := range callSite.FindAllStringSubmatch(text, -1) {
		callee := m[1]
		first, method, dotted := strings.Cut(callee, ".")
		if dotted && r.local[first].kind == "inspector" && (strings.HasPrefix(method, "get_") || method == "has_table") && !strings.Contains(method, ".") {
			continue
		}
		last := callee
		if i := strings.LastIndex(callee, "."); i >= 0 {
			last = callee[i+1:]
		}
		if pureMethods[last] && (dotted || !r.bindsName(callee)) {
			continue
		}
		return false
	}
	return true
}

// bindsName reports a name the revision module or the function being read
// binds: such a name is not the builtin of that name.
func (r *alembicRun) bindsName(name string) bool {
	_, module := r.names[name]
	_, bound := r.bound[name]
	return module || bound || r.shadowed[name] || r.local[name].kind != ""
}

func literalTree(e facts.PythonModelExpr) bool {
	if e.Kind == "literal" {
		return true
	}
	if e.Kind != "list" && e.Kind != "tuple" {
		return false
	}
	for _, a := range e.Args {
		if !literalTree(a) {
			return false
		}
	}
	return true
}

// isBind reports op.get_bind() or a local bound to it.
func (r *alembicRun) isBind(e facts.PythonModelExpr) bool {
	if e.Kind == "name" && r.local[e.Name].kind == "bind" {
		return true
	}
	return e.Kind == "call" && len(e.Args) == 0 && r.resolve(e.Name) == "alembic.op.get_bind"
}

// inspector snapshots the held table names: an inspector caches what it
// read (SQLAlchemy reflection.cache), so its answers are the state when it
// first reads; the pass reads them only while the state still agrees.
func (r *alembicRun) inspector() alembicLocal {
	l := alembicLocal{kind: "inspector", tables: map[string]bool{}, certain: len(r.setReasons) == 0, uncertain: map[string]bool{}, snap: map[string]string{}}
	for n := range r.uncertain {
		l.uncertain[n] = true
	}
	for _, t := range r.tables {
		if t.q.schema == nil {
			l.tables[t.q.name] = true
			l.snap[t.q.name] = reflection(t)
		}
	}
	return l
}

func (r *alembicRun) heldNow(name string) bool {
	t := r.table(name, nil)
	return t != nil
}

// ifStmt applies AL-C1 and AL-C2: a condition the pass decides takes its
// branch; a decision that rests on AL-A1 makes the branch's records
// inferred, one under AL-V6 alone keeps them facts; any other if refuses.
func (r *alembicRun) ifStmt(st facts.PythonAlembicStmt, batch string) {
	r.row = "AL-C1"
	d := r.decide(st.Test)
	if !d.decided {
		r.refuse(st, batch, "an if statement whose condition the pass does not decide ("+st.Test+")")
		return
	}
	r.end(st.Binds)
	r.set.rows["AL-C1"]++
	branch := st.Else
	if d.value {
		branch = st.Body
	}
	inferred := false
	for _, id := range d.assumes {
		r.assumes[id] = true
		inferred = inferred || id == "AL-A1"
	}
	other := st.Body
	if d.value {
		other = st.Else
	}
	if inferred && exits(other) && !slices.Contains(r.restAssumes, "AL-A1") {
		// The branch not taken would end upgrade(): the statements after
		// this if run only because the guard took this branch.
		r.restAssumes = append(r.restAssumes, "AL-A1")
	}
	if !inferred {
		r.stmts(branch, batch)
		return
	}
	r.markNotTaken(other, batch, "AL-A1")
	r.inferring("AL-A1", func() { r.stmts(branch, batch) })
	r.end(boundNames(append(slices.Clone(st.Body), st.Else...)))
}

// with applies AL-O10 (batch_alter_table), the autocommit block (read as
// its body: Alembic commits around it and runs the body once) and refuses
// any other with.
func (r *alembicRun) with(st facts.PythonAlembicStmt, batch string) {
	norm := strings.ReplaceAll(st.Test, " ", "")
	if r.autocommitBlock(norm) {
		r.row = "AL-K2"
		r.set.rows["AL-K2"]++
		r.end(st.Binds)
		r.stmts(st.Body, batch)
		return
	}
	if st.Call == nil || r.resolve(st.Call.Name) != "alembic.op.batch_alter_table" || batch != "" {
		r.refuse(st, batch, "a with statement other than a batch block")
		return
	}
	r.row = "AL-O10"
	r.argumentCalls(*st.Call, batch)
	c := r.substitute(*st.Call)
	name, schema, ok := r.tableArg(c, 0, "table_name")
	if !ok || splat(c) || st.Target == "" || st.Target == "?" {
		r.set.rows["AL-O10"]++
		r.refuse(st, batch, "a batch block on a table name that is not a literal")
		return
	}
	r.set.rows["AL-O10"]++
	t := r.target(name, schema, "batch_alter_table")
	if t != nil {
		for _, k := range c.Keywords {
			switch k.Name {
			case "schema", "recreate":
			default:
				if !litNone(k.Value) {
					r.partial(t, "batch_alter_table option "+k.Name+" is not read")
				}
			}
		}
	}
	key := st.Target
	recreate := true
	if v, ok := keyword(c, "recreate"); ok {
		s, _ := litStr(v)
		recreate = s != "never"
	}
	if t != nil && recreate {
		if ops, adds := batchOperations(st.Body, key); adds > 0 && adds < ops {
			// A recreated table places an added column by the batch's own
			// rules (a batch that adds none copies the order).
			r.positionsUnknown[t] = true
		}
	}
	r.end(st.Binds)
	r.batches[key] = alembicBatch{table: name, schema: schema, recreate: recreate, renamed: map[string][]string{}, dropped: map[string]bool{}}
	r.stmts(st.Body, key)
	delete(r.batches, key)
}

// batchOperations counts the operations a batch block writes on its
// as-name, and its add_column ones.
func batchOperations(list []facts.PythonAlembicStmt, alias string) (ops, adds int) {
	for _, st := range list {
		if st.Call != nil {
			if method, ok := strings.CutPrefix(st.Call.Name, alias+"."); ok && method != "f" {
				ops++
				if method == "add_column" {
					adds++
				}
			}
		}
		for _, inner := range [][]facts.PythonAlembicStmt{st.Body, st.Else} {
			o, a := batchOperations(inner, alias)
			ops, adds = ops+o, adds+a
		}
	}
	return ops, adds
}

// refuse applies AL-C1's refusal to a statement the pass does not read: every
// table an operation inside may touch is partial, or the whole set when a
// name is computed or a helper runs.
func (r *alembicRun) refuse(st facts.PythonAlembicStmt, batch, why string) {
	// Whether its assignments ran is unknown.
	defer r.end(boundNames([]facts.PythonAlembicStmt{st}))
	r.row = "AL-C1"
	r.set.rows["AL-C1"]++
	r.counts[r.rev].unread++
	if exits([]facts.PythonAlembicStmt{st}) {
		// It may end upgrade() early: whether the statements after it run
		// is unknown. What it and they may change is partial (AL-C7).
		sc := r.scopeOf([]facts.PythonAlembicStmt{st}, batch)
		for _, rest := range r.rest {
			sc.merge(r.restScope(rest, st))
		}
		r.set.rows["AL-C7"]++
		r.applyScope(sc, why+"; it may end upgrade() early, so the statements after it are not applied")
		r.stopped = true
		return
	}
	var expected []string
	for _, n := range r.alteredNames([]facts.PythonAlembicStmt{st}, batch) {
		if r.table(n, nil) == nil {
			expected = append(expected, n)
		}
	}
	slices.Sort(expected)
	r.baseOutside(slices.Compact(expected))
	// What the statement may change, proven from its forms (AL-C7).
	r.set.rows["AL-C7"]++
	r.applyScope(r.scopeOf([]facts.PythonAlembicStmt{st}, batch), why)
}

// restScope is the scope of statements that may not run after st: the names
// st binds, and those an earlier round of a loop bound, are unknown there.
func (r *alembicRun) restScope(rest alembicRest, st facts.PythonAlembicStmt) alembicScope {
	local, bound, shadowed := r.local, r.bound, r.shadowed
	r.local, r.bound, r.shadowed = maps.Clone(local), maps.Clone(bound), maps.Clone(shadowed)
	batches := maps.Clone(r.batches)
	r.end(append(boundNames([]facts.PythonAlembicStmt{st}), rest.ends...))
	sc := r.scopeOf(rest.list, rest.batch)
	r.local, r.bound, r.shadowed, r.batches = local, bound, shadowed, batches
	return sc
}

// readOnly reports calls that cannot change the schema: inspector reads,
// op.get_bind, op.get_context, op.f and logging.
func (r *alembicRun) readOnly(c facts.PythonModelExpr) bool {
	full := r.resolve(c.Name)
	switch {
	case full == "alembic.op.get_bind", full == "alembic.op.get_context", full == "alembic.op.f", sqlaName(full, "inspect"):
		return true
	case c.Name == "print", strings.HasPrefix(full, "logging."):
		return true
	}
	first, method, ok := strings.Cut(c.Name, ".")
	if ok && r.local[first].kind == "inspector" && strings.HasPrefix(method, "get_") || ok && r.local[first].kind == "inspector" && method == "has_table" {
		return true
	}
	return false
}

// opTable is the literal table name an op method names ("" when it names
// none); ok is false when the name is computed or the method is unknown.
func (r *alembicRun) opTable(method string, c facts.PythonModelExpr) (string, bool) {
	at := map[string]struct {
		i  int
		kw string
	}{
		"create_table": {0, "table_name"}, "drop_table": {0, "table_name"}, "rename_table": {0, "old_table_name"},
		"add_column": {0, "table_name"}, "drop_column": {0, "table_name"}, "alter_column": {0, "table_name"},
		"create_index": {1, "table_name"}, "drop_index": {-1, "table_name"},
		"create_unique_constraint": {1, "table_name"}, "create_check_constraint": {1, "table_name"}, "create_primary_key": {1, "table_name"},
		"create_foreign_key": {1, "source_table"}, "drop_constraint": {1, "table_name"},
	}
	switch method {
	case "get_bind", "get_context", "f", "inline_literal", "bulk_insert":
		return "", true
	}
	pos, ok := at[method]
	if !ok {
		return "", false
	}
	n, _, lit := r.tableArg(c, pos.i, pos.kw)
	if !lit {
		return "", false
	}
	return n, true
}

// call applies one operation call (rows AL-O1..AL-O9, AL-U1, AL-D).
func (r *alembicRun) call(c facts.PythonModelExpr, batch string) {
	if strings.HasPrefix(r.resolve(c.Name), "alembic.op.") || batch != "" && strings.HasPrefix(c.Name, batch+".") {
		r.argumentCalls(c, batch)
	}
	c = r.substitute(c)
	full := r.resolve(c.Name)
	method := ""
	var table *alembicBatch
	switch {
	case strings.HasPrefix(full, "alembic.op."):
		method = strings.TrimPrefix(full, "alembic.op.")
	case batch != "" && strings.HasPrefix(c.Name, batch+".") && r.batches[batch].table != "":
		method = strings.TrimPrefix(c.Name, batch+".")
		b := r.batches[batch]
		table = &b
		r.batch = table
		defer func() { r.batch = nil }()
	default:
		if r.readOnly(c) {
			args := slices.Clone(c.Args)
			for _, k := range c.Keywords {
				args = append(args, k.Value)
			}
			r.valueCalls("an argument of "+c.Name, batch, args...)
			r.row = "AL-K2"
			r.set.rows["AL-K2"]++
			return
		}
		if r.bindSQL(c) {
			// SQL the migration's connection runs: read as op.execute
			// (AL-O8, Revision 4).
			r.row = "AL-O8"
			r.set.rows["AL-O8"]++
			r.execute(c)
			return
		}
		// A call the pass does not read: what it may change, proven from
		// its form (AL-C7); none for the audited calls that cannot reach
		// the connection.
		r.row = "AL-C7"
		r.set.rows["AL-C7"]++
		sc := r.scopeOf([]facts.PythonAlembicStmt{{Kind: "call", Call: &c, Line: 1, EndLine: 1}}, batch)
		if sc.empty() {
			return
		}
		r.counts[r.rev].unread++
		name := c.Name
		if c.Object != nil {
			name = "a method of a call's result (" + strings.TrimPrefix(c.Text, ".") + ")"
		}
		r.applyScope(sc, "a call the pass does not read ("+name+")")
		return
	}
	if strings.Contains(method, ".") {
		r.row = "AL-U1"
		r.set.rows["AL-U1"]++
		r.counts[r.rev].unread++
		r.openGlobals()
		r.setPartial("op." + method + " is not an audited operation")
		return
	}
	entry, audited := alembicAudit[method]
	row := entry.Row
	if !audited {
		row = "AL-U1"
		if alembicUtilsOps[method] && table == nil && r.alembicUtilsRead() {
			row = "AL-U2"
		}
	}
	if table != nil && !strings.Contains(entry.On, "B") {
		row = "AL-D"
	}
	r.row = row
	r.set.rows[row]++
	if splat(c) {
		r.counts[r.rev].unread++
		r.setPartial("op." + method + " with **keyword arguments")
		return
	}
	if table != nil {
		c = batchCall(method, c, *table)
	}
	r.counts[r.rev].operations++
	if len(r.restAssumes) > 0 && len(r.inferred) == 0 {
		r.counts[r.rev].inferred++
	}
	if method != "create_table" && row != "AL-O8" && row != "AL-U2" {
		// A default, check or index expression the operation evaluates on
		// existing rows may run a function the set defined (AL-O11).
		if fn := r.runsDefined(c); fn != "" {
			r.setPartial("op." + method + " may run function " + fn + ", which the set defined, on existing rows; the function may change the schema")
			return
		}
	}
	if ids := r.inferenceIDs(); len(ids) > 0 {
		before := r.factsNow()
		defer func() { r.markChanges(before, ids) }()
	}
	if table != nil && r.batchRenamed(method, c) {
		return
	}
	switch row {
	case "AL-O1":
		r.createTable(c)
	case "AL-O2":
		r.dropOrRename(method, c)
	case "AL-O3":
		r.column(method, c)
	case "AL-O4":
		r.alterColumn(c)
	case "AL-O5":
		r.indexOp(method, c)
	case "AL-O6":
		r.constraint(method, c)
	case "AL-O7":
		r.dropConstraint(c)
	case "AL-O8":
		r.execute(c)
	case "AL-U2":
		r.entityOp(method, c)
	case "AL-O9", "AL-C1":
		// No schema fact: bulk_insert writes rows, get_context and
		// get_bind read, inline_literal renders a value.
		if method == "bulk_insert" {
			r.dataStatement("op.bulk_insert")
			r.functionCalls("op.bulk_insert", c)
		}
	default:
		r.counts[r.rev].operations--
		r.counts[r.rev].unread++
		what := "op." + method
		if row == "AL-U1" {
			r.openGlobals()
			r.setPartial(what + " is a registered plug-in or proxy whose effect is not read")
		} else {
			r.setPartial(what + " is not read")
		}
	}
}

// batchCall turns a batch operation into the plain operation on the batch's
// table (AL-O10, F8): the table argument is inserted where the op form has it.
func batchCall(method string, c facts.PythonModelExpr, b alembicBatch) facts.PythonModelExpr {
	lit := facts.PythonModelExpr{Kind: "literal", LitKind: "str", Literal: b.table}
	insert := func(i int) {
		args := append([]facts.PythonModelExpr{}, c.Args[:min(i, len(c.Args))]...)
		args = append(args, lit)
		if i < len(c.Args) {
			args = append(args, c.Args[i:]...)
		}
		c.Args = args
	}
	switch method {
	case "add_column", "drop_column", "alter_column":
		insert(0)
	case "create_index", "create_unique_constraint", "create_check_constraint", "create_primary_key", "create_foreign_key", "drop_constraint":
		insert(1)
	case "drop_index":
		c.Keywords = append(append([]facts.PythonModelKeyword{}, c.Keywords...), facts.PythonModelKeyword{Name: "table_name", Value: lit})
	}
	if b.schema != nil {
		c.Keywords = append(append([]facts.PythonModelKeyword{}, c.Keywords...), facts.PythonModelKeyword{Name: "schema", Value: facts.PythonModelExpr{Kind: "literal", LitKind: "str", Literal: *b.schema}})
	}
	return c
}
