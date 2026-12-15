package entry

import (
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// The inlined-helper row (claim file entry-python.md, row EPY-W1): a
// repository decorator written with `functools.wraps` whose wrapper calls
// the decorated function once with its own arguments
// (`def deco(f): @wraps(f) def wrapper(*args, **kwargs): return
// asyncio.run(f(*args, **kwargs)); return wrapper`). The library sees the
// wrapper, which carries the function's `__name__`, `__doc__`,
// annotations and `__wrapped__` (the signature the libraries read through
// `inspect.signature`); calling it runs the function. The decorated
// function is read as the registered callback: plainly when the wrapper's
// body is one of the closed simple forms, under EA-5 when it runs other
// code around the call (that code returns normally and registers, renames
// or replaces nothing).

// Wrapper forms (pyFnInfo.through).
const (
	pyThroughPlain = "plain" // `return f(*a, **k)`, `return await f(*a, **k)`, `return asyncio.run(f(*a, **k))`
	pyThroughEA5   = "ea5"   // the call with other code around it
)

// How a wrapper runs the decorated function (pyFnInfo.runs).
const (
	pyRunsDirect  = "direct"      // f(*a, **k)
	pyRunsAwait   = "await"       // await f(*a, **k)
	pyRunsAsyncio = "asyncio.run" // asyncio.run(f(*a, **k))
)

// pyWrapsNames are the attributes of the decorated function a wrapper may
// read besides calling it (functools.WRAPPER_ASSIGNMENTS' names).
var pyWrapsNames = map[string]bool{"__name__": true, "__qualname__": true, "__doc__": true, "__module__": true}

// wrapsDecorator reads a repository decorator applied to a function of
// the same module as the row's form: the returned info marks the function
// as passed through (its name, parameters and identity kept), or nil.
func (r *pyRun) wrapsDecorator(d, v pyVal) *pyFnInfo {
	if d.k != pvFunc || v.k != pvFunc || d.fn != nil && d.fn.wrapped || v.fn != nil && (v.fn.wrapped || v.fn.through != "") ||
		d.file != v.file || d.mkey != v.mkey {
		// Another module's decorator: the libraries evaluate string
		// annotations in the wrapper's module (its `__globals__`).
		return nil
	}
	f := r.p.file(d.file)
	m := r.mods[d.mkey]
	if f == nil || m == nil || d.rec <= 0 || d.rec >= len(f.e.Funcs) || v.rec <= 0 || v.rec >= len(f.e.Funcs) {
		return nil
	}
	deco := &f.e.Funcs[d.rec]
	if deco.Kind != facts.PyFuncFunction || deco.Async || deco.Generator || len(deco.Decorators) > 0 || len(deco.Params) != 1 ||
		deco.Params[0].Kind != facts.PyParamPositional || deco.Params[0].Default != nil {
		return nil
	}
	param := deco.Params[0].Name
	// The decorator's own body: local imports of standard-library
	// modules, the wrapper's def and `return wrapper`; nothing else.
	wrapper, wrec := "", -1
	for _, bd := range deco.Bindings {
		switch bd.Kind {
		case facts.PyBindImport:
			if bd.Import < 1 || bd.Import > len(f.e.Imports) {
				return nil
			}
			imp := f.e.Imports[bd.Import-1]
			if imp.Kind != facts.PyImport {
				return nil
			}
			for _, n := range imp.Names {
				if !pyStdlib(n.Name) {
					return nil
				}
			}
		case facts.PyBindFunction:
			if wrec >= 0 || len(bd.Names) != 1 {
				return nil
			}
			wrapper, wrec = bd.Names[0], bd.Func-1
		default:
			return nil
		}
	}
	if wrec <= d.rec || wrec >= len(f.e.Funcs) || len(deco.Stores) > 0 || len(deco.Raises) > 0 || len(deco.Suspends) > 0 ||
		len(deco.Returns) != 1 || deco.Returns[0].Block != 0 || deco.Returns[0].Value == nil ||
		deco.Returns[0].Value.Kind != facts.PyIdent || deco.Returns[0].Value.Name != wrapper {
		return nil
	}
	for _, b := range deco.Blocks[1:] {
		if b.Kind != facts.PyBlockDecorator && b.Kind != facts.PyBlockAnnotation {
			return nil
		}
	}
	for i := range f.e.Funcs {
		if i != d.rec && i != wrec && f.inRecord(i, d.rec) && !f.inRecord(i, wrec) {
			return nil
		}
	}
	w := &f.e.Funcs[wrec]
	if w.Kind != facts.PyFuncFunction || w.Generator || w.Parent-1 != d.rec || len(w.Decorators) != 1 || len(w.Params) != 2 ||
		w.Params[0].Kind != facts.PyParamVarPositional || w.Params[1].Kind != facts.PyParamVarKeyword {
		return nil
	}
	// The one call of the decorator's record: `wraps(f)` or
	// `functools.wraps(f)` as the wrapper's decorator.
	if len(deco.Calls) != 1 || !r.isWraps(f, m, deco, &deco.Calls[0].Call, param) || w.Decorators[0].Expr.Kind != facts.PyRef ||
		w.Decorators[0].Expr.Ref != 1 {
		return nil
	}
	args, kwargs := w.Params[0].Name, w.Params[1].Name
	// The call of the decorated function: once, with exactly the
	// wrapper's arguments, in the body or a try body.
	call := -1
	for i, c := range w.Calls {
		if c.Call.Object == nil || c.Call.Object.Kind != facts.PyIdent || c.Call.Object.Name != param {
			continue
		}
		if call >= 0 || len(c.Call.Args) != 2 || c.Call.Args[0].Kind != facts.PyStar || c.Call.Args[1].Kind != facts.PyDoubleStar ||
			!pyIdentIs(c.Call.Args[0].Object, args) || !pyIdentIs(c.Call.Args[1].Object, kwargs) || !pyTryChain(w, c.Block) {
			return nil
		}
		call = i
	}
	if call < 0 {
		return nil
	}
	// The parameter and the arguments are used only there (and the
	// parameter's names read), never rebound.
	for _, bd := range w.Bindings {
		for _, n := range bd.Names {
			if n == param || n == args || n == kwargs {
				return nil
			}
		}
	}
	for i := range f.e.Funcs {
		if !f.inRecord(i, wrec) {
			continue
		}
		for _, u := range f.e.Funcs[i].Uses {
			switch {
			case u.Name == param && i == wrec && pySpanWithin(u.Span, w.Calls[call].Span) && u.Ctx == facts.PyCtxCallee && len(u.Path) == 0:
			case u.Name == param && len(u.Path) == 1 && pyWrapsNames[u.Path[0]] && u.Ctx != facts.PyCtxTarget:
			case (u.Name == args || u.Name == kwargs) && i == wrec && pySpanWithin(u.Span, w.Calls[call].Span):
			case u.Name == param || u.Name == args || u.Name == kwargs:
				return nil
			}
		}
	}
	target := &f.e.Funcs[v.rec]
	info := &pyFnInfo{wAsync: w.Async, fAsync: target.Async, wrapsAt: wrec}
	if v.fn != nil {
		info.checkUnknown = v.fn.checkUnknown
	}
	ref := facts.PyExpr{Kind: facts.PyRef, Ref: call + 1}
	runs, outer := r.wrapsRuns(f, m, w, ref)
	if runs == "" {
		return nil
	}
	info.runs = runs
	// No return or raise before the call outside an except or finally
	// clause: the decorated function runs whenever the wrapper does.
	callStart := w.Calls[call].Span
	early := func(block int, span facts.PySpan) bool {
		return pySpanBefore(span, callStart) && !pySpanWithin(callStart, span) && !pyInHandler(w, block)
	}
	for _, x := range w.Returns {
		if early(x.Block, x.Span) {
			return nil
		}
	}
	for _, x := range w.Raises {
		if early(x.Block, x.Span) {
			return nil
		}
	}
	// The closed simple forms: the wrapper is `return <run>` and nothing
	// else.
	plain := len(w.Returns) == 1 && w.Returns[0].Block == 0 && w.Returns[0].Value != nil && pyExprEqual(w.Returns[0].Value, outer) &&
		len(w.Blocks) == 1 && len(w.Bindings) == 0 && len(w.Stores) == 0 && len(w.Raises) == 0 && len(w.Calls) == len(pyCallsOf(outer, w)) &&
		len(w.Suspends) == pyAwaits(outer)
	for i := range f.e.Funcs {
		if i != wrec && f.inRecord(i, wrec) {
			plain = false
		}
	}
	r.p.b.Tag("EPY-W1")
	info.through = pyThroughEA5
	if plain {
		info.through = pyThroughPlain
	}
	return info
}

// isWraps reports `wraps(param)` or `functools.wraps(param)` with the name
// bound to the standard library's functools by the decorator's record or
// its module.
func (r *pyRun) isWraps(f *pyFile, m *pyMod, deco *facts.PyEntryFunc, call *facts.PyExpr, param string) bool {
	if call.Kind != facts.PyCall || len(call.Args) != 1 || !pyIdentIs(&call.Args[0], param) || call.Object == nil {
		return false
	}
	bound := func(name string) string {
		for _, bd := range deco.Bindings {
			for _, n := range bd.Names {
				if n != name {
					continue
				}
				if bd.Kind != facts.PyBindImport || bd.Import < 1 || bd.Import > len(f.e.Imports) {
					return ""
				}
				imp := f.e.Imports[bd.Import-1]
				for _, in := range imp.Names {
					local := in.Local
					if local == "" {
						local, _, _ = strings.Cut(in.Name, ".")
					}
					if local != name {
						continue
					}
					if imp.Kind == facts.PyImport && in.Name == name {
						return name
					}
					if imp.Kind == facts.PyImportFrom && imp.Module == "functools" {
						return "functools." + in.Name
					}
				}
				return ""
			}
		}
		if v, ok := m.env[name]; ok && v.k == pvStd {
			return v.s
		}
		return ""
	}
	switch o := call.Object; {
	case o.Kind == facts.PyIdent:
		return bound(o.Name) == "functools.wraps"
	case o.Kind == facts.PyAttr && o.Name == "wraps" && o.Object != nil && o.Object.Kind == facts.PyIdent:
		return bound(o.Object.Name) == "functools"
	}
	return false
}

// wrapsRuns names how the wrapper runs the call ref of the decorated
// function and returns the expression that runs it: the call itself, an
// await of it, or `asyncio.run` of it (asyncio bound at module level to
// the standard library).
func (r *pyRun) wrapsRuns(f *pyFile, m *pyMod, w *facts.PyEntryFunc, ref facts.PyExpr) (string, *facts.PyExpr) {
	for i := range w.Calls {
		c := &w.Calls[i].Call
		if len(c.Args) != 1 || !pyExprEqual(&c.Args[0], &ref) || c.Object == nil {
			continue
		}
		if o := c.Object; o.Kind == facts.PyAttr && o.Name == "run" && o.Object != nil && o.Object.Kind == facts.PyIdent {
			if v := m.env[o.Object.Name]; v.k == pvStd && v.s == "asyncio" && !w.Async {
				return pyRunsAsyncio, &facts.PyExpr{Kind: facts.PyRef, Ref: i + 1}
			}
		}
		return "", nil
	}
	// An await of the call: in an async wrapper, directly awaited.
	if w.Async {
		for i := range w.Calls {
			if pyExprEqual(&facts.PyExpr{Kind: facts.PyRef, Ref: i + 1}, &ref) && w.Calls[i].Awaited {
				return pyRunsAwait, &facts.PyExpr{Kind: facts.PyAwait, Object: &ref}
			}
		}
		return "", nil
	}
	return pyRunsDirect, &ref
}

// pyCallsOf lists the calls an expression holds (PyRef entries).
func pyCallsOf(x *facts.PyExpr, w *facts.PyEntryFunc) []int {
	var out []int
	var walk func(e *facts.PyExpr)
	walk = func(e *facts.PyExpr) {
		if e == nil {
			return
		}
		if e.Kind == facts.PyRef && e.Ref >= 1 && e.Ref <= len(w.Calls) {
			out = append(out, e.Ref)
			c := w.Calls[e.Ref-1].Call
			walk(&c)
			return
		}
		walk(e.Object)
		walk(e.Index)
		for i := range e.Args {
			walk(&e.Args[i])
		}
	}
	walk(x)
	return out
}

// pyAwaits counts the awaits of an expression.
func pyAwaits(x *facts.PyExpr) int {
	if x == nil {
		return 0
	}
	n := 0
	if x.Kind == facts.PyAwait {
		n++
	}
	n += pyAwaits(x.Object) + pyAwaits(x.Index)
	for i := range x.Args {
		n += pyAwaits(&x.Args[i])
	}
	return n
}

// pyExprEqual compares two reduced expressions.
func pyExprEqual(a, b *facts.PyExpr) bool {
	if a == nil || b == nil {
		return a == b
	}
	if a.Kind != b.Kind || a.Name != b.Name || a.Value != b.Value || a.Ref != b.Ref || len(a.Args) != len(b.Args) ||
		!pyExprEqual(a.Object, b.Object) || !pyExprEqual(a.Index, b.Index) {
		return false
	}
	for i := range a.Args {
		if !pyExprEqual(&a.Args[i], &b.Args[i]) {
			return false
		}
	}
	return true
}

func pyIdentIs(x *facts.PyExpr, name string) bool {
	return x != nil && x.Kind == facts.PyIdent && x.Name == name
}

// pyTryChain reports a block that is the body or a try body nested only
// in try bodies.
func pyTryChain(w *facts.PyEntryFunc, block int) bool {
	for b := block; b > 0; {
		if b >= len(w.Blocks) || w.Blocks[b].Kind != facts.PyBlockTry || w.Blocks[b].Parent >= b {
			return false
		}
		b = w.Blocks[b].Parent
	}
	return true
}

// pyInHandler reports a block inside an except or finally clause.
func pyInHandler(w *facts.PyEntryFunc, block int) bool {
	for b := block; b > 0 && b < len(w.Blocks); {
		switch w.Blocks[b].Kind {
		case facts.PyBlockExcept, facts.PyBlockFinally:
			return true
		}
		if w.Blocks[b].Parent >= b {
			return false
		}
		b = w.Blocks[b].Parent
	}
	return false
}

// pySpanBefore reports a span that starts before another.
func pySpanBefore(a, b facts.PySpan) bool {
	return a[0] < b[0] || a[0] == b[0] && a[1] < b[1]
}

// pyWrapsRuns reports whether a passed-through function runs as the
// library calls the wrapper (claim file row EPY-W1): click and typer
// call it synchronously (an async function must be run by asyncio.run,
// a sync one called directly); the MCP libraries await an async wrapper
// (it must await an async function) and call a sync one (it must call a
// sync function directly).
func pyWrapsRuns(info *pyFnInfo, cli bool) bool {
	if info == nil || info.through == "" {
		return true
	}
	switch {
	case cli:
		return !info.wAsync && (info.runs == pyRunsAsyncio && info.fAsync || info.runs == pyRunsDirect && !info.fAsync)
	case info.wAsync:
		return info.fAsync && info.runs == pyRunsAwait
	}
	return !info.fAsync && info.runs == pyRunsDirect
}
