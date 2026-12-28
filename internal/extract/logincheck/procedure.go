package logincheck

import "github.com/graphvein/graphvein/internal/lang/facts"

// This file holds what a request to a procedure runs through, as the reader
// of a framework hands it to the reader of login checks (row LC-13 of
// docs/contract/claims/login-checks.md). None of it is stored.

// ProcedureStep is one middleware of a procedure's builder, in the order it runs.
type ProcedureStep struct {
	// Name is the middleware's name where the code gives it one, else the
	// name of the builder it was added to, "" without either.
	Name string
	File string
	Line int
	// Expression is the function as written, read in Scope.
	Expression facts.RouteExpr
	Scope      int
	// Unread: what stands here is not read as a middleware.
	Unread bool
}

// Served is one adapter that serves a router over HTTP or WebSocket.
type Served struct {
	// Module and Adapter are the adapter's package and function.
	Module, Adapter string
	File            string
	Line            int
	Scope           int
	// Call is the adapter call as written.
	Call facts.RouteExpr
	// Options are the adapter's options by name. OptionsRead is false when
	// another key may replace one of them.
	Options     map[string]facts.RouteExpr
	OptionsRead bool
}

// Procedure is what a request to one procedure runs through.
type Procedure struct {
	Identity string
	File     string
	Line     int
	Steps    []ProcedureStep
	// Unsure: the code makes the procedure's builder in more than one way.
	Unsure bool
	// Resolver is the procedure's own function, nil when it is not read.
	Resolver *facts.RouteExpr
	Scope    int
	Served   []Served
}
