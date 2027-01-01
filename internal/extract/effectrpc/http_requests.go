package effectrpc

import (
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// httpCall reads the calls of the library that the RPC rows do not: the
// functions of HttpClient and HttpClientRequest, flow, pipe, and the mapping
// of an effect that gives a client or a request.
func (l *linker) httpCall(v value, file string, scope int, e facts.RouteExpr) (value, bool) {
	args := e.Args
	switch v.name {
	case "effect.Function.flow", "effect.flow":
		return value{kind: flowed, file: file, scope: scope, expr: e}, true
	case "effect.Function.pipe", "effect.pipe":
		if len(args) > 1 {
			if out, ok := l.httpPiped(l.eval(file, scope, args[0]), file, scope, args[1:]); ok {
				return out, true
			}
		}
	case "effect.Context.get", "effect.Context.getUnsafe", "effect.Context.unsafeGet":
		// Context.get(context, HttpRouter.HttpRouter)
		if len(args) == 2 {
			if v := l.gives(l.eval(file, scope, args[1])); v.kind == serverPart {
				return v, true
			}
		}
	case "effect.Effect.promise", "effect.Effect.tryPromise":
		if len(args) == 1 {
			if f := l.eval(file, scope, args[0]); f.kind == function {
				if out := l.returned(f.fn); out.kind == promise {
					return out.inner.effect(), true
				}
			}
		}
	case "effect.Effect.map", "effect.Effect.flatMap", "effect.Effect.andThen":
		if len(args) != 2 {
			return value{}, false
		}
		if inner := l.gives(l.eval(file, scope, args[0])); inner.followed() {
			return l.mappedHTTP(v.name, inner, file, scope, args[1]), true
		} else if inner.kind == unknown {
			// What the first effect gives is not read; the function may give
			// a client all the same.
			if out := l.mapped(v.name, file, scope, args[1]); out.kind == effect && out.inner.kind == httpClient {
				return out, true
			}
		}
	}
	if strings.HasPrefix(v.name, onAPIClient) {
		return l.apiClientCall(v, file, scope, e)
	}
	if aiName(v.name) {
		return l.aiCall(v, file, scope, e)
	}
	if out, ok := l.serverCall(v, file, scope, e); ok {
		return out, true
	}
	if strings.HasPrefix(v.name, onCommand) {
		return l.commandLibrary(v, file, scope, e), true
	}
	if strings.HasPrefix(v.name, onClient) || strings.HasPrefix(v.name, onRequest) {
		return l.httpLibrary(v, file, scope, e), true
	}
	return value{}, false
}

// sendsOf holds what clients do to the address of a request, by the site of
// the request or the parameter it comes from.
type sendsOf map[string][]address

func (s sendsOf) add(root string, a address) bool {
	if root == "" || slices.ContainsFunc(s[root], a.same) || len(s[root]) > 8 {
		return false
	}
	s[root] = append(s[root], a)
	return true
}

// Requests reads the requests of Effect's HTTP client (rows EH-Q1 to EH-Q7 of
// docs/extract/effect-http.md), by the place of the call that makes them. The
// reader of client calls gives them their address and links them.
func Requests(in Input) map[string]clients.EffectRequest {
	paths := facts.Paths(in.TypeScript)
	if !importsPart(in.TypeScript, paths, "http") {
		return nil
	}
	l := newLinker(in)
	l.http = true
	for _, file := range paths {
		if l.takesPart(file) {
			l.layers(file)
		}
	}
	l.names, l.calls = map[string]value{}, map[string]value{}
	sends := sendsOf{}
	for range 4 {
		// A function that hands its request on to another one is known when
		// that one is.
		more := false
		for _, file := range paths {
			if l.takesPart(file) {
				more = l.sendsIn(file, sends) || more
			}
		}
		if !more {
			break
		}
	}
	out := map[string]clients.EffectRequest{}
	for _, file := range paths {
		if l.takesPart(file) {
			l.requestsOf(file, sends, out)
		}
	}
	return out
}

// sendsIn records the requests that the calls of a file send, and says whether
// one was new.
func (l *linker) sendsIn(file string, sends sendsOf) bool {
	found := false
	// send records that the request in v goes through a client that does a.
	send := func(v value, a address) {
		if v.kind == effect {
			v = *v.inner
		}
		if h, ok := asRequest(v); ok {
			found = sends.add(h.root, h.address.then(a)) || found
		}
	}
	// taken records what a function does with the request it gets as its
	// argument number index.
	var taken func(f value, index int, v value)
	taken = func(f value, index int, v value) {
		switch {
		case f.kind == either:
			for _, one := range f.either {
				taken(one, index, v)
			}
		case f.kind == method && f.name == "execute" && f.inner != nil && f.inner.kind == httpClient:
			if index == 0 {
				send(v, f.inner.http.address)
			}
		case f.kind == external && f.name == onClient+"execute":
			if index == 0 {
				send(v, address{})
			}
		case f.kind == function:
			params := l.index(f.fn.file).signatures[f.fn.scope].params
			if index < len(params) && params[index].Name != "" && !params[index].Rest {
				for _, a := range sends[parameterKey(f.fn.file, f.fn.scope, params[index].Name)] {
					send(v, a)
				}
			}
		}
	}
	mayBeRequest := func(v value) bool {
		if v.kind == effect {
			v = *v.inner
		}
		return v.kind == httpRequest || v.kind == passedIn
	}
	r := l.in.TypeScript[file].Routes
	for i := range r.Clients {
		c := &r.Clients[i]
		e := c.Expression
		if e.Kind != "call_expression" || e.Object == nil || len(e.Args) == 0 {
			continue
		}
		callee := *e.Object
		if callee.Kind == "member_expression" && callee.Name == "pipe" && callee.Object != nil {
			v := l.eval(file, c.Scope, *callee.Object)
			for _, s := range e.Args {
				if !mayBeRequest(v) {
					break
				}
				if v.kind == effect && s.Kind == "call_expression" && s.Object != nil && len(s.Args) == 1 {
					if name := l.eval(file, c.Scope, *s.Object).name; name == "effect.Effect.flatMap" || name == "effect.Effect.andThen" {
						taken(l.eval(file, c.Scope, s.Args[0]), 0, v)
					}
				} else if v.kind != effect {
					taken(l.eval(file, c.Scope, s), 0, v)
				}
				if v, _ = l.httpPiped(v, file, c.Scope, []facts.RouteExpr{s}); v.kind == unknown {
					break
				}
			}
			continue
		}
		var f value
		for n, a := range e.Args {
			if isFunction(a) || a.Kind == "literal" || a.Kind == "object" {
				continue
			}
			v := l.eval(file, c.Scope, a)
			if !mayBeRequest(v) {
				continue
			}
			if f.kind == unknown {
				if f = l.eval(file, c.Scope, callee); f.kind == unknown {
					break
				}
			}
			if f.kind == external && (f.name == "effect.Effect.flatMap" || f.name == "effect.Effect.andThen") && n == 0 && len(e.Args) == 2 {
				taken(l.eval(file, c.Scope, e.Args[1]), 0, v)
				break
			}
			taken(f, n, v)
		}
	}
	return found
}

// requestsOf reads the requests a file makes.
func (l *linker) requestsOf(file string, sends sendsOf, out map[string]clients.EffectRequest) {
	r := l.in.TypeScript[file].Routes
	for i := range r.Clients {
		c := &r.Clients[i]
		e := c.Expression
		if e.Kind != "call_expression" || e.Object == nil {
			continue
		}
		if q, ok := l.apiRequest(file, c); ok {
			out[clients.SiteKey(file, c.Span)] = q
			continue
		}
		if len(e.Args) == 0 {
			continue
		}
		q := clients.EffectRequest{URL: e.Args[0]}
		var a address
		callee := *e.Object
		literal := func(method string) facts.RouteExpr {
			return facts.RouteExpr{Kind: "literal", Name: method, Text: method}
		}
		switch {
		case callee.Kind == "call_expression":
			v := l.eval(file, c.Scope, callee)
			if v.kind != requestMaker {
				continue
			}
			q.Method = v.expr
		case named(callee) || clientVerbs[callee.Name] != "" || requestVerbs[callee.Name] != "":
			v := l.eval(file, c.Scope, callee)
			verb := v.name[strings.LastIndex(v.name, ".")+1:]
			switch {
			case v.kind == external && v.name == onRequest+verb && requestVerbs[verb] != "":
				q.Method = literal(requestVerbs[verb])
			case v.kind == external && v.name == onClient+verb && clientVerbs[verb] != "":
				tag("EH-Q2")
				q.Method, a = literal(clientVerbs[verb]), address{}
				l.based(&q, a)
				out[clients.SiteKey(file, c.Span)] = q
				continue
			case v.kind == method && v.inner != nil && v.inner.kind == httpClient && clientVerbs[verb] != "":
				tag("EH-Q2")
				q.Method = literal(clientVerbs[verb])
				l.based(&q, v.inner.http.address)
				out[clients.SiteKey(file, c.Span)] = q
				continue
			case v.kind == either && clientVerbs[callee.Name] != "" && len(v.either) > 0 && !slices.ContainsFunc(v.either, func(one value) bool {
				return one.kind != method || one.inner == nil || one.inner.kind != httpClient
			}):
				// One of several clients: they agree, or the address is not known.
				tag("EH-Q2")
				q.Method, a = literal(clientVerbs[callee.Name]), v.either[0].inner.http.address
				if slices.ContainsFunc(v.either, func(one value) bool { return !one.inner.http.address.same(a) }) {
					a = address{unread: true}
				}
				l.based(&q, a)
				out[clients.SiteKey(file, c.Span)] = q
				continue
			default:
				continue
			}
		default:
			continue
		}
		tag("EH-Q1")
		sent := sends[siteOf(file, e)]
		switch {
		case len(sent) == 1:
			tag("EH-Q7")
			a = sent[0]
		case len(sent) > 1:
			// It goes through clients that do different things to it.
			a = address{unread: true}
		default:
			a = l.around(file, c, e)
		}
		l.based(&q, a)
		out[clients.SiteKey(file, c.Span)] = q
	}
}

// around is what the .pipe(...) around a request that no call was found to
// send does to its address.
func (l *linker) around(file string, c *facts.ClientCall, e facts.RouteExpr) address {
	for {
		outer := l.index(file).ending[l.pipeEnd(file, e)]
		if outer == nil {
			return address{}
		}
		v := l.eval(file, outer.Scope, outer.Expression)
		if v.kind == effect {
			v = *v.inner
		}
		if v.kind != httpRequest {
			// The steps up to the one that sends it.
			v = l.eval(file, c.Scope, e)
			for _, s := range outer.Expression.Args {
				next, _ := l.httpPiped(v, file, outer.Scope, []facts.RouteExpr{s})
				if next.kind == unknown {
					break
				}
				v = next
			}
			if v.kind == effect {
				v = *v.inner
			}
			if v.http == nil {
				return address{}
			}
			return v.http.address
		}
		if again := l.index(file).ending[l.pipeEnd(file, outer.Expression)]; again == nil {
			return v.http.address
		}
		e = outer.Expression
	}
}

// pipeEnd is where the call e.pipe(...) ends, -1 without one.
func (l *linker) pipeEnd(file string, e facts.RouteExpr) int {
	for _, c := range l.index(file).starting[e.Offset] {
		o := c.Expression.Object
		if o != nil && o.Kind == "member_expression" && o.Name == "pipe" && o.Object != nil && end(*o.Object) == end(e) {
			return end(c.Expression)
		}
	}
	return -1
}

// based gives a request its base address (rows EH-Q3, EH-Q5 and EH-Q6).
func (l *linker) based(q *clients.EffectRequest, a address) {
	if a.method {
		// setMethod or modify: what is sent is not the verb of the call.
		q.Method = facts.RouteExpr{Kind: "unread"}
	}
	switch {
	case a.unread || len(a.steps) > 1:
		q.Unread = true
	case len(a.steps) == 0:
		if q.URL.Kind == "literal" && strings.HasPrefix(q.URL.Name, "/") {
			tag("EH-Q6")
		}
	case a.steps[0].op != stepPrepend:
		q.Unread = true
	default:
		s := a.steps[0]
		q.Base = &clients.EffectBase{File: s.file, Scope: s.scope, Value: s.value, Plain: s.nested}
		if name, value, ok := l.setting(s.file, s.scope, s.value); ok {
			q.Base.Env, q.Base.Default = name, value
		}
	}
	if q.Unread {
		tag("EH-U")
	}
}

// setting reads a value that Effect's Config takes from the environment (row
// EH-Q8): `yield* Config.string("X")`, with a constant Config.withDefault.
func (l *linker) setting(file string, scope int, e facts.RouteExpr) (name string, fallback *string, ok bool) {
	if e.Kind == "identifier" {
		b, at, found := l.lexical(file, scope, e.Name)
		if !found || b.Mutable || b.Module != "" {
			return "", nil, false
		}
		e, scope = b.Value, at
	}
	if e.Kind != "yield_expression" || l.providers(file) {
		return "", nil, false
	}
	e, ok = l.yielded(file, e)
	if !ok || e.Kind != "call_expression" || e.Object == nil {
		return "", nil, false
	}
	if callee := *e.Object; callee.Kind == "member_expression" && callee.Name == "pipe" && callee.Object != nil {
		if len(e.Args) != 1 || e.Args[0].Kind != "call_expression" || e.Args[0].Object == nil || len(e.Args[0].Args) != 1 || l.eval(file, scope, *e.Args[0].Object).name != "effect.Config.withDefault" {
			return "", nil, false
		}
		text, _, known := l.constant(file, scope, e.Args[0].Args[0])
		if !known {
			return "", nil, false
		}
		fallback = &text
		if e = *callee.Object; e.Kind != "call_expression" || e.Object == nil {
			return "", nil, false
		}
	}
	switch l.eval(file, scope, *e.Object).name {
	case "effect.Config.string", "effect.Config.String", "effect.Config.nonEmptyString", "effect.Config.NonEmptyString":
	default:
		return "", nil, false
	}
	if len(e.Args) != 1 {
		return "", nil, false
	}
	name, _, ok = l.constant(file, scope, e.Args[0])
	if ok {
		tag("EH-Q8")
	}
	return name, fallback, ok
}

// providerCall is a function of ConfigProvider; envProviders are those that
// leave a setting the environment variable of the same name.
var (
	providerCall = regexp.MustCompile(`\bConfigProvider\s*\.\s*(\w+)\s*\(`)
	envProviders = names(`fromEnv fromEnvRecord layer`)
)

// providers reports a package whose production code takes its settings from
// somewhere else than the environment, or under other names.
func (l *linker) providers(file string) bool {
	dir := l.packageOf(file)
	if v, ok := l.configured[dir]; ok {
		return v
	}
	found := false
	for other := range l.in.TypeScript {
		if found || l.packageOf(other) != dir || l.test(other) {
			continue
		}
		for _, m := range providerCall.FindAllSubmatch(l.in.Sources[other], -1) {
			found = found || !envProviders[string(m[1])]
		}
	}
	if l.configured == nil {
		l.configured = map[string]bool{}
	}
	l.configured[dir] = found
	return found
}

// packageOf is the folder of the nearest package.json above a file.
func (l *linker) packageOf(file string) string {
	dir := path.Dir(file)
	for ; dir != "." && dir != "/"; dir = path.Dir(dir) {
		if _, ok := l.in.Sources[dir+"/package.json"]; ok {
			return dir
		}
	}
	return "."
}
