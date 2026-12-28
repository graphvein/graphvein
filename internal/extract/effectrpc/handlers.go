package effectrpc

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/rpc"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// handled is one entry of a handlers object: value is read in file and scope.
type handledTag struct {
	tag   string
	file  string
	scope int
	value facts.RouteExpr
	span  contract.Span
	// unread marks an entry that a later part of the object may replace.
	unread bool
}

// handlersOf reads the layers that implement a group (rows ER-H1 to ER-H3).
func (l *linker) handlersOf(file string) {
	test := l.test(file)
	for _, c := range l.in.TypeScript[file].Routes.Clients {
		e := c.Expression
		if e.Kind != "call_expression" || e.Object == nil || e.Object.Kind != "member_expression" || e.Object.Object == nil || len(e.Args) == 0 {
			continue
		}
		name := e.Object.Name
		if name != "toLayer" && name != "toHandlers" && name != "toHandlersContext" && name != "toLayerHandler" {
			continue
		}
		g := l.eval(file, c.Scope, *e.Object.Object)
		if g.kind != groupValue {
			continue
		}
		var list []handledTag
		if name == "toLayerHandler" {
			if text, _, ok := l.constant(file, c.Scope, e.Args[0]); ok && len(e.Args) == 2 {
				tag("ER-H3")
				list = []handledTag{{tag: text, file: file, scope: c.Scope, value: e.Args[1], span: c.Span}}
			}
		} else {
			tag("ER-H1")
			var read bool
			if list, read = l.handlerEntries(file, c.Scope, e.Args[0], 0); !read {
				// Every procedure of the group has a handler here, too.
				for _, x := range g.group.entries {
					list = append(list, handledTag{tag: x.path, file: file, span: c.Span, unread: true})
				}
			}
		}
		layer := l.boundTo(file, c)
		for _, h := range list {
			p, assumed, _ := l.lookup(g.group, h.tag)
			if p == nil {
				continue
			}
			out := handler{file: h.file, span: h.span, unread: true}
			if !h.unread {
				out = l.handlerOf(h)
			}
			out.test, out.layer, out.layerFile, out.tag = test, layer, file, h.tag
			if assumed != nil {
				out.assumes = append(out.assumes, *assumed)
			}
			p.handlers = append(p.handlers, out)
		}
	}
}

// boundTo is the module constant whose value holds the call, "" for none.
func (l *linker) boundTo(file string, c facts.ClientCall) string {
	out := ""
	for name, b := range l.in.TypeScript[file].Routes.Scopes[0].Bindings {
		if v := b.Value; v.Kind != "" && v.Text != "" && v.Offset <= c.Expression.Offset && end(v) >= end(c.Expression) && (out == "" || name < out) {
			out = name
		}
	}
	return out
}

// handlerEntries reads the object that maps tags to handlers; read is false
// for an object that was not read. An entry before a spread or a computed key
// that was not read is an unread one.
func (l *linker) handlerEntries(file string, scope int, e facts.RouteExpr, depth int) (out []handledTag, read bool) {
	if depth > 6 {
		return nil, false
	}
	v := l.eval(file, scope, e)
	if v.kind == effect || v.kind == service {
		v = l.gives(v)
	}
	if v.kind != object {
		return nil, false
	}
	if v.file != file || v.expr.Offset != e.Offset {
		tag("ER-H2")
	}
	set := func(h handledTag) {
		for i := range out {
			if out[i].tag == h.tag {
				out[i] = h
				return
			}
		}
		out = append(out, h)
	}
	unsettle := func() {
		for i := range out {
			out[i].unread = true
		}
	}
	for _, x := range l.index(v.file).effect.Objects[v.expr.Offset] {
		switch {
		case x.Spread:
			list, ok := l.handlerEntries(v.file, v.scope, x.Value, depth+1)
			if !ok {
				unsettle()
			}
			for _, h := range list {
				set(h)
			}
			continue
		case x.Computed != nil:
			text, _, ok := l.constant(v.file, v.scope, *x.Computed)
			if !ok {
				unsettle()
				continue
			}
			x.Key = text
		}
		set(handledTag{tag: x.Key, file: v.file, scope: v.scope, value: x.Value, span: contract.Span{StartLine: x.Line, StartColumn: x.Column, EndLine: x.EndLine, EndColumn: x.EndColumn}})
	}
	return out, true
}

