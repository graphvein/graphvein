// Package sdkpropstr (T104 second review RG2, A4; API audit row GA-834):
// the generic AddTool decodes a provided map schema into
// *jsonschema.Schema; "properties" holding a string fails to decode and
// panics. A value of another JSON type is outside the accepted shape S1-P:
// not evaluated (EA-3), no panic claimed.
package sdkpropstr

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// In is the input type.
type In struct {
	Q string `json:"q"`
}

func hello(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "hello"}}}, nil, nil
}

// Serve registers the tool and serves.
func Serve(ctx context.Context, t mcp.Transport) {
	s := mcp.NewServer(&mcp.Implementation{Name: "sdkpropstr", Version: "1"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "hello", InputSchema: map[string]any{"type": "object", "properties": "q"}}, hello)
	_ = s.Run(ctx, t)
}
