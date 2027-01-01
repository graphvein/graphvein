package server

import (
	"encoding/json"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	entrypoint "github.com/graphvein/graphvein/internal/extract/entry"
	routepaths "github.com/graphvein/graphvein/internal/extract/routes"
	"github.com/graphvein/graphvein/internal/extract/rpc"
	"github.com/graphvein/graphvein/internal/routeservice"
)

// This file holds the pure parts of the API section (ADR 0042): transports,
// scope, source roots and the coverage counts of docs/cli/serve.md. Nothing
// here reads the store, so every count can be tested on hand-built slices.

// transport describes one kind of API boundary. The node kind decides the
// transport; a node's own transport attribute is never consulted, so an
// external indexer cannot move a node between tables.
type transport struct {
	Name         string
	EndpointKind string
	CallKind     string
	CallEdge     string
	ExposeEdge   string
	// Known lists the call statuses this Graphvein version documents for
	// the transport; any other value gets the status_unknown reason.
	Known map[string]bool
	// NoCalls marks a transport whose callers are not modelled (T104 rows
	// EF-20..EF-22: CLI commands and MCP tools are invoked from outside
	// the repository): it has no call kind, its summary says
	// calls_modelled false and never_called null, and its rows have no
	// caller_count.
	NoCalls bool
	// HandlerAttr is the endpoint attribute holding the handler's
	// identity ("handler" for the call transports, "handler_identity" for
	// CLI commands and MCP tools, whose "handler" is the handler kind).
	HandlerAttr string
	// FrameworkAttr is the endpoint attribute the summary's frameworks
	// list reads ("library" for MCP tools).
	FrameworkAttr string
}

var (
	httpTransport = transport{
		Name: "http", EndpointKind: "route", CallKind: "client_call", CallEdge: "calls_route", ExposeEdge: "exposes_route",
		HandlerAttr: "handler", FrameworkAttr: "framework",
		Known: setOf("linked", "ambiguous", "unmatched", clients.StatusPossible, "dynamic", "test_only", "wrapper", "generated", "external", "unplaced"),
	}
	tauriTransport = transport{
		Name: "tauri_ipc", EndpointKind: "ipc_command", CallKind: "ipc_call", CallEdge: "invokes_command", ExposeEdge: "exposes_command",
		HandlerAttr: "handler", FrameworkAttr: "framework",
		Known: setOf("dynamic", "registry_unproven", "acl_possible", "ambiguous", "shadow_possible", "unknown_command",
			"test_only", "unmatched", "plugin", "global_unlinked", "linked", "wrapper",
			// Electron messages (ADR 0155) are records of the same kinds.
			"handler_unread", "other_method", "page_handler", "bridge_unread", "several_channels", "app_unknown", "not_let_through"),
	}
	// actionTransport is the React server action transport of Next.js
	// (T024b, ADR 0077): only proven uses are stored, so every call is
	// linked.
	actionTransport = transport{
		Name: "server_action", EndpointKind: "server_action", CallKind: "action_call", CallEdge: "calls_action", ExposeEdge: "exposes_action",
		HandlerAttr: "handler", FrameworkAttr: "framework",
		Known: setOf("linked"),
	}
	// rpcTransport is the remote procedures of every framework (ADR
	// 0104): the attributes framework and transport say which.
	rpcTransport = transport{
		Name: rpc.Transport, EndpointKind: rpc.KindProcedure, CallKind: rpc.KindCall, CallEdge: rpc.EdgeCalls, ExposeEdge: rpc.EdgeExposes,
		HandlerAttr: "handler", FrameworkAttr: "framework", Known: setOf(rpc.Statuses...),
	}
	// cliTransport and mcpTransport are the CLI commands and MCP tools of
	// T104 (ADR 0103, rows EF-20 and EF-21): no call kind, callers not
	// modelled.
	cliTransport = transport{
		Name: entrypoint.TransportCLI, EndpointKind: entrypoint.KindCommand, ExposeEdge: entrypoint.EdgeExposesCommand,
		NoCalls: true, HandlerAttr: "handler_identity", FrameworkAttr: "framework", Known: setOf(),
	}
	mcpTransport = transport{
		Name: entrypoint.TransportMCP, EndpointKind: entrypoint.KindTool, ExposeEdge: entrypoint.EdgeExposesTool,
		NoCalls: true, HandlerAttr: "handler_identity", FrameworkAttr: "library", Known: setOf(),
	}
	// transports is the fixed response order.
	transports = []transport{httpTransport, tauriTransport, actionTransport, rpcTransport, cliTransport, mcpTransport}
)

// transportNames are the transport names in response order, for messages.
func transportNames() string {
	names := make([]string, 0, len(transports))
	for _, t := range transports {
		names = append(names, t.Name)
	}
	return strings.Join(names[:len(names)-1], ", ") + " or " + names[len(names)-1]
}

