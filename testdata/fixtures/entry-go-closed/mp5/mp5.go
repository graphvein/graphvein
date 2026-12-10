// Package mp5 (P5, open point): conditional registrations whose checks
// are not proven: a schema from a call, an input type with a chan field.
// Every run that registers them panics, so no handler is claimed.
package mp5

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

func strSchema() *jsonschema.Schema { return &jsonschema.Schema{Type: "string"} }

// NewServer builds the server.
func NewServer() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "mp5", Version: "1"}, nil)
	s.AddTool(&mcp.Tool{Name: "base", InputSchema: &jsonschema.Schema{Type: "object"}}, raw)
	if os.Getenv("ENTRY_FIXTURE_EXTRA") != "" {
		s.AddTool(&mcp.Tool{Name: "extra", InputSchema: strSchema()}, raw)
	}
	if os.Getenv("ENTRY_FIXTURE_BAD") != "" {
		mcp.AddTool(s, &mcp.Tool{Name: "bad"}, hb)
	}
	return s
}

func raw(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "raw"}}}, nil
}

func hb(ctx context.Context, req *mcp.CallToolRequest, in Bad) (*mcp.CallToolResult, any, error) {
	return nil, nil, nil
}
