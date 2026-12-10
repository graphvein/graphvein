// Package twotitles (REVEGO R10): WithToolTitle and WithTitleAnnotation:
// the tool title "Real" is the one clients show.
package twotitles

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// NewServer builds the server.
func NewServer() *server.MCPServer {
	s := server.NewMCPServer("r10d", "1.0.0")
	s.AddTool(mcp.NewTool("twotitles", mcp.WithToolTitle("Real"), mcp.WithTitleAnnotation("Ann")), greet)
	return s
}

func greet(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultText("greet"), nil
}
