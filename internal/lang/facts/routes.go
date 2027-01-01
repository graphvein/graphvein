package facts

import (
	"slices"
	"sort"

	"github.com/graphvein/graphvein/internal/contract"
)

// RouteExpr is detached syntax for conservative route and client resolution.
//
// Within one file's RouteFacts, expressions may share their Object, Args,
// Parts, Keywords and Properties (a nested call is one value in its
// enclosing call and in its own client record, T069): readers copy before
// they change any of them, never write into them.
type RouteExpr struct {
	Kind, Text, Name string
	Offset           int
	Object           *RouteExpr
	Args             []RouteExpr
	// RouteExprExtra holds the fields most expressions leave empty, behind
	// one pointer (nil when all of them are), so an expression costs 96
	// bytes instead of 200 (T095). Read them through the methods of the
	// same names (Keywords, Parts, ...) and write them only through the
	// Set methods, which copy the shared value first: two copies of an
	// expression share their RouteExprExtra. Embedded, so the JSON of a
	// RouteExpr keeps every field at its place.
	*RouteExprExtra
}

// RouteExprExtra is the rarely set part of a RouteExpr (see RouteExpr).
// Every field is omitempty, so a nil RouteExprExtra and a zero one write
// the same JSON; the Set methods keep it nil when every field is empty.
type RouteExprExtra struct {
	Keywords   []RouteKeyword       `json:",omitempty"`
	Parts      []RouteExpr          `json:",omitempty"`
	Properties map[string]RouteExpr `json:",omitempty"`
	Operator   string               `json:",omitempty"`
	Keys       []string             `json:",omitempty"`
	Invalid    bool                 `json:",omitempty"`
	// Spread marks a TypeScript object literal with at least one spread
	// element ({...criteria, include: ...}), so a reader of Properties knows
	// the map may be incomplete (T018h, ADR 0060).
	Spread bool `json:",omitempty"`
	// Query marks a URL-object proof (Kind url_object) whose object a
	// query or fragment statement of row QM-4 changes before the use, so
	// the serialization may end in `?...` or `#...` (T093).
	Query bool `json:",omitempty"`
	// Ref is zero except inside the fact cache layout of RouteFacts
	// (exprtable.go), where an expression is written as a 1-based index
	// into the file's expression table.
	Ref  int32          `json:",omitempty"`
	Span *contract.Span `json:",omitempty"`
}

// empty reports whether every field of x is its zero value (a nil slice or
// map; an empty non-nil one is kept).
func (x *RouteExprExtra) empty() bool {
	return x.Keywords == nil && x.Parts == nil && x.Properties == nil && x.Operator == "" && x.Keys == nil && !x.Invalid && !x.Spread && !x.Query && x.Ref == 0 && x.Span == nil
}

// extra returns e's RouteExprExtra, or a zero one when it has none.
func (e RouteExpr) extra() RouteExprExtra {
	if e.RouteExprExtra == nil {
		return RouteExprExtra{}
	}
	return *e.RouteExprExtra
}

// setExtra changes a copy of e's RouteExprExtra (never the shared one) and
// stores it, or nil when the copy is empty.
func (e *RouteExpr) setExtra(change func(*RouteExprExtra)) {
	x := e.extra()
	change(&x)
	if x.empty() {
		e.RouteExprExtra = nil
		return
	}
	e.RouteExprExtra = &x
}

// Keywords preserves named and unpacked Python call arguments.
func (e RouteExpr) Keywords() []RouteKeyword {
	if e.RouteExprExtra == nil {
		return nil
	}
	return e.RouteExprExtra.Keywords
}

// Parts are the operands of an operator, the pieces of a template or the
// elements of an array.
func (e RouteExpr) Parts() []RouteExpr {
	if e.RouteExprExtra == nil {
		return nil
	}
	return e.RouteExprExtra.Parts
}

// Properties are an object literal's entries by key.
func (e RouteExpr) Properties() map[string]RouteExpr {
	if e.RouteExprExtra == nil {
		return nil
	}
	return e.RouteExprExtra.Properties
}

// Operator is a binary or unary operator.
func (e RouteExpr) Operator() string {
	if e.RouteExprExtra == nil {
		return ""
	}
	return e.RouteExprExtra.Operator
}

// Keys are an object literal's own keys in source order.
func (e RouteExpr) Keys() []string {
	if e.RouteExprExtra == nil {
		return nil
	}
	return e.RouteExprExtra.Keys
}

// Invalid marks syntax outside the subset its readers evaluate (an object
// literal with a computed key, a template with an invalid escape).
func (e RouteExpr) Invalid() bool {
	if e.RouteExprExtra == nil {
		return false
	}
	return e.RouteExprExtra.Invalid
}

// Spread: see RouteExprExtra.Spread.
func (e RouteExpr) Spread() bool {
	if e.RouteExprExtra == nil {
		return false
	}
	return e.RouteExprExtra.Spread
}

