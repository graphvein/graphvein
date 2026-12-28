package routes

import (
	"strings"

	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/python"
)

// Class-based FastAPI routes and router subclasses (row LC-9 of
// docs/contract/claims/login-checks.md).

// cbvDecorators are the class decorators of packages that make FastAPI
// build the class of a route with its annotated attributes as dependencies.
var cbvDecorators = map[string]bool{"fastapi_utils.cbv.cbv": true, "fastapi_restful.cbv.cbv": true}

// pyBases are classes outside the repository that bring no dependency.
var pyBases = map[string]bool{"abc.ABC": true, "typing.Generic": true, "typing.Protocol": true, "typing_extensions.Protocol": true}

// pyClass is a class of a module with what its body assigns.
type pyClass struct {
	file string
	name string
	facts.LoginClass
	bases []facts.RouteExpr
}

// named resolves an expression as the module resolver does, and beyond it a
// name that a package's __init__ takes over with star imports: every star
// import of it is of a module of the repository, and one alone binds the name.
func (l *pyLogin) named(file string, e facts.RouteExpr) python.Binding {
	b := l.modules.Expression(file, 0, e)
	p := l.files[file].Python
	if b.External || b.File != "" || b.Module != nil || e.Kind != "identifier" || p == nil || len(p.Scopes) == 0 {
		return b
	}
	own, ok := p.Scopes[0].Bindings[e.Name]
	if !ok || own.Count > 1 || !own.Stable || own.Import == nil || !own.Import.From {
		return b
	}
	m := l.modules.Resolve(file, own.Import.Module)
	if m.File == "" || m.External || len(m.Ambiguous) > 0 {
		return b
	}
	name := own.Imported
	if name == "" {
		name = e.Name
	}
	return l.starred(m.File, name)
}

func (l *pyLogin) starred(file, name string) python.Binding {
	f := l.files[file]
	if f.Python == nil || len(f.Python.Scopes) == 0 || f.Python.All != nil || strings.HasPrefix(name, "_") {
		return python.Binding{}
	}
	star, ok := f.Python.Scopes[0].Bindings["*"]
	if _, bound := f.Python.Scopes[0].Bindings[name]; bound || !ok || star.Guarded {
		return python.Binding{}
	}
	var found python.Binding
	hits, stars := 0, 0
	for _, imp := range f.Imports {
		if _, all := imp.Bindings["*"]; !all || !imp.From {
			continue
		}
		stars++
		m := l.modules.Resolve(file, imp.Module)
		p := l.files[m.File].Python
		if m.File == "" || m.External || len(m.Ambiguous) > 0 || p == nil || len(p.Scopes) == 0 || p.All != nil {
			return python.Binding{}
		}
		if _, more := p.Scopes[0].Bindings["*"]; more {
			return python.Binding{}
		}
		if b, ok := p.Scopes[0].Bindings[name]; ok {
			if b.Count > 1 || !b.Stable || b.Guarded {
				return python.Binding{}
			}
			hits++
			found = l.modules.Expression(m.File, 0, facts.RouteExpr{Kind: "identifier", Name: name, Text: name})
		}
	}
	if hits != 1 || stars != star.Count {
		return python.Binding{}
	}
	return found
}

// returned is the dependency that a function of the repository makes for a
// list: def require(p): return Depends(Checker(p)).
func (l *pyLogin) returned(file string, scope int, e facts.RouteExpr, active map[string]bool) (pyDep, bool) {
	if e.Kind != "call" || e.Object == nil {
		return pyDep{}, false
	}
	b := l.modules.Expression(file, scope, *e.Object)
	if b.External || b.File == "" || b.Module != nil || b.Syntax.Value.Kind != "function_definition" {
		return pyDep{}, false
	}
	fn := l.ofScope(b.File, b.Syntax.ClassScope, b.Identity)
	if fn == nil || fn.Fn.Cut {
		return pyDep{}, false
	}
	var x *facts.LoginExpr
	for i := range fn.Fn.Body {
		s := &fn.Fn.Body[i]
		if s.K == facts.LoginDo && s.X != nil && s.X.K == facts.LoginString {
			continue
		}
		if x != nil || s.K != facts.LoginReturn || len(s.Xs) != 1 {
			return pyDep{}, false
		}
		x = &s.Xs[0]
	}
	if x == nil || x.K != facts.LoginCall || len(x.A) != 1 || len(x.Keys) > 0 && x.Keys[0] != "" && x.Keys[0] != "dependency" {
		return pyDep{}, false
	}
	if m := l.modules.Callable(b.File, 0, x.O.Dotted()); !m.External || fullName(m) != "fastapi.Depends" && fullName(m) != "fastapi.Security" {
		return pyDep{}, false
	}
	target := x.A[0]
	call := target.K == facts.LoginCall
	if call {
		target = *target.O
	}
	name := target.Dotted()
	if name == "" || strings.Contains(name, ".") {
		return pyDep{}, false
	}
	t := facts.RouteExpr{Kind: "identifier", Name: name, Text: name}
	if call {
		o := t
		t = facts.RouteExpr{Kind: "call", Text: name + "()", Object: &o}
	}
	return l.callable(b.File, 0, t, active), true
}

