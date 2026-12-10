package m3

import (
	"context"
	"os"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// NewOptions registers tools whose title and hints depend on options the
// rows read in order (EMG-R2, R10, R13).
func NewOptions() *server.MCPServer {
	s := server.NewMCPServer("options", "1.0.0")
	s.AddTool(mcp.NewTool("cleared", mcp.WithReadOnlyHintAnnotation(true), mcp.WithTitleAnnotation("Ann"), mcp.WithoutDefaultAnnotations()), greet)
	s.AddTool(mcp.NewTool("twotitles", mcp.WithToolTitle("Real"), mcp.WithTitleAnnotation("Ann")), greet)
	s.AddTool(mcp.NewTool("titled", mcp.WithToolTitle("Only")), greet)
	s.AddTool(mcp.NewTool("kept", mcp.WithDescription("d"), mcp.WithReadOnlyHintAnnotation(true), mcp.WithString("q")), greet)
	return s
}

// NewCustom registers tools with options the rows do not read: an
// option in a variable and an own option may set any annotation or an
// x-mcp-header annotation the registration checks (P5), so no handler of
// this server is claimed.
func NewCustom() *server.MCPServer {
	s := server.NewMCPServer("custom", "1.0.0")
	ro := mcp.WithReadOnlyHintAnnotation(false)
	s.AddTool(mcp.NewTool("optvar", mcp.WithReadOnlyHintAnnotation(true), ro), greet)
	s.AddTool(mcp.NewTool("custom", mcp.WithDestructiveHintAnnotation(true), notDestructive()), greet)
	return s
}

func notDestructive() mcp.ToolOption {
	return func(t *mcp.Tool) {
		f := false
		t.Annotations.DestructiveHint = &f
	}
}

// NewCondClash registers a name as a task tool only in a branch that does
// not run: no panic is claimed (R11).
func NewCondClash() *server.MCPServer {
	s := server.NewMCPServer("condclash", "1.0.0", server.WithTaskCapabilities(true, true, true))
	s.AddTool(mcp.NewTool("maybeclash"), greet)
	if os.Getenv("ENTRY_FIXTURE_TASKS") != "" {
		s.AddTaskTool(mcp.NewTool("maybeclash"), job)
	}
	return s
}

// NewDeferred registers "deferred_x" twice; the deferred call runs last
// and wins (R14): neither registration is proven to be served.
func NewDeferred() *server.MCPServer {
	s := server.NewMCPServer("deferred", "1.0.0")
	defer s.AddTool(mcp.NewTool("deferred_x"), deferredFirst)
	s.AddTool(mcp.NewTool("deferred_x"), deferredSecond)
	return s
}

func deferredFirst(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultText("deferredFirst"), nil
}

func deferredSecond(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultText("deferredSecond"), nil
}
