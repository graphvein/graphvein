package server

import (
	"reflect"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/config"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/store"
)

// This file follows a path from a function's parameter to the requests it is
// sent with (rows HR-24 and HR-25): the text in front of it, what stands
// behind it and the method. A question offers a value only when all of it is
// written in the code; else it says what was seen.

// addressSteps bounds the constants, functions and arguments read for one
// address.
const addressSteps = 20

// addressPart is a part of an address: a written text, or a value that is not
// read.
type addressPart struct {
	text string
	read bool
	// at are the places of the parameters a value reads.
	at []helperPosition
}

// helperReach is one request a path is sent with.
type helperReach struct {
	call          contract.Node
	front, behind []addressPart
	method        reachMethod
}

// reachMethod is a request's method: written (fixed), or what the function is
// given at a place (at), absent when nothing is given. The zero value is a
// method that is not read.
type reachMethod struct {
	fixed  string
	at     helperPosition
	given  bool
	absent string
}

// helperOffer is what the requests of a place prove.
type helperOffer struct {
	reaches []helperReach
	// complete is false when the path was not followed to its end.
	complete bool
}

// callFrame is a function whose body is read: args and scope are those of the
// call that runs it, up the function around that call; nil for the function
// the question is about.
type callFrame struct {
	params []facts.ClientParameter
	args   []facts.RouteExpr
	scope  int
	up     *callFrame
}

// reader reads the addresses of one file.
type addressReader struct{ r *facts.RouteFacts }

// positions are the places of the outermost function an expression reads.
func (a addressReader) positions(fr *callFrame, scope int, e facts.RouteExpr) []helperPosition {
	list := readsFrom(a.r, fr.params, scope, e, helperSteps)
	if fr.up == nil {
		return list
	}
	var out []helperPosition
	for _, p := range list {
		if p.argument >= len(fr.args) {
			continue
		}
		arg := fr.args[p.argument]
		if p.key != "" {
			arg = memberOf(arg, p.key)
		}
		for _, q := range a.positions(fr.up, fr.scope, arg) {
			if !slices.Contains(out, q) {
				out = append(out, q)
			}
		}
	}
	return out
}

// parts are the parts of an address in the order they are sent.
func (a addressReader) parts(fr *callFrame, scope int, e facts.RouteExpr, steps int) []addressPart {
	opaque := func() []addressPart {
		at := a.positions(fr, scope, e)
		if len(at) == 0 {
			return []addressPart{{}}
		}
		// Code that is not read may put something in front of the path.
		return []addressPart{{}, {at: at}}
	}
	if steps == 0 {
		return opaque()
	}
	switch e.Kind {
	case "literal":
		return []addressPart{{text: e.Name, read: true}}
	case "template_string", "parenthesized_expression", "await_expression":
		return a.each(fr, scope, e.Parts(), steps)
	case "binary_expression":
		if e.Operator() == "+" {
			return a.each(fr, scope, e.Parts(), steps)
		}
	case "identifier":
		b, at, bound := lookup(a.r, scope, e.Name)
		if bound && b.Evaluation != nil && b.Evaluation.Constant && b.Evaluation.Value.Kind != "" {
			return a.parts(fr, at, b.Evaluation.Value, steps-1)
		}
		if bound && b.Pattern == nil && (b.Entry == nil || b.Entry.Rest) && at == 0 {
			return []addressPart{{}}
		}
		if p, ok := parameterNamed(fr.params, e.Name); ok && (!bound || b.Pattern == nil && b.Entry == nil) {
			if fr.up == nil {
				return []addressPart{{at: []helperPosition{p}}}
			}
			if p.argument < len(fr.args) {
				arg := fr.args[p.argument]
				if p.key != "" {
					arg = memberOf(arg, p.key)
				}
				return a.parts(fr.up, fr.scope, arg, steps-1)
			}
			return []addressPart{{}}
		}
		if at := a.positions(fr, scope, e); len(at) == 1 {
			// A name taken from a parameter's object.
			return []addressPart{{at: at}}
		}
	case "member_expression":
		if e.Object != nil && e.Object.Kind == "object" && !e.Object.Spread() {
			if v := entryOf(*e.Object, e.Name); v.Kind != "" {
				return a.parts(fr, scope, v, steps-1)
			}
			return []addressPart{{}}
		}
		if at := a.positions(fr, scope, e); len(at) == 1 && at[0].key == e.Name {
			return []addressPart{{at: at}}
		}
	case "call_expression":
		if own, at, value, ok := returned(a.r, scope, e); ok && !slices.ContainsFunc(e.Args, func(x facts.RouteExpr) bool { return x.Kind == "spread_element" }) {
			return a.parts(&callFrame{params: own, args: e.Args, scope: scope, up: fr}, at, value, steps-1)
		}
		if o := e.Object; o != nil && o.Kind == "member_expression" && o.Object != nil && keepsText[o.Name] {
			// `path.replace(/^\//, '')` changes the path, not what is sent in
			// front of it; behind a written text it may.
			if inside := a.parts(fr, scope, *o.Object, steps-1); len(inside) == 1 && len(inside[0].at) == 1 {
				return inside
			}
		}
		if len(e.Args) == 1 && e.Args[0].Kind == "object" {
			if u := e.Args[0].Properties()["url"]; u.Kind != "" {
				// A package that builds an address from its parts.
				return a.parts(fr, scope, u, steps-1)
			}
		} else if len(e.Args) == 1 && e.Args[0].Kind != "spread_element" && len(a.positions(fr, scope, e.Args[0])) > 0 {
			// `clean(path)`
			return a.parts(fr, scope, e.Args[0], steps-1)
		}
	}
	return opaque()
}

