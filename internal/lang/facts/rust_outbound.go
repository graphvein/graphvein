package facts

import "github.com/graphvein/graphvein/internal/contract"

// RustOutboundVersion identifies the Rust outbound payload shape: a cached
// payload of another version is a cache miss, so a changed capture never
// replays stale syntax.
const RustOutboundVersion = 1

// Kinds of a reduced Rust outbound expression (RustOutExpr.Kind). Every
// expression the capture does not reduce is RustOutOther, with its text.
const (
	// RustOutString is a string literal (normal or raw); Value is its
	// decoded value.
	RustOutString = "string"
	// RustOutInt is an integer literal written with digits only; Value is
	// its text.
	RustOutInt = "int"
	// RustOutLocal is a name bound in the function (a parameter, a let, a
	// pattern) where it is read; Local is 1 + its index in
	// RustOutFunc.Locals.
	RustOutLocal = "local"
	// RustOutPath is any other path (a crate, module, type, function or
	// constant path, resolved at link time); Name is its text without
	// white space or generic arguments.
	RustOutPath = "path"
	// RustOutSelf is the method's self value.
	RustOutSelf = "self"
	// RustOutCall is X(Args...) with X the callee.
	RustOutCall = "call"
	// RustOutMethod is X.Name(Args...).
	RustOutMethod = "method"
	// RustOutField is X.Name.
	RustOutField = "field"
	// RustOutMacro is Name!(Args...): format!, concat!, env! and the
	// other string macros (their token trees split into arguments);
	// a named argument is a RustOutNamed.
	RustOutMacro = "macro"
	// RustOutNamed is a named macro argument `Name = X`, or a name a
	// format string captures from the scope (`{base}`).
	RustOutNamed = "named"
	// RustOutAdd is X + Args[0].
	RustOutAdd = "add"
	// RustOutRef is &X or &mut X.
	RustOutRef = "ref"
	// RustOutTry is X?.
	RustOutTry = "try"
	// RustOutAwait is X.await.
	RustOutAwait = "await"
	// RustOutClosure is a closure whose body value is X (an expression,
	// or a block's tail expression).
	RustOutClosure = "closure"
	// RustOutIf is an if expression with a final else: Args are the
	// values of its arms in order (else-if chains flattened), Line its
	// line.
	RustOutIf = "if"
	// RustOutMatch is a match expression: Args are the values of its
	// arms in order, Line its line.
	RustOutMatch = "match"
	// RustOutSiteRef stands for a value that is itself a recorded site
	// (a local's value): Local is 1 + its index in RustOutFunc.Sites.
	RustOutSiteRef = "site"
	// RustOutOther is any other expression, or one deeper than
	// RustOutMaxDepth; Text is its compact source text.
	RustOutOther = "other"
)

// RustOutMaxDepth bounds the depth of a reduced expression.
const RustOutMaxDepth = 24

// RustOutbound is the outbound HTTP syntax of one file (rows OB-RS1 to
// OB-RS6 of docs/contract/claims/outbound-http.md): the functions and
// methods that hold a call site a request may start from, with the
// locals those sites read. It is syntax only: whether a path names
// reqwest, ureq, hyper, url or std is decided at link time by the module
// resolver.
type RustOutbound struct {
	Version int
	Funcs   []RustOutFunc `json:",omitempty"`
}

// RustOutFunc is one function or method body holding a site.
type RustOutFunc struct {
	// Owner is the identity of the function or method node, or of the
	// file for a function that has none; Name its qualified name ("" for
	// the file).
	Owner string
	Name  string `json:",omitempty"`
	// Self is the self type path of a method's impl block (without
	// generic arguments), when written as a path.
	Self string `json:",omitempty"`
	// Span is the function's span (the resolution scope of its paths).
	Span   contract.Span
	Locals []RustOutVar  `json:",omitempty"`
	Sites  []RustOutSite `json:",omitempty"`
}

// RustOutVar is one name bound in a function: a parameter (closure
// parameters included), a let binding or a name a pattern binds.
type RustOutVar struct {
	Name string
	// Param marks a parameter; Pattern a name bound inside a pattern the
	// capture does not read (a tuple, an if let, a match arm, a for).
	Param   bool `json:",omitempty"`
	Pattern bool `json:",omitempty"`
	Mut     bool `json:",omitempty"`
	// Type is the declared type path (`T`, `&T`, `&mut T` read as T;
	// a type with generic arguments is not kept).
	Type string `json:",omitempty"`
	// Values are the values stored to the name in source order: the
	// let initializer and every assignment (an operator assignment is a
	// RustOutOther value).
	Values []RustOutExpr `json:",omitempty"`
	// PassedTo are the method or function names (last path segment) of
	// the calls that receive the name as a whole argument, each once, at
	// most four.
	PassedTo []string `json:",omitempty"`
	// RefMut marks a name borrowed mutably (`&mut v`).
	RefMut bool `json:",omitempty"`
	Line   int  `json:",omitempty"`
}

// RustOutSite is one maximal expression (not the receiver of a method,
// field, await or try) that holds a call named like a request function,
// a client method or a request builder.
type RustOutSite struct {
	Expr RustOutExpr
	// Assign is 1 + the local index of the name the expression is stored
	// to (`let v = e;`, `v = e;`), when it is one.
	Assign int `json:",omitempty"`
	// ArgOf is the method or function name (last path segment) of the
	// call the expression is a direct argument of.
	ArgOf string `json:",omitempty"`
	// Closure marks a site inside a closure.
	Closure bool          `json:",omitempty"`
	Span    contract.Span `json:",omitempty"`
	Hash    string        `json:",omitempty"`
}

// RustOutExpr is a reduced Rust expression of the outbound payload.
type RustOutExpr struct {
	Kind  string
	Value string `json:",omitempty"`
	Name  string `json:",omitempty"`
	Local int    `json:",omitempty"`
	Line  int    `json:",omitempty"`
	// X is the callee, receiver, operand or closure body.
	X    *RustOutExpr  `json:",omitempty"`
	Args []RustOutExpr `json:",omitempty"`
	// Text is the compact source text of an argument of a call, method
	// or macro, and of a RustOutOther expression.
	Text string `json:",omitempty"`
}

// OutboundValid accepts an absent payload or one of the current version
// whose local indexes name the function's locals. A damaged payload is a
// cache miss.
func (r *RustFacts) OutboundValid() bool {
	if r == nil || r.Outbound == nil {
		return true
	}
	if r.Outbound.Version != RustOutboundVersion {
		return false
	}
	for _, f := range r.Outbound.Funcs {
		if f.Owner == "" {
			return false
		}
		for _, l := range f.Locals {
			for _, v := range l.Values {
				if v.Kind == RustOutSiteRef {
					if v.Local < 1 || v.Local > len(f.Sites) {
						return false
					}
					continue
				}
				if !v.valid(len(f.Locals), 0) {
					return false
				}
			}
		}
		for _, s := range f.Sites {
			if s.Assign < 0 || s.Assign > len(f.Locals) || !s.Expr.valid(len(f.Locals), 0) {
				return false
			}
		}
	}
	return true
}

func (e RustOutExpr) valid(locals, depth int) bool {
	if depth > RustOutMaxDepth+2 || e.Kind == "" {
		return false
	}
	if e.Kind == RustOutLocal && (e.Local < 1 || e.Local > locals) {
		return false
	}
	if e.X != nil && !e.X.valid(locals, depth+1) {
		return false
	}
	for _, a := range e.Args {
		if !a.valid(locals, depth+1) {
			return false
		}
	}
	return true
}
