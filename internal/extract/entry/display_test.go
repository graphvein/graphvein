package entry

import (
	"testing"

	"github.com/graphvein/graphvein/internal/contract"
)

// TestDisplayName checks the names views show for commands and tools: what
// the user types or sees, never the node's internal name.
func TestDisplayName(t *testing.T) {
	cases := []struct {
		node contract.Node
		want string
	}{
		{contract.Node{Kind: KindCommand, Name: "CLI docs find", Attributes: map[string]any{"program": "docs-tool", "path": []any{"docs", "find"}}}, "docs-tool docs find"},
		{contract.Node{Kind: KindCommand, Name: "CLI docs find", Attributes: map[string]any{"program": nil, "path": []any{"docs", "find"}}}, "docs find"},
		{contract.Node{Kind: KindCommand, Name: "CLI", Attributes: map[string]any{"program": "docs-tool", "path": []any{}}}, "docs-tool"},
		{contract.Node{Kind: KindCommand, Name: "CLI", Attributes: map[string]any{"program": nil, "path": []string{}}}, "(program root)"},
		{contract.Node{Kind: KindTool, Name: "TOOL search_docs", Attributes: map[string]any{"name": "search_docs"}}, "search_docs"},
		{contract.Node{Kind: KindTool, Name: "TOOL x", Attributes: map[string]any{}}, "TOOL x"},
		{contract.Node{Kind: "route", Name: "ANY /docs/search"}, "ANY /docs/search"},
	}
	for _, c := range cases {
		if got := DisplayName(c.node); got != c.want {
			t.Errorf("DisplayName(%s %q) = %q, want %q", c.node.Kind, c.node.Name, got, c.want)
		}
	}
}
