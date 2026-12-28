package facts

import "github.com/graphvein/graphvein/internal/contract"

// Kinds of a reduced outbound expression (GoOutExpr.Kind). Every Go
// expression the capture does not reduce is GoOutOther, with its text.
const (
	// GoOutString is a string literal; Value is its unquoted value.
	GoOutString = "string"
	// GoOutInt is an integer literal; Value is its text.
	GoOutInt = "int"
	// GoOutLocal is a name declared in the function (a parameter, a
	// result, a receiver or a local of any block); Local is 1 + its index
	// in GoOutFunc.Locals.
	GoOutLocal = "local"
	// GoOutPackage is the name of an import of the file, not shadowed by a
	// local where it is written; Name is the name.
	GoOutPackage = "package"
	// GoOutFree is any other name: a package-level declaration of the
	// package, or a predeclared identifier.
	GoOutFree = "free"
	// GoOutSelect is X.Name.
	GoOutSelect = "select"
	// GoOutCall is X(Args...); Ellipsis marks a final `args...`.
	GoOutCall = "call"
	// GoOutAdd is Left + Right.
	GoOutAdd = "add"
	// GoOutAddr is &X.
	GoOutAddr = "addr"
	// GoOutStar is *X (a pointer type, or a dereference).
	GoOutStar = "star"
	// GoOutComposite is a composite literal of type X. Its elements are kept
	// for a type written pkg.URL only: Args holds one GoOutField each.
	GoOutComposite = "composite"
	// GoOutField is one element of such a literal, Name: X. X is kept for the
	// fields a URL's address is made of (Scheme, Host, Path); Name is "" for an
	// element without a key.
	GoOutField = "field"
	// GoOutFuncLit is a function literal (its body is captured as part of
	// the enclosing function).
	GoOutFuncLit = "func_literal"
	// GoOutOther is any other expression, or one deeper than GoMaxDepth.
	GoOutOther = "other"
)

// GoOutbound is the outbound HTTP syntax of one file (rows OB-GO1..OB-GO6
// of docs/contract/claims/outbound-http.md): every function and method
// declaration, and the package-level var declarations, with the call sites
// a request may start from, the locals those sites read and the
// package-level names the file stores to.
type GoOutbound struct {
	// Funcs are the function and method declarations with a body that
	// hold a site, in source order, and one record (Kind "") for the
	// package-level var initializers when they hold one.
	Funcs []GoOutFunc `json:",omitempty"`
	// Vars are the package-level var specs with values.
	Vars []GoOutVar `json:",omitempty"`
	// Stores lists, sorted and each once, the names that are no local
	// where the file assigns them, takes their address or increments them:
	// a package-level var of the package that some function may change.
	Stores []string `json:",omitempty"`
}

// GoOutVar is one name of a package-level var spec of a file.
type GoOutVar struct {
	Name string
	Type *GoOutExpr `json:",omitempty"`
	// Value is the name's initializer; Result is its index when the spec
	// assigns the results of one call to several names.
	Value *GoOutExpr `json:",omitempty"`
	Line  int
}

// GoOutFunc is one function or method declaration of a file.
type GoOutFunc struct {
	// Kind is "function", "method" or "" (the package-level initializers).
	Kind string `json:",omitempty"`
	// Name is the structural record's qualified name (F, T.M, init@2).
	Name string `json:",omitempty"`
	// ReceiverType is a method's receiver base type name, Receiver the
	// local index (1-based) of its receiver name.
	ReceiverType string          `json:",omitempty"`
	Receiver     int             `json:",omitempty"`
	Line         int             `json:",omitempty"`
	Locals       []GoOutLocalVar `json:",omitempty"`
	Sites        []GoOutSite     `json:",omitempty"`
}

