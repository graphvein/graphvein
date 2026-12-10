#!/usr/bin/env node
import { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
async function f() { return { then() { throw new Error("t"); } }; }
f();
const server = new McpServer({ name: "s", version: "1.0.0" });
server.registerTool("first", { description: "f" }, async () => {
  console.log("ran first");
  return { content: [] };
});
await server.connect(new StdioServerTransport());