// Query: see RouteExprExtra.Query.
func (e RouteExpr) Query() bool {
	if e.RouteExprExtra == nil {
		return false
	}
	return e.RouteExprExtra.Query
}

// Ref: see RouteExprExtra.Ref.
func (e RouteExpr) Ref() int32 {
	if e.RouteExprExtra == nil {
		return 0
	}
	return e.RouteExprExtra.Ref
}

// Span is the expression's source location, where a reader recorded it.
func (e RouteExpr) Span() *contract.Span {
	if e.RouteExprExtra == nil {
		return nil
	}
	return e.RouteExprExtra.Span
}

// SetKeywords sets Keywords.
func (e *RouteExpr) SetKeywords(v []RouteKeyword) {
	e.setExtra(func(x *RouteExprExtra) { x.Keywords = v })
}

// SetParts sets Parts.
func (e *RouteExpr) SetParts(v []RouteExpr) { e.setExtra(func(x *RouteExprExtra) { x.Parts = v }) }

// SetProperties sets Properties.
func (e *RouteExpr) SetProperties(v map[string]RouteExpr) {
	e.setExtra(func(x *RouteExprExtra) { x.Properties = v })
}

// SetOperator sets Operator.
func (e *RouteExpr) SetOperator(v string) { e.setExtra(func(x *RouteExprExtra) { x.Operator = v }) }

// SetKeys sets Keys.
func (e *RouteExpr) SetKeys(v []string) { e.setExtra(func(x *RouteExprExtra) { x.Keys = v }) }

// SetInvalid sets Invalid.
func (e *RouteExpr) SetInvalid(v bool) { e.setExtra(func(x *RouteExprExtra) { x.Invalid = v }) }

// SetSpread sets Spread.
func (e *RouteExpr) SetSpread(v bool) { e.setExtra(func(x *RouteExprExtra) { x.Spread = v }) }

// SetQuery sets Query.
func (e *RouteExpr) SetQuery(v bool) { e.setExtra(func(x *RouteExprExtra) { x.Query = v }) }

// SetRef sets Ref.
func (e *RouteExpr) SetRef(v int32) { e.setExtra(func(x *RouteExprExtra) { x.Ref = v }) }

// SetSpan sets Span.
func (e *RouteExpr) SetSpan(v *contract.Span) { e.setExtra(func(x *RouteExprExtra) { x.Span = v }) }

// WithKeywords returns e with Keywords set (for composite expressions).
func (e RouteExpr) WithKeywords(v []RouteKeyword) RouteExpr { e.SetKeywords(v); return e }

// WithParts returns e with Parts set.
func (e RouteExpr) WithParts(v []RouteExpr) RouteExpr { e.SetParts(v); return e }

// WithProperties returns e with Properties set.
func (e RouteExpr) WithProperties(v map[string]RouteExpr) RouteExpr { e.SetProperties(v); return e }

// WithOperator returns e with Operator set.
func (e RouteExpr) WithOperator(v string) RouteExpr { e.SetOperator(v); return e }

// WithKeys returns e with Keys set.
func (e RouteExpr) WithKeys(v []string) RouteExpr { e.SetKeys(v); return e }

// WithInvalid returns e with Invalid set.
func (e RouteExpr) WithInvalid(v bool) RouteExpr { e.SetInvalid(v); return e }

// WithSpread returns e with Spread set.
func (e RouteExpr) WithSpread(v bool) RouteExpr { e.SetSpread(v); return e }

// WithQuery returns e with Query set.
func (e RouteExpr) WithQuery(v bool) RouteExpr { e.SetQuery(v); return e }

// WithSpan returns e with Span set.
func (e RouteExpr) WithSpan(v *contract.Span) RouteExpr { e.SetSpan(v); return e }

// RouteKeyword preserves named and unpacked Python call arguments.
type RouteKeyword struct {
	Name  string
	Value RouteExpr
}

