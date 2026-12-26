package clients

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/routes"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/testscope"
)

// swrHooks are the SWR hooks row NX-L2 reads, by resolved module and export.
var swrHooks = map[string]map[string]bool{
	"swr":           {"default": true, "useSWR": true},
	"swr/immutable": {"default": true},
	"swr/infinite":  {"default": true},
}

// swrRequest reads `useSWR(k, f)` (rows NX-L2 and SK-1 to SK-U). The request
// is a GET of the key k through the fetcher f: SWR calls the fetcher with the
// key alone, and not at all for an empty key (null, undefined, false, ”).
// inline is the site key of an inline fetcher's own request, so its node can
// be marked as the transport. unread reports an SWR call whose request is not
// known, to be counted; a fetcher without a parameter is not one, since the
// requests it sends are calls of their own.
func (r *resolver) swrRequest(file string, c facts.ClientCall, wrappers map[string]wrapper, targets map[string]string) (q request, inline string, unread bool, ok bool) {
	e := c.Expression
	if e.Object == nil {
		return request{}, "", false, false
	}
	callee := r.resolve(file, c.Scope, *e.Object, 0, nil)
	if callee.kind != "external" || !swrHooks[callee.file][callee.name] {
		return request{}, "", false, false
	}
	x := swrFetchers{r, wrappers, targets}
	refuse := func() (request, string, bool, bool) {
		classTag("SK-U")
		return request{}, "", true, false
	}
	if len(e.Args) == 0 {
		return refuse()
	}
	key := e.Args[0]
	keyScope := 0
	if callee.file == "swr/infinite" {
		// Row HP-5: the key is what the function gives for every page.
		i := slices.IndexFunc(r.files[file].Routes.PageKeys, func(k facts.PageKey) bool { return k.Offset == key.Offset })
		if i < 0 {
			return refuse()
		}
		page := r.files[file].Routes.PageKeys[i]
		key, keyScope = page.Key, page.URLScope
	}
	fetcher, provided, read := swrArguments(e.Args[1:])
	if !read || r.swrMiddleware(file, c) {
		return refuse()
	}
	own := !provided
	if own && x.closed(file, c, fetcher) {
		classTag("SK-6")
		return request{}, "", false, false
	}
	at := c
	if keyScope > 0 {
		handedTag("HP-5")
		at.URLScope = keyScope
	}
	// A key that is not read here may be a parameter whose value a caller
	// gives (rows HP-1 to HP-3).
	pending := !r.swrKey(file, at, key)
	if !pending {
		classTag("SK-1")
	}
	if own {
		q, inline, ok = x.fetcher(file, c.Scope, c.URLScope, fetcher, key)
	} else if p := r.swrProviderOf(file); p != nil {
		if q, inline, ok = x.provided(p, key); ok {
			classTag("SK-5")
		}
	}
	if !ok {
		return refuse()
	}
	q.swr, q.pending, q.keyScope = true, pending, keyScope
	q.method = defaultMethod()
	return q, inline, pending, true
}

// swrArguments reads the arguments after the key as SWR does: a function and
// a configuration, or, in place of the function, null and a configuration or
// the configuration alone. provided says that neither names a fetcher, so the
// provider's is used. read is false for a configuration that may name one, or
// that adds a middleware (use), which may change the key.
func swrArguments(args []expr) (fetcher expr, provided, read bool) {
	config := arg(args, 0)
	own := !slices.Contains([]string{"", "object", "null", "undefined"}, config.Kind)
	switch {
	case own:
		fetcher, config = config, arg(args, 1)
	case config.Kind == "null":
		config = arg(args, 1)
	case config.Kind == "undefined" && len(args) > 1:
		return expr{}, false, false
	}
	if config.Kind == "object" {
		if _, middleware := property(config, "use"); middleware {
			return expr{}, false, false
		}
		if f, named := property(config, "fetcher"); named && !own {
			return f, false, !config.Spread()
		}
	}
	if own {
		return fetcher, false, true
	}
	return expr{}, true, config.Kind == "" || config.Kind == "undefined" || config.Kind == "object" && !config.Spread() && !config.Invalid()
}

