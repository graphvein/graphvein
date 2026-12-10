import { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
function searchA() {
  console.log("ran searchA");
  return { content: [{ type: "text", text: "searchA" }] };
}
function searchB() {
  console.log("ran searchB");
  return { content: [{ type: "text", text: "searchB" }] };
}
const server = new McpServer({ name: "probe", version: "1.0.0" });
if (process.env.FIXMCP_LEGACY) {
  server.registerTool("search", { description: "search" }, searchB);
} else {
  server.registerTool("search", { description: "search" }, searchA);
}
await server.connect(new StdioServerTransport());
