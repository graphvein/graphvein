// Package clientsnotread records the HTTP client code Graphvein finds and
// does not read, so an answer about a route without a linked caller can
// name what may still hold one (ADR 0114, claim table
// docs/contract/claims/uncalled-routes.md).
//
// It states what the source shows and nothing more: the client, the line
// and, where the code writes them out, the method and the path. It makes
// no node, edge, link or confidence.
package clientsnotread

import (
	"cmp"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/notread"
	"github.com/graphvein/graphvein/internal/generated"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/testscope"
)

const (
	// Code is the info diagnostic of a file with at least one record. Its
	// message is for people; consumers read Attribute.
	Code = "client_not_read"
	// Attribute is the file node attribute: a list of records in client
	// order.
	Attribute = "clients_not_read"
	// HelperAttribute is the client_call attribute of a request helper
	// (status wrapper) whose call sites are not all followed.
	HelperAttribute = "helper_call_sites"
)

// Values of HelperAttribute (rows UC-H1, UC-H2 and UC-H4).
const (
	HelperNoCallSite  = "none_followed"
	HelperUsedAsValue = "used_as_value"
	HelperAssumedSite = "assumed_call_sites"
)

// maxSites bounds the sites one record lists; the rest are counted.
const maxSites = 200

// How a client of the table is found.
const (
	syntax  = "syntax"
	module  = "import"
	text    = "text"
	unknown = "default"
)

// Client is one row of the client table.
type Client struct {
	Row, Key, Label, found string
}

// AngularJS is the key of row UC-C1. The client has a reader of its own
// (docs/extract/angularjs-http.md); the row names the calls it leaves out.
const AngularJS = "angularjs_http"

// ListsCalls reports whether the client's records are single requests (rows
// UC-C1 to UC-C6): one without a path is a call whose address is not known.
// The other rows say that a library, a template or a file makes requests.
func ListsCalls(key string) bool {
	for _, c := range Clients[:6] {
		if c.Key == key {
			return true
		}
	}
	return false
}

// ReadsAddress reports whether a client's requests are read from the syntax
// (rows UC-C1 to UC-C5), so that an address one writes out is the address it
// calls. The other rows are found by a text or an import.
func ReadsAddress(key string) bool {
	for _, c := range Clients {
		if c.Key == key {
			return c.found == syntax
		}
	}
	return false
}

// Clients is the closed client table in table order (TestClaimContract
// keeps it equal to the contract). UC-CD is the default: nothing recorded.
var Clients = []Client{
	{"UC-C1", AngularJS, "AngularJS $http", syntax},
	{"UC-C2", "angularjs_resource", "AngularJS $resource", syntax},
	{"UC-C3", "jquery", "jQuery ajax", syntax},
	{"UC-C4", "xml_http_request", "XMLHttpRequest", syntax},
	{"UC-C5", "send_beacon", "navigator.sendBeacon", syntax},
	{"UC-C6", "event_source", "EventSource", text},
	{"UC-C7", "javascript_library", "a JavaScript HTTP library", module},
	{"UC-C8", "java", "a Java or Kotlin HTTP client", text},
	{"UC-C9", "csharp", "a C# HTTP client", text},
	{"UC-C10", "php", "a PHP HTTP client", text},
	{"UC-C11", "ruby", "a Ruby HTTP client", text},
	{"UC-C12", "dart", "a Dart HTTP client", text},
	{"UC-C13", "go_library", "a Go HTTP library", text},
	{"UC-C14", "rust_library", "a Rust HTTP library", text},
	{"UC-C15", "component_file", "requests in a component or template file", text},
	{"UC-C16", "htmx", "htmx attributes", text},
	{"UC-C17", "html_form", "HTML forms", text},
	{"UC-CD", "", "", unknown},
}

// Label is the display name of a client key, "" when it is not in the table.
func Label(key string) string {
	for _, c := range Clients {
		if c.Key == key && key != "" {
			return c.Label
		}
	}
	return ""
}

