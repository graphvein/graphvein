package entry

import (
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
)

// DisplayName is what a user types or sees for a CLI command or MCP tool
// node: a command as "<program> <path>" (the path alone when the program
// is not proven, the program alone for its root, "(program root)" when
// neither is known), a tool as its tool name. The node's own name ("CLI docs find", "TOOL search_docs") is an
// internal label that keeps identities apart, so views that name an entry
// point to a person use this instead. Any other node keeps its name (a
// route's is already its method and path).
func DisplayName(n contract.Node) string {
	switch n.Kind {
	case KindCommand:
		var parts []string
		if p, ok := n.Attributes["program"].(string); ok && p != "" {
			parts = append(parts, p)
		}
		switch path := n.Attributes["path"].(type) {
		case []any:
			for _, x := range path {
				if s, ok := x.(string); ok && s != "" {
					parts = append(parts, s)
				}
			}
		case []string:
			for _, s := range path {
				if s != "" {
					parts = append(parts, s)
				}
			}
		}
		if len(parts) > 0 {
			return strings.Join(parts, " ")
		}
		// A root whose program is not proven: the CLI tab's words.
		return "(program root)"
	case KindTool:
		if s, ok := n.Attributes["name"].(string); ok && s != "" {
			return s
		}
	}
	return n.Name
}
