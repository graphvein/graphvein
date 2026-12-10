// Package opts (REVEGO2 V-R10): an option from an index expression after
// a hint; WithToolTitle then WithToolAnnotation; an option the rows skip
// with a non-literal argument.
package opts

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// NewServer builds the server.
func NewServer() *server.MCPServer {
	s := server.NewMCPServer("vr10", "1.0.0")
	list := []mcp.ToolOption{mcp.WithReadOnlyHintAnnotation(false)}
	s.AddTool(mcp.NewTool("indexed", mcp.WithReadOnlyHintAnnotation(true), list[0]), greet)
	s.AddTool(mcp.NewTool("replaced", mcp.WithToolTitle("Real"), mcp.WithToolAnnotation(mcp.ToolAnnotation{Title: "Ann"})), greet)
	desc := "described"
	s.AddTool(mcp.NewTool("inert", mcp.WithReadOnlyHintAnnotation(true), mcp.WithDescription(desc)), greet)
	return s
}

func greet(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultText("greet"), nil
}
