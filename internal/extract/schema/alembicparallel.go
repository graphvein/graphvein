package schema

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file keeps the pass's claims independent of what it cannot know of a
// table: the order of parallel revisions (row AL-K1) and the target of a
// foreign key whose column may have moved (rows AL-O10 and AL-C7).

// alembicTouches is what operations write, by name (row AL-K1): the one
// answer to "may these two revisions disturb each other", for every audited
// operation.
type alembicTouches struct {
	// tables are the tables named, whatever the operation does to them.
	tables map[string]bool
	// whole are the tables created, dropped or renamed (both names).
	whole map[string]bool
	// cols are the columns added, dropped or renamed (both names).
	cols map[string]map[string]bool
	// uses are the columns altered in place or named by a key or index.
	uses map[string]map[string]bool
	// refs are the tables foreign keys point to.
	refs map[string]bool
	// index are the index and constraint names written, with their tables
	// ("" where the operation names none).
	index map[string]map[string]bool
	// renames link a table's old and new name.
	renames [][2]string
}

func addName(set *map[string]bool, name string) {
	if name == "" {
		return
	}
	if *set == nil {
		*set = map[string]bool{}
	}
	(*set)[name] = true
}

func addPair(set *map[string]map[string]bool, name, of string) {
	if *set == nil {
		*set = map[string]map[string]bool{}
	}
	if (*set)[name] == nil {
		(*set)[name] = map[string]bool{}
	}
	(*set)[name][of] = true
}

func (t *alembicTouches) merge(o alembicTouches) {
	for _, m := range []struct {
		to   *map[string]bool
		from map[string]bool
	}{{&t.tables, o.tables}, {&t.whole, o.whole}, {&t.refs, o.refs}} {
		for n := range m.from {
			addName(m.to, n)
		}
	}
	for _, m := range []struct {
		to   *map[string]map[string]bool
		from map[string]map[string]bool
	}{{&t.cols, o.cols}, {&t.uses, o.uses}, {&t.index, o.index}} {
		for n, set := range m.from {
			for of := range set {
				addPair(m.to, n, of)
			}
		}
	}
	t.renames = append(t.renames, o.renames...)
}

// operationTouches is what one audited operation touches: the table (named
// for a batch method), the columns it adds, drops or renames, the targets
// of its foreign keys and the index and constraint names it writes. A name
// that is not a literal is left out: the scope then touches every table.
func (r *alembicRun) operationTouches(method string, c facts.PythonModelExpr, named string) alembicTouches {
	var out alembicTouches
	at := func(i int, kw string) (string, bool) {
		if named != "" && kw != "constraint_name" && kw != "index_name" {
			// A batch method has no table argument.
			i--
		}
		return litStr(r.substitute(argOr(c, i, kw)))
	}
	table := named
	if table == "" {
		table, _ = r.opTable(method, c)
	}
	addName(&out.tables, table)
	use := func(i int, kw string) {
		if named != "" {
			i--
		}
		e := r.substitute(argOr(c, i, kw))
		list, _ := litStrs(e)
		if s, ok := litStr(e); ok {
			list = []string{s}
		}
		for _, n := range list {
			addPair(&out.uses, table, n)
		}
	}
	index := func(e facts.PythonModelExpr) {
		if n, none, ok := r.objectName(e); ok && !none {
			addPair(&out.index, n, table)
		}
	}
	// inline reads a Column or a table constraint: its foreign keys, names.
	inline := func(e facts.PythonModelExpr) {
		full := r.resolve(e.Name)
		target := func(e facts.PythonModelExpr) {
			if s, ok := litStr(r.substitute(e)); ok {
				if p := strings.Split(s, "."); len(p) >= 2 {
					addName(&out.refs, p[len(p)-2])
				}
			}
		}
		switch {
		case e.Kind != "call":
		case sqlaName(full, "Column"):
			for _, a := range e.Args {
				if a.Kind == "call" && sqlaName(r.resolve(a.Name), "ForeignKey") {
					target(argOr(a, 0, "column"))
				}
			}
			if n, ok := litStr(r.substitute(firstArg(e))); ok && method == "add_column" {
				addPair(&out.cols, table, n)
			}
		case sqlaName(full, "ForeignKeyConstraint"):
			for _, t := range argOr(e, 1, "refcolumns").Args {
				target(t)
			}
		case sqlaName(full, "UniqueConstraint", "PrimaryKeyConstraint"):
			if n, ok := keyword(e, "name"); ok {
				index(n)
			}
		}
	}
	switch method {
	case "create_table", "drop_table":
		addName(&out.whole, table)
		for _, a := range c.Args {
			inline(a)
		}
	case "rename_table":
		addName(&out.whole, table)
		if n, ok := at(1, "new_table_name"); ok {
			addName(&out.tables, n)
			addName(&out.whole, n)
			out.renames = append(out.renames, [2]string{table, n})
		}
	case "add_column":
		for _, a := range c.Args {
			inline(a)
		}
		if a, ok := keyword(c, "column"); ok {
			inline(a)
		}
	case "drop_column", "alter_column":
		n, _ := at(1, "column_name")
		to, renamed := litStr(r.substitute(argOr(c, -1, "new_column_name")))
		if method == "drop_column" || renamed {
			addPair(&out.cols, table, n)
		} else {
			addPair(&out.uses, table, n)
		}
		if renamed {
			addPair(&out.cols, table, to)
		}
	case "create_foreign_key":
		n, _ := at(2, "referent_table")
		addName(&out.refs, n)
		use(3, "local_cols")
	case "create_index", "drop_index":
		index(argOr(c, 0, "index_name"))
		if method == "create_index" {
			use(2, "columns")
		}
	case "create_unique_constraint", "create_primary_key", "drop_constraint":
		index(argOr(c, 0, "constraint_name"))
		if method != "drop_constraint" {
			use(2, "columns")
		}
	}
	return out
}

