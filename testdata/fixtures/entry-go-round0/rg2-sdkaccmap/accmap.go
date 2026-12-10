// Package sdkaccmap (go-sdk startup check S1, API audit rows GA-834 and
// GA-1003; T104 second review RG2, A3..A5): a provided map schema of the
// accepted shape (every key a string literal of the listed keywords, every
// value a literal of the keyword's JSON type) passes Server.AddTool's
// checks and, on the generic AddTool, the decode into *jsonschema.Schema
// and Resolve: every tool is served.
package sdkaccmap

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// In is the generic handler's input.
type In struct {
	Q string `json:"q"`
}

// Out is the generic handler's output.
type Out struct {
	R string `json:"r"`
}

func raw(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "raw"}}}, nil
}

func typed(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, Out, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "typed"}}}, Out{R: "r"}, nil
}

// ServeMethod registers through the method: every accepted keyword.
func ServeMethod(ctx context.Context, t mcp.Transport) {
	s := mcp.NewServer(&mcp.Implementation{Name: "accmapmethod", Version: "1"}, nil)
	s.AddTool(&mcp.Tool{Name: "mapmethod", InputSchema: map[string]any{
		"type":        "object",
		"title":       "Input",
		"description": "every accepted keyword",
		"required":    []string{"q"},
		"properties": map[string]any{
			"q": map[string]any{"type": "string", "format": "email"},
			"e": map[string]any{"type": "string", "enum": []any{"a", "b", 1, -2.5, true, nil}},
			"n": map[string]any{"type": "number", "minimum": -1, "maximum": 1.5},
			"l": map[string]any{"type": "array", "items": map[string]any{"type": "integer"}},
			"m": map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}},
		},
		"additionalProperties": false,
	}, OutputSchema: map[string]any{"type": "object", "properties": map[string]any{"r": map[string]any{"type": "string"}}}}, raw)
	_ = s.Run(ctx, t)
}

// ServeGeneric registers the same shapes through the generic AddTool.
func ServeGeneric(ctx context.Context, t mcp.Transport) {
	s := mcp.NewServer(&mcp.Implementation{Name: "accmapgeneric", Version: "1"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "mapgeneric", InputSchema: map[string]interface{}{
		"type":        "object",
		"title":       "Input",
		"description": "every accepted keyword",
		"required":    []any{"q"},
		"properties": map[string]any{
			"q": map[string]any{"type": "string", "format": "email"},
			"e": map[string]any{"type": "string", "enum": []string{"a", "b"}},
			"n": map[string]any{"type": "number", "minimum": -1, "maximum": 1.5},
			"l": map[string]any{"type": "array", "items": map[string]any{"type": "integer"}},
			"m": map[string]any{"type": "object", "additionalProperties": map[string]any{"type": "string"}},
		},
		"additionalProperties": true,
	}, OutputSchema: map[string]any{"type": "object", "properties": map[string]any{"r": map[string]any{"type": "string"}}}}, typed)
	_ = s.Run(ctx, t)
}
