package entry

import (
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file reads a router a `#[tool_handler]` serves through a field of
// the server type (row EMR-C1, field form: the default `self.tool_router`
// of rmcp-macros 1.0.0..1.3.0, or `router = self.<field>`): the field is
// private to the server type's crate, so every write of it is code of
// that crate, and the set it serves is proven only when every occurrence
// of the field there is one the rows read (closed by occurrence, as the
// dispatch's values are).

// rsFieldInit is one struct-literal initialiser of the field: the routers
// it combines (in `+` order) and the tool names a router function removes
// from that combination before returning it.
type rsFieldInit struct {
	terms   []string
	removed map[string]bool
}

// rsFieldServe is what the occurrences of a router field prove.
type rsFieldServe struct {
	inits []rsFieldInit
	// changed are the tool names a literal run-time change removes or
	// disables (`self.f.map.remove("x")`, `self.f.remove_route("x")`):
	// EMR-U1, `runtime_changed: true`.
	changed map[string]bool
	// assumes are added to every tool served (EA-1: a macro of the crate
	// whose tokens the capture does not keep may write the field).
	assumes rsSet
}

// rsFieldReads are the router methods a read of the field may call: they
// return or look up and change no route (rmcp's `ToolRouter`: the rows of
// docs/contract/claims/entry-rust.md, section "rmcp: router semantics").
var rsFieldReads = map[string]bool{"list_all": true, "get": true, "has_route": true, "is_disabled": true, "call": true, "clone": true}

// rsFieldChanges are the run-time changes EMR-U1 reads with a literal
// tool name.
var rsFieldChanges = map[string]bool{"remove_route": true, "disable_route": true}

// handlerField reads a `#[tool_handler]` router written `self.<field>`
// (`router = self.f`), or the field default of rmcp-macros 1.0.0..1.3.0;
// "" when the router is no field.
func (p *rsPass) handlerField(f *rsFile, it facts.RsEntryItem, a facts.RsAttr) string {
	ver := p.rmcpVersion(f.path)
	if !ver.ok || it.Trait == nil {
		return ""
	}
	crate, name, ok := p.r.EntryExternal(f.path, it.Span.Contract(), it.Trait.Name)
	if !ok || crate != "rmcp" || !strings.HasSuffix(name, "ServerHandler") {
		return ""
	}
	keys, ok := rmcpKeys(a, "ToolHandlerAttribute")
	if !ok {
		return ""
	}
	for _, k := range keys {
		if k.Key != "router" {
			continue
		}
		v := k.Value
		if k.Form == rsKeyAssign && len(v) == 3 && v[0].Kind == facts.RsTokIdent && v[0].Text == "self" &&
			v[1].Kind == facts.RsTokPunct && v[1].Text == "." && v[2].Kind == facts.RsTokIdent {
			return strings.TrimPrefix(v[2].Text, "r#")
		}
		return ""
	}
	if rmcpMacrosLine(ver.readVersion("rmcp-macros")) < 2 {
		return "tool_router"
	}
	return ""
}

// fieldServe proves the routers a field of a server type holds (EMR-C1,
// field form). The type is a struct of the repository with the named
// field, not `pub` (so only its crate writes it), deriving nothing but
// std's Debug and Clone and with no `Default` impl; then every occurrence
// of the field in the crate's code outside test code is one of: a
// struct-literal initialiser of the type whose value is a router
// expression (rsRouterValue), a read `self.f.m(..)` with m in
// rsFieldReads, or a literal run-time change (EMR-U1). Any other
// occurrence (an assignment, a borrow, a shorthand or base initialiser, a
// macro naming it), an unread file of the crate or an unread initialiser
// leaves the set unproven (ok false).
func (p *rsPass) fieldServe(typeID, field string) (rsFieldServe, bool) {
	out := rsFieldServe{changed: map[string]bool{}, assumes: rsSet{}}
	ref, ok := p.byID[typeID]
	if !ok {
		return out, false
	}
	st := ref.f.e.Items[ref.i]
	if st.Kind != facts.RsItemStruct || st.Shape != "named" {
		return out, false
	}
	declared := false
	for _, fd := range st.Fields {
		if fd.Name == field {
			declared = true
			if fd.Vis != "" && fd.Vis != "pub(crate)" && fd.Vis != "pub(super)" && fd.Vis != "pub(self)" {
				return out, false
			}
		}
	}
	if !declared {
		return out, false
	}
	for _, a := range st.Attrs {
		if a.Path != "derive" {
			continue
		}
		for _, d := range a.Derives {
			if d != "Debug" && d != "Clone" || p.r.EntryScanned(ref.f.path, st.Span.Contract(), d) {
				return out, false
			}
		}
	}
	scope := p.crateOf(ref.f.path)
	if len(scope) == 0 {
		return out, false
	}
	for _, file := range scope {
		f := p.files[file]
		if f == nil {
			// A file of the crate without a payload: its occurrences are
			// not read.
			return out, false
		}
		for i, it := range f.e.Items {
			if it.Kind == facts.RsItemImpl && it.Trait != nil && it.Type != nil && it.Type.Kind == facts.RsType && !f.itemCfg(i).test {
				last := it.Trait.Name
				if j := strings.LastIndex(last, "::"); j >= 0 {
					last = last[j+2:]
				}
				if t, ok := p.typeThrough(f, it.Span, it.Type.Name, 0); last == "Default" && (!ok || t.f.ids[t.i] == typeID) {
					return out, false
				}
			}
		}
		for mi, m := range f.e.Macros {
			if m.Func > 0 && p.testRecord(f, m.Func-1) || m.Func == 0 && f.macroInTest(mi) {
				continue
			}
			if rsTokensName(m.Tokens, field) || m.Read == facts.RsReadStd && strings.TrimPrefix(strings.TrimPrefix(strings.TrimPrefix(m.Name, "::"), "std::"), "core::") == "include" {
				// A macro naming the field, or `include!` (the included
				// text is code of the crate the capture did not read).
				return out, false
			}
			if m.Read == "" {
				out.assumes.add("EA-1")
			}
		}
		for rec := range f.e.Funcs {
			if p.testRecord(f, rec) {
				continue
			}
			if !p.fieldRecord(f, rec, typeID, field, &out) {
				return out, false
			}
		}
	}
	return out, len(out.inits) > 0
}

// crateOf returns the files of every crate (a program's or a library the
// programs link) holding a file, sorted.
func (p *rsPass) crateOf(file string) []string {
	var roots []string
	for _, prog := range p.r.EntryPrograms() {
		roots = append(roots, prog.File)
		roots = append(roots, p.r.EntryLibraries(prog.File)...)
	}
	set := map[string]bool{}
	seen := map[string]bool{}
	for _, root := range roots {
		if seen[root] {
			continue
		}
		seen[root] = true
		files := p.r.EntryCrateFiles(root)
		if _, ok := files[file]; !ok {
			continue
		}
		for f := range files {
			set[f] = true
		}
	}
	out := make([]string, 0, len(set))
	for f := range set {
		out = append(out, f)
	}
	sort.Strings(out)
	return out
}

// testRecord reports a record inside test code (its function item or an
// item around it, or the file, carries `#[cfg(test)]` or `#[test]`).
func (p *rsPass) testRecord(f *rsFile, rec int) bool {
	for r := rec; r >= 0 && r < len(f.e.Funcs); r = f.e.Funcs[r].Parent - 1 {
		if it := f.e.Funcs[r].Item - 1; it >= 0 {
			return f.itemCfg(it).test
		}
	}
	return rsCfgOf(f.e.Inner).test
}

// fieldRecord reads the occurrences of a field in one record; false for
// one the rows do not read.
func (p *rsPass) fieldRecord(f *rsFile, rec int, typeID, field string, out *rsFieldServe) bool {
	r := &f.e.Funcs[rec]
	for _, s := range r.Stores {
		if rsNamesField(&s.Target, field) {
			return false
		}
	}
	// A struct pattern binding the field (`let T { f, .. } = &mut x;`).
	for _, b := range r.Bindings {
		if rsPatternField(b.Pattern, field) {
			return false
		}
	}
	for _, pm := range r.Params {
		if rsPatternField(&pm.Pattern, field) {
			return false
		}
	}
	for _, m := range r.Matches {
		for _, a := range m.Arms {
			if rsPatternField(&a.Pattern, field) {
				return false
			}
		}
	}
	for _, b := range r.Blocks {
		if rsPatternField(b.Cond, field) {
			return false
		}
	}
	for _, u := range r.Uses {
		i := slices.Index(u.Path, field)
		if i < 0 {
			if u.Name == field && u.Ctx == facts.RsCtxMacro {
				return false
			}
			continue
		}
		if i != 0 || u.Ctx != facts.RsCtxRecv {
			return false
		}
		// The method call the occurrence is the receiver of (a receiver's
		// path ends before the method): `x.f.m(..)` or `x.f.map.remove(..)`.
		c, ok := rsRecvCall(r, u)
		if !ok {
			return false
		}
		switch {
		case len(u.Path) == 1 && rsFieldReads[c.Call.Name]:
		case len(u.Path) == 1 && rsFieldChanges[c.Call.Name] || len(u.Path) == 2 && u.Path[1] == "map" && c.Call.Name == "remove":
			if len(c.Call.Args) != 1 || c.Call.Args[0].Kind != facts.RsString || c.Call.Args[0].Name != "" {
				return false
			}
			tag("EMR-U1")
			out.changed[c.Call.Args[0].Value] = true
		default:
			return false
		}
	}
	for _, sv := range r.Structs {
		if sv.Value == nil || sv.Value.Kind != facts.RsStruct {
			continue
		}
		var init *facts.RsExpr
		base := false
		for j := range sv.Value.Args {
			a := &sv.Value.Args[j]
			switch {
			case a.Kind == facts.RsInit && a.Name == field:
				init = a
			case a.Kind == facts.RsBase:
				base = true
			}
		}
		if init == nil && !base {
			continue
		}
		t, ok := p.structType(f, rec, sv.Span, sv.Value.Name)
		if !ok {
			if init != nil {
				// A literal of some type with a field of the name: it may
				// be the server type's.
				return false
			}
			continue
		}
		if t != typeID {
			continue
		}
		if base || init.Object == nil || init.Object.Kind == facts.RsIdent && init.Object.Name == field {
			return false
		}
		fi, ok := p.routerValue(f, rec, init.Object, typeID, 0)
		if !ok {
			return false
		}
		out.inits = append(out.inits, fi)
	}
	return true
}

// rsNamesField reports a place expression that reads or writes a field of
// a name (`x.f`, `x.f.g`, `x.f[i]`, through references).
func rsNamesField(x *facts.RsExpr, field string) bool {
	for x != nil {
		switch x.Kind {
		case facts.RsFieldX:
			if x.Name == field {
				return true
			}
			x = x.Object
		case facts.RsIndex, facts.RsRefExpr, facts.RsUnary:
			x = x.Object
		default:
			return false
		}
	}
	return false
}

// rsRecvCall returns the method call whose receiver is occurrence u:
// the smallest call of the record holding the occurrence's span whose
// receiver is the occurrence's field path.
func rsRecvCall(r *facts.RsEntryFunc, u facts.RsEntryUse) (facts.RsEntryCall, bool) {
	var found facts.RsEntryCall
	ok := false
	for _, c := range r.Calls {
		if c.Call.Kind != facts.RsMethod || !rsWithin(u.Span, c.Span) || !rsFieldPath(c.Call.Object, u.Name, u.Path) {
			continue
		}
		if !ok || rsWithin(c.Span, found.Span) {
			found, ok = c, true
		}
	}
	return found, ok
}

// rsFieldPath reports an expression `name.p0.p1..` (through references).
func rsFieldPath(x *facts.RsExpr, name string, path []string) bool {
	x = rsStripRef(x)
	for i := len(path) - 1; i >= 0; i-- {
		if x == nil || x.Kind != facts.RsFieldX || x.Name != path[i] {
			return false
		}
		x = rsStripRef(x.Object)
	}
	return isIdent(x, name)
}

// structType resolves a struct literal's path to a type identity (`Self`
// in an impl: the impl's self type).
func (p *rsPass) structType(f *rsFile, rec int, span facts.RsSpan, path string) (string, bool) {
	if path == "Self" {
		impl, ok := p.recordImpl(f, rec)
		if !ok {
			return "", false
		}
		path, span = impl.Type.Name, impl.Span
	}
	t, ok := p.typeThrough(f, span, path, 0)
	if !ok {
		return "", false
	}
	return t.f.ids[t.i], true
}

// recordImpl returns the impl item a record's function is a method of
// (a closure's enclosing function's).
func (p *rsPass) recordImpl(f *rsFile, rec int) (facts.RsEntryItem, bool) {
	for r := rec; r >= 0 && r < len(f.e.Funcs); r = f.e.Funcs[r].Parent - 1 {
		it := f.e.Funcs[r].Item - 1
		if it < 0 {
			continue
		}
		parent := f.e.Items[it].Parent - 1
		if parent < 0 || f.e.Items[parent].Kind != facts.RsItemImpl || f.e.Items[parent].Type == nil || f.e.Items[parent].Type.Kind != facts.RsType {
			return facts.RsEntryItem{}, false
		}
		return f.e.Items[parent], true
	}
	return facts.RsEntryItem{}, false
}

// routerValue reads a router expression written in a record: a `+` chain
// of calls `Self::r()` (or `T::r()`) of the server type's router
// functions, or a call of such a function of the type without arguments
// whose body is one (routerFunc). Calls are the record's (RsRef).
func (p *rsPass) routerValue(f *rsFile, rec int, x *facts.RsExpr, typeID string, depth int) (rsFieldInit, bool) {
	terms, ok := p.routerChain(f, rec, x, typeID)
	if ok {
		return rsFieldInit{terms: terms, removed: map[string]bool{}}, true
	}
	if depth > 0 || x.Kind != facts.RsRef {
		return rsFieldInit{}, false
	}
	r := &f.e.Funcs[rec]
	if x.Ref < 1 || x.Ref > len(r.Calls) {
		return rsFieldInit{}, false
	}
	c := r.Calls[x.Ref-1]
	name, ok := p.selfCall(f, rec, c, typeID)
	if !ok {
		return rsFieldInit{}, false
	}
	fn, ok := p.typeFunc(typeID, name)
	if !ok {
		return rsFieldInit{}, false
	}
	return p.routerFunc(fn, typeID)
}

// routerChain reads `Self::a() + Self::b() + ..` as router names.
func (p *rsPass) routerChain(f *rsFile, rec int, x *facts.RsExpr, typeID string) ([]string, bool) {
	switch x.Kind {
	case facts.RsBinary:
		if x.Name != "+" || len(x.Args) != 2 {
			return nil, false
		}
		left, ok := p.routerChain(f, rec, &x.Args[0], typeID)
		if !ok {
			return nil, false
		}
		right, ok := p.routerChain(f, rec, &x.Args[1], typeID)
		if !ok {
			return nil, false
		}
		return append(left, right...), true
	case facts.RsRef:
		r := &f.e.Funcs[rec]
		if x.Ref < 1 || x.Ref > len(r.Calls) {
			return nil, false
		}
		name, ok := p.selfCall(f, rec, r.Calls[x.Ref-1], typeID)
		if !ok || !p.isRouterFn(typeID, name) {
			return nil, false
		}
		return []string{name}, true
	}
	return nil, false
}

// selfCall returns the function name of a call `Self::g()` or `T::g()`
// without arguments, T resolving to the server type.
func (p *rsPass) selfCall(f *rsFile, rec int, c facts.RsEntryCall, typeID string) (string, bool) {
	if c.Call.Kind != facts.RsCall || len(c.Call.Args) != 0 {
		return "", false
	}
	ty, name, ok := rsSplitLast(rsCalleePath(c.Call))
	if !ok || strings.Contains(ty, "::") {
		return "", false
	}
	t, ok := p.structType(f, rec, c.Span, ty)
	if !ok || t != typeID {
		return "", false
	}
	return name, true
}

// isRouterFn reports a `#[tool_router]` function of the type: a router of
// the type read by EMR-K1 has that name (decided against the routers in
// runRmcp).
func (p *rsPass) isRouterFn(typeID, name string) bool {
	for _, r := range p.fieldRouters {
		if r.typeID == typeID && r.name == name {
			return true
		}
	}
	return false
}

// typeFunc returns the one function of a name defined by an impl of the
// type in the read files (none or several: false).
func (p *rsPass) typeFunc(typeID, name string) (rsFn, bool) {
	var found rsFn
	n := 0
	for _, file := range p.order {
		f := p.files[file]
		for _, it := range f.e.Items {
			if it.Kind != facts.RsItemFn || it.Name != name || it.Parent == 0 {
				continue
			}
			impl := f.e.Items[it.Parent-1]
			if impl.Kind != facts.RsItemImpl || impl.Type == nil || impl.Type.Kind != facts.RsType {
				continue
			}
			t, ok := p.typeThrough(f, impl.Span, impl.Type.Name, 0)
			if !ok {
				if slices.Contains(impl.Generics, impl.Type.Name) {
					return rsFn{}, false
				}
				continue
			}
			if t.f.ids[t.i] != typeID || it.Record == 0 {
				continue
			}
			found, n = rsFn{f, it.Record - 1}, n+1
		}
	}
	return found, n == 1
}

// routerFunc reads a router function's body: its tail value a router
// chain, or `let mut r = <chain>;` followed by statements
// `r.remove_route("x");` and the tail `r` (the removed names leave that
// initialiser's set). Nothing else may run in the body.
func (p *rsPass) routerFunc(fn rsFn, typeID string) (rsFieldInit, bool) {
	r := fn.body()
	if len(r.Blocks) != 1 || len(r.Tries)+len(r.Matches)+len(r.Suspends)+len(r.Exits)+len(r.Stores)+len(r.Structs) > 0 {
		return rsFieldInit{}, false
	}
	for _, m := range fn.f.e.Macros {
		if m.Func == fn.rec+1 {
			return rsFieldInit{}, false
		}
	}
	for i := range fn.f.e.Funcs {
		if fn.f.e.Funcs[i].Parent == fn.rec+1 {
			return rsFieldInit{}, false
		}
	}
	var tail *facts.RsExpr
	for _, j := range r.Jumps {
		if j.Kind != facts.RsJumpTail || j.Block != 0 || tail != nil {
			return rsFieldInit{}, false
		}
		tail = j.Value
	}
	if tail == nil {
		return rsFieldInit{}, false
	}
	if tail.Kind != facts.RsIdent {
		if len(r.Bindings) > 0 {
			return rsFieldInit{}, false
		}
		terms, ok := p.routerChain(fn.f, fn.rec, tail, typeID)
		if !ok || len(r.Calls) != len(terms) {
			return rsFieldInit{}, false
		}
		return rsFieldInit{terms: terms, removed: map[string]bool{}}, true
	}
	if len(r.Bindings) != 1 {
		return rsFieldInit{}, false
	}
	b := r.Bindings[0]
	if b.Kind != facts.RsBindLet || len(b.Names) != 1 || b.Names[0] != tail.Name || b.Value == nil || b.Block != 0 ||
		b.Pattern != nil && b.Pattern.Kind != facts.RsBind {
		return rsFieldInit{}, false
	}
	terms, ok := p.routerChain(fn.f, fn.rec, b.Value, typeID)
	if !ok {
		return rsFieldInit{}, false
	}
	out := rsFieldInit{terms: terms, removed: map[string]bool{}}
	changes := 0
	for _, c := range r.Calls {
		if c.Call.Kind != facts.RsMethod {
			continue
		}
		if c.Call.Name != "remove_route" || !c.Statement || c.Block != 0 || !isIdent(c.Call.Object, tail.Name) ||
			len(c.Call.Args) != 1 || c.Call.Args[0].Kind != facts.RsString || c.Call.Args[0].Name != "" || !rsSpanBefore(b.Span, c.Span) {
			return rsFieldInit{}, false
		}
		tag("EMR-U1")
		out.removed[c.Call.Args[0].Value] = true
		changes++
	}
	if len(r.Calls) != len(terms)+changes {
		return rsFieldInit{}, false
	}
	uses := 0
	for _, u := range r.Uses {
		if u.Name == tail.Name {
			uses++
			if len(u.Path) > 0 {
				return rsFieldInit{}, false
			}
		}
	}
	if uses != changes+1 {
		return rsFieldInit{}, false
	}
	return out, true
}

// rsPatternField reports a struct pattern's field pattern of a name
// anywhere in an expression or pattern.
func rsPatternField(x *facts.RsExpr, field string) bool {
	if x == nil {
		return false
	}
	if x.Kind == facts.RsFPat && x.Name == field {
		return true
	}
	if rsPatternField(x.Object, field) || rsPatternField(x.Index, field) {
		return true
	}
	for i := range x.Args {
		if rsPatternField(&x.Args[i], field) {
			return true
		}
	}
	return false
}
