package routes

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/python"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Login checks of FastAPI routes (row LC-8 of
// docs/contract/claims/login-checks.md): the dependencies of the app, the
// routers, the route and the handler's parameters run in FastAPI's order
// with a request that carries no credentials, then the handler does.

type pyLogin struct {
	files    map[string]facts.Facts
	modules  *python.ModuleResolver
	security *securityLinker
	// deps memoizes the dependency functions by identity.
	deps map[string]pyDep
	// global are the middleware registrations of every application.
	global []*pyGlobal
	// overrides are the dependencies that the program replaces.
	overrides []pyOverride
	// object reads the application or router an expression stands for, and
	// test says whether a file is one of the tests.
	object func(file string, scope int, e facts.RouteExpr) pythonObject
	test   func(file string) bool
	// apps are the applications outside the tests by the first folder of
	// their file; served those of the route being read, one set per path.
	apps   map[string][]string
	served []map[string]bool
	// state is what the middleware before the route stored for the request.
	state map[string]logincheck.Value
	// asked are the questions behind the reasons of dependencies that other
	// dependencies ask first.
	asked map[logincheck.Reason]*logincheck.Ask
}

// pyLoginRoute is one registration with what stands above it.
type pyLoginRoute struct {
	file     string
	span     contract.Span
	scope    int
	receiver facts.RouteExpr
	chains   []dependencyList
	own      dependencyList
	handler  string
	mounted  bool
	// apps are the applications each path of the route goes through.
	apps []map[string]bool
}

type pyOverride struct {
	file string
	facts.LoginOverride
}

type pyGlobal struct {
	file string
	facts.LoginGlobal
	// on is the application it is registered on, once it was looked for:
	// that reads every call of the repository, and no route changes it.
	on *pyApplication
}

type pyApplication struct {
	key         string
	conditional bool
}

func newPyLogin(files map[string]facts.Facts, modules *python.ModuleResolver, security *securityLinker, r *fastapiResolver, rules testscope.Rules) *pyLogin {
	l := &pyLogin{files: files, modules: modules, security: security, deps: map[string]pyDep{}, apps: map[string][]string{}, asked: map[logincheck.Reason]*logincheck.Ask{}}
	l.object = func(file string, scope int, e facts.RouteExpr) pythonObject {
		return r.object(file, scope, e, map[string]bool{})
	}
	l.test = func(file string) bool { return testscope.Classify(file, rules) == testscope.Test }
	for key, o := range r.objects {
		if o.kind == "app" && o.baseKey == "" && !l.test(o.file) {
			l.apps[top(o.file)] = append(l.apps[top(o.file)], key)
		}
	}
	for _, file := range facts.Paths(files) {
		if s := files[file].Login; s != nil && files[file].Python != nil {
			for _, g := range s.Global {
				l.global = append(l.global, &pyGlobal{file: file, LoginGlobal: g})
			}
			for _, o := range s.Overrides {
				l.overrides = append(l.overrides, pyOverride{file, o})
			}
		}
	}
	return l
}

const (
	pyHeaders  = "headers"
	pyCookies  = "cookies"
	pyQuery    = "query"
	pySession  = "session"
	pyExternal = "ext:"
	pyModule   = "mod:"
)

// returnsAnswer implements answering: FastAPI answers with what a handler
// returns.
func (l *pyLogin) returnsAnswer() bool { return true }

// Nothing implements logincheck.Exact.
func (l *pyLogin) Nothing() logincheck.Value {
	return logincheck.Value{K: logincheck.Missing, Nil: logincheck.NilNone}
}

// Literal implements logincheck.Host.
func (l *pyLogin) Literal(f *logincheck.Function, i int) *facts.LoginFunction {
	s := l.files[f.File].Login
	if s == nil || i < 1 || i > len(s.Functions) {
		return nil
	}
	return &s.Functions[i-1]
}

// ofScope is the kept function of a scope.
func (l *pyLogin) ofScope(file string, scope int, identity string) *logincheck.Function {
	s := l.files[file].Login
	if s == nil {
		return nil
	}
	for i := range s.Functions {
		if s.Functions[i].Offset == scope {
			fn := &s.Functions[i]
			name := fn.Name
			if fn.Class != "" {
				name = fn.Class + "." + name
			}
			return &logincheck.Function{File: file, Fn: fn, Name: name, ID: identity}
		}
	}
	return nil
}

func (l *pyLogin) binding(b python.Binding) logincheck.Value {
	switch {
	case b.External:
		n := fullName(b)
		if m := pyStatus.FindStringSubmatch(n + "_"); m != nil && (strings.HasPrefix(n, "starlette.status.") || strings.HasPrefix(n, "fastapi.status.")) {
			return logincheck.Value{K: logincheck.Number, S: m[1]}
		}
		return logincheck.Value{S: pyExternal + n}
	case b.File == "" || b.Module != nil:
		return logincheck.Value{}
	case b.Syntax.Value.Kind == "function_definition":
		if fn := l.ofScope(b.File, b.Syntax.ClassScope, b.Identity); fn != nil {
			return funcValue(fn)
		}
	case b.Syntax.Value.Kind == "class_definition":
		return logincheck.Value{K: logincheck.Present, S: "class:" + b.File + "\x00" + b.Syntax.Value.Name}
	case b.Scope == 0 && b.Syntax.Stable:
		switch b.Syntax.Value.Kind {
		case "literal":
			return textValue(b.Syntax.Value.Name)
		case "none":
			return l.Nothing()
		case "false":
			return logincheck.Value{K: logincheck.Missing, Nil: logincheck.NilFalse}
		case "true":
			return logincheck.Value{K: logincheck.Present}
		case "call":
			// credentials_error = HTTPException(status_code=401)
			s := l.files[b.File].Login
			if s == nil {
				break
			}
			c, ok := s.Consts[b.Name]
			if !ok || c.O == nil {
				break
			}
			t := l.modules.Callable(b.File, 0, c.O.Dotted())
			if t.External && pyClient.MatchString(fullName(t)) {
				// It outlives the request: it keeps the cookies of earlier
				// answers, and other code may give it a login.
				return logincheck.Value{K: logincheck.Present, S: pyExternal + fullName(t) + pyOpenClient}
			}
			if n := fullName(t); !t.External || n != "fastapi.HTTPException" && n != "fastapi.exceptions.HTTPException" && n != "starlette.exceptions.HTTPException" {
				break
			}
			status := logincheck.StatusUnknown
			for i := range c.A {
				if i < len(c.Keys) && c.Keys[i] != "status_code" && (i > 0 || c.Keys[i] != "") {
					continue
				}
				if m := pyStatus.FindStringSubmatch(c.A[i].N + "_"); m != nil {
					status = m[1]
				} else if c.A[i].K == facts.LoginNumber {
					status = c.A[i].N
				}
				break
			}
			return logincheck.Value{K: logincheck.Failure, S: status, Type: "HTTPException", Bases: []string{fullName(t)}}
		}
	}
	return logincheck.Value{}
}

// scopeOf is the scope names of f are read in.
func pyScope(f *logincheck.Function) int {
	if f.Fn != nil && f.Fn.Offset > 0 {
		return f.Fn.Offset
	}
	return 0
}

// Name implements logincheck.Host.
func (l *pyLogin) Name(f *logincheck.Function, name string) logincheck.Value {
	b := l.modules.Expression(f.File, pyScope(f), facts.RouteExpr{Kind: "identifier", Name: name, Text: name})
	if b.Module != nil {
		return thing(pyModule + f.File + "\x00" + name)
	}
	if b.File == "" && !b.External {
		return logincheck.Value{S: pyExternal + name}
	}
	return l.binding(b)
}

