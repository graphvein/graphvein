import { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
import { CallToolRequestSchema } from "@modelcontextprotocol/sdk/types.js";
function h1() {
  console.log("ran h1");
  return { content: [{ type: "text", text: "h1" }] };
}
function a() {
  console.log("ran a");
  return { content: [{ type: "text", text: "a" }] };
}
const server = new McpServer({ name: "probe", version: "1.0.0" });
server.server.setRequestHandler(CallToolRequestSchema, async () => h1());
server.registerTool("a", { description: "a" }, a);
await server.connect(new StdioServerTransport());
