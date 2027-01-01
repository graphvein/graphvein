package server

import (
	"context"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/helpkind"
	"github.com/graphvein/graphvein/internal/index"
	"github.com/graphvein/graphvein/internal/indexrun"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/secretclass"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/testscope"
)

// This file reads the project's own request functions for the client wrapper
// questions (rows HR-24 to HR-26 and HR-48 to HR-50 of
// docs/contract/claims/help-read-more.md, ADR 0136): which parameter a
// function takes the path from, what its callers write there, and the list of
// functions "Add a helper" chooses from. It reads the syntax the index run
// kept (index.StoredFacts); nothing here is a claim about the program, only
// what a question shows.

const helpersPath = "/api/v0/helpers"

const (
	// helperSteps bounds the constants and functions followed from a
	// request's address to a parameter.
	helperSteps = 4
	// helperFollow bounds the functions between a parameter and the request
	// that sends it.
	helperFollow = 5
	// helperFiles bounds the files of callers read for one function.
	helperFiles = 12
	// helperListFiles bounds the files read for the list of functions.
	helperListFiles = 5000
	// helperPositions bounds the places of the path a question offers.
	helperPositions = 3
	helpersDefault  = 20
	helpersMaxLimit = 100
)

// helperPosition is a place a function may take the path from: a parameter,
// a property of it, or an attribute when the function is a component.
type helperPosition struct {
	argument int
	key      string
}

func (p helperPosition) String() string { return strconv.Itoa(p.argument) + "." + p.key }

// helperSite is a place that calls a function or shows a component.
type helperSite struct {
	file      string
	span      contract.Span
	component bool
}

// helperCaller is a site with the path it writes at a position.
type helperCaller struct {
	site helperSite
	text string
}

// helperView is a function as the questions show it.
type helperView struct {
	fn        contract.Node
	export    string
	params    []facts.ClientParameter
	sites     []helperSite
	component bool
	// call is the request the function sends, nil when none is found.
	call *contract.Node
	// positions are the places of the path, the likeliest first.
	positions []helperPosition
	// method is the method the requests are sent with, prefix the text in
	// front of the path and prefixAt its place, all as far as they are proven;
	// seen says what is there where they are not.
	method   reachMethod
	prefix   string
	prefixAt *helpkind.Evidence
	seen     []string
	// options are the arguments some caller gives a method in.
	options map[int]bool
	// callers write a path at a position; reads are those of them whose path
	// the next index run reads as written.
	callers map[helperPosition][]helperCaller
	reads   map[helperPosition]map[helperSite]string
}

// storedFacts is the kept syntax of a file, nil when the file changed or the
// store has none.
func (d *helpData) storedFacts(rd *reader, file string) *typescript.Facts {
	if f, ok := d.syntax[file]; ok {
		return f
	}
	if d.syntax == nil {
		d.syntax = map[string]*typescript.Facts{}
		d.records = map[string]contract.File{}
		for _, f := range d.files {
			d.records[f.Path] = f
		}
	}
	var out *typescript.Facts
	if r := d.read.read(file); r.state == "" && contract.ContentHash(r.data) == d.hashes[file] {
		f, err := index.StoredFacts(rd.ctx, rd.s, rd.repo, d.records[file], r.data, indexrun.DefaultMaxFileSize)
		if err == nil && f != nil && f.Routes != nil {
			out = f
		}
	}
	d.syntax[file] = out
	return out
}

