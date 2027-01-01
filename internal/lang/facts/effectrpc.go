package facts

// EffectSyntax is the syntax of one TypeScript or JavaScript file that the
// Effect RPC linker (ADR 0137, docs/extract/effect-rpc.md) needs and the
// rest of RouteFacts does not keep. A file that imports an Effect
// package and names an RPC, or that writes handlers, has one, empty or not:
// the linker looks for procedures and groups in these files only. Nothing in
// it is resolved.
type EffectSyntax struct {
	// Supers are the superclass expressions of the module's classes, by
	// class name; Shapes the type arguments of the call a superclass
	// expression starts with (Context.Service<Self, Shape>()("id")).
	Supers map[string]RouteExpr    `json:",omitempty"`
	Shapes map[string][]EffectType `json:",omitempty"`
	// Returns are the values an unnamed function returns, by the offset it
	// starts at: one for an expression body, else one per return statement
	// when the last statement of the body is a return.
	Returns map[int][]RouteExpr `json:",omitempty"`
	// Generators are the generator function expressions, by the offset they
	// start at: RouteFacts.Scopes has their bodies as plain blocks, without
	// their parameters.
	Generators map[int]EffectGenerator `json:",omitempty"`
	// Objects are the entries of object literals with a function, a name or
	// a computed key among them, by the offset the literal starts at.
	Objects map[int][]EffectEntry `json:",omitempty"`
	// Lists are the elements of the array literals that module constants
	// hold, by the offset the literal starts at.
	Lists map[int][]RouteExpr `json:",omitempty"`
	// Arrays are the elements of every other array literal of a file that
	// names commands, tools or a list of routes, by the offset it starts at: the lists of
	// subcommands and tools are longer than RouteExpr keeps.
	Arrays map[int][]RouteExpr `json:",omitempty"`
	// Choices are the two arms of every conditional expression of such a
	// file, by the offset it starts at.
	Choices map[int][]RouteExpr `json:",omitempty"`
	// Types are the module's type aliases and interfaces that name a client,
	// a group or an RPC, Typed the variables and parameters whose declared
	// type is a name or names one of these.
	Types map[string]EffectType `json:",omitempty"`
	Typed []EffectTyped         `json:",omitempty"`
	// Inner are the type names declared inside a function or as a type
	// parameter: they may hide a name of the module.
	Inner []string `json:",omitempty"`
	// Keyed are the constants whose value is a member read with a computed
	// key: `const method = client[tag]`.
	Keyed []EffectKeyed `json:",omitempty"`
	// Parts are the constants that take a property of a value:
	// `const { client, base: url } = yield* Store`.
	Parts []EffectPart `json:",omitempty"`
	// Guards are the conditions a call stands under, by the offset the call
	// ends at.
	Guards map[int][]EffectGuard `json:",omitempty"`
}

// EffectGenerator is a generator function expression: the scope of its body
// and its parameters.
type EffectGenerator struct {
	Scope  int
	Params []RouteParam `json:",omitempty"`
}

// EffectEntry is one entry of an object literal. Exactly one of Key,
// Computed and Spread says what it is.
type EffectEntry struct {
	Key      string `json:",omitempty"`
	Computed *RouteExpr
	Spread   bool `json:",omitempty"`
	Value    RouteExpr
	// Line and Column are where the entry starts, EndLine and EndColumn
	// where it ends.
	Line, Column, EndLine, EndColumn int
}

// EffectType is a type expression in the forms the linker reads; the zero
// value is any other type.
type EffectType struct {
	// Name is a name with its arguments (Args); Typeof the chain of
	// `typeof a.b`.
	Name   string       `json:",omitempty"`
	Typeof string       `json:",omitempty"`
	Args   []EffectType `json:",omitempty"`
	// Params are the parameter types of a function type (Function).
	Function bool         `json:",omitempty"`
	Params   []EffectType `json:",omitempty"`
	// Props are the properties of an interface or an object type.
	Props map[string]EffectType `json:",omitempty"`
	// Infer is the name of `infer X`.
	Infer string `json:",omitempty"`
	// Conditional holds check, extends and the true branch of
	// `C extends E ? T : never`.
	Conditional []EffectType `json:",omitempty"`
}

// Known reports a type in one of the forms.
func (t EffectType) Known() bool {
	return t.Name != "" || t.Typeof != "" || t.Function || t.Props != nil || t.Infer != "" || t.Conditional != nil
}

// EffectTyped is one variable or parameter with a declared type. Scope is
// the index in RouteFacts.Scopes.
type EffectTyped struct {
	Scope int
	Name  string
	Type  EffectType
}

// EffectKeyed is `const Name = Object[Key]` in the scope Scope. Conditional
// marks one arm of a conditional expression.
type EffectKeyed struct {
	Scope       int
	Name        string
	Object, Key RouteExpr
	Conditional bool `json:",omitempty"`
}

// EffectPart is `const { Key: Name } = Source` in the scope Scope.
type EffectPart struct {
	Scope     int
	Name, Key string
	Source    RouteExpr
}

// EffectGuard is one condition a call stands under: At is where the guarded
// part starts. Left is the left side of `Left ?? call`, nil for any other
// condition.
type EffectGuard struct {
	At   int
	Left *RouteExpr `json:",omitempty"`
}

// EffectUse is one use of a name the module declares or imports, as a value:
// Name, or Name.Member. Conditional counts the conditions around it that may
// leave it out.
type EffectUse struct {
	At          int
	Name        string
	Member      string `json:",omitempty"`
	Conditional int    `json:",omitempty"`
}
