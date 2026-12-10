// Package ma3 (A3): DeleteTools through an interface parameter, and
// through a struct embedding the server: "z" may be deleted.
package ma3

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

type deleter interface{ DeleteTools(...string) }

type wrap struct{ *server.MCPServer }

func del(d deleter) { d.DeleteTools("z") }

// NewServer builds the server.
func NewServer() *server.MCPServer {
	srv := server.NewMCPServer("ma3", "1")
	srv.AddTool(mcp.NewTool("z"), h1)
	srv.AddTool(mcp.NewTool("w"), h1)
	del(srv)
	return srv
}

// NewWrapped builds a server deleted through an embedding struct.
func NewWrapped() *server.MCPServer {
	srv := server.NewMCPServer("ma3w", "1")
	srv.AddTool(mcp.NewTool("v"), h1)
	w := wrap{srv}
	w.DeleteTools("v")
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
