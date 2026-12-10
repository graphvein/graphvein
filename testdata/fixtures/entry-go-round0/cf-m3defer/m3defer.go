// Package m3defer (mark3labs/mcp-go; grammar rows GG-97, GG-116; claim
// rows EMG-C1; T104 verification VF, A5 and A7): registrations deferred in
// the function that serves run after ServeStdio returns, and one in a
// function literal behind the literal false never runs: only 'base' is
// listed.
package m3defer

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

func h1(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultText("h1"), nil
}

// Serve registers 'base' and serves on stdio.
func Serve() {
	s := server.NewMCPServer("m3defer", "1")
	s.AddTool(mcp.NewTool("base"), h1)
	_ = false && func() bool { s.AddTool(mcp.NewTool("never"), h1); return true }()
	defer s.AddTool(mcp.NewTool("late"), h1)
	defer func() { s.AddTool(mcp.NewTool("late2"), h1) }()
	_ = server.ServeStdio(s)
}
