// Package ma7 (A7): serving is the MCP root event. go-sdk Run returns
// when the session ends, so "late" is never listed; mark3labs
// ServeStdio likewise; serve reaches Run, so "after" is not claimed.
package ma7

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// RunSDK serves on t, then registers late.
func RunSDK(ctx context.Context, t sdk.Transport) {
	srv := sdk.NewServer(&sdk.Implementation{Name: "ma7", Version: "1"}, nil)
	sdk.AddTool(srv, &sdk.Tool{Name: "early"}, g1)
	_ = srv.Run(ctx, t)
	sdk.AddTool(srv, &sdk.Tool{Name: "late"}, g1)
}

func serve(ctx context.Context, srv *sdk.Server, t sdk.Transport) { _ = srv.Run(ctx, t) }

// RunHelper serves through a helper, then registers after.
func RunHelper(ctx context.Context, t sdk.Transport) {
	srv := sdk.NewServer(&sdk.Implementation{Name: "ma7h", Version: "1"}, nil)
	sdk.AddTool(srv, &sdk.Tool{Name: "before"}, g1)
	serve(ctx, srv, t)
	sdk.AddTool(srv, &sdk.Tool{Name: "after"}, g1)
}

// RunM3 serves on stdio, then registers late.
func RunM3() {
	s := server.NewMCPServer("ma7m", "1")
	s.AddTool(mcp.NewTool("early"), h1)
	_ = server.ServeStdio(s)
	s.AddTool(mcp.NewTool("late"), h1)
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
