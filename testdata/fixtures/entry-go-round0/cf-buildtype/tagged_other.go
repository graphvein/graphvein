//go:build !linux

package buildtype

import "github.com/modelcontextprotocol/go-sdk/mcp"

// Tagged (other builds): an accepted tag.
type Tagged struct {
	Q string `json:"q" jsonschema:"a query"`
}

func addMore() {
	mcp.AddTool(more, &mcp.Tool{Name: "otheronly"}, hPlain)
}
