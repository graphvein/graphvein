package routes

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/routeshape"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/typescript"
)

// Middleware before an Express route (ADR 0119, rows SH-E37..SH-E51 and SH-V1 of
// docs/contract/claims/route-shape-express.md). A middleware is either a
// library of the closed table (shape_middleware_libs.go) or a proven
// repository function, which is read once like a handler
// (middlewareReading) and whose names and responses are then added to
// every route it runs before. Two questions are answered apart: what it
// reads and sends (items), and whether the handler's own response stays
// as written once it has passed the request on (effect).

// responseMembers are the names Express 4.21 and 5.1 and Node's
// ServerResponse put on a response: writing one may change what the
// handler sends; writing any other name stores a value.
var responseMembers = wordSet(`addListener addTrailers app append appendHeader assignSocket attachment chunkedEncoding clearCookie connection constructor contentType cookie cork destroy detachSocket download emit end flushHeaders format get getHeader getHeaderNames getHeaders getRawHeaderNames hasHeader header headersSent json jsonp links location off on once pipe prependListener prependOnceListener redirect removeAllListeners removeHeader removeListener render req send sendDate sendFile sendStatus sendfile set setHeader setHeaders setTimeout shouldKeepAlive socket status statusCode statusMessage strictContentLength type uncork useChunkedEncodingByDefault vary write writeContinue writeEarlyHints writeHead writeHeader writeInformation writeProcessing`)

func wordSet(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.Fields(s) {
		out[w] = true
	}
	return out
}

// derefAll is resolver.deref that also steps into a CommonJS module of
// the repository (`const { requireKey } = require('./auth')`,
// `require('./auth').requireKey`, `require('./auth')`): the expression
// the module exports, in its own file.
func (l *shapeLinker) derefAll(file string, scope int, e facts.RouteExpr, depth int) (string, int, facts.RouteExpr) {
	if e.Offset == 0 || depth > 0 {
		return l.derefModules(file, scope, e, depth)
	}
	// Middleware is read again for every route it runs before.
	key := exprKey{file, scope, e.Offset, e.Kind, e.Text}
	if v, ok := l.derefs[key]; ok {
		return v.file, v.scope, v.expr
	}
	f, s, d := l.derefModules(file, scope, e, depth)
	if l.derefs == nil {
		l.derefs = map[exprKey]derefValue{}
	}
	l.derefs[key] = derefValue{f, s, d}
	return f, s, d
}

type exprKey struct {
	file       string
	scope      int
	offset     int
	kind, text string
}

type derefValue struct {
	file  string
	scope int
	expr  facts.RouteExpr
}

// resolve is resolver.resolve, remembered per expression.
func (l *shapeLinker) resolve(file string, scope int, e facts.RouteExpr) value {
	if e.Offset == 0 {
		return l.r.resolve(file, scope, e, 0, nil)
	}
	key := exprKey{file, scope, e.Offset, e.Kind, e.Text}
	if v, ok := l.values[key]; ok {
		return v
	}
	v := l.r.resolve(file, scope, e, 0, nil)
	if l.values == nil {
		l.values = map[exprKey]value{}
	}
	l.values[key] = v
	return v
}

func (l *shapeLinker) derefModules(file string, scope int, e facts.RouteExpr, depth int) (string, int, facts.RouteExpr) {
	f, s, d := l.r.deref(file, scope, e, 0)
	if depth > maxDerefDepth {
		return f, s, d
	}
	if d.Kind == "identifier" {
		// `const { list } = createHandlers(deps)`.
		if b, at, ok := l.r.binding(f, s, d.Name); ok && b.FromCall > 0 {
			for _, c := range l.r.files[f].Routes.Clients {
				if x := c.Expression; x.Kind == "call_expression" && x.Offset == b.FromCall {
					return f, at, facts.RouteExpr{Kind: "member_expression", Name: b.FromKey, Text: whitespace(x.Text) + "." + b.FromKey, Object: &x, Offset: d.Offset}
				}
			}
		}
	}
	member := ""
	call := d
	if d.Kind == "member_expression" && d.Object != nil {
		// deref stops at a member of anything but an object literal.
		of, os, o := l.r.deref(f, s, *d.Object, 0)
		member, call = d.Name, o
		if o.Kind != "call_expression" {
			return f, s, d
		}
		f, s = of, os
	}
	exports, ok := l.exports(f, s, call)
	if !ok {
		return l.r.deref(file, scope, e, 0)
	}
	target, module := exports.file, exports.data.Module
	switch {
	case member == "" && module != nil && module.Kind != "object":
		// The module value, also with members written onto it.
		return l.derefAll(target, exports.data.Scope, *module, depth+1)
	case member == "":
	case module == nil || exports.data.Mixed:
		if v, ok := exports.data.Members[member]; ok {
			return l.derefAll(target, exports.data.Scope, v, depth+1)
		}
	case module.Kind == "object":
		if v, ok := module.Properties()[member]; ok && (!module.Spread() || exContains(exports.data.Settled, member)) {
			return l.derefAll(target, exports.data.Scope, v, depth+1)
		}
	case module.Kind == "identifier":
		return l.derefAll(target, exports.data.Scope, facts.RouteExpr{Kind: "member_expression", Name: member, Text: module.Text + "." + member, Object: module}, depth+1)
	}
	return l.r.deref(file, scope, e, 0)
}

