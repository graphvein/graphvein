package java

import (
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// This file reads the syntax behind the request and response shapes of
// Spring MVC routes (docs/contract/claims/route-shape-spring.md): the
// parameters and returned expressions of a handler, and the members of the
// types they name.

// servletTypes are the parameter types whose uses in a handler's body are
// kept.
var servletTypes = map[string]bool{"HttpServletRequest": true, "HttpServletResponse": true, "ServletRequest": true, "ServletResponse": true}

// typeRef reads a type as written, with dims more array dimensions.
func (r *springReader) typeRef(n *parse.Node, dims int) facts.JavaTypeRef {
	if n == nil {
		return facts.JavaTypeRef{}
	}
	switch n.Kind {
	case "array_type":
		return r.typeRef(n.Fields["element"], dims+dimensions(n.Fields["dimensions"]))
	case "annotated_type":
		for i := len(n.Children) - 1; i >= 0; i-- {
			if !strings.HasSuffix(n.Children[i].Kind, "annotation") {
				return r.typeRef(n.Children[i], dims)
			}
		}
	case "wildcard":
		return facts.JavaTypeRef{Name: "?", Dims: dims}
	case "generic_type":
		out := facts.JavaTypeRef{Name: r.typeName(n), Dims: dims}
		for _, c := range n.Children {
			if c.Kind != "type_arguments" {
				continue
			}
			for _, a := range c.Children {
				if !strings.HasSuffix(a.Kind, "comment") {
					out.Args = append(out.Args, r.typeRef(a, 0))
				}
			}
		}
		return out
	}
	return facts.JavaTypeRef{Name: r.typeName(n), Dims: dims}
}

// dimensions counts the brackets of a dimensions node.
func dimensions(n *parse.Node) int {
	if n == nil {
		return 0
	}
	return strings.Count(n.Text, "[")
}

func (r *springReader) marks(m *parse.Node) []facts.JavaMark {
	var out []facts.JavaMark
	for _, a := range r.annotations(m) {
		out = append(out, facts.JavaMark{Name: a.Name, Args: a.Args})
	}
	return out
}

func (r *springReader) parameters(list *parse.Node) []facts.JavaParameter {
	if list == nil {
		return nil
	}
	var out []facts.JavaParameter
	for _, p := range list.Children {
		switch p.Kind {
		case "formal_parameter":
			out = append(out, facts.JavaParameter{Name: facts.Text(p.Fields["name"]), Type: r.typeRef(p.Fields["type"], dimensions(p.Fields["dimensions"])), Annotations: r.marks(modifiers(p)), Line: facts.Span(p).StartLine})
		case "spread_parameter":
			q := facts.JavaParameter{Annotations: r.marks(modifiers(p)), Line: facts.Span(p).StartLine}
			for _, c := range p.Children {
				if c.Kind == "variable_declarator" {
					q.Name = facts.Text(c.Fields["name"])
				} else if c.Kind != "modifiers" && q.Type.Name == "" {
					q.Type = r.typeRef(c, 1)
				}
			}
			out = append(out, q)
		}
	}
	return out
}

// shapeOfType reads the header of a type: its modifiers, type parameters,
// superclass and record components.
func (r *springReader) shapeOfType(n, m *parse.Node, t *facts.JavaType) {
	t.Final = t.Kind == "record" || hasModifier(m, "final")
	if list := n.Fields["type_parameters"]; list != nil {
		for _, c := range list.Children {
			if c.Kind != "type_parameter" {
				continue
			}
			for _, id := range c.Children {
				if id.Kind == "type_identifier" || id.Kind == "identifier" {
					t.TypeParams = append(t.TypeParams, id.Text)
					break
				}
			}
		}
	}
	for _, c := range n.Children {
		if c.Kind == "superclass" && len(c.Children) > 0 {
			ref := r.typeRef(c.Children[len(c.Children)-1], 0)
			t.Extends = &ref
		}
	}
	if t.Kind == "record" {
		for _, p := range r.parameters(n.Fields["parameters"]) {
			t.Members = append(t.Members, facts.JavaMember{Kind: facts.JavaComponent, Name: p.Name, Type: p.Type, Annotations: p.Annotations, Line: p.Line})
		}
	}
}

// member reads one declaration of a type's body for its data shape.
func (r *springReader) member(n *parse.Node, t *facts.JavaType, isInterface bool) {
	m := modifiers(n)
	line := facts.Span(n).StartLine
	switch n.Kind {
	case "enum_constant":
		t.Members = append(t.Members, facts.JavaMember{Kind: facts.JavaEnumValue, Name: facts.Text(n.Fields["name"]), Annotations: r.marks(m), Line: line})
	case "constructor_declaration":
		if params := n.Fields["parameters"]; params != nil && len(r.parameters(params)) == 0 {
			t.Constructors = "empty"
		} else if t.Constructors == "" {
			t.Constructors = "other"
		}
		r.creator(n, m, t)
	case "compact_constructor_declaration":
		t.Constructors = "other"
		r.creator(n, m, t)
	case "field_declaration":
		if isInterface || hasModifier(m, "static") {
			return
		}
		marks := r.marks(m)
		for _, d := range n.Children {
			if d.Kind == "variable_declarator" {
				t.Members = append(t.Members, facts.JavaMember{Kind: facts.JavaField, Name: facts.Text(d.Fields["name"]), Type: r.typeRef(n.Fields["type"], dimensions(d.Fields["dimensions"])), Annotations: marks,
					Public: hasModifier(m, "public"), Final: hasModifier(m, "final"), Transient: hasModifier(m, "transient"), Set: d.Fields["value"] != nil, Line: facts.Span(d).StartLine})
			}
		}
	case "method_declaration":
		if hasModifier(m, "static") {
			r.creator(n, m, t)
			return
		}
		name := facts.Text(n.Fields["name"])
		params := r.parameters(n.Fields["parameters"])
		out := facts.JavaMember{Name: name, Annotations: r.marks(m), Public: isInterface && !hasModifier(m, "private") || hasModifier(m, "public"), Default: isInterface && n.Fields["body"] != nil, Line: facts.Span(n.Fields["name"]).StartLine}
		result := r.typeRef(n.Fields["type"], dimensions(n.Fields["dimensions"]))
		switch {
		case len(params) == 0 && len(name) > 3 && strings.HasPrefix(name, "get") && result.Name != "void",
			len(params) == 0 && len(name) > 2 && strings.HasPrefix(name, "is") && result.Dims == 0 && (result.Name == "boolean" || result.Name == "Boolean"):
			out.Kind, out.Type = facts.JavaGetter, result
		case len(params) == 1 && len(name) > 3 && strings.HasPrefix(name, "set"):
			out.Kind, out.Type = facts.JavaSetter, params[0].Type
		default:
			for _, a := range out.Annotations {
				if strings.HasPrefix(a.Name[strings.LastIndexByte(a.Name, '.')+1:], "Json") {
					out.Kind, out.Type = facts.JavaAccessor, result
				}
			}
			if out.Kind == "" {
				return
			}
		}
		t.Members = append(t.Members, out)
	}
}

// creator keeps a static method or constructor that carries an annotation of
// Jackson (@JsonCreator): it decides what a request may hold.
func (r *springReader) creator(n, m *parse.Node, t *facts.JavaType) {
	marks := r.marks(m)
	for _, a := range marks {
		if strings.HasPrefix(a.Name[strings.LastIndexByte(a.Name, '.')+1:], "Json") {
			t.Members = append(t.Members, facts.JavaMember{Kind: facts.JavaAccessor, Name: facts.Text(n.Fields["name"]), Annotations: marks, Static: true, Line: facts.Span(n).StartLine})
			return
		}
	}
}

// handler adds what a request and a response of a mapped method hold.
func (r *springReader) handler(n *parse.Node, parameters []facts.JavaParameter, out *facts.JavaMethod) {
	result := r.typeRef(n.Fields["type"], dimensions(n.Fields["dimensions"]))
	out.Result, out.Parameters = &result, parameters
	watched := map[string]bool{}
	for _, p := range parameters {
		if name := p.Type.Name[strings.LastIndexByte(p.Type.Name, '.')+1:]; servletTypes[name] {
			watched[p.Name] = true
		}
	}
	if body := n.Fields["body"]; body != nil {
		if len(watched) > 0 {
			r.uses(body, watched, out)
		}
		r.sent(body, out)
	}
}

// uses reads every mention of the watched parameters, lambdas and local
// classes included: the name alone decides, so a local variable that hides
// the parameter counts as a use too.
func (r *springReader) uses(n *parse.Node, watched map[string]bool, out *facts.JavaMethod) {
	switch n.Kind {
	case "identifier":
		if watched[n.Text] {
			out.Uses = append(out.Uses, facts.JavaUse{Parameter: n.Text, Line: facts.Span(n).StartLine})
		}
		return
	case "method_invocation":
		object, args := n.Fields["object"], n.Fields["arguments"]
		if object != nil && object.Kind == "identifier" && watched[object.Text] {
			u := facts.JavaUse{Parameter: object.Text, Method: facts.Text(n.Fields["name"]), Line: facts.Span(n).StartLine}
			if args != nil && len(args.Children) > 0 {
				e := r.expr(args.Children[0], 0)
				u.Argument = &e
			}
			out.Uses = append(out.Uses, u)
		} else if object != nil {
			r.uses(object, watched, out)
		}
		if args != nil {
			r.uses(args, watched, out)
		}
		return
	case "field_access":
		if object := n.Fields["object"]; object != nil {
			r.uses(object, watched, out)
		}
		return
	}
	for _, c := range n.Children {
		r.uses(c, watched, out)
	}
}

// sent reads the returned expressions of a body; those of lambdas and local
// classes are not the method's.
func (r *springReader) sent(n *parse.Node, out *facts.JavaMethod) {
	switch n.Kind {
	case "lambda_expression", "class_body", "class_declaration", "record_declaration", "interface_declaration", "enum_declaration":
		return
	case "return_statement":
		for _, c := range n.Children {
			if !strings.HasSuffix(c.Kind, "comment") {
				r.returned(c, out)
			}
		}
		return
	}
	for _, c := range n.Children {
		r.sent(c, out)
	}
}

func (r *springReader) returned(n *parse.Node, out *facts.JavaMethod) {
	line := facts.Span(n).StartLine
	switch n.Kind {
	case "parenthesized_expression":
		for _, c := range n.Children {
			if !strings.HasSuffix(c.Kind, "comment") {
				r.returned(c, out)
			}
		}
		return
	case "ternary_expression":
		if a, b := n.Fields["consequence"], n.Fields["alternative"]; a != nil && b != nil {
			r.returned(a, out)
			r.returned(b, out)
			return
		}
	case "object_creation_expression":
		for _, c := range n.Children {
			if c.Kind == "class_body" {
				out.Sent = append(out.Sent, facts.JavaReturn{Line: line})
				return
			}
		}
		out.Sent = append(out.Sent, facts.JavaReturn{Base: r.typeName(n.Fields["type"]), New: true, Calls: []facts.JavaCall{{Args: r.arguments(n.Fields["arguments"])}}, Line: line})
		return
	case "method_invocation":
		if r.optional(n, out) {
			return
		}
		var calls []facts.JavaCall
		at := n
		for at != nil && at.Kind == "method_invocation" && len(calls) < 32 {
			calls = append(calls, facts.JavaCall{Name: facts.Text(at.Fields["name"]), Args: r.arguments(at.Fields["arguments"])})
			at = at.Fields["object"]
		}
		if base := dotted(at); base != "" {
			for i, j := 0, len(calls)-1; i < j; i, j = i+1, j-1 {
				calls[i], calls[j] = calls[j], calls[i]
			}
			out.Sent = append(out.Sent, facts.JavaReturn{Base: base, Calls: calls, Line: line})
			return
		}
	}
	out.Sent = append(out.Sent, facts.JavaReturn{Line: line})
}

// optional reads the two values of `x.map(value).orElse(other)`: Optional
// gives one or the other.
func (r *springReader) optional(n *parse.Node, out *facts.JavaMethod) bool {
	last, inner := facts.Text(n.Fields["name"]), n.Fields["object"]
	if last != "orElse" && last != "orElseGet" && last != "orElseThrow" || inner == nil || inner.Kind != "method_invocation" || facts.Text(inner.Fields["name"]) != "map" {
		return false
	}
	only := func(call *parse.Node) *parse.Node {
		var args []*parse.Node
		if list := call.Fields["arguments"]; list != nil {
			for _, c := range list.Children {
				if !strings.HasSuffix(c.Kind, "comment") {
					args = append(args, c)
				}
			}
		}
		if len(args) != 1 {
			return nil
		}
		return args[0]
	}
	at := len(out.Sent)
	value := only(inner)
	if value == nil || !r.function(value, out) {
		out.Sent = out.Sent[:at]
		return false
	}
	other := only(n)
	switch {
	case last == "orElseThrow":
	case last == "orElse" && other != nil:
		r.returned(other, out)
	case other == nil || !r.function(other, out):
		out.Sent = out.Sent[:at]
		return false
	}
	for i := at; i < len(out.Sent); i++ {
		out.Sent[i].Optional = true
	}
	return true
}

// function reads what a lambda or a method reference on a type gives.
func (r *springReader) function(n *parse.Node, out *facts.JavaMethod) bool {
	switch n.Kind {
	case "lambda_expression":
		body := n.Fields["body"]
		if body == nil {
			return false
		}
		if body.Kind == "block" {
			for _, c := range body.Children {
				r.sent(c, out)
			}
		} else {
			r.returned(body, out)
		}
		return true
	case "method_reference":
		if len(n.Children) == 2 && n.Children[1].Kind == "identifier" {
			if base := dotted(n.Children[0]); base != "" {
				out.Sent = append(out.Sent, facts.JavaReturn{Base: base, Calls: []facts.JavaCall{{Name: n.Children[1].Text, Args: []facts.JavaExpr{{Kind: facts.JavaOther}}}}, Line: facts.Span(n).StartLine})
				return true
			}
		}
	}
	return false
}

func (r *springReader) arguments(n *parse.Node) []facts.JavaExpr {
	if n == nil {
		return nil
	}
	var out []facts.JavaExpr
	for _, c := range n.Children {
		if strings.HasSuffix(c.Kind, "comment") {
			continue
		}
		e := r.expr(c, 0)
		if e.Kind == facts.JavaOther && len(e.Text) > 40 {
			e.Text = strings.ToValidUTF8(e.Text[:40], "")
		}
		out = append(out, e)
	}
	return out
}
