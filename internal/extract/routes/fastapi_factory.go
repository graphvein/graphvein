package routes

import (
	"fmt"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/python"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Router factories (T083, ADR 0096; docs/extract/routes.md "Router
// factories", rows FR-1..FR-5): `X.include_router(F(args))` with F a
// module-level function that builds one APIRouter, registers on it and
// returns it. Each such include is one instance of F's router: a copy of
// the router object (key suffixed per include, baseKey the router), so
// its routes compose through the include exactly as a module-level
// router's do, and every instance's chain is merged on the registration's
// route node.

// frState is a fold of row FR-4: no path, unconditional, or conditional.
type frState int

const (
	frTrue frState = iota
	frFalse
	frUnknown
)

// frInstance is one FR-2 instance of a factory.
type frInstance struct {
	factory *facts.PythonFactory
	// file is the factory's file; arguments the bound call arguments.
	file      string
	arguments map[string]facts.RouteExpr
	// prefix is the router's own prefix at this instance (row FR-3).
	prefix fastapiPrefix
	// The include call, for the hop of an unresolvable FR-3 argument.
	callFile, function, text string
	callSpan                 contract.Span
}

// truth reads one FR-4 operand: a parameter bound to True, False or None,
// supplied or defaulted. Anything else is unknown (known false).
func (in *frInstance) truth(name string) (value, known bool) {
	for _, p := range in.factory.Parameters {
		if p.Name != name {
			continue
		}
		if p.Blocked || p.Kind == "varargs" || p.Kind == "kwargs" {
			return false, false
		}
		e, supplied := in.arguments[name]
		if !supplied {
			e = in.factory.Defaults[name]
		}
		switch e.Kind {
		case "true":
			return true, true
		case "false", "none":
			return false, true
		}
		return false, false
	}
	return false, false
}

// fold evaluates a reduced condition by Python truthiness.
func (in *frInstance) fold(c facts.PythonFactoryCond) (value, known bool) {
	switch c.Op {
	case "true":
		return true, true
	case "false", "none":
		return false, true
	case "name":
		return in.truth(c.Name)
	case "not":
		if len(c.Args) == 1 {
			v, k := in.fold(c.Args[0])
			return !v, k
		}
	case "and", "or":
		if len(c.Args) == 2 {
			lv, lk := in.fold(c.Args[0])
			rv, rk := in.fold(c.Args[1])
			// A known-false and operand makes the whole false; a
			// known-true or operand makes it true.
			short := c.Op == "or"
			if lk && lv == short || rk && rv == short {
				return short, true
			}
			if lk && rk {
				return !short, true
			}
		}
	}
	return false, false
}

// at folds every own `if` of the factory around offset: false when one
// folds false, unknown when one cannot be folded (an elif/else chain, an
// unknown condition) or a loop, match arm or try part encloses offset
// (T092), true otherwise. inIf reports whether any if or such part
// encloses it.
func (in *frInstance) at(offset int) (state frState, inIf bool) {
	state = frTrue
	for _, s := range in.factory.Blocks {
		if offset >= s.Start && offset < s.End {
			state, inIf = frUnknown, true
		}
	}
	for _, s := range in.factory.Ifs {
		if offset < s.Start || offset >= s.End {
			continue
		}
		inIf = true
		if s.Chain || offset < s.BodyStart || offset >= s.BodyEnd {
			state = frUnknown
			continue
		}
		v, known := in.fold(s.Condition)
		switch {
		case known && !v:
			return frFalse, true
		case !known:
			state = frUnknown
		}
	}
	return state, inIf
}

// factoryInstance reads `include_router(F(args))` (row FR-2). It returns
// the instance's router object, or an empty object when the call is not a
// factory instance (the include then stays as it is today: FR-D).
func (r *fastapiResolver) factoryInstance(file string, p *facts.PythonFacts, c facts.RouteCall, call facts.RouteExpr, includePrefix facts.RouteExpr, helperContext bool) pythonObject {
	if call.Kind != "call" || call.Object == nil || call.Object.Kind != "identifier" && call.Object.Kind != "attribute" {
		return pythonObject{}
	}
	b := r.modules.Callable(file, c.Scope, facts.CompactPython(call.Object.Text))
	star := false
	if b.File == "" && !b.External && b.Module == nil && call.Object.Kind == "identifier" && c.Scope == 0 {
		// A factory a star import binds (T096).
		b = r.modules.StarImport(file, call.Object.Name, c.Span.StartLine)
		star = b.File != ""
	}
	if b.File == "" || b.External {
		return pythonObject{}
	}
	data := r.files[b.File].Python
	at := b.Syntax.ClassScope
	if data == nil || at <= 0 || at >= len(data.Scopes) {
		return pythonObject{}
	}
	f := data.Scopes[at].Factory
	if f == nil || f.Identity != b.Identity {
		return pythonObject{}
	}
	if star {
		frTag("FR-2/star")
	}
	if helperContext || p.Scopes[c.Scope].Helper != nil {
		frTag("FR-2/helper-context")
		return pythonObject{}
	}
	if b.Scope != 0 || b.Syntax.Count != 1 {
		frTag("FR-2/ambiguous")
		return pythonObject{}
	}
	binding := data.Scopes[at].Bindings[f.Router]
	if binding.Count != 1 {
		frTag("FR-1/rebound")
		return pythonObject{}
	}
	switch {
	case f.Async:
		frTag("FR-1/async")
		return pythonObject{}
	case f.Generator:
		frTag("FR-1/generator")
		return pythonObject{}
	case f.Returns != 1:
		frTag("FR-1/return")
		return pythonObject{}
	case f.References != "":
		frTag("FR-1/reference")
		return pythonObject{}
	}
	// r's one binding must itself be the APIRouter(...) call: a binding
	// that only reaches a router (an attribute, an import, a module-level
	// router, another call) is shared by every include (T092).
	ctor := binding.Value
	if r.constructorKind(b.File, at, ctor) == "router" && positionalArgument(ctor) {
		frTag("FR-1/positional")
		return pythonObject{}
	}
	r.peek = true
	o := pythonObject{}
	if ctor.Kind == "call" {
		o = r.object(b.File, at, ctor, map[string]bool{})
	}
	others := 0
	for name := range data.Scopes[at].Bindings {
		if name != f.Router && r.object(b.File, at, facts.RouteExpr{Kind: "identifier", Name: name, Text: name}, map[string]bool{}).kind != "" {
			others++
		}
	}
	r.peek = false
	if o.kind != "router" {
		frTag("FR-1/not-router")
		return pythonObject{}
	}
	if others > 0 {
		frTag("FR-1/two-routers")
		return pythonObject{}
	}
	for _, a := range ctor.Args {
		if a.Kind == "list_splat" {
			frTag("FR-1/unpack")
			return pythonObject{}
		}
	}
	for _, kw := range ctor.Keywords() {
		if kw.Name == "" {
			frTag("FR-1/unpack")
			return pythonObject{}
		}
	}
	arguments, valid := python.BindHelperArguments(f.Parameters, call)
	if !valid {
		frTag("FR-2/binding")
		return pythonObject{}
	}
	in := &frInstance{factory: f, file: b.File, arguments: arguments, callFile: file, function: pythonScopeName(p, c.Scope), callSpan: c.Span}
	for _, use := range f.Uses {
		if state, _ := in.at(use); state != frFalse {
			frTag("FR-1/call-use")
			return pythonObject{}
		}
	}
	for _, raise := range f.Raises {
		if state, _ := in.at(raise); state != frFalse {
			frTag("FR-1/raise")
			return pythonObject{}
		}
	}
	for _, assert := range f.Asserts {
		if state, _ := in.at(assert); state != frFalse {
			frTag("FR-1/assert")
			return pythonObject{}
		}
	}
	// The router's own prefix (row FR-3).
	in.prefix = fastapiPrefix{resolution: "literal", valid: true}
	if e, present := keyword(ctor, "prefix"); present {
		param := -1
		if e.Kind == "identifier" {
			for i, pa := range f.Parameters {
				if pa.Name == e.Name {
					param = i
				}
			}
		}
		switch {
		case param >= 0 && f.Parameters[param].Blocked:
			frTag("FR-3/rebound")
			return pythonObject{}
		case param >= 0:
			if a, supplied := arguments[e.Name]; supplied {
				value, resolution, ok := r.modules.Prefix(file, c.Scope, a)
				if ok && (resolution == "literal" || resolution == "constant") {
					frTag("FR-3/supplied")
					in.prefix = fastapiPrefix{text: value, resolution: resolution, valid: true}
				} else {
					// A hop in unresolved_mounts (row UP-6).
					frTag("FR-3/hop")
					in.prefix = fastapiPrefix{}
					in.text = fmt.Sprintf("%s(%s=%s)", facts.CompactPython(call.Object.Text), e.Name, facts.CompactPython(a.Text))
				}
			} else if d, ok := f.Defaults[e.Name]; ok && d.Kind == "literal" {
				frTag("FR-3/default")
				in.prefix = fastapiPrefix{text: d.Name, resolution: "literal", valid: true}
			} else {
				frTag("FR-3/non-literal-default")
				return pythonObject{}
			}
		case e.Kind == "identifier" && localLiteral(f, data.Scopes[at].Bindings[e.Name], e.Name, ctor.Offset):
			// A local literal bound once before the call (T096).
			frTag("FR-3/local")
			in.prefix = fastapiPrefix{text: f.Locals[e.Name].Value, resolution: "literal", valid: true}
		default:
			// A prefix that is not a bare parameter is read as any
			// router's; one no rule reads (an f-string over a
			// parameter) goes to D.
			value, resolution, ok := r.modules.Prefix(b.File, at, e)
			if !ok {
				frTag("FR-3/other-prefix")
				return pythonObject{}
			}
			in.prefix = fastapiPrefix{text: value, resolution: resolution, valid: true}
		}
	}
	if v := in.prefix.text; in.prefix.valid && v != "" && (!strings.HasPrefix(v, "/") || strings.HasSuffix(v, "/")) {
		// APIRouter asserts a non-empty prefix starts with "/" and does
		// not end with one: the factory call raises.
		frTag("FR-3/assert")
		return pythonObject{}
	}
	if include, _, ok := r.modules.Prefix(file, c.Scope, includePrefix); ok && include == "" && in.prefix.valid && in.prefix.text == "" {
		// include_router without a prefix raises when a route's router
		// prefix and pattern are both empty.
		for _, route := range data.Routes {
			rc := route.Call
			if !route.Decorator || rc.Scope != at || rc.Receiver.Kind != "identifier" || rc.Receiver.Name != f.Router {
				continue
			}
			if pattern, found := argument(route.Expression, "path", 0); found && pattern.Kind == "literal" && pattern.Name == "" {
				if state, _ := in.at(route.Expression.Offset); state != frFalse {
					frTag("FR-2/empty-path")
					return pythonObject{}
				}
			}
		}
	}
	frTag("FR-2/instance")
	inst := o
	inst.baseKey = o.key
	inst.key = fmt.Sprintf("%s:fr:%s:%d", o.key, file, call.Offset)
	inst.hasPrefix = false
	inst.scopeLabel = chainScope(o.scopeLabel, testscope.Classify(file, r.rules))
	inst.factory = in
	r.objects[inst.key] = inst
	return inst
}

// localLiteral reports that name is a local literal of factory f (row
// FR-3, T096): a direct statement of the body binds it to a string literal
// before the APIRouter(...) call at ctorOffset, and nothing else in the
// body's scope binds it (one unconditional binding outside a try body).
func localLiteral(f *facts.PythonFactory, b facts.PythonBinding, name string, ctorOffset int) bool {
	local, ok := f.Locals[name]
	return ok && local.Offset < ctorOffset && b.Count == 1 && b.Stable && !b.Guarded && b.Import == nil && b.Value.Kind == "literal" && b.Value.Name == local.Value
}

// factoryFold is the FR-4 fold of a registration at offset for the
// objects below one registration: false-folded instances are left out,
// unknown ones are returned so their paths become conditional.
func (r *fastapiResolver) factoryFold(key string, reg facts.PythonRoute) (frState, bool) {
	in := r.objects[key].factory
	if in == nil {
		return frTrue, false
	}
	state, inIf := in.at(reg.Expression.Offset)
	if inIf {
		switch state {
		case frFalse:
			frTag("FR-4/false")
		case frTrue:
			frTag("FR-4/true")
		default:
			frTag("FR-4/unknown")
		}
	}
	return state, true
}

// factoryHop is the hop of an instance whose FR-3 argument no rule reads.
func factoryHop(sites map[string]*mountHop, o pythonObject) *mountHop {
	in := o.factory
	site := "fr:" + o.key
	if h := sites[site]; h != nil {
		return h
	}
	h := &mountHop{file: in.callFile, function: in.function, text: in.text, full: in.text, span: in.callSpan, reason: "route_prefix_unresolved", form: upFormOwnPrefix}
	sites[site] = h
	return h
}
