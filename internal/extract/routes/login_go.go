package routes

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// Login checks of gin, chi and net/http routes (rows LC-2..LC-7 of
// docs/contract/claims/login-checks.md): every middleware on the way and
// the handler run with a request that carries no credentials.

// loginHost answers what Go, net/http, gin and chi mean for one route.
type loginHost struct {
	l *goLinker
	// types are the declared types of the values tagged "go:<index>".
	types []goLoginType
	// method is the route's HTTP method, "" when it answers several.
	method string
}

// loginSetting matches the settings that may let a visitor in: a user signed
// in without a password, a trusted proxy.
var loginSetting = regexp.MustCompile(`(?i)(user|login|auth|guest|anonym)`)

// EmptySetting implements logincheck.Settings: a setting of the package that
// gives it an empty default (LC-V8).
func (h *loginHost) EmptySetting(f *logincheck.Function, base string, path []string) string {
	if len(path) == 0 {
		return ""
	}
	files := h.l.ownFiles(f.File)
	alias, _, qualified := strings.Cut(base, ".")
	if imp := h.l.moduleImports(f.File)[alias]; imp.files != nil {
		files = imp.files
		if !qualified {
			// conf.Server.User: the variable belongs to the package.
			path = path[1:]
		}
	}
	name := strings.Join(path, ".")
	if name == "" || !loginSetting.MatchString(name) {
		return ""
	}
	for _, file := range files {
		if s := h.l.files[file].Login; s != nil {
			for _, key := range s.Empty {
				if strings.EqualFold(key, name) {
					return name
				}
			}
		}
	}
	return ""
}

// condition is the condition under which a line registers middleware, as
// written; "" when it is not kept.
func (h *loginHost) condition(file string, line int) string {
	s := h.l.files[file].Login
	if s == nil {
		return ""
	}
	text, from := "", 0
	for _, c := range s.Conditions {
		if c.From <= line && line <= c.To && c.From >= from {
			text, from = c.Text, c.From
		}
	}
	return text
}

// Recovers implements logincheck.Recovers.
func (h *loginHost) Recovers() {}

type goLoginType struct {
	files []string
	name  string
}

// goAsk tags a request of the program to another service, with the place that
// makes it. Under the same tag the store holds what is known of it.
const goAsk = "\x00ask:"

const (
	goThingGin    = logincheck.ThingRequest + ".gin"
	goThingHeader = "header"
	goThingWriter = logincheck.ThingWriter
	goThingQuery  = "query"
	goThingURL    = "url"
	goThingPkg    = "pkg:"
	goTyped       = "go:"
	goExternal    = "ext:"
)

func thing(s string) logincheck.Value { return logincheck.Value{K: logincheck.Thing, S: s} }

func missing(cred bool) logincheck.Value {
	return logincheck.Value{K: logincheck.Missing, Cred: cred, Direct: cred}
}

func failure(cred bool) logincheck.Value {
	return logincheck.Value{K: logincheck.Failure, Cred: cred}
}

func several(vs ...logincheck.Value) logincheck.Value {
	return logincheck.Value{K: logincheck.Several, T: vs}
}

func textValue(s string) logincheck.Value { return logincheck.Value{K: logincheck.Text, S: s} }

// typed is a value of the type t written in file: a field or a method of it
// can be read, whether it is nil is not known.
func (h *loginHost) typed(file string, t *facts.GoExpr) logincheck.Value {
	if t == nil {
		return logincheck.Value{}
	}
	if t.Kind == facts.GoPointer && t.Object != nil {
		t = t.Object
	}
	var files []string
	switch t.Kind {
	case facts.GoIdentifier:
		files = h.l.ownFiles(file)
	case facts.GoSelector:
		if t.Object == nil || t.Object.Kind != facts.GoIdentifier {
			return logincheck.Value{}
		}
		files = h.l.moduleImports(file)[t.Object.Name].files
	}
	if len(files) == 0 {
		return logincheck.Value{}
	}
	return h.typeValue(files, t.Name)
}

func (h *loginHost) typeValue(files []string, name string) logincheck.Value {
	for i, t := range h.types {
		if t.name == name && len(t.files) > 0 && t.files[0] == files[0] {
			return logincheck.Value{S: goTyped + strconv.Itoa(i)}
		}
	}
	h.types = append(h.types, goLoginType{files, name})
	return logincheck.Value{S: goTyped + strconv.Itoa(len(h.types)-1)}
}

// Type implements logincheck.Typer: the type a composite literal names.
func (h *loginHost) Type(f *logincheck.Function, name string) logincheck.Value {
	pkg, short, ok := strings.Cut(name, ".")
	if !ok {
		return h.typed(f.File, &facts.GoExpr{Kind: facts.GoIdentifier, Name: name})
	}
	return h.typed(f.File, &facts.GoExpr{Kind: facts.GoSelector, Name: short, Object: &facts.GoExpr{Kind: facts.GoIdentifier, Name: pkg}})
}

// Zero implements logincheck.Zeroer: a struct that is declared without a
// value.
func (h *loginHost) Zero(f *logincheck.Function, name string) (logincheck.Value, bool) {
	return h.zero(h.l.ownFiles(f.File), name)
}

func (h *loginHost) zero(files []string, name string) (logincheck.Value, bool) {
	for _, p := range files {
		if g := h.l.files[p].Go; g != nil {
			for i := range g.Structs {
				if g.Structs[i].Name == name {
					return logincheck.Value{K: logincheck.Fields, S: h.typeValue(files, name).S, P: map[string]logincheck.Value{}, Zero: true}, true
				}
			}
		}
	}
	return logincheck.Value{}, false
}

// ZeroMember implements logincheck.Zeroer. A field of a type outside the
// repository, a promoted one and a method are not known here.
func (h *loginHost) ZeroMember(v logincheck.Value, name string) (logincheck.Value, bool) {
	t, ok := h.typeOf(v)
	if !ok || h.function(t.files, t.name, name) != nil {
		return logincheck.Value{}, false
	}
	for _, p := range t.files {
		g := h.l.files[p].Go
		if g == nil {
			continue
		}
		for i := range g.Structs {
			if g.Structs[i].Name != t.name {
				continue
			}
			for j := range g.Structs[i].Fields {
				f := &g.Structs[i].Fields[j]
				if hasName(f.Names, name) < 0 {
					continue
				}
				switch f.Type.Kind {
				case facts.GoPointer, facts.GoSlice, facts.GoMap, facts.GoChan, facts.GoFuncType:
					return missing(false), true
				case facts.GoIdentifier:
					if goZeroTypes[f.Type.Name] {
						return missing(false), true
					}
					return h.zero(h.l.ownFiles(p), f.Type.Name)
				}
				return logincheck.Value{}, false
			}
		}
	}
	return logincheck.Value{}, false
}

// goZeroTypes are the types whose zero value is "", 0, false or nil.
var goZeroTypes = map[string]bool{"string": true, "bool": true, "error": true, "any": true, "int": true, "int32": true, "int64": true, "uint": true, "uint32": true, "uint64": true}

func (h *loginHost) typeOf(v logincheck.Value) (goLoginType, bool) {
	rest, ok := strings.CutPrefix(v.S, goTyped)
	if !ok || v.K != logincheck.Unknown && v.K != logincheck.Present && v.K != logincheck.Fields {
		return goLoginType{}, false
	}
	i, err := strconv.Atoi(rest)
	if err != nil || i >= len(h.types) {
		return goLoginType{}, false
	}
	return h.types[i], true
}

// function is the one kept function or method of the files.
func (h *loginHost) function(files []string, class, name string) *logincheck.Function {
	var out *logincheck.Function
	for _, p := range files {
		s := h.l.files[p].Login
		if s == nil {
			continue
		}
		for i := range s.Functions {
			fn := &s.Functions[i]
			if fn.Name != name || fn.Class != class {
				continue
			}
			if out != nil {
				return nil
			}
			q := name
			if class != "" {
				q = class + "." + name
			}
			out = &logincheck.Function{File: p, Fn: fn, Name: q}
			out.ID = h.l.callable([]string{p}, q, "function", "method")
		}
	}
	return out
}

