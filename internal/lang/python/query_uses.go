package python

import (
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// This file records what the code does with a captured query chain: where
// its value goes, and every use of a local name that holds it (payload
// version 4, docs/lang/python-models.md, "Query sites").

// parentsOf maps every node below root to its parent.
func parentsOf(root *parse.Node) map[*parse.Node]*parse.Node {
	out := map[*parse.Node]*parse.Node{}
	var walk func(*parse.Node)
	walk = func(n *parse.Node) {
		for _, c := range n.Children {
			out[c] = n
			walk(c)
		}
	}
	if root != nil {
		walk(root)
	}
	return out
}

// contextOf says where an expression's value goes, looking through
// parentheses, await and the branches of a conditional expression.
func contextOf(n *parse.Node, parents map[*parse.Node]*parse.Node) facts.PythonModelContext {
	for {
		p := parents[n]
		if p == nil {
			return facts.PythonModelContext{Use: "other"}
		}
		switch p.Kind {
		case "parenthesized_expression", "await", "conditional_expression":
			n = p
			continue
		case "expression_statement":
			return facts.PythonModelContext{Use: "statement"}
		case "return_statement":
			return facts.PythonModelContext{Use: "return"}
		case "assignment", "named_expression":
			left, right := p.Fields["left"], p.Fields["right"]
			if p.Kind == "named_expression" {
				left, right = p.Fields["name"], p.Fields["value"]
			}
			if right == n && left != nil && left.Kind == "identifier" {
				return facts.PythonModelContext{Use: "assign", Binding: left.Text}
			}
		case "for_statement", "for_in_clause":
			if p.Fields["right"] == n {
				return facts.PythonModelContext{Use: "iterate"}
			}
		case "subscript":
			if p.Fields["value"] == n {
				return facts.PythonModelContext{Use: "iterate"}
			}
		case "list_splat":
			return facts.PythonModelContext{Use: "iterate"}
		case "attribute":
			if p.Fields["object"] == n {
				return facts.PythonModelContext{Use: "attribute", Callee: facts.Text(p.Fields["attribute"])}
			}
		case "keyword_argument":
			if p.Fields["value"] == n {
				n = p
				continue
			}
		case "argument_list":
			if call := parents[p]; call != nil && call.Kind == "call" {
				callee := unwrapModel(call.Fields["function"])
				name := dottedModel(callee)
				if name == "" && callee != nil && callee.Kind == "attribute" {
					name = "." + facts.Text(callee.Fields["attribute"])
				}
				return facts.PythonModelContext{Use: "argument", Callee: name}
			}
		}
		return facts.PythonModelContext{Use: "other"}
	}
}

// lambdaParameters lists the parameters of the lambdas around a node,
// within its function.
func lambdaParameters(n *parse.Node, parents map[*parse.Node]*parse.Node) []string {
	var out []string
	for p := parents[n]; p != nil && p.Kind != "function_definition" && p.Kind != "class_definition"; p = parents[p] {
		params := p.Fields["parameters"]
		if p.Kind != "lambda" || params == nil {
			continue
		}
		for _, c := range params.Children {
			for c != nil && c.Kind != "identifier" {
				if name := c.Fields["name"]; name != nil {
					c = name
				} else {
					c = firstNamed(c)
				}
			}
			if c != nil {
				out = append(out, c.Text)
			}
		}
	}
	return out
}

// heldName is a name of a scope that holds a query.
type heldName struct {
	scope int
	name  string
}

// bindingScope is the scope whose binding a name read in scope means, or
// -1.
func bindingScope(scopes []facts.PythonScope, scope int, name string) int {
	for s := scope; s >= 0 && s < len(scopes); s = scopes[s].Parent {
		if _, ok := scopes[s].Bindings[name]; ok && (s == scope || !scopes[s].Class) {
			return s
		}
		if s == 0 {
			break
		}
	}
	return -1
}

// uses lists every use of a name that holds a captured chain, and of a
// name a chain on such a name is assigned to.
func (q *queryCapture) uses(parents map[*parse.Node]*parse.Node, scopes []facts.PythonScope) []facts.PythonModelUse {
	held := map[heldName]bool{}
	hold := func(scope int, c facts.PythonModelContext) bool {
		k := heldName{bindingScope(scopes, scope, c.Binding), c.Binding}
		if c.Use != "assign" || k.scope < 0 || held[k] {
			return false
		}
		held[k] = true
		return true
	}
	for _, c := range q.candidates {
		if c.query.Expression.Kind == "name" || legacyOrStatement(q, c.node) {
			hold(c.query.Scope, c.query.PythonModelContext)
		}
	}
	if len(held) == 0 {
		return nil
	}
	type entry struct {
		at      identifierAt
		outer   *parse.Node
		context facts.PythonModelContext
	}
	names := map[string][]entry{}
	for _, at := range q.names {
		p := parents[at.node]
		if p == nil {
			continue
		}
		switch p.Kind {
		case "attribute":
			if p.Fields["object"] != at.node {
				continue
			}
		case "keyword_argument":
			if p.Fields["name"] == at.node {
				continue
			}
		case "assignment", "augmented_assignment":
			if p.Fields["left"] == at.node && p.Kind == "assignment" {
				continue
			}
		case "named_expression":
			if p.Fields["name"] == at.node {
				continue
			}
		}
		outer := chainOn(at.node, parents)
		names[at.node.Text] = append(names[at.node.Text], entry{at, outer, contextOf(outer, parents)})
	}
	for changed := true; changed; {
		changed = false
		for k := range held {
			for _, e := range names[k.name] {
				if bindingScope(scopes, e.at.scope, k.name) == k.scope && hold(e.at.scope, e.context) {
					changed = true
				}
			}
		}
	}
	var out []facts.PythonModelUse
	for _, at := range q.names {
		if !held[heldName{bindingScope(scopes, at.scope, at.node.Text), at.node.Text}] {
			continue
		}
		for _, e := range names[at.node.Text] {
			if e.at.node != at.node {
				continue
			}
			u := facts.PythonModelUse{Name: at.node.Text, Scope: at.scope, Line: int(at.node.Row) + 1, PythonModelContext: e.context, Expression: facts.PythonModelExpr{Kind: "name", Name: at.node.Text}}
			if e.outer.Kind == "call" {
				u.Expression = reduceQueryWith(e.outer, 1, true)
			}
			out = append(out, u)
		}
	}
	return out
}

func legacyOrStatement(q *queryCapture, n *parse.Node) bool {
	links := chainLinks(n)
	return len(links) > 0 && (q.legacyChain(links) || q.statementLink(links[len(links)-1]))
}

// chainOn is the outermost call of the method chain on a name
// (users.filter(...).all()), or the name's node.
func chainOn(n *parse.Node, parents map[*parse.Node]*parse.Node) *parse.Node {
	for {
		attr := parents[n]
		for attr != nil && attr.Kind == "parenthesized_expression" {
			n, attr = attr, parents[attr]
		}
		if attr == nil || attr.Kind != "attribute" || attr.Fields["object"] != n {
			return n
		}
		call := parents[attr]
		if call == nil || call.Kind != "call" || call.Fields["function"] != attr {
			return n
		}
		n = call
	}
}
