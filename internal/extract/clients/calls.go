package clients

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/routes"
	"github.com/graphvein/graphvein/internal/generated"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/testscope"
)

type request struct {
	angular     angularBase
	library     string
	url, method expr
	object      object
	config      expr
	wrapper     string
	// swr marks a request made through an SWR hook (row NX-L2): library
	// keeps the transport (fetch or axios) for URL and base rules, and the
	// client call node reports library swr.
	swr bool
	// keyScope is the URL scope of an SWR key that a function gives, pending
	// an SWR key that is not read in its own function, handed a request whose
	// address a caller gives (rows HP-1 to HP-U).
	keyScope        int
	pending, handed bool
	// inline is the site of an inline SWR fetcher's own request.
	inline string
	// reported is the library a node reports when it differs from the
	// transport whose rules read the call (undici's and node-fetch's
	// fetch follow the fetch rules, rows OB-TS3 and OB-TS4).
	reported string
	// pageOrigin marks a URL alternative built against the page's own
	// location (row QM-3 of the client-url-incremental contract): no
	// axios, hey-api or Angular base applies to it.
	pageOrigin bool
	// unreadAddress marks a request whose address an interceptor writes in a
	// way that is not decided for it (row IW-U).
	unreadAddress bool
	// options are the entries that may give its config a base address, when
	// that is no literal without a spread (row KC-7).
	options []optionStep
	// class marks a request made through a class: on a field that holds the
	// client, or by a method of one (rows KC-1, KC-3 and KC-4).
	class bool
	// unread are the places a wrapper object the request goes through is
	// not followed at (row AX-U1).
	unread []unreadPlaces
	// returned marks a call of the function that wrapper returns (row RF-2).
	returned bool
	// effect is a request of Effect's HTTP client.
	effect *EffectRequest
}

func defaultMethod() expr { return expr{Kind: "literal", Name: "GET", Text: "GET"} }
func configMethod(config expr) expr {
	if config.Kind == "" {
		return defaultMethod()
	}
	if config.Kind != "object" {
		return expr{Kind: "dynamic", Text: config.Text}
	}
	if v, ok := property(config, "method"); ok {
		return v
	}
	return defaultMethod()
}
func arg(args []expr, i int) expr {
	if i < len(args) {
		return args[i]
	}
	return expr{}
}

func (r *resolver) recognize(file string, c facts.ClientCall) (request, bool) {
	if q, ok := r.heyRequest(file, c); ok {
		return q, true
	}
	if q, ok := r.angularRequest(file, c); ok {
		return q, true
	}
	if q, ok := r.effectRequest(file, c); ok {
		return q, true
	}
	e := c.Expression
	if e.Object == nil {
		return request{}, false
	}
	f := *e.Object
	fetch := false
	if f.Kind == "identifier" && f.Name == "fetch" {
		_, _, bound := r.binding(file, c.Scope, "fetch")
		fetch = !bound
		for _, n := range r.files[file].Nodes {
			if n.QualifiedName == "fetch" {
				fetch = false
			}
		}
	}
	if f.Kind == "member_expression" && f.Name == "fetch" && f.Object != nil && f.Object.Kind == "identifier" {
		name := f.Object.Name
		_, _, bound := r.binding(file, c.Scope, name)
		fetch = !bound && (name == "window" || name == "globalThis" || name == "self")
	}
	if fetch {
		return request{library: "fetch", url: arg(e.Args, 0), method: configMethod(arg(e.Args, 1)), config: arg(e.Args, 1)}, true
	}
	if q, ok := r.nodeRequest(file, c); ok {
		return q, true
	}
	receiver := f
	verb := ""
	if f.Kind == "member_expression" && f.Object != nil {
		receiver = *f.Object
		verb = f.Name
	}
	v := r.resolve(file, c.Scope, receiver, 0, nil)
	if !isAxios(v) {
		return request{}, false
	}
	if r.methodsWritten[objectKey(v)] {
		// A request member of this object is replaced (row AX-G2).
		woTag("AX-G2")
		return request{}, false
	}
	q := request{library: "axios", object: v, class: receiver.Kind == "member_expression" && receiver.Object != nil && r.throughField(file, c.Scope, receiver)}
	switch verb {
	case "get", "delete", "head", "options", "post", "put", "patch", "postForm", "putForm", "patchForm":
		q.url = arg(e.Args, 0)
		i := 1
		if strings.HasPrefix(verb, "post") || strings.HasPrefix(verb, "put") || strings.HasPrefix(verb, "patch") {
			i = 2
		}
		q.config = arg(e.Args, i)
		q.method = expr{Kind: "literal", Name: strings.ToUpper(strings.TrimSuffix(verb, "Form"))}
	case "request", "":
		q.config = arg(e.Args, 0)
		if verb == "" && len(e.Args) > 0 && e.Args[0].Kind != "object" {
			// A literal/const first argument or a second config is the URL form.
			_, literal := r.literal(file, c.Scope, e.Args[0], nil)
			if literal || len(e.Args) > 1 || e.Args[0].Kind == "template_string" || e.Args[0].Kind == "binary_expression" {
				q.url = e.Args[0]
				q.config = arg(e.Args, 1)
			}
		}
		if q.url.Kind == "" {
			url, ok := property(q.config, "url")
			if q.config.Spread() {
				url, ok = r.requestOption(file, c.Scope, q.config, "url")
			}
			if ok {
				q.url = url
			} else {
				q.url = expr{Kind: "dynamic", Text: q.config.Text}
			}
		}
		q.method = configMethod(q.config)
		if q.config.Spread() {
			// Row KC-7: the last entry that may give the method.
			if method, ok := r.requestOption(file, c.Scope, q.config, "method"); ok {
				q.method = method
			}
		}
	default:
		return request{}, false
	}
	if q.config.Kind != "object" || q.config.Spread() {
		site := siteKey(file, c.Span)
		steps, ok := r.callOptions[site]
		if !ok {
			steps = r.options(file, c.Scope, q.config, "baseURL", 0)
			if r.callOptions == nil {
				r.callOptions = map[string][]optionStep{}
			}
			r.callOptions[site] = steps
		}
		q.options = steps
	}
	return q, true
}

