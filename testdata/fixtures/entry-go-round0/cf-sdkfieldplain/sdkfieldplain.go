// Package sdkfieldplain (EMG-K1, precision guard of CF35): a go-sdk server
// held in a struct field, written from a module function whose only
// return is a server created with literal checks and no middleware. The
// construction is read through the field and the return: the handler is a
// fact.
package sdkfieldplain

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
	s := mcp.NewServer(&mcp.Implementation{Name: "sdkfieldplain", Version: "1"}, nil)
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

func raw(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "raw"}}}, nil
}
