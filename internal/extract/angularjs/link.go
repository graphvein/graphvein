package angularjs

import (
	"bytes"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/identity"
	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/extract/outboundlink"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Library is the calls' `library` attribute.
const Library = "angularjs"

// Input is what the pass reads.
type Input struct {
	// Scripts are the TypeScript and JavaScript facts.
	Scripts map[string]facts.Facts
	// Sources are the scanned files' bytes.
	Sources map[string][]byte
	// Calls are the client call pass's nodes: a call it already recorded
	// (a declared wrapper) is not recorded twice.
	Calls []contract.Node
	// Nodes are the routes and the identity pass's nodes.
	Nodes []contract.Node
	Tests testscope.Rules
	// Inline are the read inline scripts of the HTML files, by file.
	Inline map[string][]*facts.AngularJSSyntax
	// Declared holds the services graphvein.yaml names, whose addresses a
	// page's gateway may forward to (row SI-D5).
	Declared outbound.Declarations
}

// InlineScript is one inline script of an HTML file that names `$http`.
type InlineScript struct {
	File string
	Text string
	line int // lines before the text
	col  int // bytes before it on its line
}

// InlineScripts lists the inline scripts whose calls the caller reads with
// the script reader and gives back through Place.
func InlineScripts(sources map[string][]byte) []InlineScript {
	var out []InlineScript
	for file, src := range sources {
		if ext := strings.ToLower(path.Ext(file)); ext != ".html" && ext != ".htm" || !bytes.Contains(src, []byte("$http")) {
			continue
		}
		for _, e := range readHTML(string(src)).elements {
			if _, given := e.attrs["src"]; given || !e.javascript() || !strings.Contains(e.text, "$http") {
				continue
			}
			before := string(src[:e.at])
			out = append(out, InlineScript{File: file, Text: e.text, line: strings.Count(before, "\n"), col: len(before) - strings.LastIndex(before, "\n") - 1})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].File < out[j].File || out[i].File == out[j].File && (out[i].line < out[j].line || out[i].line == out[j].line && out[i].col < out[j].col)
	})
	return out
}

// Place moves what the reader found in the script to its place in the file.
func (s InlineScript) Place(a *facts.AngularJSSyntax) *facts.AngularJSSyntax {
	for i := range a.Calls {
		span := &a.Calls[i].Span
		if span.StartLine == 1 {
			span.StartColumn += s.col
		}
		if span.EndLine == 1 {
			span.EndColumn += s.col
		}
		span.StartLine += s.line
		span.EndLine += s.line
	}
	for i := range a.Changes {
		a.Changes[i].Line += s.line
	}
	return a
}

// Link records the `$http` calls of the scripts and links those whose
// page and server are proven.
func Link(in Input) ([]contract.Node, []contract.Edge) {
	var files []string
	for f, fact := range in.Scripts {
		if fact.AngularJS != nil && len(fact.AngularJS.Calls) > 0 {
			files = append(files, f)
		}
	}
	for f, scripts := range in.Inline {
		for _, a := range scripts {
			if len(a.Calls) > 0 {
				files = append(files, f)
				break
			}
		}
	}
	if len(files) == 0 {
		return nil, nil
	}
	sort.Strings(files)
	taken := map[string]bool{}
	for _, n := range in.Calls {
		if n.Span != nil {
			taken[site(n.File, *n.Span)] = true
		}
		taken[n.Identity] = true
	}
	l := &linker{in: in, model: identity.NewModel(in.Nodes).Declare(in.Declared), endpoints: outboundlink.New(in.Nodes)}
	for _, s := range l.model.PageServers() {
		l.servers = append(l.servers, newServer(s, in))
	}
	var nodes []contract.Node
	var edges []contract.Edge
	for _, file := range files {
		owners := map[string]facts.ClientCall{}
		if r := in.Scripts[file].Routes; r != nil {
			for _, c := range r.Clients {
				owners[site(file, c.Span)] = c
			}
		}
		var calls []facts.AngularJSCall
		if a := in.Scripts[file].AngularJS; a != nil {
			calls = a.Calls
		}
		for _, a := range in.Inline[file] {
			calls = append(calls, a.Calls...)
		}
		last := map[string]int{}
		for _, c := range calls {
			at := site(file, c.Span)
			if taken[at] {
				continue
			}
			taken[at] = true
			method := c.Method
			if method == "" {
				method = "DYNAMIC"
			}
			owner, name := owners[at], method+" "+c.URLText
			if owner.Owner == "" {
				owner.Owner, owner.OwnerName = facts.ID("file", file, file), ""
			}
			qualified := facts.Join(owner.OwnerName, name)
			id := facts.ID("client_call", file, qualified)
			id = numbered(id, taken, last, func(k int) string {
				return facts.ID("client_call", file, fmt.Sprintf("%s@%d", qualified, k))
			})
			taken[id] = true
			_, _, qualified, _ = contract.ParseIdentity(id)
			span := c.Span
			n := contract.Node{Type: "node", Kind: "client_call", Level: 4, Identity: id, Name: name, QualifiedName: qualified, File: file, Span: &span, ContentHash: c.Hash}
			attrs, edge := l.call(n, c)
			n.Attributes = attrs
			nodes = append(nodes, n)
			edges = append(edges, facts.Edge("contains", owner.Owner, id, file, span))
			if edge != nil {
				edges = append(edges, *edge)
			}
		}
	}
	return nodes, edges
}

