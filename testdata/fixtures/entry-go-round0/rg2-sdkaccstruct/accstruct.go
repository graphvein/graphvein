// Package sdkaccstruct (go-sdk startup check S1, API audit rows GA-834 and
// GA-1003; T104 second review RG2, A4): a provided *jsonschema.Schema
// literal of the accepted shape (every element keyed by a listed field
// with a literal value of its type) passes Server.AddTool's checks and,
// on the generic AddTool, Resolve: every tool is served.
package sdkaccstruct

import (
	"context"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// In is the generic handler's input.
type In struct {
	Q string `json:"q"`
}

func raw(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "raw"}}}, nil
}

func typed(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "typed"}}}, nil, nil
}

// ServeMethod registers through the method: every accepted field.
func ServeMethod(ctx context.Context, t mcp.Transport) {
	s := mcp.NewServer(&mcp.Implementation{Name: "accstructmethod", Version: "1"}, nil)
	s.AddTool(&mcp.Tool{Name: "structmethod", InputSchema: &jsonschema.Schema{
		Type:        "object",
		Title:       "Input",
		Description: "every accepted field",
		Required:    []string{"q"},
		Properties: map[string]*jsonschema.Schema{
			"q": {Type: "string", Format: "email"},
			"e": {Type: "string", Enum: []any{"a", "b", 1, true, nil}},
			"l": {Type: "array", Items: &jsonschema.Schema{Type: "integer"}},
			"m": &jsonschema.Schema{Type: "object", AdditionalProperties: &jsonschema.Schema{Type: "string"}},
		},
	}, OutputSchema: &jsonschema.Schema{Type: "object"}}, raw)
	_ = s.Run(ctx, t)
}

// ServeGeneric registers the same shape through the generic AddTool.
func ServeGeneric(ctx context.Context, t mcp.Transport) {
	s := mcp.NewServer(&mcp.Implementation{Name: "accstructgeneric", Version: "1"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "structgeneric", InputSchema: &jsonschema.Schema{
		Type:        "object",
		Title:       "Input",
		Description: "every accepted field",
		Required:    []string{"q"},
		Properties: map[string]*jsonschema.Schema{
			"q": {Type: "string", Format: "email"},
			"e": {Type: "string", Enum: []any{"a", "b"}},
			"l": {Type: "array", Items: &jsonschema.Schema{Type: "integer"}},
			"m": &jsonschema.Schema{Type: "object", AdditionalProperties: &jsonschema.Schema{Type: "string"}},
		},
	}}, typed)
	_ = s.Run(ctx, t)
}
