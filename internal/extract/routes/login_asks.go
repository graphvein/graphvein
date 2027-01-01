package routes

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// The calls that hand the login of a request to another service (rows LC-30
// and LC-33 of docs/contract/claims/login-checks.md). What a call sends is
// read from closed lists: an argument, an option or a client outside them
// may carry a login of the program, so the question is then not read.

// askJudged is the verdict of a step, with its question to another service.
func askJudged(h logincheck.Host, fn *logincheck.Function, args []logincheck.Value, state map[string]logincheck.Value, ends []logincheck.End, ok bool, mode logincheck.Mode) logincheck.Judged {
	read := func(ends []logincheck.End) []logincheck.End {
		if a, ok := h.(answering); ok && mode == logincheck.Handler && a.returnsAnswer() {
			return logincheck.AnswerRead(ends, false)
		}
		return ends
	}
	ends = read(ends)
	j := logincheck.Judge(ends, ok, mode)
	j.Ask(ends, mode, func(y logincheck.Reply) ([]logincheck.End, bool) {
		ends, ok := logincheck.FollowReply(h, fn, args, state, logincheck.Depth, y)
		return read(ends), ok
	})
	return j
}

// answering is a host in which what a handler returns is the answer.
type answering interface{ returnsAnswer() bool }

// harmlessHeader matches the headers that carry no login, whatever their
// value.
var harmlessHeader = regexp.MustCompile(`(?i)^(accept(-.+)?|content-(type|length|language)|user-agent|x-(request|correlation|trace)-id|traceparent|x-forwarded-(for|host|proto|port)|x-real-ip|origin|referer|host|connection|cache-control)$`)

// secretHeader matches further names that carry a login of the program, and
// machineHeader names that may.
var (
	secretHeader  = regexp.MustCompile(`(?i)(secret|[-_]key$|passw(or)?d|signature)`)
	machineHeader = regexp.MustCompile(`(?i)(internal|service|client|signed|trust|user|role|admin)`)
)

// asking collects what one call sends.
type asking struct {
	*logincheck.Question
	handed bool
	// throws says that the client throws for a value that is not there.
	throws bool
}

func (q *asking) own(name string) {
	if q.Own == "" {
		q.Own = name
	}
}

// sent reads one header or cookie.
func (q *asking) sent(name string, v logincheck.Value) {
	switch {
	case v.Visitor():
		q.handed = true
		q.MissingThrows = q.MissingThrows || q.throws && v.K == logincheck.Missing
	case v.K == logincheck.Missing || harmlessHeader.MatchString(name):
	case v.Cred:
		// The visitor's login with something else in it.
		if logincheck.CredentialName(name) {
			q.own(name)
			return
		}
		q.Unread = true
	case logincheck.CredentialName(name) || secretHeader.MatchString(name):
		q.own(name)
	case (v.K == logincheck.Text || v.K == logincheck.Number || v.Shown) && !machineHeader.MatchString(name):
	default:
		q.Unread = true
	}
}

// list reads the headers or cookies of a call. whole are the tags of the
// request's own ones.
func (q *asking) list(v logincheck.Value, whole ...string) {
	switch {
	case v.K == logincheck.Thing && slices.Contains(whole, v.S):
		// All that the visitor sent.
		q.handed = true
	case v.K == logincheck.Missing:
	case v.K != logincheck.Fields || v.Open:
		q.Unread = true
	default:
		for _, name := range sortedNames(v.P) {
			q.sent(name, v.P[name])
		}
	}
}

// body reads what goes along in the address or the body. A login there is
// not what the asked route was tried with.
func (q *asking) body(v logincheck.Value) {
	if logincheck.HoldsCred(v, 0) {
		q.Unread = true
		return
	}
	switch {
	case v.K == logincheck.Missing || v.K == logincheck.Text || v.K == logincheck.Number || v.Shown:
	case v.K == logincheck.Fields && !v.Open:
		for _, name := range sortedNames(v.P) {
			if m := v.P[name]; logincheck.CredentialName(name) || secretHeader.MatchString(name) {
				q.own(name)
			} else {
				q.body(m)
			}
		}
	default:
		q.Unread = true
	}
}