func funcValue(f *logincheck.Function) logincheck.Value {
	return logincheck.Value{K: logincheck.Func, F: f}
}

// Literal implements logincheck.Host.
func (h *loginHost) Literal(f *logincheck.Function, i int) *facts.LoginFunction {
	s := h.l.files[f.File].Login
	if s == nil || i < 1 || i > len(s.Functions) {
		return nil
	}
	return &s.Functions[i-1]
}

// Name implements logincheck.Host: a name that is no local.
func (h *loginHost) Name(f *logincheck.Function, name string) logincheck.Value {
	switch name {
	case "\x00assert":
		return logincheck.Value{S: goExternal + "assert"}
	case "len", "string", "append", "panic", "new", "make", "error":
		return logincheck.Value{S: goExternal + name}
	}
	own := h.l.ownFiles(f.File)
	if fn := h.function(own, "", name); fn != nil {
		return funcValue(fn)
	}
	if v, ok := h.constant(own, name); ok {
		return v
	}
	if imp, ok := h.l.moduleImports(f.File)[name]; ok && imp.files != nil {
		return thing(goThingPkg + f.File + "\x00" + name)
	}
	if p := h.external(f.File, name); p != "" {
		return logincheck.Value{S: goExternal + p}
	}
	if goErrName.MatchString(name) {
		// var ErrUnauthenticated = errors.New(...)
		return failure(false)
	}
	return logincheck.Value{}
}

// goErrName matches Go's names of a package's error variables.
var goErrName = regexp.MustCompile(`^[eE]rr[A-Z]\w*$`)

func (h *loginHost) constant(files []string, name string) (logincheck.Value, bool) {
	for _, p := range files {
		if s := h.l.files[p].Login; s != nil {
			if x, ok := s.Consts[name]; ok {
				if x.K == facts.LoginString {
					return textValue(x.N), true
				}
				return logincheck.Value{K: logincheck.Number, S: x.N, Type: name}, true
			}
		}
	}
	return logincheck.Value{}, false
}

// external is the import path a name of the file stands for when the
// package is not of the repository.
func (h *loginHost) external(file, name string) string {
	for _, imp := range h.l.files[file].Imports {
		for alias := range imp.Bindings {
			if imp.ExplicitAlias && alias == name {
				return imp.Module
			}
		}
		if imp.ExplicitAlias {
			continue
		}
		parts := strings.Split(imp.Module, "/")
		last := parts[len(parts)-1]
		if goMajor(last) && len(parts) > 1 {
			last = parts[len(parts)-2]
		}
		if i := strings.LastIndex(last, ".v"); i > 0 {
			last = last[:i]
		}
		if last == name || strings.TrimPrefix(last, "go-") == name || strings.TrimSuffix(last, "-go") == name {
			return imp.Module
		}
	}
	return ""
}

var goStatusNames = map[string]string{"StatusOK": "200", "StatusCreated": "201", "StatusAccepted": "202", "StatusNoContent": "204",
	"StatusMovedPermanently": "301", "StatusFound": "302", "StatusSeeOther": "303", "StatusNotModified": "304", "StatusTemporaryRedirect": "307", "StatusPermanentRedirect": "308",
	"StatusBadRequest": "400", "StatusUnauthorized": "401", "StatusForbidden": "403", "StatusNotFound": "404", "StatusMethodNotAllowed": "405",
	"StatusNotAcceptable": "406", "StatusConflict": "409", "StatusGone": "410", "StatusPreconditionFailed": "412", "StatusRequestEntityTooLarge": "413", "StatusUnsupportedMediaType": "415",
	"StatusUnprocessableEntity": "422", "StatusLocked": "423", "StatusTooManyRequests": "429", "StatusInternalServerError": "500", "StatusNotImplemented": "501", "StatusBadGateway": "502", "StatusServiceUnavailable": "503", "StatusGatewayTimeout": "504"}

var goHTTPMethods = map[string]bool{"GET": true, "HEAD": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true, "CONNECT": true, "OPTIONS": true, "TRACE": true}

// Member implements logincheck.Host.
func (h *loginHost) Member(v logincheck.Value, name string) logincheck.Value {
	if strings.HasPrefix(v.S, goAsk) {
		if name == "Header" {
			return v
		}
		return logincheck.Value{}
	}
	switch v.S {
	case logincheck.ThingRequest:
		switch name {
		case "Header":
			return thing(goThingHeader)
		case "URL":
			return thing(goThingURL)
		case "Method":
			if h.method != "" {
				return textValue(h.method)
			}
		}
		return logincheck.Value{}
	case goThingGin:
		switch name {
		case "Request":
			return thing(logincheck.ThingRequest)
		case "Writer":
			return thing(goThingWriter)
		}
		return logincheck.Value{}
	case goThingHeader, goThingEcho, goThingWriter, goThingURL, goThingQuery, logincheck.ThingStore:
		return logincheck.Value{}
	}
	if rest, ok := strings.CutPrefix(v.S, goThingPkg); ok {
		file, alias, _ := strings.Cut(rest, "\x00")
		files := h.l.moduleImports(file)[alias].files
		if fn := h.function(files, "", name); fn != nil {
			return funcValue(fn)
		}
		if c, ok := h.constant(files, name); ok {
			return c
		}
		return logincheck.Value{}
	}
	if p, ok := strings.CutPrefix(v.S, goExternal); ok {
		if p == "net/http" {
			if s := goStatusNames[name]; s != "" {
				return logincheck.Value{K: logincheck.Number, S: s}
			}
			if m := strings.ToUpper(strings.TrimPrefix(name, "Method")); strings.HasPrefix(name, "Method") && goHTTPMethods[m] {
				return textValue(m)
			}
		}
		if s := goEchoErrors[name]; s != "" && strings.HasPrefix(p, "github.com/labstack/echo/") {
			return logincheck.Value{K: logincheck.Failure, S: s}
		}
		if strings.HasPrefix(name, "Err") && !strings.HasPrefix(name, "Error") {
			// A package's error variable.
			return failure(false)
		}
		return logincheck.Value{S: v.S + "." + name}
	}
	if t, ok := h.typeOf(v); ok {
		if fn := h.function(t.files, t.name, name); fn != nil {
			self := logincheck.Value{K: logincheck.Present, S: v.S}
			fn.Self = &self
			return funcValue(fn)
		}
		for _, p := range t.files {
			g := h.l.files[p].Go
			if g == nil {
				continue
			}
			for i := range g.Structs {
				if g.Structs[i].Name != t.name {
					continue
				}
				for j := range g.Structs[i].Fields {
					f := &g.Structs[i].Fields[j]
					if hasName(f.Names, name) >= 0 {
						return h.typed(p, &f.Type)
					}
				}
			}
		}
	}
	return logincheck.Value{Cred: v.Cred}
}

// goWriteStatus reads the status argument of a call.
func goWriteStatus(args []logincheck.Value, i int) string {
	if i < len(args) && args[i].K == logincheck.Number {
		return args[i].S
	}
	return logincheck.StatusUnknown
}

func goRedirect(args []logincheck.Value, i int) string {
	if i < len(args) && args[i].K == logincheck.Text {
		if strings.HasPrefix(args[i].S, "/api/") {
			// A redirect to an API route refuses nothing.
			return "302"
		}
		return logincheck.Redirect(args[i].S)
	}
	return logincheck.StatusUnknown
}

// goSends is the answer of a redirect whose address is argument i.
func goSends(c *logincheck.Call, i int) string {
	if i < len(c.Expr.A) && goSameOverHTTPS(&c.Expr.A[i]) {
		// The same address again, over HTTPS: no page to log in.
		return "302"
	}
	return goRedirect(c.Args, i)
}

// goSameOverHTTPS reports the address of the request itself with https:
// fmt.Sprintf("https://%s%s", host, r.RequestURI). Another host may be that of
// a login page, so the host has to be named so.
func goSameOverHTTPS(e *facts.LoginExpr) bool {
	if e.K != facts.LoginCall || e.O.Dotted() != "fmt.Sprintf" || len(e.A) != 3 ||
		e.A[0].K != facts.LoginString || e.A[0].N != "https://%s%s" {
		return false
	}
	last := func(e *facts.LoginExpr) string {
		d := e.Dotted()
		return d[strings.LastIndex(d, ".")+1:]
	}
	return strings.EqualFold(last(&e.A[1]), "host") && last(&e.A[2]) == "RequestURI"
}

