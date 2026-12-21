package routes

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// echo v4 and gorilla/mux (task T098, ADR 0101; docs/extract/routes.md,
// rows GE-* and GM-*). Both frameworks reuse the Go router payload, the
// objects, bindings, roots and serving positions of the T023 rows; this
// file holds what differs: echo's registration arguments and templates,
// mux's route chains, subrouters and templates, and the precedence rows
// GE-C2 (a replaced echo route) and GM-C2 (mux's first match).

// goMuxRouteMethods are the gorilla/mux methods of a route chain: the
// Router methods that start a route and the Route methods that refine it.
var goMuxRouteMethods = map[string]bool{
	"Handle": true, "HandleFunc": true, "NewRoute": true, "Path": true, "PathPrefix": true, "Methods": true, "Name": true,
	"Handler": true, "HandlerFunc": true,
	"Host": true, "Headers": true, "HeadersRegexp": true, "Queries": true, "Schemes": true, "MatcherFunc": true, "BuildVarsFunc": true,
}

// goMuxMatchers are the Route matchers other than the path and the
// method (GM-R1's refusal matcher_condition).
var goMuxMatchers = map[string]bool{"Host": true, "Headers": true, "HeadersRegexp": true, "Queries": true, "Schemes": true, "MatcherFunc": true, "BuildVarsFunc": true}

// muxBase unwinds a mux route chain from its outermost call: the calls
// innermost first and the expression they start from.
func goMuxUnwind(e *facts.GoExpr) ([]*facts.GoExpr, *facts.GoExpr) {
	var chain []*facts.GoExpr
	cur := e
	for cur != nil && cur.Kind == facts.GoCall && cur.Callee != nil && cur.Callee.Kind == facts.GoSelector && cur.Callee.Object != nil && goMuxRouteMethods[cur.Callee.Name] {
		chain = append([]*facts.GoExpr{cur}, chain...)
		cur = cur.Callee.Object
	}
	return chain, cur
}

// muxBase evaluates the start of a mux route chain: the proven mux
// objects it holds, or ok false when it is no mux object (another
// framework's call, an import).
func (l *goLinker) muxBase(at goAt, base *facts.GoExpr, site string) (goValue, bool) {
	if base == nil {
		return goValue{}, false
	}
	if _, isImport := l.importOf(at, base); isImport {
		return goValue{}, false
	}
	recv := l.eval(at, base, site)
	if len(recv.objects) == 0 {
		return goValue{}, false
	}
	gorilla := false
	for _, id := range recv.objects {
		gorilla = gorilla || l.objects[id].framework == goGorilla
	}
	if !gorilla {
		return goValue{}, false
	}
	return recv, true
}