// effect ends the reading of a call.
func (q *asking) effect(value logincheck.Value) (logincheck.Effect, bool) {
	q.Unread = q.Unread || !q.handed
	return logincheck.Effect{Value: value, Asks: q.Question}, true
}

func sortedNames(m map[string]logincheck.Value) []string {
	out := make([]string, 0, len(m))
	for n := range m {
		out = append(out, n)
	}
	slices.Sort(out)
	return out
}

func newAsking(c *logincheck.Call, address *facts.LoginExpr, name func(string) logincheck.Value) *asking {
	q := &asking{Question: &logincheck.Question{File: c.In.File, Line: c.Line, Function: c.In.ID}}
	if address != nil {
		q.Address = askedAddress(address, name)
	}
	if askedSecret.MatchString(addressText(address)) {
		// http://user:password@host is a login too.
		q.own("the address")
	}
	return q
}

func addressText(x *facts.LoginExpr) string {
	if x == nil {
		return ""
	}
	out := x.N
	for i := range x.A {
		out += addressText(&x.A[i])
	}
	return out
}

// madeHere reports a name that a function binds once, to a value that made
// accepts, and uses for nothing but the given members.
func madeHere(fn *facts.LoginFunction, name string, made func(*facts.LoginExpr) bool, members ...string) bool {
	if fn == nil || name == "" || strings.Contains(name, ".") {
		return false
	}
	bound, fine := 0, 0
	var walk func(list []facts.LoginStmt)
	walk = func(list []facts.LoginStmt) {
		for i := range list {
			s := &list[i]
			if slices.Contains(s.N, name) {
				bound++
				if (s.K == facts.LoginLet) && len(s.N) > 0 && s.N[0] == name && s.X != nil && made(s.X) {
					fine++
				}
			}
			walk(s.A)
			walk(s.B)
			walk(s.C)
		}
	}
	walk(fn.Body)
	uses, allowed := 0, 0
	eachPython(fn.Body, func(x *facts.LoginExpr) {
		if x.K == facts.LoginName && x.N == name {
			uses++
		}
		if x.K == facts.LoginMember && x.O != nil && x.O.K == facts.LoginName && x.O.N == name && slices.Contains(members, x.N) {
			allowed++
		}
	})
	return bound == 1 && fine == 1 && uses == allowed
}

// ---- Python: httpx, requests and aiohttp

// pyOpenClient marks a client whose construction or whose use elsewhere may
// give it a login.
const pyOpenClient = "()?"

var (
	pyClients = regexp.MustCompile(`^(httpx|requests|httpx\.(?:Async)?Client\(\)\??|requests\.(?:Session|session)\(\)\??|aiohttp\.ClientSession\(\)\??)\.(get|post|put|patch|delete|head|request)$`)
	pyClient  = regexp.MustCompile(`^(httpx\.(?:Async)?Client|requests\.(?:Session|session)|aiohttp\.ClientSession)$`)
)

// pyClientSettings are the arguments of a client that carry no login.
var pyClientSettings = setOfNames(`timeout follow_redirects allow_redirects verify ssl http1 http2 limits max_redirects stream connector`)