type wrapper struct {
	request request
	params  []facts.ClientParameter
	depth   int
	// file and scope locate the wrapper's request site, so an invocation
	// can be checked to see the wrapper's own binding (row LF-3).
	file  string
	scope int
	// around is the number of params that belong to the function around the
	// one that sends the request (row RF-2); 0 where a function sends it
	// for its own callers.
	around int
	// site is the request's own place.
	site string
}

// invokes reports whether call, whose resolved callee is w, reaches w
// through w's own binding (row LF-3). A call through a plain identifier in
// the wrapper's file must resolve, in its lexical scopes, to the binding
// that declares the wrapper: a destructured or parameter binding of the
// same name shadows it, and a function declared inside another function is
// not visible outside it, although its identity does not say so. Member
// calls and calls from other files keep the resolved callee.
func (r *resolver) invokes(file string, call facts.ClientCall, w wrapper) bool {
	callee := call.Expression.Object
	if callee == nil || callee.Kind != "identifier" || file != w.file {
		linkTag("LF-U")
		return true
	}
	_, declared, ok := r.binding(w.file, w.scope, callee.Name)
	if !ok {
		linkTag("LF-U")
		return true
	}
	_, at, bound := r.binding(file, call.Scope, callee.Name)
	if bound && at == declared {
		linkTag("LF-U")
		return true
	}
	linkTag("LF-3")
	return false
}

func substitute(e expr, values map[string]expr) expr {
	return substituteValue(e, values, false)
}

func substituteValue(e expr, values map[string]expr, fetch bool) expr {
	if e.Kind == "identifier" {
		if v, ok := values[e.Name]; ok {
			return v
		}
	}
	if e.Object != nil {
		v := substituteValue(*e.Object, values, fetch)
		e.Object = &v
	}
	if e.Kind == "forwarded_options" && e.Object != nil && (e.Object.Kind == "object" || e.Object.Kind == "" || e.Object.Kind == "forwarded_options" || e.Object.Kind == "fetch_null" || e.Object.Kind == "fetch_undefined") {
		return *e.Object
	}
	if e.Kind == "member_expression" && e.Object != nil && e.Object.Kind == "object" {
		if fetch && e.Name == "method" {
			return expr{Kind: "fetch_options_method", Object: e.Object, Text: e.Text}
		}
		if v, ok := property(*e.Object, e.Name); ok {
			return v
		}
		return expr{}
	}
	e.SetParts(append([]expr(nil), e.Parts()...))
	for i := range e.Parts() {
		e.Parts()[i] = substituteValue(e.Parts()[i], values, fetch)
	}
	if e.Properties() != nil {
		p := map[string]expr{}
		for k, v := range e.Properties() {
			p[k] = substituteValue(v, values, fetch)
		}
		e.SetProperties(p)
	}
	e.SetKeywords(append([]facts.RouteKeyword(nil), e.Keywords()...))
	for i := range e.Keywords() {
		e.Keywords()[i].Value = substituteValue(e.Keywords()[i].Value, values, fetch)
	}
	if e.Kind == "binary_expression" && len(e.Parts()) == 2 && (e.Operator() == "??" || e.Operator() == "||") {
		if e.Parts()[0].Kind == "literal" {
			if e.Operator() == "||" && e.Parts()[0].Name == "" {
				return e.Parts()[1]
			}
			return e.Parts()[0]
		}
		if e.Parts()[0].Kind == "" || e.Parts()[0].Kind == "null" {
			return e.Parts()[1]
		}
	}
	return e
}
func (w wrapper) apply(args []expr, identity string) request {
	values := map[string]expr{}
	for i, p := range w.params {
		v := arg(args, i)
		defaulted := false
		if v.Kind == "" || w.request.library == "fetch" && v.Kind == "undefined" {
			v = p.Default
			defaulted = true
		}
		provenEmptyDefault := defaulted && (v.Kind == "fetch_null" || v.Kind == "fetch_undefined")
		if w.request.library == "fetch" && spreadReferences(w.request.config, p.Name) && v.Kind != "object" && v.Kind != "" && !provenEmptyDefault {
			copy := v
			v = expr{Kind: "forwarded_options", Object: &copy, Text: copy.Text}
		}
		values[p.Name] = v
	}
	q := w.request
	q.url = substitute(q.url, values)
	q.method = substitute(q.method, values)
	q.config = substituteValue(q.config, values, q.library == "fetch")
	q.wrapper = identity
	return q
}
func (r *resolver) wrapperShape(file string, c facts.ClientCall, q request, params []facts.ClientParameter) bool {
	return r.handsOnParameter(file, c, q, params, r.files[file].Routes.ParameterScopes[c.Owner], nil)
}