// RouteBinding preserves lexical shadowing and one-level factory returns.
type RouteBinding struct {
	Value       RouteExpr
	Returns     []RouteExpr
	ReturnScope int
	Constant    bool
	ModuleConst bool `json:",omitempty"`
	// Mutable marks a let or var declaration at any scope, so a reader
	// that needs a const binding (a Supabase client, row SB-K1 of
	// docs/extract/table-access.md) can refuse it; Async marks an async
	// function declaration, whose call yields a promise.
	Mutable bool `json:",omitempty"`
	Async   bool `json:",omitempty"`
	// Generator marks a generator function declaration (async or not):
	// its call yields a generator object, never its return value (an
	// Express router factory, row EF-1 of docs/extract/routes.md).
	Generator      bool `json:",omitempty"`
	Module, Export string
	// FromCall and FromKey say that the name is the property FromKey of
	// what the call at offset FromCall returns (`const { list } =
	// createHandlers(deps)`); the route shapes read them (row SH-E48).
	FromCall int    `json:",omitempty"`
	FromKey  string `json:",omitempty"`
	// MemberWritten marks an import binding (Module set) of the URL
	// scopes whose member this module writes, assigns through
	// Object.assign and the like, updates or deletes (row CP-8 of
	// docs/extract/clients.md): the exporting module's binding is then
	// unknown to the client URL and method evaluators.
	MemberWritten bool `json:",omitempty"`
	// MemberEscaped marks an import binding this module passes to a call,
	// stores, aliases or member-calls (row CP-8, T094): link time reads it
	// as MemberWritten, except in the runtime base check of row UP-40.
	MemberEscaped bool `json:",omitempty"`
	// ImportAliased lists the member paths of an import binding whose
	// object this module may write through an alias or a member call
	// (row CP-8, T094): link time makes the exporting binding's object at
	// each path unknown. A namespace import's paths start with the
	// export's name.
	ImportAliased []MemberPath `json:",omitempty"`
	// EscapedBeyondCall marks an import binding of the URL scopes with a
	// MemberEscaped reference other than a member call `O.m(…)`: passed to
	// a call, stored or aliased (row WO-R2 of docs/extract/clients.md,
	// "Wrapper objects, URL builders and document bases (T125)"). A member
	// call alone cannot replace a property of `O`, so a wrapper object
	// stays readable through it; MemberEscaped itself is unchanged.
	EscapedBeyondCall bool `json:",omitempty"`
	// MemberCalls lists, sorted, the property names this module calls as
	// `O.m(…)` on an import binding (an empty name for a computed member):
	// row UB-2 of docs/extract/clients.md ("Wrapper objects, URL builders
	// and document bases (T125)") reads such calls of the exporting
	// object's own arrow members as no escape.
	MemberCalls []string `json:",omitempty"`
	// PlainObject marks the binding of an anonymous `export default`
	// object literal whose members are only `key: value` pairs with an
	// identifier or string key and shorthand properties, each key once: no
	// spread, method, accessor or computed key (row WO-1).
	PlainObject bool        `json:",omitempty"`
	Evaluation  *URLBinding `json:",omitempty"`
	// Pattern is the property a `const` object pattern of one declarator
	// binds this name to (row DO-1 of docs/extract/clients.md,
	// "Destructured options wrappers (T125 DO)"): `const { method = 'GET' }
	// = options || {}`. Evaluation stays nil, so every other reader keeps
	// treating the name as an opaque pattern binding (row CP-7).
	Pattern *PatternProperty `json:",omitempty"`
	// Entry is what a `const` object pattern with a renamed name or a rest
	// binds this name to, where Pattern is nil. Only the handed path rows
	// (HP-1) read it.
	Entry *PatternEntry `json:",omitempty"`
}

// PatternEntry is a name of `const { a: b = 1, ...rest } = Source`: the
// property Key or its Default, or with Rest set every entry of Source but
// those of the keys Taken.
type PatternEntry struct {
	Source  RouteExpr
	Key     string     `json:",omitempty"`
	Default *RouteExpr `json:",omitempty"`
	Rest    bool       `json:",omitempty"`
	Taken   []string   `json:",omitempty"`
}

// PatternProperty is a name bound by a shorthand element of a `const`
// object pattern whose every element is a shorthand name with or without
// a default: the property Key of Source (the declarator's initializer),
// replaced by Default when that property is undefined.
type PatternProperty struct {
	Source  RouteExpr
	Key     string
	Default *RouteExpr `json:",omitempty"`
}

// URLMemberWrite is an assignment statement `O.Key = Value` (or `O[KeyExpr]
// = Value`) of a built object (URLBinding.Built, rows DO-2 to DO-4): Scope
// is the URL scope of the statement, Guards the conditions of the `if`
// statements (without `else`) it sits in, outermost first, Offset its
// start.
type URLMemberWrite struct {
	Key     string     `json:",omitempty"`
	KeyExpr *RouteExpr `json:",omitempty"`
	Value   RouteExpr
	Guards  []RouteExpr `json:",omitempty"`
	Scope   int
	Offset  int
}

// RouteScope separates anonymous and block bindings without changing identities.
type RouteScope struct {
	Parent   int
	Bindings map[string]RouteBinding
	Function bool `json:",omitempty"`
	// Module marks the scope of a function that runs at once as a statement of
	// the module (row CJ-E7).
	Module bool `json:",omitempty"`
	// Async marks an async or generator function scope: its body may run
	// after the call returns (T026 AG-F, Express row DA-E3).
	Async bool `json:",omitempty"`
	// Params are a function scope's parameters in order, Exits the spans
	// of the return and throw statements of its own body (not of nested
	// functions); DA-E3 reads them.
	Params []RouteParam    `json:",omitempty"`
	Exits  []contract.Span `json:",omitempty"`
	// Start is a function scope's source offset (its node's start, the
	// Offset of the RouteExpr that writes it), so an inline function
	// argument finds its parameters (T026 AG-RF, Express error handlers).
	Start int `json:",omitempty"`
}