// asks reads a call that hands the credential of the request to another
// service.
func (l *pyLogin) asks(c *logincheck.Call, p string) (logincheck.Effect, bool) {
	if pyClient.MatchString(p) {
		mark := "()"
		for i := range c.Args {
			if i >= len(c.Expr.Keys) || !pyClientSettings[c.Expr.Keys[i]] || c.Expr.Keys[i] == "connector" {
				mark = pyOpenClient
			}
		}
		return does(logincheck.Value{K: logincheck.Present, S: pyExternal + p + mark})
	}
	if !pyClients.MatchString(p) {
		return logincheck.Effect{}, false
	}
	name := p[strings.LastIndex(p, ".")+1:]
	if !asksWith(c.Args) {
		if name == "get" || name == "head" {
			return logincheck.Effect{}, false
		}
		// Another request than a reading one changes something elsewhere.
		return logincheck.Effect{Write: writtenAt(c)}, true
	}
	root, _, _ := strings.Cut(p, ".")
	places := []string{"url"}
	switch {
	case name == "request":
		places = []string{"method", "url"}
	case root == "requests" && name == "get":
		places = append(places, "params")
	case root == "requests" && name == "post":
		places = append(places, "data", "json")
	case root == "requests" && (name == "put" || name == "patch"):
		places = append(places, "data")
	}
	keys := make([]string, len(c.Args))
	var address *facts.LoginExpr
	for i := range c.Args {
		if i < len(c.Expr.Keys) && c.Expr.Keys[i] != "" {
			keys[i] = c.Expr.Keys[i]
		} else if i < len(places) {
			keys[i] = places[i]
		}
		if keys[i] == "url" && i < len(c.Expr.A) {
			address = &c.Expr.A[i]
		}
	}
	q := newAsking(c, address, func(name string) logincheck.Value { return l.Name(c.In, name) })
	q.Method = strings.ToUpper(name)
	// httpx and aiohttp throw for a header that is None; requests leaves it
	// out.
	q.throws = root != "requests"
	q.Falsy = root == "requests"
	q.Fails, q.Refused = pyFailures(root)
	for i, v := range c.Args {
		switch keys[i] {
		case "url":
			q.Unread = q.Unread || logincheck.HoldsCred(v, 0)
		case "method":
			q.Method = ""
			if v.K == logincheck.Text {
				q.Method = strings.ToUpper(v.S)
			}
		case "headers":
			q.list(v, pyHeaders)
		case "cookies":
			// A cookie that is None is sent as a text.
			throws := q.throws
			q.throws = false
			q.list(v, pyCookies)
			q.throws = throws
		case "params", "data", "json", "content", "files":
			q.body(v)
		case "auth", "cert":
			if v.K != logincheck.Missing || v.Cred {
				q.own(keys[i])
			}
		default:
			q.Unread = q.Unread || !pyClientSettings[keys[i]]
		}
	}
	if strings.Contains(p, "()") {
		// The object of the package's client, made for this one request.
		made := func(x *facts.LoginExpr) bool {
			if x.K != facts.LoginCall {
				return false
			}
			t := l.modules.Callable(c.In.File, pyScope(c.In), x.O.Dotted())
			return t.External && pyClient.MatchString(fullName(t))
		}
		o := c.Expr.O.O
		direct := o != nil && made(o)
		q.Unread = q.Unread || strings.Contains(p, pyOpenClient) || !direct && !madeHere(c.In.Fn, o.Dotted(), made, "get", "post", "put", "patch", "delete", "head", "request", "close", "aclose")
	}
	return q.effect(logincheck.AskedAnswer())
}

// writtenAt names a call that changes something in another service.
func writtenAt(c *logincheck.Call) string {
	return fmt.Sprintf("%s at line %d", c.Expr.O.Dotted(), c.Line)
}

// asksWith reports arguments that hand on a login of the request, or all of
// its headers or cookies.
func asksWith(args []logincheck.Value) bool {
	for _, v := range args {
		if v.K == logincheck.Thing && (v.S == pyHeaders || v.S == pyCookies) || logincheck.HoldsCred(v, 0) {
			return true
		}
		if h := v.P["headers"]; h.K == logincheck.Thing && h.S == tsHeaders {
			return true
		}
	}
	return false
}

// pyFailures are what a client throws without an answer (no connection, a
// timeout), and for an answer that is no success. Read from httpx 0.27.0,
// requests 2.32.3 and aiohttp 3.11.11.
func pyFailures(root string) (fails []logincheck.Value, refused logincheck.Value) {
	failure := func(names ...string) logincheck.Value {
		return logincheck.Value{K: logincheck.Failure, Type: names[0], Bases: names}
	}
	switch root {
	case "httpx":
		return []logincheck.Value{
			failure("httpx.ConnectError", "httpx.NetworkError", "httpx.TransportError", "httpx.RequestError", "httpx.HTTPError"),
			failure("httpx.ReadTimeout", "httpx.TimeoutException", "httpx.TransportError", "httpx.RequestError", "httpx.HTTPError"),
		}, failure("httpx.HTTPStatusError", "httpx.HTTPError")
	case "requests":
		both := func(names ...string) logincheck.Value {
			var all []string
			for _, n := range names {
				all = append(all, "requests."+n, "requests.exceptions."+n)
			}
			return failure(append(all, "OSError", "IOError")...)
		}
		return []logincheck.Value{both("ConnectionError", "RequestException"), both("ReadTimeout", "Timeout", "RequestException")}, both("HTTPError", "RequestException")
	}
	return []logincheck.Value{
		failure("aiohttp.ClientConnectorError", "aiohttp.ClientOSError", "aiohttp.ClientConnectionError", "aiohttp.ClientError", "OSError", "IOError"),
		failure("asyncio.TimeoutError", "TimeoutError", "OSError", "IOError"),
	}, failure("aiohttp.ClientResponseError", "aiohttp.ClientError")
}