// swrMiddleware reports a call whose key a middleware may change: one that a
// constant of its configuration adds, or a provider of the application. A
// configuration that is a parameter is not followed (a known gap).
func (r *resolver) swrMiddleware(file string, c facts.ClientCall) bool {
	for _, a := range c.Expression.Args[1:] {
		if a.Kind != "object" && a.Kind != "identifier" {
			continue
		}
		if a.Kind == "identifier" {
			if b, _, ok := r.binding(file, c.Scope, a.Name); ok && b.Module == "" && b.Value.Kind != "object" {
				// A function, or a value with no entries of its own.
				continue
			}
		}
		if slices.ContainsFunc(r.options(file, c.Scope, a, "use", 0), func(s optionStep) bool { return s.source != nil || s.maybe }) {
			return true
		}
	}
	return testscope.Classify(file, r.woRules) != testscope.Test && r.swrApplicationOf(file).middleware
}

// provided is the request of a provider's fetcher, whose names are read where
// the provider stands.
func (x swrFetchers) provided(p *swrProvider, key expr) (request, string, bool) {
	if p.fetcher.Kind == "identifier" && p.scope > 0 {
		if _, at, ok := x.r.binding(p.file, p.scope, p.fetcher.Name); ok && at > 0 {
			target := x.r.functionWithin(p.file, p.fetcher.Name, p.start, p.end)
			q, ok := x.through(p.file, 0, target, []expr{key}, "")
			return q, "", ok
		}
	}
	return x.fetcher(p.file, p.scope, 0, p.fetcher, key)
}

// functionWithin is the one constant function of a name declared inside
// [start,end) of a file.
func (r *resolver) functionWithin(file, name string, start, end int) string {
	out := ""
	for i, s := range r.files[file].Routes.URLScopes {
		b, ok := s.Bindings[name]
		if !ok || i == 0 {
			continue
		}
		v := b.Evaluation
		if v == nil || v.Offset < start || v.Offset >= end {
			continue
		}
		if out != "" || v.Helper == nil || !v.Constant || v.Mutated {
			return ""
		}
		out = v.Helper.Identity
	}
	return out
}

// withoutParameter matches a function expression that takes no parameter.
var withoutParameter = regexp.MustCompile(`^(?:async\s*)?(?:function\b[^(]*)?\(\s*\)`)

// swrFetchers reads the fetchers of SWR calls.
type swrFetchers struct {
	r        *resolver
	wrappers map[string]wrapper
	targets  map[string]string
}

// closed reports a fetcher, written in place or named, that takes no
// parameter and holds a request, which is a call of its own (row SK-6).
func (x swrFetchers) closed(file string, c facts.ClientCall, f expr) bool {
	within := func(facts.ClientCall) bool { return false }
	if f.Kind == "identifier" {
		target := x.named(file, c.Scope, c.URLScope, f.Name)
		_, at, _, err := contract.ParseIdentity(target)
		if err != nil || at != file {
			return false
		}
		if params, ok := x.r.files[file].Routes.Parameters[target]; !ok || len(params) > 0 {
			return false
		}
		within = func(c facts.ClientCall) bool { return c.Owner == target }
	} else if withoutParameter.MatchString(f.Text) {
		within = func(c facts.ClientCall) bool {
			return c.Expression.Offset >= f.Offset && c.Expression.Offset < f.Offset+len(f.Text)
		}
	}
	for _, c := range x.r.files[file].Routes.Clients {
		if c.Expression.Kind != "call_expression" || !within(c) {
			continue
		}
		if w, wraps := x.wrappers[x.targets[siteKey(file, c.Span)]]; wraps && x.r.invokes(file, c, w) {
			return true
		}
		if _, ok := x.r.recognize(file, c); ok {
			return true
		}
	}
	return false
}