// RouteParam is one parameter as written: an identifier (Name), an object
// pattern of shorthand or key: identifier properties (Props, key to local
// name; Open when it has a rest element or another form), or neither (a
// form DA-E3 does not read).
type RouteParam struct {
	Name  string            `json:",omitempty"`
	Props map[string]string `json:",omitempty"`
	Open  bool              `json:",omitempty"`
	// Default and Rest mark a parameter with a default value and a rest
	// parameter: JavaScript's Function.length counts the parameters
	// before the first of either (Express reads it to tell error
	// handlers, T026 AG-RF).
	Default bool `json:",omitempty"`
	Rest    bool `json:",omitempty"`
}

// FunctionLength is JavaScript's Function.length of params: the count of
// parameters before the first one with a default value or the rest
// parameter.
func FunctionLength(params []RouteParam) int {
	n := 0
	for _, p := range params {
		if p.Default || p.Rest {
			break
		}
		n++
	}
	return n
}

// URLBinding retains source proof independently of route factory resolution.
// Escaped records that some reference to the binding, anywhere in its
// lexical scope, is not one of the reads that cannot change an object
// value (row CP-1 of docs/extract/clients.md), or that the binding is
// exported: the fetch method evaluator then does not read its object
// value. Mutated stays the module-level member-write flag the URL tables
// use.
//
// Leaked is Escaped without the export forms (row CP-11): an in-file
// reference may change the object, so the URL evaluator does not read its
// object value either; importers' writes stay row CP-8. Aliased lists the
// member paths whose object an alias may write (row CP-9, `const a = O.k;
// a.m = v`): every evaluator reads the object at such a path as unknown.
type URLBinding struct {
	Value                     RouteExpr
	Constant, Single, Mutated bool
	// Reassigned marks a binding (any binding, not only a helper's) that
	// a write site of rows PW-1, PW-2, PW-3, PW-5 or PW-6 names: an
	// assignment, compound assignment, update, destructuring target or
	// for-in/of head without let/const. The TypeScript composed authority
	// (row OB-A5) reads a `let` or `var` host only without it.
	Reassigned bool         `json:",omitempty"`
	Escaped    bool         `json:",omitempty"`
	Leaked     bool         `json:",omitempty"`
	Aliased    []MemberPath `json:",omitempty"`
	Offset     int
	Helper     *URLHelper `json:",omitempty"`
	// Incremental marks a `let` binding whose every write appends to it
	// (row QM-1 of docs/extract/clients.md, "Query-only changes keep the
	// path (T087 QM)"): `u += S`, `u = u + S` or `u = `${u}S...``, outside
	// loops and nested functions. Writes lists them in source order.
	Incremental bool       `json:",omitempty"`
	Writes      []URLWrite `json:",omitempty"`
	// DocumentBase marks a module-level `let` whose every write is one of
	// the closed document base forms of row BU-1 (docs/extract/clients.md,
	// "Wrapper objects, URL builders and document bases (T125)"): the
	// initializer `''`, an assignment of the `<base href>` attribute with
	// the `'/'` fallback, and a guarded trailing-slash removal.
	// DocumentBaseEnd is the end offset of the last write.
	DocumentBase    bool `json:",omitempty"`
	DocumentBaseEnd int  `json:",omitempty"`
	// Builders holds, for a `const` bound to a plain object literal (only
	// `key: value` pairs with an identifier or string key and shorthand
	// properties, each key once), the helper of every member whose value
	// is an arrow function, by key (row UB-2 of docs/extract/clients.md).
	// An arrow function has no `this` of its own, so calling it as
	// `O.k(…)` cannot write `O`.
	Builders map[string]*URLHelper `json:",omitempty"`
	// Unwritten marks a `let` binding with one identifier declarator and
	// an initializer, declared as a statement of a block, with no write
	// site of its name anywhere in that block but its declarator (row
	// FI-15 of docs/extract/clients.md, "Fetch init identifier (T085
	// FI)"): it holds its initializer's value at every read, as a const
	// does. Set from the same walk as Incremental.
	Unwritten bool `json:",omitempty"`
	// ContentEscaped is Escaped without the references that are a
	// property value of a direct fetch's inline init object (`fetch(u,
	// {headers: H})`, which the Request constructor only reads): some
	// reference may change the content of the object the binding holds.
	// Rows FI-11 and FI-13 refuse a bound object value so marked (row
	// CP-1's guard, T111 Part B Revision 1).
	ContentEscaped bool `json:",omitempty"`
	// BodyMutated marks a binding with a reference that is a statement
	// `O.append(x, y)`, `O.set(x, y)` or `O.delete(x)` (row FI-17, T111
	// Part B Revision 2). Such a reference changes the object's content,
	// so every reader refuses it as ContentEscaped, except row FI-17's
	// body read of a `new FormData()` or `new URLSearchParams()`, whose
	// built-in mutators cannot make the body throw in the Request
	// constructor. ContentEscaped does not count these references.
	BodyMutated bool `json:",omitempty"`
	// BodyBlobs names the constructors (`Blob`, `File`) of the
	// three-argument statements `O.append(x, new Blob(…), n)` and
	// `O.set(x, new File(…), n)` among those BodyMutated counts (row
	// FI-17, T111 Part B Revision 3): row FI-17 admits them only for a
	// FormData and only when each name is the global, which the reader
	// checks in the binding's file. Sorted, without repeats.
	BodyBlobs []string `json:",omitempty"`
	// InitBody marks a binding with a reference that is the `body`
	// property value of the object literal initializing a `const` init
	// object whose every other reference is the init argument of a
	// direct fetch (row FI-18, T111 Part B Revision 3): the Request
	// constructor only reads it, as for a property value of the fetch's
	// own inline init. Every reader but row FI-18's body read of a row
	// FI-17 FormData or URLSearchParams refuses it as ContentEscaped (a
	// primitive form excepted); ContentEscaped does not count these
	// references.
	InitBody bool `json:",omitempty"`
	// Built marks a `const` of one identifier declarator initialised with
	// an object literal whose every reference, other than its
	// declaration, lies in the function that declares it and is an
	// assignment statement `O.k = v` or `O[k] = v` at the function body's
	// level or inside `if` statements without `else` (BuiltWrites, in
	// source order), the init argument of a direct fetch (BuiltFetches)
	// or the right side of such an assignment statement to another object
	// (BuiltValues): rows DO-2 to DO-4 of docs/extract/clients.md read
	// the object the fetch receives from it.
	Built        bool             `json:",omitempty"`
	BuiltWrites  []URLMemberWrite `json:",omitempty"`
	BuiltFetches int              `json:",omitempty"`
	BuiltValues  int              `json:",omitempty"`
}