// Decorator implements logincheck.Decorated.
func (l *pyLogin) Decorator(fn *logincheck.Function, name string) (quiet, byArgument bool) {
	t := l.modules.Callable(fn.File, 0, name)
	n := name
	if t.External {
		n = fullName(t)
	}
	switch n {
	case "functools.lru_cache", "functools.cache":
		return false, true
	case "staticmethod", "classmethod", "property", "functools.wraps", "typing.override", "typing_extensions.override", "contextlib.asynccontextmanager", "contextlib.contextmanager":
		return true, false
	}
	// app.get("/x") registers the function and gives it back.
	return pyRegisters.MatchString(name), false
}

var pyRegisters = regexp.MustCompile(`\.(get|post|put|patch|delete|head|options|trace|route|api_route|websocket|middleware|exception_handler|on_event)$`)

// ---- TypeScript: fetch and axios

// tsAskOptions are the options of fetch and axios that carry no login.
var tsAskOptions = setOfNames(`url method timeout signal cache credentials redirect mode keepalive next responseType maxRedirects withCredentials baseURL referrerPolicy priority`)

// asks reads a call of fetch or axios that hands on the login of the request.
func (h *tsLogin) asks(c *logincheck.Call, p string, throws bool) (logincheck.Effect, bool) {
	name := func(name string) logincheck.Value { return h.Name(c.In, name) }
	options, data := 1, -1
	method := ""
	if throws {
		switch m := p[strings.LastIndexAny(p, "#.")+1:]; m {
		case "get", "delete", "head":
			method = strings.ToUpper(m)
		case "post", "put", "patch":
			method, data, options = strings.ToUpper(m), 1, 2
		default:
			// axios(config), axios.request(config) and axios(url, config).
			if len(c.Args) == 1 {
				options = 0
			}
		}
	}
	var address *facts.LoginExpr
	if options > 0 && len(c.Expr.A) > 0 {
		address = &c.Expr.A[0]
	} else if len(c.Expr.A) > 0 {
		for i, k := range c.Expr.A[0].Keys {
			if k == "url" && i < len(c.Expr.A[0].A) {
				address = &c.Expr.A[0].A[i]
			}
		}
	}
	q := newAsking(c, address, name)
	q.Throws, q.Method = throws, method
	if throws {
		q.Refused = logincheck.Value{K: logincheck.Failure, S: logincheck.StatusUnknown}
		q.Unread = strings.Contains(p, "create()") || h.axiosChanged(c.In.File)
	}
	if options > 0 && len(c.Args) > 0 && logincheck.HoldsCred(c.Args[0], 0) {
		q.Unread = true
	}
	if data > 0 && data < len(c.Args) {
		q.body(c.Args[data])
	}
	q.Unread = q.Unread || len(c.Args) > options+1
	if options < len(c.Args) {
		o := c.Args[options]
		if o.K != logincheck.Fields || o.Open {
			q.Unread = true
		}
		for _, k := range sortedNames(o.P) {
			v := o.P[k]
			switch k {
			case "headers":
				q.list(v, tsHeaders)
			case "auth":
				q.own("auth")
			case "body", "data", "params":
				q.body(v)
			case "method":
				q.Method = ""
				if v.K == logincheck.Text {
					q.Method = strings.ToUpper(v.S)
				}
			case "url":
				q.Unread = q.Unread || logincheck.HoldsCred(v, 0)
			default:
				q.Unread = q.Unread || !tsAskOptions[k]
			}
		}
		if _, given := o.P["method"]; !given && q.Method == "" {
			q.Method = "GET"
		}
	}
	return q.effect(logincheck.AskedAnswer())
}

