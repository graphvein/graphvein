package routes

import (
	"fmt"
	"slices"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/python"
	"github.com/graphvein/graphvein/internal/testscope"
)

type helperInstance struct {
	file, context string
	scope         int
	// callFile and callScope are where the bound call is (row FP-1 reads
	// whether it is a start position).
	callFile   string
	callScope  int
	callOffset int
	// outer are the calls that run the calling body, when it is a helper
	// too (nestedInstances), innermost first.
	outer [helperDepth - 1]entryCall
	// callContext is the run of the calling body.
	callContext string
	// guarded marks a run called in a try body, and exits are the calling
	// bodies that may have returned before the call (fastapiShadow).
	guarded     bool
	exits       []entryCall
	bindings    map[string]pythonObject
	conditional bool
	scopeLabel  testscope.Scope
}

// helperSite is where the call syntax adds an entry, read in the helper
// instance in (zero outside a helper).
func helperSite(file string, syntax facts.PythonRoute, in helperInstance) entrySite {
	c := syntax.Call
	return entrySite{file: file, domain: c.Scope, context: in.context, line: c.Span.StartLine, column: c.Span.StartColumn, offset: syntax.Expression.Offset, calls: in.calls()}
}

// calls are the calls that run the instance, innermost first.
func (in helperInstance) calls() [helperDepth]entryCall {
	var out [helperDepth]entryCall
	out[0] = entryCall{in.callFile, in.callScope, in.callContext, in.callOffset}
	copy(out[1:], in.outer[:])
	return out
}

// nestedInstances are the runs of functions two to helperDepth calls below
// a call that passes a read app or router: each call names the function
// directly and passes the parameter on. Only their mounts are read, for the
// order of an app's entries (route_shadowed): a route or an include below
// two helpers composes no path (ADR 0019).
func (r *fastapiResolver) nestedInstances(files map[string]facts.Facts) map[string][]helperInstance {
	mounts := map[string]bool{}
	for file, f := range files {
		if f.Python == nil {
			continue
		}
		for _, syntax := range f.Python.Routes {
			if syntax.Call.Method == "mount" && syntax.Call.Scope > 0 && parameterReceiver(f.Python, syntax.Call) != "" {
				mounts[helperKey(file, syntax.Call.Scope)] = true
			}
		}
	}
	out := map[string][]helperInstance{}
	if len(mounts) == 0 {
		return out
	}
	// calls are the direct calls of module-level functions, by calling
	// body; reaches tells whether a body leads to a mount.
	type call struct {
		file  string
		scope int
		at    facts.PythonHelperCall
	}
	calls := map[string][]call{}
	for _, file := range facts.Paths(files) {
		p := files[file].Python
		if p == nil {
			continue
		}
		for _, c := range p.HelperCalls {
			if c.Expression.Object == nil {
				continue
			}
			b := r.modules.Callable(file, c.Scope, facts.CompactPython(c.Expression.Object.Text))
			at := b.Syntax.ClassScope
			if b.External || b.Scope != 0 || b.Syntax.Count != 1 || files[b.File].Python == nil || at <= 0 || at >= len(files[b.File].Python.Scopes) || files[b.File].Python.Scopes[at].Class {
				continue
			}
			key := helperKey(file, c.Scope)
			calls[key] = append(calls[key], call{b.File, at, c})
		}
	}
	var reaches func(key string, depth int) bool
	reaches = func(key string, depth int) bool {
		if mounts[key] {
			return true
		}
		if depth >= helperDepth {
			return false
		}
		for _, c := range calls[key] {
			if reaches(helperKey(c.file, c.scope), depth+1) {
				return true
			}
		}
		return false
	}
	var visit func(from string, file string, scope int, in helperInstance, seen []string, depth int)
	visit = func(from string, file string, scope int, in helperInstance, seen []string, depth int) {
		for _, c := range calls[from] {
			key := helperKey(c.file, c.scope)
			if slices.Contains(seen, key) || !reaches(key, depth) {
				continue
			}
			e := c.at.Expression
			context := fmt.Sprintf("%s:%d", file, e.Offset)
			if in.context != "" {
				context = in.context + ">" + context
			}
			next := helperInstance{file: c.file, scope: c.scope, context: context, bindings: map[string]pythonObject{}, conditional: in.conditional || c.at.Conditional,
				callFile: file, callScope: scope, callOffset: e.Offset, callContext: in.context,
				scopeLabel: chainScope(chainScope(in.scopeLabel, testscope.Classify(file, r.rules)), testscope.Classify(c.file, r.rules))}
			if in.callFile != "" {
				outer := in.calls()
				copy(next.outer[:], outer[:])
			}
			next.guarded, next.exits = in.guarded, in.exits
			next.skip(c.at.Skip)
			body := files[c.file].Python.Scopes[c.scope]
			bind := func(name string, a facts.RouteExpr) {
				if body.Bindings[name].Count > 1 || a.Kind != "identifier" {
					return
				}
				if in.callFile != "" {
					if o, ok := in.bindings[a.Name]; ok {
						next.bindings[name] = o
						return
					}
					if slices.Contains(files[file].Python.Scopes[scope].Parameters, a.Name) {
						return
					}
				}
				if o := r.object(file, scope, a, map[string]bool{}); o.kind != "" {
					next.bindings[name] = o
				}
			}
			for i, a := range e.Args {
				if a.Kind == "list_splat" || body.KeywordOnlyAt > 0 && i >= body.KeywordOnlyAt-1 {
					break
				}
				if i < len(body.Parameters) {
					bind(body.Parameters[i], a)
				}
			}
			for _, k := range e.Keywords() {
				if slices.Contains(body.Parameters, k.Name) {
					bind(k.Name, k.Value)
				}
			}
			if len(next.bindings) == 0 {
				continue
			}
			if depth > 1 && mounts[key] {
				out[key] = append(out[key], next)
			}
			if depth < helperDepth {
				visit(key, c.file, c.scope, next, append(slices.Clone(seen), key), depth+1)
			}
		}
	}
	r.bindings, r.helperFile, r.context = nil, "", ""
	for _, file := range facts.Paths(files) {
		if files[file].Python == nil {
			continue
		}
		scopes := map[int]bool{}
		for _, c := range files[file].Python.HelperCalls {
			if !scopes[c.Scope] {
				scopes[c.Scope] = true
				visit(helperKey(file, c.Scope), file, c.Scope, helperInstance{}, nil, 1)
			}
		}
	}
	return out
}

// skip records why the call that runs the instance may not run.
func (in *helperInstance) skip(why string) {
	switch why {
	case facts.PythonSkipTry:
		in.guarded = true
	case facts.PythonSkipExit:
		in.exits = append(slices.Clone(in.exits), entryCall{in.callFile, in.callScope, in.callContext, 0})
	}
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
			instance := helperInstance{file: b.File, scope: at, context: fmt.Sprintf("%s:%d", file, e.Offset), bindings: map[string]pythonObject{}, conditional: c.Conditional, callFile: file, callScope: c.Scope, callOffset: e.Offset}
			instance.skip(c.Skip)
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
		return helperInstance{}, "the function that registers it is not one that Graphvein follows"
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
		return helperInstance{}, "no call passes it an app or router that Graphvein reads"
	case len(bound) > 1:
		return helperInstance{}, fmt.Sprintf("%d calls pass it, and Graphvein reads this form for one call only", len(bound))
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
