package schema

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// dialectKeyword reports a dialect-specific keyword (mysql_engine,
// postgresql_using, ...): it carries no dialect-independent fact.
func dialectKeyword(name string) bool {
	for _, p := range []string{"mysql_", "mariadb_", "postgresql_", "sqlite_", "mssql_", "oracle_"} {
		if strings.HasPrefix(name, p) {
			return true
		}
	}
	return false
}

// createTable applies AL-O1.
func (r *alembicRun) createTable(c facts.PythonModelExpr) {
	name, schema, ok := r.tableArg(c, 0, "table_name")
	if !ok {
		r.setPartial("create_table with a table name that is not a literal")
		return
	}
	ifNotExists := false
	var extra []string
	for _, k := range c.Keywords {
		switch {
		case k.Name == "schema", k.Name == "table_name", k.Name == "comment", k.Name == "info", dialectKeyword(k.Name):
		case k.Name == "if_not_exists":
			ifNotExists, _ = litBool(k.Value)
		default:
			extra = append(extra, k.Name)
		}
	}
	r.touch(name)
	if ifNotExists && r.contested(name) {
		r.contest(name, "create_table with if_not_exists")
		return
	}
	r.replaceGone(name, schema, ifNotExists)
	if old := r.table(name, schema); old != nil {
		if ifNotExists {
			// Skipped where the table exists (AL-C1's inferred tier), but
			// Alembic still creates the indexes of its Columns.
			r.assumes["AL-A1"] = true
			for _, a := range c.Args[1:] {
				if v, ok := keyword(a, "index"); a.Kind == "call" && ok && !litNone(v) {
					if b, lit := litBool(v); !lit || b {
						r.mentionIndex("", old)
						r.alter(old)
						r.partialKeys(old, "create_table "+name+" with if_not_exists of a held table: alembic still creates the indexes its columns ask for")
						break
					}
				}
			}
			return
		}
		r.failOn(name, fmt.Sprintf("create_table %s: the set already holds a table of that name", name))
		return
	}
	t := &table{q: qname{name: name, schema: schema}, file: r.m.file, span: r.at, creator: r.m}
	r.tables = append(r.tables, t)
	if r.uncertain[name] {
		delete(r.uncertain, name)
		if !ifNotExists {
			r.partial(t, "an earlier statement the pass does not read may have created this table, so this create may fail")
		} else {
			r.partial(t, "an earlier statement the pass does not read may have created this table, so this create may be skipped")
		}
	}
	if ifNotExists {
		r.assumes["AL-A1"] = true
		r.markWith(t, "AL-A1")
	}
	r.mark(t)
	for _, k := range extra {
		r.partial(t, "create_table keyword "+k+" is not read")
	}
	var pkCols []string
	var pkName *string
	pkWritten := ""
	pkConstraint := false
	var pkFromColumns []*column
	for _, a := range c.Args[1:] {
		full := r.resolve(a.Name)
		switch {
		case a.Kind == "call" && sqlaName(full, "Column"):
			spec, why := r.alembicColumn(a)
			if why != "" {
				r.partial(t, why)
				continue
			}
			if t.column(spec.name) != nil {
				r.partial(t, "column "+spec.name+" is written twice")
				continue
			}
			col := r.addColumn(t, spec)
			if spec.unread != "" {
				r.partialKeys(t, "column "+spec.name+": "+spec.unread)
			}
			if spec.primaryKey {
				pkFromColumns = append(pkFromColumns, col)
			}
			if spec.unique && !spec.index {
				// With index=True SQLAlchemy makes one unique index and no
				// constraint.
				t.uniques = append(t.uniques, &key{cols: []*column{col}})
			}
			if spec.index {
				r.addIndex(t, nil, []*column{col}, spec.unique)
			}
			for _, fk := range spec.fks {
				r.pendingFK(t, fk, []*column{col})
			}
		case a.Kind == "call" && sqlaName(full, "PrimaryKeyConstraint"):
			cols, nm, wrote, ok := r.constraintColumns("pk", a)
			if !ok {
				r.partialKeys(t, "a PrimaryKeyConstraint the pass does not read")
				continue
			}
			pkConstraint, pkCols, pkName, pkWritten = true, cols, nm, wrote
		case a.Kind == "call" && sqlaName(full, "UniqueConstraint"):
			cols, nm, wrote, ok := r.constraintColumns("uq", a)
			held := columnsNamed(t, cols)
			if !ok || held == nil {
				r.partialKeys(t, "a UniqueConstraint the pass does not read")
				continue
			}
			t.uniques = append(t.uniques, r.newKey(nm, wrote, held))
		case a.Kind == "call" && sqlaName(full, "ForeignKeyConstraint"):
			ref, ok := r.fkConstraint(a)
			held := columnsNamed(t, ref.local)
			if !ok || held == nil {
				r.partialKeys(t, "a ForeignKeyConstraint the pass does not read")
				continue
			}
			r.pendingFK(t, ref, held)
		case a.Kind == "call" && sqlaName(full, "CheckConstraint"):
			// CHECK constraints are not claimed; a literal name is kept so a
			// later drop_constraint of it is read.
			if v, ok := keyword(a, "name"); ok {
				if s, verbatim, none, lit := r.objectNameForm(v); lit && !none {
					r.addCheck(t, s, verbatim)
				}
			}
		default:
			r.partial(t, "a create_table argument the pass does not read")
		}
	}
	switch {
	case pkConstraint && len(pkFromColumns) > 0:
		r.partialKeys(t, "both column primary_key flags and a PrimaryKeyConstraint are written")
	case pkConstraint:
		cols := columnsNamed(t, pkCols)
		if cols == nil {
			r.partialKeys(t, "the PrimaryKeyConstraint names a column the table does not have")
			break
		}
		t.primaryKey = r.newKey(pkName, pkWritten, cols)
		for _, col := range cols {
			r.claim(col, "primary_key")
			// Nullability of a key column not flagged primary_key depends on
			// the dialect when nullable= is not written (F1).
			if v, ok := r.columnKeyword(c, col.name, "nullable"); !ok || v.Kind != "literal" {
				r.info(col).nullUnknown = true
			}
		}
	case len(pkFromColumns) > 0:
		t.primaryKey = &key{cols: pkFromColumns}
		for _, col := range pkFromColumns {
			r.claim(col, "primary_key")
		}
	}
	r.sameKeys(t)
}

// sameKeys drops a unique key of a create_table that repeats another over
// the same columns: a database keeps one, under the written name. Two
// written names, or a unique key over the primary key's columns, stay two
// on one dialect and become one on another.
func (r *alembicRun) sameKeys(t *table) {
	written := func(k *key) bool { return k.name != nil || r.written[k] != "" }
	var kept []*key
	for _, k := range t.uniques {
		if t.primaryKey != nil && slices.Equal(t.primaryKey.cols, k.cols) {
			r.partialKeys(t, "a unique constraint over the primary key's columns, which one dialect keeps and another drops")
			t.keysUnknown = true
		}
		i := slices.IndexFunc(kept, func(o *key) bool { return slices.Equal(o.cols, k.cols) })
		switch {
		case i < 0:
			kept = append(kept, k)
		case written(kept[i]) && written(k):
			r.partialKeys(t, "two named unique constraints over the same columns, of which a dialect may keep one")
			t.keysUnknown = true
		case written(k):
			kept[i] = k
		}
	}
	t.uniques = kept
}

