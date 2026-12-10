package ma13

import "C"

import "github.com/mark3labs/mcp-go/mcp"

func init() { srv.AddTool(mcp.NewTool("native"), h2) }
