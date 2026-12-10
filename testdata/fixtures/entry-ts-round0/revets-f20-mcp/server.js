import { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
function ping() {
  console.log("ran ping");
  return { content: [{ type: "text", text: "ping" }] };
}
function base() {
  return new McpServer({ name: "probe", version: "1.0.0" });
}
function httpServer() {
  const s = base();
  s.registerTool("ping", { description: "ping" }, ping);
  return s;
}
function stdioServer() {
  const s = base();
  s.registerTool("ping", { description: "ping" }, ping);
  return s;
}
await httpServer().connect(new StdioServerTransport());
await stdioServer().connect(new StdioServerTransport());
