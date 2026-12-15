package entry

import (
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file reads the repository code that runs at points the rows would
// otherwise read as inert (section "Programs and accepted shapes" of
// docs/contract/claims/entry-rust.md, review findings RV-A1..RV-A5): the
// functions a call reaches (a visible exit or panic in them refuses), the
// values whose type has a repository `Drop` impl (the drop runs where the
// value is dropped), the key values of clap's derive attributes and the
// arguments of builder methods (evaluated while clap builds the command,
// inside the parse) and the arguments of a handler call (evaluated
// before the handler runs). Each is read against the closed list of the
// startup shapes: a plain value passes; repository code moves the claims
// to the inferred tier (EA-3, EA-5); a visible failure refuses.

// rsMaxFollow bounds the functions failsVisibly follows from a call.
const rsMaxFollow = 4

// failsVisibly reports a repository function whose every run visibly ends
// the program or panics: an exit (runtime audit class `exits`) or a panic
// (class `panics`: `panic!`, `unreachable!`, `todo!`, ..) in its body or
// a plain block of it, a declared `-> !`, a call there of a repository
// function that fails visibly (an async one only when awaited), or, when
// rt marks code running inside an async runtime, a call there of a
// `#[tokio::main]` function (its `block_on` panics inside a runtime:
// review finding RV-A3, the tokio audit). Followed to a depth of
// rsMaxFollow functions; a conditional failure is not visible (EA-3).
func (p *rsPass) failsVisibly(fn rsFn, rt bool, depth int) bool {
	key := fn.f.path + "\x00" + itoa(fn.rec)
	if rt {
		key += "\x00rt"
	}
	if p.failMemo == nil {
		p.failMemo = map[string]bool{}
	}
	if v, ok := p.failMemo[key]; ok {
		return v
	}
	// A cycle or the depth bound: not proven to fail.
	p.failMemo[key] = false
	r := fn.body()
	fails := r.Never
	for _, x := range r.Exits {
		if (x.Kind == facts.RsExitExit || x.Kind == facts.RsExitPanic) && p.straight(fn, x.Block) {
			fails = true
		}
	}
	rt = rt || r.Async
	for i := 0; !fails && depth < rsMaxFollow && i < len(r.Calls); i++ {
		c := r.Calls[i]
		if !p.straight(fn, c.Block) {
			continue
		}
		next, ok := p.followCall(fn, c)
		if !ok {
			continue
		}
		if next.body().Async && !c.Awaited {
			// An async function's call only makes its future.
			continue
		}
		if rt && p.tokioMainFn(next) || p.failsVisibly(next, rt, depth+1) {
			fails = true
		}
	}
	p.failMemo[key] = fails
	return fails
}

// followCall resolves a call of a record to a repository function of the
// current program with a body (a plain call by path, not a local binding).
func (p *rsPass) followCall(fn rsFn, c facts.RsEntryCall) (rsFn, bool) {
	if c.Call.Kind != facts.RsCall || p.cur == nil {
		return rsFn{}, false
	}
	path := rsCalleePath(c.Call)
	if path == "" || p.locallyBound(fn, path) {
		return rsFn{}, false
	}
	next, _, ok := p.resolveFn(fn.f.path, c.Span, path, p.cur.files)
	return next, ok
}

// tokioMainFn reports a function carrying an attribute written
// `tokio::main` (any keys): its body runs inside a `block_on` of a new
// runtime, which panics when called inside a runtime (RV-A3).
func (p *rsPass) tokioMainFn(fn rsFn) bool {
	item := fn.body().Item - 1
	if item < 0 {
		return false
	}
	for _, a := range fn.f.e.Items[item].Attrs {
		if a.Path == "tokio::main" {
			return true
		}
	}
	return false
}

// rsDropState is what the repository `Drop` impls of a type (and of the
// types of its fields, the drop glue) do when one of its values drops.
type rsDropState int

const (
	rsDropNone  rsDropState = iota // no repository Drop impl
	rsDropRuns                     // a Drop impl that is not proven inert: EA-3
	rsDropFails                    // a Drop impl that visibly exits or panics: refused
)

// dropImpls returns the `drop` records of the current program's `impl
// Drop for T` items by the item key of T (T resolved through type
// aliases); a Drop impl whose self type does not resolve is listed under
// "" (any value may be of its type).
func (p *rsPass) dropImpls() map[string][]rsFn {
	if p.drops != nil {
		return p.drops
	}
	p.drops = map[string][]rsFn{}
	if p.cur == nil {
		return p.drops
	}
	for _, file := range p.order {
		f := p.files[file]
		if !p.cur.files[file] {
			continue
		}
		for i, it := range f.e.Items {
			if it.Kind != facts.RsItemImpl || it.Trait == nil || it.Negative {
				continue
			}
			name := it.Trait.Name
			if j := strings.LastIndex(name, "::"); j >= 0 {
				if top := strings.TrimPrefix(name[:j], "::"); top != "std::ops" && top != "core::ops" {
					continue
				}
				name = name[j+2:]
			} else if p.r.EntryScanned(f.path, it.Span.Contract(), name) {
				// A trait of the repository named Drop is not std's.
				continue
			}
			if name != "Drop" {
				continue
			}
			key := ""
			if it.Type != nil && it.Type.Kind == facts.RsType && !slices.Contains(it.Generics, it.Type.Name) {
				if ref, ok := p.typeThrough(f, it.Span, it.Type.Name, 0); ok {
					key = rsItemKey(ref)
				}
			}
			for _, m := range f.e.Items {
				if m.Kind == facts.RsItemFn && m.Parent == i+1 && m.Name == "drop" && m.Record > 0 {
					p.drops[key] = append(p.drops[key], rsFn{f, m.Record - 1})
				}
			}
		}
	}
	return p.drops
}

// dropOf returns what dropping a value of a type does: the type's own Drop
// impls and those of the types its fields name (to a depth of four).
func (p *rsPass) dropOf(ref rsItemRef, depth int) rsDropState {
	impls := p.dropImpls()
	state := rsDropNone
	for _, d := range append(append([]rsFn(nil), impls[rsItemKey(ref)]...), impls[""]...) {
		state = max(state, p.dropFnState(d))
	}
	if depth >= 3 || state == rsDropFails {
		return state
	}
	it := ref.f.e.Items[ref.i]
	fields := append([]facts.RsField(nil), it.Fields...)
	for _, v := range it.Variants {
		fields = append(fields, v.Fields...)
	}
	for _, fd := range fields {
		for _, name := range rsTypeNames(fd.Type) {
			if inner, ok := p.typeThrough(ref.f, fd.Span, name, 0); ok && rsItemKey(inner) != rsItemKey(ref) {
				state = max(state, p.dropOf(inner, depth+1))
			}
		}
	}
	return state
}

// dropFnState classifies one `drop` body: inert (no call, macro, exit,
// store or nested record), visibly failing, or code that runs.
func (p *rsPass) dropFnState(d rsFn) rsDropState {
	if p.failsVisibly(d, false, 0) {
		return rsDropFails
	}
	r := d.body()
	if len(r.Calls) > 0 || len(r.Exits) > 0 || len(r.Stores) > 0 {
		return rsDropRuns
	}
	for _, m := range d.f.e.Macros {
		if m.Func == d.rec+1 {
			return rsDropRuns
		}
	}
	for i := range d.f.e.Funcs {
		if d.f.e.Funcs[i].Parent == d.rec+1 {
			return rsDropRuns
		}
	}
	return rsDropNone
}

// rsTypeNames returns the path names a type expression holds (its
// generic arguments included).
func rsTypeNames(t *facts.RsExpr) []string {
	if t == nil {
		return nil
	}
	var out []string
	if t.Kind == facts.RsType && t.Name != "" {
		out = append(out, t.Name)
	}
	out = append(out, rsTypeNames(t.Object)...)
	for i := range t.Args {
		out = append(out, rsTypeNames(&t.Args[i])...)
	}
	return out
}

// valueDrops classifies the values the startup code of a record makes
// before a point whose drop may run repository code (review finding
// RV-A1: `let _ = Guard;` drops at once, a temporary at the end of its
// statement): every value occurrence of a path naming a struct or enum
// (a unit or tuple struct, a variant, a struct literal), a constant, or
// the result of a call of a repository function, whose type has a
// repository Drop impl. Only read when the program has one.
func (p *rsPass) valueDrops(fn rsFn, early func(facts.RsSpan) bool, st *rsStart) {
	impls := p.dropImpls()
	if len(impls) == 0 {
		return
	}
	r := fn.body()
	apply := func(s rsDropState) {
		switch s {
		case rsDropFails:
			tag("ECL-K1")
			st.refused = true
		case rsDropRuns:
			st.need("drop", "EA-3")
		}
	}
	unknown := func() {
		// A value whose type the pass cannot name: any Drop impl of the
		// program may run.
		worst := rsDropNone
		for _, ds := range impls {
			for _, d := range ds {
				worst = max(worst, p.dropFnState(d))
			}
		}
		apply(worst)
	}
	for _, u := range r.Uses {
		if !early(u.Span) || u.Ctx == facts.RsCtxPattern || u.Ctx == facts.RsCtxMacro || u.Ctx == facts.RsCtxTarget {
			continue
		}
		if !strings.Contains(u.Name, "::") && p.locallyBound(fn, u.Name) {
			// A local's value was classified where it was bound.
			continue
		}
		id, _, ok := p.r.EntryResolve(fn.f.path, u.Span.Contract(), u.Name)
		if ok {
			if rsFnKind(id) {
				continue
			}
			if ref, found := p.byID[id]; found {
				switch ref.f.e.Items[ref.i].Kind {
				case facts.RsItemStruct, facts.RsItemEnum:
					apply(p.dropOf(ref, 0))
				case facts.RsItemTrait, facts.RsItemType:
				default:
					unknown()
				}
				continue
			}
			unknown()
			continue
		}
		if prefix, _, split := rsSplitLast(u.Name); split {
			if ref, ok := p.deriveType(fn.f, u.Span, prefix); ok {
				// A variant or associated item of a type of the repository.
				apply(p.dropOf(ref, 0))
				continue
			}
		}
		if !p.r.EntryScanned(fn.f.path, u.Span.Contract(), u.Name) {
			// std, the prelude or a dependency: library code (EA-5 where
			// it is called).
			continue
		}
		unknown()
	}
	for _, c := range r.Calls {
		if !early(c.Span) {
			continue
		}
		next, ok := p.followCall(fn, c)
		if !ok {
			continue
		}
		for _, name := range rsTypeNames(next.body().Return) {
			if ref, ok := p.typeThrough(next.f, next.body().Span, name, 0); ok {
				apply(p.dropOf(ref, 0))
			}
		}
	}
}

// rsPlainArg reports an argument of a handler call in the closed list of
// plain values (review finding RV-A2): a literal, a binding or path, a
// field read or a reference of one. Any other argument (a call, `?`, a
// macro, an exit) is evaluated before the handler and may leave first.
func rsPlainArg(x *facts.RsExpr) bool {
	if x == nil {
		return true
	}
	switch x.Kind {
	case facts.RsString, facts.RsChar, facts.RsInt, facts.RsBool, facts.RsFloat, facts.RsUnit, facts.RsIdent, facts.RsPath:
		return true
	case facts.RsFieldX, facts.RsRefExpr:
		return rsPlainArg(x.Object)
	}
	return false
}

// rsBuildMacros are std's macros evaluated at compile time (no code runs
// when the value is built).
var rsBuildMacros = map[string]bool{"env": true, "option_env": true, "concat": true, "stringify": true, "include_str": true,
	"include_bytes": true, "line": true, "column": true, "file": true, "module_path": true}

// rsClapValueMacros are clap's macros that make a value of clap's types
// (or a compile-time string) without running repository code.
var rsClapValueMacros = map[string]bool{"crate_name": true, "crate_version": true, "crate_authors": true, "crate_description": true,
	"value_parser": true, "arg": true}

// rsBuildVal is what a value evaluated while clap builds the command
// rests on, and whether it is a value of clap's own (a chain from a path
// or macro of clap, whose methods are clap's).
type rsBuildVal struct {
	st   rsStart
	clap bool
}

// buildExpr classifies an expression evaluated while clap builds the
// command (a builder method's argument, review finding RV-A4): plain
// values and clap's own value chains pass; a call of a repository
// function that fails visibly refuses, any other call or method call
// moves the tree to the inferred tier (EA-3, EA-5), as before the parse.
func (p *rsPass) buildExpr(fn rsFn, x *facts.RsExpr, depth int) rsBuildVal {
	var v rsBuildVal
	if x == nil || rsLiteral(x) {
		return v
	}
	if depth > 16 {
		v.st.need("value", "EA-3")
		return v
	}
	sub := func(y *facts.RsExpr) {
		w := p.buildExpr(fn, y, depth+1)
		v.st = v.st.merge(w.st)
	}
	switch x.Kind {
	case facts.RsRefExpr, facts.RsFieldX:
		w := p.buildExpr(fn, x.Object, depth+1)
		return w
	case facts.RsTuple, facts.RsArray:
		for i := range x.Args {
			sub(&x.Args[i])
		}
	case facts.RsUnary, facts.RsRange:
		sub(x.Object)
		sub(x.Index)
	case facts.RsRef:
		r := fn.body()
		if x.Ref < 1 || x.Ref > len(r.Calls) {
			v.st.need("call", "EA-3", "EA-5")
			return v
		}
		c := r.Calls[x.Ref-1]
		switch c.Call.Kind {
		case facts.RsCall:
			for i := range c.Call.Args {
				sub(&c.Call.Args[i])
			}
			if next, ok := p.followCall(fn, c); ok {
				if p.failsVisibly(next, fn.body().Async, 0) {
					tag("ECL-B4")
					v.st.refused = true
				}
				v.st.need("call", "EA-3", "EA-5")
				return v
			}
			if p.clapPath(fn.f, c.Span, rsCalleePath(c.Call)) {
				v.clap = true
				return v
			}
			v.st.need("call", "EA-3", "EA-5")
		case facts.RsMethod:
			recv := p.buildExpr(fn, c.Call.Object, depth+1)
			v.st = v.st.merge(recv.st)
			for i := range c.Call.Args {
				sub(&c.Call.Args[i])
			}
			if recv.clap && p.cur != nil && len(p.traitsWith(p.cur, c.Call.Name)) == 0 {
				v.clap = true
				return v
			}
			v.st.need("call", "EA-3", "EA-5")
		default:
			v.st.need("call", "EA-3", "EA-5")
		}
	case facts.RsMacro:
		if x.Ref < 1 || x.Ref > len(fn.f.e.Macros) {
			v.st.need("macro", "EA-1", "EA-3", "EA-5")
			return v
		}
		m := fn.f.e.Macros[x.Ref-1]
		st, clap := p.macroValue(fn.f, m.Span, m.Name, m.Read)
		v.st, v.clap = v.st.merge(st), clap
	case facts.RsClosure:
		// Not called while the command is built; it runs at parse time
		// when its argument is given (EA-3).
		v.st.need("closure", "EA-3")
	default:
		v.st.need("value", "EA-3")
	}
	return v
}

// macroValue classifies a macro invocation in a value: std's compile-time
// macros and clap's value macros pass; another std macro runs code (EA-3);
// any other macro EA-1, EA-3, EA-5.
func (p *rsPass) macroValue(f *rsFile, span facts.RsSpan, name, read string) (rsStart, bool) {
	var st rsStart
	bare := name
	if i := strings.LastIndex(bare, "::"); i >= 0 {
		bare = bare[i+2:]
	}
	if crate, mn, ok := p.r.EntryExternal(f.path, span.Contract(), name); ok && (crate == "clap" || crate == "clap_builder") {
		if i := strings.LastIndex(mn, "::"); i >= 0 {
			mn = mn[i+2:]
		}
		if rsClapValueMacros[mn] {
			return st, true
		}
	}
	switch {
	case read == facts.RsReadStd && rsBuildMacros[bare]:
	case read == facts.RsReadStd:
		st.need("macro", "EA-3")
	default:
		st.need("macro", "EA-1", "EA-3", "EA-5")
	}
	return st, false
}

// rsPrimitive are the types whose Display and Default run no repository
// code.
var rsPrimitive = map[string]bool{"u8": true, "u16": true, "u32": true, "u64": true, "u128": true, "usize": true, "i8": true, "i16": true,
	"i32": true, "i64": true, "i128": true, "isize": true, "f32": true, "f64": true, "bool": true, "char": true, "String": true, "str": true}

// rsImplicitDefault are the derive keys whose value clap formats (Display
// or ValueEnum) when it builds the argument; their flag form calls the
// field type's `Default`.
var rsImplicitDefault = map[string]bool{"default_value_t": true, "default_values_t": true, "default_value_os_t": true,
	"default_values_os_t": true, "default_missing_value_t": true}

// keyValues classifies the values of the clap helper attributes of a
// derive item, field or variant (`command`, `clap`, `arg`, `value`,
// `group`): clap_derive writes each key value into the code that builds
// the command, so it runs inside the parse (review finding RV-A4). A
// literal, a path, a compile-time macro or a clap value chain passes; a
// call or method call moves the tree to the inferred tier (EA-3, EA-5), a
// call of a repository function that fails visibly refuses it; a closure
// runs only at parse time (EA-3). fieldType is the field's type (nil for
// an item or variant).
func (p *rsPass) keyValues(f *rsFile, span facts.RsSpan, attrs []facts.RsAttr, fieldType *facts.RsExpr) rsStart {
	var st rsStart
	for _, a := range attrs {
		if !rsClapHelpers[a.Path] {
			continue
		}
		keys, ok := rsKeys(a)
		if !ok {
			// Read (and refused) where the keys are applied.
			continue
		}
		enumValue := slices.ContainsFunc(keys, func(k rsKey) bool { return k.Key == "value_enum" })
		for _, k := range keys {
			switch k.Form {
			case rsKeyAssign, rsKeyCall:
				st = st.merge(p.tokValue(f, span, k.Value))
			}
			if !rsImplicitDefault[k.Key] {
				continue
			}
			switch {
			case k.Form == rsKeyFlag:
				// `Default::default()` of the field type, formatted.
				if !p.primitiveType(f, span, fieldType) {
					st.need("default value", "EA-3", "EA-5")
				}
			case rsTokLiteral(k.Value):
			case enumValue:
				// clap's derived ValueEnum formats the value.
			case len(k.Value) == 1 && k.Value[0].Kind == facts.RsTokIdent && !p.r.EntryScanned(f.path, span.Contract(), k.Value[0].Text):
			default:
				// A value of a repository type is formatted with its
				// Display impl when the argument is built.
				if !p.primitiveType(f, span, fieldType) {
					st.need("default value", "EA-3", "EA-5")
				}
			}
		}
	}
	return st
}

// primitiveType reports a field type (through Option and Vec) that is a
// primitive the repository does not shadow.
func (p *rsPass) primitiveType(f *rsFile, span facts.RsSpan, t *facts.RsExpr) bool {
	for t != nil && t.Kind == facts.RsType && (t.Name == "Option" || t.Name == "Vec") && len(t.Args) == 1 {
		if p.r.EntryScanned(f.path, span.Contract(), t.Name) {
			return false
		}
		t = &t.Args[0]
	}
	return t != nil && t.Kind == facts.RsType && len(t.Args) == 0 && rsPrimitive[t.Name] && !p.r.EntryScanned(f.path, span.Contract(), t.Name)
}

// rsTokLiteral reports tokens that are one literal (a negative number
// too).
func rsTokLiteral(v []facts.RsToken) bool {
	if len(v) == 2 && v[0].Kind == facts.RsTokPunct && v[0].Text == "-" {
		v = v[1:]
	}
	return len(v) == 1 && (v[0].Kind == facts.RsTokLit || v[0].Kind == facts.RsTokIdent && (v[0].Text == "true" || v[0].Text == "false"))
}

// rsTokPlainPunct are the punctuation tokens of the plain token values:
// paths, references, negation, ranges and separators.
var rsTokPlainPunct = map[string]bool{"::": true, "&": true, "-": true, "!": true, "..": true, "..=": true, ",": true, ";": true, "=>": true, ":": true}

// tokValue classifies the tokens of a key value with the shapes of
// buildExpr: a path followed by `!` and a tree is a macro, by a `(` tree
// a call; `.name(` a method call; `|` a closure; another operator may call
// a repository operator impl (EA-3, EA-5).
func (p *rsPass) tokValue(f *rsFile, span facts.RsSpan, toks []facts.RsToken) rsStart {
	var st rsStart
	clap := false
	for i := 0; i < len(toks); i++ {
		t := toks[i]
		switch t.Kind {
		case facts.RsTokLit, facts.RsTokLife:
		case facts.RsTokIdent:
			path := t.Text
			j := i + 1
			for j+1 < len(toks) && toks[j].Kind == facts.RsTokPunct && toks[j].Text == "::" && toks[j+1].Kind == facts.RsTokIdent {
				path += "::" + toks[j+1].Text
				j += 2
			}
			if i > 0 && toks[i-1].Kind == facts.RsTokPunct && toks[i-1].Text == "." {
				// A method call or a field read (handled at the dot).
				i = j - 1
				continue
			}
			switch {
			case j+1 < len(toks) && toks[j].Kind == facts.RsTokPunct && toks[j].Text == "!" && toks[j+1].Kind == facts.RsTokTree:
				st = st.merge(p.tokMacro(f, span, path, toks[j+1].Tokens, &clap))
				i = j + 1
			case j < len(toks) && toks[j].Kind == facts.RsTokTree && toks[j].Text == "(":
				st = st.merge(p.tokValue(f, span, toks[j].Tokens))
				if next, _, ok := p.resolveFn(f.path, span, path, p.curFiles()); ok {
					if p.failsVisibly(next, false, 0) {
						tag("ECL-K1")
						st.refused = true
					}
					st.need("call", "EA-3", "EA-5")
				} else if p.clapPath(f, span, path) {
					clap = true
				} else {
					st.need("call", "EA-3", "EA-5")
				}
				i = j
			default:
				if p.clapPath(f, span, path) {
					clap = true
				}
				i = j - 1
			}
		case facts.RsTokPunct:
			switch {
			case t.Text == "." && i+1 < len(toks) && toks[i+1].Kind == facts.RsTokIdent:
				if i+2 < len(toks) && toks[i+2].Kind == facts.RsTokTree && toks[i+2].Text == "(" {
					st = st.merge(p.tokValue(f, span, toks[i+2].Tokens))
					if !clap || p.cur == nil || len(p.traitsWith(p.cur, toks[i+1].Text)) > 0 {
						st.need("call", "EA-3", "EA-5")
					}
					i += 2
				} else {
					i++
				}
			case t.Text == "|" || t.Text == "||":
				st.need("closure", "EA-3")
				return st
			case rsTokPlainPunct[t.Text]:
			default:
				st.need("operator", "EA-3", "EA-5")
			}
		case facts.RsTokTree:
			if t.Text == "{" {
				st.need("block", "EA-3")
			}
			st = st.merge(p.tokValue(f, span, t.Tokens))
		default:
			st.need("value", "EA-3")
		}
	}
	return st
}

// tokMacro classifies a macro invocation in a key value: clap's value
// macros pass (and start a clap value chain), std's compile-time macros
// pass with their arguments read as values, another macro of std (not
// shadowed) runs code (EA-3), any other macro EA-1, EA-3, EA-5.
func (p *rsPass) tokMacro(f *rsFile, span facts.RsSpan, path string, args []facts.RsToken, clap *bool) rsStart {
	var st rsStart
	if crate, mn, ok := p.r.EntryExternal(f.path, span.Contract(), path); ok {
		if i := strings.LastIndex(mn, "::"); i >= 0 {
			mn = mn[i+2:]
		}
		switch {
		case (crate == "clap" || crate == "clap_builder") && rsClapValueMacros[mn]:
			*clap = true
			return st
		case crate != "std" && crate != "core" && crate != "alloc":
			st.need("macro", "EA-1", "EA-3", "EA-5")
			return st.merge(p.tokValue(f, span, args))
		}
	}
	bare := path
	if i := strings.LastIndex(bare, "::"); i >= 0 {
		bare = bare[i+2:]
	}
	switch {
	case p.r.EntryScanned(f.path, span.Contract(), path):
		st.need("macro", "EA-1", "EA-3", "EA-5")
	case rsBuildMacros[bare]:
	default:
		st.need("macro", "EA-3")
	}
	return st.merge(p.tokValue(f, span, args))
}

// clapPath reports a path naming an item of clap (or clap_builder), or an
// associated item of a type of clap (`Arg::new`, `ArgAction::SetTrue`).
func (p *rsPass) clapPath(f *rsFile, span facts.RsSpan, path string) bool {
	for path != "" {
		if crate, _, ok := p.r.EntryExternal(f.path, span.Contract(), path); ok {
			return crate == "clap" || crate == "clap_builder"
		}
		prefix, _, split := rsSplitLast(path)
		if !split {
			return false
		}
		path = prefix
	}
	return false
}

// curFiles are the files of the program being read (nil: none).
func (p *rsPass) curFiles() map[string]bool {
	if p.cur == nil {
		return nil
	}
	return p.cur.files
}
