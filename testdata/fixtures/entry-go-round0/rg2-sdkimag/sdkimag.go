// Package sdkimag (T104 second review RG2, A5; API audit row GA-1003): a
// map schema holding a value JSON cannot encode (a complex number):
// Server.AddTool panics. The keyword is outside the accepted shape S1-P:
// not evaluated (EA-3), no panic claimed.
package sdkimag

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func hello(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "hello"}}}, nil
}

// Serve registers the tool and serves.
func Serve(ctx context.Context, t mcp.Transport) {
	s := mcp.NewServer(&mcp.Implementation{Name: "sdkimag", Version: "1"}, nil)
	s.AddTool(&mcp.Tool{Name: "hello", InputSchema: map[string]any{"type": "object", "x-weight": 1i}}, hello)
	_ = s.Run(ctx, t)
}
