import { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
function h1() {
  console.log("ran h1");
  return { content: [{ type: "text", text: "h1" }] };
}
const server = new McpServer({ name: "probe", version: "1.0.0" });
const base = { title: "Base title", annotations: { readOnlyHint: false } };
server.registerTool("s", { title: "Literal title", annotations: { readOnlyHint: true }, ...base }, h1);
await server.connect(new StdioServerTransport());