type commonJSExports struct {
	file string
	data *facts.CommonJSExports
}

// exports reads `require("...")` of a repository file with exports the
// route payload read.
func (l *shapeLinker) exports(file string, scope int, call facts.RouteExpr) (commonJSExports, bool) {
	if call.Kind != "call_expression" || call.Object == nil || call.Object.Kind != "identifier" || call.Object.Name != "require" || len(call.Args) != 1 || call.Args[0].Kind != "literal" {
		return commonJSExports{}, false
	}
	if _, _, shadowed := l.r.binding(file, scope, "require"); shadowed {
		return commonJSExports{}, false
	}
	target, local := l.r.requiredFile(file, call.Args[0].Name, call.Offset)
	if !local || target == "" {
		return commonJSExports{}, false
	}
	data := l.r.files[target].Routes
	if data == nil || data.CommonJS == nil || data.CommonJS.Unread {
		return commonJSExports{}, false
	}
	return commonJSExports{target, data.CommonJS}, true
}

// function resolves an expression to one proven function (row SH-E39):
// an inline function, a name or member of an object literal bound to one,
// an import or a CommonJS export, or the one function a proven factory
// returns. label names an inline function.
func (b *shapeBuilder) function(file string, scope int, e facts.RouteExpr, label string, line int) (fnRef, string) {
	f, s, d := b.l.derefAll(file, scope, e, 0)
	switch d.Kind {
	case "arrow_function", "function_expression":
		return b.register(b.l.byOffsetRef(f, d.Offset, label, line)), ""
	case "identifier", "member_expression":
		if t, ok := b.required(f, d); ok {
			return t, ""
		}
		if t, stop, _ := b.target(fnRef{file: f, scope: s}, facts.ShapeEvent{Callee: shapeCallee(d)}); stop == "" {
			return t, ""
		}
		if t, ok := b.factoryMember(f, s, d, label, line); ok {
			return t, ""
		}
		return fnRef{}, "is not a proven function"
	case "call_expression":
		if d.Object == nil {
			return fnRef{}, "is not a proven function"
		}
		if t, ok := b.throughWrapper(f, s, d, label, line); ok {
			return t, ""
		}
		t, why := b.function(f, s, *d.Object, label, line)
		if why == "" && t.fn != nil && t.fn.ReturnCall != nil && !t.fn.Async && b.delegated < maxDerefDepth && !localRoot(t, *t.fn.ReturnCall.Object) {
			b.delegated++
			defer func() { b.delegated-- }()
			return b.function(t.file, t.scope, t.fn.ReturnCall.RouteExpr(), label, line)
		}
		if why != "" || t.fn == nil || t.fn.ReturnFn == 0 || t.fn.Async {
			return fnRef{}, "is a call whose returned function is not proven"
		}
		b.tag("SH-E48")
		return b.register(b.l.byOffsetRef(t.file, t.fn.ReturnFn, label, line)), ""
	}
	return fnRef{}, "is not a proven function"
}