// columnKeyword finds a keyword of the Column(...) of the given name in a
// create_table call.
func (r *alembicRun) columnKeyword(c facts.PythonModelExpr, name, kw string) (facts.PythonModelExpr, bool) {
	for _, a := range c.Args[1:] {
		if a.Kind == "call" && sqlaName(r.resolve(a.Name), "Column") && len(a.Args) > 0 {
			if n, ok := litStr(a.Args[0]); ok && n == name {
				return keyword(a, kw)
			}
		}
	}
	return facts.PythonModelExpr{}, false
}

// constraintColumns reads PrimaryKeyConstraint/UniqueConstraint("a", "b",
// name=...) of a naming-convention kind: the columns, the claimed name (nil
// when none is written or a convention may rewrite it) and the written one.
func (r *alembicRun) constraintColumns(kind string, a facts.PythonModelExpr) ([]string, *string, string, bool) {
	var cols []string
	for _, x := range a.Args {
		s, ok := litStr(x)
		if !ok {
			return nil, nil, "", false
		}
		cols = append(cols, s)
	}
	var name *string
	written := ""
	for _, k := range a.Keywords {
		switch {
		case k.Name == "name":
			// A literal or op.f("<name>"), taken verbatim (AL-O5).
			s, verbatim, none, ok := r.objectNameForm(k.Value)
			if !ok {
				return nil, nil, "", false
			}
			if !none {
				name, written = r.claimName(kind, s, verbatim), s
			}
		case k.Name == "info", k.Name == "comment", dialectKeyword(k.Name):
		default:
			return nil, nil, "", false
		}
	}
	return cols, name, written, len(cols) > 0
}

// fkConstraint reads ForeignKeyConstraint(["a"], ["t.id"], name=, ondelete=).
func (r *alembicRun) fkConstraint(a facts.PythonModelExpr) (referenceDef, bool) {
	var ref referenceDef
	if len(a.Args) != 2 {
		return ref, false
	}
	local, ok1 := litStrs(a.Args[0])
	targets, ok2 := litStrs(a.Args[1])
	if !ok1 || !ok2 || len(local) == 0 || len(local) != len(targets) {
		return ref, false
	}
	var tbl qname
	for i, tg := range targets {
		parts := strings.Split(tg, ".")
		if len(parts) < 2 || len(parts) > 3 {
			return ref, false
		}
		q := qname{name: parts[len(parts)-2]}
		if len(parts) == 3 {
			q.schema = &parts[0]
		}
		if i > 0 && (q.name != tbl.name || !sameSchema(q.schema, tbl.schema)) {
			return ref, false
		}
		tbl = q
		ref.columns = append(ref.columns, parts[len(parts)-1])
	}
	ref.local, ref.table = local, tbl
	return ref, r.fkOptions(a, &ref)
}

// alembicPending is a foreign key whose target resolves at the end of its
// revision (an inline key may name a table created later, F9).
type alembicPending struct {
	fk   *foreignKey
	held bool
}

// pendingFK records a foreign key and whether its target was held when the
// operation ran.
func (r *alembicRun) pendingFK(t *table, ref referenceDef, cols []*column) {
	r.addForeignKey(t, ref, cols)
	fk := t.foreignKeys[len(t.foreignKeys)-1]
	r.pending = append(r.pending, alembicPending{fk: fk, held: r.table(ref.table.name, ref.table.schema) != nil})
}

// forwardReferences resolves the revision's foreign keys: a target created
// later in the same revision is reported (Postgres refuses it, F9; under
// AL-V2 the database is one that accepts it).
func (r *alembicRun) forwardReferences() {
	for _, p := range r.pending {
		fk := p.fk
		owner := r.owner(fk)
		target := r.table(fk.written.table.name, fk.written.table.schema)
		switch {
		case owner == nil, fk.table != nil:
		case target == nil:
			fk.why = "the set does not hold table " + fk.written.table.String()
		default:
			cols := columnsNamed(target, fk.written.columns)
			if cols == nil {
				fk.why = "table " + target.q.name + " has no column " + strings.Join(fk.written.columns, ", ")
				break
			}
			fk.table, fk.columns = target, cols
			if !p.held && target != owner {
				r.forwardReference(fk, target)
			}
		}
	}
	r.pending = nil
}

// settle resolves the revision's foreign keys that the state holds the
// target of now: a later rename in the same revision moves the reference
// with its column.
func (r *alembicRun) settle() {
	for _, p := range r.pending {
		if p.fk.table != nil {
			continue
		}
		target := r.table(p.fk.written.table.name, p.fk.written.table.schema)
		if target == nil {
			continue
		}
		if cols := columnsNamed(target, p.fk.written.columns); cols != nil {
			if !p.held && target != r.owner(p.fk) {
				r.forwardReference(p.fk, target)
			}
			p.fk.table, p.fk.columns = target, cols
		}
	}
}

// forwardReference reports a foreign key whose target the revision creates
// after it (F9).
func (r *alembicRun) forwardReference(fk *foreignKey, target *table) {
	r.m.position(0)
	r.ms.diagnostic(r.m, fk.span, "info", "schema_migration_failure", fmt.Sprintf("the foreign key to %s is created before that table in the same revision: Postgres refuses it, other dialects accept it; under AL-V2 the database is one that accepts it", target.q.name))
}

func (r *alembicRun) owner(fk *foreignKey) *table {
	for _, t := range r.tables {
		if slices.Contains(t.foreignKeys, fk) {
			return t
		}
	}
	return nil
}

// incoming are the foreign keys of other tables that reference t (or one of
// cols when cols is not nil).
func (r *alembicRun) incoming(t *table, cols []*column) []*table {
	var out []*table
	for _, o := range r.tables {
		if o == t {
			continue
		}
		for _, fk := range o.foreignKeys {
			target := fk.table
			if target == nil && fk.written.table.name == t.q.name {
				target = t
			}
			if target != t {
				continue
			}
			if cols == nil || slices.ContainsFunc(fk.columns, func(c *column) bool { return slices.Contains(cols, c) }) || fk.table == nil && slices.ContainsFunc(cols, func(c *column) bool { return slices.Contains(fk.written.columns, c.name) }) {
				out = append(out, o)
				break
			}
		}
	}
	return out
}