func setOf(values ...string) map[string]bool {
	out := make(map[string]bool, len(values))
	for _, v := range values {
		out[v] = true
	}
	return out
}

// transportFor returns the transport whose endpoint kind is kind.
func transportFor(kind string) (transport, bool) {
	for _, t := range transports {
		if t.EndpointKind == kind {
			return t, true
		}
	}
	return transport{}, false
}

// Scope parameter values.
const (
	scopeProduction = "production"
	scopeTest       = "test"
	scopeAll        = "all"
	// scopeDocumentation selects the calls in documentation examples
	// (T124, ADR 0109, row DS-A1): scope attribute "documentation".
	scopeDocumentation = "documentation"
	// scopeWithDocumentation is production with the documentation
	// examples switched back on (row DS-A1): tests stay out.
	scopeWithDocumentation = "with_documentation"
)

// inScope applies the scope parameter: production is a node without a
// scope attribute, test is scope "test", all is every node. Any other scope
// value is unknown, so it is only in all (unknown is not production).
func inScope(n contract.Node, scope string) bool {
	value, present := n.Attributes["scope"]
	switch scope {
	case scopeProduction:
		return !present
	case scopeTest:
		return value == "test"
	case scopeDocumentation:
		return value == scopeDocumentation
	case scopeWithDocumentation:
		return !present || value == scopeDocumentation
	default:
		return true
	}
}

// endpointInScope applies the scope parameter to an endpoint: the
// documentation scope lists the production endpoints, which the examples
// call (row DS-A1); every other scope as inScope.
func endpointInScope(n contract.Node, scope string) bool {
	if scope == scopeDocumentation || scope == scopeWithDocumentation {
		return inScope(n, scopeProduction)
	}
	return inScope(n, scope)
}

// unknownScope reports a scope attribute that is neither absent nor
// "test" nor "documentation".
func unknownScope(n contract.Node) bool {
	value, present := n.Attributes["scope"]
	return present && value != "test" && value != scopeDocumentation
}

// documentationScoped reports a node labelled as documentation (row
// DS-L1).
func documentationScoped(n contract.Node) bool {
	return n.Attributes["scope"] == scopeDocumentation
}

// statusOf is the raw call status; a missing or non-string status is "".
func statusOf(n contract.Node) string {
	s, _ := n.Attributes["status"].(string)
	return s
}

// stringAttr returns a string attribute, or nil when it is absent, null or
// not a string.
func stringAttr(n contract.Node, key string) *string {
	if s, ok := n.Attributes[key].(string); ok {
		return &s
	}
	return nil
}

// boolAttr is true only for a stored true; absent means false.
func boolAttr(attrs map[string]any, key string) bool {
	v, _ := attrs[key].(bool)
	return v
}

// objects returns the object elements of an array attribute, skipping
// anything else, so a malformed external attribute cannot fail a request.
func objects(v any) []map[string]any {
	items, _ := v.([]any)
	out := make([]map[string]any, 0, len(items))
	for _, item := range items {
		if m, ok := item.(map[string]any); ok {
			out = append(out, m)
		}
	}
	return out
}

