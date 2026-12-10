// Package sdknilimpl (T104 unit GF9, predeclared identifiers): a
// package-level var named nil holds an Implementation, so NewServer(nil,
// ..) gets that Implementation and does not panic: the tool listed is
// served (h).
package sdknilimpl

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var nil = &mcp.Implementation{Name: "sdknilimpl", Version: "1"}

func h(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	var ok error
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "h"}}}, ok
}

// Serve registers listed and serves it.
func Serve(ctx context.Context, t mcp.Transport) {
	s := mcp.NewServer(nil, &mcp.ServerOptions{})
	s.AddTool(&mcp.Tool{Name: "listed", InputSchema: map[string]any{"type": "object"}}, h)
	_ = s.Run(ctx, t)
}