// required resolves `require('pkg').name`, what a name destructured from a
// package of the workspace stands for, through the module resolver.
func (b *shapeBuilder) required(file string, e facts.RouteExpr) (fnRef, bool) {
	if e.Kind != "member_expression" || !requireForm(e) || e.Object == nil || e.Object.Kind != "call_expression" || len(e.Object.Args) == 0 || e.Object.Args[0].Kind != "literal" {
		return fnRef{}, false
	}
	modules := b.l.modules()
	x := modules.RequireBinding(file, typescript.Import{Module: e.Object.Args[0].Name, Span: contract.Span{StartLine: modules.LineAt(file, e.Object.Offset)}}, e.Name)
	if x.External || x.Ambiguous || x.Identity == "" {
		return fnRef{}, false
	}
	t, stop, _ := b.identityTarget(x.Identity)
	return t, stop == ""
}

// factoryMember resolves a member of what a call of a proven factory
// returns (`const x = createX(deps)`, `x.list`), when the factory's only
// return is an object literal that binds the name to one of its own
// functions (row SH-E48). A member the file writes itself is not one.
func (b *shapeBuilder) factoryMember(file string, scope int, e facts.RouteExpr, label string, line int) (fnRef, bool) {
	if e.Kind != "member_expression" || e.Object == nil {
		return fnRef{}, false
	}
	f, s, call := b.l.derefAll(file, scope, *e.Object, 0)
	if call.Kind != "call_expression" || call.Object == nil || e.Object.Kind == "identifier" && b.l.listChanged(file, e.Object.Name) {
		return fnRef{}, false
	}
	t, why := b.function(f, s, *call.Object, label, line)
	if why != "" || t.fn == nil || t.fn.Async {
		return fnRef{}, false
	}
	at, ok := t.fn.ReturnMembers[e.Name]
	if !ok {
		return fnRef{}, false
	}
	b.tag("SH-E48")
	return b.register(b.l.byOffsetRef(t.file, at, label, line)), true
}

// middlewareLabel names a middleware expression for its items.
func middlewareLabel(e facts.RouteExpr) string {
	switch e.Kind {
	case "arrow_function", "function_expression":
		return "<inline middleware>"
	case "call_expression":
		if e.Object != nil && (e.Object.Kind == "identifier" || e.Object.Kind == "member_expression") {
			if name := whitespace(e.Text); len(name) <= 60 {
				return name
			}
			return whitespace(e.Object.Text) + "(...)"
		}
	}
	if name := whitespace(e.Text); name != "" && len(name) <= 80 {
		return name
	}
	return "<" + e.Kind + ">"
}

// testsRequestLine is the condition of the items of a middleware that
// reads the request's method or path itself (row SH-E42).
const testsRequestLine = "it may depend on the request's method or path"

// middlewareReading is what one repository middleware reads and sends,
// read once per function and shared by every route it runs before.
type middlewareReading struct {
	// skipped marks a function of length 4 or more: Express never calls
	// it for a request without an error.
	skipped bool
	// effect is what it does to the response.
	effect effect
	params map[string][]routeshape.Param
	body   []routeshape.Content
	// responses are its sends; responseGaps says a send was not read and
	// errors that it throws or passes an error on.
	responses    []routeshape.Response
	responseGaps bool
	errors       bool
	// open names the request sections not read to the end.
	open map[string]bool
	// tests says a branch may depend on the request's method or path.
	tests bool
	// written names, per section, the fields it sets without having read
	// them before; replaced the sections whose value it replaces.
	written  map[string][]string
	replaced map[string]bool
	libs     []*libraryUse
	// files are those it was read from (shapeLinker.touched).
	files map[string]bool
}

var shapeRequestSections = []string{routeshape.SectionQuery, routeshape.SectionHeader, routeshape.SectionCookie, routeshape.SectionBody}

