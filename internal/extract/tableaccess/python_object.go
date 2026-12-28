package tableaccess

import (
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/python"
)

// This file holds rows CT-P7 and CT-P8: session calls on, and changes of, an
// object that was read. The capture lists every value the object's name may
// hold there (facts.PythonModelObject); this file decides, for each value,
// which model class it is of. One value that is not known, or two classes,
// leave the object unknown.

// objectState says what is known of an object beside its class.
type objectState struct {
	// made, read and returned: some value is a new object, one a session
	// read, one a function returned (new or read).
	made, read, returned bool
	// parameter is set when some value is the function's own parameter.
	parameter bool
	// named is set when a session on the way is one by its name only.
	named bool
	// sessions are the receivers that read the object.
	sessions []string
}

// same resolves every value of a list with read and returns their one
// class; None is no object and is skipped.
func same(list []facts.PythonModelExpr, st *objectState, read func(facts.PythonModelExpr, *objectState) (modelTable, bool)) (modelTable, bool) {
	var out modelTable
	found := false
	for _, e := range list {
		if e.Kind == "literal" && e.LitKind == "none" {
			continue
		}
		t, ok := read(e, st)
		if !ok || found && (t.identity != out.identity || t.single != out.single) {
			return modelTable{}, false
		}
		out, found = t, true
	}
	return out, found
}

// sourceClass resolves the class of the object one source gives.
func (l pythonFile) sourceClass(scope int, e facts.PythonModelExpr, st *objectState) (modelTable, bool) {
	return l.objectValue(scope, e, false, st)
}

func (l pythonFile) objectValue(scope int, e facts.PythonModelExpr, awaited bool, st *objectState) (modelTable, bool) {
	value := func(e facts.PythonModelExpr, st *objectState) (modelTable, bool) {
		return l.objectValue(scope, e, false, st)
	}
	switch e.Kind {
	case "await":
		return l.objectValue(scope, e.Args[0], true, st)
	case "held", "either":
		return same(e.Args, st, value)
	case "each":
		l.in.tag("CT-P7/for o in")
		return l.elements(scope, e.Args[0], st)
	case "name":
		st.parameter = true
		return l.parameterModel(scope, e.Name)
	case "call":
	default:
		return modelTable{}, false
	}
	if e.Object == nil {
		if t, ok := l.constructor(scope, e.Name); ok {
			st.made = true
			return t, true
		}
	}
	receiver, method := splitReceiver(e)
	switch method {
	case "get", "get_one":
		if receiver != "" && len(e.Args) > 0 && e.Args[0].Kind == "name" {
			if t, ok := l.modelOf(scope, e.Args[0].Name); ok && l.reads(scope, receiver, st) {
				l.in.tag("CT-P7/session.get")
				return t, true
			}
		}
	case "scalar":
		if len(e.Args) > 0 && receiver != "" {
			t, _, ok := l.statementClass(scope, e.Args[0])
			if ok && l.reads(scope, receiver, st) {
				l.in.tag("CT-P7/session.scalar")
				return t, true
			}
			return modelTable{}, false
		}
		if e.Object != nil {
			return l.executed(scope, *e.Object, st)
		}
	case "scalar_one", "scalar_one_or_none":
		if e.Object != nil {
			return l.executed(scope, *e.Object, st)
		}
	case "first", "one", "one_or_none":
		if e.Object != nil {
			if t, ok := l.elements(scope, *e.Object, st); ok {
				l.in.tag("CT-P7/." + method)
				return t, true
			}
		}
	}
	if t, ok := l.legacyObject(scope, e, true, st); ok {
		return t, true
	}
	return l.returnedClass(scope, dottedCall(e), awaited, st)
}

// splitReceiver splits a call on a dotted name (session.get) into the
// receiver and the method.
func splitReceiver(e facts.PythonModelExpr) (receiver, method string) {
	if e.Object != nil {
		return "", e.Name
	}
	i := strings.LastIndex(e.Name, ".")
	if i < 0 {
		return "", e.Name
	}
	return e.Name[:i], e.Name[i+1:]
}

