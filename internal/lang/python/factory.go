package python

import (
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// registrationDecorators are the APIRouter methods a factory may register
// through as decorators (row FR-1): the HTTP verbs and api_route.
var registrationDecorators = map[string]bool{"get": true, "post": true, "put": true, "patch": true, "delete": true, "options": true, "head": true, "trace": true, "api_route": true}

// factorySyntax reads the router-factory syntax of a module-level,
// undecorated function (T083 and T092, rows FR-1, FR-3, FR-4). It returns nil
// unless the body's last statement is `return name` and the own body
// assigns that name: only such a function can be a factory, so every
// other function's cached facts stay as they were. Whether the name holds
// an APIRouter is decided at link time.
func factorySyntax(n *parse.Node, identity string) *facts.PythonFactory {
	body := n.Fields["body"]
	if body == nil {
		return nil
	}
	var last *parse.Node
	for _, c := range body.Children {
		if c.Kind != "comment" {
			last = c
		}
	}
	if last == nil || last.Kind != "return_statement" {
		return nil
	}
	value := firstNamed(last)
	if value == nil || value.Kind != "identifier" {
		return nil
	}
	f := &facts.PythonFactory{Identity: identity, Async: strings.HasPrefix(strings.TrimSpace(n.Text), "async "), Router: identifier(value.Text)}
	assigned := false
	h, _ := signature(n, identity)
	if h != nil {
		f.Parameters = h.Parameters
	}
	if params := n.Fields["parameters"]; params != nil {
		for _, c := range params.Children {
			d := c.Fields["value"]
			name := c.Fields["name"]
			if d == nil || name == nil || name.Kind != "identifier" {
				continue
			}
			var e facts.RouteExpr
			switch d.Kind {
			case "true", "false", "none":
				e = facts.RouteExpr{Kind: d.Kind}
			default:
				if s, ok := literal(d); ok {
					e = facts.RouteExpr{Kind: "literal", Name: s}
				}
			}
			if e.Kind != "" {
				if f.Defaults == nil {
					f.Defaults = map[string]facts.RouteExpr{}
				}
				f.Defaults[identifier(name.Text)] = e
			}
		}
	}
	refuse := func(why string) {
		if f.References == "" {
			f.References = why
		}
	}
	// walk visits the body; nested is true inside a nested function,
	// lambda or class body (not F's own body).
	var walk func(n *parse.Node, parents []*parse.Node, nested bool)
	walk = func(n *parse.Node, parents []*parse.Node, nested bool) {
		if n == nil {
			return
		}
		switch n.Kind {
		case "return_statement":
			if !nested {
				f.Returns++
			}
		case "yield":
			if !nested {
				f.Generator = true
			}
		case "raise_statement":
			if !nested {
				f.Raises = append(f.Raises, int(n.Start))
			}
		case "assert_statement":
			if !nested {
				f.Asserts = append(f.Asserts, int(n.Start))
			}
		case "for_statement", "while_statement":
			if !nested {
				f.Blocks = appendBlock(f.Blocks, n.Fields["body"])
				for _, c := range n.Children {
					if c.Kind == "else_clause" {
						f.Blocks = appendBlock(f.Blocks, c)
					}
				}
			}
		case "try_statement":
			if !nested {
				f.Blocks = appendBlock(f.Blocks, n.Fields["body"])
				for _, c := range n.Children {
					switch c.Kind {
					case "except_clause", "except_group_clause", "else_clause":
						f.Blocks = appendBlock(f.Blocks, c)
					}
				}
			}
		case "case_clause":
			if !nested {
				f.Blocks = appendBlock(f.Blocks, n)
			}
		case "if_statement":
			if !nested {
				s := facts.PythonFactoryIf{Start: int(n.Start), End: int(n.End), Condition: factoryCondition(n.Fields["condition"])}
				if c := n.Fields["consequence"]; c != nil {
					s.BodyStart, s.BodyEnd = int(c.Start), int(c.End)
				}
				for _, c := range n.Children {
					if c.Kind == "elif_clause" || c.Kind == "else_clause" {
						s.Chain = true
					}
				}
				f.Ifs = append(f.Ifs, s)
			}
		case "identifier":
			if identifier(n.Text) == f.Router && len(parents) > 0 {
				p := parents[len(parents)-1]
				switch {
				case p.Kind == "attribute" && p.Fields["attribute"] == n,
					p.Kind == "keyword_argument" && p.Fields["name"] == n:
					// Not a reference of the name.
				case nested:
					refuse("a reference in a nested scope")
				case p.Kind == "assignment" && p.Fields["left"] == n && !assigned:
					assigned = true
				case p.Kind == "return_statement" && p == last:
				case p.Kind == "attribute" && p.Fields["object"] == n:
					if !registrationDecorator(p, parents[:len(parents)-1]) {
						refuse("r." + facts.Text(p.Fields["attribute"]))
					}
				case p.Kind == "argument_list" || p.Kind == "keyword_argument" && p.Fields["value"] == n && len(parents) > 1 && parents[len(parents)-2].Kind == "argument_list":
					call := parents[len(parents)-2]
					if p.Kind == "keyword_argument" {
						call = parents[len(parents)-3]
					}
					f.Uses = append(f.Uses, int(call.Start))
				default:
					refuse("a reference in " + p.Kind)
				}
			}
		}
		parents = append(parents, n)
		for _, c := range n.Children {
			inner := nested
			switch n.Kind {
			case "function_definition", "lambda", "class_definition":
				inner = nested || c == n.Fields["body"]
			}
			walk(c, parents, inner)
		}
	}
	walk(body, nil, false)
	if !assigned {
		return nil
	}
	f.Locals = factoryLocals(body)
	return f
}

// factoryLocals reads the local literals of a factory body (row FR-3,
// T096): each direct statement `p = "<literal>"` of the body (in no block,
// so it runs before every later statement of the body), for a name no
// global, nonlocal or del statement in the body or its nested scopes
// names. A name with two such statements is left out.
func factoryLocals(body *parse.Node) map[string]facts.PythonFactoryLocal {
	excluded := map[string]bool{}
	var names func(n *parse.Node)
	names = func(n *parse.Node) {
		if n.Kind == "identifier" {
			excluded[identifier(n.Text)] = true
		}
		for _, c := range n.Children {
			names(c)
		}
	}
	var scan func(n *parse.Node)
	scan = func(n *parse.Node) {
		switch n.Kind {
		case "global_statement", "nonlocal_statement", "delete_statement":
			names(n)
			return
		}
		for _, c := range n.Children {
			scan(c)
		}
	}
	scan(body)
	var out map[string]facts.PythonFactoryLocal
	seen := map[string]int{}
	for _, c := range body.Children {
		if c.Kind != "expression_statement" {
			continue
		}
		var parts []*parse.Node
		for _, k := range c.Children {
			if k.Kind != "comment" {
				parts = append(parts, k)
			}
		}
		if len(parts) != 1 || parts[0].Kind != "assignment" {
			continue
		}
		left, right := parts[0].Fields["left"], parts[0].Fields["right"]
		if left == nil || left.Kind != "identifier" || right == nil {
			continue
		}
		name := identifier(left.Text)
		value, ok := literal(right)
		if !ok || excluded[name] {
			continue
		}
		seen[name]++
		if out == nil {
			out = map[string]facts.PythonFactoryLocal{}
		}
		out[name] = facts.PythonFactoryLocal{Value: value, Offset: int(c.Start)}
	}
	for name, n := range seen {
		if n > 1 {
			delete(out, name)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// appendBlock adds the span of a statement part to blocks (row FR-4).
func appendBlock(blocks []facts.PythonFactorySpan, n *parse.Node) []facts.PythonFactorySpan {
	if n == nil {
		return blocks
	}
	return append(blocks, facts.PythonFactorySpan{Start: int(n.Start), End: int(n.End)})
}

// registrationDecorator reports that attribute a (`r.m`) is the callee of
// a decorator call `@r.m(...)` with m an HTTP verb or api_route.
func registrationDecorator(a *parse.Node, parents []*parse.Node) bool {
	if len(parents) < 2 || !registrationDecorators[facts.Text(a.Fields["attribute"])] {
		return false
	}
	call, dec := parents[len(parents)-1], parents[len(parents)-2]
	return call.Kind == "call" && call.Fields["function"] == a && dec.Kind == "decorator"
}

// factoryCondition reduces an `if` condition (row FR-4): and, or, not,
// names and the True/False/None constants; everything else is other.
func factoryCondition(n *parse.Node) facts.PythonFactoryCond {
	if n == nil {
		return facts.PythonFactoryCond{Op: "other"}
	}
	switch n.Kind {
	case "parenthesized_expression":
		if len(n.Children) == 1 {
			return factoryCondition(n.Children[0])
		}
	case "boolean_operator":
		// The operator is the node's one anonymous token.
		if op := strings.Join(n.Tokens, " "); op == "and" || op == "or" {
			return facts.PythonFactoryCond{Op: op, Args: []facts.PythonFactoryCond{factoryCondition(n.Fields["left"]), factoryCondition(n.Fields["right"])}}
		}
	case "not_operator":
		return facts.PythonFactoryCond{Op: "not", Args: []facts.PythonFactoryCond{factoryCondition(n.Fields["argument"])}}
	case "identifier":
		return facts.PythonFactoryCond{Op: "name", Name: identifier(n.Text)}
	case "true", "false", "none":
		return facts.PythonFactoryCond{Op: n.Kind}
	}
	return facts.PythonFactoryCond{Op: "other"}
}