// Site is one request the code writes. Method and Path are empty when the
// code does not fix them; a segment with an unknown part is "{}".
// PrefixUnknown marks a path that follows an expression that is not known,
// Origin the scheme and host an absolute address names.
type Site struct {
	Line                 int
	Method, Path, Origin string
	PrefixUnknown        bool
}

// Record is one client in one file. Library names the package where the
// row covers several.
type Record struct {
	Client, Library, Scope string
	Sites                  []Site
	NotListed              int
}

// Input is what the pass reads: the cached TypeScript and JavaScript
// syntax, the retained sources, and the stored client calls and `calls`
// edges the client and language linkers made.
type Input struct {
	TypeScript map[string]facts.Facts
	Sources    map[string][]byte
	Calls      []contract.Node
	Edges      []contract.Edge
	Tests      testscope.Rules
	Docs       testscope.Rules
	Evidence   testscope.DocEvidence
}

// claimTag is a test-only hook reporting the row a branch applies.
var claimTag func(row string)

func tag(row string) {
	if claimTag != nil {
		claimTag(row)
	}
}

// Link returns the records per file and the info diagnostics, and marks the
// request helpers among in.Calls whose call sites are not all followed.
func Link(in Input) (map[string][]Record, []contract.Diagnostic) {
	sources := false
	for _, c := range in.Calls {
		sources = sources || SourceCall(c)
	}
	// built is a file whose requests its sources in the repository make
	// again (rows UC-X4 and UC-X6). A bundle without its sources is read
	// as any other file.
	built := func(file string) bool { return sources && generated.BuiltBundle(file, in.Sources[file]) }
	markHelpers(in, built)
	read := map[string][]contract.Span{}
	for _, c := range in.Calls {
		if c.Kind == "client_call" && c.Span != nil {
			read[c.File] = append(read[c.File], *c.Span)
		}
	}
	out := map[string][]Record{}
	var diags []contract.Diagnostic
	files := make([]string, 0, len(in.Sources))
	for f := range in.Sources {
		files = append(files, f)
	}
	sort.Strings(files)
	for _, file := range files {
		if vendored(file) || built(file) {
			tag("UC-X6")
			continue
		}
		c := newCollector(string(in.Sources[file]), read[file])
		if scriptFile.MatchString(file) {
			c.script(in.TypeScript[file])
		} else {
			c.source(file)
		}
		records := c.finish(scopeOf(file, in))
		if len(records) == 0 {
			continue
		}
		out[file] = records
		diags = append(diags, contract.Diagnostic{Type: "diagnostic", Severity: "info", Code: Code, File: file, Message: message(records)})
	}
	return out, diags
}

// scriptFile names the files the TypeScript extractor parses.
var scriptFile = regexp.MustCompile(`\.(?:[mc]?[jt]s|[jt]sx)$`)

// SourceCall reports a client call of a script that is no built bundle: the
// repository holds the sources of its front end.
func SourceCall(n contract.Node) bool {
	status, _ := n.Attributes["status"].(string)
	return n.Kind == "client_call" && status != "generated" && scriptFile.MatchString(n.File) && !generated.BundlePath(n.File) &&
		n.Attributes["scope"] == nil && testscope.Classify(n.File, testscope.Rules{}) != testscope.Test
}

func scopeOf(file string, in Input) string {
	if testscope.Classify(file, in.Tests) == testscope.Test {
		return string(testscope.Test)
	}
	if in.Evidence.Documentation(file, nil, in.Docs) {
		return string(testscope.Documentation)
	}
	return ""
}