// readTouches records, before any revision is applied, what the body of
// each revision may touch or read, from its syntax (the scope audit of
// AL-C7): both branches of a guard, the tables its conditions name, and
// operations the state will decide as no-ops. Names a rename_table links,
// and tables that share an index name, are one class: what a revision does
// to one it may do to the others.
func (r *alembicRun) readTouches() {
	if !slices.ContainsFunc(r.set.order, func(rev *alembicRevision) bool { return rev.parallel }) {
		return
	}
	r.classes = map[string]string{}
	names := map[*alembicRevision]map[string]bool{}
	for _, rev := range r.set.order {
		r.enter(rev)
		names[rev] = map[string]bool{}
		for _, u := range rev.payload.Upgrades {
			r.body = u.Body
			assignedNames(u.Body, r.shadowed)
			sc := r.scopeOf(u.Body, "")
			for n := range sc.tables {
				names[rev][n] = true
			}
			for n := range sc.touches.tables {
				names[rev][n] = true
			}
			for _, n := range sc.reads {
				names[rev][n] = true
			}
			for n, v := range sc.inval {
				if v.gone || v.allCols {
					addName(&sc.touches.whole, n)
				}
			}
			rev.changes.merge(sc.touches)
			rev.touchesAll = rev.touchesAll || sc.all || sc.path || sc.allLevel > 0
		}
		for _, p := range rev.changes.renames {
			r.link(p[0], p[1])
		}
		for ix, tables := range rev.changes.index {
			names[rev][indexClass+ix] = true
			for t := range tables {
				if t != "" {
					r.link(indexClass+ix, t)
				}
			}
		}
	}
	for rev, set := range names {
		rev.touches, rev.whole, rev.cols, rev.uses = r.classSet(set), r.classSet(rev.changes.whole), map[string]map[string]bool{}, map[string]map[string]bool{}
		for t, cols := range rev.changes.uses {
			for c := range cols {
				addPair(&rev.uses, r.class(t), c)
			}
		}
		for t, cols := range rev.changes.cols {
			for c := range cols {
				addPair(&rev.cols, r.class(t), c)
			}
		}
	}
}

// indexClass marks an index name among the class names.
const indexClass = "\x00index:"

func (r *alembicRun) class(name string) string {
	for r.classes[name] != "" {
		name = r.classes[name]
	}
	return name
}

func (r *alembicRun) link(a, b string) {
	if a, b = r.class(a), r.class(b); a != b {
		r.classes[a] = b
	}
}

func (r *alembicRun) classSet(names map[string]bool) map[string]bool {
	out := map[string]bool{}
	for n := range names {
		out[r.class(n)] = true
	}
	return out
}

// touch records that the current revision touches or reads a table name.
func (r *alembicRun) touch(name string) {
	name = r.class(name)
	if r.rev.parallel && !slices.Contains(r.touched[name], r.rev) {
		r.touched[name] = append(r.touched[name], r.rev)
	}
}