var pyStatus = regexp.MustCompile(`HTTP_(\d{3})_`)

// Member implements logincheck.Host.
func (l *pyLogin) Member(v logincheck.Value, name string) logincheck.Value {
	if m, ok := l.asgiMember(v, name); ok {
		return m
	}
	switch v.S {
	case logincheck.ThingRequest:
		switch name {
		case "headers":
			return thing(pyHeaders)
		case "cookies":
			return thing(pyCookies)
		case "query_params":
			return thing(pyQuery)
		case "session":
			return thing(pySession)
		case "state":
			return thing(logincheck.ThingStore)
		case "user", "auth":
			return logincheck.Value{Cred: true}
		}
		return logincheck.Value{Shown: true}
	case logincheck.ThingStore:
		if logincheck.UserName(name) {
			return logincheck.Value{K: logincheck.Missing, Cred: true}
		}
		return logincheck.Value{}
	case pyHeaders, pyCookies, pyQuery, pySession:
		return credentialGet(v.S, textValue(name))
	}
	if strings.HasPrefix(v.S, pyScheme) && name == "credentials" {
		return v
	}
	if m := pyStatus.FindStringSubmatch(name + "_"); m != nil {
		return logincheck.Value{K: logincheck.Number, S: m[1]}
	}
	if s := tsStatusNames[strings.ToUpper(name)]; s != "" && (v.S == pyExternal+"http.HTTPStatus" || v.S == pyExternal+"httpx.codes" || v.S == pyExternal+"requests.codes") {
		return logincheck.Value{K: logincheck.Number, S: s}
	}
	if rest, ok := strings.CutPrefix(v.S, pyModule); ok {
		file, dotted, _ := strings.Cut(rest, "\x00")
		b := l.modules.Callable(file, 0, dotted+"."+name)
		if b.Module != nil {
			return thing(pyModule + file + "\x00" + dotted + "." + name)
		}
		return l.binding(b)
	}
	if p, ok := strings.CutPrefix(v.S, pyExternal); ok {
		return logincheck.Value{S: pyExternal + p + "." + name}
	}
	return logincheck.Value{Cred: v.Cred, Shown: v.Shown}
}

// keyword is the value of a call's argument by name or position.
func pyArgument(c *logincheck.Call, name string, at int) (logincheck.Value, bool) {
	for i := range c.Args {
		key := ""
		if i < len(c.Expr.Keys) {
			key = c.Expr.Keys[i]
		}
		if key == name || key == "" && i == at {
			return c.Args[i], true
		}
	}
	return logincheck.Value{}, false
}

func pyStatusOf(c *logincheck.Call, at int) string {
	v, ok := pyArgument(c, "status_code", at)
	if ok && v.K == logincheck.Number {
		return v.S
	}
	if !ok {
		return ""
	}
	return logincheck.StatusUnknown
}

// credentialGet reads a value by name from a header, cookie, query or
// session mapping.
func credentialGet(from string, key logincheck.Value) logincheck.Value {
	if key.K != logincheck.Text {
		// Which header or cookie it reads is not known.
		return logincheck.Value{Held: from != pyQuery}
	}
	if from == pySession {
		if logincheck.UserName(key.S) || logincheck.CredentialName(key.S) {
			return missing(true)
		}
		return logincheck.Value{}
	}
	if from == pyQuery {
		return logincheck.Query(key.S)
	}
	if logincheck.CredentialName(key.S) {
		return noLogin(logincheck.NilNone)
	}
	return logincheck.Value{Shown: true}
}

// Call implements logincheck.Host.
func (l *pyLogin) Call(c *logincheck.Call) (logincheck.Effect, bool) {
	arg := func(i int) logincheck.Value {
		if i < len(c.Args) {
			return c.Args[i]
		}
		return logincheck.Value{}
	}
	if e, ok := l.asgiCall(c); ok {
		return e, true
	}
	if c.Recv != nil && c.Recv.K == logincheck.Thing {
		switch c.Recv.S {
		case pyHeaders, pyCookies, pyQuery, pySession:
			if c.Name == "get" {
				v := credentialGet(c.Recv.S, arg(0))
				if v.K == logincheck.Missing && len(c.Args) > 1 && c.Args[1].K != logincheck.Missing {
					d := c.Args[1]
					d.Cred, d.Direct = true, true
					return does(d)
				}
				return does(v)
			}
			return does(logincheck.Value{Cred: true})
		case logincheck.ThingRequest:
			// body(), json(), url_for(): no login.
			return does(logincheck.Value{})
		}
	}
	if c.Recv != nil && c.Recv.K == logincheck.Missing {
		return logincheck.Effect{}, false
	}
	p, external := strings.CutPrefix(c.Callee.S, pyExternal)
	if class, ok := strings.CutPrefix(c.Callee.S, "class:"); ok {
		file, name, _ := strings.Cut(class, "\x00")
		return l.construct(c, file, name)
	}
	if !external {
		return logincheck.Effect{}, false
	}
	name := p[strings.LastIndex(p, ".")+1:]
	module := strings.TrimSuffix(strings.TrimSuffix(p, name), ".")
	root, _, _ := strings.Cut(p, ".")
	if e, ok := l.asks(c, p); ok {
		return e, true
	}
	switch p {
	case "bool":
		return does(arg(0))
	case "str", "getattr":
		if p == "getattr" && arg(0).K == logincheck.Thing && arg(0).S == logincheck.ThingStore && arg(1).K == logincheck.Text {
			if v, ok := c.State[arg(1).S]; ok {
				return does(v)
			}
			return does(l.Member(arg(0), arg(1).S))
		}
		if p == "getattr" && arg(0).K == logincheck.Missing {
			return does(arg(2))
		}
		return does(logincheck.Value{Cred: arg(0).Cred})
	case "len":
		if a := arg(0); a.K == logincheck.Missing || a.K == logincheck.Several {
			return does(logincheck.Value{K: a.K, Cred: a.Cred, T: a.T})
		}
	}
	if bases, ok := pyExceptions[p]; ok {
		return does(logincheck.Value{K: logincheck.Failure, Type: p, Bases: append([]string{p}, bases...)})
	}
	switch p {
	case "starlette.concurrency.run_in_threadpool", "fastapi.concurrency.run_in_threadpool", "asyncio.to_thread", "anyio.to_thread.run_sync":
		if arg(0).K == logincheck.Func && len(c.Expr.Keys) == 0 {
			return logincheck.Effect{Follow: arg(0).F, Args: c.Args[1:]}, true
		}
		return logincheck.Effect{}, false
	case "fastapi.security.utils.get_authorization_scheme_param":
		if arg(0).K == logincheck.Missing {
			empty := missing(true)
			return does(several(empty, empty))
		}
	}
	if root == "fastapi" || root == "starlette" {
		switch {
		case name == "HTTPException":
			s := pyStatusOf(c, 0)
			if s == "" {
				s = logincheck.StatusUnknown
			}
			return does(logincheck.Value{K: logincheck.Failure, S: s, Type: name, Bases: []string{p}})
		case name == "WebSocketException":
			return does(logincheck.Value{K: logincheck.Failure, S: logincheck.StatusUnknown, Type: name, Bases: []string{p}})
		case name == "RedirectResponse":
			v, _ := pyArgument(c, "url", 0)
			return does(logincheck.Value{K: logincheck.Answer, S: goRedirect([]logincheck.Value{v}, 0)})
		case strings.HasSuffix(name, "Response"):
			at := 1
			s := pyStatusOf(c, at)
			if s == "" {
				s = "200"
			}
			return does(logincheck.Value{K: logincheck.Answer, S: s})
		}
		for _, v := range c.Args {
			if logincheck.Carries(v) {
				return logincheck.Effect{}, false
			}
		}
		return does(logincheck.Value{Cred: arg(0).Cred})
	}
	if (root == "jwt" || root == "jose" || root == "authlib") && name == "decode" {
		if a := arg(0); a.K == logincheck.Missing || a.K == logincheck.Text && a.S == "" {
			// An empty text is no token.
			return logincheck.Effect{Raise: true, Tests: true, Value: logincheck.Value{K: logincheck.Failure, Cred: true}}, true
		}
		return logincheck.Effect{Tests: arg(0).Cred, Value: logincheck.Value{Cred: arg(0).Cred}}, true
	}
	cred := false
	for _, v := range c.Args {
		if logincheck.Carries(v) {
			return logincheck.Effect{Value: logincheck.Value{Cred: true}, Unread: &logincheck.Reason{Cause: logincheck.CauseLibrary, Name: c.Expr.O.Dotted(), File: c.In.File, Line: c.Line, Place: logincheck.PlaceHandler, Detail: root}}, true
		}
		cred = cred || v.Cred
	}
	if module == "" && pyBuiltins[name] {
		return does(logincheck.Value{Cred: cred})
	}
	return logincheck.Effect{}, false
}

