package python

import (
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// importsStartModule is gate FSG of docs/extract/routes.md ("Application
// factory starts", T092 Revision 3): a file that imports fastapi,
// starlette or uvicorn keeps the start signatures of its module-level
// functions and the start calls of their bodies, so every other file's
// cached facts carry only its module-level start calls.
func importsStartModule(imports []facts.Import) bool {
	for _, imp := range imports {
		root, _, _ := strings.Cut(imp.Module, ".")
		switch root {
		case "fastapi", "starlette", "uvicorn":
			return true
		}
	}
	return false
}

// startSignature reads the signature of a module-level, undecorated
// function a start may run (rows FS-1 and FS-2): its parameters, and
// whether it is async or a generator (a call of either runs no body).
func startSignature(n *parse.Node, identity string) *facts.PythonStart {
	s := &facts.PythonStart{Identity: identity, Async: strings.HasPrefix(strings.TrimSpace(n.Text), "async ")}
	if h, _ := signature(n, identity); h != nil {
		s.Parameters = h.Parameters
	}
	s.Generator = ownYield(n.Fields["body"])
	return s
}

// ownYield reports a yield in a function's own body (nested functions,
// lambdas and class bodies excluded).
func ownYield(n *parse.Node) bool {
	if n == nil {
		return false
	}
	switch n.Kind {
	case "yield":
		return true
	case "function_definition", "class_definition", "lambda", "decorated_definition":
		return false
	}
	for _, c := range n.Children {
		if ownYield(c) {
			return true
		}
	}
	return false
}

// lazyPart reports that child c of n may not run when n does: a lambda's
// parts, a comprehension's or generator expression's parts, an assert's
// expressions (python -O skips them) and the right operand of `and`/`or`.
// No call there is in a start position.
func lazyPart(n, c *parse.Node) bool {
	switch n.Kind {
	case "lambda", "list_comprehension", "set_comprehension", "dictionary_comprehension", "generator_expression", "assert_statement":
		return true
	case "boolean_operator":
		return c == n.Fields["right"]
	}
	return false
}
