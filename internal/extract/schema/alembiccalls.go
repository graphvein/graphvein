package schema

import (
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file decides which SQL functions a data statement may call without
// changing the schema (row AL-O11, assumption AL-V2). In a database made by
// the set's revisions a function is one the set defined (its body is read),
// one of the server's own, or one an extension or another tool installed.
// The last kind may run DDL (TimescaleDB's create_hypertable, PostGIS's
// AddGeometryColumn, pg_partman's create_parent), so only the audited
// functions of pg_catalog are taken to change nothing.

// alembicCodeFunctions are the pg_catalog functions left out of the audited
// list: they run SQL text, a cursor or a plug-in they are given, read
// tables through views and policies that may call any function, change a
// setting, or belong to pg_upgrade. Trigger functions are left out by their
// return type. (TestAlembicCodeFunctions keeps this list and the contract
// page 1:1.)
var alembicCodeFunctions = []string{
	"cursor_to_xml", "cursor_to_xmlschema", "database_to_xml", "database_to_xml_and_xmlschema", "database_to_xmlschema",
	"query_to_xml", "query_to_xml_and_xmlschema", "query_to_xmlschema", "schema_to_xml", "schema_to_xml_and_xmlschema", "schema_to_xmlschema",
	"table_to_xml", "table_to_xml_and_xmlschema", "table_to_xmlschema",
	"ts_rewrite", "ts_stat", "set_config", "pg_import_system_collations",
	"brin_summarize_new_values", "brin_summarize_range", "gin_clean_pending_list",
	"pg_logical_slot_get_binary_changes", "pg_logical_slot_get_changes", "pg_logical_slot_peek_binary_changes", "pg_logical_slot_peek_changes",
}

// alembicExtensionFunctions are the functions of extensions that come with
// PostgreSQL and compute values only: compiled functions that run no SQL.
// They count once the set itself created the extension with literal SQL.
// (TestAlembicCodeFunctions keeps them and the contract page 1:1.)
var alembicExtensionFunctions = map[string][]string{
	"uuid-ossp": strings.Fields("uuid_generate_v1 uuid_generate_v1mc uuid_generate_v3 uuid_generate_v4 uuid_generate_v5 uuid_nil uuid_ns_dns uuid_ns_oid uuid_ns_url uuid_ns_x500"),
	"pgcrypto":  strings.Fields("armor crypt dearmor decrypt decrypt_iv digest encrypt encrypt_iv gen_random_bytes gen_salt hmac pgp_armor_headers pgp_key_id pgp_pub_decrypt pgp_pub_decrypt_bytea pgp_pub_encrypt pgp_pub_encrypt_bytea pgp_sym_decrypt pgp_sym_decrypt_bytea pgp_sym_encrypt pgp_sym_encrypt_bytea"),
}

// createdExtension names the extension a CREATE EXTENSION statement
// creates, or "".
func createdExtension(toks []token) string {
	i := 2
	if i+2 < len(toks) && toks[i].kind == tokIdent && toks[i].value == "if" {
		i += 3
	}
	if i < len(toks) && (toks[i].kind == tokIdent || toks[i].kind == tokQuoted) {
		return toks[i].value
	}
	return ""
}

// sqlSyntaxNames are the words Postgres' grammar writes before a "(" that
// are not calls of a function by that name: the expressions of gram.y's
// func_expr_common_subexpr, reserved words, and clause keywords.
var sqlSyntaxNames = wordSet(`all and any array as between by case cast coalesce collation conflict cube distinct do else except exists
	extract filter from greatest group grouping having ilike in intersect into is join key lateral least like limit materialized normalize not
	nullif offset on only or over overlay partition position returning rollup row select set sets similar some substring table then treat trim
	union update using values when where with within xmlconcat xmlelement xmlexists xmlforest xmlparse xmlpi xmlroot xmlserialize xmltable
	json_array json_arrayagg json_exists json_object json_objectagg json_query json_scalar json_serialize json_table json_value json
	current_time current_timestamp localtime localtimestamp interval time timestamp`)

func wordSet(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(s) {
		out[w] = true
	}
	return out
}

// auditedFunction reports a function that changes no schema: one the set
// defined with a body proven to run no DDL, one of an audited extension the
// set created (and no routine of the set by that name), or one of
// pg_catalog that is not in alembicCodeFunctions. schema is the written qualifier ("" none).
func (r *alembicRun) auditedFunction(schema, name string) bool {
	if schema != "pg_catalog" && r.functions[strings.ToLower(name)] {
		return true
	}
	if schema != "" && schema != "pg_catalog" {
		return false
	}
	if _, own := r.functions[strings.ToLower(name)]; schema == "" && !own {
		for _, e := range r.extensions {
			if slices.Contains(alembicExtensionFunctions[e], name) {
				return true
			}
		}
	}
	procs, ok := pgProcs[name]
	if !ok || slices.Contains(alembicCodeFunctions, name) || strings.HasPrefix(name, "binary_upgrade_") {
		return false
	}
	return !slices.ContainsFunc(procs, func(p pgProc) bool { return p.ret == "trigger" || p.ret == "event_trigger" })
}

// unauditedCall is a call of a function outside the audited list, with the
// string literals its arguments write.
type unauditedCall struct {
	name     string
	literals []string
}

// unauditedCalls lists the calls of a statement's tokens: a name before a
// "(" that is not grammar, a column list (after INTO), an alias list or a
// type (after AS or ::).
func (r *alembicRun) unauditedCalls(toks []token) []unauditedCall {
	var out []unauditedCall
	for i := 0; i+1 < len(toks); i++ {
		t := toks[i]
		if t.kind != tokIdent && t.kind != tokQuoted || toks[i+1].kind != tokPunct || toks[i+1].value != "(" {
			continue
		}
		start, schema := i, ""
		for start >= 2 && toks[start-1].kind == tokPunct && toks[start-1].value == "." {
			start -= 2
			schema = toks[start].value + "." + schema
		}
		schema = strings.TrimSuffix(schema, ".")
		if schema == "" && t.kind == tokIdent && sqlSyntaxNames[t.value] {
			continue
		}
		if start > 0 {
			before := toks[start-1]
			if before.kind == tokIdent && (before.value == "into" || before.value == "as" || before.value == "with" || before.value == "recursive") || before.kind == tokOp && before.value == "::" {
				continue
			}
		}
		if r.auditedFunction(schema, t.value) {
			continue
		}
		call := unauditedCall{name: t.value}
		if schema != "" {
			call.name = schema + "." + t.value
		}
		for depth, j := 0, i+1; j < len(toks); j++ {
			if toks[j].kind == tokPunct && toks[j].value == "(" {
				depth++
			}
			if toks[j].kind == tokPunct && toks[j].value == ")" {
				if depth--; depth == 0 {
					break
				}
			}
			if toks[j].kind == tokString {
				call.literals = append(call.literals, toks[j].value)
			}
		}
		out = append(out, call)
	}
	return out
}

// selectInto reports SELECT ... INTO, which creates a table.
func selectInto(toks []token) bool {
	for i, t := range toks {
		if t.kind == tokIdent && t.value == "into" && (i == 0 || toks[i-1].kind != tokIdent || toks[i-1].value != "insert" && toks[i-1].value != "merge") {
			return true
		}
	}
	return false
}

// constructCalls lists the unaudited functions a SQLAlchemy expression
// calls: func.<name>(...) and SQL text (text, literal_column). A name it
// reads is followed to the module's binding.
func (r *alembicRun) constructCalls(e facts.PythonModelExpr) []unauditedCall {
	var out []unauditedCall
	var walk func(e facts.PythonModelExpr, depth int)
	walk = func(e facts.PythonModelExpr, depth int) {
		if depth > 12 {
			return
		}
		switch e.Kind {
		case "name":
			if b, ok := r.names[e.Name]; ok && b.Import == nil && !r.bindsLocal(e.Name) {
				out = append(out, r.moduleCalls(b.Value, 0)...)
			}
			return
		case "other":
			if m := funcAccess.FindStringSubmatch(e.Text); m != nil && !r.auditedFunction("", m[1]) {
				out = append(out, unauditedCall{name: m[1]})
			}
		case "call":
			full := r.resolve(e.Name)
			if _, fn, ok := strings.Cut(full, ".func."); ok && strings.HasPrefix(full, "sqlalchemy.") {
				schema := ""
				if i := strings.LastIndex(fn, "."); i >= 0 {
					schema, fn = fn[:i], fn[i+1:]
				}
				if !r.auditedFunction(schema, fn) && !sqlaGenericFunctions[fn] {
					call := unauditedCall{name: fn}
					for _, a := range e.Args {
						if s, lit := litStr(r.substitute(a)); lit {
							call.literals = append(call.literals, s)
						}
					}
					out = append(out, call)
				}
			}
			if (sqlaName(full, "text") || sqlaName(full, "literal_column")) && len(e.Args) > 0 {
				text, lit := litStr(r.substitute(e.Args[0]))
				statements, failure := lexStatements([]byte(text))
				if !lit || failure != nil {
					out = append(out, unauditedCall{name: "SQL text that is not a literal"})
				}
				for _, st := range statements {
					out = append(out, r.unauditedCalls(st.tokens)...)
				}
			}
		}
		if e.Object != nil {
			walk(*e.Object, depth+1)
		}
		for _, a := range e.Keys {
			walk(a, depth+1)
		}
		for _, a := range e.Args {
			walk(a, depth+1)
		}
		for _, k := range e.Keywords {
			walk(k.Value, depth+1)
		}
	}
	walk(e, 0)
	return out
}

// moduleCalls is constructCalls for the value a module name is bound to.
func (r *alembicRun) moduleCalls(v facts.RouteExpr, depth int) []unauditedCall {
	if depth > 8 {
		return nil
	}
	var out []unauditedCall
	if m := funcAccess.FindStringSubmatch(v.Name + " " + v.Text); m != nil && !r.auditedFunction("", m[1]) && !sqlaGenericFunctions[m[1]] {
		out = append(out, unauditedCall{name: m[1]})
	}
	if v.Object != nil {
		out = append(out, r.moduleCalls(*v.Object, depth+1)...)
	}
	for _, a := range v.Args {
		out = append(out, r.moduleCalls(a, depth+1)...)
	}
	if v.RouteExprExtra != nil {
		for _, a := range v.RouteExprExtra.Parts {
			out = append(out, r.moduleCalls(a, depth+1)...)
		}
		for _, k := range v.RouteExprExtra.Keywords {
			out = append(out, r.moduleCalls(k.Value, depth+1)...)
		}
	}
	return out
}

var funcAccess = regexp.MustCompile(`\bfunc\.([A-Za-z_][A-Za-z0-9_.]*)`)

// sqlaGenericFunctions are the names of sqlalchemy.func SQLAlchemy renders
// as grammar or as a server function of another name (sqlalchemy/sql/
// functions.py at 2.0).
var sqlaGenericFunctions = map[string]bool{"coalesce": true, "current_date": true, "current_time": true, "current_timestamp": true, "current_user": true, "session_user": true, "user": true, "localtime": true, "localtimestamp": true, "char_length": true, "aggregate_strings": true, "greatest": true, "least": true, "nullif": true, "sysdate": true, "cube": true, "rollup": true, "grouping_sets": true}

// literalTables are the held tables a call's string literals name; nil
// when they name none.
func (r *alembicRun) literalTables(call unauditedCall) []*table {
	var out []*table
	for _, s := range call.literals {
		name := s
		if i := strings.LastIndex(s, "."); i >= 0 {
			name = s[i+1:]
		}
		name = strings.Trim(name, `"`)
		for _, t := range r.tables {
			if t.q.name == name && !slices.Contains(out, t) {
				out = append(out, t)
			}
		}
	}
	return out
}

// runCalls applies the unaudited calls of a data statement: the tables
// their literals name are partial, else the set.
func (r *alembicRun) runCalls(what string, calls []unauditedCall) {
	for _, call := range calls {
		why := what + " calls " + call.name + ", which the set does not define and which is not an audited function without DDL: it may change the schema"
		tables := r.literalTables(call)
		if tables == nil {
			r.setPartial(why)
			return
		}
		r.listOpen = append(r.listOpen, r.m.file+": "+why+" (a history or partition table, say)")
		for _, t := range tables {
			r.invalidate(t, &alembicInval{gone: true})
			r.partial(t, why)
			r.touch(t.q.name)
		}
	}
}

func (r *alembicRun) functionCalls(what string, c facts.PythonModelExpr) {
	r.runCalls(what, r.constructCalls(c))
}

// scopeCalls is runCalls for a statement whose execution is unknown.
func (r *alembicRun) scopeCalls(calls []unauditedCall, sc *alembicScope) {
	for _, call := range calls {
		tables := r.literalTables(call)
		if tables == nil {
			sc.any("a data statement calls " + call.name + ", which is not an audited function without DDL")
		}
		if tables != nil {
			sc.opens = append(sc.opens, "a data statement calls "+call.name+", which is not an audited function without DDL and may create a table")
		}
		for _, t := range tables {
			sc.add(t.q.name, scopeAny)
			sc.lose(t.q.name).gone = true
		}
	}
}

// argumentCalls accounts for the calls among an operation's arguments: one
// the pass does not read may rebind a module name, so the operation's own
// names are read after it (AL-K4); an operation inside a function of the
// module changes what it names (AL-C7).
func (r *alembicRun) argumentCalls(c facts.PythonModelExpr, batch string) {
	sc := r.walkScope(batch, true, func(w *scopeWalker) {
		for _, a := range c.Args {
			w.expr(a)
		}
		for _, k := range c.Keywords {
			w.expr(k.Value)
		}
	})
	if sc.rebinds {
		r.openGlobals()
		sc.all, sc.rebinds = false, false
	}
	if !sc.empty() {
		r.counts[r.rev].unread++
		r.applyScope(sc, "an argument the operation evaluates")
	}
}

// harmlessCall reports a call of the standard library or of SQLAlchemy: it
// does not rebind a name of the revision's module.
func (r *alembicRun) harmlessCall(name string) bool {
	full := r.resolve(name)
	if full == "" {
		return false
	}
	first, _, dotted := strings.Cut(full, ".")
	switch first {
	case "sqlalchemy", "sqlmodel":
		return !strings.HasPrefix(full, "sqlalchemy.event.")
	case "os", "pathlib", "datetime", "re", "json", "uuid", "logging", "decimal", "enum", "typing", "collections", "textwrap", "hashlib", "time", "math", "random", "secrets", "string", "itertools", "warnings", "base64", "dataclasses":
		return dotted
	}
	return false
}