// vendored reports a copy of somebody else's library (row UC-X6): the
// XMLHttpRequest inside a checked-in jquery.min.js is not a request of
// this repository. Only names that are a library's own count: a `vendor`
// folder of a front end may be about vendors, jquery.orders.js a page's.
func vendored(file string) bool {
	for _, dir := range strings.Split(path.Dir(file), "/") {
		if slices.Contains([]string{"node_modules", "third_party", "bower_components"}, dir) {
			return true
		}
	}
	return libraryFile.MatchString(path.Base(file))
}

var libraryFile = regexp.MustCompile(`(?i)(\.min\.m?js|^(angular(-(animate|aria|cookies|loader|messages|mocks|parse-ext|resource|route|sanitize|touch))?|jquery(-ui|-migrate|\.form)?|htmx|axios|zepto)([-.]v?[0-9]+(\.[0-9]+)*(-?(alpha|beta|rc)[.0-9]*)?)?(\.slim)?\.m?js)$`)

func message(records []Record) string {
	var parts []string
	for _, r := range records {
		name := Label(r.Client)
		if r.Library != "" {
			name = r.Library
		}
		parts = append(parts, name)
	}
	return "HTTP client code found and not read: " + strings.Join(parts, ", ")
}

type collector struct {
	*sourceText
	// starts are the places of the stored client calls, spans the calls
	// themselves (row UC-X5).
	starts  map[[2]int]bool
	spans   []contract.Span
	merged  bool
	records map[[2]string]*Record
}

func newCollector(source string, read []contract.Span) *collector {
	c := &collector{sourceText: newSourceText(source), starts: map[[2]int]bool{}, spans: read, records: map[[2]string]*Record{}}
	for _, s := range read {
		c.starts[[2]int{s.StartLine, s.StartColumn}] = true
	}
	return c
}

// addCall records a request the syntax gave: it was read when a stored
// client call begins at the same place.
func (c *collector) addCall(row string, span contract.Span, s Site) {
	if c.starts[[2]int{span.StartLine, span.StartColumn}] {
		tag("UC-X5")
		return
	}
	s.Line = span.StartLine
	c.record(row, "", s)
}

// addText records what the text shows at an offset, unless it lies in a
// stored client call.
func (c *collector) addText(row, library string, at int, s Site) {
	line, column := c.place(at)
	if c.stored(line, column) {
		tag("UC-X5")
		return
	}
	s.Line = line
	c.record(row, library, s)
}

// stored reports a place inside a stored client call.
func (c *collector) stored(line, column int) bool {
	if !c.merged {
		// One run of places per group of calls that meet, in order.
		c.merged = true
		spans := slices.Clone(c.spans)
		slices.SortFunc(spans, func(a, b contract.Span) int {
			return cmp.Or(cmp.Compare(a.StartLine, b.StartLine), cmp.Compare(a.StartColumn, b.StartColumn))
		})
		c.spans = c.spans[:0:0]
		for _, s := range spans {
			if n := len(c.spans); n > 0 {
				last := &c.spans[n-1]
				if s.StartLine < last.EndLine || s.StartLine == last.EndLine && s.StartColumn <= last.EndColumn {
					if s.EndLine > last.EndLine || s.EndLine == last.EndLine && s.EndColumn > last.EndColumn {
						last.EndLine, last.EndColumn = s.EndLine, s.EndColumn
					}
					continue
				}
			}
			c.spans = append(c.spans, s)
		}
	}
	// The first run that ends after the place.
	i := sort.Search(len(c.spans), func(i int) bool {
		s := c.spans[i]
		return line < s.EndLine || line == s.EndLine && column < s.EndColumn
	})
	if i == len(c.spans) {
		return false
	}
	s := c.spans[i]
	return line > s.StartLine || line == s.StartLine && column >= s.StartColumn
}

func (c *collector) record(row, library string, s Site) {
	tag(row)
	key := ""
	for _, client := range Clients {
		if client.Row == row {
			key = client.Key
		}
	}
	k := [2]string{key, library}
	r := c.records[k]
	if r == nil {
		r = &Record{Client: key, Library: library}
		c.records[k] = r
	}
	r.Sites = append(r.Sites, s)
}

