package effectrpc

import (
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	routepaths "github.com/graphvein/graphvein/internal/extract/routes"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// HTTP servers written with Effect (ADR 0153, rows EH-S1 to EH-SU of
// docs/extract/effect-http.md). An API is declared as a value, often in a
// package of its own, and served by handlers that name its groups and
// endpoints. A route stands where its handler is registered.

const (
	onAPI      = "http.HttpApi."
	onGroup    = "http.HttpApiGroup."
	onEndpoint = "http.HttpApiEndpoint."
	onBuilder  = "http.HttpApiBuilder."
)

// FrameworkHTTP is the framework attribute of the routes.
const FrameworkHTTP = "effect"

// Diagnostic codes of the servers.
const (
	diagnosticNotServed = "effect_http_not_served"
	diagnosticPath      = "effect_http_path_unread"
	diagnosticHandlers  = "effect_http_handlers_unread"
)

// endpoint is an HttpApiEndpoint: path is what the router gets.
type endpoint struct {
	name, method, path string
	file               string
	call               facts.ClientCall
	middleware         []string
	// pathless marks a path that is not read.
	pathless bool
}

type apiGroup struct {
	name string
	// site is the place that makes the group: two may have one name.
	site string
	// topLevel marks a group whose endpoints a client has as its own members.
	topLevel  bool
	endpoints []endpoint
	open      bool
}

type apiValue struct {
	name   string
	groups []apiGroup
	open   bool
}

// serverValue is an endpoint, a group, an API, the handlers of a group or a
// router; exactly one is set.
type serverValue struct {
	endpoint *endpoint
	group    *apiGroup
	api      *apiValue
	// handlers are the handlers of group for api.
	handlers bool
	// router marks a router, prefix what it puts before its paths; unread a
	// prefix that is not known.
	router bool
	prefix string
	unread bool
	// layered marks HttpLayerRouter of Effect 3, which puts a further prefix
	// before the ones that are there.
	layered bool
	// older marks the router of @effect/platform that is not read.
	older bool
}

func server(s serverValue) value { return value{kind: serverPart, server: &s} }

var endpointVerbs = map[string]string{"get": "GET", "post": "POST", "put": "PUT", "patch": "PATCH", "del": "DELETE", "delete": "DELETE", "head": "HEAD", "options": "OPTIONS", "query": "QUERY"}

// serverCall reads a call of a function of the library's server modules.
func (l *linker) serverCall(v value, file string, scope int, e facts.RouteExpr) (value, bool) {
	args := e.Args
	switch v.name {
	case onAPI + "make":
		if name, _, ok := l.first(file, scope, args); ok {
			return server(serverValue{api: &apiValue{name: name}}), true
		}
		return value{}, true
	case onGroup + "make":
		if name, _, ok := l.first(file, scope, args); ok {
			return server(serverValue{group: &apiGroup{name: name, site: siteOf(file, e), topLevel: len(args) > 1 && args[1].Properties()["topLevel"].Kind == "true"}}), true
		}
		return value{}, true
	case onEndpoint + "make":
		if method, _, ok := l.first(file, scope, args); ok && len(args) == 1 {
			return value{kind: external, name: onEndpoint + "make " + method, nested: v.nested}, true
		}
		return value{}, true
	}
	verb, ok := strings.CutPrefix(v.name, onEndpoint)
	if !ok {
		return value{}, false
	}
	method := endpointVerbs[verb]
	if m, made := strings.CutPrefix(verb, "make "); made {
		method = m
	}
	name, _, known := l.first(file, scope, args)
	site := l.index(file).ending[end(e)]
	if method == "" || !known || site == nil {
		return value{}, true
	}
	tag("EH-S2")
	p := endpoint{name: name, method: method, file: file, call: *site}
	if len(args) == 1 {
		// Effect 3: HttpApiEndpoint.get("name")`/path/${param}`.
		p.pathless = true
		return server(serverValue{endpoint: &p}), true
	}
	if text, _, ok := l.constant(file, scope, args[1]); ok {
		p.path = text
	} else if text, ok := l.pathText(file, scope, args[1]); ok {
		p.path = text
	} else {
		p.pathless = true
	}
	return server(serverValue{endpoint: &p}), true
}

func (l *linker) first(file string, scope int, args []facts.RouteExpr) (string, string, bool) {
	if len(args) == 0 {
		return "", "", false
	}
	return l.constant(file, scope, args[0])
}

// pathText reads a template of constants: `${PREFIX}/items`.
func (l *linker) pathText(file string, scope int, e facts.RouteExpr) (string, bool) {
	if e.Kind != "template_string" || len(e.Parts()) == 0 {
		return "", false
	}
	var b strings.Builder
	for _, p := range e.Parts() {
		text, _, ok := l.constant(file, scope, p)
		if !ok {
			return "", false
		}
		b.WriteString(text)
	}
	return b.String(), true
}

// tagged reads the template an endpoint of Effect 3 is called with (row
// EH-S2): the parameters are HttpApiSchema.param("name", schema).
func (l *linker) tagged(p endpoint, file string, scope int, args []facts.RouteExpr) value {
	var b strings.Builder
	for _, a := range args {
		switch a.Kind {
		case "string_fragment":
			b.WriteString(strings.Replace(a.Text, ":", "::", 1))
		case "template_substitution":
			if a.Object == nil {
				return value{}
			}
			param := *a.Object
			if param.Kind == "identifier" {
				if _, _, held, ok := l.listOf(file, scope, param); ok {
					param = held
				}
			}
			if param.Kind != "call_expression" || param.Object == nil || len(param.Args) != 2 || l.eval(file, scope, *param.Object).name != "http.HttpApiSchema.param" || param.Args[0].Kind != "literal" {
				p.pathless = true
				return server(serverValue{endpoint: &p})
			}
			b.WriteString(":" + param.Args[0].Name)
		default:
			return value{}
		}
	}
	tag("EH-S2")
	p.path, p.pathless = b.String(), false
	return server(serverValue{endpoint: &p})
}

// prefixed is prefixPath of the library.
func prefixed(path, prefix string) string {
	prefix = strings.TrimSuffix(prefix, "/")
	switch path {
	case "*":
		return prefix + "/*"
	case "/":
		return prefix
	}
	return prefix + path
}

func (g apiGroup) each(change func(*endpoint)) *apiGroup {
	g.endpoints = slices.Clone(g.endpoints)
	for i := range g.endpoints {
		g.endpoints[i].middleware = slices.Clone(g.endpoints[i].middleware)
		change(&g.endpoints[i])
	}
	return &g
}

// with adds middleware to an endpoint or to every one of a group or an API.
func (s serverValue) with(middleware []string) value {
	if len(middleware) == 0 {
		return server(s)
	}
	return s.each(func(p *endpoint) { p.middleware = append(p.middleware, middleware...) })
}

// each changes a copy of every endpoint.
func (s serverValue) each(change func(*endpoint)) value {
	switch {
	case s.endpoint != nil:
		p := *s.endpoint
		p.middleware = slices.Clone(p.middleware)
		change(&p)
		return server(serverValue{endpoint: &p})
	case s.group != nil:
		return server(serverValue{group: s.group.each(change)})
	case s.api == nil:
		return server(s)
	}
	api := *s.api
	api.groups = slices.Clone(api.groups)
	for i := range api.groups {
		api.groups[i] = *api.groups[i].each(change)
	}
	return server(serverValue{api: &api})
}

// serverStep reads a method of an endpoint, a group, an API, handlers or a
// router (rows EH-S1 and EH-S3).
func (l *linker) serverStep(on value, name, file string, scope int, e facts.RouteExpr) value {
	s := *on.server
	args := e.Args
	switch {
	case s.handlers:
		if name == "handle" || name == "handleRaw" || name == "handleAll" {
			return on
		}
		return value{}
	case s.router:
		if name == "prefixed" && len(args) == 1 {
			text, _, ok := l.constant(file, scope, args[0])
			s.unread = s.unread || !ok
			if text = strings.TrimSuffix(text, "/"); s.layered {
				s.prefix = text + s.prefix
			} else {
				s.prefix += text
			}
			return server(s)
		}
		return value{}
	}
	switch name {
	case "prefix":
		if len(args) != 1 {
			return value{}
		}
		tag("EH-S3")
		text, _, ok := l.constant(file, scope, args[0])
		return s.each(func(p *endpoint) {
			p.path, p.pathless = prefixed(p.path, text), p.pathless || !ok
		})
	case "middleware":
		if len(args) != 1 {
			return value{}
		}
		return s.each(func(p *endpoint) { p.middleware = append(p.middleware, clients.Compact(args[0].Text)) })
	case "add":
		if s.group != nil {
			g := *s.group
			for _, a := range l.spread(file, scope, args, 0) {
				if v := l.eval(a.file, a.scope, a.expr); v.kind == serverPart && v.server.endpoint != nil {
					g.endpoints = withEndpoint(g.endpoints, *v.server.endpoint)
				} else {
					g.open = true
				}
			}
			return server(serverValue{group: &g})
		}
		if s.api != nil {
			api := *s.api
			for _, a := range l.spread(file, scope, args, 0) {
				if v := l.eval(a.file, a.scope, a.expr); v.kind == serverPart && v.server.group != nil {
					api.groups = withGroup(api.groups, *v.server.group)
				} else {
					api.open = true
				}
			}
			return server(serverValue{api: &api})
		}
	case "addHttpApi":
		if s.api != nil && len(args) == 1 {
			api := *s.api
			if v := l.eval(file, scope, args[0]); v.kind == serverPart && v.server.api != nil {
				for _, g := range v.server.api.groups {
					api.groups = withGroup(api.groups, g)
				}
				api.open = api.open || v.server.api.open
			} else {
				api.open = true
			}
			return server(serverValue{api: &api})
		}
	}
	if serverKeepers[name] {
		return on
	}
	return value{}
}

// part is Api.groups.<name> or Group.endpoints.<name> (row EH-S3).
func (s serverValue) part(of, name string) value {
	switch {
	case of == "groups" && s.api != nil:
		for i := range s.api.groups {
			if s.api.groups[i].name == name {
				return server(serverValue{group: &s.api.groups[i]})
			}
		}
	case of == "endpoints" && s.group != nil:
		for i := range s.group.endpoints {
			if s.group.endpoints[i].name == name {
				return server(serverValue{endpoint: &s.group.endpoints[i]})
			}
		}
	}
	return value{}
}

// serverKeepers are the methods that leave the names and paths alone.
var serverKeepers = names(`annotate annotateMerge annotateContext annotateEndpoints annotateEndpointsMerge annotateEndpointsContext addError
	setPath setUrlParams setPayload setHeaders addSuccess middlewareEndpoints`)

// withEndpoint and withGroup add by name: a repeated name keeps its place and
// gets the new value, as in the library.
func withEndpoint(list []endpoint, p endpoint) []endpoint {
	out := slices.Clone(list)
	for i := range out {
		if out[i].name == p.name {
			out[i] = p
			return out
		}
	}
	return append(out, p)
}

func withGroup(list []apiGroup, g apiGroup) []apiGroup {
	out := slices.Clone(list)
	for i := range out {
		if out[i].name == g.name {
			out[i] = g
			return out
		}
	}
	return append(out, g)
}

// servedTo is what a call of the library gives the function it gets: the
// handlers of a group (HttpApiBuilder.group), a router (HttpRouter.use).
func (l *linker) servedTo(file string, start int) value {
	p, ok := l.index(file).functions[start]
	for range 3 {
		if !ok || p.call.Expression.Object == nil {
			return value{}
		}
		e := p.call.Expression
		callee := l.eval(file, p.call.Scope, *e.Object)
		switch {
		case callee.kind == external && callee.name == onBuilder+"group" && p.index == 2:
			api := l.eval(file, p.call.Scope, e.Args[0])
			name, _, known := l.constant(file, p.call.Scope, e.Args[1])
			if api.kind != serverPart || api.server.api == nil || !known {
				return value{}
			}
			for i := range api.server.api.groups {
				if g := &api.server.api.groups[i]; g.name == name {
					return server(serverValue{handlers: true, group: g, api: api.server.api})
				}
			}
			return value{}
		case callee.kind == external && callee.name == onBuilder+"Router.use" && p.index == 0:
			return server(serverValue{router: true, older: true})
		case callee.kind == external && (callee.name == "http.HttpRouter.use" || callee.name == "http.HttpLayerRouter.use") && p.index == 0:
			return server(serverValue{router: true, layered: callee.name == "http.HttpLayerRouter.use"})
		case callee.kind == fnMaker || callee.kind == external && (callee.name == "effect.Effect.fn" || callee.name == "effect.Effect.fnUntraced"):
			// Effect.fnUntraced(function* (handlers) { ... }) is given away
			// itself.
			p, ok = l.argumentOf(file, end(e))
		default:
			return value{}
		}
	}
	return value{}
}

// argumentOf finds the call that gets the call ending at an offset.
func (l *linker) argumentOf(file string, at int) (place, bool) {
	x := l.index(file)
	if x.arguments == nil {
		x.arguments = map[int]place{}
		for _, c := range x.ending {
			for i, a := range c.Expression.Args {
				if a.Kind == "call_expression" {
					x.arguments[end(a)] = place{c, i}
				}
			}
		}
	}
	p, ok := x.arguments[at]
	return p, ok
}

// routed is one route of the repository.
type routed struct {
	file, method, pattern string
	call                  facts.ClientCall
	template              string
	readable, served      bool
	// rerouted marks a route whose router the code replaces.
	rerouted          bool
	test, conditional bool
	handler           facts.RouteExpr
	scope             int
	middleware        []string
	declared          *endpoint
	group             string
}

var (
	wordSegment  = regexp.MustCompile(`^[A-Za-z0-9._~@$!',+=&%-]+$`)
	paramSegment = regexp.MustCompile(`^:(\w+)$`)
)

// template is the path template of a router path (row EH-S4): words, `:name`
// as a whole segment and a `*` at the end. Any other form is not read.
func template(path string) (string, bool) {
	if path == "*" {
		path = "/*"
	}
	if !strings.HasPrefix(path, "/") {
		return "", false
	}
	if path == "/" {
		return "/", true
	}
	parts := strings.Split(path[1:], "/")
	for i, p := range parts {
		m := paramSegment.FindStringSubmatch(p)
		switch {
		case m != nil:
			parts[i] = "{" + m[1] + "}"
		case p == "*" && i == len(parts)-1:
			parts[i] = "{*}"
		case !wordSegment.MatchString(p):
			return "", false
		}
	}
	return "/" + strings.Join(parts, "/"), true
}

var routerModules = []string{"http.HttpRouter.", "http.HttpLayerRouter."}

func routerCall(name, function string) bool {
	return slices.ContainsFunc(routerModules, func(m string) bool { return name == m+function })
}

// Routes reads the HTTP routes of Effect servers with their edges, and says
// what is declared and not served.
func Routes(in Input) ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
	paths := facts.Paths(in.TypeScript)
	if !importsPart(in.TypeScript, paths, "http") {
		return nil, nil, nil
	}
	l := newLinker(in)
	l.http = true
	reach := l.newReach()
	var routes []routed
	// served are the groups of the APIs that production code and all code
	// serves, rerouted those behind another router.
	served, rerouted := map[bool]map[string]standing{false: {}, true: {}}, map[string]bool{}
	declared := map[string]map[string]endpoint{}
	handled := map[string]bool{}
	unread, olderRoutes := map[string]int{}, map[string]int{}
	// handle adds the route of the endpoint that a handler is for.
	handle := func(file string, c *facts.ClientCall, group *apiGroup, name string, h facts.RouteExpr, at region) {
		for _, p := range group.endpoints {
			if p.name != name {
				continue
			}
			tag("EH-S1")
			handled[siteOf(p.file, p.call.Expression)] = true
			if p.pathless {
				unread[file]++
				continue
			}
			call := *c
			call.Span = l.span(file, at.from, at.to)
			call.Hash = contract.ContentHash(l.in.Sources[file][at.from:at.to])
			q := p
			routes = append(routes, routed{file: file, method: p.method, pattern: p.path, call: call, handler: h, scope: c.Scope, middleware: p.middleware, declared: &q,
				test: l.test(file), conditional: c.Guarded, group: group.site})
		}
	}
	// grouped are the endpoints of the groups whose handlers stand in the
	// repository; anyGroup says that handlers stand there for a group that is not
	// known.
	grouped, anyGroup := map[string]bool{}, false
	handlers := func(api value, name string, known bool) bool {
		if api.kind != serverPart || api.server.api == nil || !known {
			anyGroup = true
			return false
		}
		found := false
		for _, g := range api.server.api.groups {
			if g.name != name {
				continue
			}
			found = true
			for _, p := range g.endpoints {
				grouped[siteOf(p.file, p.call.Expression)] = true
			}
		}
		anyGroup = anyGroup || !found
		return found
	}
	// layered are the parameters that a function builds a layer from; the value
	// says that the layer goes to another router than the served one.
	layered := map[string]bool{}
	layer := func(file string, c *facts.ClientCall, a value, elsewhere bool) bool {
		elsewhere = elsewhere || reach.rerouted(file, c.Span, c.Expression.Offset)
		if a.kind == passedIn {
			old, known := layered[a.http.root]
			layered[a.http.root] = old || elsewhere
			return !known || elsewhere && !old
		}
		if a.kind != serverPart || a.server.api == nil {
			return false
		}
		for _, g := range a.server.api.groups {
			for _, tests := range []bool{false, true} {
				if tests || !l.test(file) {
					served[tests][g.site] = max(served[tests][g.site], reach.served(file, c.Span, tests))
				}
			}
			rerouted[g.site] = rerouted[g.site] || elsewhere
		}
		return false
	}
	for _, file := range paths {
		if !l.takesPart(file) {
			continue
		}
		test := l.test(file)
		r := l.in.TypeScript[file].Routes
		for i := range r.Clients {
			c := &r.Clients[i]
			e := c.Expression
			if e.Kind != "call_expression" || e.Object == nil {
				continue
			}
			callee := *e.Object
			if callee.Kind == "member_expression" && callee.Object != nil && (callee.Name == "handle" || callee.Name == "handleRaw") && len(e.Args) > 1 {
				on := l.eval(file, c.Scope, *callee.Object)
				if name, _, ok := l.constant(file, c.Scope, e.Args[0]); ok && on.kind == serverPart && on.server.handlers {
					// The handlers before it in the chain are no part of the
					// registration: it starts at the name.
					handle(file, c, on.server.group, name, e.Args[1], region{file, e.Args[0].Offset, end(e)})
				}
				continue
			}
			if callee.Kind == "member_expression" && callee.Object != nil && callee.Name == "handleAll" && len(e.Args) == 1 {
				on := l.eval(file, c.Scope, *callee.Object)
				if on.kind != serverPart || !on.server.handlers {
					continue
				}
				for _, x := range l.index(file).effect.Objects[e.Args[0].Offset] {
					if x.Spread || x.Computed != nil {
						// The entries after it may take the place of these, with a
						// handler for the same endpoint all the same.
						continue
					}
					h := x.Value
					if h.Kind == "object" {
						h = h.Properties()["handler"]
					}
					handle(file, c, on.server.group, x.Key, h, region{file, l.offset(file, x.Line, x.Column), l.offset(file, x.EndLine, x.EndColumn)})
				}
				continue
			}
			if !named(callee, "make", "get", "post", "put", "patch", "del", "delete", "head", "options", "query", "add", "addAll", "layer", "api", "addHttpApi", "group") && callee.Kind != "call_expression" {
				continue
			}
			v := l.eval(file, c.Scope, callee)
			if v.kind == method && v.name == "add" && v.inner != nil && v.inner.kind == serverPart && v.inner.server.router {
				l.routerRoute(&routes, unread, file, c, e.Args, v.inner.server, test)
				continue
			}
			if !test && len(e.Args) > 1 && callee.Kind == "member_expression" && callee.Object != nil {
				_, verb := routerVerbs[callee.Name]
				if verb && (v.kind == external && v.nested && v.name == "http.HttpRouter."+callee.Name || v.kind == method && v.inner != nil && v.inner.kind == serverPart && v.inner.server.older) {
					tag("EH-SU")
					olderRoutes[file]++
					continue
				}
				if callee.Name == "add" && len(e.Args) > 2 && v.kind == unknown && l.someRouter(file, c.Scope, *callee.Object, e.Args) {
					tag("EH-SU")
					unread[file]++
					continue
				}
			}
			if v.kind != external {
				continue
			}
			switch {
			case strings.HasPrefix(v.name, onEndpoint):
				if m := l.eval(file, c.Scope, e); m.kind == serverPart && m.server.endpoint != nil && !test {
					p := *m.server.endpoint
					if declared[file] == nil {
						declared[file] = map[string]endpoint{}
					}
					declared[file][siteOf(p.file, p.call.Expression)] = p
				}
			case routerCall(v.name, "add"):
				l.routerRoute(&routes, unread, file, c, e.Args, &serverValue{router: true}, test)
			case routerCall(v.name, "addAll") && len(e.Args) > 0:
				s := serverValue{router: true}
				if len(e.Args) > 1 {
					if p, ok := e.Args[1].Properties()["prefix"]; ok {
						text, _, known := l.constant(file, c.Scope, p)
						s.prefix, s.unread = strings.TrimSuffix(text, "/"), !known
					} else if e.Args[1].Kind != "object" || e.Args[1].Spread() {
						s.unread = true
					}
				}
				list := l.index(file).effect.Arrays[e.Args[0].Offset]
				if e.Args[0].Kind != "array" || list == nil {
					unread[file]++
				}
				for _, a := range list {
					inner := l.index(file).ending[end(a)]
					if a.Kind != "call_expression" || inner == nil || inner.Expression.Object == nil || !routerCall(l.eval(file, inner.Scope, *inner.Expression.Object).name, "route") {
						unread[file]++
						continue
					}
					l.routerRoute(&routes, unread, file, inner, inner.Expression.Args, &s, test)
				}
			case v.name == onBuilder+"group" && len(e.Args) > 2 && !test:
				api := l.eval(file, c.Scope, e.Args[0])
				name, _, known := l.constant(file, c.Scope, e.Args[1])
				if api.kind != either && handlers(api, name, known) {
					continue
				}
				for _, one := range api.either {
					handlers(one, name, known)
				}
				// The handlers of a group that is not read: each is a route.
				within := region{file, e.Args[2].Offset, end(e.Args[2])}
				for _, h := range r.Clients {
					x := h.Expression
					if x.Kind == "call_expression" && x.Object != nil && named(*x.Object, "handle", "handleRaw") && len(x.Args) > 1 && x.Args[0].Kind == "literal" && within.holds(file, x.Args[0].Offset) {
						tag("EH-SU")
						unread[file]++
					}
				}
			case v.name == onBuilder+"layer" || v.name == onBuilder+"api" || v.name == "http.HttpLayerRouter.addHttpApi":
				if len(e.Args) > 0 {
					layer(file, c, l.eval(file, c.Scope, e.Args[0]), false)
				}
			}
		}
	}
	for more, round := len(layered) > 0, 0; more && round < 4; round++ {
		// layerWithBatches(Api, handlers): what the callers give.
		more = false
		for _, file := range paths {
			if !l.takesPart(file) && (l.in.TypeScript[file].Routes == nil || l.in.TypeScript[file].Routes.Uses == nil || l.copied(file)) {
				continue
			}
			for i := range l.in.TypeScript[file].Routes.Clients {
				c := &l.in.TypeScript[file].Routes.Clients[i]
				if c.Expression.Kind != "call_expression" || c.Expression.Object == nil || len(c.Expression.Args) == 0 {
					continue
				}
				f := l.eval(file, c.Scope, *c.Expression.Object)
				if f.kind != function {
					continue
				}
				params := l.index(f.fn.file).signatures[f.fn.scope].params
				for n, a := range c.Expression.Args {
					if n >= len(params) || params[n].Name == "" || params[n].Rest {
						continue
					}
					if elsewhere, ok := layered[parameterKey(f.fn.file, f.fn.scope, params[n].Name)]; ok {
						more = layer(file, c, l.eval(file, c.Scope, a), elsewhere) || more
					}
				}
			}
		}
	}
	var nodes []contract.Node
	var edges []contract.Edge
	var diagnostics []contract.Diagnostic
	repeats := map[string]int{}
	taken := map[string]bool{}
	for _, n := range in.Routes {
		for _, path := range templates(n) {
			taken[fmt.Sprintf("%s %v %s", n.File, n.Attributes["method"], path)] = true
		}
	}
	for _, r := range routes {
		r.template, r.readable = template(r.pattern)
		how := reach.served(r.file, r.call.Span, r.test)
		if r.declared != nil {
			how = min(how, served[r.test][r.group])
		}
		r.served, r.conditional = how != absent, r.conditional || how == optional
		r.rerouted = reach.rerouted(r.file, r.call.Span, r.call.Expression.Offset) || rerouted[r.group]
		if !r.readable {
			tag("EH-SU")
			unread[r.file]++
			continue
		}
		if taken[r.file+" "+r.method+" "+r.template] {
			// The route of the file is the same one.
			tag("EH-S7")
			continue
		}
		tag("EH-S4")
		n, more := l.routeNode(r, repeats)
		nodes, edges = append(nodes, n), append(edges, more...)
	}
	for _, file := range paths {
		if n := unread[file]; n > 0 {
			diagnostics = append(diagnostics, contract.Diagnostic{Type: "diagnostic", File: file, Severity: "info", Code: diagnosticPath, Message: pathMessage(n)})
		}
		if n := olderRoutes[file]; n > 0 {
			diagnostics = append(diagnostics, contract.Diagnostic{Type: "diagnostic", File: file, Severity: "info", Code: diagnosticPath, Message: olderMessage(n)})
		}
		missing, unreadHandlers := 0, 0
		for site := range declared[file] {
			switch {
			case handled[site]:
			case grouped[site] || anyGroup:
				unreadHandlers++
			default:
				missing++
			}
		}
		if unreadHandlers > 0 {
			tag("EH-S9")
			diagnostics = append(diagnostics, contract.Diagnostic{Type: "diagnostic", File: file, Severity: "info", Code: diagnosticHandlers, Message: handlersMessage(unreadHandlers)})
		}
		if missing > 0 {
			tag("EH-S6")
			diagnostics = append(diagnostics, contract.Diagnostic{Type: "diagnostic", File: file, Severity: "info", Code: diagnosticNotServed, Message: notServedMessage(missing)})
		}
	}
	sort.SliceStable(nodes, func(i, j int) bool { return nodes[i].Identity < nodes[j].Identity })
	return nodes, edges, diagnostics
}

