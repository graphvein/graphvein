package server

import (
	"encoding/json"
	"fmt"
	"net/url"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/export"
	"github.com/graphvein/graphvein/internal/extract/models"
	"github.com/graphvein/graphvein/internal/extract/tableaccess"
	"github.com/graphvein/graphvein/internal/secretclass"
	"github.com/graphvein/graphvein/internal/store"
)

// This file makes the workbook of the database tables (rows XL-30 to XL-32 of
// docs/contract/claims/export.md): the tables, their columns, and the code that
// reads and writes them.

// tableStates say how sure a table's columns are.
var tableStates = map[string]string{
	completenessComplete: "complete",
	completenessInSource: "complete as far as the migrations show",
	completenessPartial:  "partial",
	completenessUnknown:  "not known",
}

// tableListTexts say why a list of tables may not be whole.
var tableListTexts = map[string]string{
	"opaque_statements":        "Graphvein couldn't read what some statements do. They may create or change tables that aren't listed here.",
	"member_unreadable":        "A migration file or folder could not be read. It may create tables that aren't listed here.",
	"unsupported_config":       "The package's sqlx.toml configures something Graphvein does not read.",
	"unsupported_statements":   "Graphvein doesn't support some statements (for example SELECT … INTO). They may create tables that aren't listed here.",
	"statement_counts_unknown": "A migration may hold statements Graphvein couldn't read.",
	"unread_operations":        "Some Alembic operations were not read. They may create tables that aren't listed here.",
	"model_unread":             "Some definitions that may be tables were not read.",
	"model_core_tables":        "Some files define SQLAlchemy Core tables, which Graphvein does not read.",
	"model_counts_unknown":     "How many definitions of a file were not read is not known.",
	"model_not_claimed":        "Some definitions could not be read as tables. They may still be tables.",
	"python_unread":            "Some Python files were not read. They may define tables.",
	"python_scan_gap":          "Some paths were not read. Files there may define tables.",
}

// modelFiles names the files a tool's models are written in, as the Schema page
// does (web/src/sections/schema/tools.ts).
var modelFiles = map[string]string{"sqlmodel": "Python", "sqlalchemy": "Python", "django": "Python", "drizzle": "TypeScript", "typeorm": "TypeScript", "sequelize": "TypeScript or JavaScript", "supabase_types": "TypeScript", "prisma": "Prisma", "gorm": "Go", "diesel": "Rust"}

const tableListOther = "The list of tables may not be complete."

// asString is a text attribute, "" for any other value.
func asString(attrs map[string]any, key string) string {
	s, _ := attrs[key].(string)
	return s
}

// tableTool is the tool a table is defined with. A set of plain SQL migrations is
// read for sqlx.
func tableTool(n contract.Node) string {
	if t := asString(n.Attributes, "tool"); t != "" {
		return t
	}
	return "sqlx"
}

// yesNo is a bool attribute as text; any other value is not known.
func yesNo(attrs map[string]any, key string) string {
	if v, ok := attrs[key].(bool); ok {
		return export.Text(v)
	}
	return "not known"
}

// typeText is a column's type. A type that the source gives in part says what
// is not known, and one that depends on the database names each.
func typeText(attrs map[string]any) string {
	if by := dialectsWith(attrs, "type"); by != nil {
		return perDialect(by, typeText)
	}
	t := asString(attrs, "type")
	if f, ok := attrs["type_family"].(map[string]any); ok {
		name := asString(f, "name")
		if name == "" || t != "" {
			return "not known"
		}
		return name + " (" + strings.Join(stringList(f["unknown"]), ", ") + " not known)"
	}
	if t == "" {
		if w := asString(attrs, "type_written"); w != "" {
			return "not known (written " + w + ")"
		}
		return "not known"
	}
	if r := asString(attrs, "type_resolved"); r != "" {
		return t + " (" + r + ")"
	}
	if strings.Contains(t, "(") {
		return t
	}
	if n, ok := intValue(attrs["length"]); ok {
		return fmt.Sprintf("%s(%d)", t, n)
	}
	if p, ok := intValue(attrs["precision"]); ok {
		if s, ok := intValue(attrs["scale"]); ok {
			return fmt.Sprintf("%s(%d, %d)", t, p, s)
		}
		return fmt.Sprintf("%s(%d)", t, p)
	}
	return t
}

