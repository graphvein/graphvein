import { Command } from "commander";
import { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import type { Bus } from "./bus";

export function run(bus: Bus, server: McpServer, logger: any, cli?: Command) {
  bus.command("start", () => {});
  logger.tool("called", 1);
  server.tool("find", async () => ({ content: [] }));
}
