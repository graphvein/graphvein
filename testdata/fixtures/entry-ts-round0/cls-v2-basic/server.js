import { McpServer } from "@modelcontextprotocol/server";
import { StdioServerTransport } from "@modelcontextprotocol/server/stdio";
function h1() {
  console.log("ran h1");
  return { content: [{ type: "text", text: "h1" }] };
}
function h2() {
  console.log("ran h2");
  return { content: [{ type: "text", text: "h2" }] };
}
const server = new McpServer({ name: "probe", version: "1.0.0" });
server.registerTool("a", { title: "A tool", annotations: { readOnlyHint: true } }, h1);
const t = server.registerTool("b", { description: "b" }, h1);
t.update({ callback: h2 });
await server.connect(new StdioServerTransport());
