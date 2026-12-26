package routes

import (
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/routeshape"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/testscope"
)

// What a middleware does to the response before the handler sends it (row
// SH-E39), and when its effect is assumed instead of read (row SH-V1).

// change is a use of the response that may make the handler's differ from
// what its code writes. status marks one that may also replace a status
// the handler writes itself.
type change struct {
	at     routeshape.Step
	status bool
}

// effect is what one middleware, with every function it passes the
// response to, does to it.
type effect struct {
	// changes may change the handler's response. forms are the uses that
	// would if a request were passed on after them: they refuse the
	// assumption SH-V1 even when none is.
	changes, forms []change
	// outside are the functions of packages outside the repository that
	// receive the response.
	outside []routeshape.Step
	// ends says that no request reaches the handler.
	ends bool
}

func (e *effect) change(ref fnRef, line int, status bool) {
	e.changes = append(e.changes, change{routeshape.Step{File: ref.file, Line: line, Function: ref.step.Function}, status})
}

func (e *effect) form(ref fnRef, line int) {
	e.forms = append(e.forms, change{routeshape.Step{File: ref.file, Line: line, Function: ref.step.Function}, false})
}

func (e *effect) add(o *effect) {
	e.changes = append(e.changes, o.changes...)
	e.forms = append(e.forms, o.forms...)
	e.outside = append(e.outside, o.outside...)
	e.ends = e.ends || o.ends
}

// statusMembers are the response members a status the handler writes
// goes through.
var statusMembers = map[string]bool{"status": true, "statusCode": true, "writeHead": true, "end": true, "sendStatus": true}

// leaves reads what a function does to the response before the handler
// answers (row SH-E39) into e; sends says that it may answer the request
// itself. res and next are the parameters that hold them, next -1 when
// the function does not receive it.
//
// Uses that leave the handler's response as written: res.locals and names
// of the application's own; reads; response headers other than
// Content-Type; finish, close and error listeners; a send, status or
// Content-Type that no next() may run before or after; and a pass to a
// proven function, or to a library middleware of the closed table, that
// itself uses it so.
func (b *shapeBuilder) leaves(ref fnRef, res, next, depth int, e *effect) (sends bool) {
	if ref.wraps != nil {
		// The wrapper itself uses the response for an error of the call
		// only (row SH-E51).
		return b.leaves(*ref.wraps, res, next, depth, e)
	}
	fn := ref.fn
	if fn == nil || res < 0 {
		return false
	}
	for i, p := range fn.Params {
		if p.Rest && i <= res || i == res && p.Name == "" && p.Keys == nil {
			e.change(ref, fn.Line, true)
			return false
		}
	}
	if line := usesArguments(fn); line > 0 {
		e.change(ref, line, true)
	}
	if res >= len(fn.Params) {
		return false
	}
	if depth > b.l.depth {
		e.change(ref, fn.Line, false)
		return false
	}
	for i, ev := range fn.Events {
		if ev.Param != res {
			if len(ev.Path) > 0 && ev.Path[0] == "res" && ev.Param >= 0 && ev.Param != next {
				// The response through the request (`req.res`).
				e.change(ref, ev.Line, len(ev.Path) > 1 && statusMembers[ev.Path[1]])
			}
			continue
		}
		first := ""
		if len(ev.Path) > 0 {
			first = ev.Path[0]
		}
		own := first == "locals" || first != "" && !responseMembers[first]
		// What the request or the application reached through it reads.
		through := (first == "req" || first == "app") && !exContains(ev.Path[1:], "res") && !exContains(ev.Path[1:], "response")
		switch ev.Kind {
		case "read":
			if first == "" || ev.Whole && !own && !through {
				e.change(ref, ev.Line, false)
			}
		case "keys":
			if first == "" && ev.Open {
				e.change(ref, ev.Line, false)
			}
		case "cast":
		case "assign":
			switch {
			case own:
			case first == "statusCode" && len(ev.Path) == 1:
				e.form(ref, ev.Line)
				if next < 0 || passedOn(fn, i, next, -1, false) {
					e.change(ref, ev.Line, false)
				}
			default:
				e.change(ref, ev.Line, first == "" || statusMembers[first])
			}
		case "call":
			if first != "" {
				if !own && !through {
					e.change(ref, ev.Line, statusMembers[first])
				}
				continue
			}
			sends = b.responseChain(ref, i, next, e) || sends
		case "pass":
			switch {
			case first != "":
				if !own && !through && first != "statusCode" && first != "headersSent" {
					e.change(ref, ev.Line, false)
				}
			case ev.Transformed:
				e.change(ref, ev.Line, false)
			case b.passedResponse(ref, i, next, depth, e):
				sends = true
			}
		default:
			e.change(ref, ev.Line, false)
		}
	}
	return sends
}