// keepsText are the methods of a text that only change it.
var keepsText = map[string]bool{"replace": true, "replaceAll": true, "trim": true, "trimStart": true, "trimEnd": true, "toString": true, "toLowerCase": true, "slice": true, "substring": true}

func (a addressReader) each(fr *callFrame, scope int, list []facts.RouteExpr, steps int) []addressPart {
	var out []addressPart
	for _, p := range list {
		out = append(out, a.parts(fr, scope, p, steps)...)
	}
	return out
}

// besidePath splits an address at the part that reads p: what stands in front and
// what stands behind, up to the query. ok is false when p is not in the path.
func besidePath(parts []addressPart, p helperPosition) (front, behind []addressPart, ok bool) {
	i := slices.IndexFunc(parts, func(x addressPart) bool { return slices.Contains(x.at, p) })
	if i < 0 || slices.ContainsFunc(parts[:i], func(x addressPart) bool { return strings.ContainsAny(x.text, "?#") }) {
		return nil, nil, false
	}
	front = slices.Clone(parts[:i])
	if len(parts[i].at) > 1 {
		front = append(front, addressPart{})
	}
	for _, x := range parts[i+1:] {
		head, _, query := cutQuery(x.text)
		behind = append(behind, addressPart{text: head, read: x.read})
		if query {
			break
		}
	}
	return joined(front), joined(behind), true
}

func cutQuery(text string) (head, tail string, found bool) {
	i := strings.IndexAny(text, "?#")
	if i < 0 {
		return text, "", false
	}
	return text[:i], text[i+1:], true
}

// joined puts written texts that follow each other together and drops empty
// ones; values that are not read count once.
func joined(parts []addressPart) []addressPart {
	var out []addressPart
	for _, p := range parts {
		p.at = nil
		if p.read && p.text == "" {
			continue
		}
		if n := len(out); n > 0 && out[n-1].read == p.read {
			if p.read && strings.HasSuffix(out[n-1].text, "/") {
				p.text = strings.TrimPrefix(p.text, "/")
			}
			out[n-1].text += p.text
			continue
		}
		out = append(out, p)
	}
	return out
}

