package schema

import (
	"fmt"
	"path"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/cargotoml"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file reads the alembic_utils entity operations (row AL-U2 of
// docs/extract/schema-alembic.md; T101 unit ALC, ADR 0111 Revision 2).
// alembic_utils registers create_entity, replace_entity and drop_entity on
// Alembic's Operations (alembic_utils/reversible_op.py); each runs the SQL
// its entity class renders. The audit below was read at alembic_utils
// 0.8.8 (the release polar locks); a set is read under it only when the
// uv.lock governing the set pins alembic-utils 0.8.x from PyPI, otherwise
// the operations stay AL-U1.

// alembicUtilsEntity is one audited entity class: its module, its
// constructor parameters (required first) and what each operation does to
// the records the pass claims.
type alembicUtilsEntity struct {
	Class, Module string
	// Required and Optional are the constructor parameters by name, in
	// the constructor's order.
	Required, Optional []string
	// Create, Replace and Drop name the effect: "none" (no table, column,
	// key or index changes), "list" (the table list opens: an extension
	// may create tables), "relation" (a view's name: a held table of that
	// name is partial), "refuse" (not read: the set partial).
	Create, Replace, Drop string
}

// alembicUtilsAudit is the audit of alembic_utils 0.8.8: every public
// ReplaceableEntity subclass and the SQL its to_sql_statement_* methods
// render. drop_entity with cascade=True is refused for every class (a
// cascaded DROP FUNCTION or DROP EXTENSION drops column defaults, check
// constraints, expression indexes or columns that depend on it).
var alembicUtilsAudit = []alembicUtilsEntity{
	// CREATE EXTENSION "<sig>" WITH SCHEMA <s>; DROP EXTENSION "<sig>";
	// to_sql_statement_create_or_replace raises NotImplementedError.
	{Class: "PGExtension", Module: "alembic_utils.pg_extension", Required: []string{"schema", "signature"}, Create: "list", Replace: "refuse", Drop: "none"},
	// CREATE FUNCTION / CREATE OR REPLACE FUNCTION <s>."<name>"(...) <definition>;
	// DROP FUNCTION <s>."<name>"(<types>).
	{Class: "PGFunction", Module: "alembic_utils.pg_function", Required: []string{"schema", "signature", "definition"}, Create: "none", Replace: "none", Drop: "none"},
	// CREATE [CONSTRAINT] TRIGGER "<sig>" <event> ON <s>.<table> <action>;
	// replace: DROP TRIGGER IF EXISTS, then create; DROP TRIGGER "<sig>" ON <entity>.
	{Class: "PGTrigger", Module: "alembic_utils.pg_trigger", Required: []string{"schema", "signature", "definition", "on_entity"}, Optional: []string{"is_constraint"}, Create: "none", Replace: "none", Drop: "none"},
	// CREATE VIEW / CREATE OR REPLACE VIEW <s>."<name>" AS <definition>; DROP VIEW.
	{Class: "PGView", Module: "alembic_utils.pg_view", Required: []string{"schema", "signature", "definition"}, Create: "relation", Replace: "relation", Drop: "none"},
	// CREATE MATERIALIZED VIEW <s>."<name>" AS <definition> WITH [NO] DATA;
	// replace: DROP MATERIALIZED VIEW, then create; DROP MATERIALIZED VIEW.
	{Class: "PGMaterializedView", Module: "alembic_utils.pg_materialized_view", Required: []string{"schema", "signature", "definition"}, Optional: []string{"with_data"}, Create: "relation", Replace: "relation", Drop: "none"},
	// CREATE POLICY "<sig>" ON <entity> <definition>; replace: DROP POLICY
	// IF EXISTS, then create; DROP POLICY "<sig>" ON <entity>.
	{Class: "PGPolicy", Module: "alembic_utils.pg_policy", Required: []string{"schema", "signature", "definition", "on_entity"}, Create: "none", Replace: "none", Drop: "none"},
	// GRANT <privilege> (<columns>) ON <s>.<table> TO <role> [WITH GRANT
	// OPTION]; replace: REVOKE, then GRANT; drop: REVOKE.
	{Class: "PGGrantTable", Module: "alembic_utils.pg_grant_table", Required: []string{"schema", "table", "role", "grant"}, Optional: []string{"columns", "with_grant_option"}, Create: "none", Replace: "none", Drop: "none"},
}

// alembicUtilsOps are the operations alembic_utils registers.
var alembicUtilsOps = map[string]bool{"create_entity": true, "replace_entity": true, "drop_entity": true}

// alembicUtilsBools are the parameters that take a bool; columns takes a
// list of str, every other parameter a str.
var alembicUtilsBools = map[string]bool{"is_constraint": true, "with_data": true, "with_grant_option": true}

// alembicEntity is an entity constructor the pass read: its class and
// literal arguments.
type alembicEntity struct {
	class *alembicUtilsEntity
	args  map[string]facts.PythonModelExpr
}

// alembicUtilsPin reads the alembic-utils version of the uv.lock that
// governs a set: the nearest uv.lock in the ini's directory or above. ok is
// true when that lock pins exactly one alembic-utils version from PyPI.
func alembicUtilsPin(sources map[string][]byte, ini string) (version, lock string, ok bool) {
	for dir := path.Dir(ini); ; dir = path.Dir(dir) {
		p := path.Join(dir, "uv.lock")
		if src, found := sources[p]; found {
			doc, err := cargotoml.Parse(string(src))
			if err != nil {
				return "", p, false
			}
			list, _ := doc["package"].([]any)
			var versions []string
			for _, v := range list {
				t, ok := v.(cargotoml.Table)
				if !ok {
					continue
				}
				name, _ := t["name"].(string)
				if strings.NewReplacer("_", "-", ".", "-").Replace(strings.ToLower(name)) != "alembic-utils" {
					continue
				}
				src, _ := t["source"].(cargotoml.Table)
				if reg, _ := src["registry"].(string); reg != "https://pypi.org/simple" {
					return "", p, false
				}
				ver, _ := t["version"].(string)
				versions = append(versions, ver)
			}
			if len(versions) != 1 {
				return "", p, false
			}
			return versions[0], p, true
		}
		if dir == "." || dir == "/" || dir == "" {
			return "", "", false
		}
	}
}

// alembicUtilsRead reports whether the set's lock pins an audited
// alembic_utils release line (0.8.x).
func (r *alembicRun) alembicUtilsRead() bool {
	if r.utilsPin == nil {
		v, _, ok := alembicUtilsPin(r.ms.sourceLookup, r.set.ini)
		read := ok && strings.HasPrefix(v, "0.8.")
		r.utilsPin = &read
	}
	return *r.utilsPin
}

// entityConstructor reads an audited entity constructor call with literal
// arguments; nil for anything else.
func (r *alembicRun) entityConstructor(c facts.PythonModelExpr) *alembicEntity {
	if c.Kind != "call" || splat(c) {
		return nil
	}
	full := r.resolve(c.Name)
	var class *alembicUtilsEntity
	for i := range alembicUtilsAudit {
		if full == alembicUtilsAudit[i].Module+"."+alembicUtilsAudit[i].Class {
			class = &alembicUtilsAudit[i]
		}
	}
	if class == nil {
		return nil
	}
	// The constructor takes the required parameters, then the optional
	// ones, in this order (the signatures at 0.8.8).
	params := append(append([]string{}, class.Required...), class.Optional...)
	e := &alembicEntity{class: class, args: map[string]facts.PythonModelExpr{}}
	if len(c.Args) > len(params) {
		return nil
	}
	for i, a := range c.Args {
		e.args[params[i]] = a
	}
	for _, k := range c.Keywords {
		known := false
		for _, p := range params {
			known = known || p == k.Name
		}
		if _, dup := e.args[k.Name]; !known || dup {
			return nil
		}
		e.args[k.Name] = k.Value
	}
	for _, p := range class.Required {
		if _, ok := e.args[p]; !ok {
			return nil
		}
	}
	for name, v := range e.args {
		switch {
		case alembicUtilsBools[name]:
			if _, ok := litBool(v); !ok {
				return nil
			}
		case name == "columns":
			if _, ok := litStrs(v); !ok {
				return nil
			}
		default:
			if _, ok := litStr(v); !ok {
				return nil
			}
		}
	}
	return e
}

// str is a literal str argument of an entity the constructor read.
func (e *alembicEntity) str(name string) string {
	s, _ := litStr(e.args[name])
	return s
}

// statementSQL renders the entity's create statement as alembic_utils
// 0.8.8 does, closely enough for the lexer to count its statements: the
// definition text is written into the SQL verbatim, so a definition that
// holds a second statement would run it too.
func (e *alembicEntity) statementSQL() string {
	switch e.class.Class {
	case "PGExtension":
		return fmt.Sprintf("CREATE EXTENSION %q WITH SCHEMA %s", e.str("signature"), e.str("schema"))
	case "PGFunction":
		return "CREATE FUNCTION " + e.str("schema") + "." + e.str("signature") + " " + e.str("definition")
	case "PGTrigger":
		return "CREATE TRIGGER " + e.str("signature") + " " + e.str("definition")
	case "PGView":
		return "CREATE VIEW " + e.str("schema") + "." + e.str("signature") + " AS " + e.str("definition")
	case "PGMaterializedView":
		return "CREATE MATERIALIZED VIEW " + e.str("schema") + "." + e.str("signature") + " AS " + e.str("definition")
	case "PGPolicy":
		return "CREATE POLICY " + e.str("signature") + " ON " + e.str("on_entity") + " " + e.str("definition")
	case "PGGrantTable":
		cols, _ := litStrs(e.args["columns"])
		return "GRANT " + e.str("grant") + " (" + strings.Join(cols, ", ") + ") ON " + e.str("schema") + "." + e.str("table") + " TO " + e.str("role")
	}
	return ""
}

// oneStatement reports SQL the lexer reads as a single statement (a
// trailing semicolon allowed).
func oneStatement(sql string) bool {
	statements, failure := lexStatements([]byte(sql))
	return failure == nil && len(statements) == 1
}

// entityOp applies AL-U2 to op.create_entity, op.replace_entity or
// op.drop_entity: the entity is an audited constructor written inline or
// bound to a local of the upgrade() body.
func (r *alembicRun) entityOp(method string, c facts.PythonModelExpr) {
	a, ok := arg(c, 0, "target")
	var e *alembicEntity
	switch {
	case !ok:
	case a.Kind == "name" && r.local[a.Name].kind == "entity":
		e = r.local[a.Name].entity
	case a.Kind == "call":
		e = r.entityConstructor(a)
	}
	if e == nil {
		r.setPartial("op." + method + " of an entity the pass does not read (not an audited alembic_utils constructor with literal arguments)")
		return
	}
	for _, k := range c.Keywords {
		switch {
		case k.Name == "target":
		case k.Name == "cascade" && method == "drop_entity":
			if v, lit := litBool(k.Value); !lit || v {
				r.setPartial("op.drop_entity with cascade may drop columns, defaults, constraints or indexes that depend on " + e.class.Class + " " + e.str("signature"))
				return
			}
		default:
			r.setPartial("op." + method + " keyword " + k.Name + " is not read")
			return
		}
	}
	if len(c.Args) > 1 {
		r.setPartial("op." + method + " with more arguments than the entity")
		return
	}
	if !oneStatement(e.statementSQL()) {
		r.setPartial("op." + method + " of a " + e.class.Class + " whose text the lexer does not read as one statement")
		return
	}
	effect := e.class.Create
	switch method {
	case "replace_entity":
		effect = e.class.Replace
	case "drop_entity":
		effect = e.class.Drop
	}
	if method != "drop_entity" {
		switch e.class.Class {
		case "PGFunction", "PGTrigger":
			// The rendered statement is read as literal SQL's routine and
			// trigger definitions are (AL-O11).
			sql := []byte(e.statementSQL())
			if sts, failure := lexStatements(sql); failure == nil && len(sts) == 1 {
				if e.class.Class == "PGFunction" {
					r.definesRoutine(sts[0].tokens, sql)
				} else {
					r.definesTrigger(sts[0].tokens)
				}
			} else {
				r.definesCode = true
			}
		case "PGMaterializedView":
			if r.definesCode {
				// WITH DATA runs the view's query now (AL-O11).
				r.setPartial("op." + method + " of a PGMaterializedView runs its query, which may call a function or trigger the set defined")
				return
			}
		}
	}
	switch effect {
	case "none":
	case "list":
		r.listOpen = append(r.listOpen, r.m.file+": "+e.class.Class+" "+e.str("signature")+" (op."+method+") may create tables the pass does not list")
	case "relation":
		name := e.str("signature")
		if t := r.table(name, nil); t != nil {
			r.partial(t, "a "+e.class.Class+" of the same name was created (op."+method+"), which fails while this table exists")
			r.alter(t)
		}
		r.views[name] = true
	default:
		r.setPartial("op." + method + " of a " + e.class.Class + " is not read (alembic_utils 0.8.8 does not implement it)")
	}
}
