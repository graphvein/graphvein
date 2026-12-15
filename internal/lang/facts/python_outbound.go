package facts

import "github.com/graphvein/graphvein/internal/contract"

// PythonOutbound is the outbound HTTP call syntax of one file (ADR 0107,
// rows OB-A, OB-E and OB-PY of docs/contract/claims/outbound-http.md):
// the request and listen calls, the values of plain name assignments and
// `with ... as` targets, and the attribute assignments of methods. It is
// reduced syntax, never a claim: which library a callee is, whether a
// name is bound once and what a URL evaluates to are decided at link time
// through the Python resolver (internal/extract/pycalls).
//
// Captured only in a file that imports requests, httpx, aiohttp or urllib
// (gate OG) or uvicorn, flask or aiohttp (gate OL, for listen calls);
// absent for every other file, so their cached facts do not change.
type PythonOutbound struct {
	// Calls are the calls whose callee is a name or an attribute chain
	// ending in a request verb, request, stream, urlopen or Request (gate
	// OG), or run, run_app (gate OL), in source order.
	Calls []PythonOutboundCall `json:",omitempty"`
	// Values are the plain assignments `name = value` of a single name
	// and the `with value as name` targets, in source order.
	Values []PythonOutboundValue `json:",omitempty"`
	// Attributes are the assignments `p.name = value` in a function whose
	// enclosing scope is a class (p is read as the method's first
	// parameter at link time).
	Attributes []PythonOutboundAttribute `json:",omitempty"`
}

// PythonOutboundCall is one call: Expression is the reduced call (callee
// in Object; positional Args and every Keyword reduced, a `**` splat as a
// keyword without a name), Scope the PythonFacts.Scopes index of the
// scope whose own body holds it, Owner and OwnerName the innermost
// function or method around it (else the file node).
type PythonOutboundCall struct {
	Expression RouteExpr
	Scope      int `json:",omitempty"`
	Span       contract.Span
	Owner      string
	OwnerName  string `json:",omitempty"`
	// Conditional marks a call that may not run when its scope runs (an
	// if, a loop, a lambda, ...); recorded for the reader, never a refusal.
	Conditional bool `json:",omitempty"`
}

// PythonOutboundValue is one assignment of a single name (or a `with`
// target): the reduced value and whether the statement is conditional.
// That the name is bound only once is read from the scope's bindings.
type PythonOutboundValue struct {
	Scope       int `json:",omitempty"`
	Name        string
	Value       RouteExpr
	With        bool `json:",omitempty"`
	Conditional bool `json:",omitempty"`
	Line        int
	// Branch is set on an assignment written directly in one arm of an
	// if/elif/else chain or of a match statement whose cases are literal
	// patterns or `_` (developer decision 2026-12-13): the chain's 1-based
	// line, and Arm the arm's index in it. A name bound only by such
	// assignments of one chain, one per arm, may take each arm's value.
	Branch int `json:",omitempty"`
	Arm    int `json:",omitempty"`
}

// PythonOutboundAttribute is one assignment `receiver.name = value` in a
// function scope (Scope) whose parent is a class scope.
type PythonOutboundAttribute struct {
	Scope       int
	Receiver    string
	Name        string
	Value       RouteExpr
	Conditional bool `json:",omitempty"`
}