func (r *alembicRun) touchColumn(c *column) {
	if r.rev.parallel && !slices.Contains(r.colTouched[c], r.rev) {
		r.colTouched[c] = append(r.colTouched[c], r.rev)
	}
}

// touching lists the parallel revisions that touch or read a class.
func (r *alembicRun) touching(class string) []*alembicRevision {
	var revs []*alembicRevision
	for _, rev := range r.set.order {
		if rev.parallel && (rev.touchesAll || rev.touches[class] || slices.Contains(r.touched[class], rev)) {
			revs = append(revs, rev)
		}
	}
	return revs
}

// contested reports that the state of a table at the current revision
// depends on the order alembic applies parallel revisions in: two that may
// have run by now, or the current one and another, both touch it.
func (r *alembicRun) contested(name string) bool {
	if r.classes == nil {
		return false
	}
	revs := slices.DeleteFunc(r.touching(r.class(name)), func(rev *alembicRevision) bool { return r.ancestor(r.rev, rev) })
	if r.rev.parallel && !slices.Contains(revs, r.rev) {
		revs = append(revs, r.rev)
	}
	a, _ := r.unordered(revs)
	return a != nil
}

// parallelTables applies AL-K1 to parallel revisions: a table two revisions
// Alembic may apply in either order both touch is partial.
//
// Where one of the two creates, drops or renames the table, or runs code
// the pass does not read, no column, key or index of it is claimed. Where
// one adds, drops or renames a column the other changes or keys, neither
// its columns nor any key or index are, nor an index name both write. The columns both change have unknown attributes, the column order
// is unknown and no record of an inferred decision on the table is kept.
func (r *alembicRun) parallelTables() {
	if r.classes == nil {
		return
	}
	for _, t := range slices.Clone(r.tables) {
		class := r.class(t.q.name)
		revs := r.touching(class)
		own := slices.DeleteFunc(slices.Clone(revs), func(rev *alembicRevision) bool { return !rev.touches[class] && !slices.Contains(r.touched[class], rev) })
		a, b := r.unordered(own)
		whole := false
		for _, x := range revs {
			for _, y := range own {
				if (x.whole[class] || x.touchesAll) && !r.ordered(x, y) {
					whole = true
					if a == nil {
						a, b = x, y
					}
				}
				if !r.ordered(x, y) {
					for c := range x.cols[class] {
						if y.cols[class][c] || y.uses[class][c] {
							// The key, change or column of one may be on a
							// column of another name.
							r.invalidate(t, &alembicInval{cols: x.cols[class], keys: true, allIndexes: true})
							break
						}
					}
					for _, ix := range t.indexes {
						if ix.name != nil && x.changes.index[*ix.name] != nil && y.changes.index[*ix.name] != nil {
							ix.mayBeGone = true
						}
					}
				}
			}
		}
		if a == nil {
			continue
		}
		t.reasons = append(t.reasons, reason{text: fmt.Sprintf("revisions %s and %s both change this table and alembic may apply them in either order", a.id, b.id), row: "AL-K1"})
		r.positionsUnknown[t] = true
		if whole {
			r.invalidate(t, &alembicInval{gone: true})
			r.mayBeGone[t] = true
		}
		for _, c := range t.columns {
			if x, _ := r.unordered(r.colTouched[c]); x != nil {
				r.info(c).nullUnknown, r.info(c).typeText = true, nil
			}
			if r.inferredRecords[c]["AL-A1"] {
				r.info(c).existUnknown = true
			}
		}
		t.indexes = slices.DeleteFunc(t.indexes, func(ix *index) bool { return r.inferredRecords[ix]["AL-A1"] })
		if r.inferredRecords[t]["AL-A1"] {
			r.tables = slices.DeleteFunc(r.tables, func(x *table) bool { return x == t })
			r.listOpen = append(r.listOpen, fmt.Sprintf("%s: revisions %s and %s may both create table %s in either order", t.file, a.id, b.id, t.q.name))
		}
	}
}