// axiosChanged reports a statement in the same top folder that may give every
// request of axios a login: axios.defaults and axios.interceptors.
func (h *tsLogin) axiosChanged(file string) bool {
	for other, f := range h.l.r.files {
		if f.Login != nil && f.Login.Axios && (top(other) == top(file) || path.Dir(other) == ".") {
			return true
		}
	}
	return false
}

// ---- Go: net/http

// What the store keeps of a request that the program makes, beside its
// headers.
const (
	goAskAddress = "\x00address"
	goAskMethod  = "\x00method"
	goAskPlace   = "\x00place"
	goAskOwn     = "\x00own"
	goAskUnread  = "\x00unread"
)

// newAsk is http.NewRequest: at is the place of the address.
func (h *loginHost) newAsk(c *logincheck.Call, at int) (logincheck.Effect, bool) {
	q := newAsking(c, &c.Expr.A[at], func(name string) logincheck.Value { return h.Name(c.In, name) })
	tag := goAsk + logincheck.Where(c.In.File, c.Line)
	p := map[string]logincheck.Value{goAskAddress: textValue(q.Address), goAskPlace: {K: logincheck.Number, F: c.In}}
	if at-1 < len(c.Args) && c.Args[at-1].K == logincheck.Text {
		p[goAskMethod] = textValue(strings.ToUpper(c.Args[at-1].S))
	}
	if at+1 < len(c.Args) {
		q.body(c.Args[at+1])
	}
	if q.Unread || at < len(c.Args) && logincheck.HoldsCred(c.Args[at], 0) {
		p[goAskUnread] = logincheck.Value{K: logincheck.Present}
	}
	if q.Own != "" {
		p[goAskOwn] = textValue(q.Own)
	}
	return logincheck.Effect{Value: several(thing(tag), logincheck.Value{}), Set: map[string]logincheck.Value{tag: {K: logincheck.Fields, P: p}}}, true
}

// toAsk is a method of a request that the program makes, or of its header.
func (h *loginHost) toAsk(c *logincheck.Call) (logincheck.Effect, bool) {
	arg := func(i int) logincheck.Value {
		if i < len(c.Args) {
			return c.Args[i]
		}
		return logincheck.Value{}
	}
	old := c.State[c.Recv.S]
	next := logincheck.Value{K: logincheck.Fields, P: map[string]logincheck.Value{}}
	for k, v := range old.P {
		next.P[k] = v
	}
	value := logincheck.Value{}
	switch {
	case (c.Name == "Set" || c.Name == "Add") && arg(0).K == logincheck.Text:
		next.P[arg(0).S] = arg(1)
	case c.Name == "AddCookie":
		next.P["Cookie"] = arg(0)
	case c.Name == "SetBasicAuth":
		next.P[goAskOwn] = textValue("Authorization")
	case c.Name == "WithContext":
		value = *c.Recv
	case c.Name == "Get" || c.Name == "Context" || c.Name == "Del":
	default:
		next.P[goAskUnread] = logincheck.Value{K: logincheck.Present}
	}
	return logincheck.Effect{Value: value, Set: map[string]logincheck.Value{c.Recv.S: next}}, true
}

// do is client.Do(request).
func (h *loginHost) do(c *logincheck.Call, tag string) (logincheck.Effect, bool) {
	made := c.State[tag]
	headers := map[string]logincheck.Value{}
	for k, v := range made.P {
		if !strings.HasPrefix(k, "\x00") {
			headers[k] = v
		}
	}
	if !logincheck.HoldsCred(logincheck.Value{P: headers}, 0) {
		if m := made.P[goAskMethod].S; m != "GET" && m != "HEAD" {
			return logincheck.Effect{Value: several(logincheck.Value{}, logincheck.Value{}), Write: writtenAt(c)}, true
		}
		return does(several(logincheck.Value{}, logincheck.Value{}))
	}
	q := &asking{Question: &logincheck.Question{File: c.In.File, Line: c.Line, Function: c.In.ID, Pair: true, Address: made.P[goAskAddress].S, Method: made.P[goAskMethod].S}}
	// The call is known by the line that makes the request.
	if _, at, ok := strings.Cut(tag, c.In.File+":"); ok {
		q.Line, _ = strconv.Atoi(at)
	}
	if v, ok := made.P[goAskOwn]; ok {
		q.own(v.S)
	}
	_, q.Unread = made.P[goAskUnread]
	for _, name := range sortedNames(headers) {
		q.sent(name, headers[name])
	}
	if place := made.P[goAskPlace].F; place == nil || place.Fn != c.In.Fn || !h.onlySent(c) {
		// Other code may have given it a login.
		q.Unread = true
	}
	client := func(x *facts.LoginExpr) bool {
		if x.K != facts.LoginObject || x.N != "http.Client" || h.external(c.In.File, "http") != "net/http" {
			return false
		}
		for i, k := range x.Keys {
			// The first entry holds the fields without a name.
			if k != "Timeout" && !(i == 0 && k == "..." && len(x.A[0].A) == 0) {
				return false
			}
		}
		return true
	}
	if c.Recv == nil || c.Recv.S != goExternal+"net/http.DefaultClient" && !madeHere(c.In.Fn, c.Expr.O.O.Dotted(), client, "Do") {
		q.Unread = true
	}
	return q.effect(several(logincheck.AskedAnswer(), logincheck.Value{}))
}