// follow finds the requests that send what a function is given at a place.
func (d *helpData) follow(rd *reader, identity string, p helperPosition, steps int) (helperOffer, error) {
	key := identity + "\x00" + p.String()
	if o, ok := d.offers[key]; ok {
		return o, nil
	}
	if steps == 0 {
		return helperOffer{}, nil
	}
	if d.offers == nil {
		d.offers = map[string]helperOffer{}
		d.requestAt = map[helperSite]contract.Node{}
		for _, c := range d.calls {
			if c.Span != nil {
				d.requestAt[helperSite{file: c.File, span: *c.Span}] = c
			}
		}
	}
	// A function that calls itself adds nothing.
	d.offers[key] = helperOffer{complete: true}
	out := helperOffer{complete: true}
	kind, file, _, err := contract.ParseIdentity(identity)
	if _, indexed := d.hashes[file]; err != nil || kind != "function" && kind != "method" || !indexed {
		// Code outside the repository: what it sends is not a request here.
		return out, nil
	}
	f := d.storedFacts(rd, file)
	if f == nil {
		delete(d.offers, key)
		return helperOffer{}, nil
	}
	targets := map[helperSite]string{}
	for _, kind := range []string{"calls", "renders"} {
		edges, err := rd.edges([]string{identity}, kind, store.Outgoing)
		if err != nil {
			return out, err
		}
		for _, e := range edges {
			for _, ev := range e.Evidence {
				targets[helperSite{ev.File, ev.Span, kind == "renders"}] = e.Target
			}
		}
	}
	a, fr := addressReader{f.Routes}, &callFrame{params: f.Routes.Parameters[identity]}
	visit := func(c facts.ClientCall, component bool) error {
		if c.Owner != identity {
			return nil
		}
		site := helperSite{file, c.Span, component}
		if node, stored := d.requestAt[site]; stored && node.Attributes["wrapper"] == nil && !component {
			e, ok := address(c.Expression)
			if !ok {
				return nil
			}
			if front, behind, ok := besidePath(a.parts(fr, c.URLScope, e, addressSteps), p); ok {
				out.reaches = append(out.reaches, helperReach{node, front, behind, a.requestMethod(fr, node, c)})
			}
			return nil
		}
		target := targets[site]
		if target == "" {
			return nil
		}
		for _, h := range a.handed(fr, c, p) {
			inner, err := d.follow(rd, target, h.to, steps-1)
			if err != nil {
				return err
			}
			out.complete = out.complete && inner.complete
			front, behind, ok := besidePath(h.parts, p)
			if !ok {
				continue
			}
			for _, r := range inner.reaches {
				r.front = joined(append(slices.Clone(r.front), front...))
				r.behind = joined(append(slices.Clone(behind), r.behind...))
				r.method = a.through(fr, c, r.method)
				out.reaches = append(out.reaches, r)
			}
		}
		return nil
	}
	for _, c := range f.Routes.Clients {
		if err := visit(c, false); err != nil {
			return out, err
		}
	}
	for _, c := range f.Routes.Elements {
		if err := visit(c, true); err != nil {
			return out, err
		}
	}
	d.offers[key] = out
	return out, nil
}

// handing is a place of another function that a call gives the path to.
type handing struct {
	to    helperPosition
	parts []addressPart
}

func (a addressReader) handed(fr *callFrame, c facts.ClientCall, p helperPosition) []handing {
	var out []handing
	add := func(to helperPosition, e facts.RouteExpr) {
		parts := a.parts(fr, c.URLScope, e, addressSteps)
		if slices.ContainsFunc(parts, func(x addressPart) bool { return slices.Contains(x.at, p) }) {
			out = append(out, handing{to, parts})
		}
	}
	// whole reports an expression that is the object p is a property of.
	whole := func(e facts.RouteExpr) bool {
		q, ok := parameterNamed(fr.params, e.Name)
		return p.key != "" && e.Kind == "identifier" && ok && q == helperPosition{argument: p.argument}
	}
	for i, e := range c.Expression.Args {
		if e.Kind == "spread_element" {
			break
		}
		if whole(e) {
			out = append(out, handing{helperPosition{i, p.key}, []addressPart{{at: []helperPosition{p}}}})
			continue
		}
		if e.Kind != "object" {
			add(helperPosition{argument: i}, e)
			continue
		}
		for _, k := range e.Keywords() {
			if k.Value.Kind == "spread_element" {
				if len(k.Value.Parts()) == 1 && whole(k.Value.Parts()[0]) {
					out = append(out, handing{helperPosition{i, p.key}, []addressPart{{at: []helperPosition{p}}}})
				}
				continue
			}
			if k.Name != "" {
				add(helperPosition{i, k.Name}, entryValue(e, k))
			}
		}
	}
	return out
}

