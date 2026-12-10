// Package schema (REVEGO2 open point, go-sdk): a conditional registration
// whose input schema comes from a call returning a string schema: the
// program starts, every run that registers "extra" panics.
package schema

import (
	"context"
	"os"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func strSchema() *jsonschema.Schema { return &jsonschema.Schema{Type: "string"} }

// NewServer builds the server.
func NewServer() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "opa", Version: "1"}, nil)
	s.AddTool(&mcp.Tool{Name: "base", InputSchema: &jsonschema.Schema{Type: "object"}}, raw)
	if os.Getenv("ENTRY_FIXTURE_EXTRA") != "" {
		s.AddTool(&mcp.Tool{Name: "extra", InputSchema: strSchema()}, raw)
	}
	return s
}

func raw(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "raw"}}}, nil
}
