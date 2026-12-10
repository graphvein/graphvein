// Package mcpcheck: an audited call whose startup check the rows do not
// evaluate (go-sdk's AddResource panics on a URI url.Parse rejects; the
// URI comes from a function): the server's handlers are unproven in the
// fact tier and hold under EA-3 in the inferred tier.
package mcpcheck

import (
	"context"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func uri() string { return "file:///notes" }

// NewServer builds the server.
func NewServer() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "mcpcheck", Version: "1"}, nil)
	s.AddResource(&mcp.Resource{URI: uri(), Name: "notes"}, read)
	s.AddTool(&mcp.Tool{Name: "ping", InputSchema: &jsonschema.Schema{Type: "object"}}, ping)
	return s
}

func read(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
	return &mcp.ReadResourceResult{}, nil
}

func ping(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "ping"}}}, nil
}