func (c *collector) finish(scope string) []Record {
	var out []Record
	for _, client := range Clients {
		var libraries []string
		for k := range c.records {
			if k[0] == client.Key {
				libraries = append(libraries, k[1])
			}
		}
		sort.Strings(libraries)
		for _, l := range libraries {
			r := *c.records[[2]string{client.Key, l}]
			sort.SliceStable(r.Sites, func(i, j int) bool { return r.Sites[i].Line < r.Sites[j].Line })
			if len(r.Sites) > maxSites {
				r.NotListed, r.Sites = len(r.Sites)-maxSites, r.Sites[:maxSites]
			}
			r.Scope = scope
			out = append(out, r)
		}
	}
	return out
}

var verbs = map[string]string{"get": "GET", "post": "POST", "put": "PUT", "patch": "PATCH", "delete": "DELETE", "head": "HEAD", "jsonp": "GET", "getJSON": "GET"}

var httpMethod = regexp.MustCompile(`^(?i:get|post|put|patch|delete|head|options)$`)

// script reads a file the TypeScript extractor parsed: the call syntax for
// rows UC-C1 to UC-C5, the imports for UC-C7, the text for UC-C6.
func (c *collector) script(f facts.Facts) {
	source := c.text
	if f.Routes != nil {
		for _, call := range f.Routes.Clients {
			c.call(f.Routes, call)
		}
	}
	if strings.Contains(source, "EventSource") {
		for _, m := range eventSource.FindAllStringSubmatchIndex(source, -1) {
			if c.commented(m[0]) {
				continue
			}
			s := siteOf(c.value(m[2], m[0]))
			s.Method = "GET"
			c.addText("UC-C6", "", m[0], s)
		}
	}
	// Few files hold the name of one of the libraries, and nearly every file
	// has imports to read.
	if !slices.ContainsFunc(javascriptLibraries, func(name string) bool { return strings.Contains(source, name) }) {
		return
	}
	for _, m := range moduleName.FindAllStringSubmatchIndex(source, -1) {
		name := source[m[2]:m[3]]
		if slices.Contains(javascriptLibraries, name) && !c.commented(m[0]) {
			c.addText("UC-C7", name, m[2], Site{})
		}
	}
}

// javascriptLibraries are the npm HTTP clients no client pass reads: those of
// the framework table, and libraries that stand in for fetch or EventSource,
// whose use is read when the code calls these by their own names.
var javascriptLibraries = append(notread.RequestLibraries(), "cross-fetch", "isomorphic-fetch", "unfetch", "sse.js", "eventsource")

var (
	eventSource = regexp.MustCompile(`\bnew\s+EventSource\s*\(\s*()`)
	moduleName  = regexp.MustCompile(`(?:\bfrom\s*|\bimport\s*|\brequire\s*\(\s*|\bimport\s*\(\s*)['"]([^'"\n]+)['"]`)
)

