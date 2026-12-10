// Package sdktag (go-sdk startup check S1, API audit GA-834; T104 review
// RG, A2): the generic AddTool infers the input schema with
// jsonschema-go, which refuses a jsonschema tag that is empty or matches
// ^[^ \t\n]*= (infer.go:399 at v0.4.3, the only release go-sdk v1.8.0 to
// v1.9.x can select). Such a registration panics on every run: no tool of
// its server is served. A tag with a space before its "=" passes.
package sdktag

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Dashed has a tag whose "=" follows a dash.
type Dashed struct {
	Q string `json:"q" jsonschema:"max-len=5"`
}

// Eq has a tag that starts with "=".
type Eq struct {
	Q string `json:"q" jsonschema:"=x"`
}

// Spaced has an "=" after a space: a description, accepted.
type Spaced struct {
	Q string `json:"q" jsonschema:"a b=c"`
}

// Inner is reached through a field of Outer.
type Inner struct {
	N int `json:"n" jsonschema:"min=1"`
}

// Outer reaches Inner's tag through a pointer field.
type Outer struct {
	In *Inner `json:"in"`
}

// Out is an output type with a refused tag.
type Out struct {
	R string `json:"r" jsonschema:"k=v"`
}

func hd(ctx context.Context, req *mcp.CallToolRequest, in Dashed) (*mcp.CallToolResult, any, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "hd"}}}, nil, nil
}

func he(ctx context.Context, req *mcp.CallToolRequest, in Eq) (*mcp.CallToolResult, any, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "he"}}}, nil, nil
}

func hs(ctx context.Context, req *mcp.CallToolRequest, in Spaced) (*mcp.CallToolResult, any, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "hs"}}}, nil, nil
}

func ho(ctx context.Context, req *mcp.CallToolRequest, in Outer) (*mcp.CallToolResult, any, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "ho"}}}, nil, nil
}

func hr(ctx context.Context, req *mcp.CallToolRequest, in Spaced) (*mcp.CallToolResult, Out, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "hr"}}}, Out{}, nil
}

// Serve registers a plain tool and one whose tag the inference refuses.
func Serve(ctx context.Context, t mcp.Transport) {
	s := mcp.NewServer(&mcp.Implementation{Name: "sdktag", Version: "1"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "spaced"}, hs)
	mcp.AddTool(s, &mcp.Tool{Name: "dashed"}, hd)
	_ = s.Run(ctx, t)
}

// ServeEq registers a tool whose tag starts with "=".
func ServeEq(ctx context.Context, t mcp.Transport) {
	s := mcp.NewServer(&mcp.Implementation{Name: "sdktageq", Version: "1"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "eq"}, he)
	_ = s.Run(ctx, t)
}

// ServeNested registers a tool whose input reaches a refused tag through
// a pointer field.
func ServeNested(ctx context.Context, t mcp.Transport) {
	s := mcp.NewServer(&mcp.Implementation{Name: "sdktagnested", Version: "1"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "nested"}, ho)
	_ = s.Run(ctx, t)
}

// ServeOut registers a tool whose output type has a refused tag.
func ServeOut(ctx context.Context, t mcp.Transport) {
	s := mcp.NewServer(&mcp.Implementation{Name: "sdktagout", Version: "1"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "out"}, hr)
	_ = s.Run(ctx, t)
}

// ServeSpaced registers the accepted tag alone.
func ServeSpaced(ctx context.Context, t mcp.Transport) {
	s := mcp.NewServer(&mcp.Implementation{Name: "sdktagspaced", Version: "1"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "spacedonly"}, hs)
	_ = s.Run(ctx, t)
}
