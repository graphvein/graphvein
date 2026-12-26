package facts

// Route shape syntax (T029 SH-E, rows SH-E1..SH-E39 of
// docs/contract/claims/route-shape-express.md). The TypeScript extractor
// records, per function, how the function uses its own parameters: which
// properties it reads, which methods it calls on them, and which calls it
// passes them to. Nothing in it is resolved: the Express and Next.js Pages
// shape linker resolves names against the current inventory on every run
// and follows calls at link time, so a new shape depth needs no re-parse.

// ShapeSyntax is one file's route shape syntax.
type ShapeSyntax struct {
	// Functions are the file's functions that use a parameter in a form
	// the rows read or declare a return type, in source order.
	Functions []ShapeFunction `json:",omitempty"`
	// Types are the file's top-level interfaces and type aliases.
	Types map[string]ShapeType `json:",omitempty"`
}

// ShapeFunction is the parameter-use syntax of one function (a declaration,
// a function expression, an arrow function or a method). It is recorded
// only when the function uses a parameter in a form the shape rows read or
// declares a return type.
type ShapeFunction struct {
	// Offset is the function node's start byte, equal to the Start of its
	// RouteScope; Line is its 1-based start line.
	Offset int
	Line   int
	// EndLine and EndColumn locate the function's end as the structural
	// node of a named function records it (1-based line, 0-based byte
	// column), so a node identity finds its syntax.
	EndLine, EndColumn int
	// Column is its first column, which tells `(deps) => (req, res) => …`
	// from the function it returns: both end at the same place.
	Column int `json:",omitempty"`
	// Params are the function's parameters in order.
	Params []ShapeParam `json:",omitempty"`
	// Decl is the type annotation of the const that binds the function
	// (`const h: RequestHandler<P, R, B, Q> = (req, res) => ...`).
	Decl *ShapeType `json:",omitempty"`
	// Returns is the declared return type.
	Returns *ShapeType `json:",omitempty"`
	// Events are the uses of the parameters, in source order.
	Events []ShapeEvent `json:",omitempty"`
	// Locals names every binding declared inside the function body other
	// than its parameters (including nested blocks and functions), so a
	// callee name that a local shadows is never resolved at module level.
	Locals []string `json:",omitempty"`
	// Async marks an async function: an error it throws rejects the
	// promise it returns instead of reaching its caller.
	Async bool `json:",omitempty"`
	// ReturnFn is the start offset of the one function this function
	// returns (a middleware factory: `(opts) => (req, res, next) => ...`),
	// 0 when it returns none or several.
	ReturnFn int `json:",omitempty"`
	// ReturnFns are the functions a factory returns when its returns give
	// several (`if (!on) return (req, res, next) => next(); return ...`).
	ReturnFns []int `json:",omitempty"`
	// Wraps marks a function that returns one function (ReturnFn) which
	// calls its only parameter once with its own request, response and next,
	// and uses them for nothing else than an error of that call (row
	// SH-E51: `(fn) => (req, res, next) => fn(req, res, next).catch(next)`).
	Wraps bool `json:",omitempty"`
	// ReturnCall is the call a factory's only return gives (`(options) =>
	// createGuard(options, deps)`), when the callee is a name of the file.
	ReturnCall *ShapeExpr `json:",omitempty"`
	// ReturnMembers are the functions of the object literal that the
	// function's only return gives, by key: their start offsets. A key
	// before a spread, or bound to anything else, is left out.
	ReturnMembers map[string]int `json:",omitempty"`
	// Gives names what else its returns may hold: names from outside the
	// function (`() => ({ onHit: count })`, `on ? count : null`) and the
	// functions written in them that ReturnFn, ReturnFns and ReturnMembers
	// leave out, by start offset.
	Gives    []string `json:",omitempty"`
	GivesFns []int    `json:",omitempty"`
	// Regions are the parts of the body control may leave early or that
	// exclude each other, in the order they start (a function of two or
	// more parameters only). CanFollow reads them.
	Regions []ShapeRegion `json:",omitempty"`
}

