package sqlalchemy

import (
	"fmt"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/models"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/testscope"
)

// table is one table a class or a Core Table call defines, as the rows
// read it; record converts it into the kit's record.
type table struct {
	g                    *group
	identity, file, name string
	model                string
	modelLine            int
	modelIdentity        string
	cls                  *classRec
	binding              string
	span                 contract.Span
	schema               *string
	schemaKnown          bool
	test                 bool
	colsComplete         bool
	consComplete         bool
	pkOpen               bool
	elementsUnknown      bool
	reasons              []models.Reason
	columns              []*column
	uniques, indexes     []map[string]any
	checks               []map[string]any
	pkOrder              []string
	pkc                  bool
	ddlHooks             bool
	refused              string
	// parent is the mapped class a joined-inheritance table inherits from
	// (its rows also have a row in the parent's table); nil otherwise.
	parent *classKey
}

func (l *linker) newTable(g *group, file, model string, line int) *table {
	t := &table{g: g, file: file, model: model, modelLine: line, identity: "table:" + file + "#" + model, colsComplete: true, consComplete: true}
	t.span = contract.Span{StartLine: line, EndLine: line}
	g.tables = append(g.tables, t)
	return t
}

// addColumn adds a column; an unknown column is left out (its name may be
// wrong) and makes the column set partial.
func (t *table) addColumn(c *column) {
	if c.unknown {
		t.colsComplete, t.consComplete = false, false
		for _, r := range c.reasons {
			r.Fact = models.Fact("column_set")
			t.reasons = append(t.reasons, r)
		}
		return
	}
	t.columns = append(t.columns, c)
}

func (t *table) partial(row, file string, line int, why string, cols, cons bool) {
	tag(row)
	f := "constraint_set"
	if cols {
		f = "column_set"
	}
	t.reasons = append(t.reasons, models.Reason{Row: row, Fact: models.Fact(f), File: file, Line: line, Reason: why})
	if cols {
		t.colsComplete = false
	}
	if cols || cons {
		t.consComplete = false
	}
}

func (t *table) partialReason(r models.Reason, cols bool) {
	t.partial(r.Row, r.File, r.Line, r.Reason, cols, true)
}

// openPrimaryKey records that the table's primary key may differ from its
// columns' flags.
func (t *table) openPrimaryKey(why string) {
	t.openPrimaryKeyRow("SA-X1", why)
}

func (t *table) openPrimaryKeyRow(row, why string) {
	t.pkOpen = true
	t.reasons = append(t.reasons, models.Reason{Row: row, Fact: models.Fact("constraint_set"), File: t.file, Line: t.modelLine, Reason: why + " (the primary key is not known)"})
}

func (t *table) column(name string) *column {
	for _, c := range t.columns {
		if c.name == name {
			return c
		}
	}
	return nil
}

// argsHavePKC reports a PrimaryKeyConstraint in a __table_args__ tuple.
func (l *linker) argsHavePKC(owner *classRec, m *facts.PythonModelMember) bool {
	if m.Value == nil || m.Value.Kind != "tuple" {
		return false
	}
	for i := range m.Value.Args {
		e := &m.Value.Args[i]
		if e.Kind == "call" && l.canon(owner.file, owner.rec.Scope, e) == "sqlalchemy.PrimaryKeyConstraint" {
			return true
		}
	}
	return false
}

// tableArgs is SA-X1 for a class's __table_args__.
func (l *linker) tableArgs(t *table, file string, scope int, m *facts.PythonModelMember) {
	tag("SA-X1")
	v := m.Value
	switch {
	case v == nil:
		t.partial("SA-X1", file, m.Line, "__table_args__ is not read", false, true)
	case v.Kind == "dict":
		t.schemaKnown = true
		l.tableOptions(t, file, m.Line, *v)
	case v.Kind == "tuple":
		t.schemaKnown = true
		for i, e := range v.Args {
			if e.Kind == "dict" {
				if i != len(v.Args)-1 {
					// Declarative passes only a trailing dict as Table()
					// keywords; Table() rejects any other element that is no
					// schema item (ArgumentError).
					l.failTable(t, file, m.Line, "an options dict before the last element of __table_args__ (Table() rejects it: ArgumentError)")
					return
				}
				l.tableOptions(t, file, m.Line, e)
				continue
			}
			if e.Kind == "literal" && e.LitKind != "none" {
				l.failTable(t, file, m.Line, "a literal element of __table_args__ that is no schema item (Table() rejects it: ArgumentError)")
				return
			}
			l.tableItem(t, file, scope, m.Line, e)
		}
	default:
		t.partial("SA-X1", file, m.Line, "__table_args__ is not a tuple or dict literal", false, true)
	}
}

