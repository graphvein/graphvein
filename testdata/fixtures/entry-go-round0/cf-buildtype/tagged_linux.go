package buildtype

import "github.com/modelcontextprotocol/go-sdk/mcp"

// Tagged (linux builds): jsonschema-go refuses the tag.
type Tagged struct {
	Q string `json:"q" jsonschema:"min=1"`
}

func addMore() {
	mcp.AddTool(more, &mcp.Tool{Name: "linuxonly"}, hPlain)
}
