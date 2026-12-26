package main

import (
	"flag"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

func main() {
	password := flag.String("password", "{{P:go-flag-default}}", "pw")
	flag.Parse()
	_ = password
	s := server.NewMCPServer("shop", "1.0.0")
	s.AddTool(mcp.NewTool("lookup", mcp.WithDescription("at https://svc:{{P:mcp-go-description}}@h.example.net"), mcp.WithString("api_key", mcp.DefaultString("{{P:mcp-go-default}}"))), nil)
	server.ServeStdio(s)
}