// strings of an array attribute; non-strings are skipped.
func stringList(v any) []string {
	items, _ := v.([]any)
	out := make([]string, 0, len(items))
	for _, item := range items {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// sourceRoot is the application folder rule the views share with the
// services of routes (routeservice.SourceRoot).
func sourceRoot(file string, stored map[string]bool) (root string, manifest *string) {
	return routeservice.SourceRoot(file, stored)
}

// lessRoot orders source roots: "." first, then byte order.
func lessRoot(a, b string) bool {
	if a == "." || b == "." {
		return a == "." && b != "."
	}
	return a < b
}

// rootFinder caches source roots per file for one request.
type rootFinder struct {
	stored map[string]bool
	cache  map[string]rootResult
}

type rootResult struct {
	root     string
	manifest *string
}

func newRootFinder(hashes map[string]string) *rootFinder {
	stored := make(map[string]bool, len(hashes))
	for p := range hashes {
		stored[p] = true
	}
	return &rootFinder{stored: stored, cache: map[string]rootResult{}}
}

func (f *rootFinder) find(file string) rootResult {
	if r, ok := f.cache[file]; ok {
		return r
	}
	root, manifest := sourceRoot(file, f.stored)
	r := rootResult{root, manifest}
	f.cache[file] = r
	return r
}

// callCounts are the call figures of one transport (docs/cli/serve.md).
type callCounts struct {
	Total             int            `json:"total"`
	ByStatus          map[string]int `json:"by_status"`
	LinkedWithoutEdge int            `json:"linked_without_edge"`
	EdgesFromUnlinked int            `json:"edges_from_unlinked"`
	UnknownScope      int            `json:"unknown_scope"`
	// ProjectByStatus (serve --project, HTTP only; T022 MR-UI) counts the
	// same calls by their project-scope status (projectCallStatus):
	// linked_across and ambiguous_across replace the repository's status
	// of calls the link pass decided across repositories. ByStatus keeps
	// the repository's own statuses.
	ProjectByStatus map[string]int `json:"project_by_status,omitempty"`
}

// rootCounts are the call figures of one source root.
type rootCounts struct {
	Root     string         `json:"root"`
	Manifest *string        `json:"manifest"`
	Total    int            `json:"total"`
	ByStatus map[string]int `json:"by_status"`
	// ProjectByStatus is the root's calls by project-scope status (serve
	// --project, HTTP only).
	ProjectByStatus map[string]int `json:"project_by_status,omitempty"`
}

// addProjectCounts fills ProjectByStatus of the counts and of every root
// from status, with the same scope and root rules as countCoverage.
func addProjectCounts(cov *transportSummary, calls []contract.Node, scope string, root *string, roots *rootFinder, status func(contract.Node) string) {
	cov.Calls.ProjectByStatus = map[string]int{}
	byRoot := map[string]map[string]int{}
	for _, c := range calls {
		if !inScope(c, scope) {
			continue
		}
		r := roots.find(c.File).root
		s := status(c)
		if byRoot[r] == nil {
			byRoot[r] = map[string]int{}
		}
		byRoot[r][s]++
		if root == nil || r == *root {
			cov.Calls.ProjectByStatus[s]++
		}
	}
	for i := range cov.Roots {
		cov.Roots[i].ProjectByStatus = byRoot[cov.Roots[i].Root]
		if cov.Roots[i].ProjectByStatus == nil {
			cov.Roots[i].ProjectByStatus = map[string]int{}
		}
	}
}

// coverage is the result of counting one transport.
type coverage struct {
	Endpoints   []contract.Node
	Calls       callCounts
	Roots       []rootCounts
	NeverCalled int
	// Callers maps an endpoint identity to its number of distinct in-scope
	// (and in-root) callers with a stored call edge to it.
	Callers map[string]int
	// DocumentationCalls counts, in production scope, the calls in
	// documentation examples the counts leave out (row DS-A1), and
	// DocumentationCallers those with a stored call edge per endpoint.
	DocumentationCalls   int
	DocumentationCallers map[string]int
}

// countCoverage applies the count definitions to one transport. endpoints
// and calls are every stored node of the transport's kinds; edges are the
// stored call edges into the endpoints. root, when non-nil, restricts the
// calls (not the per-root breakdown) to one source root.
func countCoverage(endpoints, calls []contract.Node, edges []contract.Edge, scope string, root *string, roots *rootFinder) coverage {
	out := coverage{Calls: callCounts{ByStatus: map[string]int{}}, Roots: []rootCounts{}, Callers: map[string]int{}, Endpoints: []contract.Node{}}
	for _, e := range endpoints {
		if endpointInScope(e, scope) {
			out.Endpoints = append(out.Endpoints, e)
		}
	}
	endpointIDs := make(map[string]bool, len(endpoints))
	for _, e := range endpoints {
		endpointIDs[e.Identity] = true
	}
	edgesFrom := map[string]int{}
	for _, x := range edges {
		if endpointIDs[x.Target] {
			edgesFrom[x.Source]++
		}
	}
	selected := map[string]bool{}
	documentation := map[string]bool{}
	byRoot := map[string]*rootCounts{}
	for _, c := range calls {
		if scope == scopeProduction && documentationScoped(c) && (root == nil || roots.find(c.File).root == *root) {
			// Row DS-A1: what production scope leaves out of the
			// counts, counted so the answer can say so.
			documentation[c.Identity] = true
			out.DocumentationCalls++
		}
		if !inScope(c, scope) {
			continue
		}
		r := roots.find(c.File)
		rc := byRoot[r.root]
		if rc == nil {
			rc = &rootCounts{Root: r.root, Manifest: r.manifest, ByStatus: map[string]int{}}
			byRoot[r.root] = rc
		}
		status := statusOf(c)
		rc.Total++
		rc.ByStatus[status]++
		if root != nil && r.root != *root {
			continue
		}
		selected[c.Identity] = true
		out.Calls.Total++
		out.Calls.ByStatus[status]++
		if unknownScope(c) {
			out.Calls.UnknownScope++
		}
		switch {
		case status == "linked" && edgesFrom[c.Identity] == 0:
			out.Calls.LinkedWithoutEdge++
		case status != "linked" && edgesFrom[c.Identity] > 0:
			out.Calls.EdgesFromUnlinked++
		}
	}
	for _, rc := range byRoot {
		out.Roots = append(out.Roots, *rc)
	}
	sort.Slice(out.Roots, func(i, j int) bool { return lessRoot(out.Roots[i].Root, out.Roots[j].Root) })
	seen := map[[2]string]bool{}
	for _, x := range edges {
		key := [2]string{x.Source, x.Target}
		if !endpointIDs[x.Target] || seen[key] {
			continue
		}
		if documentation[x.Source] {
			seen[key] = true
			if out.DocumentationCallers == nil {
				out.DocumentationCallers = map[string]int{}
			}
			out.DocumentationCallers[x.Target]++
			continue
		}
		if !selected[x.Source] {
			continue
		}
		seen[key] = true
		out.Callers[x.Target]++
	}
	if scope == scopeDocumentation {
		// Row DS-A1 (T124 review follow-up): the documentation scope
		// lists only the endpoints some documentation example calls; an
		// endpoint no example calls is not "never called" in a scope that
		// holds examples only.
		called := []contract.Node{}
		for _, e := range out.Endpoints {
			if out.Callers[e.Identity] > 0 {
				called = append(called, e)
			}
		}
		out.Endpoints = called
		return out
	}
	for _, e := range out.Endpoints {
		if out.Callers[e.Identity] == 0 {
			out.NeverCalled++
		}
	}
	return out
}

// displayPath picks the path shown for a route in a scope: the first
// composed path whose entry is in scope, else the first path; nil when the
// route has no composed path.
//
// Only full composed paths count: a Next.js entry whose basePath is not
// read (row NX-R4) holds the template without the base and is shown by
// prefixPath instead (decision U6 of T033), never as a full path.
func displayPath(paths []map[string]any, scope string) *string {
	paths = fullPaths(paths)
	if len(paths) == 0 {
		return nil
	}
	chosen := paths[0]
	for _, p := range paths {
		isTest := p["scope"] == "test"
		if scope == scopeTest && isTest || scope != scopeTest && !isTest {
			chosen = p
			break
		}
	}
	if s, ok := servedPath(chosen); ok {
		return &s
	}
	return nil
}

// routePath is the full path a view shows for route n in scope
// (displayPath), except that a production or all-scope view never shows a
// path composed only through test-scope mounts as the route's path while
// the route has a production path whose prefix the code does not fix
// (T057, row UP-29): the test harness's prefix is not the production
// prefix, so the view shows the unknown-prefix path instead (nil here).
func routePath(n contract.Node, scope string) *string {
	paths := objects(n.Attributes["paths"])
	if scope != scopeTest && !hasProductionFullPath(paths) {
		for _, p := range routepaths.PrefixUnknownPaths(n.Attributes) {
			if p.Scope != scopeTest {
				return nil
			}
		}
	}
	return displayPath(paths, scope)
}

// hasProductionFullPath reports whether some stored path entry is a full
// composed path that is not test scope.
func hasProductionFullPath(paths []map[string]any) bool {
	for _, p := range fullPaths(paths) {
		if p["scope"] != "test" {
			return true
		}
	}
	return false
}

// fullPaths keeps the stored path entries that are full composed paths
// (routepaths.FullPathEntry).
func fullPaths(paths []map[string]any) []map[string]any {
	out := make([]map[string]any, 0, len(paths))
	for _, p := range paths {
		if routepaths.FullPathEntry(p) {
			out = append(out, p)
		}
	}
	return out
}

// storedPrefixEntries are a route's stored path entries whose prefix the
// code does not fix: its unresolved_prefix_paths entries and its "paths"
// entries that are not full paths (NX-R4).
func storedPrefixEntries(n contract.Node) []map[string]any {
	out := objects(n.Attributes[routepaths.UnknownPrefixAttribute])
	for _, p := range objects(n.Attributes["paths"]) {
		if !routepaths.FullPathEntry(p) {
			out = append(out, p)
		}
	}
	return out
}

// prefixPath is the unknown-prefix path a view shows for a route without a
// full path in scope (T033 rows UP-29, UP-33): its display form ("…" for
// the prefix the code does not fix); nil when the route has a full path or
// no unknown-prefix path.
func prefixPath(n contract.Node, scope string) *string {
	if routePath(n, scope) != nil {
		return nil
	}
	if p := routepaths.ShownPrefixPath(routepaths.PrefixUnknownPaths(n.Attributes), scope); p != nil {
		return &p.Path
	}
	return nil
}

// servedPath is one composed path as served. The stored template is
// normalized without a trailing slash; a FastAPI path records the served
// slash as trailing_slash (ADR 0019), so the path is the one served (T025).
func servedPath(p map[string]any) (string, bool) {
	s, ok := p["template"].(string)
	if !ok {
		return "", false
	}
	if p["trailing_slash"] == true && s != "/" {
		s += "/"
	}
	return s, true
}

// ServedPath is one path a route is served at, with the scope of its
// composition: "test" when the entry that mounts it is test code, else
// "production" (the scope displayPath chooses by).
type ServedPath struct {
	Path  string `json:"path"`
	Scope string `json:"scope"`
}

// ServedPaths is every path a route is served at, in stored order and
// without repeats: each composed path as displayPath writes it, with its
// scope. The endpoints view shows one of them (path) and counts them
// (path_count); the MCP server matches a path filter or a "METHOD /path"
// target against the ones in the request's scope (T030 review), so
// a router mounted twice is found under either mount and a test-only
// mount is never a production path.
func ServedPaths(n contract.Node) []ServedPath {
	out := []ServedPath{}
	seen := map[ServedPath]bool{}
	for _, p := range fullPaths(objects(n.Attributes["paths"])) {
		path, ok := servedPath(p)
		if !ok {
			continue
		}
		sp := ServedPath{Path: path, Scope: scopeProduction}
		if p["scope"] == "test" {
			sp.Scope = scopeTest
		}
		if !seen[sp] {
			seen[sp] = true
			out = append(out, sp)
		}
	}
	return out
}

// routeFlags lists the stored facts the endpoint list marks on a route.
//
// A route without a full path is "prefix_unresolved" when it has a path
// whose prefix the code does not fix (T033 row UP-29: shown with "…"),
// "shadowed" when an earlier mount takes every composed path
// (shadowed_paths), "path_withheld" when it is a registration whose path
// the Go linker withholds (withheld holds its site: couldn't-read row
// CR-44, ADR 0089 Revision 5), else "unmounted" (no composed path stored;
// the views say "path not known": no stored fact proves the route is
// unreachable).
// "path_assumed" marks a route with a path that rests on an assumption (GR-V5,
// RO-V1, RO-V2), also one whose prefix is not known (NX-V4).
func routeFlags(n contract.Node, withheld map[routepaths.RouteSite]bool) []string {
	paths := fullPaths(objects(n.Attributes["paths"]))
	prefixed := routepaths.PrefixUnknownPaths(n.Attributes)
	flags := []string{}
	if len(paths) == 0 {
		switch {
		case len(prefixed) > 0:
			flags = append(flags, "prefix_unresolved")
		case len(objects(n.Attributes[routepaths.ShadowedAttribute])) > 0:
			// Every path is withheld because an earlier mount takes it
			// (route_shadowed): the route is
			// mounted.
			flags = append(flags, "shadowed")
		case routepaths.PathWithheld(n, withheld):
			// The route is found, but another pattern or route may answer
			// its path (row CR-44): withheld, not unmounted.
			flags = append(flags, "path_withheld")
		default:
			flags = append(flags, "unmounted")
		}
	}
	for _, p := range paths {
		if len(stringList(p["assumptions"])) > 0 {
			// A path that rests on an assumption (GR-V5 wrappers, RO-V1
			// and RO-V2 route order): the view names it.
			flags = append(flags, "path_assumed")
			break
		}
	}
	if len(paths) == 0 && slices.ContainsFunc(prefixed, func(p routepaths.PrefixUnknownPath) bool { return len(p.Assumptions) > 0 }) {
		flags = append(flags, "path_assumed")
	}
	conditional, testPaths := false, false
	for _, p := range paths {
		conditional = conditional || boolAttr(p, "conditional")
		testPaths = testPaths || p["scope"] == "test"
	}
	if len(paths) == 0 {
		for _, e := range storedPrefixEntries(n) {
			conditional = conditional || boolAttr(e, "conditional")
			testPaths = testPaths || e["scope"] == "test"
		}
	}
	if conditional {
		flags = append(flags, "conditional")
	}
	if testPaths {
		flags = append(flags, "test_paths")
		if n.Attributes["scope"] != scopeTest && !slices.ContainsFunc(append(slices.Clone(paths), storedPrefixEntries(n)...), func(p map[string]any) bool { return p["scope"] != scopeTest }) {
			flags = append(flags, "test_paths_only")
		}
	}
	inline := boolAttr(n.Attributes, "handler_inline")
	if inline {
		flags = append(flags, "handler_inline")
	}
	if stringAttr(n, "handler") == nil && !inline {
		flags = append(flags, "handler_unresolved")
	}
	sort.Strings(flags)
	return flags
}

// commandFlags lists the stored facts the endpoint list marks on a command.
func commandFlags(n contract.Node) []string {
	flags := []string{}
	for _, key := range []string{"cfg_gated", "test_only", "unreachable"} {
		if boolAttr(n.Attributes, key) {
			flags = append(flags, key)
		}
	}
	switch n.Attributes["registry"] {
	case "unproven":
		flags = append(flags, "unproven_registry")
	case "plugin":
		flags = append(flags, "plugin_registry")
	}
	if stringAttr(n, "command") == nil {
		flags = append(flags, "unresolved_entry")
	}
	if boolAttr(n.Attributes, "one_page") {
		flags = append(flags, "one_page")
	}
	sort.Strings(flags)
	return flags
}

// actionFlags lists the stored facts the endpoint list marks on a server
// action: an inline action without a name, an action whose implementing
// function has no node.
func actionFlags(n contract.Node) []string {
	flags := []string{}
	if stringAttr(n, "action") == nil {
		flags = append(flags, "anonymous")
	}
	if stringAttr(n, "handler") == nil {
		flags = append(flags, "handler_unresolved")
	}
	if n.Attributes["action_scope"] == "inline" {
		flags = append(flags, "inline")
	}
	if unreadUses(n) {
		flags = append(flags, "unread_use")
	}
	sort.Strings(flags)
	return flags
}

// unreadUses reports a server action that an unread use (an action
// passed as a prop or argument, a conditional or member read the linker
// does not link) may reach: such an action is never reported as never
// called (T024b R1).
func unreadUses(n contract.Node) bool {
	switch v := n.Attributes["unread_uses"].(type) {
	case float64:
		return v > 0
	case int:
		return v > 0
	case int64:
		return v > 0
	case json.Number:
		f, err := v.Float64()
		return err == nil && f > 0
	}
	return false
}

// methodRank orders HTTP methods as the endpoint list shows them; other
// methods follow in byte order.
func methodRank(method *string) int {
	if method == nil {
		return len(methodOrder) + 1
	}
	for i, m := range methodOrder {
		if *method == m {
			return i
		}
	}
	return len(methodOrder)
}

var methodOrder = []string{"GET", "HEAD", "POST", "PUT", "PATCH", "DELETE", "OPTIONS", "ANY"}

// lessNullLast compares optional strings with nil after every value.
func lessNullLast(a, b *string) (less, equal bool) {
	switch {
	case a == nil && b == nil:
		return false, true
	case a == nil:
		return false, false
	case b == nil:
		return true, false
	case *a == *b:
		return false, true
	default:
		return *a < *b, false
	}
}

// frameworksOf lists the distinct framework attributes (attr) of nodes,
// sorted.
func frameworksOf(nodes []contract.Node, attr string) []string {
	seen := map[string]bool{}
	out := []string{}
	for _, n := range nodes {
		if f := stringAttr(n, attr); f != nil && !seen[*f] {
			seen[*f] = true
			out = append(out, *f)
		}
	}
	sort.Strings(out)
	return out
}

// lessBySite orders call nodes by file, span start, then identity, so lists
// read in source order. Nodes without a span sort before spanned ones of
// the same file.
func lessBySite(a, b contract.Node) bool {
	if a.File != b.File {
		return a.File < b.File
	}
	al, ac, bl, bc := -1, -1, -1, -1
	if a.Span != nil {
		al, ac = a.Span.StartLine, a.Span.StartColumn
	}
	if b.Span != nil {
		bl, bc = b.Span.StartLine, b.Span.StartColumn
	}
	if al != bl {
		return al < bl
	}
	if ac != bc {
		return ac < bc
	}
	return a.Identity < b.Identity
}

// cliRow is one CLI command of the endpoint list (T104 row EF-23): the
// command name (null for a program's root), its path below the program,
// the program when proven, the aliases when stored (null: not known),
// the handler kind and identity. It has no caller_count: callers are not
// modelled.
type cliRow struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Command      *string  `json:"command"`
	Path         []string `json:"path"`
	Program      *string  `json:"program"`
	Aliases      []string `json:"aliases"`
	Handler      *string  `json:"handler"`
	HandlerID    *string  `json:"handler_id"`
	Framework    *string  `json:"framework"`
	VersionBasis *string  `json:"version_basis"`
	File         string   `json:"file"`
	Line         *int     `json:"line"`
	Scope        any      `json:"scope"`
	Flags        []string `json:"flags"`
	// Service is as a route row's.
	Service string `json:"service,omitempty"`
	entryRowTier
}

// mcpRow is one MCP tool of the endpoint list (row EF-25): the tool name,
// title and hints as stored (hints only from literals, null when not
// known), the served names when a composition is proven, the library,
// the handler kind and identity. No caller_count.
type mcpRow struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	Tool         *string  `json:"tool"`
	Title        *string  `json:"title"`
	ReadOnly     *bool    `json:"read_only"`
	Destructive  *bool    `json:"destructive"`
	ServedNames  []string `json:"served_names"`
	Handler      *string  `json:"handler"`
	HandlerID    *string  `json:"handler_id"`
	Library      *string  `json:"library"`
	VersionBasis *string  `json:"version_basis"`
	File         string   `json:"file"`
	Line         *int     `json:"line"`
	Scope        any      `json:"scope"`
	Flags        []string `json:"flags"`
	// Service is as a route row's.
	Service string `json:"service,omitempty"`
	entryRowTier
}

