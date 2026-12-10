package ma9

import (
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
)

func init() { srv.AddTaskTool(mcp.NewTool("x"), job) }

func init() { srv.DeleteTools("x") }

func TestNothing(t *testing.T) {}
