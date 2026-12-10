// Package iface (REVEGO2 A3, mark3labs): DeleteTools through a parameter
// of an own interface type deletes "z".
package iface

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

type deleter interface{ DeleteTools(...string) }

func del(d deleter) { d.DeleteTools("z") }

// NewServer builds the server.
func NewServer() *server.MCPServer {
	srv := server.NewMCPServer("a3b", "1")
	srv.AddTool(mcp.NewTool("z"), h1)
	srv.AddTool(mcp.NewTool("w"), h1)
	del(srv)
	return srv
}

func h1(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultText("h1"), nil
}