// entryRowTier is the tier of a CLI or MCP row in an answer that is not
// fact only (tier inferred or all, row EF-31): the tier, and for an
// inferred row the assumption ids (texts in the envelope's assumptions)
// and the library release read (EA-2). A fact answer leaves them out:
// every row of it is a fact.
type entryRowTier struct {
	Tier        string   `json:"tier,omitempty"`
	Assumes     []string `json:"assumes,omitempty"`
	VersionRead *string  `json:"version_read,omitempty"`
	// ReleasesRead lists every library release an inferred row read under
	// EA-2 when it read more than one (row EF-15).
	ReleasesRead []libraryRelease `json:"releases_read,omitempty"`
	// Evidence and Adjudicated are an inferred row's evidence band and
	// the number of adjudicated claims it rests on (row EF-17).
	Evidence    *string `json:"evidence,omitempty"`
	Adjudicated *int    `json:"adjudicated,omitempty"`
	// Refines, in an inferred answer, marks the refinement of a fact
	// record (row EF-18): the fact record's identity (the row's own id),
	// with Adds and Removes (what the inferred tier states beyond the fact
	// record) and the refinement's Confidence; the row shows the record as
	// the inferred tier states it. Absent on an inferred-only row.
	Refines    *string        `json:"refines,omitempty"`
	Adds       map[string]any `json:"adds,omitempty"`
	Removes    []string       `json:"removes,omitempty"`
	Confidence *float64       `json:"confidence,omitempty"`
	// Refinement is, in an answer of both tiers, a fact row's inferred
	// details attached to it (row EF-18), not a row of its own.
	Refinement *refinementDoc `json:"refinement,omitempty"`
}