// dropOrRename applies AL-O2.
func (r *alembicRun) dropOrRename(method string, c facts.PythonModelExpr) {
	kw := "table_name"
	if method == "rename_table" {
		kw = "old_table_name"
	}
	name, schema, ok := r.tableArg(c, 0, kw)
	if !ok {
		r.setPartial(method + " with a table name that is not a literal: every table of the set may change")
		return
	}
	r.touch(name)
	if v, ok := keyword(c, "if_exists"); ok && method == "drop_table" {
		if b, lit := litBool(v); lit && b && r.table(name, schema) == nil {
			// Skipped where no table of the name exists.
			if !r.uncertain[name] && r.contested(name) {
				r.contest(name, "drop_table with if_exists")
			}
			r.assumes["AL-A1"] = true
			return
		}
	}
	t := r.target(name, schema, method)
	if t == nil {
		return
	}
	r.settle()
	if method == "drop_table" {
		if r.contested(name) {
			r.listOpen = append(r.listOpen, r.m.file+": drop_table "+name+" may run before another revision creates the table"+contestedText)
		}
		for k := range c.Keywords {
			n := c.Keywords[k].Name
			if n == "if_exists" {
				if _, lit := litBool(c.Keywords[k].Value); lit {
					continue
				}
			}
			if n != "schema" && n != "table_name" && !dialectKeyword(n) {
				r.partial(t, "drop_table keyword "+n+" is not read")
				return
			}
		}
		for _, o := range r.incoming(t, nil) {
			// Postgres refuses the drop while a foreign key references the
			// table; SQLite drops it: the outcome depends on the dialect.
			r.partialKeys(o, "drop_table "+name+": a foreign key of this table references it, and whether the drop succeeds depends on the dialect")
			r.alter(o)
		}
		r.tables = slices.DeleteFunc(r.tables, func(x *table) bool { return x == t })
		return
	}
	newArg, ok := arg(c, 1, "new_table_name")
	newName, lit := litStr(newArg)
	if !ok || !lit {
		r.setPartial("rename_table to a name that is not a literal: every table of the set may change")
		return
	}
	r.touch(newName)
	r.replaceGone(newName, schema, false)
	if r.table(newName, schema) != nil {
		r.failOn(newName, fmt.Sprintf("rename_table %s to %s: the set already holds a table of that name", name, newName))
		return
	}
	t.previousNames = append(t.previousNames, t.q.name)
	t.q.name = newName
	r.alter(t)
	r.mark(t)
}

// replaceGone drops a held table a statement the pass did not apply may have
// dropped or renamed, when the revision makes a table of its name: under
// AL-V2 that operation succeeded, so the old table was gone. maybe is set
// for a create that is skipped where the table still exists.
func (r *alembicRun) replaceGone(name string, schema *string, maybe bool) {
	t := r.table(name, schema)
	if t == nil || maybe || !r.mayBeGone[t] && len(r.setReasons) == 0 {
		return
	}
	r.tables = slices.DeleteFunc(r.tables, func(x *table) bool { return x == t })
	delete(r.uncertain, name)
}

// column applies AL-O3 (add_column, drop_column).
func (r *alembicRun) column(method string, c facts.PythonModelExpr) {
	name, schema, ok := r.tableArg(c, 0, "table_name")
	if !ok {
		r.setPartial(method + " on a table name that is not a literal: every table of the set may change")
		return
	}
	t := r.target(name, schema, method)
	if t == nil {
		return
	}
	r.alter(t)
	if method == "add_column" {
		a, ok := arg(c, 1, "column")
		if !ok {
			r.partial(t, "add_column without a column")
			return
		}
		spec, why := r.alembicColumn(a)
		if why != "" {
			r.partial(t, "add_column: "+why)
			return
		}
		for _, k := range c.Keywords {
			if k.Name != "schema" && k.Name != "table_name" && k.Name != "column" && !litNone(k.Value) && !(k.Value.Kind == "literal" && k.Value.Literal == "False") {
				r.partial(t, "add_column keyword "+k.Name+" is not read; column "+spec.name+" may differ")
			}
		}
		if v, ok := keyword(c, "if_not_exists"); ok && t.column(spec.name) != nil {
			if b, lit := litBool(v); !lit || b {
				// Skipped where the column exists (the keyword already made
				// the table partial).
				return
			}
		}
		if old := t.column(spec.name); old != nil && r.info(old).existUnknown {
			// A statement the pass did not apply may have dropped it: the
			// add replaces it (AL-C7).
			t.columns = slices.DeleteFunc(t.columns, func(c *column) bool { return c == old })
		} else if old != nil {
			r.failOn(name, fmt.Sprintf("add_column %s.%s: the table already has that column", name, spec.name))
			return
		}
		col := r.addColumn(t, spec)
		if spec.unread != "" {
			r.partialKeys(t, "column "+spec.name+": "+spec.unread)
		}
		if spec.primaryKey || spec.unique || spec.index || len(spec.fks) > 0 {
			// Alembic adds these with further statements whose support
			// depends on the dialect (SQLite has no ALTER of constraints).
			r.partialKeys(t, "add_column of "+spec.name+" with a key, index or foreign key flag, which the pass does not read")
		}
		if r.batch != nil && r.batch.recreate && r.batch.dropped[spec.name] {
			// Where the batch recreates the table, a key of the dropped
			// column finds the new one by its name and stays (AL-O10).
			r.info(col).refsUnknown = true
			t.keysUnknown = true
			r.row = "AL-O10"
			r.partialKeys(t, "add_column "+spec.name+" after the batch block dropped a column of that name: where the batch recreates the table (SQLite) its keys and indexes stay on the new column")
		}
		return
	}
	a, ok := arg(c, 1, "column_name")
	colName, lit := litStr(a)
	if !ok || !lit {
		r.invalidate(t, &alembicInval{allCols: true})
		r.partial(t, "drop_column of a column name that is not a literal")
		return
	}
	col := t.column(colName)
	if v, ok := keyword(c, "if_exists"); ok && col == nil {
		if b, lit := litBool(v); lit && b && !r.contested(name) {
			// Skipped where the table has no such column.
			r.assumes["AL-A1"] = true
			return
		} else if !lit || b {
			r.partial(t, "drop_column with if_exists of a column the pass does not hold")
			return
		}
	}
	if col == nil {
		if len(t.reasons) == 0 && len(r.setReasons) == 0 {
			r.failOn(name, fmt.Sprintf("drop_column %s.%s: the table has no such column", name, colName))
		}
		return
	}
	r.dropColumn(t, col)
}

// dropColumn removes a column with the dependents every dialect on which the
// drop succeeds removes with it (single-column keys, indexes and foreign
// keys); a multi-column dependent or a foreign key of another table that
// references it makes the outcome dialect-dependent.
func (r *alembicRun) dropColumn(t *table, col *column) {
	if r.batch != nil && (inPrimaryKey(t, col) || slices.ContainsFunc(t.uniques, func(k *key) bool { return slices.Contains(k.cols, col) }) ||
		slices.ContainsFunc(t.indexes, func(ix *index) bool { return slices.Contains(ix.columns, col) }) ||
		slices.ContainsFunc(t.foreignKeys, func(fk *foreignKey) bool { return slices.Contains(fk.local, col) })) {
		r.batch.dropped[col.name] = true
	}
	multi := false
	if t.primaryKey != nil && slices.Contains(t.primaryKey.cols, col) {
		if len(t.primaryKey.cols) > 1 {
			multi = true
		}
		t.primaryKey = nil
	}
	t.uniques = slices.DeleteFunc(t.uniques, func(k *key) bool {
		if slices.Contains(k.cols, col) {
			multi = multi || len(k.cols) > 1
			return true
		}
		return false
	})
	t.indexes = slices.DeleteFunc(t.indexes, func(ix *index) bool {
		if slices.Contains(ix.columns, col) {
			multi = multi || len(ix.columns) > 1
			return true
		}
		return false
	})
	t.foreignKeys = slices.DeleteFunc(t.foreignKeys, func(fk *foreignKey) bool {
		if slices.Contains(fk.local, col) {
			multi = multi || len(fk.local) > 1
			for _, c := range fk.local {
				r.info(c).refsUnknown = true
			}
			return true
		}
		return false
	})
	if multi {
		r.partialKeys(t, "drop_column "+col.name+": a key, index or foreign key over several columns uses it, and what remains depends on the dialect")
	}
	for _, o := range r.incoming(t, []*column{col}) {
		r.partialKeys(o, "drop_column "+t.q.name+"."+col.name+": a foreign key of this table references it, and the outcome depends on the dialect")
		r.partialKeys(t, "drop_column "+col.name+": a foreign key of another table references it, and the outcome depends on the dialect")
		r.alter(o)
	}
	t.columns = slices.DeleteFunc(t.columns, func(c *column) bool { return c == col })
}