// handlerOf finds the function or constant a handler entry names.
func (l *linker) handlerOf(h handledTag) handler {
	out := handler{file: h.file, span: h.span, value: h.value}
	e := h.value
	if e.Kind == "as_expression" || e.Kind == "satisfies_expression" || e.Kind == "non_null_expression" {
		if inner, ok := l.unwrap(h.file, e); ok {
			e = inner
		}
	}
	switch e.Kind {
	case "identifier":
		b, at, ok := l.lexical(h.file, h.scope, e.Name)
		if !ok || b.Mutable {
			return out
		}
		if b.Module != "" {
			if x := l.in.Modules.ImportBinding(h.file, b.Module, b.Export, ""); !x.External && !x.Ambiguous && !x.Namespace {
				out.identity = l.named(x.File, x.Name, x.Identity)
			}
		} else if at == 0 {
			out.identity = l.named(h.file, e.Name, "")
		} else if b.Value.Kind == "function" {
			// A function declared beside the handlers, inside the function
			// that builds them.
			out.identity = l.local(h.file, b.ReturnScope)
		}
	case "member_expression":
		if e.Object != nil {
			if v := l.eval(h.file, h.scope, *e.Object); v.kind == namespace {
				if x := l.in.Modules.Export(v.file, e.Name); !x.External && !x.Ambiguous && !x.Namespace {
					out.identity = l.named(x.File, x.Name, x.Identity)
				}
			}
		}
	case "arrow_function", "function_expression", "generator_function":
		out.inline = true
	case "method_definition":
		out.inline = true
		for _, n := range l.in.TypeScript[h.file].Nodes {
			if n.Kind == "method" && n.Span != nil && *n.Span == h.span {
				out.identity, out.inline = n.Identity, false
			}
		}
	case "call_expression":
		// Effect.fn(...)(function* ...), or a function that makes the handler.
		if v := l.eval(h.file, h.scope, e); v.kind == function {
			out.inline, out.body = true, v.fn
		}
	}
	return out
}

// named is the node of a module's function or constant.
func (l *linker) named(file, name, identity string) string {
	if kind, _, _, err := contract.ParseIdentity(identity); err == nil && (kind == "function" || kind == "variable") {
		return identity
	}
	found := ""
	for _, n := range l.in.TypeScript[file].Nodes {
		if n.QualifiedName == name && (n.Kind == "function" || n.Kind == "variable") {
			if found != "" {
				return ""
			}
			found = n.Identity
		}
	}
	return found
}

// local is the node of the function with the scope at.
func (l *linker) local(file string, at int) string {
	start := l.in.TypeScript[file].Routes.Scopes[at].Start
	for owner, scope := range l.in.TypeScript[file].Routes.ParameterScopes {
		if scope == at && start >= 0 {
			return owner
		}
	}
	return ""
}

