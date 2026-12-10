// Package sdkanyptr (T104 second review RG2, A6; API audit row GA-834):
// the generic AddTool with an input of type *any. The any special case
// tests the unstripped In, setSchema strips the pointer and infers the
// empty schema of any, which has no type: AddTool panics (proven).
package sdkanyptr

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func hello(ctx context.Context, req *mcp.CallToolRequest, in *any) (*mcp.CallToolResult, any, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "hello"}}}, nil, nil
}

// Serve registers the tool and serves.
func Serve(ctx context.Context, t mcp.Transport) {
	s := mcp.NewServer(&mcp.Implementation{Name: "sdkanyptr", Version: "1"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "hello"}, hello)
	_ = s.Run(ctx, t)
}