// goStored is a value an earlier step stored under a name (c.Get("user"),
// ctx.Value(userKey)): missing when no step stored one and the name is that
// of a user.
func goStored(c *logincheck.Call) (logincheck.Value, bool) {
	name := ""
	if len(c.Args) > 0 && c.Args[0].K == logincheck.Text {
		name = c.Args[0].S
	} else if len(c.Args) > 0 && c.Args[0].K == logincheck.Number && c.Args[0].Type != "" {
		// A numbered key (iota) is known by its constant's name.
		name = c.Args[0].Type
	} else if len(c.Expr.A) > 0 {
		name = c.Expr.A[0].Dotted()
		if name == "" && c.Expr.A[0].K == facts.LoginText {
			name = "?"
		}
	}
	if v, ok := c.State[name]; ok {
		return v, true
	}
	if logincheck.UserName(name) || goLoginKey.MatchString(name) {
		return logincheck.Value{K: logincheck.Missing, Cred: true}, true
	}
	return logincheck.Value{}, false
}

// goLoginKey matches a context key that stands for a login
// (IsAuthenticatedContextKey, WebSessionContextKey).
var goLoginKey = regexp.MustCompile(`^([iI]s|[hH]as)?([aA]uthenticated|[lL]oggedIn|[aA]dminUser|[wW]ebSession|[sS]ession|[uU]ser(ID|Id|Name)?)(Context|Ctx)Key$`)

func does(v logincheck.Value) (logincheck.Effect, bool) { return logincheck.Effect{Value: v}, true }

// Call implements logincheck.Host.
func (h *loginHost) Call(c *logincheck.Call) (logincheck.Effect, bool) {
	arg := func(i int) logincheck.Value {
		if i < len(c.Args) {
			return c.Args[i]
		}
		return logincheck.Value{}
	}
	if a := arg(0); c.Name == "Do" && len(c.Args) == 1 && strings.HasPrefix(a.S, goAsk) {
		return h.do(c, a.S)
	}
	if c.Recv != nil {
		if strings.HasPrefix(c.Recv.S, goAsk) {
			return h.toAsk(c)
		}
		if c.Recv.K == logincheck.Next && c.Name == "ServeHTTP" {
			return logincheck.Effect{Pass: true}, true
		}
		if c.Recv.K == logincheck.Func && c.Name == "ServeHTTP" {
			return logincheck.Effect{Follow: c.Recv.F, Args: c.Args}, true
		}
		if c.Recv.K == logincheck.Thing {
			switch c.Recv.S {
			case logincheck.ThingRequest:
				return h.requestCall(c)
			case goThingGin:
				return h.ginCall(c)
			case goThingEcho:
				return h.echoCall(c)
			case goThingHeader:
				if c.Name == "Get" || c.Name == "Values" {
					if a := arg(0); a.K == logincheck.Text && logincheck.CredentialName(a.S) {
						return does(missing(true))
					}
					return does(logincheck.Value{Held: arg(0).K != logincheck.Text})
				}
				return does(logincheck.Value{})
			case goThingURL:
				if c.Name == "Query" {
					return does(thing(goThingQuery))
				}
				return does(logincheck.Value{})
			case goThingQuery:
				if a := arg(0); a.K == logincheck.Text {
					return does(logincheck.Query(a.S))
				}
				return does(logincheck.Value{})
			case goThingWriter:
				switch c.Name {
				case "WriteHeader":
					return logincheck.Effect{Send: goWriteStatus(c.Args, 0)}, true
				case "Write", "WriteString":
					return logincheck.Effect{Send: "200"}, true
				}
				return does(logincheck.Value{})
			case logincheck.ThingStore:
				if c.Name == "Value" {
					v, _ := goStored(c)
					return does(v)
				}
				return does(thing(logincheck.ThingStore))
			}
		}
		if c.Recv.K == logincheck.Failure && c.Name == "Error" {
			return does(logincheck.Value{K: logincheck.Present})
		}
	}
	if p, ok := strings.CutPrefix(c.Callee.S, goExternal); ok && c.Callee.K != logincheck.Thing {
		return h.library(c, p)
	}
	if c.Callee.K == logincheck.Unknown && c.Recv == nil && len(c.Args) == 1 && c.Expr.O != nil && c.Expr.O.K == facts.LoginAny {
		// A conversion such as []byte(x).
		return does(c.Args[0])
	}
	return logincheck.Effect{}, false
}

func (h *loginHost) requestCall(c *logincheck.Call) (logincheck.Effect, bool) {
	name := ""
	if len(c.Args) > 0 && c.Args[0].K == logincheck.Text {
		name = c.Args[0].S
	}
	switch c.Name {
	case "Cookie":
		return does(several(missing(true), failure(true)))
	case "Cookies", "CookiesNamed":
		return does(logincheck.Value{K: logincheck.Several, Cred: true})
	case "BasicAuth":
		return does(several(missing(true), missing(true), missing(true)))
	case "FormValue", "PathValue", "PostFormValue":
		if c.Name == "FormValue" {
			return does(logincheck.Query(name))
		}
	case "Context":
		return does(thing(logincheck.ThingStore))
	case "WithContext", "Clone":
		return does(thing(logincheck.ThingRequest))
	}
	return does(logincheck.Value{})
}

func (h *loginHost) ginCall(c *logincheck.Call) (logincheck.Effect, bool) {
	name := ""
	if len(c.Args) > 0 && c.Args[0].K == logincheck.Text {
		name = c.Args[0].S
	}
	cred := logincheck.CredentialName(name)
	switch c.Name {
	case "Next":
		return logincheck.Effect{Pass: true}, true
	case "Abort":
		return logincheck.Effect{Stop: true}, true
	case "AbortWithStatus", "AbortWithStatusJSON", "AbortWithStatusPureJSON", "AbortWithError":
		return logincheck.Effect{Refuse: goWriteStatus(c.Args, 0)}, true
	case "JSON", "IndentedJSON", "PureJSON", "SecureJSON", "AsciiJSON", "JSONP", "XML", "YAML", "TOML", "ProtoBuf", "String", "HTML", "Data", "DataFromReader", "Render", "Status":
		return logincheck.Effect{Send: goWriteStatus(c.Args, 0)}, true
	case "Negotiate":
		return logincheck.Effect{Send: goWriteStatus(c.Args, 0)}, true
	case "Error":
		// A middleware that looks at c.Errors may answer with it.
		return logincheck.Effect{Set: map[string]logincheck.Value{goErrorsHeld: {K: logincheck.Present}}}, true
	case "Redirect":
		return logincheck.Effect{Send: goSends(c, 1)}, true
	case "GetHeader":
		if cred {
			return does(missing(true))
		}
		return does(logincheck.Value{Held: len(c.Args) > 0 && c.Args[0].K != logincheck.Text})
	case "Query", "DefaultQuery":
		return does(logincheck.Query(name))
	case "GetQuery":
		if v := logincheck.Query(name); v.K == logincheck.Missing {
			return does(several(v, v))
		}
	case "Cookie":
		return does(several(missing(true), failure(true)))
	case "Set":
		if name == "" && len(c.Expr.A) > 0 {
			name = c.Expr.A[0].Dotted()
		}
		v := logincheck.Value{}
		if len(c.Args) > 1 {
			v = c.Args[1]
		}
		v.Cred = v.Cred || logincheck.UserName(name)
		return logincheck.Effect{Set: map[string]logincheck.Value{name: v}}, true
	case "Get":
		if v, ok := goStored(c); ok {
			has := logincheck.Value{K: v.K, Cred: v.Cred}
			if v.K != logincheck.Missing && v.K != logincheck.Unknown {
				has.K = logincheck.Present
			}
			return does(several(v, has))
		}
	case "MustGet":
		if v, ok := goStored(c); ok {
			if v.K == logincheck.Missing {
				if _, set := c.State[name]; !set {
					return logincheck.Effect{Raise: true, Value: failure(true)}, true
				}
			}
			return does(v)
		}
	case "GetString", "GetInt", "GetInt64", "GetUint", "GetBool", "Value":
		if v, ok := goStored(c); ok {
			return does(v)
		}
	}
	return does(logincheck.Value{})
}

