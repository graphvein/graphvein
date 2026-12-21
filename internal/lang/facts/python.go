package facts

import "github.com/graphvein/graphvein/internal/contract"

// PythonFacts retains syntax only; module and route links use each current scan.
type PythonFacts struct {
	Scopes      []PythonScope
	Routes      []PythonRoute
	HelperCalls []PythonHelperCall
	// Starts are the calls in a start position (T092 Revision 3,
	// docs/extract/routes.md "Application factory starts"): unconditional
	// calls of a named callee at module level, and, in files that import
	// fastapi, starlette or uvicorn, in the own body of a module-level
	// function that has a Start signature. The linker decides which start
	// a function.
	Starts []PythonStartCall `json:",omitempty"`
	// Models is the SQLModel/SQLAlchemy model syntax of a file that imports
	// sqlmodel or sqlalchemy (ADR 0053); absent for every other file, so
	// their cached facts do not change.
	Models *PythonModels `json:",omitempty"`
	// Rejected marks a file the reference Python rejects (row PS-F2 of
	// docs/lang/python-structure.md): its structure claims nothing beyond
	// the file node, and the linker emits no import edge for it.
	Rejected bool `json:",omitempty"`
	// Unread counts the structural forms of the file that went to the
	// default branch D, by form; the linker adds its own and emits the
	// python_structure_unread diagnostic.
	Unread map[string]int `json:",omitempty"`
	// FastAPIDependencies reports that the file imports fastapi (gate DG of
	// docs/extract/auth.md), so its function scopes carry Dependencies and
	// its module-level Annotated aliases keep their arguments. A dependency
	// function in a file without it has unread parameters (rows DA-F1,
	// DA-F2: unknown, never "no dependency").
	FastAPIDependencies bool `json:",omitempty"`
	// Shape is the FastAPI route shape syntax (gate SG, see PythonShape);
	// absent for files that import none of fastapi, starlette, pydantic
	// and sqlmodel.
	Shape *PythonShape `json:",omitempty"`
	// All is the module's `__all__` as a star import reads it (T096, row
	// FR-2 of docs/extract/routes.md): absent when the file never names
	// `__all__`.
	All *PythonAll `json:",omitempty"`
	// Namespace reports that the file mentions the name `globals` or `vars`
	// anywhere (T108 B9, row FR-2): `globals()["F"] = …` binds a name no
	// statement binds, so a star import is not read through such a module.
	Namespace bool `json:",omitempty"`
	// EntryVersion is PyEntryVersion on every extracted file, captured or
	// not: a cached file of another version is a cache miss (EntryValid).
	EntryVersion int `json:",omitempty"`
	// Entry is the entry point syntax of T104 (PyEntry); absent when the
	// file has none to keep.
	Entry *PyEntry `json:",omitempty"`
	// Outbound is the outbound HTTP call syntax (gates OG and OL, see
	// PythonOutbound); absent for files that import none of requests,
	// httpx, aiohttp, urllib, uvicorn and flask.
	Outbound *PythonOutbound `json:",omitempty"`
}

// PythonAll is a module's `__all__`: Names when the file's only
// occurrence of the name is one unconditional module-level assignment of
// a literal list or tuple of string literals, else Unknown (an append, an
// augmented assignment, a read, a non-literal value: not followed).
type PythonAll struct {
	Names   []string `json:",omitempty"`
	Unknown bool     `json:",omitempty"`
}