// tableOptions reads the options dict: schema and comment (SA-X1).
func (l *linker) tableOptions(t *table, file string, line int, d facts.PythonModelExpr) {
	if len(d.Keys) != len(d.Args) || len(d.Keys) == 0 {
		t.partial("SA-X1", file, line, "an options dict that is not read", false, true)
		t.schemaKnown = false
		return
	}
	for i, k := range d.Keys {
		key, ok := litStr(k)
		if !ok || i >= len(d.Args) {
			t.partial("SA-X1", file, line, "an options key that is not a literal", false, true)
			t.schemaKnown = false
			continue
		}
		v := d.Args[i]
		switch key {
		case "schema":
			switch {
			case v.Kind == "literal" && v.LitKind == "none":
				t.schema = nil
			case v.Kind == "literal" && v.LitKind == "str":
				s := v.Literal
				t.schema = &s
			default:
				t.schemaKnown = false
				t.partial("SA-X1", file, line, "schema is not a literal", false, true)
			}
		case "comment", "info":
		case "postgresql_with":
			// SA-X1b: SQLAlchemy 2.1 accepts it and the oracle shows the
			// facts unchanged; 2.0 rejects it when the class is created.
			tag("SA-X1b")
			switch t.g.major {
			case "2.1":
			case "2.0":
				tag("SA-P1")
				t.refused = "SQLAlchemy 2.0 rejects the table option postgresql_with (ArgumentError)"
				l.diag(file, "warning", "schema_model_import_failure", fmt.Sprintf("%s:%d: model table %s cannot be created (%s); no table claimed (SA-P1)", file, line, t.model, t.refused))
			default:
				t.refused = "the table option postgresql_with is accepted by SQLAlchemy 2.1 only and the version is not pinned"
				l.notClaimed(file, line, "model table "+t.model, "SA-X1b", t.refused)
			}
		case "extend_existing", "keep_existing":
			t.partial("SA-X1", file, line, "table option "+key+": the table may merge with another definition of the name", true, true)
		default:
			switch {
			case tableKeywords[key]:
				t.partial("SA-X1", file, line, "table option "+key+" is not read", false, true)
				t.schemaKnown = false
			case !strings.Contains(strings.TrimLeft(key, "_"), "_"):
				// Table() takes other keywords only as <dialect>_<argument>
				// (TypeError: "Additional arguments should be named
				// <dialectname>_<argument>").
				l.failTable(t, file, line, "table option "+key+" is neither a Table() keyword nor <dialect>_<argument> (Table() rejects it: TypeError)")
				return
			default:
				// A dialect argument: the dialect accepts or rejects it when
				// the table is made, and only postgresql_with (SA-X1b) is
				// audited.
				if t.refused == "" {
					t.refused = "table option " + key + ": whether the dialect accepts it is not audited"
					l.notClaimed(file, line, "model table "+t.model, "SA-X1", t.refused)
				}
				return
			}
		}
	}
}

// tableKeywords are Table()'s keyword parameters other than the ones
// tableOptions reads (the audited signatures of 2.0.59 and 2.1.10).
var tableKeywords = map[string]bool{"quote": true, "quote_schema": true, "autoload_with": true, "autoload_replace": true,
	"resolve_fks": true, "include_columns": true, "implicit_returning": true, "listeners": true, "prefixes": true,
	"_extend_on": true, "_no_init": true, "_creator_ddl": true, "_dropper_ddl": true}

// failTable is SA-P1 for a table whose creation the source proves fails:
// no table is claimed.
func (l *linker) failTable(t *table, file string, line int, why string) {
	tag("SA-P1")
	if t.refused != "" {
		return
	}
	t.refused = why
	l.diag(file, "warning", "schema_model_import_failure", fmt.Sprintf("%s:%d: model table %s cannot be created (%s); no table claimed (SA-P1)", file, line, t.model, why))
}

