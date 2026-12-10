import { McpServer } from "@modelcontextprotocol/server";
function h1() {
  console.log("ran h1");
  return { content: [{ type: "text", text: "h1" }] };
}
function h2() {
  console.log("ran h2");
  return { content: [{ type: "text", text: "h2" }] };
}
export function createServer() {
  const server = new McpServer({ name: "probe-mcp", version: "1.0.0" });
  server.registerTool("a", { title: "A tool", annotations: { readOnlyHint: true } }, h1);
  server.registerTool("b", { description: "b" }, h2);
  return server;
}
