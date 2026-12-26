package schema

import (
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file reads the reflection guards of row AL-C4 (T101 unit ALD, ADR
// 0111 Revision 3): column-name, unique-constraint and index lists an
// upgrade() body reads into a local through a SQLAlchemy inspector, and the
// conditions over them, decided under AL-A1 like the table guards of AL-C1.

// partialKeys makes a table partial for a reason that cannot change its
// column list (a key, index, foreign key or a column attribute the pass
// does not read): a column guard can still be decided from the state.
func (r *alembicRun) partialKeys(t *table, text string) {
	open := r.colsOpen[t]
	r.partial(t, text)
	if !open {
		delete(r.colsOpen, t)
	}
}

// partialAttrs makes a table partial for a reason that can change only
// column attributes (nullability, type, default): its column list, keys
// and indexes stay known to the guards.
func (r *alembicRun) partialAttrs(t *table, text string) {
	cols, keys := r.colsOpen[t], r.keysOpen[t]
	r.partial(t, text)
	if !cols {
		delete(r.colsOpen, t)
	}
	if !keys {
		delete(r.keysOpen, t)
	}
}

// columnsKnown reports that the state knows the table's column list: no
// reason the pass recorded on it may have changed its columns.
func (r *alembicRun) columnsKnown(t *table) bool {
	return t != nil && !r.colsOpen[t]
}

// keysKnown reports that the state knows the table's columns, unique
// constraints and indexes.
func (r *alembicRun) keysKnown(t *table) bool {
	return r.columnsKnown(t) && !r.keysOpen[t]
}

// reflection is a table's catalog as an inspector reflects it: its column
// names, unique constraints and indexes (names and column lists).
func reflection(t *table) string {
	var b strings.Builder
	for _, c := range t.columns {
		b.WriteString(c.name + ",")
	}
	b.WriteString("|")
	for _, k := range t.uniques {
		b.WriteString(nameOr(k.name) + ":" + alembicKeyColumns(k.cols) + ";")
	}
	b.WriteString("|")
	for _, ix := range t.indexes {
		u := ""
		if ix.unique {
			u = "u"
		}
		b.WriteString(nameOr(ix.name) + ":" + alembicKeyColumns(ix.columns) + u + ";")
	}
	return b.String()
}

func nameOr(n *string) string {
	if n == nil {
		return "?"
	}
	return *n
}

func alembicKeyColumns(cols []*column) string {
	var out []string
	for _, c := range cols {
		if c == nil {
			out = append(out, "?")
			continue
		}
		out = append(out, c.name)
	}
	return strings.Join(out, ",")
}

// reflected returns the held table an inspector read reflects, when the
// state answers the read: the set is exact, the name is no relation an
// unread block or another statement may have made, and the inspector (nil
// for a fresh one) saw the same catalog of the table when it was made as
// the state holds now, so its cache cannot answer differently.
func (r *alembicRun) reflected(insp *alembicLocal, name string) *table {
	r.touch(name)
	if len(r.setReasons) > 0 || r.uncertain[name] || r.views[name] || r.contested(name) {
		return nil
	}
	t := r.table(name, nil)
	if t == nil {
		return nil
	}
	if insp != nil && (!insp.certain || insp.uncertain[name] || insp.snap[name] != reflection(t)) {
		return nil
	}
	return t
}

var (
	reflectList  = regexp.MustCompile(`^[\[{] ?([A-Za-z_][A-Za-z0-9_]*)\[(['"])name['"]\] for ([A-Za-z_][A-Za-z0-9_]*) in (.+)\.(get_columns|get_unique_constraints|get_indexes)\(([^()]*)\) ?[\]}]$`)
	reflectCall  = regexp.MustCompile(`^(.+)\.(get_unique_constraints|get_indexes)$`)
	guardIn      = regexp.MustCompile(`^(.+?) (not in|in) ([A-Za-z_][A-Za-z0-9_]*)$`)
	guardAny     = regexp.MustCompile(`^any\(([A-Za-z_][A-Za-z0-9_]*)\[(['"])column_names['"]\] == \[([^\[\]]*)\] for ([A-Za-z_][A-Za-z0-9_]*) in ([A-Za-z_][A-Za-z0-9_]*)\)$`)
	helperInline = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_.]*)\((.*)\)$`)
)

// inspectorOf reads the inspector expression of a reflection read: a local
// bound to sa.inspect(<bind>) (returned), or sa.inspect(<bind>) written
// inline (a fresh inspector: nil and true).
func (r *alembicRun) inspectorOf(text string) (*alembicLocal, bool) {
	if l, ok := r.local[text]; ok && l.kind == "inspector" {
		return &l, true
	}
	m := helperInline.FindStringSubmatch(text)
	if m == nil || !sqlaName(r.resolve(m[1]), "inspect") || !r.bindText(strings.TrimSpace(m[2])) {
		return nil, false
	}
	return nil, true
}

// reflectAssign reads the AL-C4 locals: a comprehension of the "name" of
// each entry of get_columns, get_unique_constraints or get_indexes, or the
// list get_unique_constraints or get_indexes returns. It reports whether
// the assignment was one; the local is certain only when the state answers
// the read now.
func (r *alembicRun) reflectAssign(st facts.PythonAlembicStmt) bool {
	var what, tableText, inspText string
	switch {
	case st.Value != nil && st.Value.Kind == "other":
		m := reflectList.FindStringSubmatch(st.Test)
		if m == nil || m[1] != m[3] {
			return false
		}
		inspText, what, tableText = m[4], m[5], strings.TrimSpace(m[6])
		what = strings.TrimPrefix(what, "get_") + "_names"
	case st.Call != nil:
		m := reflectCall.FindStringSubmatch(st.Call.Name)
		if m == nil || len(st.Call.Args) != 1 || len(st.Call.Keywords) != 0 {
			return false
		}
		arg := r.substitute(st.Call.Args[0])
		s, ok := litStr(arg)
		if !ok {
			return false
		}
		inspText, what, tableText = m[1], strings.TrimPrefix(m[2], "get_"), `"`+s+`"`
	default:
		return false
	}
	insp, ok := r.inspectorOf(inspText)
	if !ok {
		return false
	}
	r.row = "AL-C4"
	r.set.rows["AL-C4"]++
	l := alembicLocal{kind: what}
	name, ok := r.stringValue(tableText)
	var t *table
	if ok {
		t = r.reflected(insp, name)
	}
	switch {
	case t == nil:
	case what == "columns_names":
		if r.columnsKnown(t) {
			l.certain, l.names = true, map[string]bool{}
			for _, c := range t.columns {
				l.names[c.name] = true
			}
		}
	case r.keysKnown(t):
		l.certain = true
		l.uniqueCols, l.indexCols = keyLists(t.uniques, nil), indexLists(t.indexes, false)
		l.uniqueIndexCols = indexLists(t.indexes, true)
		l.names, l.other = map[string]bool{}, map[string]bool{}
		uniques, indexes := map[string]bool{}, map[string]bool{}
		for _, k := range t.uniques {
			if k.name == nil {
				l.namesUnknown = true
				continue
			}
			uniques[*k.name] = true
		}
		for _, ix := range t.indexes {
			if ix.name == nil {
				l.namesUnknown = true
				continue
			}
			indexes[*ix.name] = true
		}
		// Dialects differ on what each list holds: Postgres lists the
		// index behind a unique constraint among the indexes, MySQL a
		// unique index among the unique constraints. A name or column
		// list in the other list is not decided.
		if strings.HasPrefix(what, "unique") {
			l.names, l.other = uniques, indexes
		} else {
			l.names, l.other = indexes, uniques
		}
	}
	r.local[st.Target] = l
	return true
}

func keyLists(keys []*key, _ []*index) []string {
	var out []string
	for _, k := range keys {
		out = append(out, alembicKeyColumns(k.cols))
	}
	return out
}

func indexLists(ixs []*index, uniqueOnly bool) []string {
	var out []string
	for _, ix := range ixs {
		if uniqueOnly && !ix.unique {
			continue
		}
		out = append(out, alembicKeyColumns(ix.columns))
	}
	return out
}

// reflectAtom decides an AL-C4 condition: `<str> [not] in <names>` over a
// column, unique-constraint or index name list, or `any(<v>["column_names"]
// == [<str>, ...] for <v> in <list>)` over the unique constraints or indexes
// get_unique_constraints or get_indexes returned.
func (r *alembicRun) reflectAtom(text string) (alembicDecision, bool) {
	if m := guardIn.FindStringSubmatch(text); m != nil {
		l, ok := r.local[m[3]]
		if !ok || !strings.HasSuffix(l.kind, "_names") {
			return undecided(), false
		}
		v, ok := r.stringValue(strings.TrimSpace(m[1]))
		if !ok || !l.certain {
			return undecided(), true
		}
		in := l.names[v]
		if l.kind != "columns_names" && !in && (l.namesUnknown || l.other[v]) {
			return undecided(), true
		}
		if l.kind != "columns_names" && in && l.other[v] {
			return undecided(), true
		}
		r.set.rows["AL-C4"]++
		return alembicDecision{value: in == (m[2] == "in"), decided: true, assumes: []string{"AL-A1"}}, true
	}
	if m := guardAny.FindStringSubmatch(text); m != nil && m[1] == m[4] {
		l, ok := r.local[m[5]]
		if !ok || l.kind != "unique_constraints" && l.kind != "indexes" {
			return undecided(), false
		}
		var cols []string
		for _, part := range splitGuard(m[3], ",") {
			v, ok := r.stringValue(strings.TrimSpace(part))
			if !ok {
				return undecided(), true
			}
			cols = append(cols, v)
		}
		if !l.certain || len(cols) == 0 {
			return undecided(), true
		}
		want := strings.Join(cols, ",")
		own, other := l.uniqueCols, l.uniqueIndexCols
		if l.kind == "indexes" {
			own, other = l.indexCols, l.uniqueCols
		}
		in := slices.Contains(own, want)
		if !in && slices.Contains(other, want) {
			// Listed in the other list on some dialect.
			return undecided(), true
		}
		r.set.rows["AL-C4"]++
		return alembicDecision{value: in, decided: true, assumes: []string{"AL-A1"}}, true
	}
	return undecided(), false
}
