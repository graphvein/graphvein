import { Command } from "commander";
import { McpServer } from "@modelcontextprotocol/server";
import { serveStdio, StdioServerTransport } from "@modelcontextprotocol/server/stdio";
import { createServer } from "./tools.js";
function h3() {
  console.log("ran h3");
  return { content: [{ type: "text", text: "h3" }] };
}
function runOther() {
  console.log("ran runOther");
}
const program = new Command();
// `mcp` serves the factory's server on stdio; `serve` builds a server in
// the action and connects it; `other` serves nothing.
program.command("mcp").action(() => {
  serveStdio(createServer);
});
program.command("serve").action(async () => {
  const server = new McpServer({ name: "probe-serve", version: "1.0.0" });
  server.registerTool("s", { description: "s" }, h3);
  await server.connect(new StdioServerTransport());
});
program.command("other").action(runOther);
program.parse();
