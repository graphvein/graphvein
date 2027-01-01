// Package frameworkname names the frameworks as they write themselves. The
// stored value of a record ("effect", "nextjs") stays what the extractors
// write; whatever a person reads goes through Of. The web app holds the same
// list (web/src/lib/frameworks.ts; TestWebHasTheSameNames).
package frameworkname

// names are the stored values whose name is written in another way.
var names = map[string]string{
	"actix": "Actix Web", "angular": "Angular", "axum": "Axum", "click": "Click", "cobra": "Cobra", "commander": "Commander.js", "connect": "Connect", "declared": "declared dispatch",
	"django": "Django", "echo": "Echo", "effect": "Effect", "effect-rpc": "Effect RPC", "electron": "Electron", "express": "Express", "fastapi": "FastAPI", "fastify": "Fastify",
	"fastmcp": "FastMCP", "fiber": "Fiber", "flask": "Flask", "gin": "Gin", "gorilla": "gorilla/mux", "hono": "Hono", "koa": "Koa", "mcp_go": "MCP Go SDK", "mcp_go_mark3labs": "mcp-go", "mcp_python": "MCP Python SDK",
	"mcp_typescript": "MCP TypeScript SDK", "nest": "NestJS", "nestjs": "NestJS", "net/http": "Go net/http", "next": "Next.js", "nextjs": "Next.js", "nextjs_pages": "Next.js",
	"react-router": "React Router", "servemux": "Go net/http", "spring": "Spring", "spring-mvc": "Spring", "starlette": "Starlette", "supabase": "Supabase", "tauri": "Tauri",
	"trpc": "tRPC", "typer": "Typer",
}

// Of is the name to show for a stored framework value; one not listed is
// written as it is stored (chi, clap, httprouter, warp, yargs).
func Of(framework string) string {
	if n := names[framework]; n != "" {
		return n
	}
	return framework
}
