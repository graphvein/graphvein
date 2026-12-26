package facts

// PythonAlembicVersion identifies the Alembic revision payload shape (T101,
// ADR 0111). Readers treat any other version as a cache miss, so a shape
// change never reuses stale syntax.
const PythonAlembicVersion = 7

// PythonAlembic is the Alembic syntax of a file with an absolute import of
// alembic (gate AG of docs/extract/schema-alembic.md): the module-level
// revision bindings, the module-level upgrade() body as reduced statements
// and the context.configure(...) calls of an environment script. It is
// syntax, never a claim: whether the file is a revision of a discovered set,
// which revision follows which and what an operation does to the schema are
// decided at link time under the claim contract (rows AL-*). Files outside
// the gate carry no payload, so their cached facts do not change.
type PythonAlembic struct {
	Version int
	// Bindings are the module-level assignments to revision, down_revision,
	// branch_labels and depends_on, in source order (a name bound twice
	// appears twice; the reader decides).
	Bindings []PythonAlembicBinding `json:",omitempty"`
	// Upgrades are the module-level def upgrade(...) definitions, in source
	// order (Python keeps the last; more than one is kept so the reader can
	// say so).
	Upgrades []PythonAlembicFunc `json:",omitempty"`
	// Configures are the calls whose dotted callee ends in
	// context.configure, anywhere in the file (the literal options of an
	// environment script, assumption AL-V4).
	Configures []PythonAlembicCall `json:",omitempty"`
	// ConfigureRefs are the lines that reach alembic.context's configure
	// in another way (version 7): an import of it, a reference that is not
	// a call Configures holds, or the context module used as a value.
	ConfigureRefs []int `json:",omitempty"`
	// Helpers are the module-level functions of gate AH (version 3): short
	// unconditional definitions whose body reads a SQLAlchemy inspector, the
	// candidates for a guard helper a revision calls (row AL-C2). A file
	// outside gate AG carries a payload with Helpers only.
	Helpers []PythonAlembicHelper `json:",omitempty"`
	// Constants are the module-level assignments of one name (other than
	// the revision names) to a list or tuple, reduced (version 4): the
	// literal sequences a `for` loop of upgrade() may iterate (row AL-C5).
	Constants []PythonAlembicBinding `json:",omitempty"`
	// Functions are the module-level function definitions of a gate AG
	// file other than upgrade and downgrade (gate AI, version 4): their
	// parameters and reduced bodies, the revision module's own helpers
	// an upgrade() body may call (row AL-C6).
	Functions []PythonAlembicHelper `json:",omitempty"`
	// Module are the module-level statements of a gate AG file, other than
	// imports, that run a call, write an attribute or a subscript, delete a
	// name or match (version 6): what may change a module name before
	// upgrade() runs. A def or class is kind other with the calls its
	// statement runs (decorators, defaults, a class body) as Value.
	Module []PythonAlembicStmt `json:",omitempty"`
	// Dynamic are the places of a gate AG file that name a way to rebind a
	// module's names without a binding statement, and the global
	// declarations (version 6).
	Dynamic []PythonAlembicDynamic `json:",omitempty"`
}

// PythonAlembicDynamic is one place that may rebind module names: What is
// globals, vars, locals, setattr, delattr, exec, eval, sys.modules,
// __globals__, __dict__, __code__, __setattr__ or global (Name the declared
// name), Function the
// module-level function that holds it ("" for module code).
type PythonAlembicDynamic struct {
	Line     int
	What     string
	Name     string `json:",omitempty"`
	Function string `json:",omitempty"`
}

// PythonAlembicHelper is one module-level function of gate AH or AI,
// reduced.
type PythonAlembicHelper struct {
	Name          string
	Line, EndLine int
	// Async, Decorated and Conditional mark an async def, a decorated
	// definition and one inside a compound statement (gate AI, version 4).
	Async       bool `json:",omitempty"`
	Decorated   bool `json:",omitempty"`
	Conditional bool `json:",omitempty"`
	// Params are the parameter names in order; a parameter with a default,
	// a star or another form is "?" (the reader refuses the helper).
	Params []string `json:",omitempty"`
	// ParamNames spells every parameter (version 5): "name", "name=" with
	// a default, "*" (a bare star), "/", "*name", "**name", or "?"; a
	// parameter after a star is keyword-only.
	ParamNames []string            `json:",omitempty"`
	Body       []PythonAlembicStmt `json:",omitempty"`
}

// PythonAlembicClause is one clause of a try statement after its body
// (version 3): except (Test is the exception expression's text), else or
// finally, with its statements.
type PythonAlembicClause struct {
	Kind string
	Test string              `json:",omitempty"`
	Body []PythonAlembicStmt `json:",omitempty"`
}

// PythonAlembicBinding is one module-level assignment of a revision name.
type PythonAlembicBinding struct {
	Name string
	Line int
	// Conditional marks an assignment inside if/try/for/while/with/match:
	// the binding may not run, so the reader never trusts it.
	Conditional bool `json:",omitempty"`
	// Annotated marks `name: T = value`.
	Annotated bool `json:",omitempty"`
	Value     PythonModelExpr
}