// alterColumn applies AL-O4.
func (r *alembicRun) alterColumn(c facts.PythonModelExpr) {
	name, schema, ok := r.tableArg(c, 0, "table_name")
	if !ok {
		if _, renamed := keyword(c, "new_column_name"); renamed {
			r.setPartial("alter_column on a table name that is not a literal: every table of the set may change")
			return
		}
		// Column attributes of a table the pass cannot name (AL-C7).
		r.partialAll(scopeAttrs, &alembicInval{allAttrs: true}, "alter_column on a table name that is not a literal")
		return
	}
	t := r.target(name, schema, "alter_column")
	if t == nil {
		return
	}
	r.alter(t)
	a, ok := arg(c, 1, "column_name")
	colName, lit := litStr(a)
	if !ok || !lit {
		r.partial(t, "alter_column of a column name that is not a literal")
		return
	}
	col := t.column(colName)
	if col == nil {
		if len(t.reasons) == 0 && len(r.setReasons) == 0 {
			r.failOn(name, fmt.Sprintf("alter_column %s.%s: the table has no such column", name, colName))
		}
		return
	}
	info := r.info(col)
	r.touchColumn(col)
	if !col.nullable && losesNotNull(c) {
		info.nullUnknown = true
	}
	for _, k := range c.Keywords {
		switch {
		case k.Name == "schema", k.Name == "table_name", k.Name == "column_name", strings.HasPrefix(k.Name, "existing_"), k.Name == "comment", k.Name == "autoincrement", dialectKeyword(k.Name):
			// existing_* describe the state Alembic assumes and are never
			// facts; comment and autoincrement render per dialect;
			// postgresql_using converts data (the type change is claimed).
		case k.Name == "nullable":
			if b, lit := litBool(k.Value); lit {
				col.nullable, info.nullUnknown = b, false
				r.claim(col, "nullable")
			} else if !litNone(k.Value) {
				info.nullUnknown = true
			}
		case k.Name == "type_":
			if k.Value.Kind == "call" || k.Value.Kind == "name" {
				text := typeText(k.Value)
				info.typeText = &text
				col.typ = text
			} else if !litNone(k.Value) {
				info.typeText, col.typ = nil, ""
			}
		case k.Name == "server_default":
			if v, lit := litBool(k.Value); lit && !v {
				// False: no change.
			} else {
				info.defaultUnknown = !litNone(k.Value)
			}
		case k.Name == "new_column_name":
			n, lit := litStr(k.Value)
			if !lit {
				if !litNone(k.Value) {
					r.partial(t, "alter_column renames "+colName+" to a name that is not a literal")
				}
				continue
			}
			if other := t.column(n); other != nil && other != col && r.info(other).existUnknown {
				// A statement the pass did not apply took it: under AL-V2
				// the rename succeeded, so the name was free.
				t.columns = slices.DeleteFunc(t.columns, func(c *column) bool { return c == other })
			} else if other != nil && other != col {
				r.failOn(name, fmt.Sprintf("alter_column %s.%s: the table already has a column %s", name, colName, n))
				return
			}
			r.settle()
			r.batchRename(t, col)
			if r.batch != nil {
				r.batch.renamed[colName] = append(r.batch.renamed[colName], n)
				r.batch.renamed[n] = append(r.batch.renamed[n], colName)
			}
			col.previousNames = append(col.previousNames, col.name)
			col.name = n
			r.claim(col, "name")
			for _, ix := range t.indexes {
				for i, ic := range ix.columns {
					if ic == col {
						nn := n
						ix.elements[i] = indexElement{text: n, column: &nn}
					}
				}
			}
		default:
			r.partialAttrs(t, "alter_column keyword "+k.Name+" is not read")
		}
	}
}

// losesNotNull reports an alter_column that leaves a NOT NULL column
// nullable on a dialect whose ALTER writes the whole column: MySQL's MODIFY
// and CHANGE, and SQL Server's ALTER COLUMN <type>, write NULL unless
// nullable= or existing_nullable= says otherwise (alembic/ddl/mysql.py and
// mssql.py at 1.18.5, 1.19.2 and 1.20.1). Without any written type MySQL
// refuses the operation.
func losesNotNull(c facts.PythonModelExpr) bool {
	written := func(name string) bool {
		v, ok := keyword(c, name)
		return ok && !litNone(v)
	}
	if v, ok := keyword(c, "nullable"); ok && !litNone(v) {
		return false
	}
	if v, ok := keyword(c, "existing_nullable"); ok {
		if b, lit := litBool(v); lit && !b {
			return false
		}
	}
	if !written("type_") && !written("existing_type") {
		return false
	}
	if written("type_") || written("new_column_name") || written("autoincrement") {
		return true
	}
	if v, ok := keyword(c, "comment"); ok {
		if b, lit := litBool(v); !lit || b {
			return true
		}
	}
	if v, ok := keyword(c, "server_default"); ok && !litNone(v) {
		// A time column's default is written with CHANGE (_is_mysql_allowed_
		// functional_default).
		if b, lit := litBool(v); !lit || b {
			e, _ := keyword(c, "existing_type")
			text := strings.ToLower(typeText(e))
			return e.Kind != "call" && e.Kind != "name" || strings.Contains(text, "date") || strings.Contains(text, "time")
		}
	}
	return false
}

// indexOp applies AL-O5.
func (r *alembicRun) indexOp(method string, c facts.PythonModelExpr) {
	if method == "f" {
		return
	}
	nameArg, _ := arg(c, 0, "index_name")
	ixName, verbatim, none, nameOK := r.objectNameForm(nameArg)
	if method == "drop_index" {
		r.dropIndex(c, ixName, verbatim, nameOK && !none)
		return
	}
	tblName, schema, ok := r.tableArg(c, 1, "table_name")
	if !ok {
		r.partialAll(scopeKeys, nil, "create_index on a table name that is not a literal")
		return
	}
	t := r.target(tblName, schema, "create_index")
	if t == nil {
		return
	}
	r.alter(t)
	claimed := r.claimName("ix", ixName, verbatim)
	if nameOK && !none && claimed != nil {
		r.mentionIndex(ixName, t)
	} else {
		r.mentionIndex("", t)
	}
	if !nameOK {
		r.partialKeys(t, "create_index with a name that is not a literal")
		return
	}
	colsArg, _ := arg(c, 2, "columns")
	names, lit := litStrs(colsArg)
	if !lit {
		if s, ok := litStr(colsArg); ok {
			names, lit = []string{s}, true
		}
	}
	if !lit {
		r.partialKeys(t, "create_index with an expression element: the index's elements are unknown")
		return
	}
	unique, ifNotExists := false, false
	for _, k := range c.Keywords {
		switch {
		case k.Name == "unique":
			b, lit := litBool(k.Value)
			if !lit {
				r.partialKeys(t, "create_index unique= is not a literal")
				return
			}
			unique = b
		case k.Name == "if_not_exists":
			ifNotExists, _ = litBool(k.Value)
		case k.Name == "schema", k.Name == "table_name", k.Name == "index_name", k.Name == "columns", k.Name == "info", k.Name == "postgresql_concurrently", k.Name == "mssql_clustered" && litNone(k.Value):
		case strings.HasSuffix(k.Name, "_where"):
			r.partialKeys(t, "create_index "+ixName+" has a predicate ("+k.Name+"), which is not read")
			return
		default:
			r.partialKeys(t, "create_index keyword "+k.Name+" is not read")
			return
		}
	}
	cols := columnsNamed(t, names)
	if cols == nil {
		if len(t.reasons) == 0 && len(r.setReasons) == 0 {
			r.failOn(tblName, fmt.Sprintf("create_index %s names a column %s does not have", ixName, tblName))
		} else {
			r.partialKeys(t, "create_index "+ixName+" names a column the pass does not hold")
		}
		return
	}
	var name *string
	if !none {
		name = claimed
	}
	holder := t
	if name != nil {
		if h := r.indexNamed(*name); h != nil {
			holder = h
		}
	}
	if ifNotExists && (r.contested(tblName) || r.contested(holder.q.name)) {
		r.contestKeys(t, "create_index "+ixName+" with if_not_exists")
		return
	}
	if name != nil && r.indexNamed(*name) != nil {
		if ifNotExists {
			r.assumes["AL-A1"] = true
			r.touch(holder.q.name)
			return
		}
		if r.contested(holder.q.name) {
			tblName = holder.q.name
		}
		r.failOn(tblName, "create_index "+ixName+": an index of that name exists")
		return
	}
	if ifNotExists && name == nil {
		// Whether an index of its database name exists is unknown.
		r.partialKeys(t, "create_index "+ixName+" with if_not_exists and a name the convention may rewrite")
		return
	}
	ix := r.addIndex(t, name, cols, unique)
	if name == nil && !none {
		r.written[ix] = ixName
	}
	if ifNotExists {
		r.assumes["AL-A1"] = true
		r.markWith(ix, "AL-A1")
	}
}