func (c *collector) call(r *facts.RouteFacts, call facts.ClientCall) {
	e := call.Expression
	if e.Kind == "config_mutation" || e.Object == nil {
		return
	}
	callee, member := *e.Object, ""
	if callee.Kind == "member_expression" && callee.Object != nil {
		callee, member = *callee.Object, callee.Name
	}
	row, method := "", ""
	receiver := callee.Kind == "identifier"
	var url facts.RouteExpr
	if len(e.Args) > 0 {
		url = e.Args[0]
	}
	options := func(at int) {
		if at >= len(e.Args) || e.Args[at].Kind != "object" {
			return
		}
		p := e.Args[at].Properties()
		if u, ok := p["url"]; ok {
			url = u
		}
		for _, k := range []string{"method", "type"} {
			if m, ok := p[k]; ok && m.Kind == "literal" && httpMethod.MatchString(m.Name) {
				method = strings.ToUpper(m.Name)
				return
			}
		}
	}
	switch {
	case receiver && callee.Text == "$http" && member == "":
		row = "UC-C1"
		options(0)
	case receiver && callee.Text == "$http" && verbs[member] != "":
		row, method = "UC-C1", verbs[member]
	case receiver && callee.Text == "$resource" && member == "":
		row = "UC-C2"
	case receiver && (callee.Text == "$" || callee.Text == "jQuery") && member == "ajax":
		row = "UC-C3"
		options(0)
		options(1)
		if method == "" && len(e.Args) > 0 && e.Args[0].Kind == "object" && !e.Args[0].Spread() {
			p := e.Args[0].Properties()
			_, hasMethod := p["method"]
			_, hasType := p["type"]
			if !hasMethod && !hasType {
				method = "GET"
			}
		}
	case receiver && (callee.Text == "$" || callee.Text == "jQuery") && (member == "get" || member == "post" || member == "getJSON"):
		row, method = "UC-C3", verbs[member]
		options(0)
	case member == "open" && len(e.Args) >= 2 && e.Args[0].Kind == "literal" && httpMethod.MatchString(e.Args[0].Name):
		row, method, url = "UC-C4", strings.ToUpper(e.Args[0].Name), e.Args[1]
	case member == "sendBeacon" && len(e.Args) > 0:
		row, method = "UC-C5", "POST"
	default:
		tag("UC-CD")
		return
	}
	s := siteOf(expression(r, call.URLScope, url, 0))
	s.Method = method
	c.addCall(row, call.Span, s)
}

// hole stands for a part of a URL the code does not write out.
const hole = "\x00"

// expression renders a URL expression with a hole for every part that is
// not a literal. A variable is followed when the file writes it once.
func expression(r *facts.RouteFacts, scope int, e facts.RouteExpr, depth int) string {
	if depth > 12 {
		return hole
	}
	switch e.Kind {
	case "literal":
		return e.Name
	case "template_string":
		if e.Invalid() {
			return hole
		}
		out := ""
		for _, p := range e.Parts() {
			out += expression(r, scope, p, depth+1)
		}
		return out
	case "binary_expression":
		if e.Operator() != "+" || len(e.Parts()) != 2 {
			return hole
		}
		return expression(r, scope, e.Parts()[0], depth+1) + expression(r, scope, e.Parts()[1], depth+1)
	case "parenthesized_expression":
		if len(e.Parts()) == 1 {
			return expression(r, scope, e.Parts()[0], depth+1)
		}
	case "identifier":
		for at := scope; at >= 0 && at < len(r.URLScopes); at = r.URLScopes[at].Parent {
			b, ok := r.URLScopes[at].Bindings[e.Name]
			if !ok {
				continue
			}
			if v := b.Evaluation; v != nil && (v.Constant || v.Single) && !v.Reassigned && !v.Mutated && v.Value.Kind != "" {
				return expression(r, at, v.Value, depth+1)
			}
			return hole
		}
	}
	return hole
}

var origin = regexp.MustCompile(`^(?:[a-zA-Z][a-zA-Z0-9+.-]*:)?//[^/?#]*`)

// siteOf reads the path of a rendered URL. A path without one literal
// segment says nothing about a route, so it is not known.
func siteOf(url string) Site {
	var s Site
	for _, mark := range []string{"{{", "{%", "<%", "<?"} {
		if strings.Contains(url, mark) {
			// The rest of a template expression that was not read.
			return s
		}
	}
	if o := origin.FindString(url); o != "" {
		if !strings.Contains(o, hole) {
			s.Origin = o
		}
		url = url[len(o):]
	} else if !strings.HasPrefix(url, "/") {
		if strings.HasPrefix(url, hole) || strings.HasPrefix(url, ".") {
			cut := strings.IndexByte(url, '/')
			if cut < 0 {
				return s
			}
			url = url[cut:]
		} else {
			// A relative address: what precedes it is the page's.
			url = "/" + url
		}
		s.PrefixUnknown = true
	}
	if i := strings.IndexAny(url, "?#"); i >= 0 {
		url = url[:i]
	}
	literal := false
	var segments []string
	for _, part := range strings.Split(strings.Trim(url, "/"), "/") {
		if strings.Contains(part, hole) || len(part) > 1 && part[0] == ':' {
			part = "{}"
		} else if part != "" {
			literal = true
		}
		segments = append(segments, part)
	}
	if !literal {
		return Site{Origin: s.Origin}
	}
	s.Path = "/" + strings.Join(segments, "/")
	return s
}

