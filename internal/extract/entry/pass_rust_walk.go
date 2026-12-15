package entry

import (
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file is the walk from a program's `main` to its parse (rows
// ECL-K1, ECL-B4, section "Accepted shapes" of docs/contract/claims/
// entry-rust.md): the calls of the bodies in straight-line order, the
// functions of the repository they resolve to, and the startup code that
// runs before the parse, read against the closed list of accepted forms.

// rsSet is a set of assumption ids.
type rsSet map[string]bool

func (s rsSet) add(ids ...string) rsSet {
	for _, id := range ids {
		s[id] = true
	}
	return s
}

func (s rsSet) union(t rsSet) rsSet {
	out := rsSet{}
	for k := range s {
		out[k] = true
	}
	for k := range t {
		out[k] = true
	}
	return out
}

func (s rsSet) list() []string {
	var out []string
	for k := range s {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// rsFn is one record of one file.
type rsFn struct {
	f   *rsFile
	rec int
}

func (fn rsFn) body() *facts.RsEntryFunc { return &fn.f.e.Funcs[fn.rec] }

// rsStart is what the startup code before a point decides: the
// assumptions the claims made after it rest on (EA-3: the startup code
// runs without error; EA-5: calls it makes that the rows do not follow
// return; EA-1: macros and attribute macros it holds do not rewrite the
// program), and refused when it may end the program or leave the
// function before the point (a `return`, `process::exit`, an unread
// refused kind): then nothing after it is claimed.
type rsStart struct {
	assumes rsSet
	refused bool
	// reasons are the forms that moved claims to the inferred tier, for
	// the claim attribute `startup_forms` (sorted, distinct).
	reasons []string
}

func (s *rsStart) need(reason string, ids ...string) {
	if s.assumes == nil {
		s.assumes = rsSet{}
	}
	s.assumes.add(ids...)
	if !slices.Contains(s.reasons, reason) {
		s.reasons = append(s.reasons, reason)
	}
}

func (s rsStart) merge(t rsStart) rsStart {
	out := rsStart{assumes: rsSet{}.union(s.assumes).union(t.assumes), refused: s.refused || t.refused}
	out.reasons = append(append([]string(nil), s.reasons...), t.reasons...)
	sort.Strings(out.reasons)
	out.reasons = slices.Compact(out.reasons)
	return out
}

// rsLiteral reports a value the accepted shapes read as plain: a literal,
// a name or path, a tuple, array or reference of those.
func rsLiteral(x *facts.RsExpr) bool {
	if x == nil {
		return true
	}
	switch x.Kind {
	case facts.RsString, facts.RsChar, facts.RsInt, facts.RsBool, facts.RsFloat, facts.RsUnit, facts.RsIdent, facts.RsPath:
		return true
	case facts.RsTuple, facts.RsArray:
		for i := range x.Args {
			if !rsLiteral(&x.Args[i]) {
				return false
			}
		}
		return true
	case facts.RsRefExpr:
		return rsLiteral(x.Object)
	}
	return false
}

// before classifies the code of a record that runs before point (the span
// of the parse call or of the call that leads to it), in the record's body
// block: the accepted shapes are local items, `use` declarations, `let`
// bindings of plain values, and nothing else (section "Accepted shapes").
// Every other form moves the claims after it to the inferred tier: calls
// and macros (EA-3, EA-5; macros the rows do not read also EA-1),
// branches, loops, `?`, `.await`, stores, panics and the unwrap family
// (EA-3); a `return`, an exit or a refused kind refuses.
func (p *rsPass) before(fn rsFn, point facts.RsSpan, rt bool) rsStart {
	return p.between(fn, facts.RsSpan{}, point, rt)
}

// between classifies, as before does, the code of a record that starts
// after the end of from (the zero span: the record's start) and before
// point: what runs between a parse's value and its dispatch. A call in
// the record's plain blocks of a repository function that fails visibly
// (failsVisibly; rt marks code inside an async runtime, where a
// `#[tokio::main]` function panics) refuses, as an exit does; so does a
// panic in those blocks, and the drop of a value whose type has a
// repository Drop impl that fails visibly (valueDrops; one that is not
// proven inert: EA-3).
func (p *rsPass) between(fn rsFn, from, point facts.RsSpan, rt bool) rsStart {
	var st rsStart
	r := fn.body()
	after := func(s facts.RsSpan) bool {
		return from == (facts.RsSpan{}) || s[0] > from[2] || s[0] == from[2] && s[1] >= from[3]
	}
	early := func(s facts.RsSpan) bool { return after(s) && rsSpanBefore(s, point) && !rsWithin(point, s) }
	rt = rt || r.Async
	for _, c := range r.Calls {
		if !early(c.Span) {
			continue
		}
		st.need("call", "EA-3", "EA-5")
		if !p.straight(fn, c.Block) {
			continue
		}
		if next, ok := p.followCall(fn, c); ok && (!next.body().Async || c.Awaited) && (rt && p.tokioMainFn(next) || p.failsVisibly(next, rt, 0)) {
			tag("ECL-K1")
			st.refused = true
		}
	}
	p.valueDrops(fn, early, &st)
	for _, m := range fn.f.e.Macros {
		if m.Func != fn.rec+1 || !early(m.Span) {
			continue
		}
		if m.Read == facts.RsReadStd {
			st.need("macro", "EA-3")
		} else {
			st.need("macro", "EA-1", "EA-3", "EA-5")
		}
	}
	for _, x := range r.Exits {
		if !early(x.Span) {
			continue
		}
		if x.Kind == facts.RsExitExit || x.Kind == facts.RsExitPanic && p.straight(fn, x.Block) {
			tag("ECL-K1")
			st.refused = true
		} else {
			st.need("panic", "EA-3")
		}
	}
	for _, j := range r.Jumps {
		if !early(j.Span) {
			continue
		}
		switch j.Kind {
		case facts.RsJumpReturn:
			st.refused = true
		case facts.RsJumpBreak, facts.RsJumpContinue:
			st.need("branch", "EA-3")
		}
	}
	for _, t := range r.Tries {
		if early(t.Span) {
			st.need("try", "EA-3")
		}
	}
	for _, s := range r.Suspends {
		if early(s.Span) {
			st.need("await", "EA-3")
		}
	}
	for _, s := range r.Stores {
		if early(s.Span) {
			st.need("store", "EA-3")
		}
	}
	for i, b := range r.Blocks {
		if i > 0 && b.Kind != facts.RsBlockBlock && early(r.BlockSpans[i]) {
			st.need("branch", "EA-3")
		}
	}
	for _, a := range r.Attrs {
		if early(a.Span) {
			st.need("attribute", "EA-3")
		}
	}
	for _, b := range r.Bindings {
		// Pattern bindings of arms, if let, loops and macros come with
		// their branch, loop or macro (classified above).
		if early(b.Span) && (b.Kind == facts.RsBindLet || b.Kind == facts.RsBindLetElse) && !rsBindingPlain(b) {
			st.need("binding", "EA-3")
		}
	}
	for i := range fn.f.e.Funcs {
		nf := &fn.f.e.Funcs[i]
		if nf.Parent == fn.rec+1 && early(nf.Span) && nf.Kind != facts.RsFuncFunction {
			st.need("closure", "EA-3")
		}
	}
	for _, x := range fn.f.e.Refusals {
		if x.Func != fn.rec+1 || !early(x.Span) {
			continue
		}
		if x.Row == "capture_failed" || x.Row == "unlisted" || x.Row == "RSG-215" {
			st.refused = true
		} else {
			// A refused kind (an unsafe block, an unread macro) in the
			// startup code: it runs before the parse (EA-3).
			st.need("refused kind", "EA-3")
		}
	}
	sort.Strings(st.reasons)
	return st
}

// rsBindingPlain reports a `let` binding whose value is plain or is a call
// or macro (classified as such).
func rsBindingPlain(b facts.RsBinding) bool {
	if b.Kind != facts.RsBindLet {
		return false
	}
	if b.Value == nil || rsLiteral(b.Value) {
		return true
	}
	switch b.Value.Kind {
	case facts.RsRef, facts.RsMacro, facts.RsClosure, facts.RsAsync, facts.RsAwait, facts.RsTry:
		return true
	}
	return false
}

// rsCalleePath returns the path text of a call's callee (`f`, `a::f`,
// `T::f`), "" for any other callee.
func rsCalleePath(x facts.RsExpr) string {
	if x.Kind != facts.RsCall || x.Object == nil {
		return ""
	}
	if x.Object.Kind == facts.RsIdent || x.Object.Kind == facts.RsPath {
		return x.Object.Name
	}
	return ""
}

// resolveFn resolves a path written at span to a function of the
// repository with a body: its record, among the files of set (nil: any
// read file).
func (p *rsPass) resolveFn(file string, span facts.RsSpan, path string, set map[string]bool) (rsFn, string, bool) {
	id, decl, ok := p.r.EntryResolve(file, span.Contract(), path)
	if !ok || set != nil && !set[decl] {
		return rsFn{}, "", false
	}
	ref, ok := p.byID[id]
	if !ok {
		return rsFn{}, "", false
	}
	it := ref.f.e.Items[ref.i]
	if it.Kind != facts.RsItemFn || it.Record == 0 || ref.f.e.Funcs[it.Record-1].Bodiless {
		return rsFn{}, "", false
	}
	return rsFn{ref.f, it.Record - 1}, id, true
}

// rsFnKind reports whether an identity is a function or method node.
func rsFnKind(id string) bool {
	kind, _, _, err := contract.ParseIdentity(id)
	return err == nil && (kind == "function" || kind == "method")
}

// rsReachKind is what a reach reaches.
type rsReachKind int

const (
	rsReachDerive rsReachKind = iota + 1
	rsReachBuilder
)

// rsReach is a parse a program's walk reaches (rows ECL-K1, ECL-B4): the
// record and call, the startup before it, the chain of records from
// `main` to it (each with the call that led on), and what it parses.
type rsReach struct {
	kind  rsReachKind
	fn    rsFn
	call  int
	start rsStart
	// chain holds the records walked from main, the last the reach's.
	chain []rsFn
	// root is the derive's parser type (derive) or the receiver of the
	// matches call (builder).
	root rsItemRef
	// argv marks a parse of the program's command line (`parse`,
	// `get_matches` or a `_from` form with `std::env::args()`).
	argv bool
	// method is the parse method's name.
	method string
	// macro marks an item macro of the program's code whose tokens the
	// capture does not keep: it may define the parse function (EA-1,
	// EA-5).
	macro bool
}

// rsDeriveParse are the Parser methods that parse (ECL-K1).
var rsDeriveParse = map[string]bool{"parse": true, "try_parse": true, "parse_from": true, "try_parse_from": true}

// rsMatchesMethods are the Command methods that build and parse (ECL-B4).
var rsMatchesMethods = map[string]bool{"get_matches": true, "try_get_matches": true, "get_matches_mut": true,
	"get_matches_from": true, "try_get_matches_from": true, "try_get_matches_from_mut": true}

// rsArgv reports a call argument written `std::env::args()` or
// `std::env::args_os()` with std resolved (toolchain row GRS-19, grammar
// row RSG-203).
func (p *rsPass) rsArgv(fn rsFn, x *facts.RsExpr, span facts.RsSpan) bool {
	if x == nil {
		return false
	}
	if x.Kind == facts.RsRef {
		r := fn.body()
		if x.Ref < 1 || x.Ref > len(r.Calls) {
			return false
		}
		c := r.Calls[x.Ref-1]
		x, span = &c.Call, c.Span
	}
	if x.Kind != facts.RsCall || len(x.Args) != 0 {
		return false
	}
	path := rsCalleePath(*x)
	if path == "" {
		return false
	}
	std := p.r.EntryStd(fn.f.path, span.Contract(), path)
	return std == "env::args" || std == "env::args_os"
}

// reach walks a program from its `main`: the calls of each body block in
// source order, the first that is a parse ends the walk; a call that
// resolves to a function of the program's files with a body is walked in
// turn (to a depth of four records).
func (p *rsPass) reach(pr *rsProgram) []rsReach {
	mainFn := rsFn{pr.f, pr.f.e.Items[pr.main].Record - 1}
	if mainFn.rec < 0 {
		return nil
	}
	var start rsStart
	if attrs := p.fnAttrs(pr.f, pr.main); attrs.refused {
		return nil
	} else {
		start = attrs
	}
	if r, ok := p.walk(pr, mainFn, start, []rsFn{mainFn}, 0); ok {
		return []rsReach{r}
	}
	return nil
}

// fnAttrs classifies the attributes of a function item: inert attributes
// and configuration pass; tokio's `#[tokio::main]` at an audited
// tokio-macros release passes (row ECL-A1); any other attribute macro
// (grammar row RSG-196) moves what rests on the function to the inferred
// tier under EA-1.
func (p *rsPass) fnAttrs(f *rsFile, item int) rsStart {
	var st rsStart
	own := f.e.Items[item].Attrs
	if f.itemMacroAttrs(item, func(a facts.RsAttr) bool {
		return slices.ContainsFunc(own, func(x facts.RsAttr) bool { return x.Span == a.Span }) && p.tokioMain(f, item, a)
	}) {
		st.need("attribute macro", "EA-1")
	}
	return st
}

// rsTokioMacrosRead are the tokio-macros releases whose `main` (and
// `main_rt`, which tokio re-exports as `main` without its
// `rt-multi-thread` feature) expansion was read (the tokio-macros audit,
// an internal record): `fn f() -> R { let body = async { <body> };
// let body = { <type check that never runs>; body }; { use
// tokio::runtime::Builder; return Builder::new_multi_thread()` (or
// `new_current_thread()`) `<knobs>.enable_all().build().expect(..)
// .block_on(body); } }` with the outer attributes, visibility and
// signature (without `async`) kept: the body runs once, as written, its
// `return` and `?` leaving the function as before.
var rsTokioMacrosRead = []string{"2.5.0", "2.6.0", "2.6.1", "2.7.0", "2.7.1", "2.7.2"}

// rsTokioKeys are the attribute's keys of the audited releases that only
// configure the runtime (`flavor` read by value); `crate` (another path
// for tokio) and any other key are not read.
var rsTokioKeys = map[string]bool{"flavor": true, "worker_threads": true, "start_paused": true, "unhandled_panic": true, "name": true}

// tokioMain reports an attribute `#[tokio::main]` or `#[tokio::main(..)]`
// on an async function (row ECL-A1): the path `tokio::main` resolves to
// tokio's `main` (the re-export of tokio-macros' `main` or `main_rt`)
// through the package's own dependency, so `tokio` at the function names
// it (the expansion writes `use tokio::runtime::Builder` there), the
// lockfile selects tokio-macros at a
// read release for every crate holding the file, and every key is one of
// rsTokioKeys with `flavor` "multi_thread" or "current_thread".
func (p *rsPass) tokioMain(f *rsFile, item int, a facts.RsAttr) bool {
	it := f.e.Items[item]
	if it.Kind != facts.RsItemFn || it.Record == 0 || !f.e.Funcs[it.Record-1].Async {
		return false
	}
	// The expansion writes `use tokio::runtime::Builder` at the function:
	// the attribute's own first segment `tokio` resolves there, to the
	// package's own dependency on tokio.
	if a.Path != "tokio::main" {
		return false
	}
	crate, name, ok := p.r.EntryExternal(f.path, it.Span.Contract(), a.Path)
	if !ok || crate != "tokio" || name != "main" || !p.r.EntryOwnDependency(f.path, it.Span.Contract(), "tokio") {
		return false
	}
	keys, ok := rsKeys(a)
	if !ok {
		return false
	}
	for _, k := range keys {
		if !rsTokioKeys[k.Key] || k.Form != rsKeyAssign {
			return false
		}
		if k.Key == "flavor" {
			if s, ok := rsTokString(k.Value); !ok || s != "multi_thread" && s != "current_thread" {
				return false
			}
		}
	}
	versions, ok := p.r.EntryLocked(f.path, []string{"tokio", "tokio_macros"})
	if !ok || len(versions) != 2 || !slices.Contains(rsTokioMacrosRead, versions[1]) {
		return false
	}
	tag("ECL-A1")
	return true
}

func (p *rsPass) walk(pr *rsProgram, fn rsFn, start rsStart, chain []rsFn, depth int) (rsReach, bool) {
	r := fn.body()
	// Code of a record on the way that is async runs inside a runtime.
	rt := slices.ContainsFunc(chain, func(x rsFn) bool { return x.body().Async })
	order := make([]int, 0, len(r.Calls))
	for i, c := range r.Calls {
		if c.Block == 0 {
			order = append(order, i)
		}
	}
	sort.SliceStable(order, func(a, b int) bool { return rsSpanBefore(r.Calls[order[a]].Span, r.Calls[order[b]].Span) })
	// The first parse in the body block, in source order.
	for _, i := range order {
		if rc, ok := p.parseAt(pr, fn, i); ok {
			rc.start = start.merge(p.before(fn, r.Calls[i].Span, rt))
			if rc.macro {
				rc.start.need("item macro", "EA-1", "EA-5")
			}
			rc.chain = chain
			return rc, true
		}
	}
	if depth >= 3 {
		return rsReach{}, false
	}
	for _, i := range order {
		c := r.Calls[i]
		path := rsCalleePath(c.Call)
		if path == "" {
			continue
		}
		next, _, ok := p.resolveFn(fn.f.path, c.Span, path, pr.files)
		if !ok || slices.ContainsFunc(chain, func(x rsFn) bool { return x == next }) {
			continue
		}
		if rt && p.tokioMainFn(next) {
			// RV-A3: a `#[tokio::main]` function called inside a runtime
			// panics before its body runs ("Cannot start a runtime from
			// within a runtime", the tokio audit): nothing after it runs.
			tag("ECL-A1")
			return rsReach{}, false
		}
		nextStart := start.merge(p.before(fn, c.Span, rt))
		item := next.body().Item - 1
		if item >= 0 {
			nextStart = nextStart.merge(p.fnAttrs(next.f, item))
			if next.f.itemCfg(item).cfg {
				nextStart.need("configured", "EA-3")
			}
		}
		if rc, ok := p.walk(pr, next, nextStart, append(slices.Clone(chain), next), depth+1); ok {
			return rc, true
		}
	}
	return rsReach{}, false
}

// parseAt reports whether call i of a record is a parse: `X::parse()`,
// `X::try_parse()`, `X::parse_from(a)`, `X::try_parse_from(a)` with X a
// clap Parser type (ECL-K1), or a matches method on a builder tree
// (ECL-B4: decided by the builder rows).
func (p *rsPass) parseAt(pr *rsProgram, fn rsFn, i int) (rsReach, bool) {
	c := fn.body().Calls[i]
	x := c.Call
	switch x.Kind {
	case facts.RsCall:
		path := rsCalleePath(x)
		ty, method, ok := rsSplitLast(path)
		if !ok || !rsDeriveParse[method] {
			return rsReach{}, false
		}
		ref, ok := p.deriveType(fn.f, c.Span, ty)
		if ok {
		} else {
		}
		if !ok || !p.derives(ref).parser {
			return rsReach{}, false
		}
		defines, maybe := p.definesFn(pr, ref, method)
		if defines {
			// An impl of the type (or a blanket impl) defines a function
			// of the method's name: the call may not be clap's (ECL-K1).
			tag("ECL-K1")
			return rsReach{}, false
		}
		tag("ECL-K1")
		argv := len(x.Args) == 0
		if strings.HasSuffix(method, "_from") {
			argv = len(x.Args) == 1 && p.rsArgv(fn, &x.Args[0], c.Span)
		} else if len(x.Args) != 0 {
			return rsReach{}, false
		}
		rc := rsReach{kind: rsReachDerive, fn: fn, call: i, root: ref, argv: argv, method: method}
		if maybe {
			rc.macro = true
		}
		return rc, true
	case facts.RsMethod:
		if !rsMatchesMethods[x.Name] {
			return rsReach{}, false
		}
		argv := !strings.Contains(x.Name, "_from")
		if !argv {
			argv = len(x.Args) == 1 && p.rsArgv(fn, &x.Args[0], c.Span)
		} else if len(x.Args) != 0 {
			return rsReach{}, false
		}
		if !p.builderReceiver(fn, x.Object) {
			return rsReach{}, false
		}
		tag("ECL-B4")
		return rsReach{kind: rsReachBuilder, fn: fn, call: i, argv: argv, method: x.Name}, true
	}
	return rsReach{}, false
}

// rsSplitLast splits a path at its last `::` into prefix and last
// segment (`a::B::parse` gives "a::B" and "parse").
func rsSplitLast(path string) (string, string, bool) {
	i := strings.LastIndex(path, "::")
	if i < 0 {
		return "", path, false
	}
	return path[:i], path[i+2:], true
}

// definesFn reports whether an impl in the read files defines a function
// of a name for a type: an impl whose self type resolves to it (directly
// or through a type alias) or is one of the impl's own type parameters (a
// blanket impl), an impl for it of a trait of the program declaring a
// method of the name, or an item macro of the program's code that names
// the type or the function.
func (p *rsPass) definesFn(pr *rsProgram, ty rsItemRef, name string) (defines, maybe bool) {
	tyID := ty.f.ids[ty.i]
	tyName := ty.f.e.Items[ty.i].Name
	for _, file := range p.order {
		f := p.files[file]
		if !pr.files[file] {
			// Code the program does not compile defines nothing for it.
			continue
		}
		for mi, m := range f.e.Macros {
			if m.Position != facts.RsMacroItem || m.Read == facts.RsReadStd && m.Name != "include" && m.Name != "std::include" {
				continue
			}
			if f.macroInTest(mi) {
				// Test code (by compilation, GRS-12) is not compiled into
				// the program: it defines nothing for it.
				continue
			}
			// An item macro may define an impl of the type (grammar row
			// RSG-194): one whose tokens are not kept, or name the type
			// or the function, or a macro_rules of the file whose rules
			// name the function.
			if rsTokensName(m.Tokens, tyName) || rsTokensName(m.Tokens, name) || p.rulesName(f, m.Name, name) {
				return true, false
			}
			if m.Read == "" {
				// An item macro whose tokens the capture does not keep (a
				// macro of a dependency the rows do not read): it does
				// not define the function, under EA-1 and EA-5.
				maybe = true
			}
		}
		for _, it := range f.e.Items {
			if it.Kind != facts.RsItemFn || it.Name != name || it.Parent == 0 {
				continue
			}
			parent := f.e.Items[it.Parent-1]
			if parent.Kind != facts.RsItemImpl {
				// A trait's method reaches the type through an impl of
				// the trait (below, traitsWith).
				continue
			}
			if parent.Type == nil || parent.Type.Kind != facts.RsType {
				return true, false
			}
			if slices.Contains(parent.Generics, parent.Type.Name) {
				return true, false
			}
			if ref, ok := p.typeThrough(f, parent.Span, parent.Type.Name, 0); ok && ref.f.ids[ref.i] == tyID || !ok && p.mayName(pr, parent.Type.Name, tyName) {
				return true, false
			}
		}
	}
	// An impl of a trait with a method of the name (a provided default
	// included) for the type or blanket.
	traits := p.traitsWith(pr, name)
	for _, file := range p.order {
		f := p.files[file]
		if !pr.files[file] {
			continue
		}
		for _, it := range f.e.Items {
			if it.Kind != facts.RsItemImpl || it.Trait == nil {
				continue
			}
			last := it.Trait.Name
			if i := strings.LastIndex(last, "::"); i >= 0 {
				last = last[i+2:]
			}
			if !traits[last] {
				// A trait of a dependency other than std's and clap's may
				// provide a function of the name (EA-1, EA-5).
				crate, _, ok := p.r.EntryExternal(f.path, it.Span.Contract(), it.Trait.Name)
				if ok && crate != "std" && crate != "core" && crate != "alloc" && crate != "clap" && crate != "clap_builder" && it.Type != nil && it.Type.Kind == facts.RsType {
					if ref, ok := p.typeThrough(f, it.Span, it.Type.Name, 0); ok && ref.f.ids[ref.i] == tyID {
						maybe = true
					}
				}
				continue
			}
			if it.Type == nil || it.Type.Kind != facts.RsType || slices.Contains(it.Generics, it.Type.Name) {
				return true, false
			}
			if ref, ok := p.typeThrough(f, it.Span, it.Type.Name, 0); ok && ref.f.ids[ref.i] == tyID || !ok && p.mayName(pr, it.Type.Name, tyName) {
				return true, false
			}
		}
	}
	return false, maybe
}

// mayName reports whether an impl's self type path that does not
// resolve may name the type: its last segment is the type's name or the
// name of a type alias of the program's code.
func (p *rsPass) mayName(pr *rsProgram, path, tyName string) bool {
	last := path
	if i := strings.LastIndex(last, "::"); i >= 0 {
		last = last[i+2:]
	}
	if last == tyName {
		return true
	}
	for _, file := range p.order {
		if !pr.files[file] {
			continue
		}
		for _, it := range p.files[file].e.Items {
			if it.Kind == facts.RsItemType && it.Name == last {
				return true
			}
		}
	}
	return false
}

// traitsWith returns the names of the program's traits that declare a
// method of a name.
func (p *rsPass) traitsWith(pr *rsProgram, name string) map[string]bool {
	out := map[string]bool{}
	for _, file := range p.order {
		f := p.files[file]
		if !pr.files[file] {
			continue
		}
		for _, it := range f.e.Items {
			if it.Kind == facts.RsItemFn && it.Name == name && it.Parent > 0 && f.e.Items[it.Parent-1].Kind == facts.RsItemTrait {
				out[f.e.Items[it.Parent-1].Name] = true
			}
		}
	}
	return out
}

// typeThrough resolves a type path to a struct or enum, through type
// aliases (to a depth of four).
func (p *rsPass) typeThrough(f *rsFile, span facts.RsSpan, path string, depth int) (rsItemRef, bool) {
	if ref, ok := p.deriveType(f, span, path); ok {
		return ref, true
	}
	id, _, ok := p.r.EntryResolve(f.path, span.Contract(), path)
	if !ok || depth > 3 {
		return rsItemRef{}, false
	}
	ref, ok := p.byID[id]
	if !ok {
		return rsItemRef{}, false
	}
	it := ref.f.e.Items[ref.i]
	if it.Kind != facts.RsItemType || it.Type == nil || it.Type.Kind != facts.RsType || len(it.Type.Args) > 0 {
		return rsItemRef{}, false
	}
	return p.typeThrough(ref.f, it.Span, it.Type.Name, depth+1)
}

// rulesName reports whether a macro_rules of a file named like an
// invocation holds an identifier in its rules' bodies.
func (p *rsPass) rulesName(f *rsFile, macro, name string) bool {
	for _, it := range f.e.Items {
		if it.Kind != facts.RsItemMacro || it.Name != macro {
			continue
		}
		for _, r := range it.Rules {
			if rsTokensName(r.Body, name) {
				return true
			}
		}
	}
	return false
}

// macroInTest reports an item-position macro invocation (by index in
// Macros) inside test code: its item, or an item around it, carries
// `#[cfg(test)]` or `#[test]`, or the file's inner attributes do.
func (f *rsFile) macroInTest(mi int) bool {
	for i, it := range f.e.Items {
		if it.Kind == facts.RsItemInvoke && it.Macro == mi+1 {
			return f.itemCfg(i).test
		}
	}
	return rsCfgOf(f.e.Inner).test
}
