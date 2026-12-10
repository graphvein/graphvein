// Package gosdk registers tools on a github.com/modelcontextprotocol/go-sdk
// server (rows EMG-K1, EMG-R1, EMG-C1, EMG-H1, EMG-P1, EMG-P2, EMG-U1).
package gosdk

import (
	"context"
	"os"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const toolEcho = "echo"

const prefix = "fx_"

// SearchIn is the input of the typed handlers.
type SearchIn struct {
	Query string `json:"query"`
}

type handlers struct{}

// NewServer builds the server the oracle lists.
func NewServer() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "fixture", Version: "1.0.0"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "search", Title: "Search", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: true, DestructiveHint: new(false)}}, search)
	h := &handlers{}
	mcp.AddTool(s, &mcp.Tool{Name: toolEcho, Annotations: &mcp.ToolAnnotations{Title: "Echo back"}}, h.echo)
	t := &mcp.Tool{Name: prefix + "local"}
	mcp.AddTool(s, t, local)
	mcp.AddTool(s, &mcp.Tool{Name: "inline"}, func(ctx context.Context, req *mcp.CallToolRequest, in SearchIn) (*mcp.CallToolResult, any, error) {
		return text("inline"), nil, nil
	})
	s.AddTool(&mcp.Tool{Name: "raw", InputSchema: &jsonschema.Schema{Type: "object"}}, raw)
	mcp.AddTool(s, &mcp.Tool{Name: "dup"}, dupFirst)
	mcp.AddTool(s, &mcp.Tool{Name: "dup"}, dupSecond)
	if os.Getenv("ENTRY_FIXTURE_EXTRA") != "" {
		mcp.AddTool(s, &mcp.Tool{Name: "extra"}, search)
	}
	registerMore(s)
	registerLate(s)
	mcp.AddTool(s, &mcp.Tool{Name: "legacy"}, search)
	s.RemoveTools("legacy")
	return s
}

// NewWrapped registers a handler returned by a call: its input type is
// not stated, so go-sdk's schema check is not proven to pass (P5) and no
// handler of this server is claimed.
func NewWrapped() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "wrapped", Version: "1.0.0"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "wrapped"}, recovered(search))
	return s
}

// NewLooped registers a tool whose name the rows do not read: it may
// replace "loop_peer", whose handler is then not proven.
func NewLooped() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "looped", Version: "1.0.0"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "loop_peer"}, search)
	for _, name := range []string{"loop_a"} {
		mcp.AddTool(s, &mcp.Tool{Name: name}, search)
	}
	return s
}

// registerMore is called straight-line from NewServer: unconditional. Its
// read-only hint is not a literal.
func registerMore(s *mcp.Server) {
	mcp.AddTool(s, &mcp.Tool{Name: "more", Annotations: &mcp.ToolAnnotations{ReadOnlyHint: os.Getenv("ENTRY_FIXTURE_RO") != ""}}, search)
}

// registerLate registers after an early return: conditional (EMG-C1).
func registerLate(s *mcp.Server) {
	if os.Getenv("ENTRY_FIXTURE_EXTRA") == "" {
		return
	}
	mcp.AddTool(s, &mcp.Tool{Name: "late", Annotations: &mcp.ToolAnnotations{DestructiveHint: new(true)}}, search)
}

// NewBroken registers a tool through the method without an input schema:
// go-sdk panics (EMG-P2).
func NewBroken() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "broken", Version: "1.0.0"}, nil)
	s.AddTool(&mcp.Tool{Name: "noschema"}, raw)
	return s
}

func text(s string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: s}}}
}

func search(ctx context.Context, req *mcp.CallToolRequest, in SearchIn) (*mcp.CallToolResult, any, error) {
	return text("search"), nil, nil
}

func (h *handlers) echo(ctx context.Context, req *mcp.CallToolRequest, in SearchIn) (*mcp.CallToolResult, any, error) {
	return text("handlers.echo"), nil, nil
}

func local(ctx context.Context, req *mcp.CallToolRequest, in SearchIn) (*mcp.CallToolResult, any, error) {
	return text("local"), nil, nil
}

func dupFirst(ctx context.Context, req *mcp.CallToolRequest, in SearchIn) (*mcp.CallToolResult, any, error) {
	return text("dupFirst"), nil, nil
}

func dupSecond(ctx context.Context, req *mcp.CallToolRequest, in SearchIn) (*mcp.CallToolResult, any, error) {
	return text("dupSecond"), nil, nil
}

func raw(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return text("raw"), nil
}

// recovered wraps a handler: the result is a new function, not proven.
func recovered(f mcp.ToolHandlerFor[SearchIn, any]) mcp.ToolHandlerFor[SearchIn, any] {
	return func(ctx context.Context, req *mcp.CallToolRequest, in SearchIn) (*mcp.CallToolResult, any, error) {
		return f(ctx, req, in)
	}
}
