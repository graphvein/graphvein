#!/usr/bin/env node
const { McpServer } = require("@modelcontextprotocol/sdk/server/mcp.js");
const { StdioServerTransport } = require("@modelcontextprotocol/sdk/server/stdio.js");
const server = new McpServer({ name: "s", version: "1.0.0" });
server.registerTool("alpha", { description: "a" }, async () => {
  console.log("ran alpha");
  return { content: [] };
});
process.on("unhandledRejection", (e) => console.error("kept alive", e.message));
server.connect(new StdioServerTransport()).then(() => {
  throw new Error("stop");
});
