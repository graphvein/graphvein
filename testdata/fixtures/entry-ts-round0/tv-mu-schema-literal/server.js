#!/usr/bin/env node
import { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
const server = new McpServer({ name: "s", version: "1.0.0" });
server.registerTool("first", { inputSchema: { a: 1 } }, async () => ({ content: [] }));
await server.connect(new StdioServerTransport());
