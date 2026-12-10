import { McpServer } from "@modelcontextprotocol/server";
function h1() {
  console.log("ran h1");
  return { content: [{ type: "text", text: "h1" }] };
}
function h2() {
  console.log("ran h2");
  return { content: [{ type: "text", text: "h2" }] };
}
function h3() {
  console.log("ran h3");
  return { content: [{ type: "text", text: "h3" }] };
}
export function createServer(era) {
  const server = new McpServer({ name: "probe-" + era, version: "1.0.0" });
  server.registerTool("a", { title: "A tool", annotations: { readOnlyHint: true } }, h1);
  server.registerTool("b", { description: "b" }, h2);
  if (process.env.FIXMCP_EXTRA) {
    server.registerTool("m", { description: "extra" }, h3);
  }
  return server;
}
