// Package ma12 (A12, P7): "x" is deleted between its registration as a
// tool and as a task tool, so nothing panics; "y" is deleted through a
// helper between the two.
package ma12

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// NewServer builds the server.
func NewServer() *server.MCPServer {
	s := server.NewMCPServer("ma12", "1", server.WithTaskCapabilities(true, true, true))
	s.AddTool(mcp.NewTool("x"), h1)
	s.DeleteTools("x")
	s.AddTaskTool(mcp.NewTool("x", mcp.WithTaskSupport(mcp.TaskSupportRequired)), job)
	s.AddTool(mcp.NewTool("y"), h1)
	drop(s)
	s.AddTaskTool(mcp.NewTool("y", mcp.WithTaskSupport(mcp.TaskSupportRequired)), job)
	return s
}

func drop(s *server.MCPServer) { s.DeleteTools("y") }

func h1(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultText("h1"), nil
}

func h2(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultText("h2"), nil
}

func job(ctx context.Context, req mcp.CallToolRequest) (*mcp.CreateTaskResult, error) {
	return &mcp.CreateTaskResult{Task: mcp.Task{TaskId: "job"}}, nil
}
