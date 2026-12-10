// Package chanin (REVEGO2 open point, go-sdk): a conditional generic
// registration whose input struct has a chan field: every run that
// registers "bad" panics (the inference does not support chan int).
package chanin

import (
	"context"
	"os"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Bad has a field the inference refuses.
type Bad struct {
	C chan int `json:"c"`
}

// NewServer builds the server.
func NewServer() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "opb", Version: "1"}, nil)
	s.AddTool(&mcp.Tool{Name: "base", InputSchema: &jsonschema.Schema{Type: "object"}}, raw)
	if os.Getenv("ENTRY_FIXTURE_EXTRA") != "" {
		mcp.AddTool(s, &mcp.Tool{Name: "bad"}, hb)
	}
	return s
}

func raw(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "raw"}}}, nil
}

func hb(ctx context.Context, req *mcp.CallToolRequest, in Bad) (*mcp.CallToolResult, any, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "hb"}}}, nil, nil
}