// readMiddleware reads a proven middleware function; param says that it
// is a callback of router.param, which receives the value and its name
// after next.
func (l *shapeLinker) readMiddleware(ref fnRef, param bool) *middlewareReading {
	key := fmt.Sprintf("%s\x00%d\x00%s", ref.file, ref.step.Line, ref.step.Function)
	if ref.fn != nil {
		key = fmt.Sprintf("%s\x00%d", ref.file, ref.fn.Offset)
	}
	if param {
		key += "\x00param"
	}
	if ref.plain {
		key += "\x00plain"
	}
	if ref.wraps != nil {
		key += fmt.Sprintf("\x00%s\x00%d\x00%s", ref.wraps.file, ref.wraps.step.Line, ref.wraps.step.Function)
		if ref.wraps.fn != nil {
			key += fmt.Sprintf("\x00%d", ref.wraps.fn.Offset)
		}
	}
	if r, ok := l.readings[key]; ok {
		for f := range r.files {
			l.touch(f)
		}
		return r
	}
	if l.readings == nil {
		l.readings = map[string]*middlewareReading{}
	}
	r := &middlewareReading{params: map[string][]routeshape.Param{}, open: map[string]bool{}, written: map[string][]string{}, replaced: map[string]bool{}}
	l.readings[key] = r
	if l.touched != nil {
		around := l.touched
		l.touched = map[string]bool{ref.file: true}
		defer func() {
			r.files = l.touched
			for f := range r.files {
				around[f] = true
			}
			l.touched = around
		}()
	}
	if ref.fn == nil {
		// A function without recorded syntax uses neither parameter: it
		// passes no request on.
		r.effect.ends = true
		for _, s := range shapeRequestSections {
			r.open[s] = true
		}
		return r
	}
	if !param && !ref.plain && ref.fn.Length() >= 4 {
		r.skipped = true
		return r
	}
	known := middlewareUse{name: "-"}
	info := &routeInfo{node: &contract.Node{File: ref.file}, framework: "express", handler: &ref, libs: map[string]middlewareUse{"cookie-parser": known, "parser": known, "json": known}}
	b := l.builder(info, routeshape.New(l.depth))
	b.mw = true
	b.leaves(ref, 1, 2, 0, &r.effect)
	r.effect.ends = r.effect.ends || !b.passesOn(ref, 2, 0)
	if line := b.through(ref, 0, "res", 0); line.Line > 0 {
		r.effect.changes = append(r.effect.changes, change{at: line})
	}
	if len(r.effect.outside) > 0 {
		r.effect.changes = append(r.effect.changes, r.effect.forms...)
	}
	b.request()
	for _, s := range shapeRequestSections {
		r.open[s] = b.noted[s] > 0
	}
	b.responses()
	s := b.shape
	// A name counts as sent by the client when it is read before the
	// middleware writes it.
	kept := func(section, name string, p routeshape.Provenance) bool {
		if line, ok := b.replacedAt[section]; ok && !(p.File == line.File && p.Line <= line.Line) {
			return false
		}
		line, ok := b.assignedAt[section][name]
		return !ok || p.File == line.File && p.Line <= line.Line
	}
	read := map[string]map[string]bool{}
	for _, sec := range []struct {
		name  string
		items []routeshape.Param
	}{{routeshape.SectionQuery, s.Query.Items}, {routeshape.SectionHeader, s.Header.Items}, {routeshape.SectionCookie, s.Cookie.Items}} {
		read[sec.name] = map[string]bool{}
		for _, p := range sec.items {
			if p.Provenance.Kind == routeshape.ReadInHandler && kept(sec.name, p.Name, p.Provenance) {
				read[sec.name][p.Name] = true
				r.params[sec.name] = append(r.params[sec.name], p)
			}
		}
	}
	read[routeshape.SectionBody] = map[string]bool{}
	for _, c := range s.Body.Items {
		if c.Provenance.Kind != routeshape.ReadInHandler {
			continue
		}
		schema := *c.Schema
		schema.Fields = nil
		for _, f := range c.Schema.Fields {
			if kept(routeshape.SectionBody, f.Name, b.bodyAt[f.Name]) {
				read[routeshape.SectionBody][f.Name] = true
				schema.Fields = append(schema.Fields, f)
			}
		}
		if len(schema.Fields) > 0 {
			c.Schema = &schema
			r.body = append(r.body, c)
		}
	}
	for _, section := range shapeRequestSections {
		r.replaced[section] = b.replaced[section]
		for name := range b.assigned[section] {
			if !read[section][name] {
				r.written[section] = append(r.written[section], name)
			}
		}
	}
	for _, it := range s.Responses.Items {
		if it.Provenance.Kind != routeshape.ReadInHandler {
			continue
		}
		if it.Provenance.Rule == "SH-E25" && len(r.effect.changes) > 0 {
			// Sent without a status by a middleware that also changes the
			// response: it may run after another status was set.
			r.responseGaps = true
			continue
		}
		r.responses = append(r.responses, it)
	}
	if sec := b.gaps[routeshape.SectionResponses]; sec != nil {
		for _, g := range sec.Gaps {
			switch g.Cause {
			case routeshape.CauseErrors:
				r.errors = true
			case routeshape.CausePassesOn:
			default:
				r.responseGaps = true
			}
		}
	}
	r.libs, r.tests = b.bodyLibs, b.tests
	return r
}

