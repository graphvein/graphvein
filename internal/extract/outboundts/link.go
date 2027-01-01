// Package outboundts puts the server-side TypeScript and JavaScript calls
// on the shared identity layer and endpoint linker (ADR 0107 plan step 9,
// rows OB-TS1 to OB-TS5 and OB-E5 of docs/contract/claims/outbound-http.md).
//
// The client call pass (internal/extract/clients) reads every TypeScript
// call, in browser and server code alike, and links it by today's rules.
// This pass then takes the calls that provably run in a Node.js process
// (row OB-TS5: a Node-only client library, a file that registers server
// routes, a 'use server' module, or a file only a server root's value
// imports load, graph.go) and decides them again as
// a Python or Go call is decided: a literal origin, or an environment base
// (`process.env.X`, `process.env.X || "d"`), is placed by the identity
// layer (Compose, env files, Kubernetes, local ports); a placed call is
// matched only against the routes of its endpoint; an external host is an
// external system record; anything else is unplaced with its reason, and a
// path matching exactly one route of the repository is only a suggested
// target. A call is never linked by its path alone. Browser code, and
// every call this pass does not take, keeps today's result.
package outboundts

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/url"
	pathpkg "path"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/extract/identity"
	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/extract/outboundlink"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/typescript"
)

// Input is what the pass reads.
type Input struct {
	// TypeScript are the TypeScript and JavaScript facts ('use server'
	// directives).
	TypeScript map[string]facts.Facts
	// Calls and Edges are the client call pass's output.
	Calls []contract.Node
	Edges []contract.Edge
	// Nodes are the routes and the identity pass's nodes.
	Nodes []contract.Node
	// Cache and Version key the shared re-index cache; Cache nil runs the
	// pass every time.
	Cache   entry.Cache
	Version string
	// Modules resolves the import specifiers of the server-side import
	// graph (side import_graph); nil proves no file through it.
	Modules *typescript.ModuleResolver
	// Sources are the scanned files' bytes: the package.json manifests
	// whose `bin` names Node.js entries.
	Sources map[string][]byte
	// Declared are graphvein.yaml's answers for server-side calls (rows
	// SI-D and SI-D3), part of the cache key.
	Declared outbound.Declarations
	// Resolver places a declared service (outbound.ServiceResolver).
	Resolver outbound.Resolver
}

// Output is the pass's result: the client call nodes (server-side ones
// decided again), the client edges with the server-side calls' route
// links replaced, and the external system records they name.
type Output struct {
	Calls    []contract.Node
	Edges    []contract.Edge
	External []contract.Node
}

// CachePass is the pass's name in the re-index cache.
const CachePass = "outbound-ts"

const cacheFormat = "outbound-ts-cache-5"

// claimTag is a test-only hook reporting the rows a branch applies.
var claimTag func(row string)

// SetClaimTag installs (or, with nil, removes) the row hook.
func SetClaimTag(hook func(row string)) { claimTag = hook }

func tag(row string) {
	if claimTag != nil {
		claimTag(row)
	}
}

// eligible are the libraries whose calls this pass may decide again: the
// fetch and axios forms and the Node.js clients. Angular, hey-api, Orval
// and SWR calls are browser code or generated clients and keep today's
// rules.
var eligible = map[string]bool{"fetch": true, "axios": true, outbound.LibraryGot: true, outbound.LibraryKy: true, outbound.LibraryUndici: true, outbound.LibraryNodeFetch: true, outbound.LibraryRequest: true, outbound.LibraryEffect: true}

// nodeOnly are the libraries that run only in Node.js (side
// node_library); ky runs in browsers too. npm request needs Node.js's
// http module (its browser build is a separate package).
var nodeOnly = map[string]bool{outbound.LibraryGot: true, outbound.LibraryUndici: true, outbound.LibraryNodeFetch: true, outbound.LibraryRequest: true}

// Link decides the server-side TypeScript calls again.
func Link(in Input) Output {
	l := &linker{in: in, routeFiles: map[string]bool{}}
	for _, n := range in.Nodes {
		if n.Kind == "route" {
			l.routeFiles[n.File] = true
		}
	}
	l.graph = newServerGraph(in.TypeScript, in.Modules, l.routeFiles, in.Sources)
	in.Calls = l.unapply(in.Calls)
	l.in = in
	var server []int
	for i, n := range in.Calls {
		if side := l.side(n); side != "" {
			server = append(server, i)
		}
	}
	if len(server) == 0 {
		return Output{Calls: stripComposed(in.Calls), Edges: in.Edges}
	}
	key := ""
	if in.Cache != nil {
		key = l.cacheKey(server)
		if data, ok := in.Cache.Load(CachePass, key); ok {
			var c cached
			if json.Unmarshal(data, &c) == nil && len(c.Calls) == len(server) {
				return l.apply(server, c)
			}
		}
	}
	c := l.decide(server)
	if in.Cache != nil {
		if data, err := json.Marshal(c); err == nil {
			in.Cache.Save(CachePass, key, data)
		}
	}
	return l.apply(server, c)
}