// handsOnParameter reports a request whose address ends in a parameter of the
// function with the route scope own. base are the parameters of the function
// that returns it (row RF-2), which may stand before that parameter.
func (r *resolver) handsOnParameter(file string, c facts.ClientCall, q request, params []facts.ClientParameter, own int, base []facts.ClientParameter) bool {
	if q.library == "fetch" && q.config.Kind == "identifier" {
		// Rows DO-2 to DO-4: an init object the wrapper builds.
		if object, ok := r.destructuredInit(file, c, q.config, params); ok {
			q.config = object
		}
	}
	// Row PW-C1 (T082): a wrapper forwards its parameters unchanged, so a
	// request that reads a parameter the wrapper may write is no wrapper.
	written := map[string]bool{}
	for _, p := range params {
		if p.Written {
			written[p.Name] = true
		}
	}
	if len(written) > 0 && (readsName(q.url, written) || readsName(q.method, written) || readsName(q.config, written)) {
		typescript.ParameterWriteTag("PW-C1")
		return false
	}
	parameter := func(e expr) bool {
		if e.Kind == "forwarded_options" && e.Object != nil {
			e = *e.Object
		}
		if e.Kind != "identifier" {
			return false
		}
		for _, p := range params {
			if p.Name == e.Name && p.Name != "" {
				binding, at, ok := r.binding(file, c.Scope, e.Name)
				return ok && binding.Value.Kind == "parameter" && at == own
			}
		}
		return false
	}
	// around reports a parameter of the function that returns the one with
	// the scope own.
	around := func(e expr) bool {
		if e.Kind != "identifier" || !slices.ContainsFunc(base, func(p facts.ClientParameter) bool { return p.Name == e.Name }) {
			return false
		}
		binding, at, ok := r.binding(file, c.Scope, e.Name)
		return ok && binding.Value.Kind == "parameter" && at == r.files[file].Routes.ParameterScopes[c.Owner]
	}
	// starts reports a piece an address may start with: (fetch) a base
	// address, or (row RF-2) such a parameter.
	starts := func(e expr) bool {
		return q.library == "fetch" && r.basePiece(file, c.Scope, e) || around(e)
	}
	pieces := r.pieces(file, c.Scope, q.url)
	if len(pieces) == 0 {
		return false
	}
	// prefix reports whether the pieces before k are literal or (fetch, at
	// the start) a base.
	prefix := func(k int) bool {
		for i, p := range pieces[:k] {
			if !p.literal && !(i == 0 && starts(p.expression)) {
				return false
			}
		}
		return true
	}
	// at is the URL parameter's piece: the last piece, or (row QM-5) the
	// first piece when the URL is the parameter followed by literal text
	// starting with `?` (a parameter after a literal prefix is a resource
	// path, which stays the request it was).
	at := len(pieces) - 1
	if !parameter(pieces[at].expression) || !prefix(at) {
		if len(pieces) > 1 && !pieces[0].literal && parameter(pieces[0].expression) && pieces[1].literal && strings.HasPrefix(pieces[1].text, "?") {
			incrementalTag("QM-5")
			at = 0
		} else if !parameter(pieces[at].expression) {
			incrementalTag("QM-D")
			return false
		}
	}
	if r.resourcePiece(q, c.Owner, slices.IndexFunc(params, func(p facts.ClientParameter) bool { return p.Name == pieces[at].expression.Name }), pieces[:at]) {
		classTag("KC-1")
		return false
	}
	for _, p := range pieces {
		if len(written) > 0 && readsName(p.expression, written) {
			typescript.ParameterWriteTag("PW-C1")
			return false
		}
	}
	if q.wrapper != "" && len(pieces) > 1 && (pieces[0].expression.Kind == "environment_base" || pieces[0].expression.Kind == classBaseKind) {
		// For newly admitted environment wrappers, propagate only whole URL
		// parameters. A resource helper composing an ID into a path remains a
		// request intent; treating it as a transport would hide its route edge.
		forwarded := false
		for _, argument := range c.Expression.Args {
			forwarded = forwarded || parameter(argument) && argument.Name == pieces[at].expression.Name
		}
		if !forwarded {
			return false
		}
	}
	for i, p := range pieces[:at] {
		if !p.literal && !(i == 0 && starts(p.expression)) {
			return false
		}
	}
	var method func(expr) bool
	method = func(e expr) bool {
		if _, ok := r.literal(file, c.Scope, e, nil); ok {
			return true
		}
		if parameter(e) || around(e) {
			return true
		}
		if e.Kind == "undefined" {
			values := newEvaluation(r).expression(evaluationContext{file: file, scope: c.URLScope}, e)
			return len(values) == 1 && values[0].kind == "undefined"
		}
		if e.Kind == "member_expression" && e.Name == "method" && e.Object != nil && parameter(*e.Object) {
			return true
		}
		if e.Kind == "pattern_property" && e.Object != nil && parameter(*e.Object) {
			// Row DO-1: the options parameter's destructured method, with
			// a literal default or none.
			if len(e.Parts()) == 0 {
				return true
			}
			_, ok := r.literal(file, c.Scope, e.Parts()[0], nil)
			return ok
		}
		return e.Kind == "binary_expression" && len(e.Parts()) == 2 && (e.Operator() == "??" || e.Operator() == "||") && method(e.Parts()[0]) && e.Parts()[1].Kind == "literal"
	}
	if q.library == "fetch" && q.config.Kind == "object" {
		for _, entry := range q.config.Keywords() {
			if entry.Value.Kind == "spread_element" {
				// A spread is evaluated per invocation, including unknown
				// sources. Recognition must not turn that uncertainty into GET
				// or discard the invocation node altogether.
				return true
			}
		}
		if q.wrapper != "" && r.fetchInitRead(file, c.URLScope, q.config, false, false).Kind == "literal" {
			return true
		}
		return method(configMethod(q.config))
	}
	return method(q.method)
}

// Link recognizes calls using the same module inventory and existing callable edges.
// Configuration and current route paths are applied here, never in cached syntax.
func Link(files map[string]facts.Facts, modules *typescript.ModuleResolver, routes []contract.Node, callEdges []contract.Edge, basePaths map[string]string, scopeRules ...testscope.Rules) ([]contract.Node, []contract.Edge) {
	nodes, edges, _ := LinkWithSources(files, modules, routes, callEdges, basePaths, nil, scopeRules...)
	return nodes, edges
}

// LinkWithSources rereads Angular application metadata on cache replay.
func LinkWithSources(files map[string]facts.Facts, modules *typescript.ModuleResolver, routes []contract.Node, callEdges []contract.Edge, basePaths map[string]string, sources map[string][]byte, scopeRules ...testscope.Rules) ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
	return LinkWithRoot(files, modules, routes, callEdges, Options{BasePaths: basePaths}, sources, "", scopeRules...)
}

