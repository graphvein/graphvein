// Package outboundrs reads the outgoing HTTP requests of Rust code (rows
// OB-RS1..OB-RS6 of docs/contract/claims/outbound-http.md, ADR 0107):
// reqwest's module functions and client methods, ureq's functions and
// agent methods, and hyper's request builder, each proven by the module
// resolver to name that crate. It reads the cached outbound payload
// (facts.RustOutbound), emits one client_call node per recognised request,
// and asks the identity layer (outbound.Resolver) where each base points.
// A call is never matched against a route by its path alone: a placed
// call is matched only against its endpoint's routes by the shared
// server-side linker (package outboundlink), as Go and Python calls are.
package outboundrs

import (
	"fmt"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/extract/outboundlink"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/rust"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Input is what the pass reads.
type Input struct {
	// Files are the Rust facts of every retained Rust file.
	Files map[string]facts.Facts
	// Modules is the Rust module resolver of the run: it proves which
	// crate a path names (import mode: declared dependencies only).
	Modules *rust.ModuleResolver
	// Resolver places each call's base (the identity layer); nil places
	// none: every base is SI-6.
	Resolver outbound.Resolver
	// AllRoutes are the repository's route nodes of every framework: the
	// candidates of a placed call are those under its endpoint folder
	// (row PL-L8 inside the repository).
	AllRoutes []contract.Node
	Tests     testscope.Rules
	// Declared are graphvein.yaml's answers for server-side calls (rows
	// SI-D and SI-D3): read at link time, never cached.
	Declared outbound.Declarations
}

// DiagnosticUnread is the info diagnostic that counts, per file and form,
// the request forms of a Rust file the rows do not read (row OB-U).
const DiagnosticUnread = "outbound_calls_unread"

type linker struct {
	files     map[string]facts.Facts
	modules   *rust.ModuleResolver
	resolver  outbound.Resolver
	declared  outbound.Declarations
	endpoints *outboundlink.Linker
	rules     testscope.Rules

	nodes       []contract.Node
	edges       []contract.Edge
	diagnostics []contract.Diagnostic
	externals   map[string]bool
	unread      map[string]map[string]int
	taken       map[string]bool
	// rows counts the contract rows each emitted call reached (tests keep
	// the code and the claim tables 1:1 with it).
	rows map[string]int
}

// Link runs the pass.
func Link(in Input) ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
	l := run(in)
	return l.nodes, l.edges, l.diagnostics
}

func run(in Input) *linker {
	l := &linker{files: in.Files, modules: in.Modules, resolver: in.Resolver, declared: in.Declared, endpoints: outboundlink.New(in.AllRoutes), rules: in.Tests,
		externals: map[string]bool{}, unread: map[string]map[string]int{}, taken: map[string]bool{}, rows: map[string]int{}}
	if l.resolver == nil {
		l.resolver = noResolver{}
	}
	if l.modules == nil {
		return l
	}
	for _, file := range facts.Paths(in.Files) {
		r := in.Files[file].Rust
		if r == nil || r.Outbound == nil || r.Rejected || r.LoneCR {
			continue
		}
		for i := range r.Outbound.Funcs {
			fn := &r.Outbound.Funcs[i]
			s := scope{file: file, fn: fn}
			for j := range fn.Sites {
				s.scope = l.modules.ScopeAt(file, fn.Sites[j].Span)
				l.site(s, j)
			}
		}
	}
	for _, file := range sortedKeys(l.unread) {
		forms := l.unread[file]
		var parts []string
		for _, form := range sortedKeys(forms) {
			parts = append(parts, fmt.Sprintf("%s=%d", form, forms[form]))
		}
		l.diagnostics = append(l.diagnostics, contract.Diagnostic{Type: "diagnostic", File: file, Severity: "info", Code: DiagnosticUnread,
			Message: "outbound HTTP calls not read (row OB-U): " + strings.Join(parts, ", ")})
	}
	return l
}

type noResolver struct{}

