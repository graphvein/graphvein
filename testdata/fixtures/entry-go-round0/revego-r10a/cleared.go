// Package cleared (REVEGO R10): WithoutDefaultAnnotations after a
// read-only hint and a title annotation: no annotations, no title.
package cleared

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// NewServer builds the server.
func NewServer() *server.MCPServer {
	s := server.NewMCPServer("r10a", "1.0.0")
	s.AddTool(mcp.NewTool("cleared", mcp.WithReadOnlyHintAnnotation(true), mcp.WithTitleAnnotation("Ann"), mcp.WithoutDefaultAnnotations()), greet)
	return s
}

func greet(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultText("greet"), nil
}
