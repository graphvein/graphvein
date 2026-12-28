package effectrpc

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/extract/rpc"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// Forms of an rpc_call.
const (
	formClient = "client"
	formFlat   = "flat"
	formHelper = "helper"
)

// sent is one call of a procedure.
type sent struct {
	call facts.ClientCall
	form string
	// path is the tag, "" for a computed one.
	path   string
	method string
	status string
	target *procedure
	// assumes makes the link inferred.
	assumes []assumption
	// text is what the node is named by.
	text string
}

// callsOf collects the calls of a file.
func (l *linker) callsOf(file string) {
	r := l.in.TypeScript[file].Routes
	if r == nil {
		return
	}
	var out []sent
	for i := range r.Clients {
		c := &r.Clients[i]
		if c.Expression.Kind != "call_expression" || c.Expression.Object == nil {
			continue
		}
		if s, ok := l.read(file, c); ok {
			s.call = *c
			out = append(out, s)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i].call.Span, out[j].call.Span
		if a.StartLine != b.StartLine {
			return a.StartLine < b.StartLine
		}
		return a.StartColumn < b.StartColumn
	})
	for _, s := range out {
		if s.target == nil {
			continue
		}
		s.target.called = true
		if !l.test(file) && !slices.ContainsFunc(s.assumes, func(a assumption) bool { return a.id != AssumeType }) {
			// A client known by its type alone is found here.
			s.target.rooted = true
			s.target.paths[s.path] = true
		}
	}
	l.pending[file] = out
}

// mayName reports an expression that can hold the tag of a procedure: a
// known tag, or a name that ends like a constant one is written as.
func (l *linker) mayName(e facts.RouteExpr) bool {
	switch e.Kind {
	case "literal":
		return l.members[e.Name]
	case "identifier", "member_expression":
		if l.constantNames == nil {
			l.constantNames = map[string]bool{}
			for _, p := range l.procedures {
				if p.origin != "" {
					l.constantNames[p.origin[strings.LastIndexAny(p.origin, "#.")+1:]] = true
				}
			}
		}
		return l.constantNames[e.Name]
	}
	return false
}

// read finds the procedure a call runs, if it is a call of a client or of a
// function that calls one.
func (l *linker) read(file string, c *facts.ClientCall) (sent, bool) {
	callee := *c.Expression.Object
	if callee.Kind == "await_expression" && callee.Object != nil {
		callee = *callee.Object
	}
	switch callee.Kind {
	case "member_expression":
		if l.members[callee.Name] || l.aliases[callee.Name] {
			if v := l.eval(file, c.Scope, callee); v.kind == client && !v.client.flat && len(v.path) > 0 {
				return l.direct(file, c, callee, v)
			}
		}
	case "subscript_expression":
		if v := l.eval(file, c.Scope, callee); v.kind == client && !v.client.flat && len(v.path) > 0 {
			return l.direct(file, c, callee, v)
		}
	}
	if callee.Kind == "identifier" {
		// const save = client.Save; save(...)
		if b, _, ok := l.lexical(file, c.Scope, callee.Name); ok && !b.Mutable && (b.Value.Kind == "member_expression" && l.members[b.Value.Name] || b.Value.Kind == "subscript_expression") {
			if v := l.eval(file, c.Scope, callee); v.kind == client && !v.client.flat && len(v.path) > 0 && !v.dynamic {
				return l.direct(file, c, callee, v)
			}
		}
	}
	args := c.Expression.Args
	named := false
	for _, a := range args {
		named = named || l.mayName(a)
		if tagHook != nil && a.Kind == "member_expression" && l.members[a.Name] && l.eval(file, c.Scope, a).kind == client {
			tag("ER-U2")
		}
		if a.Kind == "object" {
			for _, p := range a.Properties() {
				named = named || l.mayName(p)
			}
		}
	}
	if len(args) == 0 || !named {
		return sent{}, false
	}
	v := l.eval(file, c.Scope, callee)
	if v.kind == client && v.client.flat && len(v.path) == 0 {
		s := sent{form: formFlat, status: rpc.StatusDynamic, text: clients.Compact(callee.Text), assumes: v.client.assumes}
		if text, _, ok := l.constant(file, c.Scope, args[0]); ok {
			tag("ER-C3")
			s.path = text
			s.text += "(" + text + ")"
			l.match(&s, v.client.group)
		}
		return s, true
	}
	if v.kind == function {
		return l.helped(file, c, callee, v)
	}
	tag("ER-D")
	return sent{}, false
}