// rowTier is the entryRowTier of a node for the requested tier. In an
// inferred answer a refined fact record (row EF-18) is its refinement:
// node is then the record as the inferred tier states it
// (entrypoint.InferredView) and fact the stored fact record.
func rowTier(n contract.Node, tier string) entryRowTier {
	if tier == tierFact {
		return entryRowTier{}
	}
	f := entryTierOf(n)
	out := entryRowTier{Tier: f.Tier, Assumes: f.Assumes, VersionRead: f.VersionRead, ReleasesRead: f.ReleasesRead, Evidence: f.Evidence, Adjudicated: f.Adjudicated}
	if tier == tierAll {
		out.Refinement = newRefinementDoc(n, false)
	}
	return out
}

// refinementRow is the entryRowTier of the refinement of a fact record in
// an inferred answer (row EF-18): tier inferred, the refinement's
// assumptions, band and confidence, refines naming the fact record, and
// what it adds and removes.
func refinementRow(fact contract.Node) entryRowTier {
	doc := newRefinementDoc(fact, false)
	id := fact.Identity
	return entryRowTier{Tier: tierInferred, Assumes: doc.Assumes, VersionRead: doc.VersionRead, ReleasesRead: doc.ReleasesRead, Evidence: doc.Evidence, Adjudicated: doc.Adjudicated,
		Refines: &id, Adds: doc.Adds, Removes: doc.Removes, Confidence: doc.Confidence}
}

