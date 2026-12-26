package tableaccess

import (
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file holds the parts of row CT-P6 of its own: where a chain starts a
// legacy query, which receivers are sessions, and what cls names. The chain
// itself is read as every ORM statement is (python_statement.go).

// legacyStart finds where a chain starts a legacy query. For
// <session>.query(...) it returns the index of the query link and the
// receiver's dotted name (empty when the receiver is a call, links[at-1]);
// for M.query the model's dotted name and the methods' first link.
type legacyStart struct {
	at       int
	receiver string
	model    string
	method   string // the first Query method of M.query.<method>(...)
}

func findLegacy(e facts.PythonModelExpr, links []facts.PythonModelExpr) (legacyStart, bool) {
	if e.Kind == "name" {
		if m, ok := strings.CutSuffix(e.Name, ".query"); ok {
			return legacyStart{model: m, at: -1}, true
		}
		return legacyStart{}, false
	}
	for i, link := range links {
		if link.Object != nil {
			if link.Name == "query" && i == 1 {
				return legacyStart{at: i}, true
			}
			continue
		}
		if r, ok := strings.CutSuffix(link.Name, ".query"); ok {
			return legacyStart{at: i, receiver: r}, true
		}
		j := strings.LastIndex(link.Name, ".")
		if j > 0 {
			if m, ok := strings.CutSuffix(link.Name[:j], ".query"); ok {
				return legacyStart{at: i, model: m, method: link.Name[j+1:]}, true
			}
		}
	}
	return legacyStart{}, false
}

// binding finds the nearest binding of a bare name from scope.
func (l pythonFile) binding(scope int, name string) (facts.PythonBinding, bool) {
	p := l.facts.Python
	for s := scope; s >= 0 && s < len(p.Scopes); s = p.Scopes[s].Parent {
		if b, ok := p.Scopes[s].Bindings[name]; ok && (s == scope || !p.Scopes[s].Class) {
			return b, true
		}
		if s == 0 {
			break
		}
	}
	return facts.PythonBinding{}, false
}

// querySession decides the receiver of <r>.query(...): proven for a
// parameter annotated with a session class, the session of a
// flask_sqlalchemy.SQLAlchemy(...) instance, and a name bound once to
// Session(...), scoped_session(...) or a call of a sessionmaker or
// scoped_session; named as CT-P3 names one. custom is set when the
// session factory is given its own query class.
func (l pythonFile) querySession(scope int, start legacyStart, links []facts.PythonModelExpr) (proven, named, custom bool) {
	if start.receiver == "" {
		if start.at != 1 || links[0].Object != nil {
			return false, false, false
		}
		// Session().query(M): the call's own callee.
		name := links[0].Name
		proven, custom = l.sessionValue(scope, name)
		return proven, sessionNamed(name), custom
	}
	proven, named = l.sessionReceiver(scope, start.receiver)
	if proven {
		return true, named, false
	}
	if db, ok := strings.CutSuffix(start.receiver, ".session"); ok {
		if callee, call, file, ok := l.callOf(scope, db); ok && callee == "flask_sqlalchemy.SQLAlchemy" {
			return true, named, l.ownQueryClass(file, call)
		}
	}
	callee, call, file, ok := l.callOf(scope, start.receiver)
	if !ok {
		return false, named, false
	}
	switch callee {
	case "sqlalchemy.orm.Session", "sqlalchemy.orm.scoped_session":
		return true, named, l.ownQueryClass(file, call)
	}
	if callee == "" && call.Object != nil {
		in := l
		in.file, in.facts = file, l.in.Python[file]
		proven, custom = in.sessionValue(0, routeDotted(*call.Object))
	}
	return proven, named, custom
}

// ownQueryClass reports a session factory call that sets its own query
// class (query_class=, query_cls=, session_options={"query_cls": ...}), or
// may: unpacked arguments, or options or a factory that are no literal.
func (l pythonFile) ownQueryClass(file string, call facts.RouteExpr) bool {
	span := call.Span()
	if span == nil {
		return true
	}
	src := l.in.Sources[file]
	start, end := offsetOf(src, span.StartLine, span.StartColumn), offsetOf(src, span.EndLine, span.EndColumn)
	if start < 0 || end <= start {
		return true
	}
	text := string(src[start:end])
	if strings.Contains(text, "query_cl") || strings.Contains(text, "**") {
		return true
	}
	_, options, given := strings.Cut(text, "session_options")
	return given && !strings.HasPrefix(strings.TrimLeft(options, " \t\r\n="), "{")
}

func sessionNamed(s string) bool { return strings.Contains(strings.ToLower(s), "session") }

// sessionValue reports whether calling name makes a session: a session
// class, or a name bound once to sessionmaker(...) or scoped_session(...);
// custom as querySession.
func (l pythonFile) sessionValue(scope int, name string) (proven, custom bool) {
	if l.canonical(scope, name) == "sqlalchemy.orm.Session" {
		return true, false
	}
	callee, call, file, ok := l.callOf(scope, name)
	if !ok || callee != "sqlalchemy.orm.sessionmaker" && callee != "sqlalchemy.orm.scoped_session" {
		return false, false
	}
	return true, l.ownQueryClass(file, call)
}

// callOf resolves a dotted name bound once, unconditionally, to a call:
// the callee's canonical name ("" when it is no library name), the call and
// its file.
func (l pythonFile) callOf(scope int, name string) (callee string, call facts.RouteExpr, file string, ok bool) {
	if name == "" || l.in.Resolver == nil {
		return "", call, "", false
	}
	b := l.in.Resolver.Callable(l.file, scope, name)
	if b.File == "" || b.External || b.Syntax.Import != nil || b.Syntax.Count != 1 || !b.Syntax.Stable || b.Syntax.Value.Kind != "call" || b.Syntax.Value.Object == nil {
		return "", call, "", false
	}
	r := l.in.Resolver.Callable(b.File, b.Scope, routeDotted(*b.Syntax.Value.Object))
	if r.External && r.Name != "" {
		callee = r.File + "." + r.Name
		callee = strings.Replace(callee, "sqlalchemy.orm.session.", "sqlalchemy.orm.", 1)
		callee = strings.Replace(callee, "sqlalchemy.orm.scoping.", "sqlalchemy.orm.", 1)
	}
	return callee, b.Syntax.Value, b.File, true
}

// classModel resolves cls inside a classmethod to its class's table: the
// class's method is decorated with the builtin classmethod, its first
// parameter is cls and never bound again, and no class of the repository
// derives from the class (a subclass's cls is the subclass).
func (l pythonFile) classModel(scope int) (modelTable, bool) {
	p := l.facts.Python
	for s := scope; s > 0 && s < len(p.Scopes); s = p.Scopes[s].Parent {
		b, bound := p.Scopes[s].Bindings["cls"]
		if !bound {
			continue
		}
		params, class := p.Scopes[s].Parameters, p.Scopes[s].Parent
		if len(params) == 0 || params[0] != "cls" || b.Count != 1 || class <= 0 || class >= len(p.Scopes) || !p.Scopes[class].Class {
			return modelTable{}, false
		}
		method := lastSegment(p.Scopes[s].Name)
		for _, c := range p.Models.Classes {
			own, ok := p.Scopes[c.Scope].Bindings[c.Name]
			if !ok || own.ClassScope != class || own.Count != 1 || !own.Stable {
				continue
			}
			t, ok := l.models[c.Identity]
			if !ok || t.derived || !classMethod(c, method) || p.Scopes[class].Bindings[method].Count != 1 {
				return modelTable{}, false
			}
			return t, true
		}
		return modelTable{}, false
	}
	return modelTable{}, false
}

func classMethod(c facts.PythonModelClass, name string) bool {
	for _, m := range c.Members {
		if m.Kind == "method" && m.Name == name {
			for _, d := range m.Decorators {
				if d.Name == "classmethod" {
					return true
				}
			}
		}
	}
	return false
}

// readQueryFacts completes the model tables for CT-P6: the column
// attributes of each table, and whether a class of the repository derives
// from its class.
func readQueryFacts(in Input, models map[string]modelTable) {
	attributes := map[string]map[string]bool{}
	for _, n := range in.Models {
		if n.Kind != "column" {
			continue
		}
		attr, _ := n.Attributes["attribute"].(string)
		table := strings.TrimPrefix(n.Identity, "column:")
		i := strings.LastIndex(table, ".")
		hash := strings.LastIndex(table, "#")
		if attr == "" || i < 0 || i < hash {
			continue
		}
		id := "table:" + table[:i]
		if attributes[id] == nil {
			attributes[id] = map[string]bool{}
		}
		attributes[id][attr] = true
	}
	legacy := false
	for class, t := range models {
		// An inherited column belongs to an ancestor's table; the ORM reads
		// both (finishModelSite).
		t.attributes = map[string]bool{}
		for _, id := range append([]string{t.identity}, t.inherits...) {
			for attr := range attributes[id] {
				t.attributes[attr] = true
			}
		}
		models[class] = t
		legacy = legacy || t.queryAttribute != ""
	}
	readSQLModelRelationships(in, models)
	if !legacy || in.Resolver == nil {
		return
	}
	for _, file := range facts.Paths(in.Python) {
		p := in.Python[file].Python
		if p == nil {
			continue
		}
		for scope := range p.Scopes {
			for _, b := range p.Scopes[scope].Bindings {
				for _, base := range b.Bases {
					r := in.Resolver.Callable(file, scope, routeDotted(base))
					if t, ok := models[r.Identity]; ok && r.Identity != "" {
						t.derived = true
						models[r.Identity] = t
					}
				}
			}
		}
	}
}

// readSQLModelRelationships reads the Relationship(...) members of the
// SQLModel tables' classes from the payload: a relationship's target is not
// known here, and one whose loader is not the default, or not read, loads
// other tables with the class.
func readSQLModelRelationships(in Input, models map[string]modelTable) {
	for _, file := range facts.Paths(in.Python) {
		p := in.Python[file].Python
		if p == nil || p.Models == nil || !p.ModelsValid() {
			continue
		}
		for _, c := range p.Models.Classes {
			t, ok := models[c.Identity]
			if !ok || t.tool != "sqlmodel" {
				continue
			}
			for _, m := range c.Members {
				if m.Value == nil || m.Value.Kind != "call" || lastSegment(m.Value.Name) != "Relationship" {
					continue
				}
				if t.relations == nil {
					t.relations = map[string]relation{}
				}
				t.relations[m.Name] = relation{}
				if !plainRelationship(*m.Value) {
					t.eagerOpen = true
				}
			}
			models[c.Identity] = t
		}
	}
}

// plainRelationship reports a Relationship(...) that loads its target only
// when it is read: no sa_relationship, and no lazy= in
// sa_relationship_kwargs other than the ones that wait.
func plainRelationship(e facts.PythonModelExpr) bool {
	for _, k := range e.Keywords {
		switch k.Name {
		case "back_populates", "cascade_delete", "passive_deletes", "link_model":
		case "sa_relationship_kwargs":
			if k.Value.Kind != "dict" {
				return false
			}
			for i, key := range k.Value.Keys {
				if key.LitKind != "str" {
					return false
				}
				if key.Literal != "lazy" {
					continue
				}
				if i >= len(k.Value.Args) || !waitingLoaders[k.Value.Args[i].Literal] {
					return false
				}
			}
		default:
			return false
		}
	}
	return true
}

var waitingLoaders = map[string]bool{"select": true, "noload": true, "raise": true, "raise_on_sql": true, "dynamic": true, "write_only": true}