// templates are the paths of a route node; every framework keeps them in a type
// of its own.
func templates(n contract.Node) []string {
	data, err := json.Marshal(n.Attributes["paths"])
	var paths []struct {
		Template string `json:"template"`
	}
	if err != nil || json.Unmarshal(data, &paths) != nil {
		return nil
	}
	var out []string
	for _, p := range paths {
		if p.Template != "" {
			out = append(out, p.Template)
		}
	}
	return out
}

func pathMessage(n int) string {
	if n == 1 {
		return "1 route of an Effect server in this file is not listed: Graphvein could not read its path."
	}
	return fmt.Sprintf("%d routes of an Effect server in this file are not listed: Graphvein could not read their paths.", n)
}

func olderMessage(n int) string {
	if n == 1 {
		return "1 route in this file is not listed: it is made with HttpRouter of @effect/platform, which Graphvein doesn't read."
	}
	return fmt.Sprintf("%d routes in this file are not listed: they are made with HttpRouter of @effect/platform, which Graphvein doesn't read.", n)
}

// routerVerbs are the functions of the older HttpRouter that add a route.
var routerVerbs = map[string]bool{"get": true, "post": true, "put": true, "patch": true, "del": true, "head": true, "options": true, "all": true, "route": true}

// someRouter reports a name that holds a router whose prefix is not known: one
// that is given another value later, or a parameter that a call gives a router.
func (l *linker) someRouter(file string, scope int, e facts.RouteExpr, args []facts.RouteExpr) bool {
	if e.Kind != "identifier" {
		return false
	}
	b, at, ok := l.lexical(file, scope, e.Name)
	if !ok || b.Module != "" {
		return false
	}
	router := func(v value) bool { return v.kind == serverPart && v.server.router }
	if b.Value.Kind == "" {
		// A let, of which nothing is kept: a method and a path say what it is.
		method, path := args[0].Name, strings.TrimLeft(args[1].Text, "\"'`")
		return args[0].Kind == "literal" && (method == "*" || slices.Contains(slices.Collect(maps.Values(endpointVerbs)), method)) && strings.HasPrefix(path, "/")
	}
	if b.Mutable && b.Value.Kind != "parameter" {
		return router(l.eval(file, at, b.Value))
	}
	if b.Value.Kind != "parameter" {
		return false
	}
	if t, ok := l.index(file).typed[scoped(at, e.Name)]; ok && t.Name != "" {
		if name, _ := l.typeName(file, t.Name); name == "http.HttpRouter.HttpRouter" || name == "http.HttpLayerRouter.HttpRouter" {
			return true
		}
	}
	if l.routed == nil {
		l.routed = map[string]bool{}
		for other := range l.in.TypeScript {
			if !l.takesPart(other) {
				continue
			}
			for _, c := range l.in.TypeScript[other].Routes.Clients {
				if c.Expression.Kind != "call_expression" || c.Expression.Object == nil {
					continue
				}
				for i, a := range c.Expression.Args {
					if a.Kind != "identifier" && a.Kind != "call_expression" || !router(l.eval(other, c.Scope, a)) {
						continue
					}
					if f := l.eval(other, c.Scope, *c.Expression.Object); f.kind == function {
						if params := l.index(f.fn.file).signatures[f.fn.scope].params; i < len(params) {
							l.routed[parameterKey(f.fn.file, f.fn.scope, params[i].Name)] = true
						}
					}
				}
			}
		}
	}
	return l.routed[parameterKey(file, at, e.Name)]
}