func (r *alembicRun) indexNamed(name string) *table {
	for _, t := range r.tables {
		for _, ix := range t.indexes {
			if ix.name != nil && *ix.name == name {
				return t
			}
		}
	}
	return nil
}

func (r *alembicRun) dropIndex(c facts.PythonModelExpr, name string, verbatim, named bool) {
	var t *table
	tblArg, hasTable := keyword(c, "table_name")
	if !hasTable && len(c.Args) > 1 {
		tblArg, hasTable = c.Args[1], true
	}
	if hasTable && !litNone(tblArg) {
		n, lit := litStr(tblArg)
		if !lit {
			r.partialAll(scopeKeys, &alembicInval{allIndexes: true}, "drop_index on a table name that is not a literal")
			return
		}
		var schema *string
		if s, ok := keyword(c, "schema"); ok {
			if v, lit := litStr(s); lit {
				schema = &v
			}
		}
		if t = r.target(n, schema, "drop_index"); t == nil {
			return
		}
		r.alter(t)
		if named && r.claimName("ix", name, verbatim) != nil {
			r.mentionIndex(name, t)
		}
	}
	ifExists := false
	if v, ok := keyword(c, "if_exists"); ok {
		ifExists, _ = litBool(v)
	}
	if !named {
		if t != nil {
			r.partialKeys(t, "drop_index of a name that is not a literal")
		} else {
			r.partialAll(scopeKeys, &alembicInval{allIndexes: true}, "drop_index of a name that is not a literal")
		}
		return
	}
	for _, x := range r.tables {
		if t != nil && x != t {
			continue
		}
		for i, ix := range x.indexes {
			if r.sameName("ix", ix.name, r.written[ix], name, verbatim) {
				x.indexes = slices.Delete(x.indexes, i, i+1)
				r.alter(x)
				return
			}
		}
	}
	if ifExists {
		if t != nil && (r.contested(t.q.name) || hasUnnamedIndex(t)) {
			r.contestKeys(t, "drop_index "+name+" with if_exists")
			return
		}
		if t == nil {
			for _, x := range r.tables {
				if r.contested(x.q.name) || hasUnnamedIndex(x) {
					r.partialAll(scopeKeys, &alembicInval{allIndexes: true}, "drop_index "+name+" with if_exists and without a table: the index may be one the pass does not name")
					return
				}
			}
		}
		r.assumes["AL-A1"] = true
		return
	}
	// The name may be one the dialect generated for an unnamed index or
	// key, or one a naming convention rewrites.
	if r.claimName("ix", name, verbatim) == nil {
		why := "drop_index " + name + ": a naming convention may rewrite the name, so which index it drops is unknown"
		if t == nil {
			r.partialAll(scopeKeys, &alembicInval{allIndexes: true}, why)
			return
		}
		r.invalidate(t, &alembicInval{allIndexes: true})
		r.partialKeys(t, why)
		return
	}
	if t != nil {
		if hasUnnamedIndex(t) || len(t.reasons) > 0 || len(r.setReasons) > 0 {
			for _, ix := range t.indexes {
				if ix.name == nil {
					// The dialect named it: it may be the one dropped.
					ix.mayBeGone = true
				}
			}
			r.partialKeys(t, "drop_index "+name+": the set holds no index of that name; it may be one the dialect named")
			return
		}
		r.failOn(t.q.name, "drop_index "+name+": the table has no index of that name")
		return
	}
	if len(r.setReasons) > 0 {
		return
	}
	for _, x := range r.tables {
		if hasUnnamedIndex(x) {
			r.partialAll(scopeKeys, &alembicInval{allIndexes: true}, "drop_index "+name+" without a table: the set holds no index of that name; it may be one the dialect named")
			return
		}
	}
	for _, x := range r.tables {
		if r.contested(x.q.name) {
			r.contestKeys(x, "drop_index "+name+" without a table")
			return
		}
	}
	r.fail("drop_index " + name + ": the set holds no index of that name")
}

func hasUnnamedIndex(t *table) bool {
	for _, ix := range t.indexes {
		if ix.name == nil {
			return true
		}
	}
	for _, k := range t.uniques {
		if k.name == nil {
			return true
		}
	}
	return false
}

