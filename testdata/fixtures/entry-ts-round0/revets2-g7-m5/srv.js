import { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
function h1() {
  console.log("ran h1");
  return { content: [{ type: "text", text: "h1" }] };
}
export const srv = new McpServer({ name: "probe", version: "1.0.0" });
srv.registerTool("a", { description: "a" }, h1);