func site(file string, s contract.Span) string {
	return fmt.Sprintf("%s:%d:%d:%d:%d", file, s.StartLine, s.StartColumn, s.EndLine, s.EndColumn)
}

type linker struct {
	in        Input
	model     *identity.Model
	endpoints *outboundlink.Linker
	servers   []*server
}

func (l *linker) call(n contract.Node, c facts.AngularJSCall) (map[string]any, *contract.Edge) {
	attrs := map[string]any{"library": Library, "method": nil, "base": "none", "status": "dynamic", "url_expression": c.URLText, "wrapper": nil}
	if c.Method != "" {
		attrs["method"] = c.Method
	} else {
		attrs["method_expression"] = c.MethodText
	}
	test := testscope.Classify(n.File, l.in.Tests) == testscope.Test
	if test {
		attrs["scope"] = "test"
	}
	entry := map[string]any{"template": nil, "origin": nil, "conditional": false, "resolution": "literal", "status": "dynamic", "match": nil, "candidates": []string{}, "candidate_count": 0}
	attrs["paths"] = []map[string]any{entry}
	template, trailing, ok := pathTemplate(c.URL)
	if !ok || c.Cached {
		// Not a path-absolute URL, or a request the cache may answer.
		tag("AJ-U")
		return attrs, nil
	}
	if len(c.URL) > 1 {
		entry["resolution"] = "evaluated"
	}
	entry["template"] = template
	if trailing {
		entry["trailing_slash"] = true
	}
	var id outbound.Identity
	proof := l.prove(n.File, c)
	if proof.row != "" {
		tag(proof.row)
		id = identity.PageUnplaced(reasonOf(proof.row))
		attrs["page_note"] = proof.note
	} else {
		full := template
		if trailing {
			full += "/"
		}
		id = identity.FromPlacement(l.model.Hop(l.model.Page(proof.server.PageServer, proof.page, path.Dir(proof.page)), full))
		attrs["page"] = proof.page
	}
	set := func(key string, value any) {
		attrs[key], entry[key] = value, value
	}
	set("service_identity", outboundlink.IdentityAttribute(id))
	if !id.Placed {
		set("status", outbound.CallStatusUnplaced)
		set("unplaced_reason", id.Reason)
		return attrs, nil
	}
	full := outboundlink.EndpointPath(id, template, outbound.JoinText)
	trailing = strings.HasSuffix(full, "/") && full != "/"
	if trailing {
		full = strings.TrimSuffix(full, "/")
	}
	r := l.endpoints.Link(id, c.Method, full, trailing, test)
	set("status", r.Status)
	entry["candidates"], entry["candidate_count"] = r.Candidates, r.Count
	if r.Reason != "" {
		set("unplaced_reason", r.Reason)
	}
	if r.Match != "" {
		entry["match"] = r.Match
	}
	if r.Status != "linked" {
		return attrs, nil
	}
	set("assumes", r.Assumes)
	set("confidence", r.Confidence)
	e := outboundlink.Edge(n.Identity, r.Candidates[0], n.File, *n.Span, r.Confidence)
	return attrs, &e
}