// constraint applies AL-O6.
func (r *alembicRun) constraint(method string, c facts.PythonModelExpr) {
	tblKW := "table_name"
	if method == "create_foreign_key" {
		tblKW = "source_table"
	}
	tblName, schema, ok := r.tableArg(c, 1, tblKW)
	if method == "create_foreign_key" {
		if s, ok := keyword(c, "source_schema"); ok && !litNone(s) {
			v, lit := litStr(s)
			if !lit {
				r.partialAll(scopeKeys, nil, "create_foreign_key with a schema that is not a literal")
				return
			}
			schema = &v
		}
	}
	if !ok {
		r.partialAll(scopeKeys, &alembicInval{allAttrs: method == "create_primary_key"}, method+" on a table name that is not a literal")
		return
	}
	t := r.target(tblName, schema, method)
	if t == nil {
		return
	}
	r.alter(t)
	nameArg, _ := arg(c, 0, "constraint_name")
	cn, verbatim, none, nameOK := r.objectNameForm(nameArg)
	if !nameOK {
		r.partialKeys(t, method+" with a name that is not a literal")
		return
	}
	var name *string
	written := ""
	if !none {
		kind := map[string]string{"create_check_constraint": "ck", "create_unique_constraint": "uq", "create_primary_key": "pk", "create_foreign_key": "fk"}[method]
		name, written = r.claimName(kind, cn, verbatim), cn
	}
	switch method {
	case "create_check_constraint":
		if !none {
			r.addCheck(t, cn, verbatim)
		}
		return
	case "create_unique_constraint", "create_primary_key":
		colsArg, _ := arg(c, 2, "columns")
		names, lit := litStrs(colsArg)
		cols := columnsNamed(t, names)
		for _, k := range c.Keywords {
			if k.Name != "schema" && k.Name != "table_name" && k.Name != "columns" && k.Name != "constraint_name" && !dialectKeyword(k.Name) {
				r.partialKeys(t, method+" keyword "+k.Name+" is not read")
				return
			}
		}
		if !lit || cols == nil {
			r.partialKeys(t, method+" names columns the pass does not hold")
			return
		}
		if method == "create_unique_constraint" {
			t.uniques = append(t.uniques, r.newKey(name, written, cols))
			return
		}
		if t.primaryKey != nil {
			r.failOn(tblName, "create_primary_key on "+tblName+": the table has a primary key")
			return
		}
		if t.pkMaybe {
			r.partialKeys(t, "create_primary_key: a primary key the pass could not name may still exist")
		}
		t.primaryKey = r.newKey(name, written, cols)
		for _, col := range cols {
			// ADD PRIMARY KEY makes the key's columns NOT NULL; SQLite's
			// batch recreates the table with a nullable key column unless
			// it was NOT NULL before (AL-O6).
			if r.info(col).nullUnknown || col.nullable {
				r.info(col).nullUnknown = true
			}
			col.nullable = false
			r.claim(col, "primary_key")
			r.touchColumn(col)
		}
	case "create_foreign_key":
		refArg, _ := arg(c, 2, "referent_table")
		refName, lit1 := litStr(refArg)
		localArg, _ := arg(c, 3, "local_cols")
		remoteArg, _ := arg(c, 4, "remote_cols")
		local, lit2 := litStrs(localArg)
		remote, lit3 := litStrs(remoteArg)
		cols := columnsNamed(t, local)
		if !lit1 || !lit2 || !lit3 || cols == nil || len(local) != len(remote) {
			r.partialKeys(t, "create_foreign_key with arguments the pass does not read")
			return
		}
		ref := referenceDef{local: local, table: qname{name: refName}, columns: remote}
		if s, ok := keyword(c, "referent_schema"); ok && !litNone(s) {
			v, lit := litStr(s)
			if !lit {
				r.partialKeys(t, "create_foreign_key with a referent schema that is not a literal")
				return
			}
			ref.table.schema = &v
		}
		opts := c
		opts.Keywords = slices.DeleteFunc(slices.Clone(c.Keywords), func(k facts.PythonModelKeyword) bool {
			switch k.Name {
			case "constraint_name", "source_table", "referent_table", "local_cols", "remote_cols", "source_schema", "referent_schema", "schema":
				return true
			}
			return false
		})
		if !r.fkOptions(opts, &ref) {
			r.partialKeys(t, "create_foreign_key option the pass does not read")
			return
		}
		ref.name, ref.writtenName = name, written
		r.pendingFK(t, ref, cols)
	}
}

// dropConstraint applies AL-O7.
func (r *alembicRun) dropConstraint(c facts.PythonModelExpr) {
	tblName, schema, ok := r.tableArg(c, 1, "table_name")
	if !ok {
		r.partialAll(scopeKeys, &alembicInval{keys: true, allIndexes: true}, "drop_constraint on a table name that is not a literal")
		return
	}
	t := r.target(tblName, schema, "drop_constraint")
	if t == nil {
		return
	}
	r.alter(t)
	nameArg, _ := arg(c, 0, "constraint_name")
	name, opF, none, nameOK := r.objectNameForm(nameArg)
	// Without type_ Alembic drops the name as written: no convention
	// applies to it.
	kind, verbatim := "", true
	if v, ok := keyword(c, "type_"); ok && !litNone(v) {
		s, lit := litStr(v)
		if !lit {
			r.partialKeys(t, "drop_constraint type_ is not a literal")
			return
		}
		kind, verbatim = s, opF
	}
	if nameOK && !none {
		if t.primaryKey != nil && r.sameName("pk", t.primaryKey.name, r.written[t.primaryKey], name, verbatim) && (kind == "" || kind == "primary") {
			t.primaryKey = nil
			return
		}
		for i, k := range t.uniques {
			if r.sameName("uq", k.name, r.written[k], name, verbatim) && (kind == "" || kind == "unique") {
				t.uniques = slices.Delete(t.uniques, i, i+1)
				return
			}
		}
		for i, fk := range t.foreignKeys {
			if r.sameName("fk", fk.name, r.written[fk], name, verbatim) && (kind == "" || kind == "foreignkey") {
				t.foreignKeys = slices.Delete(t.foreignKeys, i, i+1)
				for _, col := range fk.local {
					r.claim(col, "references")
				}
				return
			}
		}
		for i, ch := range t.checks {
			if ch.name == r.checkName(name, verbatim) && (kind == "" || kind == "check") {
				t.checks = slices.Delete(t.checks, i, i+1)
				return
			}
		}
	}
	// A name the state does not hold (one the dialect generated, or an
	// unread one): every constraint of that kind on the table is unknown.
	why := "drop_constraint " + name + ": the set holds no constraint of that name on this table (it may be one the dialect named), so its constraints of that kind are unknown"
	r.partialKeys(t, why)
	if kind == "" || kind == "foreignkey" {
		r.loseForeignKeys(t)
	}
	if kind == "" || kind == "unique" {
		t.uniques, t.keysUnknown = nil, true
	}
	if kind == "" || kind == "primary" {
		if t.primaryKey != nil {
			t.primaryKey, t.pkMaybe = nil, true
		}
	}
}

// execute applies AL-O8: literal SQL is read by the SQL front end's lexer.
// With the dialect unknown (AL-V3) the Postgres semantics of the SQL front
// end are not applied: a data statement makes no schema fact, a statement on
// a named table makes that table partial, any other statement the set.
func (r *alembicRun) execute(c facts.PythonModelExpr) {
	a, ok := arg(c, 0, "sqltext")
	if !ok {
		a, ok = arg(c, 0, "statement")
	}
	if !ok {
		r.setPartial("execute without SQL")
		return
	}
	text, lit := r.sqlText(c)
	if !lit {
		if a.Kind == "call" && dmlConstruct(a) {
			what := "a data statement (" + strings.TrimPrefix(cmp.Or(a.Name, a.Text), ".") + ")"
			r.dataStatement(what)
			r.functionCalls(what, a)
			return
		}
		r.setPartial("execute of SQL that is not a literal")
		return
	}
	statements, failure := lexStatements([]byte(text))
	if failure != nil {
		r.setPartial("execute of literal SQL the lexer cannot read")
		return
	}
	for _, st := range statements {
		if why := r.sessionChange(st, []byte(text)); why != "" {
			// search_path, role or session authorization, or a lexing
			// setting: later names land in an unknown schema (Revision 4).
			r.pathChanged(why)
			return
		}
		if r.noEffectDDL(st, []byte(text)) {
			r.set.rows["AL-O11"]++
			continue
		}
		r.sqlStatement(st.tokens)
	}
}

// dataStatement applies the code-running rule of AL-O11 to a data
// statement: once the set defined a function or trigger, a data statement
// may run it, and a function or trigger may change the schema (the SQL
// front end's rule for DML in a set that defines code). Otherwise a data
// statement makes no schema fact.
func (r *alembicRun) dataStatement(what string) {
	if r.definesCode {
		r.setPartial(what + " may run a function or trigger the set defined, which may change the schema")
	}
}

