// Package pycalls reads server-side outgoing HTTP calls in Python
// (requests, httpx, aiohttp, urllib; rows OB-A, OB-E and OB-PY of
// docs/contract/claims/outbound-http.md, ADR 0107) from the cached
// outbound syntax (facts.PythonOutbound), places each call's base with
// the identity pass's model (rows SI) and links a placed call to the
// routes of the one endpoint its base names. A call is never linked by
// path alone: an unplaced call keeps its reason, and a path matching
// exactly one route of the repository is only its suggested target.
package pycalls

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/extract/entry"
	"github.com/graphvein/graphvein/internal/extract/identity"
	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/extract/outboundlink"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/python"
	"github.com/graphvein/graphvein/internal/secretclass"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Input is what the pass reads.
type Input struct {
	Python  map[string]facts.Facts
	Modules *python.ModuleResolver
	// Nodes are the nodes linked before this pass: the routes it matches
	// and the identity pass's nodes.
	Nodes []contract.Node
	Tests testscope.Rules
	// Digests and Version key the re-index cache; Cache nil runs the
	// pass every time.
	Digests map[string]entry.FileDigest
	Cache   entry.Cache
	Version string
	// Declared are graphvein.yaml's answers for server-side calls
	// (clients.external_bases, clients.example_bases,
	// clients.request_helpers; ADR 0108, rows SI-D and SI-D2).
	Declared outbound.Declarations
	// Source returns a Python file's text when it is the text the index
	// read (its content hash equals the digest's): the line of a declared
	// helper's call site is read from it. nil reads nothing (no call site
	// is followed).
	Source func(file string) ([]byte, bool)
}

// CachePass is the pass's name in the re-index cache.
const CachePass = "outbound"

const cacheFormat = "outbound-cache-6"

type cached struct {
	Nodes       []contract.Node       `json:"nodes"`
	Edges       []contract.Edge       `json:"edges"`
	Diagnostics []contract.Diagnostic `json:"diagnostics"`
}

// claimTag is a test-only hook reporting the rows a branch applies.
var claimTag func(row string)

// SetClaimTag installs (or, with nil, removes) the row hook.
func SetClaimTag(hook func(row string)) { claimTag = hook }

func tag(row string) {
	if claimTag != nil {
		claimTag(row)
	}
}

// Link reads the outbound calls of every Python file with an outbound
// payload: client_call nodes (language python), external_system nodes and
// their calls_external, calls_route and contains edges.
func Link(in Input) ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
	var files []string
	for f, x := range in.Python {
		if x.Python != nil && x.Python.Outbound != nil {
			files = append(files, f)
		}
	}
	if len(files) == 0 {
		return nil, nil, nil
	}
	sort.Strings(files)
	key := ""
	if in.Cache != nil {
		key = cacheKey(in)
		if data, ok := in.Cache.Load(CachePass, key); ok {
			var c cached
			if json.Unmarshal(data, &c) == nil {
				return c.Nodes, c.Edges, c.Diagnostics
			}
		}
	}
	nodes, edges, diags := link(in, files)
	if in.Cache != nil {
		if data, err := json.Marshal(cached{Nodes: nodes, Edges: edges, Diagnostics: diags}); err == nil {
			in.Cache.Save(CachePass, key, data)
		}
	}
	return nodes, edges, diags
}