// muxRoute reads a router call that is a mux route chain on mux objects
// (GM-R1, GM-R2); false when the call is no such chain (other frameworks
// read it). A chain the contract claims nothing for but that mux still
// tries in order is kept as an opaque earlier route of GM-C2 (T108).
func (l *goLinker) muxRoute(at goAt, c *facts.GoRouteCall, site string) bool {
	chain, base := goMuxUnwind(&c.Call)
	if len(chain) == 0 {
		return false
	}
	recv, ok := l.muxBase(at, base, site+"/mux")
	if !ok {
		return false
	}
	file := at.rec.file
	if !recv.proven() || l.framework(recv) != goGorilla {
		l.count(file, site, goReceiverUnproven)
		return true
	}
	reg := goRegistration{file: file, site: site, record: at.rec, call: c, framework: goGorilla, objects: recv.objects, conditional: conditional(at)}
	if recv.viaField {
		reg.assume = []string{goFieldAssumption}
	}
	var pathArg *facts.GoExpr
	paths, methodCalls := 0, 0
	var methods []string
	matcher, dynMethod := false, false
	var dynMethodArg facts.GoExpr
	forms := map[string]bool{}
	for i, call := range chain {
		name := call.Callee.Name
		args := call.Args
		switch {
		case (name == "Handle" || name == "HandleFunc") && i == 0 && len(args) == 2:
			forms["`r."+name+"(p, "+map[string]string{"Handle": "h", "HandleFunc": "f"}[name]+")`"] = true
			paths++
			pathArg, reg.handler = &args[0], &args[1]
		case (name == "Path" || name == "PathPrefix") && len(args) == 1:
			paths++
			pathArg = &args[0]
			if name == "PathPrefix" {
				reg.prefixRoute = true
			} else {
				forms["`r.Path(p)`"] = true
			}
		case (name == "Handler" || name == "HandlerFunc") && i > 0 && len(args) == 1:
			reg.handler = &args[0]
		case name == "Methods":
			methodCalls++
			forms["`.Methods(ms...)`"] = true
			for k := range args {
				m, ok := l.method(at, &args[k])
				if !ok {
					if !dynMethod {
						dynMethodArg = args[k]
					}
					dynMethod = true
					continue
				}
				m = strings.ToUpper(m)
				if !goHasString(methods, m) {
					methods = append(methods, m)
				}
			}
		case name == "Name" && len(args) == 1, name == "NewRoute" && i == 0 && len(args) == 0:
		case goMuxMatchers[name]:
			matcher = true
		default:
			// A chain no row reads (wrong arity, a Handler on a router).
			l.count(file, site, goReceiverUnproven)
			return true
		}
	}
	if dynMethod {
		// A method only known at run time: the route may take any
		// method at its path (GM-C2's opaque routes).
		l.count(file, site, goDynamicMethod)
		l.diagnostic(file, "route_dynamic_methods", goArgText(dynMethodArg), c.Span)
		l.muxOpaqueRoute(at, reg, pathArg, paths, nil)
		return true
	}
	if reg.handler == nil {
		// A route without a handler serves nothing the contract claims,
		// but mux still matches it (and answers 404).
		l.muxOpaqueRoute(at, reg, pathArg, paths, methods)
		return true
	}
	if l.handlerHoldsRouter(at, reg.handler, site) {
		// A router as a route's handler is no route (GR-C4's handler
		// rule); its own routes stay unmounted, and the route takes
		// every request at its path (B1 of T108).
		l.handlerRouters(at, reg.handler, file, site, c.Span)
		l.muxOpaqueRoute(at, reg, pathArg, paths, methods)
		return true
	}
	if paths != 1 || methodCalls > 1 || methodCalls == 1 && len(methods) == 0 {
		l.count(file, site, goInvalidPattern)
		l.diagnostic(file, "route_invalid_pattern", goArgText(c.Call), c.Span)
		l.muxOpaqueRoute(at, reg, nil, 0, methods)
		return true
	}
	pattern, literal, ok := l.constant(at, pathArg)
	if !ok {
		l.count(file, site, goDynamicPattern)
		l.diagnostic(file, "route_dynamic_pattern", goArgText(*pathArg), c.Span)
		l.muxOpaqueRoute(at, reg, nil, 0, methods)
		return true
	}
	if c.Context != facts.GoCallStatement {
		// The chain's value is bound to a name, returned or passed on:
		// later calls may add matchers or replace its handler.
		l.count(file, site, goRouteBound)
		l.muxOpaqueRoute(at, reg, pathArg, paths, methods)
		return true
	}
	l.tag("GR-P1")
	reg.resolution = "constant"
	if literal {
		reg.resolution = "literal"
	}
	reg.pattern, reg.name = pattern, pattern
	if pattern != "" && !strings.HasPrefix(pattern, "/") {
		// mux refuses the path (the route never matches).
		l.count(file, site, goInvalidPattern)
		l.diagnostic(file, "route_invalid_pattern", goArgText(*pathArg), c.Span)
		return true
	}
	if strings.Contains(pattern, "{*") {
		// A {*...} variable would read as GM-R2's wildcard; mux serves
		// it as a variable, so it stays an earlier route (B4 of T108).
		l.count(file, site, goInvalidPattern)
		l.diagnostic(file, "route_invalid_pattern", goArgText(*pathArg), c.Span)
		l.muxOpaqueRoute(at, reg, pathArg, paths, methods)
		return true
	}
	if pattern == "" {
		// An empty path is no template of its own (GM-P1); on a
		// subrouter mux matches the prefix itself.
		l.count(file, site, goInvalidPattern)
		l.muxOpaqueRoute(at, reg, pathArg, paths, methods)
		return true
	}
	if _, form, ok := goMuxRaw(pattern); !ok && form == goInvalidPattern {
		// A variable regexp mux cannot use (B5 of T108): it panics or
		// never matches the route.
		l.count(file, site, goInvalidPattern)
		return true
	}
	switch {
	case matcher:
		l.count(file, site, goMatcherCondition)
		reg.noPath = goMatcherCondition
	case reg.prefixRoute && !strings.HasSuffix(pattern, "/"):
		l.count(file, site, goPrefixPartial)
		reg.noPath = goPrefixPartial
	default:
		if _, form, ok := goMuxRaw(pattern); !ok {
			l.count(file, site, form)
			reg.noPath = form
		}
	}
	if reg.prefixRoute {
		l.tag("GM-R2")
	} else {
		l.tag("GM-R1")
		for f := range forms {
			l.tag("GM-R1/" + f)
		}
	}
	if len(methods) == 0 {
		methods = []string{"ANY"}
	}
	for _, m := range methods {
		r := reg
		r.method = m
		r.order = len(l.registrations)
		l.registrations = append(l.registrations, r)
	}
	return true
}

// muxOpaqueRoute keeps a mux route the contract claims nothing for as an
// opaque earlier route of GM-C2 (T108): at its constant path (a prefix
// route at its subtree), or at any path below its router when the path
// is not one constant; with its constant methods, ANY without them. A
// path mux refuses (no leading '/') never matches and is dropped.
func (l *goLinker) muxOpaqueRoute(at goAt, reg goRegistration, pathArg *facts.GoExpr, paths int, methods []string) {
	o := goOpaque{reg: reg}
	p, _, known := "", false, false
	if paths == 1 && pathArg != nil {
		p, _, known = l.constant(at, pathArg)
	}
	switch {
	case !known:
		o.all = true
		o.reg.pattern, o.reg.prefixRoute = "/", true
	case p != "" && !strings.HasPrefix(p, "/"):
		return
	default:
		o.reg.pattern = p
	}
	l.addOpaque(o, methods)
}

// addOpaque records one opaque route per method (ANY without methods).
func (l *goLinker) addOpaque(o goOpaque, methods []string) {
	if len(methods) == 0 {
		methods = []string{"ANY"}
	}
	for _, m := range methods {
		x := o
		x.reg.method = m
		l.opaques = append(l.opaques, x)
	}
}