// URLWrite is one appending write of an Incremental binding (row QM-1):
// End is the byte offset where the write ends; Query records that the
// appended text S starts with a literal `?` or `#` (otherwise it starts
// with another literal, and the binding's value must already hold `?`).
type URLWrite struct {
	End   int
	Query bool `json:",omitempty"`
}

// URLQueryHelper is the cached proof of row QM-2: the helper returns its
// plain parameter Parameter (formal position Position) unchanged or with a
// query suffix, or passes it to the helpers Calls name as their path
// argument. The parameter's write flag is the helper's T082 `Written`.
type URLQueryHelper struct {
	Parameter string
	Position  int
	Calls     []URLQueryCall `json:",omitempty"`
}

// URLQueryCall is a return of a QM-2 helper that calls another helper:
// Callee is the callee expression, read in URL scope Scope, and Argument
// the position at which the parameter is passed.
type URLQueryCall struct {
	Callee   RouteExpr
	Scope    int
	Argument int
}

// URLHelper is bounded executable syntax, not a resolved cross-file result.
type URLHelper struct {
	Identity string
	// Owner is the identity of the variable node whose object literal
	// holds the helper (row UB-2); Identity is then the helper's own key,
	// which no node carries.
	Owner      string `json:",omitempty"`
	Scope      int
	Eligible   bool
	BoundConst bool
	Parameters []ClientParameter
	// Rest names a last parameter `...rest` that no statement writes (row
	// SJ-1); Parameters does not list it.
	Rest string `json:",omitempty"`
	Body []URLStatement
	// Query is the row QM-2 proof (nil when the helper is no query-suffix
	// helper).
	Query *URLQueryHelper `json:",omitempty"`
	// Destructuring is the row UB-3 reading of a helper whose parameters
	// are plain names and simple object patterns (docs/extract/clients.md,
	// "Wrapper objects, URL builders and document bases (T125)"); nil
	// otherwise. Such a helper is not Eligible: only row UB-3 reads it.
	Destructuring *URLDestructuring `json:",omitempty"`
}

// URLDestructuring holds a helper's positional parameters, each a plain
// name or an object pattern, and its body (row UB-3). No name is written
// in the body.
type URLDestructuring struct {
	Parameters []URLPatternParameter
	Body       []URLStatement
}

// URLPatternParameter is one positional parameter: a plain Name, or the
// Properties of an object pattern `{key, key = literal, key: name}`.
type URLPatternParameter struct {
	Name       string               `json:",omitempty"`
	Properties []URLPatternProperty `json:",omitempty"`
}

// URLPatternProperty binds Name to the argument's property Key, or to
// Default (a literal) when the property is undefined.
type URLPatternProperty struct {
	Key, Name string
	Default   RouteExpr
}

// URLStatement preserves only the statement forms admitted by URL evaluation.
type URLStatement struct {
	Kind, Name, Operator string
	Constant             bool
	Expression           RouteExpr
	Body, Else           []URLStatement
	Span                 contract.Span
}

