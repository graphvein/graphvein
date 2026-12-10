// Package deflit (REVEGO2 V-R14): a deferred function literal registers
// the first of two same-named tools; it runs last and wins.
package deflit

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// NewServer builds the server.
func NewServer() *server.MCPServer {
	s := server.NewMCPServer("vr14", "1.0.0")
	defer func() {
		s.AddTool(mcp.NewTool("x"), first)
	}()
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