// optionalBool is a stored boolean attribute, nil when absent or not a
// boolean (not known, never false).
func optionalBool(attrs map[string]any, key string) *bool {
	if v, ok := attrs[key].(bool); ok {
		return &v
	}
	return nil
}

// optionalList is a string list attribute, nil when absent.
func optionalList(attrs map[string]any, key string) []string {
	if _, ok := attrs[key].([]any); !ok {
		return nil
	}
	return stringList(attrs[key])
}

// entryHandlerFlags are the flags of the stored handler kind and version
// basis that CLI and MCP rows share.
func entryHandlerFlags(n contract.Node, flags []string) []string {
	switch n.Attributes["handler"] {
	case entrypoint.HandlerInline:
		flags = append(flags, "handler_inline")
	case entrypoint.HandlerUnproven:
		flags = append(flags, "handler_unproven")
	case entrypoint.HandlerExecutable:
		flags = append(flags, "handler_executable")
	}
	if n.Attributes["version_basis"] == entrypoint.BasisUnknown {
		flags = append(flags, "version_unknown")
	}
	// Own flag names: a route's "conditional" and "shadowed" are about
	// its paths, these about the registration.
	if boolAttr(n.Attributes, "conditional") {
		flags = append(flags, "registered_conditionally")
	}
	if boolAttr(n.Attributes, "shadowed") {
		flags = append(flags, "registration_shadowed")
	}
	return flags
}

