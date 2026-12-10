#!/usr/bin/env node
import { McpServer, NoSuchExport } from "@modelcontextprotocol/server";
import { StdioServerTransport } from "@modelcontextprotocol/server/stdio";
const server = new McpServer({ name: "s", version: "1.0.0" });
server.registerTool("first", { description: "x" }, async () => {
  console.log("ran first");
  return { content: [] };
});
await server.connect(new StdioServerTransport());
