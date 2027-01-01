package routes

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/extract/routeshape"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Login checks of tRPC procedures (row LC-13 of
// docs/contract/claims/login-checks.md). A request to a procedure runs
// through the code around the adapter that serves its router, the function
// that makes the context, the middleware of its builder and then the
// procedure's own function. Each runs here with a request without a login.

const (
	trpcAdapters = "@trpc/server/adapters/"
	// tsProcedureNext is the tag of the next of a procedure's middleware.
	tsProcedureNext = "trpc:next"
)

// trpcCodes are the statuses of the codes of a TRPCError.
var trpcCodes = map[string]string{"PARSE_ERROR": "400", "BAD_REQUEST": "400", "UNAUTHORIZED": "401", "PAYMENT_REQUIRED": "402", "FORBIDDEN": "403", "NOT_FOUND": "404",
	"METHOD_NOT_SUPPORTED": "405", "TIMEOUT": "408", "CONFLICT": "409", "PRECONDITION_FAILED": "412", "PAYLOAD_TOO_LARGE": "413", "UNSUPPORTED_MEDIA_TYPE": "415",
	"UNPROCESSABLE_CONTENT": "422", "PRECONDITION_REQUIRED": "428", "TOO_MANY_REQUESTS": "429", "CLIENT_CLOSED_REQUEST": "499", "INTERNAL_SERVER_ERROR": "500",
	"NOT_IMPLEMENTED": "501", "BAD_GATEWAY": "502", "SERVICE_UNAVAILABLE": "503", "GATEWAY_TIMEOUT": "504"}

// trpcServing is what the run of a route file finds of its adapter call.
type trpcServing struct {
	calls int
	// context is the createContext option as the call gives it.
	context logincheck.Value
}

// trpc is a call of @trpc/server.
func (h *tsLogin) trpc(c *logincheck.Call, module, name string, arg func(int) logincheck.Value) (logincheck.Effect, bool) {
	switch {
	case module == "@trpc/server" && name == "TRPCError":
		s := logincheck.StatusUnknown
		if o := arg(0); o.K == logincheck.Fields && o.P["code"].K == logincheck.Text {
			if known := trpcCodes[o.P["code"].S]; known != "" {
				s = known
			}
		}
		return does(logincheck.Value{K: logincheck.Failure, S: s})
	case !strings.HasPrefix(module, trpcAdapters):
	case h.serving == nil:
		// The route itself: its procedures are read apart.
		return logincheck.Effect{Unread: &logincheck.Reason{Cause: logincheck.CauseProcedures, Name: strings.TrimSuffix(name, "()"), File: c.In.File, Line: c.Line, Place: logincheck.PlaceHandler}}, true
	case name == "fetchRequestHandler":
		// The adapter takes the request over.
		h.serving.calls++
		h.serving.context = arg(0).P["createContext"]
		return logincheck.Effect{Pass: true}, true
	case name == "createNextApiHandler()":
		h.serving.calls++
		return logincheck.Effect{Pass: true}, true
	}
	return logincheck.Effect{}, false
}

// LinkProcedureLogins stores the login check of every tRPC procedure of
// nodes. routes are the routes of the repository: an adapter in a Next.js
// route file is reached through its route.
func LinkProcedureLogins(nodes []contract.Node, procedures []logincheck.Procedure, routes []contract.Node, files map[string]facts.Facts, modules *typescript.ModuleResolver, scopeRules ...testscope.Rules) []contract.Diagnostic {
	if len(procedures) == 0 {
		return nil
	}
	l := &shapeLinker{r: &resolver{files: files, objects: map[string]string{}, objectFiles: map[string]string{}, objectScopes: map[string]int{}, modules: modules}, depth: routeshape.DefaultDepth, rules: selectedRules(scopeRules)}
	l.nextGET, l.logins = map[string]bool{}, map[string]logincheck.Value{}
	at := map[string]*contract.Node{}
	for i := range nodes {
		at[nodes[i].Identity] = &nodes[i]
	}
	served := map[string]*contract.Node{}
	for i := range routes {
		if n := &routes[i]; n.Kind == "route" && (n.Attributes["framework"] == "nextjs" || n.Attributes["framework"] == "nextjs_pages") && served[n.File] == nil {
			served[n.File] = n
		}
	}
	var out []contract.Diagnostic
	for _, p := range procedures {
		n := at[p.Identity]
		if n == nil || n.Attributes == nil {
			continue
		}
		check, problem := l.procedureLogin(n, p, served)
		if problem != nil {
			out = append(out, *problem)
		}
		logincheck.Store(n.Attributes, check)
		var each []logincheck.PathResult
		for _, path := range slices.Sorted(maps.Keys(p.Paths)) {
			one := p
			one.Steps, one.Others, one.Unsure = p.Paths[path].Steps, p.Paths[path].Others, p.Paths[path].Unsure
			result, _ := l.procedureLogin(n, one, served)
			each = append(each, logincheck.PathResult{Path: path, Check: result})
		}
		logincheck.StoreByPath(n.Attributes, each)
	}
	return out
}