// passedResponse reads the pass of the response at event i of ref; it
// reports whether the callee may answer the request.
func (b *shapeBuilder) passedResponse(ref fnRef, i, next, depth int, e *effect) bool {
	fn, ev := ref.fn, ref.fn.Events[i]
	// The next parameter passed to the same call.
	nextArg, nextAt := -1, -1
	if next >= 0 {
		for j, o := range fn.Events {
			if o.Kind == "pass" && o.Param == next && len(o.Path) == 0 && o.Line == ev.Line && o.Argc == ev.Argc && samePass(o, ev) {
				nextArg, nextAt = o.Arg, j
			}
		}
	}
	answers := false
	if lib := b.bodyLibrary(ref, ev); lib != nil {
		if lib.why != "" || lib.ends {
			e.change(ref, ev.Line, lib.ends)
			return false
		}
		answers = lib.row.Effect != libPasses
	} else if t, stop, _ := b.target(ref, ev); stop == "" {
		answers = b.leaves(t, ev.Arg, nextArg, depth+1, e)
	} else {
		if ev.Callee != nil && !localRoot(ref, *ev.Callee) && b.outside(ref.file, ref.scope, ev.Callee.RouteExpr(), e) {
			e.outside = append(e.outside, routeshape.Step{File: ref.file, Line: ev.Line, Function: exprText(*ev.Callee)})
			return false
		}
		e.change(ref, ev.Line, false)
		return false
	}
	if answers && passedOn(fn, i, next, nextAt, true) {
		e.change(ref, ev.Line, false)
	}
	return answers
}

// localRoot reports a callee whose first name is a parameter or a local
// of the function: it is no import of the file.
func localRoot(ref fnRef, callee facts.ShapeExpr) bool {
	root := &callee
	for root.Object != nil {
		root = root.Object
	}
	for _, p := range ref.fn.Params {
		if p.Name == root.Name {
			return true
		}
	}
	return exContains(ref.fn.Locals, root.Name)
}

func samePass(a, b facts.ShapeEvent) bool {
	return a.Callee != nil && b.Callee != nil && exprText(*a.Callee) == exprText(*b.Callee)
}

// responseChain reads the method chain at event i for leaves; it reports
// whether it answers the request.
func (b *shapeBuilder) responseChain(ref fnRef, i, next int, e *effect) bool {
	fn := ref.fn
	ev := fn.Events[i]
	pending := false
	for _, m := range ev.Methods {
		switch {
		case m.Name == "status":
			pending = true
		case chainable[m.Name]:
			pending = pending || setsType(m)
		case sendingMethod[m.Name] || m.Name == "sendFile" || m.Name == "download":
			if passedOn(fn, i, next, -1, true) {
				e.change(ref, ev.Line, false)
			}
			return true
		case m.Name == "on" || m.Name == "once":
			if len(m.Args) == 0 || m.Args[0].Kind != "literal" || m.Args[0].Name != "finish" && m.Args[0].Name != "close" && m.Args[0].Name != "error" {
				e.change(ref, ev.Line, false)
			}
		case m.Name == "get" || m.Name == "getHeader" || m.Name == "hasHeader" || m.Name == "getHeaders" || m.Name == "getHeaderNames":
		case m.Name == "removeHeader" && len(m.Args) == 1 && m.Args[0].Kind == "literal" && !strings.EqualFold(m.Args[0].Name, "content-type"):
		default:
			e.change(ref, ev.Line, statusMembers[m.Name])
			return false
		}
	}
	if pending {
		e.form(ref, ev.Line)
		// In a function without next, its caller may pass the request on.
		if next < 0 || passedOn(fn, i, next, -1, false) {
			e.change(ref, ev.Line, false)
		}
	}
	return false
}

