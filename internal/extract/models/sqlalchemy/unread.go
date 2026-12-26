package sqlalchemy

import (
	"strings"

	"github.com/graphvein/graphvein/internal/extract/models"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file holds rows SA-M9 (one-level helpers that return a column) and
// SA-M10 (a column with a part the rows do not read: claimed by name, the
// facts that part may set unknown).

// at is where an expression's names resolve.
type at struct {
	file  string
	scope int
}

// helperCall is SA-M9: a call of a module-level function whose one return,
// its last statement, is a Column or mapped_column call (or an SA-M7 alias
// of one). It returns the constructor's canonical name, the returned call
// with the literal arguments of the call written in place of the
// parameters, and where that call's own names resolve. A returned call that
// is no column constructor gives "".
func (l *linker) helperCall(file string, scope int, call *facts.PythonModelExpr) (string, *facts.PythonModelExpr, at) {
	b := l.resolveName(file, scope, call.Name).binding
	if b.File == "" || b.External || b.Scope != 0 || b.Syntax.Count != 1 || !b.Syntax.Stable || b.Syntax.Value.Kind != "function_definition" {
		return "", nil, at{}
	}
	p := l.in.Python[b.File].Python
	if p == nil || p.Models == nil {
		return "", nil, at{}
	}
	var h *facts.PythonModelHelper
	for i := range p.Models.Helpers {
		if p.Models.Helpers[i].Name == b.Name {
			h = &p.Models.Helpers[i]
		}
	}
	if h == nil {
		return "", nil, at{}
	}
	where := at{b.File, h.Scope}
	callee, returned, _ := l.columnCallee(where.file, where.scope, &h.Return)
	if returned == nil || !columnCallees[callee] {
		return "", nil, at{}
	}
	args := helperArguments(h, call, p.Scopes)
	out := substitute(*returned, args, 0)
	tag("SA-M9")
	return callee, &out, where
}

// unreadExpr stands for a value the rows do not read.
func unreadExpr(text string) facts.PythonModelExpr {
	return facts.PythonModelExpr{Kind: "other", Text: text}
}

// helperArguments binds a call's arguments to a helper's parameters. Only a
// literal is kept: any other argument's names belong to the caller's
// module. A parameter the body binds again is not read, nor is any when the
// call unpacks arguments.
func helperArguments(h *facts.PythonModelHelper, call *facts.PythonModelExpr, scopes []facts.PythonScope) map[string]facts.PythonModelExpr {
	out := map[string]facts.PythonModelExpr{}
	given := map[string]facts.PythonModelExpr{}
	read := true
	for _, k := range call.Keywords {
		read = read && k.Name != ""
		given[k.Name] = k.Value
	}
	for i, a := range call.Args {
		read = read && a.Kind != "other"
		if i < h.Positional {
			given[h.Parameters[i].Name] = a
		}
	}
	for _, p := range h.Parameters {
		v, ok := given[p.Name]
		if !ok && p.Default != nil {
			v, ok = *p.Default, true
		}
		if !read || !ok || v.Kind != "literal" || scopes[h.Scope].Bindings[p.Name].Count != 1 {
			v = unreadExpr("parameter " + p.Name)
		}
		out[p.Name] = v
	}
	return out
}

// substitute writes the arguments in place of the parameter names.
func substitute(e facts.PythonModelExpr, args map[string]facts.PythonModelExpr, depth int) facts.PythonModelExpr {
	if depth > 10 {
		return unreadExpr("")
	}
	if e.Kind == "name" {
		if v, ok := args[strings.SplitN(e.Name, ".", 2)[0]]; ok {
			if strings.Contains(e.Name, ".") {
				return unreadExpr(e.Name)
			}
			return v
		}
		return e
	}
	list := func(in []facts.PythonModelExpr) []facts.PythonModelExpr {
		var out []facts.PythonModelExpr
		for _, a := range in {
			out = append(out, substitute(a, args, depth+1))
		}
		return out
	}
	e.Args, e.Keys = list(e.Args), list(e.Keys)
	var kws []facts.PythonModelKeyword
	for _, k := range e.Keywords {
		kws = append(kws, facts.PythonModelKeyword{Name: k.Name, Value: substitute(k.Value, args, depth+1)})
	}
	e.Keywords = kws
	return e
}

// schemaItems are the positional arguments of a column, other than its
// type and foreign keys, that are SQLAlchemy objects and so never the
// column's name.
var schemaItems = map[string]bool{"sqlalchemy.Identity": true, "sqlalchemy.Computed": true, "sqlalchemy.Sequence": true,
	"sqlalchemy.CheckConstraint": true, "sqlalchemy.FetchedValue": true, "sqlalchemy.DefaultClause": true}

// unreadPositional is SA-M10 for a positional argument the rows do not
// read: it may be a type or a schema item (a foreign key, an identity, a
// server default, a CHECK constraint), and in the first position a string,
// which SQLAlchemy takes as the column's name.
func (l *linker) unreadPositional(c *column, where at, a facts.PythonModelExpr, first bool) {
	tag("SA-M10")
	why := "Graphvein couldn't read the argument " + strings.TrimPrefix(exprText(a), "parameter ")
	if first && a.Kind == "other" {
		// A helper passes its own argument on in the place of the name, or
		// the call unpacks its arguments (*args).
		c.makeUnknown("SA-M10", why+", which may be the column's name")
		return
	}
	if first && !(a.Kind == "call" && schemaItems[l.canon(where.file, where.scope, &a)]) && !l.noString(where, a) {
		c.nameAssumed = why + ", which names the column if it is a string"
	}
	c.typeOpen = why
	c.unreadArg = why
	c.consUnknown = why + ", which may add a constraint"
	c.defaultKind = nil
	c.unreadServer = true
}

// noString reports a repository class, or a call of one, that is proven to
// be no string: a class never is, an instance not when every base of its
// class is a repository class or one of SQLAlchemy's or the builtin object
// or dict or list.
func (l *linker) noString(where at, a facts.PythonModelExpr) bool {
	if a.Kind != "name" && a.Kind != "call" {
		return false
	}
	r := l.resolveName(where.file, where.scope, a.Name)
	return r.class != nil && (a.Kind == "name" || l.noStringClass(*r.class, 0))
}

func (l *linker) noStringClass(k classKey, depth int) bool {
	p := l.in.Python[k.file].Python
	if depth > 10 || p == nil || k.scope >= len(p.Scopes) {
		return false
	}
	for _, base := range p.Scopes[k.scope].Bindings[k.name].Bases {
		name := baseName(base)
		if name == "" {
			return false
		}
		r := l.resolveName(k.file, k.scope, name)
		switch {
		case r.class != nil && l.noStringClass(*r.class, depth+1):
		case r.canonical == "builtins.object" || r.canonical == "builtins.dict" || r.canonical == "builtins.list":
		case strings.HasPrefix(r.canonical, "sqlalchemy.ext.mutable.") || t1Classes[r.canonical] != "" || otherTypes[r.canonical] || r.canonical == "sqlalchemy.TypeDecorator" || r.canonical == "sqlalchemy.UserDefinedType":
		default:
			return false
		}
	}
	return true
}

// unreadUnpacking is SA-M10 for `**kwargs`: it may set every keyword the
// call does not write (a repeated keyword is a TypeError). named says that
// the call writes the column's name as its first argument.
func (c *column) unreadUnpacking(named bool) {
	tag("SA-M10")
	const why = "Graphvein couldn't read the unpacked keywords (**)"
	if !named && !c.given["name"] {
		c.nameAssumed = why + ", which may name the column"
	}
	if !c.given["key"] {
		c.keyUnknown = true
	}
	c.openFacts(why)
}

// aliasOpen is SA-M10 for a Mapped annotation the rows do not resolve
// beside an explicit mapped_column: it may be an Annotated alias whose own
// mapped_column sets any fact the call does not write, or an optional type.
func (c *column) aliasOpen(why string) {
	tag("SA-M10")
	c.openFacts(why)
	if c.pk != nil && !*c.pk {
		// A primary key flag of either holds.
		c.pk = nil
	}
	// An alias's default can win over the call's (mergeAnnotated), and its
	// foreign keys and server default add to the call's.
	c.defaultKind, c.defaultValue = nil, ""
	c.unreadArg = why
}

// openFacts makes every keyword fact the call does not write unknown.
func (c *column) openFacts(why string) {
	if c.typeOpen == "" {
		c.typeOpen = why
	}
	if !c.nullableKw {
		c.nullableOpen = why
	}
	if !c.given["primary_key"] {
		c.pk = nil
	}
	if !c.given["index"] {
		c.index = nil
	}
	if !c.given["unique"] {
		c.unique = nil
	}
	if !c.given["default"] && !c.given["insert_default"] {
		c.defaultKind, c.defaultValue = nil, ""
	}
	c.autoincrement = c.autoincrement || !c.given["autoincrement"]
	c.unreadServer = true
	c.consUnknown = why + ", which may add an index or a constraint"
}

func firstNonEmpty(list ...string) string {
	for _, s := range list {
		if s != "" {
			return s
		}
	}
	return ""
}

// refuseSharedNames drops a column whose name is only assumed when another
// column of the table is written with that name: a table holds a name once
// (DuplicateColumnError), so the unread part gives the first one another.
func (t *table) refuseSharedNames() {
	var keep []*column
	for _, c := range t.columns {
		shared := false
		for _, o := range t.columns {
			shared = shared || o != c && o.nameAssumed == "" && (o.name == c.name || o.colKey() == c.name)
		}
		if c.nameAssumed != "" && shared {
			t.partial("SA-M10", c.file, c.line, "another column is already named "+c.name+", so Graphvein can't tell this column's name", true, true)
			continue
		}
		keep = append(keep, c)
	}
	t.columns = keep
}

// namedTargets proves an assumed column name by a foreign key string of the
// group: ForeignKey("users.id") resolves only when table users has a column
// with key id, and without key= the key is the name.
func (l *linker) namedTargets(g *group) {
	byName := map[string][]*table{}
	for _, t := range g.tables {
		byName[t.name] = append(byName[t.name], t)
	}
	for _, t := range g.tables {
		for _, c := range t.columns {
			for _, fk := range c.fks {
				targets := byName[fk.Table]
				if len(targets) != 1 || !sameSchema(targets[0].schema, fk.Schema) {
					continue
				}
				refs := fk.RefColumns
				if len(refs) == 0 {
					refs = []string{fk.Column}
				}
				for _, ref := range refs {
					for _, x := range targets[0].columns {
						if x.nameAssumed != "" && !x.keyUnknown && !x.keySet && x.attr == ref {
							x.nameAssumed = ""
						}
					}
				}
			}
		}
	}
	for _, t := range g.tables {
		t.noteUnread()
	}
}

// noteUnread states the unread parts of a table's columns on the table: an
// assumed name makes the column set partial (the column may have another
// name), a constraint the unread part may add the constraint set.
func (t *table) noteUnread() {
	for _, c := range t.columns {
		if c.noted {
			continue
		}
		c.noted = true
		reason := func(fact, why string) {
			t.reasons = append(t.reasons, models.Reason{Row: "SA-M10", Fact: models.Fact(fact), File: c.file, Line: c.line, Reason: c.attr + ": " + why})
		}
		if c.nameAssumed != "" {
			t.colsComplete, t.consComplete = false, false
			reason("column_set", c.nameAssumed)
		}
		if c.consUnknown != "" {
			t.consComplete = false
			if c.nameAssumed == "" {
				reason("constraint_set", c.consUnknown)
			}
		}
	}
}

// namesAssumed reports a column whose name is not proven.
func (t *table) namesAssumed() bool {
	for _, c := range t.columns {
		if c.nameAssumed != "" {
			return true
		}
	}
	return false
}

// mutableClasses are SQLAlchemy's mutable-tracking types, whose as_mutable
// returns the type it is given.
var mutableClasses = map[string]bool{"sqlalchemy.ext.mutable.Mutable": true, "sqlalchemy.ext.mutable.MutableDict": true,
	"sqlalchemy.ext.mutable.MutableList": true, "sqlalchemy.ext.mutable.MutableSet": true}

// mutableType is SA-C2b: <M>.as_mutable(<type>) is that type, for M one of
// SQLAlchemy's mutable classes or a repository class deriving from one that
// does not define as_mutable.
func (l *linker) mutableType(file string, scope int, e facts.PythonModelExpr) (facts.PythonModelExpr, bool) {
	const method = ".as_mutable"
	if e.Kind != "call" || !strings.HasSuffix(e.Name, method) || len(e.Args) != 1 || len(e.Keywords) > 0 {
		return e, false
	}
	r := l.resolveName(file, scope, strings.TrimSuffix(e.Name, method))
	if !mutableClasses[r.canonical] && (r.class == nil || !l.mutableClass(*r.class, 0)) {
		return e, false
	}
	tag("SA-C2b")
	return e.Args[0], true
}

func (l *linker) mutableClass(k classKey, depth int) bool {
	p := l.in.Python[k.file].Python
	if depth > 10 || p == nil || k.scope >= len(p.Scopes) {
		return false
	}
	b := p.Scopes[k.scope].Bindings[k.name]
	if b.ClassScope <= 0 || b.ClassScope >= len(p.Scopes) {
		return false
	}
	if _, own := p.Scopes[b.ClassScope].Bindings["as_mutable"]; own {
		return false
	}
	found := false
	for _, base := range b.Bases {
		name := baseName(base)
		if name == "" {
			return false
		}
		r := l.resolveName(k.file, k.scope, name)
		switch {
		case mutableClasses[r.canonical] || r.class != nil && l.mutableClass(*r.class, depth+1):
			found = true
		case strings.HasPrefix(r.canonical, "builtins."):
		default:
			return false
		}
	}
	return found
}
