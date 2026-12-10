import { McpServer } from "@modelcontextprotocol/server";
import { StdioServerTransport } from "@modelcontextprotocol/server/stdio";
function h1() {
  console.log("ran h1");
  return { content: [{ type: "text", text: "h1" }] };
}
const server = new McpServer({ name: "probe", version: "1.0.0" });
server.registerTool("a", { description: "a" }, h1);
server.registerTool("a", { description: "a" }, h1);
await server.connect(new StdioServerTransport());
