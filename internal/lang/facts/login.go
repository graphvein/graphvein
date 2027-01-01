package facts

// Login check syntax (rows LC-2..LC-4 of
// docs/contract/claims/login-checks.md). Each language's extractor lowers
// the functions that may run before or as a route's handler into one small
// tree of statements and expressions. Nothing in it is resolved: package
// logincheck follows it at link time with a request that carries no
// credentials.

// LoginVersion identifies the payload format. Readers treat any other
// version as a cache miss.
const LoginVersion = 8

// LoginSyntax is one file's login check syntax.
type LoginSyntax struct {
	Version   int             `json:"v"`
	Functions []LoginFunction `json:"f,omitempty"`
	// Consts are the file's top-level constants with a literal value, and
	// the numbered names of an iota group.
	Consts map[string]LoginExpr `json:"c,omitempty"`
	// Outlines are the TypeScript functions that are not kept, with what
	// they call: enough to say that one cannot reach a login.
	Outlines []LoginOutline `json:"o,omitempty"`
	// Global are calls that register a middleware for a whole application,
	// wherever they stand (app.add_middleware(X)).
	Global []LoginGlobal `json:"g,omitempty"`
	// Classes are the decorated Python classes and those they may extend
	// (row LC-9), in files that import fastapi.
	Classes []LoginClass `json:"k,omitempty"`
	// Overrides are the FastAPI dependencies that the file replaces
	// (app.dependency_overrides[get_user] = guest).
	Overrides []LoginOverride `json:"w,omitempty"`
	// Empty are the settings that Go code gives an empty default, as
	// written (viper.SetDefault("devautologinusername", "")).
	Empty []string `json:"e,omitempty"`
	// Axios says that a TypeScript file reads or sets defaults or interceptors
	// of an object: they may change every request of axios.
	Axios bool `json:"x,omitempty"`
	// Globals say what a TypeScript file does with members of globalThis
	// (row LC-45).
	Globals *LoginGlobals `json:"b,omitempty"`
	// Conditions are the if statements of Go code that register middleware.
	Conditions []LoginCondition `json:"i,omitempty"`
}

// LoginGlobals is a file's use of globalThis (or global).
type LoginGlobals struct {
	// Alias are the file's constants that are globalThis itself.
	Alias []string `json:"a,omitempty"`
	// Read are the constants that hold a member of it, or a member of that
	// (const { api } = g.auth), as the path of members.
	Read map[string][]string `json:"r,omitempty"`
	// Written are the places that set a member of it.
	Written []LoginGlobalWrite `json:"w,omitempty"`
}

// LoginGlobalWrite sets the member Name of globalThis to X. X is nil when
// what is set is not read. Name is "" for code that may set any member.
type LoginGlobalWrite struct {
	Name string     `json:"n,omitempty"`
	Line int        `json:"l"`
	X    *RouteExpr `json:"x,omitempty"`
}

// LoginCondition is the condition of an if statement whose body spans the
// lines From to To.
type LoginCondition struct {
	From int    `json:"l"`
	To   int    `json:"t"`
	Text string `json:"n"`
}

// LoginOverride replaces a dependency of a FastAPI application. X is the
// dependency as written, nil when it is not read.
type LoginOverride struct {
	Line  int        `json:"l"`
	X     *LoginExpr `json:"x,omitempty"`
	Scope int        `json:"s,omitempty"`
}

// Valid accepts an absent payload or one of the current version.
func (s *LoginSyntax) Valid() bool { return s == nil || s.Version == LoginVersion }

// LoginClass is the body of a Python class as a class-based route reads it.
type LoginClass struct {
	Line int `json:"l"`
	// Scope is the class's scope index.
	Scope      int         `json:"s"`
	Decorators []RouteExpr `json:"d,omitempty"`
	Attributes []LoginAttr `json:"a,omitempty"`
	// Other says that the body holds a statement whose bindings are not
	// kept (an if, a for).
	Other bool `json:"o,omitempty"`
}