func handlersMessage(n int) string {
	if n == 1 {
		return "Graphvein could not read the handler of 1 endpoint declared in this file, so it is not listed as a route."
	}
	return fmt.Sprintf("Graphvein could not read the handlers of %d endpoints declared in this file, so they are not listed as routes.", n)
}

func notServedMessage(n int) string {
	if n == 1 {
		return "Graphvein found no handler for 1 endpoint declared in this file, so it is not listed as a route."
	}
	return fmt.Sprintf("Graphvein found no handler for %d endpoints declared in this file, so they are not listed as routes.", n)
}

// routerRoute reads HttpRouter.add(method, path, handler) and the add of a
// router (row EH-S5).
func (l *linker) routerRoute(routes *[]routed, unread map[string]int, file string, c *facts.ClientCall, args []facts.RouteExpr, s *serverValue, test bool) {
	if len(args) < 3 {
		return
	}
	method, _, known := l.constant(file, c.Scope, args[0])
	path, _, ok := l.constant(file, c.Scope, args[1])
	if !ok {
		path, ok = l.pathText(file, c.Scope, args[1])
	}
	if !known || !ok || s.unread {
		tag("EH-SU")
		unread[file]++
		return
	}
	tag("EH-S5")
	if method == "*" {
		method = "ANY"
	}
	if s.prefix != "" {
		path = prefixed(path, s.prefix)
	}
	*routes = append(*routes, routed{file: file, method: method, pattern: path, call: *c, handler: args[2], scope: c.Scope, test: test, conditional: c.Guarded})
}

