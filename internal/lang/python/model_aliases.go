package python

import (
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// This file captures the module-level names a SQLAlchemy column can be
// written through (payload version 4, ADR 0110): annotation aliases
// (SA-M8) and functions returning a call (SA-M9). Syntax only.

// aliasSubscripts are the subscripts an annotation alias is captured for.
// A plain name (UserId = int) needs no record: its binding holds it.
var aliasSubscripts = setOf("Annotated", "Optional", "Union")

// alias records a module-level assignment or `type` statement of one name
// to an annotation.
func (m *modelCapture) alias(n *parse.Node) {
	a := facts.PythonModelAlias{Line: int(n.Row) + 1}
	var value *parse.Node
	if n.Kind == "type_alias_statement" {
		var parts []*parse.Node
		for _, c := range n.Children {
			if c.Kind != "comment" {
				parts = append(parts, c)
			}
		}
		if len(parts) != 2 {
			return
		}
		// A generic alias (type X[T] = ...) has a subscript on the left.
		left := unwrapModel(parts[0])
		if left == nil || left.Kind != "identifier" {
			return
		}
		a.Name, a.Statement, value = left.Text, true, parts[1]
	} else {
		left := n.Fields["left"]
		if left == nil || left.Kind != "identifier" {
			return
		}
		a.Name, value = left.Text, n.Fields["right"]
	}
	if value == nil {
		return
	}
	a.Value = reduceModel(value, 1, modelAnnotationDepth)
	if !a.Statement && a.Value.Kind != "union" && !(a.Value.Kind == "subscript" && aliasSubscripts[lastSegment(a.Value.Name)]) {
		return
	}
	m.models.Aliases = append(m.models.Aliases, a)
}

// helper records a module-level function whose one return statement is the
// last statement of its body and returns a call.
func (m *modelCapture) helper(n *parse.Node, scope int) {
	body := n.Fields["body"]
	if body == nil || len(body.Children) == 0 || strings.HasPrefix(n.Text, "async") {
		return
	}
	var statements []*parse.Node
	for _, c := range body.Children {
		if c.Kind != "comment" {
			statements = append(statements, c)
		}
	}
	if len(statements) == 0 {
		return
	}
	last := statements[len(statements)-1]
	if last.Kind != "return_statement" || helperExits(body) != 1 {
		return
	}
	var value *parse.Node
	for _, c := range last.Children {
		if c.Kind != "comment" {
			value = unwrapModel(c)
		}
	}
	if value == nil || value.Kind != "call" || dottedModel(value.Fields["function"]) == "" {
		return
	}
	h := facts.PythonModelHelper{Name: facts.Text(n.Fields["name"]), Line: int(n.Row) + 1, Scope: scope, Return: reduceModel(value, 1, modelValueDepth)}
	keywordOnly := false
	if params := n.Fields["parameters"]; params != nil {
		for _, c := range params.Children {
			p := facts.PythonModelParameter{}
			switch c.Kind {
			case "comment", "positional_separator":
				continue
			case "keyword_separator":
				keywordOnly = true
				continue
			case "identifier":
				p.Name = c.Text
			case "typed_parameter":
				if len(c.Children) > 0 && c.Children[0].Kind == "identifier" {
					p.Name = c.Children[0].Text
				}
			case "default_parameter", "typed_default_parameter":
				p.Name = facts.Text(c.Fields["name"])
				d := reduceModel(c.Fields["value"], 1, modelValueDepth)
				p.Default = &d
			}
			if p.Name == "" {
				// *args and **kwargs: what follows *args is keyword-only.
				h.Open, keywordOnly = true, true
				continue
			}
			if !keywordOnly {
				h.Positional++
			}
			h.Parameters = append(h.Parameters, p)
		}
	}
	m.models.Helpers = append(m.models.Helpers, h)
}

// helperExits counts the return and yield statements of a function's own
// body (nested functions and classes aside); a yield counts twice, so a
// generator never has exactly one.
func helperExits(n *parse.Node) int {
	total := 0
	for _, c := range n.Children {
		switch c.Kind {
		case "function_definition", "class_definition", "lambda":
			continue
		case "return_statement":
			total++
		case "yield":
			total += 2
		}
		total += helperExits(c)
	}
	return total
}