// cliFlags lists the stored facts the endpoint list marks on a CLI
// command (row EF-24).
func cliFlags(n contract.Node) []string {
	flags := []string{}
	for _, key := range []string{"hidden", "deprecated"} {
		if boolAttr(n.Attributes, key) {
			flags = append(flags, key)
		}
	}
	if v, ok := n.Attributes["runnable"].(bool); ok && !v {
		flags = append(flags, "not_runnable")
	}
	flags = entryHandlerFlags(n, flags)
	sort.Strings(flags)
	return flags
}

// mcpFlags lists the stored facts the endpoint list marks on an MCP tool
// (row EF-26).
func mcpFlags(n contract.Node) []string {
	flags := []string{}
	for _, key := range []string{"runtime_changed", "runtime_changed_unknown", "task", "served_names_unknown"} {
		if boolAttr(n.Attributes, key) {
			flags = append(flags, key)
		}
	}
	if v, ok := n.Attributes["served"].(bool); ok && !v {
		flags = append(flags, "not_served")
	}
	flags = entryHandlerFlags(n, flags)
	sort.Strings(flags)
	return flags
}

// newCLIRow and newMCPRow present one endpoint node. In an inferred
// answer a refined fact record is presented as the inferred tier states
// it, marked as the refinement of the fact record (row EF-18).
func newCLIRow(n contract.Node, tier string) cliRow {
	if tier == tierInferred {
		if _, refined := refinementOf(n); refined {
			view, _ := entrypoint.InferredView(n)
			row := newCLIRow(view, tierAll)
			row.entryRowTier = refinementRow(n)
			return row
		}
	}
	return cliRow{
		ID: n.Identity, Name: n.Name, Command: stringAttr(n, "name"), Path: stringList(n.Attributes["path"]), Program: stringAttr(n, "program"),
		Aliases: optionalList(n.Attributes, "aliases"), Handler: stringAttr(n, "handler"), HandlerID: stringAttr(n, "handler_identity"),
		Framework: stringAttr(n, "framework"), VersionBasis: stringAttr(n, "version_basis"), File: n.File, Line: lineOf(n),
		Scope: n.Attributes["scope"], Flags: cliFlags(n), entryRowTier: rowTier(n, tier),
	}
}