// handled writes the handlers of a procedure to its attributes and edges
// (rows ER-H1, ER-H4 and ER-H5). A handler in test code counts only for a
// procedure of test code.
func (l *linker) handled(p *procedure, attrs map[string]any) {
	var list []handler
	seen := map[string]int{}
	for _, h := range p.handlers {
		key := h.file + " " + h.identity
		if h.identity == "" {
			key = fmt.Sprintf("%s %v %s", h.file, h.unread, h.value.Text)
		}
		if h.test != p.test {
			continue
		}
		at, again := seen[key]
		if !again {
			seen[key] = len(list)
			list = append(list, h)
			continue
		}
		if list[at].span == h.span {
			// One entry, registered through another group, too.
			list[at].assumes = throughBoth(p.path, list[at].assumes, h.assumes)
		}
	}
	if len(list) > 1 {
		tag("ER-H4")
		var used []handler
		for _, h := range list {
			if h.layer == "" || l.referenced(h.layerFile, h.layer) {
				used = append(used, h)
			}
		}
		if len(used) > 0 {
			list = used
		}
	}
	sort.SliceStable(list, func(i, j int) bool {
		if list[i].file != list[j].file {
			return list[i].file < list[j].file
		}
		return list[i].span.StartLine < list[j].span.StartLine
	})
	for _, h := range list {
		switch {
		case h.unread:
			continue
		case h.identity == "" && h.body != nil:
			l.functionCalls(p, h, h.body)
		case h.identity == "" && h.inline:
			nested := map[string]bool{}
			for _, n := range l.in.TypeScript[h.file].Nodes {
				if n.Span != nil && (n.Kind == "function" || n.Kind == "method") && inside(*n.Span, h.span) {
					nested[n.Identity] = true
				}
			}
			l.bodyCalls(p, h, h.file, func(c facts.ClientCall) bool { return inside(c.Span, h.span) && !nested[c.Owner] })
		}
		if h.identity == "" {
			continue
		}
		if kind, file, name, err := contract.ParseIdentity(h.identity); err == nil && kind == "variable" {
			// A constant that holds Effect.fn(...)(function* ...) is no
			// function node, so what it calls is the procedure's.
			if v := l.resolve(file, 0, name); v.kind == function {
				l.functionCalls(p, h, v.fn)
			}
		}
		edge := facts.Edge(rpc.EdgeExposes, h.identity, p.identity, h.file, h.span)
		if len(h.assumes) > 0 {
			edge.Provenance, edge.Confidence = "inferred", confidence(h.assumes)
		}
		l.edges = append(l.edges, edge)
	}
	if len(list) != 1 {
		if len(list) > 1 {
			attrs["handler_count"] = len(list)
		}
		return
	}
	h := list[0]
	if h.unread {
		return
	}
	if h.identity != "" {
		attrs["handler"] = h.identity
	} else if h.inline {
		attrs["handler_inline"] = true
	}
	attrs["handler_file"], attrs["handler_line"] = h.file, h.span.StartLine
	if len(h.assumes) > 0 {
		attrs["assumes"], attrs["assumption_texts"] = texts(h.assumes)
	}
}

// throughBoth is what a handler rests on that is registered through two
// groups: nothing when one of them certainly holds the procedure, and that one
// of them does when both are open.
func throughBoth(path string, a, b []assumption) []assumption {
	switch {
	case len(a) == 0 || len(b) == 0:
		return nil
	case len(a) != 1 || len(b) != 1 || len(a[0].groups) == 0 || len(b[0].groups) == 0:
		return a
	}
	groups := a[0].groups
	for _, g := range b[0].groups {
		if !slices.Contains(groups, g) {
			groups = append(groups[:len(groups):len(groups)], g)
		}
	}
	return []assumption{assumeOpenGroup(path, groups...)}
}

func texts(list []assumption) (ids, out []string) {
	for _, a := range list {
		ids, out = append(ids, a.id), append(out, a.text)
	}
	return ids, out
}

// importers are the exports that production code outside their file reads:
// names by "<file>#<name>", and files that are imported or exported again as a
// whole, or loaded when the code runs.
type importers struct {
	names map[string]bool
	whole map[string]bool
}

// referenced reports a module constant that its own file reads or that another
// file outside tests may read.
func (l *linker) referenced(file, name string) bool {
	if countWord(string(l.in.Sources[file]), name) > 1 {
		return true
	}
	if l.importers == nil {
		x := &importers{names: map[string]bool{}, whole: map[string]bool{}}
		l.importers = x
		for from, f := range l.in.TypeScript {
			if l.test(from) {
				continue
			}
			whole := func(module string) {
				if target := l.in.Modules.Resolve(from, module); target.File != "" {
					x.whole[target.File] = true
				}
			}
			for _, imp := range f.Imports {
				for _, exported := range imp.Bindings {
					if exported == "*" {
						whole(imp.Module)
					} else if b := l.in.Modules.ImportBinding(from, imp.Module, exported, ""); b.Namespace {
						x.whole[b.File] = true
					} else if b.File != "" && !b.External {
						x.names[b.File+"#"+b.Name] = true
					}
				}
			}
			for _, c := range f.ExportClauses {
				if c.Module != "" && (c.Star || c.Namespace) {
					whole(c.Module)
				}
			}
			if f.Actions != nil {
				for _, module := range f.Actions.Loads {
					whole(module)
				}
			}
		}
	}
	return l.importers.names[file+"#"+name] || l.importers.whole[file]
}

