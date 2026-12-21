package routes

import (
	"fmt"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/python"
	"github.com/graphvein/graphvein/internal/testscope"
)

type helperInstance struct {
	file, context string
	scope         int
	// callFile and callScope are where the bound call is (row FP-1 reads
	// whether it is a start position).
	callFile    string
	callScope   int
	bindings    map[string]pythonObject
	conditional bool
	scopeLabel  testscope.Scope
}

func helperKey(file string, scope int) string { return fmt.Sprintf("%s:%d", file, scope) }

func (r *fastapiResolver) helperInstances(files map[string]facts.Facts) (instances, registrationOnly map[string][]helperInstance) {
	instances = map[string][]helperInstance{}
	registrationOnly = map[string][]helperInstance{}
	for _, file := range facts.Paths(files) {
		p := files[file].Python
		if p == nil {
			continue
		}
		for _, c := range p.HelperCalls {
			e := c.Expression
			if e.Object == nil {
				continue
			}
			b := r.modules.Callable(file, c.Scope, facts.CompactPython(e.Object.Text))
			if b.External || b.Scope != 0 || b.Syntax.Count != 1 {
				continue
			}
			data := files[b.File].Python
			at := b.Syntax.ClassScope
			if data == nil || at <= 0 || at >= len(data.Scopes) {
				continue
			}
			h := data.Scopes[at].Helper
			if h == nil || h.Identity != b.Identity || h.Async && !c.Awaited {
				continue
			}
			arguments, valid := python.BindHelperArguments(h.Parameters, e)
			if !valid {
				continue
			}
			instance := helperInstance{file: b.File, scope: at, context: fmt.Sprintf("%s:%d", file, e.Offset), bindings: map[string]pythonObject{}, conditional: c.Conditional, callFile: file, callScope: c.Scope}
			instance.scopeLabel = chainScope(testscope.Classify(file, r.rules), testscope.Classify(b.File, r.rules))
			for _, param := range h.Parameters {
				a, supplied := arguments[param.Name]
				if !supplied {
					continue
				}
				if enclosingParameter(p, c.Scope, a) {
					continue
				}
				// No active helper context exists here. An enclosing parameter
				// therefore remains unresolved, enforcing the one-level bound.
				o := r.object(file, c.Scope, a, map[string]bool{})
				if o.kind != "" {
					instance.bindings[param.Name] = o
				}
			}
			if len(instance.bindings) > 0 {
				key := helperKey(b.File, at)
				if h.RegistrationsOnly {
					// Row FP-1: such a function's calls bind its
					// registrations' receiver only; for everything else
					// it stays a plain function body (T092).
					registrationOnly[key] = append(registrationOnly[key], instance)
				} else {
					instances[key] = append(instances[key], instance)
				}
			}
		}
	}
	return instances, registrationOnly
}

func enclosingParameter(p *facts.PythonFacts, scope int, e facts.RouteExpr) bool {
	if e.Kind != "identifier" {
		return false
	}
	for scope > 0 {
		s := p.Scopes[scope]
		for _, name := range s.Parameters {
			if name == e.Name {
				return true
			}
		}
		if _, local := s.Bindings[e.Name]; local {
			return false
		}
		scope = s.Parent
	}
	return false
}

func helperParameterMount(p *facts.PythonFacts, route facts.PythonRoute) bool {
	c := route.Call
	if c.Method != "include_router" && c.Method != "mount" {
		return false
	}
	h := p.Scopes[c.Scope].Helper
	if h == nil {
		return false
	}
	target, _ := argument(route.Expression, "router", 0)
	if c.Method == "mount" {
		target, _ = argument(route.Expression, "app", 1)
	}
	for _, param := range h.Parameters {
		if c.Receiver.Kind == "identifier" && c.Receiver.Name == param.Name || target.Kind == "identifier" && target.Name == param.Name {
			return true
		}
	}
	return false
}

type fastapiPathEntry struct {
	pathEntry
	TrailingSlash bool `json:"trailing_slash,omitempty"`
}

type fastapiPathKey struct {
	template string
	slash    bool
}

// websocketMethod reports a websocket registration: Starlette's and
// FastAPI's websocket decorators and methods (row FP-3).
func websocketMethod(method string) bool {
	switch method {
	case "websocket", "websocket_route", "add_api_websocket_route", "add_websocket_route":
		return true
	}
	return false
}

// parameterReceiver is the enclosing function's parameter a registration's
// receiver names, or "" (rows FP-1 and FP-2).
func parameterReceiver(p *facts.PythonFacts, c facts.RouteCall) string {
	if c.Receiver.Kind != "identifier" || c.Scope <= 0 || c.Scope >= len(p.Scopes) {
		return ""
	}
	for _, name := range p.Scopes[c.Scope].Parameters {
		if name == c.Receiver.Name {
			return name
		}
	}
	return ""
}

// helperRegistration is the one helper instance through which a
// registration on a helper's parameter is read (row FP-1): the helper has
// exactly one bound call, unconditional, in a start position (module level
// or a started function's own body), binding the parameter to a read app
// or router that no router factory copies. The reason says why not
// otherwise.
func (r *fastapiResolver) helperRegistration(p *facts.PythonFacts, file string, c facts.RouteCall, param string, instances map[string][]helperInstance) (helperInstance, string) {
	h := p.Scopes[c.Scope].Helper
	if h == nil {
		return helperInstance{}, "not a module-level helper ADR 0019 binds"
	}
	resolved := instances[helperKey(file, c.Scope)]
	if h.RegistrationsOnly {
		resolved = r.registrationHelpers[helperKey(file, c.Scope)]
	}
	var bound []helperInstance
	for _, in := range resolved {
		if _, ok := in.bindings[param]; ok {
			bound = append(bound, in)
		}
	}
	switch {
	case len(bound) == 0:
		return helperInstance{}, "no call binds it to a read app or router"
	case len(bound) > 1:
		return helperInstance{}, fmt.Sprintf("%d calls bind it: one route per call is not modelled", len(bound))
	}
	in := bound[0]
	if in.conditional {
		return helperInstance{}, "its one bound call is conditional"
	}
	if in.callScope != 0 && !r.started[helperKey(in.callFile, in.callScope)] {
		return helperInstance{}, "its one bound call is in a function no start runs"
	}
	return in, ""
}
