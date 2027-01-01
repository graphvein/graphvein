package routes

import (
	"regexp"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// Login checks of Axum routes (row LC-10 of
// docs/contract/claims/login-checks.md): the layers around the route, the
// extractors of the handler's signature in order, and the handler run with
// a request that carries no credentials.

type rsLogin struct {
	r *axumLinker
	s *axumShaper
	// methods are the methods of the repository by name.
	methods map[string][]string
}

const (
	rsHeaders    = "headers"
	rsCookies    = "cookies"
	rsExtensions = "store.extensions"
	rsPath       = "path:"
)

// Literal implements logincheck.Host.
func (h *rsLogin) Literal(f *logincheck.Function, i int) *facts.LoginFunction {
	s := h.r.files[f.File].Login
	if s == nil || i < 1 || i > len(s.Functions) {
		return nil
	}
	return &s.Functions[i-1]
}

// function is the kept function of an identity.
func (h *rsLogin) function(identity string) *logincheck.Function {
	fn := h.s.fns[identity]
	if fn == nil {
		return nil
	}
	s := h.r.files[fn.file].Login
	if s == nil {
		return nil
	}
	for i := range s.Functions {
		if s.Functions[i].Line == fn.fn.Line && s.Functions[i].Name != "" {
			_, _, name, _ := contract.ParseIdentity(identity)
			return &logincheck.Function{File: fn.file, Fn: &s.Functions[i], Name: name, ID: identity}
		}
	}
	return nil
}

// scope is the scope the names of a function are read in.
func (h *rsLogin) scope(f *logincheck.Function) int {
	if fn := h.s.fns[f.ID]; fn != nil {
		return fn.fn.Scope
	}
	return 0
}

var rsStatusNames = map[string]string{"UNAUTHORIZED": "401", "FORBIDDEN": "403", "NOT_FOUND": "404", "BAD_REQUEST": "400", "CONFLICT": "409", "UNPROCESSABLE_ENTITY": "422", "TOO_MANY_REQUESTS": "429",
	"INTERNAL_SERVER_ERROR": "500", "SERVICE_UNAVAILABLE": "503", "BAD_GATEWAY": "502", "NOT_IMPLEMENTED": "501", "METHOD_NOT_ALLOWED": "405", "GONE": "410", "PAYLOAD_TOO_LARGE": "413", "NOT_ACCEPTABLE": "406", "PRECONDITION_FAILED": "412",
	"OK": "200", "CREATED": "201", "ACCEPTED": "202", "NO_CONTENT": "204", "SEE_OTHER": "303", "FOUND": "302", "TEMPORARY_REDIRECT": "307", "MOVED_PERMANENTLY": "301"}

// Name implements logincheck.Host.
func (h *rsLogin) Name(f *logincheck.Function, name string) logincheck.Value {
	last := lastSegment(name)
	switch last {
	case "Some", "Ok", "Err":
		return logincheck.Value{K: logincheck.Present, S: rsPath + last}
	}
	if s := rsStatusNames[last]; s != "" && strings.Contains(name, "StatusCode::") {
		return logincheck.Value{K: logincheck.Number, S: s}
	}
	if last == "AUTHORIZATION" {
		return textValue("authorization")
	}
	if last == "COOKIE" {
		return textValue("cookie")
	}
	b := h.s.modules.Resolve(f.File, h.scope(f), name)
	if b.Identity != "" && !b.Ambiguous {
		if fn := h.function(b.Identity); fn != nil {
			return funcValue(fn)
		}
	}
	if !strings.Contains(name, "::") {
		return logincheck.Value{}
	}
	// A path that is no function read here: a variant or an associated
	// item.
	v := logincheck.Value{K: logincheck.Present, S: rsPath + name, Type: name}
	if last == strings.ToUpper(last) {
		// A constant, whose value is not read.
		v.K, v.Type = logincheck.Unknown, ""
	}
	return v
}

// Member implements logincheck.Host.
func (h *rsLogin) Member(v logincheck.Value, name string) logincheck.Value {
	if v.S == logincheck.ThingRequest {
		switch name {
		case "headers":
			return thing(rsHeaders)
		case "extensions":
			return thing(rsExtensions)
		}
	}
	return logincheck.Value{Cred: v.Cred}
}

// answerOf is the status of a value as a response.
func (h *rsLogin) answerOf(in *logincheck.Function, v logincheck.Value) string {
	switch v.K {
	case logincheck.Number:
		return v.S
	case logincheck.Answer, logincheck.Failure:
		if v.S != "" {
			return v.S
		}
	case logincheck.Several:
		if len(v.T) > 0 && v.T[0].K == logincheck.Number {
			return v.T[0].S
		}
		return "200"
	}
	if v.Type == "" {
		return logincheck.StatusUnknown
	}
	return h.variant(in, v.Type)
}

// variant is the status the error type's IntoResponse gives a variant.
func (h *rsLogin) variant(in *logincheck.Function, path string) string {
	i := strings.LastIndex(path, "::")
	if i < 0 {
		return logincheck.StatusUnknown
	}
	owner := path[:i]
	b := h.s.modules.Resolve(in.File, h.scope(in), owner)
	if owner == "Self" {
		if fn := h.s.fns[in.ID]; fn != nil {
			b = h.s.modules.Resolve(fn.file, fn.fn.Scope, fn.fn.SelfType)
		}
	}
	if b.Identity == "" || b.Ambiguous {
		return logincheck.StatusUnknown
	}
	status := ""
	for _, id := range h.s.traitFns {
		fn := h.s.fns[id]
		if lastSegment(fn.fn.Trait) != "IntoResponse" {
			continue
		}
		t := h.s.modules.Resolve(fn.file, fn.fn.Scope, fn.fn.SelfType)
		if t.Identity != b.Identity || t.Ambiguous {
			continue
		}
		f := h.function(id)
		if f == nil || status != "" {
			return logincheck.StatusUnknown
		}
		f.Self = &logincheck.Value{K: logincheck.Present, Type: path}
		ends, ok := logincheck.Follow(h, f, nil, nil, 3)
		if !ok {
			return logincheck.StatusUnknown
		}
		for _, e := range ends {
			s := logincheck.StatusUnknown
			if e.Kind == logincheck.EndReturn && e.Value.Type != path {
				s = h.answerOf(f, e.Value)
			}
			if status != "" && status != s {
				return logincheck.StatusUnknown
			}
			status = s
		}
	}
	if status == "" {
		return logincheck.StatusUnknown
	}
	return status
}

// rsAbsent are methods of Option and Result that keep a missing value.
var rsAbsent = map[string]bool{"and_then": true, "map": true, "filter": true, "as_ref": true, "as_deref": true, "as_mut": true, "cloned": true, "copied": true, "clone": true, "to_owned": true, "flatten": true,
	"trim": true, "as_str": true, "to_string": true, "into_iter": true, "next": true, "take": true, "map_or_default": true, "and": true, "zip": true, "inspect": true}

// Call implements logincheck.Host.
func (h *rsLogin) Call(c *logincheck.Call) (logincheck.Effect, bool) {
	arg := func(i int) logincheck.Value {
		if i < len(c.Args) {
			return c.Args[i]
		}
		return logincheck.Value{}
	}
	if c.Recv != nil {
		if c.Recv.K == logincheck.Next {
			if c.Name == "run" {
				return logincheck.Effect{Pass: true}, true
			}
			return does(*c.Recv)
		}
		if f := h.method(c); f != nil {
			return logincheck.Effect{Follow: f, Args: c.Args}, true
		}
		if c.Recv.K == logincheck.Missing || c.Recv.K == logincheck.Failure {
			if e, ok := h.absent(c, arg); ok {
				return e, true
			}
		}
		if c.Recv.K == logincheck.Thing {
			switch c.Recv.S {
			case rsHeaders, rsCookies:
				if a := arg(0); c.Name == "get" || c.Name == "contains_key" || c.Name == "typed_get" {
					if c.Name == "typed_get" && strings.Contains(c.Expr.N, "Authorization") || a.K == logincheck.Text && logincheck.CredentialName(a.S) {
						return does(missing(true))
					}
					if a.K != logincheck.Text {
						// Which header it reads is not known.
						return does(logincheck.Value{Held: true})
					}
				}
				if a := arg(0); c.Name == "get_all" {
					if a.K == logincheck.Text && logincheck.CredentialName(a.S) {
						return does(logincheck.Value{K: logincheck.Several, Cred: true, Direct: true})
					}
					return does(logincheck.Value{Held: a.K != logincheck.Text})
				}
				if c.Name == "iter" || c.Name == "clone" || c.Name == "to_owned" {
					return does(*c.Recv)
				}
				return does(logincheck.Value{})
			case rsExtensions:
				name := strings.Trim(c.Expr.N, ":<>")
				if c.Name == "get" || c.Name == "remove" {
					if logincheck.UserName(snake(lastSegment(name))) {
						return does(logincheck.Value{K: logincheck.Missing, Cred: true})
					}
				}
				return does(logincheck.Value{})
			case logincheck.ThingRequest:
				switch c.Name {
				case "headers", "headers_mut":
					return does(thing(rsHeaders))
				case "extensions", "extensions_mut":
					return does(thing(rsExtensions))
				}
				return does(logincheck.Value{})
			}
			return does(logincheck.Value{})
		}
		if c.Name == "into_response" {
			return does(logincheck.Value{K: logincheck.Answer, S: h.answerOf(c.In, *c.Recv)})
		}
		if c.Recv.K == logincheck.Several && len(c.Recv.T) == 0 && (c.Name == "next" || c.Name == "last") {
			// The first of no headers.
			return does(logincheck.Value{K: logincheck.Missing, Cred: c.Recv.Cred, Direct: c.Recv.Direct})
		}
		if c.Recv.K == logincheck.Answer || c.Recv.K == logincheck.Several {
			return does(*c.Recv)
		}
		switch c.Name {
		case "clone", "to_owned", "as_ref", "ok_or", "ok_or_else", "as_deref", "map_err", "unwrap", "expect", "unwrap_or", "unwrap_or_default", "unwrap_or_else", "ok", "into", "await", "as_str", "to_string":
			if c.Recv.K != logincheck.Unknown || c.Name != "map_err" && c.Name != "ok_or" && c.Name != "ok_or_else" {
				return does(*c.Recv)
			}
			return does(logincheck.Value{Cred: c.Recv.Cred, Held: c.Recv.Held, By: c.Recv.By})
		case "is_some", "is_ok":
			if c.Recv.K != logincheck.Unknown {
				return does(logincheck.Value{K: logincheck.Present, Cred: c.Recv.Cred})
			}
		case "is_none", "is_err":
			if c.Recv.K != logincheck.Unknown {
				return does(missing(c.Recv.Cred))
			}
		}
		return logincheck.Effect{}, false
	}
	p, ok := strings.CutPrefix(c.Callee.S, rsPath)
	if !ok {
		return logincheck.Effect{}, false
	}
	switch p {
	case "Some":
		if a := arg(0); a.K != logincheck.Missing {
			return does(a)
		}
		return does(logincheck.Value{K: logincheck.Present})
	case "Ok":
		a := arg(0)
		if a.K == logincheck.Failure || a.K == logincheck.Unknown {
			return does(logincheck.Value{K: logincheck.Present, Cred: a.Cred})
		}
		return does(a)
	case "Err":
		return does(logincheck.Value{K: logincheck.Failure, S: h.answerOf(c.In, arg(0)), Type: arg(0).Type})
	}
	last := lastSegment(p)
	owner := lastSegment(strings.TrimSuffix(p, "::"+last))
	if owner == "Redirect" && (last == "to" || last == "temporary" || last == "permanent") {
		return does(logincheck.Value{K: logincheck.Answer, S: goRedirect(c.Args, 0)})
	}
	if owner == "CookieJar" && last == "from_headers" {
		return does(thing(rsCookies))
	}
	for _, v := range c.Args {
		if logincheck.Carries(v) {
			return logincheck.Effect{Value: logincheck.Value{Cred: true}, Unread: &logincheck.Reason{Cause: logincheck.CauseFunction, Name: p, File: c.In.File, Line: c.Line, Place: logincheck.PlaceHandler}}, true
		}
	}
	if last != "" && last[0] >= 'A' && last[0] <= 'Z' {
		// A variant or a tuple struct with values.
		return does(logincheck.Value{K: logincheck.Present, Type: p})
	}
	cred, held := false, false
	for _, v := range c.Args {
		cred, held = cred || v.Cred, held || v.Held || logincheck.Holds(v)
	}
	return does(logincheck.Value{Cred: cred, Held: held, By: rsUnread(c, p)})
}

// rsUnread names a call that is not followed.
func rsUnread(c *logincheck.Call, name string) *logincheck.Reason {
	return &logincheck.Reason{Cause: logincheck.CauseFunction, Name: name, File: c.In.File, Line: c.Line, Place: logincheck.PlaceHandler}
}

// method is the method of the repository that a call runs on a value whose
// type is known by the variant or struct that made it, such as the error of
// `Err(ApiError::NoKey)`. nil for the methods of Option and Result, and when no
// or several functions have the name.
func (h *rsLogin) method(c *logincheck.Call) *logincheck.Function {
	if c.Recv.Type == "" || !c.Recv.Cred && !c.Without || c.Name == "into_response" {
		// What another error answers says nothing about a login.
		return nil
	}
	owner := h.typeOf(c.In, c.Recv.Type)
	if owner == "" {
		return nil
	}
	if h.methods == nil {
		h.methods = map[string][]string{}
		for id, fn := range h.s.fns {
			if fn.fn.SelfType != "" {
				_, _, name, _ := contract.ParseIdentity(id)
				name = name[strings.LastIndexAny(name, ".:")+1:]
				h.methods[name] = append(h.methods[name], id)
			}
		}
	}
	var out *logincheck.Function
	for _, id := range h.methods[c.Name] {
		fn := h.s.fns[id]
		if t := h.s.modules.Resolve(fn.file, fn.fn.Scope, fn.fn.SelfType); t.Identity != owner || t.Ambiguous {
			continue
		}
		f := h.function(id)
		if f == nil || out != nil {
			return nil
		}
		self := *c.Recv
		// The value is the error itself here, no Result that holds one.
		self.K = logincheck.Present
		f.Self = &self
		out = f
	}
	return out
}

// typeOf is the identity of the enum or struct that the path of a variant or a
// value names, "" when it is not read.
func (h *rsLogin) typeOf(in *logincheck.Function, path string) string {
	owner := path
	if i := strings.LastIndex(path, "::"); i >= 0 {
		owner = path[:i]
	}
	b := h.s.modules.Resolve(in.File, h.scope(in), owner)
	if owner == "Self" {
		if fn := h.s.fns[in.ID]; fn != nil {
			b = h.s.modules.Resolve(fn.file, fn.fn.Scope, fn.fn.SelfType)
		}
	}
	if b.Ambiguous {
		return ""
	}
	return b.Identity
}

// absent is a method of a missing or failed value.
func (h *rsLogin) absent(c *logincheck.Call, arg func(int) logincheck.Value) (logincheck.Effect, bool) {
	v := *c.Recv
	failed := func(a logincheck.Value) (logincheck.Effect, bool) {
		if a.K == logincheck.Func {
			// ok_or_else(|| E): the closure gives the error.
			given := v
			given.K, given.Cred = logincheck.Present, v.Cred || c.Without
			ends, ok := logincheck.Follow(h, a.F, []logincheck.Value{given}, nil, 4)
			if !ok || len(ends) != 1 {
				return does(logincheck.Value{K: logincheck.Failure, S: logincheck.StatusUnknown, Cred: v.Cred})
			}
			a = ends[0].Value
		}
		return does(logincheck.Value{K: logincheck.Failure, S: h.answerOf(c.In, a), Type: a.Type, Cred: v.Cred})
	}
	switch c.Name {
	case "ok_or", "ok_or_else":
		if v.K == logincheck.Missing {
			return failed(arg(0))
		}
	case "map_err":
		if v.K == logincheck.Failure {
			return failed(arg(0))
		}
		return does(v)
	case "ok":
		return does(logincheck.Value{K: logincheck.Missing, Cred: v.Cred})
	case "unwrap", "expect":
		return logincheck.Effect{Raise: true, Value: failure(v.Cred)}, true
	case "unwrap_or", "unwrap_or_default", "unwrap_or_else":
		a := arg(0)
		if a.K == logincheck.Func || len(c.Args) == 0 {
			a = logincheck.Value{K: logincheck.Missing}
		}
		a.Cred = a.Cred || v.Cred
		return does(a)
	case "is_some", "is_ok", "is_some_and", "is_ok_and", "starts_with", "contains", "eq_ignore_ascii_case":
		return does(logincheck.Value{K: logincheck.Missing, Cred: v.Cred})
	case "is_none", "is_err", "is_empty":
		return does(logincheck.Value{K: logincheck.Present, Cred: v.Cred})
	case "map_or":
		return does(arg(0))
	case "or", "or_else":
		return does(logincheck.Value{Cred: v.Cred})
	case "into_response":
		if v.K == logincheck.Failure {
			return does(logincheck.Value{K: logincheck.Answer, S: h.answerOf(c.In, v)})
		}
	}
	if rsAbsent[c.Name] {
		return does(v)
	}
	return does(logincheck.Value{Cred: v.Cred, By: rsUnread(c, c.Name)})
}

// snake writes CurrentUser as current_user.
func snake(s string) string {
	var b strings.Builder
	for i, r := range s {
		if r >= 'A' && r <= 'Z' && i > 0 {
			b.WriteByte('_')
		}
		b.WriteRune(r)
	}
	return strings.ToLower(b.String())
}

// rsQuiet are layers and extractors that ask for no login.
var rsQuiet = []string{"TraceLayer", "CorsLayer", "CompressionLayer", "DecompressionLayer", "TimeoutLayer", "SetRequestHeaderLayer", "SetResponseHeaderLayer", "RequestBodyLimitLayer", "DefaultBodyLimit", "CatchPanicLayer",
	"SetRequestIdLayer", "PropagateRequestIdLayer", "NormalizePathLayer", "SetSensitiveHeadersLayer", "SetSensitiveRequestHeadersLayer", "Extension", "SessionManagerLayer", "ConcurrencyLimitLayer", "RateLimitLayer", "OtelAxumLayer", "OtelInResponseLayer", "HandleErrorLayer", "AuthManagerLayer"}

func quietLayer(expr string) bool {
	name := expr
	if i := strings.IndexAny(name, "({ "); i >= 0 {
		name = name[:i]
	}
	for _, q := range rsQuiet {
		if name == q || strings.HasPrefix(name, q+"::") || strings.Contains(name, "::"+q) {
			return true
		}
	}
	return false
}

// layer judges one layer entry.
func (h *rsLogin) layer(way *logincheck.Way, m map[string]any, file string, scope int, state map[string]logincheck.Value, before bool) bool {
	expr, _ := m["expression"].(string)
	span, _ := m["span"].(contract.Span)
	name := expr
	if len(name) > 80 {
		if i := strings.Index(name, "("); i > 0 && i < 60 {
			name = name[:i] + "(...)"
		} else {
			name = name[:60] + "..."
		}
	}
	s := logincheck.Step{Name: name, File: file, Line: span.StartLine, Place: logincheck.PlaceRouter}
	if stack, ok := m["stack"].([]map[string]any); ok {
		unread := false
		for _, e := range stack {
			unread = h.layer(way, e, file, scope, state, before || unread) || unread
		}
		return unread
	}
	if d, ok := m["declares"].(map[string]any); ok {
		way.AddCheck(logincheck.Check{Step: s, Rule: "LC-18", Answers: []string{"401"}})
		_ = d
		return false
	}
	if fnName, _ := m["middleware_function"].(string); fnName != "" {
		s.Name = fnName
		b := h.s.modules.Resolve(file, scope, fnName)
		if f := h.function(b.Identity); f != nil && !b.Ambiguous {
			s.Function, s.DefinedFile, s.DefinedLine = f.ID, f.File, f.Fn.Line
			ends, ok := logincheck.Follow(h, f, h.params(f), state, logincheck.Depth)
			return addJudged(way, s, []logincheck.Judged{h.judge(f, state, ends, ok, logincheck.ReturnEnds)}, state, before)
		}
		way.AddReason(logincheck.CauseFunction, s, "")
		return true
	}
	method, _ := m["method"].(string)
	if quietLayer(expr) || rsBuilder[method] {
		way.AddStep(s)
		return false
	}
	way.AddReason(logincheck.CauseFunction, s, "")
	return true
}

// rsBuilder are the methods of tower's ServiceBuilder and tower-http's
// extension of it that add a layer without a function of the repository.
var rsBuilder = map[string]bool{"buffer": true, "concurrency_limit": true, "load_shed": true, "rate_limit": true, "timeout": true, "add_extension": true, "append_request_header": true, "append_response_header": true,
	"catch_panic": true, "compression": true, "decompression": true, "insert_request_header_if_not_present": true, "insert_response_header_if_not_present": true, "override_request_header": true, "override_response_header": true,
	"propagate_header": true, "propagate_request_id": true, "propagate_x_request_id": true, "request_body_limit": true, "sensitive_headers": true, "sensitive_request_headers": true, "sensitive_response_headers": true,
	"set_request_id": true, "set_x_request_id": true, "trace_for_grpc": true, "trace_for_http": true, "trim_trailing_slash": true}

// judge decides a Rust function once the answers of its ends are written.
func (h *rsLogin) judge(f *logincheck.Function, state map[string]logincheck.Value, ends []logincheck.End, ok bool, mode logincheck.Mode) logincheck.Judged {
	h.answered(f, ends, mode)
	if mode != logincheck.ReturnPasses {
		logincheck.AnswerRead(ends, false)
	}
	j := logincheck.Judge(ends, ok, mode)
	j.Ask(ends, mode, func(y logincheck.Reply) ([]logincheck.End, bool) {
		ends, ok := logincheck.FollowReply(h, f, h.params(f), state, logincheck.Depth, y)
		h.answered(f, ends, mode)
		return ends, ok
	})
	return j
}

func (h *rsLogin) answered(f *logincheck.Function, ends []logincheck.End, mode logincheck.Mode) {
	for i := range ends {
		e := &ends[i]
		if e.Kind != logincheck.EndReturn {
			continue
		}
		if e.Value.K == logincheck.Failure {
			e.Kind, e.Status = logincheck.EndRefuse, h.answerOf(f, e.Value)
			continue
		}
		if mode != logincheck.ReturnPasses && (e.Value.K == logincheck.Answer || e.Value.K == logincheck.Number || e.Value.K == logincheck.Several) {
			e.Status = h.answerOf(f, e.Value)
		}
	}
}

// params are the values of a middleware's or an extractor's parameters.
func (h *rsLogin) params(f *logincheck.Function) []logincheck.Value {
	var out []logincheck.Value
	for _, p := range f.Fn.Params {
		t := strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(p.Type, "&"), "mut"))
		base := t
		if i := strings.Index(base, "<"); i >= 0 {
			base = base[:i]
		}
		switch lastSegment(base) {
		case "Next":
			out = append(out, logincheck.Value{K: logincheck.Next})
		case "Request", "Parts":
			out = append(out, thing(logincheck.ThingRequest))
		case "HeaderMap":
			out = append(out, thing(rsHeaders))
		case "CookieJar", "PrivateCookieJar", "SignedCookieJar":
			out = append(out, thing(rsCookies))
		case "Option":
			if strings.Contains(t, "Authorization") {
				out = append(out, missing(true))
				continue
			}
			out = append(out, logincheck.Value{})
		case "Extension":
			inner := strings.TrimSuffix(strings.TrimPrefix(t[len(base):], "<"), ">")
			if logincheck.UserName(snake(lastSegment(inner))) {
				// Axum answers 500 when nobody stored it.
				out = append(out, logincheck.Value{K: logincheck.Missing, Cred: true})
				continue
			}
			out = append(out, logincheck.Value{})
		default:
			out = append(out, logincheck.Value{})
		}
	}
	return out
}