// Options are the graphvein.yaml clients settings the link pass applies.
type Options struct {
	// BasePaths supplies explicit bases where source syntax cannot.
	BasePaths map[string]string
	// LinkGeneratedOutput links the client calls of committed bundler
	// output too (ADR 0085's opt-in): by default they are not linked.
	LinkGeneratedOutput bool
	// Wrappers are graphvein.yaml's clients.wrappers declarations (ADR
	// 0097), WrapperProblems its ignored entries.
	Wrappers        []config.ClientWrapper
	WrapperProblems []config.WrapperProblem
	// EnvBases are graphvein.yaml's clients.env_bases declarations (ADR
	// 0108).
	EnvBases []config.EnvBase
	// GoPrograms are the main package directories whose build holds each
	// Go file (golang.Programs), for row LF-4.
	GoPrograms map[string][]string
	// UnreadRoutes are the patterns and mounts of the program's own code that
	// are not read (row LF-4).
	UnreadRoutes []routes.UnreadRoute
	// Unparsed are the files the indexer did not parse: over the size limit,
	// or a failure.
	Unparsed map[string]bool
	// Bridges are the `renders` and `passes_function` edges: which component
	// an element shows, and the functions handed on as a value (rows HP-3
	// and HP-U).
	Bridges []contract.Edge
	// Effect are the requests of Effect's HTTP client, by SiteKey.
	Effect map[string]EffectRequest
}

