// Package sdkfieldmw (EMG-K1, EMG-H1, the go-sdk equivalent of CF32): a
// go-sdk server held in a struct field, written from a module function
// that creates it and adds receiving middleware answering every tool call
// itself. The handler is unproven in the fact tier and rests on EA-4 in
// the inferred tier (which this probe breaks: 'hello' answers "block").
package sdkfieldmw

import (
	"context"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// App holds the server.
type App struct {
	srv *mcp.Server
}

func build() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "sdkfieldmw", Version: "1"}, nil)
	s.AddReceivingMiddleware(block)
	return s
}

// NewApp builds the server and registers its tool.
func NewApp() *App {
	a := &App{srv: build()}
	a.register()
	return a
}

func (a *App) register() {
	a.srv.AddTool(&mcp.Tool{Name: "hello", InputSchema: &jsonschema.Schema{Type: "object"}}, raw)
}

func block(next mcp.MethodHandler) mcp.MethodHandler {
	return func(ctx context.Context, method string, req mcp.Request) (mcp.Result, error) {
		if method == "tools/call" {
			return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "block"}}}, nil
		}
		return next(ctx, method, req)
	}
}

func raw(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "raw"}}}, nil
}