// columnsByKey maps a constraint's or index's string columns to column
// names as SQLAlchemy does: by key in table.c (the column name unless
// key= is given), never by attribute name. missing names a string no
// column of a complete column set has (SQLAlchemy raises
// ConstraintColumnNotFoundError: SA-P1); unknown is set when a column the
// string may name is not read.
func (t *table) columnsByKey(keys []string) (names []string, missing, unknown string) {
	for _, k := range keys {
		var hit *column
		for _, c := range t.columns {
			if !c.keyUnknown && c.colKey() == k {
				hit = c
				break
			}
		}
		if hit == nil {
			for _, c := range t.columns {
				if c.keyUnknown {
					return nil, "", "column " + c.name + " has a key= that is not read"
				}
			}
		}
		switch {
		case hit != nil && hit.nameAssumed != "" && hit.keySet:
			return nil, "", "the name of column " + k + " is not read"
		case hit != nil:
			// SA-M10: under SA-V2 the string names a column of the table,
			// so a column without key= whose name was only assumed has it.
			hit.nameAssumed = ""
			names = append(names, hit.name)
		case t.colsComplete && !t.namesAssumed():
			return nil, k, ""
		default:
			return nil, "", "column " + k + " is not read"
		}
	}
	return names, "", ""
}

// tableItem reads one constraint or index element (SA-X1, SC-1).
func (l *linker) tableItem(t *table, file string, scope, line int, e facts.PythonModelExpr) {
	if e.Kind != "call" {
		t.partial("SA-X1", file, line, "an element that is not a constraint call", false, true)
		return
	}
	name := func() (any, bool) {
		v, ok := kw(&e, "name")
		if !ok {
			return nil, true
		}
		s, ok := litStr(v)
		if !ok {
			return nil, false
		}
		if t.g.namesUnknown {
			return nil, true
		}
		return s, true
	}
	onlyKeywords := func(allowed ...string) bool {
		for _, k := range e.Keywords {
			ok := false
			for _, a := range allowed {
				ok = ok || k.Name == a
			}
			if !ok {
				return false
			}
		}
		return true
	}
	switch l.canon(file, scope, &e) {
	case "sqlalchemy.UniqueConstraint":
		if k, ok := predicateKeyword(e.Keywords); ok {
			t.partial("SA-X1", file, line, "UniqueConstraint keyword "+k+" (a partial constraint) is not claimed", false, true)
			return
		}
		cols, ok := strArgs(e.Args)
		n, nameOK := name()
		if !ok || !nameOK || !onlyKeywords("name") {
			t.partial("SA-X1", file, line, "UniqueConstraint the rows do not read", false, true)
			return
		}
		cols, ok = l.keyedColumns(t, file, line, "UniqueConstraint", cols)
		if !ok {
			return
		}
		t.uniques = append(t.uniques, map[string]any{"name": n, "columns": cols})
	case "sqlalchemy.Index":
		if len(e.Args) == 0 || e.Args[0].Kind != "literal" || e.Args[0].LitKind != "str" {
			t.partial("SA-X1", file, line, "Index without a literal name", false, true)
			return
		}
		if k, ok := predicateKeyword(e.Keywords); ok {
			t.partial("SA-X1", file, line, "Index keyword "+k+" (a partial index) is not claimed", false, true)
			return
		}
		var n any = e.Args[0].Literal
		if t.g.namesUnknown {
			n = nil
		}
		ix := map[string]any{"name": n, "unique": false, "columns": nil}
		if cols, ok := strArgs(e.Args[1:]); ok {
			if cols, ok = l.keyedColumns(t, file, line, "Index", cols); !ok {
				return
			}
			ix["columns"] = cols
		}
		for _, k := range e.Keywords {
			switch {
			case k.Name == "unique":
				b, ok := litBool(k.Value)
				if !ok {
					t.partial("SA-X1", file, line, "Index unique= is not a literal", false, true)
					return
				}
				ix["unique"] = b
			case dialectKeyword(k.Name):
			default:
				t.partial("SA-X1", file, line, "Index keyword "+k.Name+" is not read", false, true)
				return
			}
		}
		t.indexes = append(t.indexes, ix)
	case "sqlalchemy.CheckConstraint":
		n, nameOK := name()
		if len(e.Args) != 1 || !nameOK || !onlyKeywords("name") {
			t.partial("SA-X1", file, line, "CheckConstraint the rows do not read", false, true)
			return
		}
		ck := map[string]any{"name": n, "sqltext": nil}
		if s, ok := litStr(e.Args[0]); ok {
			ck["sqltext"] = s
		}
		t.checks = append(t.checks, ck)
	case "sqlalchemy.PrimaryKeyConstraint":
		cols, ok := strArgs(e.Args)
		_, nameOK := name()
		if !ok || !nameOK || !onlyKeywords("name") || t.pkc {
			t.partial("SA-X1", file, line, "PrimaryKeyConstraint the rows do not read", false, true)
			t.openPrimaryKey("a PrimaryKeyConstraint the rows do not read")
			return
		}
		if cols, ok = l.keyedColumns(t, file, line, "PrimaryKeyConstraint", cols); !ok {
			t.openPrimaryKey("a PrimaryKeyConstraint the rows do not read")
			return
		}
		t.pkc = true
		t.pkOrder = cols
		for _, n := range cols {
			if c := t.column(n); c != nil {
				c.inPKC = true
			} else {
				t.openPrimaryKey("PrimaryKeyConstraint names column " + n + ", which is not read")
			}
		}
		for _, c := range t.columns {
			if !c.inPKC && c.pk != nil && *c.pk {
				t.openPrimaryKey("a primary_key column outside the PrimaryKeyConstraint")
			}
		}
	case "sqlalchemy.ForeignKeyConstraint":
		l.foreignKeyConstraint(t, file, line, e, name)
	default:
		t.partial("SA-X1", file, line, "element "+exprText(e)+" is not read", false, true)
	}
}

