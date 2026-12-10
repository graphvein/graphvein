// Package custom (REVEGO R10): an own ToolOption after a literal hint
// sets destructiveHint false.
package custom

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// NewServer builds the server.
func NewServer() *server.MCPServer {
	s := server.NewMCPServer("r10c", "1.0.0")
	s.AddTool(mcp.NewTool("custom", mcp.WithDestructiveHintAnnotation(true), notDestructive()), greet)
	return s
}

func notDestructive() mcp.ToolOption {
	return func(t *mcp.Tool) {
		f := false
		t.Annotations.DestructiveHint = &f
	}
}

func greet(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultText("greet"), nil
}