// passedOn reports whether the request may be passed on to the handler
// before or after event i: a use of the next parameter other than skip
// that may run on either side of it. sent says that event i answers the
// request.
func passedOn(fn *facts.ShapeFunction, i, next, skip int, sent bool) bool {
	if next < 0 {
		return false
	}
	for j, e := range fn.Events {
		if j == skip || e.Param != next || len(e.Path) > 0 || !reachesHandler(e) || e.Kind == "read" && e.Bound {
			continue
		}
		if e.Kind == "pass" && calledBack(fn, i, j) {
			continue
		}
		if fn.MayFollow(i, j, sent) || fn.MayFollow(j, i, false) {
			return true
		}
	}
	return false
}

// reachesHandler reports a use of next after which the handler may run:
// not `next(new Error())`, `next('route')` or `promise.catch(next)`.
func reachesHandler(e facts.ShapeEvent) bool {
	switch e.Kind {
	case "call":
		if e.Error {
			return false
		}
		if len(e.Methods) == 1 && len(e.Methods[0].Args) > 0 {
			a := e.Methods[0].Args[0]
			return a.Kind != "literal" || a.Name != "route" && a.Name != "router"
		}
	case "pass":
		return e.Callee == nil || e.Callee.Kind != "member_expression" || e.Callee.Name != "catch"
	}
	return true
}

// calledBack reports that event i lies in a function given to the call
// that is passed next at event j (`authenticate('jwt', (err, user) =>
// { ... })(req, res, next)`): the callee calls that function instead of
// next.
func calledBack(fn *facts.ShapeFunction, i, j int) bool {
	c := fn.Events[j].Callee
	if c == nil || c.Kind != "call_expression" {
		return false
	}
	given := false
	for _, a := range c.Args {
		given = given || a.Kind == "arrow_function" || a.Kind == "function_expression"
	}
	if !given {
		return false
	}
	for _, r := range fn.Regions {
		if r.Fn && r.From > j {
			// The first function after the call's arguments.
			return r.From <= i && i < r.To
		}
	}
	return false
}

// changingPackages change the response of every request they pass on, or
// answer in place of the handler (row SH-V1).
var changingPackages = map[string]bool{"on-headers": true, "express-mung": true, "express-interceptor": true, "http-proxy-middleware": true, "express-http-proxy": true, "method-override": true}

// outside reports an expression that is an export of a package outside
// the repository, or what a call of one returns (row SH-V1). The
// functions of the repository given to it are read like a middleware:
// what they do to the response is added to e. An app or router of Express
// is none: its own middleware runs.
func (b *shapeBuilder) outside(file string, scope int, x facts.RouteExpr, e *effect) bool {
	f, s, d := b.l.derefAll(file, scope, x, 0)
	callee := d
	if d.Kind == "call_expression" && d.Object != nil {
		callee = *d.Object
	}
	if callee.Kind != "identifier" && callee.Kind != "member_expression" {
		return false
	}
	v := b.l.resolve(f, s, callee)
	if v.kind != "import" && d.Kind == "call_expression" && b.delegated < maxDerefDepth {
		// A factory of the repository that returns such a call.
		if t, why := b.function(f, s, callee, "<factory>", 1); why == "" && t.fn != nil && t.fn.ReturnCall != nil && !t.fn.Async && !localRoot(t, *t.fn.ReturnCall.Object) {
			b.delegated++
			defer func() { b.delegated-- }()
			for _, a := range d.Args {
				b.given(f, s, a, 0, e)
			}
			return b.outside(t.file, t.scope, t.fn.ReturnCall.RouteExpr(), e)
		}
	}
	if v.kind != "import" {
		return false
	}
	name, ok := b.l.r.modules.OutsidePackage(f, v.file)
	if !ok || name == "express" || changingPackages[name] {
		return false
	}
	if d.Kind == "call_expression" {
		for _, a := range d.Args {
			b.given(f, s, a, 0, e)
		}
	}
	return true
}