// through is where a function that receives the request or the response
// as parameter param, or one it passes it to, reaches the other through
// its member name (`req.res`, `res.req`); line 0 when none does.
func (b *shapeBuilder) through(ref fnRef, param int, name string, depth int) routeshape.Step {
	if ref.wraps != nil {
		return b.through(*ref.wraps, param, name, depth)
	}
	if ref.fn == nil || depth > b.l.depth {
		return routeshape.Step{}
	}
	for _, ev := range ref.fn.Events {
		if ev.Param != param {
			continue
		}
		if len(ev.Path) > 0 && ev.Path[0] == name || len(ev.Path) == 0 && ev.Kind == "keys" && exContains(ev.Keys, name) {
			return routeshape.Step{File: ref.file, Line: ev.Line, Function: ref.step.Function}
		}
		if ev.Kind == "pass" && len(ev.Path) == 0 && !ev.Transformed {
			if t, stop, _ := b.target(ref, ev); stop == "" {
				if at := b.through(t, ev.Arg, name, depth+1); at.Line > 0 {
					return at
				}
			}
		}
	}
	return routeshape.Step{}
}

// beforeRoute is one middleware expression that runs, or may run, before the
// route: where it is registered, and why it may not run ("" when it
// does). param marks a callback of router.param.
type beforeRoute struct {
	file      string
	scope     int
	expr      facts.RouteExpr
	line      int
	condition string
	param     bool
	// only is "effect" or "items" to add that part alone ("" for both).
	only string
}

// responseState is what the middleware read so far may do to a response
// sent after them.
type responseState struct {
	assumed                 int
	changing, statusChanged bool
}

func (b *shapeBuilder) stateNow() responseState {
	return responseState{assumed: len(b.info.assumed), changing: len(b.info.changing) > 0 || b.info.above, statusChanged: b.info.statusChanged}
}

// addBefore reads one middleware (rows SH-E38..SH-E43): it adds its names
// and responses to the route, and what it does to the handler's response
// to the route's.
func (b *shapeBuilder) addBefore(m beforeRoute) {
	step := routeshape.Step{File: m.file, Line: m.line, Function: middlewareLabel(m.expr)}
	b.at = b.stateNow()
	switch m.only {
	case "effect":
		if b.states == nil {
			b.states = map[routeshape.Step]responseState{}
		}
		b.states[step] = b.at
	case "items":
		if at, ok := b.states[step]; ok {
			b.at = at
		}
	}
	b.only = m.only
	unread := func() {
		b.openBefore()
		b.applyEffect(step, m.condition, &effect{changes: []change{{at: step}}})
	}
	if m.expr.Kind == "spread_element" {
		// `...list`: its elements run in place.
		if m.expr.Object == nil {
			unread()
			return
		}
		m.expr = *m.expr.Object
		if _, _, d := b.l.derefAll(m.file, m.scope, m.expr, 0); d.Kind != "array" {
			unread()
			return
		}
	}
	if f, s, d := b.l.derefAll(m.file, m.scope, m.expr, 0); d.Kind == "array" {
		// A list of middleware: each in order.
		if len(d.Args) == 0 && whitespace(d.Text) != "[]" || b.l.changedList(m.file, m.expr, f, d) {
			unread()
			return
		}
		for _, e := range d.Args {
			b.addBefore(beforeRoute{file: f, scope: s, expr: e, line: m.line, condition: m.condition, param: m.param, only: m.only})
		}
		return
	}
	if use := b.l.library(m.file, m.scope, m.expr, b); use != nil {
		if m.only != "effect" {
			b.addLibrary(use, step, m.condition)
		}
		e := &effect{ends: use.ends}
		if use.why != "" {
			e.changes = []change{{at: step}}
		}
		b.applyEffect(step, m.condition, e)
		return
	}
	if module := b.classify(m.file, m.scope, m.expr, m.line, m.condition == "" && m.only != "effect"); module != "" {
		if reads, ok := parserReads[module]; ok {
			b.openSections(reads)
		} else {
			b.openBefore()
		}
		return
	}
	ref, why := b.function(m.file, m.scope, m.expr, step.Function, m.line)
	if why != "" {
		if several := b.severalFunctions(m, step.Function); several != nil {
			// A factory that returns one of several functions.
			condition := m.condition
			if condition == "" {
				condition = returnsOneOf(step.Function)
			}
			for _, ref := range several {
				b.addFunction(ref, m, step, condition)
			}
			return
		}
		e := &effect{}
		if b.outside(m.file, m.scope, m.expr, e) {
			// Middleware of a package outside the repository (SH-V1).
			b.openBefore()
			e.outside = append(e.outside, step)
			e.changes = append(e.changes, e.forms...)
			b.gapNames = appendStep(b.gapNames, step)
			b.applyEffect(step, m.condition, e)
			return
		}
		unread()
		return
	}
	b.addFunction(ref, m, step, m.condition)
}

