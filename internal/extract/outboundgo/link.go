// Package outboundgo reads the outgoing HTTP requests of Go code (rows
// OB-GO1..OB-GO6 of docs/contract/claims/outbound-http.md, ADR 0107): the
// net/http request functions, requests sent by an *http.Client, and the
// single-host reverse proxy of net/http/httputil mounted on a read route.
// It reads the cached outbound payload (facts.GoOutbound) and the module's
// own structure (imports, package constants, struct fields and function
// result types), emits one client_call node per recognised request, and
// asks the identity layer (outbound.Resolver) where each base points. A
// call is never matched against a route by its path alone: the in-repository
// path matcher does not read these calls, and the project link pass reads
// their status (unplaced, external, dynamic) as claiming nothing.
package outboundgo

import (
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/extract/outboundlink"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/golang"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Input is what the pass reads.
type Input struct {
	// Files are the Go facts of every retained Go file.
	Files map[string]facts.Facts
	// Unread are the paths that are on disk and were not read: ignored by Git
	// or by a rule, too large, or refused.
	Unread []string
	// Modules maps a go.mod directory to its module path
	// (golang.ModulePaths).
	Modules map[string]string
	// Routes are the route nodes of the Go route linker (the mounts of
	// row OB-GO6).
	Routes []contract.Node
	// Resolver places each call's base (the identity layer,
	// identity.Resolver); nil places none: every base is SI-6.
	Resolver outbound.Resolver
	// AllRoutes are the repository's route nodes of every framework: the
	// candidates of a placed call are those under its endpoint folder
	// (row PL-L8 inside the repository).
	AllRoutes []contract.Node
	Tests     testscope.Rules
	// Declared are graphvein.yaml's answers for server-side calls
	// (clients.external_bases, clients.example_bases,
	// clients.request_helpers; ADR 0108, rows SI-D and SI-D2).
	Declared outbound.Declarations
}

// pkgInfo is one package directory as the pass reads it.
type pkgInfo struct {
	dir   string
	files []string
	// allOutbound reports that every file of the package carries the
	// outbound payload, so that stores holds every package-level name
	// some file stores to.
	allOutbound bool
	// unread is a Go file of the directory that was not read: it may set any
	// variable of the package (row OB-GO4).
	unread bool
	stores map[string]bool
}

type linker struct {
	files map[string]facts.Facts
	// unreadDirs hold a Go file that was not read.
	unreadDirs map[string]bool
	modules    map[string]string
	packages   map[string]*pkgInfo
	// bindings maps a file to its import names: the standard library path
	// or the module package directory each binds ("" when refused).
	bindings map[string]map[string]binding
	resolver outbound.Resolver
	routes   map[string][]contract.Node
	// endpoints serves the placed calls' links (one stored route matcher
	// per endpoint) and the suggested targets.
	endpoints *outboundlink.Linker
	// unreadDetail is the attribute of the unread request being emitted.
	unreadDetail [2]string
	rules        testscope.Rules
	declared     outbound.Declarations
	// declaredHelper is the declared request helper (clients.
	// request_helpers) of the request being emitted: a request passed to
	// it is read as sent where it is built.
	declaredHelper string

	nodes       []contract.Node
	edges       []contract.Edge
	diagnostics []contract.Diagnostic
	externals   map[string]bool
	unread      map[string]map[string]int
	// rows counts the contract rows each emitted call reached (tests keep
	// the code and the claim tables 1:1 with it).
	rows map[string]int
	// wrappers are the wrapper methods found (row OB-GO5), by
	// wrapperKey; order lists the files read.
	wrappers map[string]*goWrapper
	order    []string
}

type binding struct {
	std string
	dir string
}

// stdImports are the standard library packages the rows read.
var stdImports = map[string]bool{"net/http": true, "net/http/httputil": true, "net/url": true, "os": true, "fmt": true}

// Link runs the pass.
func Link(in Input) ([]contract.Node, []contract.Edge, []contract.Diagnostic) {
	l := run(in)
	return l.nodes, l.edges, l.diagnostics
}

// run runs the pass and keeps its state (the rows it reached) for tests.
func run(in Input) *linker {
	l := &linker{rows: map[string]int{}, files: in.Files, modules: in.Modules, packages: map[string]*pkgInfo{}, bindings: map[string]map[string]binding{},
		resolver: in.Resolver, routes: map[string][]contract.Node{}, endpoints: outboundlink.New(in.AllRoutes), rules: in.Tests, externals: map[string]bool{}, unread: map[string]map[string]int{}, declared: in.Declared,
		wrappers: map[string]*goWrapper{}}
	if l.resolver == nil {
		l.resolver = noResolver{}
	}
	l.unreadDirs = map[string]bool{}
	for _, p := range in.Unread {
		if goSource(p) {
			l.unreadDirs[path.Dir(p)] = true
		}
	}
	for _, n := range in.Routes {
		if n.Kind == "route" && n.Span != nil {
			l.routes[n.File] = append(l.routes[n.File], n)
		}
	}
	for _, file := range facts.Paths(in.Files) {
		f := in.Files[file]
		if f.Go == nil || f.Go.Outbound == nil || f.Go.Rejected || f.Go.LoneCR {
			continue
		}
		l.order = append(l.order, file)
		l.file(file)
	}
	// The invocations of the wrappers found (row OB-GO5).
	l.invocations()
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

// noResolver places no base (tests of the recognition rows alone).
type noResolver struct{}

func (noResolver) Resolve(outbound.Base) outbound.Identity {
	return outbound.Identity{Row: outbound.RowNotPlaced, Reason: outbound.ReasonBaseNotRead}
}

// DiagnosticUnread is the info diagnostic that counts, per file and form,
// the request forms of a gated file the rows do not read (row OB-U).
const DiagnosticUnread = "outbound_calls_unread"

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func (l *linker) count(file, form string) {
	l.rows[outbound.RowUnknown+"/"+form]++
	if l.unread[file] == nil {
		l.unread[file] = map[string]int{}
	}
	l.unread[file][form]++
}

// packageOf returns the package of a selected file, nil for a file the
// package's build does not select or a package go/build would refuse.
func (l *linker) packageOf(file string) *pkgInfo {
	dir := path.Dir(file)
	pkg := l.packageAt(dir)
	if pkg == nil {
		return nil
	}
	for _, f := range pkg.files {
		if f == file {
			return pkg
		}
	}
	return nil
}

func (l *linker) packageAt(dir string) *pkgInfo {
	if p, ok := l.packages[dir]; ok {
		return p
	}
	g := golang.Package(dir, l.files)
	var p *pkgInfo
	if g.Refusal == "" && len(g.Files) > 0 {
		p = &pkgInfo{dir: dir, files: g.Files, allOutbound: true, unread: l.unreadDirs[dir], stores: map[string]bool{}}
		for _, f := range g.Files {
			o := l.files[f].Go
			if o == nil || o.Outbound == nil {
				p.allOutbound = false
				continue
			}
			for _, s := range o.Outbound.Stores {
				p.stores[s] = true
			}
		}
	}
	l.packages[dir] = p
	return p
}

// goSource reports a file the go command compiles into a package: not a test,
// and not one whose name starts with "_" or ".".
func goSource(file string) bool {
	base := path.Base(file)
	return strings.HasSuffix(base, ".go") && !strings.HasSuffix(base, "_test.go") && base[0] != '_' && base[0] != '.'
}

// binding returns the standard library path an import name of file
// binds, "" for any other name.
func (l *linker) binding(file, name string) string { return l.imports(file)[name].std }

// moduleBinding returns the package directory a module-own import name of
// file binds.
func (l *linker) moduleBinding(file, name string) (string, bool) {
	b := l.imports(file)[name]
	return b.dir, b.dir != ""
}

// imports reads a file's import names: a standard library path of
// stdImports, proven by being no path of the file's module, or a package
// of the file's module (its package clause name when the import has no
// alias). A name two imports bind, a dot and a blank import bind nothing.
func (l *linker) imports(file string) map[string]binding {
	if b, ok := l.bindings[file]; ok {
		return b
	}
	out := map[string]binding{}
	seen := map[string]int{}
	f := l.files[file]
	base, module := golang.ModuleAt(file, l.modules)
	for _, imp := range f.Imports {
		if golang.CheckImportPath(imp.Module) != nil {
			continue
		}
		for alias := range imp.Bindings {
			if alias == "_" || alias == "." {
				if stdImports[imp.Module] && alias == "." {
					l.count(file, "dot_import")
				}
				continue
			}
			dir, inModule := golang.ModuleImportDir(base, module, imp.Module)
			if inModule {
				name, targets, refusal := golang.ImportPackage(file, dir, l.files)
				if refusal != "" || len(targets) == 0 {
					continue
				}
				if !imp.ExplicitAlias {
					alias = name
				}
				seen[alias]++
				out[alias] = binding{dir: dir}
				continue
			}
			seen[alias]++
			if stdImports[imp.Module] && !strings.Contains(strings.SplitN(imp.Module, "/", 2)[0], ".") {
				out[alias] = binding{std: imp.Module}
			} else {
				out[alias] = binding{}
			}
		}
	}
	for name, n := range seen {
		if n > 1 {
			out[name] = binding{}
		}
	}
	l.bindings[file] = out
	return out
}

// isImport reports whether name is an import name of file (a package
// function call, never a method of a value).
func (l *linker) isImport(file, name string) bool {
	_, ok := l.imports(file)[name]
	return ok
}

// packageFunc names the standard library function a call calls
// (pkg.F with pkg an import name of a standard path).
func (l *linker) packageFunc(file string, call facts.GoOutExpr) (string, string) {
	if call.Kind != facts.GoOutCall || call.X == nil {
		return "", ""
	}
	return l.selectedStd(file, *call.X)
}

// selectedStd names the standard library member pkg.N a selector names.
func (l *linker) selectedStd(file string, e facts.GoOutExpr) (string, string) {
	if e.Kind != facts.GoOutSelect || e.X == nil || e.X.Kind != facts.GoOutFree {
		return "", ""
	}
	return l.binding(file, e.X.Name), e.Name
}

// file reads one file's sites.
func (l *linker) file(file string) {
	o := l.files[file].Go.Outbound
	for i := range o.Funcs {
		fn := &o.Funcs[i]
		s := scope{file: file, fn: fn}
		for j := range fn.Sites {
			l.site(s, j)
		}
	}
}

// site reads one site (rows OB-GO1, OB-GO2, OB-GO3, OB-GO6); a Do, a
// Handle or a site the rows do not read claims nothing itself.
func (l *linker) site(s scope, i int) {
	site := s.fn.Sites[i]
	callee := site.Callee
	if site.Invoke || callee.Kind != facts.GoOutSelect || callee.X == nil {
		// An invocation is read once the wrappers are known (row OB-GO5).
		return
	}
	std, name := l.selectedStd(s.file, callee)
	switch {
	case std == "net/http":
		switch name {
		case "Get", "Head", "Post", "PostForm":
			l.request(s, site, "OB-GO1", verbMethod(name), 0)
		case "NewRequest":
			l.newRequest(s, i, 0, 1)
		case "NewRequestWithContext":
			l.newRequest(s, i, 1, 2)
		}
		return
	case std == "net/http/httputil":
		if name == "NewSingleHostReverseProxy" {
			l.proxy(s, i)
		}
		return
	case std != "" || callee.X.Kind == facts.GoOutFree && l.isImport(s.file, callee.X.Name):
		// Another standard or module package's function.
		return
	}
	switch callee.Name {
	case "Get", "Head", "Post", "PostForm":
		if l.isClient(s, *callee.X) {
			l.request(s, site, "OB-GO3", verbMethod(callee.Name), 0)
		}
	}
}

func verbMethod(name string) string {
	switch name {
	case "Head":
		return "HEAD"
	case "Post", "PostForm":
		return "POST"
	}
	return "GET"
}

// newRequest reads row OB-GO2: http.NewRequest[WithContext] whose result
// is stored to a local stored only there, which a Do of an *http.Client
// value sends in the same function.
func (l *linker) newRequest(s scope, i, methodArg, urlArg int) {
	site := s.fn.Sites[i]
	if len(site.Args) <= urlArg {
		return
	}
	if site.Assign == 0 || site.Assign > len(s.fn.Locals) {
		l.count(s.file, "request_not_stored")
		return
	}
	req := s.fn.Locals[site.Assign-1]
	var b *branch
	after := 0
	if req.Addr {
		l.count(s.file, "request_reassigned")
		return
	}
	if len(req.Values) != 1 {
		// The branch rule: a request stored once in every arm of one
		// exhaustive if or switch, sent after the statement, is one call
		// per arm, each conditional.
		arms, line, ok := branchStores(req, int(^uint(0)>>1))
		if !ok || site.Arm == nil || site.Arm.Line != line {
			l.count(s.file, "request_reassigned")
			return
		}
		b = &branch{line: line, arm: site.Arm.Arm, arms: arms}
		after = site.Arm.End
	}
	sent, unproven := false, false
	receiver := ""
	for _, d := range s.fn.Sites {
		if d.Callee.Kind != facts.GoOutSelect || d.Callee.Name != "Do" || d.Callee.X == nil || len(d.Args) != 1 {
			continue
		}
		if a := d.Args[0]; a.Kind != facts.GoOutLocal || a.Local != site.Assign {
			continue
		}
		if d.Span.StartLine <= after {
			// A Do inside the branch statement sends only some arms.
			unproven = true
			continue
		}
		if l.isClient(s, *d.Callee.X) {
			sent = true
		} else {
			unproven = true
			receiver = exprText(*d.Callee.X)
		}
	}
	method, ok := l.method(s, site.Args[methodArg])
	if !ok {
		method = ""
	}
	if !sent {
		switch {
		case unproven && receiver != "" && b == nil:
			// A request sent by a client no row reads (an oauth2 client,
			// a wrapper type): unplaced with the client's expression.
			l.count(s.file, "do_receiver_unknown")
			l.requestUnread(s, site, method, urlArg, methodArg, outbound.ReasonClientNotRead, "client_expression", receiver)
		case unproven:
			l.count(s.file, "do_receiver_unknown")
		case l.helper(s.file, req.PassedTo) != "" && b == nil && l.declared.Helpers[l.helper(s.file, req.PassedTo)]:
			// A request handed to a helper the user declared sends it
			// (clients.request_helpers): read as sent where it is built.
			l.rows["declared/helper"]++
			l.declaredHelper = l.helper(s.file, req.PassedTo)
			l.requestBranch(s, site, "OB-GO2", method, urlArg, methodArg, nil, "")
			l.declaredHelper = ""
		case l.helper(s.file, req.PassedTo) != "" && b == nil:
			// A request handed to a helper that may send it.
			l.count(s.file, "request_not_sent")
			l.requestUnread(s, site, method, urlArg, methodArg, outbound.ReasonRequestPassedToHelper, "helper", l.helper(s.file, req.PassedTo))
		default:
			l.count(s.file, "request_not_sent")
		}
		return
	}
	if b == nil {
		if w := l.sendingWrapper(s, site, methodArg, urlArg); w != nil {
			// Row OB-GO5: the request of a wrapper; its invocations are
			// the calls.
			w.identity = facts.ID(s.fn.Kind, s.file, s.fn.Name)
			key := wrapperKey(s.file, w.recvType, w.name)
			if l.wrappers[key] == nil {
				l.wrappers[key] = w
				l.emit(s, site, emitted{library: outbound.LibraryNetHTTP, row: "OB-GO2", method: method, url: urlInfo{Form: outbound.URLNotResolved, Base: "unresolved"},
					urlText: outbound.MaskURLText(site.Texts[urlArg]), resolution: "evaluated", ownWrapper: true})
				return
			}
		}
	}
	l.requestBranch(s, site, "OB-GO2", method, urlArg, methodArg, b, "")
}

// helper is the first callee a request is passed to that is code of the
// module (a function of the package or of a module package, or a method
// of a value): a helper that may send it. A function of another package
// (httputil.DumpRequest, a logger) is no helper: the request stays
// unread (OB-U).
func (l *linker) helper(file string, callees []string) string {
	for _, c := range callees {
		pkg, _, qualified := strings.Cut(c, ".")
		if !qualified || strings.ContainsAny(pkg, "()[]") {
			return c
		}
		if _, ok := l.moduleBinding(file, pkg); ok || !l.isImport(file, pkg) {
			return c
		}
	}
	return ""
}

// requestUnread emits a request the pass reads but cannot prove sent.
func (l *linker) requestUnread(s scope, site facts.GoOutSite, method string, urlArg, methodArg int, reason, key, detail string) {
	l.unreadDetail = [2]string{key, detail}
	l.requestBranch(s, site, "OB-GO2", method, urlArg, methodArg, nil, reason)
	l.unreadDetail = [2]string{}
}

// standardMethods are net/http's method constants.
var standardMethods = map[string]string{"MethodGet": "GET", "MethodHead": "HEAD", "MethodPost": "POST", "MethodPut": "PUT", "MethodPatch": "PATCH",
	"MethodDelete": "DELETE", "MethodConnect": "CONNECT", "MethodOptions": "OPTIONS", "MethodTrace": "TRACE"}

// method reads a request method: http.MethodX, or a string the evaluator
// gives as one literal (an empty method is GET, as net/http sends it).
func (l *linker) method(s scope, e facts.GoOutExpr) (string, bool) {
	if std, name := l.selectedStd(s.file, e); std == "net/http" {
		m, ok := standardMethods[name]
		return m, ok
	}
	v, ok := l.newEvaluator().literal(s, e)
	if !ok {
		return "", false
	}
	if v == "" {
		return "GET", true
	}
	return v, true
}

// request emits the client_call of one recognised request.
func (l *linker) request(s scope, site facts.GoOutSite, row, method string, urlArg int) {
	l.requestMethod(s, site, row, method, urlArg, -1)
}

// requestMethod is request with the method argument's index (-1: the
// method is the function's). A URL that reads a local every arm of an
// exhaustive if or switch stores to is evaluated once per arm (the branch
// rule): one alternative each, conditional, under SI-V19.
func (l *linker) requestMethod(s scope, site facts.GoOutSite, row, method string, urlArg, methodArg int) {
	l.requestBranch(s, site, row, method, urlArg, methodArg, nil, "")
}

// requestBranch is requestMethod for a request built in one arm of a
// branch statement (b, row OB-GO2 under the branch rule), or for a request
// that is not sent here (unread: an unplaced call with that reason, never
// linked).
func (l *linker) requestBranch(s scope, site facts.GoOutSite, row, method string, urlArg, methodArg int, b *branch, unread string) {
	if len(site.Args) <= urlArg {
		return
	}
	ev := l.newEvaluator()
	ev.line = site.Span.StartLine
	segs := ev.eval(s, site.Args[urlArg])
	alts := []alternativeURL{{url: joinedURL(classify(segs), ev), resolution: resolutionOf(ev), sprintf: ev.sprinted, joined: ev.joined, branch: b}}
	if found := ev.found; found != nil && b == nil && unread == "" {
		alts = nil
		for k := 0; k < found.arms; k++ {
			arm := l.newEvaluator()
			arm.line = site.Span.StartLine
			arm.choice = map[string]int{found.key: k}
			segs := arm.eval(s, site.Args[urlArg])
			if arm.found != nil {
				// A second branch statement on the path: not read.
				alts = []alternativeURL{{url: urlInfo{Form: outbound.URLNotResolved, Base: "unresolved"}, resolution: "evaluated"}}
				break
			}
			alts = append(alts, alternativeURL{url: joinedURL(classify(segs), arm), resolution: resolutionOf(arm), sprintf: arm.sprinted, joined: arm.joined,
				branch: &branch{line: found.line, arm: k + 1, arms: found.arms}})
		}
	}
	urlText := ""
	if urlArg < len(site.Texts) {
		urlText = site.Texts[urlArg]
	}
	// The URL text loses its user information and secret query values.
	urlText = outbound.MaskURLText(urlText)
	methodText := ""
	if method == "" && methodArg >= 0 && methodArg < len(site.Texts) {
		methodText = site.Texts[methodArg]
	}
	e := emitted{library: outbound.LibraryNetHTTP, row: row, method: method, methodText: methodText, url: alts[0].url, urlText: urlText,
		resolution: alts[0].resolution, sprintf: alts[0].sprintf, joined: alts[0].joined, parts: ev.parts(), unread: unread, unreadKey: l.unreadDetail[0], unreadDetail: l.unreadDetail[1]}
	if len(alts) > 1 || alts[0].branch != nil {
		e.alts = alts
	}
	l.emit(s, site, e)
}

// alternativeURL is one evaluated URL of a call: the only one, or one arm
// of a branch statement.
type alternativeURL struct {
	url             urlInfo
	resolution      string
	sprintf, joined bool
	branch          *branch
}

func resolutionOf(ev *evaluator) string {
	switch {
	case ev.evaluated:
		return "evaluated"
	case ev.constant:
		return "constant"
	}
	return "literal"
}

// urlRow names the OB-A row of each URL form.
var urlRow = func() map[string]string {
	out := map[string]string{}
	for _, r := range outbound.URLRows {
		for _, f := range r.Forms {
			out[strings.TrimPrefix(f, "url:")] = r.ID
		}
	}
	return out
}()

// emitted is one client_call to emit.
type emitted struct {
	library, row, method string
	// methodText is the method argument's text when the method is not
	// known.
	methodText          string
	url                 urlInfo
	urlText, resolution string
	// sprintf and joined mark a URL read through fmt.Sprintf or
	// url.JoinPath (row OB-GO4).
	sprintf, joined bool
	// parts are the forms of row OB-GO4 the URL is put together with
	// (url_parts.go).
	parts []string
	// gateway is the gateway_route attribute of a proxy (row OB-GO6).
	gateway map[string]any
	// alts are the alternatives of a call whose URL a branch statement
	// picks (nil for a call with one unconditional URL).
	alts []alternativeURL
	// unread is the reason of a request the pass reads but cannot prove
	// sent (request_passed_to_helper, client_not_read), with detail its
	// attribute (helper, client_expression).
	unread       string
	unreadKey    string
	unreadDetail string
	// wrapper is the identity of the wrapper an invocation calls (row
	// OB-GO5); ownWrapper marks the wrapper's own request (status
	// wrapper: its invocations are the calls).
	wrapper    string
	ownWrapper bool
}

func (l *linker) emit(s scope, site facts.GoOutSite, e emitted) {
	file := s.file
	u := e.url
	l.rows[e.row]++
	l.rows[urlRow[u.Form]]++
	if u.EnvForm != "" {
		l.rows["OB-E3"]++
	}
	if e.sprintf {
		l.rows["OB-GO4/"+outbound.FormatSprintf]++
	}
	if e.joined {
		l.rows["OB-GO4/"+outbound.JoinNetURL]++
	}
	for _, form := range e.parts {
		l.rows["OB-GO4/"+form]++
	}
	methodName := e.method
	switch {
	case e.gateway != nil:
		methodName = "PROXY"
	case methodName == "":
		methodName = "DYNAMIC"
	}
	name := methodName + " " + e.urlText
	owner := facts.ID("file", file, file)
	ownerName := ""
	if s.fn.Kind != "" {
		id := facts.ID(s.fn.Kind, file, s.fn.Name)
		for _, n := range l.files[file].Nodes {
			if n.Identity == id {
				owner, ownerName = id, s.fn.Name
				break
			}
		}
	}
	qualified := facts.Join(ownerName, name)
	identity := facts.ID("client_call", file, qualified)
	for n := 2; l.taken(identity); n++ {
		identity = facts.ID("client_call", file, fmt.Sprintf("%s@%d", facts.Join(ownerName, name), n))
		qualified = fmt.Sprintf("%s@%d", facts.Join(ownerName, name), n)
	}
	attrs := map[string]any{"library": e.library, "language": "go", "method": nil, "url_expression": e.urlText, "base": u.Base, "wrapper": nil}
	if e.method != "" {
		attrs["method"] = e.method
	} else if e.methodText != "" {
		attrs["method_expression"] = e.methodText
	}
	if u.Expression != "" && u.Base == "unresolved" {
		attrs["base_expression"] = u.Expression
	}
	if u.Authority != "" {
		attrs["authority"] = u.Authority
	}
	switch u.Form {
	case outbound.URLTemplateEnvBase:
		attrs["base_env"] = u.Env
		if u.Shown {
			attrs["base_env_default"] = u.Def
		}
	case outbound.URLComposedAuthority:
		attrs["authority_host_env"] = u.Env
		if u.AuthPort != "" {
			attrs["authority_port"] = u.AuthPort
		}
	}
	if e.gateway != nil {
		attrs["gateway_route"] = e.gateway
	}
	if e.wrapper != "" {
		attrs["wrapper"] = e.wrapper
	}
	test := testscope.Classify(file, l.rules) == testscope.Test
	switch {
	case e.ownWrapper:
		// Row OB-GO5: a wrapper's own request; each invocation is a call.
		attrs["status"] = "wrapper"
		attrs["paths"] = []map[string]any{{"template": nil, "origin": nil, "conditional": false, "resolution": e.resolution, "status": "wrapper", "match": nil, "candidates": []string{}, "candidate_count": 0}}
	case e.unread == outbound.ReasonClientNotRead && u.Template != nil && !u.Withheld && l.declared.Declared(goBaseKey(u)) == outbound.IdentityDeclaredExternal:
		// Row SI-D: a request sent by a client no row reads, whose base
		// the user declared an external service.
		key := goBaseKey(u)
		l.rows[outbound.RowDeclaredExternal]++
		entry := map[string]any{"template": *u.Template, "origin": nil, "conditional": false, "resolution": e.resolution, "status": outbound.CallStatusExternal, "match": nil, "candidates": []string{}, "candidate_count": 0}
		if u.Origin != "" {
			entry["origin"] = u.Origin
		}
		attrs["status"] = outbound.CallStatusExternal
		attrs["external_host"] = outboundlink.ExternalName(key)
		attrs["declared_base"] = key
		attrs["service_identity"] = outboundlink.IdentityAttribute(outboundlink.DeclaredExternal(key))
		attrs[e.unreadKey] = e.unreadDetail
		attrs["paths"] = []map[string]any{entry}
		node, edge := outboundlink.DeclaredExternalRecord(identity, file, site.Span, key)
		if !l.externals[node.Identity] {
			l.externals[node.Identity] = true
			l.nodes = append(l.nodes, node)
		}
		l.edges = append(l.edges, edge)
	case e.unread != "":
		// A request read but not proven sent: unplaced, never resolved
		// or linked; the reason and its detail feed the Help question.
		l.rows[outbound.RowNotPlaced]++
		entry := map[string]any{"template": nil, "origin": nil, "conditional": false, "resolution": e.resolution, "status": outbound.CallStatusUnplaced, "match": nil, "candidates": []string{}, "candidate_count": 0}
		if u.Template != nil && !u.Withheld {
			entry["template"] = *u.Template
			if u.Origin != "" {
				entry["origin"] = u.Origin
			}
		}
		attrs["status"] = outbound.CallStatusUnplaced
		attrs["unplaced_reason"] = e.unread
		attrs["service_identity"] = map[string]any{"row": outbound.RowNotPlaced, "reason": e.unread}
		attrs[e.unreadKey] = e.unreadDetail
		attrs["paths"] = []map[string]any{entry}
	case e.alts != nil:
		var entries []map[string]any
		var statuses []string
		for i := range e.alts {
			a := e.alts[i]
			l.rows[urlRow[a.url.Form]]++
			entry, status := l.alternative(identity, file, site, s, a.url, e, attrs, test, a.branch)
			entry["resolution"] = a.resolution
			entry["base"] = a.url.Base
			if a.url.Expression != "" && a.url.Base == "unresolved" {
				entry["base_expression"] = a.url.Expression
			}
			if a.url.Form == outbound.URLTemplateEnvBase {
				entry["base_env"] = a.url.Env
			}
			entry["branch"] = map[string]any{"line": a.branch.line, "arm": a.branch.arm, "arms": a.branch.arms}
			entries = append(entries, entry)
			statuses = append(statuses, status)
		}
		attrs["status"] = callStatus(statuses)
		attrs["paths"] = entries
		if len(entries) == 1 {
			// One request of a branch arm: its answer is the call's too.
			for _, k := range []string{"service_identity", "unplaced_reason", "external_host", "suggested_target"} {
				if v, ok := entries[0][k]; ok {
					attrs[k] = v
				}
			}
		}
		if len(e.alts) > 1 {
			// The call-level base is the alternatives' own (stored on each).
			delete(attrs, "base_expression")
			delete(attrs, "base_env")
			delete(attrs, "base_env_default")
			attrs["base"] = "unresolved"
		}
	default:
		entry, status := l.alternative(identity, file, site, s, u, e, attrs, test, nil)
		attrs["status"] = status
		attrs["paths"] = []map[string]any{entry}
	}
	if l.declaredHelper != "" {
		// Every record the declaration makes names it.
		attrs["helper"] = l.declaredHelper
		attrs["declared_request_helper"] = l.declaredHelper
		for _, entry := range pathEntries(attrs["paths"]) {
			if entry["status"] == "linked" {
				list, _ := entry["assumes"].([]string)
				entry["assumes"] = append(append([]string(nil), list...), outbound.AssumeDeclaredHelper)
			}
		}
	}
	if test {
		attrs["scope"] = "test"
	}
	span := site.Span
	l.nodes = append(l.nodes, contract.Node{Type: "node", Kind: "client_call", Level: 4, Identity: identity, Name: name, QualifiedName: qualified, File: file, Span: &span, ContentHash: site.Hash, Attributes: attrs})
	l.edges = append(l.edges, facts.Edge("contains", owner, identity, file, span))
}

// branch is the arm of an if or switch an alternative's URL comes from
// (the branch rule of 2026-12-13): the call may send this alternative on
// some executions.
type branch struct {
	line, arm, arms int
}

// alternative resolves one path alternative of a call: its identity, and
// for a placed base its link to the endpoint's routes (row PL-L8 inside
// the repository), for an external base its calls_external record. It
// fills the call's attributes for a call with one alternative (b nil).
func (l *linker) alternative(call, file string, site facts.GoOutSite, s scope, u urlInfo, e emitted, attrs map[string]any, test bool, b *branch) (map[string]any, string) {
	entry := map[string]any{"template": nil, "origin": nil, "conditional": b != nil, "resolution": e.resolution, "status": "dynamic", "match": nil, "candidates": []string{}, "candidate_count": 0}
	status := "dynamic"
	setAttr := func(k string, v any) {
		if b == nil {
			attrs[k] = v
		} else {
			entry[k] = v
		}
	}
	switch {
	case u.Withheld:
		l.rows[outbound.RowNotPlaced]++
		status = outbound.CallStatusUnplaced
		setAttr("unplaced_reason", outbound.ReasonValueWithheld)
		setAttr("service_identity", map[string]any{"row": outbound.RowNotPlaced, "reason": outbound.ReasonValueWithheld})
	case u.Form == outbound.URLNotResolved || u.Template == nil:
		if b == nil {
			attrs["base"] = "unresolved"
			delete(attrs, "base_expression")
		}
		if u.AuthHost != "" {
			// This machine, whatever the port is (row OB-A5).
			entry["authority_host"] = u.AuthHost
		}
	default:
		entry["template"] = *u.Template
		if u.Trailing {
			entry["trailing_slash"] = true
		}
		if u.Join != outbound.JoinText && u.Base == "unresolved" {
			entry["base_join"] = u.Join
		}
		if u.Origin != "" {
			entry["origin"] = u.Origin
		}
		base := l.base(s, site, u)
		base.Answered = l.declared.Answers(goBaseKey(u), wholeBase(u))
		id := l.resolver.Resolve(base)
		id.KeepAddressPath(func(basePath string) string { return outbound.JoinPath(basePath, *u.Template, u.Join) })
		if b != nil && id.Row != outbound.RowNotPlaced && id.Row != outbound.RowGatewayNotRead {
			id = l.withBranch(id, file, b)
		}
		l.rows[id.Row]++
		external := id.ExternalHost != "" && (id.Row == outbound.RowExternalLiteral || id.Row == outbound.RowExternalResolved)
		confidence := 1.0
		if external && (id.Row == outbound.RowExternalResolved || b != nil) {
			// A set without confidence (a wrong adjudication) gives no
			// record: the call stays unplaced.
			if confidence, external = Confidence(id.Row, id.Assumes); !external {
				id = outbound.Identity{Row: outbound.RowNotPlaced, Reason: outbound.ReasonBaseNotRead}
			}
		}
		// Row SI-D4: a declared value of the whole base expression,
		// tried after the rows above and the declarations SI-D to SI-D3.
		var dv outbound.Identity
		dvApplies := false
		if !external && !id.Placed && e.gateway == nil && l.declared.Declared(goBaseKey(u)) == "" && u.Base == "unresolved" &&
			(u.Form == outbound.URLTemplateEnvBase || u.Form == outbound.URLTemplateOtherBase) {
			did, v, declared, applies := outboundlink.DeclaredValue(l.resolver, l.declared, file, u.Expression, *u.Template)
			if declared {
				setAttr("declared_env_base", v.Attribute())
				dv, dvApplies = did, applies
			}
		}
		switch {
		case external:
			status = outbound.CallStatusExternal
			setAttr("external_host", id.ExternalHost)
			if len(u.Starts) > 0 {
				entry["segment_starts"] = u.Starts
			}
			l.external(call, file, site.Span, id, confidence, b != nil)
		case dvApplies:
			l.rows[outbound.RowDeclaredValue]++
			id = dv.WithAddress(id)
			switch {
			case id.Placed:
				link, full := l.linkPlaced(id, e.method, u, test)
				status = link.Status
				entry["candidates"], entry["candidate_count"] = link.Candidates, link.Count
				if link.Reason != "" {
					setAttr("unplaced_reason", link.Reason)
				}
				if link.Status == "linked" {
					entry["match"] = link.Match
					entry["assumes"] = link.Assumes
					l.edges = append(l.edges, outboundlink.Edge(call, link.Candidates[0], file, site.Span, link.Confidence))
				}
				if full != *u.Template {
					entry["endpoint_path"] = full
				}
			case id.ExternalHost != "":
				status = outbound.CallStatusExternal
				setAttr("external_host", id.ExternalHost)
				l.external(call, file, site.Span, id, id.Confidence, false)
			default:
				status = outbound.CallStatusUnplaced
				setAttr("unplaced_reason", id.Reason)
				if target, ok := l.endpoints.Suggested(e.method, *u.Template, u.Trailing, test); ok {
					setAttr("suggested_target", target)
				}
			}
		case id.Placed && e.gateway == nil:
			link, full := l.linkPlaced(id, e.method, u, test)
			status = link.Status
			l.rows[outbound.RowProjectIdentity+"/"+link.Status]++
			if link.Reason != "" {
				l.rows["OB-A10"]++
				setAttr("unplaced_reason", link.Reason)
			}
			entry["candidates"], entry["candidate_count"] = link.Candidates, link.Count
			if link.Status == "linked" {
				entry["match"] = link.Match
				entry["assumes"] = link.Assumes
				l.edges = append(l.edges, outboundlink.Edge(call, link.Candidates[0], file, site.Span, link.Confidence))
			}
			if full != *u.Template {
				entry["endpoint_path"] = full
			}
		case e.gateway == nil && l.declared.Declared(goBaseKey(u)) == outbound.IdentityDeclaredExternal:
			// Row SI-D: declared external by you.
			key := goBaseKey(u)
			l.rows[outbound.RowDeclaredExternal]++
			id = outboundlink.DeclaredExternal(key).WithAddress(id)
			status = outbound.CallStatusExternal
			setAttr("external_host", outboundlink.ExternalName(key))
			setAttr("declared_base", key)
			node, edge := outboundlink.DeclaredExternalRecord(call, file, site.Span, key)
			if !l.externals[node.Identity] {
				l.externals[node.Identity] = true
				l.nodes = append(l.nodes, node)
			}
			l.edges = append(l.edges, edge)
		case e.gateway == nil && l.declared.Declared(goBaseKey(u)) == outbound.IdentityDeclaredExample:
			// Row SI-D2: an example of this repository's own server,
			// read by the rules of SI-7.
			key := goBaseKey(u)
			l.rows[outbound.RowDeclaredExample]++
			id = outbound.Identity{Row: outbound.RowDeclaredExample, Identity: outbound.IdentityDeclaredExample, Assumes: []string{outbound.AssumeDeclaredExample},
				Texts: []string{outbound.DeclaredText(outbound.AssumeDeclaredExample, key)}}
			setAttr("declared_base", key)
			r := l.endpoints.Example(e.method, *u.Template, u.Origin, u.Trailing, test)
			status = r.Status
			entry["candidates"], entry["candidate_count"] = r.Candidates, r.CandidateCount
			if r.Status == "linked" {
				conf := r.Confidence
				if outbound.DeclaredConfidence < conf {
					conf = outbound.DeclaredConfidence
				}
				entry["match"] = r.Match
				entry["assumes"] = append(append([]string(nil), r.Assumes...), outbound.AssumeDeclaredExample)
				entry["confidence"] = conf
				l.edges = append(l.edges, outboundlink.Edge(call, r.Candidates[0], file, site.Span, conf))
			}
		case e.gateway == nil && l.declared.Declared(goBaseKey(u)) == outbound.IdentityDeclaredService:
			// Row SI-D3: declared by you one of the project's services.
			key := goBaseKey(u)
			did, value, _ := outboundlink.DeclaredService(l.resolver, l.declared, key)
			l.rows[outbound.RowDeclaredService]++
			id = did.WithAddress(id)
			setAttr("declared_base", key)
			setAttr("declared_service", value)
			if id.Placed {
				link, full := l.linkPlaced(id, e.method, u, test)
				status = link.Status
				entry["candidates"], entry["candidate_count"] = link.Candidates, link.Count
				if link.Reason != "" {
					setAttr("unplaced_reason", link.Reason)
				}
				if link.Status == "linked" {
					entry["match"] = link.Match
					entry["assumes"] = link.Assumes
					l.edges = append(l.edges, outboundlink.Edge(call, link.Candidates[0], file, site.Span, link.Confidence))
				}
				if full != *u.Template {
					entry["endpoint_path"] = full
				}
			} else {
				status = outbound.CallStatusUnplaced
				setAttr("unplaced_reason", id.Reason)
			}
		default:
			status = outbound.CallStatusUnplaced
			reason := id.Reason
			if reason == "" {
				// A placed proxy waits for the gateway hop (OB-GO6).
				reason = outbound.ReasonBaseNotRead
			}
			setAttr("unplaced_reason", reason)
			if target, ok := l.endpoints.Suggested(e.method, *u.Template, u.Trailing, test); ok && e.gateway == nil {
				setAttr("suggested_target", target)
			}
		}
		setAttr("service_identity", outboundlink.IdentityAttribute(id))
	}
	entry["status"] = status
	return entry, status
}

// goBaseKey is an alternative's base key as the Help question groups
// calls (outbound.BaseKey): its environment variable, else its unread base
// expression, else its literal origin.
func goBaseKey(u urlInfo) string {
	switch {
	case u.Form == outbound.URLTemplateEnvBase && u.Env != "":
		return u.Env
	case u.Expression != "" && u.Base == "unresolved":
		return u.Expression
	}
	return u.Origin
}

// wholeBase is the base expression a clients.env_bases value may stand for
// (row SI-D4), "" for a base of another form.
func wholeBase(u urlInfo) string {
	if u.Form == outbound.URLTemplateEnvBase {
		return u.Expression
	}
	return ""
}

// pathEntries reads a call's path entries as emit stores them.
func pathEntries(v any) []map[string]any {
	list, _ := v.([]map[string]any)
	return list
}

// callStatus is the status of a call with several alternatives: linked
// when one links, else ambiguous, external, unplaced, then dynamic.
func callStatus(statuses []string) string {
	for _, want := range []string{"linked", "ambiguous", "test_only", outbound.CallStatusExternal, outbound.CallStatusUnplaced, "unmatched"} {
		for _, s := range statuses {
			if s == want {
				return want
			}
		}
	}
	return "dynamic"
}

func (l *linker) taken(identity string) bool {
	for i := len(l.nodes) - 1; i >= 0; i-- {
		if l.nodes[i].Identity == identity {
			return true
		}
	}
	return false
}

// base builds what the identity layer reads of a call's base.
func (l *linker) base(s scope, site facts.GoOutSite, u urlInfo) outbound.Base {
	b := outbound.Base{Language: "go", File: s.file, Line: site.Span.StartLine, Form: u.Form, Expression: u.Expression}
	if u.Template != nil {
		b.Path, b.Join = *u.Template, u.Join
	}
	switch u.Form {
	case outbound.URLLiteralAbsolute, outbound.URLTemplateLiteralOrigin:
		b.Origin, b.Host, b.Port = u.Origin, u.Host, u.Port
	case outbound.URLTemplateEnvBase:
		b.Env = u.Env
		if u.Shown {
			b.EnvDefault, b.HasDefault = u.Def, true
		}
	case outbound.URLComposedAuthority:
		b.AuthorityHostEnv, b.AuthorityPort, b.Scheme = u.Env, u.AuthPort, u.Scheme
		if u.Shown {
			b.EnvDefault, b.HasDefault = u.Def, true
		}
	}
	return b
}

// external emits the external_system record of a host (once per host)
// and the call's calls_external edge: a fact for SI-E1, inferred at the
// evidence band of the sets it names for SI-E2.
func (l *linker) external(call, file string, span contract.Span, id outbound.Identity, confidence float64, conditional bool) {
	node, edge := outboundlink.External(call, file, span, id, confidence, conditional)
	if !l.externals[node.Identity] {
		l.externals[node.Identity] = true
		l.nodes = append(l.nodes, node)
	}
	l.edges = append(l.edges, edge)
}
