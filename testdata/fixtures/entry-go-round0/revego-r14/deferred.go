// Package deferred (REVEGO R14): a deferred registration of "x" runs
// after the second, so "x" is served by first.
package deferred

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// NewServer builds the server.
func NewServer() *server.MCPServer {
	s := server.NewMCPServer("r14", "1.0.0")
	defer s.AddTool(mcp.NewTool("x"), first)
	s.AddTool(mcp.NewTool("x"), second)
	return s
}

func first(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultText("first"), nil
}

func second(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultText("second"), nil
}

func greet(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultText("greet"), nil
}
