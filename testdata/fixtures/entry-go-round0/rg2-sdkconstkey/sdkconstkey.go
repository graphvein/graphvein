// Package sdkconstkey (T104 second review RG2, A3; API audit row
// GA-1003): a map schema whose "type" key is spelled with a constant. The
// tool is served; the key is no string literal: not evaluated (EA-3), no
// panic claimed.
package sdkconstkey

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const keyType = "type"

func hello(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "hello"}}}, nil
}

// Serve registers the tool and serves.
func Serve(ctx context.Context, t mcp.Transport) {
	s := mcp.NewServer(&mcp.Implementation{Name: "sdkconstkey", Version: "1"}, nil)
	s.AddTool(&mcp.Tool{Name: "hello", InputSchema: map[string]any{keyType: "object"}}, hello)
	_ = s.Run(ctx, t)
}