// named is the identity of the function a name is bound to: one of the
// module, an import, or a constant function of the component around it.
func (x swrFetchers) named(file string, scope, urlScope int, name string) string {
	if target := x.r.functionIdentity(file, scope, name); target != "" {
		return target
	}
	b, _, ok, _ := newEvaluation(x.r).binding(evaluationContext{file: file, scope: urlScope}, name)
	if ok && b.Evaluation != nil && b.Evaluation.Helper != nil && b.Evaluation.Constant && !b.Evaluation.Mutated {
		return b.Evaluation.Helper.Identity
	}
	return ""
}

// fetcher is the request a fetcher sends when SWR calls it with key: a GET
// of the key by the function a name is bound to (row SK-2), by a function
// written in place (row SK-3), or by the client's own `get` or the global
// fetch (row SK-4).
func (x swrFetchers) fetcher(file string, scope, urlScope int, f, key expr) (request, string, bool) {
	r := x.r
	switch f.Kind {
	case "identifier":
		if _, _, bound := r.binding(file, scope, "fetch"); f.Name == "fetch" && !bound {
			classTag("SK-4")
			return request{library: "fetch", url: key}, "", true
		}
		target := x.named(file, scope, urlScope, f.Name)
		q, ok := x.through(file, urlScope, target, []expr{key}, "")
		if ok {
			classTag("SK-2")
		}
		return q, "", ok
	case "member_expression":
		if f.Name != "get" || f.Object == nil {
			return request{}, "", false
		}
		v := r.resolve(file, scope, *f.Object, 0, nil)
		if !isAxios(v) || r.methodsWritten[objectKey(v)] {
			return request{}, "", false
		}
		classTag("SK-4")
		return request{library: "axios", object: v, url: key}, "", true
	case "arrow_function", "function_expression":
		q, site, ok := x.inline(file, f, key)
		if ok {
			classTag("SK-3")
		}
		return q, site, ok
	}
	return request{}, "", false
}

// through is the GET a wrapper sends for the arguments. The address must be
// the wrapper's one parameter in it, whole or behind the wrapper's prefix;
// with name set, that parameter's argument must be this name.
func (x swrFetchers) through(file string, urlScope int, target string, args []expr, name string) (request, bool) {
	w, found := x.wrappers[target]
	if !found {
		if w, found = x.forwarder(target); !found {
			return request{}, false
		}
	}
	at := -1
	for i, p := range w.params {
		if p.Name != "" && references(w.request.url, p.Name) {
			if at >= 0 {
				return request{}, false
			}
			at = i
		}
	}
	if at < 0 || at >= len(args) || name == "" && at != 0 || name != "" && (args[at].Kind != "identifier" || args[at].Name != name) {
		return request{}, false
	}
	q := x.r.applyWrapper(file, facts.ClientCall{Expression: expr{Args: args}, URLScope: urlScope}, w, target)
	return x.get(file, 0, urlScope, q, false)
}

// forwarder reads a function that hands its first parameter and its options
// parameter on whole, `(input, init) => fetch(input, init)`, as a wrapper:
// SWR gives it no options. Its fetch must be its only request.
func (x swrFetchers) forwarder(target string) (wrapper, bool) {
	kind, file, _, err := contract.ParseIdentity(target)
	if err != nil || kind != "function" || x.r.files[file].Routes == nil {
		return wrapper{}, false
	}
	d := x.r.files[file].Routes
	params := d.Parameters[target]
	var out wrapper
	for _, c := range d.Clients {
		if c.Owner != target {
			continue
		}
		q, ok := x.r.recognize(file, c)
		if !ok {
			if _, wraps := x.wrappers[x.targets[siteKey(file, c.Span)]]; wraps {
				return wrapper{}, false
			}
			continue
		}
		if out.params != nil || q.library != "fetch" || q.config.Kind != "identifier" || q.url.Kind != "identifier" || len(params) < 2 || params[0].Name != q.url.Name || params[0].Written {
			return wrapper{}, false
		}
		i := slices.IndexFunc(params, func(p facts.ClientParameter) bool { return p.Name == q.config.Name })
		if i < 1 || params[i].Written || params[i].Default.Kind != "" {
			return wrapper{}, false
		}
		for _, name := range []string{q.url.Name, q.config.Name} {
			if b, at, bound := x.r.binding(file, c.Scope, name); !bound || b.Value.Kind != "parameter" || at != d.ParameterScopes[target] {
				return wrapper{}, false
			}
		}
		q.config = expr{}
		out = wrapper{request: q, params: params, file: file, scope: c.Scope}
	}
	return out, out.params != nil
}