// goErrorsHeld marks in the request's store that gin's c.Error was called.
const goErrorsHeld = "\x00gin.Errors"

// ginEnds gives a way that ends with an error held by gin and without an
// answer an unknown status: another middleware answers it.
func ginEnds(ends []logincheck.End) []logincheck.End {
	for i := range ends {
		e := &ends[i]
		if _, held := e.State[goErrorsHeld]; held && e.Without && e.Kind == logincheck.EndReturn && e.Status == "" {
			e.Status = logincheck.StatusUnknown
		}
	}
	return ends
}

// render is a call of go-chi/render, which answers with the status that
// render.Status stored for the request, else with 200. What render.Render
// answers stands in the method of the value it is given.
func (h *loginHost) render(c *logincheck.Call, name string) (logincheck.Effect, bool) {
	status := "200"
	if v, ok := c.State[goRenderStatus]; ok {
		status = goWriteStatus([]logincheck.Value{v}, 0)
	}
	switch name {
	case "Status":
		v := logincheck.Value{}
		if len(c.Args) > 1 {
			v = c.Args[1]
		}
		return logincheck.Effect{Set: map[string]logincheck.Value{goRenderStatus: v}}, true
	case "NoContent":
		return logincheck.Effect{Send: "204"}, true
	case "JSON", "PlainText", "HTML", "Data", "XML":
		return logincheck.Effect{Send: status}, true
	case "Render", "RenderList", "Respond", "DefaultResponder":
		return logincheck.Effect{Send: logincheck.StatusUnknown}, true
	}
	return does(logincheck.Value{})
}

const goRenderStatus = "\x00render.Status"

// library is a call of a package outside the repository.
func (h *loginHost) library(c *logincheck.Call, p string) (logincheck.Effect, bool) {
	arg := func(i int) logincheck.Value {
		if i < len(c.Args) {
			return c.Args[i]
		}
		return logincheck.Value{}
	}
	a := arg(0)
	switch p {
	case "assert":
		// v, ok := x.(T) and x.(T): a missing value has no type.
		if a.K == logincheck.Missing {
			return does(several(a, a))
		}
		return does(several(a, logincheck.Value{Cred: a.Cred}))
	case "string":
		return does(a)
	case "len":
		switch a.K {
		case logincheck.Missing:
			return does(a)
		case logincheck.Several:
			return does(logincheck.Value{K: logincheck.Number, S: strconv.Itoa(len(a.T)), Cred: a.Cred})
		}
		return does(logincheck.Value{Cred: a.Cred})
	case "panic":
		return logincheck.Effect{Raise: true, Value: failure(a.Cred)}, true
	case "errors.New", "fmt.Errorf", "github.com/pkg/errors.New", "github.com/pkg/errors.Errorf":
		return does(failure(false))
	case "github.com/labstack/echo/v4.NewHTTPError":
		return does(logincheck.Value{K: logincheck.Failure, S: goWriteStatus(c.Args, 0)})
	case "net/http.Error":
		return logincheck.Effect{Send: goWriteStatus(c.Args, 2)}, true
	case "net/http.NotFound":
		return logincheck.Effect{Send: "404"}, true
	case "net/http.Redirect":
		return logincheck.Effect{Send: goSends(c, 2)}, true
	case "net/http.HandlerFunc", "net/http.Handler":
		return does(a)
	case "context.WithValue":
		name := ""
		if arg(1).K == logincheck.Text {
			name = arg(1).S
		} else if arg(1).K == logincheck.Number && arg(1).Type != "" {
			name = arg(1).Type
		} else if len(c.Expr.A) > 1 {
			name = c.Expr.A[1].Dotted()
		}
		if a.K == logincheck.Thing && a.S == logincheck.ThingStore && name != "" {
			v := arg(2)
			v.Cred = v.Cred || logincheck.UserName(name)
			return logincheck.Effect{Value: a, Set: map[string]logincheck.Value{name: v}}, true
		}
		return does(a)
	case "context.WithTimeout", "context.WithCancel", "context.WithDeadline":
		return does(several(a, logincheck.Value{K: logincheck.Present}))
	}
	if strings.HasPrefix(p, "strings.") && a.K == logincheck.Missing {
		switch strings.TrimPrefix(p, "strings.") {
		case "TrimSpace", "ToLower", "ToUpper", "Trim", "TrimLeft", "TrimRight", "TrimPrefix", "TrimSuffix", "Replace", "ReplaceAll", "Clone":
			return does(a)
		case "HasPrefix", "HasSuffix", "Contains", "EqualFold":
			if b := arg(1); b.K == logincheck.Text && b.S != "" {
				return does(a)
			}
		case "Split", "SplitN":
			return does(logincheck.Value{K: logincheck.Several, T: []logincheck.Value{a}, Cred: a.Cred})
		case "Fields":
			return does(logincheck.Value{K: logincheck.Several, Cred: a.Cred})
		case "Cut", "CutPrefix", "CutSuffix":
			return does(several(a, a, a))
		}
	}
	switch p {
	case "net/http.Post", "net/http.PostForm":
		return logincheck.Effect{Value: several(logincheck.Value{}, logincheck.Value{}), Write: writtenAt(c)}, true
	case "net/http.NewRequest", "net/http.NewRequestWithContext":
		at := 1
		if strings.HasSuffix(p, "Context") {
			at = 2
		}
		if at < len(c.Expr.A) {
			return h.newAsk(c, at)
		}
	}
	pkg, name := p, ""
	if i := strings.LastIndex(p, "."); i > strings.LastIndex(p, "/") {
		pkg, name = p[:i], p[i+1:]
	}
	if goJWT(pkg) && strings.HasPrefix(name, "Parse") && a.K == logincheck.Missing {
		// An empty text is no token.
		return does(several(logincheck.Value{Cred: true}, failure(true)))
	}
	if goJWTAuth(pkg) && name == "FromContext" {
		if _, ok := c.State[goVerifierRan]; ok {
			return does(several(missing(true), missing(true), failure(true)))
		}
		// Without a verifier before it there is no token and no error.
		return does(several(missing(true), missing(true), logincheck.Value{Cred: true}))
	}
	if pkg == "github.com/deluan/rest" && (name == "RespondWithError" || name == "RespondWithJSON") {
		return logincheck.Effect{Send: goWriteStatus(c.Args, 1)}, true
	}
	if pkg == "github.com/go-chi/render" {
		return h.render(c, name)
	}
	if goQuiet(pkg) {
		cred := false
		for _, v := range c.Args {
			cred = cred || v.Cred
		}
		return does(logincheck.Value{Cred: cred})
	}
	for _, v := range c.Args {
		if logincheck.Carries(v) {
			return logincheck.Effect{Unread: &logincheck.Reason{Cause: logincheck.CauseLibrary, Name: c.Expr.O.Dotted(), File: c.In.File, Line: c.Line, Place: logincheck.PlaceHandler, Detail: pkg}}, true
		}
	}
	return logincheck.Effect{}, false
}

// goVerifierRan marks in the request's store that jwtauth's Verifier ran.
const goVerifierRan = "\x00jwtauth"

func goJWT(pkg string) bool {
	return strings.HasPrefix(pkg, "github.com/golang-jwt/jwt") || strings.HasPrefix(pkg, "github.com/dgrijalva/jwt-go")
}

// goStandard are the first path elements of Go's standard library. A module
// path without a dot, such as acme/auth, is none of them.
var goStandard = setOfNames(`archive arena bufio builtin bytes cmp compress container context crypto database debug embed encoding errors expvar flag fmt go hash
	html image index io iter log maps math mime net os path plugin reflect regexp runtime slices sort strconv strings structs sync syscall testing text time
	unicode unique unsafe weak C`)

