// Package srv (A14 variant): a workspace: the selected mark3labs
// version is not read.
package srv

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// NewServer builds the server.
func NewServer() *server.MCPServer {
	s := server.NewMCPServer("ma14w", "1")
	s.AddTool(mcp.NewTool("x"), h1)
	return s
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
