// Package apps (REVEGO R9): two App values each hold their own server in
// the field srv; "same" is registered on both, each with its own handler.
package apps

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// App holds one server in a field.
type App struct{ srv *mcp.Server }

func newApp(name string) *App {
	return &App{srv: mcp.NewServer(&mcp.Implementation{Name: name, Version: "1.0.0"}, nil)}
}

// In is the tools' input.
type In struct {
	Query string `json:"query"`
}

// NewApps builds the two servers.
func NewApps() (*mcp.Server, *mcp.Server) {
	a := newApp("a")
	b := newApp("b")
	mcp.AddTool(a.srv, &mcp.Tool{Name: "same"}, sameA)
	mcp.AddTool(b.srv, &mcp.Tool{Name: "same"}, sameB)
	return a.srv, b.srv
}

func text(s string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: s}}}
}

func sameA(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
	return text("sameA"), nil, nil
}

func sameB(ctx context.Context, req *mcp.CallToolRequest, in In) (*mcp.CallToolResult, any, error) {
	return text("sameB"), nil, nil
}
