import { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
import { z } from "zod";
function handleC() {
  console.log("ran handleC");
  return { content: [{ type: "text", text: "handleC" }] };
}
const server = new McpServer({ name: "probe", version: "1.0.0" });
server.tool("zobj", z.object({ q: z.string() }), handleC);
await server.connect(new StdioServerTransport());