// replacedRouter says why the full path of a route is not known.
const replacedRouter = "the code puts another router in place of the one that is served, and Graphvein can't tell what that one puts in front of the path"

func (l *linker) routeNode(r routed, repeats map[string]int) (contract.Node, []contract.Edge) {
	name := r.method + " " + r.pattern
	qualified := name
	repeats[r.file+" "+qualified]++
	if n := repeats[r.file+" "+qualified]; n > 1 {
		qualified += fmt.Sprintf("@%d", n)
	}
	identity := facts.ID("route", r.file, qualified)
	attrs := map[string]any{"framework": FrameworkHTTP, "method": r.method, "pattern": r.pattern, "handler": nil, "handler_inline": false, "middleware": append([]string{}, r.middleware...), "paths": []map[string]any{}}
	if r.served {
		entry := map[string]any{"template": r.template, "conditional": r.conditional, "resolution": "literal"}
		if r.test {
			entry["scope"] = "test"
		}
		if r.rerouted {
			tag("EH-S8")
			entry["prefix"], entry["prefix_reason"], entry["hop"] = "unresolved", "route_prefix_unresolved", nil
			attrs[routepaths.UnknownPrefixAttribute], attrs[routepaths.PrefixReasonAttribute] = []map[string]any{entry}, replacedRouter
		} else {
			attrs["paths"] = []map[string]any{entry}
		}
	}
	if r.test {
		attrs["scope"] = "test"
	}
	if r.declared != nil {
		attrs["endpoint"] = r.declared.name
		attrs["declared_file"], attrs["declared_line"] = r.declared.file, r.declared.call.Span.StartLine
	}
	span := r.call.Span
	edges := []contract.Edge{facts.Edge("contains", facts.ID("file", r.file, r.file), identity, r.file, span)}
	kind, function := l.commandHandler(r.file, r.scope, r.handler)
	switch {
	case kind == handlerFunction:
		attrs["handler"] = function
		edges = append(edges, facts.Edge("exposes_route", function, identity, r.file, span))
	case kind == handlerInline || r.handler.Kind == "call_expression":
		// A generator or a call that makes the effect in place.
		attrs["handler_inline"] = true
	default:
		attrs["handler_expression"] = clients.Compact(r.handler.Text)
	}
	return contract.Node{Type: "node", Kind: "route", Level: 4, Identity: identity, Name: name, QualifiedName: qualified, File: r.file, Span: &span, ContentHash: r.call.Hash, Attributes: attrs}, edges
}