// RouteCall caches registration and mount syntax, never composed paths.
type RouteCall struct {
	Receiver         RouteExpr
	Method           string
	Args             []RouteExpr
	Pattern          *RouteExpr
	Scope            int
	Owner, OwnerName string
	Conditional      bool
	// Guarded marks a call under a branch, loop, try or short-circuit
	// operator of its own function body (or of the top level); DA-E3
	// reads it.
	Guarded bool `json:",omitempty"`
	Span    contract.Span
	Hash    string
}

// GivenName is a name, or a member of one, given to something that may
// use it: an argument of a constructor (Kind "new"), an element of a list
// ("list"), the value of a member assignment ("member"), or a property of
// an object literal in one of these or bound to a variable ("object").
type GivenName struct {
	Kind string
	// To names what receives it: the constructor, the member, the variable.
	To    string
	Value RouteExpr
	Scope int
	Span  contract.Span
}

// LazyLet is a module-level `let` with every value the file assigns to it.
type LazyLet struct {
	Name   string
	Writes []LazyWrite
}

// LazyWrite is one assigned call and the route scope it is written in.
type LazyWrite struct {
	Value RouteExpr
	Scope int
}

// RouteFacts is internal extraction metadata invalidated by the extractor version.
type RouteFacts struct {
	// GivenAway are the names bound to an import or a call that the file
	// gives away in another form than a direct argument of a call: the
	// Express rows look for an app or router among them (DA-E1).
	GivenAway       []GivenName   `json:",omitempty"`
	Angular         *AngularFacts `json:",omitempty"`
	Scopes          []RouteScope
	Exports         map[string]string
	Calls           []RouteCall
	Clients         []ClientCall                 `json:",omitempty"`
	Defaults        []ClientDefault              `json:",omitempty"`
	Parameters      map[string][]ClientParameter `json:",omitempty"`
	ParameterScopes map[string]int               `json:",omitempty"`
	// Returned are the functions that the functions of Parameters return,
	// for the rows RF-1 to RF-U of docs/extract/clients.md:
	// `(base) => (path) => fetch(path)` has base in Parameters and path here.
	Returned  map[string]ReturnedFunction `json:",omitempty"`
	URLScopes []RouteScope                `json:",omitempty"`
	// AmbientStrings names the global `declare const NAME: string`
	// declarations of a .d.ts file (top level of a script declaration
	// file, or inside `declare global { }`). A build tool such as webpack's
	// DefinePlugin usually supplies the value, so the clients extractor
	// records such a name used as a URL prefix as an unresolved base
	// (docs/extract/clients.md "Build-time constant bases").
	AmbientStrings []string `json:",omitempty"`
	// GlobalDefinitions names what a file other than a .d.ts defines that
	// could give such a name a value in the repository: its top-level
	// value declarations and its assignments to a property of globalThis,
	// window, self or global. Any of them leaves the name an ordinary
	// unknown identifier.
	GlobalDefinitions []string `json:",omitempty"`
	// EmptyNames are the names some declaration of the file may bind to an
	// empty value by its own text: a parameter or pattern element with a
	// default other than a non-empty literal, and a variable declared
	// without a value or with an empty one (row UB-3 of
	// docs/extract/clients.md). Names are read without scopes.
	EmptyNames []string `json:",omitempty"`
	// GlobalShadows names the globals the fetch init rows read by name
	// (FormData, URLSearchParams, Blob, File, Headers, Request, JSON,
	// String) that the file may give another value without a binding of
	// its URL scopes (T111 Revision 4): a function or class expression or
	// declaration of that name anywhere in the file (a named expression
	// binds its own name inside itself), an assignment to that property of
	// globalThis, window, self or global, or an Object.assign,
	// defineProperty or defineProperties call on one of those objects
	// (every name). The clients extractor reads such a name as bound in
	// the file.
	GlobalShadows []string `json:",omitempty"`
	// AutoImports are the global bindings a declaration file generated by
	// unplugin-auto-import declares (T033 UP-C, row UP-41 of
	// docs/contract/claims/unknown-prefix-paths.md): inside `declare global
	// { }`, `const NAME: typeof import('./module').NAME`. The bundler plugin
	// inserts the import into every module it transforms, so such a name is
	// the module's export, not an unbound global.
	AutoImports []AutoImport `json:",omitempty"`
	// Classes are the file's class declarations with their fields, for the
	// field rows of docs/extract/clients.md (CF-1 to CF-U).
	Classes []URLClass `json:",omitempty"`
	// Rebound are the ranges in which `this` is not the instance of the
	// class around them: a function with a `this` of its own, a static
	// member, a method of an object literal, a nested class (whose body then
	// has its own instance).
	Rebound [][2]int `json:",omitempty"`
	// News are the places the file constructs a class of the repository,
	// for the constructor arguments of client classes (row KC-2 of
	// docs/extract/clients.md).
	News []NewSite `json:",omitempty"`
	// Elements are the JSX elements of components with the attributes that
	// may hold a request's address, for the handed path rows of
	// docs/extract/clients.md (HP-3): Expression has the component as
	// Object and the attributes as the entries of one object in Args.
	Elements []ClientCall `json:",omitempty"`
	// PageKeys are the key functions of useSWRInfinite calls that give one
	// address for every page (row HP-5).
	PageKeys []PageKey `json:",omitempty"`
	// CommonJS is what the file exports through `module.exports` and
	// `exports` (T036): a `require` of the file reads it as an ESM import
	// reads Exports. Nil when the file writes neither.
	CommonJS *CommonJSExports `json:",omitempty"`
	// LazyLets are the module-level `let` names that start empty (no
	// initializer, null or undefined) and that the file gives nothing but
	// the results of calls: a client built on first use and kept (row
	// SB-K3 of docs/extract/supabase.md). Sorted by name.
	LazyLets []LazyLet `json:",omitempty"`
	// Effect is the Effect RPC payload (ADR 0137); nil when the file has
	// nothing for it.
	Effect *EffectSyntax `json:",omitempty"`
	// Uses are the places where a file that imports an Effect package uses a
	// name of its module as a value, in order (ADR 0153).
	Uses []EffectUse `json:",omitempty"`
	// KeyedObjects are the entries of the object literals that module
	// constants hold, by the constant, where at least three keys are written
	// as a text or computed: they may be a table of procedures or routes
	// (ADR 0154).
	KeyedObjects map[string][]EffectEntry `json:",omitempty"`

	// source is the file's text from byte sourceAt on (SetSource): the
	// fact cache stores an expression's Text as its length when it is
	// source[Offset:], and recovers it from the stored covering text.
	source   string
	sourceAt int
}

