import { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
import { CallToolRequestSchema } from "@modelcontextprotocol/sdk/types.js";
function h1() {
  console.log("ran h1");
  return { content: [{ type: "text", text: "h1" }] };
}
function h2() {
  console.log("ran h2");
  return { content: [{ type: "text", text: "h2" }] };
}
const server = new McpServer({ name: "probe", version: "1.0.0" });
server.registerTool("a", { description: "a" }, h1);
const { server: low } = server;
low.setRequestHandler(CallToolRequestSchema, async () => h2());
await server.connect(new StdioServerTransport());
