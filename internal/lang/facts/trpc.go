package facts

import "github.com/graphvein/graphvein/internal/contract"

// TRPCSyntax is the syntax of one TypeScript or JavaScript file that the
// tRPC linker (ADR 0104, docs/extract/trpc.md) needs and the route payload
// does not keep. Nothing in it is resolved: names are read again on every
// link against the current files.
type TRPCSyntax struct {
	// Types are the module-level aliases of a value's type, by name:
	// `type AppRouter = typeof appRouter` maps AppRouter to "appRouter"
	// (row TR-K8).
	Types map[string]string `json:",omitempty"`
	// Aliases are the module-level aliases of another named type: `type Api
	// = AppRouter` maps Api to "AppRouter" (row TR-K8).
	Aliases map[string]string `json:",omitempty"`
	// Results are the module-level aliases of what a function returns, by
	// name: `type AppRouter = ReturnType<typeof createAppRouter>`, also
	// under Awaited (row TR-K8).
	Results map[string]TRPCType `json:",omitempty"`
	// Inner are the type names declared inside a function or as a type
	// parameter, in a file that imports a tRPC package: they may hide a
	// module-level name (row TR-K8).
	Inner []string `json:",omitempty"`
	// Records are the object literals under `satisfies` or `as`, by offset,
	// that may be a router's entries (row TR-K1).
	Records map[int]RouteExpr `json:",omitempty"`
	// TypeArgs are the type arguments of the calls whose callee starts at
	// a name imported from a tRPC package, by the call's end offset (row
	// TR-C1).
	TypeArgs map[int][]TRPCType `json:",omitempty"`
	// Typed are the variables and parameters declared with a tRPC client
	// type or with ReturnType<typeof f> (row TR-C8).
	Typed []TRPCTyped `json:",omitempty"`
	// Patterns are the names a const object pattern reads from a name, a
	// member chain, an awaited call or an awaited import (rows TR-C3 and
	// TR-C9).
	Patterns []TRPCPattern `json:",omitempty"`
	// Procedures are the consts whose value ends in .query(...),
	// .mutation(...) or .subscription(...) (row TR-K2), by the offset the
	// value ends at. A procedure written in a router needs no record: the
	// call's own expression has it.
	Procedures map[int]TRPCProcedure `json:",omitempty"`
	// Returns are what the functions written as entries of a module-level
	// const object return, by the function's offset, when it may be a
	// procedure builder (row TR-K6).
	Returns map[int][]RouteExpr `json:",omitempty"`
}

// TRPCType is a type expression in the forms the linker reads: `typeof a.b`
// (Typeof), a name with its arguments (Name, Args); both empty for any
// other type. `X | null | undefined` is X.
type TRPCType struct {
	Typeof string     `json:",omitempty"`
	Name   string     `json:",omitempty"`
	Args   []TRPCType `json:",omitempty"`
}

// ReturnOf is the value chain f of `ReturnType<typeof f>`, also under
// Awaited; "" for any other type.
func (t TRPCType) ReturnOf() string {
	if t.Name == "Awaited" && len(t.Args) == 1 {
		t = t.Args[0]
	}
	if t.Name != "ReturnType" || len(t.Args) != 1 {
		return ""
	}
	return t.Args[0].Typeof
}

// TRPCTyped is one variable or parameter with a declared client type. Scope
// is the index in RouteFacts.Scopes.
type TRPCTyped struct {
	Scope int
	Name  string
	Type  TRPCType
}

// TRPCPattern is one name of `const { key: name } = <value>`, read in the
// scope Scope. Exactly one of the rest is set: Source for the chain a.b.c,
// Call for `await f(...)` with the offset the call ends at, Module for
// `await import("<module>")`.
type TRPCPattern struct {
	Scope  int
	Name   string
	Key    string
	Source []string `json:",omitempty"`
	Call   int      `json:",omitempty"`
	Module string   `json:",omitempty"`
}

// TRPCProcedure is a const that holds a procedure: its name and the span of
// its declaration.
type TRPCProcedure struct {
	Name string
	Span contract.Span
}

// Empty reports a file with nothing to record.
func (t *TRPCSyntax) Empty() bool {
	return t == nil || len(t.Types) == 0 && len(t.Aliases) == 0 && len(t.Inner) == 0 && len(t.Records) == 0 && len(t.TypeArgs) == 0 && len(t.Typed) == 0 && len(t.Patterns) == 0 && len(t.Procedures) == 0 && len(t.Returns) == 0 && len(t.Results) == 0
}