// cacheKey covers everything the output is a function of: the extractor
// version, every Python file's content (the resolver reads all of them),
// and the routes and identity nodes linked before (gateway tables
// included).
func cacheKey(in Input) string {
	h := sha256.New()
	h.Write([]byte(cacheFormat + "\x00" + in.Version + "\x00" + in.Declared.CacheKey() + "\x00"))
	var list []string
	for p, d := range in.Digests {
		if d.Language == "python" || strings.HasSuffix(p, ".py") || path.Base(p) == "pyproject.toml" {
			list = append(list, p+"\x00"+d.Hash+fmt.Sprint(d.Extracted))
		}
	}
	sort.Strings(list)
	for _, s := range list {
		h.Write([]byte(s + "\x00"))
	}
	for _, n := range in.Nodes {
		if n.Kind == "route" || slices.Contains(identity.ModelKinds, n.Kind) {
			data, _ := json.Marshal(n)
			h.Write(data)
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

type linker struct {
	in    Input
	model *identity.Model
	all   clients.RouteMatcher
	// endpoints is the shared server-side linker (row PL-L8, suggested
	// targets), the same as the Go pass's.
	endpoints *outboundlink.Linker
	nodes     []contract.Node
	edges     []contract.Edge
	diags     []contract.Diagnostic
	external  map[string]bool
	// helpers are the declared request helpers whose URL parameter a
	// call reads (clients.request_helpers), by function identity.
	helpers map[string]*helperUse
}

// Listeners are the service_listener nodes of the files' listen calls (row
// LP-1), which every pass that places calls reads (package listeners).
func Listeners(python map[string]facts.Facts, modules *python.ModuleResolver) []contract.Node {
	var out []contract.Node
	for _, f := range facts.Paths(python) {
		if p := python[f].Python; p != nil && p.Outbound != nil {
			out = append(out, newFileState(f, p, modules).listeners()...)
		}
	}
	return out
}

func link(in Input, files []string) ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
	l := &linker{in: in, external: map[string]bool{}, helpers: map[string]*helperUse{}}
	states := map[string]*fileState{}
	for _, f := range files {
		states[f] = newFileState(f, in.Python[f].Python, in.Modules)
	}
	l.model = identity.NewModel(in.Nodes).Declare(l.in.Declared)
	l.endpoints = outboundlink.New(in.Nodes)
	l.all = clients.NewStoredRouteMatcher(l.endpoints.Routes())
	for _, f := range files {
		l.file(states[f])
	}
	l.followHelpers(states)
	sort.SliceStable(l.nodes, func(i, j int) bool { return l.nodes[i].Identity < l.nodes[j].Identity })
	return l.nodes, l.edges, l.diags
}

// documentation reports a file in a documentation folder (row SI-7): a
// path segment docs or docs_src, or a versioned documentation copy.
func documentation(file string) bool {
	parts := strings.Split(file, "/")
	for _, p := range parts[:len(parts)-1] {
		if p == "docs" || p == "docs_src" || p == "versioned_docs" {
			return true
		}
	}
	return false
}

func (l *linker) file(st *fileState) {
	ev := evaluator{f: st}
	duplicates := map[string]int{}
	for _, c := range st.p.Outbound.Calls {
		q, ok := st.recognize(c)
		if !ok {
			continue
		}
		tag(rowOfHead(q.head))
		l.call(st, ev, c, q, duplicates)
	}
}

func rowOfHead(head string) string {
	for _, r := range outbound.PythonRows {
		for _, f := range r.Forms {
			if f == "call:"+head {
				return r.ID
			}
		}
	}
	return outbound.RowUnknown
}

// shownDefault is a literal default as a stored text may hold it: the
// classifier's masked value, or <withheld> for a withheld one.
func shownDefault(h *hole) string {
	shown, _, withheld := outbound.Redact(h.env, h.def)
	if withheld {
		return "<withheld>"
	}
	return shown
}

// mask replaces the literal defaults of environment reads in a source
// text by their shown form (masked or <withheld>): a secret never reaches
// a stored expression.
func mask(text string, alts []alternative) string {
	for _, a := range alts {
		for _, sg := range a.segs {
			if h := sg.hole; h != nil && h.env != "" && h.hasDefault && h.def != "" {
				text = strings.ReplaceAll(text, h.def, shownDefault(h))
			}
		}
	}
	return text
}

func maskText(text string, h *hole) string {
	if h == nil || !h.hasDefault || h.def == "" {
		return text
	}
	return strings.ReplaceAll(text, h.def, shownDefault(h))
}

// pathEntry is one alternative's stored path entry.
type pathEntry map[string]any

func urlText(e facts.RouteExpr) string {
	if e.Kind == "literal" {
		b, _ := json.Marshal(e.Name)
		return string(b)
	}
	if t := textOf(e); t != "" {
		return t
	}
	return e.Kind
}

func (l *linker) call(st *fileState, ev evaluator, c facts.PythonOutboundCall, q request, duplicates map[string]int) {
	file := st.file
	var alts []alternative
	text := q.library
	if q.head != outbound.CallUnreadLibrary {
		alts = ev.eval(q.url, c.Scope, 0)
		// The URL text loses its user information and secret query values.
		text = outbound.MaskURLText(mask(urlText(q.url), alts))
	}
	name := q.method + " " + text
	qualified := facts.Join(c.OwnerName, name)
	duplicates[file+"#"+qualified]++
	if n := duplicates[file+"#"+qualified]; n > 1 {
		qualified += fmt.Sprintf("@%d", n)
	}
	id := facts.ID("client_call", file, qualified)
	attrs := map[string]any{"library": q.library, "language": "python", "method": q.method, "url_expression": text, "wrapper": nil, "base": "none"}
	scope := testscope.Classify(file, l.in.Tests)
	if scope == testscope.Test {
		attrs["scope"] = "test"
	}
	var entries []pathEntry
	several := len(alts) > 1
	if several {
		tag("OB-A9")
		attrs["may_call_one_of"] = len(alts)
	}
	for _, alt := range alts {
		entries = append(entries, l.alternative(st, ev, c, q, alt, attrs, id, several, string(scope)))
	}
	if q.head == outbound.CallUnreadLibrary {
		// Row OB-PY9: a library Graphvein does not read; its URL is not
		// evaluated (a value in it is never stored).
		e := pathEntry{"template": nil, "origin": nil, "status": "dynamic", "match": nil, "candidates": []string{}, "candidate_count": 0,
			"resolution": "evaluated", "conditional": false}
		l.unplaced(e, q.method, outbound.Identity{Row: outbound.RowNotPlaced, Reason: outbound.ReasonLibraryNotRead}, string(scope))
		entries = append(entries, e)
	}
	statuses := map[string]bool{}
	for _, e := range entries {
		statuses[e["status"].(string)] = true
	}
	status := "dynamic"
	for _, s := range []string{"linked", "ambiguous", "test_only", "external", "unplaced", "wrapper", "unmatched", "dynamic"} {
		if statuses[s] {
			status = s
			break
		}
	}
	attrs["status"] = status
	paths := make([]any, len(entries))
	for i, e := range entries {
		paths[i] = map[string]any(e)
	}
	attrs["paths"] = paths
	if len(entries) == 1 {
		for _, k := range []string{"service_identity", "unplaced_reason", "external_host", "suggested_target", "declared_base", "declared_request_helper"} {
			if v, ok := entries[0][k]; ok {
				attrs[k] = v
			}
		}
	}
	span := c.Span
	data, _ := json.Marshal(attrs)
	l.nodes = append(l.nodes, contract.Node{Type: "node", Kind: "client_call", Level: 4, Identity: id, Name: name, QualifiedName: qualified,
		File: file, Span: &span, ContentHash: contract.ContentHash(data), Attributes: attrs})
	l.edges = append(l.edges, facts.Edge("contains", c.Owner, id, file, c.Span))
	for _, e := range entries {
		if h, _ := e["declared_request_helper"].(string); h != "" && l.helpers[h] != nil {
			l.helpers[h].inner = append(l.helpers[h].inner, len(l.nodes)-1)
		}
	}
}

// alternative reads one value of the URL: its form, base and path, the
// identity, and the link.
func (l *linker) alternative(st *fileState, ev evaluator, c facts.PythonOutboundCall, q request, alt alternative, attrs map[string]any, id string, several bool, scope string) pathEntry {
	e := pathEntry{"template": nil, "origin": nil, "status": "dynamic", "match": nil, "candidates": []string{}, "candidate_count": 0,
		"resolution": "evaluated", "conditional": several}
	u := classify(alt.segs, alt.joined)
	// A client's base (rows OB-PY4, OB-PY5, OB-A2).
	if q.client != nil && (q.client.base != nil || q.client.baseUnread) {
		u = l.onClient(st, ev, q, u)
	}
	if u.form == outbound.URLRelativeOnBase && q.client == nil {
		// A relative URL on a library without a base raises.
		u = urlForm{form: outbound.URLNotResolved}
	}
	if u.known && outbound.ResolvesDots[q.library] {
		// Row OB-A10: requests, httpx and aiohttp remove dot segments
		// before they send; urllib sends them as written.
		if p, ok := outbound.RemoveDots(u.path); ok && p != u.path {
			tag("OB-A10")
			u.path = p
		}
	}
	tag(formRow(u.form))
	e["form"] = u.form
	if j := baseJoin(u); j != outbound.JoinText {
		e["base_join"] = j
	}
	if len(alt.branches) > 0 {
		var refs []any
		for _, b := range alt.branches {
			refs = append(refs, map[string]any{"file": b.file, "line": b.line, "name": b.name})
		}
		e["branch"] = refs
	}
	if u.withheld {
		e["value_withheld"] = true
		return e
	}
	if u.known {
		e["template"] = displayPath(u)
	}
	setBase(attrs, e, u, several)
	// The identity question.
	var query identity.Query
	switch {
	case u.host != "":
		query = identity.Query{File: st.file, Host: u.host, Port: u.port, Scheme: u.scheme}
	case u.env != nil:
		query = identity.Query{File: st.file, Env: u.env.env, HostOnly: u.hostOnly, Default: u.env.def, HasDefault: u.env.hasDefault, Port: u.port, Scheme: u.scheme}
		if u.hostOnly && u.scheme == "" {
			query.Scheme = "http"
		}
	case u.form == outbound.URLTemplateOtherBase:
		l.settle(st, e, u, q, outbound.Identity{Row: outbound.RowNotPlaced, Reason: outbound.ReasonBaseNotRead}, id, c, scope, alt, baseAttrs(attrs, e, several))
		return e
	case u.parameter != "":
		// A URL passed to a helper: unplaced, so the Help kind can ask
		// which service its callers name, unless the function is a
		// declared request helper: its callers' URLs are read at each
		// call site (clients.request_helpers).
		fn := st.functionIdentity(u.parameterScope)
		if fn != "" && l.in.Declared.Helpers[fn] {
			tag("declared/helper")
			use := l.helpers[fn]
			if use == nil {
				use = &helperUse{function: fn, param: u.expression, method: q.method, library: q.library, head: q.head}
				l.helpers[fn] = use
			}
			e["status"] = "wrapper"
			e["declared_request_helper"] = fn
			e["url_parameter"] = map[string]any{"name": u.expression, "function": fn, "function_name": u.parameter}
			return e
		}
		tag("SI-6/" + outbound.ReasonURLFromParameter)
		l.unplaced(e, q.method, outbound.Identity{Row: outbound.RowNotPlaced, Reason: outbound.ReasonURLFromParameter}, scope)
		function := fn
		if function == "" {
			function = u.parameter
		}
		e["url_parameter"] = map[string]any{"name": u.expression, "function": function, "function_name": u.parameter}
		return e
	default:
		return e
	}
	docs := documentation(st.file)
	if u.host != "" && outbound.PlaceholderHost(u.host) && !outbound.LoopbackHost(u.host) && !docs {
		l.settle(st, e, u, q, outbound.Identity{Row: outbound.RowNotPlaced, Reason: outbound.ReasonPlaceholderHost}, id, c, scope, alt, baseAttrs(attrs, e, several))
		return e
	}
	wholeBase := ""
	base := baseAttrs(attrs, e, several)
	if !u.hostOnly && !u.composed && u.form == outbound.URLTemplateEnvBase {
		wholeBase, _ = base["base_expression"].(string)
	}
	query.Answered = l.in.Declared.Answers(outbound.BaseKey(base, e), wholeBase)
	p := l.model.Resolve(query)
	if p.Row == outbound.RowGatewayNotRead && u.known {
		p = l.model.Hop(p, finalPath(u, p.BasePath))
	}
	if docs && !precedesDocumentation(p) && (u.env != nil || u.host != "" && !outbound.PublicHost(u.host)) {
		l.documentation(st, e, u, q, id, c, scope, alt, "")
		return e
	}
	sid := identity.FromPlacement(p)
	sid.KeepAddressPath(func(basePath string) string { return finalPath(u, basePath) })
	if p.Status == identity.StatusPlaced || p.Status == identity.StatusExternal {
		// A value one arm of a branch picks (OB-A9): the branch
		// assumption SI-V19 of every arm it was taken from.
		for _, b := range alt.branches {
			sid = outboundlink.WithBranch(sid, b.file, b.line)
		}
	}
	switch {
	case sid.Placed:
		l.placed(st, e, u, q, p, sid, id, c, scope)
	case sid.ExternalHost != "":
		l.externalSystem(e, sid, id, c, len(alt.branches) > 0, scope, q.method)
	default:
		l.settle(st, e, u, q, sid, id, c, scope, alt, baseAttrs(attrs, e, several))
	}
	return e
}

// baseAttrs is where an alternative's base attributes are (setBase):
// the call's for a single alternative, the path entry's for several.
func baseAttrs(attrs map[string]any, e pathEntry, several bool) map[string]any {
	if several {
		return e
	}
	return attrs
}

// settle records an alternative no SI row places: declared external (row
// SI-D) or an example (row SI-D2) when graphvein.yaml lists its base key,
// else unplaced with its reason.
func (l *linker) settle(st *fileState, e pathEntry, u urlForm, q request, sid outbound.Identity, id string, c facts.PythonOutboundCall, scope string, alt alternative, base map[string]any) {
	key := outbound.BaseKey(base, e)
	switch l.in.Declared.Declared(key) {
	case outbound.IdentityDeclaredExternal:
		tag(outbound.RowDeclaredExternal)
		did := outboundlink.DeclaredExternal(key).WithAddress(sid)
		e["status"] = outbound.CallStatusExternal
		e["external_host"] = outboundlink.ExternalName(key)
		e["service_identity"] = outboundlink.IdentityAttribute(did)
		e["declared_base"] = key
		node, edge := outboundlink.DeclaredExternalRecord(id, st.file, c.Span, key)
		if !l.external[node.Identity] {
			l.external[node.Identity] = true
			l.nodes = append(l.nodes, node)
		}
		l.edges = append(l.edges, edge)
		return
	case outbound.IdentityDeclaredExample:
		tag(outbound.RowDeclaredExample)
		e["declared_base"] = key
		l.documentation(st, e, u, q, id, c, scope, alt, key)
		return
	case outbound.IdentityDeclaredService:
		// Row SI-D3: declared by you one of the project's services.
		tag(outbound.RowDeclaredService)
		value := l.in.Declared.Services[secretclass.StoredText(key)]
		p := l.model.DeclaredService(key, value)
		did := identity.FromPlacement(p).WithAddress(sid)
		e["declared_base"], e["declared_service"] = key, value
		if did.Placed {
			l.placed(st, e, u, q, p, did, id, c, scope)
			return
		}
		e["status"] = outbound.CallStatusUnplaced
		e["unplaced_reason"] = did.Reason
		e["service_identity"] = outboundlink.IdentityAttribute(did)
		return
	}
	// Row SI-D4: a declared value of the whole base expression.
	if expression, _ := base["base_expression"].(string); expression != "" && !u.hostOnly && !u.composed &&
		(u.form == outbound.URLTemplateEnvBase || u.form == outbound.URLTemplateOtherBase) {
		if v, declared := l.in.Declared.Value(expression); declared {
			base["declared_env_base"] = v.Attribute()
			if p, applies := l.model.DeclaredValue(st.file, v, u.path); applies {
				did := identity.FromPlacement(p).WithAddress(sid)
				switch {
				case did.Placed:
					l.placed(st, e, u, q, p, did, id, c, scope)
					return
				case did.ExternalHost != "":
					tag(outbound.RowDeclaredValue)
					e["status"] = outbound.CallStatusExternal
					e["external_host"] = strings.ToLower(did.ExternalHost)
					e["service_identity"] = outboundlink.IdentityAttribute(did)
					node, edge := outboundlink.External(id, st.file, c.Span, did, did.Confidence, false)
					if !l.external[node.Identity] {
						l.external[node.Identity] = true
						l.nodes = append(l.nodes, node)
					}
					l.edges = append(l.edges, edge)
					return
				}
				sid = did
			}
		}
	}
	l.unplaced(e, q.method, sid, scope)
}

// precedesDocumentation reports a placement by a row before SI-7 in the
// table (SI-1 to SI-5, SI-16, SI-11, SI-G rows).
func precedesDocumentation(p identity.Placement) bool {
	if p.Status != identity.StatusPlaced {
		return false
	}
	for _, r := range outbound.IdentityRows {
		if r.ID == outbound.RowDocumentation {
			return false
		}
		if r.ID == p.Row {
			return true
		}
	}
	return false
}

func formRow(form string) string {
	for _, r := range outbound.URLRows {
		if r.Forms[0] == "url:"+form {
			return r.ID
		}
	}
	return outbound.RowUnknown
}

// setBase records the base attributes: on the call for a single
// alternative, on the path entry for several.
func setBase(attrs map[string]any, e pathEntry, u urlForm, several bool) {
	target := attrs
	if several {
		target = e
	}
	base := "none"
	switch {
	case u.host != "" && !u.composed:
		e["origin"] = u.scheme + "://" + hostPort(u.host, u.port)
		target["authority"] = outbound.AuthorityLiteral
	case u.env != nil || u.form == outbound.URLTemplateOtherBase || u.composed:
		base = "unresolved"
	}
	target["base"] = base
	if several {
		e["base"] = base
	}
	if u.expression != "" && base == "unresolved" {
		target["base_expression"] = maskText(u.expression, u.env)
	}
	if u.env != nil {
		if u.hostOnly {
			target["authority"] = outbound.AuthorityComposed
			target["authority_host_env"] = u.env.env
			if u.port != "" {
				target["authority_port"] = u.port
			}
		} else {
			target["base_env"] = u.env.env
		}
		if u.env.hasDefault {
			if shown, _, withheld := outbound.Redact(u.env.env, u.env.def); !withheld {
				target["base_env_default"] = shown
			}
		}
	}
}

func hostPort(host, port string) string {
	if port == "" {
		return host
	}
	return host + ":" + port
}

// onClient joins a request URL to its client's base_url (OB-A2).
func (l *linker) onClient(st *fileState, ev evaluator, q request, u urlForm) urlForm {
	if u.form != outbound.URLRelativeOnBase {
		// An absolute URL replaces the base in httpx; aiohttp's handling
		// depends on its version (row OB-PY5): not read.
		if q.client.library == outbound.LibraryAiohttp {
			return urlForm{form: outbound.URLNotResolved}
		}
		return u
	}
	if q.client.library == outbound.LibraryAiohttp {
		tag("OB-PY5/version")
		return urlForm{form: outbound.URLTemplateOtherBase, expression: "aiohttp base_url (version not proven)", path: u.path, known: u.known}
	}
	if q.client.baseUnread || q.client.base == nil {
		return urlForm{form: outbound.URLNotResolved}
	}
	bases := ev.eval(*q.client.base, q.client.baseScope, 0)
	if len(bases) != 1 || len(bases[0].branches) > 0 {
		return urlForm{form: outbound.URLTemplateOtherBase, expression: textOf(*q.client.base), path: u.path, known: u.known}
	}
	b := classify(bases[0].segs, false)
	out := b
	out.form = outbound.URLRelativeOnBase
	if !u.known {
		out.known = false
		return out
	}
	switch {
	case b.host != "" && b.known:
		tag("OB-PY4/join")
		out.path = httpxMerge(b.path, u.path)
	case b.env != nil && !b.hostOnly:
		tag("OB-PY4/join")
		prefix := b.path
		if !b.known || prefix == "/" {
			prefix = ""
		}
		out.path = prefix + "\x00" + u.path
		out.joinPath = "httpx"
	case b.form == outbound.URLTemplateOtherBase:
		out.form = outbound.URLTemplateOtherBase
		out.path = httpxMerge(b.path, u.path)
	default:
		return urlForm{form: outbound.URLNotResolved}
	}
	return out
}

// finalPath joins the placement's base path and the call's path as the
// URL is built: string concatenation, the httpx merge (the code's base
// path and the request path separated by NUL), or urljoin with a rooted
// reference (the base path is replaced).
func finalPath(u urlForm, basePath string) string {
	switch u.joinPath {
	case "replace":
		return u.path
	case "httpx":
		code, req, _ := strings.Cut(u.path, "\x00")
		return httpxMerge(basePath+code, req)
	}
	if u.bare {
		// The base alone: its own path, read with a final slash.
		return strings.TrimSuffix(basePath, "/") + "/"
	}
	return outbound.JoinPath(basePath, u.path, outbound.JoinText)
}

// baseJoin is the base_join value of an alternative (row OB-A11).
func baseJoin(u urlForm) string {
	switch u.joinPath {
	case "replace":
		return outbound.JoinPyURL
	case "httpx":
		return outbound.JoinHTTPX
	}
	return outbound.JoinText
}

func displayPath(u urlForm) string {
	if u.joinPath == "httpx" {
		code, req, _ := strings.Cut(u.path, "\x00")
		return httpxMerge(code, req)
	}
	return u.path
}

// branchAssumption is the assumption of a value taken from one arm of an
// if chain or literal match (developer decision 2026-12-13).
func branchAssumption(alt alternative, target string) ([]any, float64, bool) {
	var out []any
	conf := 1.0
	for _, b := range alt.branches {
		text, ok := outbound.AssumptionText(outbound.AssumeBranch, map[string]string{"file:line": fmt.Sprintf("%s:%d", b.file, b.line), "target": target})
		if !ok {
			return nil, 0, false
		}
		c, _, ok := outbound.BranchBand()
		if !ok {
			return nil, 0, false
		}
		if c < conf {
			conf = c
		}
		out = append(out, map[string]any{"id": outbound.AssumeBranch, "text": text})
	}
	return out, conf, true
}

// placed links a call whose base names one endpoint (row PL-L8 inside
// the repository) with the shared server-side linker: only that
// endpoint's routes are candidates.
func (l *linker) placed(st *fileState, e pathEntry, u urlForm, q request, p identity.Placement, sid outbound.Identity, id string, c facts.PythonOutboundCall, scope string) {
	tag(outbound.RowProjectIdentity)
	e["service_identity"] = outboundlink.IdentityAttribute(sid)
	if !u.known {
		e["status"] = "dynamic"
		return
	}
	full := finalPath(u, p.BasePath)
	if p.GatewayPath != "" {
		full = p.GatewayPath
	}
	e["template"] = full
	r := l.endpoints.Link(sid, q.method, full, false, scope == "test")
	e["status"], e["match"], e["candidates"], e["candidate_count"] = r.Status, nilIfEmpty(r.Match), r.Candidates, r.Count
	if r.Reason != "" {
		tag("OB-A10")
		e["unplaced_reason"] = r.Reason
	}
	if r.Status != "linked" {
		return
	}
	e["assumes"] = r.Assumes
	e["confidence"] = r.Confidence
	l.edges = append(l.edges, outboundlink.Edge(id, r.Candidates[0], st.file, c.Span, r.Confidence))
}

func nilIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// documentation links a documentation example to the repository's own
// routes by the in-repository rules of the same form (row SI-7).
// A declared example (row SI-D2, key its base key) is read by the same
// rules and names the declaration.
func (l *linker) documentation(st *fileState, e pathEntry, u urlForm, q request, id string, c facts.PythonOutboundCall, scope string, alt alternative, declared string) {
	si := map[string]any{"row": outbound.RowDocumentation, "identity": outbound.IdentityDocumentation}
	if declared != "" {
		si = map[string]any{"row": outbound.RowDeclaredExample, "identity": outbound.IdentityDeclaredExample, "assumes": []string{outbound.AssumeDeclaredExample},
			"assumption_texts": []string{outbound.DeclaredText(outbound.AssumeDeclaredExample, declared)}}
	} else {
		tag(outbound.RowDocumentation)
	}
	e["service_identity"] = si
	if !u.known {
		return
	}
	path := displayPath(u)
	e["template"] = path
	req := clients.CallRequest{Method: q.method, Template: path, Scope: scope, Base: "unresolved"}
	if u.host != "" && !u.composed {
		req.Base, req.Origin = "none", u.scheme+"://"+hostPort(u.host, u.port)
	} else if declared == "" && u.env != nil && !u.hostOnly && !u.composed && u.joinPath != "replace" {
		// Rows AB-1 and AB-3 of docs/extract/clients.md: the variable is
		// taken to hold no path, unless the code's own default has one.
		req.LeftOut.Setting = u.env.env
		req.BaseNotDropped = u.env.hasDefault && clients.BasePathOf(u.env.def) != ""
	}
	r := l.all.Call(req)
	e["status"], e["match"], e["candidates"], e["candidate_count"] = r.Status, nilIfEmpty(r.Match), r.Candidates, r.CandidateCount
	if r.Status != "linked" {
		return
	}
	conf := r.Confidence
	assumes := append([]string{}, r.Assumes...)
	if slices.Contains(assumes, clients.AssumeOpenBase) {
		e[clients.BaseSettingAttribute] = req.LeftOut.Setting
	}
	if versioned(st.file) {
		assumes = append(assumes, clients.AssumeVersionedDocs)
	}
	if declared != "" {
		assumes = append(assumes, outbound.AssumeDeclaredExample)
		if outbound.DeclaredConfidence < conf {
			conf = outbound.DeclaredConfidence
		}
	}
	if len(alt.branches) > 0 {
		refs, bc, ok := branchAssumption(alt, "this repository")
		if !ok {
			e["status"] = "unmatched"
			return
		}
		if bc < conf {
			conf = bc
		}
		e["branch_assumes"] = refs
	}
	e["assumes"] = assumes
	e["confidence"] = conf
	l.edges = append(l.edges, contract.Edge{Type: "edge", Kind: "calls_route", Source: id, Target: r.Candidates[0], Provenance: "inferred", Confidence: conf,
		Evidence: []contract.Evidence{{File: st.file, Span: c.Span}}})
}

func versioned(file string) bool {
	parts := strings.Split(file, "/")
	for i := 0; i+2 < len(parts); i++ {
		if parts[i] == "versioned_docs" && strings.HasPrefix(parts[i+1], "version-") && len(parts[i+1]) > len("version-") {
			return true
		}
	}
	return false
}

// externalSystem records a call to an external system (rows SI-E1,
// SI-E2) with the shared record: one external_system node per host, a
// calls_external edge, a fact for SI-E1 and inferred at the band of its
// sets for SI-E2 or a value a branch picks. A set without confidence
// (a wrong adjudication) gives no record: the call stays unplaced.
func (l *linker) externalSystem(e pathEntry, sid outbound.Identity, id string, c facts.PythonOutboundCall, conditional bool, scope, method string) {
	confidence := 1.0
	if sid.Row == outbound.RowExternalResolved || conditional {
		var ok bool
		if confidence, ok = outboundlink.Confidence(sid.Row, sid.Assumes); !ok {
			l.unplaced(e, method, outbound.Identity{Row: outbound.RowNotPlaced, Reason: outbound.ReasonBaseNotRead}, scope)
			return
		}
	}
	e["status"] = outbound.CallStatusExternal
	e["external_host"] = strings.ToLower(sid.ExternalHost)
	e["service_identity"] = outboundlink.IdentityAttribute(sid)
	node, edge := outboundlink.External(id, fileOf(id), c.Span, sid, confidence, conditional)
	if !l.external[node.Identity] {
		l.external[node.Identity] = true
		l.nodes = append(l.nodes, node)
	}
	l.edges = append(l.edges, edge)
}

func fileOf(id string) string {
	_, file, _, _ := contract.ParseIdentity(id)
	return file
}

// unplaced records an unplaced alternative with its reason and, when its
// path matches exactly one literal route of the repository, the suggested
// target (never a link).
func (l *linker) unplaced(e pathEntry, method string, sid outbound.Identity, scope string) {
	if sid.Reason == "" {
		sid.Reason = outbound.ReasonBaseNotRead
	}
	e["status"] = outbound.CallStatusUnplaced
	e["unplaced_reason"] = sid.Reason
	e["service_identity"] = outboundlink.IdentityAttribute(sid)
	t, _ := e["template"].(string)
	if target, ok := l.endpoints.Suggested(method, t, false, scope == "test"); ok {
		e["suggested_target"] = target
	}
}