// LoginAttr is an assignment or annotation in a class body.
type LoginAttr struct {
	PythonDependencyParameter
	// Value says that the name gets a value, Annotated that it has a type.
	Value     bool `json:"v,omitempty"`
	Annotated bool `json:"t,omitempty"`
}

// LoginOutline is a function that is not kept.
type LoginOutline struct {
	Offset int      `json:"s"`
	Calls  []string `json:"c,omitempty"`
}

// LoginGlobal is a call that registers a middleware on an application.
type LoginGlobal struct {
	Line int `json:"l"`
	// X is the middleware as written; F the index of the function a
	// decorator registers (LoginSyntax.Functions[F-1]). Scope is the scope
	// the names are read in.
	X     *LoginExpr `json:"x,omitempty"`
	F     int        `json:"f,omitempty"`
	Scope int        `json:"s,omitempty"`
	// On is the application as written; App the start of the constructor
	// call that lists the middleware itself, plus one. Both are empty when
	// neither is read.
	On  *RouteExpr `json:"o,omitempty"`
	App int        `json:"a,omitempty"`
	// Conditional says that the registration stands in a branch, a loop or
	// after a possible return of its body.
	Conditional bool `json:"c,omitempty"`
}

// LoginFunction is one function: a declaration, a method or a literal.
type LoginFunction struct {
	// Name is the declared name, "" for a literal. Class is the type or
	// class of a method.
	Name  string `json:"n,omitempty"`
	Class string `json:"c,omitempty"`
	// Recv is the receiver's name in the body ("this" and "self" too).
	Recv string `json:"r,omitempty"`
	Line int    `json:"l"`
	Col  int    `json:"o,omitempty"`
	// Offset is what the language's other payloads name the function by: its
	// start byte in TypeScript, the index of its scope in Python.
	Offset int          `json:"s,omitempty"`
	Params []LoginParam `json:"p,omitempty"`
	Body   []LoginStmt  `json:"b,omitempty"`
	// Decorators are the names of a Python function's decorators, "?" for one
	// that is no name or call of a name.
	Decorators []string `json:"d,omitempty"`
	// Aside marks a TypeScript function of several statements that is kept only
	// because it may refuse: neither its name nor its parameters speak of a
	// request or a login.
	Aside bool `json:"y,omitempty"`
	// Cut says that the body is not kept to its end.
	Cut bool `json:"x,omitempty"`
	// Async is how the function runs: LoginPlain, or one of the other three.
	Async int `json:"w,omitempty"`
}

// How a function runs (row LC-51).
const (
	LoginPlain = iota
	// LoginAsync gives a promise and runs to its end at once; LoginWaits may go
	// on after its caller.
	LoginAsync
	LoginWaits
	// LoginCoroutine is a Python function that only runs when something waits
	// for it.
	LoginCoroutine
)

// What happens to the promise or coroutine of a call (LoginExpr.P).
const (
	LoginAwaited = iota
	// LoginLoose: nothing waits for it.
	LoginLoose
	// LoginGiven: other code gets it, which may wait for it.
	LoginGiven
	// LoginHanded: the function returns it, so its caller decides.
	LoginHanded
)

// LoginParam is a parameter with its type as written. Keys are the names an
// object pattern binds.
type LoginParam struct {
	Name string   `json:"n,omitempty"`
	Type string   `json:"t,omitempty"`
	Keys []string `json:"k,omitempty"`
	// Default is a default value the lowering keeps (a literal).
	Default *LoginExpr `json:"d,omitempty"`
}

