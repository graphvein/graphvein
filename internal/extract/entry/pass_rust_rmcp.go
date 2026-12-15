package entry

import (
	"fmt"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file reads rmcp's tool routers (rows EMR-V1, EMR-K1, EMR-R1,
// EMR-R2, EMR-C1, EMR-H1, EMR-P1, EMR-P2, EMR-U1, EMR-D of
// docs/contract/claims/entry-rust.md): the `#[tool_router]` impls of a
// server type, their `#[tool]` methods, and the routers a `#[tool_handler]`
// serves. Tools are claimed per server type (not per program).

// rsRouter is one `#[tool_router]` impl.
type rsRouter struct {
	f       *rsFile
	impl    int
	name    string
	typeID  string
	tools   []*rsTool
	unread  bool
	cond    bool
	assumes rsSet
	ver     rsVer
}

// rsTool is one `#[tool]` method of a router.
type rsTool struct {
	f           *rsFile
	item        int
	name        string
	title       string
	readOnly    *bool
	destructive *bool
	cond        bool
	assumes     rsSet
	shadowed    bool
	served      *bool
	// fieldCond marks a tool a field router serves in some of the field's
	// initialisers only (EMR-C1, field form); changed a literal run-time
	// change of its name (EMR-U1).
	fieldCond    bool
	changed      bool
	unread       bool
	changedUnkno bool
	// fieldAssumes are what a field router's proof rests on (EA-1).
	fieldAssumes rsSet
}

// rmcpAttr reports whether an attribute resolves to an rmcp-macros
// attribute macro of a name (through rmcp's re-export or rmcp-macros).
func (p *rsPass) rmcpAttr(f *rsFile, span facts.RsSpan, a facts.RsAttr, want string) bool {
	last := a.Path
	if i := strings.LastIndex(last, "::"); i >= 0 {
		last = last[i+2:]
	}
	if last != want {
		return false
	}
	crate, name, ok := p.r.EntryExternal(f.path, span.Contract(), a.Path)
	if !ok || crate != "rmcp" && crate != "rmcp_macros" {
		return false
	}
	if i := strings.LastIndex(name, "::"); i >= 0 {
		name = name[i+2:]
	}
	if name != want {
		return false
	}
	row, ok := rsAPI("rmcp-macros", want)
	return ok && row.Class == "read"
}

// rmcpKeys reads an rmcp attribute's keys against the audit's key rows of
// a struct (ToolAttribute, ToolRouterAttribute, ToolHandlerAttribute);
// ok false for a key the audit does not list or refuses.
func rmcpKeys(a facts.RsAttr, table string) ([]rsKey, bool) {
	keys, ok := rsKeys(a)
	if !ok {
		return nil, false
	}
	for _, k := range keys {
		row, ok := rsAPI("rmcp-macros", table+"."+k.Key)
		if !ok || row.Class == "refuse" {
			return nil, false
		}
	}
	return keys, true
}

// runRmcp reads every router of the read files and emits its tools.
func (p *rsPass) runRmcp() {
	var routers []*rsRouter
	intercept := map[string]bool{}
	type handler struct {
		f      *rsFile
		impl   int
		typeID string
		terms  []string
		known  bool
		// field is the router field a handler serves (EMR-C1, field
		// form), "" for a router expression.
		field string
	}
	var handlers []handler
	for _, file := range p.order {
		f := p.files[file]
		if _, compiled := p.prod[file]; !compiled {
			continue
		}
		for i, it := range f.e.Items {
			if it.Kind != facts.RsItemImpl || it.Type == nil || it.Type.Kind != facts.RsType {
				continue
			}
			st := f.itemCfg(i)
			if st.test {
				continue
			}
			ty, ok := p.typeThrough(f, it.Span, it.Type.Name, 0)
			if !ok {
				continue
			}
			typeID := ty.f.ids[ty.i]
			// A hand-written call_tool, list_tools or get_tool on the type
			// intercepts the routers (EMR-C1).
			if it.Trait != nil {
				for _, m := range f.e.Items {
					if m.Parent == i+1 && m.Kind == facts.RsItemFn && (m.Name == "call_tool" || m.Name == "list_tools" || m.Name == "get_tool") {
						intercept[typeID] = true
					}
				}
				if strings.HasSuffix(it.Trait.Name, "Service") {
					intercept[typeID] = true
				}
			}
			for _, a := range it.Attrs {
				switch {
				case p.rmcpAttr(f, it.Span, a, "tool_router"):
					tag("EMR-K1")
					r := p.router(f, i, a, typeID, st.cfg)
					routers = append(routers, r)
					if r.serverHandler() {
						handlers = append(handlers, handler{f, i, typeID, []string{r.name}, true, ""})
					}
				case p.rmcpAttr(f, it.Span, a, "tool_handler"):
					tag("EMR-C1")
					terms, known := p.handlerRouter(f, it, a)
					field := ""
					if !known {
						field = p.handlerField(f, it, a)
						known = field != ""
					}
					handlers = append(handlers, handler{f, i, typeID, terms, known, field})
				}
			}
		}
	}
	// Served sets (EMR-C1): the routers a handler of the type names, by
	// function, in order (the right operand of `+` wins a name).
	p.fieldRouters = routers
	for _, h := range handlers {
		if !h.known || intercept[h.typeID] {
			continue
		}
		if h.field != "" {
			p.serveField(routers, h.typeID, h.field)
			continue
		}
		var chain []*rsRouter
		ok := true
		for _, term := range h.terms {
			var found *rsRouter
			for _, r := range routers {
				if r.typeID == h.typeID && r.name == term {
					if found != nil {
						ok = false
					}
					found = r
				}
			}
			if found == nil || found.unread {
				ok = false
				break
			}
			chain = append(chain, found)
		}
		if !ok {
			continue
		}
		seen := map[string]*rsTool{}
		for _, r := range chain {
			for _, t := range r.tools {
				if prior, dup := seen[t.name]; dup && !prior.cond && !t.cond {
					tag("EMR-P1")
					prior.shadowed = true
					p.b.Diagnose(t.f.path, "warning", CodeToolDuplicate, fmt.Sprintf("rmcp: the tool %q is routed twice on one server: the later route replaces the earlier", t.name))
				}
				seen[t.name] = t
				v := true
				t.served = &v
			}
		}
	}
	// EMR-U1: run-time changes of a router reach only a router kept in a
	// field; a served `Self::r()` is built afresh for every request, so
	// they change none of the tools claimed here.
	for _, file := range p.order {
		for i := range p.files[file].e.Funcs {
			for _, c := range p.files[file].e.Funcs[i].Calls {
				switch c.Call.Name {
				case "remove_route", "disable_route", "enable_route", "with_disabled":
					if c.Call.Kind == facts.RsMethod {
						tag("EMR-U1")
					}
				}
			}
		}
	}
	for _, r := range routers {
		if intercept[r.typeID] {
			r.unread = true
		}
		p.emitRouter(r)
	}
}

// serverHandler reports `#[tool_router(server_handler)]`.
func (r *rsRouter) serverHandler() bool {
	it := r.f.e.Items[r.impl]
	for _, a := range it.Attrs {
		keys, _ := rsKeys(a)
		for _, k := range keys {
			if k.Key == "server_handler" && k.Form == rsKeyFlag && rmcpMacrosLine(r.ver.readVersion("rmcp-macros")) >= 2 {
				return true
			}
		}
	}
	return false
}

// router reads one `#[tool_router]` impl and its tools.
func (p *rsPass) router(f *rsFile, impl int, a facts.RsAttr, typeID string, cond bool) *rsRouter {
	it := f.e.Items[impl]
	r := &rsRouter{f: f, impl: impl, name: "tool_router", typeID: typeID, cond: cond || p.prod[f.path], assumes: rsSet{}}
	r.ver = p.rmcpVersion(f.path)
	if !r.ver.ok {
		tag("EMR-V1")
		r.unread = true
		return r
	}
	keys, ok := rmcpKeys(a, "ToolRouterAttribute")
	if !ok {
		tag("EMR-D")
		r.unread = true
		return r
	}
	for _, k := range keys {
		if k.Key == "router" {
			if k.Form != rsKeyAssign || len(k.Value) != 1 || k.Value[0].Kind != facts.RsTokIdent {
				r.unread = true
				return r
			}
			r.name = k.Value[0].Text
		}
	}
	if f.itemMacroAttrs(impl, func(x facts.RsAttr) bool { return x.Path == a.Path }) || len(rsAttrs(it.Attrs, "cfg_attr")) > 0 {
		tag("EMR-D")
		r.assumes.add("EA-1")
	}
	for i, m := range f.e.Items {
		if m.Parent != impl+1 || m.Kind != facts.RsItemFn {
			continue
		}
		var toolAttr *facts.RsAttr
		other := false
		for j := range m.Attrs {
			x := m.Attrs[j]
			switch {
			case p.rmcpAttr(f, m.Span, x, "tool"):
				toolAttr = &m.Attrs[j]
			case rsAttrInert(x) || x.Path == "cfg":
			default:
				other = true
			}
		}
		if toolAttr == nil {
			continue
		}
		tag("EMR-R1")
		t := &rsTool{f: f, item: i, name: strings.TrimPrefix(m.Name, "r#"), cond: r.cond || rsCfgOf(m.Attrs).cfg, assumes: rsSet{}}
		if strings.HasPrefix(m.Name, "r#") || other {
			// EMR-H1, A10: the macro still routes the method; its name or
			// handler is not read.
			r.unread = true
		}
		keys, ok := rmcpKeys(*toolAttr, "ToolAttribute")
		if !ok {
			tag("EMR-D")
			r.unread = true
			continue
		}
		for _, k := range keys {
			switch k.Key {
			case "name":
				s, ok := rsTokString(k.Value)
				if !ok || k.Form != rsKeyAssign {
					r.unread = true
				} else {
					t.name = s
				}
			case "title":
				tag("EMR-R2")
				if s, ok := rsTokString(k.Value); ok && k.Form == rsKeyAssign {
					t.title = s
				}
			case "annotations":
				tag("EMR-R2")
				if k.Form != rsKeyCall {
					continue
				}
				inner, ok := rsKeyList(k.Value)
				if !ok {
					continue
				}
				for _, ik := range inner {
					v, isBool := rsTokBool(ik.Value)
					if !isBool || ik.Form != rsKeyAssign {
						continue
					}
					switch ik.Key {
					case "read_only_hint":
						t.readOnly = &v
					case "destructive_hint":
						t.destructive = &v
					}
				}
			case "input_schema", "output_schema":
				tag("EMR-P2")
				t.assumes.add("EA-3")
			}
		}
		// EMR-P2 (proposed): from rmcp 1.8.0 a route checks the input
		// schema its parameter types give when it is built, and panics on
		// an invalid one: a tool with parameters holds under EA-3.
		if m.Record > 0 && len(f.e.Funcs[m.Record-1].Params) > 0 && !rsSemverLess(mustSemver(r.ver.readVersion("rmcp")), [3]int{1, 8, 0}) {
			tag("EMR-P2")
			t.assumes.add("EA-3")
		}
		r.tools = append(r.tools, t)
	}
	// EMR-P1 within one router: a later route of a name replaces the
	// earlier.
	seen := map[string]*rsTool{}
	for _, t := range r.tools {
		if prior, dup := seen[t.name]; dup {
			tag("EMR-P1")
			if prior.cond || t.cond {
				prior.unread, t.unread = true, true
			} else {
				prior.shadowed = true
				p.b.Diagnose(f.path, "warning", CodeToolDuplicate, fmt.Sprintf("rmcp: the tool %q is routed twice in one router: the later route replaces the earlier", t.name))
			}
		}
		seen[t.name] = t
	}
	return r
}

func mustSemver(v string) [3]int {
	s, _ := rsSemver(v)
	return s
}

// handlerRouter reads the router a `#[tool_handler]` serves (EMR-C1):
// `router = Self::r()` or a parenthesised `+` chain of such calls; the
// default of the version's line (`Self::tool_router()` from rmcp-macros
// 1.4.0; the field `self.tool_router` before, not read).
func (p *rsPass) handlerRouter(f *rsFile, it facts.RsEntryItem, a facts.RsAttr) ([]string, bool) {
	ver := p.rmcpVersion(f.path)
	if !ver.ok {
		return nil, false
	}
	if it.Trait == nil {
		return nil, false
	}
	crate, name, ok := p.r.EntryExternal(f.path, it.Span.Contract(), it.Trait.Name)
	if !ok || crate != "rmcp" || !strings.HasSuffix(name, "ServerHandler") {
		return nil, false
	}
	keys, ok := rmcpKeys(a, "ToolHandlerAttribute")
	if !ok {
		return nil, false
	}
	for _, k := range keys {
		if k.Key == "router" {
			if k.Form != rsKeyAssign {
				return nil, false
			}
			return rsRouterTerms(k.Value)
		}
	}
	if rmcpMacrosLine(ver.readVersion("rmcp-macros")) >= 2 {
		return []string{"tool_router"}, true
	}
	return nil, false
}

// rsRouterTerms reads `Self::a()`, `(Self::a() + Self::b())` as router
// function names.
func rsRouterTerms(v []facts.RsToken) ([]string, bool) {
	if len(v) == 1 && v[0].Kind == facts.RsTokTree && v[0].Text == "(" {
		v = v[0].Tokens
	}
	var out []string
	i := 0
	for {
		if i+1 < len(v) && v[i].Kind == facts.RsTokIdent && v[i].Text == "Self" {
			i++
		} else {
			return nil, false
		}
		// `::` as one token or two.
		switch {
		case i < len(v) && v[i].Kind == facts.RsTokPunct && v[i].Text == "::":
			i++
		case i+1 < len(v) && v[i].Text == ":" && v[i+1].Text == ":":
			i += 2
		default:
			return nil, false
		}
		if i+1 >= len(v) || v[i].Kind != facts.RsTokIdent || v[i+1].Kind != facts.RsTokTree || v[i+1].Text != "(" || len(v[i+1].Tokens) != 0 {
			return nil, false
		}
		out = append(out, v[i].Text)
		i += 2
		if i == len(v) {
			return out, true
		}
		if v[i].Kind != facts.RsTokPunct || v[i].Text != "+" {
			return nil, false
		}
		i++
	}
}

// emitRouter emits a router's tools.
func (p *rsPass) emitRouter(r *rsRouter) {
	if !r.ver.ok {
		return
	}
	for _, t := range r.tools {
		if t.served == nil {
			// No handler of the type is proven to serve the router: the
			// route may never be listed (EMR-C1), so no tool is claimed.
			tag("EMR-C1")
			continue
		}
		exist := rsSet{}.union(r.assumes).union(t.assumes)
		if r.ver.ea2 {
			exist.add("EA-2")
		}
		for _, id := range rsSortedKeys(t.fieldAssumes) {
			exist.add(id)
		}
		h := Handler{Kind: HandlerUnproven}
		if !r.unread && !t.unread && !t.shadowed && t.f.ids[t.item] != "" {
			tag("EMR-H1")
			h = Handler{Kind: HandlerFunction, Identity: t.f.ids[t.item]}
		}
		extra := map[string]any{}
		if r.unread {
			extra["tools_unread"] = true
		}
		if t.shadowed {
			extra["shadowed"] = true
		}
		owner := ""
		if r.f.path == t.f.path {
			for _, n := range t.f.nodes {
				if n.Identity == r.typeID {
					owner = r.typeID
				}
			}
		}
		it := t.f.e.Items[t.item]
		tool := Tool{
			Site: p.site(t.f, it.Span, owner), Row: "EMR-R1", Name: t.name, Library: "rmcp", Title: t.title,
			ReadOnly: t.readOnly, Destructive: t.destructive, Conditional: t.cond || t.fieldCond, Handler: h, Served: t.served,
			RuntimeChanged: t.changed,
			VersionBasis:   BasisLockfile, Extra: extra,
		}
		if len(exist) > 0 {
			band, ok := p.b.admitted(RustInferred, "rmcp", exist.list()...)
			if !ok {
				continue
			}
			tool.Inference = r.ver.inference(exist, band)
		}
		p.b.Tool(tool)
	}
}

// rsSortedKeys returns a map's keys sorted.
func rsSortedKeys(m map[string]bool) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// serveField marks the tools a router field serves (EMR-C1, field form):
// for each initialiser of the field, the routers it names in `+` order
// (the right operand wins a name, EMR-P1), less the names its router
// function removes; a tool served by some initialisers only is
// conditional. With several initialisers, a name routed twice in one of
// them gets no verdict (both handlers unproven).
func (p *rsPass) serveField(routers []*rsRouter, typeID, field string) {
	fs, ok := p.fieldServe(typeID, field)
	if !ok {
		return
	}
	var chains [][]*rsRouter
	for _, in := range fs.inits {
		var chain []*rsRouter
		for _, term := range in.terms {
			var found *rsRouter
			for _, r := range routers {
				if r.typeID == typeID && r.name == term {
					if found != nil {
						return
					}
					found = r
				}
			}
			if found == nil || found.unread {
				return
			}
			chain = append(chain, found)
		}
		chains = append(chains, chain)
	}
	count := map[*rsTool]int{}
	for k, chain := range chains {
		seen := map[string]*rsTool{}
		for _, r := range chain {
			for _, t := range r.tools {
				if fs.inits[k].removed[t.name] {
					continue
				}
				if prior, dup := seen[t.name]; dup && !prior.cond && !t.cond {
					tag("EMR-P1")
					if len(chains) > 1 {
						prior.unread, t.unread = true, true
					} else {
						prior.shadowed = true
						p.b.Diagnose(t.f.path, "warning", CodeToolDuplicate, fmt.Sprintf("rmcp: the tool %q is routed twice on one server: the later route replaces the earlier", t.name))
					}
				}
				seen[t.name] = t
			}
		}
		for _, t := range seen {
			count[t]++
		}
	}
	for t, n := range count {
		tag("EMR-C1")
		v := true
		t.served = &v
		t.fieldCond = n < len(chains)
		t.changed = fs.changed[t.name]
		t.fieldAssumes = fs.assumes
	}
}