// dottedCall is the callee as written, for a call on a held local too.
func dottedCall(e facts.PythonModelExpr) string {
	if e.Object == nil {
		return e.Name
	}
	if e.Object.Kind == "held" {
		return e.Object.Name + "." + e.Name
	}
	return ""
}

// reads notes the session that read an object; false when the receiver is
// neither proven nor named as one.
func (l pythonFile) reads(scope int, receiver string, st *objectState) bool {
	fact, named := l.sessionReceiver(scope, receiver)
	if !fact && !named {
		return false
	}
	st.read, st.named = true, st.named || !fact
	st.sessions = append(st.sessions, receiver)
	return true
}

// elements resolves the class of the objects a result or query gives, one
// after the other.
func (l pythonFile) elements(scope int, e facts.PythonModelExpr, st *objectState) (modelTable, bool) {
	each := func(e facts.PythonModelExpr, st *objectState) (modelTable, bool) { return l.elements(scope, e, st) }
	switch e.Kind {
	case "await":
		return l.elements(scope, e.Args[0], st)
	case "held", "either":
		return same(e.Args, st, each)
	case "call":
	default:
		return modelTable{}, false
	}
	receiver, method := splitReceiver(e)
	switch {
	case (method == "exec" || method == "scalars") && receiver != "" && len(e.Args) > 0:
		t, own, ok := l.statementClass(scope, e.Args[0])
		// Session.exec gives objects for SQLModel's own select only; for
		// SQLAlchemy's it gives rows.
		if !ok || method == "exec" && !own || !l.reads(scope, receiver, st) {
			return modelTable{}, false
		}
		l.in.tag("CT-P7/session." + method)
		return t, true
	case method == "scalars" && e.Object != nil && len(e.Args) == 0:
		return l.executed(scope, *e.Object, st)
	case (method == "all" || method == "unique") && e.Object != nil:
		if t, ok := l.elements(scope, *e.Object, st); ok {
			return t, true
		}
	}
	return l.legacyObject(scope, e, false, st)
}

// executed resolves the first column of the rows of session.execute(S).
func (l pythonFile) executed(scope int, e facts.PythonModelExpr, st *objectState) (modelTable, bool) {
	switch e.Kind {
	case "await":
		return l.executed(scope, e.Args[0], st)
	case "held", "either":
		return same(e.Args, st, func(e facts.PythonModelExpr, st *objectState) (modelTable, bool) { return l.executed(scope, e, st) })
	}
	receiver, method := splitReceiver(e)
	if e.Kind == "call" && method == "unique" && e.Object != nil {
		return l.executed(scope, *e.Object, st)
	}
	if e.Kind != "call" || method != "execute" || receiver == "" || len(e.Args) == 0 {
		return modelTable{}, false
	}
	t, _, ok := l.statementClass(scope, e.Args[0])
	if !ok || !l.reads(scope, receiver, st) {
		return modelTable{}, false
	}
	l.in.tag("CT-P7/session.execute")
	return t, true
}

// keepsEntity are the methods after which a select or query still gives the
// objects of its one class.
func keepsEntity(method string) bool {
	switch method {
	case "join", "outerjoin", "select_from", "options":
		return true
	case "filter", "where", "filter_by", "order_by", "group_by", "having", "distinct", "limit", "offset", "with_for_update", "populate_existing", "execution_options":
		return true
	}
	return false
}

// statementClass resolves the one class a select gives; own is set for
// SQLModel's select.
func (l pythonFile) statementClass(scope int, e facts.PythonModelExpr) (t modelTable, own, ok bool) {
	switch e.Kind {
	case "held", "either":
		for i, a := range e.Args {
			u, o, ok := l.statementClass(scope, a)
			if !ok || i > 0 && (u.identity != t.identity || u.single != t.single || o != own) {
				return modelTable{}, false, false
			}
			t, own = u, o
		}
		return t, own, len(e.Args) > 0
	case "call":
	default:
		return modelTable{}, false, false
	}
	if e.Object != nil {
		if !keepsEntity(e.Name) {
			return modelTable{}, false, false
		}
		return l.statementClass(scope, *e.Object)
	}
	canonical := l.canonical(scope, e.Name)
	if pythonStatements[canonical] != "select" || len(e.Args) != 1 || e.Args[0].Kind != "name" {
		return modelTable{}, false, false
	}
	t, ok = l.modelOf(scope, e.Args[0].Name)
	return t, strings.HasPrefix(canonical, "sqlmodel."), ok
}

