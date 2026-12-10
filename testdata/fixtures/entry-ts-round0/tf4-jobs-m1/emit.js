#!/usr/bin/env node
const { McpServer } = require("@modelcontextprotocol/sdk/server/mcp.js");
const { StdioServerTransport } = require("@modelcontextprotocol/sdk/server/stdio.js");
const server = new McpServer({ name: "s", version: "1.0.0" });
server.registerTool("alpha", { description: "a" }, async () => {
  console.log("ran alpha");
  return { content: [] };
});
const { EventEmitter } = require("node:events");
const bus = new EventEmitter();
bus.on("ready", () => {
  throw new Error("stop");
});
server.connect(new StdioServerTransport());
bus.emit("ready");