// exportName is the name a file exports a function under, "" for none: its
// own name first, else another one, else default.
func exportName(f *typescript.Facts, fn contract.Node) string {
	var names []string
	for name, target := range f.Exports {
		if target == fn.Identity || target == "local:"+fn.QualifiedName {
			names = append(names, name)
		}
	}
	for name, target := range f.Routes.Exports {
		// `export default useQuery` names the function it exports.
		if target == fn.QualifiedName && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	if slices.Contains(names, fn.Name) {
		return fn.Name
	}
	for _, n := range names {
		if n != "default" {
			return n
		}
	}
	if len(names) > 0 {
		return names[0]
	}
	return ""
}

// lookup finds a name from a URL scope outwards.
func lookup(r *facts.RouteFacts, scope int, name string) (facts.RouteBinding, int, bool) {
	for scope >= 0 && scope < len(r.URLScopes) {
		if b, ok := r.URLScopes[scope].Bindings[name]; ok {
			return b, scope, true
		}
		if scope == 0 {
			break
		}
		scope = r.URLScopes[scope].Parent
	}
	return facts.RouteBinding{}, 0, false
}

// parameterNamed is the place a name of a parameter list stands for.
func parameterNamed(params []facts.ClientParameter, name string) (helperPosition, bool) {
	for i, p := range params {
		if p.Name == name && name != "" {
			return helperPosition{argument: i}, true
		}
		if p.Pattern == nil {
			continue
		}
		for _, q := range p.Pattern.Properties {
			if q.Name == name {
				return helperPosition{i, q.Key}, true
			}
		}
	}
	return helperPosition{}, false
}

// readsFrom lists the parameters an expression reads, in the order they are
// written, through constants of the function. A text with a ? ends an address:
// what follows is the query.
func readsFrom(r *facts.RouteFacts, params []facts.ClientParameter, scope int, e facts.RouteExpr, steps int) []helperPosition {
	if steps == 0 {
		return nil
	}
	var out []helperPosition
	add := func(list []helperPosition) {
		for _, p := range list {
			if !slices.Contains(out, p) {
				out = append(out, p)
			}
		}
	}
	switch e.Kind {
	case "identifier":
		b, at, bound := lookup(r, scope, e.Name)
		if bound {
			switch {
			case b.Evaluation != nil && b.Evaluation.Constant && b.Evaluation.Value.Kind != "":
				return readsFrom(r, params, at, b.Evaluation.Value, steps-1)
			case b.Pattern != nil:
				return entryReadFrom(r, params, at, b.Pattern.Source, b.Pattern.Key, steps-1)
			case b.Entry != nil && !b.Entry.Rest:
				return entryReadFrom(r, params, at, b.Entry.Source, b.Entry.Key, steps-1)
			case at == 0:
				return nil
			}
		}
		if p, ok := parameterNamed(params, e.Name); ok {
			return []helperPosition{p}
		}
	case "member_expression":
		if e.Object != nil {
			return entryReadFrom(r, params, scope, *e.Object, e.Name, steps)
		}
	case "template_string", "binary_expression", "ternary_expression", "parenthesized_expression", "await_expression":
		for _, p := range e.Parts() {
			if p.Kind == "literal" && strings.Contains(p.Name, "?") {
				break
			}
			add(readsFrom(r, params, scope, p, steps))
		}
	case "call_expression", "new_expression":
		if e.Object != nil && e.Object.Kind == "member_expression" && e.Object.Object != nil {
			add(readsFrom(r, params, scope, *e.Object.Object, steps))
		}
		for _, a := range e.Args {
			add(readsFrom(r, params, scope, a, steps))
		}
	case "object":
		keys := make([]string, 0, len(e.Properties()))
		for k := range e.Properties() {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			add(readsFrom(r, params, scope, e.Properties()[k], steps))
		}
	}
	return out
}

// entryReadFrom is readsFrom for a property of an object: of a parameter it
// is that property.
func entryReadFrom(r *facts.RouteFacts, params []facts.ClientParameter, scope int, object facts.RouteExpr, key string, steps int) []helperPosition {
	if steps <= 0 {
		return nil
	}
	if object.Kind == "object" {
		return readsFrom(r, params, scope, entryOf(object, key), steps)
	}
	if object.Kind == "binary_expression" && len(object.Parts()) == 2 {
		// `options || {}`
		object = object.Parts()[0]
	}
	if object.Kind != "identifier" {
		return nil
	}
	if b, at, bound := lookup(r, scope, object.Name); bound && b.Evaluation != nil && b.Evaluation.Constant && b.Evaluation.Value.Kind != "" {
		return entryReadFrom(r, params, at, b.Evaluation.Value, key, steps-1)
	}
	p, ok := parameterNamed(params, object.Name)
	if !ok || p.key != "" {
		return nil
	}
	return []helperPosition{{p.argument, key}}
}

// returned is what a function of the file returns, when a call names it and it
// has one return: the function's parameters, its scope and the expression.
func returned(r *facts.RouteFacts, scope int, call facts.RouteExpr) ([]facts.ClientParameter, int, facts.RouteExpr, bool) {
	if call.Object == nil || call.Object.Kind != "identifier" {
		return nil, 0, facts.RouteExpr{}, false
	}
	b, _, ok := lookup(r, scope, call.Object.Name)
	if !ok || b.Evaluation == nil || b.Evaluation.Helper == nil {
		return nil, 0, facts.RouteExpr{}, false
	}
	h := b.Evaluation.Helper
	body := h.Body
	if h.Destructuring != nil {
		body = h.Destructuring.Body
	}
	if len(body) == 0 || body[len(body)-1].Kind != "return_statement" || slices.ContainsFunc(body[:len(body)-1], func(s facts.URLStatement) bool { return s.Kind != "declaration" }) {
		// A condition or a write before the return may give another value.
		return nil, 0, facts.RouteExpr{}, false
	}
	// The names of the body are bound in its block, the first scope inside.
	at := h.Scope
	for i := at + 1; i < len(r.URLScopes); i++ {
		if r.URLScopes[i].Parent == h.Scope && !r.URLScopes[i].Function {
			at = i
			break
		}
	}
	return r.Parameters[h.Identity], at, body[len(body)-1].Expression, true
}

// address is the expression a request sends to: its first argument, or the
// url of a configuration object.
func address(e facts.RouteExpr) (facts.RouteExpr, bool) {
	if len(e.Args) == 0 {
		return facts.RouteExpr{}, false
	}
	a := e.Args[0]
	if a.Kind == "object" {
		a = a.Properties()["url"]
	}
	return a, a.Kind != ""
}

// siteOf finds the call or element at a span.
func siteOf(r *facts.RouteFacts, s helperSite) (facts.ClientCall, bool) {
	list := r.Clients
	if s.component {
		list = r.Elements
	}
	i := slices.IndexFunc(list, func(c facts.ClientCall) bool { return c.Span == s.span })
	if i < 0 {
		return facts.ClientCall{}, false
	}
	return list[i], true
}

// written is the path an expression writes, with {name} for what is not
// text; ok says that it starts with a written path.
func written(r *facts.RouteFacts, scope int, e facts.RouteExpr, steps int) (text string, ok bool) {
	if steps == 0 {
		return "", false
	}
	switch e.Kind {
	case "literal":
		return e.Name, writesAPath(e.Name)
	case "identifier":
		if b, at, bound := lookup(r, scope, e.Name); bound && b.Evaluation != nil && b.Evaluation.Constant && b.Evaluation.Value.Kind != "" {
			return written(r, at, b.Evaluation.Value, steps-1)
		}
	case "ternary_expression":
		for _, p := range e.Parts()[min(1, len(e.Parts())):] {
			if text, ok = written(r, scope, p, steps); ok {
				return text, true
			}
		}
	case "template_string", "binary_expression":
		if e.Kind == "binary_expression" && e.Operator() != "+" {
			return "", false
		}
		for i, p := range e.Parts() {
			part, _ := written(r, scope, p, steps)
			if part == "" && p.Kind != "literal" {
				if i == 0 {
					return "", false
				}
				name := p.Name
				if name == "" {
					name = "…"
				}
				part = "{" + name + "}"
			}
			text += part
		}
		return text, writesAPath(text)
	}
	return "", false
}

// writesAPath reports a text that is a path: it starts with a slash, or holds
// one behind a word, and is no whole address.
func writesAPath(text string) bool {
	head, _, slash := strings.Cut(text, "/")
	path, _, _ := strings.Cut(text, "?")
	return slash && strings.Trim(text, "/") != "" && !strings.HasPrefix(text, "//") && !strings.ContainsAny(head, ":. \\") && !strings.ContainsAny(path, "+= <>\"\n")
}

// shownPath is a path as a question may show it: without its query, and with
// {redacted} for a segment the secret classifier withholds (row HR-8).
func shownPath(text string) string {
	text, _, _ = strings.Cut(text, "?")
	parts := strings.Split(text, "/")
	for i, p := range parts {
		if strings.Contains(p, "{") {
			continue
		}
		if _, withheld := secretclass.ClassifyValue("", p); withheld {
			parts[i] = secretclass.Redacted
		}
	}
	return strings.Join(parts, "/")
}

// given is what a site gives at a position. exact is false where the next
// index run reads no such single path: a condition, or an entry that a later
// one may replace.
func (d *helpData) given(rd *reader, s helperSite, p helperPosition) (text string, exact, ok bool) {
	e, f, scope, exact, found := d.argumentAt(rd, s, p)
	if !found {
		return "", false, false
	}
	text, ok = written(f, scope, e, helperSteps)
	return shownPath(text), exact && !chooses(f, scope, e, helperSteps), ok
}

// argumentAt is the expression a site gives at a position; exact is false
// where another entry of the object may replace it.
func (d *helpData) argumentAt(rd *reader, s helperSite, p helperPosition) (e facts.RouteExpr, r *facts.RouteFacts, scope int, exact, ok bool) {
	f := d.storedFacts(rd, s.file)
	if f == nil {
		return e, nil, 0, false, false
	}
	c, found := siteOf(f.Routes, s)
	at := p.argument
	if !found || at >= len(c.Expression.Args) || slices.ContainsFunc(c.Expression.Args[:at+1], func(a facts.RouteExpr) bool { return a.Kind == "spread_element" }) {
		return e, nil, 0, false, false
	}
	e = c.Expression.Args[at]
	if p.key == "" {
		return e, f.Routes, c.URLScope, true, true
	}
	object := e
	for _, k := range object.Keywords() {
		switch {
		case k.Name == p.key:
			e, exact, ok = entryValue(object, k), true, true
		case k.Name == "" || k.Value.Kind == "spread_element":
			exact = false
		}
	}
	return e, f.Routes, c.URLScope, exact, ok
}

// chooses reports an expression with a condition in it, also through
// constants.
func chooses(r *facts.RouteFacts, scope int, e facts.RouteExpr, steps int) bool {
	if e.Kind == "ternary_expression" || e.Kind == "binary_expression" && e.Operator() != "+" {
		return true
	}
	if b, at, ok := lookup(r, scope, e.Name); e.Kind == "identifier" && ok && steps > 0 && b.Evaluation != nil && b.Evaluation.Constant && b.Evaluation.Value.Kind != "" {
		return chooses(r, at, b.Evaluation.Value, steps-1)
	}
	return slices.ContainsFunc(e.Parts(), func(p facts.RouteExpr) bool { return chooses(r, scope, p, steps) })
}

// sitesOf are the places outside tests that call the functions or show them
// as components.
func (d *helpData) sitesOf(rd *reader, ids []string) (map[string][]helperSite, error) {
	out := map[string][]helperSite{}
	for _, kind := range []string{"calls", "renders"} {
		edges, err := rd.edges(ids, kind, store.Incoming)
		if err != nil {
			return nil, err
		}
		for _, e := range edges {
			for _, ev := range e.Evidence {
				if testscope.Classify(ev.File, d.cfg.Tests) != testscope.Test {
					out[e.Target] = append(out[e.Target], helperSite{ev.File, ev.Span, kind == "renders"})
				}
			}
		}
	}
	for _, list := range out {
		sort.Slice(list, func(i, j int) bool {
			a, b := list[i], list[j]
			if a.file != b.file {
				return a.file < b.file
			}
			if a.span.StartLine != b.span.StartLine {
				return a.span.StartLine < b.span.StartLine
			}
			return a.span.StartColumn < b.span.StartColumn
		})
	}
	return out, nil
}

// view reads a function for a question: its exported name, its parameters and
// what its callers write. known are the positions its request reads, none for
// a function the user chose.
func (d *helpData) view(rd *reader, fn contract.Node, sites []helperSite, known []helperPosition) (*helperView, bool) {
	f := d.storedFacts(rd, fn.File)
	if f == nil {
		return nil, false
	}
	v := &helperView{fn: fn, export: exportName(f, fn), params: f.Routes.Parameters[fn.Identity], callers: map[helperPosition][]helperCaller{}, reads: map[helperPosition]map[helperSite]string{}, options: map[int]bool{}}
	if v.export == "" || len(v.params) == 0 || returnsRequest(f.Routes, fn.Identity) {
		return nil, false
	}
	shown := 0
	for _, s := range sites {
		if s.component {
			shown++
		}
	}
	v.component = shown > 0 && shown*2 >= len(sites)
	for _, s := range sites {
		if s.component == v.component {
			v.sites = append(v.sites, s)
		}
	}
	positions := known
	if len(positions) == 0 {
		positions = d.possible(rd, v)
	}
	if v.component {
		positions = slices.DeleteFunc(slices.Clone(positions), func(p helperPosition) bool { return p.argument != 0 || p.key == "" })
	}
	positions = slices.DeleteFunc(slices.Clone(positions), func(p helperPosition) bool { return !v.declarable(p) })
	files := map[string]bool{}
	for _, s := range v.sites {
		if len(files) >= helperFiles && !files[s.file] {
			break
		}
		files[s.file] = true
		for _, p := range positions {
			if text, exact, ok := d.given(rd, s, p); ok {
				v.callers[p] = append(v.callers[p], helperCaller{s, text})
				if exact {
					if v.reads[p] == nil {
						v.reads[p] = map[helperSite]string{}
					}
					v.reads[p][s] = text
				}
			}
		}
		if f := d.storedFacts(rd, s.file); f != nil {
			c, _ := siteOf(f.Routes, s)
			for i, a := range c.Expression.Args {
				if slices.ContainsFunc(a.Keywords(), func(k facts.RouteKeyword) bool { return k.Name == "method" }) {
					v.options[i] = true
				}
			}
		}
	}
	sort.SliceStable(positions, func(i, j int) bool { return len(v.callers[positions[i]]) > len(v.callers[positions[j]]) })
	if len(positions) > 0 && len(v.callers[positions[0]]) > 0 {
		// Where callers write a path, the other places are not asked about.
		positions = slices.DeleteFunc(positions, func(p helperPosition) bool { return len(v.callers[p]) == 0 })
	}
	v.positions = positions[:min(len(positions), helperPositions)]
	return v, true
}

// returnsRequest reports a function that returns the function which is given
// the path, `(base) => (path) => fetch(path)` (row RF-1 of
// docs/extract/clients.md). An entry of clients.wrappers names what a call of
// the function itself carries, which is not that path.
func returnsRequest(r *facts.RouteFacts, identity string) bool {
	names := map[string]bool{}
	for _, p := range r.Returned[identity].Parameters {
		names[p.Name] = true
		if p.Pattern != nil {
			names[p.Pattern.Rest] = true
			for _, q := range p.Pattern.Properties {
				names[q.Name] = true
			}
		}
	}
	delete(names, "")
	if len(names) == 0 {
		return false
	}
	return slices.ContainsFunc(r.Clients, func(c facts.ClientCall) bool {
		return c.Owner == identity && slices.ContainsFunc(c.Expression.Args, func(a facts.RouteExpr) bool { return mentions(a, names) })
	})
}

// mentions reports an expression that reads one of the names.
func mentions(e facts.RouteExpr, names map[string]bool) bool {
	within := func(e facts.RouteExpr) bool { return mentions(e, names) }
	return e.Kind == "identifier" && names[e.Name] ||
		e.Object != nil && within(*e.Object) ||
		slices.ContainsFunc(e.Args, within) || slices.ContainsFunc(e.Parts(), within) ||
		slices.ContainsFunc(e.Keywords(), func(k facts.RouteKeyword) bool { return within(k.Value) })
}

// declarable reports a position an entry of clients.wrappers can name (row
// UD-R2): the function does not write it.
func (v *helperView) declarable(p helperPosition) bool {
	if p.argument >= len(v.params) || p.argument > 15 {
		return false
	}
	param := v.params[p.argument]
	if param.Pattern != nil {
		return p.key != "" && param.Pattern.Takes(p.key) && !param.Pattern.Written
	}
	return param.Name != "" && !param.Written
}

// possible lists every place a chosen function may take the path from: its
// parameters, and the properties it unpacks or its first callers give.
func (d *helpData) possible(rd *reader, v *helperView) []helperPosition {
	var out []helperPosition
	add := func(p helperPosition) {
		if !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	for i, p := range v.params {
		if p.Pattern == nil {
			add(helperPosition{argument: i})
			continue
		}
		for _, q := range p.Pattern.Properties {
			add(helperPosition{i, q.Key})
		}
	}
	files := map[string]bool{}
	for _, s := range v.sites {
		files[s.file] = true
		if len(files) > helperFiles {
			break
		}
		f := d.storedFacts(rd, s.file)
		if f == nil {
			continue
		}
		c, ok := siteOf(f.Routes, s)
		if !ok {
			continue
		}
		for i, a := range c.Expression.Args {
			if a.Kind != "object" {
				continue
			}
			for _, k := range a.Keywords() {
				if k.Name != "" && k.Name != "children" {
					add(helperPosition{i, k.Name})
				}
			}
		}
	}
	return out
}

// words names a position for a reader.
func (v *helperView) words(p helperPosition) string {
	switch {
	case v.component:
		return "the attribute " + p.key
	case p.key != "":
		return fmt.Sprintf("the property %s of argument %d", p.key, p.argument+1)
	}
	return fmt.Sprintf("argument %d (%s)", p.argument+1, v.params[p.argument].Name)
}

// givenMethod is the answer for a method the function is given.
func (v *helperView) givenMethod(m reachMethod) wrapperMethod {
	at, words := v.where(m.at), v.words(m.at)
	id := "method" + strconv.Itoa(m.at.argument)
	switch {
	case v.component && m.at.key == "method":
		id = "attribute"
	case m.at.key != "method":
		id += "." + m.at.key
	default:
		words = fmt.Sprintf("the method property of argument %d", m.at.argument+1)
	}
	return wrapperMethod{id, config.WrapperMethod{Argument: &at, Default: m.absent}, words + ", " + m.absent + " when absent"}
}

// id names a position in a preset id.
func (v *helperView) id(p helperPosition) string {
	switch {
	case v.component:
		return "attribute:" + p.key
	case p.key != "":
		return "argument:" + strconv.Itoa(p.argument) + "." + p.key
	}
	return "argument:" + strconv.Itoa(p.argument)
}

// where is a position as clients.wrappers writes it.
func (v *helperView) where(p helperPosition) config.WrapperArgument {
	if v.component {
		return config.WrapperArgument{Attribute: p.key}
	}
	return config.WrapperArgument{Argument: p.argument, Property: p.key}
}

// methods are the method rules offered for a place of the path: the method the
// request writes first, then a method the function takes or a caller gives,
// then every fixed one.
func (v *helperView) methods() []wrapperMethod {
	var out []wrapperMethod
	add := func(m wrapperMethod) {
		if !slices.ContainsFunc(out, func(o wrapperMethod) bool { return o.id == m.id }) {
			out = append(out, m)
		}
	}
	fixed := func(m string) wrapperMethod {
		return wrapperMethod{m, config.WrapperMethod{Fixed: m}, "always " + m}
	}
	unknown := wrapperMethod{config.MethodUnknown, config.WrapperMethod{Fixed: config.MethodUnknown}, "not known (the calls are listed without a method)"}
	switch m := v.method; {
	case m.given && v.declarable(m.at):
		add(v.givenMethod(m))
	case m.fixed != "":
		add(fixed(m.fixed))
	default:
		// Nothing proves a method: none is offered first.
		add(unknown)
	}
	for i := range v.params {
		if !v.declarable(helperPosition{i, "method"}) {
			continue
		}
		if p := v.params[i].Pattern; p != nil && slices.ContainsFunc(p.Properties, func(q facts.URLPatternProperty) bool { return q.Key == "method" }) || v.options[i] {
			if v.component {
				add(wrapperMethod{"attribute", config.WrapperMethod{Argument: &config.WrapperArgument{Attribute: "method"}, Default: "GET"}, "the attribute method, GET when absent"})
				continue
			}
			add(wrapperMethod{"method" + strconv.Itoa(i), config.WrapperMethod{Argument: &config.WrapperArgument{Argument: i, Property: "method"}, Default: "GET"}, fmt.Sprintf("the method property of argument %d, GET when absent", i+1)})
		}
	}
	for _, m := range []string{"GET", "POST", "PUT", "PATCH", "DELETE"} {
		add(fixed(m))
	}
	add(unknown)
	return out
}

// question asks about a function (rows HR-24, HR-25 and HR-49).
func (d *helpData) helperQuestion(v *helperView) helpkind.Question {
	fn := v.fn
	n := len(v.sites)
	line := derefLine(lineOf(fn))
	q := helpkind.Question{Kind: helpkind.ClientWrapper, Key: fn.Identity, Presets: []helpkind.Preset{}, Hidden: []helpkind.Hidden{}, Notes: []string{}, DependsOn: []string{}, Records: n}
	q.Evidence = []helpkind.Evidence{{File: fn.File, Line: lineOf(fn), Text: fn.Name}}
	if v.call != nil {
		q.Evidence = append(q.Evidence, helpkind.Evidence{File: v.call.File, Line: lineOf(*v.call), Text: v.call.Name})
	}
	uses := pluralWord(n, "place calls", "places call")
	if v.component {
		uses = pluralWord(n, "place shows", "places show")
	}
	example := v.example()
	asked := "URL"
	if example != nil || len(v.positions) > 0 && v.positions[0].key != "" {
		asked = "path"
	}
	if example != nil {
		// The places stand in the evidence below: with an example the
		// question stays on one line.
		q.Question = fmt.Sprintf("Does `%s` send a request to the %s it is given? %d %s it, for example with `%s`.", fn.Name, asked, n, uses, example.text)
	} else {
		q.Question = fmt.Sprintf("Does `%s` (%s:%d) send a request to the %s it is given? %d %s it.", fn.Name, fn.File, line, asked, n, uses)
	}
	info := wrapperInfo{module: fn.File, function: v.export, answers: map[string]config.ClientWrapper{}, view: v}
	for _, p := range v.positions {
		ev := []helpkind.Evidence{{File: fn.File, Line: lineOf(fn), Text: v.words(p)}}
		if v.call != nil {
			ev = append(ev, helpkind.Evidence{File: v.call.File, Line: lineOf(*v.call), Text: v.call.Name})
		}
		for _, m := range v.methods() {
			id := v.id(p) + ":" + m.id
			q.Presets = append(q.Presets, helpkind.Preset{ID: id, Value: strings.SplitN(v.id(p), ":", 2)[1], Label: fmt.Sprintf("Yes: the %s is %s; method: %s", asked, v.words(p), m.words), Source: "parameter", Count: n, Evidence: ev})
			info.answers[id] = config.ClientWrapper{Module: fn.File, Function: v.export, URL: v.where(p), Method: m.method}
		}
	}
	q.Presets = append(q.Presets, helpkind.Preset{ID: "no", Value: "no", Label: "No: it does not send the request itself", Source: "choice", Evidence: []helpkind.Evidence{}})
	if d.wrappers == nil {
		d.wrappers = map[string]wrapperInfo{}
	}
	d.wrappers[fn.Identity] = info
	q.Answer = helpkind.Answer{Form: "argument", Hint: fmt.Sprintf("Choose what carries the %s, or no.", asked),
		More:   "A yes is written to graphvein.yaml clients.wrappers (the function, what carries the path, the method and the text in front of the path); at the next index run each call of the function is read as a request to the path it passes.",
		Prefix: &helpkind.PrefixAnswer{Suggested: v.prefix, Evidence: v.prefixAt, Hint: prefixHint}}
	if len(v.positions) > 0 {
		q.Answer.Example = v.words(v.positions[0])
		q.Answer.Result = fmt.Sprintf("%d %s of %s read as %s", n, pluralWord(n, "call", "calls"), fn.Name, pluralWord(n, "a request", "requests"))
	}
	if v.prefix != "" {
		q.Notes = append(q.Notes, fmt.Sprintf("The function writes `%s` in front of the path.", v.prefix))
	}
	q.Notes = append(q.Notes, v.seen...)
	for _, s := range v.sites[:min(3, len(v.sites))] {
		q.Evidence = append(q.Evidence, helpkind.Evidence{File: s.file, Line: intPtr(s.span.StartLine), Text: "called here"})
	}
	q.Gain = helpkind.Gain{Unit: helpkind.UnitReadsMore, Method: "client_wrapper.v1", Total: n, Parts: map[string]int{"calls_added": n}}
	return q
}

// example is the first caller that writes a path at the likeliest position.
func (v *helperView) example() *helperCaller {
	if len(v.positions) == 0 || len(v.callers[v.positions[0]]) == 0 {
		return nil
	}
	return &v.callers[v.positions[0]][0]
}

// prefixedPath is the path a caller's request has under an answer's prefix, as the
// next index run joins them (rows UD-P1, UD-P2).
func prefixedPath(prefix, text string) string {
	if prefix == "" {
		return text
	}
	if !strings.HasPrefix(text, "/") && !strings.HasPrefix(text, "?") {
		text = "/" + text
	}
	if text == prefix || strings.HasPrefix(text, prefix+"/") {
		return ""
	}
	return prefix + text
}

// previewItems lists the calls an entry adds, with the path and the method the
// next index run reads for each.
func (v *helperView) previewItems(d *helpData, rd *reader, w config.ClientWrapper, id string) []previewItem {
	paths := map[helperSite]string{}
	for _, p := range v.positions {
		if strings.HasPrefix(id, v.id(p)+":") {
			for site, text := range v.reads[p] {
				paths[site] = prefixedPath(w.Prefix, text)
			}
		}
	}
	var out []previewItem
	for _, s := range v.sites {
		item := previewItem{Change: "added", Name: "a call of " + v.fn.Name, File: s.file, Line: intPtr(s.span.StartLine)}
		if path := paths[s]; path != "" {
			item.Name = path
			if m := d.siteMethod(rd, s, w.Method); m != "" {
				item.Name = m + " " + path
			}
		}
		out = append(out, item)
	}
	return out
}

// siteMethod is the method an entry gives the call at a site, "" when the
// index run leaves it open (rows UD-M1 to UD-M5).
func (d *helpData) siteMethod(rd *reader, s helperSite, m config.WrapperMethod) string {
	if m.Argument == nil {
		if m.Fixed == config.MethodUnknown {
			return ""
		}
		return m.Fixed
	}
	f := d.storedFacts(rd, s.file)
	if f == nil {
		return ""
	}
	c, ok := siteOf(f.Routes, s)
	if !ok {
		return ""
	}
	at := helperPosition{m.Argument.Argument, m.Argument.Property + m.Argument.Attribute}
	got := addressReader{f.Routes}.through(&callFrame{}, c, reachMethod{at: at, given: true, absent: m.Default})
	if got.given || got.fixed == config.MethodUnknown {
		return ""
	}
	return got.fixed
}

// prove reads what the requests of the function send in front of the path,
// behind it and as their method. With only set it keeps the places one answer
// can describe. It reports whether a place is left.
func (d *helpData) prove(rd *reader, v *helperView, only bool) (bool, error) {
	var kept []helperPosition
	var offers []helperOffer
	for _, p := range v.positions {
		o, err := d.follow(rd, v.fn.Identity, p, helperFollow)
		if err != nil {
			return false, err
		}
		if only && len(o.reaches) > 0 && (!o.same() || o.writesBehind() != "") {
			continue
		}
		kept, offers = append(kept, p), append(offers, o)
	}
	v.positions = kept
	for i, o := range offers {
		if len(o.reaches) == 0 {
			// Not followed to a request: nothing to offer.
			v.prefix, v.method = "", reachMethod{}
			break
		}
		if i == 0 {
			call := o.reaches[0].call
			v.call, v.prefix, v.method, v.seen = &call, o.prefix(), o.method(), o.seen()
			continue
		}
		if o.prefix() != v.prefix {
			v.prefix = ""
		}
		if o.method() != v.method {
			v.method = reachMethod{}
		}
	}
	if v.prefix != "" {
		v.prefixAt = &helpkind.Evidence{File: v.call.File, Line: lineOf(*v.call), Text: v.call.Name}
	}
	return len(kept) > 0, nil
}

// declaredHelper is the question about a function graphvein.yaml declares
// and no request asks about, so its answer can be changed (row HR-36).
func (d *helpData) declaredHelper(rd *reader, w config.ClientWrapper) (*helpkind.Question, error) {
	id := d.declaredIdentity(rd, w.Module, w.Function, helperSteps)
	if id == "" {
		return nil, nil
	}
	fns, err := rd.byIdentity([]string{id})
	if err != nil || fns[id].Kind != "function" {
		return nil, err
	}
	sites, err := d.sitesOf(rd, []string{id})
	if err != nil {
		return nil, err
	}
	v, ok := d.view(rd, fns[id], sites[id], nil)
	if !ok || len(v.positions) == 0 {
		return nil, nil
	}
	if _, err := d.prove(rd, v, false); err != nil {
		return nil, err
	}
	q := d.helperQuestion(v)
	return &q, nil
}

// partialHelpers finds the exported functions that a request takes only a
// part of its address from, or takes it from through a constant, a property
// or another function (row HR-24).
func (d *helpData) partialHelpers(rd *reader) ([]*helperView, error) {
	// A call without a route counts too: '/api' + clean(path) has a path that
	// no route answers. A caller that writes a path decides (view.example).
	// unread are the functions read as a wrapper whose callers stay unread.
	// One whose callers are read, some or all, needs no declaration.
	unread := map[string]bool{}
	for _, c := range d.calls {
		if w, _ := c.Attributes["wrapper"].(string); w != "" && production(c) && c.Attributes["declared_wrapper"] == nil {
			if seen, known := unread[w]; !known || seen {
				unread[w] = statusOf(c) == "dynamic"
			}
		}
	}
	var candidates []contract.Node
	var ids []string
	for _, c := range d.calls {
		own := statusOf(c) == "wrapper"
		if w, _ := c.Attributes["wrapper"].(string); !production(c) || c.Attributes["declared_wrapper"] != nil || c.Attributes["language"] != nil || !own && (statusOf(c) != "dynamic" && statusOf(c) != "unmatched" && statusOf(c) != clients.StatusPossible || w != "") {
			continue
		}
		candidates = append(candidates, c)
		ids = append(ids, c.Identity)
	}
	owners, err := rd.containers(ids)
	if err != nil {
		return nil, err
	}
	type found struct {
		id        string
		positions []helperPosition
	}
	var queue []found
	for _, c := range candidates {
		owner := owners[c.Identity].Source
		f := d.storedFacts(rd, c.File)
		if f == nil || owner == "" || c.Span == nil || statusOf(c) == "wrapper" && !unread[owner] {
			continue
		}
		call, ok := siteOf(f.Routes, helperSite{file: c.File, span: *c.Span})
		if !ok {
			continue
		}
		e, ok := address(call.Expression)
		params := f.Routes.Parameters[owner]
		if !ok || len(params) == 0 {
			continue
		}
		if positions := readsFrom(f.Routes, params, call.URLScope, e, helperSteps); len(positions) > 0 {
			queue = append(queue, found{owner, positions})
		}
	}
	var out []*helperView
	d.notAsked = map[string]bool{}
	seen := map[string]bool{}
	for step := 0; step < helperSteps && len(queue) > 0; step++ {
		var list []string
		for _, q := range queue {
			list = append(list, q.id)
		}
		fns, err := rd.byIdentity(list)
		if err != nil {
			return nil, err
		}
		sites, err := d.sitesOf(rd, list)
		if err != nil {
			return nil, err
		}
		calls, err := rd.edges(list, "calls", store.Incoming)
		if err != nil {
			return nil, err
		}
		var next []found
		for _, q := range queue {
			fn, ok := fns[q.id]
			if !ok || seen[q.id] || fn.Kind != "function" {
				continue
			}
			seen[q.id] = true
			if v, ok := d.view(rd, fn, sites[q.id], q.positions); ok {
				if v.example() != nil {
					// Asked only where one answer describes every request.
					ask, err := d.prove(rd, v, true)
					if err != nil {
						return nil, err
					}
					if ask && v.example() != nil {
						out = append(out, v)
					} else {
						d.notAsked[q.id] = true
					}
					continue
				}
			}
			// The functions that hand their own parameter on to this one.
			for _, e := range calls {
				if e.Target != q.id {
					continue
				}
				for _, ev := range e.Evidence {
					f := d.storedFacts(rd, ev.File)
					if f == nil || len(f.Routes.Parameters[e.Source]) == 0 {
						continue
					}
					c, ok := siteOf(f.Routes, helperSite{file: ev.File, span: ev.Span})
					if !ok {
						continue
					}
					var positions []helperPosition
					for _, p := range q.positions {
						if p.argument >= len(c.Expression.Args) {
							continue
						}
						a, params := c.Expression.Args[p.argument], f.Routes.Parameters[e.Source]
						if p.key != "" {
							positions = append(positions, entryReadFrom(f.Routes, params, c.URLScope, a, p.key, helperSteps)...)
						} else {
							positions = append(positions, readsFrom(f.Routes, params, c.URLScope, a, helperSteps)...)
						}
					}
					if len(positions) > 0 {
						next = append(next, found{e.Source, positions})
					}
				}
			}
		}
		queue = next
	}
	return out, nil
}

// The views below serve "Add a helper" (rows HR-48 to HR-50).

// helperDoc is one function to choose from.
type helperDoc struct {
	Function string `json:"function"`
	Name     string `json:"name"`
	File     string `json:"file"`
	Line     *int   `json:"line"`
	// Component says that it is shown as an element.
	Component bool `json:"component"`
	// Callers counts the places outside tests that call or show it.
	Callers int `json:"callers"`
	// Example is a path one of its callers writes, "" when none was seen.
	Example string `json:"example"`
	// Declared says that graphvein.yaml has an entry for it.
	Declared bool `json:"declared"`
	// Read says that the calls of it are read from the source already.
	Read bool `json:"read"`
}

type helpersResponse struct {
	APIVersion int                   `json:"api_version"`
	Repository string                `json:"repository"`
	Available  bool                  `json:"available"`
	Helpers    unreadList[helperDoc] `json:"helpers"`
	// Question is the question about the function the request names.
	Question *helpkind.Question `json:"question"`
	// Places are the places of the list and of the question, by "file:line",
	// and IDE the editor their links open.
	Places map[string]placeDoc `json:"places"`
	IDE    ideStatus           `json:"ide"`
}

// helpersHandler keeps the list of the latest index run, so that a search reads
// no file again.
type helpersHandler struct {
	opt  Options
	kept *helperLists
}

// helperLists is one kept list, of the run and the graphvein.yaml it was made
// from.
type helperLists struct {
	mu   sync.Mutex
	key  string
	list []helperDoc
	cut  bool
}

func (h helpersHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, err := h.get(r)
	answer(w, r, h.opt, body, err)
}

func (h helpersHandler) get(r *http.Request) (any, error) {
	search, function, limit, err := parseHelpers(r.URL.Query())
	if err != nil {
		return nil, err
	}
	editor, err := editorParam(r.URL.Query())
	if err != nil {
		return nil, err
	}
	ah := &apiHandler{opt: h.opt}
	return ah.consistent(r.Context(), func(ctx context.Context, rd *reader, runs []store.Run) (any, error) {
		out := helpersResponse{Repository: h.opt.Repository, Helpers: listOf[helperDoc](nil, limit), Places: map[string]placeDoc{}}
		hashes, err := rd.fileHashes()
		if err != nil {
			return nil, err
		}
		places := ah.placeFinder(hashes, editor)
		out.IDE = places.p.ide
		run := indexOf(runs)
		if run == nil || run.Indexer.Name != builtinIndexer || h.opt.noCheckout {
			return out, nil
		}
		out.Available = true
		if function != "" {
			d, err := loadHelpData(ctx, h.opt, rd)
			if err != nil {
				return nil, err
			}
			q, err := d.chosenHelper(rd, function)
			if err != nil {
				return nil, err
			}
			if q == nil {
				return nil, &apiError{http.StatusNotFound, "helper_not_found", "the latest index has no exported function of this identity with a parameter; reload the list"}
			}
			out.Question = q
			out.Places = questionPlaces(places, []helpkind.Question{*q})
			return out, nil
		}
		list, cut, err := h.list(ctx, rd, runs)
		if err != nil {
			return nil, err
		}
		out.Helpers = listOf(searchHelpers(list, search), limit)
		out.Helpers.Truncated = out.Helpers.Truncated || cut
		for _, f := range out.Helpers.Items {
			out.Places[placeKey(f.File, f.Line)] = places.at(f.File, f.Line)
		}
		return out, nil
	})
}

// list is the list of the run, made once.
func (h helpersHandler) list(ctx context.Context, rd *reader, runs []store.Run) ([]helperDoc, bool, error) {
	data, err := readEditFile(configFilePath(h.opt))
	if err != nil {
		return nil, false, err
	}
	key := h.opt.Repository + "\x00" + latestStoreRun(runs).ID + "\x00" + contract.ContentHash(data)
	h.kept.mu.Lock()
	defer h.kept.mu.Unlock()
	if h.kept.key == key {
		return h.kept.list, h.kept.cut, nil
	}
	d, err := loadHelpData(ctx, h.opt, rd)
	if err != nil {
		return nil, false, err
	}
	list, cut, err := d.helpers(rd)
	if err != nil {
		return nil, false, err
	}
	h.kept.key, h.kept.list, h.kept.cut = key, list, cut
	return list, cut, nil
}

// searchHelpers keeps the functions whose name or file holds the text.
func searchHelpers(list []helperDoc, search string) []helperDoc {
	search = strings.ToLower(search)
	return slices.DeleteFunc(slices.Clone(list), func(h helperDoc) bool {
		return !strings.Contains(strings.ToLower(h.Name), search) && !strings.Contains(strings.ToLower(h.File), search)
	})
}

func parseHelpers(q url.Values) (search, function string, limit int, err error) {
	limit = helpersDefault
	for _, k := range slices.Sorted(maps.Keys(q)) {
		v := q[k]
		if len(v) != 1 {
			return "", "", 0, badRequest("%s is given more than once", k)
		}
		switch k {
		case "q":
			search = strings.TrimSpace(v[0])
		case "function":
			function = v[0]
		case "limit":
			if limit, err = strconv.Atoi(v[0]); err != nil || limit < 1 || limit > helpersMaxLimit {
				return "", "", 0, badRequest("limit is 1 to %d", helpersMaxLimit)
			}
		case "repository", "editor":
		default:
			return "", "", 0, badRequest("unknown parameter %s", k)
		}
	}
	return search, function, limit, nil
}

// helpers lists the exported functions with a parameter that some code
// outside tests calls or shows (row HR-48): those whose callers write a path
// first, then by the number of callers. cut says that more than
// helperListFiles files were needed, so that some functions are left out.
func (d *helpData) helpers(rd *reader) (list []helperDoc, cut bool, err error) {
	nodes, err := rd.nodes("function")
	if err != nil {
		return nil, false, err
	}
	scripts := map[string]bool{}
	for _, f := range d.files {
		scripts[f.Path] = scriptLanguage(f.Language) && testscope.Classify(f.Path, d.cfg.Tests) != testscope.Test
	}
	byID := map[string]contract.Node{}
	var ids []string
	for _, n := range nodes {
		if !scripts[n.File] {
			continue
		}
		byID[n.Identity] = n
		ids = append(ids, n.Identity)
	}
	sites, err := d.sitesOf(rd, ids)
	if err != nil {
		return nil, false, err
	}
	ids = slices.DeleteFunc(ids, func(id string) bool { return len(sites[id]) == 0 })
	sort.Slice(ids, func(i, j int) bool {
		if a, b := len(sites[ids[i]]), len(sites[ids[j]]); a != b {
			return a > b
		}
		return ids[i] < ids[j]
	})
	read := map[string]bool{}
	for _, c := range d.calls {
		if w, _ := c.Attributes["wrapper"].(string); w != "" && c.Attributes["declared_wrapper"] == nil && statusOf(c) != "dynamic" {
			read[w] = true
		}
	}
	declared := map[string]bool{}
	for _, w := range d.cfg.Clients.Wrappers {
		if id := d.declaredIdentity(rd, w.Module, w.Function, helperSteps); id != "" {
			declared[id] = true
		}
	}
	var out []helperDoc
	for _, id := range ids {
		if len(d.syntax) > helperListFiles {
			cut = true
			break
		}
		fn := byID[id]
		v, ok := d.view(rd, fn, sites[id], nil)
		if !ok || len(v.positions) == 0 {
			continue
		}
		doc := helperDoc{Function: id, Name: fn.Name, File: fn.File, Line: lineOf(fn), Component: v.component, Callers: len(sites[id]), Declared: declared[id], Read: read[id]}
		if e := v.example(); e != nil {
			doc.Example = e.text
		}
		out = append(out, doc)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Example != "" && out[j].Example == "" })
	return out, cut, nil
}

func scriptLanguage(language string) bool {
	switch language {
	case "typescript", "tsx", "javascript":
		return true
	}
	return false
}

// chosenHelper is the question about a function the user chose (row HR-49),
// nil when it cannot be declared.
func (d *helpData) chosenHelper(rd *reader, id string) (*helpkind.Question, error) {
	list, err := d.wrapperQuestions(rd)
	if err != nil {
		return nil, err
	}
	if i := slices.IndexFunc(list, func(q helpkind.Question) bool { return q.Key == id }); i >= 0 {
		return &list[i], nil
	}
	fns, err := rd.byIdentity([]string{id})
	if err != nil {
		return nil, err
	}
	fn, ok := fns[id]
	if !ok || fn.Kind != "function" {
		return nil, nil
	}
	sites, err := d.sitesOf(rd, []string{id})
	if err != nil {
		return nil, err
	}
	v, ok := d.view(rd, fn, sites[id], nil)
	if !ok || len(v.positions) == 0 {
		return nil, nil
	}
	if _, err := d.prove(rd, v, false); err != nil {
		return nil, err
	}
	q := d.helperQuestion(v)
	return &q, nil
}