// languages are the text rows of source files no pass reads: the file
// extensions and the tokens that name an HTTP client.
var languages = []struct {
	row        string
	extensions []string
	token      *regexp.Regexp
}{
	{"UC-C8", []string{".java", ".kt", ".kts"}, regexp.MustCompile(`(?m)^\s*import\s+(org\.apache\.(?:http|hc)\.|okhttp3\.|java\.net\.http\.|java\.net\.HttpURLConnection|org\.springframework\.web\.client\.|org\.springframework\.web\.reactive\.function\.client\.|feign\.|org\.springframework\.cloud\.openfeign\.|retrofit2\.|io\.ktor\.client\.|jakarta\.ws\.rs\.client\.|javax\.ws\.rs\.client\.)`)},
	{"UC-C9", []string{".cs"}, regexp.MustCompile(`\b(new\s+HttpClient\s*\(|IHttpClientFactory|WebRequest\.Create|new\s+RestClient\s*\()`)},
	{"UC-C10", []string{".php"}, regexp.MustCompile(`\b(curl_init\s*\(|GuzzleHttp\\|HttpClientInterface)`)},
	{"UC-C11", []string{".rb"}, regexp.MustCompile(`\b(Net::HTTP|Faraday|HTTParty|RestClient|Typhoeus)\b`)},
	{"UC-C12", []string{".dart"}, regexp.MustCompile(`(?m)^\s*import\s+['"](package:(?:http|dio)/)`)},
	{"UC-C13", []string{".go"}, regexp.MustCompile(`(?m)(?:^\s*(?:import\s+)?(?:[\w.]+\s+)?"((?:github\.com/go-resty/resty|resty\.dev|github\.com/hashicorp/go-retryablehttp|github\.com/imroc/req|github\.com/dghubble/sling)[^"]*)"|\b(fasthttp\.(?:Do|Get|Post)[A-Za-z]*\(|fasthttp\.(?:\w*Client)\s*\{))`)},
	{"UC-C14", []string{".rs"}, regexp.MustCompile(`\b(surf::|isahc::|awc::|ureq::|hyper_util::client\b)`)},
}

// componentFiles hold requests no pass reads (row UC-C15); markupFiles may
// also hold htmx attributes and forms (rows UC-C16, UC-C17).
var (
	componentFiles = []string{".vue", ".svelte", ".astro"}
	markupFiles    = []string{".html", ".htm", ".tmpl", ".gohtml", ".tpl", ".hbs", ".handlebars", ".mustache", ".ejs", ".erb", ".jinja", ".jinja2", ".j2", ".njk", ".twig", ".liquid", ".php", ".templ", ".jsp", ".jspx", ".jspf", ".tag"}
)

