// Package strmap (REVEGO2 A11): a map input schema of type string:
// AddTool panics (input schema must have type "object").
package strmap

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// NewServer builds the server.
func NewServer() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "a11a", Version: "1"}, nil)
	s.AddTool(&mcp.Tool{Name: "strmap", InputSchema: map[string]any{"type": "string"}}, raw)
	return s
}

func raw(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "raw"}}}, nil
}