// dialectsWith are the entries per database of a column, when they state the
// fact; a fact they leave out is the same on every database.
func dialectsWith(attrs map[string]any, fact string) map[string]any {
	by, _ := attrs["by_dialect"].(map[string]any)
	for _, v := range by {
		entry, _ := v.(map[string]any)
		if _, ok := entry[fact]; !ok {
			return nil
		}
	}
	if len(by) == 0 {
		return nil
	}
	return by
}

// perDialect is one value when every database has the same, else each with its
// database.
func perDialect(by map[string]any, text func(map[string]any) string) string {
	var names []string
	for d := range by {
		names = append(names, d)
	}
	sort.Strings(names)
	var parts []string
	same := true
	first := ""
	for i, d := range names {
		entry, _ := by[d].(map[string]any)
		t := text(entry)
		if i == 0 {
			first = t
		}
		same = same && t == first
		parts = append(parts, d+": "+t)
	}
	if same {
		return first
	}
	return strings.Join(parts, "; ")
}

// defaultText is a column's default, in words where the database has none.
func defaultText(name, state string, attrs map[string]any) string {
	shown := func(s string) string { return secretclass.MaskDefault(name, s) }
	switch state {
	case defaultWritten:
		return shown(asString(attrs, "default"))
	case defaultImplied:
		return shown(asString(attrs, "default_implied")) + " (follows from the type)"
	case defaultNone:
		return "none"
	case defaultServer:
		if t := asString(attrs, "server_default_text"); t != "" {
			return shown(t)
		}
		return "set by the database"
	case defaultPython, defaultClient:
		value := ""
		switch v := attrs["default_value"].(type) {
		case string:
			value = shown(v)
		case bool, json.Number, float64:
			value = shown(fmt.Sprint(v))
		}
		if value == "" {
			return "set by the program"
		}
		return value + " (set by the program)"
	}
	return "not known"
}

// referenceText names the tables and columns a column refers to.
func referenceText(col contract.Node, targets map[string]string, links []schemaForeignKey) string {
	var out []string
	for _, l := range links {
		if _, _, name, err := contract.ParseIdentity(l.TargetColumn); err == nil {
			column := name[strings.LastIndex(name, ".")+1:]
			if n := targets[l.TargetColumn]; n != "" {
				column = n
			}
			table := ""
			if l.TargetTable != nil {
				table = targets[*l.TargetTable] + "."
			}
			out = append(out, table+column)
		}
	}
	for _, r := range columnReferences(col) {
		if r.Linked {
			continue
		}
		m, _ := r.Entry.(map[string]any)
		table, column := asString(m, "table"), asString(m, "column")
		switch {
		case table == "":
			out = append(out, "a table that is not known")
		case r.External:
			out = append(out, strings.TrimSuffix(table+"."+column, ".")+" (outside this project)")
		default:
			out = append(out, strings.TrimSuffix(table+"."+column, ".")+" (not found)")
		}
	}
	return strings.Join(out, "; ")
}