// given reads the functions an expression given to an outside package may
// hold: any of them may receive the response. Both arms of a condition,
// what a spread or a bind holds, and what a repository function returns
// are read; an object changed after its declaration may hold anything.
// The call of an outside package and a plain value hold none.
func (b *shapeBuilder) given(file string, scope int, x facts.RouteExpr, depth int, e *effect) {
	if depth > 2*maxDerefDepth {
		return
	}
	f, s, d := b.l.derefAll(file, scope, x, 0)
	unread := func() {
		e.changes = append(e.changes, change{at: routeshape.Step{File: file, Line: max(1, b.l.modules().LineAt(file, x.Offset)), Function: "<option>"}})
	}
	all := func(list []facts.RouteExpr) {
		for _, v := range list {
			b.given(f, s, v, depth+1, e)
		}
	}
	switch d.Kind {
	case "object":
		if b.l.changedList(file, x, f, d) {
			unread()
			return
		}
		for _, v := range d.Properties() {
			b.given(f, s, v, depth+1, e)
		}
		all(d.Args)
	case "array", "ternary_expression", "new_expression":
		all(d.Args)
	case "spread_element", "await_expression":
		if d.Object != nil {
			b.given(f, s, *d.Object, depth+1, e)
		}
	case "binary_expression":
		all(d.Parts())
	case "as_expression", "satisfies_expression", "non_null_expression", "assignment_expression", "sequence_expression", "parenthesized_expression":
		unread()
	case "call_expression":
		all(d.Args)
		if d.Object == nil {
			return
		}
		if d.Object.Kind == "arrow_function" || d.Object.Kind == "function_expression" || d.Object.Kind == "parenthesized_expression" {
			// A function called in place.
			unread()
			return
		}
		if d.Object.Kind == "member_expression" && d.Object.Object != nil && (d.Object.Name == "bind" || d.Object.Name == "concat") {
			b.given(f, s, *d.Object.Object, depth+1, e)
			return
		}
		if t, why := b.function(f, s, *d.Object, "<option>", 1); why == "" && t.fn != nil {
			made := append([]int(nil), t.fn.ReturnFns...)
			if t.fn.ReturnFn > 0 {
				made = append(made, t.fn.ReturnFn)
			}
			for _, at := range t.fn.ReturnMembers {
				made = append(made, at)
			}
			made = append(made, t.fn.GivesFns...)
			for _, name := range t.fn.Gives {
				b.given(t.file, t.scope, facts.RouteExpr{Kind: "identifier", Name: name, Text: name}, depth+1, e)
			}
			slices.Sort(made)
			for _, at := range made {
				b.takesResponse(b.l.byOffsetRef(t.file, at, "<option>", 1), e)
			}
			if t.fn.ReturnCall != nil && !localRoot(t, *t.fn.ReturnCall.Object) {
				b.given(t.file, t.scope, t.fn.ReturnCall.RouteExpr(), depth+1, e)
			}
		}
	case "method_definition":
		b.takesResponse(b.l.byOffsetRef(f, d.Offset, d.Name, 1), e)
	case "arrow_function", "function_expression", "identifier", "member_expression":
		if t, why := b.function(f, s, d, "<option>", 1); why == "" {
			b.takesResponse(t, e)
		}
	}
}

// takesResponse reads what a function given to an outside package does to
// a response it may receive.
func (b *shapeBuilder) takesResponse(t fnRef, e *effect) {
	if t.fn == nil {
		return
	}
	read := false
	for i, p := range t.fn.Params {
		if name := strings.ToLower(p.Name); name == "res" || name == "response" || p.Rest {
			b.leaves(t, i, -1, 0, e)
			read = true
		}
	}
	if !read && len(t.fn.Params) > 1 {
		b.leaves(t, 1, -1, 0, e)
	}
	if at := b.through(t, 0, "res", 0); at.Line > 0 {
		e.changes = append(e.changes, change{at: at})
	}
}

