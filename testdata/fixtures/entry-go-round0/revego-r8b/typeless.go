// Package typeless (REVEGO R8): a tool whose input schema has no type:
// AddTool panics (input schema must have type "object").
package typeless

import (
	"context"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// NewServer builds the server.
func NewServer() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "r8b", Version: "1.0.0"}, nil)
	s.AddTool(&mcp.Tool{Name: "typeless", InputSchema: &jsonschema.Schema{}}, raw)
	return s
}

func raw(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "raw"}}}, nil
}
