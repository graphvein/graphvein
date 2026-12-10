// Package ma14 (A14): go.mod requires go-sdk v1.9.0 and replaces it
// with v0.2.0, where a tool without a schema only logs: no panic is
// claimed, the version is unknown.
package ma14

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// NewServer builds the server.
func NewServer() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "ma14", Version: "1"}, nil)
	s.AddTool(&mcp.Tool{Name: "noschema"}, raw)
	return s
}

func raw(ctx context.Context, ss *mcp.ServerSession, params *mcp.CallToolParamsFor[map[string]any]) (*mcp.CallToolResultFor[any], error) {
	return &mcp.CallToolResultFor[any]{Content: []mcp.Content{&mcp.TextContent{Text: "raw"}}}, nil
}