// get keeps a request that is certainly a GET, without its config: what the
// config says of the address is read here.
func (x swrFetchers) get(file string, scope, urlScope int, q request, direct bool) (request, bool) {
	r := x.r
	method := q.method
	switch q.library {
	case "fetch":
		method = r.fetchMethod(file, urlScope, q.config, direct)
	case "axios":
		if _, ok := property(q.config, "baseURL"); ok && !q.config.Spread() {
			return request{}, false
		}
	default:
		return request{}, false
	}
	if text, static := r.literal(file, scope, method, nil); !static || !strings.EqualFold(text, "GET") {
		return request{}, false
	}
	q.config = expr{}
	return q, true
}

// swrKey reports whether an SWR key is read: a literal or bounded const
// string, or an expression whose every evaluated value is a string or an
// empty key (at least one string).
func (r *resolver) swrKey(file string, c facts.ClientCall, k expr) bool {
	if text, literal := r.literal(file, c.Scope, k, nil); literal {
		return text != ""
	}
	ev := newEvaluation(r)
	ev.keys = true
	values := ev.expression(evaluationContext{file: file, scope: c.URLScope}, k)
	if ev.exhausted {
		return false
	}
	read := 0
	for _, v := range values {
		switch {
		case v.emptyKey():
		case v.kind == "string":
			read++
		default:
			return false
		}
	}
	return read > 0
}

// emptyKey reports a key SWR does not fetch.
func (v urlValue) emptyKey() bool {
	switch v.kind {
	case "null", "undefined", "boolean", "string":
		return v.known() && !v.truth()
	}
	return false
}

// inlineForwarder matches the head of an arrow function with two plain
// parameters, `(resource, init) =>`, the fetcher of SWR's documentation.
var inlineForwarder = regexp.MustCompile(`^(?:async\s*)?\(\s*([A-Za-z_$][A-Za-z0-9_$]*)\s*(?::\s*[^,()=]+?)?\s*,\s*([A-Za-z_$][A-Za-z0-9_$]*)\s*\??\s*(?::\s*[^,()=]+?)?\s*,?\s*\)\s*(?::\s*[^=(){}]+?)?\s*=>\s*`)

// inlineArrow matches the head of an arrow function with one plain
// parameter (an optional type annotation, an optional return type) up to
// its expression body.
var inlineArrow = regexp.MustCompile(`^(?:async\s*)?(?:([A-Za-z_$][A-Za-z0-9_$]*)|\(\s*([A-Za-z_$][A-Za-z0-9_$]*)\s*(?::\s*[^,()=]+?)?\s*\))\s*(?::\s*[^=(){}]+?)?\s*=>\s*`)