func (l *shapeLinker) procedureLogin(n *contract.Node, p logincheck.Procedure, routes map[string]*contract.Node) (out logincheck.Result, problem *contract.Diagnostic) {
	defer func() {
		if v := recover(); v != nil {
			out = (&logincheck.Way{}).Result()
			problem = &contract.Diagnostic{Type: "diagnostic", File: n.File, Severity: "warning", Code: "route_shape_failed", Message: fmt.Sprintf("%s: login check: %v", n.QualifiedName, v)}
		}
	}()
	var ways []logincheck.Result
	for _, steps := range append([][]logincheck.ProcedureStep{p.Steps}, p.Others...) {
		if len(p.Served) == 0 {
			// No adapter that serves its router was found.
			ways = append(ways, l.procedureWay(p, steps, nil, nil))
		}
		for i := range p.Served {
			ways = append(ways, l.procedureWay(p, steps, &p.Served[i], routes[p.Served[i].File]))
		}
	}
	if p.Unsure {
		ways = append(ways, (&logincheck.Way{}).Result())
	}
	out = logincheck.Join(ways...)
	if len(p.Others) > 0 {
		for i := range out.Reasons {
			if r := &out.Reasons[i]; r.Cause == logincheck.CauseSomeWays {
				r.Detail = logincheck.SomeBuilders
			}
		}
	}
	return out, nil
}

// procedureWay is the way of a request through one adapter and the middleware
// steps.
func (l *shapeLinker) procedureWay(p logincheck.Procedure, steps []logincheck.ProcedureStep, s *logincheck.Served, route *contract.Node) logincheck.Result {
	info := routeInfo{node: &contract.Node{Kind: "route", File: p.File, Attributes: map[string]any{}}, framework: "nextjs", libs: map[string]middlewareUse{}}
	if route != nil {
		info.node = route
	}
	h := &tsLogin{l: l, b: newShapeBuilder(l, &info, routeshape.New(logincheck.Depth)), names: l.logins, ambient: true, serving: &trpcServing{}}
	way := &logincheck.Way{}
	state := map[string]logincheck.Value{}
	unread := true
	if s == nil {
		way.AddReason(logincheck.CauseMount, logincheck.Step{}, "")
	} else {
		var made logincheck.Value
		made, unread = h.trpcAdapter(way, s, &info, state)
		h.stored = false
		context := h.trpcContext(way, s, made, state, unread)
		// The middleware reads the context alone. When that was made from what
		// the request itself carries, code in front can't have stored a user
		// in it.
		_, given := s.Options["createContext"]
		if h.front = unread; !h.stored && (given || made.K == logincheck.Func) {
			unread = false
		}
		unread = unread || context
	}
	options := func() logincheck.Value {
		return logincheck.Value{K: logincheck.Fields, Open: true, P: map[string]logincheck.Value{"ctx": thing(logincheck.ThingStore), "next": {S: tsExternal + tsProcedureNext}, "input": {Shown: true}, "rawInput": {Shown: true},
			"type": {Shown: true}, "path": {Shown: true}, "meta": {Shown: true}}}
	}
	for _, m := range steps {
		step := logincheck.Step{Name: m.Name, File: m.File, Line: m.Line, Place: logincheck.PlaceRouter}
		if step.Name == "" {
			step.Name = "<inline middleware>"
		}
		if way.Checked() {
			// No request without a login gets here. A role it asks for is a
			// further check.
			way.AddStep(step)
			if logincheck.NamesRight(step.Name) {
				way.AddFurther(logincheck.Condition{Text: step.Name, File: step.File, Line: step.Line})
			}
			continue
		}
		var fns []logincheck.Value
		if !m.Unread {
			fns = h.value(m.File, m.Scope, m.Expression, 0)
		}
		var all []logincheck.Judged
		for _, v := range fns {
			if v.K != logincheck.Func {
				all = nil
				break
			}
			step.Function, step.DefinedFile, step.DefinedLine = v.F.ID, v.F.File, v.F.Fn.Line
			args := []logincheck.Value{options()}
			h.stored = false
			ends, ok := logincheck.Follow(h, v.F, args, state, logincheck.Depth)
			all = append(all, askJudged(h, v.F, args, state, ends, ok, logincheck.ReturnEnds).Firm())
		}
		if len(all) == 0 {
			cause, detail := logincheck.CauseFunction, ""
			if len(fns) == 1 && strings.HasPrefix(fns[0].S, tsExternal) {
				cause = logincheck.CauseLibrary
				detail, _, _ = strings.Cut(strings.TrimPrefix(fns[0].S, tsExternal), "#")
			}
			way.AddReason(cause, step, detail)
			unread = true
			continue
		}
		unread = addJudged(way, step, all, state, unread || h.front && h.stored) || unread
	}
	if way.Checked() {
		return ofProcedure(way.Result())
	}
	fn := h.helperFunction(p.Within)
	if p.Within == nil && p.Resolver != nil {
		if vs := h.value(p.File, p.Scope, *p.Resolver, 0); len(vs) == 1 && vs[0].K == logincheck.Func {
			own := *vs[0].F
			if p.Resolver.Kind != "identifier" && p.Resolver.Kind != "member_expression" {
				own.Name = ""
			}
			fn = &own
		}
	}
	if g, ok := logincheck.RestsOnGlobal(state); ok {
		// That the context refuses nobody rests on the object too.
		way.AddReason(g.Cause, logincheck.Step{Name: g.Name, File: g.File, Line: g.Line, Place: logincheck.PlaceApp}, "")
	}
	h.handler(way, fn, []logincheck.Value{options()}, state, unread)
	return ofProcedure(way.Result())
}