// ShapeRegion is a part of a function's body: the events [From, To) lie
// in it. Exits marks one that control always leaves by a return or a
// throw (a branch ending in one, or the statement itself); Fn a nested
// function; Else is the 1-based index of the region it is the other
// branch of (the consequence of its if, the first arm of its ternary).
type ShapeRegion struct {
	From, To int
	Exits    bool `json:",omitempty"`
	Fn       bool `json:",omitempty"`
	Else     int  `json:",omitempty"`
	// Loop marks a loop: its events may run again after each other. Try
	// marks the body of a try statement; Catch and Finally are the
	// 1-based index of that region for its catch clause and finalizer.
	Loop    bool `json:",omitempty"`
	Try     bool `json:",omitempty"`
	Catch   int  `json:",omitempty"`
	Finally int  `json:",omitempty"`
	// Test is the condition of a consequence, as far as it asks for the
	// request's method, address or path parameters; an alternative reads
	// the one of its consequence (Else). Path marks a branch whose
	// condition uses a path parameter in any form: the 1-based index of
	// the function parameter that holds it.
	Test *ShapeTest `json:",omitempty"`
	Path int        `json:",omitempty"`
	// Branch marks a part that may be skipped: a branch of a condition, the
	// right side of && or ||, a case of a switch, a catch clause.
	Branch bool `json:",omitempty"`
}

// Skipped reports an event that may not run each time the function does:
// it lies in a branch, or after one that leaves the function.
func (f *ShapeFunction) Skipped(i int) bool {
	in := func(r ShapeRegion, k int) bool { return r.From <= k && k < r.To }
	for x, r := range f.Regions {
		if in(r, i) {
			if r.Branch {
				return true
			}
			continue
		}
		if !r.Exits || r.To > i {
			continue
		}
		same := true
		for _, o := range f.Regions[:x] {
			if o.Fn && o.From <= r.From && r.To <= o.To && !in(o, i) {
				same = false
			}
		}
		if same {
			return true
		}
	}
	return false
}

// ShapeTest is a condition as a tree: Op "&&", "||" and "!" with Args,
// "?" for a part not read, or a comparison of the member Name of the
// parameter Param: "is" (it equals Value), "starts" (it starts with
// Value) and "set" (it is truthy). A member below req.params is written
// "params.<name>". Cut marks an address without its query string.
type ShapeTest struct {
	Op    string      `json:"o"`
	Args  []ShapeTest `json:"a,omitempty"`
	Param int         `json:"p,omitempty"`
	Name  string      `json:"n,omitempty"`
	Value string      `json:"v,omitempty"`
	Cut   bool        `json:"c,omitempty"`
}

// CanFollow reports whether the event at j, written after the one at i,
// may run after it: not when they are in the two branches of one if, and
// not when the code around i returns or throws before it reaches j. A
// return ends only its own function: code of the function around it runs
// on. A catch clause may follow everything in its try body but a call
// that ends it, and a finalizer follows all of it.
func (f *ShapeFunction) CanFollow(i, j int) bool { return f.canFollow(i, j, f.Events[i].Tail) }

// canFollow is CanFollow; ends says that no error is raised between i and
// the end of its try body.
func (f *ShapeFunction) canFollow(i, j int, ends bool) bool {
	in := func(r ShapeRegion, k int) bool { return r.From <= k && k < r.To }
	for _, r := range f.Regions {
		if !in(r, j) || in(r, i) {
			continue
		}
		if r.Finally > 0 && f.Regions[r.Finally-1].From <= i && i < r.From {
			return true
		}
		if r.Catch > 0 && in(f.Regions[r.Catch-1], i) {
			return !ends
		}
	}
	for x, r := range f.Regions {
		if !r.Try || !in(r, i) || in(r, j) || ends {
			continue
		}
		for _, c := range f.Regions {
			if c.Catch == x+1 && !c.Exits && j >= c.To {
				// An error between i and the end of the try body is
				// caught, and the code after it runs.
				return true
			}
		}
	}
	for x, r := range f.Regions {
		if !in(r, i) || in(r, j) {
			continue
		}
		if r.Exits {
			// The innermost function around the region.
			around := ShapeRegion{To: len(f.Events)}
			for _, o := range f.Regions[:x] {
				if o.Fn && o.From <= r.From && r.To <= o.To {
					around = o
				}
			}
			if in(around, j) {
				return false
			}
		}
		for _, o := range f.Regions {
			if o.Else == x+1 && in(o, j) {
				return false
			}
		}
	}
	return true
}