// LinkWithRoot permits one output-directory stat when scanner visibility alone
// cannot distinguish absent generated output from excluded generated output.
func LinkWithRoot(files map[string]facts.Facts, modules *typescript.ModuleResolver, routes []contract.Node, callEdges []contract.Edge, options Options, sources map[string][]byte, root string, scopeRules ...testscope.Rules) ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
	basePaths := options.BasePaths
	envBases := envBaseIndex(options.EnvBases)
	rules := testscope.Rules{}
	if len(scopeRules) > 0 {
		rules = scopeRules[0]
	}
	r := resolver{files: files, modules: modules, defaults: map[string][]baseAssignment{}, memo: map[string]memoValue{}, sources: sources, woRules: rules, texts: newSourceTexts(), unparsed: options.Unparsed, effects: options.Effect}
	parser := parse.NewSession(parse.Options{})
	defer parser.Close()
	r.syntax = newSyntaxCache(parser)
	r.setupNextEnv(sources, root, rules)
	diagnostics := r.setupAngular(sources, rules)
	diagnostics = append(diagnostics, r.setupHeyAPI(sources, rules, root)...)
	// Index supporting call evidence by site. No new callable inference is introduced.
	targets := map[string]string{}
	// allTargets adds the sites whose call edge holds under an assumption
	// (rows MA-3, WS-3 and WS-4 of docs/lang/typescript-structure.md). No
	// wrapper invocation is read there, since its link would have to carry
	// the assumption; row CP-12, which only removes links, reads them.
	allTargets := map[string]string{}
	for _, e := range callEdges {
		// `new X()` sends nothing itself: only a function is a wrapper.
		if e.Kind == "calls" && !strings.HasPrefix(e.Target, "class:") {
			for _, v := range e.Evidence {
				allTargets[siteKey(v.File, v.Span)] = e.Target
				if e.Provenance != "inferred" {
					targets[siteKey(v.File, v.Span)] = e.Target
				}
			}
		}
	}
	// Row KC-3: a method that a class below declares again may not be the one
	// that runs. Such a call is no invocation; row CP-12 still reads it.
	replaced := r.replacedTargets(allTargets)
	// A function declaration whose name is assigned again may not run either.
	maps.Copy(replaced, r.assignedTargets(targets))
	for site := range replaced {
		delete(targets, site)
	}
	methods := map[string]bool{}
	for _, file := range facts.Paths(files) {
		if d := files[file].Routes; d != nil {
			for _, c := range d.Clients {
				if target := r.angularTarget(file, c); target != "" {
					targets[siteKey(file, c.Span)] = target
					allTargets[siteKey(file, c.Span)] = target
				}
			}
		}
	}
	// Rows KC-3 and KC-4: the methods of client classes.
	for _, file := range facts.Paths(files) {
		if d := files[file].Routes; d != nil {
			for _, c := range d.Clients {
				site := siteKey(file, c.Span)
				if targets[site] != "" || allTargets[site] != "" {
					continue
				}
				if target := r.methodTarget(file, c); target != "" {
					targets[site], allTargets[site] = target, target
					methods[site] = true
				}
			}
		}
	}
	r.classTargets = maps.Clone(allTargets)
	for site := range replaced {
		delete(r.classTargets, site)
	}
	// While the defaults writes are collected the audit is not complete:
	// an extended instance (row AX-O-1) is not read as a receiver here.
	r.collectingDefaults = true
	for _, file := range facts.Paths(files) {
		if d := files[file].Routes; d != nil {
			for _, a := range d.Defaults {
				v := r.resolve(file, a.Scope, a.Receiver, 0, nil)
				if isAxios(v) {
					key := objectKey(v)
					text, ok := r.literal(file, a.Scope, a.Value, nil)
					kind := "unresolved"
					if ok {
						kind = "literal"
						if a.Value.Kind != "literal" {
							kind = "constant"
						}
					}
					r.defaults[key] = append(r.defaults[key], baseAssignment{text, kind, compact(a.Value.Text), &baseSource{file: file, scope: a.Scope, value: a.Value}})
					// The audit admits this write (axios_audit.go).
					if r.defaultsWriteEnds == nil {
						r.defaultsWriteEnds = map[string]map[int]bool{}
					}
					if r.defaultsWriteEnds[file] == nil {
						r.defaultsWriteEnds[file] = map[int]bool{}
					}
					r.defaultsWriteEnds[file][a.Receiver.Offset+len(a.Receiver.Text)] = true
				}
			}
		}
	}
	r.collectingDefaults = false
	r.setupApplications(routes)
	wrappers := map[string]wrapper{}
	// Row WO-1: member calls of a module's default wrapper object.
	r.woRules = rules
	r.collectMethodWrites(rules)
	objectTargets := r.wrapperObjectTargets(targets, rules)
	requests := map[string]request{}
	for depth := 1; depth <= 3; depth++ {
		pending := map[string]wrapper{}
		invalid := map[string]bool{}
		for _, file := range facts.Paths(files) {
			d := files[file].Routes
			if d == nil {
				continue
			}
			for _, c := range d.Clients {
				q, ok := r.recognize(file, c)
				if !ok {
					target := targets[siteKey(file, c.Span)]
					if t, object := objectTargets[siteKey(file, c.Span)]; object {
						if w, found := wrappers[t]; found && w.depth < depth && r.wrapperObjectTransport(w) {
							woTag("WO-1")
							target = t
						}
					}
					if w, found := wrappers[target]; found && w.depth < depth && r.invokes(file, c, w) {
						q = r.applyWrapper(file, c, w, target)
						q.class = q.class || methods[siteKey(file, c.Span)]
						if u, unread := r.woUnread[siteKey(file, c.Span)]; unread && target == objectTargets[siteKey(file, c.Span)] {
							q.unread = append(append([]unreadPlaces(nil), q.unread...), u)
						}
						ok = true
					}
				}
				if !ok {
					// Row RF-2: `f(base)(path)`.
					if inner, target, found := r.returnedCall(file, c, targets); found {
						if w, found := wrappers[returnedBy(target)]; found && w.depth < depth && r.invokes(file, inner, w) {
							returnedTag("RF-2")
							q = r.applyReturned(file, c, inner, w, target)
							ok = true
						}
					}
				}
				if !ok {
					continue
				}
				params, has := d.Parameters[c.Owner]
				if has && len(d.Classes) > 0 {
					q.url = r.fieldPrefix(file, c.Scope, q.url)
				}
				requests[siteKey(file, c.Span)] = q
				if !has {
					continue
				}
				owner, around := c.Owner, 0
				if !r.wrapperShape(file, c, q, params) {
					// Row RF-2: the request takes its path from the function
					// that this one returns.
					f, returns := d.Returned[c.Owner]
					if !returns || !r.handsOnParameter(file, c, q, slices.Concat(params, f.Parameters), f.Scope, params) {
						continue
					}
					params, owner, around = slices.Concat(params, f.Parameters), returnedBy(c.Owner), len(params)
				}
				params = append([]facts.ClientParameter(nil), params...)
				if _, exists := wrappers[owner]; exists {
					continue
				}
				if _, exists := pending[owner]; exists {
					invalid[owner] = true
				}
				q.url = r.freeze(file, c.Scope, q.url)
				q.method = r.freeze(file, c.Scope, q.method)
				if q.library == "fetch" && q.config.Kind == "identifier" {
					// Rows DO-2 to DO-4, as wrapperShape read them.
					if object, ok := r.destructuredInit(file, c, q.config, params); ok {
						q.config = object
					}
				}
				if q.library == "fetch" {
					q.url = r.freezeEnvironmentBase(file, c.Scope, q.url)
					q.config = r.freezeFetchConfig(file, c.URLScope, q.config, params)
					defaultScope := c.URLScope
					for defaultScope > 0 && !d.URLScopes[defaultScope].Function {
						defaultScope = d.URLScopes[defaultScope].Parent
					}
					if defaultScope > 0 {
						defaultScope = d.URLScopes[defaultScope].Parent
					}
					// Initializers run before body declarations exist. Parameters
					// cannot be proven here, including earlier parameters.
					defaultEnv := &environment{values: map[string]localValue{}}
					for _, p := range params {
						defaultEnv.values[p.Name] = localValue{values: valueSet{unknownValue(expr{Kind: "identifier", Name: p.Name})}}
					}
					defaultContext := evaluationContext{file: file, scope: defaultScope, env: defaultEnv}
					for i := range params {
						params[i].Default = r.freezeFetchDefault(defaultContext, params[i].Default)
					}
				}
				pending[owner] = wrapper{request: q, params: params, depth: depth, file: file, scope: c.Scope, around: around, site: siteKey(file, c.Span)}
			}
		}
		for identity, w := range pending {
			if !invalid[identity] {
				wrappers[identity] = w
			}
		}
	}
	// The call sites of every function, for row CP-12.
	sites := siteIndex(files, allTargets)
	returnedRead := r.returnedRead(requests, wrappers, sites, targets)
	declared, declaredDiagnostics := r.declaredWrappers(options, wrappers)
	diagnostics = append(diagnostics, declaredDiagnostics...)
	var nodes []contract.Node
	var edges []contract.Edge
	diagnostics = append(diagnostics, r.heyOverrides(requests)...)
	duplicates := map[string]int{}
	match := r.withNextBases(newMatcher(routes, routesProof(files, modules, routes)).withNextOrigins(nextOrigins(sources)))
	// Row LF-4: the calls an open route of another program takes or ties
	// are linked again once every other call has been.
	program := newPrograms(routes, sources, options.GoPrograms, options.UnreadRoutes)
	match = match.withOwnServers(program)
	var unplaced []func(talks talkers)
	// SWR hooks first (rows NX-L2 and SK-1 to SK-U): an inline fetcher's own
	// request, also a provider's in another file, is the transport of the
	// hook calls, like a wrapper's.
	swrRequests, pendingSWR := map[string]request{}, map[string]request{}
	inlineFetches := map[string]bool{}
	unreadSWR := map[string]contract.Diagnostic{}
	var unreadSites []string
	for _, file := range facts.Paths(files) {
		if files[file].Routes == nil {
			continue
		}
		for _, c := range files[file].Routes.Clients {
			site := siteKey(file, c.Span)
			if _, ok := requests[site]; ok {
				continue
			}
			if _, found := wrappers[targets[site]]; found {
				continue
			}
			q, inline, unread, ok := r.swrRequest(file, c, wrappers, targets)
			if unread {
				unreadSWR[site] = swrUnread(file, c.Span)
				unreadSites = append(unreadSites, site)
			}
			if !ok {
				continue
			}
			if q.pending {
				q.inline = inline
				pendingSWR[site] = q
				continue
			}
			nextTag("NX-L2")
			swrRequests[site] = q
			if inline != "" {
				inlineFetches[inline] = true
			}
		}
	}
	// Rows HP-1 to HP-U: paths handed to a function, a hook or a component.
	answered := func(s handedStep, x *handedReader) bool {
		// A route answers the request as the function writes it.
		var attrs map[string]any
		var ev *evaluation
		if s.next != nil {
			got := x.reading(&handedCall{file: s.file, call: s.call, helper: s.next})
			attrs, ev = r.addressAttributes(s.file, s.call.Scope, s.call.URLScope, got.request, got.method, got.static, basePaths, got.ev, got.values)
		} else {
			q := s.request
			if q.library == "fetch" && !q.swr {
				q.method = r.fetchMethod(s.file, s.call.URLScope, q.config, q.wrapper == "")
			}
			method, static := r.literal(s.file, s.call.Scope, q.method, nil)
			if q.keyScope > 0 {
				s.call.URLScope = q.keyScope
			}
			attrs, ev = r.pathAttributes(s.file, s.call.Scope, s.call.URLScope, q, strings.ToUpper(method), static, basePaths)
		}
		applyEnvBase(attrs, ev, envBases)
		return len(match.linkPathsChecked("", s.file, s.call.Span, attrs, ev, nil)) > 0
	}
	handed := r.handedPathsOf(requests, swrRequests, pendingSWR, wrappers, declared, targets, options.Bridges, answered)
	// declaredTargets adds the calls outside functions and the elements, for
	// the declared functions alone.
	declaredElements := map[string][]facts.ClientCall{}
	declaredTargets := targets
	if len(declared) > 0 {
		declaredTargets = handed.reader.withModuleCalls(targets)
		declaredElements = r.declaredElements(declared, declaredTargets, options.Bridges)
	}
	// shown are the calls the source reads through a declared function by
	// itself: they keep that reading (row UD-R3).
	shown := map[string]*handedReading{}
	shownInner := map[string]bool{}
	if len(declared) > 0 {
		source := r.handedPathsOf(requests, swrRequests, pendingSWR, wrappers, nil, targets, options.Bridges, answered)
		open := map[string]bool{}
		for _, site := range slices.Sorted(maps.Keys(source.calls)) {
			call := source.calls[site]
			if handed.calls[site] != nil {
				continue
			}
			if reading := source.reader.reading(call); reading.proves() {
				udTag("UD-R3")
				shown[site] = reading
				if call.call.Expression.Kind == "jsx_element" && declared[declaredTargets[site]].identity == "" {
					handed.elements[call.file] = append(handed.elements[call.file], call.call)
				}
			}
		}
		for site, target := range declaredTargets {
			open[target] = open[target] || shown[site] == nil
		}
		for _, file := range facts.Paths(files) {
			if d := files[file].Routes; d != nil {
				for _, c := range d.Clients {
					site := siteKey(file, c.Span)
					if _, own := declared[c.Owner]; own && source.inner[site] && !open[c.Owner] {
						shownInner[site] = true
					}
				}
			}
		}
	}
	// declaredAt is the declaration a call or element rests on. An entry with
	// one of the older forms reads the calls it always read (row UD-I1).
	declaredAt := func(site string) (declaredWrapper, bool) {
		w, found := declared[declaredTargets[site]]
		return w, found && (w.handedOver() || targets[site] != "")
	}
	for site, q := range pendingSWR {
		if handed.inner[site] {
			delete(unreadSWR, site)
			inlineFetches[q.inline] = q.inline != ""
		}
	}
	for _, site := range unreadSites {
		if d, ok := unreadSWR[site]; ok {
			diagnostics = append(diagnostics, d)
		}
	}
	// open are the calls whose address or method no row reads (row SO-28).
	var open []dynamicCall
	// behind are the calls a route behind a named value may answer, to be
	// linked again without such routes (row UP-24).
	behind := map[string]func(m matcher, talks talkers){}
	for _, file := range facts.Paths(files) {
		d := files[file].Routes
		if d == nil {
			continue
		}
		// Committed bundler output (ADR 0085): its calls are recorded
		// but not linked, unless graphvein.yaml opts in.
		var bundle *generated.BundleMarker
		if !options.LinkGeneratedOutput {
			bundle = generated.Marker(file, sources[file])
		}
		bundleCalls := 0
		calls := append(slices.Clone(d.Clients), handed.elements[file]...)
		calls = append(calls, declaredElements[file]...)
		sort.SliceStable(calls, func(i, j int) bool {
			a, b := calls[i].Span, calls[j].Span
			if a.StartLine != b.StartLine {
				return a.StartLine < b.StartLine
			}
			if a.StartColumn != b.StartColumn {
				return a.StartColumn < b.StartColumn
			}
			if a.EndLine != b.EndLine {
				return a.EndLine < b.EndLine
			}
			return a.EndColumn < b.EndColumn
		})
		for _, c := range calls {
			q, ok := requests[siteKey(file, c.Span)]
			if !ok {
				if w, found := wrappers[targets[siteKey(file, c.Span)]]; found && r.invokes(file, c, w) {
					q = r.applyWrapper(file, c, w, targets[siteKey(file, c.Span)])
					ok = true
				}
			}
			if !ok {
				q, ok = swrRequests[siteKey(file, c.Span)]
			}
			if !ok && handed.inner[siteKey(file, c.Span)] {
				q, ok = pendingSWR[siteKey(file, c.Span)]
			}
			var given *handedReading
			if !ok {
				if call := handed.calls[siteKey(file, c.Span)]; call != nil {
					given = handed.reader.reading(call)
					q, ok = given.request, true
				} else if reading := shown[siteKey(file, c.Span)]; reading != nil {
					given = reading
					q, ok = given.request, true
				}
			}
			var declaredFrom *declaredWrapper
			if !ok {
				w, found := declaredAt(siteKey(file, c.Span))
				element := c.Expression.Kind == "jsx_element"
				switch {
				case !found || element != (w.decl.URL.Attribute != "") || !element && !r.invokes(file, c, wrapper{file: w.file}):
				case w.handedOver():
					if given, ok = handed.reader.declaredReading(file, c, w); !ok {
						continue
					}
					q, declaredFrom = given.request, &w
				default:
					q = r.declaredRequest(file, c, w)
					declaredFrom = &w
					ok = true
				}
			}
			if !ok {
				if len(declared) > 0 {
					udTag("UD-U")
				}
				continue
			}
			if _, inner := declared[c.Owner]; inner {
				// Row UD-L2: a declared function's own request keeps its
				// node and status; the declaration proves nothing about it.
				udTag("UD-L2")
			}
			// initMethod is the method the init gives, which recognises a
			// wrapper; row FI-19 (T111 Revision 4) may refuse its default
			// GET for the call's own input, which a wrapper's invocations
			// substitute.
			initMethod := q.method
			if q.library == "fetch" && !q.swr && given == nil {
				// An SWR request is a proven GET of its key.
				direct := q.wrapper == ""
				initMethod = r.fetchMethod(file, c.URLScope, q.config, direct)
				q.method = r.fetchInputMethod(file, c.URLScope, q.url, q.config, direct, initMethod)
			}
			method, static := r.literal(file, c.Scope, q.method, nil)
			if static && q.library != "fetch" && q.library != declaredLibrary {
				method = strings.ToUpper(method)
			} else if !static {
				method = "DYNAMIC"
			}
			if given != nil {
				method, static = given.method, given.static
			}
			urlText := compact(q.url.Text)
			// Wrapper-derived identities use the actual call-site URL argument text.
			if q.wrapper != "" {
				w := wrappers[q.wrapper]
				if q.returned {
					w = wrappers[returnedBy(q.wrapper)]
				}
				for i, p := range w.params[w.around:] {
					if references(w.request.url, p.Name) {
						urlText = compact(arg(c.Expression.Args, i).Text)
						break
					}
				}
			}
			name := method + " " + urlText
			qualified := facts.Join(c.OwnerName, name)
			key := file + "#" + qualified
			duplicates[key]++
			if duplicates[key] > 1 {
				qualified += fmt.Sprintf("@%d", duplicates[key])
			}
			identity := facts.ID("client_call", file, qualified)
			// read gives the call's attributes under clients.base_paths.
			read := func(basePaths map[string]string) (map[string]any, *evaluation) {
				var attrs map[string]any
				var evaluation *evaluation
				if given != nil {
					given.ev.bases = map[string]string{}
					attrs, evaluation = r.addressAttributes(file, c.Scope, c.URLScope, q, method, static, basePaths, given.ev, given.values)
				} else {
					attrs, evaluation = r.pathAttributes(file, c.Scope, c.URLScope, q, method, static, basePaths)
				}
				applyEnvBase(attrs, evaluation, envBases)
				if q.swr {
					attrs["library"] = "swr"
				}
				if q.reported != "" {
					attrs["library"] = q.reported
				}
				if testscope.Classify(file, rules) == testscope.Test {
					attrs["scope"] = "test"
				}
				// Row VD-1: a call in a versioned documentation copy.
				versionedDocsAttributes(attrs, file)
				attrs["url_expression"] = urlText
				if q.library == "hey-api" {
					if security, ok := heySecurity(q); ok {
						attrs["security"] = security
					}
				}
				return attrs, evaluation
			}
			attrs, evaluation := read(basePaths)
			if attrs[noRequest] != nil {
				if duplicates[key]--; duplicates[key] == 0 {
					delete(duplicates, key)
				}
				continue
			}
			// finish adds what reads the linked state.
			finish := func(attrs map[string]any) {
				if declaredFrom != nil {
					declaredAttributes(attrs, *declaredFrom)
				}
				declaredEnvBaseAttributes(attrs)
				nextEnvAssumes(attrs)
				workspaceBuildAssumes(attrs)
				unreadRewriteAssumes(attrs)
				buildGuardAssumes(attrs)
			}
			attrs["wrapper"] = nil
			if q.wrapper != "" {
				attrs["wrapper"] = q.wrapper
			}
			if given != nil && c.Expression.Kind == "jsx_element" {
				// Row HP-3 (or UD-E1): the wrapper is a component this
				// element shows.
				if declaredFrom == nil {
					handedTag("HP-3")
				}
				attrs["element"] = true
			}
			isWrapper := false
			if _, found := wrappers[c.Owner]; found {
				shape := q
				shape.method = initMethod
				isWrapper = r.wrapperShape(file, c, shape, d.Parameters[c.Owner])
			}
			switch {
			case isWrapper || returnedRead[siteKey(file, c.Span)] || shownInner[siteKey(file, c.Span)] || inlineFetches[siteKey(file, c.Span)] || handed.inner[siteKey(file, c.Span)]:
				attrs["status"] = "wrapper"
				dropCallSettings(attrs)
			case bundle != nil:
				dropCallSettings(attrs)
				generatedCall(attrs, bundle)
				bundleCalls++
			default:
				var check parameterCheck
				paths := basePaths
				if emptyBasePath(file, basePaths) && attrs["base"] == "configured" {
					// An empty entry leaves the base out. An address that then
					// reaches no route keeps the reading it has without the
					// entry (row AB-3).
					probe := cloneAttributes(attrs)
					match.linkPathsChecked(identity, file, c.Span, probe, evaluation, nil)
					if probe["status"] == "unmatched" {
						element := attrs["element"]
						attrs, evaluation = read(nil)
						if element != nil {
							attrs["element"] = element
						}
						if q.wrapper != "" {
							attrs["wrapper"] = q.wrapper
						} else {
							attrs["wrapper"] = nil
						}
						paths = nil
					}
				}
				if values := r.parameterValues(file, c, q, sites); len(values) > 0 {
					// Row CP-12: the request's URL holds a parameter its
					// callers pass literals for.
					expansion := r.expansionOf(handed, file, c, q, method, static, paths, envBases)
					if declaredFrom != nil && given != nil {
						expansion = handed.reader.declaredExpansion(file, c, *declaredFrom, method, static, paths, envBases)
					}
					check = match.parameterRefusal(identity, file, c.Span, values, expansion)
				}
				// linkWith links the call with one matcher and puts on it what
				// its reading rests on.
				linkWith := func(m matcher) []contract.Edge {
					linked := documentBaseLinks(attrs, evaluation, m.linkPathsChecked(identity, file, c.Span, attrs, evaluation, check))
					linked = pageBaseLinks(attrs, linked)
					linked = pageRootLinks(attrs, linked)
					capNextEnvEdges(attrs, linked)
					markWorkspaceBuilds(attrs, r.callBuilds(q), linked)
					markUnreadRewrites(attrs, r.unreadOf(q), linked)
					r.markBuildGuards(attrs, q, linked)
					return linked
				}
				if len(program.open) == 0 {
					edges = append(edges, linkWith(match)...)
					break
				}
				before := cloneAttributes(attrs)
				if len(program.behind) > 0 && attrs["base"] == "unresolved" {
					behind[identity] = func(m matcher, talks talkers) {
						restoreAttributes(attrs, before)
						edges = append(edges, linkWith(program.admitted(m, file, attrs["scope"] == "test", talks))...)
						finish(attrs)
					}
				}
				linked := linkWith(match)
				if program.unplaced(file, attrs) {
					unplaced = append(unplaced, func(talks talkers) {
						linkTag("LF-4")
						restoreAttributes(attrs, before)
						edges = append(edges, linkWith(program.admitted(match, file, attrs["scope"] == "test", talks))...)
						finish(attrs)
					})
					break
				}
				edges = append(edges, linked...)
			}
			finish(attrs)
			if (attrs["status"] == "dynamic" || !static) && given == nil && declaredFrom == nil {
				open = append(open, dynamicCall{attrs: attrs, file: file, scope: c.Scope, urls: c.URLScope, request: q})
			}
			nodes = append(nodes, contract.Node{Type: "node", Kind: "client_call", Level: 4, Identity: identity, Name: name, QualifiedName: qualified, File: file, Span: &c.Span, ContentHash: c.Hash, Attributes: attrs})
			edges = append(edges, facts.Edge("contains", c.Owner, identity, file, c.Span))
		}
		if bundleCalls > 0 {
			diagnostics = append(diagnostics, generatedDiagnostic(file, bundle, bundleCalls))
		}
	}
	if len(unplaced) > 0 || len(behind) > 0 {
		talks := program.talks(nodes, edges)
		for _, relink := range unplaced {
			relink(talks)
		}
		again := match.unsettled(program, nodes)
		maps.DeleteFunc(again, func(id string, _ bool) bool { return behind[id] == nil })
		if len(again) > 0 {
			edges = slices.DeleteFunc(edges, func(e contract.Edge) bool { return e.Kind == "calls_route" && again[e.Source] })
			bare := match.withoutValues()
			for _, n := range nodes {
				if again[n.Identity] {
					behind[n.Identity](bare, talks)
				}
			}
		}
	}
	r.markOwn(open, rules)
	diagnostics = append(diagnostics, r.texts.givenUp()...)
	return nodes, edges, diagnostics
}