// goHasString reports s in list.
func goHasString(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// handlerHoldsRouter reports a route handler that holds router objects
// directly (a router served as another router's route).
func (l *goLinker) handlerHoldsRouter(at goAt, h *facts.GoExpr, site string) bool {
	return len(l.eval(at, h, site+"/h").objects) > 0
}

// goOpaque is an echo or mux route the contract claims nothing for but
// whose requests GE-C2 or GM-C2 must still count (task T108). reg holds
// its objects, position and method, and unless all its pattern (mux: a
// prefix route at its subtree).
type goOpaque struct {
	reg goRegistration
	// all: any path below its router (echo: any template of the router).
	all bool
	// static: echo Static at reg.pattern (any template starting with it).
	static bool
	// inside is a mux subrouter whose own routes it does not shadow (its
	// NotFoundHandler or MethodNotAllowedHandler).
	inside string
}

// muxSubrouter reads X.Subrouter() (GM-O1): X must be r.PathPrefix(p) on
// mux objects; a subrouter of any other route chain on them is
// matcher_condition. ok is false when X is no mux route chain.
func (l *goLinker) muxSubrouter(at goAt, e *facts.GoExpr, site string) (goValue, bool) {
	if e.Callee == nil || e.Callee.Name != "Subrouter" || len(e.Args) != 0 {
		return goValue{}, false
	}
	chain, base := goMuxUnwind(e.Callee.Object)
	if len(chain) == 0 {
		return goValue{}, false
	}
	recv, ok := l.muxBase(at, base, site+"/mux")
	if !ok {
		return goValue{}, false
	}
	if !recv.proven() || l.framework(recv) != goGorilla {
		l.count(at.rec.file, site, goReceiverUnproven)
		return goUnproven(), true
	}
	x := chain[0]
	if len(chain) != 1 || x.Callee.Name != "PathPrefix" || len(x.Args) != 1 {
		l.count(at.rec.file, site, goMatcherCondition)
		l.matcherSubrouter(at, e, chain, recv)
		return goUnproven(), true
	}
	var out []string
	for _, parent := range recv.objects {
		o := goObject{id: site + "<" + parent, framework: goGorilla, kind: "muxSub", file: at.rec.file, parent: parent, prefix: &x.Args[0], at: at, expr: e}
		if recv.viaField {
			o.assume = []string{goFieldAssumption}
		}
		o.conditional = conditional(at) || l.reachCond(at, base, parent, map[string]bool{})
		out = append(out, l.object(o))
	}
	l.tag("GM-O1")
	sort.Strings(out)
	return goObjects(out...), true
}

// matcherSubrouter keeps a subrouter GM-O1 refuses (matcher_condition)
// as an opaque earlier route of GM-C2 (T108): its routes are not read, but
// mux tries them at the subrouter's position, below its constant path or
// prefix (any path otherwise), with its constant methods.
func (l *goLinker) matcherSubrouter(at goAt, e *facts.GoExpr, chain []*facts.GoExpr, recv goValue) {
	span := l.callSpan(at, e)
	key := fmt.Sprintf("sub %s:%d:%d", at.rec.file, span.StartLine, span.StartColumn)
	if l.seenOnce(key) {
		return
	}
	c := &facts.GoRouteCall{Kind: facts.GoCallRouter, Call: *e, Block: at.block, Span: span}
	reg := goRegistration{file: at.rec.file, site: key, record: at.rec, call: c, framework: goGorilla, objects: recv.objects, conditional: conditional(at)}
	var pathArg *facts.GoExpr
	paths := 0
	var methods []string
	dyn := false
	for _, call := range chain {
		switch call.Callee.Name {
		case "Path", "PathPrefix":
			if len(call.Args) == 1 {
				pathArg = &call.Args[0]
			}
			paths++
		case "Methods":
			for k := range call.Args {
				m, ok := l.method(at, &call.Args[k])
				if !ok {
					dyn = true
					continue
				}
				if m = strings.ToUpper(m); !goHasString(methods, m) {
					methods = append(methods, m)
				}
			}
		}
	}
	if dyn {
		methods = nil
	}
	o := goOpaque{reg: reg}
	p, _, known := "", false, false
	if paths == 1 && pathArg != nil {
		p, _, known = l.constant(at, pathArg)
	}
	switch {
	case !known:
		o.all = true
		o.reg.pattern, o.reg.prefixRoute = "/", true
	case p != "" && !strings.HasPrefix(p, "/"):
		return
	default:
		// The subrouter's routes are the prefix itself and paths below
		// it ("/" + its own templates).
		o.reg.pattern, o.reg.prefixRoute = strings.TrimRight(p, "/")+"/", true
	}
	l.addOpaque(o, methods)
}

// muxNotFound reads x.NotFoundHandler or x.MethodNotAllowedHandler (an
// assignment's target) on mux subrouters (T108 B3): mux then answers
// every request below the subrouter's prefix itself, so the subrouter is
// an opaque earlier route of GM-C2 at its whole prefix, any method, for
// every route but its own. read reports mux objects: the field keeps the
// router where it is (no escape).
func (l *goLinker) muxNotFound(at goAt, sel *facts.GoExpr, site string) (read bool) {
	if sel.Object == nil || sel.Name != "NotFoundHandler" && sel.Name != "MethodNotAllowedHandler" {
		return false
	}
	if _, isImport := l.importOf(at, sel.Object); isImport {
		return false
	}
	recv := l.eval(at, sel.Object, site+"/nf")
	if !recv.proven() || l.framework(recv) != goGorilla {
		return false
	}
	for _, id := range l.concreteObjects(recv.objects, map[string]bool{}) {
		o := l.objects[id]
		if o == nil || o.framework != goGorilla || o.kind != "muxSub" {
			continue
		}
		key := "nf " + id
		if l.seenOnce(key) {
			continue
		}
		span := l.callSpan(o.at, o.expr)
		c := &facts.GoRouteCall{Kind: facts.GoCallRouter, Call: *o.expr, Block: o.at.block, Span: span}
		reg := goRegistration{file: o.at.rec.file, site: key, record: o.at.rec, call: c, framework: goGorilla, objects: []string{o.parent}, conditional: o.conditional}
		x := goOpaque{reg: reg, inside: id}
		if p, _, ok := l.constant(o.at, o.prefix); ok && strings.HasPrefix(p, "/") {
			x.reg.pattern, x.reg.prefixRoute = strings.TrimRight(p, "/")+"/", true
		} else {
			x.all = true
			x.reg.pattern, x.reg.prefixRoute = "/", true
		}
		l.addOpaque(x, nil)
	}
	return true
}

// concreteObjects follows parameter objects to the objects bound to them.
func (l *goLinker) concreteObjects(ids []string, seen map[string]bool) []string {
	var out []string
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		o := l.objects[id]
		if o != nil && o.kind == "param" {
			var bound []string
			for _, b := range l.bindings {
				if b.param == id {
					bound = append(bound, b.object)
				}
			}
			out = append(out, l.concreteObjects(bound, seen)...)
			continue
		}
		out = append(out, id)
	}
	return out
}