// queryRuns are the Query methods that give one object.
var queryRuns = map[string]bool{"first": true, "one": true, "one_or_none": true, "get": true, "first_or_404": true, "one_or_404": true, "get_or_404": true}

// legacyObject resolves the class of a legacy query's object: one with run
// (query.first()), each of them without (query, query.all()).
func (l pythonFile) legacyObject(scope int, e facts.PythonModelExpr, run bool, st *objectState) (modelTable, bool) {
	root := e
	if run {
		_, method := splitReceiver(e)
		if !queryRuns[method] {
			return modelTable{}, false
		}
		if root = (facts.PythonModelExpr{Kind: "name", Name: strings.TrimSuffix(e.Name, "."+method)}); e.Object != nil {
			root = *e.Object
		}
		t, ok := l.queryClass(scope, root, st)
		if ok {
			l.in.tag("CT-P7/." + method)
		}
		return t, ok
	} else if receiver, method := splitReceiver(e); method == "all" {
		if e.Object != nil {
			return l.queryClass(scope, *e.Object, st)
		}
		root = facts.PythonModelExpr{Kind: "name", Name: receiver}
	}
	return l.queryClass(scope, root, st)
}

// queryClass resolves the one class of a legacy query that is not run yet.
func (l pythonFile) queryClass(scope int, e facts.PythonModelExpr, st *objectState) (modelTable, bool) {
	switch e.Kind {
	case "held", "either":
		return same(e.Args, st, func(e facts.PythonModelExpr, st *objectState) (modelTable, bool) { return l.queryClass(scope, e, st) })
	case "name":
		// M.query
		m, ok := strings.CutSuffix(e.Name, ".query")
		if !ok {
			return modelTable{}, false
		}
		l.legacy = true
		t, ok := l.modelOf(scope, m)
		if !ok || t.queryAttribute != "default" {
			return modelTable{}, false
		}
		l.in.tag("CT-P7/M.query")
		st.read = true
		return t, true
	case "call":
	default:
		return modelTable{}, false
	}
	if e.Object != nil {
		if !keepsEntity(e.Name) {
			return modelTable{}, false
		}
		return l.queryClass(scope, *e.Object, st)
	}
	receiver, method := splitReceiver(e)
	if method != "query" {
		if !keepsEntity(method) {
			return modelTable{}, false
		}
		return l.queryClass(scope, facts.PythonModelExpr{Kind: "name", Name: receiver}, st)
	}
	if len(e.Args) != 1 || e.Args[0].Kind != "name" || receiver == "" {
		return modelTable{}, false
	}
	t, ok := l.modelOf(scope, e.Args[0].Name)
	if !ok {
		return modelTable{}, false
	}
	proven, named, custom := l.querySession(scope, legacyStart{receiver: receiver}, nil)
	if custom || !proven && !named {
		return modelTable{}, false
	}
	l.in.tag("CT-P7/query(M)")
	st.read, st.named = true, st.named || !proven
	st.sessions = append(st.sessions, receiver)
	return t, true
}

// parameterModel resolves a parameter of the function by its annotation.
func (l pythonFile) parameterModel(scope int, name string) (modelTable, bool) {
	p := l.facts.Python
	if strings.Contains(name, ".") || scope <= 0 || scope >= len(p.Scopes) || !hasString(p.Scopes[scope].Parameters, name) {
		return modelTable{}, false
	}
	ann, at, ok := l.parameterAnnotation(scope, name)
	if !ok || at != scope {
		return modelTable{}, false
	}
	return l.annotatedModel(max(p.Scopes[at].Parent, 0), ann)
}