// emptyBasePath reports a file whose clients.base_paths entry, the nearest
// one, is empty: its base addresses hold no path the server sees.
func emptyBasePath(file string, basePaths map[string]string) bool {
	best, value := -1, ""
	for dir, base := range basePaths {
		length := len(dir)
		if dir == "." {
			length = 0
		}
		if (dir == "." || strings.HasPrefix(file, dir+"/")) && length > best {
			best, value = length, base
		}
	}
	return best >= 0 && strings.Trim(value, "/") == ""
}

// cloneAttributes copies a call's attributes and their path entries, the
// maps linking writes to.
func cloneAttributes(attrs map[string]any) map[string]any {
	out := maps.Clone(attrs)
	if paths, ok := attrs["paths"].([]map[string]any); ok {
		list := make([]map[string]any, len(paths))
		for i, p := range paths {
			list[i] = maps.Clone(p)
		}
		out["paths"] = list
	}
	return out
}

// restoreAttributes sets attrs back to a clone taken earlier.
func restoreAttributes(attrs, before map[string]any) {
	clear(attrs)
	// A copy again: the call may be linked, and restored, once more.
	maps.Copy(attrs, cloneAttributes(before))
}

// generatedCall records a call of committed bundler output: status generated,
// the marker row, and no candidates; a path entry with a template is
// generated too (one without stays dynamic).
func generatedCall(attrs map[string]any, m *generated.BundleMarker) {
	attrs["status"] = "generated"
	attrs["generated_output"] = m.ID
	paths, _ := attrs["paths"].([]map[string]any)
	for _, p := range paths {
		if p["template"] != nil {
			p["status"] = "generated"
		}
	}
}

