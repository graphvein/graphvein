package rpc

import (
	"regexp"
	"strings"

	"github.com/graphvein/graphvein/internal/lang/facts"
)

var (
	chainStep  = regexp.MustCompile(`^(?:\s*\??\.\s*([A-Za-z_$][\w$]*)|\s*(?:\?\.)?\[\s*(?:"([^"\\]*)"|'([^'\\]*)'|([A-Za-z_$][\w$.]*))\s*\])`)
	identifier = regexp.MustCompile(`^[A-Za-z_$][\w$]*`)
)

// ParseChain reads the text `a.b["c"]?.[D.e]!` as member accesses. A
// computed segment is a subscript_expression with an Object and its key, a
// name or a member chain, as its only part.
func ParseChain(text string) (facts.RouteExpr, bool) {
	head := identifier.FindString(text)
	if head == "" {
		return facts.RouteExpr{}, false
	}
	out := facts.RouteExpr{Kind: "identifier", Name: head, Text: head}
	rest := text[len(head):]
	for rest = strings.TrimLeft(rest, "! \t\r\n"); rest != ""; rest = strings.TrimLeft(rest, "! \t\r\n") {
		m := chainStep.FindStringSubmatch(rest)
		if m == nil {
			return facts.RouteExpr{}, false
		}
		object := out
		switch {
		case m[1] != "":
			out = facts.RouteExpr{Kind: "member_expression", Name: m[1], Object: &object}
		case m[4] != "":
			key, ok := ParseChain(m[4])
			if !ok {
				return facts.RouteExpr{}, false
			}
			out = facts.RouteExpr{Kind: "subscript_expression", Object: &object}.WithParts([]facts.RouteExpr{key})
		default:
			out = facts.RouteExpr{Kind: "member_expression", Name: m[2] + m[3], Object: &object}
		}
		rest = rest[len(m[0]):]
	}
	return out, true
}