// goQuiet are packages that answer nothing for want of a login: the
// standard library, and the packages of the list.
func goQuiet(pkg string) bool {
	if first, _, _ := strings.Cut(pkg, "/"); goStandard[first] {
		return true
	}
	for _, p := range []string{"github.com/go-chi/render", "github.com/labstack/echo", "github.com/go-chi/chi", "github.com/gorilla/websocket", "github.com/coder/websocket", "github.com/rs/zerolog", "github.com/sirupsen/logrus", "github.com/gin-gonic/gin/binding", "github.com/gin-gonic/gin", "github.com/gin-contrib/location", "github.com/gotify/location"} {
		if pkg == p || strings.HasPrefix(pkg, p+"/") {
			return true
		}
	}
	return false
}

// goQuietMiddleware are the middleware packages whose middleware asks for
// no login (LC-18); names are the exceptions.
var goQuietMiddleware = map[string]string{
	"github.com/gin-contrib/cors": "", "github.com/gin-contrib/gzip": "", "github.com/gin-contrib/requestid": "", "github.com/gin-contrib/logger": "", "github.com/gin-contrib/static": "", "github.com/gin-contrib/pprof": "",
	"github.com/gin-contrib/location": "", "github.com/gotify/location": "",
	"github.com/go-chi/cors": "", "github.com/rs/cors": "", "github.com/go-chi/httprate": "", "github.com/go-chi/httplog": "",
	goEchoMiddleware:           "BasicAuth BasicAuthWithConfig JWT JWTWithConfig KeyAuth KeyAuthWithConfig Proxy ProxyWithConfig ProxyConfig StaticWithConfig Static",
	"github.com/gin-gonic/gin": "BasicAuth BasicAuthForRealm WrapH WrapF", "github.com/go-chi/chi/v5/middleware": "BasicAuth Maybe New",
}

// goLoginStep is one middleware or handler to judge.
type goLoginStep struct {
	step logincheck.Step
	at   goAt
	expr *facts.GoExpr
}

// value reads a middleware or handler expression at its registration.
func (h *loginHost) value(at goAt, e *facts.GoExpr, span contract.Span) []logincheck.Value {
	l := h.l
	unknown := []logincheck.Value{{}}
	if e == nil || at.rec == nil {
		return unknown
	}
	switch e.Kind {
	case facts.GoString:
		return []logincheck.Value{textValue(e.Value)}
	case facts.GoNumber:
		return []logincheck.Value{{K: logincheck.Number, S: e.Value}}
	case facts.GoBoolean:
		if e.Name == "true" || e.Value == "true" {
			return []logincheck.Value{{K: logincheck.Present}}
		}
		return []logincheck.Value{missing(false)}
	case facts.GoNil:
		return []logincheck.Value{missing(false)}
	case facts.GoUnary:
		return h.value(at, e.Object, span)
	case facts.GoFuncLit:
		if ref := l.literalIn(at.rec.file, span); ref != nil {
			if fn := h.at(ref.file, ref.fn.Line, ref.fn.Column); fn != nil {
				return []logincheck.Value{funcValue(fn)}
			}
		}
	case facts.GoIdentifier:
		n := l.lookup(at, e.Name)
		switch n.kind {
		case "func", "":
			f := &logincheck.Function{File: at.rec.file}
			return []logincheck.Value{h.Name(f, e.Name)}
		case "import":
			if n.imp.files != nil {
				return []logincheck.Value{thing(goThingPkg + at.rec.file + "\x00" + e.Name)}
			}
			return []logincheck.Value{{S: goExternal + n.imp.path}}
		case "local":
			bd := n.rec.fn.Bindings[n.decl]
			if len(l.writes(n, e.Name)) == 1 && len(bd.Values) == len(bd.Names) {
				vs := h.value(goAt{n.rec, bd.Block, goStart(bd.Span)}, &bd.Values[hasName(bd.Names, e.Name)], bd.Span)
				if len(vs) != 1 || vs[0].K != logincheck.Unknown || vs[0].S != "" {
					return vs
				}
			}
		}
		if t, file := l.typeOf(at, e); t != nil {
			return []logincheck.Value{h.typed(file, t)}
		}
	case facts.GoSelector:
		var out []logincheck.Value
		for _, o := range h.value(at, e.Object, span) {
			out = append(out, h.member(o, e.Name))
		}
		return out
	case facts.GoCall:
		var args []logincheck.Value
		for i := range e.Args {
			vs := h.value(at, &e.Args[i], span)
			if len(vs) == 1 {
				args = append(args, vs[0])
			} else {
				args = append(args, logincheck.Value{})
			}
		}
		var out []logincheck.Value
		for _, f := range h.value(at, e.Callee, span) {
			switch {
			case f.K == logincheck.Func:
				ends, ok := logincheck.Follow(h, f.F, args, nil, logincheck.Depth)
				if !ok {
					return unknown
				}
				for _, end := range ends {
					if end.Kind != logincheck.EndReturn {
						continue
					}
					v := end.Value
					if v.K == logincheck.Several && len(v.T) > 0 {
						v = v.T[0]
					}
					if v.K == logincheck.Func && v.F.Name == "" {
						v.F.Name, v.F.ID = f.F.Name, f.F.ID
					}
					out = append(out, v)
				}
			case strings.HasPrefix(f.S, goExternal):
				p := strings.TrimPrefix(f.S, goExternal)
				if p == "net/http.HandlerFunc" && len(args) == 1 {
					out = append(out, args[0])
				} else {
					out = append(out, logincheck.Value{S: f.S + "()"})
				}
			default:
				return unknown
			}
		}
		if len(out) > 0 {
			return out
		}
	}
	return unknown
}

func (h *loginHost) member(v logincheck.Value, name string) logincheck.Value {
	if v.S == "" || v.K == logincheck.Func {
		return logincheck.Value{}
	}
	return h.Member(v, name)
}

// at is the kept function that starts at a line and column.
func (h *loginHost) at(file string, line, col int) *logincheck.Function {
	s := h.l.files[file].Login
	if s == nil {
		return nil
	}
	for i := range s.Functions {
		if fn := &s.Functions[i]; fn.Line == line && fn.Name == "" && fn.Col == col {
			return &logincheck.Function{File: file, Fn: fn}
		}
	}
	return nil
}

// goParams are the values of a function that takes a request: the request,
// the writer, gin's context. ok is false for another signature.
func goParams(fn *facts.LoginFunction) ([]logincheck.Value, bool) {
	var out []logincheck.Value
	found := false
	for _, p := range fn.Params {
		switch p.Type {
		case "*gin.Context":
			out, found = append(out, thing(goThingGin)), true
		case "echo.Context":
			out, found = append(out, thing(goThingEcho)), true
		case "*http.Request":
			out, found = append(out, thing(logincheck.ThingRequest)), true
		case "http.ResponseWriter":
			out, found = append(out, thing(goThingWriter)), true
		case "http.Handler", "http.HandlerFunc", "echo.HandlerFunc":
			out = append(out, logincheck.Value{K: logincheck.Next})
		default:
			out = append(out, logincheck.Value{})
		}
	}
	return out, found
}

