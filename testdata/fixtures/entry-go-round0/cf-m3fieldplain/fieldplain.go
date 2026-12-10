// Package fieldplain (EMG-K1, precision guard of CF32): a mark3labs server
// held in a struct field, written once from the result of a module
// function whose only return is a creation call with options the audit
// lists as harmless. The construction is read through the field and the
// return: no middleware, the handler is a fact.
package fieldplain

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// App holds the server.
type App struct {
	mcp *server.MCPServer
}

func newServer() *server.MCPServer {
	return server.NewMCPServer("fieldplain", "1.0.0", server.WithRecovery(), server.WithLogging())
}

// NewApp builds the server and registers its tool.
func NewApp() *App {
	a := &App{mcp: newServer()}
	a.register()
	return a
}

func (a *App) register() {
	a.mcp.AddTool(mcp.NewTool("hello"), greet)
}

func greet(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultText("greet"), nil
}