// PythonScope preserves function locals independently of conditional blocks.
type PythonScope struct {
	Parent int
	Name   string
	Class  bool
	// Conditional marks a class body whose class statement is in a
	// conditional context of its body (an if, a loop, a match case, an
	// except or else clause; T092 Revision 2).
	Conditional bool `json:",omitempty"`
	Bindings    map[string]PythonBinding
	Helper      *PythonHelper
	// Factory is the router-factory syntax of a module-level, undecorated
	// function whose last statement returns a name its own body assigns
	// (T083, docs/extract/routes.md "Router factories"); the linker
	// decides at link time whether it is one.
	Factory *PythonFactory `json:",omitempty"`
	// Start is the signature of a module-level, undecorated function a
	// start may run (rows FS-1 and FS-2); absent for every other scope.
	Start      *PythonStart `json:",omitempty"`
	Parameters []string
	// KeywordOnlyAt is 1 + the index in Parameters of the first
	// parameter after a bare `*` or a `*args` (keyword-only: a positional
	// argument never binds it), 0 when there is none; PositionalOnly is
	// the number of leading parameters before a `/` (a keyword argument
	// never binds them).
	KeywordOnlyAt  int `json:",omitempty"`
	PositionalOnly int `json:",omitempty"`
	// Dependencies are the parameters of a function scope whose default or
	// annotation can declare a FastAPI dependency (a call default, an
	// annotation), in declaration order; only in files that pass gate DG.
	Dependencies []PythonDependencyParameter `json:",omitempty"`
}

// PythonDependencyParameter is one parameter's reduced syntax for the
// FastAPI security-dependency linker (T026 AG-B4a): the annotation and the
// default as written, never evaluated. Calls inside carry their Span.
type PythonDependencyParameter struct {
	Name       string
	Annotation *RouteExpr `json:",omitempty"`
	Default    *RouteExpr `json:",omitempty"`
	Span       contract.Span
}

// PythonHelper retains a bounded signature rather than evaluating defaults.
type PythonHelper struct {
	Identity   string
	Async      bool
	Parameters []PythonParameter
	// RegistrationsOnly marks a function whose only ADR 0019 relevance is a
	// route registration on a parameter (row FP-1 of docs/extract/routes.md,
	// T127): its calls bind that parameter for the registration alone; it
	// is no include or mount helper.
	RegistrationsOnly bool `json:",omitempty"`
}

// PythonParameter distinguishes Python's binding modes and unsafe rebinding.
type PythonParameter struct {
	Name, Kind       string
	Default, Blocked bool
}

// PythonFactory is the reduced syntax of a router-factory candidate (rows
// FR-1, FR-3 and FR-4): its signature with literal defaults, the returned
// name, its own returns and `if` statements, and the call arguments and
// other references of the returned name. Nested functions are not its own
// body. Offsets are byte offsets in the file.
type PythonFactory struct {
	Identity         string
	Async, Generator bool
	// Router is the name the final `return` returns.
	Router     string
	Parameters []PythonParameter
	// Defaults holds the default of each parameter whose default is a
	// string literal, True, False or None (Kind literal, true, false or
	// none); other defaults are absent.
	Defaults map[string]RouteExpr `json:",omitempty"`
	// Returns counts the own return statements, the final one included.
	Returns int
	// References names the first reference of Router that no FR-1 form
	// allows ("" when none): a nested-scope use, an attribute other than
	// a registration decorator, a store in a container, ...
	References string `json:",omitempty"`
	// Uses are the offsets of the calls Router is passed to as an argument.
	Uses []int `json:",omitempty"`
	// Raises are the offsets of the own raise statements (T092): each
	// refuses the factory unless an `if` around it folds false.
	Raises []int `json:",omitempty"`
	// Asserts are the offsets of the own assert statements (T092
	// Revision 1), refused as raises are.
	Asserts []int             `json:",omitempty"`
	Ifs     []PythonFactoryIf `json:",omitempty"`
	// Blocks are the own statement parts that may run zero times or stop
	// early (T092, row FR-4): loop bodies and their else, match arms, try
	// bodies, except clauses and a try's else. A registration inside one
	// is unknown unless an `if` around it folds false.
	Blocks []PythonFactorySpan `json:",omitempty"`
	// Locals are the names a direct statement `p = "<literal>"` of the own
	// body binds, named by no global, nonlocal or del statement in F or
	// its nested scopes (row FR-3, T096): the literal and the statement's
	// offset. That the name is bound only once is read from the scope's
	// bindings at link time.
	Locals map[string]PythonFactoryLocal `json:",omitempty"`
}

// PythonFactoryLocal is one local literal of a factory (row FR-3).
type PythonFactoryLocal struct {
	Value  string
	Offset int
}