// MayFollow is CanFollow for two events in any order: code written before
// another may run after it when it is in a nested function, or in the same
// loop unless the other leaves the loop. sent says that the event at i
// sends the response, which raises no error.
func (f *ShapeFunction) MayFollow(i, j int, sent bool) bool {
	if i < j {
		return f.canFollow(i, j, sent || f.Events[i].Tail)
	}
	in := func(r ShapeRegion, k int) bool { return r.From <= k && k < r.To }
	for _, r := range f.Regions {
		if r.Fn && in(r, j) && !in(r, i) {
			return true
		}
		if r.Loop && in(r, i) && in(r, j) {
			leaves := false
			for _, o := range f.Regions {
				leaves = leaves || o.Exits && in(o, i) && r.From <= o.From && o.To <= r.To
			}
			if !leaves {
				return true
			}
		}
	}
	return false
}

// Length is the function's length property: Express calls a middleware of
// length 4 for errors only.
func (f *ShapeFunction) Length() int {
	for i, p := range f.Params {
		if p.Default || p.Rest {
			return i
		}
	}
	return len(f.Params)
}

// ShapeParam is one parameter as written: a name, or an object pattern
// whose keys are read (Open when it has a rest element or another form).
type ShapeParam struct {
	Name string   `json:",omitempty"`
	Keys []string `json:",omitempty"`
	Open bool     `json:",omitempty"`
	Rest bool     `json:",omitempty"`
	// Default marks a parameter with a default value: a function's length
	// counts the parameters before the first one.
	Default bool `json:",omitempty"`
	// Type is the parameter's type annotation.
	Type *ShapeType `json:",omitempty"`
}

// ShapeEvent is one use of a parameter (Param is its index) or of a const
// alias of a property path of it. Path is the literal property path from
// the parameter.
//
// Kinds:
//   - "read": the path is read (Whole: the object at the path is used in a
//     form that may read any key, such as a spread or a computed key);
//   - "keys": an object pattern destructures the path (Keys; Open for a
//     rest element or a computed key);
//   - "call": methods are called on the path (Methods, outermost last);
//     an empty Path and a single method without a name is a call of the
//     parameter itself (`next(err)`);
//   - "pass": the path is an argument (Arg) of a call whose callee is not
//     a parameter (Callee); Transformed when the argument is the value
//     changed (spread into an object literal);
//   - "cast": the path is asserted to a type (`as T`, or a const
//     annotation `const b: T = req.body`);
//   - "assign": the path is assigned to (`res.statusCode = 404`);
//   - "throw": a throw statement (Param -1).
type ShapeEvent struct {
	// Param is the parameter's index, -1 for a throw or a return, -2 for
	// a call of a framework function, or ShapeArguments.
	Kind    string        `json:"k"`
	Param   int           `json:"p"`
	Path    []string      `json:",omitempty"`
	Whole   bool          `json:",omitempty"`
	Keys    []string      `json:",omitempty"`
	Open    bool          `json:",omitempty"`
	Methods []ShapeMethod `json:",omitempty"`
	Callee  *ShapeExpr    `json:",omitempty"`
	Arg     int           `json:",omitempty"`
	// Argc is the number of arguments of a pass's call.
	Argc        int  `json:",omitempty"`
	Transformed bool `json:",omitempty"`
	// Bound marks a read whose path is bound to a const alias (`const q =
	// req.query`): the path itself is not used as a whole.
	Bound bool `json:",omitempty"`
	// Top marks a pass whose call is a statement of the function body's
	// top level: the whole expression of an expression statement, or the
	// whole initializer of a declarator, under parentheses and await only
	// (never inside an if, a loop, a switch, a try, a conditional or
	// logical expression, a callback, or with .then/.catch on it). An
	// arrow function's expression body is its top level.
	Top bool `json:",omitempty"`
	// Awaited marks a Top pass whose call is directly under await.
	Awaited bool `json:",omitempty"`
	// Test names the failure test of a Top pass whose result is a const
	// tested by a later if statement of the body's top level: "error"
	// (`r.error`, a destructured `error`) or "success" (`!r.success`, a
	// destructured `!success`), alone or as an operand of `||`, with a
	// consequence that always ends in return or throw. TestAt is the
	// number of events recorded before that if statement, so the linker
	// can see what runs between the call and the test.
	Test   string `json:",omitempty"`
	TestAt int    `json:",omitempty"`
	// Stmt numbers the top-level statement of the function body the event
	// is in (from 1; 0 for an arrow function's expression body); Arm is 1
	// inside the consequence and 2 inside the alternative of that
	// statement when it is an if statement, else 0; ArmExits marks an arm
	// that always ends in return or throw. The linker reads which events
	// can follow which.
	Stmt     int  `json:",omitempty"`
	Arm      int  `json:",omitempty"`
	ArmExits bool `json:",omitempty"`
	// InTry marks a pass inside the body of a try statement of the
	// function: a thrown validation error may be caught there.
	InTry bool `json:",omitempty"`
	// Nested marks a next/navigation call inside a nested function,
	// arrow function or callback: it does not run when the function
	// itself runs (T029 SH-N20).
	Nested bool `json:",omitempty"`
	// Tail marks a call that ends the try block it is in, or whose value
	// is returned: the block's catch clause does not run after it. Error
	// marks a call of the parameter with an error as first argument
	// (`next(new Error())`, `next(e)` in a catch clause).
	Tail  bool `json:",omitempty"`
	Error bool `json:",omitempty"`
	// Unused marks a pass whose call is a statement of its own: nothing
	// reads what it returns.
	Unused bool       `json:",omitempty"`
	Type   *ShapeType `json:",omitempty"`
	Line   int        `json:"l"`
}