// unapply restores the server-side calls a declared environment base
// rewrote (the client pass keeps them as read in the transient attribute
// clients.EnvBaseUnapplied): a server-side call is placed by the declared
// origin's host and port (row SI-D4), never by the path the client pass
// gave it. Every other call loses the transient attribute and keeps the
// client pass's result (browser code: rows HR-22, HR-23).
func (l *linker) unapply(calls []contract.Node) []contract.Node {
	var out []contract.Node
	for i, n := range calls {
		before, ok := n.Attributes[clients.EnvBaseUnapplied].(map[string]any)
		if !ok {
			continue
		}
		if out == nil {
			out = append([]contract.Node(nil), calls...)
		}
		attrs := make(map[string]any, len(n.Attributes))
		for k, v := range n.Attributes {
			if k != clients.EnvBaseUnapplied {
				attrs[k] = v
			}
		}
		stripped := n
		stripped.Attributes = attrs
		restored := n
		restored.Attributes = make(map[string]any, len(attrs))
		for k, v := range attrs {
			if k == "declared_env_base" {
				continue
			}
			restored.Attributes[k] = v
		}
		for _, k := range []string{"base", "base_expression", "paths"} {
			if v, has := before[k]; has && v != nil {
				restored.Attributes[k] = v
			} else {
				delete(restored.Attributes, k)
			}
		}
		if list, ok := restored.Attributes["assumes"].([]string); ok {
			var kept []string
			for _, a := range list {
				if a != clients.AssumeUserDeclaredEnvBase && a != clients.AssumeOpenBase {
					kept = append(kept, a)
				}
			}
			if kept == nil {
				delete(restored.Attributes, "assumes")
			} else {
				restored.Attributes["assumes"] = kept
			}
		}
		if l.side(restored) != "" {
			out[i] = restored
		} else {
			out[i] = stripped
		}
	}
	if out == nil {
		return calls
	}
	return out
}

// cached is the pass's own output: the decided calls (in the order of
// the server-side indexes), their route and external edges, and the
// external system records.
type cached struct {
	Calls    []contract.Node `json:"calls"`
	Edges    []contract.Edge `json:"edges"`
	External []contract.Node `json:"external"`
}

type linker struct {
	in         Input
	routeFiles map[string]bool
	graph      serverGraph
	model      *identity.Model
	endpoints  *outboundlink.Linker
	edges      []contract.Edge
	external   map[string]contract.Node
	// taken are the call identities in use (a masked name must not
	// collide with another call's).
	taken map[string]bool
}