// keyedColumns maps an element's string columns by key (columnsByKey):
// a string no column of a complete set has is SA-P1, a column not read
// leaves the constraint set partial; ok is false in both cases.
func (l *linker) keyedColumns(t *table, file string, line int, kind string, keys []string) ([]string, bool) {
	names, missing, unknown := t.columnsByKey(keys)
	switch {
	case missing != "":
		l.failTable(t, file, line, kind+" names "+missing+", which is no column key of the table (ConstraintColumnNotFoundError)")
		return nil, false
	case unknown != "":
		t.partial("SA-X1", file, line, kind+": "+unknown, false, true)
		return nil, false
	}
	return names, true
}

// foreignKeyConstraint reads ForeignKeyConstraint([local...], ["t.c"...])
// with ondelete, onupdate and name (SA-X1).
func (l *linker) foreignKeyConstraint(t *table, file string, line int, e facts.PythonModelExpr, name func() (any, bool)) {
	bad := func(why string) {
		t.partial("SA-X1", file, line, why, false, true)
		for _, c := range t.columns {
			c.fkUnknown = true
		}
	}
	if len(e.Args) != 2 || e.Args[0].Kind != "list" && e.Args[0].Kind != "tuple" || e.Args[1].Kind != "list" && e.Args[1].Kind != "tuple" {
		bad("ForeignKeyConstraint without literal column lists")
		return
	}
	local, ok1 := strArgs(e.Args[0].Args)
	refs, ok2 := strArgs(e.Args[1].Args)
	if !ok1 || !ok2 || len(local) != len(refs) || len(local) == 0 {
		bad("ForeignKeyConstraint column lists the rows do not read")
		return
	}
	switch names, missing, unknown := t.columnsByKey(local); {
	case missing != "":
		l.failTable(t, file, line, "ForeignKeyConstraint names "+missing+", which is no column key of the table (ConstraintColumnNotFoundError)")
		return
	case unknown != "":
		bad("ForeignKeyConstraint: " + unknown)
		return
	default:
		local = names
	}
	var onDelete, onUpdate any
	for _, k := range e.Keywords {
		s, ok := litStr(k.Value)
		switch {
		case k.Name == "ondelete" && ok:
			onDelete = s
		case k.Name == "onupdate" && ok:
			onUpdate = s
		case k.Name == "name":
		default:
			bad("ForeignKeyConstraint keyword " + k.Name + " is not read")
			return
		}
	}
	n, nameOK := name()
	if !nameOK {
		bad("ForeignKeyConstraint name is not a literal")
		return
	}
	var tbl string
	var schema *string
	var refCols []string
	for i, r := range refs {
		fk := splitTarget(r)
		if fk == nil || i > 0 && (fk.Table != tbl || !sameSchema(fk.Schema, schema)) {
			bad("ForeignKeyConstraint targets the rows do not read")
			return
		}
		tbl, schema = fk.Table, fk.Schema
		refCols = append(refCols, fk.Column)
	}
	for i, lc := range local {
		c := t.column(lc)
		if c == nil {
			bad("ForeignKeyConstraint names column " + lc + ", which is not read")
			return
		}
		fk := &models.ForeignKey{Schema: schema, Table: tbl, Column: refCols[i], OnDelete: onDelete, OnUpdate: onUpdate,
			Columns: append([]string(nil), local...), RefColumns: append([]string(nil), refCols...), File: file, Line: line}
		if s, ok := n.(string); ok {
			fk.Name = &s
		}
		c.fks = append(c.fks, fk)
	}
}

