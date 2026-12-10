// Package optvar (REVEGO R10): an option held in a variable, applied
// after a literal hint: readOnlyHint is false.
package optvar

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// NewServer builds the server.
func NewServer() *server.MCPServer {
	s := server.NewMCPServer("r10b", "1.0.0")
	ro := mcp.WithReadOnlyHintAnnotation(false)
	s.AddTool(mcp.NewTool("optvar", mcp.WithReadOnlyHintAnnotation(true), ro), greet)
	return s
}

func greet(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultText("greet"), nil
}