// helperFunction is the function that a helper gives a procedure, with the
// arguments of the helper's call under the names it reads.
func (h *tsLogin) helperFunction(w *logincheck.Within) *logincheck.Function {
	if w == nil {
		return nil
	}
	vs := h.value(w.File, w.Scope, w.Expression, 0)
	if len(vs) != 1 || vs[0].K != logincheck.Func {
		return nil
	}
	fn := *vs[0].F
	fn.Name, fn.Env = "", maps.Clone(fn.Env)
	if fn.Env == nil {
		fn.Env = map[string]logincheck.Value{}
	}
	for name, a := range w.Arguments {
		if given := h.value(a.File, a.Scope, a.Expression, 0); a.File != "" && len(given) == 1 {
			fn.Env[name] = given[0]
		}
	}
	return &fn
}

// ofProcedure names the row that read the checks of a procedure.
func ofProcedure(r logincheck.Result) logincheck.Result {
	for i := range r.Checks {
		if r.Checks[i].Rule == "LC-3" && r.Checks[i].Place != logincheck.PlaceFile {
			r.Checks[i].Rule = "LC-13"
		}
	}
	return r
}

// trpcAdapter reads the code around an adapter: what runs before it takes a
// request. made is the createContext option where that code gives it; unread
// says that a step before the procedure was not read.
func (h *tsLogin) trpcAdapter(way *logincheck.Way, s *logincheck.Served, info *routeInfo, state map[string]logincheck.Value) (made logincheck.Value, unread bool) {
	switch strings.TrimPrefix(s.Module, trpcAdapters) + "#" + s.Adapter {
	case "standalone#createHTTPServer":
		if !s.OptionsRead {
			way.AddReason(logincheck.CauseUnread, logincheck.Step{}, "")
			return made, true
		}
		if m, ok := s.Options["middleware"]; ok {
			step := logincheck.Step{Name: middlewareLabel(m), File: s.File, Line: s.Line, Place: logincheck.PlaceServer}
			return made, h.middleware(way, step, s.File, s.Scope, m, state, false)
		}
		return made, false
	case "next#createNextApiHandler", "fetch#fetchRequestHandler":
		n := info.node
		if n.File != s.File || n.Attributes["framework"] == nil {
			break
		}
		pages := n.Attributes["framework"] == "nextjs_pages"
		unread = h.nextFile(way, n)
		if pages {
			if e, _, ok := h.exported(n.File, n.Attributes, true); ok && e.Kind == "call_expression" && e.Offset == s.Call.Offset {
				// The adapter is the route itself.
				return made, unread
			}
		}
		if pages {
			h.l.pagesHandler(info)
		} else if identity, _ := n.Attributes["handler"].(string); identity != "" {
			if ref, ok := h.l.byIdentity(identity); ok {
				info.handler = &ref
			}
		}
		fn := h.nextFunction(info, pages)
		if fn == nil {
			break
		}
		args := tsParams(nil, !pages)
		ends, ok := logincheck.Follow(h, fn, args, state, logincheck.Depth)
		if h.serving.calls == 0 {
			// The adapter stands in code that is not followed.
			break
		}
		step := logincheck.Step{Name: fn.Name, Function: fn.ID, File: fn.File, Line: fn.Fn.Line, Place: logincheck.PlaceApp, DefinedFile: fn.File, DefinedLine: fn.Fn.Line}
		made = h.serving.context
		return made, addJudged(way, step, []logincheck.Judged{logincheck.Judge(ends, ok, logincheck.ReturnEnds)}, state, unread) || unread
	}
	// Another server: the code in front of the adapter is not read.
	way.AddReason(logincheck.CauseUnread, logincheck.Step{}, "")
	return made, true
}