// Harmless implements logincheck.Thrower.
func (l *pyLogin) Harmless(name string, callee logincheck.Value) bool {
	if p, ok := strings.CutPrefix(callee.S, pyExternal); ok {
		root, _, module := strings.Cut(p, ".")
		if module && pyQuietPackages[root] {
			return true
		}
	}
	return logincheck.Harmless(name)
}

// pyBuiltins are Python's own functions that refuse nothing; a name outside
// this list that nobody declares is code that is not read.
var pyBuiltins = setOfNames(`abs all any ascii bin bool bytearray bytes callable chr dict dir divmod enumerate filter float format frozenset getattr
	hasattr hash hex id int isinstance issubclass iter len list map max min next object oct ord pow print range repr reversed round set setattr slice
	sorted str sum super tuple type vars zip`)

// pyQuietPackages are packages that refuse no request: Python's own that work
// on values, and those that log or read a database.
var pyQuietPackages = setOfNames(`asyncio base64 binascii collections copy dataclasses datetime decimal enum functools hashlib hmac html io itertools json
	logging math operator os pathlib random re secrets string struct sys textwrap time traceback types typing typing_extensions unicodedata urllib uuid
	warnings zoneinfo loguru structlog sqlalchemy sqlmodel pydantic orjson bcrypt passlib`)

func setOfNames(list string) map[string]bool {
	out := map[string]bool{}
	for _, n := range strings.Fields(list) {
		out[n] = true
	}
	return out
}

// pyExceptions are Python's own exceptions that programs raise, with the
// classes they extend below Exception.
var pyExceptions = map[string][]string{
	"Exception": nil, "ArithmeticError": nil, "AssertionError": nil, "AttributeError": nil, "BufferError": nil, "EOFError": nil, "ImportError": nil, "LookupError": nil, "MemoryError": nil,
	"NameError": nil, "OSError": nil, "RuntimeError": nil, "StopAsyncIteration": nil, "StopIteration": nil, "SyntaxError": nil, "SystemError": nil, "TypeError": nil, "ValueError": nil,
	"KeyError": {"LookupError"}, "IndexError": {"LookupError"}, "NotImplementedError": {"RuntimeError"}, "RecursionError": {"RuntimeError"}, "ModuleNotFoundError": {"ImportError"},
	"PermissionError": {"OSError"}, "TimeoutError": {"OSError"}, "ConnectionError": {"OSError"}, "FileNotFoundError": {"OSError"}, "FileExistsError": {"OSError"},
	"ConnectionRefusedError": {"ConnectionError", "OSError"}, "ConnectionResetError": {"ConnectionError", "OSError"}, "IOError": {"OSError"},
	"UnicodeError": {"ValueError"}, "UnicodeDecodeError": {"UnicodeError", "ValueError"}, "UnicodeEncodeError": {"UnicodeError", "ValueError"},
	"ZeroDivisionError": {"ArithmeticError"}, "OverflowError": {"ArithmeticError"},
}

// Catches implements logincheck.Catcher: a clause catches the class it names
// and every class that extends it.
func (l *pyLogin) Catches(clause, thrown logincheck.Value) (caught, sure bool) {
	want, external := strings.CutPrefix(clause.S, pyExternal)
	if !external && !strings.HasPrefix(clause.S, "class:") {
		return false, false
	}
	web := func(n string) (string, bool) {
		root, _, _ := strings.Cut(n, ".")
		return n[strings.LastIndex(n, ".")+1:], root == "fastapi" || root == "starlette"
	}
	whole := len(thrown.Bases) > 0
	for _, b := range thrown.Bases {
		if b == want {
			return true, true
		}
		if b == "?" {
			whole = false
			continue
		}
		have, a := web(b)
		name, z := web(want)
		if a && z && have == name {
			// FastAPI's HTTPException extends Starlette's.
			return true, strings.HasPrefix(want, "starlette.") || strings.HasPrefix(b, "fastapi.")
		}
	}
	if _, own := pyExceptions[want]; external && !own && !strings.Contains(want, ".") {
		// A name nobody declares.
		return false, false
	}
	return false, whole
}

// lineageOf lists the classes a repository class extends, itself first, as
// Catches compares them; "?" stands for one that is not read.
func (l *pyLogin) lineageOf(file, name string, depth int) []string {
	out := []string{"class:" + file + "\x00" + name}
	p := l.files[file].Python
	if p == nil || depth > 6 || len(p.Scopes) == 0 {
		return append(out, "?")
	}
	b, ok := p.Scopes[0].Bindings[name]
	if !ok || b.Value.Kind != "class_definition" || b.Count > 1 {
		return append(out, "?")
	}
	for _, base := range b.Bases {
		t := l.modules.Expression(file, 0, base)
		switch {
		case t.External:
			n := fullName(t)
			out = append(out, n)
			if root, _, _ := strings.Cut(n, "."); root != "fastapi" && root != "starlette" {
				out = append(out, "?")
			}
		case t.File == "":
			out = append(out, base.Name)
			if more, ok := pyExceptions[base.Name]; ok {
				out = append(out, more...)
			} else {
				out = append(out, "?")
			}
		case t.Syntax.Value.Kind == "class_definition":
			out = append(out, l.lineageOf(t.File, t.Syntax.Value.Name, depth+1)...)
		default:
			out = append(out, "?")
		}
	}
	return out
}

// construct makes a value of a repository class: an exception when the
// class is one, with the status its bases or its constructor give.
func (l *pyLogin) construct(c *logincheck.Call, file, name string) (logincheck.Effect, bool) {
	kind, status := l.exception(file, name, 0)
	if !kind {
		for _, v := range c.Args {
			if logincheck.Carries(v) {
				return logincheck.Effect{}, false
			}
		}
		return does(logincheck.Value{K: logincheck.Present, S: "object:" + file + "\x00" + name})
	}
	if status == "" {
		status = pyStatusOf(c, -1)
	}
	if status == "" {
		status = logincheck.StatusUnknown
	}
	return does(logincheck.Value{K: logincheck.Failure, S: status, Type: name, Bases: l.lineageOf(file, name, 0)})
}