func countWord(source, name string) int {
	n := 0
	word := func(b byte) bool {
		return b == '_' || b == '$' || b >= '0' && b <= '9' || b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z'
	}
	for at := 0; ; {
		i := strings.Index(source[at:], name)
		if i < 0 {
			return n
		}
		i += at
		at = i + len(name)
		if (i == 0 || !word(source[i-1])) && (at == len(source) || !word(source[at])) {
			n++
		}
	}
}

// inside reports a span within another.
func inside(s, outer contract.Span) bool {
	return (s.StartLine > outer.StartLine || s.StartLine == outer.StartLine && s.StartColumn >= outer.StartColumn) &&
		(s.EndLine < outer.EndLine || s.EndLine == outer.EndLine && s.EndColumn <= outer.EndColumn)
}

// under reports a scope that is another one or lies in it.
func (l *linker) under(file string, scope, outer int) bool {
	r := l.in.TypeScript[file].Routes
	for at := scope; at >= 0 && at < len(r.Scopes); at = r.Scopes[at].Parent {
		if at == outer {
			return true
		}
	}
	return false
}

// functionCalls is bodyCalls for the calls of a function. A call in a function
// inside it with a node of its own is that function's.
func (l *linker) functionCalls(p *procedure, h handler, f *functionValue) {
	scopes := l.in.TypeScript[f.file].Routes.ParameterScopes
	l.bodyCalls(p, h, f.file, func(c facts.ClientCall) bool {
		at, named := scopes[c.Owner]
		return l.under(f.file, c.Scope, f.scope) && !(named && at != f.scope && l.under(f.file, at, f.scope))
	})
}

// bodyCalls links a procedure to the functions its handler calls, for a
// handler that is no function node (row ER-H5). in reports a call of the
// handler.
func (l *linker) bodyCalls(p *procedure, h handler, file string, in func(facts.ClientCall) bool) {
	seen := map[string]bool{}
	for _, c := range l.in.TypeScript[file].Routes.Clients {
		e := c.Expression
		if e.Kind != "call_expression" || e.Object == nil || !in(c) {
			continue
		}
		target := ""
		switch callee := *e.Object; callee.Kind {
		case "identifier":
			b, at, ok := l.lexical(file, c.Scope, callee.Name)
			switch {
			case !ok || b.Mutable:
			case b.Module != "":
				if x := l.in.Modules.ImportBinding(file, b.Module, b.Export, ""); !x.External && !x.Ambiguous && !x.Namespace && !x.Aliased {
					target = x.Identity
				}
			case at == 0 && b.Value.Kind == "function":
				target = l.named(file, callee.Name, "")
			}
		case "member_expression":
			if callee.Object != nil && callee.Object.Kind == "identifier" {
				if v := l.eval(file, c.Scope, *callee.Object); v.kind == namespace {
					if x := l.in.Modules.Export(v.file, callee.Name); !x.External && !x.Ambiguous && !x.Namespace && !x.Aliased {
						target = x.Identity
					}
				}
			}
		}
		if kind, _, _, err := contract.ParseIdentity(target); err != nil || kind != "function" || seen[target] {
			continue
		}
		seen[target] = true
		tag("ER-H5")
		edge := facts.Edge("calls", p.identity, target, file, c.Span)
		if len(h.assumes) > 0 {
			edge.Provenance, edge.Confidence = "inferred", confidence(h.assumes)
		}
		l.edges = append(l.edges, edge)
	}
}