// entryValue is the value of an entry of an object.
func entryValue(e facts.RouteExpr, k facts.RouteKeyword) facts.RouteExpr {
	if k.Value.Kind == "" {
		return e.Properties()[k.Name]
	}
	return k.Value
}

// memberOf is the property name of an expression.
func memberOf(object facts.RouteExpr, name string) facts.RouteExpr {
	return facts.RouteExpr{Kind: "member_expression", Name: name, Object: &object}
}

// entryOf is the value an object gives a name, also written short
// (`{ url }`); the last entry counts.
func entryOf(e facts.RouteExpr, name string) facts.RouteExpr {
	out := e.Properties()[name]
	for _, k := range e.Keywords() {
		if k.Name == name && k.Value.Kind != "" && k.Value.Kind != "spread_element" {
			out = k.Value
		}
	}
	return out
}

// requestMethod is the method a request is sent with.
func (a addressReader) requestMethod(fr *callFrame, node contract.Node, c facts.ClientCall) reachMethod {
	if m, _ := node.Attributes["method"].(string); m != "" && m != "DYNAMIC" {
		return reachMethod{fixed: m}
	}
	args := c.Expression.Args
	if node.Attributes["library"] != "fetch" {
		if len(args) > 0 && args[0].Kind == "object" {
			return a.methodIn(fr, c.URLScope, args[0], "method", "GET")
		}
		return reachMethod{}
	}
	if len(args) == 1 {
		return reachMethod{fixed: "GET"}
	}
	return a.methodIn(fr, c.URLScope, args[1], "method", "GET")
}

// methodIn reads the entry key of an object a call gives, absent where it has
// none.
func (a addressReader) methodIn(fr *callFrame, scope int, e facts.RouteExpr, key, absent string) reachMethod {
	switch {
	case e.Kind == "undefined":
		return reachMethod{fixed: absent}
	case e.Kind != "object":
		if q, ok := parameterNamed(fr.params, e.Name); ok && e.Kind == "identifier" && q.key == "" {
			if _, _, bound := lookup(a.r, scope, e.Name); bound {
				return reachMethod{at: helperPosition{q.argument, key}, given: true, absent: absent}
			}
		}
		return reachMethod{}
	}
	out := reachMethod{fixed: absent}
	for _, k := range e.Keywords() {
		switch {
		case k.Value.Kind == "spread_element":
			out = reachMethod{}
			if len(k.Value.Parts()) == 1 {
				out = a.methodIn(fr, scope, k.Value.Parts()[0], key, absent)
			}
		case k.Name == key:
			out = a.methodValue(fr, scope, entryValue(e, k), absent)
		case k.Name == "":
			return reachMethod{}
		}
	}
	return out
}

// methodValue reads a method: a text, a constant or a parameter.
func (a addressReader) methodValue(fr *callFrame, scope int, e facts.RouteExpr, absent string) reachMethod {
	parts := a.parts(fr, scope, e, helperSteps)
	if len(parts) != 1 {
		return reachMethod{}
	}
	switch p := parts[0]; {
	case p.read && p.text != "":
		return reachMethod{fixed: strings.ToUpper(p.text)}
	case len(p.at) == 1:
		if value, has := defaultOf(fr.params, p.at[0]); has {
			if value.Kind != "literal" {
				return reachMethod{}
			}
			absent = strings.ToUpper(value.Name)
		}
		return reachMethod{at: p.at[0], given: true, absent: absent}
	}
	return reachMethod{}
}