// dmlConstruct reports a SQLAlchemy DML builder (table.update(), sa.insert(...),
// with .where/.values chained): data only, no schema fact.
func dmlConstruct(e facts.PythonModelExpr) bool {
	last := e.Name
	if e.Object != nil {
		// A method of a call's result (payload version 5).
		last = strings.TrimPrefix(e.Text, ".")
	}
	if i := strings.LastIndex(last, "."); i >= 0 {
		last = last[i+1:]
	}
	switch last {
	case "update", "insert", "delete", "values", "where":
		return true
	}
	return false
}

func idents(tokens []token) []string {
	var out []string
	for _, t := range tokens {
		if t.kind == tokIdent {
			out = append(out, t.value)
		}
	}
	return out
}

// sqlStatement classifies one literal SQL statement (AL-O8).
func (r *alembicRun) sqlStatement(tokens []token) {
	if len(tokens) == 0 {
		return
	}
	first := ""
	if tokens[0].kind == tokIdent {
		first = tokens[0].value
	}
	switch first {
	case "insert", "update", "delete", "select", "analyze":
		// Data statements: no fact the records claim, unless they run a
		// function or trigger the set defined (AL-O11).
		if first == "select" && selectInto(tokens) {
			break
		}
		r.dataStatement("a data statement (" + strings.ToUpper(first) + ")")
		r.runCalls("a data statement ("+strings.ToUpper(first)+")", r.unauditedCalls(tokens))
		return
	case "vacuum", "notify", "set", "reset":
		// Session settings and maintenance: no fact the records claim.
		return
	case "create":
		words := idents(tokens)
		if len(words) > 1 && words[1] == "extension" {
			r.listOpen = append(r.listOpen, r.m.file+": CREATE EXTENSION may create tables the pass does not list")
			r.extensions = append(r.extensions, createdExtension(tokens))
			return
		}
		if t := r.indexTarget(tokens); t != nil {
			r.mentionIndex(createdIndexName(tokens), t)
			r.partialKeys(t, "an index created by literal SQL (op.execute) is not read")
			r.alter(t)
			return
		}
		if t := r.statisticsTarget(tokens); t != nil {
			r.partialAttrs(t, "CREATE STATISTICS by literal SQL (op.execute) is not read")
			r.alter(t)
			return
		}
	case "alter":
		if t := r.alterTableTarget(tokens); t != nil {
			loss := alembicInval{}
			alterLoss(tokens, &loss)
			r.invalidate(t, &loss)
			r.partial(t, "ALTER TABLE by literal SQL (op.execute) is not read")
			r.alter(t)
			return
		}
	}
	if tables, ok := r.indexStatement(tokens); ok {
		// ALTER INDEX or DROP INDEX: the keys and indexes of the tables
		// holding those names, or of every held table (AL-C7).
		if tables == nil {
			r.partialAll(scopeKeys, &alembicInval{allIndexes: true}, "an index changed by literal SQL (op.execute) is not read")
			return
		}
		for _, t := range tables {
			r.invalidate(t, &alembicInval{allIndexes: true})
			r.partialKeys(t, "an index changed by literal SQL (op.execute) is not read")
			r.alter(t)
		}
		return
	}
	r.setPartial("literal SQL (op.execute) the pass does not apply while the dialect is unknown")
}

// alterTableTarget returns the held table an ALTER TABLE statement can
// change alone (Revision 4, AL-C7): an unqualified held name, and no
// action that reaches another table or moves this one: RENAME, CASCADE,
// ATTACH or DETACH PARTITION, SET SCHEMA, nor a call of a function the set
// defined that may run DDL (a USING or DEFAULT expression). nil otherwise.
func (r *alembicRun) alterTableTarget(tokens []token) *table {
	words := idents(tokens)
	if len(words) < 3 || words[1] != "table" {
		return nil
	}
	for i, w := range words {
		switch {
		case w == "cascade" && i > 0 && (words[i-1] == "delete" || words[i-1] == "update"):
			// A foreign key's referential action, not a drop behaviour.
		case w == "rename" && i+1 < len(words) && words[i+1] == "to":
			// RENAME TO: the table moves to another name.
			return nil
		case w == "cascade", w == "attach", w == "detach":
			return nil
		case w == "set" && i+1 < len(words) && words[i+1] == "schema":
			return nil
		}
	}
	if r.callsUnproven(tokens) {
		return nil
	}
	return r.namedTable(tokens, 2)
}

// alterLoss records what an ALTER TABLE of alterTableTarget may take from
// its table. The actions that neither drop nor rename a column (ADD, ALTER
// [COLUMN], VALIDATE, DROP and RENAME CONSTRAINT, SET and RESET of storage
// parameters) leave the columns held; what they write, the keys and the
// indexes (ADD CONSTRAINT ... USING INDEX renames one) stay unknown. Any
// other action, and a written place (MySQL's FIRST and AFTER), may change
// every fact.
func alterLoss(tokens []token, loss *alembicInval) {
	i := 2
	for i < len(tokens) && tokens[i].kind == tokIdent && (tokens[i].value == "if" || tokens[i].value == "exists" || tokens[i].value == "only") {
		i++
	}
	depth, start := 0, true
	for i++; i < len(tokens); i++ {
		t := tokens[i]
		next := token{}
		if i+1 < len(tokens) {
			next = tokens[i+1]
		}
		if start {
			start = false
			constraint := next.kind == tokIdent && next.value == "constraint"
			paren := next.kind == tokPunct && next.value == "("
			if t.kind != tokIdent || !(t.value == "add" || t.value == "alter" || constraint && (t.value == "validate" || t.value == "drop" || t.value == "rename") || paren && (t.value == "set" || t.value == "reset")) {
				loss.gone = true
				return
			}
			continue
		}
		switch {
		case t.kind == tokPunct && t.value == "(":
			depth++
		case t.kind == tokPunct && t.value == ")":
			depth--
		case t.kind == tokPunct && t.value == "," && depth == 0:
			start = true
		case t.kind == tokIdent && depth == 0 && (t.value == "first" || t.value == "after"):
			loss.gone = true
			return
		}
	}
	if start {
		loss.gone = true
		return
	}
	loss.allAttrs, loss.allIndexes, loss.keys = true, true, true
}

// statisticsTarget returns the held table of CREATE STATISTICS [IF NOT
// EXISTS] <name> ... FROM <t> (gram.y CreateStatsStmt: extended statistics
// on one table's columns or expressions), when its expressions call no
// function the set defined that may run DDL; nil otherwise.
func (r *alembicRun) statisticsTarget(tokens []token) *table {
	c := &cursor{toks: tokens}
	if !c.acceptKw("create", "statistics") || r.callsUnproven(tokens) {
		return nil
	}
	depth, from := 0, -1
	for i, t := range tokens {
		switch {
		case t.kind == tokPunct && t.value == "(":
			depth++
		case t.kind == tokPunct && t.value == ")":
			depth--
		case depth == 0 && t.kind == tokIdent && t.value == "from":
			from = i
		}
	}
	if from < 0 || from+2 != len(tokens) {
		return nil
	}
	return r.namedTable(tokens, from+1)
}