// way decides the login check of one Axum route.
func (h *rsLogin) way(reg axumRegistration, attrs map[string]any, handler string, mounted bool) logincheck.Result {
	way := &logincheck.Way{}
	state := map[string]logincheck.Value{}
	unread := false
	if layers, ok := attrs["layers"].([]map[string]any); ok {
		// The attribute lists the innermost layer first.
		for i := len(layers) - 1; i >= 0; i-- {
			file, _ := layers[i]["file"].(string)
			unread = h.layer(way, layers[i], file, h.layerScope(layers[i], file), state, unread) || unread
		}
	}
	if layers, ok := attrs["layers_unknown"].([]map[string]any); ok {
		for _, m := range layers {
			expr, _ := m["expression"].(string)
			if quietLayer(expr) {
				continue
			}
			reason, _ := m["reason"].(string)
			file, _ := m["file"].(string)
			span, _ := m["span"].(contract.Span)
			cause := logincheck.CauseSomeWays
			switch {
			case strings.HasPrefix(reason, "conditional"):
				cause = logincheck.CauseCondition
			case expr == "":
				cause = logincheck.CauseUnread
			}
			if len(expr) > 80 {
				expr = expr[:60] + "..."
			}
			way.AddReason(cause, logincheck.Step{Name: expr, File: file, Line: span.StartLine, Place: logincheck.PlaceRouter}, "")
			unread = true
		}
	}
	if !mounted {
		way.AddReason(logincheck.CauseMount, logincheck.Step{}, "")
	}
	fn := h.s.fns[handler]
	f := h.function(handler)
	if fn == nil && !reg.service && reg.handler.Kind == "closure_expression" && rsNoArguments.MatchString(reg.handler.Text) {
		// Axum gives a handler the request through its arguments alone.
		way.ReadToEnd()
		return way.Result()
	}
	if fn == nil {
		way.AddReason(logincheck.CauseHandler, logincheck.Step{}, "")
		return way.Result()
	}
	for _, p := range fn.fn.Params {
		unread = h.extractor(way, fn, p, state, unread) || unread
	}
	if f == nil {
		// Without a request in its signature a handler that is not kept
		// has no login to ask for.
		way.ReadToEnd()
		return way.Result()
	}
	ends, ok := logincheck.Follow(h, f, h.params(f), state, logincheck.Depth)
	addHandler(way, h, f, h.params(f), state, h.judge(f, state, ends, ok, logincheck.Handler), unread)
	return way.Result()
}