// defaultOf is the value a parameter list gives a place that is left out.
func defaultOf(params []facts.ClientParameter, p helperPosition) (facts.RouteExpr, bool) {
	if p.argument >= len(params) {
		return facts.RouteExpr{}, false
	}
	param := params[p.argument]
	if p.key == "" {
		return param.Default, param.Default.Kind != ""
	}
	if param.Pattern != nil {
		for _, q := range param.Pattern.Properties {
			if q.Key == p.key {
				return q.Default, q.Default.Kind != ""
			}
		}
	}
	return facts.RouteExpr{}, false
}

// through is the method of a request behind a call: what the call gives.
func (a addressReader) through(fr *callFrame, c facts.ClientCall, m reachMethod) reachMethod {
	if !m.given {
		return m
	}
	args := c.Expression.Args
	if slices.ContainsFunc(args, func(x facts.RouteExpr) bool { return x.Kind == "spread_element" }) {
		return reachMethod{}
	}
	if m.at.argument >= len(args) {
		return reachMethod{fixed: m.absent}
	}
	if m.at.key == "" {
		return a.methodValue(fr, c.URLScope, args[m.at.argument], m.absent)
	}
	return a.methodIn(fr, c.URLScope, args[m.at.argument], m.at.key, m.absent)
}

// same reports requests that differ in nothing an entry of clients.wrappers
// says.
func (o helperOffer) same() bool {
	if !o.complete {
		return false
	}
	for _, r := range o.reaches[min(1, len(o.reaches)):] {
		first := o.reaches[0]
		if !reflect.DeepEqual(r.front, first.front) || !reflect.DeepEqual(r.behind, first.behind) || r.method != first.method {
			return false
		}
	}
	return true
}

// writesBehind reports a written text behind the path in one of the requests.
func (o helperOffer) writesBehind() string {
	for _, r := range o.reaches {
		for _, p := range r.behind {
			if p.read {
				return p.text
			}
		}
	}
	return ""
}

// prefix is the text in front of the path, "" when it is not proven whole.
func (o helperOffer) prefix() string {
	if !o.same() || len(o.reaches) == 0 || len(o.reaches[0].behind) > 0 || len(o.reaches[0].front) != 1 || !o.reaches[0].front[0].read {
		return ""
	}
	text := strings.TrimSuffix(o.reaches[0].front[0].text, "/")
	if text == "" || !config.ValidPrefixValue(text) || shownPath(text) != text {
		return ""
	}
	return text
}

// method is the method every request is sent with.
func (o helperOffer) method() reachMethod {
	if !o.same() || len(o.reaches) == 0 {
		return reachMethod{}
	}
	return o.reaches[0].method
}

// seen says what stands around the path where no value is offered.
func (o helperOffer) seen() []string {
	if len(o.reaches) == 0 {
		return nil
	}
	if !o.complete {
		return []string{"The function hands the path on through more functions than Graphvein follows."}
	}
	if !o.same() {
		return []string{"The function sends requests that differ in the method or in the text around the path. An answer describes one of them."}
	}
	var out []string
	r := o.reaches[0]
	if o.prefix() == "" && len(r.front) > 0 && (len(r.front) > 1 || !r.front[0].read) {
		out = append(out, "Graphvein saw "+partWords(r.front)+" in front of the path.")
	}
	if text := o.writesBehind(); text != "" {
		out = append(out, "The function writes `"+shownPath(text)+"` behind the path. An answer cannot say that: the calls would be read without it.")
	} else if len(r.behind) > 0 {
		out = append(out, "Graphvein saw a value it cannot read behind the path.")
	}
	return out
}

func partWords(parts []addressPart) string {
	var words []string
	for _, p := range parts {
		if p.read {
			words = append(words, "`"+shownPath(p.text)+"`")
		} else {
			words = append(words, "a value it cannot read")
		}
	}
	return strings.Join(words, " and then ")
}
