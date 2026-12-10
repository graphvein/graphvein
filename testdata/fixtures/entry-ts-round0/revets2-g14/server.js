import { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
function late() {
  console.log("ran late");
  return { content: [{ type: "text", text: "late" }] };
}
const server = new McpServer({ name: "probe", version: "1.0.0" });
await server.connect(new StdioServerTransport());
server.registerTool("late", { description: "late" }, late);