// cacheKey covers everything the decided calls are a function of: the
// extractor version, the server-side calls as the client pass wrote them,
// and the routes and identity nodes.
func (l *linker) cacheKey(server []int) string {
	h := sha256.New()
	h.Write([]byte(cacheFormat + "\x00" + l.in.Version + "\x00" + l.in.Declared.CacheKey() + "\x00"))
	for _, i := range server {
		data, _ := json.Marshal(l.in.Calls[i])
		h.Write(data)
		// The side is a function of the route files and the import
		// graph, not of the call alone.
		h.Write([]byte("\x00" + l.side(l.in.Calls[i]) + "\x00"))
	}
	for _, n := range l.in.Nodes {
		if n.Kind == "route" || slices.Contains(identity.ModelKinds, n.Kind) {
			data, _ := json.Marshal(n)
			h.Write(data)
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// apply replaces the server-side calls and their route links in the
// client pass's output.
func (l *linker) apply(server []int, c cached) Output {
	calls := append([]contract.Node(nil), l.in.Calls...)
	decided := map[string]bool{}
	renamed := map[string]string{}
	for k, i := range server {
		decided[calls[i].Identity] = true
		if c.Calls[k].Identity != calls[i].Identity {
			// The call's URL text held a secret piece: its masked name
			// is its identity.
			renamed[calls[i].Identity] = c.Calls[k].Identity
		}
		calls[i] = c.Calls[k]
	}
	var edges []contract.Edge
	for _, e := range l.in.Edges {
		if e.Kind == "calls_route" && decided[e.Source] {
			continue
		}
		if to, ok := renamed[e.Source]; ok {
			e.Source = to
		}
		if to, ok := renamed[e.Target]; ok {
			e.Target = to
		}
		edges = append(edges, e)
	}
	edges = append(edges, c.Edges...)
	return Output{Calls: stripComposed(calls), Edges: edges, External: c.External}
}

// stripComposed removes the client pass's composed_authority attribute
// (row OB-A5) from the calls this pass did not take: only a server-side
// call reads it, so browser calls stay as the client call rows write them.
func stripComposed(calls []contract.Node) []contract.Node {
	var out []contract.Node
	for i, n := range calls {
		if _, ok := n.Attributes["composed_authority"]; !ok {
			continue
		}
		if out == nil {
			out = append([]contract.Node(nil), calls...)
		}
		attrs := make(map[string]any, len(n.Attributes))
		for k, v := range n.Attributes {
			if k != "composed_authority" {
				attrs[k] = v
			}
		}
		out[i].Attributes = attrs
	}
	if out == nil {
		return calls
	}
	return out
}

func (l *linker) decide(server []int) cached {
	l.model = identity.NewModel(l.in.Nodes).Declare(l.in.Declared)
	l.endpoints = outboundlink.New(l.in.Nodes)
	l.external = map[string]contract.Node{}
	l.taken = map[string]bool{}
	for _, n := range l.in.Calls {
		l.taken[n.Identity] = true
	}
	var out cached
	for _, i := range server {
		out.Calls = append(out.Calls, l.call(l.in.Calls[i]))
	}
	out.Edges = l.edges
	var hosts []string
	for h := range l.external {
		hosts = append(hosts, h)
	}
	sort.Strings(hosts)
	for _, h := range hosts {
		out.External = append(out.External, l.external[h])
	}
	return out
}

// side is the server-side evidence of a call (row OB-TS5), "" for a call
// this pass does not take: browser code, a file whose side is not proven,
// a wrapper's inner site, committed bundler output, a declared wrapper's
// invocation, a documentation example, a call with a configured base.
func (l *linker) side(n contract.Node) string {
	a := n.Attributes
	library, _ := a["library"].(string)
	if n.Kind != "client_call" || !eligible[library] || a["language"] != nil {
		return ""
	}
	if status, _ := a["status"].(string); status == "wrapper" || status == "generated" {
		return ""
	}
	if a["declared_wrapper"] != nil || a["versioned_docs"] != nil || documentation(n.File) || configured(a) {
		return ""
	}
	switch {
	case nodeOnly[library]:
		return outbound.SideNodeLibrary
	case l.routeFiles[n.File]:
		return outbound.SideRouteFile
	case l.useServer(n.File):
		return outbound.SideUseServer
	case l.graph.server[n.File]:
		return outbound.SideImportGraph
	}
	return ""
}

// configured reports a call whose base a clients.base_paths entry of
// graphvein.yaml configures: the user's declaration stands.
func configured(a map[string]any) bool {
	if a["base"] == "configured" {
		return true
	}
	paths, _ := a["paths"].([]map[string]any)
	for _, p := range paths {
		if p["base"] == "configured" {
			return true
		}
	}
	return false
}

// documentation reports a file in a documentation folder (row SI-7): its
// examples keep the in-repository rules of their form.
func documentation(file string) bool {
	parts := strings.Split(file, "/")
	for _, p := range parts[:len(parts)-1] {
		if p == "docs" || p == "docs_src" || p == "versioned_docs" {
			return true
		}
	}
	return false
}

func (l *linker) useServer(file string) bool {
	f, ok := l.in.TypeScript[file]
	if !ok || f.Actions == nil {
		return false
	}
	server, client := false, false
	for _, d := range f.Actions.Directives {
		server = server || d == "use server"
		client = client || d == "use client"
	}
	return server && !client
}

// language is the file's language as the attribute names it.
func language(file string) string {
	switch pathpkg.Ext(file) {
	case ".ts", ".tsx", ".mts", ".cts":
		return "typescript"
	}
	return "javascript"
}

// envBase reads an OB-E5 base expression: `process.env.X`,
// `process.env["X"]`, and either with `||` or `??` and a string literal
// default (the client pass's compact spelling).
var envBase = regexp.MustCompile("^process\\.env(?:\\.([A-Za-z_$][A-Za-z0-9_$]*)|\\[(?:\"([^\"]+)\"|'([^']+)')\\])(?:(\\|\\||\\?\\?)(?:\"([^\"\\\\]*)\"|'([^'\\\\]*)'|`([^`\\\\$]*)`))?$")

type env struct {
	name, def  string
	hasDefault bool
}

func parseEnv(expression string) (env, bool) {
	// `(process.env.X || "d") + "/path"` keeps its parentheses.
	if strings.HasPrefix(expression, "(") && strings.HasSuffix(expression, ")") {
		expression = expression[1 : len(expression)-1]
	}
	m := envBase.FindStringSubmatch(expression)
	if m == nil {
		return env{}, false
	}
	e := env{name: m[1] + m[2] + m[3]}
	if m[4] != "" {
		e.hasDefault = true
		e.def = m[5] + m[6] + m[7]
		tag("OB-E5/" + outbound.EnvTSProcessEnvOr)
	} else {
		tag("OB-E5/" + outbound.EnvTSProcessEnv)
	}
	return e, true
}

// call decides one server-side call again.
func (l *linker) call(n contract.Node) contract.Node {
	side := l.side(n)
	tag("OB-TS5/" + side)
	attrs := map[string]any{}
	for k, v := range n.Attributes {
		attrs[k] = v
	}
	attrs["language"] = language(n.File)
	attrs["server_side"] = side
	if list, ok := attrs["assumes"].([]string); ok && slices.Contains(list, clients.AssumeOpenBase) {
		// This pass places the call by its base (row AB-1 leaves it out).
		if list = slices.DeleteFunc(slices.Clone(list), func(a string) bool { return a == clients.AssumeOpenBase }); len(list) > 0 {
			attrs["assumes"] = list
		} else {
			delete(attrs, "assumes")
		}
	}
	n = l.mask(n, attrs)
	scope, _ := attrs["scope"].(string)
	method, _ := attrs["method"].(string)
	var entries []map[string]any
	switch ps := attrs["paths"].(type) {
	case []map[string]any:
		for _, p := range ps {
			entries = append(entries, copyMap(p))
		}
	case []any:
		for _, p := range ps {
			if m, ok := p.(map[string]any); ok {
				entries = append(entries, copyMap(m))
			}
		}
	}
	for _, e := range entries {
		clients.StripBaseReading(e)
	}
	if len(entries) == 1 && entries[0]["template"] == nil {
		// OB-E5 with a literal default the client pass leaves dynamic
		// (row CP-5 admits only an empty or loopback fallback there).
		if text, _ := n.Attributes["url_expression"].(string); text != "" {
			if e, ok := defaultedTemplate(text); ok {
				entries[0] = e
				attrs["base"], attrs["base_expression"] = "unresolved", e["base_expression"]
				delete(e, "base_expression")
			}
		}
	}
	if ca, ok := attrs["composed_authority"].(map[string]any); ok && len(entries) == 1 && entries[0]["template"] == nil {
		// OB-A5: the authority built from a scheme, an OB-E5 host read
		// and a literal port.
		e := entries[0]
		e["template"] = ca["template"]
		e["authority"] = "composed"
		if ca["trailing_slash"] == true {
			e["trailing_slash"] = true
		}
		attrs["authority"] = "composed"
		attrs["authority_host_env"] = ca["host_env"]
		if p, ok := ca["port"].(string); ok {
			attrs["authority_port"] = p
		}
	}
	delete(attrs, "composed_authority")
	several := len(entries) > 1
	for _, e := range entries {
		several = several || e["conditional"] == true
	}
	if several {
		tag(outbound.RowBranches)
		attrs["may_call_one_of"] = len(entries)
	}
	for _, e := range entries {
		l.alternative(n, attrs, e, method, scope, several)
	}
	statuses := map[string]bool{}
	for _, e := range entries {
		s, _ := e["status"].(string)
		statuses[s] = true
	}
	status := "dynamic"
	for _, s := range []string{"linked", "ambiguous", "test_only", outbound.CallStatusExternal, outbound.CallStatusUnplaced, "unmatched", "dynamic"} {
		if statuses[s] {
			status = s
			break
		}
	}
	attrs["status"] = status
	paths := make([]map[string]any, len(entries))
	copy(paths, entries)
	attrs["paths"] = paths
	if len(entries) == 1 {
		for _, k := range []string{"service_identity", "unplaced_reason", "external_host", "suggested_target", "base_env", "base_env_default", "declared_base", "declared_service", "declared_env_base"} {
			if v, ok := entries[0][k]; ok {
				attrs[k] = v
				if k == "base_env" || k == "base_env_default" {
					delete(entries[0], k)
				}
			}
		}
	}
	out := n
	out.Attributes = attrs
	return out
}

func copyMap(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

func reset(e map[string]any) {
	e["status"], e["match"], e["candidates"], e["candidate_count"] = "dynamic", nil, []string{}, 0
	delete(e, "assumes")
	delete(e, "confidence")
	delete(e, "selected")
}

// alternative decides one path entry.
func (l *linker) alternative(n contract.Node, attrs, e map[string]any, method, scope string, several bool) {
	template, known := e["template"].(string)
	if !known {
		// OB-A6: the URL is not resolved; nothing changes.
		tag("OB-A6")
		return
	}
	reset(e)
	base, _ := attrs["base"].(string)
	expression, _ := attrs["base_expression"].(string)
	if several {
		if b, ok := e["base"].(string); ok {
			base = b
		}
		expression, _ = e["base_expression"].(string)
		if expression != "" {
			e["base_expression"] = maskExpression(expression)
		}
	}
	origin, _ := e["origin"].(string)
	join, _ := e["base_join"].(string)
	var query identity.Query
	var ev env
	ca, _ := n.Attributes["composed_authority"].(map[string]any)
	switch {
	case e["authority"] == "composed" && ca != nil:
		delete(e, "authority")
		tag("OB-A5")
		e["form"] = outbound.URLComposedAuthority
		name, _ := ca["host_env"].(string)
		def, hasDefault := ca["host_default"].(string)
		port, _ := ca["port"].(string)
		scheme, _ := ca["scheme"].(string)
		e["base_env"] = name
		if hasDefault {
			if shown, _, withheld := outbound.Redact(name, def); !withheld {
				e["base_env_default"] = shown
			}
		}
		query = identity.Query{File: n.File, Env: name, HostOnly: true, Default: def, HasDefault: hasDefault, Port: port, Scheme: scheme}
	case e["origin_resolution"] == "unresolved":
		// An origin assignments build is not read.
		l.unplaced(e, method, template, outbound.ReasonBaseNotRead, scope)
		return
	case origin != "":
		u, err := url.Parse(origin)
		if err != nil || u.Hostname() == "" || u.Scheme != "http" && u.Scheme != "https" {
			// A network-path reference (`//host`) is refused by the
			// Node.js clients (TA-06): its host is not read.
			l.unplaced(e, method, template, outbound.ReasonBaseNotRead, scope)
			return
		}
		host := strings.ToLower(u.Hostname())
		tag(formRow(template))
		e["form"] = form(template)
		if outbound.PlaceholderHost(host) && !outbound.LoopbackHost(host) {
			l.unplaced(e, method, template, outbound.ReasonPlaceholderHost, scope)
			return
		}
		query = identity.Query{File: n.File, Host: host, Port: u.Port(), Scheme: u.Scheme}
	case base == "unresolved" && expression == "page-relative", base != "unresolved":
		// A relative URL with no base: Node.js clients refuse it
		// (TF-02, TA-13, TG-09, TK-10, TN-02); it reaches no server.
		tag("SI-6/" + outbound.ReasonRelativeURL)
		e["form"] = outbound.URLNotResolved
		l.unplaced(e, method, template, outbound.ReasonRelativeURL, scope)
		return
	default:
		var ok bool
		ev, ok = parseEnv(expression)
		if !ok {
			tag("OB-A7")
			e["form"] = outbound.URLTemplateOtherBase
			l.settle(n, attrs, e, method, template, join, scope, outbound.Identity{Row: outbound.RowNotPlaced, Reason: outbound.ReasonBaseNotRead})
			return
		}
		tag("OB-A4")
		e["form"] = outbound.URLTemplateEnvBase
		e["base_env"] = ev.name
		if ev.hasDefault {
			if shown, _, withheld := outbound.Redact(ev.name, ev.def); !withheld {
				e["base_env_default"] = shown
			}
		}
		query = identity.Query{File: n.File, Env: ev.name, Default: ev.def, HasDefault: ev.hasDefault}
	}
	wholeBase := ""
	if e["form"] == outbound.URLTemplateEnvBase {
		wholeBase = expression
	}
	query.Answered = l.in.Declared.Answers(outbound.BaseKey(attrs, e), wholeBase)
	p := l.model.Resolve(query)
	sid := identity.FromPlacement(p)
	sid.KeepAddressPath(func(basePath string) string { return outbound.JoinPath(basePath, template, join) })
	if several && (p.Status == identity.StatusPlaced || p.Status == identity.StatusExternal) {
		// "One of N": the alternative holds on the executions that take
		// the branch the call's URL is picked by.
		sid = outboundlink.WithBranch(sid, n.File, n.Span.StartLine)
	}
	switch {
	case sid.Placed:
		l.placed(n, e, sid, method, template, join, scope)
	case sid.ExternalHost != "":
		l.externalSystem(n, e, sid, several, method, template, scope)
	default:
		l.settle(n, attrs, e, method, template, join, scope, sid)
	}
}

// settle decides an alternative no SI row places: a declaration of its
// base key (rows SI-D, SI-D3), else unplaced with its reason.
func (l *linker) settle(n contract.Node, attrs, e map[string]any, method, template, join, scope string, sid outbound.Identity) {
	switch {
	case l.in.Declared.Declared(outbound.BaseKey(attrs, e)) == outbound.IdentityDeclaredExternal && sid.Row != outbound.RowGatewayNotRead:
		// Row SI-D: declared by you an external service.
		key := outbound.BaseKey(attrs, e)
		tag(outbound.RowDeclaredExternal)
		did := outboundlink.DeclaredExternal(key).WithAddress(sid)
		e["status"] = outbound.CallStatusExternal
		e["external_host"] = outboundlink.ExternalName(key)
		e["service_identity"] = outboundlink.IdentityAttribute(did)
		e["declared_base"] = key
		node, edge := outboundlink.DeclaredExternalRecord(n.Identity, n.File, *n.Span, key)
		l.external[node.Identity] = node
		l.edges = append(l.edges, edge)
	case l.in.Declared.Declared(outbound.BaseKey(attrs, e)) == outbound.IdentityDeclaredService && sid.Row != outbound.RowGatewayNotRead:
		// Row SI-D3: declared by you one of the project's services.
		key := outbound.BaseKey(attrs, e)
		tag(outbound.RowDeclaredService)
		did, value, ok := outboundlink.DeclaredService(l.in.Resolver, l.in.Declared, key)
		if !ok {
			l.unplacedIdentity(e, method, template, sid, scope)
			return
		}
		e["declared_base"], e["declared_service"] = key, value
		did = did.WithAddress(sid)
		if did.Placed {
			l.placed(n, e, did, method, template, join, scope)
			return
		}
		e["status"] = outbound.CallStatusUnplaced
		e["unplaced_reason"] = did.Reason
		e["service_identity"] = outboundlink.IdentityAttribute(did)
	default:
		if l.declaredValue(n, attrs, e, method, template, join, scope, sid) {
			return
		}
		if sid.Reason == "" {
			sid.Reason = outbound.ReasonBaseNotRead
		}
		l.unplacedIdentity(e, method, template, sid, scope)
	}
}

// declaredValue applies row SI-D4: a clients.env_bases declaration of
// the alternative's whole base expression whose value has a host places
// the call by that host and port. It reports whether the row decided the
// alternative; a declaration that does not apply (a path value) is still
// named on the call (declared_env_base) for the Help panel.
func (l *linker) declaredValue(n contract.Node, attrs, e map[string]any, method, template, join, scope string, sid outbound.Identity) bool {
	if e["form"] != outbound.URLTemplateEnvBase && e["form"] != outbound.URLTemplateOtherBase {
		return false
	}
	expression, _ := e["base_expression"].(string)
	if expression == "" {
		expression, _ = attrs["base_expression"].(string)
	}
	did, v, declared, applies := outboundlink.DeclaredValue(l.in.Resolver, l.in.Declared, n.File, expression, template)
	if !declared {
		return false
	}
	e["declared_env_base"] = v.Attribute()
	if !applies {
		return false
	}
	did = did.WithAddress(sid)
	switch {
	case did.Placed:
		l.placed(n, e, did, method, template, join, scope)
	case did.ExternalHost != "":
		tag(outbound.RowDeclaredValue)
		e["status"] = outbound.CallStatusExternal
		e["external_host"] = strings.ToLower(did.ExternalHost)
		e["service_identity"] = outboundlink.IdentityAttribute(did)
		node, edge := outboundlink.External(n.Identity, n.File, *n.Span, did, did.Confidence, false)
		l.external[node.Identity] = node
		l.edges = append(l.edges, edge)
	default:
		l.unplacedIdentity(e, method, template, did, scope)
	}
	return true
}

func formRow(template string) string {
	if strings.Contains(template, "{") {
		return "OB-A3"
	}
	return "OB-A1"
}

func form(template string) string {
	if strings.Contains(template, "{") {
		return outbound.URLTemplateLiteralOrigin
	}
	return outbound.URLLiteralAbsolute
}

func (l *linker) placed(n contract.Node, e map[string]any, sid outbound.Identity, method, template, join, scope string) {
	tag(outbound.RowProjectIdentity)
	e["service_identity"] = outboundlink.IdentityAttribute(sid)
	full := outbound.JoinPath(sid.BasePath, template, join)
	e["template"] = full
	trailing := e["trailing_slash"] == true
	r := l.endpoints.Link(sid, method, full, trailing, scope == "test")
	e["status"], e["candidates"], e["candidate_count"] = r.Status, r.Candidates, r.Count
	if r.Reason != "" {
		tag("OB-A10")
		e["unplaced_reason"] = r.Reason
	}
	if r.Match != "" {
		e["match"] = r.Match
	}
	if r.Status != "linked" {
		return
	}
	e["assumes"] = r.Assumes
	e["confidence"] = r.Confidence
	l.edges = append(l.edges, outboundlink.Edge(n.Identity, r.Candidates[0], n.File, *n.Span, r.Confidence))
}

// externalSystem records a call to an external system (rows SI-E1,
// SI-E2) with the shared record. A set without confidence gives no
// record: the call stays unplaced.
func (l *linker) externalSystem(n contract.Node, e map[string]any, sid outbound.Identity, conditional bool, method, template, scope string) {
	confidence := 1.0
	if sid.Row == outbound.RowExternalResolved || conditional {
		var ok bool
		if confidence, ok = outboundlink.Confidence(sid.Row, sid.Assumes); !ok {
			l.unplaced(e, method, template, outbound.ReasonBaseNotRead, scope)
			return
		}
	}
	tag(sid.Row)
	e["status"] = outbound.CallStatusExternal
	e["external_host"] = strings.ToLower(sid.ExternalHost)
	e["service_identity"] = outboundlink.IdentityAttribute(sid)
	node, edge := outboundlink.External(n.Identity, n.File, *n.Span, sid, confidence, conditional)
	l.external[node.Identity] = node
	l.edges = append(l.edges, edge)
}

func (l *linker) unplaced(e map[string]any, method, template, reason, scope string) {
	l.unplacedIdentity(e, method, template, outbound.Identity{Row: outbound.RowNotPlaced, Reason: reason}, scope)
}

// unplacedIdentity records an unplaced alternative with its reason and,
// when its path matches exactly one literal route of the repository, the
// suggested target (never a link).
func (l *linker) unplacedIdentity(e map[string]any, method, template string, sid outbound.Identity, scope string) {
	tag("SI-6/" + sid.Reason)
	e["status"] = outbound.CallStatusUnplaced
	e["unplaced_reason"] = sid.Reason
	e["service_identity"] = outboundlink.IdentityAttribute(sid)
	if target, ok := l.endpoints.Suggested(method, template, e["trailing_slash"] == true, scope == "test"); ok {
		e["suggested_target"] = target
	}
}

// mask removes the user information, the secret query values and a withheld
// default from a server-side call's URL expression, base expression, name
// and identity, as the Python and Go passes do (outbound.MaskURLText).
func (l *linker) mask(n contract.Node, attrs map[string]any) contract.Node {
	if b, ok := attrs["base_expression"].(string); ok {
		attrs["base_expression"] = maskExpression(b)
	}
	text, _ := attrs["url_expression"].(string)
	masked := maskExpression(text)
	if masked == text {
		return n
	}
	attrs["url_expression"] = masked
	n.Name = strings.Replace(n.Name, text, masked, 1)
	qualified := strings.Replace(n.QualifiedName, text, masked, 1)
	id := facts.ID("client_call", n.File, qualified)
	for k := 2; l.taken[id]; k++ {
		id = facts.ID("client_call", n.File, qualified+"@"+strconv.Itoa(k))
	}
	l.taken[id] = true
	n.QualifiedName, n.Identity = qualified, id
	return n
}

// maskExpression masks URL text and the literal defaults of environment
// reads the classifier withholds.
func maskExpression(text string) string {
	text = outbound.MaskURLText(text)
	for _, m := range defaultLiteral.FindAllStringSubmatch(text, -1) {
		name, value := m[1]+m[2]+m[3], m[5]+m[6]+m[7]
		if value == "" {
			continue
		}
		if shown, _, withheld := outbound.Redact(name, value); withheld {
			text = strings.ReplaceAll(text, value, "<withheld>")
		} else if shown != value {
			text = strings.ReplaceAll(text, value, shown)
		}
	}
	return text
}

// defaultLiteral finds environment reads with a literal default inside a
// longer text.
var defaultLiteral = regexp.MustCompile("process\\.env(?:\\.([A-Za-z_$][A-Za-z0-9_$]*)|\\[(?:\"([^\"]+)\"|'([^']+)')\\])(\\|\\||\\?\\?)(?:\"([^\"\\\\]*)\"|'([^'\\\\]*)'|`([^`\\\\$]*)`)")

// defaultedTemplate reads a URL whose leading piece is an environment read
// with a literal default and whose rest is a path: `${process.env.X ||
// "d"}/p/${id}` or (process.env.X || "d") + "/p". It returns the path
// entry with the template (parameters named as the client pass names
// them), and the base expression in "base_expression".
func defaultedTemplate(text string) (map[string]any, bool) {
	var head, rest string
	switch {
	case strings.HasPrefix(text, "`${") && strings.HasSuffix(text, "`"):
		body := text[3 : len(text)-1]
		end := closing(body)
		if end < 0 {
			return nil, false
		}
		head, rest = body[:end], body[end+1:]
	case strings.HasPrefix(text, "("):
		end := strings.Index(text, ")+")
		if end < 0 {
			return nil, false
		}
		head = text[1:end]
		lit := text[end+2:]
		if len(lit) < 2 || (lit[0] != '"' && lit[0] != '\'') || lit[len(lit)-1] != lit[0] || strings.ContainsAny(lit[1:len(lit)-1], "\"'`+\\") {
			return nil, false
		}
		rest = lit[1 : len(lit)-1]
	default:
		return nil, false
	}
	ev, ok := parseEnv(head)
	if !ok || !ev.hasDefault || !strings.HasPrefix(rest, "/") {
		return nil, false
	}
	template, trailing, ok := pathTemplate(rest)
	if !ok {
		return nil, false
	}
	e := map[string]any{"template": template, "origin": nil, "conditional": false, "resolution": "evaluated", "status": "dynamic", "match": nil, "candidates": []string{}, "candidate_count": 0, "base_expression": maskExpression(head)}
	if trailing {
		e["trailing_slash"] = true
	}
	return e, true
}

// closing returns the index of the brace closing a template substitution
// that starts at the beginning of s (after "${"), -1 when there is none
// outside quotes.
func closing(s string) int {
	depth := 0
	var quote byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote != 0:
			if c == '\\' {
				i++
			} else if c == quote {
				quote = 0
			}
		case c == '"' || c == '\'' || c == '`':
			quote = c
		case c == '{':
			depth++
		case c == '}':
			if depth == 0 {
				return i
			}
			depth--
		}
	}
	return -1
}

// pathTemplate turns the rest of a template literal into a path
// template as the client pass writes one: slashes collapsed, the query
// and fragment dropped, a substitution a {name} parameter (the
// identifier or last member name) or {}.
func pathTemplate(rest string) (string, bool, bool) {
	var segments []string
	segment, dynamic, name := "", false, ""
	flush := func() {
		if dynamic {
			segments = append(segments, "{"+name+"}")
		} else if segment != "" {
			segments = append(segments, segment)
		}
		segment, dynamic, name = "", false, ""
	}
	slash := false
	for i := 0; i < len(rest); i++ {
		c := rest[i]
		if c == '?' || c == '#' {
			break
		}
		if c == '$' && i+1 < len(rest) && rest[i+1] == '{' {
			end := closing(rest[i+2:])
			if end < 0 {
				return "", false, false
			}
			inner := rest[i+2 : i+2+end]
			if name == "" && identifier.MatchString(inner) {
				parts := strings.Split(inner, ".")
				name = parts[len(parts)-1]
			}
			dynamic, slash = true, false
			i += 2 + end
			continue
		}
		if c == '/' {
			slash = true
			flush()
			continue
		}
		if c == '`' || c == '\\' {
			return "", false, false
		}
		slash = false
		segment += string(c)
	}
	flush()
	template := "/" + strings.Join(segments, "/")
	return template, slash && template != "/", true
}

var identifier = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]*(\.[A-Za-z_$][A-Za-z0-9_$]*)*$`)