// exception reports a class that extends an exception, and the status its
// constructor passes to HTTPException.
func (l *pyLogin) exception(file, name string, depth int) (bool, string) {
	p := l.files[file].Python
	if p == nil || depth > 6 || len(p.Scopes) == 0 {
		return false, ""
	}
	b, ok := p.Scopes[0].Bindings[name]
	if !ok || b.Value.Kind != "class_definition" {
		return false, ""
	}
	for _, base := range b.Bases {
		t := l.modules.Expression(file, 0, base)
		if t.External {
			n := fullName(t)
			short := n[strings.LastIndex(n, ".")+1:]
			if strings.HasSuffix(short, "Exception") || strings.HasSuffix(short, "Error") {
				return true, l.superStatus(file, name)
			}
			continue
		}
		if t.File == "" {
			if strings.HasSuffix(base.Name, "Exception") || strings.HasSuffix(base.Name, "Error") {
				return true, ""
			}
			continue
		}
		if ok, s := l.exception(t.File, t.Syntax.Value.Name, depth+1); ok {
			if own := l.superStatus(file, name); own != "" {
				s = own
			}
			return true, s
		}
	}
	return false, ""
}

// superStatus is the literal status_code of `super().__init__(...)`.
func (l *pyLogin) superStatus(file, class string) string {
	s := l.files[file].Login
	if s == nil {
		return ""
	}
	for i := range s.Functions {
		fn := &s.Functions[i]
		if fn.Class != class || fn.Name != "__init__" {
			continue
		}
		for j := range fn.Body {
			x := fn.Body[j].X
			if x == nil || x.K != facts.LoginCall || x.O.K != facts.LoginMember || x.O.N != "__init__" {
				continue
			}
			for k := range x.A {
				if k < len(x.Keys) && x.Keys[k] == "status_code" || k == 0 && (len(x.Keys) == 0 || x.Keys[0] == "") {
					if x.A[k].K == facts.LoginNumber {
						return x.A[k].N
					}
					if m := pyStatus.FindStringSubmatch(x.A[k].N + "_"); m != nil {
						return m[1]
					}
				}
			}
		}
	}
	return ""
}

// pyDep is what a dependency does with a request without a login.
type pyDep struct {
	judged logincheck.Judged
	value  logincheck.Value
	// step names it: the callable as written where it is declared.
	defined *logincheck.Function
	// reasons are those of the dependencies it asks first.
	reasons []logincheck.Reason
	known   bool
	name    string
	detail  string
}

func undecided(cause logincheck.Cause, detail string) pyDep {
	return pyDep{judged: logincheck.Judged{Verdict: logincheck.Undecided, Cause: cause, Detail: detail}}
}

// dependency runs one Depends or Security.
func (l *pyLogin) dependency(ref dependencyRef, active map[string]bool) pyDep {
	s := l.security
	if ref.expr.Kind != "call" || s.marker(ref.file, ref.scope, ref.expr) != "depends" {
		d, ok := l.returned(ref.file, ref.scope, ref.expr, active)
		if !ok {
			d = undecided(logincheck.CauseFunction, "")
		}
		d.name = facts.CompactPython(ref.expr.Text)
		return d
	}
	target, ok := argumentOf(ref.expr, "dependency", 0)
	if !ok || target.Kind == "none" {
		if ref.typ == nil {
			d := undecided(logincheck.CauseFunction, "")
			d.name = facts.CompactPython(ref.expr.Text)
			return d
		}
		target = *ref.typ
	}
	d := l.callable(ref.file, ref.scope, target, active)
	d.name = facts.CompactPython(target.Text)
	return d
}

func (l *pyLogin) callable(file string, scope int, target facts.RouteExpr, active map[string]bool) pyDep {
	call := false
	if target.Kind == "call" && target.Object != nil {
		// Depends(RoleChecker("admin")): the object's __call__ runs.
		target, call = *target.Object, true
	}
	b := l.modules.Expression(file, scope, target)
	if !b.External && b.File == "" && b.Module == nil && scope == 0 {
		b = l.named(file, target)
	}
	if at := l.replaced(b); at != "" {
		return undecided(logincheck.CauseOverride, at)
	}
	switch {
	case b.External:
		module, _, _ := strings.Cut(fullName(b), ".")
		if n := fullName(b); module == "fastapi" && strings.Contains(n, "Form") || n == "fastapi.BackgroundTasks" {
			// A form is read from the request's body.
			return pyDep{known: true}
		}
		if call {
			if class, _, _ := l.security.securityClass(file, scope, target, map[string]bool{}, 0); class != "" {
				return undecided(logincheck.CausePresence, "")
			}
		}
		return undecided(logincheck.CauseLibrary, module)
	case b.File == "" || b.Module != nil:
		return undecided(logincheck.CauseFunction, "")
	case b.Syntax.Value.Kind == "function_definition":
		if call {
			return l.made(b, active)
		}
		return l.function(b.File, b.Syntax.ClassScope, b.Identity, active)
	case b.Syntax.Value.Kind == "class_definition":
		method := "__init__"
		if call {
			method = "__call__"
		}
		p := l.files[b.File].Python
		if p == nil || b.Syntax.ClassScope <= 0 || b.Syntax.ClassScope >= len(p.Scopes) {
			return undecided(logincheck.CauseFunction, "")
		}
		m, ok := p.Scopes[b.Syntax.ClassScope].Bindings[method]
		if !ok || m.Value.Kind != "function_definition" {
			if method == "__init__" && len(b.Syntax.Bases) == 0 {
				return pyDep{known: true}
			}
			return undecided(logincheck.CauseFunction, "")
		}
		return l.function(b.File, m.ClassScope, m.Identity, active)
	case b.Scope == 0 && b.Syntax.Value.Kind == "call":
		c := b.Syntax.Value
		if !b.Syntax.Stable || c.Object == nil {
			return undecided(logincheck.CauseFunction, "")
		}
		class, subclass, own := l.security.securityClass(b.File, 0, *c.Object, map[string]bool{}, 0)
		if class == "" {
			return l.callable(b.File, 0, c, active)
		}
		_, auto := l.security.schemeSettings(c, class, subclass, own)
		switch auto {
		case true:
			// It asks whether the credential is there. What uses it may
			// test its value.
			return pyDep{judged: logincheck.Judged{Verdict: logincheck.Undecided, Cause: logincheck.CausePresence}, value: logincheck.Value{K: logincheck.Present, S: pyScheme + schemeAnswer(class), Cred: true, Direct: true}, known: true}
		case false:
			return pyDep{judged: logincheck.Judged{Verdict: logincheck.Reading}, value: missing(true), known: true}
		}
		return undecided(logincheck.CauseArgument, "")
	}
	return undecided(logincheck.CauseFunction, "")
}

// pyScheme tags the credential of a security scheme that refuses a request
// without one.
const pyScheme = "scheme:"

func schemeAnswer(class string) string {
	if strings.HasPrefix(class, "OAuth2") {
		return "401"
	}
	// 403 before and 401 since a later release of FastAPI.
	return "401 or 403"
}