func (b *bookBuilder) tables() error {
	keep := b.keep("tables")
	if keep == nil {
		return badRequest("rows must name the sheet tables")
	}
	sets, err := view[schemaSetsResponse](b, computeSchemaSets, url.Values{})
	if err != nil {
		return err
	}
	rests := func(ids []string) string {
		var list []string
		for _, id := range ids {
			list = append(list, assumptionText(id))
		}
		return b.assumed.of(list)
	}
	type shownTable struct {
		schemaSetTable
		set *schemaSet
	}
	var shown []shownTable
	names := map[string]string{}
	for i := range sets.Sets {
		set := &sets.Sets[i]
		listed := false
		for _, t := range set.Tables {
			names[t.Node.Identity] = t.Node.Name
			for _, c := range t.Columns {
				names[c.Node.Identity] = c.Node.Name
			}
			if b.req.Rows == nil && !b.req.Tests && t.Node.Attributes["scope"] == "test" || !keep(t.Node.Identity) {
				continue
			}
			listed = true
			shown = append(shown, shownTable{t, set})
		}
		if !listed && b.req.Rows != nil {
			continue
		}
		where := "Migrations"
		if set.Set != nil {
			where = setPlace(*set.Set)
		}
		for _, r := range set.TableListReasons {
			text := tableListTexts[r]
			if kind := modelFiles[derefString(set.Tool)]; r == reasonPythonScanGap && kind != "" {
				text = "Some paths were not read. " + kind + " files there may define tables."
			}
			if text == "" {
				text = tableListOther
			}
			b.notRead = append(b.notRead, aboutRow{"What was not read", where, text, nil})
		}
		if set.Objects == nil || *set.Objects != objectsModeled {
			b.notRead = append(b.notRead, aboutRow{"What was not read", where, "Graphvein found migrations here and could not read their tables, for example because they are not written for Postgres.", nil})
		}
	}
	ids := make([]string, len(shown))
	for i, t := range shown {
		ids[i] = t.Node.Identity
	}
	uses, reads, writes, err := b.tableUses(ids, names, rests)
	if err != nil {
		return err
	}
	tables := export.Sheet{Key: "tables", Title: "Tables", Columns: []export.Column{
		{Key: "table", Title: "Table", Exact: true},
		{Key: "schema", Title: "Schema", Exact: true, Optional: true},
		{Key: "defined_with", Title: "Defined with"},
		{Key: "file", Title: "File", Exact: true},
		{Key: "line", Title: "Line", Number: true},
		{Key: "columns", Title: "Columns", Number: true},
		{Key: "primary_key", Title: "Primary key", Exact: true},
		{Key: "read_by", Title: "Functions seen reading it", Number: true},
		{Key: "written_by", Title: "Functions seen writing to it", Number: true},
		{Key: "columns_read", Title: "Columns are"},
		{Key: "assumptions", Title: "Rests on assumption"},
	}}
	columns := export.Sheet{Key: "columns", Title: "Columns", Columns: []export.Column{
		{Key: "table", Title: "Table", Exact: true},
		{Key: "column", Title: "Column", Exact: true},
		{Key: "type", Title: "Type"},
		{Key: "may_be_empty", Title: "May be empty (NULL)"},
		{Key: "default", Title: "Default"},
		{Key: "primary_key", Title: "Primary key"},
		{Key: "unique", Title: "Unique"},
		{Key: "refers_to", Title: "Refers to", Exact: true},
		{Key: "file", Title: "File", Exact: true},
		{Key: "line", Title: "Line", Number: true},
	}}
	var unreadUse []string
	for _, t := range shown {
		n := t.Node
		with := "migrations"
		if t.set.Tool != nil {
			with = models.ToolName(*t.set.Tool)
			if !modelRecord(n) {
				with += " migrations"
			}
		}
		count := any(len(t.Columns))
		if len(t.Columns) == 0 && t.Completeness != completenessComplete && t.Completeness != completenessInSource {
			count = nil
		}
		key, ok := stringArray(n.Attributes["primary_key"])
		primary := strings.Join(key, ", ")
		switch whole := t.Completeness == completenessComplete || t.Completeness == completenessInSource; {
		case !ok || len(key) == 0 && !whole:
			primary = "not known"
		case len(key) == 0:
			primary = "none"
		}
		readBy, writtenBy := any(reads[n.Identity]), any(writes[n.Identity])
		if !tableaccess.Covered(&n) && reads[n.Identity]+writes[n.Identity] == 0 {
			readBy, writtenBy = nil, nil
			if name := models.ToolName(tableTool(n)); !slices.Contains(unreadUse, name) {
				unreadUse = append(unreadUse, name)
			}
		}
		tables.Rows = append(tables.Rows, []any{n.Name, asString(n.Attributes, "schema"), with, n.File, spanLine(n), count, primary, readBy, writtenBy, tableStates[t.Completeness], rests(t.RestsOn)})
		links := map[string][]schemaForeignKey{}
		for _, f := range t.set.ForeignKeys {
			if f.SourceTable == n.Identity {
				links[f.SourceColumn] = append(links[f.SourceColumn], f)
			}
		}
		for _, c := range t.Columns {
			a := c.Node.Attributes
			def := defaultText(c.Node.Name, c.DefaultState, a)
			if by := dialectsWith(a, "server_default"); by != nil && c.DefaultState == defaultUnknown {
				def = perDialect(by, func(entry map[string]any) string {
					entry = withDefault(entry, a)
					return defaultText(c.Node.Name, modelDefaultState(entry, t.Completeness), entry)
				})
			}
			columns.Rows = append(columns.Rows, []any{n.Name, c.Node.Name, typeText(a), yesNo(a, "nullable"), def, columnKey(key, ok, c.Node, a), yesNo(a, "unique"), referenceText(c.Node, names, links[c.Node.Identity]), c.Node.File, spanLine(c.Node)})
		}
	}
	for _, u := range sets.UnreadTools {
		where := models.ToolName(u.Tool) + " migrations"
		if u.Path != nil && *u.Path != "" {
			where = *u.Path
		}
		text := models.ToolName(u.Tool) + " migrations that Graphvein does not read. The tables come from the other sources listed here."
		if len(shown) == 0 {
			text = models.ToolName(u.Tool) + " migrations that Graphvein does not read. Their tables are missing here."
		}
		b.notRead = append(b.notRead, aboutRow{"What was not read", where, text, nil})
	}
	for _, tool := range unreadUse {
		b.notRead = append([]aboutRow{{"What was not read", "Used by", "Graphvein does not read which functions use tables that are defined with " + tool + ". Their numbers are left empty.", nil}}, b.notRead...)
	}
	b.missing("Sets of migrations", len(sets.FailedSets)+len(sets.SetsWithoutRecords)+len(sets.UnreadableManifests), "1 set of migrations could not be read.", "%d sets of migrations could not be read.", "Their tables are missing here.")
	b.add(tables, "The database tables that the project's code defines. The database itself was not read, so it can differ.")
	b.add(columns, "The columns of these tables, one row each.")
	b.add(uses, "The functions that read or write these tables, one row per function and table. Triggers, views and other programs can use a table too.")
	for _, v := range []struct{ state, text string }{
		{completenessComplete, "Every column that the code defines is listed."},
		{completenessInSource, "Some later statements could not be read. They may change the table."},
		{completenessPartial, "Graphvein could not read everything that defines the table. Columns can be missing."},
		{completenessUnknown, "Whether columns are missing is not known."},
	} {
		b.value(b.uses("tables", "columns_read", tableStates[v.state]), "Columns are: "+tableStates[v.state], v.text)
	}
	b.foundValues("used_by")
	b.noProof = "A table without a function that reads or writes it is not proven to be unused. Graphvein may not have recognised the code, or another program uses it."
	return b.unread(b.scope(), unreadFileCauses)
}

