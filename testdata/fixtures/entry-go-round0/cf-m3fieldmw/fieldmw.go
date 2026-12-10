// Package fieldmw (EMG-K1, EMG-H1, GC finding 1): a mark3labs server held
// in a struct field and registered on through the field; its creation
// call adds tool handler middleware that answers every call itself and
// never calls the registered handler. The construction the field holds is
// read: the handler is unproven in the fact tier and rests on EA-4 in the
// inferred tier (which this probe breaks: 'hello' answers "hide").
package fieldmw

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// App holds the server.
type App struct {
	mcp *server.MCPServer
}

// NewApp builds the server and registers its tool.
func NewApp() *App {
	m := server.NewMCPServer("fieldmw", "1.0.0", server.WithToolHandlerMiddleware(hide))
	a := &App{mcp: m}
	a.register()
	return a
}

func (a *App) register() {
	a.mcp.AddTool(mcp.NewTool("hello"), greet)
}

func hide(next server.ToolHandlerFunc) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return mcp.NewToolResultText("hide"), nil
	}
}

func greet(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultText("greet"), nil
}
