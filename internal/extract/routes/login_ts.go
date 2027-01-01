package routes

import (
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/extract/routeshape"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// Login checks of Express and Next.js routes (rows LC-5, LC-11, LC-12 and
// LC-18 of docs/contract/claims/login-checks.md): the middleware before the
// route and its handler run with a request that carries no credentials.

type tsLogin struct {
	l *shapeLinker
	b *shapeBuilder
	// names remembers what a name of a scope stands for.
	names map[string]logincheck.Value
	// ambient: Next.js gives any function the request (cookies()).
	ambient bool
	// stored is set when a user is read that an earlier step may have stored.
	stored bool
	// front says that code in front of a tRPC adapter was not read.
	front bool
	// returns: the handler gives its answer back (a Next.js route handler).
	returns bool
	// action is set while a server action is read.
	action bool
	// serving is set while the function that calls a tRPC adapter runs.
	serving *trpcServing
}

// Async implements logincheck.Asyncer: the functions of login packages that give
// a promise. auth() of Clerk gives one or none, by its version.
func (h *tsLogin) Async(c *logincheck.Call) bool {
	return tsAsync.MatchString(c.Callee.S) || strings.HasPrefix(c.Callee.S, tsExternal) && c.Recv != nil && tsAsyncMethod.MatchString(c.Callee.S)
}

var (
	tsAsync       = regexp.MustCompile(`(?:^|[^\w@/-])(?:next-auth(?:/[\w/-]+)?#(?:default\(\)\.auth|(?:unstable_)?getServerSession|getSession|getToken|decode)|jose(?:/[\w/-]+)?#(?:jwtVerify|jwtDecrypt|compactVerify|compactDecrypt)|iron-session(?:/[\w/-]+)?#(?:default\.)?getIronSession|@clerk/[\w/-]+#currentUser|bcrypt(?:js)?#(?:default\.)?compare|#Promise\.reject)$`)
	tsAsyncMethod = regexp.MustCompile(`(?:^|\W)(?:auth\.(?:getUser|getSession|getClaims)|api\.getSession)$`)
)

// returnsAnswer implements answering.
func (h *tsLogin) returnsAnswer() bool { return h.returns }

// Promises implements logincheck.Promises: catch(f) runs f for an error.
func (h *tsLogin) Promises() {}

// Nothing implements logincheck.Exact.
func (h *tsLogin) Nothing() logincheck.Value {
	return logincheck.Value{K: logincheck.Missing, Nil: logincheck.NilUndefined}
}

// noLogin is a login that is not there: null, None, undefined or false, as kind says.
func noLogin(kind string) logincheck.Value {
	v := missing(true)
	v.Nil = kind
	return v
}

// InstanceOf implements logincheck.Classes: an answer is a Response, an error
// that the repository's own class makes is one of that class.
func (h *tsLogin) InstanceOf(v, class logincheck.Value) (is, sure bool) {
	name, external := strings.CutPrefix(class.S, tsExternal)
	switch v.K {
	case logincheck.Answer:
		switch {
		case external && name == "#Response":
			return true, true
		case external && name == "next/server#NextResponse":
			return v.Type == "NextResponse", v.Type != ""
		}
		return false, external
	case logincheck.Fields, logincheck.Several, logincheck.Failure:
		if external && (name == "#Response" || name == "next/server#NextResponse") {
			return false, true
		}
	}
	if key, ok := strings.CutPrefix(class.S, tsName); ok && v.K == logincheck.Failure && v.Type != "" {
		if file, name := h.class(key); v.Type == file+"#"+name {
			return true, true
		}
	}
	return false, false
}

// Harmless implements logincheck.Thrower.
func (h *tsLogin) Harmless(name string, callee logincheck.Value) bool {
	if p, ok := strings.CutPrefix(callee.S, tsExternal); ok {
		module, _, _ := strings.Cut(p, "#")
		if module == "" || tsQuiet[module] || tsQuietPackage(module) {
			return true
		}
	}
	return logincheck.Harmless(name)
}

// tsQuietPackage reports a package that refuses no request: it validates or
// shapes values, logs, or reads a database. What it answers may still decide
// a condition of the code.
func tsQuietPackage(module string) bool {
	if tsTraces(module) || strings.HasPrefix(module, "node:") || strings.HasPrefix(module, "@prisma/") || strings.HasPrefix(module, "@aws-sdk/") || strings.HasPrefix(module, "lodash") {
		return true
	}
	return tsQuietPackages[module]
}

// tsTraces reports a package that records what a program does. It refuses no
// request, whatever it is given of a login for a label.
func tsTraces(module string) bool {
	return strings.HasPrefix(module, "@opentelemetry/") || strings.HasPrefix(module, "@sentry/") || module == "dd-trace"
}

// tsRunsCallback are the functions of these packages that run the function they
// are given once and give back its result.
var tsRunsCallback = regexp.MustCompile(`(^|\.)(with|startActiveSpan|startSpan|startSpanManual|withScope|withIsolationScope|withActiveSpan|continueTrace|trace|run)$`)

// tsStorage is node's store for the time of one call.
var tsStorage = regexp.MustCompile(`^(node:)?async_hooks#AsyncLocalStorage\(\)`)

var tsQuietPackages = setOfNames(`next/server next/cache next/headers zod yup joi ajv class-validator class-transformer crypto buffer fs path os url util stream
	querystring http https events bcrypt bcryptjs argon2 uuid nanoid dayjs moment date-fns ms qs winston pino debug typeorm sequelize mongoose mongodb knex pg
	mysql mysql2 ioredis redis drizzle-orm`)

const (
	tsHeaders  = "headers"
	tsCookies  = "cookies"
	tsQuery    = "query"
	tsSession  = "session"
	tsResponse = "response"
	tsName     = "name:"
	tsExternal = "ext:"
	tsPassport = "passport"
	// tsGoesOn is what NextResponse.next() gives.
	tsGoesOn = "goes on"
	// tsKept stands between a package and the global variable that holds the
	// object of it.
	tsKept = "\x01"
)

// offset is the first byte of the function, where that is known.
func (ref fnRef) offset() (int, bool) {
	if ref.fn != nil {
		return ref.fn.Offset, true
	}
	return ref.start - 1, ref.start > 0
}

// function is the kept function that starts at an offset, or on a line.
func (h *tsLogin) function(ref fnRef) *logincheck.Function {
	s := h.l.r.files[ref.file].Login
	if s == nil {
		return nil
	}
	for i := range s.Functions {
		fn := &s.Functions[i]
		if at, ok := ref.offset(); ok && fn.Offset == at || !ok && fn.Line == ref.step.Line && fn.Name != "" {
			out := &logincheck.Function{File: ref.file, Fn: fn, Name: ref.step.Function}
			for _, kind := range []string{"function", "method"} {
				id := facts.ID(kind, ref.file, ref.step.Function)
				for _, n := range h.l.r.files[ref.file].Nodes {
					if n.Identity == id {
						out.ID = id
					}
				}
			}
			return out
		}
	}
	return nil
}

// Literal implements logincheck.Host.
func (h *tsLogin) Literal(f *logincheck.Function, i int) *facts.LoginFunction {
	s := h.l.r.files[f.File].Login
	if s == nil || i < 1 || i > len(s.Functions) {
		return nil
	}
	return &s.Functions[i-1]
}

func dottedExpr(dotted string) facts.RouteExpr {
	parts := strings.Split(dotted, ".")
	e := facts.RouteExpr{Kind: "identifier", Name: parts[0], Text: parts[0]}
	for _, p := range parts[1:] {
		o := e
		e = facts.RouteExpr{Kind: "member_expression", Name: p, Text: o.Text + "." + p, Object: &o}
	}
	return e
}

// Name implements logincheck.Host.
func (h *tsLogin) Name(f *logincheck.Function, name string) logincheck.Value {
	switch name {
	case "Error", "TypeError", "RangeError", "ReferenceError", "SyntaxError", "URIError", "EvalError", "AggregateError", "Response", "Boolean", "String", "Number", "Object", "JSON", "console", "Date", "Math", "Promise", "Array", "process", "crypto", "Buffer", "fetch", "parseInt", "atob", "decodeURIComponent", "URL", "Headers", "setTimeout", "encodeURIComponent", "Uint8Array", "TextEncoder":
		if _, _, ok := h.l.r.binding(f.File, 0, name); !ok {
			return logincheck.Value{S: tsExternal + "#" + name}
		}
	}
	scope := 0
	if f.Fn != nil {
		scope = h.l.scopeOf(f.File, f.Fn.Offset)
	}
	return h.named(f.File, scope, name)
}

func (h *tsLogin) named(file string, scope int, dotted string) logincheck.Value {
	key := file + "\x00" + strconv.Itoa(scope) + "\x00" + dotted
	if v, ok := h.names[key]; ok {
		return v
	}
	h.names[key] = logincheck.Value{}
	v := h.resolved(file, scope, dottedExpr(dotted), dotted)
	if v.K == logincheck.Unknown && v.S == "" && strings.Count(dotted, ".") < 5 {
		v.S = tsName + key
	}
	if v.K == logincheck.Func {
		v.F.Tag = tsName + key
	}
	h.names[key] = v
	return v
}

// imported is the export of an outside package an expression stands for.
func (h *tsLogin) imported(file string, scope int, e facts.RouteExpr) string {
	v := h.l.r.resolve(file, scope, e, 0, nil)
	if v.kind == "import" {
		return v.file + "#" + strings.TrimPrefix(v.name, "default.")
	}
	// import * as otel from "@opentelemetry/api"
	path := ""
	for e.Kind == "member_expression" && e.Object != nil {
		path, e = "."+e.Name+path, *e.Object
	}
	if e.Kind == "identifier" {
		if b, _, ok := h.l.r.binding(file, scope, e.Name); ok && b.Module != "" && b.Export == "*" && h.l.modules().Resolve(file, b.Module).Package() {
			return b.Module + "#*" + path
		}
	}
	return ""
}

func (h *tsLogin) resolved(file string, scope int, e facts.RouteExpr, label string) logincheck.Value {
	f, s, d := h.l.derefAll(file, scope, e, 0)
	switch d.Kind {
	case "literal":
		return textValue(d.Name)
	case "number":
		return logincheck.Value{K: logincheck.Number, S: d.Text}
	case "true":
		return logincheck.Value{K: logincheck.Present}
	case "false":
		return logincheck.Value{K: logincheck.Missing, Nil: logincheck.NilFalse}
	case "null":
		return logincheck.Value{K: logincheck.Missing, Nil: logincheck.NilNone}
	case "undefined":
		return h.Nothing()
	case "call_expression", "new_expression":
		if d.Object != nil {
			if x := h.imported(f, s, *d.Object); x != "" {
				return logincheck.Value{S: tsExternal + x + "()"}
			}
		}
	case "member_expression":
		if o := d.Object; o != nil && o.Kind == "call_expression" && o.Object != nil {
			if x := h.imported(f, s, *o.Object); x != "" {
				return logincheck.Value{S: tsExternal + x + "()." + d.Name}
			}
		}
	}
	if x := h.imported(f, s, d); x != "" {
		return logincheck.Value{S: tsExternal + x}
	}
	switch d.Kind {
	case "arrow_function", "function_expression", "identifier", "member_expression":
		if ref, why := h.b.function(file, scope, e, label, 0); why == "" {
			if fn := h.function(ref); fn != nil {
				if fn.Name == "" {
					fn.Name = label
				}
				return funcValue(fn)
			}
		}
	}
	return h.global(f, s, d)
}

// Member implements logincheck.Host.
func (h *tsLogin) Member(v logincheck.Value, name string) logincheck.Value {
	switch v.S {
	case logincheck.ThingRequest:
		switch name {
		case "headers":
			return thing(tsHeaders)
		case "cookies", "signedCookies":
			return thing(tsCookies)
		case "query", "nextUrl", "searchParams":
			return thing(tsQuery)
		case "session":
			h.stored = true
			return thing(tsSession)
		case "res":
			h.stored = true
			return thing(tsResponse)
		}
		if logincheck.UserName(name) {
			h.stored = true
			return logincheck.Value{K: logincheck.Missing, Cred: true, Nil: logincheck.NilUndefined}
		}
		return logincheck.Value{Shown: true}
	case tsHeaders, tsCookies, tsQuery:
		if name == "searchParams" {
			return thing(tsQuery)
		}
		return tsCredential(v.S, name, logincheck.NilUndefined)
	case tsSession:
		if logincheck.UserName(name) || logincheck.CredentialName(name) {
			return noLogin(logincheck.NilUndefined)
		}
		return logincheck.Value{}
	case logincheck.ThingStore:
		if logincheck.UserName(name) {
			return logincheck.Value{K: logincheck.Missing, Cred: true, Nil: logincheck.NilUndefined}
		}
		return logincheck.Value{}
	}
	if strings.HasPrefix(v.S, tsResponse) {
		if name == "locals" {
			return thing(logincheck.ThingStore)
		}
		return logincheck.Value{}
	}
	if key, ok := strings.CutPrefix(v.S, tsName); ok {
		parts := strings.SplitN(key, "\x00", 3)
		scope, _ := strconv.Atoi(parts[1])
		return h.named(parts[0], scope, parts[2]+"."+name)
	}
	if p, ok := strings.CutPrefix(v.S, tsExternal); ok {
		if s := tsStatusNames[name]; s != "" && strings.HasPrefix(p, "http-status") {
			return logincheck.Value{K: logincheck.Number, S: s}
		}
		return logincheck.Value{S: tsExternal + p + "." + name}
	}
	return logincheck.Value{Cred: v.Cred, Shown: v.Shown, Void: v.Void}
}

// tsCredential is a header, cookie or query parameter; none is what the way
// it is read gives for one that is not there.
func tsCredential(from, name, none string) logincheck.Value {
	if from == tsQuery {
		v := logincheck.Query(name)
		if v.K == logincheck.Missing {
			v.Nil = none
		}
		return v
	}
	if logincheck.CredentialName(name) {
		return noLogin(none)
	}
	return logincheck.Value{Shown: true}
}

var tsStatusNames = map[string]string{"UNAUTHORIZED": "401", "FORBIDDEN": "403", "NOT_FOUND": "404", "BAD_REQUEST": "400", "CONFLICT": "409", "UNPROCESSABLE_ENTITY": "422", "TOO_MANY_REQUESTS": "429",
	"INTERNAL_SERVER_ERROR": "500", "OK": "200", "CREATED": "201", "NO_CONTENT": "204"}

func numberText(v logincheck.Value) string {
	if v.K == logincheck.Number {
		return v.S
	}
	return logincheck.StatusUnknown
}

// optionStatus is the status member of a response's options.
func optionStatus(v logincheck.Value, given bool, usual string) string {
	if !given {
		return usual
	}
	if v.K == logincheck.Fields {
		if s, ok := v.P["status"]; ok {
			return numberText(s)
		}
		if !v.Open {
			return usual
		}
	}
	if v.K == logincheck.Number {
		return v.S
	}
	return logincheck.StatusUnknown
}

func refuse(status string) (logincheck.Effect, bool) {
	return logincheck.Effect{Raise: true, Value: logincheck.Value{K: logincheck.Failure, S: status}}, true
}

// session is what a library gives a request without one.
func noSession(v logincheck.Value) (logincheck.Effect, bool) {
	return logincheck.Effect{Value: v}, true
}

// Call implements logincheck.Host.
func (h *tsLogin) Call(c *logincheck.Call) (logincheck.Effect, bool) {
	arg := func(i int) logincheck.Value {
		if i < len(c.Args) {
			return c.Args[i]
		}
		return logincheck.Value{K: logincheck.Missing}
	}
	if c.Recv != nil && len(c.Args) > 0 {
		switch c.Name {
		case "catch", "finally":
			// What catch gets runs for an error, which the engine follows;
			// what finally gets after everything.
			return does(*c.Recv)
		case "then":
			if c.Args[0].K == logincheck.Func {
				return logincheck.Effect{Follow: c.Args[0].F, Args: []logincheck.Value{*c.Recv}}, true
			}
		}
	}
	if c.Recv != nil && c.Recv.K == logincheck.Thing {
		switch {
		case c.Recv.S == logincheck.ThingRequest:
			switch c.Name {
			case "get", "header":
				if arg(0).K == logincheck.Text && logincheck.CredentialName(arg(0).S) {
					return does(noLogin(logincheck.NilUndefined))
				}
				return does(logincheck.Value{Held: arg(0).K != logincheck.Text, Shown: arg(0).K == logincheck.Text})
			case "isAuthenticated":
				return does(noLogin(logincheck.NilFalse))
			case "isUnauthenticated":
				return does(logincheck.Value{K: logincheck.Present, Cred: true, Direct: true})
			case "clone":
				return does(thing(logincheck.ThingRequest))
			}
			return does(logincheck.Value{})
		case c.Recv.S == tsHeaders || c.Recv.S == tsCookies || c.Recv.S == tsQuery:
			if a := arg(0); a.K == logincheck.Text {
				switch c.Name {
				case "get":
					none := logincheck.NilNone
					if c.Recv.S == tsCookies {
						none = logincheck.NilUndefined
					}
					return does(tsCredential(c.Recv.S, a.S, none))
				case "has":
					return does(tsCredential(c.Recv.S, a.S, logincheck.NilFalse))
				case "getAll":
					v := tsCredential(c.Recv.S, a.S, "")
					if v.K == logincheck.Missing {
						// An empty list, which is true in a condition.
						return does(logincheck.Value{K: logincheck.Several, Cred: v.Cred, Direct: v.Direct})
					}
					return does(v)
				}
			}
			switch c.Name {
			case "get", "has", "getAll":
				// Which header or cookie it reads is not known.
				return does(logincheck.Value{Held: c.Recv.S != tsQuery && arg(0).K != logincheck.Text})
			}
			return does(logincheck.Value{})
		case strings.HasPrefix(c.Recv.S, tsResponse):
			return h.respond(c)
		}
		return does(logincheck.Value{})
	}
	if c.Recv != nil && c.Recv.Void && c.Recv.S == "" && !slices.ContainsFunc(c.Args, func(v logincheck.Value) bool { return v.K == logincheck.Func || logincheck.Carries(v) }) {
		// A method of a text or of bytes: token.split("."), buffer.toString().
		return logincheck.Effect{Quiet: true, Value: logincheck.Value{Cred: true, Void: tsEmpty(append([]logincheck.Value{*c.Recv}, c.Args...))}}, true
	}
	if c.Callee.K == logincheck.Present && c.Callee.S == tsPassport {
		strategy := passportStrategy(c.Callee)
		header := passportHeader[strategy]
		switch {
		case !header && strategy != "local":
			// It may send the visitor to a login page of its own.
			return logincheck.Effect{Refuse: logincheck.StatusUnknown}, true
		case c.Callee.F != nil:
			return logincheck.Effect{Follow: c.Callee.F, Args: []logincheck.Value{missing(false), missing(header), {}}}, true
		}
		return logincheck.Effect{Value: missing(header), Refuse: "401"}, true
	}
	if key, ok := strings.CutPrefix(c.Callee.S, tsName); ok && c.Expr.K == facts.LoginNew {
		return h.construct(c, key)
	}
	if key, ok := strings.CutPrefix(c.Callee.S, tsExternal); ok && c.Expr.K == facts.LoginNew && (strings.HasSuffix(key, "Error") || strings.HasSuffix(key, "Exception")) {
		if status := refusalIn(c.Args); status != "" {
			return does(logincheck.Value{K: logincheck.Failure, S: status})
		}
	}
	if c.Callee.S == tsExternal+tsProcedureNext {
		// next({ ctx }) adds to the context.
		e := logincheck.Effect{Pass: true}
		if ctx := arg(0).P["ctx"]; ctx.K == logincheck.Fields {
			e.Set = ctx.P
		}
		return e, true
	}
	p, external := strings.CutPrefix(c.Callee.S, tsExternal)
	if !external {
		if key, ok := strings.CutPrefix(c.Callee.S, tsName); ok && h.ambient {
			parts := strings.SplitN(key, "\x00", 3)
			scope, _ := strconv.Atoi(parts[1])
			if h.mayRead(parts[0], scope, parts[2], map[string]bool{}) {
				return logincheck.Effect{Value: logincheck.Value{}, Unread: &logincheck.Reason{Cause: logincheck.CauseFunction, Name: parts[2], File: c.In.File, Line: c.Line, Place: logincheck.PlaceHandler}}, true
			}
		}
		return logincheck.Effect{}, false
	}
	return h.library(c, p, arg)
}

// mayRead reports a name whose code is not followed and may read the login
// of the request on its own: a function of the repository whose outline
// leads to a session, or a name that is not found and speaks of a login.
func (h *tsLogin) mayRead(file string, scope int, dotted string, seen map[string]bool) bool {
	key := file + "\x00" + dotted
	if seen[key] {
		return false
	}
	seen[key] = true
	if len(seen) > 400 {
		return true
	}
	ref, why := h.b.function(file, scope, dottedExpr(dotted), dotted, 0)
	at, ok := ref.offset()
	if why != "" || !ok {
		return loginish(dotted)
	}
	s := h.l.r.files[ref.file].Login
	if s == nil {
		// A file that is not kept at all, such as a component's.
		return loginish(dotted)
	}
	for i := range s.Outlines {
		o := &s.Outlines[i]
		if o.Offset != at {
			continue
		}
		for _, call := range o.Calls {
			if call == "?" {
				continue
			}
			v := h.named(ref.file, ref.scope, call)
			switch {
			case v.K == logincheck.Func && !v.F.Fn.Aside:
				// A kept function: it may look for a login.
				return true
			case strings.HasPrefix(v.S, tsExternal):
				module, _, _ := strings.Cut(strings.TrimPrefix(v.S, tsExternal), "#")
				if module == "next/headers" || speaks(module) || strings.HasPrefix(module, "@supabase/") {
					return true
				}
			case h.mayRead(ref.file, ref.scope, call, seen):
				return true
			}
		}
		return false
	}
	return true
}

var loginNames = regexp.MustCompile(`(?i)(auth|session|currentuser|getuser|viewer|protect|guard|login|signedin)`)

func loginish(dotted string) bool { return loginNames.MatchString(dotted) }

// passportHeader are the usual names of the passport strategies that read a
// credential of the request and answer 401 without one. Others send the
// visitor to a login page, or read the body.
var passportHeader = map[string]bool{"jwt": true, "bearer": true, "basic": true, "digest": true, "headerapikey": true, "localapikey": true, "jwt-cookiecombo": true, "cookie": true}

func passportStrategy(v logincheck.Value) string {
	if len(v.T) > 0 && v.T[0].K == logincheck.Text {
		return v.T[0].S
	}
	return ""
}

// respond is a call on Express's or the Pages Router's response.
func (h *tsLogin) respond(c *logincheck.Call) (logincheck.Effect, bool) {
	status := strings.TrimPrefix(strings.TrimPrefix(c.Recv.S, tsResponse), ":")
	if v, ok := c.State["\x00statusCode"]; ok && status == "" {
		status = numberText(v)
	}
	if status == "" {
		status = "200"
	}
	switch c.Name {
	case "status", "writeHead":
		s := logincheck.StatusUnknown
		if len(c.Args) > 0 {
			s = numberText(c.Args[0])
		}
		return does(thing(tsResponse + ":" + s))
	case "json", "send", "end", "render", "jsonp", "sendFile", "download", "pipe", "write":
		return logincheck.Effect{Value: *c.Recv, Send: status}, true
	case "sendStatus":
		return logincheck.Effect{Value: *c.Recv, Send: goWriteStatus(c.Args, 0)}, true
	case "redirect":
		at := 0
		if len(c.Args) > 1 {
			at = 1
		}
		return logincheck.Effect{Value: *c.Recv, Send: goRedirect(c.Args, at)}, true
	}
	return does(*c.Recv)
}

// construct reads `new X(...)` of a repository class: an error with the
// status its constructor stores.
func (h *tsLogin) construct(c *logincheck.Call, key string) (logincheck.Effect, bool) {
	file, name := h.class(key)
	failed := func(status string) (logincheck.Effect, bool) {
		return does(logincheck.Value{K: logincheck.Failure, S: status, Type: file + "#" + name})
	}
	s := h.l.r.files[file].Login
	if s != nil {
		for i := range s.Functions {
			fn := &s.Functions[i]
			if fn.Class != name || fn.Name != "constructor" {
				continue
			}
			for j := range fn.Body {
				x := fn.Body[j].X
				if s := h.superStatus(x, file); s != "" {
					return failed(s)
				}
				if x == nil || x.K != facts.LoginAssign || x.O.K != facts.LoginMember || x.O.N != "status" && x.O.N != "statusCode" {
					continue
				}
				v := &x.A[0]
				usual := ""
				if (v.K == facts.LoginElse || v.K == facts.LoginOr) && len(v.A) == 2 {
					// this.statusCode = statusCode ?? 500
					usual, v = v.A[1].N, &v.A[0]
				}
				if v.K == facts.LoginNumber {
					return failed(v.N)
				}
				for k, prm := range fn.Params {
					if v.K != facts.LoginName || prm.Name != v.N {
						continue
					}
					switch {
					case k < len(c.Args):
						return failed(numberText(c.Args[k]))
					case prm.Default != nil && prm.Default.K == facts.LoginNumber:
						return failed(prm.Default.N)
					case usual != "":
						return failed(usual)
					}
				}
			}
		}
	}
	if strings.HasSuffix(name, "Error") || strings.HasSuffix(name, "Exception") {
		if status := refusalIn(c.Args); status != "" {
			return failed(status)
		}
		return failed(logincheck.StatusUnknown)
	}
	return logincheck.Effect{}, false
}

// refusalIn is the 401 or 403 that an error is made with.
func refusalIn(args []logincheck.Value) string {
	for _, a := range args {
		if a.K == logincheck.Fields {
			for _, key := range []string{"status", "statusCode"} {
				if v, ok := a.P[key]; ok {
					a = v
					break
				}
			}
		}
		if a.K == logincheck.Number && logincheck.Refusal(a.S) {
			return a.S
		}
	}
	return ""
}

// class is the file and name of the class behind a name tag.
func (h *tsLogin) class(key string) (string, string) {
	parts := strings.SplitN(key, "\x00", 3)
	scope, _ := strconv.Atoi(parts[1])
	file, name := parts[0], parts[2]
	name = name[strings.LastIndex(name, ".")+1:]
	b, _, ok := h.l.r.binding(file, scope, strings.SplitN(parts[2], ".", 2)[0])
	if !ok || b.Module == "" {
		return h.required(file, scope, parts[2], name)
	}
	member := ""
	if strings.Contains(parts[2], ".") {
		member = name
	}
	if x := h.l.modules().ImportBinding(file, b.Module, b.Export, member); x.File != "" {
		return x.File, x.Name
	}
	return file, name
}

// required is the file and name behind a name that CommonJS gives:
// const { ApiError } = require("./errors"), const E = errors.ApiError and
// errors.ApiError itself.
func (h *tsLogin) required(file string, scope int, dotted, name string) (string, string) {
	owner, member, isMember := strings.Cut(dotted, ".")
	b, at, ok := h.l.r.binding(file, scope, owner)
	if !ok || b.Module != "" {
		return file, name
	}
	v := b.Value
	if v.Kind == "member_expression" && v.Object != nil && v.Object.Kind == "identifier" && !isMember {
		// const CustomError = utils.CustomError
		member, isMember = v.Name, true
		if o, _, ok := h.l.r.binding(file, at, v.Object.Name); ok && o.Module == "" {
			v = o.Value
		}
	}
	if !requireForm(v) {
		return file, name
	}
	call := v
	if v.Kind == "member_expression" {
		call, member, isMember = *v.Object, v.Name, true
	}
	if !isMember || strings.Contains(member, ".") || len(call.Args) != 1 {
		return file, name
	}
	target, local := h.l.r.requiredFile(file, call.Args[0].Name, call.Offset)
	if !local || target == "" {
		return file, name
	}
	for i := 0; i < maxDerefDepth; i++ {
		// module.exports = require("./utils")
		data := h.l.r.files[target].Routes
		if data == nil || data.CommonJS == nil || data.CommonJS.Module == nil || data.CommonJS.Module.Kind != "call_expression" || !requireForm(*data.CommonJS.Module) {
			break
		}
		next, local := h.l.r.requiredFile(target, data.CommonJS.Module.Args[0].Name, data.CommonJS.Module.Offset)
		if !local || next == "" || next == target {
			break
		}
		target = next
	}
	return target, member
}

// superStatus is the status a constructor hands to its base class:
// super(message, 401) or super({ statusCode: 401 }).
func (h *tsLogin) superStatus(x *facts.LoginExpr, file string) string {
	if x == nil || x.K != facts.LoginCall || x.O.K != facts.LoginName || x.O.N != "super" {
		return ""
	}
	read := func(e *facts.LoginExpr) string {
		if e.K == facts.LoginNumber && len(e.N) == 3 && (e.N[0] == '4' || e.N[0] == '5') {
			return e.N
		}
		if e.K == facts.LoginMember {
			if v := h.named(file, 0, e.Dotted()); v.K == logincheck.Number {
				return v.S
			}
		}
		return ""
	}
	for i := range x.A {
		a := &x.A[i]
		if a.K != facts.LoginObject {
			if s := read(a); s != "" {
				return s
			}
			continue
		}
		for k, key := range a.Keys {
			if (key == "status" || key == "statusCode" || key == "code") && k < len(a.A) {
				if s := read(&a.A[k]); s != "" {
					return s
				}
			}
		}
	}
	return ""
}

// library is a call of a package outside the repository, or of a global. What
// an object kept in a global variable answers rests on an assumption (LC-V10).
func (h *tsLogin) library(c *logincheck.Call, p string, arg func(int) logincheck.Value) (logincheck.Effect, bool) {
	module, rest, _ := strings.Cut(p, "#")
	rest = strings.TrimPrefix(rest, "*.")
	module, kept, isKept := strings.Cut(module, tsKept)
	e, ok := h.libraryCall(c, module+"#"+rest, arg)
	if isKept && ok {
		e.Assumes = kept
	}
	return e, ok
}

func (h *tsLogin) libraryCall(c *logincheck.Call, p string, arg func(int) logincheck.Value) (logincheck.Effect, bool) {
	module, name, _ := strings.Cut(p, "#")
	name = strings.TrimPrefix(name, "default.")
	answer := func(s string) (logincheck.Effect, bool) {
		kind := "Response"
		if module == "next/server" {
			kind = "NextResponse"
		}
		return does(logincheck.Value{K: logincheck.Answer, S: s, Type: kind})
	}
	// gone: a login that is not there, or what was made of one.
	gone := func(v logincheck.Value) bool { return v.K == logincheck.Missing || v.Void }
	switch p {
	case "#Error", "#TypeError", "#RangeError", "#ReferenceError", "#SyntaxError", "#URIError", "#EvalError", "#AggregateError":
		return does(logincheck.Value{K: logincheck.Failure})
	case "#String":
		// String(undefined) is a text.
		if a := arg(0); a.K == logincheck.Missing {
			return does(logincheck.Value{Cred: a.Cred, Void: a.Visitor()})
		}
		return does(arg(0))
	case "#Boolean", "#Number":
		a := arg(0)
		if a.K == logincheck.Missing {
			a.Nil = logincheck.NilFalsy
			if p == "#Boolean" {
				a.Nil = logincheck.NilFalse
			}
		}
		return does(a)
	case "#Promise.all":
		if a := arg(0); a.K == logincheck.Several {
			return does(a)
		}
		return does(logincheck.Value{Cred: arg(0).Cred})
	case "#Promise.reject":
		return logincheck.Effect{Raise: true, Value: arg(0)}, true
	case "#Promise.resolve":
		return does(arg(0))
	case "#Response", "next/server#NextResponse":
		return answer(optionStatus(arg(1), len(c.Args) > 1, "200"))
	case "#Response.json", "next/server#NextResponse.json":
		return answer(optionStatus(arg(1), len(c.Args) > 1, "200"))
	case "next/server#NextResponse.redirect", "#Response.redirect":
		if a := arg(0); a.K == logincheck.Fields || a.K == logincheck.Present && a.S == "url" {
			return answer(goRedirect([]logincheck.Value{a.P["url"]}, 0))
		}
		return answer(goRedirect(c.Args, 0))
	case "next/server#NextResponse.next":
		// The request goes on when a middleware file returns it. Many make it
		// first and answer something else in its place later.
		return does(thing(tsGoesOn))
	case "#URL":
		if arg(0).K == logincheck.Text {
			return does(logincheck.Value{K: logincheck.Fields, Open: true, P: map[string]logincheck.Value{"url": arg(0)}})
		}
		return does(logincheck.Value{K: logincheck.Present})
	case "next/navigation#redirect", "next/navigation#permanentRedirect":
		return refuse(goRedirect(c.Args, 0))
	case "next/navigation#notFound":
		return refuse("404")
	case "next/navigation#unauthorized":
		return refuse("401")
	case "next/navigation#forbidden":
		return refuse("403")
	case "next/headers#cookies":
		return does(thing(tsCookies))
	case "next/headers#headers":
		return does(thing(tsHeaders))
	case "#Headers":
		// A copy of the request's headers holds the login too.
		if a := arg(0); a.K == logincheck.Thing {
			return does(a)
		}
	case "#Object.fromEntries", "#Object.assign", "#JSON.parse", "#JSON.stringify":
		return does(logincheck.Value{Cred: arg(0).Cred, Void: strings.HasPrefix(p, "#JSON") && logincheck.Empty(arg(0))})
	case "#Buffer.from", "#atob", "#decodeURIComponent":
		return does(logincheck.Value{Cred: arg(0).Cred, Void: tsEmpty(c.Args)})
	}
	if asks, throws := tsClients(p); asks && asksWith(c.Args) {
		return h.asks(c, p, throws)
	}
	if tsAxiosWrites.MatchString(p) {
		return logincheck.Effect{Write: writtenAt(c)}, true
	}
	if e, ok := h.trpc(c, module, name, arg); ok {
		return e, true
	}
	none := noLogin(logincheck.NilNone)
	switch module {
	case "crypto", "node:crypto", "":
		if module == "" && !strings.HasPrefix(name, "crypto.") {
			break
		}
		return h.crypto(c, p, name)
	case "next-auth", "next-auth/next":
		if name == "getServerSession" || name == "unstable_getServerSession" || name == "default().auth" {
			if len(c.Args) == 1 && c.Args[0].K == logincheck.Func {
				// auth(handler) hands the request on with req.auth.
				return logincheck.Effect{}, false
			}
			return noSession(none)
		}
	case "next-auth/react":
		if name == "getSession" {
			return noSession(none)
		}
	case "next-auth/jwt":
		if name == "getToken" {
			return noSession(none)
		}
	case "@clerk/nextjs/server", "@clerk/nextjs", "@clerk/express", "@clerk/backend":
		switch name {
		case "auth", "getAuth":
			if major := declaredMajor(h.l.r, c.In.File, "@clerk/nextjs"); name == "auth" && c.Expr.P != facts.LoginAwaited && (major == 0 || major >= 6) {
				// A promise since version 6; userId of a promise is no login and
				// no null either.
				return does(logincheck.Value{Cred: true, Held: true})
			}
			return noSession(logincheck.Value{K: logincheck.Fields, Open: true, Cred: true, Direct: true, P: map[string]logincheck.Value{"userId": none, "sessionId": none, "orgId": none, "sessionClaims": none, "isAuthenticated": none}})
		case "currentUser":
			return noSession(none)
		}
	case "jsonwebtoken":
		if name == "verify" && gone(arg(0)) {
			if last := arg(len(c.Args) - 1); last.K == logincheck.Func {
				return logincheck.Effect{Follow: last.F, Args: []logincheck.Value{failure(true), missing(true)}}, true
			}
			return logincheck.Effect{Raise: true, Value: failure(true)}, true
		}
		if name == "decode" && gone(arg(0)) {
			return does(none)
		}
	case "jose":
		if (strings.HasSuffix(name, "Verify") || strings.HasSuffix(name, "Decrypt")) && gone(arg(0)) {
			return logincheck.Effect{Raise: true, Value: failure(true)}, true
		}
	case "http-errors":
		return does(logincheck.Value{K: logincheck.Failure, S: numberText(arg(0))})
	case "express-async-handler":
		return does(arg(0))
	case "passport":
		if name == "authenticate" {
			v := logincheck.Value{K: logincheck.Present, S: tsPassport, T: c.Args}
			for _, a := range c.Args {
				if a.K == logincheck.Func {
					v.F = a.F
				}
			}
			return does(v)
		}
	case "better-auth/node":
		if name == "fromNodeHeaders" {
			// The same headers in another shape.
			return does(arg(0))
		}
	case "better-auth":
		if strings.HasSuffix(name, ".api.getSession") {
			return noSession(none)
		}
		if name == "betterAuth" {
			return does(logincheck.Value{S: tsExternal + p + "()"})
		}
	}
	if tsStorage.MatchString(p) && strings.HasSuffix(name, ".getStore") {
		// What an earlier step put there may be the login.
		return does(logincheck.Value{Held: true})
	}
	if tsTraces(module) || tsStorage.MatchString(p) {
		if n := len(c.Args); tsRunsCallback.MatchString(name) {
			for i := range c.Args {
				if f := c.Args[n-1-i]; f.K == logincheck.Func {
					// context.with(ctx, () => next()) runs the function once and
					// gives its result.
					return logincheck.Effect{Follow: f.F, Args: logincheck.Unknowns(f.F)}, true
				}
			}
		}
		return does(logincheck.Value{S: tsExternal + p + "()"})
	}
	if strings.HasPrefix(module, "@supabase/") {
		switch {
		case strings.HasSuffix(name, ".auth.getUser"):
			return noSession(logincheck.Value{K: logincheck.Fields, P: map[string]logincheck.Value{"data": {K: logincheck.Fields, P: map[string]logincheck.Value{"user": none}}, "error": failure(true)}})
		case strings.HasSuffix(name, ".auth.getClaims"):
			return noSession(logincheck.Value{K: logincheck.Fields, P: map[string]logincheck.Value{"data": none, "error": failure(true)}})
		case strings.HasSuffix(name, ".auth.getSession"):
			// It reads the cookie and verifies nothing.
			return logincheck.Effect{Value: logincheck.Value{Cred: true}, Unread: &logincheck.Reason{Cause: logincheck.CausePresence, Name: c.Expr.O.Dotted(), File: c.In.File, Line: c.Line, Place: logincheck.PlaceHandler, Detail: "a session"}}, true
		}
		return does(logincheck.Value{S: tsExternal + p + "()"})
	}
	if speaks(module) {
		return logincheck.Effect{Value: logincheck.Value{Cred: true}, Unread: &logincheck.Reason{Cause: logincheck.CauseLibrary, Name: c.Expr.O.Dotted(), File: c.In.File, Line: c.Line, Place: logincheck.PlaceHandler, Detail: module}}, true
	}
	if tsQuiet[module] && strings.HasSuffix(name, "()") && len(c.Args) == 3 {
		// cors()(req, res, next): a middleware that asks for no login, called by
		// hand, goes on with its third argument.
		switch last := c.Args[2]; last.K {
		case logincheck.Func:
			return logincheck.Effect{Follow: last.F}, true
		case logincheck.Next:
			return logincheck.Effect{Pass: true}, true
		}
	}
	cred, callback := false, false
	for _, v := range c.Args {
		cred = cred || v.Cred
		callback = callback || v.K == logincheck.Func
		if module != "" && logincheck.Carries(v) {
			return logincheck.Effect{Alone: onlyRequest(c.Args), Value: logincheck.Value{Cred: true}, Unread: &logincheck.Reason{Cause: logincheck.CauseLibrary, Name: c.Expr.O.Dotted(), File: c.In.File, Line: c.Line, Place: logincheck.PlaceHandler, Detail: module}}, true
		}
	}
	if callback || module != "" && !tsQuietPackage(module) {
		return logincheck.Effect{}, false
	}
	if p == "#fetch" && !cred && len(c.Args) > 1 {
		// Another request than a reading one changes something elsewhere.
		method := logincheck.Value{}
		if o := c.Args[1]; o.K == logincheck.Fields {
			m, ok := o.P["method"]
			if method = m; !ok && !o.Open {
				method = textValue("GET")
			}
		}
		if method.K != logincheck.Text || !strings.EqualFold(method.S, "GET") && !strings.EqualFold(method.S, "HEAD") {
			return logincheck.Effect{Write: fmt.Sprintf("fetch at line %d", c.Line)}, true
		}
	}
	return does(logincheck.Value{Cred: cred})
}

// crypto is a call of node's crypto. What it makes of a login that is not
// there, with a key of the program, is no valid login (LC-44). A comparison or
// a check of a signature gives an answer that is not known.
func (h *tsLogin) crypto(c *logincheck.Call, p, name string) (logincheck.Effect, bool) {
	name = strings.TrimPrefix(name, "crypto.")
	v := logincheck.Value{}
	void, open := false, false
	for _, a := range c.Args {
		v.Cred = v.Cred || a.Cred
		void = void || a.Void || a.Visitor()
		open = open || a.Shown || a.Cred && !a.Void && !a.Visitor()
		if a.K == logincheck.Func || logincheck.Carries(a) {
			return logincheck.Effect{}, false
		}
	}
	if low := strings.ToLower(name); strings.Contains(low, "equal") || strings.Contains(low, "verif") {
		return does(v)
	}
	v.Void = void && !open
	if !v.Void && strings.HasPrefix(name, "create") && !strings.Contains(name, "()") {
		// createHmac(...).update(token).digest()
		v.S = tsExternal + p + "()"
	} else if !v.Void && strings.HasSuffix(name, "().update") {
		v.S = strings.TrimSuffix(tsExternal+p, ".update")
	}
	return logincheck.Effect{Quiet: true, Value: v}, true
}

// tsEmpty is logincheck.Empty for the arguments of a call: a name at the top
// of a file, such as TAG_LENGTH, says nothing of the request either.
func tsEmpty(args []logincheck.Value) bool {
	parts := make([]logincheck.Value, 0, len(args))
	for _, a := range args {
		if a.K == logincheck.Unknown && !a.Cred && !a.Shown && strings.HasPrefix(a.S, tsName) {
			continue
		}
		parts = append(parts, a)
	}
	return logincheck.Empty(parts...)
}

// onlyRequest reports arguments that hold the request and nothing else to
// answer it or to pass it on with.
func onlyRequest(args []logincheck.Value) bool {
	for _, v := range args {
		if v.K == logincheck.Next || v.K == logincheck.Func || v.K == logincheck.Several || v.K == logincheck.Fields || v.K == logincheck.Thing && v.S != logincheck.ThingRequest {
			return false
		}
	}
	return true
}

var tsAxios = regexp.MustCompile(`^axios#(default|axios)?(\.?create\(\))?(\.)?(get|post|put|patch|delete|head|request)?$`)

// tsAxiosWrites are the calls of axios that change something elsewhere.
var tsAxiosWrites = regexp.MustCompile(`^axios#(default|axios)?(\.?create\(\))?\.?(post|put|patch|delete)$`)

// tsClients reports a call of an HTTP client that asks another service.
// throws says that the client throws for an answer that is no success.
func tsClients(p string) (asks, throws bool) {
	switch {
	case p == "#fetch", p == "node-fetch#default", p == "undici#fetch", p == "undici#request":
		return true, false
	case tsAxios.MatchString(p):
		return true, true
	}
	return false, false
}

// speaks reports a package whose name says that it deals with logins: what
// it reads of a request is not known.
func speaks(module string) bool {
	m := strings.ToLower(module)
	return strings.Contains(m, "auth") || strings.Contains(m, "clerk") || strings.Contains(m, "session") || strings.Contains(m, "passport") || strings.Contains(m, "keycloak")
}

// tsQuiet are the packages whose middleware asks for no login (LC-18).
var tsQuiet = map[string]bool{"morgan": true, "compression": true, "cors": true, "helmet": true, "cookie-parser": true, "celebrate": true, "express-validator": true, "body-parser": true,
	"express": true, "express-rate-limit": true, "multer": true, "csurf": true, "@dr.pogodin/csurf": true, "hpp": true, "response-time": true, "serve-static": true, "express-session": true, "cookie-session": true,
	"method-override": true, "swagger-ui-express": true, "express-fileupload": true, "serve-favicon": true, "express-winston": true, "pino-http": true, "express-pino-logger": true, "connect-timeout": true, "connect-flash": true, "express-slow-down": true}

// value reads a middleware or handler expression of a registration.
func (h *tsLogin) value(file string, scope int, e facts.RouteExpr, depth int) []logincheck.Value {
	if depth > 6 {
		return []logincheck.Value{{}}
	}
	f, s, d := h.l.derefAll(file, scope, e, 0)
	label := whitespace(e.Text)
	if len(label) > 80 {
		label = ""
	}
	switch d.Kind {
	case "arrow_function", "function_expression":
		if fn := h.function(h.l.byOffsetRef(f, d.Offset, label, 0)); fn != nil {
			return []logincheck.Value{funcValue(fn)}
		}
		if s := h.l.r.files[f].Login; s != nil {
			for i := range s.Functions {
				if s.Functions[i].Offset == d.Offset {
					return []logincheck.Value{funcValue(&logincheck.Function{File: f, Fn: &s.Functions[i], Name: label})}
				}
			}
		}
	case "call_expression":
		if d.Object == nil || requireForm(d) {
			break
		}
		var args []logincheck.Value
		for _, a := range d.Args {
			vs := h.value(f, s, a, depth+1)
			if len(vs) != 1 {
				vs = []logincheck.Value{{}}
			}
			args = append(args, vs[0])
		}
		var out []logincheck.Value
		for _, callee := range h.value(f, s, *d.Object, depth+1) {
			switch {
			case callee.K == logincheck.Func:
				ends, ok := logincheck.Follow(h, callee.F, args, nil, logincheck.Depth)
				if !ok {
					return []logincheck.Value{{}}
				}
				for _, end := range ends {
					if end.Kind != logincheck.EndReturn {
						continue
					}
					v := end.Value
					if v.K == logincheck.Func && v.F.Name == "" {
						v.F.Name, v.F.ID = callee.F.Name, callee.F.ID
					}
					out = append(out, v)
				}
			case strings.HasPrefix(callee.S, tsExternal):
				p := strings.TrimPrefix(callee.S, tsExternal)
				if p == "express-async-handler#default" && len(args) == 1 {
					out = append(out, args[0])
					continue
				}
				v := logincheck.Value{S: callee.S + "()", T: args}
				if p == "passport#authenticate" {
					v.S = tsPassport
					for _, a := range args {
						if a.K == logincheck.Func {
							v.F = a.F
						}
					}
				}
				out = append(out, v)
			default:
				return []logincheck.Value{{}}
			}
		}
		if len(out) > 0 {
			return out
		}
		return []logincheck.Value{{}}
	case "object":
		o := logincheck.Value{K: logincheck.Fields, P: map[string]logincheck.Value{}, Open: d.Spread()}
		members := d.Properties()
		for _, k := range slices.Sorted(maps.Keys(members)) {
			vs := h.value(f, s, members[k], depth+1)
			if len(vs) == 1 {
				o.P[k] = vs[0]
			}
		}
		return []logincheck.Value{o}
	}
	return []logincheck.Value{h.resolved(file, scope, e, label)}
}

// tsParams are the values of an Express or Next.js function. An error
// handler (four parameters) never runs for a request without an error.
func tsParams(fn *facts.LoginFunction, next bool) []logincheck.Value {
	if next {
		return []logincheck.Value{thing(logincheck.ThingRequest), {}}
	}
	return []logincheck.Value{thing(logincheck.ThingRequest), thing(tsResponse), {K: logincheck.Next}}
}

// middleware judges one middleware expression.
func (h *tsLogin) middleware(way *logincheck.Way, s logincheck.Step, file string, scope int, e facts.RouteExpr, state map[string]logincheck.Value, before bool) bool {
	if e.Kind == "identifier" || e.Kind == "member_expression" {
		// const guards = [requireLogin, limit]
		if f, sc, d := h.l.derefAll(file, scope, e, 0); d.Kind == "array" {
			file, scope, e = f, sc, d
		}
	}
	if e.Kind == "array" {
		unread := false
		for _, a := range e.Args {
			t := s
			t.Name = middlewareLabel(a)
			unread = h.middleware(way, t, file, scope, a, state, before || unread) || unread
		}
		return unread
	}
	if h.b.nonAuth(file, scope, e) {
		way.AddStep(s)
		return false
	}
	if src, ok := h.b.authSource(file, scope, e, s.Line); ok && src.label != "passport" {
		if src.kind == routeshape.Fact {
			way.AddCheck(logincheck.Check{Step: s, Rule: "LC-18", Answers: []string{"401"}})
			return false
		}
		for _, r := range src.reasons {
			if strings.Contains(r, "not read") {
				// An option that is not read may switch the check off.
				way.AddReason(logincheck.CauseArgument, s, "")
				return true
			}
		}
		way.AddRead(s)
		return false
	}
	var all []logincheck.Judged
	for _, v := range h.value(file, scope, e, 0) {
		switch {
		case v.S == tsPassport:
			if v.F == nil {
				if !passportHeader[passportStrategy(v)] {
					way.AddReason(logincheck.CauseCredential, s, "401")
					return true
				}
				way.AddCheck(logincheck.Check{Step: s, Rule: "LC-18", Answers: []string{"401"}})
				return false
			}
			way.AddReason(logincheck.CauseFunction, s, "")
			return true
		case strings.HasPrefix(v.S, tsExternal):
			module, _, _ := strings.Cut(strings.TrimPrefix(v.S, tsExternal), "#")
			if tsQuiet[module] {
				way.AddStep(s)
				return false
			}
			way.AddReason(logincheck.CauseLibrary, s, module)
			return speaks(module)
		case v.K != logincheck.Func:
			way.AddReason(logincheck.CauseFunction, s, "")
			return true
		}
		if len(v.F.Fn.Params) >= 4 {
			all = append(all, logincheck.Judged{})
			continue
		}
		s.Function, s.DefinedFile, s.DefinedLine = v.F.ID, v.F.File, v.F.Fn.Line
		params := tsParams(v.F.Fn, false)
		ends, ok := logincheck.Follow(h, v.F, params, state, logincheck.Depth)
		all = append(all, askJudged(h, v.F, params, state, ends, ok, logincheck.ReturnEnds).Firm())
	}
	if len(all) == 0 {
		way.AddReason(logincheck.CauseFunction, s, "")
		return true
	}
	return addJudged(way, s, all, state, before)
}

// expressWay decides the login check of an Express route.
func (h *tsLogin) expressWay(info *routeInfo) logincheck.Result {
	n := info.node
	way := &logincheck.Way{}
	state := map[string]logincheck.Value{}
	unread := false
	steps, _ := h.l.r.modules.Notes[earlierKey].(map[string][]earlierStep)
	earlier, noted := steps[n.Identity]
	// They run in the order of the stack: those of a file by their lines.
	runEarlier := func(file string, line int) {
		var rest []earlierStep
		for _, e := range earlier {
			if file == "" || e.file == file && e.span.StartLine < line {
				unread = h.earlier(way, e, state, unread) || unread
			} else {
				rest = append(rest, e)
			}
		}
		earlier = rest
	}
	if list, ok := n.Attributes["mounted_middleware"].([]map[string]any); ok {
		for _, m := range list {
			file, _ := m["file"].(string)
			span, _ := m["span"].(contract.Span)
			name, _ := m["name"].(string)
			runEarlier(file, span.StartLine)
			s := logincheck.Step{Name: name, File: file, Line: span.StartLine, Place: logincheck.PlaceRouter}
			scope, e, ok := h.used(file, span, name)
			if !ok {
				way.AddReason(logincheck.CauseFunction, s, "")
				unread = true
				continue
			}
			s.Name = middlewareLabel(e)
			unread = h.middleware(way, s, file, scope, e, state, unread) || unread
		}
	}
	runEarlier("", 0)
	for _, m := range paramCallbacksOf(n) {
		unread = h.paramCallback(way, m, state, unread) || unread
	}
	if list, ok := n.Attributes["mounted_middleware_unknown"].([]map[string]any); ok {
		for _, m := range list {
			file, _ := m["file"].(string)
			span, _ := m["span"].(contract.Span)
			name, _ := m["expression"].(string)
			reason, _ := m["reason"].(string)
			s := logincheck.Step{Name: name, File: file, Line: span.StartLine, Place: logincheck.PlaceRouter}
			if len(s.Name) > 80 {
				s.Name = "<inline middleware>"
			}
			cause, detail := tsUnknown(reason)
			if cause == logincheck.CauseMount {
				s = logincheck.Step{}
			} else if cause == logincheck.CauseReceivesApp {
				if !h.mayRegister(file, 0, name, 0) {
					continue
				}
			} else if scope, e, ok := h.used(file, span, name); ok && h.quietly(file, scope, e) {
				continue
			}
			if cause == "" {
				if noted {
					// earlier has said what is known of it.
					continue
				}
				cause = logincheck.CauseOrder
			}
			way.AddReason(cause, s, detail)
		}
	}
	if paths, ok := n.Attributes[MountAttribute]; ok && paths != nil {
		way.AddReason(logincheck.CauseMount, logincheck.Step{}, "")
	}
	listed, _ := n.Attributes["middleware"].([]string)
	if info.call != nil {
		if len(listed) != len(info.own) {
			way.AddReason(logincheck.CauseUnread, logincheck.Step{}, "")
			unread = true
		}
		for _, a := range info.own {
			s := logincheck.Step{Name: middlewareLabel(a), File: n.File, Line: info.call.Span.StartLine, Place: logincheck.PlaceRoute}
			unread = h.middleware(way, s, n.File, info.call.Scope, a, state, unread) || unread
		}
	}
	var fn *logincheck.Function
	if info.handler != nil {
		fn = h.function(*info.handler)
	}
	if fn == nil && info.call != nil {
		args := info.call.Args
		if info.call.Pattern == nil && len(args) > 0 {
			args = args[1:]
		}
		if len(args) > 0 {
			if vs := h.value(n.File, info.call.Scope, args[len(args)-1], 0); len(vs) == 1 && vs[0].K == logincheck.Func {
				fn = vs[0].F
			}
		}
	}
	h.handler(way, fn, tsParams(nil, false), state, unread)
	return way.Result()
}

func (h *tsLogin) handler(way *logincheck.Way, fn *logincheck.Function, args []logincheck.Value, state map[string]logincheck.Value, unread bool) {
	if fn == nil {
		way.AddReason(logincheck.CauseHandler, logincheck.Step{}, "")
		return
	}
	h.stored = false
	ends, ok := logincheck.Follow(h, fn, args, state, logincheck.Depth)
	unread = unread || h.front && h.stored
	addHandler(way, h, fn, args, state, askJudged(h, fn, args, state, ends, ok, logincheck.Handler).Firm(), unread)
}

// earlier judges a step of earlierSteps. One that never passes the request
// on answers it: the route's own work is then not reached.
func (h *tsLogin) earlier(way *logincheck.Way, e earlierStep, state map[string]logincheck.Value, before bool) bool {
	step := func(x facts.RouteExpr) logincheck.Step {
		return logincheck.Step{Name: middlewareLabel(x), File: e.file, Line: e.span.StartLine, Place: logincheck.PlaceRouter}
	}
	if e.cause == logincheck.CauseReceivesApp {
		if !h.mayRegister(e.file, e.scope, e.exprs[0].Name, 0) {
			return false
		}
		way.AddReason(e.cause, step(e.exprs[0]), "")
		return true
	}
	for _, x := range e.exprs {
		if h.answers(e.file, e.scope, x) {
			return false
		}
	}
	unread := false
	for _, x := range e.exprs {
		switch {
		case e.cause == "":
			unread = h.middleware(way, step(x), e.file, e.scope, x, state, before || unread) || unread
		case !h.quietly(e.file, e.scope, x):
			way.AddReason(e.cause, step(x), "")
			unread = true
		}
	}
	return unread
}

// tsServes are the functions of packages that only serve an application they
// are given: they add nothing to it.
var tsServes = map[string]bool{"@vendia/serverless-express#default": true, "@codegenie/serverless-express#default": true, "aws-serverless-express#createServer": true, "serverless-http#default": true,
	"http#createServer": true, "https#createServer": true, "http2#createSecureServer": true, "node:http#createServer": true, "node:https#createServer": true, "supertest#default": true,
	"spdy#createServer": true, "firebase-functions#https.onRequest": true, "firebase-functions/v1#https.onRequest": true, "firebase-functions/v2#https.onRequest": true,
	"firebase-functions/https#onRequest": true, "firebase-functions/v2/https#onRequest": true}

// mayRegister reports whether a function that is given an app or router may
// add middleware to it. It does not when it only serves the app, or when its
// code neither calls a method of what it is given nor hands it on to code
// that may.
func (h *tsLogin) mayRegister(file string, scope int, name string, depth int) bool {
	if name == "" || strings.HasPrefix(name, "new ") || depth > 4 {
		return true
	}
	v := h.named(file, scope, name)
	if p, ok := strings.CutPrefix(v.S, tsExternal); ok {
		return !tsServes[p] && !tsServes[strings.Replace(p, "#default.", "#", 1)]
	}
	if v.K != logincheck.Func || v.F == nil || v.F.Fn.Cut {
		return true
	}
	given := map[string]bool{}
	for _, p := range v.F.Fn.Params {
		given[p.Name] = true
		for _, k := range p.Keys {
			given[k] = true
		}
	}
	delete(given, "")
	may := false
	var holds func(x *facts.LoginExpr) bool
	holds = func(x *facts.LoginExpr) bool {
		if x == nil {
			return false
		}
		if x.K == facts.LoginName {
			return given[x.N]
		}
		return (x.K == facts.LoginObject || x.K == facts.LoginList || x.K == facts.LoginSpread || x.K == facts.LoginMember) && (holds(x.O) || slices.ContainsFunc(x.A, func(a facts.LoginExpr) bool { return holds(&a) }))
	}
	eachPython(v.F.Fn.Body, func(x *facts.LoginExpr) {
		switch x.K {
		case facts.LoginFunc:
			// A function inside may do it later.
			may = true
		case facts.LoginAssign, facts.LoginAny:
			may = may || holds(x.O) || slices.ContainsFunc(x.A, func(a facts.LoginExpr) bool { return holds(&a) })
		case facts.LoginCall, facts.LoginNew:
			if x.O != nil && x.O.K == facts.LoginMember && holds(x.O.O) && x.O.N != "listen" && x.O.N != "set" && x.O.N != "get" {
				may = true
			}
			if slices.ContainsFunc(x.A, func(a facts.LoginExpr) bool { return holds(&a) }) {
				may = may || h.mayRegister(v.F.File, h.l.scopeOf(v.F.File, v.F.Fn.Offset), x.O.Dotted(), depth+1)
			}
		}
	})
	return may
}

// answers reports a handler that is read and never passes a request on: it
// takes no next, or uses it for errors alone.
func (h *tsLogin) answers(file string, scope int, x facts.RouteExpr) bool {
	vs := h.value(file, scope, x, 0)
	if len(vs) != 1 || vs[0].K != logincheck.Func || vs[0].F.Fn.Cut {
		return false
	}
	f := vs[0].F
	if len(f.Fn.Params) != 3 {
		return len(f.Fn.Params) == 2 && f.Fn.Params[0].Type != "..." && f.Fn.Params[1].Type != "..."
	}
	next := f.Fn.Params[2].Name
	if next == "" {
		return false
	}
	uses, errors := 0, 0
	// caught are the names of catch clauses: next(e) of one is an error,
	// next(err) of another name may be next(undefined).
	caught := map[string]bool{}
	var clauses func(list []facts.LoginStmt)
	clauses = func(list []facts.LoginStmt) {
		for i := range list {
			s := &list[i]
			if s.K == facts.LoginTry {
				for _, c := range s.B {
					for _, n := range c.N {
						caught[n] = true
					}
				}
			}
			clauses(s.A)
			clauses(s.B)
			clauses(s.C)
		}
	}
	failed := func(e *facts.LoginExpr) bool {
		return e.K == facts.LoginNew || e.K == facts.LoginObject || e.K == facts.LoginName && caught[e.N]
	}
	named := func(e *facts.LoginExpr) bool { return e != nil && e.K == facts.LoginName && e.N == next }
	var walk func(fn *facts.LoginFunction, depth int)
	walk = func(fn *facts.LoginFunction, depth int) {
		if fn == nil || fn.Cut || depth > 6 {
			uses++ // not read to its end
			return
		}
		clauses(fn.Body)
		eachPython(fn.Body, func(e *facts.LoginExpr) {
			switch {
			case named(e):
				uses++
			case e.K == facts.LoginFunc:
				walk(h.Literal(f, e.F), depth+1)
			case e.K == facts.LoginCall && named(e.O) && len(e.A) == 1 && failed(&e.A[0]):
				errors++ // next(err)
			case e.K == facts.LoginCall && e.O != nil && e.O.K == facts.LoginMember && e.O.N == "catch" && len(e.A) == 1 && named(&e.A[0]):
				errors++ // promise.catch(next)
			}
		})
	}
	walk(f.Fn, 0)
	return uses == errors
}

func paramCallbacksOf(n *contract.Node) []map[string]any {
	list, _ := n.Attributes["param_callbacks"].([]map[string]any)
	return list
}

// paramCallback judges a function of app.param or router.param, which runs
// before the route with (req, res, next, value).
func (h *tsLogin) paramCallback(way *logincheck.Way, m map[string]any, state map[string]logincheck.Value, before bool) bool {
	file, _ := m["file"].(string)
	span, _ := m["span"].(contract.Span)
	name, _ := m["name"].(string)
	reason, _ := m["reason"].(string)
	s := logincheck.Step{Name: name, File: file, Line: span.StartLine, Place: logincheck.PlaceRouter}
	if len(s.Name) > 80 {
		s.Name = "<inline middleware>"
	}
	var fn *logincheck.Function
	if data := h.l.r.files[file].Routes; data != nil {
		for _, c := range data.Clients {
			if e := c.Expression; c.Span == span && len(e.Args) == 2 {
				if vs := h.value(file, c.Scope, e.Args[1], 0); len(vs) == 1 && vs[0].K == logincheck.Func {
					fn = vs[0].F
				}
			}
		}
	}
	if fn == nil {
		way.AddReason(logincheck.CauseFunction, s, "")
		return true
	}
	s.Function, s.DefinedFile, s.DefinedLine = fn.ID, fn.File, fn.Fn.Line
	params := tsParams(fn.Fn, false)
	ends, ok := logincheck.Follow(h, fn, params, state, logincheck.Depth)
	j := askJudged(h, fn, params, state, ends, ok, logincheck.ReturnEnds)
	if reason == "" {
		return addJudged(way, s, []logincheck.Judged{j}, state, before)
	}
	if j.Verdict == logincheck.Neutral {
		way.AddStep(s)
		return false
	}
	cause, detail := tsUnknown(reason)
	way.AddReason(cause, s, detail)
	return true
}

// used finds the argument of a use call that a stored entry names.
func (h *tsLogin) used(file string, span contract.Span, name string) (int, facts.RouteExpr, bool) {
	if data := h.l.r.files[file].Routes; data != nil {
		for _, c := range data.Calls {
			if c.Span != span || c.Method != "use" {
				continue
			}
			for _, a := range c.Args {
				if whitespace(a.Text) == name {
					return c.Scope, a, true
				}
			}
		}
	}
	return 0, facts.RouteExpr{}, false
}

// quietly reports a middleware that asks for no login whenever it runs.
func (h *tsLogin) quietly(file string, scope int, e facts.RouteExpr) bool {
	way := &logincheck.Way{}
	h.middleware(way, logincheck.Step{Name: "x"}, file, scope, e, map[string]logincheck.Value{}, false)
	way.ReadToEnd()
	r := way.Result()
	return r.State == logincheck.NoneSeen && len(r.Reads) == 0
}

// tsUnknown is the cause of an entry of mounted_middleware_unknown; "" for
// one that cannot ask for a login.
func tsUnknown(reason string) (logincheck.Cause, string) {
	switch {
	case strings.HasPrefix(reason, "conditional"):
		return logincheck.CauseCondition, ""
	case strings.HasPrefix(reason, "declared on some"), strings.HasPrefix(reason, "applied on some"):
		return logincheck.CauseSomeWays, ""
	case strings.HasPrefix(reason, "order"):
		return logincheck.CauseOrder, ""
	case strings.HasPrefix(reason, "not mounted"):
		return logincheck.CauseMount, ""
	case strings.HasPrefix(reason, "passed to"):
		return logincheck.CauseReceivesApp, ""
	case strings.HasPrefix(reason, "router "), strings.HasPrefix(reason, "earlier route handler"):
		// Read apart, function by function (earlierSteps).
		return "", ""
	case strings.HasPrefix(reason, "path "), strings.HasPrefix(reason, "dynamic path"), strings.HasPrefix(reason, "route p"):
		return logincheck.CausePath, ""
	}
	return logincheck.CauseUnread, ""
}

// nextWay decides the login check of a Next.js route handler or API route.
func (h *tsLogin) nextWay(info *routeInfo, pages bool) logincheck.Result {
	way := &logincheck.Way{}
	unread := h.nextFile(way, info.node)
	fn := h.nextFunction(info, pages)
	args := tsParams(nil, true)
	if pages {
		args = tsParams(nil, false)[:2]
	}
	if e, scope, ok := h.exported(info.node.File, info.node.Attributes, pages); fn == nil && ok && e.Kind == "call_expression" && e.Object != nil {
		if x := h.imported(info.node.File, scope, *e.Object); strings.HasPrefix(x, trpcAdapters) {
			_, name, _ := strings.Cut(x, "#")
			line := 0
			if info.node.Span != nil {
				line = info.node.Span.StartLine
			}
			way.AddReason(logincheck.CauseProcedures, logincheck.Step{Name: name, File: info.node.File, Line: line, Place: logincheck.PlaceRoute}, "")
			return way.Result()
		}
	}
	h.returns = !pages
	h.handler(way, fn, args, map[string]logincheck.Value{}, unread)
	return way.Result()
}

// nextFunction is the function of a Next.js route or action.
func (h *tsLogin) nextFunction(info *routeInfo, pages bool) *logincheck.Function {
	n := info.node
	if info.handler != nil {
		if fn := h.function(*info.handler); fn != nil {
			return fn
		}
	}
	if e, scope, ok := h.exported(n.File, n.Attributes, pages); ok {
		if vs := h.value(n.File, scope, e, 0); len(vs) == 1 && vs[0].K == logincheck.Func {
			return vs[0].F
		}
	}
	return nil
}

// exported is the expression a file exports as the route's handler, such
// as withAuth(handler).
func (h *tsLogin) exported(file string, attrs map[string]any, pages bool) (facts.RouteExpr, int, bool) {
	data := h.l.r.files[file].Routes
	if data == nil || len(data.Scopes) == 0 {
		return facts.RouteExpr{}, 0, false
	}
	name, _ := attrs["method"].(string)
	if action, ok := attrs["action"].(string); ok {
		name = action
	}
	if pages || name == "default" {
		name = "@default"
	}
	b, ok := data.Scopes[0].Bindings[name]
	if !ok || b.Module != "" || b.Mutable {
		return facts.RouteExpr{}, 0, false
	}
	return b.Value, 0, true
}

// nextFile judges the project's middleware or proxy file when its matcher
// may cover the route (LC-12).
func (h *tsLogin) nextFile(way *logincheck.Way, n *contract.Node) bool {
	dir, _ := n.Attributes["project"].(string)
	pattern, _ := n.Attributes["pattern"].(string)
	for _, base := range []string{dir, path.Join(dir, "src")} {
		for _, name := range []string{"middleware", "proxy"} {
			for _, ext := range []string{".ts", ".js", ".mjs", ".mts"} {
				file := strings.TrimPrefix(path.Join(base, name+ext), "./")
				if _, ok := h.l.r.files[file]; !ok || h.b.middlewareMatches(file, pattern) == "" || h.leavesOut(file, pattern) {
					continue
				}
				one, s, ok := h.nextFileJudged(file, name)
				if !ok {
					way.AddReason(logincheck.CauseFunction, s, "")
					return true
				}
				j := []logincheck.Judged{one}
				cause := h.matcherDoubt(file, pattern)
				if cause == "" {
					return addJudged(way, s, j, map[string]logincheck.Value{}, false)
				}
				alone := &logincheck.Way{}
				addJudged(alone, s, j, map[string]logincheck.Value{}, false)
				alone.ReadToEnd()
				if alone.Result().State == logincheck.NoneSeen {
					way.AddStep(s)
					return false
				}
				way.AddReason(cause, s, "")
				return true
			}
		}
	}
	return false
}

// nextFileJudged runs the function of a middleware or proxy file.
func (h *tsLogin) nextFileJudged(file, name string) (logincheck.Judged, logincheck.Step, bool) {
	s := logincheck.Step{Name: file, File: file, Line: 1, Place: logincheck.PlaceFile}
	data := h.l.r.files[file].Routes
	if data == nil || len(data.Scopes) == 0 {
		return logincheck.Judged{}, s, false
	}
	var v logincheck.Value
	for _, export := range []string{name, "@default"} {
		b, ok := data.Scopes[0].Bindings[export]
		if !ok {
			continue
		}
		if b.Module == "" && (b.Value.Kind == "arrow_function" || b.Value.Kind == "function_expression" || b.Value.Kind == "call_expression") {
			if vs := h.value(file, 0, b.Value, 0); len(vs) == 1 {
				v = vs[0]
			}
		} else if export != "@default" {
			v = h.named(file, 0, export)
		}
		if v.K == logincheck.Func {
			break
		}
	}
	if v.K != logincheck.Func {
		return logincheck.Judged{}, s, false
	}
	s.Function, s.DefinedFile, s.DefinedLine, s.Line = v.F.ID, v.F.File, v.F.Fn.Line, v.F.Fn.Line
	run := func(y logincheck.Reply) ([]logincheck.End, bool) {
		ends, ok := logincheck.FollowReply(h, v.F, tsParams(nil, true), nil, logincheck.Depth, y)
		for i := range ends {
			// Only a response ends the request here.
			if ends[i].Kind == logincheck.EndReturn && ends[i].Value.K == logincheck.Answer {
				ends[i].Kind, ends[i].Status = logincheck.EndRefuse, ends[i].Value.S
			}
		}
		return ends, ok
	}
	ends, ok := run(logincheck.Reply{})
	one := logincheck.Judge(ends, ok, logincheck.ReturnPasses)
	one.Ask(ends, logincheck.ReturnPasses, run)
	return one.Firm(), s, true
}

// matcherDoubt is why a middleware file may not run for a route that its
// matcher does not leave out; "" when it runs for every request of it.
func (h *tsLogin) matcherDoubt(file, pattern string) logincheck.Cause {
	data := h.l.r.files[file].Routes
	if data == nil || len(data.Scopes) == 0 {
		return logincheck.CausePath
	}
	if _, ok := data.Scopes[0].Bindings["config"]; !ok {
		return ""
	}
	s := h.l.r.files[file].Login
	if s == nil {
		return logincheck.CausePath
	}
	config, ok := s.Consts["config"]
	if !ok || config.K != facts.LoginObject {
		return logincheck.CausePath
	}
	cause := logincheck.Cause("")
	for i, key := range config.Keys {
		if key == "..." {
			return logincheck.CausePath
		}
		if key != "matcher" || i >= len(config.A) {
			continue
		}
		list := []facts.LoginExpr{config.A[i]}
		if config.A[i].K == facts.LoginList {
			list = config.A[i].A
		}
		cause = logincheck.CausePath
		for _, e := range list {
			why := logincheck.Cause("")
			if e.K == facts.LoginObject {
				// { source, has, missing }: a header can switch it off.
				source := facts.LoginExpr{}
				for j, k := range e.Keys {
					if k == "source" && j < len(e.A) {
						source = e.A[j]
					} else {
						why = logincheck.CauseCondition
					}
				}
				e = source
			}
			if e.K != facts.LoginString || !matcherCovers(e.N, pattern) {
				continue
			}
			if why == "" {
				return ""
			}
			cause = why
		}
	}
	return cause
}

// matcherCovers reports a matcher that takes every request of a route: a path
// of literal segments and parameters, or "/((?!a|b).*)" when no alternative
// can start the route's path.
func matcherCovers(matcher, pattern string) bool {
	if inner, ok := strings.CutPrefix(matcher, "/((?!"); ok {
		inner, ok = strings.CutSuffix(inner, ").*)")
		if !ok || excludes(matcher, pattern) {
			return false
		}
		path := strings.TrimPrefix(pattern, "/")
		if !strings.Contains(path, "{") {
			re, err := regexp.Compile("^(?:" + inner + ")")
			return err == nil && !re.MatchString(path)
		}
		// A value of a parameter may complete an alternative.
		start := path[:strings.Index(path, "{")]
		for _, alt := range strings.Split(inner, "|") {
			if alt == "" || strings.ContainsAny(alt, "\\*+?[]{}^$.()") || strings.HasPrefix(alt, start) {
				return false
			}
		}
		return true
	}
	if strings.ContainsAny(matcher, "()[]{}\\|^$") || !strings.HasPrefix(matcher, "/") {
		return false
	}
	ms, ts := splitPath(matcher), splitPath(pattern)
	var match func(i, j int) bool
	match = func(i, j int) bool {
		if i == len(ms) {
			return j == len(ts)
		}
		if strings.HasPrefix(ms[i], ":") {
			switch {
			case i == len(ms)-1 && strings.HasSuffix(ms[i], "*"):
				return true
			case i == len(ms)-1 && strings.HasSuffix(ms[i], "+"):
				return j < len(ts)
			case strings.ContainsAny(ms[i], "*+?"):
				return false
			}
			return j < len(ts) && !strings.HasPrefix(ts[j], "{*") && match(i+1, j+1)
		}
		return j < len(ts) && ms[i] == ts[j] && match(i+1, j+1)
	}
	return match(0, 0)
}

// leavesOut reports a middleware file whose matcher, a literal text or a list
// of them, does not cover the route.
func (h *tsLogin) leavesOut(file, pattern string) bool {
	s := h.l.r.files[file].Login
	if s == nil {
		return false
	}
	config, ok := s.Consts["config"]
	if !ok || config.K != facts.LoginObject {
		return false
	}
	for i, key := range config.Keys {
		if key != "matcher" || i >= len(config.A) {
			continue
		}
		list := []facts.LoginExpr{config.A[i]}
		if config.A[i].K == facts.LoginList {
			list = config.A[i].A
		}
		for _, e := range list {
			if e.K != facts.LoginString || !excludes(e.N, pattern) && matcherMayMatch(e.N, pattern) {
				return false
			}
		}
		return len(list) > 0
	}
	return false
}

// excludes reports a matcher of the form "/((?!api|_next).*)" one of whose
// literal alternatives starts the route's path.
func excludes(matcher, pattern string) bool {
	inner, ok := strings.CutPrefix(matcher, "/((?!")
	if !ok {
		return false
	}
	inner, ok = strings.CutSuffix(inner, ").*)")
	if !ok || strings.ContainsAny(inner, "()") {
		return false
	}
	path := strings.TrimPrefix(pattern, "/")
	if i := strings.Index(path, "{"); i >= 0 {
		path = path[:i]
	}
	for _, alt := range strings.Split(inner, "|") {
		if alt != "" && !strings.ContainsAny(alt, "\\*+?[]{}^$.") && strings.HasPrefix(path, alt) {
			return true
		}
	}
	return false
}

// loginOf decides a node's login check; a failure becomes a diagnostic and
// leaves it not known.
func (l *shapeLinker) loginOf(n *contract.Node, framework string) (out logincheck.Result, problem *contract.Diagnostic) {
	defer func() {
		if v := recover(); v != nil {
			out = (&logincheck.Way{}).Result()
			problem = &contract.Diagnostic{Type: "diagnostic", File: n.File, Severity: "warning", Code: "route_shape_failed", Message: fmt.Sprintf("%s: login check: %v", n.QualifiedName, v)}
		}
	}()
	info := routeInfo{node: n, framework: framework, libs: map[string]middlewareUse{}}
	switch framework {
	case "express":
		l.expressHandler(&info)
	case "nextjs_pages":
		l.pagesHandler(&info)
	default:
		if identity, _ := n.Attributes["handler"].(string); identity != "" {
			if ref, ok := l.byIdentity(identity); ok {
				info.handler = &ref
			}
		}
	}
	if l.logins == nil {
		l.logins = map[string]logincheck.Value{}
	}
	h := &tsLogin{l: l, b: newShapeBuilder(l, &info, routeshape.New(logincheck.Depth)), names: l.logins, ambient: framework != "express"}
	if framework == "express" {
		return h.expressWay(&info), nil
	}
	if n.Kind == "server_action" {
		return h.actionWay(&info), nil
	}
	return h.nextWay(&info, framework == "nextjs_pages"), nil
}