func reasonOf(row string) string {
	for _, r := range Rows {
		if r.ID == row {
			return r.Reason
		}
	}
	return ""
}

// pathTemplate is the path of a path-absolute URL as the client pass
// writes a template: a segment holding a parameter is one parameter, the
// text from `?` or `#` on is dropped, dot segments are removed as the
// browser does. trailing reports a slash at the end; ok is false for any
// other URL.
func pathTemplate(pieces []facts.AngularJSPiece) (template string, trailing, ok bool) {
	if len(pieces) == 0 || !pieces[0].Literal || !strings.HasPrefix(pieces[0].Text, "/") || strings.HasPrefix(pieces[0].Text, "//") || strings.Contains(pieces[0].Text, "\\") ||
		pieces[0].Text == "/" && len(pieces) > 1 && !pieces[1].Literal {
		// A parameter after the first slash may start with a slash: the
		// URL would name another origin.
		return "", false, false
	}
	var segments []string
	segment, name, dynamic := "", "", false
	flush := func() {
		if dynamic {
			segment = "{" + name + "}"
		}
		segments = append(segments, segment)
		segment, name, dynamic = "", "", false
	}
read:
	for _, p := range pieces {
		if !p.Literal {
			if !dynamic {
				name = p.Text
			}
			dynamic = true
			continue
		}
		for _, c := range p.Text {
			switch c {
			case '?', '#':
				break read
			case '/':
				flush()
			default:
				segment += string(c)
			}
		}
	}
	flush()
	// The text before the first slash is empty.
	segments = segments[1:]
	if last := len(segments) - 1; last > 0 && segments[last] == "" && segments[last-1] != "" {
		segments, trailing = segments[:last], true
	}
	template, _ = outbound.RemoveDots("/" + strings.Join(segments, "/"))
	return template, trailing && template != "/", true
}

// proof is the page and server of a call, or the row that refuses it.
type proof struct {
	server *server
	page   string
	row    string
	note   string
}

// prove finds the one server and a page of it that run the call's module
// with its script (rows AJ-P1 to AJ-P3), or why there is none.
func (l *linker) prove(file string, c facts.AngularJSCall) proof {
	if len(l.in.Inline[file]) > 0 {
		return proof{row: "AJ-R9", note: "the call is in an inline script of " + file}
	}
	if c.Module == "" {
		return proof{row: "AJ-R9", note: "the module is held by " + c.Holder + ", which " + file + " does not declare"}
	}
	refused := proof{row: "AJ-R7", note: "no nginx service of a Compose file serves " + file + " as committed"}
	if form := l.model.UnreadPages(); form != "" {
		refused.note += "; not read: " + form
	}
	for _, s := range l.servers {
		if form := s.unanswered[file]; form != "" {
			refused.note += "; not read: service " + s.Service + " of " + s.ComposeFile + ": " + form
			break
		}
	}
	var found []proof
	for _, s := range l.servers {
		if s.Unread != "" && s.MayHold(file) {
			return proof{row: "AJ-R7", note: "the files service " + s.Service + " of " + s.ComposeFile + " serves are not read (" + s.Unread + ")"}
		}
	}
	for _, s := range l.servers {
		url, ok := s.urls[file]
		if !ok {
			continue
		}
		tag("AJ-P1")
		switch p := l.provePage(s, file, url, c); {
		case p.row == "":
			found = append(found, p)
		case p.row != "AJ-R7":
			return p
		default:
			refused = p
		}
	}
	switch {
	case len(found) == 0:
		return refused
	case len(found) > 1:
		return proof{row: "AJ-R8", note: "services " + found[0].server.Service + " of " + found[0].server.ComposeFile + " and " + found[1].server.Service + " of " + found[1].server.ComposeFile + " serve the page"}
	}
	s := found[0].server
	if other := l.model.Fronted(s.PageServer); other != "" {
		return proof{row: "AJ-R8", note: "gateway " + other + " of " + s.ComposeFile + " may stand before " + s.Service}
	}
	if !s.Published && s.PortUnread != "" {
		return proof{row: "AJ-R7", note: "the port " + s.PortUnread + " of service " + s.Service + " of " + s.ComposeFile + " is not read"}
	}
	if !s.Published {
		return proof{row: "AJ-R7", note: "service " + s.Service + " of " + s.ComposeFile + " publishes no port"}
	}
	return found[0]
}