// assumable reports whether what is not read of a middleware may be
// assumed to leave the response as it is (row SH-V1): the only thing not
// read is code of packages outside the repository, and nothing that was
// read could change the response.
func (e *effect) assumable() bool {
	return len(e.outside) > 0 && len(e.changes) == 0 && len(e.forms) == 0 && !e.ends
}

// appPatch is a write to the response of the app named, or of every app
// ("": express.response).
type appPatch struct {
	app string
	at  routeshape.Step
}

// patchedResponse is where the repository writes a method of Express's
// response itself (`express.response.json = ...`, `app.response.json =
// ...`), which every route then answers with; line 0 when it does not.
func (l *shapeLinker) patchedResponse() []appPatch {
	if l.patchesRead {
		return l.patches
	}
	l.patchesRead = true
	for _, file := range facts.Paths(l.r.files) {
		data := l.r.files[file].Routes
		if data == nil || l.testFile(file) {
			continue
		}
		for _, c := range data.Clients {
			var target facts.RouteExpr
			switch e := c.Expression; {
			case e.Kind == "config_mutation" && len(e.Parts()) == 1:
				target = e.Parts()[0]
				if target.Object == nil {
					continue
				}
				if target.Kind == "member_expression" && !responseMembers[target.Name] {
					continue
				}
				target = *target.Object
			case e.Kind == "call_expression" && e.Object != nil && e.Object.Kind == "member_expression" && e.Object.Object != nil && len(e.Args) > 1 &&
				(e.Object.Object.Name == "Object" || e.Object.Object.Name == "Reflect") && e.Object.Object.Kind == "identifier":
				target = e.Args[0]
			default:
				continue
			}
			if target.Kind != "member_expression" || target.Name != "response" || target.Object == nil {
				continue
			}
			v := l.resolve(file, c.Scope, *target.Object)
			if v.kind == "app" || v.kind == "import" && v.file == "express" {
				l.patches = append(l.patches, appPatch{app: v.key, at: routeshape.Step{File: file, Line: c.Span.StartLine, Function: whitespace(target.Object.Text) + ".response"}})
			}
		}
	}
	return l.patches
}

// runsFor reports a first argument of use that is a function, so no path:
// the call is for every path.
func (b *shapeBuilder) runsFor(file string, scope int, e facts.RouteExpr) bool {
	if b.l.library(file, scope, e, b) != nil {
		return true
	}
	if _, why := b.function(file, scope, e, "<argument>", 1); why == "" {
		return true
	}
	return b.severalFunctions(beforeRoute{file: file, scope: scope, expr: e}, "<argument>") != nil
}

// receivesApp reads the function an app or router is passed to (row
// SH-E49): what it registers may run before the route. It reports whether
// the function was read.
func (b *shapeBuilder) receivesApp(file string, span contract.Span, only string) bool {
	data := b.l.r.files[file].Routes
	if data == nil {
		return false
	}
	for _, c := range data.Clients {
		e := c.Expression
		if c.Span != span || e.Kind != "call_expression" || e.Object == nil {
			continue
		}
		if v := b.l.resolve(file, c.Scope, *e.Object); v.kind == "import" && builtinModule(v.file) {
			// http.createServer(app) calls it and registers nothing.
			return true
		}
		t, why := b.function(file, c.Scope, *e.Object, whitespace(e.Object.Text), span.StartLine)
		if why != "" {
			return false
		}
		uses := []appUse{}
		for i, a := range e.Args {
			if v := b.l.resolve(file, c.Scope, a); v.kind != "app" && v.kind != "router" {
				if a.Kind == "object" {
					return false
				}
				continue
			}
			if !b.appUses(t, i, 0, &uses) {
				return false
			}
		}
		if only == "effect" {
			b.tag("SH-E49")
		}
		for _, u := range uses {
			b.addBefore(beforeRoute{file: u.file, scope: u.scope, expr: u.expr, line: u.line, condition: "it is registered inside the function " + whitespace(e.Object.Text) + ", which may skip it", only: only})
		}
		if len(uses) > 0 {
			b.openBefore()
		}
		return true
	}
	return false
}

