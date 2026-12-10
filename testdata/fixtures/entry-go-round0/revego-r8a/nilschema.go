// Package nilschema (REVEGO R8): a tool whose input schema is a literal
// nil: AddTool panics (missing input schema).
package nilschema

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// NewServer builds the server.
func NewServer() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "r8a", Version: "1.0.0"}, nil)
	s.AddTool(&mcp.Tool{Name: "nilschema", InputSchema: nil}, raw)
	return s
}

func raw(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "raw"}}}, nil
}