// SetSource records the file text the expressions' Text values are slices
// of, from byte offset at on (normally the parse tree root's Text and
// Start), so the fact cache can store Text values as offsets (T069). Facts
// without it are cached with their Text written out.
func (r *RouteFacts) SetSource(text string, at int) {
	r.source, r.sourceAt = text, at
}

// CommonJSExports is the value a `require` of a file returns, when the file
// writes it at its top level only (T036, rows CJ-E1..CJ-E5 of
// docs/extract/routes.md): Module is `module.exports = E`, Members the
// `exports.n = E` and `module.exports.n = E` writes. Unread marks any other
// write of the exports object; a reader then claims nothing about the file.
// Mixed marks row CJ-E5: `module.exports = E` (not an object literal)
// followed by `module.exports.n = E` writes only, so Module is the value
// and Members are properties written onto it; a reader that cannot rule
// out a member replacing a property it reads claims nothing.
type CommonJSExports struct {
	Module  *RouteExpr           `json:",omitempty"`
	Members map[string]RouteExpr `json:",omitempty"`
	Unread  bool                 `json:",omitempty"`
	Mixed   bool                 `json:",omitempty"`
	// Scope is the route scope that Module and Members are read in: 0 for the
	// module, else that of the function that runs at once and writes them (row
	// CJ-E7).
	Scope int `json:",omitempty"`
	// Settled are the members of an object literal module value with a
	// spread that are written after its last spread: no spread replaces
	// them.
	Settled []string `json:",omitempty"`
	// Functions are the functions written as the module value or as a member,
	// by the offset they start at (row CJ-E6): `module.exports = function () {}`,
	// `module.exports.make = () => {}`, `module.exports = { make: () => {} }`.
	Functions map[int]ExportedFunction `json:",omitempty"`
}

// ExportedFunction is a function that has no binding of its own: its route
// scope and what its body returns, as RouteBinding keeps them.
type ExportedFunction struct {
	Scope   int
	Returns []RouteExpr `json:",omitempty"`
	Async   bool        `json:",omitempty"`
}

// AutoImport is one global binding of a generated auto-import declaration
// file: Name is the module Module's export of the same name (Module as
// written, relative to the declaration file).
type AutoImport struct {
	Name, Module string
}

// URLClass is one class declaration as the client URL evaluator reads
// `this.K` in it: Start and End are byte offsets of the class body, Extends
// the superclass expression (Kind empty without one), Fields its instance
// fields and Others the names of its methods, accessors, static members and
// constructor parameter properties. Assigned marks a class that hands `this` to
// Object.assign, Object.defineProperty, Object.defineProperties or
// Reflect.set, which may write any field.
type URLClass struct {
	Name       string
	Extends    RouteExpr
	Start, End int
	Fields     []URLField `json:",omitempty"`
	Others     []string   `json:",omitempty"`
	Assigned   bool       `json:",omitempty"`
	// Expression marks a class expression, which is read only as a class
	// below another; Constructor is the range of the constructor.
	Expression  bool   `json:",omitempty"`
	Constructor [2]int `json:",omitzero"`
	// Methods are the names of the instance methods with one plain
	// declaration and a body, for the client class rows (KC-1 to KC-U of
	// docs/extract/clients.md).
	Methods []string `json:",omitempty"`
	// Passed marks a class the file uses other than by `new`, `extends`,
	// `instanceof`, a member read or an export, such as an argument: code
	// that is not read may construct it.
	Passed bool `json:",omitempty"`
}

