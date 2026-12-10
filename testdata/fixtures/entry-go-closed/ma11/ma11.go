// Package ma11 (A11, P5): go-sdk's schema checks. A map schema of type
// string and a generic input of a named slice type panic; a time.Time
// input and a struct with a chan field are not proven to pass (handler
// unproven); a map schema of type object passes.
package ma11

import (
	"context"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Names is a named slice: its schema is an array.
type Names []string

// Chan has a field the inference refuses.
type Chan struct {
	C chan int `json:"c"`
}

// NewMap registers a tool whose map schema has type string.
func NewMap() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "map", Version: "1"}, nil)
	s.AddTool(&mcp.Tool{Name: "strmap", InputSchema: map[string]any{"type": "string"}}, raw)
	return s
}

// NewNames registers a generic tool whose input is a named slice.
func NewNames() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "names", Version: "1"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "names"}, hn)
	return s
}

// NewOther registers the tools whose checks pass or are not proven.
func NewOther() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "other", Version: "1"}, nil)
	s.AddTool(&mcp.Tool{Name: "objmap", InputSchema: map[string]any{"type": "object"}}, raw)
	mcp.AddTool(s, &mcp.Tool{Name: "when"}, ht)
	return s
}

// NewChan registers a tool whose input has a chan field (it panics).
func NewChan() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "chan", Version: "1"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "chan"}, hc)
	return s
}

func raw(ctx context.Context, req *mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "raw"}}}, nil
}

func hn(ctx context.Context, req *mcp.CallToolRequest, in Names) (*mcp.CallToolResult, any, error) {
	return nil, nil, nil
}

func ht(ctx context.Context, req *mcp.CallToolRequest, in time.Time) (*mcp.CallToolResult, any, error) {
	return nil, nil, nil
}

func hc(ctx context.Context, req *mcp.CallToolRequest, in Chan) (*mcp.CallToolResult, any, error) {
	return nil, nil, nil
}
