// Package m3consttrue (T104 unit GF9, predeclared identifiers): the
// package declares a constant named true whose value is false, so the
// hint options state that the tool hinted is neither read-only nor
// destructive.
package m3consttrue

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

const true = 1 == 2

func h1(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var ok error
	return mcp.NewToolResultText("h1"), ok
}

// Serve registers hinted and serves on stdio.
func Serve() {
	s := server.NewMCPServer("m3consttrue", "1")
	s.AddTool(mcp.NewTool("hinted", mcp.WithReadOnlyHintAnnotation(true), mcp.WithDestructiveHintAnnotation(true)), h1)
	_ = server.ServeStdio(s)
}