// NewSite is one `new X(…)` whose X is a name or a member: Scope is its route
// scope, URLScope the scope its arguments are read in.
type NewSite struct {
	Expression RouteExpr
	Scope      int `json:",omitempty"`
	URLScope   int `json:",omitempty"`
}

// URLField is one instance field. Value is its initializer, or the value of
// the one statement `this.K = V` that is directly in the constructor's body
// when the field has no initializer (Kind empty when neither is there),
// read in URL scope Scope; Start and End are the byte offsets of that text.
// Access is "readonly", "private", "protected" or "" (public). Writes counts
// the other writes of a member K in the class, of any object.
type URLField struct {
	Name       string
	Value      RouteExpr
	Scope      int    `json:",omitempty"`
	Start, End int    `json:",omitempty"`
	Access     string `json:",omitempty"`
	Writes     int    `json:",omitempty"`
	// Constructor marks a value taken from the constructor: a statement
	// `this.K = V`, or a parameter property, whose Value is the parameter.
	Constructor bool `json:",omitempty"`
}

// ClientCall retains call-site syntax for recognition after all files resolve.
type ClientCall struct {
	Injection        *AngularInjection `json:",omitempty"`
	Expression       RouteExpr
	Scope            int
	URLScope         int `json:",omitempty"`
	Owner, OwnerName string
	// Guarded: as RouteCall.Guarded.
	Guarded bool `json:",omitempty"`
	Span    contract.Span
	Hash    string
}

// ClientDefault retains unconditional module-level axios defaults assignments.
type ClientDefault struct {
	Receiver, Value RouteExpr
	Scope           int
}

// ClientParameter permits bounded wrapper substitution without local dataflow.
type ClientParameter struct {
	Name    string
	Default RouteExpr
	// Written marks a named parameter the function may write anywhere in
	// its source, nested functions included (T082, rows PW-1..PW-10 and
	// PW-U of docs/extract/clients.md "Parameter-write claim contract"). A
	// wrapper must forward its parameter unchanged, so the HTTP client and
	// Tauri wrapper checks refuse a written one (rows PW-C1, PW-C2). Set
	// on RouteFacts.Parameters and on URLHelper.Parameters, whose query
	// helper proof (row QM-2) refuses a written path parameter.
	Written bool `json:",omitempty"`
	// Pattern is the object pattern a parameter is written as, whose Name
	// is then empty: nil for any other pattern (rows HP-1 and HP-3).
	Pattern *ParameterPattern `json:",omitempty"`
}

// ReturnedFunction is the function that every return of a function gives:
// its parameters and its scope.
type ReturnedFunction struct {
	Parameters []ClientParameter `json:",omitempty"`
	Scope      int
}

// ParameterPattern is a parameter `{ path, method = 'GET', ...rest }`: the
// name each property is bound to, the name of the rest, and the value of an
// argument that is not given. Written marks a pattern with a name the
// function writes.
type ParameterPattern struct {
	Properties []URLPatternProperty `json:",omitempty"`
	Rest       string               `json:",omitempty"`
	Default    RouteExpr
	Written    bool `json:",omitempty"`
}

// Takes reports a pattern that reads the property key of its argument, by a
// name or in the rest.
func (p *ParameterPattern) Takes(key string) bool {
	return p.Rest != "" || slices.ContainsFunc(p.Properties, func(q URLPatternProperty) bool { return q.Key == key })
}

// PageKey is the key function of a useSWRInfinite call: Offset is where the
// function starts, Key the address it returns and URLScope the scope it is
// read in.
type PageKey struct {
	Offset, URLScope int
	Key              RouteExpr
}

// MemberPath is a path of member keys below a binding's object value
// (URLBinding.Aliased): `O.k.j` is [{k} {j}].
type MemberPath []MemberKey

// MemberKey is one key of a MemberPath: a property name, or Any for a
// computed key (`O[k]`) or every own property of a spread copy.
type MemberKey struct {
	Name string `json:",omitempty"`
	Any  bool   `json:",omitempty"`
}

// Helpers returns the binding's helper and the helpers of its object
// members (row UB-2), in key order, for passes that treat every helper
// alike (cache compaction, parameter writes).
func (v *URLBinding) Helpers() []*URLHelper {
	var out []*URLHelper
	if v.Helper != nil {
		out = append(out, v.Helper)
	}
	keys := make([]string, 0, len(v.Builders))
	for k := range v.Builders {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		out = append(out, v.Builders[k])
	}
	return out
}