func sameSchema(a, b *string) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}
	return *a == *b
}

// predicateKeyword returns the first `<dialect>_where` keyword of an Index
// or UniqueConstraint: the dialect then builds a partial index (CREATE
// ... INDEX ... WHERE), which holds only for the rows the predicate
// selects, so neither a plain index nor a unique fact over its columns is
// claimed.
func predicateKeyword(kws []facts.PythonModelKeyword) (string, bool) {
	for _, k := range kws {
		if len(k.Name) > len("_where") && strings.HasSuffix(k.Name, "_where") {
			return k.Name, true
		}
	}
	return "", false
}

func dialectKeyword(k string) bool {
	for _, p := range []string{"postgresql_", "mysql_", "mariadb_", "sqlite_", "mssql_", "oracle_"} {
		if strings.HasPrefix(k, p) {
			return true
		}
	}
	return false
}

func strArgs(args []facts.PythonModelExpr) ([]string, bool) {
	out := []string{}
	for _, a := range args {
		s, ok := litStr(a)
		if !ok {
			return nil, false
		}
		out = append(out, s)
	}
	return out, true
}

// coreTable is SC-1 for one Table(...) call.
func (l *linker) coreTable(file string, pt *facts.PythonModelTable) {
	call := &pt.Call
	if l.canon(file, pt.Scope, call) != "sqlalchemy.Table" {
		return
	}
	l.read[ReadKey(file, pt.Line)] = true
	subject := "Core table"
	if pt.Binding != "" {
		subject = "Core table " + pt.Binding
	}
	if pt.Conditional {
		l.notClaimed(file, pt.Line, subject, "SC-1", "conditional or in a function")
		return
	}
	if len(call.Args) < 2 {
		l.notClaimed(file, pt.Line, subject, "SC-1", "no name and metadata arguments")
		return
	}
	name, ok := litStr(call.Args[0])
	if !ok {
		l.notClaimed(file, pt.Line, subject, "SC-1", "the table name is not a literal")
		return
	}
	g, why := l.metadataArg(file, pt.Scope, call.Args[1])
	if g == nil {
		l.notClaimed(file, pt.Line, subject, "SC-1", why)
		return
	}
	if g.refusedWhy != "" {
		l.notClaimed(file, pt.Line, subject, g.refusedRow, g.refusedWhy)
		return
	}
	for _, k := range call.Keywords {
		switch k.Name {
		case "schema", "comment", "info":
		default:
			l.notClaimed(file, pt.Line, subject, "SC-1", "Table keyword "+k.Name+" is not read")
			return
		}
	}
	if why := l.forwardInExpr(file, pt.Scope, 0, call, pt.Line); why != "" {
		tag("SA-P1")
		l.diag(file, "warning", "schema_model_import_failure", fmt.Sprintf("%s:%d: %s cannot be created (%s); no table claimed (SA-P1)", file, pt.Line, subject, why))
		return
	}
	tag("SC-1")
	model := pt.Binding
	if model == "" {
		model = name
	}
	t := l.newTable(g, file, model, pt.Line)
	t.name = name
	t.binding = pt.Binding
	t.span = contract.Span{StartLine: pt.Line, EndLine: pt.Line}
	t.test = testscope.Classify(file, l.in.Tests) == testscope.Test
	t.schemaKnown = true
	if v, ok := kw(call, "schema"); ok {
		switch {
		case v.Kind == "literal" && v.LitKind == "str":
			s := v.Literal
			t.schema = &s
		case v.Kind == "literal" && v.LitKind == "none":
		default:
			t.schemaKnown = false
			t.partial("SC-1", file, pt.Line, "schema is not a literal", false, true)
		}
	}
	if pt.Binding != "" {
		l.coreBindings[file+"#"+pt.Binding] = t
	}
	var items []facts.PythonModelExpr
	for _, a := range call.Args[2:] {
		if a.Kind == "call" {
			callee, call, where, aliasWhy := l.columnExpr(file, pt.Scope, &a)
			if aliasWhy != "" {
				t.partial("SA-M7", file, pt.Line, strings.TrimPrefix(aliasWhy, "SA-M7: "), true, true)
				continue
			}
			if callee == "sqlalchemy.Column" {
				c := newColumn("", file, pt.Line)
				c.nameRow = "SC-1"
				prev := l.scanning
				l.scanning = g
				l.readColumnCall(c, g, where, call, nil, at{}, false)
				l.scanning = prev
				if c.name == "" {
					t.partial("SC-1", file, pt.Line, "a Column without a literal name", true, true)
					continue
				}
				c.attr = c.name
				t.addColumn(c)
				continue
			}
			if callee == "" && l.canon(file, pt.Scope, &a) == "" {
				// A call of an unread function may return a column.
				t.partial("SC-1", file, pt.Line, "Graphvein couldn't read `"+exprText(a)+"`, which may be a column", true, true)
				continue
			}
		}
		items = append(items, a)
	}
	for _, e := range items {
		l.tableItem(t, file, pt.Scope, pt.Line, e)
	}
}