func (l *pyLogin) classAt(file string, scope int) *pyClass {
	s, p := l.files[file].Login, l.files[file].Python
	if s == nil || p == nil || len(p.Scopes) == 0 {
		return nil
	}
	for i := range s.Classes {
		if s.Classes[i].Scope != scope {
			continue
		}
		for name, b := range p.Scopes[0].Bindings {
			if b.ClassScope == scope && b.Value.Kind == "class_definition" && b.Stable && b.Count <= 1 {
				return &pyClass{file: file, name: name, LoginClass: s.Classes[i], bases: b.Bases}
			}
		}
	}
	return nil
}

// lineage is the class and those it extends in the order Python looks a
// name up; ok is false when one of them is not read.
func (l *pyLogin) lineage(c *pyClass, depth int) (out []*pyClass, ok bool) {
	if depth > 8 || c.Other {
		return nil, false
	}
	out = []*pyClass{c}
	for _, base := range c.bases {
		if base.Kind == "subscript" && base.Object != nil {
			base = *base.Object
		}
		b := l.named(c.file, base)
		if b.External && pyBases[fullName(b)] || b.File == "" && base.Name == "object" {
			continue
		}
		if b.External || b.File == "" || b.Syntax.Value.Kind != "class_definition" {
			return nil, false
		}
		next := l.classAt(b.File, b.Syntax.ClassScope)
		if next == nil {
			return nil, false
		}
		list, ok := l.lineage(next, depth+1)
		if !ok {
			return nil, false
		}
		out = append(out, list...)
	}
	// A class that two bases share stands after both.
	var kept []*pyClass
	for i, x := range out {
		later := false
		for _, y := range out[i+1:] {
			later = later || x.file == y.file && x.Scope == y.Scope
		}
		if !later {
			kept = append(kept, x)
		}
	}
	return kept, true
}