// made runs the function a dependency factory returns.
func (l *pyLogin) made(b python.Binding, active map[string]bool) pyDep {
	fn := l.ofScope(b.File, b.Syntax.ClassScope, b.Identity)
	p := l.files[b.File].Python
	if fn == nil || p == nil {
		return undecided(logincheck.CauseFunction, "")
	}
	// The one nested function that the factory returns by name.
	name := ""
	for i := range fn.Fn.Body {
		s := &fn.Fn.Body[i]
		if s.K == facts.LoginReturn && len(s.Xs) == 1 && s.Xs[0].K == facts.LoginName {
			name = s.Xs[0].N
		}
	}
	inner, ok := p.Scopes[b.Syntax.ClassScope].Bindings[name]
	if name == "" || !ok || inner.Value.Kind != "function_definition" || inner.Count > 1 {
		return undecided(logincheck.CauseFunction, "")
	}
	d := l.function(b.File, inner.ClassScope, inner.Identity, active)
	if d.defined != nil {
		d.defined.Name, d.defined.ID = fn.Name, fn.ID
	}
	return d
}

// function runs a dependency function with its own dependencies first.
func (l *pyLogin) function(file string, scope int, identity string, active map[string]bool) pyDep {
	key := identity + "\x00" + file
	if d, ok := l.deps[key]; ok {
		return d
	}
	if active[key] {
		return undecided(logincheck.CauseFunction, "")
	}
	active[key] = true
	defer delete(active, key)
	d := l.run(file, scope, identity, active)
	l.deps[key] = d
	return d
}

func (l *pyLogin) run(file string, scope int, identity string, active map[string]bool) pyDep {
	fn := l.ofScope(file, scope, identity)
	if fn == nil {
		return undecided(logincheck.CauseFunction, "")
	}
	args, first, reasons, scheme := l.arguments(fn, file, scope, active)
	if first != nil {
		// One of its own dependencies refuses first.
		return pyDep{judged: *first, defined: fn}
	}
	ends, ok := logincheck.Follow(l, fn, args, l.state, logincheck.Depth)
	j := askJudged(l, fn, args, l.state, ends, ok, logincheck.ReturnPasses)
	d := pyDep{judged: j, defined: fn, reasons: reasons, known: ok}
	if scheme != "" && ok && (tested(ends) || j.Asks.Heeds()) {
		// The scheme refuses a request without a credential, and the
		// function works with the one it gets.
		d.judged = logincheck.Judged{Verdict: logincheck.Refuses, Answers: []string{scheme}, Asks: j.Asks}
		d.judged.AnyValue = !slices.ContainsFunc(ends, func(e logincheck.End) bool {
			return e.Cred && e.Kind == logincheck.EndRefuse && logincheck.Refusal(e.Status)
		})
		if d.judged.Asks != nil {
			a := *j.Asks
			a.Refuses, a.Answers = true, nil
			d.judged.Asks = &a
		}
		return d
	}
	if scheme != "" {
		d.judged = logincheck.Judged{Verdict: logincheck.Undecided, Cause: logincheck.CausePresence}
	}
	set := false
	for _, e := range ends {
		if e.Kind != logincheck.EndReturn {
			continue
		}
		v := e.Value
		switch {
		case !set:
			d.value, set = v, true
		case d.value.K != v.K || d.value.S != v.S:
			d.value = logincheck.Value{Cred: d.value.Cred || v.Cred}
		}
	}
	d.value.Cred = d.value.Cred || j.Verdict == logincheck.Reading
	if !strings.HasPrefix(d.value.S, pyScheme) || d.value.K != logincheck.Present {
		return d
	}
	if scheme == "" {
		d.value = logincheck.Value{Cred: true}
	}
	return d
}

// tested reports a function that works with the credential it gets: the
// credential leads to a refusal, or goes to a call that may refuse it. A log
// line or a length says nothing about it.
func tested(ends []logincheck.End) bool {
	for _, e := range ends {
		if e.Tested || e.Cred && e.Kind == logincheck.EndRefuse && logincheck.Refusal(e.Status) {
			return true
		}
	}
	return false
}

// arguments are the values FastAPI gives the parameters of a function. A
// parameter whose dependency refuses ends it (refused). scheme is what a
// security scheme among them answers.
func (l *pyLogin) arguments(fn *logincheck.Function, file string, scope int, active map[string]bool) (args []logincheck.Value, refused *logincheck.Judged, reasons []logincheck.Reason, scheme string) {
	args = make([]logincheck.Value, len(fn.Fn.Params))
	p := l.files[file].Python
	at := map[string]int{}
	for i, prm := range fn.Fn.Params {
		at[prm.Name] = i
		t := prm.Type[strings.LastIndex(prm.Type, ".")+1:]
		if t == "Request" || t == "HTTPConnection" || t == "WebSocket" {
			args[i] = thing(logincheck.ThingRequest)
		}
	}
	if p == nil || scope <= 0 || scope >= len(p.Scopes) {
		return
	}
	for _, d := range p.Scopes[scope].Dependencies {
		i, ok := at[d.Name]
		if !ok {
			continue
		}
		ref, unknown := l.security.parameterDependency(file, scope, d, "parameter "+d.Name)
		if unknown != nil {
			reasons = append(reasons, logincheck.Reason{Cause: logincheck.CauseFunction, Name: facts.CompactPython(unknown.Expression), File: file, Line: d.Span.StartLine})
			continue
		}
		if ref == nil {
			if from, name := l.marked(file, scope, d); from == "Query" && logincheck.CredentialQuery(name) || from != "" && from != "Query" && logincheck.CredentialName(name) {
				args[i] = missing(true)
			}
			continue
		}
		dep := l.dependency(*ref, active)
		if answer, ok := strings.CutPrefix(dep.value.S, pyScheme); ok {
			scheme = answer
			args[i] = dep.value
			continue
		}
		switch dep.judged.Verdict {
		case logincheck.Refuses:
			if refused == nil {
				j := dep.judged
				refused = &j
			}
		case logincheck.Undecided:
			reasons = append(reasons, l.reasonsOf(dep, file, d.Span.StartLine)...)
		}
		args[i] = dep.value
	}
	return
}

// marked is the header, cookie or query parameter a parameter declares.
func (l *pyLogin) marked(file string, scope int, d facts.PythonDependencyParameter) (from, name string) {
	exprs := []facts.RouteExpr{}
	if d.Annotation != nil {
		_, items := l.security.flatten(file, scope, *d.Annotation, map[string]bool{})
		for _, m := range items {
			exprs = append(exprs, m.expr)
		}
	}
	if d.Default != nil {
		exprs = append(exprs, *d.Default)
	}
	for _, e := range exprs {
		if e.Kind != "call" || e.Object == nil {
			continue
		}
		b := l.modules.Expression(file, scope, *e.Object)
		n := fullName(b)
		if !b.External || !strings.HasPrefix(n, "fastapi") {
			continue
		}
		switch short := n[strings.LastIndex(n, ".")+1:]; short {
		case "Header", "Cookie", "Query":
			name = strings.ReplaceAll(d.Name, "_", "-")
			if a, ok := argumentOf(e, "alias", 99); ok && a.Kind == "literal" {
				name = a.Name
			}
			return short, name
		}
	}
	return "", ""
}

func (l *pyLogin) reasonsOf(d pyDep, file string, line int) []logincheck.Reason {
	if len(d.judged.Unread) > 0 && d.judged.Cause == logincheck.CauseFunction {
		return d.judged.Unread
	}
	r := logincheck.Reason{Cause: d.judged.Cause, Name: d.name, File: file, Line: line, Place: logincheck.PlaceDependency, Detail: d.judged.Detail, When: d.judged.When}
	if d.defined != nil {
		r.Function = d.defined.ID
	}
	if d.judged.Asks != nil {
		l.asked[r] = d.judged.Asks
	}
	return append(append([]logincheck.Reason(nil), d.reasons...), r)
}

