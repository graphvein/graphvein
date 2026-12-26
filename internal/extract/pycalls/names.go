package pycalls

import (
	"net/url"
	"path"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/identity"
	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/python"
)

// fileState is one file's syntax with the resolver.
type fileState struct {
	file    string
	p       *facts.PythonFacts
	modules *python.ModuleResolver
	// values maps scope and name to the name's recorded assignments.
	values map[scopeName][]facts.PythonOutboundValue
	// attributes maps class scope and attribute name to the method
	// assignments of `self.<name>`.
	attributes map[scopeName][]attributeValue
}

type scopeName struct {
	scope int
	name  string
}

type attributeValue struct {
	facts.PythonOutboundAttribute
	method string
}

// nameValue is one value a name may take.
type nameValue struct {
	value  facts.RouteExpr
	scope  int
	branch branchRef
}

func newFileState(file string, p *facts.PythonFacts, modules *python.ModuleResolver) *fileState {
	f := &fileState{file: file, p: p, modules: modules, values: map[scopeName][]facts.PythonOutboundValue{}, attributes: map[scopeName][]attributeValue{}}
	if p.Outbound == nil {
		// A file without outbound syntax (a declared helper's call site):
		// its names have no recorded value.
		return f
	}
	for _, v := range p.Outbound.Values {
		k := scopeName{v.Scope, v.Name}
		f.values[k] = append(f.values[k], v)
	}
	for _, a := range p.Outbound.Attributes {
		if a.Scope <= 0 || a.Scope >= len(p.Scopes) {
			continue
		}
		s := p.Scopes[a.Scope]
		if len(s.Parameters) == 0 || s.Parameters[0] != a.Receiver || s.Parent < 0 || s.Parent >= len(p.Scopes) || !p.Scopes[s.Parent].Class {
			continue
		}
		method := s.Name
		if i := strings.LastIndex(method, "."); i >= 0 {
			method = method[i+1:]
		}
		k := scopeName{s.Parent, a.Name}
		f.attributes[k] = append(f.attributes[k], attributeValue{a, method})
	}
	return f
}

// definingScope finds the scope whose bindings hold name, as Python's
// lexical lookup does (class scopes are skipped from inner functions).
func (f *fileState) definingScope(name string, scope int) (int, facts.PythonBinding, bool) {
	initial := scope
	for scope >= 0 && scope < len(f.p.Scopes) {
		s := f.p.Scopes[scope]
		if scope != initial && s.Class {
			scope = s.Parent
			continue
		}
		if b, ok := s.Bindings[name]; ok {
			return scope, b, true
		}
		scope = s.Parent
	}
	return 0, facts.PythonBinding{}, false
}

// nameValues returns the values a local or module name may take: its one
// unconditional assignment, or one assignment per arm of one if chain or
// literal match (and no other binding). ok is false for a parameter, an
// import, a name bound otherwise or more than once.
func (f *fileState) nameValues(name string, scope int) ([]nameValue, bool) {
	at, b, found := f.definingScope(name, scope)
	if !found || b.Import != nil {
		return nil, false
	}
	vals := f.values[scopeName{at, name}]
	if len(vals) == 0 || b.Count != len(vals) {
		return nil, false
	}
	if len(vals) == 1 && !vals[0].Conditional {
		if !b.Stable && !vals[0].With {
			return nil, false
		}
		return []nameValue{{value: vals[0].Value, scope: at}}, true
	}
	arms := map[int]bool{}
	for _, v := range vals {
		if v.Branch == 0 || v.Branch != vals[0].Branch || arms[v.Arm] || v.With {
			return nil, false
		}
		arms[v.Arm] = true
	}
	var out []nameValue
	for _, v := range vals {
		out = append(out, nameValue{value: v.Value, scope: at, branch: branchRef{file: f.file, line: v.Line, name: name}})
	}
	return out, true
}

// parameterOf reports a name that is a parameter of the function scope
// that defines it, with the function's name and scope.
func (f *fileState) parameterOf(name string, scope int) (string, int, bool) {
	at, b, found := f.definingScope(name, scope)
	if !found || b.Import != nil || at <= 0 || f.p.Scopes[at].Class {
		return "", 0, false
	}
	for _, p := range f.p.Scopes[at].Parameters {
		if p == name {
			return f.p.Scopes[at].Name, at, true
		}
	}
	return "", 0, false
}

// functionIdentity is the node identity of the function a scope is the
// body of: the binding of its definition in the enclosing scope, bound
// once; "" for the module, a class, or a name bound more than once.
func (f *fileState) functionIdentity(scope int) string {
	return scopeIdentity(f.p, scope)
}