// indexStatement reads ALTER INDEX [IF EXISTS] <name> ... and DROP INDEX
// [CONCURRENTLY] [IF EXISTS] <name>[, ...] without CASCADE (gram.y
// AlterTableStmt on an index, DropStmt): they change one index (a rename,
// storage, a partition attachment) or drop it, so only the keys and
// indexes of its table. tables are the held tables holding the names, nil
// when a name is not held (every table's keys); ok is false for any other
// statement.
func (r *alembicRun) indexStatement(tokens []token) (tables []*table, ok bool) {
	c := &cursor{toks: tokens}
	var names []token
	switch {
	case c.acceptKw("alter", "index"):
		if c.peekKw("all") {
			return nil, true
		}
		c.acceptKw("if", "exists")
		if c.done() || c.tok().kind != tokIdent && c.tok().kind != tokQuoted {
			return nil, false
		}
		names = append(names, c.tok())
		c.i++
		if !c.done() && c.tok().kind == tokPunct && c.tok().value == "." {
			return nil, true
		}
	case c.acceptKw("drop", "index"):
		c.acceptKw("concurrently")
		c.acceptKw("if", "exists")
		for !c.done() {
			t := c.tok()
			switch {
			case t.kind == tokIdent && (t.value == "cascade"):
				return nil, false
			case t.kind == tokIdent && t.value == "restrict":
			case t.kind == tokIdent || t.kind == tokQuoted:
				names = append(names, t)
			case t.kind == tokPunct && (t.value == "," || t.value == "."):
				if t.value == "." {
					return nil, true
				}
			default:
				return nil, false
			}
			c.i++
		}
	default:
		return nil, false
	}
	for _, n := range names {
		found := r.indexTables(n.value)
		if found == nil {
			return nil, true
		}
		for _, t := range found {
			if !slices.Contains(tables, t) {
				tables = append(tables, t)
			}
		}
	}
	return tables, true
}

// mentionIndex records that an index of the name ("" for a name the pass
// does not know: generated by the dialect or computed) may be on t: an
// operation or a statement created, dropped or named it there.
func (r *alembicRun) mentionIndex(name string, t *table) {
	if name == "" {
		if r.anonIndex == nil {
			r.anonIndex = map[*table]bool{}
		}
		r.anonIndex[t] = true
		return
	}
	if r.indexMentions == nil {
		r.indexMentions = map[string][]*table{}
	}
	if !slices.Contains(r.indexMentions[name], t) {
		r.indexMentions[name] = append(r.indexMentions[name], t)
	}
}

// indexTables returns the held tables an index of the name may be on:
// the one holding it, every table an operation or statement named it on,
// and every table with an index whose name the pass does not know; nil
// when the set never named it (it may be on any table).
func (r *alembicRun) indexTables(name string) []*table {
	var out []*table
	add := func(t *table) {
		if t != nil && slices.Contains(r.tables, t) && !slices.Contains(out, t) {
			out = append(out, t)
		}
	}
	add(r.indexNamed(name))
	for _, t := range r.indexMentions[name] {
		add(t)
	}
	if len(out) == 0 {
		return nil
	}
	for _, t := range r.tables {
		if r.anonIndex[t] || hasUnnamedIndex(t) {
			add(t)
		}
	}
	return out
}

// createdIndexName reads the name of CREATE [UNIQUE] INDEX
// [CONCURRENTLY] [IF NOT EXISTS] <name> ON ...; "" when it is unnamed or
// qualified.
func createdIndexName(tokens []token) string {
	c := &cursor{toks: tokens}
	c.acceptKw("create")
	c.acceptKw("unique")
	if !c.acceptKw("index") {
		return ""
	}
	c.acceptKw("concurrently")
	c.acceptKw("if", "not", "exists")
	if c.done() || c.tok().kind != tokIdent && c.tok().kind != tokQuoted || c.tok().kind == tokIdent && c.tok().value == "on" {
		return ""
	}
	name := c.tok().value
	c.i++
	if !c.done() && c.tok().kind == tokPunct && c.tok().value == "." {
		return ""
	}
	return name
}

// callsUnproven reports a call of a function the set defined whose body
// may run DDL (AL-O11's code-running rule).
func (r *alembicRun) callsUnproven(tokens []token) bool {
	for j, t := range tokens {
		if (t.kind == tokIdent || t.kind == tokQuoted) && j+1 < len(tokens) && tokens[j+1].kind == tokPunct && tokens[j+1].value == "(" {
			if proven, ok := r.functions[strings.ToLower(t.value)]; ok && !proven {
				return true
			}
		}
	}
	return false
}

// indexTarget finds the table of CREATE [UNIQUE] INDEX ... ON [ONLY] <t>.
func (r *alembicRun) indexTarget(tokens []token) *table {
	for i, t := range tokens {
		if t.kind == tokIdent && t.value == "on" {
			j := i + 1
			if j < len(tokens) && tokens[j].kind == tokIdent && tokens[j].value == "only" {
				j++
			}
			words := idents(tokens[:i])
			if len(words) < 2 || words[1] != "index" && !(words[1] == "unique" && len(words) > 2 && words[2] == "index") {
				return nil
			}
			return r.namedTable(tokens, j)
		}
	}
	return nil
}

// namedTable resolves an unqualified table name token, case-insensitively
// (the dialect's case folding is unknown); nil when it is qualified or not
// held.
func (r *alembicRun) namedTable(tokens []token, i int) *table {
	j := i
	for j < len(tokens) && tokens[j].kind == tokIdent && (tokens[j].value == "if" || tokens[j].value == "exists" || tokens[j].value == "only") {
		j++
	}
	if j >= len(tokens) || tokens[j].kind != tokIdent && tokens[j].kind != tokQuoted {
		return nil
	}
	if j+1 < len(tokens) && tokens[j+1].kind == tokPunct && tokens[j+1].value == "." {
		return nil
	}
	name := tokens[j].value
	var found *table
	for _, t := range r.tables {
		if strings.EqualFold(t.q.name, name) && t.q.schema == nil {
			if found != nil {
				return nil
			}
			found = t
		}
	}
	return found
}

// unordered returns two revisions of the list alembic may apply in either
// order, or nil.
func (r *alembicRun) unordered(revs []*alembicRevision) (*alembicRevision, *alembicRevision) {
	for i := 0; i < len(revs); i++ {
		for j := i + 1; j < len(revs); j++ {
			if !r.ordered(revs[i], revs[j]) {
				return revs[i], revs[j]
			}
		}
	}
	return nil, nil
}

// ordered reports whether one revision is an ancestor of the other (or the
// two are one).
func (r *alembicRun) ordered(a, b *alembicRevision) bool {
	if a == b {
		return true
	}
	k := [2]*alembicRevision{a, b}
	v, ok := r.orderedMem[k]
	if !ok {
		v = r.ancestor(a, b) || r.ancestor(b, a)
		r.orderedMem[k] = v
	}
	return v
}

func (r *alembicRun) ancestor(a, b *alembicRevision) bool {
	if !a.parallel && !b.parallel {
		return a.position < b.position
	}
	if a.position >= b.position {
		return false
	}
	byID := map[string]*alembicRevision{}
	for _, x := range r.set.order {
		byID[x.id] = x
	}
	seen := map[string]bool{}
	stack := slices.Clone(b.parents)
	for len(stack) > 0 {
		p := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if p == a.id {
			return true
		}
		if seen[p] {
			continue
		}
		seen[p] = true
		if x := byID[p]; x != nil {
			stack = append(stack, x.parents...)
		}
	}
	return false
}
