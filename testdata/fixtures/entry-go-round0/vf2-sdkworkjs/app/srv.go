// Package sdkworkjs (T104 verification VF2, A4): the go.work uses a
// module carrying jsonschema-go's path, which supplies the library's code.
package sdkworkjs

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type In struct {
	Q string `json:"q"`
}

func h(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "h"}}}, nil, nil
}

// Serve registers workjs on a new server and serves it.
func Serve(ctx context.Context, t mcp.Transport) {
	s := mcp.NewServer(&mcp.Implementation{Name: "workjs", Version: "1"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "workjs"}, h)
	_ = s.Run(ctx, t)
}
