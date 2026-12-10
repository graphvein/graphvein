import yargs from "yargs";
import { hideBin } from "yargs/helpers";
import { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
function h1() {
  console.log("ran h1");
  return { content: [{ type: "text", text: "h1" }] };
}
function runX() {
  console.log("ran runX");
}
// A server built at the top level; the handler of `mcp` connects it.
const server = new McpServer({ name: "probe-top", version: "1.0.0" });
server.registerTool("t", { description: "t" }, h1);
function startServer() {
  server.connect(new StdioServerTransport());
}
yargs(hideBin(process.argv)).command("mcp", "serve the tools", {}, startServer).command("x", "x", {}, runX).parse();
