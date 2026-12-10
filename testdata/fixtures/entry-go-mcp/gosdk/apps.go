package gosdk

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// App holds one server in a field (R9): two App values are two servers.
type App struct{ srv *mcp.Server }

func newApp(name string) *App {
	return &App{srv: mcp.NewServer(&mcp.Implementation{Name: name, Version: "1.0.0"}, nil)}
}

// NewApps builds two servers that both serve "same", each with its own
// handler: the field does not prove one server.
func NewApps() (*mcp.Server, *mcp.Server) {
	a := newApp("a")
	b := newApp("b")
	mcp.AddTool(a.srv, &mcp.Tool{Name: "same"}, sameA)
	mcp.AddTool(b.srv, &mcp.Tool{Name: "same"}, sameB)
	return a.srv, b.srv
}

func sameA(ctx context.Context, req *mcp.CallToolRequest, in SearchIn) (*mcp.CallToolResult, any, error) {
	return text("sameA"), nil, nil
}

func sameB(ctx context.Context, req *mcp.CallToolRequest, in SearchIn) (*mcp.CallToolResult, any, error) {
	return text("sameB"), nil, nil
}