// metadataArg resolves a Core table's metadata argument to its group: a
// module-level MetaData() binding, `<Base>.metadata` or `db.metadata`.
func (l *linker) metadataArg(file string, scope int, e facts.PythonModelExpr) (*group, string) {
	if e.Kind != "name" {
		return nil, "the metadata argument is not a name"
	}
	if i := strings.LastIndex(e.Name, "."); i > 0 && e.Name[i+1:] == "metadata" {
		head := e.Name[:i]
		if g := l.dbInstance(file, scope, head); g != nil {
			return g, ""
		}
		r := l.resolveName(file, scope, head)
		if r.class != nil {
			if ci := l.classify(*r.class); ci.g != nil && ci.state != stUnknown && ci.state != stPlain {
				return ci.g, ""
			}
		}
		return nil, "metadata " + e.Name + " is not read"
	}
	r := l.resolveName(file, scope, e.Name)
	callee, call, bfile, ok := l.callBinding(r.binding)
	if !ok || callee != "sqlalchemy.MetaData" {
		return nil, "metadata " + e.Name + " is not a module-level MetaData() binding"
	}
	key := "md:" + bfile + "#" + r.binding.Name
	if g := l.groups[key]; g != nil {
		return g, ""
	}
	g := l.newGroup(key, bfile, r.binding.Name, groupMetadata)
	l.metadataSettings(g, bfile, l.bindingLine(r.binding), call)
	return g, ""
}

// typeAnnotationMap reads SA-K2's literal type_annotation_map.
func (l *linker) typeAnnotationMap(g *group, cr *classRec, m facts.PythonModelMember) {
	tag("SA-K2")
	g.typeMapFile, g.typeMapScope = cr.file, cr.rec.Scope
	v := m.Value
	if v == nil || v.Kind != "dict" {
		g.typeMapUnknown = "type_annotation_map is not a literal dict"
		return
	}
	g.typeMap = map[string]facts.PythonModelExpr{}
	for i, k := range v.Keys {
		if k.Kind != "name" || i >= len(v.Args) {
			g.typeMapUnknown = "a type_annotation_map key that is not a class name"
			return
		}
		r := l.resolveName(cr.file, cr.rec.Scope, k.Name)
		if r.canonical == "" {
			g.typeMapUnknown = "type_annotation_map key " + k.Name + " is not a resolvable class"
			return
		}
		g.typeMap[r.canonical] = v.Args[i]
	}
}

