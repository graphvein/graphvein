package typescript

import (
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// Builder object members (row UB-2 of docs/extract/clients.md, "Wrapper
// objects, URL builders and document bases (T125)"): an endpoint table
//
//	export const MEMORY_ENDPOINTS = {
//	  BASE: "/memories",
//	  BY_ID: (memoryId: string) => `/memories/${memoryId}`,
//	} as const;
//
// keeps its URL builders as arrow function members. The parse records the
// helper of each such member on the binding (URLBinding.Builders) and, on
// every import binding, the names a module calls as `O.m(…)`
// (RouteBinding.MemberCalls), so that the link pass can read
// `MEMORY_ENDPOINTS.BY_ID(id)` as a builder call and tell such calls from
// the escapes row CP-8 refuses.

// builderMember locates the binding (scope and name) whose object literal
// holds an arrow function member under key; owner is the identity of the
// binding's variable node ("" when it has none).
type builderMember struct {
	scope     int
	name, key string
	owner     string
}

// plainObjectArrows returns the arrow function members of value, by node,
// when value (through parentheses and type assertions) is a plain object
// literal: only `key: value` pairs with an identifier or string key and
// shorthand properties, each key once. Anything else returns nil.
func plainObjectArrows(value *parse.Node) map[*parse.Node]string {
	for value != nil && transparentKind(value.Kind) {
		var inner *parse.Node
		for _, c := range value.Children {
			if !strings.Contains(c.Kind, "type") && c.Kind != "comment" {
				inner = c
				break
			}
		}
		value = inner
	}
	if value == nil || value.Kind != "object" {
		return nil
	}
	keys := map[string]bool{}
	var out map[*parse.Node]string
	for _, p := range value.Children {
		var key string
		switch p.Kind {
		case "comment":
			continue
		case "shorthand_property_identifier":
			key = p.Text
		case "pair":
			k := p.Fields["key"]
			switch {
			case k == nil:
				return nil
			case k.Kind == "property_identifier" || k.Kind == "identifier":
				key = k.Text
			case k.Kind == "string":
				text, ok := jsString(k.Text)
				if !ok {
					return nil
				}
				key = text
			default:
				return nil
			}
			if v := p.Fields["value"]; v != nil && v.Kind == "arrow_function" {
				if out == nil {
					out = map[*parse.Node]string{}
				}
				out[v] = key
			}
		default:
			return nil
		}
		if keys[key] || key == "__proto__" {
			return nil
		}
		keys[key] = true
	}
	return out
}

// variableIdentity returns the identity of the variable node declared by
// declarator ("" when the binding has none, e.g. it is not exported).
func variableIdentity(out *Facts, declarator *parse.Node) string {
	if out == nil {
		return ""
	}
	s := span(declarator)
	for _, n := range out.Nodes {
		if n.Kind == "variable" && n.Span != nil && n.Span.StartLine == s.StartLine && n.Span.EndLine == s.EndLine && n.Span.EndColumn == s.EndColumn {
			return n.Identity
		}
	}
	return ""
}

// memberCallName returns the property name of the member call `O.m(…)`
// whose object is the identifier at the end of stack (callKind "member"),
// or "" for a computed member.
func memberCallName(stack []*parse.Node) string {
	at := len(stack) - 1
	for at > 0 && transparentKind(stack[at-1].Kind) {
		at--
	}
	if at == 0 {
		return ""
	}
	parent := stack[at-1]
	if parent.Kind != "member_expression" {
		return ""
	}
	if p := parent.Fields["property"]; p != nil && p.Kind == "property_identifier" {
		return p.Text
	}
	return ""
}

// builderObjectPattern returns the properties of parameter item when it is
// an object pattern row UB-3 reads (pattern is its pattern node, nil for
// a JavaScript parameter that is the pattern itself): no default for the
// whole parameter, and only `key`, `key = literal`, `key: name` and
// `key: name = literal` entries with distinct names. Anything else (a
// rest element, a nested pattern, a computed key, a non-literal default)
// returns false.
func builderObjectPattern(item, pattern *parse.Node, m *exprMemo) ([]facts.URLPatternProperty, bool) {
	if pattern == nil {
		pattern = item
	}
	if pattern == nil || pattern.Kind != "object_pattern" || item.Fields["value"] != nil {
		return nil, false
	}
	literal := func(n *parse.Node) bool {
		return n != nil && (n.Kind == "string" || n.Kind == "number" || n.Kind == "true" || n.Kind == "false" || n.Kind == "null")
	}
	names := map[string]bool{}
	var out []facts.URLPatternProperty
	for _, c := range pattern.Children {
		var p facts.URLPatternProperty
		switch c.Kind {
		case "comment":
			continue
		case "shorthand_property_identifier_pattern":
			p = facts.URLPatternProperty{Key: c.Text, Name: c.Text}
		case "object_assignment_pattern":
			left, right := c.Fields["left"], c.Fields["right"]
			if left == nil || left.Kind != "shorthand_property_identifier_pattern" || !literal(right) {
				return nil, false
			}
			p = facts.URLPatternProperty{Key: left.Text, Name: left.Text, Default: m.url(right)}
		case "pair_pattern":
			key, value := c.Fields["key"], c.Fields["value"]
			if key == nil || value == nil {
				return nil, false
			}
			switch key.Kind {
			case "property_identifier":
				p.Key = key.Text
			case "string":
				text, ok := jsString(key.Text)
				if !ok {
					return nil, false
				}
				p.Key = text
			default:
				return nil, false
			}
			if value.Kind == "assignment_pattern" {
				if !literal(value.Fields["right"]) {
					return nil, false
				}
				p.Default = m.url(value.Fields["right"])
				value = value.Fields["left"]
			}
			if value == nil || value.Kind != "identifier" {
				return nil, false
			}
			p.Name = value.Text
		default:
			return nil, false
		}
		if names[p.Name] {
			return nil, false
		}
		names[p.Name] = true
		out = append(out, p)
	}
	return out, true
}

// patternWritten reports whether a name of the positional parameters is
// written anywhere in the function (rows PW-1 to PW-10).
func patternWritten(positional []facts.URLPatternParameter, w *paramWrites) bool {
	for _, p := range positional {
		if p.Name != "" && writtenParameter(w, p.Name) {
			return true
		}
		for _, q := range p.Properties {
			if writtenParameter(w, q.Name) {
				return true
			}
		}
	}
	return false
}
