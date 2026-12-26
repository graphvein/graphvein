package schema

import (
	"path"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/models/sqlalchemy"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file decides which written constraint and index names are the
// database's ("Constraint names" in docs/extract/schema-alembic.md).
// Alembic builds every operation's constraint on a MetaData with the
// naming_convention of the target_metadata env.py passes to
// context.configure (alembic/operations/schemaobj.py, metadata(), at
// 1.18.5, 1.19.2 and 1.20.1), and SQLAlchemy replaces a written name by the
// convention's text when the template of its kind names constraint_name
// (sqlalchemy/sql/naming.py, _constraint_name_for_table, at 2.0), unless
// the name is op.f(...).

// alembicConventions are the naming conventions env.py's target_metadata
// may carry; known is false when they could not be read.
type alembicConventions struct {
	known     bool
	templates []map[string]string
}

// keeps reports that no convention rewrites a written name of the kind
// (ix, uq, ck, fk or pk).
func (c alembicConventions) keeps(kind string) bool {
	return c.known && !slices.ContainsFunc(c.templates, func(t map[string]string) bool { return strings.Contains(t[kind], "constraint_name") })
}

// readConventions reads the target_metadata of every context.configure call
// of env.py.
func (r *alembicRun) readConventions() {
	env := path.Join(r.set.dir, "env.py")
	p := r.python[env]
	if p == nil || p.Alembic == nil || !p.AlembicValid() || len(p.Alembic.Configures) == 0 || len(p.Alembic.ConfigureRefs) > 0 {
		// Also a use of configure the payload does not hold as a call: it
		// may pass another target_metadata.
		return
	}
	var reader *sqlalchemy.ConventionReader
	var templates []map[string]string
	for _, c := range p.Alembic.Configures {
		v, ok := configuredMetadata(p.Alembic, c)
		switch {
		case !ok:
			return
		case litNone(v), v.Kind == "list", v.Kind == "tuple":
			// None or a sequence of metadata: it has no naming_convention,
			// so Alembic uses none.
			continue
		case v.Kind != "name" || r.modules == nil:
			return
		}
		if reader == nil {
			files := make(map[string]facts.Facts, len(r.python))
			for file, p := range r.python {
				files[file] = facts.Facts{Python: p}
			}
			reader = sqlalchemy.NewConventionReader(sqlalchemy.Input{Python: files, Resolver: r.modules, Sources: r.ms.sourceLookup, Tests: r.ms.tests})
		}
		list, ok := reader.Templates(env, v.Name)
		if !ok {
			return
		}
		templates = append(templates, list...)
	}
	r.conventions = alembicConventions{known: true, templates: templates}
}

// configuredMetadata is the target_metadata a context.configure call
// passes: its keyword, a literal None when it has none, or the value of the
// one dict literal a `**<name>` argument unpacks. ok is false for a form
// that is not read, or a name the enclosing function binds.
func configuredMetadata(a *facts.PythonAlembic, c facts.PythonAlembicCall) (facts.PythonModelExpr, bool) {
	none := facts.PythonModelExpr{Kind: "literal", LitKind: "none", Literal: "None"}
	if len(c.Call.Args) > 1 {
		return none, false
	}
	var fn *facts.PythonAlembicHelper
	for i := range a.Functions {
		if f := &a.Functions[i]; f.Line <= c.Line && c.Line <= f.EndLine {
			fn = f
		}
	}
	bound := map[string]bool{}
	if fn != nil {
		if nestedDef(fn.Body, c.Line) {
			return none, false
		}
		for _, p := range helperParamNames(*fn) {
			bound[paramName(p)] = true
		}
		assignedNames(fn.Body, bound)
	}
	value, written := none, false
	for _, k := range c.Call.Keywords {
		switch {
		case k.Name == "target_metadata":
			value, written = k.Value, true
		case k.Name != "":
		case k.Value.Kind == "name" && fn != nil && bound[k.Value.Name]:
			d, ok := unpackedDict(fn, k.Value.Name, c.Line)
			if !ok {
				return none, false
			}
			for i, key := range d.Keys {
				if s, _ := litStr(key); s == "target_metadata" {
					value, written = d.Args[i], true
				}
			}
		default:
			return none, false
		}
	}
	if written && value.Kind == "name" {
		if first, _, _ := strings.Cut(value.Name, "."); bound[first] {
			return none, false
		}
	}
	return value, true
}

// nestedDef reports a def or class nested in a body that holds the line.
func nestedDef(list []facts.PythonAlembicStmt, line int) bool {
	for _, st := range list {
		if st.Line > line || st.EndLine < line {
			continue
		}
		if st.Kind == "other" || nestedDef(st.Body, line) || nestedDef(st.Else, line) {
			return true
		}
	}
	return false
}

// unpackedDict reads the dict a function's local holds when the call at
// line unpacks it: one assignment of a dict literal with str keys, and no
// other use than writes of elements with a literal key other than
// target_metadata.
func unpackedDict(fn *facts.PythonAlembicHelper, name string, line int) (facts.PythonModelExpr, bool) {
	var dict *facts.PythonModelExpr
	ok := !slices.ContainsFunc(helperParamNames(*fn), func(p string) bool { return paramName(p) == name })
	uses := 0
	var walk func(list []facts.PythonAlembicStmt)
	var count func(e facts.PythonModelExpr)
	count = func(e facts.PythonModelExpr) {
		if e.Name == name || strings.HasPrefix(e.Name, name+".") {
			uses++
		}
		if e.Object != nil {
			count(*e.Object)
		}
		for _, list := range [][]facts.PythonModelExpr{e.Args, e.Keys} {
			for _, a := range list {
				count(a)
			}
		}
		for _, k := range e.Keywords {
			count(k.Value)
		}
	}
	walk = func(list []facts.PythonAlembicStmt) {
		for _, st := range list {
			switch {
			case st.Kind == "assign" && st.Target == name:
				if dict != nil || st.Value == nil || st.Value.Kind != "dict" || st.Line > line {
					ok = false
				}
				dict = st.Value
			case slices.Contains(st.Binds, name), st.Kind == "other" && len(st.Writes) == 0 && !importStmt(st) && st.Detail != "raise_statement":
				ok = false
			}
			for _, w := range st.Writes {
				key, sub := strings.CutPrefix(w, name+"[")
				m := plainString.FindStringSubmatch(strings.TrimSuffix(key, "]"))
				if (sub || strings.HasPrefix(w, name+".")) && (m == nil || m[2] == "target_metadata") {
					ok = false
				}
			}
			if st.Call != nil {
				count(*st.Call)
			} else if st.Value != nil {
				count(*st.Value)
			}
			walk(st.Body)
			walk(st.Else)
		}
	}
	walk(fn.Body)
	if !ok || dict == nil || uses != 1 {
		return facts.PythonModelExpr{}, false
	}
	for _, k := range dict.Keys {
		if _, lit := litStr(k); !lit {
			return facts.PythonModelExpr{}, false
		}
	}
	return *dict, true
}

// paramName is a parameter's name without its star and default marks.
func paramName(p string) string {
	return strings.TrimLeft(strings.TrimSuffix(p, "="), "*")
}

// claimName is the database's name of a written constraint or index name of
// a kind: the name itself when it is op.f's or no convention rewrites the
// kind, nil (unknown) otherwise.
func (r *alembicRun) claimName(kind, name string, verbatim bool) *string {
	if verbatim || r.conventions.keeps(kind) {
		return &name
	}
	return nil
}

// newKey makes a key record; a written name that is not claimed is kept
// aside, so a later drop that writes it the same way finds the key.
func (r *alembicRun) newKey(name *string, written string, cols []*column) *key {
	k := &key{name: name, cols: cols}
	if name == nil && written != "" {
		r.written[k] = written
	}
	return k
}

// checkName is the name a CHECK constraint is kept under (it is never
// shown): a name a convention may rewrite is kept apart from the database's.
func (r *alembicRun) checkName(name string, verbatim bool) string {
	if r.claimName("ck", name, verbatim) == nil {
		return "\x00" + name
	}
	return name
}

func (r *alembicRun) addCheck(t *table, name string, verbatim bool) {
	t.checks = append(t.checks, check{name: r.checkName(name, verbatim)})
}

// sameName reports that a drop which writes name drops the record that has
// the database name have, or was written as wrote when that is unknown:
// one env.py gives both operations the same convention, so two plain names
// that are equal name one constraint.
func (r *alembicRun) sameName(kind string, have *string, wrote, name string, verbatim bool) bool {
	if r.claimName(kind, name, verbatim) == nil {
		return have == nil && wrote == name
	}
	return have != nil && *have == name
}
