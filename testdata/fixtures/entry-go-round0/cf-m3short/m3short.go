// Package m3short (grammar row GG-116; T104 review RG, A1): an MCP tool
// registered only through the right operand of && or || is conditional
// (the extra run takes it) or, behind a literal that decides the result,
// never registered.
package m3short

import (
	"context"
	"os"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

func h1(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultText("h1"), nil
}

func addX(s *server.MCPServer) bool { s.AddTool(mcp.NewTool("x"), h1); return true }
func addY(s *server.MCPServer) bool { s.AddTool(mcp.NewTool("y"), h1); return true }

// Serve builds and serves the server.
func Serve() {
	s := server.NewMCPServer("m3short", "1.0.0")
	s.AddTool(mcp.NewTool("base"), h1)
	_ = os.Getenv("ENTRY_FIXTURE_EXTRA") != "" && addX(s)
	_ = false && addY(s)
	_ = server.ServeStdio(s)
}