// returnsOneOf is the condition of middleware whose factory returns one of
// several functions: `pick(on)`, or a name bound to such a call.
func returnsOneOf(name string) string {
	if strings.HasSuffix(name, ")") {
		return name + " may return a different middleware"
	}
	return name + " may be a different middleware"
}

func (b *shapeBuilder) addFunction(ref fnRef, m beforeRoute, step routeshape.Step, condition string) {
	r := b.l.readMiddleware(ref, m.param)
	if r.skipped {
		return
	}
	if m.only != "effect" {
		b.merge(r, step, condition)
	}
	b.applyEffect(step, condition, &r.effect)
}

// severalFunctions are the functions a proven factory's returns give when
// they give several.
func (b *shapeBuilder) severalFunctions(m beforeRoute, label string) []fnRef {
	f, s, d := b.l.derefAll(m.file, m.scope, m.expr, 0)
	if d.Kind != "call_expression" || d.Object == nil {
		return nil
	}
	t, why := b.function(f, s, *d.Object, label, m.line)
	if why != "" || t.fn == nil || t.fn.Async {
		return nil
	}
	var out []fnRef
	for _, at := range t.fn.ReturnFns {
		out = append(out, b.l.byOffsetRef(t.file, at, label, m.line))
	}
	return out
}

// applyEffect adds what the middleware registered at step does to the
// handler's response to the route: it may change it, no request reaches
// the handler, or it is assumed to leave it as it is (row SH-V1).
func (b *shapeBuilder) applyEffect(step routeshape.Step, condition string, e *effect) {
	if b.only == "items" {
		return
	}
	info := b.info
	if e.ends && condition == "" {
		info.closed = append(info.closed, step)
		return
	}
	switch {
	case len(e.changes) > 0 || e.ends:
		info.changing = append(info.changing, step)
		for _, c := range e.changes {
			info.changes = append(info.changes, routeshape.Step{File: c.at.File, Line: c.at.Line, Function: step.Function})
			info.statusChanged = info.statusChanged || c.status
		}
		if len(e.changes) == 0 {
			// It never passes a request on, but may not run: the handler
			// answers as written when it does not.
			info.changes = append(info.changes, step)
		}
	case len(e.outside) > 0:
		b.tag("SH-V1")
		info.assumed = append(info.assumed, step)
	}
}

// changedList reports that the list an expression of file names, written
// at d in the file at, is changed after its declaration.
func (l *shapeLinker) changedList(file string, e facts.RouteExpr, at string, d facts.RouteExpr) bool {
	if (e.Kind == "identifier" || e.Kind == "member_expression") && l.listChanged(file, e.Name) {
		return true
	}
	data := l.r.files[at].Routes
	if data == nil {
		return false
	}
	for _, scope := range data.Scopes {
		for name, b := range scope.Bindings {
			if b.Value.Kind == d.Kind && b.Value.Offset == d.Offset && l.listChanged(at, name) {
				return true
			}
		}
	}
	return false
}

// parserReads are the sections the libraries of classify show names of.
// A body parser reads the Content-Type header and the body as a whole,
// never a name of it.
var parserReads = map[string][]string{
	"morgan": {routeshape.SectionQuery, routeshape.SectionHeader}, "compression": {routeshape.SectionHeader}, "cors": {routeshape.SectionHeader}, "helmet": nil,
	"express": {routeshape.SectionHeader}, "body-parser": {routeshape.SectionHeader}, "cookie-parser": {routeshape.SectionHeader, routeshape.SectionCookie},
}