// ShapeMethod is one method call of a chain on a parameter, with its
// arguments; an argument that is a const declared in the function by
// `const x = <init>` carries the initializer in Inits (same index).
type ShapeMethod struct {
	Name  string       `json:",omitempty"`
	Args  []ShapeExpr  `json:",omitempty"`
	Inits []*ShapeExpr `json:",omitempty"`
}

// ShapeType is a TypeScript type as written, reduced to the forms the
// shape rows read: "string", "number", "boolean", "null", "undefined",
// "any", "unknown", "never", "object" (Props), "array" (Args[0]), "name"
// (Name, generic Args), "union" (Args), "literal" (Name holds the literal
// text) and "other" (any other form).
type ShapeType struct {
	Kind  string      `json:"k"`
	Name  string      `json:",omitempty"`
	Args  []ShapeType `json:",omitempty"`
	Props []ShapeProp `json:",omitempty"`
	// Open marks an object type with an index signature or another member
	// form, or an interface that extends another type.
	Open bool `json:",omitempty"`
}

// ShapeProp is one property of an object type.
type ShapeProp struct {
	Name     string    `json:"n"`
	Optional bool      `json:",omitempty"`
	Type     ShapeType `json:"t"`
}

// ShapeArguments is the Param of a "read" of the arguments object: any
// parameter may be read or used through it.
const ShapeArguments = -3

// ShapeExpr is a compact expression as written: Kind is the syntax kind
// ("identifier", "member_expression", "call_expression", "literal" for a
// string without substitutions, "number", "object", ...), Name the
// identifier, property, literal value or number text, Object the object of
// a member or the callee of a call, Args a call's arguments, Props an
// object literal's literal keys (Open when it has a spread or a computed
// key).
type ShapeExpr struct {
	Kind   string               `json:"k"`
	Name   string               `json:"n,omitempty"`
	Object *ShapeExpr           `json:"o,omitempty"`
	Args   []ShapeExpr          `json:"a,omitempty"`
	Props  map[string]ShapeExpr `json:"p,omitempty"`
	Open   bool                 `json:"s,omitempty"`
}

// RouteExpr converts e to the route expression form the route resolver
// reads (Text is the name).
func (e ShapeExpr) RouteExpr() RouteExpr {
	out := RouteExpr{Kind: e.Kind, Name: e.Name, Text: e.Name}.WithSpread(e.Open)
	if e.Object != nil {
		o := e.Object.RouteExpr()
		out.Object = &o
		if e.Kind == "member_expression" {
			out.Text = o.Text + "." + e.Name
		}
	}
	for _, a := range e.Args {
		out.Args = append(out.Args, a.RouteExpr())
	}
	if e.Props != nil {
		out.SetProperties(map[string]RouteExpr{})
		for k, v := range e.Props {
			out.Properties()[k] = v.RouteExpr()
		}
	}
	return out
}