func routesProof(files map[string]facts.Facts, modules *typescript.ModuleResolver, nodes []contract.Node) map[string]string {
	return routes.ExpressEquivalence(files, modules, nodes)
}
func siteKey(file string, s contract.Span) string {
	b := make([]byte, 0, len(file)+24)
	b = append(b, file...)
	for _, n := range [...]int{s.StartLine, s.StartColumn, s.EndLine, s.EndColumn} {
		b = strconv.AppendInt(append(b, ':'), int64(n), 10)
	}
	return string(b)
}
func references(e expr, name string) bool {
	if e.Kind == "identifier" && e.Name == name {
		return true
	}
	for _, p := range e.Parts() {
		if references(p, name) {
			return true
		}
	}
	return false
}

// readsName reports whether e holds an identifier named in names anywhere
// in its tree (a wrapper's request reads that parameter, row PW-C1).
func readsName(e expr, names map[string]bool) bool {
	if e.Kind == "identifier" && names[e.Name] {
		return true
	}
	if e.Object != nil && readsName(*e.Object, names) {
		return true
	}
	for _, list := range [][]expr{e.Args, e.Parts()} {
		for _, v := range list {
			if readsName(v, names) {
				return true
			}
		}
	}
	for _, k := range e.Keywords() {
		if readsName(k.Value, names) {
			return true
		}
	}
	for _, v := range e.Properties() {
		if readsName(v, names) {
			return true
		}
	}
	return false
}