var (
	scriptBlock  = regexp.MustCompile(`(?is)<script\b[^>]*>(.*?)</script>`)
	requestToken = regexp.MustCompile(`(?:^|[^\w.$])(?:window\.)?(fetch|\$fetch|useFetch|axios|\$http|\$\.ajax|\$\.get|\$\.post|\$\.getJSON|ky|ofetch)(?:\.(get|post|put|patch|delete|head))?\s*(?:<[^()<>]*>)?\(\s*()`)
	htmxToken    = regexp.MustCompile(`(?i)\s(?:data-)?hx-(get|post|put|patch|delete)\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	formToken    = regexp.MustCompile(`(?is)<form\b([^>]*)>`)
	formAction   = regexp.MustCompile(`(?is)(?:^|\s)action\s*=\s*(?:"([^"]*)"|'([^']*)')`)
	formMethod   = regexp.MustCompile(`(?is)(?:^|\s)method\s*=\s*["']?(get|post)\b`)
	htmlComment  = regexp.MustCompile(`(?s)<!--.*?-->`)
)

// source reads a file no language pass parses for requests, as text.
func (c *collector) source(file string) {
	source := c.text
	ext := strings.ToLower(path.Ext(file))
	for _, l := range languages {
		if !slices.Contains(l.extensions, ext) {
			continue
		}
		for _, m := range l.token.FindAllStringSubmatchIndex(source, -1) {
			at := m[2]
			if at < 0 {
				at = m[4]
			}
			if !c.commented(at) {
				// The first is enough: an import or a constructor says
				// the file makes requests, not how many.
				c.addText(l.row, "", at, Site{})
				break
			}
		}
	}
	component, markup := slices.Contains(componentFiles, ext), slices.Contains(markupFiles, ext)
	if !component && !markup {
		return
	}
	// Comments keep their length, so every offset stays the file's.
	source = htmlComment.ReplaceAllStringFunc(source, blank)
	jsp := slices.Contains(jspFiles, ext)
	if jsp {
		source = jspComment.ReplaceAllStringFunc(source, blank)
	}
	c.sourceText = newSourceText(source)
	// The address of a tag: a template expression holds quotes of its own,
	// so it is taken out before the attribute is cut at a quote.
	tags := replaceTemplates(source, templateValue)
	if jsp {
		tags = jspTag.ReplaceAllStringFunc(tags, jspValue)
	}
	blocks := [][]int{{0, len(source)}}
	if markup {
		blocks = nil
		for _, m := range scriptBlock.FindAllStringSubmatchIndex(source, -1) {
			blocks = append(blocks, []int{m[2], m[3]})
		}
	}
	for _, b := range blocks {
		for _, m := range requestToken.FindAllStringSubmatchIndex(source[b[0]:b[1]], -1) {
			at := b[0] + m[2]
			if c.commented(at) {
				continue
			}
			s := siteOf(c.value(b[0]+m[6], at))
			if m[4] >= 0 {
				s.Method = verbs[source[b[0]+m[4]:b[0]+m[5]]]
			}
			c.addText("UC-C15", "", at, s)
		}
	}
	for _, m := range htmxToken.FindAllStringSubmatchIndex(tags, -1) {
		s := siteOf(markupValue(tags, m, 4))
		s.Method = strings.ToUpper(tags[m[2]:m[3]])
		c.addText("UC-C16", "", m[2], s)
	}
	for _, m := range formToken.FindAllStringSubmatchIndex(tags, -1) {
		attributes := tags[m[2]:m[3]]
		action := formAction.FindStringSubmatchIndex(attributes)
		if action == nil {
			// Without an action the browser submits to the page's own
			// address, which is not in the file.
			continue
		}
		s := siteOf(markupValue(attributes, action, 2))
		s.Method = "GET"
		if v := formMethod.FindStringSubmatch(attributes); v != nil {
			s.Method = strings.ToUpper(v[1])
		}
		c.addText("UC-C17", "", m[0], s)
	}
}

// jspFiles write addresses with tags of a tag library, too.
var (
	jspFiles   = []string{".jsp", ".jspx", ".jspf", ".tag"}
	jspComment = regexp.MustCompile(`(?s)<%--.*?--%>`)
	jspTag     = regexp.MustCompile(`</?[A-Za-z][\w-]*:[A-Za-z][\w.-]*(?:[^<>"']|"[^"<>]*"|'[^'<>]*')*>`)
	jspURL     = regexp.MustCompile(`^<[\w-]+:url\b(?s:.*?)\s(?:value|action)\s*=\s*["'](/[^"'\s]*)["']`)
)