func newMCPRow(n contract.Node, tier string) mcpRow {
	if tier == tierInferred {
		if _, refined := refinementOf(n); refined {
			view, _ := entrypoint.InferredView(n)
			row := newMCPRow(view, tierAll)
			row.entryRowTier = refinementRow(n)
			return row
		}
	}
	return mcpRow{
		ID: n.Identity, Name: n.Name, Tool: stringAttr(n, "name"), Title: stringAttr(n, "title"), ReadOnly: optionalBool(n.Attributes, "read_only"),
		Destructive: optionalBool(n.Attributes, "destructive"), ServedNames: optionalList(n.Attributes, "served_names"),
		Handler: stringAttr(n, "handler"), HandlerID: stringAttr(n, "handler_identity"), Library: stringAttr(n, "library"),
		VersionBasis: stringAttr(n, "version_basis"), File: n.File, Line: lineOf(n), Scope: n.Attributes["scope"], Flags: mcpFlags(n),
		entryRowTier: rowTier(n, tier),
	}
}

// sortCLI orders commands as a tree: by program (null last), then path
// element by element (a parent before its children), then file and
// identity.
func sortCLI(rows []cliRow) {
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if less, equal := lessNullLast(a.Program, b.Program); !equal {
			return less
		}
		for k := 0; k < len(a.Path) && k < len(b.Path); k++ {
			if a.Path[k] != b.Path[k] {
				return a.Path[k] < b.Path[k]
			}
		}
		if len(a.Path) != len(b.Path) {
			return len(a.Path) < len(b.Path)
		}
		if a.File != b.File {
			return a.File < b.File
		}
		return a.ID < b.ID
	})
}

// sortMCP orders tools by file (the server's file), then line, then
// identity.
func sortMCP(rows []mcpRow) {
	sort.Slice(rows, func(i, j int) bool {
		a, b := rows[i], rows[j]
		if a.File != b.File {
			return a.File < b.File
		}
		al, bl := -1, -1
		if a.Line != nil {
			al = *a.Line
		}
		if b.Line != nil {
			bl = *b.Line
		}
		if al != bl {
			return al < bl
		}
		return a.ID < b.ID
	})
}

// entryServerRows are the server rows of the entry point table
// (docs/contract/claims/entry-points.md, "### Server rows"), in table
// order; TestEntryServerRows keeps them 1:1 with the document and the
// entry point goldens reach them.
var entryServerRows = []string{"EF-20", "EF-21", "EF-22", "EF-23", "EF-24", "EF-25", "EF-26", "EF-27", "EF-28", "EF-29", "EF-30", "EF-31", "EF-32", "EF-33", "EF-34", "EF-35", "EF-36", "EF-37", "EF-38", "EF-SD"}