// returnedClass resolves a call of a function of the repository by its
// return annotation (TA-V5).
func (l pythonFile) returnedClass(scope int, dotted string, awaited bool, st *objectState) (modelTable, bool) {
	b, ok := l.functionOf(scope, dotted)
	if !ok {
		return modelTable{}, false
	}
	in := l
	in.file, in.facts, in.shadowed, in.legacy = b.File, l.in.Python[b.File], nil, false
	p := in.facts.Python
	if p == nil || p.Models == nil || !p.ModelsValid() || b.Syntax.ClassScope <= 0 || b.Syntax.ClassScope >= len(p.Scopes) {
		return modelTable{}, false
	}
	for _, r := range p.Models.Returns {
		if r.Scope != b.Syntax.ClassScope || r.Async != awaited {
			continue
		}
		t, ok := in.annotatedModel(max(p.Scopes[r.Scope].Parent, 0), r.Type)
		if ok {
			l.in.tag("CT-P7/a function")
			st.returned = true
		}
		return t, ok
	}
	return modelTable{}, false
}

// functionOf resolves a callee to one function of the repository: a name,
// Class.method, self.method and cls.method of the class around the call, and
// a method of an object whose class is known (a name set once to Class(...),
// a parameter annotated Class).
func (l pythonFile) functionOf(scope int, dotted string) (python.Binding, bool) {
	if dotted == "" || l.in.Resolver == nil {
		return python.Binding{}, false
	}
	function := func(b python.Binding) (python.Binding, bool) {
		return b, !b.External && b.File != "" && b.Syntax.Value.Kind == "function_definition" && b.Syntax.Count == 1 && b.Syntax.Stable
	}
	p := l.facts.Python
	receiver, method, isMethod := strings.Cut(dotted, ".")
	if isMethod && (receiver == "self" || receiver == "cls") {
		if strings.Contains(method, ".") {
			return python.Binding{}, false
		}
		for s := scope; s > 0 && s < len(p.Scopes); s = p.Scopes[s].Parent {
			if !p.Scopes[s].Class {
				continue
			}
			if _, ok := p.Scopes[s].Bindings[method]; !ok {
				return python.Binding{}, false
			}
			return function(l.in.Resolver.Callable(l.file, s, method))
		}
		return python.Binding{}, false
	}
	if b, ok := function(l.in.Resolver.Callable(l.file, scope, dotted)); ok {
		return b, true
	}
	i := strings.LastIndex(dotted, ".")
	if i <= 0 {
		return python.Binding{}, false
	}
	receiver, method = dotted[:i], dotted[i+1:]
	var class python.Binding
	if ann, at, ok := l.parameterAnnotation(scope, receiver); ok && ann.Kind == "name" {
		class = l.in.Resolver.Callable(l.file, max(p.Scopes[at].Parent, 0), ann.Name)
	} else {
		of := l.in.Resolver.Callable(l.file, scope, receiver)
		if of.External || of.File == "" || of.Syntax.Count != 1 || !of.Syntax.Stable || of.Syntax.Value.Kind != "call" || of.Syntax.Value.Object == nil {
			return python.Binding{}, false
		}
		class = l.in.Resolver.Callable(of.File, of.Scope, routeDotted(*of.Syntax.Value.Object))
	}
	if class.External || class.File == "" || class.Syntax.Value.Kind != "class_definition" || class.Syntax.Count != 1 || !class.Syntax.Stable {
		return python.Binding{}, false
	}
	cp := l.in.Python[class.File].Python
	if cp == nil || class.Syntax.ClassScope <= 0 || class.Syntax.ClassScope >= len(cp.Scopes) {
		return python.Binding{}, false
	}
	if _, ok := cp.Scopes[class.Syntax.ClassScope].Bindings[method]; !ok {
		return python.Binding{}, false
	}
	return function(l.in.Resolver.Callable(class.File, class.Syntax.ClassScope, method))
}

// changedColumn is the first change of a column of the class, or one whose
// attribute the code computes.
func changedColumn(t modelTable, changes []facts.PythonModelChange) (facts.PythonModelChange, bool) {
	for _, c := range changes {
		if c.Attribute == "*" || t.attributes[c.Attribute] {
			return c, true
		}
	}
	return facts.PythonModelChange{}, false
}