// provePage finds a page of a server that loads the script and runs the
// call's module. Every page that does must allow the link.
func (l *linker) provePage(s *server, file, url string, c facts.AngularJSCall) proof {
	refused := proof{row: "AJ-R7", note: "no page of service " + s.Service + " loads " + file}
	first := proof{}
	for _, page := range s.pages(l.in) {
		if !page.scripts[url] {
			continue
		}
		tag("AJ-P2")
		run, p := l.runs(s, page, file, c)
		switch {
		case !run:
			refused = p
		case p.row != "":
			return p
		case first.server == nil:
			first = p
		}
	}
	if first.server == nil {
		return refused
	}
	if s.auditRow != "" {
		return proof{row: s.auditRow, note: s.auditNote}
	}
	tag("AJ-P3")
	return first
}

// own are the modules AngularJS 1.x publishes itself.
var own = map[string]bool{"ng": true, "ngAnimate": true, "ngAria": true, "ngCookies": true, "ngMessages": true, "ngParseExt": true, "ngResource": true, "ngRoute": true, "ngSanitize": true, "ngTouch": true}

// runs reports whether the page's application holds the call's module,
// and the row that refuses the page.
func (l *linker) runs(s *server, page *servedPage, file string, c facts.AngularJSCall) (bool, proof) {
	refuse := func(row, note string) proof { return proof{row: row, note: note} }
	if page.unread != "" {
		return true, refuse("AJ-R7", page.unread)
	}
	if page.app == "" {
		return false, refuse("AJ-R7", page.file+" names no module in ng-app")
	}
	creations := map[string][]facts.AngularJSModule{}
	for _, script := range page.local {
		if fact := l.in.Scripts[script]; fact.AngularJS != nil {
			for _, m := range fact.AngularJS.Modules {
				creations[m.Name] = append(creations[m.Name], m)
			}
		}
	}
	seen, queue, holds, broken := map[string]bool{page.app: true}, []string{page.app}, false, ""
	for len(queue) > 0 {
		name := queue[0]
		queue = queue[1:]
		holds = holds || name == c.Module
		made := creations[name]
		inline := page.createsInline(name)
		switch {
		case len(made) == 0 && !inline && own[name]:
			continue
		case len(made) != 1 || inline:
			if broken == "" {
				broken = fmt.Sprintf("module %s is created %d times by the scripts of %s", name, len(made), page.file)
				if inline {
					broken = "an inline script of " + page.file + " creates module " + name
				}
			}
		case !made[0].RequiresRead:
			broken = "the modules " + name + " requires are not read"
		}
		for _, m := range made {
			for _, r := range m.Requires {
				if !seen[r] {
					seen[r] = true
					queue = append(queue, r)
				}
			}
		}
	}
	if n := page.registrations(c.Kind, c.Name); broken == "" && holds && n > 1 {
		broken = fmt.Sprintf("the scripts of %s register the name %s %d times", page.file, c.Name, n)
	}
	switch {
	case broken != "":
		return true, refuse("AJ-R4", broken)
	case !holds:
		return false, refuse("AJ-R7", "the application of "+page.file+" does not require module "+c.Module)
	case page.strict && c.Injection == facts.AngularJSImplicit:
		return true, refuse("AJ-R5", page.file+" sets ng-strict-di and the function names its services implicitly")
	case page.base != "":
		return true, refuse("AJ-R6", page.base)
	}
	return true, proof{server: s, page: page.file}
}

// server is one page server with the repository files it serves.
type server struct {
	identity.PageServer
	// files are the served files by URL, urls the reverse.
	files map[string]string
	urls  map[string]string
	// unanswered are the files whose URL nginx's routing is not read for,
	// with the form that stops it.
	unanswered map[string]string
	// auditRow and auditNote name a served text that can change requests.
	auditRow, auditNote string
	// served are the server's pages, once read.
	read   bool
	served []*servedPage
}