// loginWay decides the login check of one route.
func (l *goLinker) loginWay(g *goGraph, reg *goRegistration, paths int, unmounted bool) logincheck.Result {
	h := &loginHost{l: l}
	if goHTTPMethods[reg.method] {
		h.method = reg.method
	}
	way := &logincheck.Way{}
	state := map[string]logincheck.Value{}
	at := goAt{reg.record, reg.call.Block, goStart(reg.call.Span)}
	place := func(m goMW, p logincheck.Place) logincheck.Step {
		return logincheck.Step{Name: goMiddlewareLabel(m), File: m.file, Line: m.span.StartLine, Place: p}
	}
	rm := l.groupMW.byRoute[reg.identity]
	unread := false
	for _, m := range rm.group {
		s := goLoginStep{step: place(m, logincheck.PlaceRouter), at: m.at, expr: m.expr}
		unread = h.middleware(way, s, m, state, unread) || unread
	}
	for _, m := range rm.route {
		s := goLoginStep{step: place(m, logincheck.PlaceRoute), at: m.at, expr: m.expr}
		unread = h.middleware(way, s, m, state, unread) || unread
	}
	for _, u := range rm.unknown {
		s := logincheck.Step{Name: u.expression, File: u.file, Line: u.span.StartLine, Place: logincheck.PlaceRouter}
		if len(s.Name) > 80 {
			s.Name = s.Name[:strings.IndexAny(s.Name, "({ ")+1] + "...)"
		}
		cause := logincheck.CauseUnread
		switch {
		case u.reason == goNotMounted:
			cause, s = logincheck.CauseMount, logincheck.Step{}
		case strings.HasPrefix(u.reason, "conditional registration"):
			cause = logincheck.CauseCondition
		case strings.HasPrefix(u.reason, "order"):
			cause = logincheck.CauseOrder
		case strings.HasPrefix(u.reason, "applied on some"):
			cause = logincheck.CauseSomeWays
		case strings.Contains(u.reason, "served through a wrapper"), strings.Contains(u.reason, "mounted through a wrapper"):
			cause = logincheck.CauseFunction
		}
		if cause != logincheck.CauseMount && cause != logincheck.CauseFunction && cause != logincheck.CauseUnread && u.span.StartLine > 0 && h.quiet(u) {
			continue
		}
		detail := ""
		if cause == logincheck.CauseCondition && u.reason == "conditional registration" {
			detail = h.condition(u.file, u.span.StartLine)
		}
		way.AddReason(cause, s, detail)
	}
	if reg.framework == goNetHTTP && (paths == 0 || len(g.in[first(reg.objects)]) > 0) || unmounted && len(rm.unknown) == 0 {
		way.AddReason(logincheck.CauseMount, logincheck.Step{}, "")
		// What runs above may sign visitors in as guests.
		unread = true
	}
	for _, id := range reg.objects {
		for _, s := range g.starts[id] {
			for _, w := range s.wrappers {
				if reg.framework == goNetHTTP && !(h.external(s.file, "http") == "net/http" && goServes(w)) {
					way.AddReason(logincheck.CauseFunction, logincheck.Step{Name: w, File: s.file, Place: logincheck.PlaceServer}, "")
				}
			}
		}
	}
	if reg.sharedPath {
		way.AddReason(logincheck.CauseSomeWays, logincheck.Step{Name: reg.name, File: reg.file, Line: reg.call.Span.StartLine, Place: logincheck.PlaceRoute}, "")
	}
	unread = h.aroundMux(way, reg, state, unread) || unread
	h.handler(way, reg, at, state, unread)
	r := way.Result()
	if reg.sharedPath && r.State == logincheck.Seen {
		// Another registration may serve the path (row SH-S24).
		r.State, r.Checks = logincheck.NotKnown, nil
	}
	if reg.sharedPath {
		r.Asks = nil
	}
	return r
}

// goServes reports a call of net/http that serves the mux itself, as in
// return http.ListenAndServe(addr, mux).
func goServes(call string) bool {
	return strings.HasPrefix(call, "http.ListenAndServe(") || strings.HasPrefix(call, "http.ListenAndServeTLS(") || strings.HasPrefix(call, "http.Serve(")
}

func first(list []string) string {
	if len(list) == 0 {
		return ""
	}
	return list[0]
}

// quiet reports an uncertain middleware that asks for no login whenever it
// runs, so whether it runs does not matter.
func (h *loginHost) quiet(u goMWUnknown) bool {
	if u.expression == "gin.Logger()" || u.expression == "gin.Recovery()" {
		return true
	}
	for _, use := range h.l.groupMW.uses {
		for _, m := range use.mw {
			if m.file != u.file || m.span != u.span || m.text != u.expression {
				continue
			}
			way := &logincheck.Way{}
			h.middleware(way, goLoginStep{step: logincheck.Step{Name: "x"}, at: m.at, expr: m.expr}, m, map[string]logincheck.Value{}, false)
			way.ReadToEnd()
			r := way.Result()
			return r.State == logincheck.NoneSeen && len(r.Reads) == 0
		}
	}
	return false
}

// middleware judges one middleware and adds it to the way; it reports one
// that was not read.
func (h *loginHost) middleware(way *logincheck.Way, s goLoginStep, m goMW, state map[string]logincheck.Value, before bool) bool {
	if m.implicit != "" {
		way.AddStep(s.step)
		return false
	}
	vs := h.value(s.at, s.expr, m.span)
	var all []logincheck.Judged
	for _, v := range vs {
		if p, ok := strings.CutPrefix(v.S, goExternal); ok {
			return h.libraryMiddleware(way, s.step, p, state)
		}
		if v.K != logincheck.Func {
			way.AddReason(logincheck.CauseFunction, s.step, "")
			return true
		}
		h.define(&s.step, v.F)
		j, ok := h.judge(v.F, state)
		if !ok {
			way.AddReason(logincheck.CauseFunction, s.step, "")
			return true
		}
		all = append(all, j)
	}
	return addJudged(way, s.step, all, state, before)
}

func (h *loginHost) define(s *logincheck.Step, f *logincheck.Function) {
	if f.ID != "" {
		s.Function = f.ID
	}
	s.DefinedFile, s.DefinedLine = f.File, f.Fn.Line
}

// judge runs a middleware function, or what a func(http.Handler)
// http.Handler returns.
func (h *loginHost) judge(f *logincheck.Function, state map[string]logincheck.Value) (logincheck.Judged, bool) {
	args, takes := goParams(f.Fn)
	mode := logincheck.ReturnEnds
	if !takes {
		ends, ok := logincheck.Follow(h, f, args, nil, logincheck.Depth)
		if !ok || len(ends) != 1 || ends[0].Value.K != logincheck.Func {
			if ok && len(ends) == 1 && ends[0].Value.K == logincheck.Next {
				return logincheck.Judged{}, true
			}
			return logincheck.Judged{}, false
		}
		f = ends[0].Value.F
		if args, takes = goParams(f.Fn); !takes {
			return logincheck.Judged{}, false
		}
	}
	for _, a := range args {
		if a.S == goThingGin {
			mode = logincheck.ReturnPasses
		}
	}
	ends, ok := h.follow(f, args, state, logincheck.Reply{})
	j := logincheck.Judge(ends, ok, mode)
	j.Ask(ends, mode, func(y logincheck.Reply) ([]logincheck.End, bool) { return h.follow(f, args, state, y) })
	return j, true
}

// follow runs a function that takes the request.
func (h *loginHost) follow(f *logincheck.Function, args []logincheck.Value, state map[string]logincheck.Value, y logincheck.Reply) ([]logincheck.End, bool) {
	ends, ok := logincheck.FollowReply(h, f, args, state, logincheck.Depth, y)
	for _, a := range args {
		if a.S == goThingEcho {
			return echoEnds(ends), ok
		}
		if a.S == goThingGin {
			return ginEnds(ends), ok
		}
	}
	return ends, ok
}

// addJudged adds the verdict of one step, with one entry per function its
// expression may give. before says that an earlier step was not read: a
// check that only looks at what earlier steps stored is not decided then.
func addJudged(way *logincheck.Way, s logincheck.Step, all []logincheck.Judged, state map[string]logincheck.Value, before bool) bool {
	refuses, stored := 0, false
	var other *logincheck.Judged
	for i := range all {
		if all[i].Verdict == logincheck.Refuses {
			refuses++
			stored = stored || all[i].Stored
		} else if other == nil || all[i].Verdict == logincheck.Undecided {
			other = &all[i]
		}
	}
	switch {
	case refuses == len(all) && refuses > 0 && stored && before:
		// The step before may have stored a guest; its reason stands.
		way.AddStep(s)
		return true
	case refuses == len(all) && refuses > 0:
		way.AddJudged(s, "LC-3", all[0])
		return false
	case refuses > 0:
		way.AddReason(logincheck.CauseArgument, s, "")
		return true
	}
	for k, v := range other.State {
		state[k] = v
	}
	if len(all) > 1 {
		// The question of one of several functions does not settle the step.
		one := *other
		one.Asks = nil
		other = &one
	}
	switch other.Verdict {
	case logincheck.Reading:
		way.AddRead(s)
	case logincheck.Undecided:
		if other.Cause == logincheck.CauseFunction && len(other.Unread) > 0 {
			// What it hands the request to is what is not read.
			way.AddStep(s)
			if other.Refuses {
				way.AddReason(logincheck.CauseSomeCases, s, "")
			}
			for _, u := range other.Unread {
				way.AddReason(u.Cause, logincheck.Step{Name: u.Name, Function: u.Function, File: u.File, Line: u.Line, Place: s.Place}, u.Detail)
			}
			return mayStoreLogin(other)
		}
		way.AddUndecided(s, *other)
		return mayStoreLogin(other)
	default:
		way.AddStep(s)
	}
	return false
}