func scopeIdentity(p *facts.PythonFacts, scope int) string {
	if p == nil || scope <= 0 || scope >= len(p.Scopes) || p.Scopes[scope].Class {
		return ""
	}
	parent := p.Scopes[scope].Parent
	if parent < 0 || parent >= len(p.Scopes) {
		return ""
	}
	for _, b := range p.Scopes[parent].Bindings {
		if b.ClassScope == scope && b.Value.Kind == "function_definition" {
			if b.Count > 1 || b.Identity == "" {
				return ""
			}
			return b.Identity
		}
	}
	return ""
}

// attributeValue returns the one value of `self.<name>` in the class of a
// method scope: one assignment, in __init__, unconditional (row OB-PY2).
func (f *fileState) attributeOf(receiver facts.RouteExpr, scope int) (facts.RouteExpr, int, bool) {
	if receiver.Kind != "attribute" || receiver.Object == nil || receiver.Object.Kind != "identifier" || scope <= 0 || scope >= len(f.p.Scopes) {
		return facts.RouteExpr{}, 0, false
	}
	s := f.p.Scopes[scope]
	if len(s.Parameters) == 0 || s.Parameters[0] != receiver.Object.Name || s.Parent < 0 || !f.p.Scopes[s.Parent].Class {
		return facts.RouteExpr{}, 0, false
	}
	if b := s.Bindings[receiver.Object.Name]; b.Count != 1 {
		return facts.RouteExpr{}, 0, false
	}
	vals := f.attributes[scopeName{s.Parent, receiver.Name}]
	if len(vals) != 1 || vals[0].method != "__init__" || vals[0].Conditional {
		return facts.RouteExpr{}, 0, false
	}
	return vals[0].Value, vals[0].Scope, true
}

// external returns the full dotted name an expression resolves to when the
// Python resolver proves it is an external module's member ("" otherwise).
func (f *fileState) external(e facts.RouteExpr, scope int) string {
	if e.Kind != "identifier" && e.Kind != "attribute" {
		return ""
	}
	b := f.modules.Expression(f.file, scope, stripped(e))
	if !b.External {
		return ""
	}
	if b.Name == "" {
		return b.File
	}
	return b.File + "." + b.Name
}

// stripped is a name or attribute chain with only the fields the resolver
// reads.
func stripped(e facts.RouteExpr) facts.RouteExpr {
	out := facts.RouteExpr{Kind: e.Kind, Name: e.Name, Offset: e.Offset}
	if e.Object != nil {
		o := stripped(*e.Object)
		out.Object = &o
	}
	return out
}

// envRead reads an OB-E1 or OB-E2 form: os.environ["X"],
// os.environ.get("X"[, d]), os.getenv("X"[, d]), with os the standard
// module, and `a or "d"`, `a if c else "d"` of such a read.
func (f *fileState) envRead(e facts.RouteExpr, scope int) (hole, bool) {
	switch e.Kind {
	case "subscript":
		if e.Object == nil || len(e.Args) != 1 || e.Args[0].Kind != "literal" || f.external(*e.Object, scope) != "os.environ" {
			return hole{}, false
		}
		return hole{env: e.Args[0].Name, form: outbound.EnvPythonSubscript, text: textOf(e)}, true
	case "call":
		if e.Object == nil || len(e.Keywords()) > 0 || len(e.Args) == 0 || len(e.Args) > 2 || e.Args[0].Kind != "literal" {
			return hole{}, false
		}
		form := ""
		switch f.external(*e.Object, scope) {
		case "os.getenv":
			form = outbound.EnvPythonGetenv
		case "os.environ.get":
			form = outbound.EnvPythonGet
		default:
			return hole{}, false
		}
		h := hole{env: e.Args[0].Name, form: form, text: textOf(e)}
		if len(e.Args) == 2 {
			d, ok := f.literalString(e.Args[1], scope)
			if !ok {
				return hole{}, false
			}
			h.def, h.hasDefault = d, true
		}
		return h, true
	case "boolean_operator":
		parts := e.Parts()
		if e.Operator() != "or" || len(parts) != 2 {
			return hole{}, false
		}
		h, ok := f.envRead(parts[0], scope)
		if !ok {
			return hole{}, false
		}
		d, ok := f.literalString(parts[1], scope)
		if !ok {
			return hole{}, false
		}
		h.def, h.hasDefault, h.form, h.text = d, true, outbound.EnvPythonOr, textOf(e)
		return h, true
	case "conditional_expression":
		parts := e.Parts()
		if len(parts) != 3 {
			return hole{}, false
		}
		h, ok := f.envRead(parts[0], scope)
		if !ok {
			return hole{}, false
		}
		d, ok := f.literalString(parts[2], scope)
		if !ok {
			return hole{}, false
		}
		h.def, h.hasDefault, h.form, h.text = d, true, outbound.EnvPythonConditional, textOf(e)
		return h, true
	}
	return hole{}, false
}

