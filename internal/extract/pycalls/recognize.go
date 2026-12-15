package pycalls

import (
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// request is one recognised request call (rows OB-PY1 to OB-PY6).
type request struct {
	library string
	// head is the call head of the contract (outbound.Call*).
	head string
	// method is the literal method ("" when not literal).
	method string
	url    facts.RouteExpr
	hasURL bool
	// client is the bound client the call is made on, if any.
	client *client
}

// client is a bound client (rows OB-PY2, OB-PY4, OB-PY5): its library,
// constructor head and base_url argument.
type client struct {
	library, head string
	base          *facts.RouteExpr
	baseScope     int
	// baseKeyword marks a base_url keyword the reader does not read (a
	// splat may set one).
	baseUnread bool
}

// constructors maps the external names of client constructors to their
// library and head.
var constructors = map[string][2]string{
	"requests.Session":             {outbound.LibraryRequests, outbound.CallRequestsSession},
	"requests.sessions.Session":    {outbound.LibraryRequests, outbound.CallRequestsSession},
	"httpx.Client":                 {outbound.LibraryHTTPX, outbound.CallHTTPXClient},
	"httpx.AsyncClient":            {outbound.LibraryHTTPX, outbound.CallHTTPXAsync},
	"aiohttp.ClientSession":        {outbound.LibraryAiohttp, outbound.CallAiohttpSession},
	"aiohttp.client.ClientSession": {outbound.LibraryAiohttp, outbound.CallAiohttpSession},
}

func isVerb(name string) bool { return slices.Contains(outbound.PythonVerbs, name) }

func verbMethod(name string) string {
	if isVerb(name) {
		return strings.ToUpper(name)
	}
	return "DYNAMIC"
}

// unreadLibrary returns the unread library a module is or lies in.
func unreadLibrary(module string) string {
	for _, lib := range outbound.UnreadLibraries {
		if module == lib || strings.HasPrefix(module, lib+".") {
			return lib
		}
	}
	return ""
}

// unreadClient reports a receiver built by a constructor of an unread
// library (row OB-PY9): bound once, or the constructor call itself.
func (f *fileState) unreadClient(receiver facts.RouteExpr, scope int) (string, bool) {
	value, at := receiver, scope
	switch receiver.Kind {
	case "identifier":
		vals, ok := f.nameValues(receiver.Name, scope)
		if !ok || len(vals) != 1 {
			return "", false
		}
		value, at = vals[0].value, vals[0].scope
	case "attribute":
		v, s, ok := f.attributeOf(receiver, scope)
		if !ok {
			return "", false
		}
		value, at = v, s
	case "call":
	default:
		return "", false
	}
	if value.Kind != "call" || value.Object == nil {
		return "", false
	}
	full := f.external(*value.Object, at)
	i := strings.LastIndex(full, ".")
	if i < 0 {
		return "", false
	}
	lib := unreadLibrary(full[:i])
	return lib, lib != ""
}

func argument(e facts.RouteExpr, index int, name string) (facts.RouteExpr, bool) {
	for _, k := range e.Keywords() {
		if k.Name == name {
			return k.Value, true
		}
	}
	positional := 0
	for _, a := range e.Args {
		if a.Kind == "list_splat" {
			return facts.RouteExpr{}, false
		}
		if positional == index {
			return a, true
		}
		positional++
	}
	return facts.RouteExpr{}, false
}

func splat(e facts.RouteExpr) bool {
	for _, k := range e.Keywords() {
		if k.Name == "" {
			return true
		}
	}
	for _, a := range e.Args {
		if a.Kind == "list_splat" {
			return true
		}
	}
	return false
}

// recognize reads a call as a request of a proven library; ok is false
// for every other call (row OB-U).
func (f *fileState) recognize(c facts.PythonOutboundCall) (request, bool) {
	e := c.Expression
	if e.Object == nil {
		return request{}, false
	}
	callee := *e.Object
	full := f.external(callee, c.Scope)
	var q request
	switch {
	case full != "":
		module, name := full, ""
		if i := strings.LastIndex(full, "."); i >= 0 {
			module, name = full[:i], full[i+1:]
		}
		switch {
		case module == "requests" && isVerb(name):
			q = request{library: outbound.LibraryRequests, head: outbound.CallRequestsVerb, method: strings.ToUpper(name)}
		case module == "requests" && name == "request":
			q = request{library: outbound.LibraryRequests, head: outbound.CallRequestsRequest}
		case module == "httpx" && isVerb(name):
			q = request{library: outbound.LibraryHTTPX, head: outbound.CallHTTPXVerb, method: strings.ToUpper(name)}
		case module == "httpx" && name == "request":
			q = request{library: outbound.LibraryHTTPX, head: outbound.CallHTTPXRequest}
		case module == "httpx" && name == "stream":
			q = request{library: outbound.LibraryHTTPX, head: outbound.CallHTTPXStream}
		case full == "urllib.request.urlopen":
			return f.urlopen(c)
		case unreadLibrary(module) != "" && (isVerb(name) || name == "request" || name == "fetch" || name == "urlopen"):
			return request{library: unreadLibrary(module), head: outbound.CallUnreadLibrary, method: verbMethod(name)}, true
		default:
			return request{}, false
		}
	case callee.Kind == "attribute" && callee.Object != nil:
		name := callee.Name
		if !isVerb(name) && name != "request" && name != "stream" {
			return request{}, false
		}
		cl, ok := f.clientOf(*callee.Object, c.Scope)
		if !ok {
			if lib, unread := f.unreadClient(*callee.Object, c.Scope); unread && (isVerb(name) || name == "request" || name == "fetch") {
				return request{library: lib, head: outbound.CallUnreadLibrary, method: verbMethod(name)}, true
			}
			return request{}, false
		}
		if name == "stream" && cl.library != outbound.LibraryHTTPX {
			return request{}, false
		}
		q = request{library: cl.library, head: cl.head, client: &cl}
		if isVerb(name) {
			q.method = strings.ToUpper(name)
		}
	default:
		return request{}, false
	}
	urlIndex := 0
	if q.method == "" {
		urlIndex = 1
		if m, ok := argument(e, 0, "method"); ok {
			if s, ok := f.literalString(m, c.Scope); ok {
				q.method = strings.ToUpper(s)
			} else {
				q.method = "DYNAMIC"
			}
		} else {
			return request{}, false
		}
	}
	q.url, q.hasURL = argument(e, urlIndex, "url")
	if !q.hasURL && splat(e) {
		return request{}, false
	}
	return q, q.hasURL
}

// urlopen reads urllib.request.urlopen(url[, data]) and
// urlopen(Request(url, data, method=m)) (row OB-PY6): the method is m
// when literal, else POST when data is given and not None, else GET.
func (f *fileState) urlopen(c facts.PythonOutboundCall) (request, bool) {
	e := c.Expression
	arg, ok := argument(e, 0, "url")
	if !ok {
		return request{}, false
	}
	q := request{library: outbound.LibraryUrllib, head: outbound.CallUrlopen, method: "GET"}
	data, hasData := argument(e, 1, "data")
	if arg.Kind == "identifier" {
		// A Request bound once to a name.
		if vals, ok := f.nameValues(arg.Name, c.Scope); ok && len(vals) == 1 && vals[0].value.Kind == "call" && vals[0].value.Object != nil &&
			f.external(*vals[0].value.Object, vals[0].scope) == "urllib.request.Request" {
			arg = vals[0].value
		}
	}
	if arg.Kind == "call" && arg.Object != nil && f.external(*arg.Object, c.Scope) == "urllib.request.Request" {
		q.head = outbound.CallUrllibRequest
		u, ok := argument(arg, 0, "url")
		if !ok {
			return request{}, false
		}
		q.url, q.hasURL = u, true
		if d, ok := argument(arg, 1, "data"); ok {
			data, hasData = d, true
		}
		if m, ok := argument(arg, 5, "method"); ok {
			if s, ok := f.literalString(m, c.Scope); ok {
				return withMethod(q, strings.ToUpper(s)), true
			}
			return withMethod(q, "DYNAMIC"), true
		}
	} else {
		q.url, q.hasURL = arg, true
	}
	if hasData && !(data.Kind == "other" && data.Text == "None") {
		q.method = "POST"
	}
	return q, true
}

func withMethod(q request, m string) request {
	q.method = m
	return q
}

// clientOf reads the receiver of a client method: a name bound once (by
// one assignment or a `with ... as`), `self.<name>` bound once in
// __init__, or the constructor call itself.
func (f *fileState) clientOf(receiver facts.RouteExpr, scope int) (client, bool) {
	value, at := receiver, scope
	switch receiver.Kind {
	case "identifier":
		vals, ok := f.nameValues(receiver.Name, scope)
		if !ok || len(vals) != 1 {
			return client{}, false
		}
		value, at = vals[0].value, vals[0].scope
	case "attribute":
		v, s, ok := f.attributeOf(receiver, scope)
		if !ok {
			return client{}, false
		}
		value, at = v, s
	case "call":
	default:
		return client{}, false
	}
	if value.Kind != "call" || value.Object == nil {
		return client{}, false
	}
	full := f.external(*value.Object, at)
	ctor, ok := constructors[full]
	if !ok {
		return client{}, false
	}
	cl := client{library: ctor[0], head: ctor[1], baseScope: at}
	if ctor[0] == outbound.LibraryHTTPX {
		for _, k := range value.Keywords() {
			if k.Name == "transport" || k.Name == "app" {
				// An in-process test client (an ASGI or WSGI transport,
				// or httpx's older app=): not an outbound call, the
				// reserved family OB-PY8.
				tag("OB-PY8/excluded")
				return client{}, false
			}
		}
	}
	if ctor[0] != outbound.LibraryRequests {
		for _, k := range value.Keywords() {
			switch k.Name {
			case "base_url":
				b := k.Value
				cl.base = &b
			case "":
				cl.baseUnread = true
			}
		}
		if ctor[0] == outbound.LibraryAiohttp && cl.base == nil && len(value.Args) > 0 {
			// ClientSession(base_url, ...) takes it positionally.
			b := value.Args[0]
			cl.base = &b
		}
	}
	return cl, true
}