// mayStoreLogin reports an undecided step that may have stored a user on
// its own, such as a guest: code of the repository that was not read, or a
// library that speaks of logins.
func mayStoreLogin(j *logincheck.Judged) bool {
	if len(j.Unread) == 0 {
		return j.Cause == logincheck.CauseFunction || j.Cause == logincheck.CauseHandler
	}
	for _, u := range j.Unread {
		if u.Cause != logincheck.CauseLibrary || speaks(u.Detail) {
			return true
		}
	}
	return false
}

// libraryMiddleware is a middleware of a package outside the repository
// (LC-18).
func (h *loginHost) libraryMiddleware(way *logincheck.Way, s logincheck.Step, p string, state map[string]logincheck.Value) bool {
	call := strings.HasSuffix(p, "()")
	p = strings.TrimSuffix(p, "()")
	pkg, name := p, ""
	if i := strings.LastIndex(p, "."); i > strings.LastIndex(p, "/") {
		pkg, name = p[:i], p[i+1:]
	}
	check := func() bool {
		way.AddCheck(logincheck.Check{Step: s, Rule: "LC-18", Answers: []string{"401"}})
		return false
	}
	switch {
	case pkg == "github.com/gin-gonic/gin" && (name == "BasicAuth" || name == "BasicAuthForRealm") && call,
		pkg == "github.com/go-chi/chi/v5/middleware" && name == "BasicAuth" && call,
		pkg == goEchoMiddleware && name == "BasicAuth" && call:
		return check()
	case goJWTAuth(pkg) && (name == "Verifier" || name == "Verify") && call:
		state[goVerifierRan] = logincheck.Value{K: logincheck.Present}
		way.AddRead(s)
		return false
	case goJWTAuth(pkg) && name == "Authenticator":
		if _, ok := state[goVerifierRan]; ok {
			return check()
		}
	}
	for q, except := range goQuietMiddleware {
		if (pkg == q || strings.HasPrefix(pkg, q+"/")) && hasName(strings.Fields(except), name) < 0 {
			way.AddStep(s)
			return false
		}
	}
	way.AddReason(logincheck.CauseLibrary, s, pkg)
	return speaks(pkg)
}

// wrappers reads the calls written around a handler, from the outside in
// (LC-7), and returns what stands inside them. unread reports one that was
// not read; before says that a step before them was not.
func (h *loginHost) wrappers(way *logincheck.Way, e *facts.GoExpr, at goAt, span contract.Span, file string, place logincheck.Place, state map[string]logincheck.Value, before bool) (inner *facts.GoExpr, unread bool) {
	for depth := 0; depth < 8 && e.Kind == facts.GoCall && e.Callee != nil; depth++ {
		inner := -1
		vs := h.value(at, e.Callee, span)
		conversion := len(vs) == 1 && vs[0].S == goExternal+"net/http.HandlerFunc"
		if !conversion && (len(vs) != 1 || vs[0].K != logincheck.Func) {
			break
		}
		if conversion && len(e.Args) == 1 {
			e = &e.Args[0]
			continue
		}
		for i, p := range vs[0].F.Fn.Params {
			if (p.Type == "http.Handler" || p.Type == "http.HandlerFunc" || p.Type == "gin.HandlerFunc" || p.Type == "echo.HandlerFunc") && i < len(e.Args) {
				if inner >= 0 {
					inner = -2
					break
				}
				inner = i
			}
		}
		if inner < 0 {
			break
		}
		s := logincheck.Step{Name: goExprText(e.Callee), File: file, Line: span.StartLine, Place: place}
		h.define(&s, vs[0].F)
		var args []logincheck.Value
		for i := range e.Args {
			if i == inner {
				args = append(args, logincheck.Value{K: logincheck.Next})
				continue
			}
			v := h.value(at, &e.Args[i], span)
			if len(v) != 1 {
				v = []logincheck.Value{{}}
			}
			args = append(args, v[0])
		}
		ends, ok := logincheck.Follow(h, vs[0].F, args, nil, logincheck.Depth)
		var all []logincheck.Judged
		for _, end := range ends {
			if end.Value.K == logincheck.Next {
				all = append(all, logincheck.Judged{})
				continue
			}
			if end.Value.K != logincheck.Func {
				ok = false
				break
			}
			j, fine := h.judge(end.Value.F, state)
			ok = ok && fine
			all = append(all, j)
		}
		if !ok || len(all) == 0 {
			way.AddReason(logincheck.CauseFunction, s, "")
			unread, before = true, true
		} else {
			more := addJudged(way, s, all, state, before)
			unread, before = unread || more, before || more
		}
		e = &e.Args[inner]
	}
	return e, unread
}

// aroundMux reads the wrappers a function puts around the http.ServeMux it
// makes, registers on and returns: return auth(mux). The mux leaves the
// function through them alone, so they run for each of its routes wherever
// the result is mounted. Any other use of the mux and nothing is read here.
func (h *loginHost) aroundMux(way *logincheck.Way, reg *goRegistration, state map[string]logincheck.Value, before bool) bool {
	callee := reg.call.Call.Callee
	if reg.framework != goNetHTTP || callee == nil || callee.Object == nil || callee.Object.Kind != facts.GoIdentifier || reg.record == nil {
		return false
	}
	name, rec := callee.Object.Name, reg.record
	if n := h.l.lookup(goAt{rec, reg.call.Block, goStart(reg.call.Span)}, name); n.kind != "local" || n.rec != rec {
		return false
	}
	made := 0
	for i := range rec.fn.Bindings {
		b := &rec.fn.Bindings[i]
		if hasName(b.Names, name) >= 0 {
			made++
		}
		for j := range b.Values {
			if goNames(&b.Values[j], name) {
				return false
			}
		}
	}
	var out *facts.GoRouteReturn
	for i := range rec.fn.Returns {
		for j := range rec.fn.Returns[i].Values {
			if goNames(&rec.fn.Returns[i].Values[j], name) {
				if out != nil || len(rec.fn.Returns[i].Values) != 1 {
					return false
				}
				out = &rec.fn.Returns[i]
			}
		}
	}
	if made != 1 || out == nil || out.Values[0].Kind != facts.GoCall {
		return false
	}
	if h.external(rec.file, "http") == "net/http" && goServes(goExprText(&out.Values[0])) {
		// return http.ListenAndServe(addr, mux) serves the mux itself.
		return false
	}
	inside := func(s contract.Span) bool {
		return !goStart(out.Span).after(s) && s.EndLine <= out.Span.EndLine
	}
	for i := range rec.fn.Calls {
		c := &rec.fn.Calls[i]
		if !goNames(&c.Call, name) || inside(c.Span) {
			continue
		}
		f := c.Call.Callee
		if f == nil || f.Kind != facts.GoSelector || f.Name != "Handle" && f.Name != "HandleFunc" || f.Object == nil || f.Object.Kind != facts.GoIdentifier {
			return false
		}
		for j := range c.Call.Args {
			if goNames(&c.Call.Args[j], name) {
				return false
			}
		}
	}
	for i := range rec.fn.Escapes {
		if x := &rec.fn.Escapes[i]; goNames(&x.Value, name) && !inside(x.Span) {
			return false
		}
	}
	for _, r := range h.l.records[rec.file] {
		for p := r.parent; p != nil; p = p.parent {
			if p == rec && goRecordNames(r, name) {
				return false
			}
		}
	}
	// The wrappers are tried on a way of their own: they count only when
	// the mux is found inside them.
	try := &logincheck.Way{}
	inner, _ := h.wrappers(try, &out.Values[0], goAt{rec, out.Block, goStart(out.Span)}, out.Span, rec.file, logincheck.PlaceServer, map[string]logincheck.Value{}, before)
	if inner.Kind != facts.GoIdentifier || inner.Name != name {
		way.AddReason(logincheck.CauseFunction, logincheck.Step{Name: goExprText(inner), File: rec.file, Line: out.Span.StartLine, Place: logincheck.PlaceServer}, "")
		return true
	}
	_, unread := h.wrappers(way, &out.Values[0], goAt{rec, out.Block, goStart(out.Span)}, out.Span, rec.file, logincheck.PlaceServer, state, before)
	return unread
}

