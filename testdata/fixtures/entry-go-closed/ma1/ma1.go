// Package ma1 (A1 for tools): a tool definition copied and renamed
// (go-sdk), written through its pointer (go-sdk), renamed (mark3labs):
// none of them is read (mcp_tool_name_dynamic).
package ma1

import (
	"context"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// NewSDK builds the go-sdk server.
func NewSDK() *sdk.Server {
	s := sdk.NewServer(&sdk.Implementation{Name: "ma1", Version: "1"}, nil)
	t := &sdk.Tool{Name: "a", Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true}}
	u := t
	u.Name = "b"
	sdk.AddTool(s, t, g1)
	v := &sdk.Tool{Name: "c", Annotations: &sdk.ToolAnnotations{ReadOnlyHint: true}}
	v.Annotations.ReadOnlyHint = false
	sdk.AddTool(s, v, g1)
	sdk.AddTool(s, &sdk.Tool{Name: "kept"}, g1)
	return s
}

// NewM3 builds the mark3labs server.
func NewM3() *server.MCPServer {
	s := server.NewMCPServer("ma1", "1")
	tool := mcp.NewTool("x")
	tool.Name = "y"
	s.AddTool(tool, h1)
	s.AddTool(mcp.NewTool("kept"), h1)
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