func newServer(s identity.PageServer, in Input) *server {
	sources := in.Sources
	out := &server{PageServer: s, files: map[string]string{}, urls: map[string]string{}, unanswered: map[string]string{}}
	written := map[string]bool{}
	for _, w := range s.Written {
		written[w.Path] = true
	}
	var files []string
	for f := range sources {
		files = append(files, f)
	}
	sort.Strings(files)
	for _, f := range files {
		for _, c := range s.Copies {
			at, ok := under(f, c.From, c.To)
			if !ok || written[at] || out.source(at, sources) != f {
				continue
			}
			for _, l := range s.Locations {
				url, ok := under(at, l.Root, "")
				if !ok || out.urls[f] != "" {
					continue
				}
				hit, form, ok := s.Answers(url)
				if ok && hit.Config == l.Config {
					out.files[url], out.urls[f] = f, url
				} else if form != "" {
					out.unanswered[f] = form
				}
			}
		}
	}
	return out
}

// under maps a path at or under from to the same path under to.
func under(p, from, to string) (string, bool) {
	if from == "." {
		return path.Join(to, p), true
	}
	if p == from {
		return to, to != ""
	}
	rest, ok := strings.CutPrefix(p, strings.TrimSuffix(from, "/")+"/")
	return strings.TrimSuffix(to, "/") + "/" + rest, ok
}

// source is the repository file at a container path: the last copy that
// holds it.
func (s *server) source(at string, sources map[string][]byte) string {
	for i := len(s.Copies) - 1; i >= 0; i-- {
		if f, ok := under(at, s.Copies[i].To, s.Copies[i].From); ok {
			f = strings.TrimPrefix(f, "./")
			if _, given := sources[f]; given {
				return f
			}
		}
	}
	return ""
}

// numbered returns id, or the first free one of number(2), number(3), ... A
// script may repeat one call thousands of times: last keeps the number each id
// got last, since those below it are taken.
func numbered(id string, taken map[string]bool, last map[string]int, number func(int) string) string {
	free := id
	for k := max(last[id], 1) + 1; taken[free]; k++ {
		free, last[id] = number(k), k
	}
	return free
}

// servedPage is one HTML file a server serves.
type servedPage struct {
	file   string
	unread string
	// app and strict are angularInit's reading of the page.
	app    string
	strict bool
	// base names a base URL that is not read.
	base string
	// scripts are the URLs of the page's scripts on its own origin, local
	// the repository files they are.
	scripts map[string]bool
	local   []string
	inline  []string
	// texts are the page's scripts, inline ones included, and registered
	// what they register, once a call asks.
	texts      []string
	registered *registrationIndex
}

// registrations is registrationIndex.count over the page's scripts.
func (p *servedPage) registrations(kind, name string) int {
	if p.registered == nil {
		p.registered = newRegistrationIndex(p.texts)
	}
	return p.registered.count(kind, name)
}

// createsInline reports an inline script that creates a module.
func (p *servedPage) createsInline(name string) bool {
	create := regexp.MustCompile(`\bmodule\s*\(\s*['"` + "`" + `]` + regexp.QuoteMeta(name) + `['"` + "`" + `]\s*,`)
	for _, text := range p.inline {
		if create.MatchString(text) {
			return true
		}
	}
	return false
}

// pages reads the server's HTML files and searches every served script and
// page for the texts of rows AJ-R1 to AJ-R3, once.
func (s *server) pages(in Input) []*servedPage {
	sources := in.Sources
	if s.read {
		return s.served
	}
	s.read = true
	search := func(file string) {
		if s.auditRow == "" {
			var changes []facts.AngularJSChange
			if a := in.Scripts[file].AngularJS; a != nil {
				changes = a.Changes
			}
			for _, a := range in.Inline[file] {
				changes = append(changes, a.Changes...)
			}
			s.auditRow, s.auditNote = audit(file, sources[file], changes)
		}
	}
	var urls []string
	for u := range s.files {
		urls = append(urls, u)
	}
	sort.Strings(urls)
	for _, u := range urls {
		file := s.files[u]
		switch strings.ToLower(path.Ext(file)) {
		case ".js", ".mjs":
			search(file)
		case ".html", ".htm":
			search(file)
			p, texts := s.page(u, file, sources)
			for _, t := range texts {
				search(t)
			}
			s.served = append(s.served, p)
		}
	}
	return s.served
}