// replaced is where the program replaces a dependency
// (app.dependency_overrides[get_user] = guest) outside of its tests.
func (l *pyLogin) replaced(b python.Binding) string {
	for _, o := range l.overrides {
		if l.test(o.file) {
			continue
		}
		at := logincheck.Where(o.file, o.Line)
		if o.X == nil || o.X.Dotted() == "" {
			if top(o.file) == top(b.File) {
				return at
			}
			continue
		}
		t := l.modules.Callable(o.file, o.Scope, o.X.Dotted())
		if t.File == "" && !t.External {
			if top(o.file) == top(b.File) {
				return at
			}
			continue
		}
		if t.External == b.External && t.File == b.File && t.Name == b.Name && t.Identity == b.Identity {
			return at
		}
	}
	return ""
}

// add puts a dependency on the way; it reports one that is not decided.
// before says that a middleware before it was not read: it may have stored
// the user that the dependency asks for.
func (l *pyLogin) add(way *logincheck.Way, d pyDep, file string, line int, place logincheck.Place, before bool) bool {
	s := logincheck.Step{Name: d.name, File: file, Line: line, Place: place}
	if d.defined != nil {
		s.Function, s.DefinedFile, s.DefinedLine = d.defined.ID, d.defined.File, d.defined.Fn.Line
	}
	switch d.judged.Verdict {
	case logincheck.Refuses:
		if before && d.judged.Stored {
			way.AddStep(s)
			return true
		}
		way.AddJudged(s, "LC-8", d.judged)
	case logincheck.Reading:
		way.AddRead(s)
	case logincheck.Undecided:
		if len(d.judged.Unread) > 0 && d.judged.Cause == logincheck.CauseFunction {
			way.AddStep(s)
			if d.judged.Refuses {
				way.AddReason(logincheck.CauseSomeCases, s, "")
			}
			for _, u := range d.judged.Unread {
				way.AddReason(u.Cause, logincheck.Step{Name: u.Name, Function: u.Function, File: u.File, Line: u.Line, Place: logincheck.PlaceDependency}, u.Detail)
			}
			return true
		}
		way.AddUndecided(s, d.judged)
		return true
	default:
		way.AddStep(s)
	}
	for _, r := range d.reasons {
		way.AddUndecided(logincheck.Step{Name: r.Name, Function: r.Function, File: r.File, Line: r.Line, Place: r.Place}, logincheck.Judged{Cause: r.Cause, Detail: r.Detail, When: r.When, Asks: l.asked[r]})
	}
	return len(d.reasons) > 0
}

// way decides the login check of one registration.
func (l *pyLogin) way(reg pyLoginRoute) logincheck.Result {
	file, span, scope, receiver, handler := reg.file, reg.span, reg.scope, reg.receiver, reg.handler
	way := &logincheck.Way{}
	l.state, l.served = map[string]logincheck.Value{}, reg.apps
	before := l.middleware(way, file)
	unread := before
	if len(l.state) > 0 {
		// The dependencies depend on what was stored.
		saved := l.deps
		l.deps = map[string]pyDep{}
		defer func() { l.deps = saved }()
	}
	lists := func(list dependencyList, place logincheck.Place) {
		for _, u := range list.unknown {
			cause := logincheck.CauseFunction
			if strings.Contains(u.Reason, "some mount chains") {
				cause = logincheck.CauseSomeWays
			}
			way.AddReason(cause, logincheck.Step{Name: facts.CompactPython(u.Expression), File: file, Line: span.StartLine, Place: place}, "")
			unread = true
		}
		for _, ref := range list.refs {
			d := l.dependency(ref, map[string]bool{})
			line := span.StartLine
			if ref.span != nil {
				line = ref.span.StartLine
			}
			unread = l.add(way, d, ref.file, line, place, before) || unread
		}
	}
	for _, list := range reg.chains {
		lists(list, logincheck.PlaceRouter)
	}
	l.subclassWay(way, file, scope, receiver)
	lists(reg.own, logincheck.PlaceRoute)
	if !reg.mounted {
		way.AddReason(logincheck.CauseMount, logincheck.Step{}, "")
	}
	fs, ok := l.security.functions[handler]
	fn := (*logincheck.Function)(nil)
	if ok {
		fn = l.ofScope(fs.file, fs.scope, handler)
	}
	if fn == nil {
		way.AddReason(logincheck.CauseHandler, logincheck.Step{}, "")
		return way.Result()
	}
	if fn.Fn.Class != "" {
		unread = l.classWay(way, fn, fs.scope, receiver) || unread
	}
	args := make([]logincheck.Value, len(fn.Fn.Params))
	values, _, _, _ := l.arguments(fn, fs.file, fs.scope, map[string]bool{handler: true})
	copy(args, values)
	if p := l.files[fs.file].Python; p != nil && fs.scope > 0 && fs.scope < len(p.Scopes) {
		for _, d := range p.Scopes[fs.scope].Dependencies {
			ref, unknown := l.security.parameterDependency(fs.file, fs.scope, d, "parameter "+d.Name)
			if unknown != nil {
				way.AddReason(logincheck.CauseFunction, logincheck.Step{Name: facts.CompactPython(unknown.Expression), File: fs.file, Line: d.Span.StartLine, Place: logincheck.PlaceDependency}, "")
				unread = true
			}
			if ref != nil {
				unread = l.add(way, l.dependency(*ref, map[string]bool{handler: true}), fs.file, d.Span.StartLine, logincheck.PlaceDependency, before) || unread
			}
		}
	}
	for _, name := range fn.Fn.Decorators {
		if s, may := l.wrappedBy(fn, name); may {
			// What a function of the repository makes of the handler runs in
			// its place.
			way.AddReason(logincheck.CauseFunction, s, "")
			unread = true
		}
	}
	ends, ok := logincheck.Follow(l, fn, args, l.state, logincheck.Depth)
	addHandler(way, l, fn, args, l.state, askJudged(l, fn, args, l.state, ends, ok, logincheck.Handler), unread)
	return way.Result()
}

// wrappedBy reports a decorator of the repository that may refuse a request before
// the handler runs, by its code: it raises, or calls more than the handler, a
// logger or a clock.
func (l *pyLogin) wrappedBy(fn *logincheck.Function, name string) (logincheck.Step, bool) {
	t := l.modules.Callable(fn.File, 0, name)
	if t.External || t.File == "" || t.Identity == "" {
		return logincheck.Step{}, false
	}
	s := logincheck.Step{Name: name, Function: t.Identity, File: fn.File, Line: fn.Fn.Line, Place: logincheck.PlaceDependency}
	fs, ok := l.security.functions[t.Identity]
	if !ok {
		return s, true
	}
	dec := l.ofScope(fs.file, fs.scope, t.Identity)
	if dec == nil {
		return s, true
	}
	params := map[string]bool{}
	return s, l.mayRefuse(dec, dec.Fn, params, 0)
}

