package entry

// The closed list of startup forms (claim file entry-typescript.md,
// section "Startup shapes", rows TSS-*). The capture marks the statements
// whose own syntax no row lists (TSEntryFunc.Shapes, evShape); the
// evaluator marks the steps whose values no row admits (a call it does
// not follow, a runtime function, a module that is neither a repository
// module nor a read library, a free name, a member read of a value no row
// lists, a branch it does not decide, a step that throws or exits). Once
// one runs, every later registration, root event and served tool of the
// program rests on EA-3 ("The committed program starts: its own startup
// code and the library's checks at startup run without error"): the fact
// tier does not claim it.

import (
	"fmt"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// unlistedAt records a step outside the closed list of startup forms
// (sticky for the rest of the program's run).
func (p *tsPass) unlistedAt(why string) {
	g := p.prog
	if g == nil || g.unlisted {
		return
	}
	g.unlisted = true
	g.unlistedWhy = why
	if tsTrace != nil {
		tsTrace("unlisted: " + why)
	}
}

// tsListedFree are the names no scope declares that a startup form may
// read (rows TSS-8, TSS-19): `undefined`, and in a CommonJS module the
// module system's `require`, `module` and `exports`; `process` only for
// process.argv (member, row TSS-9).
func (p *tsPass) listedFree(ctx tsCtx, name string) bool {
	switch name {
	case "undefined", "process", "console":
		return true
	case "require", "module", "exports":
		return ctx.f != nil && !p.runtimeESM(ctx.f)
	}
	return false
}

// tsListedRuntime are the runtime functions a startup form may call
// (row TSS-10): the console's writers, which the runtime audit classes as
// returning and which change no claim.
var tsListedRuntime = map[string]bool{"console.log": true, "console.info": true, "console.warn": true, "console.error": true, "console.debug": true}

// listedImport reports a module record whose load is a startup form (row
// TSS-1): a repository module or a read library; a record that binds
// only types loads nothing.
func tsRuntimeImport(rec facts.TSEntryModule) bool {
	if rec.TypeOnly {
		return false
	}
	if rec.Namespace != "" || len(rec.Names) == 0 {
		return true
	}
	for _, n := range rec.Names {
		if !n.TypeOnly {
			return true
		}
	}
	return false
}

// checkLinkListed checks the names an import or re-export declaration
// links against a repository module (row TSS-1, link checks the pass
// decides exactly): a name the module exports by its own declaration or a
// named re-export, or the default export of a module. A named import of a
// CommonJS module (cjs-module-lexer decides it at run time) or a name
// only an `export *` may provide (ambiguous or circular stars are link
// errors) is no startup form.
func (p *tsPass) checkLinkListed(mod *tsMod, rec facts.TSEntryModule) {
	if mod == nil || rec.TypeOnly {
		return
	}
	if rec.Star && rec.Namespace == "" && rec.Kind == facts.TSModExportFrom {
		if len(mod.stars) > 0 {
			p.unlistedAt("an export * of a module with export *")
		}
		return
	}
	for _, n := range rec.Names {
		if n.TypeOnly {
			continue
		}
		name := n.Name
		if rec.Kind == facts.TSModExportFrom {
			name = n.Local
			if name == "" {
				name = n.Name
			}
		}
		if name == "default" && (!mod.esm || mod.defaultV != nil) {
			continue
		}
		if !mod.esm {
			p.unlistedAt("a named import of a CommonJS module")
			return
		}
		if _, ok := mod.exports[name]; ok {
			continue
		}
		if _, ok := mod.reexports[name]; ok {
			continue
		}
		p.unlistedAt("an import of a name no declaration of the module exports (" + name + ")")
		return
	}
}

// tsBuiltinCtors are the built-in constructors and namespaces whose
// prototypes, static members or well-known symbols a program may change
// (closed list 3b of the startup shapes: a write refuses the program).
var tsBuiltinCtors = map[string]bool{
	"Object": true, "Array": true, "Function": true, "String": true, "Number": true, "Boolean": true, "Symbol": true,
	"Promise": true, "RegExp": true, "Date": true, "Map": true, "Set": true, "WeakMap": true, "WeakSet": true,
	"Error": true, "TypeError": true, "RangeError": true, "SyntaxError": true, "ReferenceError": true, "BigInt": true,
	"Reflect": true, "Proxy": true, "JSON": true, "Math": true, "Iterator": true, "ArrayBuffer": true,
}

// tsReadOnlyProtoMethods are methods of Object.prototype that only read
// their receiver and arguments.
var tsReadOnlyProtoMethods = map[string]bool{"hasOwnProperty": true, "propertyIsEnumerable": true, "isPrototypeOf": true, "toString": true, "valueOf": true}

// tsConversionCtors are the built-in conversion functions a method may be
// handed as a callback.
var tsConversionCtors = map[string]bool{"Number": true, "String": true, "Boolean": true}

// tsGlobalObjects name the global object.
var tsGlobalObjects = map[string]bool{"globalThis": true, "global": true, "window": true, "self": true}

// tsBuiltinRows are the rows of closed list 3b (claim file, section
// "Startup shapes"), 1:1 with its table (TestBuiltinRowsTS).
var tsBuiltinRows = []string{"TSS-B", "TSS-B1", "TSS-B2", "TSS-B3", "TSS-B4"}

// tsEA1Protos are the built-in constructors whose prototype a program
// may give a new key under EA-1 (row TSS-B1), each with the keys of its
// prototype chain below Object.prototype (Node 24) and the keys the
// engine, Node and the read libraries set on or read from its instances:
// a store of any other key is a key the prototype chain lacks, read only
// by code that asks for it. Object.prototype, Array.prototype,
// Function.prototype and Iterator.prototype (the iteration protocol every
// loop and spread runs) are missing on purpose: a write to them refuses
// (row TSS-B), as does a write to the prototype of a value a Node module
// whose classes the read libraries' objects inherit from (EventEmitter,
// the streams) or a read library exports.
var tsEA1Protos = map[string]string{
	"String":         "anchor at big blink bold charAt charCodeAt codePointAt concat constructor endsWith fixed fontcolor fontsize includes indexOf isWellFormed italics lastIndexOf length link localeCompare match matchAll normalize padEnd padStart repeat replace replaceAll search slice small split startsWith strike sub substr substring sup toLocaleLowerCase toLocaleUpperCase toLowerCase toString toUpperCase toWellFormed trim trimEnd trimLeft trimRight trimStart valueOf",
	"Number":         "constructor toExponential toFixed toLocaleString toPrecision toString valueOf",
	"Boolean":        "constructor toString valueOf",
	"Symbol":         "constructor description toString valueOf",
	"BigInt":         "constructor toLocaleString toString valueOf",
	"Promise":        "catch constructor finally then",
	"RegExp":         "compile constructor dotAll exec flags global hasIndices ignoreCase lastIndex multiline source sticky test toString unicode unicodeSets",
	"Date":           "constructor getDate getDay getFullYear getHours getMilliseconds getMinutes getMonth getSeconds getTime getTimezoneOffset getUTCDate getUTCDay getUTCFullYear getUTCHours getUTCMilliseconds getUTCMinutes getUTCMonth getUTCSeconds getYear setDate setFullYear setHours setMilliseconds setMinutes setMonth setSeconds setTime setUTCDate setUTCFullYear setUTCHours setUTCMilliseconds setUTCMinutes setUTCMonth setUTCSeconds setYear toDateString toGMTString toISOString toJSON toLocaleDateString toLocaleString toLocaleTimeString toString toTimeString toUTCString valueOf",
	"Map":            "clear constructor delete entries forEach get has keys set size values",
	"Set":            "add clear constructor delete difference entries forEach has intersection isDisjointFrom isSubsetOf isSupersetOf keys size symmetricDifference union values",
	"WeakMap":        "constructor delete get has set",
	"WeakSet":        "add constructor delete has",
	"ArrayBuffer":    "byteLength constructor detached maxByteLength resizable resize slice transfer transferToFixedLength",
	"Error":          tsErrorKeys,
	"TypeError":      tsErrorKeys,
	"RangeError":     tsErrorKeys,
	"SyntaxError":    tsErrorKeys,
	"ReferenceError": tsErrorKeys,
}

// tsErrorKeys are the keys of Error.prototype and of its kin, and the
// instance keys the engine (stack, cause, errors), Node's system errors
// (code, errno, syscall, path, address, port) and commander's errors
// (exitCode, nestedError) set and read.
const tsErrorKeys = "constructor message name toString stack cause errors code errno syscall path address port exitCode nestedError"

// tsObjectProtoKeys are the keys of Object.prototype (Node 24): a store
// of one of them on another prototype shadows it.
const tsObjectProtoKeys = "__defineGetter__ __defineSetter__ __lookupGetter__ __lookupSetter__ __proto__ constructor hasOwnProperty isPrototypeOf propertyIsEnumerable toLocaleString toString valueOf"

// tsEA1Store reports a store of a literal key the prototype chain lacks
// to the prototype of a built-in constructor of tsEA1Protos (row TSS-B1),
// with the constructor and the key.
func tsEA1Store(target *facts.TSExpr, builtin func(*facts.TSExpr) bool) (string, bool) {
	key := ""
	switch {
	case target.Kind == facts.TSMember:
		key = target.Name
	case target.Kind == facts.TSIndex && target.Index != nil && target.Index.Kind == facts.TSString:
		key = target.Index.Value
	default:
		return "", false
	}
	proto := target.Object
	if proto == nil || proto.Kind != facts.TSMember || proto.Name != "prototype" || !builtin(proto.Object) {
		return "", false
	}
	keys, ok := tsEA1Protos[proto.Object.Name]
	if !ok || key == "" || slices.Contains(strings.Fields(keys), key) || slices.Contains(strings.Fields(tsObjectProtoKeys), key) {
		return "", false
	}
	return proto.Object.Name + ".prototype." + key, true
}

// tsProtectedSource reports a module whose exports' prototypes the read
// libraries' objects inherit from or are (row TSS-B): the Node modules of
// EventEmitter and the streams (commander's Command is an EventEmitter;
// the SDKs' stdio transports read the process's streams) and the read
// libraries themselves.
func tsProtectedSource(src string) bool {
	switch strings.TrimPrefix(src, "node:") {
	case "events", "stream", "net", "tty", "fs", "readline":
		return true
	}
	return facts.TSEntryLibrary(src) != ""
}

// tsFreshCtors are the built-in constructors whose `new` always returns
// a new object (not `Object`, whose `new Object(x)` returns an object x).
var tsFreshCtors = map[string]bool{"Error": true, "TypeError": true, "RangeError": true, "SyntaxError": true, "ReferenceError": true,
	"EvalError": true, "URIError": true, "AggregateError": true, "Map": true, "Set": true, "WeakMap": true, "WeakSet": true, "Date": true}

// tsFreshObject reports an expression that evaluates to an object made
// there (closed list 3b, read-only forms): an object literal, `new` of a
// built-in constructor of tsFreshCtors, `Object.create(null)` or
// `Object.create(<object literal>)`. A defineProperty or assign on it
// changes no built-in.
func tsFreshObject(f *tsFile, r *facts.TSEntryFunc, a *facts.TSExpr, builtin func(*facts.TSExpr) bool) bool {
	if a == nil {
		return false
	}
	if a.Kind == facts.TSRef && a.Ref > 0 && a.Ref <= len(r.Calls) {
		a = &r.Calls[a.Ref-1].Call
	}
	switch a.Kind {
	case facts.TSObject:
		return true
	case facts.TSNew:
		return builtin(a.Object) && tsFreshCtors[a.Object.Name]
	case facts.TSCall:
		c := a.Object
		return c != nil && c.Kind == facts.TSMember && c.Name == "create" && builtin(c.Object) && c.Object.Name == "Object" &&
			len(a.Args) >= 1 && (a.Args[0].Kind == facts.TSNull || a.Args[0].Kind == facts.TSObject)
	}
	return false
}

// tsNoPrototype reports the first argument of a setPrototypeOf call that
// the pass proves is no prototype object (row TSS-B2): `this` in a class
// constructor (the instance being made), an object made there
// (tsFreshObject), `JSON.parse(..)` (plain objects and arrays), or a
// `const` the file binds once, in this function, to one of these. A
// value proven a built-in or a prototype of row TSS-B refuses
// (tsRefusedTarget); any other value (a getPrototypeOf result, a call's
// result, a value a field or parameter holds) is one the pass cannot
// identify: EA-1 (row TSS-B3).
func tsNoPrototype(f *tsFile, rec int, a *facts.TSExpr, builtin func(*facts.TSExpr) bool) bool {
	r := &f.e.Funcs[rec]
	if a.Kind == facts.TSRef && a.Ref > 0 && a.Ref <= len(r.Calls) {
		a = &r.Calls[a.Ref-1].Call
	}
	switch a.Kind {
	case facts.TSThis:
		return r.Kind == facts.TSFuncConstructor
	case facts.TSIdent:
		v := tsConstValue(f, rec, a.Name)
		if v == nil || v.Kind == facts.TSIdent {
			return false
		}
		return tsNoPrototype(f, rec, v, builtin)
	case facts.TSCall:
		if c := a.Object; c != nil && c.Kind == facts.TSMember && c.Name == "parse" && builtin(c.Object) && c.Object.Name == "JSON" {
			return true
		}
	}
	return tsFreshObject(f, r, a, builtin)
}

// tsConstValue returns the value of a `const` that binds name once in
// the file, in record rec, to a value (no pattern), or nil.
func tsConstValue(f *tsFile, rec int, name string) *facts.TSExpr {
	var found *facts.TSBinding
	for i := range f.e.Funcs {
		for j := range f.e.Funcs[i].Bindings {
			b := &f.e.Funcs[i].Bindings[j]
			if !slices.Contains(b.Names, name) {
				continue
			}
			if found != nil || i != rec || b.Kind != facts.TSBindConst || len(b.Names) != 1 || b.Pattern != nil {
				return nil
			}
			found = b
		}
	}
	if found == nil {
		return nil
	}
	return found.Value
}

// tsGetPrototypeOf returns the argument of `Object.getPrototypeOf(x)` or
// `Reflect.getPrototypeOf(x)` (a recorded call followed), or nil.
func tsGetPrototypeOf(r *facts.TSEntryFunc, e *facts.TSExpr, builtin func(*facts.TSExpr) bool) *facts.TSExpr {
	if e != nil && e.Kind == facts.TSRef && e.Ref > 0 && e.Ref <= len(r.Calls) {
		e = &r.Calls[e.Ref-1].Call
	}
	if e == nil || e.Kind != facts.TSCall || len(e.Args) != 1 {
		return nil
	}
	c := e.Object
	if c == nil || c.Kind != facts.TSMember || c.Name != "getPrototypeOf" || !builtin(c.Object) || c.Object.Name != "Object" && c.Object.Name != "Reflect" {
		return nil
	}
	return &e.Args[0]
}

// tsProtoEscapes returns the arguments of the getPrototypeOf calls of
// record rec whose result the program may keep or hand on (rows TSS-B,
// TSS-B3): a prototype read that way may be written later through a name,
// a parameter or a field the pass does not follow. A result is read only
// as an operand of `===` or `!==` (or a key read of it there), as the
// value or prototype a reflective
// call classifies (the first argument of `setPrototypeOf`, `assign`,
// `defineProperty`, `defineProperties`, `Reflect.set`,
// `Reflect.deleteProperty`, the argument of a getPrototypeOf), as the
// object of a store's target (tsBuiltinsTouchedIn classifies the store)
// or as the value of a `const` whose every use in the file is a
// comparison; anywhere else (an argument, an element, a property value,
// a member read or call, a return, a throw, another binding) it escapes.
func tsProtoEscapes(f *tsFile, rec int, builtin func(*facts.TSExpr) bool) []*facts.TSExpr {
	r := &f.e.Funcs[rec]
	calls := map[int]bool{} // getPrototypeOf calls by index
	for i := range r.Calls {
		if tsGetPrototypeOf(r, &r.Calls[i].Call, builtin) != nil {
			calls[i] = true
		}
	}
	if len(calls) == 0 {
		return nil
	}
	escaped := map[int]bool{}
	var inline []*facts.TSExpr
	// hit marks a getPrototypeOf result at e in an escaping position.
	hit := func(e *facts.TSExpr) {
		if e == nil {
			return
		}
		if e.Kind == facts.TSRef && calls[e.Ref-1] {
			escaped[e.Ref-1] = true
		} else if e.Kind == facts.TSCall {
			if x := tsGetPrototypeOf(r, e, builtin); x != nil {
				inline = append(inline, x)
			}
		}
	}
	reflective := func(e *facts.TSExpr) bool {
		c := e.Object
		if c == nil || c.Kind != facts.TSMember || !builtin(c.Object) || c.Object.Name != "Object" && c.Object.Name != "Reflect" {
			return false
		}
		switch c.Name {
		case "setPrototypeOf", "assign", "defineProperty", "defineProperties", "set", "deleteProperty", "getPrototypeOf":
			return true
		}
		return false
	}
	seenObj := map[int]bool{}
	var visit func(e *facts.TSExpr, safe bool)
	visit = func(e *facts.TSExpr, safe bool) {
		if e == nil {
			return
		}
		if !safe {
			hit(e)
		}
		switch e.Kind {
		case facts.TSRef:
			return
		case facts.TSBinary:
			strict := e.Name == "===" || e.Name == "!=="
			for i := range e.Args {
				visit(&e.Args[i], strict)
			}
			return
		case facts.TSCall, facts.TSNew:
			visit(e.Object, false)
			refl := e.Kind == facts.TSCall && reflective(e)
			for i := range e.Args {
				visit(&e.Args[i], refl && i == 0)
			}
			return
		case facts.TSMember:
			// A key read in a comparison (`getPrototypeOf(v)?._type ===
			// "x"`) reads the prototype only.
			visit(e.Object, safe && e.Name != "constructor" && e.Name != "prototype" && e.Name != "__proto__")
			return
		case facts.TSObject:
			if e.Obj > 0 && e.Obj <= len(f.e.Objects) && !seenObj[e.Obj] {
				seenObj[e.Obj] = true
				for k := range f.e.Objects[e.Obj-1].Keys {
					key := &f.e.Objects[e.Obj-1].Keys[k]
					visit(key.Key, false)
					visit(key.Value, false)
				}
			}
			return
		}
		visit(e.Object, false)
		visit(e.Index, false)
		for i := range e.Args {
			visit(&e.Args[i], false)
		}
	}
	for i := range r.Calls {
		c := &r.Calls[i].Call
		// A call's own record is no use of its result.
		visit(c.Object, false)
		refl := c.Kind == facts.TSCall && reflective(c)
		for j := range c.Args {
			visit(&c.Args[j], refl && j == 0)
		}
	}
	for i := range r.Stores {
		st := &r.Stores[i]
		t := &st.Target
		if t.Kind == facts.TSMember || t.Kind == facts.TSIndex {
			// The object of the target is classified by the store.
			visit(t.Object, true)
			visit(t.Index, false)
		} else {
			visit(t, false)
		}
		visit(st.Value, false)
	}
	compareOnly := func(name string) bool {
		for i := range f.e.Funcs {
			for _, u := range f.e.Funcs[i].Uses {
				if u.Name == name && (u.Ctx != facts.TSCtxCompare || len(u.Path) > 0) {
					return false
				}
			}
		}
		return true
	}
	for i := range r.Bindings {
		b := &r.Bindings[i]
		safe := b.Kind == facts.TSBindConst && len(b.Names) == 1 && b.Pattern == nil && compareOnly(b.Names[0])
		visit(b.Value, safe)
		visit(b.Pattern, false)
		visit(b.Iterable, false)
	}
	for _, v := range append(append([]facts.TSEntryValue(nil), r.Returns...), r.Throws...) {
		visit(v.Value, false)
	}
	for i := range r.Params {
		visit(r.Params[i].Default, false)
	}
	var out []*facts.TSExpr
	for i := range r.Calls {
		if escaped[i] {
			out = append(out, &r.Calls[i].Call.Args[0])
		}
	}
	return append(out, inline...)
}

// tsRefusedTarget reports a value the pass proves is a built-in, the
// prototype of one or a prototype a read library's objects inherit from
// (row TSS-B): a built-in constructor or the global object, a name bound
// to an export of a protected module (tsProtectedSource) or no
// declaration of the file binds (foreign), a member of one, a member chain
// the prototype check refuses (through `prototype` of a built-in, of a
// protected name or of a name no declaration binds, `constructor.prototype`,
// `__proto__`), what getPrototypeOf returns for a value whose prototype
// is proven such a prototype (tsRefusedProtoOf), or a `const` the file
// binds once, in this function, to one of these. Any other value the pass
// cannot identify (a parameter, a field, a call's result) is no proof:
// a reflective write on it rests on EA-1 (row TSS-B3).
func tsRefusedTarget(f *tsFile, rec int, a *facts.TSExpr, builtin, foreign func(*facts.TSExpr) bool, chain func(*facts.TSExpr) string, depth int) bool {
	r := &f.e.Funcs[rec]
	if a == nil || depth > 8 {
		return a != nil
	}
	if a.Kind == facts.TSRef && a.Ref > 0 && a.Ref <= len(r.Calls) {
		a = &r.Calls[a.Ref-1].Call
	}
	switch a.Kind {
	case facts.TSIdent:
		if foreign(a) {
			return true
		}
		if v := tsConstValue(f, rec, a.Name); v != nil {
			return tsRefusedTarget(f, rec, v, builtin, foreign, chain, depth+1)
		}
		return false
	case facts.TSMember, facts.TSIndex:
		root := tsRootExpr(a)
		return chain(a) != "" || root != nil && root.Kind == facts.TSIdent && foreign(root)
	case facts.TSCall:
		if x := tsGetPrototypeOf(r, a, builtin); x != nil {
			return tsRefusedProtoOf(f, rec, x, builtin, foreign, chain, depth+1)
		}
	}
	return false
}

// tsRefusedProtoOf reports a value whose prototype the pass proves is a
// prototype of row TSS-B: a literal (an object, array, function, class,
// string, number or template: Object.prototype, Array.prototype,
// Function.prototype and their kin), a value tsRefusedTarget proves
// (the prototype of a built-in or of a prototype), an object `new` of a
// built-in, a protected name or a global makes (its prototype is theirs), what
// getPrototypeOf returns (a prototype's prototype), or a `const` bound
// once, in this function, to one of these.
func tsRefusedProtoOf(f *tsFile, rec int, x *facts.TSExpr, builtin, foreign func(*facts.TSExpr) bool, chain func(*facts.TSExpr) string, depth int) bool {
	r := &f.e.Funcs[rec]
	if x == nil || depth > 8 {
		return x != nil
	}
	if x.Kind == facts.TSRef && x.Ref > 0 && x.Ref <= len(r.Calls) {
		x = &r.Calls[x.Ref-1].Call
	}
	switch x.Kind {
	case facts.TSObject, facts.TSArray, facts.TSFunc, facts.TSClass, facts.TSString, facts.TSNumber, facts.TSTemplate, facts.TSBool:
		return true
	case facts.TSNew:
		root := tsRootExpr(x.Object)
		return root != nil && root.Kind == facts.TSIdent && foreign(root)
	case facts.TSIdent:
		if v := tsConstValue(f, rec, x.Name); v != nil {
			return tsRefusedProtoOf(f, rec, v, builtin, foreign, chain, depth+1)
		}
	case facts.TSCall:
		if tsGetPrototypeOf(r, x, builtin) != nil {
			return true
		}
	}
	return tsRefusedTarget(f, rec, x, builtin, foreign, chain, depth+1)
}

// tsFreshElements reports `<x>.map(<function>)` whose function returns
// only fresh objects (tsFreshObject) and throws nothing: spread into
// Object.assign, its first element is the target, an object the callback
// made when map is Array.prototype.map (a write to Array.prototype refuses
// the program, row TSS-B). As for a target held by a name (read-only
// already), the pass does not prove what x is.
func tsFreshElements(f *tsFile, r *facts.TSEntryFunc, e *facts.TSExpr) bool {
	if e != nil && e.Kind == facts.TSRef && e.Ref > 0 && e.Ref <= len(r.Calls) {
		e = &r.Calls[e.Ref-1].Call
	}
	if e == nil || e.Kind != facts.TSCall || e.Object == nil || e.Object.Kind != facts.TSMember || e.Object.Name != "map" || len(e.Args) != 1 || e.Args[0].Kind != facts.TSFunc {
		return false
	}
	fi := e.Args[0].Func - 1
	if fi < 0 || fi >= len(f.e.Funcs) {
		return false
	}
	cb := &f.e.Funcs[fi]
	if len(cb.Returns) == 0 || len(cb.Throws) > 0 {
		return false
	}
	for _, ret := range cb.Returns {
		if !tsFreshObject(f, cb, ret.Value, func(x *facts.TSExpr) bool { return false }) {
			return false
		}
	}
	return true
}

// tsBuiltinUse is what closed list 3b finds in a program: a reference
// that refuses the program (row TSS-B) or the stores of new keys on
// built-in prototypes its claims rest on under EA-1 (row TSS-B1).
type tsBuiltinUse struct {
	refuse string
	ea1    []string
	// protoSets are the setPrototypeOf calls and `__proto__` stores on a
	// value the pass proves is no prototype (row TSS-B2): every claim
	// rests on EA-1 too.
	protoSets []string
	// unknown are the reflective writes on a value the pass cannot
	// identify (row TSS-B3): EA-1.
	unknown []string
	// handed are the built-in constructors handed to a call of a package
	// outside the repository the pass does not follow (row TSS-B4): EA-1
	// and EA-5.
	handed []string
	// protValue is a name bound to a protected module's export handed to
	// a function the file names (`patch(Command)`; not a method): beside a
	// write of row TSS-B3 it may be the value written, so the program
	// refuses.
	protValue string
}

// builtinsTouched reports a reference in a module of the program to a
// built-in prototype, constructor or well-known symbol that the pass
// cannot prove read-only (startup shapes, closed list 3b, row TSS-B): a
// member chain through `prototype` of a built-in, of a value no
// repository name holds or of a value a protected module exports,
// `__proto__`, `constructor.prototype`, the prototype functions of Object
// and Reflect, defineProperty or assign on a built-in or the global
// object, a store on a built-in, or a built-in bound to a name or handed
// to a call. The program claims nothing. A store of a new key on the
// prototype of a built-in of tsEA1Protos (row TSS-B1) is listed in ea1
// with its site instead, a setPrototypeOf on a value proven no prototype
// (row TSS-B2) in protoSets, a reflective write on a value the pass
// cannot identify (row TSS-B3) in unknown, a built-in constructor handed
// to a package's function (row TSS-B4) in handed: the program's claims
// rest on EA-1 (and EA-5 for TSS-B4).
func (p *tsPass) builtinsTouched() tsBuiltinUse {
	var use tsBuiltinUse
	for _, file := range tsSortedKeys(p.prog.files) {
		f := p.files[file]
		if f == nil || f.e == nil {
			continue
		}
		f.prepare()
		protected := tsProtectedNames(f)
		pkg := p.packageNames(file, f)
		for rec := range f.e.Funcs {
			in := tsBuiltinsTouchedIn(f, rec, protected, pkg)
			if in.refuse != "" {
				return tsBuiltinUse{refuse: file + ": " + in.refuse}
			}
			for _, site := range in.ea1 {
				use.ea1 = append(use.ea1, file+":"+site)
			}
			for _, site := range in.protoSets {
				use.protoSets = append(use.protoSets, file+":"+site)
			}
			for _, site := range in.unknown {
				use.unknown = append(use.unknown, file+":"+site)
			}
			for _, site := range in.handed {
				use.handed = append(use.handed, file+":"+site)
			}
			if use.protValue == "" && in.protValue != "" {
				use.protValue = file + ": " + in.protValue
			}
		}
	}
	if len(use.unknown) > 0 && use.protValue != "" {
		// A reflective write on a value the pass cannot identify beside a
		// library's or a protected Node module's export used as a value:
		// the export may be what is written (row TSS-B).
		return tsBuiltinUse{refuse: use.protValue + " handed on beside a reflective write (" + use.unknown[0] + ")"}
	}
	return use
}

// packageNames returns the local names a file binds to a value of a
// package outside the repository (resolveSpec: tsModPackage, neither a
// read library nor a Node built-in module), by import declarations and
// `require(<literal>)` bindings: calls of their functions are calls the
// pass does not follow (EA-5).
func (p *tsPass) packageNames(file string, f *tsFile) map[string]bool {
	names, shadowed := map[string]bool{}, map[string]bool{}
	for _, m := range f.e.Modules {
		if m.Kind != facts.TSModImport || m.TypeOnly {
			continue
		}
		if k, _ := p.resolveSpec(file, m.Source); k != tsModPackage {
			continue
		}
		if m.Namespace != "" {
			names[m.Namespace] = true
		}
		for _, n := range m.Names {
			local := n.Local
			if local == "" {
				local = n.Name
			}
			if !n.TypeOnly {
				names[local] = true
			}
		}
	}
	for ri := range f.e.Funcs {
		r := &f.e.Funcs[ri]
		for _, b := range r.Bindings {
			v := b.Value
			for v != nil && (v.Kind == facts.TSMember || v.Kind == facts.TSRef) {
				if v.Kind == facts.TSRef {
					if v.Ref <= 0 || v.Ref > len(r.Calls) {
						break
					}
					v = &r.Calls[v.Ref-1].Call
					continue
				}
				v = v.Object
			}
			if v != nil && v.Kind == facts.TSCall && tsIsName(v.Object, "require") && len(v.Args) == 1 && v.Args[0].Kind == facts.TSString {
				if k, _ := p.resolveSpec(file, v.Args[0].Value); k == tsModPackage {
					for _, n := range b.Names {
						names[n] = true
					}
					continue
				}
			}
			if b.Kind != facts.TSBindImport {
				// A name the file binds otherwise too may hold a
				// repository function: not a package's.
				for _, n := range b.Names {
					shadowed[n] = true
				}
			}
		}
		for _, prm := range r.Params {
			for _, n := range prm.Names {
				shadowed[n] = true
			}
		}
	}
	for n := range shadowed {
		delete(names, n)
	}
	return names
}

// tsProtectedNames returns the local names a file binds to a value of a
// protected module (tsProtectedSource): import declarations and
// `require(<literal>)` bindings, destructured or not.
func tsProtectedNames(f *tsFile) map[string]bool {
	names := map[string]bool{}
	for _, m := range f.e.Modules {
		if m.Kind != facts.TSModImport || !tsProtectedSource(m.Source) {
			continue
		}
		if m.Namespace != "" {
			names[m.Namespace] = true
		}
		for _, n := range m.Names {
			local := n.Local
			if local == "" {
				local = n.Name
			}
			names[local] = true
		}
	}
	for ri := range f.e.Funcs {
		r := &f.e.Funcs[ri]
		for _, b := range r.Bindings {
			v := b.Value
			for v != nil && (v.Kind == facts.TSMember || v.Kind == facts.TSIndex || v.Kind == facts.TSRef) {
				if v.Kind == facts.TSRef {
					if v.Ref <= 0 || v.Ref > len(r.Calls) {
						break
					}
					v = &r.Calls[v.Ref-1].Call
					continue
				}
				v = v.Object
			}
			if v != nil && v.Kind == facts.TSCall && tsIsName(v.Object, "require") && len(v.Args) > 0 &&
				v.Args[0].Kind == facts.TSString && tsProtectedSource(v.Args[0].Value) {
				for _, n := range b.Names {
					names[n] = true
				}
			}
		}
	}
	return names
}

// tsUtilInherits reports a call of util.inherits by a name an import
// declaration binds to it (`import { inherits } from "util"`, a
// namespace or default import of util): it sets the prototype of its
// first argument's prototype to its second's, reading the second only.
func tsUtilInherits(f *tsFile, callee *facts.TSExpr) bool {
	if callee == nil {
		return false
	}
	for _, m := range f.e.Modules {
		if m.Kind != facts.TSModImport || strings.TrimPrefix(m.Source, "node:") != "util" || m.TypeOnly {
			continue
		}
		if callee.Kind == facts.TSIdent {
			for _, n := range m.Names {
				local := n.Local
				if local == "" {
					local = n.Name
				}
				if n.Name == "inherits" && local == callee.Name && !n.TypeOnly {
					return true
				}
			}
			continue
		}
		if callee.Kind != facts.TSMember || callee.Name != "inherits" || callee.Object == nil || callee.Object.Kind != facts.TSIdent {
			continue
		}
		if m.Namespace == callee.Object.Name {
			return true
		}
		for _, n := range m.Names {
			if n.Name == "default" && n.Local == callee.Object.Name {
				return true
			}
		}
	}
	return false
}

// tsReflectiveFuncs are the functions of Object and Reflect that write a
// prototype or keys of their first argument, or read a prototype: called
// directly they are classified on their arguments (tsBuiltinsTouchedIn,
// tsProtoEscapes); read as a value they may be applied to anything.
var tsReflectiveFuncs = map[string]bool{"setPrototypeOf": true, "getPrototypeOf": true, "defineProperty": true, "defineProperties": true,
	"assign": true, "set": true, "deleteProperty": true, "__defineGetter__": true, "__defineSetter__": true}

// Target classes of a reflective store (tsBuiltinsTouchedIn).
const (
	tsOwnTarget     = "own"
	tsUnknownTarget = "unknown"
)

// tsBuiltinsIn is what closed list 3b finds in one record (tsBuiltinUse).
type tsBuiltinsIn struct {
	refuse                          string
	ea1, protoSets, unknown, handed []string
	protValue                       string
}

func tsBuiltinsTouchedIn(f *tsFile, rec int, protected, pkg map[string]bool) tsBuiltinsIn {
	f.prepare()
	var ea1, sets, unknown, handed []string
	var callSpan facts.TSSpan
	protValue := ""
	namespaces := map[string]bool{}
	for _, m := range f.e.Modules {
		if m.Kind == facts.TSModImport && m.Namespace != "" {
			// A module namespace object: its prototype and keys cannot
			// be written (setPrototypeOf fails, a store throws).
			namespaces[m.Namespace] = true
		}
	}
	r := &f.e.Funcs[rec]
	declared := func(name string) bool {
		for _, d := range f.decl {
			if len(d[name]) > 0 {
				return true
			}
		}
		return false
	}
	builtin := func(e *facts.TSExpr) bool {
		return e != nil && e.Kind == facts.TSIdent && (tsBuiltinCtors[e.Name] || tsGlobalObjects[e.Name]) && !declared(e.Name)
	}
	// foreign: a built-in, a name bound to a protected module's export, or
	// a name no declaration of the file binds (a global).
	foreign := func(e *facts.TSExpr) bool {
		return e != nil && e.Kind == facts.TSIdent && (builtin(e) || protected[e.Name] || !declared(e.Name))
	}
	memberName := func(x *facts.TSExpr) string {
		if x.Kind == facts.TSMember {
			return x.Name
		}
		if x.Kind == facts.TSIndex && x.Index != nil && x.Index.Kind == facts.TSString {
			return x.Index.Value
		}
		return ""
	}
	inTarget := false
	// chain reports a member chain through prototype, __proto__ or
	// constructor.prototype whose root is a built-in or no repository name.
	chain := func(e *facts.TSExpr) string {
		proto, ctor := false, false
		x := e
		for ; x != nil && (x.Kind == facts.TSMember || x.Kind == facts.TSIndex); x = x.Object {
			switch memberName(x) {
			case "__proto__":
				return "__proto__"
			case "prototype":
				proto = true
			case "constructor":
				if proto {
					ctor = true
				}
			}
		}
		if !proto {
			return ""
		}
		if ctor || x == nil || x.Kind != facts.TSIdent || builtin(x) || protected[x.Name] || !declared(x.Name) && x.Name != "exports" && x.Name != "module" {
			if !inTarget && e.Kind == facts.TSMember && e.Object != nil && memberName(e.Object) == "prototype" && e.Name != "constructor" && e.Name != "__proto__" {
				// Builtin.prototype.m read as a value: a method read.
				return ""
			}
			return "a prototype of a built-in or of a value no repository name holds"
		}
		return ""
	}
	var walk func(e *facts.TSExpr, readOnly bool) string
	walk = func(e *facts.TSExpr, readOnly bool) string {
		if e == nil {
			return ""
		}
		if e.Kind == facts.TSCall || e.Kind == facts.TSNew {
			callee := e.Object
			argsReadOnly := false
			if callee != nil && callee.Kind == facts.TSMember && (callee.Name == "call" || callee.Name == "apply") {
				// X.prototype.m.call(..): a read of the method; a method of
				// Object.prototype that only reads its receiver reads its
				// arguments too (hasOwnProperty.call(Object.prototype, k)).
				if w := walk(callee.Object, true); w != "" {
					return w
				}
				if m := callee.Object; m != nil && m.Kind == facts.TSMember && tsReadOnlyProtoMethods[m.Name] {
					argsReadOnly = true
				}
			} else if w := walk(callee, false); w != "" {
				return w
			}
			if callee != nil && callee.Kind == facts.TSMember && builtin(callee.Object) {
				switch callee.Name {
				case "setPrototypeOf", "__defineGetter__", "__defineSetter__":
					if callee.Name == "setPrototypeOf" && (callee.Object.Name == "Object" || callee.Object.Name == "Reflect") && len(e.Args) == 2 {
						switch {
						case tsNoPrototype(f, rec, &e.Args[0], builtin):
							// The value whose prototype is set is proven no
							// prototype (row TSS-B2): every claim rests on
							// EA-1; the new prototype is checked as any
							// other expression.
							sets = append(sets, fmt.Sprintf("%d %s.setPrototypeOf", callSpan[0], callee.Object.Name))
						case tsRefusedTarget(f, rec, &e.Args[0], builtin, foreign, chain, 0):
							// A built-in or a prototype of row TSS-B.
							return callee.Object.Name + "." + callee.Name
						default:
							// A value the pass cannot identify (row
							// TSS-B3): every claim rests on EA-1; the value
							// is checked as any other expression.
							unknown = append(unknown, fmt.Sprintf("%d %s.setPrototypeOf", callSpan[0], callee.Object.Name))
							if w := walk(&e.Args[0], true); w != "" {
								return w
							}
						}
						return walk(&e.Args[1], false)
					}
					return callee.Object.Name + "." + callee.Name
				case "defineProperty", "defineProperties", "assign", "set", "deleteProperty":
					if len(e.Args) > 0 {
						a := &e.Args[0]
						if a.Kind == facts.TSRef && a.Ref > 0 && a.Ref <= len(r.Calls) {
							a = &r.Calls[a.Ref-1].Call
						}
						ownedChain := false
						if a.Kind == facts.TSMember {
							// X.prototype or X.y of a repository name: the
							// chain check above decides the prototype part.
							root := tsRootExpr(a)
							ownedChain = root != nil && root.Kind == facts.TSIdent && !builtin(root) && declared(root.Name) && chain(a) == ""
						}
						fresh := tsFreshObject(f, r, a, builtin) || callee.Name == "assign" && a.Kind == facts.TSSpread && tsFreshElements(f, r, a.Object)
						if !ownedChain && !fresh && (builtin(a) || a.Kind != facts.TSIdent && a.Kind != facts.TSObject && a.Kind != facts.TSThis) {
							if !(a.Kind == facts.TSMember && a.Name == "exports" && tsIsName(a.Object, "module")) {
								if builtin(a) || tsRefusedTarget(f, rec, a, builtin, foreign, chain, 0) {
									return callee.Object.Name + "." + callee.Name + " of a value no repository name holds"
								}
								// A value the pass cannot identify (a field, a
								// call's result; row TSS-B3): every claim rests
								// on EA-1.
								unknown = append(unknown, fmt.Sprintf("%d %s.%s", callSpan[0], callee.Object.Name, callee.Name))
							}
						}
					}
				}
			}
			inherits := len(e.Args) == 2 && e.Kind == facts.TSCall && !builtin(&e.Args[0]) && tsUtilInherits(f, callee)
			root := tsRootExpr(callee)
			unfollowed := root != nil && root.Kind == facts.TSIdent && pkg[root.Name]
			for i := range e.Args {
				a := &e.Args[i]
				if protValue == "" && a.Kind == facts.TSIdent && protected[a.Name] && !namespaces[a.Name] && !inherits &&
					callee != nil && callee.Kind == facts.TSIdent && !pkg[callee.Name] && !protected[callee.Name] && !builtin(callee) && declared(callee.Name) {
					// A protected export handed to a function the file
					// names (`patch(Command)`): beside a write of row
					// TSS-B3 it may be the value written.
					protValue = a.Name
				}
				if builtin(a) && a.Name != "globalThis" && !tsConversionCtors[a.Name] && !(inherits && i == 1 && tsBuiltinCtors[a.Name]) {
					// util.inherits(C, Builtin) reads Builtin.prototype
					// only (it sets the prototype of C.prototype).
					// A conversion function handed to a call (`ids.map(Number)`,
					// `.filter(Boolean)`) is read only, unless a store through
					// the prototype of a name no declaration binds (below).
					if unfollowed && tsBuiltinCtors[a.Name] {
						// A built-in constructor handed to a function of a
						// package outside the repository the pass does not
						// follow (`new FixedDeque(Array, n)`; row TSS-B4):
						// every claim rests on EA-5 (the call does not
						// change it) and EA-1 (no reflection there changes
						// the commands, tools or the library's objects).
						handed = append(handed, fmt.Sprintf("%d %s", callSpan[0], a.Name))
						continue
					}
					return "a built-in handed to a call"
				}
				if w := walk(a, argsReadOnly); w != "" {
					return w
				}
			}
			return ""
		}
		if e.Kind == facts.TSBinary && (e.Name == "===" || e.Name == "!==") {
			// A strict equality reads its operands and calls nothing: a
			// prototype compared there (`proto === Object.prototype`) is
			// read only.
			for i := range e.Args {
				if w := walk(&e.Args[i], true); w != "" {
					return w
				}
			}
			return ""
		}
		if !readOnly {
			if w := chain(e); w != "" {
				return w
			}
		} else if w := chain(e); w == "__proto__" {
			return w
		}
		childRO := readOnly || !inTarget && e.Kind == facts.TSMember && e.Object != nil && memberName(e.Object) == "prototype" &&
			e.Name != "constructor" && e.Name != "__proto__"
		if w := walk(e.Object, childRO); w != "" {
			return w
		}
		if w := walk(e.Index, false); w != "" {
			return w
		}
		for i := range e.Args {
			if w := walk(&e.Args[i], false); w != "" {
				return w
			}
		}
		return ""
	}
	isParam := func(name string) bool {
		for i := range f.e.Funcs {
			for _, prm := range f.e.Funcs[i].Params {
				if slices.Contains(prm.Names, name) {
					return true
				}
			}
		}
		return false
	}
	// reflective classifies a store that sets the prototype of a value
	// (`x.__proto__ = p`) or writes a key of a prototype (`x.__proto__.k =
	// v`, `Object.getPrototypeOf(x).k = v`, `P.prototype.k = v` or
	// `P.prototype = v` for a parameter P): done reports such a store;
	// why is tsOwnTarget for a value proven no prototype (row TSS-B2),
	// tsUnknownTarget for one the pass cannot identify (row TSS-B3), the
	// refusal for one proven a built-in or a prototype of row TSS-B, or ""
	// for a key of a prototype the program owns. The parts of the target
	// are checked as any other expression.
	reflective := func(s *facts.TSEntryStore) (why, site string, done bool) {
		t := &s.Target
		if t.Kind != facts.TSMember && t.Kind != facts.TSIndex || t.Object == nil {
			return "", "", false
		}
		obj := t.Object
		check := func(parts ...*facts.TSExpr) string {
			for _, x := range parts {
				if w := walk(x, true); w != "" {
					return w
				}
			}
			return ""
		}
		switch {
		case memberName(t) == "__proto__" && s.Op == "=":
			switch {
			case tsNoPrototype(f, rec, obj, builtin):
				why = tsOwnTarget
			case tsRefusedTarget(f, rec, obj, builtin, foreign, chain, 0):
				return "__proto__", "", true
			default:
				why = tsUnknownTarget
			}
			if w := check(obj); w != "" {
				return w, "", true
			}
			return why, "__proto__", true
		case memberName(obj) == "__proto__" && obj.Object != nil:
			if tsRefusedProtoOf(f, rec, obj.Object, builtin, foreign, chain, 0) {
				return "__proto__", "", true
			}
			if w := check(obj.Object, t.Index); w != "" {
				return w, "", true
			}
			return tsUnknownTarget, "__proto__ key", true
		case tsGetPrototypeOf(r, obj, builtin) != nil:
			x := tsGetPrototypeOf(r, obj, builtin)
			if tsRefusedProtoOf(f, rec, x, builtin, foreign, chain, 0) {
				return "a store through getPrototypeOf", "", true
			}
			if w := check(x, t.Index); w != "" {
				return w, "", true
			}
			return tsUnknownTarget, "getPrototypeOf key", true
		}
		proto := t
		if memberName(t) != "prototype" {
			proto = obj
		}
		if memberName(proto) == "prototype" && proto.Object != nil && proto.Object.Kind == facts.TSIdent && isParam(proto.Object.Name) &&
			!builtin(proto.Object) && !protected[proto.Object.Name] {
			if w := check(t.Index); w != "" {
				return w, "", true
			}
			return tsUnknownTarget, "a parameter's prototype", true
		}
		return "", "", false
	}
	for _, c := range r.Calls {
		callSpan = c.Span
		if w := walk(&c.Call, false); w != "" {
			return tsBuiltinsIn{refuse: w}
		}
	}
	for _, x := range tsProtoEscapes(f, rec, builtin) {
		// A prototype read through getPrototypeOf that the program keeps
		// or hands on: of a value proven a built-in's or a library
		// object's, TSS-B; of another value, TSS-B3.
		if tsRefusedProtoOf(f, rec, x, builtin, foreign, chain, 0) {
			return tsBuiltinsIn{refuse: "a prototype read through getPrototypeOf and kept or handed on"}
		}
		unknown = append(unknown, "getPrototypeOf kept or handed on")
	}
	for _, u := range r.Uses {
		// A reflective function of Object or Reflect read as a value
		// (bound, handed on, `.call`, `.apply`): what it is applied to is
		// not identified (row TSS-B3).
		if (u.Name != "Object" && u.Name != "Reflect") || declared(u.Name) || len(u.Path) == 0 || !tsReflectiveFuncs[u.Path[0]] {
			continue
		}
		if len(u.Path) == 1 && u.Ctx == facts.TSCtxCallee {
			continue
		}
		unknown = append(unknown, u.Name+"."+u.Path[0]+" as a value")
	}
	for _, s := range r.Stores {
		if site, ok := tsEA1Store(&s.Target, builtin); ok && s.Op == "=" {
			// A new key on a built-in prototype (row TSS-B1): the
			// program's claims rest on EA-1; the stored value is
			// checked as any other expression.
			ea1 = append(ea1, fmt.Sprintf("%d %s", s.Span[0], site))
			if builtin(s.Value) {
				return tsBuiltinsIn{refuse: "a built-in stored"}
			}
			if w := walk(s.Value, false); w != "" {
				return tsBuiltinsIn{refuse: w}
			}
			continue
		}
		if root := tsRootExpr(&s.Target); root != nil && builtin(root) && root.Name != "globalThis" && root.Name != "global" && root.Name != "window" && root.Name != "self" {
			return tsBuiltinsIn{refuse: "a store on a built-in"}
		}
		if why, site, done := reflective(&s); done {
			// A store that sets a prototype or writes a key of one (rows
			// TSS-B, TSS-B2, TSS-B3).
			switch why {
			case "":
			case tsOwnTarget:
				sets = append(sets, fmt.Sprintf("%d %s", s.Span[0], site))
			case tsUnknownTarget:
				unknown = append(unknown, fmt.Sprintf("%d %s", s.Span[0], site))
			default:
				return tsBuiltinsIn{refuse: why}
			}
			if builtin(s.Value) {
				return tsBuiltinsIn{refuse: "a built-in stored"}
			}
			if w := walk(s.Value, false); w != "" {
				return tsBuiltinsIn{refuse: w}
			}
			continue
		}
		inTarget = true
		w := walk(&s.Target, false)
		inTarget = false
		if w != "" {
			return tsBuiltinsIn{refuse: w}
		}
		for x := &s.Target; x != nil && (x.Kind == facts.TSMember || x.Kind == facts.TSIndex); x = x.Object {
			// A store through the prototype of a parameter or variable
			// (which may hold a built-in handed to it): only a function or
			// class declaration of the file is a prototype the program owns.
			if memberName(x) != "prototype" {
				continue
			}
			root := tsRootExpr(x)
			param := root == nil || root.Kind != facts.TSIdent
			if !param {
				for i := range f.e.Funcs {
					for _, prm := range f.e.Funcs[i].Params {
						param = param || slices.Contains(prm.Names, root.Name)
					}
				}
			}
			if param {
				return tsBuiltinsIn{refuse: "a store through a prototype the program does not declare"}
			}
		}
		for x := &s.Target; x != nil; x = x.Object {
			// A store through what getPrototypeOf returns.
			if x.Kind == facts.TSCall && x.Object != nil && x.Object.Kind == facts.TSMember && x.Object.Name == "getPrototypeOf" {
				return tsBuiltinsIn{refuse: "a store through getPrototypeOf"}
			}
			if x.Kind == facts.TSRef && x.Ref > 0 && x.Ref <= len(r.Calls) {
				if c := r.Calls[x.Ref-1].Call; c.Object != nil && c.Object.Kind == facts.TSMember && c.Object.Name == "getPrototypeOf" {
					return tsBuiltinsIn{refuse: "a store through getPrototypeOf"}
				}
			}
		}
		if builtin(s.Value) {
			return tsBuiltinsIn{refuse: "a built-in stored"}
		}
		if w := walk(s.Value, false); w != "" {
			return tsBuiltinsIn{refuse: w}
		}
	}
	for _, b := range r.Bindings {
		if b.Kind == facts.TSBindImport {
			continue
		}
		if builtin(b.Value) {
			return tsBuiltinsIn{refuse: "a built-in bound to a name"}
		}
		for _, e := range []*facts.TSExpr{b.Value, b.Pattern, b.Iterable} {
			if w := walk(e, false); w != "" {
				return tsBuiltinsIn{refuse: w}
			}
		}
	}
	for _, v := range append(append([]facts.TSEntryValue(nil), r.Returns...), r.Throws...) {
		if w := walk(v.Value, false); w != "" {
			return tsBuiltinsIn{refuse: w}
		}
	}
	if rec == 0 {
		for oi := range f.e.Objects {
			for _, k := range f.e.Objects[oi].Keys {
				if k.Name == "__proto__" {
					return tsBuiltinsIn{refuse: "__proto__"}
				}
				if w := walk(k.Value, false); w != "" {
					return tsBuiltinsIn{refuse: w}
				}
			}
		}
	}
	in := tsBuiltinsIn{ea1: ea1, protoSets: sets, unknown: unknown, handed: handed}
	in.protValue = protValue
	return in
}

// argvUnlisted reports a reference in a module of the program to the
// arguments or to `process` outside the listed forms (startup shapes,
// closed list 3a): process.argv handed to a call, process.argv.slice(n),
// process.argv[<literal>] read, process.argv.length read, and
// `require.main === module`. Any other reference (process as a value,
// globalThis.process, a load of the process module, getBuiltinModule,
// module.require, Module._load, process.mainModule, process.argv stored
// or returned) may change the arguments: dispatch and handlers are
// unproven (EA-6 covers only writes outside the repository).
func (p *tsPass) argvUnlisted() (string, bool) {
	for file := range p.prog.files {
		f := p.files[file]
		if f == nil || f.e == nil {
			continue
		}
		f.prepare()
		// `import process from "node:process"` (default or namespace):
		// its local name reads as the global process; any other load of
		// the process or module module is not listed.
		procNames := map[string]bool{}
		for _, m := range f.e.Modules {
			if m.Source == "module" || m.Source == "node:module" {
				return file + ": a load of " + m.Source, true
			}
			if m.Source != "process" && m.Source != "node:process" {
				continue
			}
			if m.Kind != facts.TSModImport {
				return file + ": a load of " + m.Source, true
			}
			if m.Namespace != "" {
				procNames[m.Namespace] = true
			}
			for _, n := range m.Names {
				if n.Name != "default" {
					return file + ": an import of " + n.Name + " from " + m.Source, true
				}
				local := n.Local
				if local == "" {
					local = n.Name
				}
				procNames[local] = true
			}
		}
		for rec := range f.e.Funcs {
			for _, u := range f.e.Funcs[rec].Uses {
				if procNames[u.Name] {
					u.Name = "process"
				} else if _, _, ok := f.resolveName(rec, u.Block, u.Name); ok {
					continue
				}
				for _, step := range u.Path {
					if step == "getBuiltinModule" || step == "_load" || step == "mainModule" {
						return file + ": " + step, true
					}
				}
				switch u.Name {
				case "process":
					if len(u.Path) == 0 || u.Path[0] == "[]" {
						return file + ": process as a value", true
					}
					if u.Path[0] != "argv" {
						continue
					}
					switch {
					case len(u.Path) == 1 && u.Ctx == facts.TSCtxArg:
					case len(u.Path) == 2 && u.Path[1] == "slice" && u.Ctx == facts.TSCtxCallee:
					case len(u.Path) == 2 && u.Path[1] != "[]" && (u.Ctx == facts.TSCtxRead || u.Ctx == facts.TSCtxCompare || u.Ctx == facts.TSCtxArg) && tsArgvIndexRead(u.Path[1]):
						// An element or the length read, also handed to a
						// call: a string or a number (a copy), through which
						// no code reaches the vector.
					default:
						return file + ": process.argv outside the listed forms", true
					}
				case "globalThis", "global", "window", "self":
					if len(u.Path) == 0 || u.Path[0] == "process" || u.Path[0] == "[]" {
						return file + ": the global process", true
					}
				case "module":
					if len(u.Path) > 0 && (u.Path[0] == "require" || u.Path[0] == "constructor") {
						return file + ": module." + u.Path[0], true
					}
				case "require":
					if len(u.Path) > 0 && u.Path[0] == "main" && !(len(u.Path) == 1 && u.Ctx == facts.TSCtxCompare) {
						return file + ": require.main", true
					}
				}
			}
		}
	}
	return "", false
}

// tsArgvIndexRead reports a literal index or `length` of process.argv.
func tsArgvIndexRead(step string) bool {
	if step == "length" {
		return true
	}
	for _, r := range step {
		if r < '0' || r > '9' {
			return false
		}
	}
	return step != ""
}
