import { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
function hc() {
  console.log("ran hc");
  return { content: [{ type: "text", text: "hc" }] };
}
function h0() {
  console.log("ran h0");
  return { content: [{ type: "text", text: "h0" }] };
}
function h1() {
  console.log("ran h1");
  return { content: [{ type: "text", text: "h1" }] };
}
const server = new McpServer({ name: "probe", version: "1.0.0" });
server.registerTool("chained", { description: "c" }, hc).disable();
const t = server.registerTool("later", { description: "l" }, h0);
t.remove();
server.registerTool("later", { description: "l" }, h1);
await server.connect(new StdioServerTransport());
