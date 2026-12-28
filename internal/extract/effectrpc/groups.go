package effectrpc

import (
	"fmt"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// define records the Rpc.make calls of a file (rows ER-P1 to ER-P3).
func (l *linker) define(file string) {
	r := l.in.TypeScript[file].Routes
	if r == nil {
		return
	}
	for _, c := range r.Clients {
		e := c.Expression
		if e.Kind != "call_expression" || e.Object == nil || len(e.Args) == 0 || e.Object.Kind != "identifier" && e.Object.Kind != "member_expression" {
			continue
		}
		name, scope, stream := e.Args[0], c.Scope, ""
		at := file
		switch v := l.eval(file, c.Scope, *e.Object); {
		case v.kind == external && v.name == "rpc.Rpc.make":
			stream = l.stream(file, c.Scope, e.Args[1:])
		case v.kind == external && v.name == "rpc.Rpc.fromTaggedRequest":
			request, options, from, ok := l.taggedRequest(file, c.Scope, e.Args[0])
			if !ok {
				// The group it stands in says so (ER-G4).
				continue
			}
			tag("ER-P5")
			name, at, scope, stream = request, from, 0, l.stream(from, 0, options)
		case v.kind == function:
			m, ok := l.helperOf(v.fn, 0)
			if !ok || m.tag >= len(e.Args) {
				continue
			}
			tag("ER-P6")
			name, stream = e.Args[m.tag], m.stream
			if m.success >= 0 && m.success < len(e.Args) {
				stream = l.schema(file, c.Scope, e.Args[m.success], 0)
			}
		default:
			continue
		}
		p := &procedure{file: file, end: end(e), call: c, test: l.test(file), paths: map[string]bool{}, serverPaths: map[string]bool{}}
		text, origin, ok := l.constant(at, scope, name)
		if !ok || text == "" {
			tag("ER-P2")
			if function, _, prop, ok := l.parameterRoot(file, c.Scope, name); ok && prop == "" && l.makes(file, function, e) {
				// The calls of this function name the procedures.
				continue
			}
			if !p.test {
				l.diagnose(file, diagnosticTag, c.Span, fmt.Sprintf("The name of this procedure, %s, is computed when the code runs, so the procedure is not read.", clients.Compact(name.Text)))
			}
			continue
		}
		if origin != "" {
			tag("ER-P2")
		} else {
			tag("ER-P1")
		}
		p.tag, p.path, p.origin, p.stream = text, text, origin, stream
		l.definitions[fmt.Sprintf("%s:%d", file, end(e))] = p
		l.procedures = append(l.procedures, p)
	}
}

// helper is what a function that returns a procedure takes from its call: the
// number of the parameter that is the name, and of the one that is the success
// schema (-1 when the function writes it, stream then has what it says).
type helper struct {
	tag, success int
	stream       string
}

// helperOf reads a function whose only return is Rpc.make(tag, ...) with one of
// its parameters as the name, or a call of another such function (row ER-P6).
func (l *linker) helperOf(f *functionValue, depth int) (helper, bool) {
	if depth > 3 || len(f.returns) != 1 || f.async || f.effectful {
		return helper{}, false
	}
	r := f.returns[0]
	for r.Kind == "call_expression" && r.Object != nil && r.Object.Kind == "member_expression" && definitionKeepers[r.Object.Name] && r.Object.Object != nil && r.Object.Object.Kind == "call_expression" {
		r = *r.Object.Object
	}
	if r.Kind != "call_expression" || r.Object == nil {
		return helper{}, false
	}
	params := l.index(f.file).signatures[f.scope].params
	parameter := func(e facts.RouteExpr) (int, bool) {
		at, i, prop, ok := l.parameterRoot(f.file, f.scope, e)
		return i, ok && at == f.scope && prop == "" && !params[i].Default && !params[i].Rest
	}
	for _, a := range r.Args {
		if a.Kind == "spread_element" {
			return helper{}, false
		}
	}
	out := helper{success: -1}
	var ok bool
	switch v := l.eval(f.file, f.scope, *r.Object); {
	case v.kind == external && v.name == "rpc.Rpc.make" && len(r.Args) > 0:
		if out.tag, ok = parameter(r.Args[0]); !ok {
			return helper{}, false
		}
		if len(r.Args) > 1 && r.Args[1].Kind == "object" && !r.Args[1].Spread() {
			o := r.Args[1].Properties()
			if success, given := o["success"]; given && o["stream"].Kind != "true" {
				if i, ok := parameter(success); ok && (o["stream"].Kind == "" || o["stream"].Kind == "false") {
					out.success = i
				}
			}
		}
		out.stream = l.stream(f.file, f.scope, r.Args[1:])
	case v.kind == function:
		inner, found := l.helperOf(v.fn, depth+1)
		if !found || inner.tag >= len(r.Args) {
			return helper{}, false
		}
		if out.tag, ok = parameter(r.Args[inner.tag]); !ok {
			return helper{}, false
		}
		out.stream = inner.stream
		if inner.success >= 0 && inner.success < len(r.Args) {
			if i, ok := parameter(r.Args[inner.success]); ok {
				out.success = i
			} else {
				out.stream = l.schema(f.file, f.scope, r.Args[inner.success], 0)
			}
		}
	default:
		return helper{}, false
	}
	return out, true
}

// makes reports a function of a file, by its scope, that is such a helper and whose
// return is or holds the call e.
func (l *linker) makes(file string, scope int, e facts.RouteExpr) bool {
	r := l.in.TypeScript[file].Routes
	var returns []facts.RouteExpr
	for _, s := range r.Scopes {
		for _, b := range s.Bindings {
			if b.Value.Kind == "function" && b.ReturnScope == scope {
				returns = b.Returns
			}
		}
	}
	if returns == nil {
		returns = l.index(file).effect.Returns[l.index(file).signatures[scope].start]
	}
	if len(returns) != 1 || returns[0].Offset > e.Offset || end(returns[0]) < end(e) {
		return false
	}
	_, ok := l.helperOf(&functionValue{file: file, scope: scope, returns: returns}, 0)
	return ok
}

// taggedRequest reads the request class that Rpc.fromTaggedRequest gets (row
// ER-P5): the name that `extends Schema.TaggedRequest<R>()("<name>", options)`
// gives it and its options, with the file they are written in.
func (l *linker) taggedRequest(file string, scope int, e facts.RouteExpr) (name facts.RouteExpr, options []facts.RouteExpr, at string, ok bool) {
	class := ""
	switch {
	case e.Kind == "identifier":
		b, found, known := l.lexical(file, scope, e.Name)
		switch {
		case !known || b.Mutable:
			return name, nil, "", false
		case b.Module != "":
			x := l.in.Modules.ImportBinding(file, b.Module, b.Export, "")
			if x.External || x.Ambiguous || x.Namespace || x.File == "" {
				return name, nil, "", false
			}
			at, class = x.File, x.Name
		case found == 0:
			at, class = file, e.Name
		}
	case e.Kind == "member_expression" && e.Object != nil:
		v := l.eval(file, scope, *e.Object)
		if v.kind != namespace {
			return name, nil, "", false
		}
		x := l.in.Modules.Export(v.file, e.Name)
		if x.External || x.Ambiguous || x.Namespace || x.File == "" {
			return name, nil, "", false
		}
		at, class = x.File, x.Name
	}
	super, found := l.index(at).classes[class]
	if !found || super.Kind != "call_expression" || super.Object == nil || super.Object.Kind != "call_expression" || super.Object.Object == nil || len(super.Args) == 0 {
		return name, nil, "", false
	}
	if v := l.eval(at, 0, *super.Object.Object); v.kind != external || v.name != "effect.Schema.TaggedRequest" {
		return name, nil, "", false
	}
	return super.Args[0], super.Args[1:], at, true
}

// named reports a callee whose last name is one of names, or a plain name,
// which an import may have renamed.
func named(callee facts.RouteExpr, names ...string) bool {
	if callee.Kind == "identifier" {
		return true
	}
	for _, n := range names {
		if callee.Kind == "member_expression" && callee.Name == n {
			return true
		}
	}
	return false
}

// stream reads whether a procedure streams its result (row ER-P3).
func (l *linker) stream(file string, scope int, args []facts.RouteExpr) string {
	tag("ER-P3")
	if len(args) == 0 {
		return "request"
	}
	o := args[0]
	if o.Kind != "object" || o.Spread() {
		return ""
	}
	if s, ok := o.Properties()["stream"]; ok {
		switch s.Kind {
		case "true":
			return "stream"
		case "false":
		default:
			return ""
		}
	}
	success, ok := o.Properties()["success"]
	if !ok {
		return "request"
	}
	return l.schema(file, scope, success, 0)
}

// schema reads what a success schema makes of the procedure: stream for
// RpcSchema.Stream(...), request for a schema class or a value of the
// effect Schema module.
func (l *linker) schema(file string, scope int, e facts.RouteExpr, depth int) string {
	if depth > 6 {
		return ""
	}
	if e.Kind == "identifier" {
		b, at, ok := l.lexical(file, scope, e.Name)
		if !ok || b.Mutable {
			return ""
		}
		if b.Module != "" {
			x := l.in.Modules.ImportBinding(file, b.Module, b.Export, "")
			if x.External || x.Ambiguous || x.Namespace || x.File == "" {
				return ""
			}
			return l.schema(x.File, 0, facts.RouteExpr{Kind: "identifier", Name: x.Name}, depth+1)
		}
		if _, ok := l.index(file).classes[e.Name]; ok && at == 0 {
			// A schema class has fields; a stream schema is made by a call.
			return "request"
		}
		return l.schema(file, at, b.Value, depth+1)
	}
	head := e
	for head.Object != nil && (head.Kind == "call_expression" || head.Kind == "member_expression") {
		if v := l.eval(file, scope, head); v.kind == external {
			switch {
			case v.name == "rpc.RpcSchema.Stream":
				return "stream"
			case len(v.name) > 14 && v.name[:14] == "effect.Schema.":
				return "request"
			}
			return ""
		}
		head = *head.Object
	}
	if head.Kind == "identifier" && head.Name != "" && e.Kind != "identifier" {
		// Order.pipe(...), Order.fields: a value of the schema named first.
		if v := l.eval(file, scope, head); v.kind == namespace && e.Kind == "member_expression" && e.Object.Kind == "identifier" {
			x := l.in.Modules.Export(v.file, e.Name)
			if x.External || x.Ambiguous || x.Namespace || x.File == "" {
				return ""
			}
			return l.schema(x.File, 0, facts.RouteExpr{Kind: "identifier", Name: x.Name}, depth+1)
		}
	}
	return ""
}

var definitionKeepers = map[string]bool{"setSuccess": true, "setError": true, "setPayload": true, "middleware": true, "annotate": true, "annotateMerge": true, "annotateContext": true}

// definitionStep reads a method of a procedure (row ER-P4).
func (l *linker) definitionStep(v value, name, file string, scope int, e facts.RouteExpr) value {
	switch {
	case definitionKeepers[name]:
		tag("ER-P4")
		return value{kind: definition, def: v.def, prefix: v.prefix}
	case name == "prefix" && len(e.Args) == 1:
		if text, _, ok := l.constant(file, scope, e.Args[0]); ok {
			tag("ER-P4")
			return value{kind: definition, def: v.def, prefix: text + v.prefix}
		}
	}
	return value{}
}

var groupKeepers = map[string]bool{"middleware": true, "annotate": true, "annotateRpcs": true, "annotateContext": true, "annotateRpcsContext": true, "annotateMerge": true, "annotateRpcsMerge": true}

// groupStep reads a method of a group (rows ER-G2 and ER-G3).
func (l *linker) groupStep(v value, name, file string, scope int, e facts.RouteExpr) value {
	g := v.group
	switch {
	case groupKeepers[name]:
		tag("ER-G2")
		return value{kind: groupValue, group: g}
	case name == "of" && len(e.Args) == 1:
		tag("ER-H2")
		return l.eval(file, scope, e.Args[0])
	case name == "add":
		tag("ER-G2")
		return value{kind: groupValue, group: l.group(file, scope, e, g, e.Args)}
	case name == "merge":
		tag("ER-G2")
		out := l.newGroup(file, e, g)
		for _, a := range l.spread(file, scope, e.Args, 0) {
			m := l.eval(a.file, a.scope, a.expr)
			if m.kind != groupValue {
				l.open(out, file, scope, e, a)
				continue
			}
			if m.group.open {
				unsettle(out)
			}
			for _, x := range m.group.entries {
				out.entries = with(out.entries, x)
			}
			// A path taken out of one of them may be in an unread part of
			// the other.
			switch {
			case out.open && m.group.open:
				out.omitted = slices.DeleteFunc(out.omitted, func(p string) bool { return !slices.Contains(m.group.omitted, p) })
			case m.group.open:
				out.omitted = append([]string(nil), m.group.omitted...)
			}
			out.parts = append(out.parts, m.group.parts...)
			out.open, out.prefixed, out.foreign = out.open || m.group.open, out.prefixed || m.group.prefixed, out.foreign || m.group.foreign
		}
		return value{kind: groupValue, group: out}
	case name == "omit":
		tag("ER-G2")
		out := l.newGroup(file, e, g)
		for _, a := range e.Args {
			text, _, ok := l.constant(file, scope, a)
			if !ok {
				l.open(out, file, scope, e, part{file, scope, a})
				continue
			}
			var kept []entry
			for _, x := range out.entries {
				if x.path != text {
					kept = append(kept, x)
				}
			}
			out.entries = kept
			out.omitted = append(out.omitted, text)
		}
		return value{kind: groupValue, group: out}
	case name == "prefix" && len(e.Args) == 1:
		text, _, ok := l.constant(file, scope, e.Args[0])
		if !ok {
			return value{}
		}
		tag("ER-G3")
		out := l.newGroup(file, e, nil)
		for _, x := range g.entries {
			out.entries = with(out.entries, entry{text + x.path, x.def.under(text + x.path), x.unsettled})
			l.know(text + x.path)
		}
		out.open, out.prefixed, out.foreign = g.open, true, g.foreign
		return value{kind: groupValue, group: out}
	}
	return value{}
}

// newGroup makes the group of the call e, starting with what from holds.
func (l *linker) newGroup(file string, e facts.RouteExpr, from *group) *group {
	g := &group{file: file}
	if c := l.index(file).ending[end(e)]; c != nil {
		g.line = c.Span.StartLine
		g.name, g.local = l.holder(file, c.Scope, e)
	}
	if from != nil {
		g.entries, g.open, g.prefixed, g.foreign, g.omitted = append([]entry(nil), from.entries...), from.open, from.prefixed, from.foreign, append([]string(nil), from.omitted...)
		g.parts = append([]part(nil), from.parts...)
	}
	return g
}

// holder is the constant or class whose value is e, or starts with e and goes
// on with calls of its methods; local marks one that a function declares.
func (l *linker) holder(file string, scope int, e facts.RouteExpr) (name string, local bool) {
	r, x := l.in.TypeScript[file].Routes, l.index(file)
	for at := scope; at >= 0 && at < len(r.Scopes); at = r.Scopes[at].Parent {
		for n, b := range r.Scopes[at].Bindings {
			if v := b.Value; v.Text != "" && v.Offset == e.Offset && end(v) >= end(e) && (name == "" || n < name) {
				name = n
			}
		}
		if name != "" {
			return name, at != 0
		}
		if _, function := x.signatures[at]; function {
			return "", false
		}
	}
	for n, super := range x.classes {
		if super.Offset == e.Offset && (name == "" || n < name) {
			name = n
		}
	}
	return name, false
}

// built names a group that a function of the repository builds after what holds
// the result of the call e.
func (l *linker) built(v value, file string, scope int, e facts.RouteExpr) value {
	if v.kind != groupValue || v.group.name != "" && !v.group.local {
		return v
	}
	name, local := l.holder(file, scope, e)
	if name == "" {
		return v
	}
	g := *v.group
	g.origin, g.file, g.name, g.local = v.group.root(), file, name, local
	if c := l.index(file).ending[end(e)]; c != nil {
		g.line = c.Span.StartLine
	}
	v.group = &g
	return v
}

// group reads the procedures given to RpcGroup.make or add (row ER-G1).
func (l *linker) group(file string, scope int, e facts.RouteExpr, from *group, args []facts.RouteExpr) *group {
	tag("ER-G1")
	g := l.newGroup(file, e, from)
	for _, a := range l.spread(file, scope, args, 0) {
		v := l.eval(a.file, a.scope, a.expr)
		if v.kind != definition {
			l.open(g, file, scope, e, a)
			continue
		}
		v.def.grouped = true
		path := v.prefix + v.def.tag
		g.entries = with(g.entries, entry{path: path, def: v.def.under(path)})
		l.know(path)
	}
	return g
}

// spread lists arguments with every spread of a constant list of the
// repository replaced by its elements (row ER-G6). Each part says where its
// expression is written.
func (l *linker) spread(file string, scope int, args []facts.RouteExpr, depth int) []part {
	var out []part
	for _, a := range args {
		if list, ok := spreadOf(a); ok && depth < 4 {
			if at, elements, ok := l.elements(file, scope, list, 0); ok {
				tag("ER-G6")
				out = append(out, l.spread(at.file, at.scope, elements, depth+1)...)
				continue
			}
		}
		out = append(out, part{file, scope, a})
	}
	return out
}

// spreadOf is the list of `...list`.
func spreadOf(e facts.RouteExpr) (facts.RouteExpr, bool) {
	switch {
	case e.Kind != "spread_element":
		return facts.RouteExpr{}, false
	case e.Object != nil:
		return *e.Object, true
	case len(e.Parts()) == 1:
		return e.Parts()[0], true
	}
	return facts.RouteExpr{}, false
}

// elements are those of a list that a module constant holds and its file does
// not change, and where they are written.
func (l *linker) elements(file string, scope int, e facts.RouteExpr, depth int) (part, []facts.RouteExpr, bool) {
	switch e.Kind {
	case "member_expression":
		// <module>.LIST
		if e.Object == nil {
			return part{}, nil, false
		}
		v := l.eval(file, scope, *e.Object)
		if v.kind != namespace {
			return part{}, nil, false
		}
		x := l.in.Modules.Export(v.file, e.Name)
		if x.External || x.Ambiguous || x.Namespace || x.File == "" {
			return part{}, nil, false
		}
		file, scope, e = x.File, 0, facts.RouteExpr{Kind: "identifier", Name: x.Name}
	case "identifier":
	default:
		return part{}, nil, false
	}
	at, value, ok := l.fixed(file, scope, e.Name)
	if !ok || at.scope != 0 || depth > 4 {
		return part{}, nil, false
	}
	if value.Kind == "identifier" || value.Kind == "member_expression" {
		return l.elements(at.file, at.scope, value, depth+1)
	}
	list, ok := l.index(at.file).effect.Lists[value.Offset]
	return at, list, ok && strings.HasPrefix(value.Text, "[")
}

// open marks a group with a part that was not read (row ER-G4).
func (l *linker) open(g *group, file string, scope int, e facts.RouteExpr, p part) {
	tag("ER-G4")
	g.open = true
	g.omitted = nil
	g.parts = append(g.parts, p)
	unsettle(g)
	unread := p.expr
	if unread.Kind == "identifier" && l.index(p.file).classes[unread.Name].Kind != "" || unread.Kind == "call_expression" && unread.Object != nil && unread.Object.Name == "fromTaggedRequest" {
		// Rpc.fromTaggedRequest(Request), or the request class itself.
		g.foreign = true
	}
	if c := l.index(file).ending[end(e)]; c != nil && !l.test(file) {
		text := clients.Compact(unread.Text)
		if len(text) > 80 {
			text = text[:77] + "..."
		}
		l.diagnose(file, diagnosticGroup, c.Span, fmt.Sprintf("%s is not read as a part of this group, so the group may have procedures that are not listed.", text))
	}
}

// lookup finds the procedure of a path in a group: closed says whether the
// group was read whole. In an open group a procedure that stands before a part
// that was not read rests on an assumption (row ER-A2), and a path that was not
// seen names the only procedure of its tag (row ER-A1).
func (l *linker) lookup(g *group, path string) (p *procedure, assumed *assumption, closed bool) {
	name := g.title()
	if e := g.at(path); e != nil {
		if !e.unsettled {
			return e.def, nil, !g.open
		}
		tag("ER-A2")
		a := assumePart(path, name, g.file)
		return e.def, &a, false
	}
	if !g.open || slices.Contains(g.omitted, path) || g.prefixed || g.foreign {
		return nil, nil, !g.open
	}
	if p = l.unique(path); p == nil {
		return nil, nil, false
	}
	if l.excludes(g, path) {
		tag("ER-G5")
		return nil, nil, false
	}
	tag("ER-A1")
	a := assumeOpenGroup(path, holder{name, g.file})
	return p, &a, false
}

// unsettle marks every procedure read so far as one a part that was not read
// may replace.
func unsettle(g *group) {
	for i := range g.entries {
		g.entries[i].unsettled = true
	}
}

// unique is the only procedure of the repository with a tag, outside tests
// and cluster entities.
func (l *linker) unique(path string) *procedure {
	var out *procedure
	for _, p := range l.tags[path] {
		if p.test || p.entity {
			continue
		}
		if out != nil {
			return nil
		}
		out = p
	}
	return out
}

// know records a path a client can have a procedure under.
func (l *linker) know(path string) {
	l.members[path] = true
	if dot := strings.Index(path, "."); dot >= 0 {
		l.members[path[dot+1:]] = true
	}
}