// parallelTarget reports why the target of a foreign key depends on the
// order of parallel revisions: one unordered with the key's own creates,
// drops or renames the target table or a referenced column.
func (r *alembicRun) parallelTarget(fk *foreignKey) string {
	if r.classes == nil {
		return ""
	}
	i := slices.IndexFunc(r.set.order, func(rev *alembicRevision) bool { return rev.file == fk.file })
	if i < 0 || !r.set.order[i].parallel {
		return ""
	}
	own, class := r.set.order[i], r.class(fk.written.table.name)
	for _, rev := range r.set.order {
		if !rev.parallel || r.ordered(rev, own) {
			continue
		}
		if rev.whole[class] || rev.touchesAll || slices.ContainsFunc(fk.written.columns, func(c string) bool { return rev.cols[class][c] }) {
			return fmt.Sprintf("revision %s changes the referenced table %s and alembic may apply it before or after the key's own", rev.id, fk.written.table.String())
		}
	}
	return ""
}

const contestedText = "; parallel revisions touch this table and alembic may apply them in either order"

// contest leaves an operation on a contested table unapplied: what the
// table holds after it is unknown.
func (r *alembicRun) contest(name, what string) {
	r.row = "AL-K1"
	r.set.rows["AL-K1"]++
	r.counts[r.rev].unread++
	r.touch(name)
	held := false
	for _, t := range r.tables {
		// Also a table the name was renamed to: the operation may have run
		// before the rename.
		if t.q.schema != nil || r.class(t.q.name) != r.class(name) {
			continue
		}
		held = held || t.q.name == name
		r.invalidate(t, &alembicInval{gone: true})
		r.mayBeGone[t], r.uncertain[t.q.name] = true, true
		r.partial(t, what+contestedText)
	}
	if !held {
		r.uncertain[name] = true
	}
	r.listOpen = append(r.listOpen, r.m.file+": "+what+" may create or drop table "+name+contestedText)
}

// contestKeys is contest for an index operation: the table's indexes are
// unknown.
func (r *alembicRun) contestKeys(t *table, what string) {
	r.row = "AL-K1"
	r.set.rows["AL-K1"]++
	r.counts[r.rev].unread++
	r.touch(t.q.name)
	r.mentionIndex("", t)
	r.invalidate(t, &alembicInval{allIndexes: true})
	r.partialKeys(t, what+contestedText)
}

var testNames = regexp.MustCompile(`['"]([A-Za-z0-9_$]+)['"]|([A-Za-z_][A-Za-z0-9_]*)`)

// namesIn lists the string literals of a text and the values of the names
// it reads that are literals.
func (r *alembicRun) namesIn(text string) []string {
	var out []string
	for _, m := range testNames.FindAllStringSubmatch(text, -1) {
		if m[1] != "" {
			out = append(out, m[1])
		} else if s, ok := litStr(r.substitute(facts.PythonModelExpr{Kind: "name", Name: m[2]})); ok {
			out = append(out, s)
		}
	}
	return out
}

// bookkeeping reports the set's version table (AL-K3), which is not
// emitted.
func (r *alembicRun) bookkeeping(t *table) bool {
	return t.q.schema == nil && slices.Contains(r.versionTables, t.q.name)
}

// batchRename marks the foreign keys to a column a batch block renames:
// SQLite's batch recreates the table, and the foreign keys to it keep the
// old name, while an ALTER moves them (AL-O10).
func (r *alembicRun) batchRename(t *table, col *column) {
	if r.batch == nil || !r.batch.recreate {
		return
	}
	for _, o := range r.tables {
		for _, fk := range o.foreignKeys {
			if fk.table == t && slices.Contains(fk.columns, col) {
				r.fkUnknown[fk] = fmt.Sprintf("a batch block renames the referenced column %s.%s: where the batch recreates the table (SQLite) this foreign key keeps the old name", t.q.name, col.name)
			}
		}
	}
}

