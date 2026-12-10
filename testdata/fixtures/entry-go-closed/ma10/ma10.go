// Package ma10 (A10): a field holds one server only between stores to
// it. build serves "x" with h1 on the first server and with h2 on the
// second; rebuild stores the field in a helper between two
// registrations (no verdict).
package ma10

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

func (a *App) reset() { a.srv = server.NewMCPServer("third", "1") }

// Rebuild registers "y" before and after a helper that stores the field (oracle: after Build).
func (a *App) Rebuild() {
	a.srv.AddTool(mcp.NewTool("y"), h1)
	a.reset()
	a.srv.AddTool(mcp.NewTool("y"), h2)
}

func h1(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultText("h1"), nil
}

func h2(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultText("h2"), nil
}

func job(ctx context.Context, req mcp.CallToolRequest) (*mcp.CreateTaskResult, error) {
	return &mcp.CreateTaskResult{Task: mcp.Task{TaskId: "job"}}, nil
}