// PythonFactorySpan is a byte range [Start, End) of a factory's own body.
type PythonFactorySpan struct {
	Start, End int
}

// PythonFactoryIf is one own `if` statement of a factory: the whole
// statement, its consequence block, whether an elif/else chain follows and
// the reduced condition.
type PythonFactoryIf struct {
	Start, End, BodyStart, BodyEnd int
	Chain                          bool `json:",omitempty"`
	Condition                      PythonFactoryCond
}

// PythonFactoryCond is a reduced `if` condition (row FR-4). Op is and, or,
// not, name, true, false, none or other (anything else: a call, a walrus,
// an attribute, a comparison).
type PythonFactoryCond struct {
	Op   string
	Name string              `json:",omitempty"`
	Args []PythonFactoryCond `json:",omitempty"`
}

// PythonStart is the signature of a function a start may run (T092
// Revision 3): an async or generator function does not run its body when
// called, so it is never started.
type PythonStart struct {
	Identity         string
	Async, Generator bool              `json:",omitempty"`
	Parameters       []PythonParameter `json:",omitempty"`
}

// PythonStartCall is one call in a start position: Expression is the
// trimmed call (callee in Object, arguments as for helper calls), Scope
// the module (0) or the function scope whose own body holds it.
type PythonStartCall struct {
	Expression RouteExpr
	Scope      int `json:",omitempty"`
}

// PythonHelperCall stores trimmed argument syntax for current-inventory binding.
// Conditional also covers a call in a position that may not run: a lambda,
// a comprehension, an assert or the right operand of and/or (T092
// Revision 4).
type PythonHelperCall struct {
	Expression           RouteExpr
	Scope                int
	Conditional, Awaited bool
}

// PythonBinding records declarations, assignments and imported names without
// interpreting Python or caching a cross-file target.
type PythonBinding struct {
	Value      RouteExpr
	Identity   string
	Import     *Import
	Imported   string
	Count      int
	Stable     bool
	Bases      []RouteExpr
	ClassScope int
	// Guarded reports that some binding site of the name is conditional or
	// inside a try body (where an earlier failure skips it), so a
	// from-import of the name is undecided for the structural import rows.
	Guarded bool `json:",omitempty"`
	// End is the end byte offset of the statement of the name's last
	// binding, kept only for a name its scope binds more than once (zero
	// otherwise, and for a parameter or loop target): a FastAPI receiver
	// read before it names an earlier object (T125 FXD).
	End int `json:",omitempty"`
}

// PythonRoute keeps decorator handlers separate from their enclosing owners.
type PythonRoute struct {
	Call       RouteCall
	Expression RouteExpr
	Handler    string
	Decorator  bool
	// InRoutesList marks a Starlette Mount(...) call written directly as
	// an element of a list literal passed as routes= to a call (T035,
	// `FastAPI(routes=[Mount("/x", app=sub)])`); RoutesCall is that
	// call's offset, the key the linker finds its object under.
	InRoutesList bool
	RoutesCall   int
}

// PythonModelsVersion identifies the model payload shape. Readers treat any
// other version as a cache miss, so a shape change never reuses stale syntax.
//
// Version 2 (ADR 0060) adds Queries and Annotations and widens the gate to
// G1 ∪ GQ; version 1 entries miss once. Version 3 (ADR 0110) widens gate G3
// to SQLAlchemy declarative classes, adds Tables (gate G4's reduced Core
// Table calls), keeps the returned expression of a declared_attr method and
// the condition of an if block in a class body; version 2 entries miss once.
const PythonModelsVersion = 3