// within reports that object id is sub or made from it (parents and
// parameter bindings).
func (l *goLinker) within(id, sub string, seen map[string]bool) bool {
	if id == sub {
		return true
	}
	if seen[id] {
		return false
	}
	seen[id] = true
	o := l.objects[id]
	if o == nil {
		return false
	}
	if o.kind == "param" {
		for _, b := range l.bindings {
			if b.param == id && l.within(b.object, sub, seen) {
				return true
			}
		}
		return false
	}
	return o.parent != "" && l.within(o.parent, sub, seen)
}

// muxPrefix checks a constant subrouter prefix: mux refuses one not
// starting with '/' (the subrouter then matches nothing).
func (l *goLinker) muxPrefix(file, site, text string) string {
	if text != "" && !strings.HasPrefix(text, "/") {
		l.count(file, site, goInvalidPattern)
		return goInvalidPattern
	}
	return ""
}

// echoMethods reads an echo registration's methods and argument positions
// (GE-R1, GE-R2): ok false when the call registers no claimed route.
func (l *goLinker) echoMethods(at goAt, c *facts.GoRouteCall, site string, reg *goRegistration) (methods []string, patternArg, handlerArg int, ok bool) {
	e := &c.Call
	name := e.Callee.Name
	args := e.Args
	file := at.rec.file
	switch name {
	case "Static", "StaticFS":
		l.count(file, site, goStaticUnread)
		if len(args) >= 2 {
			// GE-C2 (T108): its GET routes may replace a route below
			// its prefix.
			l.echoOpaque(at, *reg, &args[0], []string{"GET"}, true)
		}
		return nil, 0, 0, false
	case "RouteNotFound":
		l.count(file, site, goNotFoundRoute)
		return nil, 0, 0, false
	case "File", "FileFS":
		first := map[string]int{"File": 2, "FileFS": 3}[name]
		if len(args) < first {
			return nil, 0, 0, false
		}
		reg.static = name
		for _, a := range args[first:] {
			reg.middleware = append(reg.middleware, goArgText(a))
		}
		return []string{"GET"}, 0, -1, true
	case "Add", "Match":
		if len(args) < 3 {
			return nil, 0, 0, false
		}
		var list []string
		var ok bool
		if name == "Add" {
			var m string
			m, ok = l.method(at, &args[0])
			list = []string{m}
		} else {
			list, ok = l.methodList(at, &args[0])
		}
		if !ok {
			l.count(file, site, goDynamicMethod)
			l.diagnostic(file, "route_dynamic_methods", goArgText(args[0]), c.Span)
			// GE-C2 (T108): it may replace a route of any method at its
			// template.
			l.echoOpaque(at, *reg, &args[1], nil, false)
			return nil, 0, 0, false
		}
		for _, m := range list {
			if !goGinMethod.MatchString(m) {
				// echo stores the method as written; a request method is
				// upper case.
				l.count(file, site, goInvalidPattern)
				l.diagnostic(file, "route_invalid_pattern", goArgText(args[0]), c.Span)
				return nil, 0, 0, false
			}
		}
		methods, patternArg, handlerArg = list, 1, 2
	case "Any":
		methods, handlerArg = []string{"ANY"}, 1
	default:
		methods, handlerArg = []string{name}, 1
	}
	if len(args) <= handlerArg {
		return nil, 0, 0, false
	}
	for _, a := range args[handlerArg+1:] {
		reg.middleware = append(reg.middleware, goArgText(a))
	}
	return methods, patternArg, handlerArg, true
}

// echoOpaque keeps an echo registration the contract claims nothing for
// as a replacing registration of GE-C2 (T108): at its constant pattern
// (Static: every template starting with it), at any template otherwise;
// with methods, ANY without them.
func (l *goLinker) echoOpaque(at goAt, reg goRegistration, pattern *facts.GoExpr, methods []string, static bool) {
	o := goOpaque{reg: reg, static: static}
	p, _, ok := "", false, false
	if pattern != nil {
		p, _, ok = l.constant(at, pattern)
	}
	if ok {
		o.reg.pattern = p
	} else {
		o.all, o.static = true, false
		o.reg.pattern = ""
	}
	l.addOpaque(o, methods)
}

// echoPattern tags an echo registration's row and refuses a pattern
// echo's template cannot be read from (GE-P1).
func (l *goLinker) echoPattern(file, site string, reg *goRegistration, name string) {
	switch name {
	case "File":
		l.tag("GE-R2")
		l.tag("GE-R2/`File(p, file, mw...)`")
	case "FileFS":
		l.tag("GE-R2")
		l.tag("GE-R2/`FileFS(p, file, fs, mw...)`")
	case "Any":
		l.tag("GE-R1")
		l.tag("GE-R1/`Any(p, h, mw...)`")
	case "Add":
		l.tag("GE-R1")
		l.tag("GE-R1/`Add(m, p, h, mw...)`")
	case "Match":
		l.tag("GE-R1")
		l.tag("GE-R1/`Match(ms, p, h, mw...)`")
	default:
		l.tag("GE-R1")
		l.tag("GE-R1/`GET/POST/PUT/PATCH/DELETE/HEAD/OPTIONS/CONNECT/TRACE(p, h, mw...)`")
	}
	p := reg.pattern
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	if _, form, ok := goEchoRaw(p); !ok {
		l.count(file, site, form)
		reg.noPath = form
	}
}