// page reads one HTML file at its URL and the files it includes; it
// returns the included files.
func (s *server) page(url, file string, sources map[string][]byte) (*servedPage, []string) {
	p := &servedPage{file: file, scripts: map[string]bool{}}
	stop := func(note string) {
		if p.unread == "" {
			p.unread = note
		}
	}
	d := readHTML(string(sources[file]))
	if d.directive != "" {
		stop(file + " holds the server-side directive " + d.directive)
	}
	base := url
	elements := func(list []element, source string, patched bool) {
		for _, e := range list {
			if e.name == "base" {
				if href, given := e.attrs["href"]; given {
					next, ok := resolve(url, href)
					if !ok {
						p.base = "the base URL " + href + " of " + source
						continue
					}
					base = next
				}
			}
			if !e.javascript() {
				continue
			}
			src, given := e.attrs["src"]
			if !given {
				p.inline = append(p.inline, e.text)
				continue
			}
			target, ok := resolve(base, strings.TrimSpace(src))
			if !ok {
				// Another origin's script: assumption SI-V21.
				continue
			}
			local, known := s.files[target]
			switch {
			case known:
				p.scripts[target] = true
				p.local = append(p.local, local)
			case !patched:
				stop("the script " + src + " of " + source + " is not a file of the repository " + s.Service + " serves as committed")
			}
		}
	}
	elements(d.elements, file, false)
	var texts []string
	for _, include := range d.includes {
		target, ok := resolve(url, include)
		sourcesOf, patched, known := s.include(target)
		if !ok || !known {
			stop("the include " + include + " of " + file + " is not a file of the repository")
			continue
		}
		for _, f := range sourcesOf {
			inner := readHTML(string(sources[f]))
			if inner.directive != "" || len(inner.includes) > 0 {
				stop(f + " holds a server-side directive")
			}
			for _, e := range inner.elements {
				if _, app := e.directive("app"); app {
					stop(f + ", included by " + file + ", holds ng-app")
				}
			}
			elements(inner.elements, f, patched)
			texts = append(texts, f)
		}
	}
	for _, prefix := range prefixes {
		found := false
		for _, e := range d.elements {
			if app, ok := e.attrs[prefix+"app"]; ok {
				p.app = app
				_, p.strict = e.directive("strict-di")
				found = true
				break
			}
		}
		if found {
			break
		}
	}
	for _, f := range p.local {
		p.texts = append(p.texts, string(sources[f]))
	}
	p.texts = append(p.texts, p.inline...)
	for _, text := range p.inline {
		if writtenBase.MatchString(pageBase.ReplaceAllString(text, "")) {
			p.base = "a script of " + file + " writes a base URL that is not read"
		}
	}
	return p, texts
}

// include is the repository files a server-side include may hold: the
// served file itself, or those the entrypoint wrote it from.
func (s *server) include(url string) (files []string, patched, ok bool) {
	if f, served := s.files[url]; served {
		return []string{f}, false, true
	}
	for _, w := range s.Written {
		for _, l := range s.Locations {
			if at, inside := under(w.Path, l.Root, ""); inside && at == url && !w.Unknown && len(w.From) > 0 {
				return w.From, true, true
			}
		}
	}
	return nil, false, false
}

var origin = regexp.MustCompile(`^(?:[A-Za-z][A-Za-z0-9+.-]*:|[/\\]{2})`)

// resolve is the path a URL reference names on the page's own origin; ok
// is false for a reference with a scheme or host.
func resolve(base, ref string) (string, bool) {
	if origin.MatchString(ref) || strings.Contains(ref, "\\") {
		return "", false
	}
	if i := strings.IndexAny(ref, "?#"); i >= 0 {
		ref = ref[:i]
	}
	if ref == "" {
		return base, true
	}
	slash := strings.HasSuffix(ref, "/")
	if !strings.HasPrefix(ref, "/") {
		ref = base[:strings.LastIndex(base, "/")+1] + ref
	}
	ref = path.Clean(ref)
	if slash && ref != "/" {
		ref += "/"
	}
	return ref, true
}