// PythonModels is the model syntax that model linking (T018c2) and
// code-to-table linking (T018h) read, captured only in files that import
// sqlmodel or sqlalchemy (gate G1) or that call a session-named receiver's
// get, add, delete, merge or refresh (gate GQ). It is reduced syntax, never a
// claim: whether a base is SQLModel, a callee is Field, select is
// sqlalchemy's or a table exists is decided at link time through the
// resolver, under the claim contracts in docs/lang/python-models.md
// (ADR 0053) and docs/extract/table-access.md (ADR 0060). A file that passes
// GQ only has no Classes, CoreTables or Sites, so model linking reads
// exactly the files it read before.
type PythonModels struct {
	Version int
	Classes []PythonModelClass `json:",omitempty"`
	// CoreTables holds the 1-based lines of calls whose callee's last segment
	// is Table or map_imperatively (gate G4), so a view can say "tables
	// defined in code, not read" instead of "no tables".
	CoreTables []int `json:",omitempty"`
	// Tables holds the Core Table(...) calls of CoreTables with their
	// reduced arguments (gate G4, version 3), in source order, for the
	// SQLAlchemy front end (ADR 0110).
	Tables []PythonModelTable `json:",omitempty"`
	// Sites holds post-definition mutation sites and DDL event hooks (gate
	// G5): they take completeness away from a model table, never add a fact.
	Sites []PythonModelSite `json:",omitempty"`
	// Queries holds the query-building and session-method call chains (ADR
	// 0060), in source order.
	Queries []PythonModelQuery `json:",omitempty"`
	// Annotations holds, per function scope, the annotations of the
	// parameters a query chain names, sorted by scope index.
	Annotations []PythonModelAnnotations `json:",omitempty"`
}

// PythonModelTable is one call whose callee's last segment is Table (gate
// G4): syntax only; whether the callee is sqlalchemy.Table and the second
// argument a MetaData is decided at link time through the resolver.
type PythonModelTable struct {
	Line int
	// Scope is the PythonFacts.Scopes index of the enclosing scope.
	Scope int `json:",omitempty"`
	// Binding is the name a plain assignment binds the call to
	// (followers = Table(...)), else empty.
	Binding string `json:",omitempty"`
	// Conditional marks a call inside if/try/for/while/with/match or a
	// function: such a table may not exist, so it is never claimed.
	Conditional bool `json:",omitempty"`
	// Call is the reduced call: callee, positional arguments (Column calls
	// reduced as in class bodies) and keywords.
	Call PythonModelExpr
}

// PythonModelQuery is the outermost call of one call chain with a link in
// the closed list select, insert, update, delete, text, get, get_one, add,
// add_all, merge or refresh (each with its capture filter, ADR 0060). The
// statement or session call is kept whole so the linker proves the table
// where the statement is built, not where it runs.
type PythonModelQuery struct {
	// Span is the outermost call's span; its StartLine is the site's line.
	Span contract.Span
	// Scope is the PythonFacts.Scopes index of the enclosing scope, for
	// resolving names and reading local single assignments.
	Scope int `json:",omitempty"`
	// Owner is the identity of the innermost emitted function, method or
	// class around the call, a module-level constant for its initialiser,
	// else the file node: the source of the edge (T018h rule W1).
	Owner string
	// Expression is the reduced chain: the outermost call, whose Object
	// holds the call it is chained on, down to the first link.
	Expression PythonModelExpr
}

// PythonModelAnnotations is one function scope's annotated parameters that a
// query chain of the scope, or of a scope nested in it, names.
type PythonModelAnnotations struct {
	Scope int
	// Parameters maps a parameter name to its reduced annotation.
	Parameters map[string]PythonModelExpr
}

// PythonModelSite is one X1 mutation site or U5 DDL hook.
type PythonModelSite struct {
	// Kind is one of append_column, append_constraint, append_foreign_key,
	// set_add (indexes/constraints/foreign_keys .add), attribute_assign,
	// constraint_call or ddl_hook.
	Kind string
	Line int
	// Scope is the PythonFacts.Scopes index, for resolving local receivers.
	Scope int `json:",omitempty"`
	// Receiver is the receiver, assignment target or event target (reduced).
	Receiver PythonModelExpr
	// Args holds constraint_call arguments, the ddl_hook event name, or the
	// positional arguments of an append or set-add call reduced one level
	// (the constraint's callee decides what the site may change).
	Args []PythonModelExpr `json:",omitempty"`
	// Keywords holds the keyword arguments of an append or set-add call
	// (append_column's replace_existing may replace a defined column).
	Keywords []PythonModelKeyword `json:",omitempty"`
}

