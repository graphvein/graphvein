// Package sdkschemabool (T104 unit GF9, predeclared identifiers): the
// package declares a string constant named true, so the input schema's
// additionalProperties holds "yes", not a boolean; AddTool registers the
// tool all the same (go-sdk v1.8.0 and v1.9.0) and the server lists it.
package sdkschemabool

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const true = "yes"

func h(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "h"}}}, nil
}

// Serve registers strict and serves it.
func Serve(ctx context.Context, t mcp.Transport) {
	s := mcp.NewServer(&mcp.Implementation{Name: "sdkschemabool", Version: "1"}, nil)
	s.AddTool(&mcp.Tool{Name: "strict", InputSchema: map[string]any{"type": "object", "additionalProperties": true}}, h)
	_ = s.Run(ctx, t)
}
