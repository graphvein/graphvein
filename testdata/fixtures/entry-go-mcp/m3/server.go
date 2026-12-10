// Package m3 registers tools on a github.com/mark3labs/mcp-go server (rows
// EMG-K1, EMG-R2, EMG-R3, EMG-C1, EMG-H1, EMG-P2, EMG-U1, EMG-D).
package m3

import (
	"context"
	"os"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
)

const toolGreet = "greet"

// GreetArgs is the typed handler's input.
type GreetArgs struct {
	Name string `json:"name"`
}

// NewServer builds the server the oracle lists.
func NewServer() *server.MCPServer {
	s := server.NewMCPServer("fixture-m3", "1.0.0", server.WithToolCapabilities(true), server.WithTaskCapabilities(true, true, true))
	s.AddTool(mcp.NewTool(toolGreet,
		mcp.WithTitleAnnotation("Greet"),
		mcp.WithReadOnlyHintAnnotation(true),
		mcp.WithDestructiveHintAnnotation(false),
		mcp.WithString("name"),
	), greet)
	typed := mcp.NewTool("typed", mcp.WithDescription("typed handler"))
	s.AddTool(typed, mcp.NewTypedToolHandler(typedGreet))
	s.AddTool(mcp.NewTool("annotated", mcp.WithReadOnlyHintAnnotation(true), mcp.WithToolAnnotation(mcp.ToolAnnotation{Title: "Annotated"})), greet)
	s.AddTools(
		server.ServerTool{Tool: mcp.NewTool("batch_a"), Handler: greet},
		server.ServerTool{Tool: mcp.NewTool("batch_b"), Handler: func(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return mcp.NewToolResultText("batch_b"), nil
		}},
	)
	s.AddTaskTool(mcp.NewTool("job", mcp.WithTaskSupport(mcp.TaskSupportRequired)), job)
	s.AddTaskTools(server.ServerTaskTool{Tool: mcp.NewTool("job_batch", mcp.WithTaskSupport(mcp.TaskSupportRequired)), Handler: job})
	if os.Getenv("ENTRY_FIXTURE_EXTRA") != "" {
		s.AddTool(mcp.NewTool("m3_extra"), greet)
	}
	s.AddTool(mcp.NewTool("temp"), greet)
	s.DeleteTools("temp")
	reg := &registry{}
	reg.AddTool(mcp.NewTool("not_a_server"), greet)
	return s
}

// NewSpread registers tools from a spread the rows do not read: they may
// replace "spread_peer" (its handler is not proven) or clash with a task
// tool (EMG-R3).
func NewSpread() *server.MCPServer {
	s := server.NewMCPServer("spread", "1.0.0")
	s.AddTool(mcp.NewTool("spread_peer"), greet)
	s.AddTools(extraTools()...)
	return s
}

// NewIndexed puts the server in a slice: the server is used where the rows
// cannot follow it (P1'), and the slice element deletes "temp2".
func NewIndexed() *server.MCPServer {
	s := server.NewMCPServer("indexed", "1.0.0")
	s.AddTool(mcp.NewTool("temp2"), greet)
	servers := []*server.MCPServer{s}
	servers[0].DeleteTools("temp2")
	return s
}

// NewBroken registers one name as a task tool and as a tool: mark3labs
// panics (EMG-P2).
func NewBroken() *server.MCPServer {
	s := server.NewMCPServer("broken", "1.0.0")
	s.AddTaskTool(mcp.NewTool("clash"), job)
	s.AddTool(mcp.NewTool("clash"), greet)
	return s
}

func extraTools() []server.ServerTool {
	return []server.ServerTool{{Tool: mcp.NewTool("spread"), Handler: greet}}
}

// registry is not a server: its AddTool proves nothing (EMG-D).
type registry struct{ names []string }

func (r *registry) AddTool(t mcp.Tool, h server.ToolHandlerFunc) { r.names = append(r.names, t.Name) }

func greet(ctx context.Context, req mcp.CallToolRequest) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultText("greet"), nil
}

func typedGreet(ctx context.Context, req mcp.CallToolRequest, args GreetArgs) (*mcp.CallToolResult, error) {
	return mcp.NewToolResultText("typedGreet"), nil
}

// Ran receives the name of a task handler when it runs (a task runs
// asynchronously, so its result does not name its handler).
var Ran = make(chan string, 8)

func job(ctx context.Context, req mcp.CallToolRequest) (*mcp.CreateTaskResult, error) {
	select {
	case Ran <- "job":
	default:
	}
	return &mcp.CreateTaskResult{Task: mcp.Task{TaskId: "job"}}, nil
}