// mayRefuse looks through a function and those written in it.
func (l *pyLogin) mayRefuse(in *logincheck.Function, fn *facts.LoginFunction, params map[string]bool, depth int) bool {
	if depth > 6 {
		return true
	}
	for _, p := range fn.Params {
		params[p.Name] = true
	}
	var expr func(x *facts.LoginExpr) bool
	expr = func(x *facts.LoginExpr) bool {
		if x == nil {
			return false
		}
		if x.K == facts.LoginAny {
			return true
		}
		if x.K == facts.LoginFunc {
			f := l.Literal(in, x.F)
			return f == nil || l.mayRefuse(in, f, params, depth+1)
		}
		if x.K == facts.LoginCall || x.K == facts.LoginNew {
			callee := x.O.Dotted()
			if !params[callee] && !logincheck.Logs(callee) && !pyQuietCall.MatchString(callee) {
				return true
			}
		}
		for i := range x.A {
			if expr(&x.A[i]) {
				return true
			}
		}
		return expr(x.O)
	}
	var walk func(list []facts.LoginStmt) bool
	walk = func(list []facts.LoginStmt) bool {
		for i := range list {
			s := &list[i]
			if s.K == facts.LoginThrow && s.X != nil || expr(s.X) || walk(s.A) || walk(s.B) || walk(s.C) {
				return true
			}
			for j := range s.Xs {
				if expr(&s.Xs[j]) {
					return true
				}
			}
		}
		return false
	}
	return fn.Cut || walk(fn.Body)
}

// pyQuietCall matches calls that refuse nothing.
var pyQuietCall = regexp.MustCompile(`^(?:functools\.)?(?:wraps|partial)$|^(?:time|datetime|inspect|asyncio\.iscoroutinefunction|len|str|repr|int|print|dict|list|round)(?:\.\w+)*$`)

// pyQuietMiddleware are the middleware classes that ask for no login.
var pyQuietMiddleware = map[string]bool{"CORSMiddleware": true, "GZipMiddleware": true, "TrustedHostMiddleware": true, "HTTPSRedirectMiddleware": true, "SessionMiddleware": true,
	"ProxyHeadersMiddleware": true, "CorrelationIdMiddleware": true, "SlowAPIMiddleware": true, "PrometheusMiddleware": true, "SentryAsgiMiddleware": true, "RawContextMiddleware": true}

// middleware adds what the applications of the route run before it: those
// each of its paths goes through, also the one that another is mounted into.
func (l *pyLogin) middleware(way *logincheck.Way, file string) bool {
	unread := false
	for _, g := range l.global {
		if g.X == nil {
			continue
		}
		runs, cause := l.runs(g, file)
		if cause != "" && !l.asksNothing(g) {
			// It may run for the route, or for some of its paths.
			s := logincheck.Step{Name: g.X.Dotted(), File: g.file, Line: g.Line, Place: logincheck.PlaceApp}
			way.AddReason(cause, s, "")
			unread = true
		}
		if runs {
			unread = l.registered(way, g, l.state, unread) || unread
		}
	}
	return unread
}

// asksNothing reports a middleware that asks for no login whenever it runs.
func (l *pyLogin) asksNothing(g *pyGlobal) bool {
	way := &logincheck.Way{}
	l.registered(way, g, map[string]logincheck.Value{}, false)
	way.ReadToEnd()
	return way.Result().State == logincheck.NoneSeen
}

// runs decides whether a registered middleware runs before the route; cause
// is why that is not known.
func (l *pyLogin) runs(g *pyGlobal, file string) (bool, logincheck.Cause) {
	if g.on == nil {
		key, conditional := l.application(g)
		g.on = &pyApplication{key, conditional}
	}
	key, conditional := g.on.key, g.on.conditional
	only := l.apps[top(file)]
	if key == "" {
		if top(g.file) != top(file) || l.test(g.file) && !l.test(file) {
			return false, ""
		}
		return false, logincheck.CauseApplication
	}
	n := 0
	for _, set := range l.served {
		if set[key] {
			n++
		}
	}
	switch {
	case len(l.served) == 0 && len(only) == 1 && only[0] == key:
		// The one application: a route that is served at all is served by it.
	case n == 0:
		return false, ""
	case n < len(l.served):
		return false, logincheck.CauseSomeWays
	}
	if conditional {
		return false, logincheck.CauseCondition
	}
	return true, ""
}

// application is the application a middleware is registered on: a name of
// the function or module, or what the one caller hands to the function that
// registers it. "" when that is not read.
func (l *pyLogin) application(g *pyGlobal) (key string, conditional bool) {
	if g.App > 0 {
		key := fmt.Sprintf("%s:%d", g.file, g.App-1)
		for _, list := range l.apps {
			if slices.Contains(list, key) {
				return key, false
			}
		}
		return "", false
	}
	if g.On == nil {
		return "", false
	}
	if o := l.object(g.file, g.Scope, *g.On); o.kind == "app" {
		return o.key, g.Conditional
	}
	p := l.files[g.file].Python
	if p == nil || g.On.Kind != "identifier" || g.Scope <= 0 || g.Scope >= len(p.Scopes) {
		return "", false
	}
	at := slices.Index(p.Scopes[g.Scope].Parameters, g.On.Name)
	if at < 0 || p.Scopes[g.Scope].Bindings[g.On.Name].Count > 1 {
		return "", false
	}
	conditional = g.Conditional
	for _, file := range facts.Paths(l.files) {
		data := l.files[file].Python
		if data == nil || l.test(file) {
			continue
		}
		for _, c := range data.HelperCalls {
			if c.Expression.Object == nil {
				continue
			}
			f := l.modules.Expression(file, c.Scope, *c.Expression.Object)
			if f.External || f.File != g.file || f.Syntax.Value.Kind != "function_definition" || f.Syntax.ClassScope != g.Scope {
				continue
			}
			a, ok := argument(c.Expression, g.On.Name, at)
			o := pythonObject{}
			if ok {
				o = l.object(file, c.Scope, a)
			}
			if o.kind != "app" || key != "" && key != o.key {
				return "", false
			}
			key, conditional = o.key, conditional || c.Conditional
		}
	}
	return key, conditional
}

// registered judges one middleware that runs before the route.
func (l *pyLogin) registered(way *logincheck.Way, g *pyGlobal, state map[string]logincheck.Value, before bool) bool {
	s := logincheck.Step{Name: g.X.Dotted(), File: g.file, Line: g.Line, Place: logincheck.PlaceApp}
	if s.Name == "" {
		way.AddReason(logincheck.CauseFunction, s, "")
		return true
	}
	b := l.modules.Callable(g.file, g.Scope, s.Name)
	if b.External {
		n := fullName(b)
		if pyQuietMiddleware[n[strings.LastIndex(n, ".")+1:]] {
			way.AddStep(s)
			return false
		}
		module, _, _ := strings.Cut(n, ".")
		way.AddReason(logincheck.CauseLibrary, s, module)
		return speaks(module)
	}
	var fn *logincheck.Function
	switch b.Syntax.Value.Kind {
	case "function_definition":
		fn = l.ofScope(b.File, b.Syntax.ClassScope, b.Identity)
	case "class_definition":
		if p := l.files[b.File].Python; p != nil && b.Syntax.ClassScope > 0 && b.Syntax.ClassScope < len(p.Scopes) {
			if m, ok := p.Scopes[b.Syntax.ClassScope].Bindings["dispatch"]; ok {
				fn = l.ofScope(b.File, m.ClassScope, b.Identity)
			}
		}
	}
	if fn == nil && b.Syntax.Value.Kind == "class_definition" {
		if j, call, ok := l.asgi(b.File, b.Syntax.Value.Name); ok {
			s.Function, s.DefinedFile, s.DefinedLine = b.Identity, call.File, call.Fn.Line
			return addJudged(way, s, []logincheck.Judged{j}, state, before)
		}
	}
	if fn == nil || len(fn.Fn.Params) != 2 {
		way.AddReason(logincheck.CauseFunction, s, "")
		return true
	}
	s.Function, s.DefinedFile, s.DefinedLine = fn.ID, fn.File, fn.Fn.Line
	args := []logincheck.Value{thing(logincheck.ThingRequest), {K: logincheck.Next}}
	ends, ok := logincheck.Follow(l, fn, args, state, logincheck.Depth)
	j := askJudged(l, fn, args, state, ends, ok, logincheck.ReturnEnds)
	return addJudged(way, s, []logincheck.Judged{j}, state, before)
}

