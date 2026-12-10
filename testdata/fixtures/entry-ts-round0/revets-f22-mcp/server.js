import { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
function ping() {
  console.log("ran ping");
  return { content: [{ type: "text", text: "ping" }] };
}
function admin() {
  console.log("ran admin");
  return { content: [{ type: "text", text: "admin" }] };
}
function build() {
  const server = new McpServer({ name: "probe", version: "1.0.0" });
  server.registerTool("ping", { description: "ping" }, ping);
  if (!process.env.FIXMCP_ADMIN) return server;
  server.registerTool("admin", { description: "admin" }, admin);
  return server;
}
await build().connect(new StdioServerTransport());