// onlySent reports a request that its function makes, gives headers and
// sends, with this one other use of its name.
func (h *loginHost) onlySent(c *logincheck.Call) bool {
	name := c.Expr.A[0].Dotted()
	sends := 0
	eachPython(c.In.Fn.Body, func(x *facts.LoginExpr) {
		if x.K == facts.LoginCall && x.O.K == facts.LoginMember && x.O.N == "Do" && len(x.A) == 1 && x.A[0].Dotted() == name {
			sends++
		}
	})
	uses, members, bound := 0, 0, 0
	eachPython(c.In.Fn.Body, func(x *facts.LoginExpr) {
		if x.K == facts.LoginName && x.N == name {
			uses++
		}
		if x.K == facts.LoginMember && x.O.K == facts.LoginName && x.O.N == name && (x.N == "Header" || x.N == "AddCookie" || x.N == "SetBasicAuth") {
			members++
		}
	})
	var walk func(list []facts.LoginStmt)
	walk = func(list []facts.LoginStmt) {
		for i := range list {
			if slices.Contains(list[i].N, name) {
				bound++
			}
			walk(list[i].A)
			walk(list[i].B)
			walk(list[i].C)
		}
	}
	walk(c.In.Fn.Body)
	return bound == 1 && sends == 1 && uses == members+1 && !goAssigned(c.In.Fn, name)
}

// goAssigned reports a member of name that is set: req.Header = h.
func goAssigned(fn *facts.LoginFunction, name string) bool {
	found := false
	eachPython(fn.Body, func(x *facts.LoginExpr) {
		if x.K == facts.LoginAssign && strings.HasPrefix(x.O.Dotted()+".", name+".") {
			found = true
		}
	})
	return found
}

var (
	askedName   = regexp.MustCompile(`\{([A-Za-z_$][\w$]*)\}`)
	askedSecret = regexp.MustCompile(`//[^/@\s]*@`)
)

// askedAddress is an address as written: a name with a literal value gives
// it, every other value stays as {name}. A login in it and its query are
// left out.
func askedAddress(x *facts.LoginExpr, name func(string) logincheck.Value) string {
	var read func(x *facts.LoginExpr) string
	read = func(x *facts.LoginExpr) string {
		switch x.K {
		case facts.LoginString:
			return x.N
		case facts.LoginText:
			return askedName.ReplaceAllStringFunc(x.N, func(m string) string {
				if v := name(m[1 : len(m)-1]); v.K == logincheck.Text {
					return v.S
				}
				return m
			})
		case facts.LoginName:
			if v := name(x.N); v.K == logincheck.Text {
				return v.S
			}
			return "{" + x.N + "}"
		case facts.LoginMember:
			if d := x.Dotted(); d != "" {
				return "{" + d + "}"
			}
		case facts.LoginAny:
			if x.N == "+" && len(x.A) == 2 {
				a, b := read(&x.A[0]), read(&x.A[1])
				if a != "" && b != "" {
					return a + b
				}
			}
		}
		return ""
	}
	text := askedSecret.ReplaceAllString(read(x), "//")
	text, _, _ = strings.Cut(text, "?")
	if len(text) > 120 {
		return ""
	}
	return text
}
