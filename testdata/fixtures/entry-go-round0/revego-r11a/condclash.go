// Package condclash (REVEGO R11): a name registered as a task tool only
// in a branch on an unset variable: no panic, "t" is served by greet.
package condclash

import (
	"context"
	"os"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// NewServer builds the server.
func NewServer() *server.MCPServer {
	s := server.NewMCPServer("r11a", "1.0.0", server.WithTaskCapabilities(true, true, true))
	s.AddTool(mcp.NewTool("t"), greet)
	if os.Getenv("ENTRY_FIXTURE_TASKS") != "" {
		s.AddTaskTool(mcp.NewTool("t"), job)
	}
	return s
}

func job(ctx context.Context, req mcp.CallToolRequest) (*mcp.CreateTaskResult, error) {
	return &mcp.CreateTaskResult{Task: mcp.Task{TaskId: "job"}}, nil
}

func greet(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultText("greet"), nil
}