// appUse is one middleware a function registers on the app it receives.
type appUse struct {
	file  string
	scope int
	expr  facts.RouteExpr
	line  int
}

// appSettings are the members and methods of an app that register nothing.
var appSettings = wordSet("locals settings mountpath set enable disable enabled disabled engine listen on once off emit setMaxListeners path")

// appUses lists what a function registers on its parameter param, false
// when it uses it in any other form than registering middleware, reading
// settings or passing it on. Routes and paths that can't match this
// route are left out.
func (b *shapeBuilder) appUses(ref fnRef, param, depth int, out *[]appUse) bool {
	if ref.fn == nil {
		return true
	}
	if depth > b.l.depth || usesArguments(ref.fn) > 0 {
		return false
	}
	for i, p := range ref.fn.Params {
		if p.Rest && i <= param || i == param && p.Name == "" {
			return false
		}
	}
	if param >= len(ref.fn.Params) {
		return true
	}
	data := b.l.r.files[ref.file].Routes
	if data == nil {
		return false
	}
	for _, ev := range ref.fn.Events {
		if ev.Param != param {
			continue
		}
		if len(ev.Path) > 0 {
			if appSettings[ev.Path[0]] {
				continue
			}
			return false
		}
		switch ev.Kind {
		case "read":
			if !ev.Bound {
				return false
			}
		case "cast":
		case "pass":
			if ev.Transformed || ev.Callee == nil {
				return false
			}
			if v := b.l.r.resolve(ref.file, ref.scope, ev.Callee.RouteExpr(), 0, nil); v.kind == "import" && builtinModule(v.file) && !localRoot(ref, *ev.Callee) {
				continue
			}
			t, stop, _ := b.target(ref, ev)
			if stop != "" || !b.appUses(t, ev.Arg, depth+1, out) {
				return false
			}
		case "call":
			if len(ev.Methods) != 1 {
				return false
			}
			m := ev.Methods[0]
			if appSettings[m.Name] || m.Name == "get" && len(m.Args) == 1 {
				continue
			}
			start := 0
			if len(m.Args) > 0 && m.Args[0].Kind == "literal" {
				if !b.mayMatch(m.Args[0].Name, m.Name == "use") {
					continue
				}
				start = 1
			}
			if method, _ := b.info.node.Attributes["method"].(string); start == 1 && expressVerbs[m.Name] && !methodMayRun(strings.ToUpper(m.Name), method) {
				continue
			}
			if m.Name != "use" {
				return false // a route that may answer first
			}
			found := false
			for _, c := range data.Clients {
				e := c.Expression
				if c.Span.StartLine != ev.Line || e.Kind != "call_expression" || e.Object == nil || e.Object.Kind != "member_expression" || e.Object.Name != "use" || len(e.Args) != len(m.Args) {
					continue
				}
				if e.Object.Object == nil || e.Object.Object.Kind != "identifier" || found {
					return false
				}
				found = true
				for _, a := range e.Args[start:] {
					if v := b.l.resolve(ref.file, c.Scope, a); v.kind == "app" || v.kind == "router" {
						return false
					}
					*out = append(*out, appUse{ref.file, c.Scope, a, ev.Line})
				}
			}
			if !found {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// mayMatch reports whether a path of an app or router above the route may
// match one of the route's paths: the whole path, or its start for use.
// The app may itself be mounted, so any later segment may be its first.
func (b *shapeBuilder) mayMatch(p string, start bool) bool {
	if len(b.templates) == 0 {
		return true
	}
	for _, t := range b.templates {
		segs := segments(strings.NewReplacer("{*", "*", "{", ":", "}", "").Replace(t))
		for i := 0; i <= len(segs); i++ {
			rest := "/" + strings.Join(segs[i:], "/")
			if start && !literalExcluded(p, rest) || !start && !routeDisjoint(p, rest) {
				return true
			}
		}
	}
	return false
}

// testFile reports a test: what it does to an app of its own is none of
// the served app's.
func (l *shapeLinker) testFile(file string) bool {
	return testscope.Classify(file, l.rules) == testscope.Test
}

// calledApp reads the functions that call an app themselves
// (`(req, res) => { ...; app(req, res); }`): line 0 when none may change
// the response before it does.
func (b *shapeBuilder) calledApp() []routeshape.Step {
	l := b.l
	if l.callersRead {
		return l.callers
	}
	l.callersRead = true
	for _, file := range facts.Paths(l.r.files) {
		data := l.r.files[file].Routes
		if data == nil || l.r.files[file].Shape == nil || l.testFile(file) {
			continue
		}
		called := map[string]bool{}
		for _, c := range data.Clients {
			e := c.Expression
			if e.Kind != "call_expression" || e.Object == nil || e.Object.Kind != "identifier" || len(e.Args) < 2 {
				continue
			}
			if v := l.resolve(file, c.Scope, *e.Object); v.kind == "app" || v.kind == "router" {
				called[e.Object.Name] = true
			}
		}
		if len(called) == 0 {
			continue
		}
		functions := l.r.files[file].Shape.Functions
		for i := range functions {
			for _, ev := range functions[i].Events {
				if ev.Kind != "pass" || ev.Arg != 1 || len(ev.Path) > 0 || ev.Callee == nil || ev.Callee.Kind != "identifier" || !called[ev.Callee.Name] {
					continue
				}
				ref := fnRef{file: file, fn: &functions[i], scope: l.scopeOf(file, functions[i].Offset), step: routeshape.Step{File: file, Line: functions[i].Line, Function: ev.Callee.Name}}
				e := &effect{}
				b.leavesBut(ref, ev, e)
				for _, c := range append(e.changes, e.forms...) {
					l.callers = append(l.callers, routeshape.Step{File: file, Line: c.at.Line, Function: "the function that calls " + ev.Callee.Name})
				}
				break
			}
		}
	}
	return l.callers
}

// leavesBut is leaves for the parameter ev passes, without that pass.
func (b *shapeBuilder) leavesBut(ref fnRef, ev facts.ShapeEvent, e *effect) {
	fn := *ref.fn
	fn.Events = append([]facts.ShapeEvent(nil), fn.Events...)
	for i := range fn.Events {
		if o := fn.Events[i]; o.Kind == "pass" && o.Param == ev.Param && o.Line == ev.Line && samePass(o, ev) {
			fn.Events[i] = facts.ShapeEvent{Kind: "cast", Param: ev.Param}
		}
	}
	ref.fn = &fn
	b.leaves(ref, ev.Param, -1, 0, e)
}

// listChanged reports that a list bound to name is changed after its
// declaration (`list.push(mw)`, `list[0] = mw`): its elements are not the
// ones written there.
func (l *shapeLinker) listChanged(file, name string) bool {
	if l.changed == nil {
		l.changed = map[string]map[string]bool{}
	}
	names, ok := l.changed[file]
	if !ok {
		names = map[string]bool{}
		if data := l.r.files[file].Routes; data != nil {
			for _, c := range data.Clients {
				e := c.Expression
				if e.Kind == "config_mutation" && len(e.Parts()) == 1 {
					e = e.Parts()[0]
				} else if e.Kind == "call_expression" && e.Object != nil && e.Object.Kind == "member_expression" && e.Object.Object != nil && e.Object.Object.Name == "Object" && len(e.Args) > 1 && (e.Object.Name == "assign" || strings.HasPrefix(e.Object.Name, "defineProp")) {
					// Object.assign(options, ...)
					names[baseName(e.Args[0])] = true
					continue
				} else if e.Kind != "call_expression" || e.Object == nil || e.Object.Kind != "member_expression" || !listMutators[e.Object.Name] {
					continue
				} else {
					e = *e.Object
				}
				if e.Object != nil && e.Object.Kind == "identifier" {
					names[e.Object.Name] = true
				}
				if name := baseName(e); name != "" && name != "module" && name != "exports" {
					names[name] = true
				}
			}
		}
		l.changed[file] = names
	}
	return names[name]
}

var listMutators = wordSet("push unshift splice pop shift sort reverse fill copyWithin")

// builtinModule reports a Node module.
func builtinModule(name string) bool { return typescript.NodeBuiltin(name) }
