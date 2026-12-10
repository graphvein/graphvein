// Package clashif (startup checks, mark3labs' task-tool clash): "t" is
// registered as a task tool and as a tool, each in its own branch. The
// clash may happen on some serving run and the rows do not evaluate
// whether both run: the server's handlers are unproven in the fact tier
// and rest on EA-3 in the inferred tier (the extra run registers both and
// panics; the base run serves "u").
package clashif

import (
	"context"
	"os"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// NewServer builds the server.
func NewServer() *server.MCPServer {
	s := server.NewMCPServer("clashif", "1.0.0", server.WithTaskCapabilities(true, true, true))
	s.AddTool(mcp.NewTool("u"), greet)
	if os.Getenv("ENTRY_FIXTURE_TASKS") != "" {
		s.AddTaskTool(mcp.NewTool("t", mcp.WithTaskSupport(mcp.TaskSupportRequired)), job)
	}
	if os.Getenv("ENTRY_FIXTURE_EXTRA") != "" {
		s.AddTool(mcp.NewTool("t"), greet)
	}
	return s
}

func job(ctx context.Context, req mcp.CallToolRequest) (*mcp.CreateTaskResult, error) {
	return &mcp.CreateTaskResult{Task: mcp.Task{TaskId: "job"}}, nil
}

func greet(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultText("greet"), nil
}