// goEchoName is an echo parameter name this reading accepts.
var goEchoName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// goEchoRaw normalises an echo raw path (GE-P1): normalizePathSlash, then
// :x segments to {x} and a final * segment to {*}. form names the
// refusal when ok is false.
func goEchoRaw(raw string) (out, form string, ok bool) {
	if raw == "" {
		raw = "/"
	} else if raw[0] != '/' {
		raw = "/" + raw
	}
	if strings.Contains(raw, "//") {
		return "", goUncleanPath, false
	}
	if strings.Contains(raw, `\`) {
		return "", goParamInSegment, false
	}
	parts := strings.Split(raw, "/")
	for i, p := range parts {
		switch {
		case strings.HasPrefix(p, ":") && goEchoName.MatchString(p[1:]):
			parts[i] = "{" + p[1:] + "}"
		case p == "*" && i == len(parts)-1:
			parts[i] = "{*}"
		case strings.ContainsAny(p, ":*{}"):
			return "", goParamInSegment, false
		}
	}
	return strings.Join(parts, "/"), "", true
}

// goMuxVar is a mux variable name this reading accepts.
var goMuxVar = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// goMuxRaw normalises a mux template (GM-P1): {x} kept, {x:re} to {x}
// (narrowed reports one), a final {*} (GM-R2's subtree) kept. form names
// the refusal when ok is false.
func goMuxRaw(raw string) (out, form string, ok bool) {
	return goMuxRawNarrowed(raw, nil)
}

func goMuxRawNarrowed(raw string, narrowed *bool) (string, string, bool) {
	if raw == "" || raw[0] != '/' {
		return "", goInvalidPattern, false
	}
	parts := strings.Split(raw, "/")
	for i, p := range parts {
		if (p == "." || p == "..") || p == "" && i > 0 && i < len(parts)-1 {
			return "", goUncleanPath, false
		}
		if !strings.ContainsAny(p, "{}") {
			continue
		}
		if p == "{*}" && i == len(parts)-1 {
			continue
		}
		params := goChiParams(p)
		if len(params) != 1 || p != "{"+params[0]+"}" {
			return "", goParamInSegment, false
		}
		name, re, hasRe := strings.Cut(params[0], ":")
		if !goMuxVar.MatchString(name) {
			return "", goParamInSegment, false
		}
		if hasRe {
			if rx, err := regexp.Compile(re); err != nil || rx.NumSubexp() > 0 {
				// mux never matches the route (a compile error) or
				// panics (a capture group; T108 B5).
				return "", goInvalidPattern, false
			}
			if goRegexpSlash(re) {
				return "", goRegexpParam, false
			}
			if narrowed != nil {
				*narrowed = true
			}
		}
		parts[i] = "{" + name + "}"
	}
	return strings.Join(parts, "/"), "", true
}

// goMuxRegexp is the regexp mux builds for a template (regexp.go
// newRouteRegexp for a path: quoted literals, a variable's pattern or
// [^/]+, anchored), used by GM-C2 to test a static path.
func goMuxRegexp(raw string) (*regexp.Regexp, bool) {
	var b strings.Builder
	b.WriteString("^")
	rest := raw
	for {
		i := strings.IndexByte(rest, '{')
		if i < 0 {
			b.WriteString(regexp.QuoteMeta(rest))
			break
		}
		b.WriteString(regexp.QuoteMeta(rest[:i]))
		params := goChiParams(rest[i:])
		if len(params) == 0 {
			return nil, false
		}
		_, re, hasRe := strings.Cut(params[0], ":")
		if !hasRe {
			re = "[^/]+"
		}
		b.WriteString("(?:" + re + ")")
		rest = rest[i+len(params[0])+2:]
	}
	b.WriteString("$")
	r, err := regexp.Compile(b.String())
	return r, err == nil
}

// goCover is GM-C2's decision whether a route a matches every request
// path of route b.
type goCover int

const (
	goCoverNo goCover = iota
	goCoverYes
	goCoverMaybe
)

// goMuxCovers decides whether mux template a (raw, a final {*} for a
// prefix route) matches every path of template b. A trailing slash is
// not significant (StrictSlash redirects the other form).
func goMuxCovers(a, b string) goCover {
	if strings.HasSuffix(a, "{*}") {
		prefix := strings.TrimSuffix(a, "{*}")
		if strings.HasPrefix(b, prefix) {
			return goCoverYes
		}
		if bp := strings.TrimSuffix(b, "{*}"); bp != b && !strings.Contains(bp, "{") {
			// Both serve subtrees of static prefixes: a takes all of b
			// only when b's prefix starts with a's.
			return goCoverNo
		}
		if i := strings.IndexByte(b, '{'); i >= 0 && i < len(prefix) && strings.HasPrefix(prefix, b[:i]) {
			return goCoverMaybe
		}
		if strings.TrimRight(b, "/") == strings.TrimRight(prefix, "/") {
			return goCoverMaybe
		}
		return goCoverNo
	}
	bStatic := !strings.Contains(b, "{")
	if _, _, ok := goMuxRaw(a); !ok {
		// A template no segment reading covers (a regexp that can
		// match '/'): exact for a static b, unknown otherwise.
		if !bStatic {
			if goMuxLeadDiffers(a, b) {
				return goCoverNo
			}
			return goCoverMaybe
		}
		re, ok := goMuxRegexp(a)
		if !ok {
			return goCoverMaybe
		}
		if re.MatchString(b) || re.MatchString(strings.TrimRight(b, "/")) || re.MatchString(strings.TrimRight(b, "/")+"/") {
			return goCoverYes
		}
		return goCoverNo
	}
	as := strings.Split(strings.TrimRight(a, "/"), "/")
	bs := strings.Split(strings.TrimRight(b, "/"), "/")
	if strings.HasSuffix(b, "{*}") {
		// b serves a subtree: a template of whole segments without a
		// variable that may match '/' matches only part of it.
		return goCoverNo
	}
	if len(as) != len(bs) {
		return goCoverNo
	}
	out := goCoverYes
	for i := range as {
		x, y := as[i], bs[i]
		switch {
		case !strings.HasPrefix(x, "{"):
			if x != y {
				return goCoverNo
			}
		case !strings.Contains(x, ":"):
			// [^/]+ matches any non-empty segment.
		case !strings.HasPrefix(y, "{"):
			re, ok := goMuxRegexp(x)
			if !ok {
				out = goCoverMaybe
			} else if !re.MatchString(y) {
				return goCoverNo
			}
		default:
			out = goCoverMaybe
		}
	}
	return out
}

// goMuxLeadDiffers reports that template a cannot match every path of b:
// a has no variable that may match '/' and b another segment count, or,
// before a's first such variable, a segment of a does not match b's
// static segment there or is static against b's variable.
func goMuxLeadDiffers(a, b string) bool {
	as := strings.Split(strings.TrimRight(a, "/"), "/")
	bs := strings.Split(strings.TrimRight(b, "/"), "/")
	slash := false
	for _, p := range goChiParams(a) {
		if _, re, ok := strings.Cut(p, ":"); ok && goRegexpSlash(re) {
			slash = true
		}
	}
	if !slash && len(as) != len(bs) {
		return true
	}
	for i, x := range as {
		if i >= len(bs) {
			return false
		}
		y := bs[i]
		if !strings.ContainsAny(x, "{}") {
			if strings.ContainsAny(y, "{}") || x != y {
				return true
			}
			continue
		}
		slashVar := false
		for _, p := range goChiParams(x) {
			if _, re, ok := strings.Cut(p, ":"); ok && goRegexpSlash(re) {
				slashVar = true
			}
		}
		if slashVar {
			return false
		}
		if !strings.ContainsAny(y, "{}") {
			if re, ok := goMuxRegexp(x); ok && !re.MatchString(y) {
				return true
			}
		} else if ps := goChiParams(x); len(ps) != 1 || x != "{"+ps[0]+"}" {
			// A segment with literal text takes only some of the
			// values of b's variable.
			return true
		}
	}
	return false
}

// goOrder is how two registrations stand in a router's order: -1 a first,
// 1 b first, 0 unknown (different functions, both inside loops, a
// subrouter made elsewhere).
func (l *goLinker) goOrder(a, b goRegistration) int {
	pa, ra, oka := l.entryPos(a)
	pb, rb, okb := l.entryPos(b)
	if !oka || !okb || ra != rb {
		// GM-C2 across calls (T126): their entries in the
		// lowest router both reach, ordered by the calls that make
		// them.
		return l.callOrder(a, b)
	}
	if goInLoop(a) && goInLoop(b) {
		// Two loops (or one loop holding both) interleave; a loop and
		// a registration outside every loop of the function do not:
		// the whole loop runs at its position (T108).
		return 0
	}
	if goStartBefore(pa, pb) {
		return -1
	}
	if goStartBefore(pb, pa) {
		return 1
	}
	return 0
}

// entryPos is where a registration enters its root's route list: its own
// call when its object is a constructor, or the creation of the subrouter
// made from one, when the subrouter is made in the same function.
func (l *goLinker) entryPos(r goRegistration) (goPos, *goRecord, bool) {
	if len(r.objects) != 1 {
		return goPos{}, nil, false
	}
	o := l.objects[r.objects[0]]
	switch {
	case o == nil:
		return goPos{}, nil, false
	case o.kind == "ctor":
		return goStart(r.call.Span), r.record, true
	case o.kind == "muxSub":
		if p := l.objects[o.parent]; p != nil && p.kind == "ctor" && o.at.rec == r.record {
			// Routes of a subrouter sit at its position in the
			// parent's list (mux addMatcher).
			return o.at.pos, r.record, true
		}
	}
	return goPos{}, nil, false
}

// goInLoop reports a registration inside a for or range body.
func goInLoop(r goRegistration) bool {
	fn := r.record.fn
	for b := r.call.Block; b >= 0 && b < len(fn.Blocks); b = fn.Blocks[b].Parent {
		if fn.Blocks[b].Kind == facts.GoBlockFor {
			return true
		}
		if b == 0 {
			break
		}
	}
	return false
}

func goStartBefore(a, b goPos) bool {
	return a.line < b.line || a.line == b.line && a.col < b.col
}

// goOverlap reports registrations whose methods may take the same
// request.
func goOverlap(a, b string) bool {
	return a == b || a == "ANY" || b == "ANY"
}

// goCoversMethod reports that a's method serves every request method of b.
func goCoversMethod(a, b string) bool {
	return a == "ANY" || a == b
}

// echoMuxRaws are a registration's raw paths per root.
func (l *goLinker) echoMuxRaws(g *goGraph, reg goRegistration) map[string][]string {
	out := map[string][]string{}
	for _, id := range reg.objects {
		for _, c := range g.chains[id] {
			if raw, ok := l.innerPath(reg, c, false); ok {
				out[c.root] = append(out[c.root], raw)
			}
		}
	}
	if len(out) == 0 {
		// A tree no root reaches (an escaped or wrapped router, an
		// unknown prefix above it) still orders its own routes: its
		// unknown-prefix entries rest on the same precedence.
		if raw, tree, ok := l.treeRaw(reg); ok {
			out["tree:"+tree] = []string{raw}
		}
	}
	return out
}

// treeRaw is a registration's raw path relative to its constructor,
// composed through constant echo group and mux subrouter prefixes only.
func (l *goLinker) treeRaw(reg goRegistration) (raw, tree string, ok bool) {
	if len(reg.objects) != 1 {
		return "", "", false
	}
	var prefixes []string
	o := l.objects[reg.objects[0]]
	for o != nil && (o.kind == "muxSub" || o.kind == "echoGroup") {
		p, _, ok := l.constant(o.at, o.prefix)
		if !ok {
			return "", "", false
		}
		prefixes = append([]string{p}, prefixes...)
		o = l.objects[o.parent]
	}
	if o == nil || o.kind != "ctor" {
		return "", "", false
	}
	c := goChain{}
	for _, p := range prefixes {
		if reg.framework == goGorilla {
			c.raw = strings.TrimRight(c.raw, "/") + p
		} else {
			c.raw += p
		}
	}
	raw, ok = l.innerPath(reg, c, false)
	return raw, o.id, ok
}

// precedence applies GE-C2 and GM-C2 to the composed paths. Opaque
// routes (claimed nothing, task T108) count as earlier or replacing
// registrations; they are never refused themselves.
func (l *goLinker) precedence(g *goGraph, allPaths [][]goPathEntry) {
	if g == nil {
		return
	}
	type entry struct {
		i    int // registration index, -1 for an opaque route
		reg  goRegistration
		raws map[string][]string
		op   *goOpaque
	}
	var list []entry
	for i := range l.registrations {
		reg := l.registrations[i]
		if reg.framework != goEcho && reg.framework != goGorilla {
			continue
		}
		if reg.noPath == goInvalidPattern {
			// An invalid path matches nothing.
			continue
		}
		list = append(list, entry{i: i, reg: reg, raws: l.echoMuxRaws(g, reg)})
	}
	for k := range l.opaques {
		o := &l.opaques[k]
		list = append(list, entry{i: -1, reg: o.reg, raws: l.echoMuxRaws(g, o.reg), op: o})
	}
	refuse := func(e entry, form, why string) {
		if e.i < 0 || l.precedenceRefused[e.reg.identity] {
			return
		}
		l.precedenceRefused[e.reg.identity] = true
		allPaths[e.i] = nil
		l.refusedWhy[e.reg.identity] = why
		l.count(e.reg.file, e.reg.site, form)
	}
	for _, b := range list {
		if b.i < 0 || b.reg.noPath != "" || len(allPaths[b.i]) == 0 && l.refusedWhy[b.reg.identity] != "" {
			continue
		}
		for _, a := range list {
			if a.i == b.i && a.i >= 0 || a.reg.framework != b.reg.framework || !goOverlap(a.reg.method, b.reg.method) {
				continue
			}
			if a.op != nil && a.op.inside != "" && l.insideAny(b.reg.objects, a.op.inside) {
				// A subrouter's NotFoundHandler answers only what its
				// own routes do not.
				continue
			}
			for root, braws := range b.raws {
				araws := a.raws[root]
				if len(araws) == 0 {
					continue
				}
				if b.reg.framework == goEcho {
					if !l.echoReplaces(a.op, araws, braws) {
						continue
					}
					l.tag("GE-C2")
					if l.goOrder(a.reg, b.reg) == -1 {
						// echo keeps the later registration.
						continue
					}
					if a.op != nil {
						refuse(b, goRouteReplaced, "a later or unordered registration of this echo router with an unknown pattern or method may replace it")
					} else {
						refuse(b, goRouteReplaced, "another registration of the same method and path on this echo router may replace it")
					}
					continue
				}
				cover := goCoverNo
				for _, x := range araws {
					for _, y := range braws {
						if c := goMuxCovers(x, y); c > cover {
							cover = c
						}
					}
				}
				l.tag("GM-C2")
				if cover == goCoverNo {
					continue
				}
				order := l.goOrder(a.reg, b.reg)
				if order == 1 {
					continue
				}
				switch {
				case a.op != nil:
					refuse(b, goRouteShadowed, "an earlier route of this mux router that claims nothing (an unknown path or method, no handler, a router, a matcher or a not-found handler) may match its requests")
				case a.reg.noPath != "":
					refuse(b, goRouteShadowed, "an earlier route of this mux router with another matcher or a template it does not read may match its requests")
				case order == -1 && cover == goCoverYes && goCoversMethod(a.reg.method, b.reg.method):
					refuse(b, goRouteShadowed, "an earlier route of this mux router matches every request of it")
				case order == -1 && cover == goCoverYes:
					refuse(b, goRouteShadowed, "an earlier route of this mux router matches its path for an overlapping method")
				default:
					refuse(b, goRouteShadowed, "an earlier route of this mux router may match its requests (order or cover not known)")
				}
			}
		}
	}
}

// echoReplaces reports that echo registration a (an opaque one: any
// template, or Static's prefix) may replace b's template.
func (l *goLinker) echoReplaces(op *goOpaque, araws, braws []string) bool {
	switch {
	case op == nil:
		return goEchoSame(araws, braws)
	case op.all:
		return true
	case op.static:
		for _, x := range araws {
			for _, y := range braws {
				tx, _, okx := goEchoRaw(x)
				ty, _, oky := goEchoRaw(y)
				if !okx || !oky || strings.HasPrefix(ty, strings.TrimSuffix(tx, "/")) {
					return true
				}
			}
		}
		return false
	}
	return goEchoSame(araws, braws)
}

// insideAny reports that one of objects is sub or made from it.
func (l *goLinker) insideAny(objects []string, sub string) bool {
	for _, id := range objects {
		if l.within(id, sub, map[string]bool{}) {
			return true
		}
	}
	return false
}

// goEchoSame reports two echo raw path sets holding one template once
// parameter names are dropped (echo keeps one handler per method and
// node).
func goEchoSame(a, b []string) bool {
	for _, x := range a {
		for _, y := range b {
			tx, okx := goEchoKey(x)
			ty, oky := goEchoKey(y)
			if okx && oky && tx == ty {
				return true
			}
		}
	}
	return false
}

func goEchoKey(raw string) (string, bool) {
	t, _, ok := goEchoRaw(raw)
	if !ok {
		return "", false
	}
	return goParamNames.ReplaceAllString(t, "{}"), true
}

// muxNarrowed reports a mux route whose composed template holds a
// variable with a regexp (assumption GR-V6).
func (l *goLinker) muxNarrowed(g *goGraph, reg goRegistration) bool {
	for _, raws := range l.echoMuxRaws(g, reg) {
		for _, raw := range raws {
			n := false
			if _, _, ok := goMuxRawNarrowed(raw, &n); ok && n {
				return true
			}
		}
	}
	return false
}

// echoMuxTemplateRefusal counts the form of a composed echo or mux path
// GR-P2 cannot read (a group prefix that makes it unclean, say).
func (l *goLinker) echoMuxTemplateRefusal(reg goRegistration, raw string) {
	var form string
	var ok bool
	switch reg.framework {
	case goEcho:
		_, form, ok = goEchoRaw(raw)
	case goGorilla:
		_, form, ok = goMuxRaw(raw)
	default:
		return
	}
	if !ok {
		l.count(reg.file, reg.site, form)
		if l.refusedWhy[reg.identity] == "" {
			l.refusedWhy[reg.identity] = fmt.Sprintf("the composed path %q is not read (%s)", raw, form)
		}
	}
}

// goStep is one step of an entry time: a statement position in a record.
type goStep struct {
	rec   *goRecord
	pos   goPos
	block int
}

// entryTimes are the times at which a registration enters the route list
// of each router above it (GM-C2 across calls, T126): its own
// call in its router's list; a subrouter's creation in its parent's list;
// a parameter object's single binding call prefixes the times below it
// (the registrations run inside that call). nil when an object has more
// than one binding or the registration more than one object.
func (l *goLinker) entryTimes(r goRegistration) (map[string][]goStep, []string) {
	if len(r.objects) != 1 {
		return nil, nil
	}
	cur := r.objects[0]
	path := []goStep{{r.record, goStart(r.call.Span), r.call.Block}}
	out := map[string][]goStep{cur: path}
	order := []string{cur}
	for seen := map[string]bool{}; !seen[cur]; {
		seen[cur] = true
		o := l.objects[cur]
		if o == nil {
			break
		}
		if o.kind == "param" {
			var bound *goBinding
			for i := range l.bindings {
				b := &l.bindings[i]
				if b.param != cur {
					continue
				}
				if bound != nil && (bound.object != b.object || bound.at.rec != b.at.rec || bound.at.pos != b.at.pos) {
					return out, order
				}
				bound = b
			}
			if bound == nil {
				break
			}
			path = append([]goStep{{bound.at.rec, bound.at.pos, bound.at.block}}, path...)
			cur = bound.object
			out[cur] = path
			order = append(order, cur)
			continue
		}
		if o.parent == "" || o.at.rec == nil {
			break
		}
		path = []goStep{{o.at.rec, o.at.pos, o.at.block}}
		cur = o.parent
		out[cur] = path
		order = append(order, cur)
	}
	return out, order
}

// callOrder orders two registrations by their entry times in the lowest
// router both reach: the first differing steps must be statements of one
// record outside loops and outside go and defer statements; 0 otherwise
// (GM-C2 then refuses as before).
func (l *goLinker) callOrder(a, b goRegistration) int {
	ta, oa := l.entryTimes(a)
	tb, _ := l.entryTimes(b)
	if ta == nil || tb == nil {
		return 0
	}
	var sa, sb []goStep
	for _, id := range oa {
		if s, ok := tb[id]; ok {
			sa, sb = ta[id], s
			break
		}
	}
	if sa == nil {
		return 0
	}
	for i := 0; i < len(sa) && i < len(sb); i++ {
		x, y := sa[i], sb[i]
		if x.rec == y.rec && x.pos == y.pos {
			continue
		}
		if x.rec != y.rec || goStepInLoop(x) || goStepInLoop(y) || goDeferred(x.rec, x.block) || goDeferred(y.rec, y.block) {
			return 0
		}
		l.tag("GM-C2/call order")
		if goStartBefore(x.pos, y.pos) {
			return -1
		}
		return 1
	}
	return 0
}

// goDeferred reports a position inside a go or defer statement of its
// record (T126 review 2, V2 and V4): the call there runs at no statement
// position (after the function's other statements, or concurrently), so
// it has no registration order and binds no field value.
func goDeferred(rec *goRecord, block int) bool {
	fn := rec.fn
	for b := block; b > 0 && b < len(fn.Blocks); b = fn.Blocks[b].Parent {
		if k := fn.Blocks[b].Kind; k == facts.GoBlockGo || k == facts.GoBlockDefer {
			return true
		}
	}
	return false
}

// goStepInLoop reports a step inside a for or range body of its record.
func goStepInLoop(s goStep) bool {
	fn := s.rec.fn
	for b := s.block; b >= 0 && b < len(fn.Blocks); b = fn.Blocks[b].Parent {
		if fn.Blocks[b].Kind == facts.GoBlockFor {
			return true
		}
		if b == 0 {
			break
		}
	}
	return false
}
