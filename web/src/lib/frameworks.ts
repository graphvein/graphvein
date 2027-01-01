// The names of the frameworks as they write themselves. A record keeps the
// stored value ("effect", "nextjs"); every text a person reads goes through
// frameworkName. The server holds the same list (internal/frameworkname; a
// test there compares the two).
const NAMES: Record<string, string> = {
  actix: "Actix Web",
  angular: "Angular",
  axum: "Axum",
  click: "Click",
  cobra: "Cobra",
  commander: "Commander.js",
  connect: "Connect",
  declared: "declared dispatch",
  django: "Django",
  echo: "Echo",
  effect: "Effect",
  "effect-rpc": "Effect RPC",
  electron: "Electron",
  express: "Express",
  fastapi: "FastAPI",
  fastify: "Fastify",
  fastmcp: "FastMCP",
  fiber: "Fiber",
  flask: "Flask",
  gin: "Gin",
  gorilla: "gorilla/mux",
  hono: "Hono",
  koa: "Koa",
  mcp_go: "MCP Go SDK",
  mcp_go_mark3labs: "mcp-go",
  mcp_python: "MCP Python SDK",
  mcp_typescript: "MCP TypeScript SDK",
  nest: "NestJS",
  nestjs: "NestJS",
  "net/http": "Go net/http",
  next: "Next.js",
  nextjs: "Next.js",
  nextjs_pages: "Next.js",
  "react-router": "React Router",
  servemux: "Go net/http",
  spring: "Spring",
  "spring-mvc": "Spring",
  starlette: "Starlette",
  supabase: "Supabase",
  tauri: "Tauri",
  trpc: "tRPC",
  typer: "Typer",
};

/** frameworkName is the name to show for a stored framework value; one not
 * listed is written as it is stored. */
export function frameworkName(framework: string): string {
  return NAMES[framework] ?? framework;
}

/** frameworksBeside are the names to write beside a transport's label: one the
 * label has already ("Electron IPC") is left out. */
export function frameworksBeside(transport: string, frameworks: readonly string[]): string[] {
  const names = [...new Set(frameworks.map(frameworkName))];
  return transport === "tauri_ipc" && names.length === 1 ? names.filter((n) => n !== "Electron" && n !== "Tauri") : names;
}
