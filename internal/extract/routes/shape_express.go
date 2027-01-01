package routes

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/logincheck"
	"github.com/graphvein/graphvein/internal/extract/routeshape"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Express and Next.js Pages Router API request and response shape (T029
// SH-E, docs/contract/claims/route-shape-express.md). LinkShapes reads the
// cached parameter-use syntax of each route's handler (facts.ShapeFunction)
// and the functions it passes the request or response to, and stores a
// routeshape.Shape on the route node. Every claim is one row of the
// table; a form no row reads stays not read.

// tagShape (fastapi_shape_contract.go) reports the SH-E rows too: the
// test hook collects the rows of every shape extractor.

// LinkShapes stores the shape attribute on every Express, Next.js Pages
// Router API and App Router route and every Next.js server action of
// nodes, following calls depth calls deep. A shape the model refuses is
// not stored; a diagnostic says why.
func LinkShapes(nodes []contract.Node, files map[string]facts.Facts, modules *typescript.ModuleResolver, depth int, scopeRules ...testscope.Rules) []contract.Diagnostic {
	if !routeshape.ValidDepth(depth) {
		depth = routeshape.DefaultDepth
	}
	l := &shapeLinker{r: &resolver{files: files, objects: map[string]string{}, objectFiles: map[string]string{}, objectScopes: map[string]int{}, modules: modules}, depth: depth, rules: selectedRules(scopeRules)}
	var diagnostics []contract.Diagnostic
	l.nextGET = map[string]bool{}
	for _, n := range nodes {
		if n.Kind == "route" && n.Attributes["framework"] == "nextjs" && n.Attributes["method"] == "GET" {
			l.nextGET[n.File] = true
		}
	}
	for i := range nodes {
		n := &nodes[i]
		if (n.Kind != "route" && n.Kind != "server_action") || n.Attributes == nil {
			continue
		}
		framework, _ := n.Attributes["framework"].(string)
		var read func() *routeshape.Shape
		switch {
		case n.Kind == "server_action" && framework == "nextjs":
			// Server actions (T029 SH-N27..SH-N29).
			read = func() *routeshape.Shape { return l.actionShape(n) }
		case n.Kind != "route":
			continue
		case framework == "express" || framework == "nextjs_pages":
			read = func() *routeshape.Shape { return l.withBuilds(n, framework, l.route(n, framework)) }
		case framework == "nextjs":
			// App Router route handlers (T029 SH-N).
			read = func() *routeshape.Shape { return l.nextRoute(n) }
		default:
			continue
		}
		{
			check, problem := l.loginOf(n, framework)
			if problem != nil {
				diagnostics = append(diagnostics, *problem)
			}
			logincheck.Store(n.Attributes, check)
			l.loginByPath(n, framework)
		}
		shape, err := safeShape(read)
		if err != nil {
			diagnostics = append(diagnostics, contract.Diagnostic{Type: "diagnostic", File: n.File, Severity: "warning", Code: "route_shape_failed", Message: fmt.Sprintf("%s: %v", n.QualifiedName, err)})
			continue
		}
		value, err := routeshape.ToAttribute(shape)
		if err != nil {
			tagShape("D")
			diagnostics = append(diagnostics, contract.Diagnostic{Type: "diagnostic", File: n.File, Severity: "warning", Code: "route_shape_refused", Message: fmt.Sprintf("%s: %v", n.QualifiedName, err)})
			continue
		}
		routeshape.Store(n.Attributes, value)
		if n.Kind == "route" {
			// Model-type uses (row MT-5).
			routeshape.SetModelUses(n.Attributes, shape)
		}
	}
	return diagnostics
}

// safeShape reads one route's shape; a failure becomes an error, so it
// never stops the other routes.
func safeShape(read func() *routeshape.Shape) (shape *routeshape.Shape, err error) {
	defer func() {
		if v := recover(); v != nil {
			shape, err = nil, fmt.Errorf("reading the route shape: %v", v)
		}
	}()
	return read(), nil
}

type shapeLinker struct {
	r     *resolver
	depth int
	// nextGET names the App Router route files that export GET (SH-N22:
	// a HEAD request there may be answered from GET's prerendered output).
	nextGET map[string]bool
	// byOffset and byEnd index each file's shape functions.
	byOffset map[string]map[int]*facts.ShapeFunction
	byEnd    map[string]map[[2]int][]*facts.ShapeFunction
	// repeated are the identities of repeated declarations.
	repeated map[string]bool
	// readings are the repository middleware read, one per function.
	readings map[string]*middlewareReading
	// derefs and values remember what an expression names.
	derefs map[exprKey]derefValue
	values map[exprKey]value
	// rules decide which files are tests.
	rules testscope.Rules
	// built is the linker that also reads packages of the workspace through
	// their build (withBuilds); touched are the files functions were read
	// from, kept by that linker only.
	built   *shapeLinker
	touched map[string]bool
	// patches are the writes of Express's own response; changed names
	// the lists each file changes after their declaration.
	patches     []appPatch
	patchesRead bool
	// replacer says that the repository sets the json replacer, rewrites
	// names the request members it writes, and mounts the objects each
	// app or router is mounted on.
	replacer    *bool
	rewrites    map[string]bool
	mounts      map[string][]string
	callers     []routeshape.Step
	callersRead bool
	changed     map[string]map[string]bool
	// logins remembers the names the login checks resolved.
	logins map[string]logincheck.Value
	// globals are the places that set each member of globalThis.
	globals map[string][]globalPlace
	// passports caches the passport.use registrations (T029 SH-S6).
	passports *passportRegs
}

func (l *shapeLinker) index(file string) {
	if l.byOffset == nil {
		l.byOffset = map[string]map[int]*facts.ShapeFunction{}
		l.byEnd = map[string]map[[2]int][]*facts.ShapeFunction{}
	}
	if _, done := l.byOffset[file]; done {
		return
	}
	off := map[int]*facts.ShapeFunction{}
	end := map[[2]int][]*facts.ShapeFunction{}
	if data := l.r.files[file].Shape; data != nil {
		for i := range data.Functions {
			f := &data.Functions[i]
			off[f.Offset] = f
			key := [2]int{f.EndLine, f.EndColumn}
			end[key] = append(end[key], f)
		}
	}
	l.byOffset[file], l.byEnd[file] = off, end
}

// fnRef is a function the follower reads: its file, its syntax (nil when
// nothing was captured: it uses no parameter in a read form) and its
// function scope.
type fnRef struct {
	file  string
	fn    *facts.ShapeFunction
	scope int
	step  routeshape.Step
	// start is the function's first byte plus one where fn, which knows it,
	// is nil.
	start int
	// wraps is the function a wrapper's inner function calls by the name
	// param (row SH-E51). plain marks a function a wrapper calls with
	// every argument it receives, through the call at via: its own length
	// says nothing.
	wraps *fnRef
	param string
	plain bool
	via   []routeshape.Step
}

// scopeOf is the route scope of the function starting at offset (0 when
// none is found, which resolves names at module level only).
func (l *shapeLinker) scopeOf(file string, offset int) int {
	data := l.r.files[file].Routes
	if data == nil {
		return 0
	}
	for i, s := range data.Scopes {
		if s.Function && s.Start == offset {
			return i
		}
	}
	return 0
}

// byIdentity finds a function node and its shape syntax.
func (l *shapeLinker) byIdentity(identity string) (fnRef, bool) {
	kind, file, _, err := contract.ParseIdentity(identity)
	if err != nil || (kind != "function" && kind != "method") {
		return fnRef{}, false
	}
	for _, n := range l.r.files[file].Nodes {
		if n.Identity != identity || n.Span == nil {
			continue
		}
		l.index(file)
		l.touch(file)
		ref := fnRef{file: file, step: routeshape.Step{File: file, Line: n.Span.StartLine, Function: n.QualifiedName}}
		// The outermost function that starts in the declaration.
		var f *facts.ShapeFunction
		ending := l.byEnd[file][[2]int{n.Span.EndLine, n.Span.EndColumn}]
		for _, g := range ending {
			inside := g.Line > n.Span.StartLine || g.Line == n.Span.StartLine && g.Column >= n.Span.StartColumn
			if inside && (f == nil || g.Offset < f.Offset) {
				f = g
			}
		}
		if len(ending) > 0 && f == nil {
			return fnRef{}, false
		}
		if f != nil {
			ref.fn = f
			ref.scope = l.scopeOf(file, f.Offset)
		}
		return ref, true
	}
	return fnRef{}, false
}

// byOffsetRef finds an inline function by its start byte.
func (l *shapeLinker) byOffsetRef(file string, offset int, name string, line int) fnRef {
	l.index(file)
	l.touch(file)
	ref := fnRef{file: file, step: routeshape.Step{File: file, Line: line, Function: name}}
	if f := l.byOffset[file][offset]; f != nil {
		ref.fn = f
		ref.step.Line = f.Line
		ref.scope = l.scopeOf(file, offset)
	}
	return ref
}

// routeInfo is what one route's shape is read from.
type routeInfo struct {
	node      *contract.Node
	framework string
	handler   *fnRef
	// noHandler says why the handler was not read.
	noHandler routeshape.Gap
	call      *facts.RouteCall
	own       []facts.RouteExpr
	libs      map[string]middlewareUse
	// unread says why a Next.js route's response may not be as written
	// (SH-N24).
	unread string
	// changing are the middleware that may change the handler's response,
	// at changes; statusChanged says that a status it writes may change
	// too (SH-E39).
	changing, changes []routeshape.Step
	statusChanged     bool
	// above says that the mounts of the route's router are not all known.
	above bool
	// assumed are the middleware assumed to leave the response as it is
	// (SH-V1), closed those that never pass a request on: the handler
	// does not run, and no response of it is claimed.
	assumed, closed []routeshape.Step
	// static says why a Next.js route's request is emptied by its route
	// segment config (SH-N24): no name read and no response is claimed.
	static string
	// staticBody marks dynamic = 'error', which also refuses body reads.
	staticBody bool
	// answered names a next.config rule that answers every request to the
	// route before its handler (SH-N24): no response is claimed.
	answered string
}

// middlewareUse is a proven middleware of a known library before the
// route, with where it is registered.
type middlewareUse struct {
	file string
	line int
	name string
}

func (l *shapeLinker) route(n *contract.Node, framework string) *routeshape.Shape {
	shape := routeshape.New(l.depth)
	info := routeInfo{node: n, framework: framework, libs: map[string]middlewareUse{}}
	if framework == "express" {
		l.expressHandler(&info)
	} else {
		l.pagesHandler(&info)
	}
	b := l.builder(&info, shape)
	b.path()
	if info.handler == nil {
		b.tag("SH-E36")
		// The middleware before it runs all the same: its items stand.
		b.middleware()
		b.dropReplaced()
		for _, sec := range []struct {
			section *routeshape.Section
			items   int
		}{{&shape.Query.Section, len(shape.Query.Items)}, {&shape.Header.Section, len(shape.Header.Items)}, {&shape.Cookie.Section, len(shape.Cookie.Items)}, {&shape.Body.Section, len(shape.Body.Items)}, {&shape.Responses.Section, len(shape.Responses.Items)}} {
			sec.section.AddGap(info.noHandler)
			if sec.items > 0 {
				sec.section.State = routeshape.Partial
			}
		}
		b.assumptions()
		b.sortItems()
		return shape
	}
	b.middleware()
	b.request()
	for _, s := range shapeRequestSections {
		b.open[s] = b.noted[s] > 0
	}
	b.responses()
	if b.cookieUnproven {
		b.open[routeshape.SectionCookie] = true
	}
	b.finish()
	b.security()
	return shape
}

// expressHandler finds the registration call of an Express route, its
// handler and its own middleware.
func (l *shapeLinker) expressHandler(info *routeInfo) {
	n := info.node
	data := l.r.files[n.File].Routes
	if data == nil || n.Span == nil {
		info.noHandler = routeshape.Gap{Cause: routeshape.CauseHandlerNotRead}
		return
	}
	method, _ := n.Attributes["method"].(string)
	for i := range data.Calls {
		c := &data.Calls[i]
		m := strings.ToUpper(c.Method)
		if c.Method == "all" {
			m = "ANY"
		}
		if c.Span != *n.Span || m != method {
			continue
		}
		args := c.Args
		if c.Pattern == nil && len(args) > 0 {
			args = args[1:]
		}
		if len(args) == 0 {
			break
		}
		info.call = c
		h := args[len(args)-1]
		// The steps chained before it on the same route(p) run first
		// (rows DA-E4 and SH-E45).
		for _, st := range l.chainedBefore(data, c) {
			tagShape("SH-E45")
			info.own = append(info.own, st.Args...)
		}
		info.own = append(info.own, args[:len(args)-1]...)
		if h.Kind == "arrow_function" || h.Kind == "function_expression" {
			ref := l.byOffsetRef(n.File, h.Offset, "<inline handler>", n.Span.StartLine)
			info.handler = &ref
			return
		}
		if identity, _ := n.Attributes["handler"].(string); identity != "" {
			if ref, ok := l.byIdentity(identity); ok {
				info.handler = &ref
				return
			}
			info.noHandler = noHandler(n, whitespace(h.Text))
			return
		}
		// A CommonJS export of the repository (row SH-E35), a member of
		// what a factory returns, or the function one returns (SH-E48).
		if h.Kind == "identifier" || h.Kind == "member_expression" || h.Kind == "call_expression" {
			if ref, why := l.builder(info, routeshape.New(l.depth)).function(n.File, c.Scope, h, whitespace(h.Text), n.Span.StartLine); why == "" && ref.fn != nil {
				info.handler = &ref
				return
			}
		}
		info.noHandler = noHandler(n, middlewareLabel(h))
		return
	}
	if info.noHandler.Cause == "" {
		info.noHandler = routeshape.Gap{Cause: routeshape.CauseHandlerNotRead}
	}
}

// chainedBefore are the steps of the route(p) chain of c that run before
// it for its method, in chain order.
func (l *shapeLinker) chainedBefore(data *facts.RouteFacts, c *facts.RouteCall) []facts.RouteCall {
	if c.Pattern == nil {
		return nil
	}
	var sites []routeSite
	for _, o := range data.Calls {
		if o.Pattern != nil && o.Pattern.Offset == c.Pattern.Offset {
			sites = append(sites, routeSite{call: o})
		}
	}
	var out []facts.RouteCall
	for _, o := range routeChains(sites)[chainKey("", *c)].before {
		method := strings.ToUpper(c.Method)
		if method == "ALL" {
			method = "ANY"
		}
		if methodMayRun(strings.ToUpper(o.Method), method) {
			out = append(out, o)
		}
	}
	return out
}

// paramCallback finds the `param` call at span and its callback.
func (l *shapeLinker) paramCallback(file string, span contract.Span, name string) (facts.ClientCall, facts.RouteExpr, bool) {
	if data := l.r.files[file].Routes; data != nil {
		for _, c := range data.Clients {
			if c.Span == span && c.Expression.Kind == "call_expression" && len(c.Expression.Args) == 2 && whitespace(c.Expression.Args[1].Text) == name {
				return c, c.Expression.Args[1], true
			}
		}
	}
	return facts.ClientCall{}, facts.RouteExpr{}, false
}

// pagesHandler finds the default-exported handler of a Pages Router API
// file.
func (l *shapeLinker) pagesHandler(info *routeInfo) {
	n := info.node
	if identity, _ := n.Attributes["handler"].(string); identity != "" {
		if ref, ok := l.byIdentity(identity); ok {
			info.handler = &ref
			return
		}
		info.noHandler = noHandler(n, "the default export")
		return
	}
	data := l.r.files[n.File].Routes
	if data != nil && len(data.Scopes) > 0 {
		if b, ok := data.Scopes[0].Bindings["@default"]; ok && (b.Value.Kind == "arrow_function" || b.Value.Kind == "function_expression") {
			line := 1
			if n.Span != nil {
				line = n.Span.StartLine
			}
			ref := l.byOffsetRef(n.File, b.Value.Offset, "default", line)
			info.handler = &ref
			return
		}
	}
	expression, _ := n.Attributes["handler_expression"].(string)
	info.noHandler = noHandler(n, whitespace(expression))
}

// noHandler is the gap of a route whose handler, written as name, was not
// found.
func noHandler(n *contract.Node, name string) routeshape.Gap {
	line := 1
	if n.Span != nil {
		line = n.Span.StartLine
	}
	if name == "" {
		name = "of this route"
	}
	return routeshape.Gap{Cause: routeshape.CauseHandlerNotRead, Names: []string{name}, Places: []routeshape.Step{{File: n.File, Line: line, Function: name}}}
}

// shapeBuilder accumulates one route's sections.
type shapeBuilder struct {
	l     *shapeLinker
	info  *routeInfo
	shape *routeshape.Shape
	sr    *schemaReader
	// gaps are the reasons per section; noted counts them as they are
	// added, so a reader can tell whether a step added one.
	gaps  map[string]*routeshape.Section
	noted map[string]int
	// pathNames are the path parameter names of the template (Pages: they
	// arrive in req.query).
	pathNames map[string]bool
	// refs are the functions read, by follower step.
	refs map[routeshape.Step]fnRef
	// cookieUnproven marks a cookie read without cookie-parser (SH-E9).
	cookieUnproven bool
	// replaced and assigned name the sections whose request object, or
	// fields of it, are written in code: those reads are not claimed.
	replaced map[string]bool
	assigned map[string]map[string]bool
	// rawNoted names the upper-case req.headers keys already noted.
	rawNoted map[string]bool
	// sessions are the next-auth session reads of a Next.js route (T029
	// SH-S23).
	sessions []secSource
	// mw marks the reading of a middleware (middlewareReading): schemas
	// give names, and static types nothing.
	mw bool
	// templates are the route's composed path templates.
	templates []string
	// beforeOpen names the sections a middleware before the handler may
	// read in a form not listed; open the ones the handler does.
	beforeOpen, open map[string]bool
	// openNames, replacedNames, gapNames and errorNames name the
	// middleware not read to the end (per section), replacing a section's
	// value, answering with something not read, and raising errors.
	openNames, replacedNames map[string][]routeshape.Step
	gapNames, errorNames     []routeshape.Step
	// assignedAt, replacedAt and bodyAt are where a field or a section's
	// value is first written and a body field first read.
	assignedAt map[string]map[string]routeshape.Step
	replacedAt map[string]routeshape.Step
	bodyAt     map[string]routeshape.Provenance
	// commonJS counts the CommonJS modules target is stepping through.
	commonJS int
	// delegated counts the factories function is stepping through.
	delegated int
	// tests says the function reads the request's method or path other
	// than as an argument: a branch may depend on it. tested are the
	// functions that do, asked the functions each gives the request to
	// and whose result it uses, and requests the parameters that hold the
	// request.
	tests    bool
	tested   map[routeshape.Step]bool
	asked    map[routeshape.Step][]routeshape.Step
	requests map[routeshape.Step][]int
	// sendAt names the function that holds each send, by file and line.
	sendAt map[string]string
	// wrapping counts the wrappers function is reading.
	wrapping int
	// at is what may happen to a response the middleware being added
	// sends, states that of each middleware read twice, and only the part
	// being added (beforeRoute.only).
	at     responseState
	states map[routeshape.Step]responseState
	only   string
	// bodyLibs are the library middleware the function calls itself.
	bodyLibs []*libraryUse
}

func (l *shapeLinker) builder(info *routeInfo, shape *routeshape.Shape) *shapeBuilder {
	return &shapeBuilder{l: l, info: info, shape: shape, sr: &schemaReader{r: l.r, models: newModelSet()}, gaps: map[string]*routeshape.Section{}, noted: map[string]int{},
		replaced: map[string]bool{}, assigned: map[string]map[string]bool{}, beforeOpen: map[string]bool{}, open: map[string]bool{},
		openNames: map[string][]routeshape.Step{}, replacedNames: map[string][]routeshape.Step{}, assignedAt: map[string]map[string]routeshape.Step{},
		replacedAt: map[string]routeshape.Step{}, bodyAt: map[string]routeshape.Provenance{},
		tested: map[routeshape.Step]bool{}, asked: map[routeshape.Step][]routeshape.Step{}, requests: map[routeshape.Step][]int{}}
}

// gap records why a section may be incomplete.
func (b *shapeBuilder) gap(section string, g routeshape.Gap) {
	if b.gaps[section] == nil {
		b.gaps[section] = &routeshape.Section{}
	}
	b.noted[section]++
	b.gaps[section].AddGap(g)
}

// gapAt records a cause seen at one line of a function.
func (b *shapeBuilder) gapAt(section string, cause routeshape.Cause, ref fnRef, line int, names ...string) {
	b.gap(section, routeshape.Gap{Cause: cause, Names: names, Places: []routeshape.Step{{File: ref.file, Line: line, Function: ref.step.Function}}})
}

// note records a cause without a form of its own, in its own words.
func (b *shapeBuilder) note(section, text string) {
	b.gap(section, routeshape.Gap{Cause: routeshape.CauseOther, Text: sentence(text)})
}

// noteAt is note with the line it was seen at.
func (b *shapeBuilder) noteAt(section, text string, ref fnRef, line int) {
	b.gap(section, routeshape.Gap{Cause: routeshape.CauseOther, Text: sentence(text), Places: []routeshape.Step{{File: ref.file, Line: line, Function: ref.step.Function}}})
}

// sentence writes the first word with a capital letter, unless it is code.
func sentence(s string) string {
	first, _, _ := strings.Cut(s, " ")
	if strings.ContainsAny(first, ".()[]_:") || strings.ToLower(first) != first {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

func (b *shapeBuilder) prov(rule string, kind routeshape.Kind, file string, line int, chain []routeshape.Step) routeshape.Provenance {
	rule = b.row(rule)
	tagShape(rule)
	if line < 1 {
		line = 1
	}
	c := append([]routeshape.Step{}, chain...)
	return routeshape.Provenance{Kind: kind, Rule: rule, File: file, Line: line, Chain: c, Confidence: 1}
}

var exTemplateParam = regexp.MustCompile(`\{(\*?)([^}]*)\}`)

// path reads the path parameters from the composed templates (SH-E1,
// SH-E2, SH-E3).
func (b *shapeBuilder) path() {
	n := b.info.node
	b.pathNames = map[string]bool{}
	var entries []struct {
		Template string `json:"template"`
		Optional bool   `json:"optional"`
	}
	if data, err := json.Marshal(n.Attributes["paths"]); err == nil {
		_ = json.Unmarshal(data, &entries)
	}
	sec := &b.shape.Path
	if len(entries) == 0 {
		sec.Reason = "the route has no composed path"
		return
	}
	line := 1
	if n.Span != nil {
		line = n.Span.StartLine
	}
	count := map[string]int{}
	star := map[string]bool{}
	var order []string
	partial := false
	for _, e := range entries {
		b.templates = append(b.templates, e.Template)
		if e.Optional {
			partial = true
		}
		seen := map[string]bool{}
		for _, m := range exTemplateParam.FindAllStringSubmatch(e.Template, -1) {
			name := m[2]
			if name == "" {
				partial = true
				b.note(routeshape.SectionPath, "the part an unnamed wildcard matches (req.params[0]) isn't listed")
				continue
			}
			if !seen[name] {
				seen[name] = true
				if count[name] == 0 {
					order = append(order, name)
				}
				count[name]++
				star[name] = star[name] || m[1] == "*"
			}
		}
	}
	for _, name := range order {
		b.pathNames[name] = true
		if count[name] != len(entries) {
			partial = true
			b.note(routeshape.SectionPath, "the parameter "+name+" is in some of the route's paths only")
			continue
		}
		p := routeshape.Param{Name: name, Access: routeshape.Declared, Presence: routeshape.Required}
		rule := "SH-E1"
		if b.info.framework == "nextjs_pages" {
			rule = "SH-E3"
		}
		switch {
		case !star[name]:
			p.Schema = &routeshape.Schema{Type: routeshape.TypeString}
		case b.info.framework == "nextjs_pages" || b.info.framework == "nextjs" || b.l.r.expressMajor(n.File) == 5:
			items := routeshape.Schema{Type: routeshape.TypeString}
			p.Schema = &routeshape.Schema{Type: routeshape.TypeArray, Items: &items}
		}
		p.Provenance = b.prov(rule, routeshape.Fact, n.File, line, nil)
		sec.Items = append(sec.Items, p)
	}
	for _, e := range entries {
		if e.Optional {
			b.note(routeshape.SectionPath, "a part of the path is optional, so some parameters may be missing")
			break
		}
	}
	evidence := b.prov("SH-E2", routeshape.Fact, n.File, line, nil)
	switch {
	case partial && len(sec.Items) > 0:
		sec.State = routeshape.Partial
	case partial:
		sec.State = routeshape.NotRead
	case len(sec.Items) == 0:
		sec.State = routeshape.ProvablyNone
		sec.Evidence = &evidence
	default:
		ev := b.prov("SH-E1", routeshape.Fact, n.File, line, nil)
		if b.info.framework == "nextjs_pages" {
			ev = b.prov("SH-E3", routeshape.Fact, n.File, line, nil)
		}
		sec.State = routeshape.Complete
		sec.Evidence = &ev
	}
	if sec.State == routeshape.Partial || sec.State == routeshape.NotRead {
		b.setGaps(routeshape.SectionPath, &sec.Section)
	}
}

// middleware reads the middleware before the route in the order it runs:
// mounted (attribute mounted_middleware), the route's own arguments, then
// the mounted entries that may not run. info.unread says why the
// handler's response may not be as written (row SH-E25): a middleware
// that is not proven, or one that does more to the response than row
// SH-E39 allows.
func (b *shapeBuilder) middleware() {
	n := b.info.node
	if b.info.framework != "express" {
		return
	}
	for _, st := range append(b.calledApp(), b.patches()...) {
		b.applyEffect(st, "", &effect{changes: []change{{at: st, status: true}}})
	}
	unread := func(name, file string, span contract.Span, status bool) {
		b.openBefore()
		if name == "" || file == "" || span.StartLine < 1 {
			// The mounts of the route's router are not all known.
			b.info.above = true
			return
		}
		st := routeshape.Step{File: file, Line: span.StartLine, Function: name}
		b.applyEffect(st, "", &effect{changes: []change{{at: st, status: status}}})
	}
	// at finds the argument of the use call at span written as name.
	at := func(file string, span contract.Span, name string) (facts.RouteCall, facts.RouteExpr, bool) {
		if data := b.l.r.files[file].Routes; data != nil {
			for _, c := range data.Calls {
				if c.Span != span || c.Method != "use" {
					continue
				}
				for _, a := range c.Args {
					if whitespace(a.Text) == name {
						return c, a, true
					}
				}
			}
		}
		return facts.RouteCall{}, facts.RouteExpr{}, false
	}
	// What may run first is read before the rest for what it does to the
	// response, and after it for its names and sends: a name another
	// middleware reads for certain is that one's.
	mayRunFirst := func(only string) {
		if unknown, ok := n.Attributes["mounted_middleware_unknown"].([]map[string]any); ok {
			for _, m := range unknown {
				reason, _ := m["reason"].(string)
				file, _ := m["file"].(string)
				span, _ := m["span"].(contract.Span)
				name, _ := m["expression"].(string)
				if n.Attributes["scope"] != "test" && b.l.testFile(file) {
					// A test mounts the router on an app of its own, or hands
					// the app to a client: none of the served route's.
					continue
				}
				if strings.HasPrefix(reason, "passed to ") && b.receivesApp(file, span, only) {
					continue
				}
				// A middleware that may or may not run before the route is read
				// all the same (row SH-E42): its items are conditional, and it
				// changes the handler's response only when it would running.
				if mayRun(reason) {
					if c, a, found := at(file, span, name); found {
						if reason == "spread argument" || strings.HasPrefix(reason, "first argument ") && b.runsFor(file, c.Scope, c.Args[0]) {
							reason = ""
						}
						b.addBefore(beforeRoute{file: file, scope: c.Scope, expr: a, line: span.StartLine, condition: reason, only: only})
						continue
					}
				}
				b.only = only
				unread(name, file, span, false)
				b.only = ""
			}
		}
	}
	mayRunFirst("effect")
	if mounted, ok := n.Attributes["mounted_middleware"].([]map[string]any); ok {
		for _, m := range mounted {
			file, _ := m["file"].(string)
			span, _ := m["span"].(contract.Span)
			name, _ := m["name"].(string)
			c, a, found := at(file, span, name)
			if !found {
				unread(name, file, span, false)
				continue
			}
			b.addBefore(beforeRoute{file: file, scope: c.Scope, expr: a, line: span.StartLine})
		}
	}
	if callbacks, ok := n.Attributes["param_callbacks"].([]map[string]any); ok {
		// A callback of router.param runs before the route's own
		// middleware (row SH-E44).
		for _, m := range callbacks {
			b.tag("SH-E44")
			file, _ := m["file"].(string)
			span, _ := m["span"].(contract.Span)
			name, _ := m["name"].(string)
			reason, _ := m["reason"].(string)
			if c, a, found := b.l.paramCallback(file, span, name); found {
				b.addBefore(beforeRoute{file: file, scope: c.Scope, expr: a, line: span.StartLine, condition: reason, param: true})
			} else {
				unread(name, file, span, false)
			}
		}
	}
	if b.info.call != nil {
		for _, a := range b.info.own {
			b.addBefore(beforeRoute{file: n.File, scope: b.info.call.Scope, expr: a, line: b.info.call.Span.StartLine})
		}
	}
	mayRunFirst("items")
	b.only = ""
}

// mayRun reports a reason of mounted_middleware_unknown that names one
// `use` argument which runs before the route or not: registered
// conditionally, on some mount chains, in an order or below a path that is
// not proven.
func mayRun(reason string) bool {
	for _, p := range []string{"conditional registration", "declared on some mount chains only", "order relative to the route not proven", "path ", "route path ", "route parameter ", "dynamic path ", "spread argument", "first argument "} {
		if strings.HasPrefix(reason, p) {
			return true
		}
	}
	return false
}

// shapeCallee converts a name or a member of a name to the callee form
// the call target resolver reads.
func shapeCallee(e facts.RouteExpr) *facts.ShapeExpr {
	switch {
	case e.Kind == "identifier":
		return &facts.ShapeExpr{Kind: "identifier", Name: e.Name}
	case e.Kind == "member_expression" && e.Object != nil && e.Object.Kind == "identifier":
		return &facts.ShapeExpr{Kind: "member_expression", Name: e.Name, Object: &facts.ShapeExpr{Kind: "identifier", Name: e.Object.Name}}
	}
	return &facts.ShapeExpr{Kind: "other"}
}

// sendingMethod are the response methods that send the response.
var sendingMethod = map[string]bool{"json": true, "send": true, "end": true, "jsonp": true, "render": true, "sendStatus": true, "redirect": true}

// errorExit reports an if branch that leaves the function only by a send
// of a literal 4xx or 5xx status, next(err) or a throw: every use there
// of a parameter other than param is one of those (or a read). A branch
// that may answer 1xx..3xx lets a request succeed without what follows.
func errorExit(fn *facts.ShapeFunction, stmt, arm, param int) bool {
	for _, e := range fn.Events {
		if e.Stmt != stmt || e.Arm != arm || e.Param < 0 || e.Param == param {
			continue
		}
		switch {
		case e.Kind == "read" || e.Kind == "keys":
		case e.Kind == "call" && errorSend(e):
		default:
			return false
		}
	}
	return true
}

// errorSend reports next(err) or a response chain that sends a literal
// 4xx or 5xx status.
func errorSend(e facts.ShapeEvent) bool {
	if len(e.Path) != 0 {
		return false
	}
	if len(e.Methods) == 1 && e.Methods[0].Name == "" {
		return len(e.Methods[0].Args) > 0
	}
	status := ""
	literal := func(m facts.ShapeMethod) string {
		if len(m.Args) >= 1 && m.Args[0].Kind == "number" {
			return m.Args[0].Name
		}
		return ""
	}
	for _, m := range e.Methods {
		switch {
		case m.Name == "status":
			status = literal(m)
		case m.Name == "sendStatus":
			status = literal(m)
			return errorStatus(status)
		case chainable[m.Name]:
		case sendingMethod[m.Name] && m.Name != "redirect":
			return errorStatus(status)
		default:
			return false
		}
	}
	return false
}

func errorStatus(s string) bool {
	n, err := strconv.Atoi(s)
	return err == nil && n >= 400 && n <= 599
}

// classify records a middleware expression of a known library and
// returns its module, "" when it is none (a body parser, cookie-parser, the OpenAPI
// validator, celebrate or an express-validator export: none of them sets
// a status on a request it passes on).
func (b *shapeBuilder) classify(file string, scope int, e facts.RouteExpr, line int, record bool) string {
	f, s, d := b.l.r.deref(file, scope, e, 0)
	call := d
	for call.Kind == "call_expression" && call.Object != nil && call.Object.Kind == "member_expression" && call.Object.Object != nil && call.Object.Object.Kind == "call_expression" {
		call = *call.Object.Object
	}
	if call.Kind != "call_expression" || call.Object == nil {
		return ""
	}
	v := b.l.resolve(f, s, *call.Object)
	if v.kind != "import" {
		return ""
	}
	name := strings.TrimPrefix(v.name, "default.")
	use := middlewareUse{file: f, line: line, name: whitespace(e.Text)}
	if !record {
		// Known without recording: a middleware that may not run proves
		// no parser and declares no schema.
		sr := b.sr
		b = b.l.builder(&routeInfo{libs: map[string]middlewareUse{}}, routeshape.New(b.l.depth))
		b.sr = sr
	}
	switch v.file {
	case "morgan", "compression", "cors", "helmet":
		// Logging, compression and headers: none sets a status on a
		// request it passes on (cors ends only OPTIONS preflights).
		return v.file
	case "express":
		if name == "json" || name == "urlencoded" || name == "text" || name == "raw" {
			b.info.libs["parser"] = use
			if name == "json" {
				b.info.libs["json"] = use
			}
			return v.file
		}
	case "body-parser":
		if name == "json" || name == "urlencoded" || name == "text" || name == "raw" || name == "default" {
			b.info.libs["parser"] = use
			if name == "json" {
				b.info.libs["json"] = use
			}
			return v.file
		}
	case "cookie-parser":
		b.info.libs["cookie-parser"] = use
		return v.file
	case "express-openapi-validator":
		b.info.libs["openapi"] = use
		return v.file
	case "celebrate":
		if name == "celebrate" && len(call.Args) >= 1 {
			b.celebrate(f, s, call.Args[0], len(call.Args) > 1, line)
			return v.file
		}
	case "express-validator":
		b.expressValidator(name, call, f, line)
		return v.file
	}
	return ""
}

// celebrate reads a celebrate() schema map (SH-E15). options marks a
// second argument (Joi options, not read): presence and extra keys become
// unknown as for a Joi validate with options (SH-E14).
func (b *shapeBuilder) celebrate(file string, scope int, e facts.RouteExpr, options bool, line int) {
	f, s, d := b.l.r.deref(file, scope, e, 0)
	if d.Kind != "object" {
		return
	}
	for key, value := range d.Properties() {
		section := ""
		switch key {
		case "body", "[Segments.BODY]":
			section = routeshape.SectionBody
		case "query", "[Segments.QUERY]":
			section = routeshape.SectionQuery
		default:
			continue
		}
		prefs := joiPrefs{relaxed: options}
		fd, lib, ok := b.sr.readValidator(f, s, value, prefs, 0)
		if !ok {
			// A plain object of Joi schemas: celebrate compiles it.
			obj := b.sr.objectFields(f, s, value, libJoi, prefs, 0)
			if obj.Type != routeshape.TypeObject {
				continue
			}
			fd, lib, ok = field{schema: obj, presence: routeshape.Optional}, libJoi, true
		}
		if lib != libJoi {
			continue
		}
		if options {
			relax(&fd.schema)
		}
		if fd.schema.Type == routeshape.TypeObject {
			// celebrate's Joi options are not read: unknown keys may pass.
			fd.schema.Additional = routeshape.AdditionalUnknown
		}
		if section == routeshape.SectionBody && b.joiRoot(&fd, file, line) {
			b.tag("SH-E19")
			s := fd.schema
			exUnrequire(&s)
			b.validatedAs(section, s, b.prov("SH-E15", routeshape.Intended, file, line, nil), routeshape.Intended)
			continue
		}
		b.validated(section, fd.schema, b.prov("SH-E15", routeshape.Fact, file, line, nil))
	}
}

// expressValidator reads an express-validator chain on the route
// (SH-E16): the field it names is read, never typed or required.
func (b *shapeBuilder) expressValidator(name string, call facts.RouteExpr, file string, line int) {
	section := map[string]string{"body": routeshape.SectionBody, "query": routeshape.SectionQuery, "header": routeshape.SectionHeader}[name]
	if section == "" {
		return
	}
	prov := b.prov("SH-E16", routeshape.ReadInHandler, file, line, nil)
	if len(call.Args) == 0 || call.Args[0].Kind != "literal" {
		b.note(section, "an express-validator check names its field at run time")
		return
	}
	field := call.Args[0].Name
	if i := strings.IndexAny(field, ".["); i >= 0 {
		field = field[:i]
	}
	if field == "" || strings.Contains(field, "*") {
		b.note(section, "an express-validator check names its fields with a wildcard")
		return
	}
	if section == routeshape.SectionBody {
		b.bodyField(field, prov)
	} else {
		b.param(section, field, prov)
	}
}

// Request sections and the request object key each one reads.
var requestKeys = map[string][]string{
	routeshape.SectionQuery:  {"query"},
	routeshape.SectionHeader: {"headers"},
	routeshape.SectionCookie: {"cookies", "signedCookies"},
	routeshape.SectionBody:   {"body"},
}

// request follows the request parameter for each request section.
func (b *shapeBuilder) request() {
	h := b.info.handler
	if h.fn != nil && len(h.fn.Params) == 0 {
		if line := usesArguments(h.fn); line > 0 {
			for _, s := range shapeRequestSections {
				b.gapAt(s, routeshape.CauseRequestUse, *h, line)
			}
		}
	}
	if h.fn == nil || len(h.fn.Params) == 0 {
		return // no use of a parameter: nothing is read (row SH-E37)
	}
	if p := h.fn.Params[0]; p.Name == "" && p.Keys == nil {
		for _, s := range shapeRequestSections {
			b.gapAt(s, routeshape.CauseRequestUse, *h, h.fn.Line)
		}
		return
	}
	for i, p := range h.fn.Params {
		at := routeshape.Step{}
		if i > 0 && p.Rest {
			at = routeshape.Step{File: h.file, Line: h.fn.Line, Function: h.step.Function}
		} else if i == 1 {
			// The request read through the response (`res.req`).
			at = b.through(*h, i, "req", 0)
		}
		if at.Line > 0 {
			for _, s := range shapeRequestSections {
				b.gap(s, routeshape.Gap{Cause: routeshape.CauseRequestUse, Places: []routeshape.Step{at}})
			}
		}
	}
	if at := b.formats(*h, 1); at.Line > 0 {
		b.gap(routeshape.SectionHeader, routeshape.Gap{Cause: routeshape.CauseOther, Text: "res.format() chooses the response by the Accept header", Places: []routeshape.Step{at}})
	}
	for _, section := range []string{routeshape.SectionQuery, routeshape.SectionHeader, routeshape.SectionCookie, routeshape.SectionBody} {
		v := &requestVisitor{b: b, section: section}
		res, err := routeshape.Follow(context.Background(), routeshape.Frame{Function: h.step, Value: valueKey(0, "req"), Chain: h.via}, b.l.depth, v)
		if err != nil {
			continue
		}
		b.addChains(section, res)
	}
	if !b.mw {
		b.handlerTypes()
	}
}

// formats is where a function calls res.format, line 0 when it does not.
func (b *shapeBuilder) formats(ref fnRef, res int) routeshape.Step {
	for _, ev := range ref.fn.Events {
		if ev.Param == res && ev.Kind == "call" && len(ev.Path) == 0 && len(ev.Methods) > 0 && ev.Methods[0].Name == "format" {
			return routeshape.Step{File: ref.file, Line: ev.Line, Function: ref.step.Function}
		}
	}
	return routeshape.Step{}
}

func (b *shapeBuilder) addChains(section string, res routeshape.Result) {
	for _, c := range res.Chains {
		if c.Stop != routeshape.StopEnded && c.Stop != routeshape.StopJoined && c.Stop != routeshape.StopCycle {
			g := routeshape.Gap{Cause: routeshape.CauseCall}
			if c.Stop == routeshape.StopDepthCap {
				g.Cause = routeshape.CauseDepth
			}
			if c.At != nil {
				g.Places = []routeshape.Step{*c.At}
			}
			b.gap(section, g)
		}
	}
	b.shape.Follow.Chains = append(b.shape.Follow.Chains, routeshape.Records(section, res)...)
}

func valueKey(param int, role string) string { return strconv.Itoa(param) + "|" + role }

func exParseValue(v string) (int, string) {
	i, role, _ := strings.Cut(v, "|")
	n, _ := strconv.Atoi(i)
	role, _, _ = strings.Cut(role, "|")
	return n, role
}

// unenforced reports a followed value reached through a call that does
// not stop the request when it throws (inside a try block, not a
// top-level statement, an async callee not awaited, or after a possible
// send): an error thrown below it may not end the request.
func unenforced(v string) bool { return strings.HasSuffix(v, "|u") }

// mayHaveSent reports an event of fn in [from, to) that uses a parameter
// other than param in a form that may send the response or pass the
// request on (a method call, a pass or an assignment). An event inside a
// branch of a top-level if that always returns or throws does not count
// when that branch leaves only by an error (errorExit): code after the if
// runs only when the branch did not, and the branch lets no request
// succeed.
func mayHaveSent(fn *facts.ShapeFunction, from, to, param int) bool {
	for j := from; j < to && j < len(fn.Events); j++ {
		e := fn.Events[j]
		if e.Param >= 0 && e.Param != param && (e.Kind == "call" || e.Kind == "pass" || e.Kind == "assign") {
			if e.ArmExits && e.Stmt > 0 && errorExit(fn, e.Stmt, e.Arm, param) {
				continue
			}
			return true
		}
	}
	return false
}

// frames maps follower steps back to functions.
func (b *shapeBuilder) lookup(step routeshape.Step) (fnRef, bool) {
	h := b.info.handler
	if step == h.step {
		return *h, true
	}
	if b.refs == nil {
		return fnRef{}, false
	}
	r, ok := b.refs[step]
	return r, ok && r.file != ""
}

// exRolePath is the request path a role stands for.
func exRolePath(role string) []string {
	if role == "req" || role == "res" || role == "next" {
		return nil
	}
	return []string{role}
}

type requestVisitor struct {
	b       *shapeBuilder
	section string
	// raw marks names read from req.headers itself (not req.get).
	raw bool
}

// Visit reads the request uses of one function for one section.
func (v *requestVisitor) Visit(_ context.Context, frame routeshape.Frame) ([]routeshape.Call, error) {
	b := v.b
	ref, ok := b.lookup(frame.Function)
	if !ok {
		return nil, fmt.Errorf("function %s not indexed", frame.Function.Function)
	}
	if ref.fn == nil {
		return nil, nil
	}
	param, role := exParseValue(frame.Value)
	if role == "req" {
		b.requestAt(ref.step, param)
	}
	keys := requestKeys[v.section]
	pages := b.info.framework == "nextjs_pages"
	var calls []routeshape.Call
	if line := usesArguments(ref.fn); line > 0 {
		b.gapAt(v.section, routeshape.CauseRequestUse, ref, line)
	}
	for idx, e := range ref.fn.Events {
		if e.Param != param {
			continue
		}
		full := append(append([]string{}, exRolePath(role)...), e.Path...)
		prov := func(rule string) routeshape.Provenance {
			return b.prov(rule, routeshape.ReadInHandler, ref.file, e.Line, frame.Chain)
		}
		key := ""
		if len(full) > 0 && exContains(keys, full[0]) {
			key = full[0]
		}
		if (e.Kind != "pass" || !e.Unused) && !e.Bound && (len(full) > 0 && requestLine[full[0]] || len(full) == 0 && e.Kind == "keys" && anyOf(e.Keys, requestLine)) {
			b.tests = true
			b.tested[ref.step] = true
		}
		// Node lowercases the keys of req.headers (SH-E7).
		v.raw = key == "headers"
		switch e.Kind {
		case "read":
			switch {
			case len(full) == 0 && e.Whole:
				b.gapAt(v.section, routeshape.CauseRequestUse, ref, e.Line)
			case len(full) == 0 && !e.Bound:
				b.gapAt(v.section, routeshape.CauseRequestUse, ref, e.Line)
			case len(full) == 0:
				// `const r = req`: its uses are followed as the request's.
			case key == "" && e.Bound && full[0] == "headers":
			case key == "":
				v.derived(full, ref, e.Line)
			case len(full) == 1 && e.Bound:
			case len(full) == 1:
				b.whole(v.section, ref, e.Line)
			default:
				v.read(full[1], prov)
			}
		case "keys":
			switch {
			case len(full) == 0:
				if e.Open {
					b.gapAt(v.section, routeshape.CauseRequestUse, ref, e.Line)
				}
				for _, k := range e.Keys {
					if k != "headers" {
						v.derived([]string{k}, ref, e.Line)
					}
				}
			case key == "" && full[0] == "headers" && len(full) == 1 && !e.Open:
				for _, k := range e.Keys {
					v.derived([]string{"headers", k}, ref, e.Line)
				}
			case key == "":
				v.derived(full, ref, e.Line)
			case len(full) == 1:
				for _, k := range e.Keys {
					v.read(k, prov)
				}
				if e.Open {
					b.whole(v.section, ref, e.Line)
				}
			default:
				v.read(full[1], prov)
			}
		case "call":
			name := ""
			if len(e.Methods) > 0 {
				name = e.Methods[0].Name
			}
			switch {
			case len(full) == 0 && v.section == routeshape.SectionHeader && !pages && (name == "get" || name == "header"):
				if args := e.Methods[0].Args; len(args) == 1 && args[0].Kind == "literal" && !strings.EqualFold(args[0].Name, "cookie") {
					v.raw = false
					v.read(args[0].Name, func(string) routeshape.Provenance {
						return b.prov("SH-E7", routeshape.ReadInHandler, ref.file, e.Line, frame.Chain)
					})
				} else if len(args) == 1 && args[0].Kind == "literal" {
					// The Cookie header: a name of the cookie section.
				} else {
					b.whole(v.section, ref, e.Line)
				}
			case len(full) == 0 && v.section == routeshape.SectionCookie && !pages && (name == "get" || name == "header"):
				if args := e.Methods[0].Args; len(args) != 1 || args[0].Kind != "literal" {
					b.whole(v.section, ref, e.Line)
				} else if strings.EqualFold(args[0].Name, "cookie") {
					v.derived([]string{"headers", "cookie"}, ref, e.Line)
				}
			case len(full) == 0:
				v.method(name, ref, e.Line)
			case key == "":
				v.derived(full, ref, e.Line)
			case len(full) == 1 && v.section == routeshape.SectionHeader && name == "get":
				if args := e.Methods[0].Args; len(args) == 1 && args[0].Kind == "literal" {
					v.raw = false
					v.read(args[0].Name, prov)
				} else {
					b.whole(v.section, ref, e.Line)
				}
			case len(full) == 1:
				b.whole(v.section, ref, e.Line)
			default:
				v.read(full[1], prov)
			}
		case "pass":
			switch {
			case len(full) == 0 && e.Transformed:
				calls = append(calls, routeshape.Call{Site: site(ref, e), Stop: routeshape.StopTransformed, Detail: "the request is spread into another value"})
			case len(full) == 0:
				if lib := b.bodyLibrary(ref, e); lib != nil {
					// A library middleware the function calls itself.
					if lib.why != "" || exContains(lib.row.Reads, v.section) {
						b.gapAt(v.section, routeshape.CauseMiddlewareReads, ref, e.Line, lib.row.Module)
					}
					continue
				}
				call := b.callFor(ref, idx, frame, "req", v.section)
				if call.Stop == "" && !e.Unused && ref.wraps == nil {
					b.asked[ref.step] = appendStep(b.asked[ref.step], call.Target)
				}
				calls = append(calls, call)
			case key == "":
				v.derived(full, ref, e.Line)
			case len(full) == 1 && e.Transformed:
				b.tag("SH-E11")
				calls = append(calls, routeshape.Call{Site: site(ref, e), Stop: routeshape.StopTransformed, Detail: "req." + key + " is spread into another value"})
			case len(full) == 1:
				if b.validator(v.section, ref, idx, frame) {
					continue
				}
				calls = append(calls, b.callFor(ref, idx, frame, key, v.section))
			default:
				v.read(full[1], prov)
				if v.section == routeshape.SectionBody && b.provenTarget(ref, e) {
					b.tag("SH-E11")
					calls = append(calls, routeshape.Call{Site: site(ref, e), Stop: routeshape.StopTransformed, Detail: "a member of the body (" + strings.Join(full, ".") + ") is passed on"})
				}
			}
		case "cast":
			if key != "" && len(full) == 1 && e.Type != nil {
				b.intended(v.section, *e.Type, ref.file, b.prov("SH-E18", routeshape.Intended, ref.file, e.Line, frame.Chain))
			}
		case "assign":
			switch {
			case len(full) == 0 || key != "" && len(full) == 1:
				// The request object is replaced: later reads are not
				// what the client sent (names read are dropped).
				b.tag("SH-E6")
				b.replaced[v.section] = true
				if _, seen := b.replacedAt[v.section]; !seen {
					b.replacedAt[v.section] = routeshape.Step{File: ref.file, Line: e.Line}
				}
				b.gapAt(v.section, routeshape.CauseWritten, ref, e.Line)
			case key != "":
				if b.assigned[v.section] == nil {
					b.assigned[v.section] = map[string]bool{}
				}
				b.assigned[v.section][full[1]] = true
				if b.assignedAt[v.section] == nil {
					b.assignedAt[v.section] = map[string]routeshape.Step{}
				}
				if _, seen := b.assignedAt[v.section][full[1]]; !seen {
					b.assignedAt[v.section][full[1]] = routeshape.Step{File: ref.file, Line: e.Line}
				}
			}
		}
	}
	return calls, nil
}

// requestLine are the request members a middleware tests to decide which
// requests it is for.
var requestLine = map[string]bool{"method": true, "path": true, "url": true, "originalUrl": true, "baseUrl": true, "route": true}

func anyOf(list []string, set map[string]bool) bool {
	for _, s := range list {
		if set[s] {
			return true
		}
	}
	return false
}

// usesArguments is the line of the first use of the arguments object, 0
// for none.
func usesArguments(fn *facts.ShapeFunction) int {
	for _, e := range fn.Events {
		if e.Param == facts.ShapeArguments {
			return e.Line
		}
	}
	return 0
}

// quietResponseMethods neither send nor set a status or a Content-Type.
var quietResponseMethods = map[string]bool{"on": true, "once": true, "get": true, "getHeader": true, "hasHeader": true, "getHeaders": true, "getHeaderNames": true, "flushHeaders": true}

// derivedMembers are the request members, other than the section's own
// object, whose value Express or Node derives from the request, with the
// sections they may show (Express 4.21 and 5.1 lib/request.js, Node
// http.IncomingMessage). Any other member is set by the application or by
// middleware, or says nothing about these sections.
var derivedMembers = map[string][]string{
	"url": {routeshape.SectionQuery}, "originalUrl": {routeshape.SectionQuery}, "_parsedUrl": {routeshape.SectionQuery},
	"rawHeaders": {routeshape.SectionHeader, routeshape.SectionCookie}, "headersDistinct": {routeshape.SectionHeader, routeshape.SectionCookie},
	"trailers": {routeshape.SectionHeader}, "rawTrailers": {routeshape.SectionHeader}, "trailersDistinct": {routeshape.SectionHeader},
	"ip": {routeshape.SectionHeader}, "ips": {routeshape.SectionHeader}, "host": {routeshape.SectionHeader}, "hostname": {routeshape.SectionHeader},
	"protocol": {routeshape.SectionHeader}, "secure": {routeshape.SectionHeader}, "subdomains": {routeshape.SectionHeader}, "xhr": {routeshape.SectionHeader},
	"fresh": {routeshape.SectionHeader}, "stale": {routeshape.SectionHeader},
	"file": {routeshape.SectionBody}, "files": {routeshape.SectionBody}, "rawBody": {routeshape.SectionBody},
}

// requestMethods are the request methods with the sections they may read;
// a method of no entry may read any (row SH-E37).
var requestMethods = map[string][]string{
	"get": {routeshape.SectionHeader}, "header": {routeshape.SectionHeader}, "is": {routeshape.SectionHeader}, "range": {routeshape.SectionHeader},
	"accepts": {routeshape.SectionHeader}, "acceptsEncodings": {routeshape.SectionHeader}, "acceptsEncoding": {routeshape.SectionHeader},
	"acceptsCharsets": {routeshape.SectionHeader}, "acceptsCharset": {routeshape.SectionHeader}, "acceptsLanguages": {routeshape.SectionHeader}, "acceptsLanguage": {routeshape.SectionHeader},
	"param": {routeshape.SectionQuery, routeshape.SectionBody},
	"on":    {routeshape.SectionBody}, "once": {routeshape.SectionBody}, "addListener": {routeshape.SectionBody}, "pipe": {routeshape.SectionBody},
	"unpipe": {routeshape.SectionBody}, "read": {routeshape.SectionBody}, "resume": {routeshape.SectionBody}, "pause": {routeshape.SectionBody}, "setEncoding": {routeshape.SectionBody},
	"setTimeout": nil, "destroy": nil, "isAuthenticated": nil, "isUnauthenticated": nil,
}

// derived notes a read of a member that shows part of the section without
// naming a key of it.
func (v *requestVisitor) derived(full []string, ref fnRef, line int) {
	if v.b.next() || len(full) == 0 {
		return
	}
	if full[0] == "res" && exContains(full, "req") || len(full) > 1 && (full[1] == "parser" || full[1] == "_httpMessage") {
		// Back to the request through the response or Node's socket.
		v.b.gapAt(v.section, routeshape.CauseRequestUse, ref, line)
		return
	}
	sections := derivedMembers[full[0]]
	if full[0] == "headers" && len(full) > 1 && strings.EqualFold(full[1], "cookie") {
		sections = []string{routeshape.SectionCookie}
	}
	if full[0] == "headers" && len(full) == 1 {
		// The Cookie header is one of them.
		sections = []string{routeshape.SectionCookie}
	}
	if exContains(sections, v.section) {
		v.b.noteAt(v.section, fmt.Sprintf("the code uses req.%s, which may show %s", full[0], routeshape.Several(v.section)), ref, line)
	}
}

// method notes a call of a request method other than a header read.
func (v *requestVisitor) method(name string, ref fnRef, line int) {
	sections, known := requestMethods[name]
	if !known || exContains(sections, v.section) {
		v.b.noteAt(v.section, fmt.Sprintf("the code calls req.%s(), which may read %s", name, routeshape.Several(v.section)), ref, line)
	}
}

func exContains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func site(ref fnRef, e facts.ShapeEvent) routeshape.Step {
	name := "call"
	if e.Callee != nil {
		name = exprText(*e.Callee)
	}
	return routeshape.Step{File: ref.file, Line: e.Line, Function: name}
}

// exprText renders a compact expression as written (callees).
func exprText(e facts.ShapeExpr) string {
	switch e.Kind {
	case "identifier", "this":
		return e.Name
	case "member_expression":
		if e.Object != nil {
			return exprText(*e.Object) + "." + e.Name
		}
	case "call_expression":
		if e.Object != nil {
			return exprText(*e.Object) + "(...)"
		}
	case "new":
		return "new"
	}
	return e.Kind
}

// read records one name read of the visitor's section.
func (v *requestVisitor) read(name string, prov func(string) routeshape.Provenance) {
	b := v.b
	switch v.section {
	case routeshape.SectionQuery:
		if b.info.framework == "nextjs_pages" && b.pathNames[name] {
			b.tag("SH-E5")
			return
		}
		b.param(v.section, name, prov("SH-E4"))
	case routeshape.SectionHeader:
		p := prov("SH-E7")
		if v.raw && name != strings.ToLower(name) {
			// Node lowercases header names in req.headers: this read
			// never matches a header. Noted once, at the first read.
			if b.rawNoted[name] {
				return
			}
			if b.rawNoted == nil {
				b.rawNoted = map[string]bool{}
			}
			b.rawNoted[name] = true
			b.gap(v.section, routeshape.Gap{Cause: routeshape.CauseOther, Text: fmt.Sprintf("req.headers[%q] never matches, because Node writes header names in lower case", name),
				Places: []routeshape.Step{{File: p.File, Line: p.Line, Function: "req.headers"}}})
			return
		}
		b.param(v.section, name, p)
	case routeshape.SectionCookie:
		if b.info.framework == "express" && b.info.libs["cookie-parser"].name == "" {
			b.tag("SH-E9")
			b.cookieUnproven = true
			return
		}
		b.param(v.section, name, prov("SH-E8"))
	case routeshape.SectionBody:
		b.bodyField(name, prov("SH-E10"))
	}
}

// whole notes a request object read as a whole (SH-E6).
func (b *shapeBuilder) whole(section string, ref fnRef, line int) {
	b.tag("SH-E6")
	b.gapAt(section, routeshape.CauseWholeValue, ref, line)
}

// param adds a parameter read in code (or declared by a validator chain).
func (b *shapeBuilder) param(section, name string, prov routeshape.Provenance) {
	sec := b.paramSection(section)
	for _, p := range sec.Items {
		same := p.Name == name
		if section == routeshape.SectionHeader {
			same = strings.EqualFold(p.Name, name)
		}
		if same && p.Provenance.Kind == prov.Kind {
			return
		}
	}
	access := routeshape.ReadByHandler
	if prov.Kind == routeshape.ReadInMiddleware {
		access = routeshape.ReadByDependency
	}
	sec.Items = append(sec.Items, routeshape.Param{Name: name, Access: access, Presence: routeshape.PresenceUnknown, Provenance: prov})
}

func (b *shapeBuilder) paramSection(section string) *routeshape.ParamSection {
	switch section {
	case routeshape.SectionQuery:
		return &b.shape.Query
	case routeshape.SectionHeader:
		return &b.shape.Header
	case routeshape.SectionCookie:
		return &b.shape.Cookie
	}
	return &b.shape.Path
}

// bodyField adds a body field read in code to the read_in_handler body.
func (b *shapeBuilder) bodyField(name string, prov routeshape.Provenance) {
	if _, seen := b.bodyAt[name]; !seen {
		b.bodyAt[name] = prov
	}
	items := b.shape.Body.Items
	for i := range items {
		if items[i].Provenance.Kind != routeshape.ReadInHandler || items[i].ContentType != nil {
			continue
		}
		for _, f := range items[i].Schema.Fields {
			if f.Name == name {
				return
			}
		}
		items[i].Schema.Fields = append(items[i].Schema.Fields, routeshape.Field{Name: name, Presence: routeshape.PresenceUnknown, Schema: exUnknownSchema("type not read")})
		return
	}
	b.shape.Body.Items = append(b.shape.Body.Items, routeshape.Content{Schema: &routeshape.Schema{Type: routeshape.TypeObject, Additional: routeshape.AdditionalUnknown, Fields: []routeshape.Field{{Name: name, Presence: routeshape.PresenceUnknown, Schema: exUnknownSchema("type not read")}}}, Provenance: prov})
}

// validator reads a zod or Joi validation of a request object (SH-E12,
// SH-E13, SH-E14). It returns false when the callee is not one.
func (b *shapeBuilder) validator(section string, ref fnRef, idx int, frame routeshape.Frame) bool {
	e := ref.fn.Events[idx]
	if e.Callee == nil || e.Callee.Kind != "member_expression" || e.Callee.Object == nil || e.Arg != 0 {
		return false
	}
	method := e.Callee.Name
	switch method {
	case "parse", "parseAsync", "safeParse", "safeParseAsync", "validate", "validateAsync":
	default:
		return false
	}
	prefs := joiPrefs{relaxed: e.Argc > 1}
	fd, lib, ok := b.sr.readValidator(ref.file, ref.scope, e.Callee.Object.RouteExpr(), prefs, 0)
	if !ok {
		return false
	}
	if b.mw {
		// A schema in a middleware names what it reads (row SH-E40).
		if fd.schema.Type != routeshape.TypeObject {
			b.whole(section, ref, e.Line)
			return true
		}
		for _, f := range fd.schema.Fields {
			prov := b.prov("SH-E40", routeshape.ReadInHandler, ref.file, e.Line, frame.Chain)
			if section == routeshape.SectionBody {
				b.bodyField(f.Name, prov)
			} else {
				b.param(section, f.Name, prov)
			}
		}
		return true
	}
	if b.next() && lib != libZod {
		// Next.js rows read zod only (row D of the SH-N table).
		b.tag("D")
		b.noteAt(section, fmt.Sprintf("Graphvein doesn't read a %s schema for Next.js", lib), ref, e.Line)
		return true
	}
	rule, throws := "", false
	switch {
	case lib == libZod && (method == "parse" || method == "parseAsync"):
		rule, throws = "SH-E12", true
	case lib == libZod && (method == "safeParse" || method == "safeParseAsync") && e.Test != "":
		rule = "SH-E13"
	case lib == libJoi && method == "validateAsync":
		rule, throws = "SH-E14", true
	case lib == libJoi && method == "validate" && e.Test == "error":
		rule = "SH-E14"
	default:
		// A validation whose outcome is not tested enforces nothing.
		b.tag("SH-E19")
		b.noteAt(section, fmt.Sprintf("the code doesn't test the result of a %s %s, so its schema isn't enforced", lib, method), ref, e.Line)
		return true
	}
	if lib == libJoi && e.Argc > 1 {
		relax(&fd.schema)
	}
	if section != routeshape.SectionBody && section != routeshape.SectionQuery {
		return true
	}
	// Enforcement holds only when a failure stops the request before
	// anything is sent: the call is a top-level statement of its function
	// (awaited when it returns a promise), nothing that may send the
	// response runs before it, and every call of the chain that reached it
	// is the same (a thrown error); or the result is tested at the top
	// level of the handler itself, before anything may send (a tested
	// result).
	async := method == "parseAsync" || method == "safeParseAsync" || method == "validateAsync"
	enforced := e.Top && !e.InTry && (!async || e.Awaited) && !b.mayHaveSent(ref, 0, idx, e.Param)
	if throws {
		enforced = enforced && !unenforced(frame.Value)
	} else {
		enforced = enforced && len(frame.Chain) == 0 && e.TestAt > idx && !b.mayHaveSent(ref, idx+1, e.TestAt, e.Param)
	}
	if section == routeshape.SectionBody && lib == libJoi && b.joiRoot(&fd, ref.file, e.Line) {
		enforced = false
	}
	if !enforced {
		b.tag("SH-E19")
		b.noteAt(section, fmt.Sprintf("a failed %s %s may not stop the request, so its schema is shown as intended", lib, method), ref, e.Line)
		s := fd.schema
		exUnrequire(&s)
		b.validatedAs(section, s, b.prov(rule, routeshape.Intended, ref.file, e.Line, frame.Chain), routeshape.Intended)
		return true
	}
	b.validated(section, fd.schema, b.prov(rule, routeshape.Fact, ref.file, e.Line, frame.Chain))
	return true
}

// joiRoot handles a Joi body schema whose root is not required(): Joi
// accepts undefined, and req.body is undefined without a body parser,
// under Express 5 when no parser matched, and on a Pages Router API
// route without a body; only Express 4 with a proven JSON parser sets
// req.body to {} first. Elsewhere the top-level presence is unknown, and
// on an Express route with no proven body parser at all the schema never
// sees a body (it reports true: the schema is not enforced).
func (b *shapeBuilder) joiRoot(fd *field, file string, line int) bool {
	at := fnRef{file: file, step: routeshape.Step{Function: "Joi schema"}}
	if fd.presence == routeshape.Required || fd.schema.Type != routeshape.TypeObject {
		return false
	}
	express := b.info.framework == "express"
	if express && b.l.r.expressMajor(b.info.node.File) == 4 && b.info.libs["json"].name != "" {
		return false
	}
	for i := range fd.schema.Fields {
		fd.schema.Fields[i].Presence = routeshape.PresenceUnknown
	}
	if express && b.info.libs["parser"].name == "" {
		b.noteAt(routeshape.SectionBody, "the Joi schema isn't required(), so it accepts a request without a body", at, line)
		return true
	}
	b.noteAt(routeshape.SectionBody, "the Joi schema isn't required(), so it accepts a request without a body", at, line)
	return false
}

// exUnrequire makes required presence unknown (intended schemas are never
// required, SM-14).
func exUnrequire(s *routeshape.Schema) {
	for i := range s.Fields {
		if s.Fields[i].Presence == routeshape.Required {
			s.Fields[i].Presence = routeshape.PresenceUnknown
		}
		exUnrequire(&s.Fields[i].Schema)
	}
	if s.Items != nil {
		exUnrequire(s.Items)
	}
}

// relax makes presence and extra keys unknown: Joi options were passed.
func relax(s *routeshape.Schema) {
	if s.Type == routeshape.TypeObject {
		s.Additional = routeshape.AdditionalUnknown
		for i := range s.Fields {
			s.Fields[i].Presence = routeshape.PresenceUnknown
			relax(&s.Fields[i].Schema)
		}
	}
	if s.Items != nil {
		relax(s.Items)
	}
}

// validated stores a schema a validator enforces: a body variant, or one
// query parameter per field.
func (b *shapeBuilder) validated(section string, schema routeshape.Schema, prov routeshape.Provenance) {
	b.validatedAs(section, schema, prov, routeshape.Fact)
}

func (b *shapeBuilder) validatedAs(section string, schema routeshape.Schema, prov routeshape.Provenance, kind routeshape.Kind) {
	if b.info.framework == frameworkAction && section == routeshape.SectionBody {
		// A server action's arguments are sent as a list; the schema
		// describes argument 1 only (SH-N12, SH-N27).
		b.note(section, actionArgumentNote)
	}
	switch section {
	case routeshape.SectionBody:
		for _, it := range b.shape.Body.Items {
			if it.Provenance.Kind == kind {
				b.note(section, "the request is checked against several schemas; only the first is shown")
				return
			}
		}
		s := schema
		b.shape.Body.Items = append(b.shape.Body.Items, routeshape.Content{Schema: &s, Provenance: prov})
	case routeshape.SectionQuery:
		if schema.Type != routeshape.TypeObject {
			b.note(section, "the query is checked against a schema that isn't an object")
			return
		}
		for _, f := range schema.Fields {
			s := f.Schema
			exists := false
			for _, p := range b.shape.Query.Items {
				exists = exists || p.Name == f.Name && p.Provenance.Kind == kind
			}
			if !exists {
				b.shape.Query.Items = append(b.shape.Query.Items, routeshape.Param{Name: f.Name, Access: routeshape.Declared, Presence: f.Presence, Schema: &s, Provenance: prov})
			}
		}
	}
}

// intended stores a TypeScript type of a request object (SH-E17, SH-E18):
// a body variant or query parameters of kind intended.
func (b *shapeBuilder) intended(section string, t facts.ShapeType, file string, prov routeshape.Provenance) {
	if b.mw || opaque(t) {
		return
	}
	s := b.sr.tsSchema(file, t, routeshape.Intended, 0)
	switch section {
	case routeshape.SectionBody:
		for _, it := range b.shape.Body.Items {
			if it.Provenance.Kind == routeshape.Intended {
				return
			}
		}
		b.shape.Body.Items = append(b.shape.Body.Items, routeshape.Content{Schema: &s, Provenance: prov})
	case routeshape.SectionQuery:
		obj := s
		if obj.Type == routeshape.TypeRef {
			for _, m := range b.sr.models.models {
				if m.Name == obj.Ref {
					obj = m.Schema
				}
			}
		}
		if obj.Type != routeshape.TypeObject {
			return
		}
		for _, f := range obj.Fields {
			fs := f.Schema
			exists := false
			for _, p := range b.shape.Query.Items {
				exists = exists || p.Name == f.Name && p.Provenance.Kind == routeshape.Intended
			}
			if !exists {
				presence := f.Presence
				if presence == routeshape.Required {
					presence = routeshape.PresenceUnknown
				}
				b.shape.Query.Items = append(b.shape.Query.Items, routeshape.Param{Name: f.Name, Access: routeshape.Declared, Presence: presence, Schema: &fs, Provenance: prov})
			}
		}
	}
}

// opaque reports any, unknown, never, object, {} and type parameters
// that give no shape.
func opaque(t facts.ShapeType) bool {
	switch t.Kind {
	case "any", "unknown", "never", "object", "undefined", "other":
		return true
	case "object_type":
		return true
	}
	if t.Kind == "object" && len(t.Props) == 0 && !t.Open {
		return true
	}
	return false
}

// handlerTypes reads Request<P, ResBody, ReqBody, Query> on the handler's
// request parameter and RequestHandler<P, ResBody, ReqBody, Query> on the
// const that binds it (SH-E17).
func (b *shapeBuilder) handlerTypes() {
	h := b.info.handler
	if h.fn == nil || b.info.framework != "express" {
		return
	}
	read := func(t *facts.ShapeType, want string) {
		if t == nil || t.Kind != "name" || !b.expressType(h.file, t.Name, want) {
			return
		}
		prov := b.prov("SH-E17", routeshape.Intended, h.file, h.fn.Line, nil)
		if len(t.Args) >= 3 {
			b.intended(routeshape.SectionBody, t.Args[2], h.file, prov)
		}
		if len(t.Args) >= 4 {
			b.intended(routeshape.SectionQuery, t.Args[3], h.file, prov)
		}
	}
	if h.wraps != nil {
		// The types are those of the function it wraps.
		if h = h.wraps; h.fn == nil {
			return
		}
	}
	if len(h.fn.Params) > 0 {
		read(h.fn.Params[0].Type, "Request")
	}
	read(h.fn.Decl, "RequestHandler")
}

// expressType reports whether a type name refers to want exported by
// express (or express-serve-static-core).
func (b *shapeBuilder) expressType(file, name, want string) bool {
	base, member, qualified := strings.Cut(name, ".")
	data := b.l.r.files[file].Routes
	if data == nil || len(data.Scopes) == 0 {
		return false
	}
	bind, ok := data.Scopes[0].Bindings[base]
	if !ok || bind.Module == "" || (bind.Module != "express" && bind.Module != "express-serve-static-core") {
		return false
	}
	if qualified {
		return member == want && (bind.Export == "default" || bind.Export == "*")
	}
	return bind.Export == want
}

// provenTarget reports whether a pass event's callee is a proven function.
func (b *shapeBuilder) provenTarget(ref fnRef, e facts.ShapeEvent) bool {
	_, stop, _ := b.target(ref, e)
	return stop == ""
}

// target resolves a pass event's callee to a proven function (SH-E35).
func (b *shapeBuilder) target(ref fnRef, e facts.ShapeEvent) (fnRef, routeshape.Stop, string) {
	if e.Callee == nil {
		return fnRef{}, routeshape.StopUnresolved, "no callee"
	}
	c := *e.Callee
	if ref.wrapped(e) {
		return b.register(*ref.wraps), "", ""
	}
	file := ref.file
	data := b.l.r.files[file].Routes
	if data == nil {
		return fnRef{}, routeshape.StopUnresolved, "no syntax"
	}
	rootName := ""
	switch {
	case c.Kind == "identifier":
		rootName = c.Name
	case c.Kind == "member_expression" && c.Object != nil && c.Object.Kind == "identifier":
		rootName = c.Object.Name
	default:
		return fnRef{}, routeshape.StopUnresolved, "callee " + exprText(c) + " is not a name or a member of a name"
	}
	if ref.fn != nil {
		for _, local := range ref.fn.Locals {
			if local == rootName {
				return fnRef{}, routeshape.StopUnresolved, rootName + " is a local binding"
			}
		}
		for _, p := range ref.fn.Params {
			if p.Name == rootName {
				return fnRef{}, routeshape.StopUnresolved, rootName + " is a parameter"
			}
		}
	}
	bind, at, ok := b.l.r.binding(file, ref.scope, rootName)
	if !ok {
		return fnRef{}, routeshape.StopUnresolved, rootName + " has no definition in the repository"
	}
	if bind.Module != "" {
		member := ""
		if c.Kind == "member_expression" {
			member = c.Name
		}
		x := b.l.modules().ImportBinding(file, bind.Module, bind.Export, member)
		if x.External {
			return fnRef{}, routeshape.StopExternal, "imported from " + bind.Module
		}
		if x.Ambiguous {
			return fnRef{}, routeshape.StopAmbiguous, "several definitions"
		}
		if x.Identity == "" {
			return fnRef{}, routeshape.StopUnresolved, exprText(c) + " not resolved"
		}
		return b.identityTarget(x.Identity)
	}
	if v := bind.Value; !bind.Mutable && requireForm(v) {
		// A CommonJS module of the repository (row SH-E35).
		unresolved := exprText(c) + " not resolved"
		f, sc, d := b.l.derefAll(file, ref.scope, c.RouteExpr(), 0)
		if f == file && (d.Kind == "identifier" || d.Kind == "member_expression") || b.commonJS > maxDerefDepth {
			// A package of the workspace, or an export form the route
			// payload does not read: the module resolver's binding.
			call, exported := v, "*"
			if v.Kind == "member_expression" {
				call, exported = *v.Object, v.Name
			} else if c.Kind == "member_expression" {
				exported = c.Name
			}
			if v.Kind == "member_expression" && c.Kind == "member_expression" || call.Args[0].Kind != "literal" {
				return fnRef{}, routeshape.StopUnresolved, unresolved
			}
			imp := typescript.Import{Module: call.Args[0].Name, Span: contract.Span{StartLine: b.l.modules().LineAt(file, call.Offset)}}
			switch x := b.l.modules().RequireBinding(file, imp, exported); {
			case x.External:
				return fnRef{}, routeshape.StopExternal, "required from " + imp.Module
			case x.Identity != "" && !x.Ambiguous:
				return b.identityTarget(x.Identity)
			}
			return fnRef{}, routeshape.StopUnresolved, unresolved
		}
		b.commonJS++
		t, why := b.function(f, sc, d, exprText(c), 1)
		b.commonJS--
		if why != "" {
			return fnRef{}, routeshape.StopUnresolved, unresolved
		}
		return t, "", ""
	}
	if c.Kind == "member_expression" {
		// A member of a local object literal const: { create(x) {...} }.
		if bind.Value.Kind == "object" && !bind.Mutable && !bind.Value.Spread() {
			if v, ok := bind.Value.Properties()[c.Name]; ok {
				if v.Kind == "arrow_function" || v.Kind == "function_expression" {
					return b.offsetTarget(file, v.Offset, rootName+"."+c.Name), "", ""
				}
			}
			q := facts.Join(rootName, c.Name)
			for _, n := range b.l.r.files[file].Nodes {
				if n.Kind == "method" && n.QualifiedName == q {
					return b.identityTarget(n.Identity)
				}
			}
		}
		return fnRef{}, routeshape.StopUnresolved, "receiver " + rootName + " is not proven (an instance or another value)"
	}
	switch bind.Value.Kind {
	case "function":
		if bind.ReturnScope > 0 && bind.ReturnScope < len(data.Scopes) {
			start := data.Scopes[bind.ReturnScope].Start
			return b.offsetTarget(file, start, rootName), "", ""
		}
	case "ambiguous":
		return fnRef{}, routeshape.StopAmbiguous, rootName + " is declared more than once"
	case "arrow_function", "function_expression":
		if !bind.Mutable {
			return b.offsetTarget(file, bind.Value.Offset, rootName), "", ""
		}
	}
	_ = at
	return fnRef{}, routeshape.StopUnresolved, rootName + " is not a proven function"
}

// requireForm reports `require('...')` or a member of it.
func requireForm(e facts.RouteExpr) bool {
	if e.Kind == "member_expression" && e.Object != nil {
		e = *e.Object
	}
	return e.Kind == "call_expression" && e.Object != nil && e.Object.Kind == "identifier" && e.Object.Name == "require" && len(e.Args) == 1
}

func (l *shapeLinker) modules() *typescript.ModuleResolver { return l.r.modules }

// identityTarget is a proven function node by identity, never one of a
// group of repeated declarations.
func (b *shapeBuilder) identityTarget(identity string) (fnRef, routeshape.Stop, string) {
	if b.l.repeated == nil {
		b.l.repeated = map[string]bool{}
		for _, f := range b.l.r.files {
			for _, group := range f.Repeated {
				for _, id := range group {
					b.l.repeated[id] = true
				}
			}
		}
	}
	if b.l.repeated[identity] {
		return fnRef{}, routeshape.StopAmbiguous, "several declarations of " + identity
	}
	ref, ok := b.l.byIdentity(identity)
	if !ok {
		return fnRef{}, routeshape.StopUnresolved, identity + " is not a function with read syntax"
	}
	return b.register(ref), "", ""
}

func (b *shapeBuilder) offsetTarget(file string, offset int, name string) fnRef {
	ref := b.l.byOffsetRef(file, offset, name, 1)
	if ref.fn == nil {
		// A function with no parameter use has no syntax.
		ref.start = offset + 1
		if line := b.l.modules().LineAt(file, offset); line > 0 {
			ref.step.Line = line
		}
		ref.scope = b.l.scopeOf(file, offset)
	}
	return b.register(ref)
}

// register remembers a function for lookup by step. Two different
// functions with the same step are ambiguous and never read.
func (b *shapeBuilder) register(ref fnRef) fnRef {
	if b.refs == nil {
		b.refs = map[routeshape.Step]fnRef{}
	}
	if old, ok := b.refs[ref.step]; ok && (old.file != ref.file || old.fn != ref.fn) {
		b.refs[ref.step] = fnRef{}
		return ref
	}
	b.refs[ref.step] = ref
	return ref
}

// callFor builds the follower call for a request object passed on (the
// event at idx of ref's function).
func (b *shapeBuilder) callFor(ref fnRef, idx int, frame routeshape.Frame, role, section string) routeshape.Call {
	e := ref.fn.Events[idx]
	call := routeshape.Call{Site: site(ref, e)}
	t, stop, detail := b.target(ref, e)
	if stop != "" {
		b.tag("SH-E35")
		call.Stop, call.Detail = stop, detail
		return call
	}
	if r, ok := b.refs[t.step]; ok && r.file == "" {
		call.Stop, call.Detail = routeshape.StopAmbiguous, "two functions at one place"
		return call
	}
	b.tag("SH-E35")
	call.Target = t.step
	// A throw below this call stops the request only when this call is a
	// top-level statement (awaited when the callee is async or returns a
	// promise), outside a try block, after nothing that may have sent, and
	// the same held on the way here.
	async := t.fn != nil && (t.fn.Async || t.fn.Returns != nil && t.fn.Returns.Kind == "name" && t.fn.Returns.Name == "Promise")
	stops := ref.wraps != nil && !unenforced(frame.Value) || e.Top && !e.InTry && (!async || e.Awaited) && !unenforced(frame.Value) && !b.mayHaveSent(ref, 0, idx, e.Param)
	if t.fn != nil {
		if n := len(t.fn.Params); n > 0 && t.fn.Params[n-1].Rest && e.Arg >= n-1 {
			call.Stop, call.Detail, call.Target = routeshape.StopUnresolved, "passed to a rest parameter", routeshape.Step{}
			return call
		}
	}
	if t.fn == nil || e.Arg >= len(t.fn.Params) {
		// The callee does not use the argument in a read form (or has no
		// such parameter): following ends there.
		call.Value = valueKey(e.Arg, role)
		if !stops && section != routeshape.SectionResponses {
			call.Value += "|u"
		}
		return call
	}
	p := t.fn.Params[e.Arg]
	call.Value = valueKey(e.Arg, role)
	if !stops && section != routeshape.SectionResponses {
		call.Value += "|u"
	}
	if role != "req" && role != "res" && role != "next" && p.Type != nil && (section == routeshape.SectionBody || section == routeshape.SectionQuery) && role == requestKeys[section][0] {
		chain := append(append([]routeshape.Step{}, frame.Chain...), routeshape.Step{File: call.Site.File, Line: call.Site.Line, Function: t.step.Function})
		b.intended(section, *p.Type, t.file, b.prov("SH-E18", routeshape.Intended, t.file, t.fn.Line, chain))
	}
	return call
}

// responses follows the response parameter (and next) of the handler.
func (b *shapeBuilder) responses() {
	h := b.info.handler
	if h.fn == nil || len(h.fn.Params) < 2 || h.fn.Params[1].Name == "" {
		b.gapAt(routeshape.SectionResponses, routeshape.CauseResponseUse, *h, h.step.Line)
		return
	}
	v := &responseVisitor{b: b, late: map[routeshape.Step]bool{}, visited: map[routeshape.Step]bool{}, underTest: map[routeshape.Step]bool{}}
	// The response through the request (`req.res.status(203)`).
	at := b.through(*h, 0, "res", 0)
	if at.Line == 0 {
		at = b.throughAgain(*h)
	}
	if at.Line > 0 {
		v.unproven, v.typeSet = true, routeshape.Step{File: at.File, Line: at.Line, Function: "req.res"}
		b.gap(routeshape.SectionResponses, routeshape.Gap{Cause: routeshape.CauseResponseUse, Places: []routeshape.Step{at}})
	}
	res, err := routeshape.Follow(context.Background(), routeshape.Frame{Function: h.step, Value: valueKey(1, "res"), Chain: h.via}, b.l.depth, v)
	if err == nil {
		b.addChains(routeshape.SectionResponses, res)
		for _, c := range res.Chains {
			if c.Stop != routeshape.StopEnded && c.Stop != routeshape.StopJoined && c.Stop != routeshape.StopCycle {
				v.unproven = true
			}
		}
	}
	if b.info.framework == "express" && len(h.fn.Params) >= 3 && h.fn.Params[2].Name != "" {
		res, err := routeshape.Follow(context.Background(), routeshape.Frame{Function: h.step, Value: valueKey(2, "next"), Chain: h.via}, b.l.depth, v)
		if err == nil {
			b.addChains(routeshape.SectionResponses, res)
		}
	}
	// SH-E25: a send without a status is 200 only when nothing may have
	// set another status first. SH-E23: Express's res.json sets
	// application/json only when no Content-Type is set yet; Next.js's
	// always sets it; neither sends one for 204 or 304.
	express := b.info.framework == "express"
	info := b.info
	if !express {
		v.typeSet = routeshape.Step{}
	}
	if len(info.closed) > 0 {
		b.namedGap(routeshape.SectionResponses, routeshape.CauseMiddlewareEnds, info.closed)
		return
	}
	changing := len(info.changing) > 0 || info.above
	if len(info.changing) > 0 && len(v.sends) > 0 {
		b.changeGap()
	}
	if info.above && len(v.sends) > 0 {
		b.gap(routeshape.SectionResponses, routeshape.Gap{Cause: routeshape.CauseRouterAbove})
	}
	for _, d := range v.sends {
		if d.status == "" {
			switch {
			case v.statusSet || v.unproven || d.late:
				b.gap(routeshape.SectionResponses, routeshape.Gap{Cause: routeshape.CauseStatusElsewhere, Places: []routeshape.Step{{File: d.prov.File, Line: d.prov.Line, Function: "res." + d.method}}})
				continue
			case changing:
				continue
			}
			d.status = "200"
		}
		if info.statusChanged {
			continue
		}
		typed := d.contentType != "" && d.status != "204" && d.status != "304" && !(d.late && v.lateType)
		if d.method == "end" && v.written {
			d.body = nil
		}
		if typed && v.typeSet.Line > 0 {
			typed = false
			b.gap(routeshape.SectionResponses, routeshape.Gap{Cause: routeshape.CauseTypeElsewhere, Places: []routeshape.Step{v.typeSet}})
		}
		if changing {
			typed, d.body, d.returned = false, nil, nil
		}
		if !typed {
			d.contentType = ""
		}
		if !changing {
			b.rest(&d.prov, len(info.assumed))
		}
		b.response(d)
	}
}

// changeGap names the middleware that may change the handler's response,
// and where.
func (b *shapeBuilder) changeGap() {
	g := routeshape.Gap{Cause: routeshape.CauseMiddlewareChanges}
	for _, st := range b.info.changing {
		g.Names = appendOnce(g.Names, st.Function)
	}
	g.Places = b.info.changes
	if len(g.Places) == 0 {
		g.Places = b.info.changing
	}
	b.gap(routeshape.SectionResponses, routeshape.Gap{Cause: g.Cause, Names: g.Names, Places: append([]routeshape.Step(nil), g.Places...)})
}

// pendingResponse is a send read in code; its status is empty for a send
// without a status (SH-E25).
type pendingResponse struct {
	status, method string
	// contentType is what Express sends for the value when no other type
	// is set: application/json for json() and an object or a list, and
	// text/html for a string (SH-E23, SH-E46).
	contentType string
	// function is the function that holds the send.
	function string
	body     *routeshape.Schema
	returned *routeshape.Schema
	prov     routeshape.Provenance
	// late marks a send of a wrapper for an error.
	late bool
}

type responseVisitor struct {
	b         *shapeBuilder
	statusSet bool
	unproven  bool
	// typeSet is where a Content-Type may be set on the response.
	typeSet routeshape.Step
	// written says that the header or a part of the body is written apart:
	// the body of end() is not the whole one.
	written bool
	// late are the functions a wrapper reaches for an error only (row
	// SH-E51): a send there without a status has the one set before the
	// error. lateType says one of them sets a Content-Type.
	late, visited map[routeshape.Step]bool
	lateType      bool
	// underTest are the functions called under a test of the request's
	// method, address or path parameters.
	underTest map[routeshape.Step]bool
	// condition and event are those of the use being read.
	condition string
	event     int
	// writes are the calls that write the header or a part of the body.
	writes []writeAt
	sends  []pendingResponse
}

// writeAt is a call that writes a part of the response, at an event of fn.
type writeAt struct {
	fn    *facts.ShapeFunction
	event int
}

// ends reports a rest of a chain that sends the response.
func (v *responseVisitor) ends(rest []facts.ShapeMethod) bool {
	for _, m := range rest {
		if sendingMethod[m.Name] {
			return true
		}
		if !chainable[m.Name] && m.Name != "status" {
			return false
		}
	}
	return false
}

// begun reports that a part of the response is written before every run of
// the event being read: its status is the one sent then.
func (v *responseVisitor) begun(ref fnRef) bool {
	for _, w := range v.writes {
		if w.fn != ref.fn || w.event >= v.event {
			continue
		}
		always := true
		for _, r := range w.fn.Regions {
			if r.From <= w.event && w.event < r.To && !(r.From <= v.event && v.event < r.To) {
				always = false
			}
		}
		if always {
			return true
		}
	}
	return false
}

// chainable are Express response methods that return the response and set
// no status.
var chainable = map[string]bool{"set": true, "header": true, "type": true, "contentType": true, "cookie": true, "clearCookie": true, "append": true, "location": true, "vary": true, "links": true, "attachment": true, "setHeader": true}

func (v *responseVisitor) Visit(_ context.Context, frame routeshape.Frame) ([]routeshape.Call, error) {
	b := v.b
	ref, ok := b.lookup(frame.Function)
	if !ok {
		return nil, fmt.Errorf("function %s not indexed", frame.Function.Function)
	}
	if ref.fn == nil {
		return nil, nil
	}
	param, role := exParseValue(frame.Value)
	pages := b.info.framework == "nextjs_pages"
	var calls []routeshape.Call
	v.visited[ref.step] = true
	tests := b.info.framework == "express" && !b.mw && b.asks(ref.step, map[routeshape.Step]bool{})
	if line := usesArguments(ref.fn); line > 0 {
		// The response may be passed on in `arguments`.
		b.gapAt(routeshape.SectionResponses, routeshape.CauseResponseUse, ref, line)
		v.unproven = true
	}
	for idx, e := range ref.fn.Events {
		if e.Kind == "throw" {
			b.tag("SH-E29")
			b.gapAt(routeshape.SectionResponses, routeshape.CauseErrors, ref, e.Line)
			continue
		}
		if e.Param != param || b.neverRuns(ref, idx) {
			continue
		}
		v.condition = ""
		if v.underTest[ref.step] || tests && ref.fn.Skipped(idx) || b.underPathTest(ref, idx) {
			v.condition = testsRequestLine
		}
		v.event = idx
		switch e.Kind {
		case "call":
			if role == "next" {
				if len(e.Path) == 0 && len(e.Methods) == 1 && e.Methods[0].Name == "" {
					b.tag("SH-E29")
					if len(e.Methods[0].Args) == 0 {
						b.gapAt(routeshape.SectionResponses, routeshape.CausePassesOn, ref, e.Line)
					} else {
						b.gapAt(routeshape.SectionResponses, routeshape.CauseErrors, ref, e.Line)
					}
				}
				continue
			}
			if len(e.Path) == 0 {
				v.chain(ref, e, frame, pages)
			} else {
				v.member(ref, e)
			}
		case "pass":
			if len(e.Path) != 0 {
				v.member(ref, e)
				continue
			}
			if role == "next" && !reachesHandler(e) {
				// `.catch(next)`: next receives an error.
				b.gapAt(routeshape.SectionResponses, routeshape.CauseErrors, ref, e.Line)
				continue
			}
			if e.Transformed {
				calls = append(calls, routeshape.Call{Site: site(ref, e), Stop: routeshape.StopTransformed, Detail: "the response is spread into another value"})
				continue
			}
			if role == "res" || role == "next" {
				if lib := b.bodyLibrary(ref, e); lib != nil {
					if role == "next" {
						continue
					}
					if lib.why != "" {
						calls = append(calls, routeshape.Call{Site: site(ref, e), Stop: routeshape.StopExternal, Detail: lib.row.Module + " " + lib.why})
						continue
					}
					if b.mw {
						b.bodyLibs = append(b.bodyLibs, lib)
					} else if lib.row.Effect != libPasses {
						b.gapAt(routeshape.SectionResponses, routeshape.CauseLibraryAnswers, ref, e.Line, lib.row.Module)
					}
					continue
				}
			}
			b.tag("SH-E30")
			call := b.callFor(ref, idx, frame, role, routeshape.SectionResponses)
			if call.Stop == "" {
				if v.condition != "" {
					v.underTest[call.Target] = true
				}
				if ref.wraps != nil && !ref.wrapped(e) || v.late[ref.step] {
					if v.visited[call.Target] {
						v.unproven = true
					}
					v.late[call.Target] = true
				}
			}
			calls = append(calls, call)
		case "read":
			if role == "res" && len(e.Path) == 0 && !e.Bound {
				v.unproven = true
				b.gapAt(routeshape.SectionResponses, routeshape.CauseResponseUse, ref, e.Line)
			} else if role == "res" && len(e.Path) > 0 {
				v.member(ref, e)
			}
		case "keys":
			if role == "res" && len(e.Path) == 0 && (e.Open || anyOf(e.Keys, sendingMethod) || anyOf(e.Keys, chainable) || anyOf(e.Keys, headerWrites)) {
				v.loose(ref, e.Line)
			}
		case "assign":
			if role == "res" && len(e.Path) == 1 && e.Path[0] == "statusCode" {
				if v.late[ref.step] || ref.wraps != nil {
					continue
				}
				v.statusSet = true
				b.gapAt(routeshape.SectionResponses, routeshape.CauseStatusNotRead, ref, e.Line)
			} else if role == "res" {
				v.member(ref, e)
			}
		}
	}
	return calls, nil
}

// headerWrites are the response methods that write the header or a part
// of the body: a status, type or body claimed for a later end() may be
// another one.
var headerWrites = map[string]bool{"writeHead": true, "write": true, "flushHeaders": true, "status": true}

// member reads a use of a member of the response other than a call of it:
// a method taken (`res.json.bind(res)`, `const send = res.send`) or
// written may set a status, a type or a body no chain shows.
func (v *responseVisitor) member(ref fnRef, e facts.ShapeEvent) {
	if len(e.Path) == 0 {
		v.loose(ref, e.Line) // res[key] = ...
		return
	}
	first := e.Path[0]
	if first == "status" || first == "sendFile" || headerWrites[first] || sendingMethod[first] || chainable[first] || first == "req" && exContains(e.Path, "res") {
		v.loose(ref, e.Line)
	}
}

// loose records that the response is used in a form not read.
func (v *responseVisitor) loose(ref fnRef, line int) {
	v.b.gapAt(routeshape.SectionResponses, routeshape.CauseResponseUse, ref, line)
	v.unproven = true
	if v.typeSet.Line == 0 {
		v.typeSet = routeshape.Step{File: ref.file, Line: line, Function: "the response"}
	}
}

// chain reads one method chain on the response (SH-E23..SH-E28, SH-E31).
func (v *responseVisitor) chain(ref fnRef, e facts.ShapeEvent, frame routeshape.Frame, pages bool) {
	b := v.b
	late := ref.wraps != nil || v.late[ref.step]
	sends := len(v.sends)
	defer func() {
		for i := sends; i < len(v.sends); i++ {
			v.sends[i].late = late
			if !b.mw {
				v.sends[i].prov.Condition = v.condition
			}
		}
	}()
	status, statusRead := "", true
	for i, m := range e.Methods {
		last := i == len(e.Methods)-1
		if !last && !late && (m.Name == "status" || !statusRead || status != "") && !v.ends(e.Methods[i+1:]) {
			// res.status(201).write(...): the status stays for a later end().
			v.statusSet = true
		}
		switch {
		case m.Name == "status":
			if len(m.Args) == 1 && m.Args[0].Kind == "number" && statusPattern(m.Args[0].Name) {
				status = m.Args[0].Name
			} else {
				statusRead = false
			}
			if last && !late {
				v.statusSet = true
				b.tag("SH-E25")
			}
		case chainable[m.Name] && late:
			v.lateType = v.lateType || setsType(m)
		case chainable[m.Name]:
			if setsType(m) && v.typeSet.Line == 0 {
				v.typeSet = routeshape.Step{File: ref.file, Line: e.Line, Function: "res." + m.Name}
			}
		case m.Name == "json" || m.Name == "send" || m.Name == "end" || m.Name == "jsonp" || m.Name == "render":
			v.terminal(ref, e, frame, m, status, statusRead)
			return
		case m.Name == "sendStatus":
			if len(m.Args) == 1 && m.Args[0].Kind == "number" && statusPattern(m.Args[0].Name) {
				prov := b.prov("SH-E24", routeshape.ReadInHandler, ref.file, e.Line, frame.Chain)
				var body *routeshape.Schema
				if m.Args[0].Name == "204" || m.Args[0].Name == "304" {
					body = &routeshape.Schema{Type: routeshape.TypeNull}
				}
				v.sends = append(v.sends, pendingResponse{function: ref.step.Function, status: m.Args[0].Name, method: m.Name, body: body, prov: prov})
			} else {
				b.tag("SH-E31")
				b.gapAt(routeshape.SectionResponses, routeshape.CauseStatusNotRead, ref, e.Line)
			}
			return
		case m.Name == "redirect":
			prov := b.prov("SH-E26", routeshape.ReadInHandler, ref.file, e.Line, frame.Chain)
			switch {
			case len(m.Args) == 2 && m.Args[0].Kind == "number" && statusPattern(m.Args[0].Name):
				v.sends = append(v.sends, pendingResponse{function: ref.step.Function, status: m.Args[0].Name, method: m.Name, prov: prov})
			case len(m.Args) == 1 && status == "" && statusRead:
				code := "302"
				if pages {
					code = "307"
				}
				v.sends = append(v.sends, pendingResponse{function: ref.step.Function, status: code, method: m.Name, prov: prov})
			default:
				b.tag("SH-E31")
				b.gapAt(routeshape.SectionResponses, routeshape.CauseStatusNotRead, ref, e.Line)
			}
			return
		case quietResponseMethods[m.Name]:
			v.written = v.written || m.Name == "flushHeaders"
			return
		default:
			if headerWrites[m.Name] {
				v.written = true
				if m.Name == "writeHead" {
					v.statusSet = true
				}
				if v.typeSet.Line == 0 {
					v.typeSet = routeshape.Step{File: ref.file, Line: e.Line, Function: "res." + m.Name}
				}
				v.writes = append(v.writes, writeAt{ref.fn, v.event})
			}
			if m.Name == "format" && v.typeSet.Line == 0 {
				// It sets the type of the callback it chooses.
				v.typeSet = routeshape.Step{File: ref.file, Line: e.Line, Function: "res.format"}
			}
			b.tag("D")
			b.noteAt(routeshape.SectionResponses, fmt.Sprintf("Graphvein doesn't read what res.%s sends", m.Name), ref, e.Line)
			return
		}
	}
}

func statusPattern(s string) bool {
	// 1xx statuses are informational: Express does not end the response
	// with them; they are not read.
	n, err := strconv.Atoi(s)
	return err == nil && n >= 200 && n <= 599
}

// terminal records a sending method.
func (v *responseVisitor) terminal(ref fnRef, e facts.ShapeEvent, frame routeshape.Frame, m facts.ShapeMethod, status string, statusRead bool) {
	b := v.b
	if v.begun(ref) && status != "" {
		// The header is sent already, with the status set before.
		statusRead = false
	}
	switch {
	case (m.Name == "json" || m.Name == "jsonp" || m.Name == "send") && len(m.Args) > 1:
		// Express 4 reads a status from two arguments.
		statusRead = false
	case m.Name == "send" && len(m.Args) == 1 && m.Args[0].Kind == "number":
		statusRead = false
	}
	if !statusRead {
		b.tag("SH-E31")
		b.gapAt(routeshape.SectionResponses, routeshape.CauseStatusNotRead, ref, e.Line)
		return
	}
	var body, returned *routeshape.Schema
	contentType := ""
	if m.Name == "json" {
		contentType = "application/json"
	}
	switch {
	case status == "204" || status == "304" || (m.Name == "end" || m.Name == "send") && len(m.Args) == 0:
		b.tag("SH-E27")
		body = &routeshape.Schema{Type: routeshape.TypeNull}
	case (m.Name == "json" || m.Name == "send") && len(m.Args) >= 1:
		body, returned = b.responseBody(ref, m, 0)
		if body != nil && m.Name == "send" && b.info.framework == "express" {
			switch body.Type {
			case routeshape.TypeString:
				contentType = "text/html"
			case routeshape.TypeObject, routeshape.TypeUnknown:
				contentType = "application/json"
			}
		}
	}
	rule := "SH-E23"
	if status == "" {
		rule = "SH-E25"
	}
	prov := b.prov(rule, routeshape.ReadInHandler, ref.file, e.Line, frame.Chain)
	v.sends = append(v.sends, pendingResponse{function: ref.step.Function, status: status, method: m.Name, contentType: contentType, body: body, returned: returned, prov: prov})
}

// setsType reports a chainable call that may set the Content-Type:
// type, contentType, and set/header/setHeader/append of Content-Type or
// of a name or value not read.
func setsType(m facts.ShapeMethod) bool {
	switch m.Name {
	case "type", "contentType":
		return true
	case "attachment":
		// A file name gives the type of its extension.
		return len(m.Args) > 0
	case "set", "header", "setHeader", "append":
		if len(m.Args) == 0 {
			return false
		}
		a := m.Args[0]
		if a.Kind == "literal" {
			return strings.EqualFold(a.Name, "content-type")
		}
		if a.Kind == "object" {
			if a.Open {
				return true
			}
			for k := range a.Props {
				if strings.EqualFold(k, "content-type") {
					return true
				}
			}
			return false
		}
		return true
	}
	return false
}

// responseBody reads a sent value: an object literal (fields read,
// SH-E27) or a const whose initializer calls a proven function with a
// declared return type (SH-E28).
func (b *shapeBuilder) responseBody(ref fnRef, m facts.ShapeMethod, i int) (*routeshape.Schema, *routeshape.Schema) {
	arg := m.Args[i]
	if arg.Kind == "identifier" && i < len(m.Inits) && m.Inits[i] != nil {
		arg = *m.Inits[i]
		if arg.Kind == "call_expression" && arg.Object != nil {
			if s := b.returnedType(ref, *arg.Object); s != nil {
				return nil, s
			}
		}
	}
	if arg.Kind == "literal" || arg.Kind == "template_string" {
		b.tag("SH-E46")
		return &routeshape.Schema{Type: routeshape.TypeString}, nil
	}
	if arg.Kind == "object" {
		b.tag("SH-E27")
		if _, custom := arg.Props["toJSON"]; custom {
			// JSON.stringify sends what toJSON returns.
			u := exUnknownSchema("the object defines toJSON")
			return &u, nil
		}
		s := objectLiteral(arg, 0)
		return &s, nil
	}
	return nil, nil
}

// objectLiteral is the fields-read schema of an object literal.
func objectLiteral(e facts.ShapeExpr, depth int) routeshape.Schema {
	out := routeshape.Schema{Type: routeshape.TypeObject, Additional: routeshape.AdditionalUnknown}
	names := make([]string, 0, len(e.Props))
	for k := range e.Props {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		s := exUnknownSchema("value not read")
		if v := e.Props[k]; v.Kind == "object" && depth < 8 {
			if _, custom := v.Props["toJSON"]; custom {
				s = exUnknownSchema("the object defines toJSON")
			} else {
				s = objectLiteral(v, depth+1)
			}
		}
		out.Fields = append(out.Fields, routeshape.Field{Name: k, Presence: routeshape.PresenceUnknown, Schema: s})
	}
	return out
}

// returnedType is the declared return type of a proven callee (Promise<T>
// unwrapped), as a schema of kind returned; nil when not proven.
func (b *shapeBuilder) returnedType(ref fnRef, callee facts.ShapeExpr) *routeshape.Schema {
	t, stop, _ := b.target(ref, facts.ShapeEvent{Callee: &callee})
	if stop != "" || t.fn == nil || t.fn.Returns == nil {
		return nil
	}
	rt := *t.fn.Returns
	if rt.Kind == "name" && rt.Name == "Promise" && len(rt.Args) == 1 {
		rt = rt.Args[0]
	}
	if opaque(rt) {
		return nil
	}
	s := b.sr.tsSchema(t.file, rt, routeshape.Returned, 0)
	if s.Type == routeshape.TypeUnknown {
		return nil
	}
	b.tag("SH-E28")
	return &s
}

// response adds or merges a response item.
func (b *shapeBuilder) response(d pendingResponse) {
	status, prov, returned := d.status, d.prov, d.returned
	var ct *string
	if d.contentType != "" {
		ct = &d.contentType
	}
	add := func(kind routeshape.Kind, schema *routeshape.Schema, p routeshape.Provenance) {
		items := b.shape.Responses.Items
		for i := range items {
			it := &items[i]
			if it.Status != status || it.Provenance.Kind != kind || !sameString(it.ContentType, ct) {
				continue
			}
			if !exSameSchema(it.Schema, schema) {
				u := exUnknownSchema("several different bodies at this status")
				it.Schema = &u
			}
			if it.Provenance.Condition != "" && p.Condition == "" {
				// One place may always send it: the item has no condition.
				from := b.sendAt[fmt.Sprintf("%s:%d", it.Provenance.File, it.Provenance.Line)]
				p.Also = append(it.Provenance.Also, routeshape.Step{File: it.Provenance.File, Line: it.Provenance.Line, Function: from})
				it.Provenance = p
				b.sentAt(p, d.function)
				b.tag("SH-E47")
				return
			}
			if at := (routeshape.Step{File: p.File, Line: p.Line, Function: d.function}); (at.File != it.Provenance.File || at.Line != it.Provenance.Line) && !containsStep(it.Provenance.Also, at) {
				b.tag("SH-E47")
				it.Provenance.Also = append(it.Provenance.Also, at)
			}
			return
		}
		b.shape.Responses.Items = append(b.shape.Responses.Items, routeshape.Response{Status: status, ContentType: ct, Schema: schema, Provenance: p})
		b.sentAt(p, d.function)
	}
	add(routeshape.ReadInHandler, d.body, prov)
	if returned != nil {
		p := prov
		p.Kind = routeshape.Returned
		p.Rule = b.row("SH-E28")
		add(routeshape.Returned, returned, p)
	}
}

// sentAt remembers the function that holds the send of an item.
func (b *shapeBuilder) sentAt(p routeshape.Provenance, function string) {
	if b.sendAt == nil {
		b.sendAt = map[string]string{}
	}
	b.sendAt[fmt.Sprintf("%s:%d", p.File, p.Line)] = function
}

func sameString(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func exSameSchema(a, b *routeshape.Schema) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

// finish sets section states and reasons, models and the hazard notes.
func (b *shapeBuilder) finish() {
	s := b.shape
	if use := b.info.libs["openapi"]; use.name != "" {
		b.tag("SH-E32")
		spec := routeshape.Gap{Cause: routeshape.CauseSpec, Names: []string{use.name}, Places: []routeshape.Step{{File: use.file, Line: use.line, Function: use.name}}}
		for _, sec := range []string{routeshape.SectionQuery, routeshape.SectionHeader, routeshape.SectionCookie, routeshape.SectionBody} {
			b.gap(sec, spec)
		}
	}
	if b.info.framework == "express" {
		b.tag("SH-E33")
		if b.info.libs["parser"].name == "" {
			b.gap(routeshape.SectionBody, routeshape.Gap{Cause: routeshape.CauseNoBodyParser})
		}
		b.gap(routeshape.SectionBody, routeshape.Gap{Cause: routeshape.CauseContentType})
	} else {
		b.tag("SH-E34")
		b.gap(routeshape.SectionBody, routeshape.Gap{Cause: routeshape.CauseContentType})
		if b.pagesBodyParserChanged() {
			b.note(routeshape.SectionBody, "the file's config changes api.bodyParser, so Next.js may not parse the body")
		}
		for _, sec := range []string{routeshape.SectionQuery, routeshape.SectionHeader, routeshape.SectionCookie, routeshape.SectionBody, routeshape.SectionResponses} {
			b.note(sec, "the file handles every method, and what its branches for each method use is listed together")
		}
	}
	if b.cookieUnproven && len(s.Cookie.Items) == 0 {
		b.gap(routeshape.SectionCookie, routeshape.Gap{Cause: routeshape.CauseNoCookieParser})
	}
	b.dropWritten()
	b.dropReplaced()
	b.middlewareNotes()
	b.assumptions()
	s.Models = b.sr.models.models
	b.sortItems()
	params := map[string]*routeshape.ParamSection{routeshape.SectionQuery: &s.Query, routeshape.SectionHeader: &s.Header, routeshape.SectionCookie: &s.Cookie}
	for name, sec := range params {
		b.sectionState(name, &sec.Section, paramKinds(sec.Items))
	}
	for i := range s.Body.Items {
		if k := s.Body.Items[i].Provenance.Kind; k == routeshape.ReadInHandler || k == routeshape.ReadInMiddleware {
			fields := s.Body.Items[i].Schema.Fields
			sort.Slice(fields, func(x, y int) bool { return fields[x].Name < fields[y].Name })
		}
	}
	bodyKinds := make([]routeshape.Kind, len(s.Body.Items))
	for i, it := range s.Body.Items {
		bodyKinds[i] = it.Provenance.Kind
	}
	b.sectionState(routeshape.SectionBody, &s.Body.Section, bodyKinds)
	b.state(routeshape.SectionResponses, &s.Responses.Section, len(s.Responses.Items), routeshape.CauseErrorHandling)
}

// sortItems puts a section's items in the stored order: parameters by
// name, bodies by kind, responses by status, each then by kind.
func (b *shapeBuilder) sortItems() {
	s := b.shape
	sortParams(s.Query.Items)
	sortParams(s.Header.Items)
	sortParams(s.Cookie.Items)
	sort.SliceStable(s.Body.Items, func(i, j int) bool {
		return kindOrder(s.Body.Items[i].Provenance.Kind) < kindOrder(s.Body.Items[j].Provenance.Kind)
	})
	sort.SliceStable(s.Responses.Items, func(i, j int) bool {
		a, c := s.Responses.Items[i], s.Responses.Items[j]
		if a.Status != c.Status {
			return a.Status < c.Status
		}
		return kindOrder(a.Provenance.Kind) < kindOrder(c.Provenance.Kind)
	})
}

func containsStep(list []routeshape.Step, s routeshape.Step) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func kindOrder(k routeshape.Kind) int {
	switch k {
	case routeshape.Fact:
		return 0
	case routeshape.ReadInHandler:
		return 1
	case routeshape.Intended:
		return 2
	case routeshape.Returned:
		return 3
	case routeshape.Mapped:
		return 4
	}
	return 5 // read_in_middleware: after the handler's own items
}

func paramKinds(items []routeshape.Param) []routeshape.Kind {
	out := make([]routeshape.Kind, len(items))
	for i, p := range items {
		out[i] = p.Provenance.Kind
	}
	return out
}

// middlewareNotes says, once per section, which middleware was not read to
// the end, replaces a section's value, or answers in a form not read.
func (b *shapeBuilder) middlewareNotes() {
	for _, s := range shapeRequestSections {
		b.namedGap(s, routeshape.CauseReplaced, b.replacedNames[s])
		b.namedGap(s, routeshape.CauseMiddlewareReads, b.openNames[s])
	}
	b.namedGap(routeshape.SectionResponses, routeshape.CauseMiddlewareAnswers, b.gapNames)
	b.namedGap(routeshape.SectionResponses, routeshape.CauseMiddlewareErrors, b.errorNames)
}

// namedGap records a cause that concerns the middleware registered at
// steps.
func (b *shapeBuilder) namedGap(section string, cause routeshape.Cause, steps []routeshape.Step) {
	for _, st := range steps {
		b.gap(section, routeshape.Gap{Cause: cause, Names: []string{st.Function}, Places: []routeshape.Step{st}})
	}
}

// sectionState sets a request section's state: none_found (row SH-E37)
// when it has no item and the handler, with every function it passes the
// value to, was read to its end; else as state.
func (b *shapeBuilder) sectionState(name string, sec *routeshape.Section, kinds []routeshape.Kind) {
	own := false
	for _, k := range kinds {
		own = own || k != routeshape.ReadInMiddleware
	}
	if !own && !b.open[name] {
		if len(kinds) == 0 {
			if b.next() {
				tagShape("SH-N31")
			} else {
				b.tag("SH-E37")
			}
			sec.State, sec.Reason = routeshape.NoneFound, routeshape.NoneInHandler
			if b.info.framework == "express" && !b.beforeOpen[name] {
				sec.Reason = routeshape.NoneBeforeHandler
			}
			return
		}
	}
	b.state(name, sec, len(kinds), routeshape.CauseUnread)
}

func sortParams(items []routeshape.Param) {
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Name != items[j].Name {
			return items[i].Name < items[j].Name
		}
		return kindOrder(items[i].Provenance.Kind) < kindOrder(items[j].Provenance.Kind)
	})
}

// state sets a section partial (items) or not_read (none), with its gaps:
// base is the cause a section with items always has.
func (b *shapeBuilder) state(name string, sec *routeshape.Section, items int, base routeshape.Cause) {
	sec.State = routeshape.NotRead
	if items > 0 {
		sec.State = routeshape.Partial
		b.gap(name, routeshape.Gap{Cause: base})
	}
	b.setGaps(name, sec)
	if len(sec.Gaps) == 0 {
		sec.Reason = "Graphvein found nothing here in the handler or the functions it calls"
	}
}

func (b *shapeBuilder) setGaps(name string, sec *routeshape.Section) {
	if g := b.gaps[name]; g != nil {
		sec.Gaps = append([]routeshape.Gap(nil), g.Gaps...)
	}
}

// pagesBodyParserChanged reports `export const config = { api: {
// bodyParser: ... } }` with a value other than true.
func (b *shapeBuilder) pagesBodyParserChanged() bool {
	data := b.l.r.files[b.info.node.File].Routes
	if data == nil || len(data.Scopes) == 0 {
		return false
	}
	c, ok := data.Scopes[0].Bindings["config"]
	if !ok || c.Value.Kind != "object" {
		return false
	}
	api, ok := c.Value.Properties()["api"]
	if !ok {
		return false
	}
	if api.Kind != "object" {
		return true
	}
	v, ok := api.Properties()["bodyParser"]
	return ok && v.Kind != "true"
}

// dropWritten removes the names read of sections whose request value (or
// field) the code writes: what is read afterwards is not what the client
// sent.
func (b *shapeBuilder) dropWritten() {
	s := b.shape
	params := map[string]*routeshape.ParamSection{routeshape.SectionQuery: &s.Query, routeshape.SectionHeader: &s.Header, routeshape.SectionCookie: &s.Cookie}
	for name, sec := range params {
		kept := sec.Items[:0]
		for _, p := range sec.Items {
			if p.Provenance.Kind == routeshape.ReadInHandler && (b.replaced[name] || b.assigned[name][p.Name]) {
				b.open[name] = true
				continue
			}
			kept = append(kept, p)
		}
		sec.Items = kept
	}
	kept := s.Body.Items[:0]
	for _, it := range s.Body.Items {
		if it.Provenance.Kind == routeshape.ReadInHandler && it.ContentType == nil && it.Schema != nil && it.Schema.Type == routeshape.TypeObject {
			if b.replaced[routeshape.SectionBody] {
				b.open[routeshape.SectionBody] = true
				continue
			}
			fields := it.Schema.Fields[:0]
			for _, f := range it.Schema.Fields {
				if b.assigned[routeshape.SectionBody][f.Name] {
					b.open[routeshape.SectionBody] = true
					continue
				}
				fields = append(fields, f)
			}
			it.Schema.Fields = fields
			if len(fields) == 0 {
				continue
			}
		}
		kept = append(kept, it)
	}
	s.Body.Items = kept
}
