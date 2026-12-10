// Package field (REVEGO2 A10): one method stores two servers in turn in
// the field srv; "x" is served by h1 on the first and by h2 on the second.
package field

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// App holds a server.
type App struct{ srv *server.MCPServer }

// Build registers on two servers held in one field.
func (a *App) Build() {
	a.srv = server.NewMCPServer("first", "1")
	a.srv.AddTool(mcp.NewTool("x"), h1)
	a.srv = server.NewMCPServer("second", "1")
	a.srv.AddTool(mcp.NewTool("x"), h2)
}

func h1(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultText("h1"), nil
}

func h2(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultText("h2"), nil
}