// jspValue stands in for a tag of a tag library: the path a url tag writes,
// below the application's context path, or a hole. A form stays.
func jspValue(tag string) string {
	if strings.HasPrefix(tag, "<form:form") {
		return tag
	}
	value := hole
	if m := jspURL.FindStringSubmatch(tag); m != nil {
		value += m[1]
	}
	if len(value) > len(tag) || strings.Contains(tag, "\n") {
		return blank(tag)
	}
	return value + strings.Repeat(pad, len(tag)-len(value))
}

func blank(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\n' {
			return r
		}
		return ' '
	}, strings.ToValidUTF8(s, " "))
}

// pad fills a replaced template expression up to its length, so every
// offset stays the file's; markupValue takes it out.
const pad = "\x01"

// writtenPath is a template expression that calls one function with a path
// it writes out: `{{ routePath "/feed/%d/refresh" .ID }}`. What the function
// puts before the path is not known.
var (
	writtenPath = regexp.MustCompile(`^(?:\{\{|\{%|<%|<\?)[-=]?\s*([\w.$]+)[\s(]\s*["'](/[^"'\s]*)["'][^"']*$`)
	formatVerb  = regexp.MustCompile(`%[+#0-9.]*[a-z]`)
)

// templateValue stands in for a template expression: the path it writes, or
// a hole. Line ends are kept.
func templateValue(expression string) string {
	value := hole
	if m := writtenPath.FindStringSubmatch(expression); m != nil && !templateWord[m[1]] {
		value = hole + formatVerb.ReplaceAllString(m[2], hole)
	}
	if strings.Contains(expression, "\n") || len(value) > len(expression) {
		return strings.Map(func(r rune) rune {
			if r == '\n' {
				return r
			}
			return 0
		}, strings.ToValidUTF8(expression, " ")) + strings.Repeat(pad, len(expression)-len([]rune(strings.ToValidUTF8(expression, " "))))
	}
	return value + strings.Repeat(pad, len(expression)-len(value))
}

// templateWord are the words that open a condition, a loop or a block: a
// path beside them is compared or named, not requested.
var templateWord = map[string]bool{"if": true, "else": true, "elif": true, "elsif": true, "unless": true, "with": true, "range": true, "for": true, "each": true,
	"eq": true, "ne": true, "and": true, "or": true, "not": true, "block": true, "define": true, "template": true, "include": true, "extends": true, "partial": true, "render": true, "import": true, "set": true, "php": true, "case": true, "when": true}

// markupValue is the attribute value in one of two quote groups starting
// at group index i.
func markupValue(source string, m []int, i int) string {
	if m[i] < 0 {
		i += 2
	}
	return strings.ReplaceAll(source[m[i]:m[i+1]], pad, "")
}

// Value is the stored form of a file's records.
func Value(records []Record) []any {
	out := []any{}
	for _, r := range records {
		sites := []any{}
		for _, s := range r.Sites {
			site := map[string]any{"line": s.Line, "method": nil, "path": nil}
			if s.Method != "" {
				site["method"] = s.Method
			}
			if s.Origin != "" {
				site["origin"] = s.Origin
			}
			if s.Path != "" {
				site["path"] = s.Path
				if s.PrefixUnknown {
					site["prefix_unknown"] = true
				}
			}
			sites = append(sites, site)
		}
		m := map[string]any{"client": r.Client, "sites": sites}
		if r.Library != "" {
			m["library"] = r.Library
		}
		if r.Scope != "" {
			m["scope"] = r.Scope
		}
		if r.NotListed > 0 {
			m["sites_not_listed"] = r.NotListed
		}
		out = append(out, m)
	}
	return out
}