// goNames reports a name used anywhere in an expression.
func goNames(e *facts.GoExpr, name string) bool {
	if e == nil {
		return false
	}
	if e.Kind == facts.GoIdentifier && e.Name == name || hasName(e.Uses, name) >= 0 {
		return true
	}
	for _, x := range []*facts.GoExpr{e.Object, e.Callee, e.Left, e.Right} {
		if goNames(x, name) {
			return true
		}
	}
	for i := range e.Args {
		if goNames(&e.Args[i], name) {
			return true
		}
	}
	for i := range e.Elements {
		if goNames(&e.Elements[i].Value, name) {
			return true
		}
	}
	return false
}

func goRecordNames(r *goRecord, name string) bool {
	for i := range r.fn.Calls {
		if goNames(&r.fn.Calls[i].Call, name) {
			return true
		}
	}
	for i := range r.fn.Bindings {
		for j := range r.fn.Bindings[i].Values {
			if goNames(&r.fn.Bindings[i].Values[j], name) {
				return true
			}
		}
	}
	for i := range r.fn.Returns {
		for j := range r.fn.Returns[i].Values {
			if goNames(&r.fn.Returns[i].Values[j], name) {
				return true
			}
		}
	}
	for i := range r.fn.Escapes {
		if goNames(&r.fn.Escapes[i].Value, name) {
			return true
		}
	}
	return false
}

// handler reads the route's handler: the wrappers around it one by one
// (LC-7), then the handler itself.
func (h *loginHost) handler(way *logincheck.Way, reg *goRegistration, at goAt, state map[string]logincheck.Value, unread bool) {
	if reg.static != "" {
		way.ReadToPackage(logincheck.OutsideFiles)
		return
	}
	if reg.handler == nil || reg.oapi != nil {
		way.AddReason(logincheck.CauseHandler, logincheck.Step{}, "")
		return
	}
	e, more := h.wrappers(way, reg.handler, at, reg.call.Span, reg.file, logincheck.PlaceRoute, state, unread)
	unread = unread || more
	for depth := 0; depth < 4; depth++ {
		inner := h.handedOn(at, e, reg.call.Span)
		if inner == nil {
			break
		}
		e, more = h.wrappers(way, inner, at, reg.call.Span, reg.file, logincheck.PlaceRoute, state, unread)
		unread = unread || more
	}
	vs := h.value(at, e, reg.call.Span)
	if len(vs) != 1 || vs[0].K != logincheck.Func {
		name := goExprText(e)
		if len(vs) == 1 && strings.HasPrefix(vs[0].S, goExternal) {
			p, called := strings.CutSuffix(strings.TrimPrefix(vs[0].S, goExternal), "()")
			pkg := p
			if i := strings.LastIndex(p, "."); i > strings.LastIndex(p, "/") {
				pkg = p[:i]
			}
			switch {
			case called && (p == "net/http.FileServer" || p == "net/http.FileServerFS"):
				way.ReadToPackage(logincheck.OutsideFiles)
				return
			case called && p != "net/http.NotFoundHandler" && p != "net/http.RedirectHandler" && goQuiet(pkg):
				// What a package makes may run code of the repository: a
				// router, or a wrapper around a handler.
				way.AddReason(logincheck.CauseHandler, logincheck.Step{}, "")
				return
			}
			if pkg != p && goQuiet(pkg) {
				way.ReadToPackage(pkg)
				return
			}
			way.AddReason(logincheck.CauseLibrary, logincheck.Step{Name: name, File: reg.file, Line: reg.call.Span.StartLine, Place: logincheck.PlaceRoute}, pkg)
			return
		}
		way.AddReason(logincheck.CauseHandler, logincheck.Step{}, "")
		return
	}
	f := vs[0].F
	args, takes := goParams(f.Fn)
	if !takes {
		way.AddReason(logincheck.CauseHandler, logincheck.Step{}, "")
		return
	}
	ends, ok := h.follow(f, args, state, logincheck.Reply{})
	j := logincheck.Judge(ends, ok, logincheck.Handler)
	j.Ask(ends, logincheck.Handler, func(y logincheck.Reply) ([]logincheck.End, bool) { return h.follow(f, args, state, y) })
	addHandler(way, h, f, args, state, j, unread)
}

// goHandsOn are wrappers of the standard library that ask for no login and run
// the handler they get, by the argument that is the handler.
var goHandsOn = map[string]int{"net/http.StripPrefix": 1, "net/http.TimeoutHandler": 0, "net/http.MaxBytesHandler": 0, "net/http.AllowQuerySemicolons": 0}

// handedOn is the handler inside a wrapper of goHandsOn, nil for anything
// else.
func (h *loginHost) handedOn(at goAt, e *facts.GoExpr, span contract.Span) *facts.GoExpr {
	if e == nil || e.Kind != facts.GoCall || e.Callee == nil {
		return nil
	}
	vs := h.value(at, e.Callee, span)
	if len(vs) != 1 {
		return nil
	}
	p, external := strings.CutPrefix(vs[0].S, goExternal)
	if i, ok := goHandsOn[p]; external && ok && i < len(e.Args) {
		return &e.Args[i]
	}
	return nil
}

// addHandler ends the way with what the handler does.
func addHandler(way *logincheck.Way, h logincheck.Host, f *logincheck.Function, args []logincheck.Value, state map[string]logincheck.Value, j logincheck.Judged, unread bool) {
	s := logincheck.Step{Name: f.Name, Function: f.ID, File: f.File, Line: j.Line, Place: logincheck.PlaceHandler, DefinedFile: f.File, DefinedLine: f.Fn.Line}
	if s.Name == "" {
		s.Name = "the handler"
	}
	if s.Line == 0 {
		s.Line = f.Fn.Line
	}
	switch j.Verdict {
	case logincheck.Refuses:
		if j.Stored && unread {
			return
		}
		way.AddJudged(s, "LC-3", j)
	case logincheck.Undecided:
		if j.Cause == logincheck.CauseFunction && len(j.Unread) > 0 {
			if j.Refuses {
				at := s
				at.Place = logincheck.PlaceRoute
				way.AddReason(logincheck.CauseSomeCases, at, "")
			}
			for _, u := range j.Unread {
				place := logincheck.PlaceHandler
				if u.File != f.File {
					// A line of another file is named with its file.
					place = logincheck.PlaceDependency
				}
				way.AddReason(u.Cause, logincheck.Step{Name: u.Name, Function: u.Function, File: u.File, Line: u.Line, Place: place}, u.Detail)
			}
			return
		}
		if j.Cause == logincheck.CauseHandler || j.Cause == logincheck.CauseFunction {
			way.AddReason(logincheck.CauseHandler, logincheck.Step{}, "")
			return
		}
		s.Place = logincheck.PlaceRoute
		way.AddUndecided(s, j)
	case logincheck.Reading:
		s.Place = logincheck.PlaceRoute
		way.AddRead(s)
		way.ReadToEnd()
	default:
		if t, ok := logincheck.TurnedOff(h, f, args, state); ok {
			way.AddOff(logincheck.Step{Name: t.Name, File: f.File, Line: t.Line, Place: logincheck.PlaceHandler}, t.Detail)
		}
		way.ReadToEnd()
	}
}

// safeLoginWay is loginWay isolated: a failure records a warning and leaves
// the route's login check not known.
func (l *goLinker) safeLoginWay(g *goGraph, reg *goRegistration, paths int, unmounted bool) (out logincheck.Result) {
	defer func() {
		if v := recover(); v != nil {
			l.diagnostic(reg.file, "go_routes_failed", fmt.Sprintf("%s %q (login check: %v)", reg.method, reg.pattern, v), reg.call.Span)
			out = (&logincheck.Way{}).Result()
		}
	}()
	if reg.framework == goEcho {
		return l.echoWay(g, reg, paths)
	}
	return l.loginWay(g, reg, paths, unmounted)
}
