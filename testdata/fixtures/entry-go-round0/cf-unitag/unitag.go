package unitag

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"example.com/r0/unitag/other"
)

// Upper has an exported field named with a non-ASCII capital and a
// refused tag.
type Upper struct {
	Éq string `json:"e" jsonschema:"a=b"`
}

// Lower has an unexported field named with a non-ASCII lower-case letter:
// jsonschema-go skips it, its tag is never read.
type Lower struct {
	Q  string `json:"q"`
	éq string `jsonschema:"a=b"`
}

// Arr reaches another package's struct with a refused tag on a
// non-ASCII capital field through an array.
type Arr struct {
	A [2]other.Bad `json:"a"`
}

// Aliased is an alias of the other package's struct.
type Aliased = other.Bad

// ServeUpper registers a tool whose input has the refused tag.
func ServeUpper(ctx context.Context, t mcp.Transport) {
	s := mcp.NewServer(&mcp.Implementation{Name: "unitagupper", Version: "1"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "upper"}, hUpper)
	_ = s.Run(ctx, t)
}

// ServeLower registers a tool whose input's tag is on an unexported field.
func ServeLower(ctx context.Context, t mcp.Transport) {
	s := mcp.NewServer(&mcp.Implementation{Name: "unitaglower", Version: "1"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "lower"}, hLower)
	_ = s.Run(ctx, t)
}

// ServeArr registers a tool whose output reaches the refused tag.
func ServeArr(ctx context.Context, t mcp.Transport) {
	s := mcp.NewServer(&mcp.Implementation{Name: "unitagarr", Version: "1"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "arr"}, hArr)
	_ = s.Run(ctx, t)
}

// ServeAlias registers a tool whose input is an alias of the failing
// struct.
func ServeAlias(ctx context.Context, t mcp.Transport) {
	s := mcp.NewServer(&mcp.Implementation{Name: "unitagalias", Version: "1"}, nil)
	mcp.AddTool(s, &mcp.Tool{Name: "alias"}, hAlias)
	_ = s.Run(ctx, t)
}