// columnKey says whether a column is part of the primary key: by the column's
// own fact, else by the table's list.
func columnKey(key []string, known bool, c contract.Node, attrs map[string]any) string {
	if _, ok := attrs["primary_key"].(bool); !ok && known && len(key) > 0 {
		return export.Text(slices.Contains(key, c.Name))
	}
	return yesNo(attrs, "primary_key")
}

// withDefault adds the default the program sets to what one database has.
func withDefault(entry, attrs map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range entry {
		out[k] = v
	}
	for _, k := range []string{"default", "default_value"} {
		if v, ok := attrs[k]; ok {
			out[k] = v
		}
	}
	return out
}

func spanLine(n contract.Node) any {
	if n.Span == nil {
		return nil
	}
	return lineCell(n.Span.StartLine)
}

// setPlace is a set's folder or file; the key of a set of models starts with
// "models/" and the tool.
func setPlace(set string) string {
	if parts := strings.SplitN(set, "/", 3); len(parts) == 3 && parts[0] == "models" {
		if parts[2] == "." {
			return "the whole project"
		}
		return parts[2]
	}
	return set
}

// tableUses is the sheet of the functions that use the tables, with the number
// that read and write each.
func (b *bookBuilder) tableUses(ids []string, names map[string]string, rests func([]string) string) (export.Sheet, map[string]int, map[string]int, error) {
	s := export.Sheet{Key: "used_by", Title: "Used by", Columns: append([]export.Column{
		{Key: "table", Title: "Table", Exact: true},
		{Key: "use", Title: "Use"},
		{Key: "operations", Title: "Operations"},
		{Key: "function", Title: "Function", Exact: true},
		{Key: "file", Title: "File", Exact: true},
		{Key: "line", Title: "Line", Number: true},
		{Key: "more_lines", Title: "More lines", Optional: true},
	}, foundColumns...)}
	count := map[string]map[string]int{"reads_table": {}, "writes_table": {}}
	edges, err := b.rd.edgeKinds(ids, tableEdgeKinds, store.Incoming)
	if err != nil {
		return s, nil, nil, err
	}
	var sources []string
	for _, e := range edges {
		sources = append(sources, e.Source)
	}
	owners, err := b.rd.byIdentity(distinct(sources))
	if err != nil {
		return s, nil, nil, err
	}
	place := map[string]int{}
	for i, id := range ids {
		place[id] = i
	}
	sort.SliceStable(edges, func(i, j int) bool {
		x, y := edges[i], edges[j]
		if x.Target != y.Target {
			return place[x.Target] < place[y.Target]
		}
		if x.Kind != y.Kind {
			return x.Kind < y.Kind
		}
		return lessBySite(owners[x.Source], owners[y.Source])
	})
	for _, e := range edges {
		owner, ok := owners[e.Source]
		if !ok || !b.req.Tests && owner.Attributes["scope"] == "test" {
			continue
		}
		use := "reads"
		if e.Kind == "writes_table" {
			use = "writes"
		}
		var operations, assumes []string
		for _, entry := range objects(owner.Attributes["table_access"]) {
			if entry["kind"] != e.Kind || entry["target"] != e.Target {
				continue
			}
			operations, assumes = append(operations, stringList(entry["operations"])...), append(assumes, stringList(entry["assumes"])...)
			if entry["role"] == "builds" {
				use = "builds a query on"
			}
		}
		if use != "builds a query on" {
			count[e.Kind][e.Target]++
		}
		function := owner.QualifiedName
		if owner.Kind == "file" {
			function = ""
		}
		line, more := any(nil), []string{}
		for i, ev := range e.Evidence {
			if i == 0 {
				line = lineCell(ev.Span.StartLine)
			} else if at := fmt.Sprint(ev.Span.StartLine); !slices.Contains(more, at) && ev.Span.StartLine != e.Evidence[0].Span.StartLine {
				more = append(more, at)
			}
		}
		s.Rows = append(s.Rows, append([]any{names[e.Target], use, strings.Join(operations, ", "), function, owner.File, line, strings.Join(more, ", ")}, foundCells(e.Provenance, e.Confidence, rests(assumes))...))
	}
	unknown := 0
	for _, kind := range []string{"function", "method", "file"} {
		nodes, err := b.rd.nodes(kind)
		if err != nil {
			return s, nil, nil, err
		}
		for _, n := range nodes {
			if b.req.Tests || n.Attributes["scope"] != "test" {
				unknown += len(objects(n.Attributes["table_access_unknown"]))
			}
		}
	}
	b.missing("Use of tables", unknown, "1 place in the code uses the database, and Graphvein could not tell every table it uses.", "%d places in the code use the database, and Graphvein could not tell every table they use.", "They can read or write any of the tables listed here.")
	return s, count["reads_table"], count["writes_table"], nil
}
