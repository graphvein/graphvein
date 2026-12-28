package trpc

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/extract/rpc"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// methods maps, by form, each method that runs a procedure to the procedure
// type it needs (rows TR-C2 and TR-C7). A method that only reads or changes
// the cache (invalidate, setData, queryKey) is not listed: it runs nothing.
var methods = map[string]map[string]string{
	formVanilla: {"query": "query", "mutate": "mutation", "subscribe": "subscription"},
	formHook: {"useQuery": "query", "useSuspenseQuery": "query", "usePrefetchQuery": "query", "useInfiniteQuery": "query", "useSuspenseInfiniteQuery": "query",
		"usePrefetchInfiniteQuery": "query", "useMutation": "mutation", "useSubscription": "subscription"},
	formUtils:    {"fetch": "query", "prefetch": "query", "ensureData": "query", "fetchInfinite": "query", "prefetchInfinite": "query", "queryOptions": "query", "infiniteQueryOptions": "query"},
	formOptions:  {"queryOptions": "query", "infiniteQueryOptions": "query", "mutationOptions": "mutation", "subscriptionOptions": "subscription"},
	formHydrated: {"prefetch": "", "prefetchInfinite": ""},
}

// site is one call of a client.
type site struct {
	call   facts.ClientCall
	client *clientValue
	form   string
	method string
	// needs is the procedure type the method calls, "" for any.
	needs   string
	path    []string
	dynamic bool
}

// fileCalls emits the rpc_call nodes of a file and records the routers its
// calls serve.
func (l *linker) fileCalls(file string) {
	f := l.in.TypeScript[file]
	if f.Routes == nil {
		return
	}
	test := l.test(file)
	var sites []site
	for _, c := range f.Routes.Clients {
		e := c.Expression
		if e.Kind != "call_expression" || e.Object == nil {
			continue
		}
		callee := *e.Object
		if callee.Kind == "await_expression" && callee.Object != nil {
			callee = *callee.Object
		}
		v := l.eval(file, c.Scope, callee)
		if v.kind == callerFactory || v.kind == routerCaller {
			if !test {
				l.roots[v.router] = true
			}
			tag("TR-C4")
		}
		if v.kind == function && !test {
			if i, ok := l.served[scoped(v.fn.scope, v.fn.file)]; ok && i < len(e.Args) {
				if r := l.eval(file, c.Scope, e.Args[i]); r.kind == routerValue {
					tag("TR-K9")
					l.roots[r.router] = true
				}
			}
		}
		if v.kind != client || v.promise || len(v.path) == 0 {
			continue
		}
		if s, ok := l.read(v); ok && !(strings.HasSuffix(s.method, "Options") && l.keyOnly(file, e)) {
			s.call = c
			sites = append(sites, s)
			if v.client.router != nil && !test {
				l.roots[v.client.router] = true
			}
		}
	}
	// A client that no call uses still names its root.
	for _, c := range f.Routes.Clients {
		if v, ok := l.calls[fmt.Sprintf("%s:%d", file, end(c.Expression))]; ok && !test && v.client != nil && v.client.router != nil {
			l.roots[v.client.router] = true
		}
	}
	sort.SliceStable(sites, func(i, j int) bool {
		a, b := sites[i].call.Span, sites[j].call.Span
		if a.StartLine != b.StartLine {
			return a.StartLine < b.StartLine
		}
		return a.StartColumn < b.StartColumn
	})
	repeats := map[string]int{}
	for _, s := range sites {
		l.emitCall(file, s, test, repeats)
	}
}

// read splits a client's path into the procedure path and the method.
func (l *linker) read(v value) (site, bool) {
	path := v.path
	if n := len(path); n > 1 && (path[n-1] == "call" || path[n-1] == "apply") && !l.namesCall(v) {
		tag("TR-C6")
		path = path[:n-1]
	}
	last := path[len(path)-1]
	s := site{client: v.client, form: v.form, dynamic: v.dynamic, path: path}
	switch v.form {
	case formCaller:
		s.method = "caller"
	case formQueries:
		tag("TR-C5")
		s.method, s.needs = "useQueries", "query"
	case formHydrated:
		s.form, s.method = formCaller, "caller"
		if _, ok := methods[formHydrated][last]; ok && len(path) > 1 {
			s.method, s.path = last, path[:len(path)-1]
		}
	default:
		needs, ok := methods[v.form][last]
		if !ok || len(path) < 2 {
			return site{}, false
		}
		tag("TR-C2")
		s.method, s.needs, s.path = last, needs, path[:len(path)-1]
	}
	return s, true
}

// namesCall reports a caller's path to a procedure of tRPC 10 named call or
// apply: only tRPC 11 reserves these names for the function methods.
func (l *linker) namesCall(v value) bool {
	if v.form != formCaller || v.client.router == nil || v.client.router.root.version.major != 10 {
		return false
	}
	p, _ := l.flatten(v.client.router).lookup(strings.Join(v.path, "."))
	return p != nil
}

var keyMember = regexp.MustCompile(`^\s*[?!]?\.\s*(queryKey|mutationKey)\b`)

// keyOnly reports options of which only the cache key is read: they run
// nothing (row TR-C2).
func (l *linker) keyOnly(file string, e facts.RouteExpr) bool {
	source := l.in.Sources[file]
	return end(e) <= len(source) && keyMember.Match(source[end(e):])
}

