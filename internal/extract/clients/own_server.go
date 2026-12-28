package clients

import (
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/outbound"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Calls that can only go to the program's own server or to its own machine
// (row SO-28 of docs/contract/claims/security-overview.md), although their
// address is not read: such a call is no call to an outside system. Nothing
// here links a call or changes its status.

const (
	// ownServer marks an address that names no host, or the program's own.
	ownServer = "own_server"
	// authorityHost is the loopback host of an address whose port is not read
	// (row OB-A5).
	authorityHost = "authority_host"
	// methodWritten is the method an init object states when the request rows
	// do not prove that the request is sent with it.
	methodWritten = "method_written"
)

// pageOrigins are the spellings of the page's own origin.
var pageOrigins = map[string]bool{"location.origin": true, "window.location.origin": true, "document.location.origin": true, "self.location.origin": true, "globalThis.location.origin": true}

// rooted reports a text that starts a path of the same server.
func rooted(text string) bool {
	return strings.HasPrefix(text, "/") && !strings.HasPrefix(text, "//") && !strings.HasPrefix(text, `/\`)
}

// unreadPath is a value whose rest is not read. It names no host when its
// written start is that of a path.
func unreadPath(start string) baseValues { return baseValues{unread: true, open: !rooted(start)} }

// ownServer reports a value that is empty, a path or the page's own origin,
// whichever of its values holds: a request below it stays on the server that
// serves the page.
func (v baseValues) ownServer() bool {
	if v.open || len(v.origins) > 0 || len(v.local) > 0 || !v.empty && !v.unread && len(v.written)+len(v.settings) == 0 {
		return false
	}
	for _, s := range v.settings {
		if s.environment || !pageOrigins[s.name] {
			return false
		}
	}
	return !slices.ContainsFunc(v.written, func(w writtenBase) bool {
		return !w.page && (w.behind || w.named || w.lead != "" || w.setting != "")
	})
}

// madeRooted reports a parameter that its function first gives a leading
// slash when it has none, and after that only shortens at its end:
//
//	if (!url.startsWith("/")) { url = "/" + url; }
//	if (url.endsWith("/")) { url = url.slice(0, -1); }
//	return url;
func madeRooted(body *parse.Node, src, name string) bool {
	list := uncommented(body)
	if len(list) == 0 || list[0].Kind != "if_statement" || list[0].Fields["alternative"] != nil {
		return false
	}
	code := func(n *parse.Node) string {
		if n == nil || int(n.End) > len(src) {
			return ""
		}
		return strings.ReplaceAll(compact(src[n.Start:n.End]), "'", `"`)
	}
	if code(list[0].Fields["condition"]) != "(!"+name+`.startsWith("/"))` {
		return false
	}
	then := list[0].Fields["consequence"]
	if then != nil && then.Kind == "statement_block" {
		in := uncommented(then)
		if len(in) != 1 {
			return false
		}
		then = in[0]
	}
	if then == nil || then.Kind != "expression_statement" || len(uncommented(then)) != 1 {
		return false
	}
	first := uncommented(then)[0]
	if first.Kind != "assignment_expression" || text(first.Fields["left"]) != name {
		return false
	}
	if v := code(first.Fields["right"]); v != `"/"+`+name && v != "`/${"+name+"}`" {
		return false
	}
	ok := true
	var visit func(n *parse.Node)
	visit = func(n *parse.Node) {
		if n == first {
			return
		}
		switch n.Kind {
		case "assignment_expression":
			if left := n.Fields["left"]; text(left) == name {
				v := code(n.Fields["right"])
				ok = ok && (v == name+".slice(0,-1)" || v == name+`.replace(/\/+$/,"")` || v == name+`.replace(/\/$/,"")`)
			} else if left != nil && left.Kind != "member_expression" && left.Kind != "identifier" {
				ok = ok && !slices.Contains(patternNames(left), name)
			}
		case "augmented_assignment_expression", "update_expression":
			for _, c := range n.Children[:min(1, len(n.Children))] {
				ok = ok && text(c) != name
			}
		}
		for _, c := range n.Children {
			visit(c)
		}
	}
	visit(body)
	return ok
}

// dynamicCall is a call whose address no row reads, kept until every other
// call is read: what follows may read files again.
type dynamicCall struct {
	attrs       map[string]any
	file        string
	scope, urls int
	request     request
}

// markOwn puts row SO-28 on the calls whose address is not read, and the method
// a call's options state on those whose method is not.
func (r *resolver) markOwn(calls []dynamicCall, rules testscope.Rules) {
	for _, c := range calls {
		if q := c.request; c.attrs["method"] == nil && q.library == "fetch" && !q.swr && q.wrapper == "" {
			if m := r.writtenMethod(c); m != "" {
				c.attrs[methodWritten] = m
			}
		}
		paths, _ := c.attrs["paths"].([]map[string]any)
		if c.attrs["status"] != "dynamic" || len(paths) != 1 || paths[0]["template"] != nil || paths[0]["origin"] != nil || !r.urlDecides(c) {
			continue
		}
		if host, own := r.ownAuthority(c, rules); own {
			paths[0][ownServer] = true
			continue
		} else if host != "" {
			paths[0][authorityHost] = host
			continue
		}
		if r.baseValuesOf(baseSource{file: c.file, scope: c.scope, value: c.request.url}).ownServer() {
			paths[0][ownServer] = true
		}
	}
}

// urlDecides reports a request made where its address is written, with no base
// address of its own: fetch, and axios without baseURL whose interceptors write no
// address.
func (r *resolver) urlDecides(c dynamicCall) bool {
	q := c.request
	if q.wrapper != "" || q.handed || q.swr || q.pageOrigin || q.unreadAddress || !r.composedEligible(c.file, c.scope, q) {
		return false
	}
	if q.library != "axios" {
		return true
	}
	if _, ok := property(q.config, "baseURL"); ok || q.object.base != nil || len(q.options) > 0 || r.axiosCallRefused(q.object) {
		return false
	}
	if reading := r.axiosReadingOf(q.object); reading.refused || len(reading.effects) > 0 {
		// An interceptor may send the request elsewhere.
		return false
	}
	_, _, _, written := r.defaultsBase(objectKey(q.object))
	_, _, _, all := r.defaultsBase(defaultOrigin)
	return !written && !all
}

// loopbackLead is an address up to its port, on the program's own machine.
var loopbackLead = regexp.MustCompile(`(?i)^https?://(localhost|127\.\d+\.\d+\.\d+|\[::1\]):$`)

// ownAuthority reads an address whose host is known though its port is not.
// host is a loopback host written out (`http://localhost:${PORT}/x`). own
// reports the address the program itself listens on: host and port are the
// variables it hands to `listen`, and without one the host is this machine
// (`http://${process.env.HOST || 'localhost'}:${process.env.PORT || 5055}/x`).
func (r *resolver) ownAuthority(c dynamicCall, rules testscope.Rules) (host string, own bool) {
	ev := newEvaluation(r)
	ev.paths = true
	values := ev.expression(evaluationContext{file: c.file, scope: c.urls}, c.request.url)
	if ev.exhausted || len(values) == 0 {
		return "", false
	}
	for i, v := range values {
		var parts []piece
		for _, p := range r.pieces(c.file, c.urls, valueExpr(v, c.request.url)) {
			if p.literal && len(parts) > 0 && parts[len(parts)-1].literal {
				parts[len(parts)-1].text += p.text
			} else {
				parts = append(parts, p)
			}
		}
		// pathAt reports that the authority ends before part n.
		pathAt := func(n int) bool {
			return len(parts) == n || parts[n].literal && strings.IndexAny(parts[n].text, "/?#") == 0
		}
		if len(parts) < 2 || !parts[0].literal || parts[1].literal {
			return "", false
		}
		if m := loopbackLead.FindStringSubmatch(parts[0].text); m != nil && pathAt(2) {
			if at := strings.ToLower(m[1]); i == 0 || at == host {
				host = at
				continue
			}
			return "", false
		}
		if len(values) != 1 {
			return "", false
		}
		if s := strings.ToLower(parts[0].text); (s == "http://" || s == "https://") && pathAt(2) {
			hostName, port := r.returnedAuthority(baseSource{file: c.file, scope: c.scope, value: parts[1].expression})
			return "", hostName != "" && port != "" && r.listensOn(c.file, hostName, port, rules)
		}
		if len(parts) < 4 || !strings.EqualFold(parts[0].text, "http://") && !strings.EqualFold(parts[0].text, "https://") || !parts[2].literal || parts[2].text != ":" || parts[3].literal || !pathAt(4) {
			return "", false
		}
		hostName, def := envRead(parts[1].expression)
		port, _ := envRead(parts[3].expression)
		return "", hostName != "" && port != "" && outbound.LoopbackHost(strings.ToLower(def)) && r.listensOn(c.file, hostName, port, rules)
	}
	return host, false
}

// returnedAuthority reads `http://${address()}/x` with a function of the program
// that returns `${host}:${port}`: the variables its two names hold. The host may
// be put in brackets, as an IPv6 address is.
//
//	let host = process.env.HOST || "localhost";
//	if (isIPv6(host)) host = `[${host}]`;
//	const port = Number(process.env.PORT) || 3000;
//	return `${host}:${port}`;
func (r *resolver) returnedAuthority(s baseSource) (host, port string) {
	if s.value.Kind != "call_expression" || len(s.value.Args) > 0 {
		return "", ""
	}
	list, ok := (&baseReader{r: r}).returns(s)
	if !ok || len(list) != 1 || list[0].value.Kind != "template_string" {
		return "", ""
	}
	parts := list[0].value.Parts()
	if len(parts) != 3 || parts[0].Kind != "identifier" || parts[1].Kind != "literal" || parts[1].Name != ":" || parts[2].Kind != "identifier" {
		return "", ""
	}
	read := func(e expr, host bool) string {
		d := r.declared(list[0], e)
		if d.node == nil || !d.plain || d.parameter {
			return ""
		}
		values, _, ok := d.tree.writesOf(e.Name, d.scope)
		if !ok {
			return ""
		}
		name := ""
		for i, v := range values {
			if p := v.Parts(); host && i > 0 && v.Kind == "template_string" && len(p) == 3 && p[0].Name == "[" && p[1].Kind == "identifier" && p[1].Name == e.Name && p[2].Name == "]" {
				continue
			}
			next, def := envRead(withoutNumber(v))
			if i > 0 || host && !outbound.LoopbackHost(strings.ToLower(def)) {
				return ""
			}
			name = next
		}
		return name
	}
	return read(parts[0], true), read(parts[2], false)
}

// withoutNumber takes `Number(...)` and `parseInt(...)` from a value or the left
// side of its default.
func withoutNumber(e expr) expr {
	if e.Kind == "binary_expression" && (e.Operator() == "||" || e.Operator() == "??") && len(e.Parts()) == 2 {
		e.SetParts([]expr{withoutNumber(e.Parts()[0]), e.Parts()[1]})
		return e
	}
	if e.Kind == "call_expression" && e.Object != nil && e.Object.Kind == "identifier" && (e.Object.Name == "Number" || e.Object.Name == "parseInt") && len(e.Args) > 0 {
		return e.Args[0]
	}
	return e
}

// envRead is the variable of `process.env.X` and the default behind `||` or
// `??`.
func envRead(e expr) (name, def string) {
	if e.Kind == "binary_expression" && (e.Operator() == "||" || e.Operator() == "??") && len(e.Parts()) == 2 {
		right := e.Parts()[1]
		if right.Kind != "literal" && right.Kind != "number" {
			return "", ""
		}
		e, def = e.Parts()[0], right.Name
	}
	if m := processEnv.FindStringSubmatch(compact(e.Text)); m != nil && envMember(e) {
		return m[1], def
	}
	return "", ""
}

// listensOn reports a call `x.listen(port, host, ...)` of the program that
// holds a file, whose arguments read the two variables.
func (r *resolver) listensOn(file, host, port string, rules testscope.Rules) bool {
	for _, f := range facts.Paths(r.files) {
		d := r.files[f].Routes
		if d == nil || testscope.Classify(f, rules) == testscope.Test || r.packageDirectory(f) != r.packageDirectory(file) {
			continue
		}
		for _, c := range d.Clients {
			e := c.Expression
			if e.Kind != "call_expression" || e.Object == nil || e.Object.Kind != "member_expression" || e.Object.Name != "listen" || len(e.Args) < 2 {
				continue
			}
			if r.readsEnv(f, c.Scope, e.Args[0], port) && r.readsEnv(f, c.Scope, e.Args[1], host) {
				return true
			}
		}
	}
	return false
}

// readsEnv reports an argument that is an environment variable, with or
// without a default or `Number(...)`, or a name bound once to one.
func (r *resolver) readsEnv(file string, scope int, e expr, name string) bool {
	if e.Kind == "identifier" {
		b, _, ok := r.binding(file, scope, e.Name)
		if !ok || b.Mutable || b.Module != "" {
			return false
		}
		e = b.Value
	}
	read, _ := envRead(withoutNumber(e))
	return read == name
}

// writtenMethod is the method that the init object of a fetch states, when the
// object is a name of any scope that is bound once to a literal and not
// changed. The request rows leave such a method unread where they can't prove
// that the request is sent (rows FI-2 and FI-5 to FI-14).
func (r *resolver) writtenMethod(c dynamicCall) string {
	config := c.request.config
	if config.Kind != "identifier" {
		return ""
	}
	b, _, ok, _ := newEvaluation(r).binding(evaluationContext{file: c.file, scope: c.urls}, config.Name)
	if !ok || b.Module != "" || b.Evaluation == nil {
		return ""
	}
	v := b.Evaluation
	if v.Helper != nil || !v.Constant || !v.Single || v.Mutated || !plainInitObject(v.Value) || v.Escaped && !r.onlyFetched(c) {
		return ""
	}
	method := ""
	for _, entry := range v.Value.Keywords() {
		switch {
		case entry.Name == "method":
			value := entry.Value
			if value.Kind == "" {
				value = v.Value.Properties()["method"]
			}
			method = ""
			if value.Kind == "literal" {
				method, _ = fetchMethodToken(value.Name)
			}
		case entry.Name == "":
			// A spread may give another method.
			method = ""
		}
	}
	return method
}

// onlyFetched reports options that no code but calls of fetch receives.
func (r *resolver) onlyFetched(c dynamicCall) bool {
	d := r.declared(baseSource{file: c.file, scope: c.scope}, c.request.config)
	if d.node == nil || !d.plain || d.parameter {
		return false
	}
	for _, n := range d.tree.reads(d.node.Text, d.scope) {
		if n == d.node {
			continue
		}
		list := d.tree.parents[n]
		if list == nil || list.Kind != "arguments" || d.tree.parents[list] == nil || text(d.tree.parents[list].Fields["function"]) != "fetch" {
			return false
		}
	}
	return true
}

// WrittenMethod is the method a call states in its code, "" for none: the one
// it was read with, or the literal its init holds.
func WrittenMethod(n contract.Node) string {
	if m, _ := n.Attributes["method"].(string); m != "" {
		return m
	}
	if m, _ := n.Attributes[methodWritten].(string); m != "" {
		return m
	}
	text, _ := n.Attributes["method_expression"].(string)
	if m := quotedMethod.FindStringSubmatch(text); m != nil && m[1] == m[3] {
		method, _ := fetchMethodToken(m[2])
		return method
	}
	return ""
}

var quotedMethod = regexp.MustCompile("^(['\"`])([A-Za-z]+)(['\"`])$")