// rsNoArguments matches a closure that takes no argument.
var rsNoArguments = regexp.MustCompile(`^(async\s+)?(move\s*)?\|\s*\|`)

// layerScope is the scope a layer's names are read in.
func (h *rsLogin) layerScope(m map[string]any, file string) int {
	span, _ := m["span"].(contract.Span)
	for _, l := range h.r.layers {
		if l.file == file && l.span == span {
			return l.expr.Scope
		}
	}
	return 0
}

// rsPlain are the extractors of Axum that carry no login.
func rsPlain(role paramRole) bool {
	switch role {
	case roleNone, rolePath, roleQuery, roleJSON, roleForm, roleText, roleBytes, roleHeaders, roleRequest, roleURI:
		return true
	}
	return false
}

// extractor judges one parameter of the handler.
func (h *rsLogin) extractor(way *logincheck.Way, fn *axumFn, p facts.RustParam, state map[string]logincheck.Value, before bool) bool {
	c := h.s.classify(fn.file, fn.fn.Scope, p)
	name := p.Type.Text
	if len(name) > 80 {
		name = name[:60] + "..."
	}
	s := logincheck.Step{Name: name, File: fn.file, Line: p.Line, Place: logincheck.PlaceDependency}
	switch {
	case rsPlain(c.role):
		return false
	case c.role == roleTyped:
		if !strings.Contains(p.Type.Text, "Authorization") {
			return false
		}
		if c.opt {
			way.AddRead(s)
			return false
		}
		// Axum answers 400 without the header; the handler tests its value.
		way.AddReason(logincheck.CausePresence, s, "an Authorization header")
		return true
	case c.role == roleWrapped:
		inner := p
		if len(p.Type.Args) == 0 {
			break
		}
		inner.Type = p.Type.Args[0]
		if w := h.s.classify(fn.file, fn.fn.Scope, inner); rsPlain(w.role) {
			return false
		} else if w.role == roleCustom {
			// Option<T> and Result<T, E> let a request without one through.
			way.AddRead(s)
			return false
		}
	case c.role == roleCustom:
		f := h.function(c.impl)
		if f == nil {
			break
		}
		s.Function, s.DefinedFile, s.DefinedLine = f.ID, f.File, f.Fn.Line
		ends, ok := logincheck.Follow(h, f, h.params(f), state, logincheck.Depth)
		return addJudged(way, s, []logincheck.Judged{h.judge(f, state, ends, ok, logincheck.ReturnPasses)}, state, before)
	case strings.HasPrefix(name, "State<") || strings.HasPrefix(name, "Extension<") || strings.Contains(name, "Multipart") || strings.Contains(name, "WebSocketUpgrade") || strings.Contains(name, "ConnectInfo"):
		return false
	case strings.Contains(name, "CookieJar"):
		return false
	}
	way.AddReason(logincheck.CauseFunction, s, "")
	return true
}

// loginWay is way isolated: a failure leaves the route's login check not
// known.
func (r *axumLinker) loginWay(s *axumShaper, reg axumRegistration, attrs map[string]any, handler string, mounted bool) (out logincheck.Result) {
	defer func() {
		if v := recover(); v != nil {
			r.diagnostic(reg.file, "route_shape_refused", "login check", reg.verb.Span)
			out = (&logincheck.Way{}).Result()
		}
	}()
	return (&rsLogin{r: r, s: s}).way(reg, attrs, handler, mounted)
}
