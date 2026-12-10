package gosdk

import (
	"context"

	"github.com/google/jsonschema-go/jsonschema"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

// Each of these servers panics while it is built (EMG-P2, R8); the
// NewServer call with a nil Implementation panics itself (EMG-K1).

// NewNilSchema registers a tool whose input schema is a literal nil.
func NewNilSchema() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "nilschema", Version: "1.0.0"}, nil)
	s.AddTool(&mcp.Tool{Name: "nilschema", InputSchema: nil}, raw)
	return s
}

// NewTypeless registers a tool whose input schema has no type.
func NewTypeless() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "typeless", Version: "1.0.0"}, nil)
	s.AddTool(&mcp.Tool{Name: "typeless", InputSchema: &jsonschema.Schema{}}, raw)
	return s
}

// NewStringIn registers a typed handler whose input is a string.
func NewStringIn() *mcp.Server {
	s := mcp.NewServer(&mcp.Implementation{Name: "stringin", Version: "1.0.0"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "stringin"}, stringIn)
	return s
}

// NewNilImpl passes no Implementation.
func NewNilImpl() *mcp.Server {
	s := mcp.NewServer(nil, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "orphan"}, search)
	return s
}

func stringIn(ctx context.Context, req *mcp.CallToolRequest, in string) (*mcp.CallToolResult, any, error) {
	return text("stringIn"), nil, nil
}