// Things of a plain ASGI middleware class.
const (
	asgiSelf  = "asgi:self"
	asgiScope = "asgi:scope"
	asgiSend  = "asgi:send"
	asgiRaw   = "asgi:headers"
)

// asgi runs the __call__(scope, receive, send) of a plain ASGI middleware
// class with a request without a login. The next application is what the
// constructor stores of its first parameter. ok is false when the class has
// another form.
func (l *pyLogin) asgi(file, class string) (logincheck.Judged, *logincheck.Function, bool) {
	s := l.files[file].Login
	if s == nil {
		return logincheck.Judged{}, nil, false
	}
	var call *logincheck.Function
	next := ""
	for i := range s.Functions {
		fn := &s.Functions[i]
		if fn.Class != class {
			continue
		}
		switch fn.Name {
		case "__call__":
			if call != nil || len(fn.Params) != 3 {
				return logincheck.Judged{}, nil, false
			}
			call = &logincheck.Function{File: file, Fn: fn, Name: class}
		case "__init__":
			if len(fn.Params) == 0 {
				return logincheck.Judged{}, nil, false
			}
			for j := range fn.Body {
				x := fn.Body[j].X
				if x == nil || x.K != facts.LoginAssign || x.O.K != facts.LoginMember || x.O.O.Dotted() != fn.Recv || len(x.A) != 1 {
					continue
				}
				if x.A[0].K == facts.LoginName && x.A[0].N == fn.Params[0].Name {
					next = x.O.N
				}
			}
		}
	}
	if call == nil || next == "" {
		return logincheck.Judged{}, nil, false
	}
	self := logincheck.Value{K: logincheck.Thing, S: asgiSelf + "\x00" + file + "\x00" + class + "\x00" + next}
	call.Self = &self
	args := []logincheck.Value{thing(asgiScope), {}, thing(asgiSend)}
	ends, ok := logincheck.Follow(l, call, args, nil, logincheck.Depth)
	j := askJudged(l, call, args, nil, ends, ok, logincheck.ReturnEnds)
	for _, e := range ends {
		if j.Verdict == logincheck.Neutral && e.Kind != logincheck.EndPass && (e.Status == "" || e.Status == logincheck.StatusUnknown) {
			// It keeps the request, and what it answers is not read.
			j.Verdict, j.Cause = logincheck.Undecided, logincheck.CauseStatus
		}
	}
	return j, call, true
}

// asgiMember is a member of one of the things of an ASGI middleware.
func (l *pyLogin) asgiMember(v logincheck.Value, name string) (logincheck.Value, bool) {
	switch {
	case v.S == asgiScope:
		switch name {
		case "headers":
			return thing(asgiRaw), true
		case "type":
			return textValue("http"), true
		case "state":
			return thing(logincheck.ThingStore), true
		case "user", "auth", "session":
			return logincheck.Value{Cred: true}, true
		}
		return logincheck.Value{}, true
	case v.S == asgiRaw, v.S == asgiSend:
		return logincheck.Value{}, true
	case strings.HasPrefix(v.S, asgiSelf):
		parts := strings.Split(v.S, "\x00")
		if len(parts) != 4 {
			return logincheck.Value{}, true
		}
		if name == parts[3] {
			return logincheck.Value{K: logincheck.Next}, true
		}
		s := l.files[parts[1]].Login
		for i := range s.Functions {
			if fn := &s.Functions[i]; fn.Class == parts[2] && fn.Name == name {
				self := v
				return funcValue(&logincheck.Function{File: parts[1], Fn: fn, Name: parts[2] + "." + name, Self: &self}), true
			}
		}
		return logincheck.Value{}, true
	}
	return logincheck.Value{}, false
}

// asgiCall is a call on one of these things, or of a response that is sent
// through them: await response(scope, receive, send).
func (l *pyLogin) asgiCall(c *logincheck.Call) (logincheck.Effect, bool) {
	arg := func(i int) logincheck.Value {
		if i < len(c.Args) {
			return c.Args[i]
		}
		return logincheck.Value{}
	}
	switch {
	case c.Callee.S == asgiSend:
		m := arg(0)
		if m.K != logincheck.Fields {
			return logincheck.Effect{Send: logincheck.StatusUnknown}, true
		}
		if t := m.P["type"]; t.K == logincheck.Text && t.S == "http.response.body" {
			return logincheck.Effect{}, true
		}
		if s := m.P["status"]; s.K == logincheck.Number {
			return logincheck.Effect{Send: s.S}, true
		}
		return logincheck.Effect{Send: logincheck.StatusUnknown}, true
	case c.Callee.K == logincheck.Answer && arg(2).S == asgiSend:
		return logincheck.Effect{Send: orStatus(c.Callee.S)}, true
	case c.Recv != nil && (c.Recv.S == asgiRaw || c.Recv.S == asgiScope):
		if a := arg(0); c.Name == "get" && a.K == logincheck.Text {
			if c.Recv.S == asgiScope {
				v, _ := l.asgiMember(*c.Recv, a.S)
				return does(v)
			}
			return does(credentialGet(pyHeaders, a))
		}
		return does(logincheck.Value{})
	}
	for _, a := range c.Args {
		if a.K != logincheck.Thing || a.S != asgiRaw && a.S != asgiScope {
			continue
		}
		p := strings.TrimPrefix(c.Callee.S, pyExternal)
		switch {
		case p == "dict":
			return does(thing(asgiRaw))
		case p == "list" || p == "len" || p == "iter" || p == "tuple":
			return does(logincheck.Value{})
		case strings.HasPrefix(p, "starlette.") && (strings.HasSuffix(p, ".Request") || strings.HasSuffix(p, ".HTTPConnection")), p == "fastapi.Request":
			return does(thing(logincheck.ThingRequest))
		case strings.HasPrefix(p, "starlette.") && strings.HasSuffix(p, "Headers"):
			return does(thing(pyHeaders))
		}
		// Code that is not read gets the request.
		return logincheck.Effect{Value: logincheck.Value{Cred: true}, Unread: &logincheck.Reason{Cause: logincheck.CauseFunction, Name: c.Expr.O.Dotted(), File: c.In.File, Line: c.Line, Place: logincheck.PlaceApp}}, true
	}
	return logincheck.Effect{}, false
}

func orStatus(s string) string {
	if s == "" {
		return logincheck.StatusUnknown
	}
	return s
}

func top(file string) string {
	parts := strings.Split(path.Dir(file), "/")
	return parts[0]
}

// safe isolates one registration: a failure leaves its login check not
// known.
func (l *pyLogin) safe(reg pyLoginRoute) (out logincheck.Result, failed bool) {
	defer func() {
		if v := recover(); v != nil {
			out, failed = (&logincheck.Way{}).Result(), true
		}
	}()
	return l.way(reg), false
}
