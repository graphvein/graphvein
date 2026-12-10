// Package mb4 (P6, P8, GC finding 2): middleware added in test files
// reaches the servers of the package's test build. The production server
// has none: "prod" keeps its handler as a fact. mb4_test.go's mark3labs
// server gets tool middleware through Use in the same test, its go-sdk
// server receiving middleware through a helper of another test file:
// their test tools' handlers are unproven in the fact tier (EA-4 in the
// inferred tier).
package mb4

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// NewServer builds the production server.
func NewServer() *server.MCPServer {
	s := server.NewMCPServer("mb4", "1")
	s.AddTool(mcp.NewTool("prod"), h1)
	return s
}

func h1(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultText("h1"), nil
}