// PythonModelClass is a class header (gate G2) and, under gate G3, its body.
type PythonModelClass struct {
	Name string
	// Identity is the class node's identity, as the Python extractor gives it.
	Identity string `json:",omitempty"`
	// Scope is the PythonFacts.Scopes index of the enclosing scope.
	Scope         int `json:",omitempty"`
	Line, EndLine int
	// Conditional marks a definition inside if/try/for/while/with/match or a
	// function: such a class may not exist, so it is never claimed.
	Conditional     bool                 `json:",omitempty"`
	Bases           []PythonModelExpr    `json:",omitempty"`
	Keywords        []PythonModelKeyword `json:",omitempty"`
	Decorators      []PythonModelExpr    `json:",omitempty"`
	MembersCaptured bool
	Members         []PythonModelMember `json:",omitempty"`
}

// PythonModelMember is one class-body statement. Unread statements keep their
// kind and line so a view can show "partial" rather than an absence.
type PythonModelMember struct {
	// Kind is one of annotated, assign, method, class or other.
	Kind string
	// Name is empty for kind other.
	Name string `json:",omitempty"`
	Line int    `json:",omitempty"`
	// Annotation is set for annotated members only.
	Annotation *PythonModelExpr `json:",omitempty"`
	// Value is the assigned value of annotated (optional) and assign members;
	// (version 3) the returned expression of a declared_attr method whose
	// body is a single return statement, and the condition of an if member
	// without elif/else when it is a name or dotted name.
	Value *PythonModelExpr `json:",omitempty"`
	// Decorators is set for methods only.
	Decorators []PythonModelExpr `json:",omitempty"`
	// Members is set for a nested class Config only (row M9).
	Members []PythonModelMember `json:",omitempty"`
	// Detail is the statement kind of an other member (if_statement, ...).
	Detail string `json:",omitempty"`
}

// PythonModelExpr is a reduced expression: literals decoded, calls with their
// dotted callee and reduced arguments, everything else kind other.
type PythonModelExpr struct {
	// Kind is one of name, literal, call, subscript, union, tuple, list,
	// dict, lambda or other.
	Kind string
	// Name is the dotted name (name), the dotted callee (call) or the
	// subscript base (subscript).
	Name string `json:",omitempty"`
	// Literal is the decoded value of a literal.
	Literal string `json:",omitempty"`
	// LitKind is one of str, int, float, bool, none, ellipsis or bytes.
	LitKind  string               `json:",omitempty"`
	Args     []PythonModelExpr    `json:",omitempty"`
	Keywords []PythonModelKeyword `json:",omitempty"`
	// Keys holds dict keys; Args holds the values.
	Keys []PythonModelExpr `json:",omitempty"`
	// Text is the compacted source of annotations and type expressions only.
	Text string `json:",omitempty"`
	// Object is set on a query chain link (PythonModelQuery) only: the
	// reduced expression the method Name is called on when it is not a
	// dotted name (select(M).join(N) is call join with Object call select).
	Object *PythonModelExpr `json:",omitempty"`
}

// PythonModelKeyword is a call or class keyword; Name is empty for **splat.
type PythonModelKeyword struct {
	Name  string `json:",omitempty"`
	Value PythonModelExpr
}

var (
	pythonModelMemberKinds = map[string]bool{"annotated": true, "assign": true, "method": true, "class": true, "other": true}
	pythonModelExprKinds   = map[string]bool{"name": true, "literal": true, "call": true, "subscript": true, "union": true, "tuple": true, "list": true, "dict": true, "lambda": true, "other": true}
	pythonModelLitKinds    = map[string]bool{"str": true, "int": true, "float": true, "bool": true, "none": true, "ellipsis": true, "bytes": true}
	pythonModelSiteKinds   = map[string]bool{"append_column": true, "append_constraint": true, "append_foreign_key": true, "set_add": true, "attribute_assign": true, "constraint_call": true, "ddl_hook": true}
)

