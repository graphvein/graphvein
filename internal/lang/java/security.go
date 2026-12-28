package java

import (
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// This file reads the methods that configure Spring Security (rows LC-14
// and LC-15 of docs/contract/claims/login-checks.md): their fluent calls
// and lambdas, as written.

// maxCodeDepth bounds how deep a configuring method's code is read.
const maxCodeDepth = 200

// configures keeps a method that configures Spring Security.
func (r *springReader) configures(n *parse.Node, t *facts.JavaType) {
	body := n.Fields["body"]
	if body == nil {
		return
	}
	out := facts.JavaSecurity{Type: t.Path, Name: facts.Text(n.Fields["name"]), Node: r.identities[n], Returns: r.typeName(n.Fields["type"]), Annotations: r.marks(modifiers(n)), Line: facts.Span(n.Fields["name"]).StartLine}
	last := func(name string) string { return name[strings.LastIndexByte(name, '.')+1:] }
	for _, p := range r.parameters(n.Fields["parameters"]) {
		switch last(p.Type.Name) {
		case "HttpSecurity":
			out.Parameter = p.Name
		case "WebSecurity":
			out.Parameter, out.Web = p.Name, true
		}
	}
	out.Web = out.Web || last(out.Returns) == "WebSecurityCustomizer"
	if out.Parameter == "" && !out.Web && last(out.Returns) != "SecurityFilterChain" {
		return
	}
	out.Body = r.statements(body, 0)
	r.security = append(r.security, out)
}

func (r *springReader) statements(n *parse.Node, depth int) []facts.JavaCode {
	var out []facts.JavaCode
	for _, c := range n.Children {
		if strings.HasSuffix(c.Kind, "comment") {
			continue
		}
		out = append(out, r.statement(c, depth)...)
	}
	return out
}

func (r *springReader) statement(n *parse.Node, depth int) []facts.JavaCode {
	line := facts.Span(n).StartLine
	if depth > maxCodeDepth {
		return []facts.JavaCode{{Kind: facts.JavaValueCode, Line: line}}
	}
	switch n.Kind {
	case "expression_statement", "block":
		return r.statements(n, depth+1)
	case "return_statement", "throw_statement":
		return append(r.statements(n, depth+1), facts.JavaCode{Kind: facts.JavaReturnCode, Line: line})
	case "local_variable_declaration":
		var out []facts.JavaCode
		for _, d := range n.Children {
			if d.Kind != "variable_declarator" {
				continue
			}
			let := facts.JavaCode{Kind: facts.JavaLetCode, Name: facts.Text(d.Fields["name"]), Line: line}
			if v := d.Fields["value"]; v != nil {
				c := r.code(v, depth+1)
				let.Object = &c
			}
			out = append(out, let)
		}
		return out
	case "enhanced_for_statement":
		// Name takes the items of Object one after another.
		out := facts.JavaCode{Kind: facts.JavaWhenCode, Name: facts.Text(n.Fields["name"]), Line: line}
		if v := n.Fields["value"]; v != nil {
			c := r.code(v, depth+1)
			out.Object = &c
		}
		if b := n.Fields["body"]; b != nil {
			out.Body = r.statement(b, depth+1)
		}
		return []facts.JavaCode{out}
	case "if_statement", "for_statement", "while_statement", "do_statement", "switch_expression", "switch_statement", "switch_block", "switch_block_statement_group", "switch_rule":
		return []facts.JavaCode{{Kind: facts.JavaWhenCode, Body: r.statements(n, depth+1), Line: line}}
	case "try_statement", "try_with_resources_statement":
		var out []facts.JavaCode
		for _, c := range n.Children {
			if c.Kind == "block" {
				out = append(out, r.statements(c, depth+1)...)
			} else if !strings.HasSuffix(c.Kind, "comment") {
				out = append(out, facts.JavaCode{Kind: facts.JavaWhenCode, Body: r.statements(c, depth+1), Line: line})
			}
		}
		return out
	}
	return []facts.JavaCode{r.code(n, depth)}
}

// code reads one expression.
func (r *springReader) code(n *parse.Node, depth int) facts.JavaCode {
	line := facts.Span(n).StartLine
	if depth > maxCodeDepth {
		return facts.JavaCode{Kind: facts.JavaValueCode, Line: line}
	}
	args := func(list *parse.Node) []facts.JavaCode {
		var out []facts.JavaCode
		if list != nil {
			for _, c := range list.Children {
				if !strings.HasSuffix(c.Kind, "comment") {
					out = append(out, r.code(c, depth+1))
				}
			}
		}
		return out
	}
	switch n.Kind {
	case "parenthesized_expression", "cast_expression":
		if len(n.Children) > 0 {
			return r.code(n.Children[len(n.Children)-1], depth+1)
		}
	case "assignment_expression":
		out := facts.JavaCode{Kind: facts.JavaLetCode, Name: facts.Text(n.Fields["left"]), Line: line}
		if v := n.Fields["right"]; v != nil {
			c := r.code(v, depth+1)
			out.Object = &c
		}
		return out
	case "method_invocation":
		name := n.Fields["name"]
		out := facts.JavaCode{Kind: facts.JavaCallCode, Name: facts.Text(name), Args: args(n.Fields["arguments"]), Line: line}
		if name != nil {
			out.Line = facts.Span(name).StartLine
		}
		if o := n.Fields["object"]; o != nil {
			c := r.code(o, depth+1)
			out.Object = &c
		}
		return out
	case "object_creation_expression":
		return facts.JavaCode{Kind: facts.JavaNewCode, Name: r.typeName(n.Fields["type"]), Args: args(n.Fields["arguments"]), Line: line}
	case "lambda_expression":
		out := facts.JavaCode{Kind: facts.JavaLambdaCode, Line: line}
		if p := n.Fields["parameters"]; p != nil {
			if p.Kind == "identifier" {
				out.Name = p.Text
			} else if len(p.Children) == 1 {
				if out.Name = facts.Text(p.Children[0].Fields["name"]); p.Children[0].Kind == "identifier" {
					out.Name = p.Children[0].Text
				}
			}
		}
		if b := n.Fields["body"]; b != nil {
			out.Body = r.statement(b, depth+1)
		}
		return out
	}
	if calls(n) {
		// A form that is not read, such as a ? b() : c(), with calls in it.
		out := facts.JavaCode{Kind: facts.JavaOtherCode, Line: line}
		if n.Kind == "ternary_expression" {
			out.Name = "?:"
		}
		for _, c := range n.Children {
			if !strings.HasSuffix(c.Kind, "comment") {
				out.Body = append(out.Body, r.code(c, depth+1))
			}
		}
		return out
	}
	e := r.expr(n, 0)
	return facts.JavaCode{Kind: facts.JavaValueCode, Value: &e, Line: line}
}

// calls reports a call, a lambda or a new object below a node.
func calls(n *parse.Node) bool {
	for _, c := range n.Children {
		switch c.Kind {
		case "method_invocation", "object_creation_expression", "lambda_expression", "assignment_expression":
			return true
		}
		if calls(c) {
			return true
		}
	}
	return false
}