// PythonAlembicFunc is one module-level upgrade() definition.
type PythonAlembicFunc struct {
	Line, EndLine int
	// Async marks `async def`.
	Async bool `json:",omitempty"`
	// Conditional marks a definition inside a compound statement.
	Conditional bool `json:",omitempty"`
	// Parameters is the number of parameters written.
	Parameters int `json:",omitempty"`
	// Decorated marks a decorated definition.
	Decorated bool                `json:",omitempty"`
	Body      []PythonAlembicStmt `json:",omitempty"`
}

// PythonAlembicStmt is one statement of an upgrade() body, reduced. Kinds:
//
//   - call: an expression statement whose value is a call (Call), awaited or not;
//   - assign: `target = value` with a single name target (Target, Value;
//     Call is set too when the value is a call; Test is the value's
//     compacted text when it reduces to other, version 2, or to a call,
//     version 4);
//   - with: a with statement with one item (Call is its context expression
//     when it is a call, Test its compacted text (version 2), Target its
//     as-name), Body its block;
//   - if: Test is the compacted condition text; Body the if block, Else
//     the elif/else chain as nested statements (an elif is an if statement);
//   - for, while, try: Body is the first block, Else every other block
//     (else, except, finally) in source order, flattened; a try also
//     keeps its clauses apart in Clauses (version 3); a for keeps its
//     target's compacted text in Target and its iterable reduced in Value
//     (version 4);
//   - return: Test is the returned expression's compacted text (version 3),
//     Value the expression reduced and Call it when it is a call (version 7);
//   - pass, docstring: no content;
//   - other: any other statement, Detail its grammar kind.
type PythonAlembicStmt struct {
	Kind          string
	Line, EndLine int
	Call          *PythonModelExpr    `json:",omitempty"`
	Target        string              `json:",omitempty"`
	Value         *PythonModelExpr    `json:",omitempty"`
	Test          string              `json:",omitempty"`
	Detail        string              `json:",omitempty"`
	Body          []PythonAlembicStmt `json:",omitempty"`
	Else          []PythonAlembicStmt `json:",omitempty"`
	// Clauses are a try statement's except, else and finally clauses in
	// source order (version 3).
	Clauses []PythonAlembicClause `json:",omitempty"`
	// Truncated marks a statement whose nested blocks were cut at the depth
	// bound: the reader treats it as unread.
	Truncated bool `json:",omitempty"`
	// Binds are the names the statement itself binds besides a simple
	// Target (version 6): walrus, tuple, starred and chained targets, for
	// and as-names (an except clause's on its try), imports, a nested def
	// or class, match captures, del, global and nonlocal names. A nested
	// block's statements carry their own.
	Binds []string `json:",omitempty"`
	// Writes are the attribute and subscript targets the statement writes
	// or deletes, as written (version 6).
	Writes []string `json:",omitempty"`
}

// PythonAlembicCall is a reduced call with its line.
type PythonAlembicCall struct {
	Line int
	Call PythonModelExpr
}

var pythonAlembicStmtKinds = map[string]bool{"call": true, "assign": true, "with": true, "if": true, "for": true, "while": true, "try": true, "pass": true, "docstring": true, "return": true, "other": true}

// Valid accepts an absent payload or a structurally complete payload of the
// current version; anything else is a cache miss.
func (a *PythonAlembic) Valid() bool {
	if a == nil {
		return true
	}
	if a.Version != PythonAlembicVersion {
		return false
	}
	for _, b := range a.Bindings {
		if b.Name == "" || b.Line <= 0 || !b.Value.valid() {
			return false
		}
	}
	for _, u := range a.Upgrades {
		if u.Line <= 0 || u.EndLine < u.Line || !validAlembicStmts(u.Body) {
			return false
		}
	}
	for _, c := range a.Configures {
		if c.Line <= 0 || c.Call.Kind != "call" || !c.Call.valid() {
			return false
		}
	}
	for _, list := range [][]PythonAlembicHelper{a.Helpers, a.Functions} {
		for _, h := range list {
			if h.Name == "" || h.Line <= 0 || h.EndLine < h.Line || !validAlembicStmts(h.Body) {
				return false
			}
		}
	}
	if !validAlembicStmts(a.Module) {
		return false
	}
	for _, d := range a.Dynamic {
		if d.Line <= 0 || d.What == "" {
			return false
		}
	}
	for _, b := range a.Constants {
		if b.Name == "" || b.Line <= 0 || !b.Value.valid() {
			return false
		}
	}
	return true
}

func validAlembicStmts(list []PythonAlembicStmt) bool {
	for _, s := range list {
		if !pythonAlembicStmtKinds[s.Kind] || s.Line <= 0 || s.EndLine < s.Line {
			return false
		}
		if s.Call != nil && (s.Call.Kind != "call" || !s.Call.valid()) || s.Value != nil && !s.Value.valid() {
			return false
		}
		if !validAlembicStmts(s.Body) || !validAlembicStmts(s.Else) {
			return false
		}
		for _, c := range s.Clauses {
			if c.Kind != "except" && c.Kind != "else" && c.Kind != "finally" || !validAlembicStmts(c.Body) {
				return false
			}
		}
	}
	return true
}

// AlembicValid reports whether the file's Alembic payload can be trusted.
func (p *PythonFacts) AlembicValid() bool {
	return p == nil || p.Alembic.Valid()
}
