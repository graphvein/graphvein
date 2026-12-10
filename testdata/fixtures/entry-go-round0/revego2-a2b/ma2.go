// Package ma2 (A2): DeleteTools taken as a method value deletes "y":
// the server is used where the rows cannot follow it, its tools may
// change at run time (no handler edge).
package ma2

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// NewServer builds the server.
func NewServer() *server.MCPServer {
	srv := server.NewMCPServer("ma2", "1")
	srv.AddTool(mcp.NewTool("x"), h1)
	srv.AddTool(mcp.NewTool("y"), h1)
	del := srv.DeleteTools
	del("y")
	return srv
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
