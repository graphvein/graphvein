// Package unitag (go-sdk startup check S1, API audit GA-834; T104
// verification VF, A1 and B1): Go exports a field whose name starts with
// a Unicode upper-case letter (unicode.IsUpper), and jsonschema-go reads
// every exported field (reflect.StructField.IsExported), so a refused tag
// on such a field makes the generic AddTool panic on every run. A field
// starting with a lower-case non-ASCII letter is unexported: its tag is
// never read. This file sorts before unitag.go, the file that declares
// Arr and imports the other package: a field type is read in the file
// declaring its struct.
package unitag

import (
	"context"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func res(name string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: name}}}
}

func hUpper(ctx context.Context, req *mcp.CallToolRequest, in Upper) (*mcp.CallToolResult, any, error) {
	return res("hUpper"), nil, nil
}

func hLower(ctx context.Context, req *mcp.CallToolRequest, in Lower) (*mcp.CallToolResult, any, error) {
	return res("hLower"), nil, nil
}

func hArr(ctx context.Context, req *mcp.CallToolRequest, in Lower) (*mcp.CallToolResult, *Arr, error) {
	return res("hArr"), nil, nil
}

func hAlias(ctx context.Context, req *mcp.CallToolRequest, in Aliased) (*mcp.CallToolResult, any, error) {
	return res("hAlias"), nil, nil
}