// finishClasses joins single-table subclasses to their parents' tables,
// resolves object foreign keys and applies the table-level refusals.
func (l *linker) finishClasses() {
	keys := make([]classKey, 0, len(l.built))
	for k := range l.built {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if a.file != b.file {
			return a.file < b.file
		}
		if a.scope != b.scope {
			return a.scope < b.scope
		}
		return a.name < b.name
	})
	for _, k := range keys {
		d := l.built[k]
		if d.cls == nil {
			continue
		}
		l.steps.Guard(k.file, "single-table inheritance", "model class "+k.name, func() { l.joinParent(k, d) })
	}
	for _, g := range l.order {
		for _, t := range g.tables {
			l.steps.Guard(t.file, "foreign keys", "model table "+t.identity, func() { l.objectForeignKeys(t) })
		}
		l.steps.Guard(g.file, "foreign keys", "named targets of "+g.key, func() { l.namedTargets(g) })
		l.steps.Guard(g.file, "foreign keys", "keyed targets of "+g.key, func() { l.keyedTargets(g) })
		l.steps.Guard(g.file, "foreign keys", "types of "+g.key, func() { l.foreignKeyTypes(g) })
	}
	for _, g := range l.order {
		byName := map[string][]*table{}
		for _, t := range g.tables {
			key := t.name
			if t.schema != nil {
				key = *t.schema + "." + key
			}
			byName[key] = append(byName[key], t)
		}
		for _, ts := range byName {
			if len(ts) < 2 {
				continue
			}
			for _, t := range ts {
				t.refused = "table name " + t.name + " is defined more than once in one metadata"
				l.notClaimed(t.file, t.modelLine, "model table "+t.model, "D", t.refused)
			}
		}
		for _, t := range g.tables {
			if t.cls == nil || t.refused != "" || !t.colsComplete || t.pkOpen || t.pkc {
				continue
			}
			known, has := true, false
			for _, c := range t.columns {
				if c.pk == nil {
					known = false
				} else if *c.pk {
					has = true
				}
			}
			if known && !has {
				tag("SA-P1")
				t.refused = "no primary key"
				l.diag(t.file, "warning", "schema_model_import_failure", fmt.Sprintf("%s:%d: model class %s cannot be created (no primary key column and no PrimaryKeyConstraint); no table claimed (SA-P1)", t.file, t.modelLine, t.model))
			}
		}
	}
}

// ownerTable is the table a mapped class's columns live in: its own, or
// its parent's for single-table inheritance.
func (l *linker) ownerTable(k classKey, depth int) *table {
	if depth > 30 {
		return nil
	}
	d := l.decide(k)
	switch {
	case d.table != nil:
		return d.table
	case d.parent != nil:
		return l.ownerTable(*d.parent, depth+1)
	}
	return nil
}

// joinParent adds a single-table subclass's columns to its parent's table
// (SA-N2), or makes the parent's column set partial when the subclass is
// not read.
func (l *linker) joinParent(k classKey, d *decision) {
	if d.parent == nil {
		if d.unknown == "" || d.table != nil || d.failed {
			return
		}
		ci := l.classify(k)
		if ci.state != stMapped && ci.state != stRefused {
			return
		}
		mro, why := l.mro(k, 0)
		if why != "" {
			return
		}
		for i := 1; i < len(mro); i++ {
			if mro[i].key == nil || l.roleOf(mro[i], i) != roleMapped {
				continue
			}
			if owner := l.ownerTable(*mro[i].key, 0); owner != nil {
				owner.partial("SA-N2", k.file, d.cls.rec.Line, "subclass "+k.name+" is not read (it may add columns)", true, true)
			}
			return
		}
		return
	}
	owner := l.ownerTable(*d.parent, 0)
	if owner == nil {
		return
	}
	for _, c := range d.contrib {
		if c.pk != nil && *c.pk {
			tag("SA-P1")
			l.diag(k.file, "warning", "schema_model_import_failure", fmt.Sprintf("%s:%d: model class %s cannot be created (a primary key column on a single-table subclass); no columns added (SA-P1)", k.file, d.cls.rec.Line, k.name))
			return
		}
		if o := owner.column(c.name); o != nil && !c.useExisting && (o.nameAssumed != "" || c.nameAssumed != "") {
			owner.partial("SA-M10", k.file, d.cls.rec.Line, "Graphvein couldn't tell whether subclass "+k.name+" adds the column "+c.name+" or the table already has it", true, true)
			return
		}
		if owner.column(c.name) != nil && !c.useExisting {
			tag("SA-P1")
			l.diag(k.file, "warning", "schema_model_import_failure", fmt.Sprintf("%s:%d: model class %s cannot be created (column %s is already on table %s); no columns added (SA-P1)", k.file, d.cls.rec.Line, k.name, c.name, owner.name))
			return
		}
	}
	for _, r := range d.contribPartial {
		owner.partialReason(r, true)
	}
	for _, c := range d.contrib {
		if c.useExisting && owner.column(c.name) != nil {
			continue
		}
		owner.addColumn(c)
	}
}