// literalString is a string literal, directly or through one name bound
// once to one.
func (f *fileState) literalString(e facts.RouteExpr, scope int) (string, bool) {
	if e.Kind == "literal" {
		return e.Name, true
	}
	if e.Kind == "identifier" {
		vals, ok := f.nameValues(e.Name, scope)
		if ok && len(vals) == 1 && vals[0].value.Kind == "literal" {
			return vals[0].value.Name, true
		}
	}
	return "", false
}

func (f *fileState) isUrljoin(e facts.RouteExpr, scope int) bool {
	return e.Object != nil && f.external(*e.Object, scope) == "urllib.parse.urljoin"
}

// joinURL is CPython's urllib.parse.urljoin for an absolute http(s) base
// and a reference without query or fragment (checked by the urljoin
// oracle); other shapes are not read.
func joinURL(base, ref string) (string, bool) {
	if strings.ContainsAny(base+ref, "?#\\") {
		return "", false
	}
	b, err := url.Parse(base)
	if err != nil || (b.Scheme != "http" && b.Scheme != "https") || b.Host == "" || b.User != nil {
		return "", false
	}
	r, err := url.Parse(ref)
	if err != nil {
		return "", false
	}
	if r.Scheme != "" && r.Scheme != "http" && r.Scheme != "https" {
		return "", false
	}
	if ref == "" {
		return base, true
	}
	return b.ResolveReference(r).String(), true
}

// listenDefaults are the ports the read listen calls use when none is
// given (row LP-1).
var listenDefaults = map[string]string{"uvicorn.run": "8000", "aiohttp.web.run_app": "8080", "flask.run": "5000"}

// listeners reads the file's listen calls (row LP-1): uvicorn.run,
// aiohttp.web.run_app and the run method of a flask.Flask application
// bound once, with a literal port, a name bound once to one, the literal
// default of an environment read (int(os.getenv("PORT", "8001"))), or
// the library's default.
func (f *fileState) listeners() []contract.Node {
	var out []contract.Node
	for _, c := range f.p.Outbound.Calls {
		e := c.Expression
		if e.Object == nil {
			continue
		}
		head := f.external(*e.Object, c.Scope)
		portIndex := -1
		switch head {
		case "uvicorn.run":
		case "aiohttp.web.run_app":
		default:
			if e.Object.Kind != "attribute" || e.Object.Name != "run" || e.Object.Object == nil || e.Object.Object.Kind != "identifier" {
				continue
			}
			vals, ok := f.nameValues(e.Object.Object.Name, c.Scope)
			if !ok || len(vals) != 1 || vals[0].value.Kind != "call" || vals[0].value.Object == nil || f.external(*vals[0].value.Object, vals[0].scope) != "flask.Flask" {
				continue
			}
			head, portIndex = "flask.run", 1
		}
		port, detail, env := listenDefaults[head], head+" default port", ""
		arg, given := argument(e, portIndex, "port")
		if portIndex < 0 {
			arg, given = argument(e, 99, "port")
		}
		if given {
			p, d, x, ok := f.portValue(arg, c.Scope)
			if !ok {
				continue
			}
			port, detail, env = p, head+d, x
		}
		tag("LP-1")
		out = append(out, identity.CodeListener(f.file, c.Span.StartLine, port, path.Dir(f.file), env, detail+" in "+f.file))
	}
	return out
}

// portValue reads a listen port argument.
func (f *fileState) portValue(e facts.RouteExpr, scope int) (port, detail, env string, ok bool) {
	switch e.Kind {
	case "integer":
		return e.Name, " port=" + e.Name, "", true
	case "identifier":
		vals, ok := f.nameValues(e.Name, scope)
		if ok && len(vals) == 1 {
			return f.portValue(vals[0].value, vals[0].scope)
		}
	case "call":
		if e.Object != nil && e.Object.Kind == "identifier" && e.Object.Name == "int" && len(e.Args) == 1 {
			if h, ok := f.envRead(e.Args[0], scope); ok && h.hasDefault && isDigits(h.def) {
				return h.def, " port (the default of " + h.env + ")", h.env, true
			}
		}
	}
	return "", "", "", false
}
