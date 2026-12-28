package typescript

import (
	"html"
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// The syntax of the handed path rows (HP-1 to HP-U of
// docs/extract/clients.md): parameters written as object patterns, the
// attributes of JSX elements, and the key functions of useSWRInfinite.

// parameterPattern reads a parameter written as an object pattern, nil for
// any other form and for a pattern inside the pattern.
func parameterPattern(m *exprMemo, item *parse.Node, w *paramWrites) *facts.ParameterPattern {
	pattern, value := item.Fields["pattern"], item.Fields["value"]
	switch item.Kind {
	case "object_pattern":
		pattern = item
	case "assignment_pattern":
		pattern, value = item.Fields["left"], item.Fields["right"]
	}
	if pattern == nil || pattern.Kind != "object_pattern" {
		return nil
	}
	out := &facts.ParameterPattern{Default: m.url(value)}
	bind := func(key, name string, def *parse.Node) {
		out.Properties = append(out.Properties, facts.URLPatternProperty{Key: key, Name: name, Default: m.url(def)})
		out.Written = out.Written || writtenParameter(w, name)
	}
	for _, c := range pattern.Children {
		switch c.Kind {
		case "comment":
		case "shorthand_property_identifier_pattern":
			bind(c.Text, c.Text, nil)
		case "object_assignment_pattern":
			left := c.Fields["left"]
			if left == nil || left.Kind != "shorthand_property_identifier_pattern" {
				return nil
			}
			bind(left.Text, left.Text, c.Fields["right"])
		case "pair_pattern":
			key, name := c.Fields["key"], c.Fields["value"]
			var def *parse.Node
			if name != nil && name.Kind == "assignment_pattern" {
				name, def = name.Fields["left"], name.Fields["right"]
			}
			if key == nil || key.Kind != "property_identifier" || name == nil || name.Kind != "identifier" {
				return nil
			}
			bind(key.Text, name.Text, def)
		case "rest_pattern":
			if len(c.Children) != 1 || c.Children[0].Kind != "identifier" {
				return nil
			}
			out.Rest = c.Children[0].Text
			out.Written = out.Written || writtenParameter(w, out.Rest)
		default:
			return nil
		}
	}
	return out
}

// patternEntries reads the names a constant pattern binds, nil for a pattern
// inside the pattern.
func patternEntries(m *exprMemo, pattern, value *parse.Node) map[string]*facts.PatternEntry {
	if pattern == nil || pattern.Kind != "object_pattern" {
		return nil
	}
	p := parameterPattern(m, pattern, nil)
	if p == nil {
		return nil
	}
	out := map[string]*facts.PatternEntry{}
	source := m.url(value)
	var taken []string
	for _, q := range p.Properties {
		taken = append(taken, q.Key)
		e := &facts.PatternEntry{Source: source, Key: q.Key}
		if q.Default.Kind != "" {
			d := q.Default
			e.Default = &d
		}
		out[q.Name] = e
	}
	if p.Rest != "" {
		out[p.Rest] = &facts.PatternEntry{Source: source, Rest: true, Taken: taken}
	}
	return out
}

// addressKinds are the expressions an address may be written as.
var addressKinds = []string{"literal", "template_string", "binary_expression", "ternary_expression", "identifier", "member_expression", "subscript_expression", "call_expression", "object"}

// plainAttributes are attributes that never hold the address of a request;
// their value is not read.
var plainAttributes = map[string]bool{"className": true, "style": true, "key": true, "ref": true}

// addressAttributes gives the attributes of a component's element as an
// object, in the order they are written: a spread stays a spread. ok is false
// for an element of the page itself (`<div>`) and for one no attribute of
// which can hold an address. children says that the element has some: an
// entry that is not read.
func addressAttributes(m *exprMemo, n *parse.Node, children bool) (facts.RouteExpr, bool) {
	name := n.Fields["name"]
	if name == nil || name.Kind == "identifier" && intrinsicTag(name.Text) || name.Kind != "identifier" && name.Kind != "member_expression" {
		return facts.RouteExpr{}, false
	}
	var entries []facts.RouteKeyword
	spread, possible := false, false
	for _, a := range n.Children {
		switch a.Kind {
		case "jsx_expression":
			for _, c := range a.Children {
				if c.Kind == "spread_element" {
					entries = append(entries, facts.RouteKeyword{Value: m.url(c)})
					spread, possible = true, true
				}
			}
		case "jsx_attribute":
			if len(a.Children) == 0 {
				continue
			}
			if name := a.Children[0]; name.Kind != "property_identifier" || plainAttributes[name.Text] {
				entries = append(entries, facts.RouteKeyword{Name: name.Text, Value: facts.RouteExpr{Kind: "dynamic"}})
				continue
			}
			value := attributeValue(m, a)
			possible = possible || slices.Contains(addressKinds, value.Kind)
			entries = append(entries, facts.RouteKeyword{Name: a.Children[0].Text, Value: value})
		}
	}
	if children {
		entries = append(entries, facts.RouteKeyword{Name: "children", Value: facts.RouteExpr{Kind: "dynamic"}})
	}
	out := facts.RouteExpr{Kind: "object", Offset: int(n.Start)}.WithKeywords(entries)
	out.SetSpread(spread)
	return out, possible
}

// elementChildren reports a JSX element with children: anything but
// comments and text React drops.
func elementChildren(n *parse.Node) bool {
	for _, c := range n.Children {
		switch c.Kind {
		case "jsx_opening_element", "jsx_closing_element", "comment":
		case "jsx_expression":
			if slices.ContainsFunc(c.Children, func(c *parse.Node) bool { return c.Kind != "comment" }) {
				return true
			}
		case "jsx_text":
			if strings.TrimSpace(c.Text) != "" || !strings.Contains(c.Text, "\n") {
				return true
			}
		default:
			return true
		}
	}
	return false
}

// characterReference is a reference such as &amp; or &#101;, which JSX reads in
// the text of an attribute.
var characterReference = regexp.MustCompile(`&(?:#[0-9]+|#[xX][0-9a-fA-F]+|[A-Za-z][A-Za-z0-9]*);`)

// attributeValue is the value of a JSX attribute: true without one.
func attributeValue(m *exprMemo, a *parse.Node) facts.RouteExpr {
	if len(a.Children) < 2 {
		return facts.RouteExpr{Kind: "true"}
	}
	v := a.Children[1]
	if v.Kind == "string" {
		text := strings.TrimSpace(v.Text)
		if len(text) < 2 || strings.Contains(text, "\n") {
			// A line break is not text as written.
			return facts.RouteExpr{Kind: "dynamic"}
		}
		return facts.RouteExpr{Kind: "literal", Name: characterReference.ReplaceAllStringFunc(text[1:len(text)-1], html.UnescapeString), Text: v.Text, Offset: int(v.Start)}
	}
	if v.Kind == "jsx_expression" {
		for _, c := range v.Children {
			if c.Kind == "comment" {
				continue
			}
			value := m.url(c)
			switch value.Kind {
			case "true", "false", "null", "undefined", "number":
				return value
			}
			if slices.Contains(addressKinds, value.Kind) {
				return value
			}
			break
		}
	}
	return facts.RouteExpr{Kind: "dynamic"}
}

// cachePageKeys records the key functions of the useSWRInfinite calls of a
// file that imports swr/infinite (row HP-5).
func cachePageKeys(m *exprMemo, root *parse.Node, r *facts.RouteFacts, functionScopes map[*parse.Node]int, scopeOf func(*parse.Node) int) {
	imported := map[string]bool{}
	for name, b := range r.Scopes[0].Bindings {
		if b.Module == "swr/infinite" {
			imported[name] = true
		}
	}
	if len(imported) == 0 {
		return
	}
	// named are the constants a function is written for, nil for a name
	// declared more than once.
	named := map[string]*parse.Node{}
	var names func(*parse.Node)
	names = func(n *parse.Node) {
		if n.Kind == "variable_declarator" && n.Fields["name"] != nil {
			name, value := n.Fields["name"].Text, unwrap(n.Fields["value"])
			if _, twice := named[name]; twice || value == nil || value.Kind != "arrow_function" {
				value = nil
			}
			named[name] = value
		}
		for _, c := range n.Children {
			names(c)
		}
	}
	names(root)
	var walk func(*parse.Node)
	walk = func(n *parse.Node) {
		if callee := n.Fields["function"]; n.Kind == "call_expression" && callee != nil && callee.Kind == "identifier" && imported[callee.Text] {
			if args := n.Fields["arguments"]; args != nil {
				for _, a := range args.Children {
					if a.Kind == "comment" {
						continue
					}
					f := a
					if b, _, ok := urlBinding(r, scopeOf(a), a.Text); a.Kind == "identifier" && ok && b.Evaluation != nil && b.Evaluation.Constant && !b.Evaluation.Mutated && named[a.Text] != nil {
						f = named[a.Text]
					}
					if key, ok := pageKey(m, f); ok {
						r.PageKeys = append(r.PageKeys, facts.PageKey{Offset: int(a.Start), URLScope: functionScopes[f], Key: key})
					}
					break
				}
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
}

// pageKey is the address a key function `(index, previous) => …` returns: in
// its body only constants, `if (…) return null` and one last return of a
// text whose path, before the `?`, reads nothing the function declares.
func pageKey(m *exprMemo, f *parse.Node) (facts.RouteExpr, bool) {
	body := f.Fields["body"]
	if f.Kind != "arrow_function" && f.Kind != "function_expression" || body == nil || hasToken(f, "async") || hasToken(f, "*") {
		return facts.RouteExpr{}, false
	}
	own := functionLocals(f)
	value := body
	if body.Kind == "statement_block" {
		value = nil
		for _, s := range body.Children {
			if value != nil && s.Kind != "comment" {
				return facts.RouteExpr{}, false
			}
			switch s.Kind {
			case "comment":
			case "lexical_declaration":
				if !hasToken(s, "const") {
					return facts.RouteExpr{}, false
				}
			case "if_statement":
				if s.Fields["alternative"] != nil || !returnsNull(s.Fields["consequence"]) {
					return facts.RouteExpr{}, false
				}
			case "return_statement":
				for _, c := range s.Children {
					if c.Kind != "comment" {
						value = c
						break
					}
				}
			default:
				return facts.RouteExpr{}, false
			}
		}
	}
	value = unwrap(value)
	if value == nil || value.Kind != "template_string" {
		return facts.RouteExpr{}, false
	}
	key := m.url(value)
	for _, p := range key.Parts() {
		if p.Kind == "literal" && strings.Contains(p.Name, "?") {
			return key, !key.Invalid()
		}
		if p.Kind != "literal" && readsAny(p, own) {
			break
		}
	}
	return facts.RouteExpr{}, false
}

// returnsNull reports `return null`, alone or as the one statement of a block.
func returnsNull(n *parse.Node) bool {
	if n != nil && n.Kind == "statement_block" && len(n.Children) == 1 {
		n = n.Children[0]
	}
	return n != nil && n.Kind == "return_statement" && len(n.Children) == 1 && n.Children[0].Kind == "null"
}

// readsAny reports an expression that reads one of the names.
func readsAny(e facts.RouteExpr, names map[string]bool) bool {
	if e.Kind == "identifier" && names[e.Name] {
		return true
	}
	if e.Object != nil && readsAny(*e.Object, names) {
		return true
	}
	for _, list := range [][]facts.RouteExpr{e.Args, e.Parts()} {
		if slices.ContainsFunc(list, func(p facts.RouteExpr) bool { return readsAny(p, names) }) {
			return true
		}
	}
	return false
}