// batchRenamed refuses an operation of a batch block that names a column
// the block renamed, by its old or its new name (AL-O10): where the batch
// recreates the table, its columns are keyed by their names before the
// block, so the operation is lost, or lands on another column, while an
// ALTER applies it as written. A key or index leaves the table's keys
// unknown; an add, alter, drop or second rename leaves the existence of the
// columns of those names unknown.
func (r *alembicRun) batchRenamed(method string, c facts.PythonModelExpr) bool {
	if r.batch == nil || !r.batch.recreate || len(r.batch.renamed) == 0 {
		return false
	}
	t := r.table(r.batch.table, r.batch.schema)
	if t == nil {
		return false
	}
	var names []string
	add := func(e facts.PythonModelExpr) {
		if s, ok := litStr(e); ok {
			names = append(names, s)
		} else if list, ok := litStrs(e); ok {
			names = append(names, list...)
		}
	}
	keys := true
	switch method {
	case "add_column":
		keys = false
		add(firstArg(argOr(c, 1, "column")))
	case "drop_column":
		keys = false
		add(argOr(c, 1, "column_name"))
	case "alter_column":
		keys = false
		add(argOr(c, 1, "column_name"))
		add(argOr(c, -1, "new_column_name"))
	case "create_index", "create_unique_constraint", "create_primary_key":
		add(argOr(c, 2, "columns"))
	case "create_foreign_key":
		add(argOr(c, 3, "local_cols"))
		if n, ok := litStr(argOr(c, 2, "referent_table")); ok && n == t.q.name {
			add(argOr(c, 4, "remote_cols"))
		}
	}
	renamed := false
	all := map[string]bool{}
	for _, n := range names {
		all[n] = true
		renamed = renamed || r.batch.renamed[n] != nil
		for _, o := range r.batch.renamed[n] {
			all[o] = true
		}
	}
	if !renamed {
		return false
	}
	r.row = "AL-O10"
	r.set.rows["AL-O10"]++
	r.counts[r.rev].unread++
	r.alter(t)
	why := method + " names a column the batch block renamed before it: where the batch recreates the table (SQLite) it is lost or lands on another column"
	if !keys {
		r.invalidate(t, &alembicInval{cols: all})
		r.partial(t, why)
		return true
	}
	switch method {
	case "create_primary_key":
		t.primaryKey, t.pkMaybe = nil, true
	case "create_unique_constraint":
		t.keysUnknown = true
	case "create_foreign_key":
		for n := range all {
			if col := t.column(n); col != nil {
				r.info(col).refsUnknown = true
			}
		}
	case "create_index":
		r.mentionIndex("", t)
	}
	r.partialKeys(t, why)
	return true
}

// loseForeignKeys withholds every foreign key of a table: its columns'
// references are unknown.
func (r *alembicRun) loseForeignKeys(t *table) {
	for _, fk := range t.foreignKeys {
		for _, c := range fk.local {
			r.info(c).refsUnknown = true
		}
	}
	t.foreignKeys = nil
}

// settleForeignKeys withholds, before the records are written, each foreign
// key whose target the set does not emit or may have renamed: it is not
// linked, its columns' references are unknown and the referencing table is
// partial (AL-C7).
func (r *alembicRun) settleForeignKeys() {
	for _, t := range r.tables {
		twins := map[*foreignKey]bool{}
		for i, a := range t.foreignKeys {
			for _, b := range t.foreignKeys[i+1:] {
				if slices.Equal(a.local, b.local) && a.table == b.table && slices.Equal(a.columns, b.columns) && (a.table != nil || a.written.table.name == b.written.table.name && slices.Equal(a.written.columns, b.written.columns)) {
					twins[a], twins[b] = true, true
				}
			}
		}
		t.foreignKeys = slices.DeleteFunc(t.foreignKeys, func(fk *foreignKey) bool {
			why := r.fkUnknown[fk]
			row := "AL-O10"
			if why == "" {
				if why = r.parallelTarget(fk); why != "" {
					row = "AL-K1"
				}
			}
			if why == "" && twins[fk] {
				why = "two foreign keys over the same columns have the same target, and SQLite's batch keeps one of them"
			}
			if why == "" && fk.table != nil {
				row = "AL-C7"
				switch {
				case !slices.Contains(r.tables, fk.table):
					why = "the referenced table " + fk.written.table.String() + " is no longer held by the set"
				case r.bookkeeping(fk.table):
					why = "the referenced table is alembic's version table"
				default:
					for _, c := range fk.columns {
						if !slices.Contains(fk.table.columns, c) || r.info(c).existUnknown {
							why = fmt.Sprintf("the referenced column %s.%s may have been renamed or dropped", fk.table.q.name, c.name)
						}
					}
				}
			}
			if why == "" {
				return false
			}
			for _, c := range fk.local {
				r.info(c).refsUnknown = true
			}
			m := r.ms.migrationFor(fk.file)
			text := "a foreign key whose target is unknown: " + why
			if !slices.ContainsFunc(t.reasons, func(x reason) bool { return x.text == text && x.migration == m }) {
				t.reasons = append(t.reasons, reason{migration: m, span: fk.span, text: text, row: row})
			}
			return true
		})
		// A column with another foreign key that stays keeps that one.
		for _, fk := range t.foreignKeys {
			for _, c := range fk.local {
				r.info(c).refsUnknown = false
			}
		}
	}
}
