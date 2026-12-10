// Package ma9 (A9): ma9_test.go registers "x" as a task tool on the
// production server: a test file is not part of the program, "x" is
// served by h1.
package ma9

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

var srv = server.NewMCPServer("ma9", "1", server.WithTaskCapabilities(true, true, true))

func init() { srv.AddTool(mcp.NewTool("x"), h1) }

// Server returns the server.
func Server() *server.MCPServer { return srv }

func h1(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultText("h1"), nil
}

func h2(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultText("h2"), nil
}

func job(ctx context.Context, req mcp.CallToolRequest) (*mcp.CreateTaskResult, error) {
	return &mcp.CreateTaskResult{Task: mcp.Task{TaskId: "job"}}, nil
}
