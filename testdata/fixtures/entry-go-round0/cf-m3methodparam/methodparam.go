// Package methodparam (EMG-K1, precision guard): a mark3labs server passed
// to a method's parameter, the method called once from the function that
// creates the server without options. Every call of the method is
// resolved, so the construction is read through the parameter: no
// middleware, the handler is a fact.
package methodparam

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// Registry registers the tools.
type Registry struct{}

// NewServer builds the server and registers its tool.
func NewServer() *server.MCPServer {
	s := server.NewMCPServer("methodparam", "1.0.0")
	r := &Registry{}
	r.register(s)
	return s
}

func (r *Registry) register(s *server.MCPServer) {
	s.AddTool(mcp.NewTool("hello"), greet)
}

func greet(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultText("greet"), nil
}