func (noResolver) Resolve(outbound.Base) outbound.Identity {
	return outbound.Identity{Row: outbound.RowNotPlaced, Reason: outbound.ReasonBaseNotRead}
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// count records one form row OB-U reads as not read.
func (l *linker) count(file, form string) {
	l.rows[outbound.RowUnknown+"/"+form]++
	if l.unread[file] == nil {
		l.unread[file] = map[string]int{}
	}
	l.unread[file][form]++
}

// crateOf resolves a path at the site's scope in the resolver's import
// mode: the external crate it names and the path inside it. A path to a
// scanned declaration, an undeclared crate or an ambiguous name is not
// external.
func (l *linker) crateOf(s scope, path string) (string, string, bool) {
	b := l.modules.ResolveImport(s.file, s.scope, path)
	if b.External == "" || b.Ambiguous || b.Identity != "" {
		return "", "", false
	}
	return b.External, b.Name, true
}

// unshadowed reports whether a prelude name (String) names no scanned
// declaration at the site.
func (l *linker) unshadowed(s scope, name string) bool {
	b := l.modules.Resolve(s.file, s.scope, name)
	return b.Identity == "" && !b.Ambiguous
}

// constant reads a const or static item initialized with a string literal
// (the module resolver's constants).
func (l *linker) constant(s scope, path string) (string, bool) {
	b := l.modules.Resolve(s.file, s.scope, path)
	if !b.Constant || b.Ambiguous || b.Value.Kind != "literal" {
		return "", false
	}
	return b.Value.Name, true
}

// Client types the rows prove (rows OB-RS2, OB-RS3): the type forms.
const (
	clientReqwest  = outbound.TypeReqwestClient
	clientBlocking = outbound.TypeReqwestBlocking
	clientUreq     = outbound.TypeUreqAgent
)

// typeNames maps a resolved type path (crate, name) to its client.
var typeNames = map[[2]string]string{
	{"reqwest", "Client"}: clientReqwest, {"reqwest", "blocking::Client"}: clientBlocking,
	{"ureq", "Agent"}: clientUreq,
}

// constructors maps a resolved constructor path whose call result is the
// client to it; builders are the paths whose chain ends in a method named
// by finish.
var constructors = map[[2]string]string{
	{"reqwest", "Client::new"}: clientReqwest, {"reqwest", "Client::default"}: clientReqwest,
	{"reqwest", "blocking::Client::new"}: clientBlocking, {"reqwest", "blocking::Client::default"}: clientBlocking,
	{"ureq", "agent"}: clientUreq, {"ureq", "Agent::new"}: clientUreq, {"ureq", "Agent::new_with_defaults"}: clientUreq, {"ureq", "Agent::new_with_config"}: clientUreq,
}

var builders = map[[2]string]struct{ client, finish string }{
	{"reqwest", "Client::builder"}: {clientReqwest, "build"}, {"reqwest", "ClientBuilder::new"}: {clientReqwest, "build"},
	{"reqwest", "blocking::Client::builder"}: {clientBlocking, "build"}, {"reqwest", "blocking::ClientBuilder::new"}: {clientBlocking, "build"},
	{"ureq", "AgentBuilder::new"}: {clientUreq, "build"}, {"ureq", "Agent::config_builder"}: {clientUreq, "new_agent"},
}

// sendMethods are the methods that send a client's request builder.
var sendMethods = map[string]map[string]bool{
	clientReqwest:  {"send": true},
	clientBlocking: {"send": true},
	clientUreq:     {"call": true, "send": true, "send_json": true, "send_string": true, "send_form": true, "send_bytes": true, "send_empty": true},
}

// clientOf proves a receiver expression's client type by its static type
// (rows OB-RS2, OB-RS3): "" when no row proves it.
func (l *linker) clientOf(s scope, e facts.RustOutExpr, depth int) string {
	if depth > 6 {
		return ""
	}
	switch e.Kind {
	case facts.RustOutRef:
		if e.X != nil {
			return l.clientOf(s, *e.X, depth+1)
		}
	case facts.RustOutLocal:
		if e.Local < 1 || e.Local > len(s.fn.Locals) {
			return ""
		}
		v := s.fn.Locals[e.Local-1]
		if v.Pattern {
			return ""
		}
		if v.Type != "" {
			return l.typeClient(s.file, s.scope, v.Type)
		}
		if !v.Param && len(v.Values) == 1 && !v.RefMut {
			value := v.Values[0]
			if value.Kind == facts.RustOutSiteRef {
				// A builder chain (Client::builder()...build()) is a site
				// of its own.
				if value.Local < 1 || value.Local > len(s.fn.Sites) {
					return ""
				}
				value = s.fn.Sites[value.Local-1].Expr
			}
			return l.constructed(s, value, depth+1)
		}
	case facts.RustOutField:
		return l.fieldClient(s, e)
	case facts.RustOutMethod:
		if e.Name == "clone" && len(e.Args) == 0 && e.X != nil {
			return l.clientOf(s, *e.X, depth+1)
		}
		return l.constructed(s, e, depth+1)
	case facts.RustOutCall, facts.RustOutTry:
		return l.constructed(s, e, depth+1)
	}
	return ""
}

// typeClient resolves a declared type path written at file and scope.
func (l *linker) typeClient(file string, scopeIndex int, path string) string {
	if path == "" || path == "?" {
		return ""
	}
	b := l.modules.ResolveImport(file, scopeIndex, path)
	if b.External == "" || b.Ambiguous || b.Identity != "" {
		return ""
	}
	return typeNames[[2]string{b.External, b.Name}]
}

// constructed reads a constructor value: a constructor call, or a builder
// chain ending in its finishing method, followed by `?`, unwrap, expect or
// map_err (which keeps the Ok value).
func (l *linker) constructed(s scope, e facts.RustOutExpr, depth int) string {
	for e.Kind == facts.RustOutTry || e.Kind == facts.RustOutMethod && (e.Name == "unwrap" || e.Name == "expect" || e.Name == "map_err") {
		if e.X == nil {
			return ""
		}
		e = *e.X
	}
	if e.Kind == facts.RustOutMethod && e.Name == "clone" && e.X != nil {
		return l.clientOf(s, *e.X, depth+1)
	}
	if e.Kind == facts.RustOutCall && e.X != nil && e.X.Kind == facts.RustOutPath {
		if crate, name, ok := l.crateOf(s, e.X.Name); ok {
			return constructors[[2]string{crate, name}]
		}
		return ""
	}
	if e.Kind != facts.RustOutMethod {
		return ""
	}
	finish := e.Name
	root := e
	for root.Kind == facts.RustOutMethod && root.X != nil {
		root = *root.X
	}
	if root.Kind != facts.RustOutCall || root.X == nil || root.X.Kind != facts.RustOutPath {
		return ""
	}
	crate, name, ok := l.crateOf(s, root.X.Name)
	if !ok {
		return ""
	}
	if b, ok := builders[[2]string{crate, name}]; ok && b.finish == finish {
		return b.client
	}
	return ""
}

// fieldClient reads a field of a struct of the workspace whose declared
// type is a client: `self.f` in a method of the struct's impl, or a field
// of a local declared with the struct's type.
func (l *linker) fieldClient(s scope, e facts.RustOutExpr) string {
	if e.X == nil {
		return ""
	}
	typePath := ""
	switch e.X.Kind {
	case facts.RustOutSelf:
		typePath = s.fn.Self
	case facts.RustOutLocal:
		if e.X.Local >= 1 && e.X.Local <= len(s.fn.Locals) {
			v := s.fn.Locals[e.X.Local-1]
			if !v.Pattern {
				typePath = v.Type
			}
		}
	}
	if typePath == "" || typePath == "?" || typePath == "Self" {
		if typePath == "Self" {
			typePath = s.fn.Self
		} else {
			return ""
		}
	}
	b := l.modules.Resolve(s.file, s.scope, typePath)
	if b.Identity == "" || b.Ambiguous || !strings.HasPrefix(b.Identity, "struct:") {
		return ""
	}
	owner := l.files[b.File].Rust
	if owner == nil || owner.Methods == nil {
		return ""
	}
	field, ok := owner.Methods.Fields[b.Identity][e.Name]
	if !ok {
		return ""
	}
	return l.typeClient(b.File, l.modules.ScopeAt(b.File, field.Type.Span), field.Type.Path)
}

// spine returns an expression's chain from the top down to its root: the
// receivers, operands of `?` and `.await`, and the callee of a path call.
func spine(e *facts.RustOutExpr) []*facts.RustOutExpr {
	var out []*facts.RustOutExpr
	for cur := e; cur != nil; {
		out = append(out, cur)
		switch cur.Kind {
		case facts.RustOutMethod, facts.RustOutTry, facts.RustOutAwait, facts.RustOutRef, facts.RustOutField:
			cur = cur.X
		default:
			cur = nil
		}
	}
	return out
}

// rootLocal is the local an expression's chain starts from, 0 for any
// other root.
func rootLocal(e facts.RustOutExpr) int {
	sp := spine(&e)
	root := sp[len(sp)-1]
	if root.Kind == facts.RustOutLocal {
		return root.Local
	}
	return 0
}

// site reads one site (rows OB-RS1 to OB-RS4).
func (l *linker) site(s scope, i int) {
	site := s.fn.Sites[i]
	sp := spine(&site.Expr)
	// Find the request call nearest the root.
	for k := len(sp) - 1; k >= 0; k-- {
		n := sp[k]
		switch {
		case n.Kind == facts.RustOutCall && n.X != nil && n.X.Kind == facts.RustOutPath:
			if l.pathSite(s, i, sp, k) {
				return
			}
		case n.Kind == facts.RustOutMethod && n.X != nil && verbs[n.Name] != "" || n.Kind == facts.RustOutMethod && n.Name == "request":
			if l.methodSite(s, i, sp, k) {
				return
			}
		}
	}
}

// verbs maps a request verb to its method.
var verbs = map[string]string{"get": "GET", "post": "POST", "put": "PUT", "patch": "PATCH", "delete": "DELETE", "head": "HEAD"}

// sentAbove reports whether a method of sends is applied above index k of
// the chain.
func sentAbove(sp []*facts.RustOutExpr, k int, sends map[string]bool) bool {
	for j := k - 1; j >= 0; j-- {
		if sp[j].Kind == facts.RustOutMethod && sends[sp[j].Name] {
			return true
		}
	}
	return false
}

// pathSite reads a path call: reqwest::get (OB-RS1), ureq::<verb> and
// ureq::request (OB-RS3), Request::builder (OB-RS4). It reports whether
// the call is one of them.
func (l *linker) pathSite(s scope, i int, sp []*facts.RustOutExpr, k int) bool {
	call := sp[k]
	crate, name, ok := l.crateOf(s, call.X.Name)
	if !ok {
		return false
	}
	switch {
	case crate == "reqwest" && (name == "get" || name == "blocking::get"):
		head := outbound.CallReqwestGet
		if name == "blocking::get" {
			head = outbound.CallReqwestBlockingGet
		}
		l.request(s, i, call, request{row: "OB-RS1", head: head, library: outbound.LibraryReqwest, method: "GET", urlArg: 0, methodArg: -1})
		return true
	case crate == "ureq" && verbs[name] != "", crate == "ureq" && name == "request":
		req := request{row: "OB-RS3", head: outbound.CallUreqVerb, library: outbound.LibraryUreq, method: verbs[name], urlArg: 0, methodArg: -1}
		if name == "request" {
			req.head, req.urlArg, req.methodArg = outbound.CallUreqRequest, 1, 0
		}
		l.sent(s, i, sp, k, clientUreq, req)
		return true
	case (crate == "hyper" || crate == "http") && name == "Request::builder":
		l.hyper(s, i, sp, k)
		return true
	}
	return false
}

// methodSite reads a client method (OB-RS2, OB-RS3) and reports whether
// its receiver is a proven client.
func (l *linker) methodSite(s scope, i int, sp []*facts.RustOutExpr, k int) bool {
	call := sp[k]
	client := l.clientOf(s, *call.X, 0)
	if client == "" {
		// A request-shaped chain on a receiver no row proves.
		if sentAbove(sp, k, sendMethods[clientReqwest]) || sentAbove(sp, k, sendMethods[clientUreq]) {
			l.count(s.file, "client_not_read")
			return true
		}
		return false
	}
	req := request{row: "OB-RS2", head: outbound.CallReqwestVerb, library: outbound.LibraryReqwest, method: verbs[call.Name], urlArg: 0, methodArg: -1}
	if client == clientUreq {
		req.row, req.head, req.library = "OB-RS3", outbound.CallUreqAgentVerb, outbound.LibraryUreq
	}
	if call.Name == "request" {
		req.urlArg, req.methodArg = 1, 0
		req.head = outbound.CallReqwestRequest
		if client == clientUreq {
			req.head = outbound.CallUreqAgentRequest
		}
	}
	l.rows["type:"+client]++
	l.sent(s, i, sp, k, client, req)
	return true
}

// sent emits a request whose builder is sent in its chain, or stored
// (after builder methods only) to one local that only builder methods
// store to again and a chain rooted at it sends in the same function.
func (l *linker) sent(s scope, i int, sp []*facts.RustOutExpr, k int, client string, req request) {
	sends := sendMethods[client]
	call := sp[k]
	if sentAbove(sp, k, sends) {
		l.request(s, i, call, req)
		return
	}
	site := s.fn.Sites[i]
	if site.Assign == 0 {
		l.count(s.file, "builder_not_sent")
		return
	}
	for _, n := range sp[:k] {
		if n.Kind != facts.RustOutMethod {
			// The stored value is not the builder (an awaited or tried
			// result of another method).
			l.count(s.file, "builder_not_sent")
			return
		}
	}
	local := s.fn.Locals[site.Assign-1]
	if local.RefMut || len(local.PassedTo) > 0 || len(local.Values) == 0 || local.Values[0].Kind != facts.RustOutSiteRef || local.Values[0].Local != i+1 {
		l.count(s.file, "builder_reassigned")
		return
	}
	for _, v := range local.Values[1:] {
		if v.Kind == facts.RustOutSiteRef || rootLocal(v) != site.Assign {
			l.count(s.file, "builder_reassigned")
			return
		}
	}
	for j, other := range s.fn.Sites {
		if j == i || rootLocal(other.Expr) != site.Assign {
			continue
		}
		osp := spine(&s.fn.Sites[j].Expr)
		if sentAbove(osp, len(osp)-1, sends) {
			l.request(s, i, call, req)
			return
		}
	}
	l.count(s.file, "builder_not_sent")
}

// hyper reads row OB-RS4: Request::builder() then .uri(literal), an
// optional .method(m), ending in .body(..), sent by a method named
// request or send_request in the same function.
func (l *linker) hyper(s scope, i int, sp []*facts.RustOutExpr, k int) {
	var uri, method *facts.RustOutExpr
	body := false
	for j := k - 1; j >= 0; j-- {
		n := sp[j]
		if n.Kind != facts.RustOutMethod {
			continue
		}
		switch n.Name {
		case "uri":
			if uri != nil || body || len(n.Args) != 1 {
				l.count(s.file, "hyper_builder_not_read")
				return
			}
			uri = &n.Args[0]
		case "method":
			if method != nil || body || len(n.Args) != 1 {
				l.count(s.file, "hyper_builder_not_read")
				return
			}
			method = &n.Args[0]
		case "body":
			body = true
		}
	}
	if uri == nil || !body {
		l.count(s.file, "builder_not_sent")
		return
	}
	site := s.fn.Sites[i]
	sentHere := site.ArgOf == "request" || site.ArgOf == "send_request"
	if !sentHere && site.Assign > 0 {
		v := s.fn.Locals[site.Assign-1]
		if len(v.Values) == 1 && !v.Mut && !v.RefMut {
			for _, p := range v.PassedTo {
				sentHere = sentHere || p == "request" || p == "send_request"
			}
		}
	}
	if !sentHere {
		l.count(s.file, "builder_not_sent")
		return
	}
	ev := l.newEvaluator()
	u := l.classify(ev, s, *uri, outbound.LibraryHyper)
	if u.Form != outbound.URLLiteralAbsolute || ev.found != nil {
		l.count(s.file, "hyper_uri_not_literal")
		return
	}
	req := request{row: "OB-RS4", head: outbound.CallHyperBuilder, library: outbound.LibraryHyper, method: "GET", urlArg: -1, methodArg: -1}
	if method != nil {
		req.method = l.methodOf(s, *method)
		req.methodText = method.Text
	}
	req.uri = uri
	l.request(s, i, sp[k], req)
}

// encodedLiteral reports a literal piece holding a character the url
// crate percent-encodes in a path (reqwest sends `/a%20b` for `/a b`) and
// http::Uri refuses (ureq, hyper): white space, a control or non-ASCII
// character, `"`, `<`, `>`, a backquote, `{` or `}` (Rust URL oracle
// cases RR-11, RU-04, RH-04). Such a URL is not read.
func encodedLiteral(segs []segment) bool {
	for _, sg := range segs {
		if sg.Kind != SegLiteral {
			continue
		}
		for i := 0; i < len(sg.Text); i++ {
			c := sg.Text[i]
			if c <= 0x20 || c >= 0x7f || strings.IndexByte("\"<>`{}", c) >= 0 {
				return true
			}
		}
	}
	return false
}

// request is one recognised request to emit.
type request struct {
	row, head, library, method string
	methodText                 string
	urlArg, methodArg          int
	// uri is the URL expression when it is not an argument of the call
	// (hyper's .uri).
	uri *facts.RustOutExpr
}

// standardMethods are the Method constants of reqwest, http and hyper.
var standardMethods = map[string]bool{"GET": true, "HEAD": true, "POST": true, "PUT": true, "PATCH": true, "DELETE": true, "CONNECT": true, "OPTIONS": true, "TRACE": true}

// methodOf reads a request method: a Method::X path of reqwest, http or
// hyper, or a literal; "" for any other.
func (l *linker) methodOf(s scope, e facts.RustOutExpr) string {
	for e.Kind == facts.RustOutRef && e.X != nil {
		e = *e.X
	}
	if e.Kind == facts.RustOutPath {
		crate, name, ok := l.crateOf(s, e.Name)
		if ok && (crate == "reqwest" || crate == "http" || crate == "hyper") {
			if m, found := strings.CutPrefix(name, "Method::"); found && standardMethods[m] {
				return m
			}
		}
		return ""
	}
	if v, ok := l.newEvaluator().literal(s, e); ok && v != "" {
		return v
	}
	return ""
}

// classify evaluates a URL expression and reads it as the OB-A rows do,
// with the library's own URL rules: reqwest parses the URL with the url
// crate (dot segments removed, default port dropped), ureq and hyper send
// the path as written, so a dot segment is not read for them.
func (l *linker) classify(ev *evaluator, s scope, e facts.RustOutExpr, library string) urlInfo {
	segs := ev.eval(s, e)
	if ev.failed || encodedLiteral(segs) {
		return urlInfo{Form: outbound.URLNotResolved, Base: "unresolved"}
	}
	u := classify(segs)
	if ev.replace {
		u.Join = outbound.JoinURL
	}
	if u.Template == nil || u.Form == outbound.URLNotResolved {
		return u
	}
	normalizes := library == outbound.LibraryReqwest || ev.parsed || ev.joined
	if hasDotSegment(*u.Template) {
		if !normalizes || u.Form != outbound.URLLiteralAbsolute {
			return urlInfo{Form: outbound.URLNotResolved, Base: "unresolved"}
		}
		full := *u.Template
		if u.Trailing {
			full += "/"
		}
		t := removeDotSegments(full)
		u.Trailing = t != "/" && strings.HasSuffix(t, "/")
		if u.Trailing {
			t = strings.TrimSuffix(t, "/")
		}
		u.Template = &t
	}
	if normalizes && u.Origin != "" {
		scheme, _, _ := strings.Cut(u.Origin, "://")
		scheme = strings.ToLower(scheme)
		if scheme == "http" && u.Port == "80" || scheme == "https" && u.Port == "443" {
			u.Port = ""
		}
		u.Origin = scheme + "://" + u.Host
		if u.Port != "" {
			u.Origin += ":" + u.Port
		}
	}
	return u
}
