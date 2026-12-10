// Package strlit (rules "String literals" of the Go claim file; T104
// second review RG2, D2): tool names spelled with escapes, as raw
// literals and as `+` over package constants are the strings the compiler
// builds: "café", "two\nlines" and "pre_post".
package strlit

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const pre = "pre_"

const post = pre + "post"

func h(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "h"}}}, nil
}

// Serve registers the three tools.
func Serve(ctx context.Context, t mcp.Transport) {
	s := mcp.NewServer(&mcp.Implementation{Name: "strlit", Version: "1"}, nil)
	s.AddTool(&mcp.Tool{Name: "café", InputSchema: map[string]any{"type": "object"}}, h)
	s.AddTool(&mcp.Tool{Name: `two
lines`, InputSchema: map[string]any{"type": "object"}}, h)
	s.AddTool(&mcp.Tool{Name: post, InputSchema: map[string]any{"type": "object"}}, h)
	_ = s.Run(ctx, t)
}
