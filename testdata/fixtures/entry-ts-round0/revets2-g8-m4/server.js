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
function h3() {
  console.log("ran h3");
  return { content: [{ type: "text", text: "h3" }] };
}
const server = new McpServer({ name: "probe", version: "1.0.0" });
server.registerTool("a", { description: "a" }, h1);
function ghost() {
  server.registerTool("ghost", { description: "g" }, h2);
}
function extra() {
  server.registerTool("extra", { description: "e" }, h3);
}
if (process.env.FIXMCP_EXTRA) extra();
await server.connect(new StdioServerTransport());