// openBefore records a middleware none of whose reads are known.
func (b *shapeBuilder) openBefore() { b.openSections(shapeRequestSections) }

func (b *shapeBuilder) openSections(sections []string) {
	for _, s := range sections {
		b.beforeOpen[s] = true
	}
}

// addLibrary adds the statuses a library of the table answers with
// itself (row SH-E38).
func (b *shapeBuilder) addLibrary(use *libraryUse, step routeshape.Step, condition string) {
	b.tag("SH-E38")
	b.openSections(use.row.Reads)
	if use.why != "" {
		b.openBefore()
	}
	for _, st := range use.statuses {
		if b.at.statusChanged {
			break
		}
		p := b.prov("SH-E38", routeshape.ReadInMiddleware, step.File, step.Line, []routeshape.Step{step})
		p.Condition = condition
		b.addMiddlewareResponse(routeshape.Response{Status: st, Provenance: p})
	}
	if use.row.Effect == libAnswers && len(use.statuses) == 0 {
		b.gapNames = appendStep(b.gapNames, step)
	}
}

// merge adds a repository middleware's names (row SH-E40) and responses
// (row SH-E41) to the route, conditional ones marked (SH-E42), and
// records what it writes on the request (SH-E43).
func (b *shapeBuilder) merge(r *middlewareReading, step routeshape.Step, condition string) {
	b.tag("SH-E39")
	if r.tests {
		// An answer to OPTIONS, or to one path, is none of this route's.
		if condition != "" {
			condition += "; "
		}
		condition += testsRequestLine
	}
	prov := func(p routeshape.Provenance, rule string) routeshape.Provenance {
		out := b.prov(rule, routeshape.ReadInMiddleware, p.File, p.Line, append([]routeshape.Step{step}, p.Chain...))
		out.Condition = condition
		if condition != "" {
			b.tag("SH-E42")
		}
		return out
	}
	for _, section := range shapeRequestSections[:3] {
		if section == routeshape.SectionCookie && len(r.params[section]) > 0 && b.info.libs["cookie-parser"].name == "" {
			b.tag("SH-E9")
			b.cookieUnproven = true
			b.openSections([]string{section})
			continue
		}
		for _, p := range r.params[section] {
			b.param(section, p.Name, prov(p.Provenance, "SH-E40"))
		}
	}
	for _, c := range r.body {
		c.Provenance = prov(c.Provenance, "SH-E40")
		if !b.sameMiddleware(c.Provenance, routeshape.SectionBody, "", nil) {
			b.shape.Body.Items = append(b.shape.Body.Items, c)
		}
	}
	for _, it := range r.responses {
		it.Provenance = prov(it.Provenance, "SH-E41")
		if b.at.statusChanged {
			continue
		}
		if b.at.changing {
			it.ContentType, it.Schema = nil, nil
		}
		b.addMiddlewareResponse(it)
	}
	for _, use := range r.libs {
		b.addLibrary(use, routeshape.Step{File: step.File, Line: step.Line, Function: step.Function}, condition)
	}
	if r.responseGaps {
		b.gapNames = appendStep(b.gapNames, step)
	}
	if r.errors {
		b.errorNames = appendStep(b.errorNames, step)
	}
	for _, s := range shapeRequestSections {
		if r.open[s] {
			b.openSections([]string{s})
			b.openNames[s] = appendStep(b.openNames[s], step)
		}
		if r.replaced[s] {
			b.tag("SH-E43")
			b.openSections([]string{s})
			b.replacedNames[s] = appendStep(b.replacedNames[s], step)
		}
		for _, name := range r.written[s] {
			b.tag("SH-E43")
			if b.assigned[s] == nil {
				b.assigned[s] = map[string]bool{}
			}
			b.assigned[s][name] = true
		}
	}
}

func appendStep(list []routeshape.Step, s routeshape.Step) []routeshape.Step {
	for _, x := range list {
		if x == s {
			return list
		}
	}
	return append(list, s)
}