// Valid accepts an absent payload (a file outside gate G1) or a structurally
// complete payload of the current version. Older or damaged payloads are a
// cache miss, so the file is re-extracted instead of trusted.
func (m *PythonModels) Valid() bool {
	if m == nil {
		return true
	}
	if m.Version != PythonModelsVersion {
		return false
	}
	for _, c := range m.Classes {
		if c.Name == "" || c.Line <= 0 || c.EndLine < c.Line || c.Scope < 0 || !c.MembersCaptured && len(c.Members) > 0 {
			return false
		}
		if !validModelExprs(c.Bases) || !validModelExprs(c.Decorators) || !validModelKeywords(c.Keywords) || !validModelMembers(c.Members) {
			return false
		}
	}
	for _, line := range m.CoreTables {
		if line <= 0 {
			return false
		}
	}
	for _, t := range m.Tables {
		if t.Line <= 0 || t.Scope < 0 || t.Call.Kind != "call" || !t.Call.valid() {
			return false
		}
	}
	for _, s := range m.Sites {
		if !pythonModelSiteKinds[s.Kind] || s.Line <= 0 || s.Scope < 0 || !s.Receiver.valid() || !validModelExprs(s.Args) || !validModelKeywords(s.Keywords) {
			return false
		}
	}
	for _, q := range m.Queries {
		if q.Span.StartLine <= 0 || q.Span.EndLine < q.Span.StartLine || q.Scope < 0 || q.Owner == "" || q.Expression.Kind != "call" || !q.Expression.valid() {
			return false
		}
	}
	for i, a := range m.Annotations {
		if a.Scope < 0 || len(a.Parameters) == 0 || i > 0 && m.Annotations[i-1].Scope >= a.Scope {
			return false
		}
		for name, e := range a.Parameters {
			if name == "" || !e.valid() {
				return false
			}
		}
	}
	return true
}

// ModelsValid also checks that every scope index of the model payload names
// a cached scope, because link-time resolution indexes Scopes with it.
func (p *PythonFacts) ModelsValid() bool {
	if p == nil || p.Models == nil {
		return true
	}
	if !p.Models.Valid() {
		return false
	}
	for _, c := range p.Models.Classes {
		if c.Scope >= len(p.Scopes) {
			return false
		}
	}
	for _, s := range p.Models.Sites {
		if s.Scope >= len(p.Scopes) {
			return false
		}
	}
	for _, t := range p.Models.Tables {
		if t.Scope >= len(p.Scopes) {
			return false
		}
	}
	for _, q := range p.Models.Queries {
		if q.Scope >= len(p.Scopes) {
			return false
		}
	}
	for _, a := range p.Models.Annotations {
		if a.Scope >= len(p.Scopes) {
			return false
		}
	}
	return true
}

func validModelMembers(members []PythonModelMember) bool {
	for _, m := range members {
		if !pythonModelMemberKinds[m.Kind] || m.Kind != "other" && m.Name == "" || m.Kind != "class" && len(m.Members) > 0 {
			return false
		}
		if m.Annotation != nil && (m.Kind != "annotated" || !m.Annotation.valid()) {
			return false
		}
		// Version 3: a method's Value is a declared_attr return, an other
		// member's Value an if condition.
		if m.Value != nil && !m.Value.valid() {
			return false
		}
		if len(m.Decorators) > 0 && m.Kind != "method" || !validModelExprs(m.Decorators) || !validModelMembers(m.Members) {
			return false
		}
	}
	return true
}

func validModelExprs(exprs []PythonModelExpr) bool {
	for _, e := range exprs {
		if !e.valid() {
			return false
		}
	}
	return true
}

func validModelKeywords(keywords []PythonModelKeyword) bool {
	for _, k := range keywords {
		if !k.Value.valid() {
			return false
		}
	}
	return true
}

func (e PythonModelExpr) valid() bool {
	if !pythonModelExprKinds[e.Kind] || e.LitKind != "" && (e.Kind != "literal" || !pythonModelLitKinds[e.LitKind]) || e.Kind == "literal" && e.LitKind == "" {
		return false
	}
	if e.Object != nil && (e.Kind != "call" || !e.Object.valid()) {
		return false
	}
	return validModelExprs(e.Args) && validModelExprs(e.Keys) && validModelKeywords(e.Keywords)
}
