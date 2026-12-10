import { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
function h1() {
  console.log("ran h1");
  return { content: [{ type: "text", text: "h1" }] };
}
const server = new McpServer({ name: "probe", version: "1.0.0" });
server.registerTool("a", { description: "a" }, h1);
server.registerPrompt("p", { description: "p" }, () => ({ messages: [] }));
server.registerPrompt("p", { description: "p" }, () => ({ messages: [] }));
await server.connect(new StdioServerTransport());
