package m3

import (
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

// A registration in a test file is a tool with scope test (EF-8).
func TestServer(t *testing.T) {
	s := server.NewMCPServer("test", "1.0.0")
	s.AddTool(mcp.NewTool("probe"), greet)
	if NewServer() == nil {
		t.Fatal("no server")
	}
}
