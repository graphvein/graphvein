// Package ma2v (A2 variant, go-sdk): RemoveTools as a method value.
package ma2v

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// NewServer builds the server.
func NewServer() *mcp.Server {
	srv := mcp.NewServer(&mcp.Implementation{Name: "ma2v", Version: "1"}, nil)
	mcp.AddTool(srv, &mcp.Tool{Name: "x"}, h1)
	mcp.AddTool(srv, &mcp.Tool{Name: "y"}, h1)
	rm := srv.RemoveTools
	rm("y")
	return srv
}

type In struct {
	Q string `json:"q"`
}

func text(s string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: s}}}
}

func h1(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
	return text("h1"), nil, nil
}

func h2(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
	return text("h2"), nil, nil
}
