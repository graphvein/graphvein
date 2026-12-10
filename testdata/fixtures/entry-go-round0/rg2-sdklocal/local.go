// Package sdklocal (go-sdk startup check S1, API audit row GA-834; T104
// second review RG2, A6): a handler's input type may name a type declared
// in a function or a type parameter, not the package type of that name.
// ServeLocal's literal handler takes the local Args (no tag), not the
// package's Args (a tag jsonschema-go refuses): the tool is served. The
// rows read neither as the package type: not evaluated (EA-3), no panic
// claimed.
package sdklocal

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Args has a tag the inference refuses.
type Args struct {
	Q string `json:"q" jsonschema:"max=1"`
}

// T is a package type named like a type parameter.
type T struct {
	Q string `json:"q" jsonschema:"k=v"`
}

// Box is a generic holder whose method handles a tool.
type Box[T any] struct{}

func (b *Box[T]) handle(ctx context.Context, req *mcp.CallToolRequest, in T) (*mcp.CallToolResult, any, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "Box.handle"}}}, nil, nil
}

// Plain is accepted by the inference.
type Plain struct {
	Q string `json:"q"`
}

// ServeLocal registers a literal handler whose input is the local Args.
func ServeLocal(ctx context.Context, t mcp.Transport) {
	type Args struct {
		Q string `json:"q"`
	}
	s := mcp.NewServer(&mcp.Implementation{Name: "sdklocal", Version: "1"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "local"}, func(ctx context.Context, req *mcp.CallToolRequest, in Args) (*mcp.CallToolResult, any, error) {
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "local"}}}, nil, nil
	})
	_ = s.Run(ctx, t)
}

// ServeParam registers a method of a generic type whose input is its type
// parameter T (Plain here), not the package's T.
func ServeParam(ctx context.Context, t mcp.Transport) {
	b := &Box[Plain]{}
	s := mcp.NewServer(&mcp.Implementation{Name: "sdkparam", Version: "1"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "param"}, b.handle)
	_ = s.Run(ctx, t)
}
