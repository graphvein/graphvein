// Package mb3 (B3, P8): middleware and hooks. go-sdk receiving
// middleware may filter tools/list and reroute calls; mark3labs tool
// handler middleware wraps every handler; hooks see every request and
// result.
package mb3

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// NewSDK adds receiving middleware.
func NewSDK() *sdk.Server {
	s := sdk.NewServer(&sdk.Implementation{Name: "mb3", Version: "1"}, nil)
	sdk.AddTool(s, &sdk.Tool{Name: "a"}, g1)
	s.AddReceivingMiddleware(func(next sdk.MethodHandler) sdk.MethodHandler { return next })
	return s
}

// NewMiddleware wraps the handlers.
func NewMiddleware() *server.MCPServer {
	s := server.NewMCPServer("mw", "1", server.WithToolHandlerMiddleware(func(next server.ToolHandlerFunc) server.ToolHandlerFunc { return next }))
	s.AddTool(mcp.NewTool("b"), h1)
	return s
}

// NewHooks adds hooks.
func NewHooks() *server.MCPServer {
	s := server.NewMCPServer("hooks", "1", server.WithHooks(&server.Hooks{}))
	s.AddTool(mcp.NewTool("c"), h1)
	return s
}

// NewUse adds middleware by a method.
func NewUse() *server.MCPServer {
	s := server.NewMCPServer("use", "1", server.WithRecovery())
	s.AddTool(mcp.NewTool("d"), h1)
	s.Use(func(next server.ToolHandlerFunc) server.ToolHandlerFunc { return next })
	return s
}

type gIn struct {
	Q string `json:"q"`
}

func g1(ctx context.Context, req *sdk.CallToolRequest, in gIn) (*sdk.CallToolResult, any, error) {
	return &sdk.CallToolResult{Content: []sdk.Content{&sdk.TextContent{Text: "g1"}}}, nil, nil
}

func h1(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultText("h1"), nil
}

func h2(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultText("h2"), nil
}

func job(ctx context.Context, req mcp.CallToolRequest) (*mcp.CreateTaskResult, error) {
	return &mcp.CreateTaskResult{Task: mcp.Task{TaskId: "job"}}, nil
}