// classWay adds what a class-based route's class asks for before the method
// runs. receiver is the router the method is registered on. It reports a
// part that was not read.
func (l *pyLogin) classWay(way *logincheck.Way, method *logincheck.Function, methodScope int, receiver facts.RouteExpr) bool {
	fail := func() bool {
		way.AddReason(logincheck.CauseFunction, logincheck.Step{Name: method.Fn.Class, File: method.File, Line: method.Fn.Line, Place: logincheck.PlaceAnnotation}, "")
		return true
	}
	p := l.files[method.File].Python
	if p == nil || methodScope <= 0 || methodScope >= len(p.Scopes) {
		return fail()
	}
	c := l.classAt(method.File, p.Scopes[methodScope].Parent)
	if c == nil || len(c.Decorators) != 1 {
		return fail()
	}
	d := c.Decorators[0]
	if d.Kind != "call" || d.Object == nil || len(d.Args) == 0 || d.Args[0].Kind != "identifier" || receiver.Kind != "identifier" || d.Args[0].Name != receiver.Name {
		return fail()
	}
	b := l.named(c.file, *d.Object)
	if b.External && !cbvDecorators[fullName(b)] || !b.External && !l.injects(b) {
		return fail()
	}
	line, ok := l.lineage(c, 0)
	if !ok {
		return fail()
	}
	// The hint is that of the first class that annotates the name, the
	// value that of the first class that assigns it.
	var names []string
	type attr struct {
		hint, value *facts.LoginAttr
		hintIn, in  string
	}
	attrs := map[string]*attr{}
	for _, k := range line {
		for i := range k.Attributes {
			a := &k.Attributes[i]
			x := attrs[a.Name]
			if x == nil {
				x = &attr{}
				attrs[a.Name] = x
				names = append(names, a.Name)
			}
			if a.Annotated && x.hint == nil {
				x.hint, x.hintIn = a, k.file
			}
			if a.Value && x.value == nil {
				x.value, x.in = a, k.file
			}
		}
	}
	for _, name := range names {
		x := attrs[name]
		if x.hint == nil || strings.HasPrefix(name, "_") {
			// Without a type it is no dependency; one that starts with "_"
			// is none in every version of the decorator.
			if x.hint != nil && x.value != nil && x.value.Default != nil && l.security.marker(x.in, 0, *x.value.Default) == "depends" {
				fail()
			}
			continue
		}
		file, prm := x.hintIn, facts.PythonDependencyParameter{Name: name, Annotation: x.hint.Annotation, Span: x.hint.Span}
		if x.value == x.hint {
			prm.Default = x.hint.Default
		}
		ref, unknown := l.security.parameterDependency(file, 0, prm, "attribute "+name)
		if ref == nil && unknown == nil && x.value != nil && x.value != x.hint {
			file = x.in
			ref, unknown = l.security.parameterDependency(file, 0, facts.PythonDependencyParameter{Name: name, Default: x.value.Default, Span: x.value.Span}, "attribute "+name)
		}
		if unknown != nil {
			way.AddReason(logincheck.CauseFunction, logincheck.Step{Name: facts.CompactPython(unknown.Expression), File: file, Line: prm.Span.StartLine, Place: logincheck.PlaceDependency}, "")
			continue
		}
		if ref != nil {
			dep := l.dependency(*ref, map[string]bool{})
			at := prm.Span.StartLine
			if ref.span != nil {
				at = ref.span.StartLine
			}
			if dep.judged.Verdict == logincheck.Refuses {
				s := logincheck.Step{Name: dep.name, File: file, Line: at, Place: logincheck.PlaceDependency}
				if dep.defined != nil {
					s.Function, s.DefinedFile, s.DefinedLine = dep.defined.ID, dep.defined.File, dep.defined.Fn.Line
				}
				way.AddJudged(s, "LC-9", dep.judged)
				continue
			}
			l.add(way, dep, file, at, logincheck.PlaceDependency, false)
		}
	}
	// What the class's own constructor, properties and methods do with the
	// request is not followed: it can keep a route from "none seen", never
	// from a check above.
	return fail()
}

// injects reports a class decorator of the repository that does what the
// packages of cbvDecorators do: it reads the types of the class's attributes,
// sets the signature FastAPI reads and passes the class to Depends.
func (l *pyLogin) injects(b python.Binding) bool {
	if b.File == "" || b.Module != nil || b.Syntax.Value.Kind != "function_definition" {
		return false
	}
	s := l.files[b.File].Login
	if s == nil {
		return false
	}
	hints, signature, depends := false, false, false
	seen := map[int]bool{}
	var visit func(fn *facts.LoginFunction, depth int) bool
	visit = func(fn *facts.LoginFunction, depth int) bool {
		if depth > 6 || fn.Cut {
			return false
		}
		params := map[string]bool{}
		for _, p := range fn.Params {
			params[p.Name] = true
		}
		whole := true
		eachPython(fn.Body, func(x *facts.LoginExpr) {
			switch {
			case x.K == facts.LoginFunc && x.F >= 1 && x.F <= len(s.Functions):
				whole = visit(&s.Functions[x.F-1], depth+1) && whole
			case x.K == facts.LoginAssign && x.O != nil && x.O.K == facts.LoginMember && x.O.N == "__signature__":
				signature = true
			case x.K == facts.LoginCall && x.O != nil:
				t := l.modules.Callable(b.File, 0, x.O.Dotted())
				switch n := fullName(t); {
				case t.External && n == "typing.get_type_hints":
					hints = true
				case t.External && (n == "fastapi.Depends" || n == "fastapi.params.Depends"):
					depends = depends || len(x.A) == 1 && x.A[0].K == facts.LoginName && params[x.A[0].N]
				case !t.External && t.File == b.File && t.Syntax.Value.Kind == "function_definition" && !seen[t.Syntax.ClassScope]:
					seen[t.Syntax.ClassScope] = true
					if f := l.ofScope(t.File, t.Syntax.ClassScope, t.Identity); f != nil {
						whole = visit(f.Fn, depth+1) && whole
					}
				}
			}
		})
		return whole
	}
	f := l.ofScope(b.File, b.Syntax.ClassScope, b.Identity)
	return f != nil && visit(f.Fn, 0) && hints && signature && depends
}

