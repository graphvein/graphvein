package golang

import "github.com/graphvein/graphvein/internal/parse"

// This file captures whether a binding of a call's results checks the
// error the call returns before the other results are used (row
// RN-unchecked, task T126; contract row GR-O5, its error-path
// rule): the router linker claims the router of a (router, error) factory
// whose error returns give a nil router only when every call of it checks
// the error so.

// errExits are the standard library calls that end the function or the
// program, by package path.
var errExits = map[string]map[string]bool{
	"os":  {"Exit": true},
	"log": {"Fatal": true, "Fatalf": true, "Fatalln": true, "Panic": true, "Panicf": true, "Panicln": true},
}

// testExits are the testing methods that stop a test (runtime.Goexit or a
// panic), on a parameter of a testing type.
var testExits = map[string]bool{"Fatal": true, "Fatalf": true, "FailNow": true, "Skip": true, "Skipf": true, "SkipNow": true}

// testingTypes are the testing package types whose Fatal-like methods stop
// the test.
var testingTypes = map[string]bool{"T": true, "B": true, "F": true, "TB": true}

// errChecked reports that stmt, a binding of a call's results (`a, err :=
// f()` or `a, err = f()`) whose last target is the identifier err, is
// followed in its statement list by `if err != nil { ...; exit }` (no
// initializer, no else) whose block does not mention the other targets
// and ends in a return, a panic, os.Exit, a log.Fatal or log.Panic form,
// or a Fatal, FailNow or Skip method of a testing parameter of fn. paths
// maps the file's import names to their paths; parentOf is the tree's
// parent index.
func errChecked(stmt, fn *parse.Node, parentOf map[*parse.Node]*parse.Node, paths map[string]string) bool {
	left := stmt.Fields["left"]
	targets := kids(left)
	if len(targets) < 2 {
		return false
	}
	last := targets[len(targets)-1]
	if last.Kind != "identifier" || last.Text == "_" {
		return false
	}
	parent := parentOf[stmt]
	if parent == nil {
		return false
	}
	siblings := kids(parent)
	next := (*parse.Node)(nil)
	for i, s := range siblings {
		if s == stmt && i+1 < len(siblings) {
			next = siblings[i+1]
		}
	}
	if next == nil || next.Kind != "if_statement" || next.Fields["initializer"] != nil || next.Fields["alternative"] != nil {
		return false
	}
	cond := next.Fields["condition"]
	if cond == nil || cond.Kind != "binary_expression" || operator(cond) != "!=" {
		return false
	}
	l, r := cond.Fields["left"], cond.Fields["right"]
	if l == nil || r == nil {
		return false
	}
	if !(l.Kind == "identifier" && l.Text == last.Text && r.Kind == "nil" || r.Kind == "identifier" && r.Text == last.Text && l.Kind == "nil") {
		return false
	}
	body := blockStatements(next.Fields["consequence"])
	if len(body) == 0 {
		return false
	}
	for _, t := range targets[:len(targets)-1] {
		if t.Kind == "identifier" && t.Text != "_" && mentionsName(next.Fields["consequence"], t.Text) {
			return false
		}
	}
	return exits(body[len(body)-1], fn, paths)
}

// blockStatements lists a block's statements (the grammar may wrap them in
// a statement_list).
func blockStatements(b *parse.Node) []*parse.Node {
	out := kids(b)
	if len(out) == 1 && out[0].Kind == "statement_list" {
		return kids(out[0])
	}
	return out
}

// mentionsName reports an identifier name anywhere in n.
func mentionsName(n *parse.Node, name string) bool {
	if n == nil {
		return false
	}
	if n.Kind == "identifier" && n.Text == name {
		return true
	}
	for _, ch := range n.Children {
		if mentionsName(ch, name) {
			return true
		}
	}
	return false
}

// exits reports a statement after which the function does not go on: a
// return, or a call statement of panic, an errExits function or a
// testExits method of a testing parameter of fn.
func exits(s *parse.Node, fn *parse.Node, paths map[string]string) bool {
	if s.Kind == "return_statement" {
		return true
	}
	if s.Kind != "expression_statement" {
		return false
	}
	call := firstChild(s)
	if call == nil || call.Kind != "call_expression" {
		return false
	}
	f := call.Fields["function"]
	if f == nil {
		return false
	}
	if f.Kind == "identifier" {
		return f.Text == "panic"
	}
	if f.Kind != "selector_expression" {
		return false
	}
	op, name := f.Fields["operand"], f.Fields["field"]
	if op == nil || name == nil || op.Kind != "identifier" {
		return false
	}
	if p, ok := paths[op.Text]; ok {
		return errExits[p][name.Text]
	}
	if !testExits[name.Text] || fn == nil {
		return false
	}
	t := paramTypes(fn)[op.Text]
	if t != nil && t.Kind == "pointer_type" {
		t = firstChild(t)
	}
	if t == nil || t.Kind != "qualified_type" {
		return false
	}
	pkg := t.Fields["package"]
	typ := t.Fields["name"]
	return pkg != nil && typ != nil && paths[pkg.Text] == "testing" && testingTypes[typ.Text]
}

// resultCount is the number of results a function declaration or literal
// declares.
func resultCount(fn *parse.Node) int {
	r := fn.Fields["result"]
	if r == nil {
		return 0
	}
	if r.Kind != "parameter_list" {
		return 1
	}
	n := 0
	for _, p := range kids(r) {
		if ids := identifiers(p); len(ids) > 0 {
			n += len(ids)
		} else {
			n++
		}
	}
	return n
}