// trpcContext runs the function that makes the context: what it returns is
// what the middleware and the procedure read as ctx.
func (h *tsLogin) trpcContext(way *logincheck.Way, s *logincheck.Served, made logincheck.Value, state map[string]logincheck.Value, before bool) bool {
	named := false
	if made.K != logincheck.Func {
		e, ok := s.Options["createContext"]
		named = ok && (e.Kind == "identifier" || e.Kind == "member_expression")
		if !ok {
			if !s.OptionsRead {
				way.AddReason(logincheck.CauseUnread, logincheck.Step{}, "")
			}
			// Without the option the context is empty.
			return !s.OptionsRead
		}
		if vs := h.value(s.File, s.Scope, e, 0); len(vs) == 1 {
			made = vs[0]
		}
		if made.K != logincheck.Func {
			way.AddReason(logincheck.CauseFunction, logincheck.Step{Name: middlewareLabel(e), File: s.File, Line: s.Line, Place: logincheck.PlaceApp}, "")
			return true
		}
	}
	f := made.F
	step := logincheck.Step{Name: f.Name, Function: f.ID, File: f.File, Line: f.Fn.Line, Place: logincheck.PlaceApp, DefinedFile: f.File, DefinedLine: f.Fn.Line}
	if !named || step.Name == "" {
		step.Name = "createContext"
	}
	args := []logincheck.Value{{K: logincheck.Fields, Open: true, P: map[string]logincheck.Value{"req": thing(logincheck.ThingRequest), "res": thing(tsResponse)}}}
	ends, ok := logincheck.Follow(h, f, args, nil, logincheck.Depth)
	j := askJudged(h, f, args, nil, ends, ok, logincheck.ReturnPasses)
	unread := addJudged(way, step, []logincheck.Judged{j}, state, before)
	first := true
	for _, e := range ends {
		if e.Kind != logincheck.EndReturn {
			continue
		}
		v := e.Value
		if v.K != logincheck.Fields && v.K != logincheck.Missing || v.Open {
			// It may hold a user that is not read.
			unread = true
		}
		got := map[string]logincheck.Value{}
		for k, m := range v.P {
			if m.K == logincheck.Missing && logincheck.UserName(k) {
				m.Cred = true
			}
			got[k] = m
		}
		if first {
			for k, m := range got {
				state[k] = m
			}
			first = false
			continue
		}
		for k, m := range got {
			if old, ok := state[k]; !ok || old.K != m.K || m.K == logincheck.Fields || m.K == logincheck.Present {
				state[k] = logincheck.Value{Cred: m.Cred || old.Cred}
			}
		}
		for k, old := range state {
			if _, ok := got[k]; !ok && !strings.HasPrefix(k, "\x00") {
				state[k] = logincheck.Value{Cred: old.Cred}
			}
		}
	}
	return unread
}
