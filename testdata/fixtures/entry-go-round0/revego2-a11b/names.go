// Package names (REVEGO2 A11): the generic AddTool with an input of a
// named slice type: the inferred schema is an array, AddTool panics.
package names

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Names is a named slice.
type Names []string

// NewServer builds the server.
func NewServer() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "a11b", Version: "1"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "names"}, hn)
	return s
}

func hn(ctx context.Context, req *mcp.CallToolRequest, in Names) (*mcp.CallToolResult, any, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "hn"}}}, nil, nil
}
