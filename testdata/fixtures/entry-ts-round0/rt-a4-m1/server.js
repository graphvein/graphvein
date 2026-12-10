#!/usr/bin/env node
import { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
const server = new McpServer({ name: "s", version: "1.0.0" });
async function main() {
  await server.connect(new StdioServerTransport());
}
main();
server.registerTool("late", { description: "l" }, async () => {
  console.log("ran late");
  return { content: [] };
});