// Statement kinds. Every other statement is LoginOther, which may do
// anything.
const (
	LoginIf     = "if"     // X; A then; B else
	LoginReturn = "return" // Xs
	LoginThrow  = "throw"  // X
	LoginLet    = "let"    // N = X (Xs when several values)
	LoginDo     = "do"     // X
	LoginLoop   = "loop"   // X read once, A runs any number of times
	LoginTry    = "try"    // A body; B one LoginCase per catch clause; C finally
	LoginSwitch = "switch" // X; A holds one LoginCase per case
	LoginCase   = "case"   // Xs values or caught types (none: any); A body; N the caught name
	LoginLeave  = "leave"  // break; continue with N "continue"
	LoginBlock  = "block"  // A
	LoginDefer  = "defer"  // X runs when the function ends
	LoginOther  = "other"
)

// LoginStmt is one statement.
type LoginStmt struct {
	K string `json:"k"`
	L int    `json:"l,omitempty"`
	// N are the names a let binds, or a catch clause's name. "" is a value
	// that is dropped.
	N  []string    `json:"n,omitempty"`
	X  *LoginExpr  `json:"x,omitempty"`
	Xs []LoginExpr `json:"y,omitempty"`
	A  []LoginStmt `json:"a,omitempty"`
	B  []LoginStmt `json:"b,omitempty"`
	C  []LoginStmt `json:"c,omitempty"`
}

// Expression kinds. Every other expression is LoginAny.
const (
	LoginName   = "name"  // N
	LoginMember = "mem"   // O.N
	LoginIndex  = "index" // O[A[0]]
	LoginCall   = "call"  // O(A...)
	LoginNew    = "new"   // new O(A...)
	LoginString = "str"   // N
	LoginNumber = "num"   // N
	LoginNil    = "nil"   // N "undefined" for JavaScript's undefined
	LoginTrue   = "true"
	LoginFalse  = "false"
	LoginNot    = "not" // O
	LoginAnd    = "and" // A[0] && A[1]
	LoginOr     = "or"  // A[0] || A[1]
	LoginElse   = "??"  // A[0] ?? A[1]
	LoginEqual  = "eq"  // A[0] == A[1]; N "==" for the operators that take null for undefined
	LoginDiffer = "ne"
	LoginLess   = "lt"
	LoginMore   = "gt"
	LoginIn     = "in"     // A[0] in A[1]
	LoginCond   = "cond"   // A[0] ? A[1] : A[2]
	LoginFunc   = "fn"     // the literal Functions[F-1]
	LoginObject = "obj"    // keys Keys with values A; "..." is a spread
	LoginList   = "list"   // A
	LoginText   = "text"   // a string with values in it: A; N as written, {name} for a value
	LoginAssign = "assign" // O = A[0]
	LoginIs     = "is"     // O matches the pattern N: Some, None, Ok, Err or a variant
	LoginTryOp  = "try?"   // O?: an error or a None leaves the function
	LoginSpread = "spread" // O, the items of a list as arguments
	LoginZero   = "zero"   // the zero value of the Go type N
	LoginAny    = "any"    // A: the parts it reads; N "+", ">=", "<=", "instanceof" or JavaScript's "in" between A[0] and A[1], "typeof" of A[0]
)

// LoginExpr is one expression.
type LoginExpr struct {
	K string      `json:"k"`
	N string      `json:"n,omitempty"`
	L int         `json:"l,omitempty"`
	O *LoginExpr  `json:"o,omitempty"`
	A []LoginExpr `json:"a,omitempty"`
	// Keys are an object's keys, or the names of a call's arguments ("" for
	// one by position).
	Keys []string `json:"p,omitempty"`
	F    int      `json:"f,omitempty"`
	// Q marks an optional member or call (a?.b): nothing is raised when
	// the object is missing; on a name or an object it marks Go's &name and
	// &T{}.
	Q bool `json:"q,omitempty"`
	// P is what happens to the promise of a call.
	P int `json:"w,omitempty"`
}

// Dotted is a name or a member chain of names ("a.b.c"), "" for any other
// expression.
func (e *LoginExpr) Dotted() string {
	if e == nil {
		return ""
	}
	switch e.K {
	case LoginName:
		return e.N
	case LoginMember:
		if o := e.O.Dotted(); o != "" {
			return o + "." + e.N
		}
	}
	return ""
}
