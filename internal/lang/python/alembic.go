package python

import (
	"maps"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// This file captures the Alembic revision syntax (T101, ADR 0111): the
// module-level revision bindings, the module-level upgrade() bodies and the
// context.configure(...) calls of an environment script. It records syntax
// only; the claim contract in docs/extract/schema-alembic.md decides at link
// time what any of it means.

const (
	// alembicValueDepth bounds reduced operation arguments: enough for
	// op.create_table("t", sa.Column("c", sa.String(64), sa.ForeignKey("o.id", ondelete="CASCADE"))).
	alembicValueDepth = 6
	// alembicBlockDepth bounds nested blocks inside upgrade(); deeper blocks
	// are marked Truncated and read as unread.
	alembicBlockDepth = 8
)

// alembicRevisionNames are the module-level names Alembic reads from a
// revision module (alembic/script/base.py, Script._from_path and
// Script.__init__ at 1.18.5, 1.19.2 and 1.20.1).
var alembicRevisionNames = setOf("revision", "down_revision", "branch_labels", "depends_on")

// alembicGate reports gate AG: an absolute import whose module's first
// dotted segment is alembic. Relative imports never pass.
func alembicGate(imports []facts.Import) bool {
	for _, imp := range imports {
		if !strings.HasPrefix(imp.Module, ".") && strings.SplitN(imp.Module, ".", 2)[0] == "alembic" {
			return true
		}
	}
	return false
}

// captureAlembic returns the file's Alembic payload, or nil outside gate
// AG: an alembic import, or a module-level binding of down_revision (a
// merge revision needs no import, and every revision binds the name: Alembic
// reads module.down_revision in Script.__init__).
func captureAlembic(root *parse.Node, imports []facts.Import) *facts.PythonAlembic {
	if root == nil {
		return nil
	}
	out := &facts.PythonAlembic{Version: facts.PythonAlembicVersion}
	moduleLevel(out, root.Children, false)
	bindsDown := false
	for _, b := range out.Bindings {
		bindsDown = bindsDown || b.Name == "down_revision"
	}
	if !bindsDown && !alembicGate(imports) {
		if len(out.Helpers) == 0 || !importsFirst(imports, "sqlalchemy") {
			return nil
		}
		// Gate AI and the constants belong to gate AG files only.
		// Gate AH only: the guard helpers of a module a revision may call.
		return &facts.PythonAlembic{Version: facts.PythonAlembicVersion, Helpers: out.Helpers}
	}
	configures(out, root, imports)
	configureRefs(out, root, imports)
	alembicModule(out, root)
	return out
}

// importsFirst reports an absolute import whose first dotted segment is
// name.
func importsFirst(imports []facts.Import, name string) bool {
	for _, imp := range imports {
		if !strings.HasPrefix(imp.Module, ".") && strings.SplitN(imp.Module, ".", 2)[0] == name {
			return true
		}
	}
	return false
}

// alembicHelperMax bounds a gate AH helper's statements after its
// docstring: the closed forms the reader knows have at most two.
const alembicHelperMax = 3

// alembicHelper returns the gate AH reduction of a module-level function
// definition, or false: an unconditional, undecorated, synchronous def
// other than upgrade and downgrade whose body, after a docstring, is one to
// three assignments and returns ending in a return, and whose text names a
// SQLAlchemy inspector read (inspect, get_table_names, get_columns,
// has_table). Syntax only: the reader decides which helpers are the closed
// forms of row AL-C2.
func alembicHelper(def *parse.Node) (facts.PythonAlembicHelper, bool) {
	name := facts.Text(def.Fields["name"])
	if name == "upgrade" || name == "downgrade" || hasToken(def, "async") {
		return facts.PythonAlembicHelper{}, false
	}
	body := def.Fields["body"]
	if body == nil {
		return facts.PythonAlembicHelper{}, false
	}
	stmts := nonComments(body.Children)
	if len(stmts) > 0 && stmts[0].Kind == "expression_statement" {
		if kids := nonComments(stmts[0].Children); len(kids) == 1 && kids[0].Kind == "string" {
			stmts = stmts[1:]
		}
	}
	if len(stmts) == 0 || len(stmts) > alembicHelperMax || stmts[len(stmts)-1].Kind != "return_statement" {
		return facts.PythonAlembicHelper{}, false
	}
	for _, st := range stmts {
		if st.Kind != "return_statement" && st.Kind != "expression_statement" {
			return facts.PythonAlembicHelper{}, false
		}
	}
	text := facts.Text(body)
	if !strings.Contains(text, "inspect") && !strings.Contains(text, "get_table_names") && !strings.Contains(text, "get_columns") && !strings.Contains(text, "has_table") {
		return facts.PythonAlembicHelper{}, false
	}
	h := facts.PythonAlembicHelper{Name: name, Line: int(def.Row) + 1, EndLine: int(def.EndRow) + 1, Params: alembicParams(def), ParamNames: alembicParamNames(def)}
	for _, st := range stmts {
		h.Body = append(h.Body, alembicStatement(st, 0, false))
	}
	return h, true
}

// alembicParams lists a definition's parameter names in order; a parameter
// with a default, a star, a keyword-only marker or another form is "?".
func alembicParams(def *parse.Node) []string {
	var out []string
	if params := def.Fields["parameters"]; params != nil {
		for _, p := range nonComments(params.Children) {
			switch {
			case p.Kind == "identifier":
				out = append(out, p.Text)
			case p.Kind == "typed_parameter" && len(nonComments(p.Children)) > 0 && nonComments(p.Children)[0].Kind == "identifier":
				out = append(out, nonComments(p.Children)[0].Text)
			default:
				out = append(out, "?")
			}
		}
	}
	return out
}

// alembicFunction is the gate AI reduction of a module-level function
// definition of a gate AG file (version 4): its name, parameters and body.
// Syntax only: the reader decides whether a call of it is read (row
// AL-C6).
func alembicFunction(s, def *parse.Node, decorated, conditional bool) facts.PythonAlembicHelper {
	return facts.PythonAlembicHelper{
		Name: facts.Text(def.Fields["name"]), Line: int(s.Row) + 1, EndLine: int(s.EndRow) + 1,
		Async: hasToken(def, "async"), Decorated: decorated, Conditional: conditional,
		Params: alembicParams(def), ParamNames: alembicParamNames(def), Body: alembicBlock(def.Fields["body"], 0),
	}
}

// moduleLevel records the revision bindings and upgrade() definitions of a
// module's statements; conditional is true inside a compound statement.
func moduleLevel(out *facts.PythonAlembic, statements []*parse.Node, conditional bool) {
	for _, s := range statements {
		switch s.Kind {
		case "expression_statement":
			for _, a := range s.Children {
				if a.Kind != "assignment" {
					continue
				}
				left := unwrapModel(a.Fields["left"])
				if left == nil || left.Kind != "identifier" || a.Fields["right"] == nil {
					continue
				}
				if !alembicRevisionNames[left.Text] {
					// A list or tuple constant (version 4, row AL-C5), or an
					// f-string (version 5, row AL-K4).
					if v := reduceModelWith(a.Fields["right"], 0, alembicValueDepth, true); v.Kind == "list" || v.Kind == "tuple" || v.Kind == "fstring" {
						out.Constants = append(out.Constants, facts.PythonAlembicBinding{Name: left.Text, Line: int(s.Row) + 1, Conditional: conditional, Annotated: a.Fields["type"] != nil, Value: v})
					}
					continue
				}
				out.Bindings = append(out.Bindings, facts.PythonAlembicBinding{
					Name: left.Text, Line: int(s.Row) + 1, Conditional: conditional, Annotated: a.Fields["type"] != nil,
					Value: reduceModelWith(a.Fields["right"], 0, alembicValueDepth, true),
				})
			}
		case "function_definition", "decorated_definition":
			def, decorated := s, false
			if s.Kind == "decorated_definition" {
				def, decorated = s.Fields["definition"], true
			}
			if def == nil || def.Kind != "function_definition" {
				continue
			}
			if name := facts.Text(def.Fields["name"]); name != "upgrade" {
				if !conditional && !decorated {
					if h, ok := alembicHelper(def); ok {
						out.Helpers = append(out.Helpers, h)
					}
				}
				if name != "downgrade" {
					out.Functions = append(out.Functions, alembicFunction(s, def, decorated, conditional))
				}
				continue
			}
			f := facts.PythonAlembicFunc{Line: int(s.Row) + 1, EndLine: int(s.EndRow) + 1, Async: hasToken(def, "async"), Conditional: conditional, Decorated: decorated}
			if params := def.Fields["parameters"]; params != nil {
				f.Parameters = len(nonComments(params.Children))
			}
			f.Body = alembicBlock(def.Fields["body"], 0)
			out.Upgrades = append(out.Upgrades, f)
		case "if_statement", "for_statement", "while_statement", "try_statement", "with_statement", "match_statement":
			moduleLevel(out, nestedStatements(s), true)
		}
	}
}

// nestedStatements lists the statements of every block of a compound
// statement, in source order.
func nestedStatements(n *parse.Node) []*parse.Node {
	var out []*parse.Node
	var walk func(*parse.Node)
	walk = func(c *parse.Node) {
		if c == nil {
			return
		}
		if c.Kind == "block" {
			out = append(out, nonComments(c.Children)...)
			return
		}
		for _, ch := range c.Children {
			walk(ch)
		}
	}
	for _, ch := range n.Children {
		walk(ch)
	}
	return out
}

// alembicBlock reduces the statements of a block.
func alembicBlock(block *parse.Node, depth int) []facts.PythonAlembicStmt {
	if block == nil {
		return nil
	}
	var out []facts.PythonAlembicStmt
	for i, s := range nonComments(block.Children) {
		out = append(out, alembicStatement(s, depth, i == 0))
	}
	return out
}

// alembicStatement reduces one statement and records the names it binds and
// the attributes and subscripts it writes (version 6).
func alembicStatement(s *parse.Node, depth int, first bool) facts.PythonAlembicStmt {
	st := alembicStatementForm(s, depth, first)
	binds, writes := alembicBindings(s, st.Kind != "other" || st.Detail == "tuple_assignment" || st.Detail == "augmented_assignment")
	seen := map[string]bool{}
	if st.Kind == "assign" {
		seen[st.Target] = true
	}
	for _, n := range binds {
		if !seen[n] {
			seen[n] = true
			st.Binds = append(st.Binds, n)
		}
	}
	st.Writes = writes
	return st
}

func alembicStatementForm(s *parse.Node, depth int, first bool) facts.PythonAlembicStmt {
	st := facts.PythonAlembicStmt{Line: int(s.Row) + 1, EndLine: int(s.EndRow) + 1}
	nested := func(n *parse.Node) []facts.PythonAlembicStmt {
		if depth+1 >= alembicBlockDepth {
			st.Truncated = true
			return nil
		}
		return alembicBlock(n, depth+1)
	}
	switch s.Kind {
	case "pass_statement":
		st.Kind = "pass"
		return st
	case "expression_statement":
		kids := nonComments(s.Children)
		if len(kids) != 1 {
			break
		}
		e := kids[0]
		if e.Kind == "string" && first {
			st.Kind = "docstring"
			return st
		}
		if e.Kind == "assignment" || e.Kind == "augmented_assignment" {
			left := unwrapModel(e.Fields["left"])
			right := e.Fields["right"]
			if left != nil && right != nil && (e.Kind == "augmented_assignment" || left.Kind != "identifier") {
				// A tuple target or an augmented assignment (version 5):
				// kind other with the target's text and the reduced value.
				value := reduceModelWith(right, 0, alembicValueDepth, true)
				st.Kind, st.Detail, st.Target, st.Value = "other", e.Kind, collapseSpace(left.Text), &value
				if e.Kind == "assignment" {
					st.Detail = "tuple_assignment"
				}
				st.Test = collapseSpace(facts.Text(right))
				return st
			}
			if left == nil || left.Kind != "identifier" || right == nil {
				break
			}
			value := reduceModelWith(right, 0, alembicValueDepth, true)
			st.Kind, st.Target, st.Value = "assign", left.Text, &value
			if value.Kind == "other" || value.Kind == "call" {
				// The value's text (payload version 2; calls version 4): a
				// comprehension over an inspector's reads, or a builtin
				// call over them, is a form the reader allows.
				st.Test = collapseSpace(facts.Text(right))
			}
			if call := awaitedCall(right); call != nil {
				c := reduceModelWith(call, 0, alembicValueDepth, true)
				st.Call = &c
			}
			return st
		}
		if call := awaitedCall(e); call != nil {
			c := reduceModelWith(call, 0, alembicValueDepth, true)
			st.Kind, st.Call = "call", &c
			return st
		}
	case "with_statement":
		var items []*parse.Node
		for _, ch := range s.Children {
			if ch.Kind == "with_clause" {
				for _, item := range ch.Children {
					if item.Kind == "with_item" {
						items = append(items, item)
					}
				}
			}
		}
		if len(items) != 1 || hasToken(s, "async") {
			break
		}
		st.Kind = "with"
		v := unwrapParens(items[0].Fields["value"])
		if v != nil && v.Kind == "as_pattern" {
			kids := nonComments(v.Children)
			if alias := v.Fields["alias"]; alias != nil {
				if t := firstNamed(alias); t != nil && t.Kind == "identifier" {
					st.Target = t.Text
				} else {
					st.Target = "?"
				}
			}
			v = nil
			if len(kids) > 0 {
				v = kids[0]
			}
		}
		if v != nil && unwrapModel(v).Kind == "call" {
			c := reduceModelWith(v, 0, alembicValueDepth, true)
			st.Call = &c
		}
		if v != nil {
			// The context expression's text: a chained call such as
			// op.get_context().autocommit_block() reduces to a call without
			// a dotted name (payload version 2).
			st.Test = collapseSpace(facts.Text(v))
		}
		st.Body = nested(s.Fields["body"])
		return st
	case "if_statement", "elif_clause":
		st.Kind = "if"
		st.Test = collapseSpace(facts.Text(s.Fields["condition"]))
		if cond := s.Fields["condition"]; cond != nil {
			// The reduced condition (version 5): its calls.
			v := reduceModelWith(cond, 0, alembicValueDepth, true)
			st.Value = &v
		}
		st.Body = nested(s.Fields["consequence"])
		var rest []*parse.Node
		for _, ch := range s.Children {
			if ch.Kind == "elif_clause" || ch.Kind == "else_clause" {
				rest = append(rest, ch)
			}
		}
		if s.Kind == "if_statement" && len(rest) > 0 {
			// The elif/else chain: an elif is an if statement whose own
			// chain is the clauses after it.
			st.Else = elseChain(rest, depth, &st)
		}
		return st
	case "for_statement", "while_statement", "try_statement":
		st.Kind = strings.TrimSuffix(s.Kind, "_statement")
		if hasToken(s, "async") {
			st.Kind, st.Detail = "other", s.Kind
			return st
		}
		var blocks []*parse.Node
		// kinds and tests name each block's clause (a try's Clauses,
		// version 3): "" for the statement's own body.
		var kinds, tests []string
		for _, ch := range s.Children {
			switch ch.Kind {
			case "block":
				blocks, kinds, tests = append(blocks, ch), append(kinds, ""), append(tests, "")
			case "else_clause":
				blocks, kinds, tests = append(blocks, ch.Fields["body"]), append(kinds, "else"), append(tests, "")
			case "except_clause", "except_group_clause", "finally_clause":
				kind := "except"
				if ch.Kind == "finally_clause" {
					kind = "finally"
				}
				test := ""
				for _, x := range ch.Children {
					if x.Kind != "block" && x.Kind != "comment" {
						test = collapseSpace(test + " " + facts.Text(x))
					}
				}
				for _, x := range ch.Children {
					if x.Kind == "block" {
						blocks, kinds, tests = append(blocks, x), append(kinds, kind), append(tests, test)
					}
				}
			}
		}
		if body := s.Fields["body"]; body != nil && (len(blocks) == 0 || blocks[0] != body) {
			blocks = append([]*parse.Node{body}, blocks...)
			kinds = append([]string{""}, kinds...)
			tests = append([]string{""}, tests...)
		}
		if st.Kind == "while" {
			if cond := s.Fields["condition"]; cond != nil {
				// The condition's text and reduced form (version 5).
				st.Test = collapseSpace(facts.Text(cond))
				v := reduceModelWith(cond, 0, alembicValueDepth, true)
				st.Value = &v
			}
		}
		if st.Kind == "for" {
			// The loop target's text and the iterable (version 4, row
			// AL-C5).
			if left := s.Fields["left"]; left != nil {
				st.Target = collapseSpace(facts.Text(left))
			}
			if right := s.Fields["right"]; right != nil {
				v := reduceModelWith(right, 0, alembicValueDepth, true)
				st.Value = &v
			}
		}
		for i, b := range blocks {
			if i == 0 {
				st.Body = nested(b)
				continue
			}
			list := nested(b)
			st.Else = append(st.Else, list...)
			if st.Kind == "try" && kinds[i] != "" {
				st.Clauses = append(st.Clauses, facts.PythonAlembicClause{Kind: kinds[i], Test: tests[i], Body: list})
			}
		}
		return st
	case "return_statement":
		// The returned expression's text (version 3): gate AH helpers
		// return an inspector read.
		st.Kind = "return"
		kids := nonComments(s.Children)
		if len(kids) == 1 {
			st.Test = collapseSpace(facts.Text(kids[0]))
			// The value reduced (version 7): the calls the return runs.
			value := reduceModelWith(kids[0], 0, alembicValueDepth, true)
			st.Value = &value
			if awaitedCall(kids[0]) != nil && value.Kind == "call" {
				st.Call = &value
			}
		} else if len(kids) > 1 {
			st.Kind, st.Detail = "other", s.Kind
		}
		return st
	}
	st.Kind, st.Detail = "other", s.Kind
	return st
}

// elseChain turns the elif/else clauses after an if into nested statements:
// the first elif becomes an if statement carrying the remaining clauses;
// an else contributes its block's statements.
func elseChain(rest []*parse.Node, depth int, parent *facts.PythonAlembicStmt) []facts.PythonAlembicStmt {
	if len(rest) == 0 {
		return nil
	}
	if depth+1 >= alembicBlockDepth {
		parent.Truncated = true
		return nil
	}
	first := rest[0]
	if first.Kind == "else_clause" {
		return alembicBlock(first.Fields["body"], depth+1)
	}
	st := facts.PythonAlembicStmt{Kind: "if", Line: int(first.Row) + 1, EndLine: int(rest[len(rest)-1].EndRow) + 1}
	st.Test = collapseSpace(facts.Text(first.Fields["condition"]))
	st.Binds, st.Writes = alembicBindings(first, true)
	if cond := first.Fields["condition"]; cond != nil {
		v := reduceModelWith(cond, 0, alembicValueDepth, true)
		st.Value = &v
	}
	st.Body = alembicBlock(first.Fields["consequence"], depth+1)
	st.Else = elseChain(rest[1:], depth+1, &st)
	return []facts.PythonAlembicStmt{st}
}

// awaitedCall returns the call of `call(...)` or `await call(...)`.
func awaitedCall(n *parse.Node) *parse.Node {
	n = unwrapModel(n)
	if n != nil && n.Kind == "await" {
		kids := nonComments(n.Children)
		if len(kids) != 1 {
			return nil
		}
		n = unwrapModel(kids[0])
	}
	if n != nil && n.Kind == "call" {
		return n
	}
	return nil
}

// contextNames are the dotted names a file reaches the module
// alembic.context by, whatever scope imports it; direct lists the lines that
// import a name out of it.
func contextNames(imports []facts.Import) (names map[string]bool, direct []int) {
	names = map[string]bool{}
	for _, imp := range imports {
		for alias, name := range imp.Bindings {
			switch {
			case imp.From && imp.Module == "alembic" && name == "context":
				names[alias] = true
			case imp.From && imp.Module == "alembic" && name == "*":
				names["context"] = true
			case imp.From && imp.Module == "alembic.context" && (name == "configure" || name == "*"):
				direct = append(direct, imp.Span.StartLine)
			case !imp.From && imp.Module == "alembic.context" && imp.ExplicitAlias:
				names[alias] = true
			case !imp.From && (imp.Module == "alembic" || strings.HasPrefix(imp.Module, "alembic.") && !imp.ExplicitAlias):
				names[alias+".context"] = true
			}
		}
	}
	return names, direct
}

// configureRefs records the uses of alembic.context's configure other than
// the calls configures keeps: an import of it, a reference to it, and the
// context module handed on as a value (getattr, an assignment, an argument).
func configureRefs(out *facts.PythonAlembic, root *parse.Node, imports []facts.Import) {
	names, direct := contextNames(imports)
	out.ConfigureRefs = append(out.ConfigureRefs, direct...)
	var walk func(n *parse.Node, called bool)
	walk = func(n *parse.Node, called bool) {
		if n == nil || strings.HasPrefix(n.Kind, "import_") {
			return
		}
		if n.Kind == "function_definition" || n.Kind == "lambda" {
			// A parameter of the module's name hides it in the body
			// (Flask-Migrate's process_revision_directives(context, ...)).
			outer := names
			names = maps.Clone(names)
			var params func(p *parse.Node)
			params = func(p *parse.Node) {
				switch {
				case p == nil:
				case p.Kind == "identifier":
					delete(names, p.Text)
				case p.Kind == "default_parameter" || p.Kind == "typed_default_parameter":
					params(p.Fields["name"])
				case p.Kind == "typed_parameter":
					params(firstNamed(p))
				default:
					for _, c := range p.Children {
						params(c)
					}
				}
			}
			params(n.Fields["parameters"])
			walk(n.Fields["body"], false)
			names = outer
			return
		}
		if n.Kind == "attribute" || n.Kind == "identifier" {
			name := dottedModel(n)
			if names[name] {
				// The module itself, not one of its attributes.
				out.ConfigureRefs = append(out.ConfigureRefs, int(n.Row)+1)
				return
			}
			if head, last, ok := cutLast(name); ok && names[head] {
				if last == "configure" && !called {
					out.ConfigureRefs = append(out.ConfigureRefs, int(n.Row)+1)
				}
				return
			}
		}
		for _, c := range n.Children {
			if n.Kind == "attribute" && c == n.Fields["attribute"] || n.Kind == "keyword_argument" && c == n.Fields["name"] {
				continue
			}
			walk(c, n.Kind == "call" && c == n.Fields["function"])
		}
	}
	walk(root, false)
}

func cutLast(name string) (head, last string, ok bool) {
	i := strings.LastIndex(name, ".")
	if i < 0 {
		return "", "", false
	}
	return name[:i], name[i+1:], true
}

// configures records every call of alembic.context's configure through a
// name the file imports the module by, and every other call whose dotted
// callee ends in context.configure (an environment script's options,
// assumption AL-V4).
func configures(out *facts.PythonAlembic, root *parse.Node, imports []facts.Import) {
	names, _ := contextNames(imports)
	var walk func(*parse.Node)
	walk = func(n *parse.Node) {
		if n == nil {
			return
		}
		if n.Kind == "call" {
			if name := dottedModel(n.Fields["function"]); name == "context.configure" || strings.HasSuffix(name, ".context.configure") || strings.HasSuffix(name, ".configure") && names[strings.TrimSuffix(name, ".configure")] {
				out.Configures = append(out.Configures, facts.PythonAlembicCall{Line: int(n.Row) + 1, Call: reduceModelWith(n, 0, alembicValueDepth, true)})
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
}

// collapseSpace joins a condition's words with single spaces (CompactPython
// drops spaces, which would fuse "not x" into one word).
func collapseSpace(text string) string {
	return strings.Join(strings.Fields(text), " ")
}

// reduceFString reduces an f-string (or a concatenation holding one) for the
// Alembic payload (version 5, row AL-K4): kind fstring whose Args are its
// parts in order, a str literal for the text between replacement fields and
// the reduced expression of each field. A field with a conversion (!r), a
// format specification or the self-documenting "=" is kind format (its
// expression in Args), so the reader never evaluates it. Bytes literals are
// not read.
func reduceFString(n *parse.Node, depth, limit int) (facts.PythonModelExpr, bool) {
	e := facts.PythonModelExpr{Kind: "fstring"}
	text := func(s string) {
		if k := len(e.Args) - 1; k >= 0 && e.Args[k].Kind == "literal" {
			e.Args[k].Literal += s
			return
		}
		e.Args = append(e.Args, facts.PythonModelExpr{Kind: "literal", LitKind: "str", Literal: s})
	}
	var part func(s *parse.Node) bool
	part = func(s *parse.Node) bool {
		if s.Kind == "concatenated_string" {
			for _, c := range s.Children {
				if c.Kind != "comment" && !part(c) {
					return false
				}
			}
			return true
		}
		if s.Kind != "string" {
			return false
		}
		if v, ok := literal(s); ok {
			text(v)
			return true
		}
		raw := s.Text
		i := strings.IndexAny(raw, "\"'")
		if i < 0 || strings.ContainsAny(raw[:i], "bB") || !strings.ContainsAny(raw[:i], "fF") {
			return false
		}
		quote := raw[i : i+1]
		if len(raw) >= i+6 && raw[i:i+3] == strings.Repeat(quote, 3) {
			quote = raw[i : i+3]
		}
		for _, c := range s.Children {
			switch c.Kind {
			case "string_start", "string_end", "comment":
			case "string_content":
				v, ok := literal(&parse.Node{Kind: "string", Text: raw[:i] + quote + c.Text + quote})
				if !ok {
					return false
				}
				text(v)
			case "interpolation":
				x := c.Fields["expression"]
				if x == nil || x.End < c.Start || int(x.End-c.Start) > len(c.Text) {
					e.Args = append(e.Args, facts.PythonModelExpr{Kind: "other"})
					continue
				}
				field := reduceModelWith(x, depth+1, limit, true)
				if c.Fields["type_conversion"] != nil || c.Fields["format_specifier"] != nil || strings.TrimSpace(strings.TrimSuffix(c.Text[x.End-c.Start:], "}")) != "" {
					// A conversion, a format specification or "=": kind
					// format, never evaluated; Args[0] is the field.
					field = facts.PythonModelExpr{Kind: "format", Args: []facts.PythonModelExpr{field}}
				}
				e.Args = append(e.Args, field)
			default:
				return false
			}
		}
		return true
	}
	if !part(n) {
		return facts.PythonModelExpr{}, false
	}
	return e, true
}

// alembicOperatorKinds are the expression nodes the Alembic payload
// (version 5) reduces to kind operator: their operands in Args, so a reader
// sees every call they hold. Comprehensions, generators and lambdas stay
// kind other.
var alembicOperatorKinds = setOf("boolean_operator", "comparison_operator", "not_operator", "binary_operator", "unary_operator", "conditional_expression", "parenthesized_expression", "attribute", "subscript")

// reduceOperator reduces an operator expression, an attribute of a call's
// result or a subscript of anything but a dotted name to kind operator
// with its operands; any other node is kind other.
func reduceOperator(n *parse.Node, depth, limit int) facts.PythonModelExpr {
	if !alembicOperatorKinds[n.Kind] {
		return facts.PythonModelExpr{Kind: "other"}
	}
	// Name is the node kind (conditional_expression: Args are the
	// consequence, the condition and the alternative).
	e := facts.PythonModelExpr{Kind: "operator", Name: n.Kind}
	for _, c := range n.Children {
		if c.Kind == "comment" {
			continue
		}
		if n.Kind == "attribute" && c == n.Fields["attribute"] {
			continue
		}
		e.Args = append(e.Args, reduceModelWith(c, depth+1, limit, true))
	}
	if len(e.Args) == 0 {
		return facts.PythonModelExpr{Kind: "other"}
	}
	return e
}

// alembicParamNames spells every parameter of a definition (version 5):
// "name", "name=" with a default, "*" for a bare star, "/" for the
// positional-only marker, "*name" and "**name" for the starred ones; "?"
// for a form the reader does not know. A parameter after a star is
// keyword-only.
func alembicParamNames(def *parse.Node) []string {
	var out []string
	params := def.Fields["parameters"]
	if params == nil {
		return out
	}
	nameOf := func(n *parse.Node) string {
		if n == nil {
			return ""
		}
		if n.Kind == "identifier" {
			return n.Text
		}
		if kids := nonComments(n.Children); len(kids) > 0 && kids[0].Kind == "identifier" {
			return kids[0].Text
		}
		return ""
	}
	for _, p := range nonComments(params.Children) {
		name := ""
		switch p.Kind {
		case "identifier":
			name = p.Text
		case "typed_parameter":
			kids := nonComments(p.Children)
			if len(kids) > 0 {
				switch kids[0].Kind {
				case "identifier":
					name = kids[0].Text
				case "list_splat_pattern":
					name = "*" + nameOf(kids[0])
				case "dictionary_splat_pattern":
					name = "**" + nameOf(kids[0])
				}
			}
		case "default_parameter", "typed_default_parameter":
			if n := nameOf(p.Fields["name"]); n != "" {
				name = n + "="
			}
		case "list_splat_pattern":
			name = "*" + nameOf(p)
		case "dictionary_splat_pattern":
			name = "**" + nameOf(p)
		case "keyword_separator":
			name = "*"
		case "positional_separator":
			name = "/"
		}
		if name == "" || name == "*" && p.Kind != "keyword_separator" || name == "**" {
			name = "?"
		}
		out = append(out, name)
	}
	return out
}

// alembicBindings lists the names a statement binds and the attribute and
// subscript targets it writes (version 6). With shallow set, the statement's
// blocks are left out (their statements carry their own) as are the elif and
// else clauses; otherwise everything the statement holds counts. The bodies
// of nested functions, classes and lambdas bind names of their own scope: a
// def or class binds its name only.
func alembicBindings(s *parse.Node, shallow bool) (names, writes []string) {
	var target func(n *parse.Node)
	target = func(n *parse.Node) {
		if n == nil {
			return
		}
		switch n.Kind {
		case "identifier":
			names = append(names, n.Text)
		case "attribute", "subscript":
			writes = append(writes, collapseSpace(n.Text))
		default:
			for _, c := range n.Children {
				target(c)
			}
		}
	}
	// A case pattern lists every name it holds: captures, and the class and
	// constant names it reads (more than Python binds, never fewer).
	var walk func(n *parse.Node)
	children := func(n *parse.Node) {
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk = func(n *parse.Node) {
		if n == nil {
			return
		}
		switch n.Kind {
		case "block", "elif_clause", "else_clause":
			if shallow && n != s {
				return
			}
			children(n)
		case "function_definition", "class_definition":
			target(n.Fields["name"])
		case "lambda":
		case "assignment", "augmented_assignment":
			target(n.Fields["left"])
			walk(n.Fields["right"])
		case "named_expression":
			target(n.Fields["name"])
			walk(n.Fields["value"])
		case "for_statement":
			target(n.Fields["left"])
			for _, c := range n.Children {
				if c != n.Fields["left"] {
					walk(c)
				}
			}
		case "as_pattern":
			target(n.Fields["alias"])
			children(n)
		case "delete_statement", "global_statement", "nonlocal_statement", "case_pattern", "type_alias_statement":
			target(n)
		case "aliased_import":
			target(n.Fields["alias"])
		case "import_statement", "import_from_statement":
			for _, c := range n.Children {
				switch c.Kind {
				case "wildcard_import":
					names = append(names, "*")
				case "aliased_import":
					target(c.Fields["alias"])
				case "dotted_name":
					if c == n.Fields["module_name"] {
						continue
					}
					first, _, _ := strings.Cut(c.Text, ".")
					names = append(names, strings.TrimSpace(first))
				}
			}
		default:
			children(n)
		}
	}
	walk(s)
	return names, writes
}

// alembicDynamicNames are the names a module's bindings can be changed
// through without a binding statement (version 6).
var alembicDynamicNames = setOf("globals", "vars", "locals", "setattr", "delattr", "exec", "eval", "__globals__", "__dict__", "__code__", "__setattr__")

// alembicModule records the module-level statements that may change a
// module name and the dynamic ways of doing so (version 6).
func alembicModule(out *facts.PythonAlembic, root *parse.Node) {
	for _, s := range nonComments(root.Children) {
		fn := ""
		switch s.Kind {
		case "import_statement", "import_from_statement", "future_import_statement":
			continue
		case "function_definition", "class_definition", "decorated_definition":
			def := s
			if s.Kind == "decorated_definition" {
				def = s.Fields["definition"]
			}
			if def != nil && def.Kind == "function_definition" {
				fn = facts.Text(def.Fields["name"])
			}
			var calls []facts.PythonModelExpr
			for _, c := range s.Children {
				if c.Kind == "decorator" && moduleCalls(c, nil) == nil {
					calls = append(calls, facts.PythonModelExpr{Kind: "call", Name: strings.TrimSpace(strings.TrimPrefix(c.Text, "@"))})
				}
			}
			calls = append(calls, moduleCalls(s, nil)...)
			if len(calls) > 0 {
				out.Module = append(out.Module, facts.PythonAlembicStmt{Kind: "other", Detail: s.Kind, Line: int(s.Row) + 1, EndLine: int(s.EndRow) + 1, Value: &facts.PythonModelExpr{Kind: "operator", Name: s.Kind, Args: calls}})
			}
		default:
			if moduleActs(s) {
				out.Module = append(out.Module, alembicStatement(s, 0, false))
			}
		}
		alembicDynamic(out, s, fn)
	}
}

// moduleCalls lists the reduced calls a def or class statement runs: its
// decorators, defaults and a class body, not a function's body.
func moduleCalls(n *parse.Node, list []facts.PythonModelExpr) []facts.PythonModelExpr {
	switch n.Kind {
	case "lambda":
		return list
	case "call":
		return append(list, reduceModelWith(n, 0, alembicValueDepth, true))
	}
	for _, c := range n.Children {
		if n.Kind == "function_definition" && c == n.Fields["body"] {
			continue
		}
		list = moduleCalls(c, list)
	}
	return list
}

// moduleActs reports a statement that holds a call, a write to an attribute
// or a subscript, a del or a match, outside a function's body.
func moduleActs(n *parse.Node) bool {
	switch n.Kind {
	case "call", "delete_statement", "match_statement", "await":
		return true
	case "lambda":
		return false
	case "assignment", "augmented_assignment", "for_statement":
		if _, writes := alembicBindings(n, true); len(writes) > 0 {
			return true
		}
	}
	for _, c := range n.Children {
		if n.Kind == "function_definition" && c == n.Fields["body"] {
			continue
		}
		if moduleActs(c) {
			return true
		}
	}
	return false
}

// alembicDynamic records the dynamic rebinding ways a module-level statement
// holds; fn is the function it defines.
func alembicDynamic(out *facts.PythonAlembic, n *parse.Node, fn string) {
	add := func(what, name string) {
		out.Dynamic = append(out.Dynamic, facts.PythonAlembicDynamic{Line: int(n.Row) + 1, What: what, Name: name, Function: fn})
	}
	switch n.Kind {
	case "identifier":
		if alembicDynamicNames[n.Text] {
			add(n.Text, "")
		}
		return
	case "attribute":
		if name := dottedModel(n); name == "sys.modules" || strings.HasPrefix(name, "sys.modules.") {
			add("sys.modules", "")
			return
		}
	case "global_statement":
		for _, c := range n.Children {
			if c.Kind == "identifier" {
				add("global", c.Text)
			}
		}
		return
	}
	for _, c := range n.Children {
		alembicDynamic(out, c, fn)
	}
}
