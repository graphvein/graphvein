// Package stringin (REVEGO R8): the generic AddTool with a handler whose
// input is a string: the inferred schema is not an object, AddTool
// panics.
package stringin

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// NewServer builds the server.
func NewServer() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "r8c", Version: "1.0.0"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "stringin"}, stringIn)
	return s
}

func stringIn(ctx context.Context, req *mcp.CallToolRequest, in string) (*mcp.CallToolResult, any, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "stringIn"}}}, nil, nil
}