// objectForeignKeys resolves ForeignKey(Class.attr), ForeignKey(Class.
// __table__.c.col) and ForeignKey(table.c.col) to the claimed column
// (SA-C6).
func (l *linker) objectForeignKeys(t *table) {
	for _, c := range t.columns {
		for _, o := range c.objFKs {
			target, col := l.objectTarget(o)
			if target == nil || col == nil || target.g != t.g {
				c.fkUnknown = true
				c.reason("SA-C6", "foreign_keys", "ForeignKey("+o.head+"."+o.attr+") does not resolve to a claimed column")
				continue
			}
			c.fks = append(c.fks, &models.ForeignKey{Schema: target.schema, Table: target.name, Column: col.name, OnDelete: o.onDelete, File: c.file, Line: o.line})
		}
	}
}

func (l *linker) objectTarget(o objFK) (*table, *column) {
	r := l.resolveName(o.file, o.scope, o.head)
	if r.class != nil {
		t := l.ownerTable(*r.class, 0)
		if t == nil || t.refused != "" {
			return nil, nil
		}
		for _, c := range t.columns {
			if o.viaTable && c.colKey() == o.attr || !o.viaTable && c.attr == o.attr && c.owner == *r.class {
				return t, c
			}
		}
		if !o.viaTable {
			for _, c := range t.columns {
				if c.attr == o.attr {
					return t, c
				}
			}
		}
		return t, nil
	}
	b := r.binding
	if b.File == "" || b.External || !o.viaTable {
		return nil, nil
	}
	t := l.coreBindings[b.File+"#"+b.Name]
	if t == nil || t.refused != "" {
		return nil, nil
	}
	for _, c := range t.columns {
		if c.keyUnknown {
			return t, nil
		}
	}
	for _, c := range t.columns {
		if c.colKey() == o.attr {
			return t, c
		}
	}
	return t, nil
}

// keyedTargets maps the string targets of foreign keys ("<table>.<key>")
// to column names where the target table of the group has a column whose
// key differs from its name: SQLAlchemy finds the target column by key
// (ForeignKey._link_to_col_by_colstring). A target that names no key of
// a complete column set, or a table with an unread key, leaves the
// column's foreign keys unknown.
func (l *linker) keyedTargets(g *group) {
	byName := map[string][]*table{}
	for _, t := range g.tables {
		byName[t.name] = append(byName[t.name], t)
	}
	keyed := func(t *table) bool {
		for _, c := range t.columns {
			if c.keyUnknown || c.keySet && c.key != c.name {
				return true
			}
		}
		return false
	}
	for _, t := range g.tables {
		for _, c := range t.columns {
			for _, fk := range c.fks {
				targets := byName[fk.Table]
				if len(targets) != 1 || !sameSchema(targets[0].schema, fk.Schema) || !keyed(targets[0]) {
					continue
				}
				tt := targets[0]
				mapCol := func(k string) (string, bool) {
					for _, x := range tt.columns {
						if x.keyUnknown && x.nameAssumed != "" && x.attr == k {
							// SA-V7: the unread part gives neither a name
							// nor a key; the target is an inferred record.
							return x.name, true
						}
					}
					for _, x := range tt.columns {
						if x.keyUnknown {
							return "", false
						}
					}
					for _, x := range tt.columns {
						if x.colKey() == k {
							return x.name, true
						}
					}
					return "", false
				}
				ok := true
				if n, hit := mapCol(fk.Column); hit {
					fk.Column = n
				} else {
					ok = false
				}
				for i, rc := range fk.RefColumns {
					if n, hit := mapCol(rc); hit {
						fk.RefColumns[i] = n
					} else {
						ok = false
					}
				}
				if !ok {
					c.fkUnknown = true
					c.reason("SA-C6", "foreign_keys", "ForeignKey target "+fk.Table+"."+fk.Column+" names no column key of a read table")
				}
			}
		}
	}
}