// inline proves a fetcher written in place: a function of one plain
// parameter it never writes, with one request in its text, outside any
// function nested in it: a GET of the parameter, sent directly or through a
// wrapper. It returns that request with the key as its address, and the site
// key of the call.
func (x swrFetchers) inline(file string, f, key expr) (request, string, bool) {
	r := x.r
	m := inlineArrow.FindStringSubmatch(f.Text)
	d := r.files[file].Routes
	options := ""
	if m == nil {
		if m = inlineForwarder.FindStringSubmatch(f.Text); m != nil {
			// SWR gives no second argument.
			options, m[2] = m[2], ""
		}
	}
	if m == nil || d == nil || options != "" && writesName(f.Text[len(m[0]):], options) {
		return request{}, "", false
	}
	name := m[1] + m[2]
	if body := f.Text[len(m[0]):]; writesName(body, name) {
		return request{}, "", false
	}
	end := f.Offset + len(f.Text)
	var found *facts.ClientCall
	var q request
	for i := range d.Clients {
		inner := d.Clients[i]
		if inner.Expression.Offset < f.Offset || inner.Expression.Offset >= end || inner.Expression.Kind != "call_expression" {
			continue
		}
		next, ok := r.recognize(file, inner)
		if ok {
			if next.url.Kind != "identifier" || next.url.Name != name {
				return request{}, "", false
			}
			if options != "" && next.config.Kind == "identifier" && next.config.Name == options && next.library == "fetch" {
				next.config = expr{}
			}
			next, ok = x.get(file, inner.Scope, inner.URLScope, next, true)
		} else {
			target := x.targets[siteKey(file, inner.Span)]
			if target == "" && inner.Expression.Object != nil {
				// A call outside every function has no call edge.
				target = r.functionTarget(file, inner.Scope, *inner.Expression.Object)
			}
			w, wrapped := x.wrappers[target]
			if !wrapped || !r.invokes(file, inner, w) {
				continue
			}
			next, ok = x.through(file, inner.URLScope, target, inner.Expression.Args, name)
		}
		if !ok || found != nil {
			return request{}, "", false
		}
		found, q = &d.Clients[i], next
	}
	if found == nil {
		return request{}, "", false
	}
	// The parameter must be the fetcher's own: bound as a parameter in the
	// function scope that encloses the call.
	nearest := found.Scope
	for nearest > 0 && nearest < len(d.Scopes) && !d.Scopes[nearest].Function {
		nearest = d.Scopes[nearest].Parent
	}
	b, at, bound := r.binding(file, found.Scope, name)
	if !bound || b.Value.Kind != "parameter" || at != nearest || at == 0 || d.Scopes[at].Start != f.Offset {
		return request{}, "", false
	}
	q.url = substitute(q.url, map[string]expr{name: key})
	return q, siteKey(file, found.Span), true
}

// writesName reports a text that may write a variable of that name.
func writesName(text, name string) bool {
	n := regexp.QuoteMeta(name)
	return regexp.MustCompile(`(?:^|[^\w$.])` + n + `\s*(?:=[^=>]|\+=|-=|\*=|/=|\|\|=|&&=|\?\?=|\+\+|--)|(?:\+\+|--)\s*` + n + `\b|[\[{,]\s*` + n + `\s*[\]},][^=;]*=[^=>]`).MatchString(text)
}

// functionIdentity resolves a name in scope to a function declaration:
// an import through the shared resolver, else a module-level function of
// the file. A name bound in an inner scope is not resolved.
func (r *resolver) functionIdentity(file string, scope int, name string) string {
	b, at, bound := r.binding(file, scope, name)
	if !bound {
		return ""
	}
	if b.Module != "" {
		identity := r.modules.ImportBinding(file, b.Module, b.Export, "").Identity
		if kind, _, _, err := contract.ParseIdentity(identity); err == nil && kind == "function" {
			return identity
		}
		return ""
	}
	if at != 0 {
		return ""
	}
	for _, n := range r.files[file].Nodes {
		if n.Kind == "function" && n.QualifiedName == name {
			return n.Identity
		}
	}
	return ""
}

// swrUnread is the diagnostic counting an SWR call row NX-L2 does not read.
func swrUnread(file string, s contract.Span) contract.Diagnostic {
	routes.NextTag("D")
	return contract.Diagnostic{Type: "diagnostic", File: file, Severity: "info", Code: "swr_call_unread", Message: fmt.Sprintf("useSWR at %d:%d: key or fetcher not read (row NX-L2)", s.StartLine, s.StartColumn)}
}

// nextTag reports a Next.js contract row (routes.NextContract); a local
// name, since LinkWithRoot's parameter shadows the routes package.
func nextTag(row string) { routes.NextTag(row) }
