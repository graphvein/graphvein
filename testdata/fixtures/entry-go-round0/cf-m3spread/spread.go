// Package spread (EMG-K1, EMG-H1): a mark3labs server held in a struct
// field whose creation call passes its options as a spread built by
// repository code (harmless options and a tool handler middleware that
// calls the handler). The options are not read: the handler is unproven
// in the fact tier and rests on EA-4 in the inferred tier (which holds
// here: 'hello' answers "greet").
package spread

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// App holds the server.
type App struct {
	mcp *server.MCPServer
}

func baseOptions() []server.ServerOption {
	return []server.ServerOption{server.WithRecovery(), server.WithLogging()}
}

// NewApp builds the server and registers its tool.
func NewApp() *App {
	opts := append(baseOptions(), server.WithToolHandlerMiddleware(pass))
	m := server.NewMCPServer("spread", "1.0.0", opts...)
	a := &App{mcp: m}
	a.register()
	return a
}

func (a *App) register() {
	a.mcp.AddTool(mcp.NewTool("hello"), greet)
}

func pass(next server.ToolHandlerFunc) server.ToolHandlerFunc {
	return func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
		return next(ctx, req)
	}
}

func greet(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultText("greet"), nil
}
