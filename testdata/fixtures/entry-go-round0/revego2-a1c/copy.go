// Package copy (REVEGO2 A1, go-sdk): a tool definition copied to u and
// renamed through the copy: the server lists "b" without a read-only hint.
package copy

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// In is the tool's input.
type In struct {
	Q string `json:"q"`
}

// NewServer builds the server.
func NewServer() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "a1c", Version: "1"}, nil)
	t := &mcp.Tool{Name: "a", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true}}
	u := t
	u.Name = "b"
	u.Annotations = &mcp.ToolAnnotations{}
	mcp.AddTool(s, t, g1)
	return s
}

func g1(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "g1"}}}, nil, nil
}
