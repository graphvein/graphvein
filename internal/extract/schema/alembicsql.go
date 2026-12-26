package schema

import (
	"regexp"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

// This file reads the literal SQL forms of row AL-O11 (T101 unit ALD, ADR
// 0111 Revision 3): statements the SQL front end recognises exactly whose
// effect cannot touch a record the pass claims (a table, its columns, keys
// and indexes), and the code-running rule that follows from functions and
// triggers a set defines.

// alembicNoEffectForms are the statement forms of row AL-O11, each with the
// Postgres 17 grammar production it was audited against and what that
// production can change (TestAlembicNoEffectAudit keeps this list and the
// contract page 1:1). None can add, drop, rename or alter a table, column,
// key or index; a sequence's OWNED BY (a dependency a later drop follows)
// and ALTER TABLE ... SET DEFAULT are not in the list.
var alembicNoEffectForms = []struct {
	Form, Production, Changes string
}{
	{"CREATE SEQUENCE", "CreateSeqStmt", "a sequence relation and its parameters"},
	{"CREATE [OR REPLACE] FUNCTION", "CreateFunctionStmt", "a function (not run when created)"},
	{"CREATE [OR REPLACE] PROCEDURE", "CreateFunctionStmt", "a procedure (not run when created)"},
	{"CREATE [OR REPLACE] [CONSTRAINT] TRIGGER", "CreateTrigStmt", "a trigger (runs on later data statements)"},
	{"ALTER TABLE SET (...)", "AlterTableStmt: SET reloptions", "storage parameters"},
	{"ALTER TABLE RESET (...)", "AlterTableStmt: RESET reloptions", "storage parameters"},
	{"COMMENT ON", "CommentStmt", "a comment"},
	{"GRANT", "GrantStmt, GrantRoleStmt", "privileges"},
	{"REVOKE", "RevokeStmt, RevokeRoleStmt", "privileges"},
}

// noEffectDDL applies row AL-O11 to one statement: it reports whether the
// statement is one of alembicNoEffectForms as the SQL front end recognises
// it (class no effect, read without an error) and records the functions and
// triggers it defines. False leaves the statement to AL-O8.
func (r *alembicRun) noEffectDDL(st statement, src []byte) bool {
	toks := st.tokens
	c := &cursor{toks: toks, src: src}
	if c.peekKw("alter", "table") {
		t := storageParamsTable(r, toks)
		if t == nil {
			return false
		}
		r.alter(t)
		return true
	}
	a := analyze(st, src, r.functions, false)
	if a.class != classNoEffect || a.notProven != "" || a.mayFail != "" || a.reason != "" {
		return false
	}
	switch {
	case c.peekKw("comment", "on"), c.peekKw("grant"), c.peekKw("revoke"):
		return true
	case c.peekKw("create", "sequence"):
		seq := a.sequence
		if seq == nil || seq.unread != "" || len(a.relations) != 1 {
			return false
		}
		for _, o := range seq.options {
			if o.name == "owned_by" || o.bad != "" {
				return false
			}
		}
		name := a.relations[0].q.name
		for _, t := range r.tables {
			if strings.EqualFold(t.q.name, name) {
				return false
			}
		}
		// A sequence is a relation, not a table: a guard on its name is
		// not decided (on some dialects a sequence lists as a table).
		r.views[name] = true
		return true
	case a.function != nil && (c.peekKw("create", "function") || c.peekKw("create", "procedure") || c.peekKw("create", "or", "replace", "function") || c.peekKw("create", "or", "replace", "procedure")):
		r.definesRoutine(toks, src)
		return true
	case a.trigger && (c.peekKw("create", "trigger") || c.peekKw("create", "constraint", "trigger") || c.peekKw("create", "or", "replace", "trigger") || c.peekKw("create", "or", "replace", "constraint", "trigger")):
		r.definesTrigger(toks)
		return true
	}
	return false
}

// definesRoutine records a function or procedure the set created, from a
// CREATE [OR REPLACE] FUNCTION/PROCEDURE statement: its body is read as the
// SQL front end reads routine bodies (codeeffects.go, P12); a body proven
// to run no DDL changes no schema when it runs. Any other body may, so from
// here on a data statement may change the schema (definesCode).
func (r *alembicRun) definesRoutine(toks []token, src []byte) {
	name, b := routineBodyOf(toks, src)
	proven := false
	if b != nil {
		sc := scanBody(b)
		proven = sc.unbounded == "" && len(sc.ddl) == 0
	}
	if r.functions == nil {
		r.functions = map[string]bool{}
	}
	name = strings.ToLower(name)
	if old, ok := r.functions[name]; ok && !old {
		// An earlier definition of the name that was not proven stays
		// possible (an overload).
		proven = false
	}
	r.functions[name] = proven
	if !proven {
		r.definesCode = true
	}
}

// definesTrigger records a trigger the set created: it runs its function on
// later data statements. A trigger whose EXECUTE FUNCTION/PROCEDURE names a
// function the set defined with a proven body runs no DDL; any other
// trigger may (definesCode).
func (r *alembicRun) definesTrigger(toks []token) {
	fn := ""
	for i := 0; i+2 < len(toks); i++ {
		if toks[i].kind == tokIdent && toks[i].value == "execute" && toks[i+1].kind == tokIdent && (toks[i+1].value == "function" || toks[i+1].value == "procedure") {
			j := i + 2
			if j+2 < len(toks) && toks[j+1].kind == tokPunct && toks[j+1].value == "." {
				j += 2
			}
			if toks[j].kind == tokIdent || toks[j].kind == tokQuoted {
				fn = strings.ToLower(toks[j].value)
			}
		}
	}
	if proven, ok := r.functions[fn]; fn == "" || !ok || !proven {
		r.definesCode = true
	}
}

// storageParamsTable reads ALTER TABLE [IF EXISTS] [ONLY] <t> [*] followed
// by one or more comma-separated SET ( ... ) / RESET ( ... ) actions whose
// lists are reloptions (gram.y reloption_list: name[.name] [= value]). It
// returns the held table it names, or nil for any other text.
func storageParamsTable(r *alembicRun, toks []token) *table {
	c := &cursor{toks: toks}
	if !c.acceptKw("alter", "table") {
		return nil
	}
	c.acceptKw("if", "exists")
	c.acceptKw("only")
	at := c.i
	if c.done() || c.tok().kind != tokIdent && c.tok().kind != tokQuoted {
		return nil
	}
	c.i++
	if !c.done() && c.tok().kind == tokPunct && c.tok().value == "." {
		return nil
	}
	if !c.done() && c.tok().kind == tokOp && c.tok().value == "*" {
		c.i++
	}
	actions := 0
	for {
		if !c.acceptKw("set") && !c.acceptKw("reset") {
			return nil
		}
		reset := c.toks[c.i-1].value == "reset"
		if !c.acceptPunct("(") || !reloptions(c, reset) {
			return nil
		}
		actions++
		if c.done() {
			break
		}
		if !c.acceptPunct(",") {
			return nil
		}
	}
	if actions == 0 {
		return nil
	}
	return r.namedTable(toks, at)
}

// reloptions reads a reloption list after its "(" up to and including the
// closing ")": name[.name] [= value] (RESET takes names only).
func reloptions(c *cursor, reset bool) bool {
	for {
		if c.done() || c.tok().kind != tokIdent {
			return false
		}
		c.i++
		if c.acceptPunct(".") {
			if c.done() || c.tok().kind != tokIdent {
				return false
			}
			c.i++
		}
		if !c.done() && c.tok().kind == tokOp && c.tok().value == "=" {
			if reset {
				return false
			}
			c.i++
			if !c.done() && c.tok().kind == tokOp && (c.tok().value == "-" || c.tok().value == "+") {
				c.i++
			}
			if c.done() {
				return false
			}
			switch c.tok().kind {
			case tokIdent, tokNumber, tokString:
				c.i++
			default:
				return false
			}
		}
		switch {
		case c.acceptPunct(")"):
			return true
		case c.acceptPunct(","):
		default:
			return false
		}
	}
}

// runsDefined reports a literal string anywhere in an operation's arguments
// that calls a function the set defined (an identifier followed by "("):
// the operation may run it on existing rows (a default added with a column,
// a check or an index expression), and the function may change the schema
// (Revision 2 G5 of the SQL front end).
func (r *alembicRun) runsDefined(e facts.PythonModelExpr) string {
	if len(r.functions) == 0 {
		return ""
	}
	if e.Kind == "literal" && e.LitKind == "str" {
		for _, m := range sqlCallSite.FindAllStringSubmatch(e.Literal, -1) {
			name := strings.ToLower(m[1])
			if i := strings.LastIndex(name, "."); i >= 0 {
				name = name[i+1:]
			}
			if proven, ok := r.functions[name]; ok && !proven {
				return name
			}
		}
		return ""
	}
	for _, a := range e.Args {
		if n := r.runsDefined(a); n != "" {
			return n
		}
	}
	for _, k := range e.Keywords {
		if n := r.runsDefined(k.Value); n != "" {
			return n
		}
	}
	return ""
}

var sqlCallSite = regexp.MustCompile(`([A-Za-z_][A-Za-z0-9_$."]*)\s*\(`)