// eachPython sees every expression of the statements.
func eachPython(list []facts.LoginStmt, f func(*facts.LoginExpr)) {
	var expr func(x *facts.LoginExpr)
	expr = func(x *facts.LoginExpr) {
		if x == nil {
			return
		}
		f(x)
		expr(x.O)
		for i := range x.A {
			expr(&x.A[i])
		}
	}
	for i := range list {
		expr(list[i].X)
		for j := range list[i].Xs {
			expr(&list[i].Xs[j])
		}
		eachPython(list[i].A, f)
		eachPython(list[i].B, f)
		eachPython(list[i].C, f)
	}
}

// subclassWay adds the dependencies that a router's own class gives it: a
// subclass of APIRouter whose constructor passes a literal list to
// super().__init__ (LC-9). They run on every way to the route.
func (l *pyLogin) subclassWay(way *logincheck.Way, file string, scope int, receiver facts.RouteExpr) {
	b := l.modules.Expression(file, scope, receiver)
	v := b.Syntax.Value
	if b.External || b.File == "" || v.Kind != "call" || v.Object == nil || !b.Syntax.Stable || b.Syntax.Count > 1 {
		return
	}
	t := l.modules.Expression(b.File, b.Scope, *v.Object)
	if t.External || t.File == "" || t.Syntax.Value.Kind != "class_definition" || len(t.Syntax.Bases) != 1 || !t.Syntax.Stable || t.Syntax.Count > 1 {
		return
	}
	if base := l.modules.Expression(t.File, 0, t.Syntax.Bases[0]); !base.External || fullName(base) != "fastapi.APIRouter" && fullName(base) != "fastapi.routing.APIRouter" {
		return
	}
	p, s := l.files[t.File].Python, l.files[t.File].Login
	if p == nil || s == nil || t.Syntax.ClassScope <= 0 || t.Syntax.ClassScope >= len(p.Scopes) {
		return
	}
	own := p.Scopes[t.Syntax.ClassScope].Bindings
	init, ok := own["__init__"]
	if !ok || len(own) != 1 || init.Count > 1 {
		// Another method may register routes in its own way.
		return
	}
	fn := l.ofScope(t.File, init.ClassScope, init.Identity)
	if fn == nil || fn.Fn.Cut || len(fn.Fn.Body) != 1 {
		return
	}
	x := fn.Fn.Body[0].X
	if x == nil || x.K != facts.LoginCall || x.O == nil || x.O.K != facts.LoginMember || x.O.N != "__init__" || x.O.O == nil || x.O.O.K != facts.LoginCall || x.O.O.O.Dotted() != "super" {
		return
	}
	for i := range x.A {
		if i >= len(x.Keys) || x.Keys[i] != "dependencies" || x.A[i].K != facts.LoginList {
			continue
		}
		for j := range x.A[i].A {
			d := &x.A[i].A[j]
			if d.K != facts.LoginCall || d.O == nil || len(d.A) != 1 || d.A[0].Dotted() == "" {
				continue
			}
			if m := l.modules.Callable(t.File, 0, d.O.Dotted()); !m.External || fullName(m) != "fastapi.Depends" && fullName(m) != "fastapi.Security" {
				continue
			}
			name := d.A[0].Dotted()
			dep := l.bound(l.modules.Callable(t.File, 0, name), map[string]bool{})
			if dep.judged.Verdict != logincheck.Refuses {
				continue
			}
			step := logincheck.Step{Name: name, File: t.File, Line: fn.Fn.Body[0].L, Place: logincheck.PlaceRouter}
			if dep.defined != nil {
				step.Function, step.DefinedFile, step.DefinedLine = dep.defined.ID, dep.defined.File, dep.defined.Fn.Line
			}
			way.AddJudged(step, "LC-9", dep.judged)
		}
	}
}

// bound is the dependency a resolved function name stands for.
func (l *pyLogin) bound(b python.Binding, active map[string]bool) pyDep {
	if at := l.replaced(b); at != "" {
		return undecided(logincheck.CauseOverride, at)
	}
	if b.External || b.File == "" || b.Module != nil || b.Syntax.Value.Kind != "function_definition" {
		return undecided(logincheck.CauseFunction, "")
	}
	return l.function(b.File, b.Syntax.ClassScope, b.Identity, active)
}