// GoOutLocalVar is one name declared in a function: a parameter, a
// result, the receiver or a local of any of its blocks and function
// literals.
type GoOutLocalVar struct {
	Name string
	// Param marks a parameter, result or receiver.
	Param bool `json:",omitempty"`
	// Type is the declared type, when written.
	Type *GoOutExpr `json:",omitempty"`
	// Values are the values stored to the name, in source order: the
	// declaration's initializer and every assignment. A value from a
	// multi-result call has its result index in GoOutExpr.Result; v += e is
	// stored as v + e; a store whose value the syntax does not give (a range
	// clause, another operator assignment, a mismatched count) is a GoOutOther
	// value.
	Values []GoOutExpr `json:",omitempty"`
	// Default is the literal of the default flow of row OB-E3: the only
	// statement of an `if v == "" { v = "lit" }` (or `if !ok { v = "lit" }`
	// with ok the second name of the defining `v, ok := ...`), written in
	// the defining block after the definition. That store is the last of
	// Values and HasDefault is set.
	Default    string `json:",omitempty"`
	HasDefault bool   `json:",omitempty"`
	// DefaultLine is the line of the default flow's if statement: the
	// default holds only for a read written after it.
	DefaultLine int `json:",omitempty"`
	// Addr marks a name whose address is taken (&v) or that is assigned
	// inside a function literal.
	Addr bool `json:",omitempty"`
	// Alias marks a name whose pointee another expression may change
	// (payload version 28, row OB-GO5, T126 review 2): a store through it
	// (*v = e), a field's address (&v.F), or a read of the whole value as
	// an assignment's value, a returned or sent value or a composite
	// literal's element.
	Alias bool `json:",omitempty"`
	// Fields are the field names stored through the name (v.F = ...).
	Fields []string `json:",omitempty"`
	// PassedTo are the callee texts of the calls (other than a Do site)
	// that receive the name as a whole argument, each once, at most four:
	// a request handed to a helper function.
	PassedTo []string `json:",omitempty"`
	// Line is the declaration's line.
	Line int `json:",omitempty"`
	// Pos is a declared function's parameter position, 1-based, counting
	// blank and unnamed parameters (payload version 27; 0 for a receiver,
	// a result, a function literal's parameter or a local): the argument
	// of a call that binds it (row OB-GO5).
	Pos int `json:",omitempty"`
}

// GoOutSite is one call a request may start from: a call of a function of
// an imported package named like a net/http request function, a
// ReverseProxy constructor or a ServeMux registration, or a method call
// named like an *http.Client request method.
type GoOutSite struct {
	// Callee is pkg.F (X a GoOutPackage) or x.M.
	Callee GoOutExpr
	Args   []GoOutExpr `json:",omitempty"`
	// Texts are the compact source texts of the arguments.
	Texts []string `json:",omitempty"`
	// Assign is 1 + the local index of the name the call's first result
	// is stored to (`v, err := f(...)`, `v = f(...)`), when it is one.
	Assign int `json:",omitempty"`
	// Closure marks a site inside a function literal.
	Closure bool `json:",omitempty"`
	// Invoke marks a call of a function or method the file declares that
	// holds a site itself (directly or through such calls, three levels at
	// most), called on a local or as a package function: a wrapper's
	// invocation (row OB-GO5; payload version 27).
	Invoke bool `json:",omitempty"`
	// Arm is set when the call's first result is stored by an assignment
	// written directly in one arm of an exhaustive branch statement.
	Arm  *GoOutArm     `json:",omitempty"`
	Span contract.Span `json:",omitempty"`
	Hash string        `json:",omitempty"`
}

// GoOutExpr is a reduced Go expression of the outbound payload.
type GoOutExpr struct {
	Kind  string
	Value string `json:",omitempty"`
	Name  string `json:",omitempty"`
	Local int    `json:",omitempty"`
	// Result is the result index of a value taken from a multi-result
	// call (GoOutLocalVar.Values, GoOutVar.Value).
	Result   int         `json:",omitempty"`
	X        *GoOutExpr  `json:",omitempty"`
	Args     []GoOutExpr `json:",omitempty"`
	Left     *GoOutExpr  `json:",omitempty"`
	Right    *GoOutExpr  `json:",omitempty"`
	Ellipsis bool        `json:",omitempty"`
	// Text is the compact source text of a GoOutOther expression.
	Text string `json:",omitempty"`
	// Arm marks a value stored by an assignment written directly in one
	// arm of an exhaustive if/else chain or switch (GoOutArm).
	Arm *GoOutArm `json:",omitempty"`
}

// GoOutArm is one arm of an exhaustive branch statement: an if/else chain
// that ends in a plain else, or a switch with a tag whose case values are
// literals, with a default clause and no fallthrough. Exactly one arm
// runs, so a name every arm stores to holds one arm's value after the
// statement (the branch rule of 2026-12-13).
type GoOutArm struct {
	// Line and End are the statement's first and last lines.
	Line int
	End  int
	// Arm is the arm's 1-based index, Arms the statement's arm count.
	Arm  int
	Arms int
}
