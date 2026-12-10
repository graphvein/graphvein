import { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
function h1() {
  console.log("ran h1");
  return { content: [{ type: "text", text: "h1" }] };
}
function h2() {
  console.log("ran h2");
  return { content: [{ type: "text", text: "h2" }] };
}
const server = new McpServer({ name: "probe", version: "1.0.0" });
const t = server.registerTool("a", { description: "a" }, h1);
for (const x of [t]) x.update({ callback: h2 });
await server.connect(new StdioServerTransport());
