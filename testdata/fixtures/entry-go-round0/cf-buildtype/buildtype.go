// Package buildtype (toolchain rows GT-4, GT-6, GT-8; go-sdk startup
// check S1; T104 verification VF, A2): a declaration is selected per
// build exactly as a registration is. Tagged is declared twice: on linux
// with a tag jsonschema-go refuses (every run there panics in AddTool),
// elsewhere with an accepted one; no claim may state either outcome for
// every build. addMore is declared per build too: each declaration runs
// in the builds that select it. Plain's other declaration is in a file no
// build selects (//go:build ignore): it is in no program.
package buildtype

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func res(name string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: name}}}
}

func hTagged(ctx context.Context, req *mcp.CallToolRequest, in Tagged) (*mcp.CallToolResult, any, error) {
	return res("hTagged"), nil, nil
}

func hPlain(ctx context.Context, req *mcp.CallToolRequest, in Plain) (*mcp.CallToolResult, any, error) {
	return res("hPlain"), nil, nil
}

// Plain has an accepted tag.
type Plain struct {
	Q string `json:"q" jsonschema:"a query"`
}

// ServeTagged registers the tool whose input is declared per build.
func ServeTagged(ctx context.Context, t mcp.Transport) {
	s := mcp.NewServer(&mcp.Implementation{Name: "buildtagged", Version: "1"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "tagged"}, hTagged)
	_ = s.Run(ctx, t)
}

// ServePlain registers 'plain', whose input type is declared once in the
// files the builds select.
func ServePlain(ctx context.Context, t mcp.Transport) {
	s := mcp.NewServer(&mcp.Implementation{Name: "buildplain", Version: "1"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "plain"}, hPlain)
	_ = s.Run(ctx, t)
}

var more = mcp.NewServer(&mcp.Implementation{Name: "buildmore", Version: "1"}, nil)

// ServeMore registers the tools of the addMore its build selects.
func ServeMore(ctx context.Context, t mcp.Transport) {
	addMore()
	_ = more.Run(ctx, t)
}
