package effectrpc

import (
	"fmt"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// The values of Effect's HTTP client (ADR 0153, docs/extract/effect-http.md):
// a client with what it does to the address of a request, and a request with
// the same. The evaluator reads them only for a linker with http set, so the
// RPC records never depend on them.

// Library names, by the dotted path libraryName gives.
const (
	clientService = "http.HttpClient.HttpClient"
	requestType   = "http.HttpClientRequest.HttpClientRequest"
	onClient      = "http.HttpClient."
	onRequest     = "http.HttpClientRequest."
)

// address is what is done to the address of a request, in the order it runs.
type address struct {
	steps []addressStep
	// unread marks an address that is not known: a step is not read. method
	// marks a step that may change the method.
	unread, method bool
}

// Address steps.
const (
	stepPrepend = "prepend"
	stepAppend  = "append"
	stepSet     = "set"
)

type addressStep struct {
	op    string
	file  string
	scope int
	value facts.RouteExpr
	// nested marks the function of @effect/platform, which puts no slash
	// between the two parts.
	nested bool
}

func (a address) then(b address) address {
	return address{append(append([]addressStep(nil), a.steps...), b.steps...), a.unread || b.unread, a.method || b.method}
}

func (a address) same(b address) bool {
	return a.unread == b.unread && a.method == b.method && slices.EqualFunc(a.steps, b.steps, func(x, y addressStep) bool {
		return x.op == y.op && x.file == y.file && x.value.Offset == y.value.Offset && x.value.Text == y.value.Text
	})
}

// httpValue is a client or a request. root is where it comes from: the site
// of the call that makes a request, or the parameter of a function (param).
type httpValue struct {
	root    string
	param   bool
	address address
	// middleware is what a function adds to an endpoint it is given.
	middleware []string
	// filtered marks a function that offers the tool it is given to some
	// clients only.
	filtered bool
}

// followed reports a value that keeps what it is through .pipe(...).
func (v value) followed() bool { return v.http != nil || v.command != nil }

// step is a function of HttpClient or HttpClientRequest that still waits for
// the client or request it changes.
type step struct {
	name   string
	file   string
	scope  int
	args   []facts.RouteExpr
	nested bool
}

// clientVerbs are the functions of HttpClient and of a client that send a
// request to an address, requestVerbs those of HttpClientRequest that make one.
var clientVerbs = map[string]string{"get": "GET", "head": "HEAD", "post": "POST", "patch": "PATCH", "put": "PUT", "del": "DELETE", "options": "OPTIONS", "query": "QUERY"}
var requestVerbs = map[string]string{"get": "GET", "head": "HEAD", "post": "POST", "patch": "PATCH", "put": "PUT", "del": "DELETE", "delete": "DELETE", "options": "OPTIONS", "query": "QUERY", "trace": "TRACE"}

func names(list string) map[string]bool {
	out := map[string]bool{}
	for _, name := range strings.Fields(list) {
		out[name] = true
	}
	return out
}

// Rows EH-Q3 and EH-Q4: the functions that leave the address of a request as
// it is; effectfulSteps give an effect with the request.
var (
	requestKeepers = names(`setHeader appendHeader setHeaders updateHeaders removeHeader basicAuth bearerToken accept acceptJson setUrlParam setUrlParams appendUrlParam appendUrlParams
		setHash removeHash setBody bodyUint8Array bodyText bodyJsonUnsafe bodyUnsafeJson bodyUrlParams bodyFormData bodyFormDataRecord bodyStream bodyFileWeb`)
	effectfulSteps = names(`bodyJson bodyFile compressBody`)
	// clientKeepers are the functions of HttpClient that leave the address
	// of every request of the client as it is.
	clientKeepers = names(`filterOrElse filterOrFail filterStatus filterStatusOk retry retryTransient timeout tap tapError tapRequest transformResponse catchTag catchTags catchAll
		followRedirects withCookiesRef withScope withBaggage withRateLimiter withCircuitBreaker withTracerPropagation withTracerDisabledWhen withSpanNameGenerator`)
	clientMappers = names(`mapRequest mapRequestInput mapRequestEffect mapRequestInputEffect`)
)

// parameterKey names a parameter of a function by the scope that declares it.
func parameterKey(file string, scope int, name string) string {
	return "parameter " + file + " " + scoped(scope, name)
}

func siteOf(file string, e facts.RouteExpr) string { return fmt.Sprintf("%s:%d", file, end(e)) }

// httpBound reads a binding the RPC rows do not know: a parameter with a
// declared type of the library, or any other parameter, which stands for what
// the callers give.
func (l *linker) httpBound(file string, at int, name string, b facts.RouteBinding, read value) value {
	if t, ok := l.index(file).typed[scoped(at, name)]; ok && t.Name != "" && (read.kind == unknown || b.Value.Kind == "parameter") {
		root := &httpValue{root: parameterKey(file, at, name), param: b.Value.Kind == "parameter"}
		switch path, _ := l.typeName(file, t.Name); path {
		case clientService:
			if read.kind != httpClient {
				root.address.unread = b.Mutable
				return value{kind: httpClient, http: root}
			}
		case requestType:
			if read.kind != httpRequest && root.param {
				return value{kind: httpRequest, http: root}
			}
		}
	}
	if b.Mutable && read.kind == unknown {
		// let client = ...: a later value may do something else to the address.
		if v := l.standing(l.eval(file, at, b.Value)); v.kind == httpClient {
			return value{kind: httpClient, http: &httpValue{address: address{unread: true}}}
		}
	}
	if read.kind == unknown && b.Value.Kind == "parameter" && !b.Mutable {
		s := l.index(file).signatures[at]
		if i, key := parameterOf(s.params, name); i == 0 && key == "" {
			if v := l.servedTo(file, s.start); v.kind != unknown {
				return v
			}
		}
		return value{kind: passedIn, http: &httpValue{root: parameterKey(file, at, name), param: true}}
	}
	return read
}

// asRequest and asClient read a value as one: a parameter may be either.
func asRequest(v value) (*httpValue, bool) {
	return v.http, v.kind == httpRequest || v.kind == passedIn
}

// standing reads the client the library's own service gives, also as an
// effect.
func (l *linker) standing(v value) value {
	if v.kind == external && v.name == clientService {
		return value{kind: httpClient, http: &httpValue{}}.effect()
	}
	return v
}

// httpLibrary reads a call of a function of HttpClient or HttpClientRequest.
func (l *linker) httpLibrary(v value, file string, scope int, e facts.RouteExpr) value {
	args := e.Args
	if name, ok := strings.CutPrefix(v.name, onRequest); ok {
		switch {
		case name == "make" && len(args) == 1:
			return value{kind: requestMaker, expr: args[0]}
		case requestVerbs[name] != "" && len(args) > 0:
			return value{kind: httpRequest, http: &httpValue{root: siteOf(file, e)}}
		case name == "schemaBodyJson" && len(args) > 0:
			return value{kind: external, name: onRequest + "bodyJson", nested: v.nested}
		}
		s := &step{name: v.name, file: file, scope: scope, args: args, nested: v.nested}
		if len(args) > 0 {
			if on := l.eval(file, scope, args[0]); on.kind == httpRequest || on.kind == passedIn && (len(args) > 1 || bareStep[name]) {
				s.args = args[1:]
				return l.applied(s, on)
			}
		}
		return value{kind: httpStep, step: s}
	}
	name, ok := strings.CutPrefix(v.name, onClient)
	if !ok {
		return value{}
	}
	switch {
	case name == "make" || name == "makeWith" || name == "transform":
		// The code writes what the client does with a request (row EH-U).
		if name == "transform" && len(args) == 1 {
			return value{kind: httpStep, step: &step{name: v.name}}
		}
		return value{kind: httpClient, http: &httpValue{address: address{unread: true}}}
	case clientKeepers[name] || clientMappers[name]:
		s := &step{name: v.name, file: file, scope: scope, args: args, nested: v.nested}
		if len(args) > 0 {
			if on := l.standing(l.eval(file, scope, args[0])); on.kind == httpClient || on.kind == passedIn && len(args) > 1 {
				s.args = args[1:]
				return l.applied(s, on)
			}
		}
		return value{kind: httpStep, step: s}
	}
	return value{}
}

// bareStep are the steps that take nothing but the request.
var bareStep = names(`acceptJson removeHash`)

// applied is what a step makes of a client or a request.
func (l *linker) applied(s *step, on value) value {
	if strings.HasPrefix(s.name, onCommand) {
		return l.commandStep(s, on)
	}
	if name, ok := strings.CutPrefix(s.name, onRequest); ok {
		h, ok := asRequest(on)
		if !ok {
			return value{}
		}
		if h.root == "" && !h.param {
			return value{}
		}
		out := *h
		switch {
		case requestKeepers[name]:
			tag("EH-Q4")
		case effectfulSteps[name]:
			tag("EH-Q4")
			return value{kind: httpRequest, http: &out}.effect()
		case (name == "prependUrl" || name == "appendUrl" || name == "setUrl") && len(s.args) == 1:
			tag("EH-Q3")
			op := map[string]string{"prependUrl": stepPrepend, "appendUrl": stepAppend, "setUrl": stepSet}[name]
			out.address = out.address.then(address{steps: []addressStep{{op, s.file, s.scope, s.args[0], s.nested}}})
		case name == "setMethod":
			tag("EH-Q9")
			out.address.method = true
		default:
			tag("EH-U")
			out.address.unread = true
			out.address.method = out.address.method || name == "modify"
		}
		return value{kind: httpRequest, http: &out}
	}
	name := strings.TrimPrefix(s.name, onClient)
	if on.kind != httpClient && on.kind != passedIn {
		return value{}
	}
	out := *on.http
	switch {
	case clientKeepers[name]:
	case clientMappers[name] && len(s.args) == 1:
		change := l.change(s.file, s.scope, s.args[0], strings.HasSuffix(name, "Effect"))
		tag("EH-Q5")
		if strings.HasPrefix(name, "mapRequestInput") {
			out.address = change.then(out.address)
		} else {
			out.address = out.address.then(change)
		}
	default:
		out.address.unread = true
	}
	return value{kind: httpClient, http: &out}
}

// change is what a function does to the address of the request it gets;
// unread when the function is not read to its end.
func (l *linker) change(file string, scope int, f facts.RouteExpr, effectful bool) address {
	const probe = "probe"
	out := l.through(file, scope, f, value{kind: httpRequest, http: &httpValue{root: probe}})
	if effectful && out.kind == effect {
		out = *out.inner
	}
	if out.kind != httpRequest || out.http.root != probe {
		return address{unread: true}
	}
	return out.http.address
}

// through gives a value to a function written as f: a step of the library, a
// function of the repository, flow(...) of these, or a choice between two that
// do the same to the address.
func (l *linker) through(file string, scope int, f facts.RouteExpr, on value) value {
	if f.Kind == "ternary_expression" && len(f.Args) == 2 {
		a, b := l.through(file, scope, f.Args[0], on), l.through(file, scope, f.Args[1], on)
		if a.kind == b.kind && a.http != nil && b.http != nil && a.http.root == b.http.root && a.http.address.same(b.http.address) {
			return a
		}
		return value{}
	}
	v := l.eval(file, scope, f)
	if on.kind == commandValue && v.kind != httpStep && !(v.kind == external && strings.HasPrefix(v.name, onCommand)) {
		return on.command.unknownStep()
	}
	switch v.kind {
	case httpStep:
		return l.applied(v.step, on)
	case external:
		switch {
		case v.name == "effect.Function.identity" || v.name == "effect.identity":
			return on
		case v.name == "effect.Effect.succeed":
			return on.effect()
		case strings.HasPrefix(v.name, onRequest) || strings.HasPrefix(v.name, onClient) || strings.HasPrefix(v.name, onCommand):
			return l.applied(&step{name: v.name, nested: v.nested}, on)
		}
	case function:
		return l.given(v.fn, []value{on}, l.returned(v.fn))
	case flowed:
		for _, part := range v.expr.Args {
			on = l.through(v.file, v.scope, part, on)
		}
		return on
	}
	return value{}
}

// given puts the arguments of a call in place of the parameters in what the
// function returns.
func (l *linker) given(f *functionValue, args []value, out value) value {
	switch out.kind {
	case effect, promise:
		inner := l.given(f, args, *out.inner)
		if inner.kind == unknown {
			return inner
		}
		out.inner = &inner
		return out
	case httpClient, httpRequest, passedIn:
	default:
		return out
	}
	if !out.http.param {
		return out
	}
	for i, p := range l.index(f.file).signatures[f.scope].params {
		if p.Name == "" || p.Rest || out.http.root != parameterKey(f.file, f.scope, p.Name) {
			continue
		}
		if i < len(args) && args[i].kind == serverPart && out.kind == passedIn && len(out.http.address.steps) == 0 && !out.http.address.unread {
			return args[i].server.with(out.http.middleware)
		}
		if i < len(args) && args[i].kind == toolValue && out.kind == passedIn {
			// The function may write the hints anew, which is not read.
			t := *args[i].tool
			t.readOnly, t.destructive = nil, nil
			t.filtered = t.filtered || out.http.filtered
			return value{kind: toolValue, tool: &t}
		}
		if i >= len(args) || args[i].http == nil {
			return value{}
		}
		in := args[i]
		h := *in.http
		h.address = h.address.then(out.http.address)
		if in.kind == passedIn && out.kind != passedIn {
			in.kind = out.kind
		}
		in.http = &h
		return in
	}
	return out
}

// httpPiped reads base.pipe(steps...) of a client, a request or an effect that
// gives one; ok is false for any other base.
func (l *linker) httpPiped(base value, file string, scope int, steps []facts.RouteExpr) (value, bool) {
	v := l.standing(base)
	if v.kind == service {
		if inner := l.gives(v); inner.followed() {
			v = inner.effect()
		}
	}
	if !v.followed() && !(v.kind == effect && v.inner.followed()) {
		return value{}, false
	}
	for _, s := range steps {
		if v.kind == effect {
			v = l.effectStep(v, file, scope, s)
		} else {
			v = l.through(file, scope, s, v)
		}
		if v.kind == unknown {
			return v, true
		}
	}
	return v, true
}

// effectStep reads one step of an effect that gives a client or a request.
func (l *linker) effectStep(v value, file string, scope int, s facts.RouteExpr) value {
	if l.keeps(file, scope, s) {
		return v
	}
	if s.Kind != "call_expression" || s.Object == nil || len(s.Args) != 1 {
		return value{}
	}
	return l.mappedHTTP(l.eval(file, scope, *s.Object).name, *v.inner, file, scope, s.Args[0])
}

// mappedHTTP reads Effect.map, flatMap and andThen of an effect that gives a
// client or a request.
func (l *linker) mappedHTTP(name string, inner value, file string, scope int, f facts.RouteExpr) value {
	switch name {
	case "effect.Effect.map":
		if out := l.through(file, scope, f, inner); out.kind != unknown {
			return out.effect()
		}
	case "effect.Effect.flatMap", "effect.Effect.andThen":
		out := l.through(file, scope, f, inner)
		if out.kind == effect || out.kind == unknown || name == "effect.Effect.flatMap" && out.kind != service {
			if out.kind != effect {
				return value{}
			}
			return out
		}
		return out.effect()
	}
	return value{}
}

// choice is one of several values; one that is not read makes the choice
// unknown.
func choice(all ...value) value {
	out := value{kind: either}
	for _, v := range all {
		switch v.kind {
		case unknown:
			return v
		case either:
			out.either = append(out.either, v.either...)
		default:
			out.either = append(out.either, v)
		}
	}
	return out
}
