import { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
function search() {
  console.log("ran search");
  return { content: [{ type: "text", text: "search" }] };
}
const server = new McpServer({ name: "probe", version: "1.0.0" });
function registerSearch(s) {
  s.registerTool("search", { description: "search" }, search);
}
registerSearch(server);
registerSearch(server);
await server.connect(new StdioServerTransport());
