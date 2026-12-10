// Package sdknewvar (T104 unit GF8, VF2 A1 variant): a package-level var
// named new holds a function returning a pointer to the negation of its
// argument, so DestructiveHint: new(true) points to false: the tool hint is
// listed as not destructive.
package sdknewvar

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

var new = func(b bool) *bool {
	v := !b
	return &v
}

func h(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "h"}}}, nil
}

// Serve registers hinted and serves it.
func Serve(ctx context.Context, t mcp.Transport) {
	s := mcp.NewServer(&mcp.Implementation{Name: "sdknewvar", Version: "1"}, nil)
	s.AddTool(&mcp.Tool{Name: "hinted", InputSchema: map[string]any{"type": "object"}, Annotations: &mcp.ToolAnnotations{DestructiveHint: new(true)}}, h)
	_ = s.Run(ctx, t)
}