// direct reads <client>.<Tag>(...) (row ER-C2).
func (l *linker) direct(file string, c *facts.ClientCall, callee facts.RouteExpr, v value) (sent, bool) {
	path := v.path[0]
	assumes := v.client.assumes
	switch {
	case v.dynamic:
		// A key that is a parameter makes the function around it a helper;
		// its calls are the records.
		for _, k := range l.keyedCall(file, c) {
			if _, _, _, ok := l.parameterRoot(file, k.Scope, k.Key); ok {
				return sent{}, false
			}
		}
		return sent{form: formClient, status: rpc.StatusDynamic, text: clients.Compact(callee.Text)}, true
	case v.client.nested && len(v.path) == 2:
		path = v.path[0] + "." + v.path[1]
	case len(v.path) != 1:
		return sent{}, false
	}
	tag("ER-C2")
	s := sent{form: formClient, path: path, text: clients.Compact(callee.Text), assumes: assumes}
	l.match(&s, v.client.group)
	return s, true
}

// match finds the procedure of a path in the group of a client.
func (l *linker) match(s *sent, g *group) {
	p, assumed, closed := l.lookup(g, s.path)
	switch {
	case p != nil && !p.entity:
		s.status, s.target = rpc.StatusLinked, p
		if assumed != nil {
			s.assumes = append(s.assumes, *assumed)
		}
	case closed:
		s.status = rpc.StatusUnmatched
	default:
		s.status = rpc.StatusServerUnproven
	}
}

// helped reads a call of a function that calls the procedure one of its
// arguments names (rows ER-F1 to ER-F3).
func (l *linker) helped(file string, c *facts.ClientCall, callee facts.RouteExpr, f value) (sent, bool) {
	name := callee.Name
	if name == "" {
		name = clients.Compact(callee.Text)
	}
	var best *sent
	rank := 0
	for _, s := range l.sends[functionKey(f.fn)] {
		e, whole, ok := argument(c, s.param, s.prop)
		if !ok || whole {
			continue
		}
		text, origin, ok := l.constant(file, c.Scope, e)
		if !ok || !l.members[text] {
			continue
		}
		out := sent{form: formHelper, method: name, path: text, text: name + "(" + text + ")", assumes: append([]assumption(nil), f.assumes...)}
		hard, never := false, false
		for _, g := range s.guards {
			_, answer := l.carried(file, c, g)
			hard, never = hard || answer == undecided, never || answer == excluded
		}
		if never {
			continue
		}
		level := 0
		if s.client != nil {
			out.assumes = append(out.assumes, s.client.assumes...)
			if f.declared && !slices.ContainsFunc(out.assumes, func(a assumption) bool { return a.id == AssumeType }) {
				out.assumes = append(out.assumes, assumeType(s.client.group))
			}
			l.match(&out, s.client.group)
			if out.target == nil {
				continue
			}
			level = 3
			if hard {
				tag("ER-F2")
				out.assumes = append(out.assumes, assumeCondition(text, name))
				level = 2
			} else {
				tag("ER-F1")
			}
		} else {
			p := l.unique(text)
			if p == nil || origin == "" || p.origin != origin {
				continue
			}
			tag("ER-F3")
			out.status, out.target, level = rpc.StatusLinked, p, 1
			out.assumes = append(out.assumes, assumeHelper(text, name))
		}
		if best != nil && level == rank && best.target != out.target {
			return sent{}, false
		}
		if level > rank {
			best, rank = &out, level
		}
	}
	if best == nil {
		return sent{}, false
	}
	return *best, true
}

func (l *linker) emitCall(file string, s sent, test bool, repeats map[string]int) {
	if s.target == nil {
		s.assumes = nil
	}
	c := s.call
	name := "RPC " + s.text
	qualified := facts.Join(c.OwnerName, name)
	repeats[qualified]++
	if n := repeats[qualified]; n > 1 {
		qualified += fmt.Sprintf("@%d", n)
	}
	identity := facts.ID(rpc.KindCall, file, qualified)
	attrs := map[string]any{"framework": Framework, "transport": Framework, "form": s.form, "method": nil, "path": nil, "status": s.status}
	if s.method != "" {
		attrs["method"] = s.method
	}
	if s.path != "" {
		attrs["path"] = s.path
	}
	if c.Guarded {
		attrs["conditional"] = true
	}
	if test {
		attrs["scope"] = "test"
	}
	span := c.Span
	owner := c.Owner
	if owner == "" {
		owner = facts.ID("file", file, file)
	}
	l.edges = append(l.edges, facts.Edge("contains", owner, identity, file, span))
	if s.target != nil {
		edge := facts.Edge(rpc.EdgeCalls, identity, s.target.identity, file, span)
		if len(s.assumes) > 0 {
			edge.Provenance, edge.Confidence = "inferred", confidence(s.assumes)
			attrs["assumes"], attrs["assumption_texts"] = texts(s.assumes)
		}
		l.edges = append(l.edges, edge)
	}
	l.nodes = append(l.nodes, contract.Node{Type: "node", Kind: rpc.KindCall, Level: 4, Identity: identity, Name: name, QualifiedName: qualified, File: file, Span: &span, ContentHash: c.Hash, Attributes: attrs})
}
