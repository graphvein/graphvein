// Package oldsdk registers a tool without an input schema on go-sdk v0.2.0,
// which only logs (server.go:123-131): outside the versions the rows read,
// the registration is kept with an unknown version basis (P5, R12).
package oldsdk

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// NewServer builds the server.
func NewServer() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "old", Version: "1.0.0"}, nil)
	s.AddTool(&mcp.Tool{Name: "old"}, raw)
	return s
}

func raw(ctx context.Context, ss *mcp.ServerSession, params *mcp.CallToolParamsFor[map[string]any]) (*mcp.CallToolResultFor[any], error) {
	return &mcp.CallToolResultFor[any]{Content: []mcp.Content{&mcp.TextContent{Text: "raw"}}}, nil
}