// restsOn sets a site's provenance from the sessions and functions on the
// way to its object.
func (s *site) restsOn(fact bool, st objectState) {
	s.receiverProof(fact && !st.named)
	if st.returned {
		if s.fact {
			s.fact, s.assumes = false, nil
		}
		s.assumes = append(s.assumes, "TA-V5")
		s.returned = true
	}
}

// claimPythonReadObject is row CT-P7's branch: a session call on a local
// name whose object was read by a session or returned by a function. ok is
// false for an object that row CT-P4 covers (new, or a parameter) or whose
// class is not known.
func (l pythonFile) claimPythonReadObject(q facts.PythonModelQuery, method, op string, write, fact bool) (site, bool) {
	st := objectState{}
	t, ok := same(q.Object.Sources, &st, func(e facts.PythonModelExpr, st *objectState) (modelTable, bool) {
		return l.sourceClass(q.Scope, e, st)
	})
	if !ok || !st.read && !st.returned {
		return site{}, false
	}
	if _, declared := l.declaredObject(q); declared && (st.returned || st.parameter) {
		// A parameter annotated M that is set again: row CT-P4.
		return site{}, false
	}
	l.in.tag("CT-P7/" + method)
	s := l.newSite(q, "CT-P7", "sqlmodel")
	s.restsOn(fact, st)
	refuse := func(why string) (site, bool) {
		s.refuse(ReasonObjectClass+": "+why, false, append([]string{t.identity}, t.inherits...))
		return s, true
	}
	if q.Object.Given != "" {
		return refuse("the object is given to " + q.Object.Given + " before " + method + "()")
	}
	if !write {
		addOp(s.reads, t.identity, op)
		s.loaded = append(s.loaded, t)
		return s, true
	}
	if op != "delete" {
		change, changed := changedColumn(t, q.Object.Changed)
		switch {
		case !changed:
			return refuse("no change to a column of the object was seen before " + method + "()")
		case !st.made && (len(t.inherits) > 0 || t.inheritsOpen):
			return refuse("the changed column may be in the table of a parent class")
		}
		l.in.tag("CT-P7/" + changeForm(change))
		if !st.made && !st.returned {
			op = "update"
		}
	}
	addOp(s.writes, t.identity, op)
	return s, true
}

// declaredObject resolves an object whose name is a parameter annotated with
// a model, set again or not: the annotation is the type of the name, so a
// value that is not known is taken for one, and one that is known to be of
// another class refuses it.
func (l pythonFile) declaredObject(q facts.PythonModelQuery) (modelTable, bool) {
	t, ok := l.parameterModel(q.Scope, q.Expression.Args[0].Name)
	if !ok {
		return modelTable{}, false
	}
	for _, e := range q.Object.Sources {
		if u, known := l.sourceClass(q.Scope, e, &objectState{}); known && (u.identity != t.identity || u.single != t.single) {
			return modelTable{}, false
		}
	}
	return t, true
}

func changeForm(c facts.PythonModelChange) string {
	if c.Attribute == "*" {
		return "setattr"
	}
	return "o.c = v"
}

// claimPythonUpdate is row CT-P8's branch: a column of an object that a
// session read is written, and that session commits or flushes later.
func (l pythonFile) claimPythonUpdate(u facts.PythonModelUpdate) (site, bool) {
	st := objectState{}
	t, ok := same(u.Object.Sources, &st, func(e facts.PythonModelExpr, st *objectState) (modelTable, bool) {
		return l.sourceClass(u.Scope, e, st)
	})
	if !ok || !st.read || st.made || st.returned || len(st.sessions) == 0 {
		return site{}, false
	}
	for _, r := range st.sessions {
		if !slices.Contains(u.Saved, r) {
			return site{}, false
		}
	}
	change, ok := changedColumn(t, u.Object.Changed)
	if !ok || u.Object.Given != "" || len(t.inherits) > 0 || t.inheritsOpen {
		return site{}, false
	}
	l.in.tag("CT-P8/" + changeForm(change))
	s := l.newSite(facts.PythonModelQuery{Span: change.Span, Scope: u.Scope, Owner: u.Owner}, "CT-P8", "sqlmodel")
	s.role = RoleExecutes
	s.receiverProof(!st.named)
	addOp(s.writes, t.identity, "update")
	return s, true
}
