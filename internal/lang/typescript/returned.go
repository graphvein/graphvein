package typescript

import (
	"slices"

	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/parse"
)

// clientParameters are the parameters of the function n, with the writes the
// rows PW-1 to PW-10 find.
func clientParameters(m *exprMemo, n *parse.Node, writes map[pwKey]*paramWrites) []facts.ClientParameter {
	p := n.Fields["parameters"]
	if p == nil {
		p = n.Fields["parameter"]
	}
	if p == nil {
		return nil
	}
	items := p.Children
	if p.Kind == "identifier" {
		items = []*parse.Node{p}
	}
	written := writes[pwKey{n.Start, n.Kind}]
	var parameters []facts.ClientParameter
	for _, item := range items {
		name := item.Fields["pattern"]
		if name == nil {
			name = item.Fields["name"]
		}
		if item.Kind == "identifier" {
			name = item
		}
		if name != nil && name.Kind == "identifier" {
			parameters = append(parameters, facts.ClientParameter{Name: name.Text, Default: m.url(item.Fields["value"])})
		} else if item.Kind != "comment" {
			parameters = append(parameters, facts.ClientParameter{Pattern: parameterPattern(m, item, written)})
		}
	}
	markWritten(parameters, written)
	return parameters
}

// returnedFunction is the function a call of n gives (row RF-2): the body of
// an arrow function, or what the last statement of its block returns when no
// other statement returns. An async function gives a promise and a generator
// an iterator, a call of a returned generator runs nothing, and a getter runs
// without a call: nil.
func returnedFunction(n *parse.Node) *parse.Node {
	if asyncFunction(n) || slices.Contains(n.Tokens, "get") {
		return nil
	}
	body := n.Fields["body"]
	if body == nil {
		return nil
	}
	value := body
	if body.Kind == "statement_block" {
		statements := slices.DeleteFunc(slices.Clone(body.Children), func(c *parse.Node) bool { return c.Kind == "comment" })
		if len(statements) == 0 || countReturns(body) != 1 {
			return nil
		}
		last := statements[len(statements)-1]
		if last.Kind != "return_statement" {
			return nil
		}
		value = nil
		for _, c := range last.Children {
			if c.Kind != "comment" {
				value = c
				break
			}
		}
	}
	value = unwrapTransparent(value)
	if value == nil || value.Kind != "arrow_function" && value.Kind != "function_expression" || slices.Contains(value.Tokens, "*") {
		return nil
	}
	return value
}