func (l *linker) emitCall(file string, s site, test bool, repeats map[string]int) {
	c := s.call
	callee := *c.Expression.Object
	if callee.Kind == "await_expression" && callee.Object != nil {
		callee = *callee.Object
	}
	name := "RPC " + clients.Compact(callee.Text)
	qualified := facts.Join(c.OwnerName, name)
	repeats[qualified]++
	if n := repeats[qualified]; n > 1 {
		qualified += fmt.Sprintf("@%d", n)
	}
	identity := facts.ID(rpc.KindCall, file, qualified)
	attrs := map[string]any{"framework": "trpc", "transport": Transport, "form": s.form, "method": s.method, "path": nil}
	if s.needs != "" {
		attrs["procedure_type"] = s.needs
	}
	if c.Guarded {
		attrs["conditional"] = true
	}
	if test {
		attrs["scope"] = "test"
	}
	path := strings.Join(s.path, ".")
	if !s.dynamic {
		attrs["path"] = path
	}
	status, target := l.match(s, path)
	attrs["status"] = status
	span := c.Span
	owner := c.Owner
	if owner == "" {
		owner = facts.ID("file", file, file)
	}
	l.edges = append(l.edges, facts.Edge("contains", owner, identity, file, span))
	if status == rpc.StatusTypeMismatch {
		attrs["declared_type"] = target.kind
	}
	if status == rpc.StatusLinked {
		edge := facts.Edge(rpc.EdgeCalls, identity, target.identity, file, span)
		switch {
		case s.client.inferred:
			edge.Provenance, edge.Confidence = "inferred", 0.3
		case len(s.client.assumes) > 0:
			edge.Provenance, edge.Confidence = "inferred", TypedConfidence
		}
		l.edges = append(l.edges, edge)
		var ids, texts []string
		for _, a := range s.client.assumes {
			ids, texts = append(ids, a.id), append(texts, a.text)
		}
		if len(ids) > 0 {
			attrs["assumes"], attrs["assumption_texts"] = ids, texts
		}
	}
	l.nodes = append(l.nodes, contract.Node{Type: "node", Kind: rpc.KindCall, Level: 4, Identity: identity, Name: name, QualifiedName: qualified, File: file, Span: &span, ContentHash: c.Hash, Attributes: attrs})
}

// match finds the procedure a call names, as callProcedure does: the path
// must equal the procedure's and the type must fit.
func (l *linker) match(s site, path string) (string, *procedure) {
	switch {
	case s.client.router == nil:
		return rpc.StatusClientUnproven, nil
	case s.dynamic:
		return rpc.StatusDynamic, nil
	}
	p, readAll := l.flatten(s.client.router).lookup(path)
	switch {
	case !readAll:
		return rpc.StatusServerUnproven, nil
	case p == nil:
		return rpc.StatusUnmatched, nil
	case p.identity == "":
		return rpc.StatusServerUnproven, nil
	case s.needs != "" && s.needs != p.kind:
		return rpc.StatusTypeMismatch, p
	}
	return rpc.StatusLinked, p
}

// adapters records the routers that HTTP and WebSocket adapters serve (row
// TR-K9): adapter({ router }) or register(plugin, { trpcOptions: { router } }),
// the options also as a const, and the functions that hand a parameter on as
// the router.
func (l *linker) adapters(file string) {
	f := l.in.TypeScript[file]
	if f.Routes == nil || l.test(file) {
		return
	}
	served := func(scope int, e facts.RouteExpr) bool {
		return servesRouters(l.eval(file, scope, e))
	}
	for _, c := range f.Routes.Clients {
		e := c.Expression
		if e.Object == nil || len(e.Args) == 0 || len(e.Args) > 3 {
			continue
		}
		options := e.Args[0]
		if len(e.Args) == 2 && e.Args[1].Kind == "object" && options.Kind == "identifier" {
			if o, ok := e.Args[1].Properties()["trpcOptions"]; ok && served(c.Scope, options) {
				l.adapter(file, c.Scope, e, l.eval(file, c.Scope, options), o)
				continue
			}
		}
		if (options.Kind == "object" || options.Kind == "identifier") && served(c.Scope, *e.Object) {
			l.adapter(file, c.Scope, e, l.eval(file, c.Scope, *e.Object), options)
		}
	}
}

// servesRouters reports a function of an adapter.
func servesRouters(v value) bool {
	return v.kind == external && (strings.HasPrefix(v.module, "@trpc/server/adapters/") || v.module == "@hono/trpc-server")
}

func (l *linker) adapter(file string, scope int, call facts.RouteExpr, callee value, options facts.RouteExpr) {
	var v value
	if options.Kind == "object" {
		r, ok := options.Properties()["router"]
		if !ok || options.Spread() {
			return
		}
		if l.parameter(file, scope, r) {
			_, at, _ := clients.Binding(l.in.TypeScript, file, scope, r.Name)
			for i, p := range l.in.TypeScript[file].Routes.Scopes[at].Params {
				if p.Name == r.Name && !p.Rest {
					l.served[scoped(at, file)] = i
				}
			}
			return
		}
		v = l.eval(file, scope, r)
	} else if o := l.eval(file, scope, options); o.kind == record {
		v = l.recordMember(o, "router")
	}
	if v.kind == routerValue {
		tag("TR-K9")
		// The address the adapter serves it at is not read.
		tag("TR-U1")
		l.roots[v.router] = true
		l.serves(file, scope, call, callee, options, v.router)
	}
}