// rest marks an item that rests on the first n middleware assumed to leave
// the response as it is (row SH-V1); a response that other middleware may
// change is its status alone, as written. Assumes holds their number until
// assumptions writes them.
func (b *shapeBuilder) rest(p *routeshape.Provenance, n int) {
	if n > 0 {
		p.Confidence = routeshape.AssumptionConfidence
		p.Assumes = []string{strconv.Itoa(n)}
	}
}

// assumptions states the assumptions the responses rest on, one per set
// of middleware, the largest set first (row SH-V1).
func (b *shapeBuilder) assumptions() {
	s := b.shape
	ids := map[int]string{}
	for n := len(b.info.assumed); n > 0; n-- {
		for i := range s.Responses.Items {
			p := &s.Responses.Items[i].Provenance
			if len(p.Assumes) != 1 || p.Assumes[0] != strconv.Itoa(n) {
				continue
			}
			if ids[n] == "" {
				id := routeshape.AssumptionRuleMiddleware
				if len(s.Assumptions) > 0 {
					id += "." + strconv.Itoa(len(s.Assumptions)+1)
				}
				ids[n] = id
				middleware := append([]routeshape.Step(nil), b.info.assumed[:n]...)
				s.Assumptions = append(s.Assumptions, routeshape.Assumption{ID: id, Rule: routeshape.AssumptionRuleMiddleware, Text: routeshape.MiddlewareAssumption(middleware), Middleware: middleware})
			}
			p.Assumes = []string{ids[n]}
		}
	}
}

func appendOnce(list []string, s string) []string {
	if exContains(list, s) {
		return list
	}
	return append(list, s)
}

// sameMiddleware reports an item already there from the same middleware
// registration (one mounted on several levels of a chain).
func (b *shapeBuilder) sameMiddleware(p routeshape.Provenance, section, status string, ct *string) bool {
	same := func(o routeshape.Provenance) bool {
		return o.Kind == routeshape.ReadInMiddleware && len(o.Chain) > 0 && o.Chain[0] == p.Chain[0]
	}
	// The same line, reached through a registration that may not run,
	// adds nothing to one already there.
	again := func(o routeshape.Provenance) bool {
		return p.Condition != "" && o.Kind == routeshape.ReadInMiddleware && o.File == p.File && o.Line == p.Line
	}
	if section == routeshape.SectionBody {
		for _, o := range b.shape.Body.Items {
			if same(o.Provenance) || again(o.Provenance) {
				return true
			}
		}
		return false
	}
	for _, o := range b.shape.Responses.Items {
		if o.Status == status && (same(o.Provenance) && sameString(o.ContentType, ct) || again(o.Provenance)) {
			return true
		}
	}
	return false
}

func (b *shapeBuilder) addMiddlewareResponse(r routeshape.Response) {
	if !b.at.changing {
		b.rest(&r.Provenance, b.at.assumed)
	}
	if !b.sameMiddleware(r.Provenance, routeshape.SectionResponses, r.Status, r.ContentType) {
		b.shape.Responses.Items = append(b.shape.Responses.Items, r)
	}
}

// bodyLibrary is the library middleware a function calls itself with the
// request and the response
// (`passport.authenticate('jwt', ...)(req, res, next)`), nil when the
// callee is none.
func (b *shapeBuilder) bodyLibrary(ref fnRef, ev facts.ShapeEvent) *libraryUse {
	if ev.Callee == nil || ev.Callee.Kind != "call_expression" && ev.Callee.Kind != "identifier" || ref.fn == nil {
		return nil
	}
	root := ev.Callee
	for root.Object != nil {
		root = root.Object
	}
	for _, name := range ref.fn.Locals {
		if name == root.Name {
			return nil
		}
	}
	for _, p := range ref.fn.Params {
		if p.Name == root.Name {
			return nil
		}
	}
	use := b.l.library(ref.file, ref.scope, ev.Callee.RouteExpr(), b)
	if use == nil {
		return nil
	}
	if ev.Callee.Kind == "call_expression" {
		if a := ev.Callee.Args; len(a) > 1 && use.row.Callback && (a[len(a)-1].Kind == "arrow_function" || a[len(a)-1].Kind == "function_expression") {
			// The library calls the callback instead of answering; the
			// callback is part of this function and read with it.
			c := *use
			row := *use.row
			row.Effect = libPasses
			c.row, c.why, c.ends, c.statuses = &row, "", false, nil
			return &c
		}
	}
	return use
}
