#!/usr/bin/env node
import { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
const VERSION = "1.0.0";
const server = new McpServer({ name: "s", version: VERSION, title: `S ${VERSION}` }, { capabilities: { logging: {} }, instructions: "use first" });
server.registerTool("first", { description: "f" }, async () => {
  console.log("ran first");
  return { content: [] };
});
await server.connect(new StdioServerTransport());
