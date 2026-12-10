package mb4

import (
	"context"
	"testing"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMark3labs(t *testing.T) {
	s := server.NewMCPServer("test", "1")
	s.AddTool(mcp.NewTool("tm3"), h1)
	s.Use(func(next server.ToolHandlerFunc) server.ToolHandlerFunc { return next })
}

func TestSDK(t *testing.T) {
	g := sdk.NewServer(&sdk.Implementation{Name: "test", Version: "1"}, nil)
	g.AddTool(&sdk.Tool{Name: "tsdk", InputSchema: &jsonschema.Schema{Type: "object"}}, raw)
	wrap(g)
}

func raw(ctx context.Context, req *sdk.CallToolRequest) (*sdk.CallToolResult, error) {
	return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: "raw"}}}, nil
}
