import { McpServer } from "@modelcontextprotocol/server";
import { registerTool } from "./tool.js";
import { allTools } from "./tools.js";
export function createServer(options) {
  const server = new McpServer({ name: "loop", version: "1.0.0" });
  for (const tool of options.tools ?? allTools) {
    registerTool(server, tool);
  }
  return server;
}
