// Package titled (REVEGO R13): WithToolTitle as the only title option.
package titled

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// NewServer builds the server.
func NewServer() *server.MCPServer {
	s := server.NewMCPServer("r13b", "1.0.0")
	s.AddTool(mcp.NewTool("titled", mcp.WithToolTitle("T")), greet)
	return s
}

func greet(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultText("greet"), nil
}
