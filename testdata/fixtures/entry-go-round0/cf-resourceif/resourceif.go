// Package resourceif (startup checks, go-sdk's AddResource): a resource
// whose URI comes from a call is added in a branch. The check may run on
// some serving run and is not evaluated: the server's handlers are
// unproven in the fact tier and rest on EA-3 in the inferred tier (the URI
// parses: the server serves in both runs).
package resourceif

import (
	"context"
	"os"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func uri() string { return "file:///notes" }

// NewServer builds the server.
func NewServer() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "resourceif", Version: "1"}, nil)
	if os.Getenv("ENTRY_FIXTURE_EXTRA") != "" {
		s.AddResource(&mcp.Resource{URI: uri(), Name: "notes"}, read)
	}
	s.AddTool(&mcp.Tool{Name: "base", InputSchema: &jsonschema.Schema{Type: "object"}}, raw)
	return s
}

func read(ctx context.Context, req *mcp.ReadResourceRequest) (*mcp.ReadResourceResult, error) {
	return &mcp.ReadResourceResult{}, nil
}

func raw(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "raw"}}}, nil
}
