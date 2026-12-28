package clients

import (
	"bytes"
	"maps"
	"net/url"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Addresses given to a base class (rows SO-26 and SO-27 of
// docs/contract/claims/security-overview.md). A server often has one class
// per service it calls, and one class below them all that sends the requests:
//
//	class GithubAPI extends ExternalAPI {
//		constructor() { super('https://api.github.com', {}); }
//	}
//	class ExternalAPI {
//		constructor(baseUrl: string) { this.axios = axios.create({ baseURL: baseUrl }); }
//		get(path: string) { return this.axios.get(path); }
//	}
//
// The request itself stands in the base class, where its address is a
// parameter, so no client call names the host. The address stands at `super`.

// BaseClassAttribute is the file node attribute that lists them.
const BaseClassAttribute = "base_class_addresses"

// AssumeBaseClass is the assumption of row SO-26, BaseClassConfidence its
// confidence: no place has been judged yet.
const (
	AssumeBaseClass     = "base_class"
	BaseClassConfidence = 0.3
)

// BaseClassAddress is what one class hands to its base class at `super(...)`.
type BaseClassAddress struct {
	File, Class, Base string
	Span              contract.Span
	// Origin is the scheme, host and port of the address, "" when it is not
	// written out. Host is its public host.
	Origin, Host string
	// Followed says that the base class makes a client with the address and
	// that a request goes through it (row SO-26). An address that is not
	// followed is one of row SO-27.
	Followed bool
	// Call marks one request of the class that gives its own address in place
	// of the class's (`baseURL` in its options), with its method and path.
	Call         bool
	Method, Path string
}

// requestMembers are the members of an axios instance that send a request.
var requestMembers = map[string]bool{
	"request": true, "get": true, "delete": true, "head": true, "options": true, "post": true, "put": true, "patch": true,
	"postForm": true, "putForm": true, "patchForm": true,
}

// BaseClassAddresses reads the classes of production code, by file and place.
func BaseClassAddresses(files map[string]facts.Facts, modules *typescript.ModuleResolver, sources map[string][]byte, unparsed map[string]bool, rules testscope.Rules) []BaseClassAddress {
	found := false
	for _, f := range files {
		found = found || f.Routes != nil && callsSuper(f.Routes)
	}
	if !found {
		return nil
	}
	parser := parse.NewSession(parse.Options{})
	defer parser.Close()
	r := &resolver{files: files, modules: modules, defaults: map[string][]baseAssignment{}, memo: map[string]memoValue{}, sources: sources, woRules: rules, texts: newSourceTexts(), unparsed: unparsed, syntax: newSyntaxCache(parser)}
	x := r.classes()
	var out []BaseClassAddress
	for _, file := range facts.Paths(files) {
		if files[file].Routes == nil {
			continue
		}
		for i, c := range files[file].Routes.Classes {
			self := classRef{file, i}
			if calls := x.supers[self]; len(calls) == 1 && c.Name != "" && !c.Expression {
				if a, ok := r.baseClassAddress(self, calls[0]); ok {
					out = append(out, a)
				}
				out = append(out, r.ownAddressCalls(self, len(calls[0].value.Args))...)
			}
		}
	}
	return out
}

func callsSuper(d *facts.RouteFacts) bool {
	for _, c := range d.Clients {
		if o := c.Expression.Object; c.Expression.Kind == "call_expression" && o != nil && o.Kind == "super" && len(c.Expression.Args) > 0 {
			return true
		}
	}
	return false
}

// baseClassAddress is what a class hands on at its `super(...)` call: the
// argument its base class sends requests to, else the first one that is an
// address of a public host.
func (r *resolver) baseClassAddress(self classRef, call classValue) (BaseClassAddress, bool) {
	out := BaseClassAddress{File: self.file, Class: r.class(self).Name, Base: r.class(self).Extends.Name}
	parent, known := r.classes().parents[self]
	if !known && r.builtIn(self) {
		return BaseClassAddress{}, false
	}
	unread := false
	for i, a := range call.value.Args {
		if a.Kind == "spread_element" {
			break
		}
		text, written := r.literal(call.file, call.scope, a, nil)
		origin, host := publicAddress(text)
		if known && r.sendsTo(self, parent, i) != "" {
			if written && host == "" {
				// An address of this machine or a private network, or none.
				return BaseClassAddress{}, false
			}
			out.Origin, out.Host, out.Followed, out.Span = origin, host, true, r.spanAt(self.file, a.Offset)
			return out, true
		}
		if host != "" && !unread {
			unread, out.Origin, out.Host, out.Span = true, origin, host, r.spanAt(self.file, a.Offset)
		}
	}
	return out, unread
}

// builtIn reports a class below one of the language or the browser that sends no
// request, such as Error: its text may be an address, but nothing calls it.
func (r *resolver) builtIn(c classRef) bool {
	base := r.class(c).Extends
	if base.Kind != "identifier" || base.Name == "WebSocket" || base.Name == "EventSource" {
		return false
	}
	_, _, bound := r.binding(c.file, 0, base.Name)
	return !bound
}

// publicAddress is the origin and host of a text that is one address of a
// public host. What else the address holds is left behind.
func publicAddress(text string) (origin, host string) {
	if strings.ContainsAny(text, " \t\r\n") {
		return "", ""
	}
	u, err := url.Parse(text)
	if err != nil || !outbound.PublicHost(u.Hostname()) {
		return "", ""
	}
	switch scheme := strings.ToLower(u.Scheme); scheme {
	case "http", "https", "ws", "wss":
		host = strings.ToLower(u.Hostname())
		origin = scheme + "://" + host
		if u.Port() != "" {
			origin += ":" + u.Port()
		}
	}
	return origin, host
}

// sendsTo reports that the constructor of class base makes an axios instance
// with its parameter at index as the baseURL and puts it into a field, and that
// a request of base or of self goes through that field.
func (r *resolver) sendsTo(self, base classRef, index int) string {
	c := r.class(base)
	parameters := r.constructorParameters(base)
	if c.Constructor == [2]int{} || c.Assigned || index >= len(parameters) || parameters[index].Name == "" || parameters[index].Written {
		return ""
	}
	x := r.classes()
	if x.written["baseURL"]+len(x.own["baseURL"]) > 0 {
		return ""
	}
	// Without a client made in the constructor, the file is not parsed again.
	if within := c.Constructor; !r.madeWith(base, parameters[index].Name, func(offset int) bool { return offset >= within[0] && offset < within[1] }) {
		return ""
	}
	writes, ok := r.fieldWrites(base)
	if !ok {
		return ""
	}
	for _, name := range slices.Sorted(maps.Keys(writes)) {
		list := writes[name]
		if r.createdWith(base, list, parameters[index].Name) && x.written[name] == 0 && !r.givesField(self, name) &&
			(r.sendsThrough(base, name) || r.sendsThrough(self, name)) {
			return name
		}
	}
	return ""
}

// ownAddressCalls are the requests of a class of row SO-26 that name a public
// address of their own, which axios takes in place of the client's:
//
//	this.axios.get('/library/all', { baseURL: 'https://discover.example.net' })
//	this.getRolling('/library/1', { baseURL: 'https://discover.example.net' })
//
// The second goes through a method of the base class that hands its parameter
// on as the options of its requests. given is the number of arguments of the
// class's `super(...)` call.
func (r *resolver) ownAddressCalls(self classRef, given int) []BaseClassAddress {
	parent, known := r.classes().parents[self]
	if !known {
		return nil
	}
	field, looked := "", false
	var out []BaseClassAddress
	for _, call := range r.files[self.file].Routes.Clients {
		e := call.Expression
		if e.Kind != "call_expression" || e.Object == nil || e.Object.Kind != "member_expression" || e.Object.Object == nil {
			continue
		}
		if at, ok := r.classAt(self.file, e.Object.Offset); !ok || at != self {
			continue
		}
		for i, options := range e.Args {
			value, ok := property(options, "baseURL")
			if !ok || options.Kind != "object" || options.Spread() || i == 0 {
				continue
			}
			text, _ := r.literal(self.file, call.Scope, value, nil)
			origin, host := publicAddress(text)
			if host == "" {
				continue
			}
			for at := 0; !looked && field == "" && at < given; at++ {
				field = r.sendsTo(self, parent, at)
			}
			looked = true
			verb, ok := r.optionsVerb(self, parent, field, *e.Object, i)
			if !ok {
				continue
			}
			// A path keeps the request below that address; another text may be
			// an address itself.
			pieces := r.pieces(self.file, call.Scope, e.Args[0])
			if len(pieces) == 0 || !pieces[0].literal || !rooted(pieces[0].text) {
				continue
			}
			u := r.template(self.file, call.Scope, pieces)
			if !u.valid {
				continue
			}
			out = append(out, BaseClassAddress{File: self.file, Class: r.class(self).Name, Base: r.class(self).Extends.Name, Span: call.Span, Origin: origin, Host: host, Followed: true,
				Call: true, Method: verb, Path: outbound.MaskURLText(BasePathOf(text) + u.path)})
		}
	}
	return out
}

// optionsVerb is the method of a request whose options are argument index of
// the call: `this.FIELD.get(path, options)`, or `this.NAME(path, options)` with
// a method of the base class whose every request through the field takes that
// parameter as its options.
func (r *resolver) optionsVerb(self, base classRef, field string, callee expr, index int) (string, bool) {
	if field == "" {
		return "", false
	}
	if o := callee.Object; o.Kind == "member_expression" && o.Name == field && o.Object != nil && o.Object.Kind == "this" {
		return strings.ToUpper(callee.Name), requestMembers[callee.Name] && optionsAt(callee.Name) == index
	}
	if callee.Object.Kind != "this" || r.overridden(base, callee.Name, 0) {
		return "", false
	}
	verb, sent := "", false
	d := r.files[base.file].Routes
	for _, call := range d.Clients {
		e := call.Expression
		if e.Kind != "call_expression" || e.Object == nil || e.Object.Kind != "member_expression" || !requestMembers[e.Object.Name] || call.OwnerName != r.class(base).Name+"."+callee.Name {
			continue
		}
		o := e.Object.Object
		if o == nil || o.Kind != "member_expression" || o.Name != field || o.Object == nil || o.Object.Kind != "this" {
			continue
		}
		parameters, options := d.Parameters[call.Owner], arg(e.Args, optionsAt(e.Object.Name))
		if index >= len(parameters) || parameters[index].Written || options.Kind != "identifier" || options.Name != parameters[index].Name || arg(e.Args, 0).Name != parameters[0].Name || parameters[0].Written {
			return "", false
		}
		next := strings.ToUpper(e.Object.Name)
		if sent && next != verb {
			next = ""
		}
		verb, sent = next, true
	}
	return verb, sent
}

// optionsAt is the place of the options among a request member's arguments,
// which stand behind the address; -1 for one that takes no address.
func optionsAt(member string) int {
	switch member {
	case "request":
		return -1
	case "get", "delete", "head", "options":
		return 1
	}
	return 2
}

// fieldWrites are the assignments `this.K = V` in a class, by K. ok is false
// for a file that is not read.
func (r *resolver) fieldWrites(c classRef) (map[string][]*parse.Node, bool) {
	t := r.tree(c.file)
	if t == nil || t.broken {
		return nil, false
	}
	body, out := r.class(c), map[string][]*parse.Node{}
	var visit func(n *parse.Node)
	visit = func(n *parse.Node) {
		if int(n.End) <= body.Start || int(n.Start) >= body.End {
			return
		}
		if n.Kind == "assignment_expression" {
			if name := ownField(n.Fields["left"]); name != "" {
				if at, ok := r.classAt(c.file, int(n.Start)); ok && at == c {
					out[name] = append(out[name], n)
				}
			}
		}
		for _, k := range n.Children {
			visit(k)
		}
	}
	visit(t.root)
	return out, true
}

// ownField is K of `this.K`, "" for anything else.
func ownField(n *parse.Node) string {
	if n == nil || n.Kind != "member_expression" || n.Fields["object"] == nil || n.Fields["object"].Kind != "this" {
		return ""
	}
	return text(n.Fields["property"])
}

// createdWith reports that the first write of a field stands directly in the
// constructor and makes an axios instance whose baseURL is the parameter, and
// that every later write hands the instance on:
// `this.axios = rateLimit(this.axios, ...)`.
func (r *resolver) createdWith(c classRef, writes []*parse.Node, parameter string) bool {
	first, t := writes[0], r.tree(c.file)
	statement := t.parents[first]
	if statement == nil || statement.Kind != "expression_statement" {
		return false
	}
	block := t.parents[statement]
	if block == nil || t.parents[block] == nil || int(t.parents[block].Start) != r.class(c).Constructor[0] {
		return false
	}
	value := first.Fields["right"]
	if value == nil || !r.madeWith(c, parameter, func(offset int) bool { return offset == int(value.Start) }) {
		return false
	}
	name := ownField(first.Fields["left"])
	for _, w := range writes[1:] {
		v := w.Fields["right"]
		if v == nil || v.Kind != "call_expression" {
			return false
		}
		if args := arguments(v); len(args) == 0 || ownField(args[0]) != name {
			return false
		}
	}
	return true
}

// madeWith reports a call at such an offset that makes an axios instance whose
// baseURL is the parameter of the constructor.
func (r *resolver) madeWith(c classRef, parameter string, at func(offset int) bool) bool {
	for _, call := range r.files[c.file].Routes.Clients {
		e := call.Expression
		if e.Kind != "call_expression" || !at(e.Offset) || len(e.Args) == 0 || e.Args[0].Kind != "object" || e.Args[0].Spread() {
			continue
		}
		o := r.resolve(c.file, call.Scope, e, 0, nil)
		if o.kind != "axios" || o.absoluteAppended || o.base == nil || o.base.Kind != "identifier" || o.base.Name != parameter {
			continue
		}
		if _, scope, ok := r.binding(c.file, call.Scope, parameter); ok && scope == r.constructorScope(c) {
			return true
		}
	}
	return false
}

// givesField reports that a class below may give the field another value.
func (r *resolver) givesField(c classRef, name string) bool {
	for _, own := range r.classes().own[name] {
		if own == c {
			return true
		}
	}
	names := r.classNames(c)
	return len(names.fields[name]) > 0 || names.others[name] || r.class(c).Assigned
}

// sendsThrough reports a call `this.K.get(...)` in the class itself.
func (r *resolver) sendsThrough(c classRef, name string) bool {
	for _, call := range r.files[c.file].Routes.Clients {
		m := call.Expression.Object
		if call.Expression.Kind != "call_expression" || m == nil || m.Kind != "member_expression" || !requestMembers[m.Name] {
			continue
		}
		o := m.Object
		if o == nil || o.Kind != "member_expression" || o.Name != name || o.Object == nil || o.Object.Kind != "this" {
			continue
		}
		if at, ok := r.classAt(c.file, o.Offset); ok && at == c {
			return true
		}
	}
	return false
}

// spanAt is the place of one offset of a file.
func (r *resolver) spanAt(file string, offset int) contract.Span {
	before := r.sources[file]
	before = before[:min(offset, len(before))]
	line, column := bytes.Count(before, []byte("\n"))+1, len(before)-bytes.LastIndexByte(before, '\n')-1
	return contract.Span{StartLine: line, StartColumn: column, EndLine: line, EndColumn: column}
}

// BaseClassRecords are the file attribute's entries, by file, with the
// external_system nodes of the followed addresses and an edge from each class.
// declared reports a class that has a node.
func BaseClassRecords(list []BaseClassAddress, declared func(identity string) bool) (map[string][]any, []contract.Node, []contract.Edge) {
	records := map[string][]any{}
	var nodes []contract.Node
	var edges []contract.Edge
	for _, a := range list {
		entry := map[string]any{"class": a.Class, "base": a.Base, "line": a.Span.StartLine, "origin": nil, "followed": a.Followed}
		if a.Origin != "" {
			entry["origin"] = a.Origin
		}
		if a.Call {
			entry["call"], entry["path"] = true, a.Path
			if a.Method != "" {
				entry["method"] = strings.TrimSuffix(a.Method, "FORM")
			}
		}
		if a.Followed {
			entry["provenance"], entry["confidence"], entry["assumes"] = "inferred", BaseClassConfidence, AssumeBaseClass
		}
		records[a.File] = append(records[a.File], entry)
		class := facts.ID("class", a.File, a.Class)
		if !declared(class) {
			continue
		}
		// The code of the place, for a view.
		entry["node"] = class
		if !a.Followed || a.Host == "" {
			continue
		}
		node := outbound.ExternalSystemNode(a.Host)
		edge := facts.Edge(outbound.EdgeCallsExternal, class, node.Identity, a.File, a.Span)
		edge.Provenance, edge.Confidence = "inferred", BaseClassConfidence
		nodes, edges = append(nodes, node), append(edges, edge)
	}
	return records, nodes, edges
}
