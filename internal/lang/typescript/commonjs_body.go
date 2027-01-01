package typescript

import (
	"slices"

	"github.com/graphvein/graphvein/internal/parse"
)

// moduleBody is a function that runs at once as a statement of the module (row
// CJ-E7 of docs/extract/routes.md): `(function () { ... }())`. What stands in it
// runs when the module is loaded, so its statements are the module's, one scope
// deeper.
type moduleBody struct {
	// function is the function, block its body.
	function, block *parse.Node
	// statements are those that run on every load before anything else can: up to
	// the first one that holds an await or a return of the function.
	statements []*parse.Node
	// own are the parameters named exports, module or require that get the
	// module's own object of that name, and these arguments.
	own map[*parse.Node]bool
}

// moduleNames are the names of a module's own objects that its exports and its
// requires are read by.
var moduleNames = keySet("exports module require")

// moduleBodies reads the functions of a file that run at once.
func moduleBodies(root *parse.Node) []moduleBody {
	var out []moduleBody
	if root == nil {
		return nil
	}
	for _, statement := range root.Children {
		if statement.Kind != "expression_statement" {
			continue
		}
		var e *parse.Node
		for _, c := range statement.Children {
			if c.Kind != "comment" {
				e = c
				break
			}
		}
		if b, ok := bodyOf(e); ok {
			out = append(out, b)
		}
	}
	return out
}

func bodyOf(e *parse.Node) (moduleBody, bool) {
	e = stripParens(e)
	for e != nil && e.Kind == "unary_expression" && (hasToken(e, "!") || hasToken(e, "void") || hasToken(e, "+") || hasToken(e, "-") || hasToken(e, "~")) {
		e = stripParens(e.Fields["argument"])
	}
	if e == nil || e.Kind != "call_expression" || hasToken(e, "?.") {
		return moduleBody{}, false
	}
	fn, arguments := stripParens(e.Fields["function"]), e.Fields["arguments"]
	if fn == nil || arguments == nil || arguments.Kind != "arguments" || fn.Kind != "function_expression" && fn.Kind != "arrow_function" || moduleNames[text(fn.Fields["name"])] {
		return moduleBody{}, false
	}
	block := fn.Fields["body"]
	if block == nil || block.Kind != "statement_block" {
		return moduleBody{}, false
	}
	b := moduleBody{function: fn, block: block, own: map[*parse.Node]bool{}}
	given := parameterPairs(fn, arguments)
	names, spread := map[string]bool{}, false
	for _, p := range given {
		if p.argument != nil && p.argument.Kind == "spread_element" {
			spread = true
		}
		if p.name == nil {
			continue
		}
		if p.name.Kind == "identifier" && p.argument != nil && !spread && moduleNames[p.name.Text] && ownObject(p.name.Text, p.argument) {
			b.own[p.name], b.own[p.argument] = true, true
			continue
		}
		patternBindings(p.name, func(name string) { names[name] = true })
	}
	// A declaration of one of the names in the body, `var` in a block of it too,
	// hides the module's own.
	declaredIn(block, true, func(name string) { names[name] = true })
	for name := range moduleNames {
		if names[name] {
			return moduleBody{}, false
		}
	}
	if len(b.own) > 0 && fn.Kind == "function_expression" && usesArguments(block) {
		// arguments[0] is the exports object.
		return moduleBody{}, false
	}
	for _, c := range block.Children {
		if leaves(c) {
			break
		}
		b.statements = append(b.statements, c)
	}
	return b, true
}

type parameterPair struct{ name, argument *parse.Node }

// parameterPairs are the parameters of a function with the arguments they get.
func parameterPairs(fn, arguments *parse.Node) []parameterPair {
	var parameters []*parse.Node
	if p := fn.Fields["parameter"]; p != nil {
		parameters = append(parameters, p)
	} else if list := fn.Fields["parameters"]; list != nil {
		for _, p := range list.Children {
			if p.Kind == "comment" {
				continue
			}
			if pattern := p.Fields["pattern"]; pattern != nil {
				p = pattern
			}
			parameters = append(parameters, p)
		}
	}
	var given []*parse.Node
	for _, a := range arguments.Children {
		if a.Kind != "comment" {
			given = append(given, a)
		}
	}
	out := make([]parameterPair, max(len(parameters), len(given)))
	for i := range out {
		if i < len(parameters) {
			out[i].name = parameters[i]
		}
		if i < len(given) {
			out[i].argument = given[i]
		}
	}
	return out
}

// ownObject reports an argument that is the module's object of a name.
func ownObject(name string, argument *parse.Node) bool {
	return argument.Kind == "identifier" && argument.Text == name || name == "exports" && compact(argument.Text) == "module.exports"
}

// declaredIn names what the statements of a function's body declare in it: those of
// the body itself, and every `var` below it outside other functions.
func declaredIn(n *parse.Node, top bool, bind func(string)) {
	for _, c := range n.Children {
		switch c.Kind {
		case "variable_declaration", "lexical_declaration":
			for _, d := range c.Children {
				if d.Kind == "variable_declarator" && (top || c.Kind == "variable_declaration") {
					patternBindings(d.Fields["name"], bind)
				}
			}
		case "function_declaration", "generator_function_declaration", "class_declaration":
			// In a block, a function's name reaches the function around it too.
			bind(text(c.Fields["name"]))
			continue
		case "for_in_statement":
			if hasToken(c, "var") {
				patternBindings(c.Fields["left"], bind)
			}
		}
		if !functionNode(c) {
			declaredIn(c, false, bind)
		}
	}
}

// usesArguments reports a read of the function's own arguments object.
func usesArguments(n *parse.Node) bool {
	return n.Kind == "identifier" && n.Text == "arguments" || slices.ContainsFunc(n.Children, func(c *parse.Node) bool {
		return (!functionNode(c) || c.Kind == "arrow_function") && usesArguments(c)
	})
}

// leaves reports a statement that may end the function or wait: what follows it
// may not run, or not before the module is loaded.
func leaves(n *parse.Node) bool {
	if functionNode(n) {
		return false
	}
	return n.Kind == "return_statement" || n.Kind == "await_expression" || n.Kind == "for_in_statement" && hasToken(n, "await") ||
		slices.ContainsFunc(n.Children, leaves)
}
