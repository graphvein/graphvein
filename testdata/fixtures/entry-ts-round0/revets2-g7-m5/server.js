import { StdioServerTransport } from "@modelcontextprotocol/sdk/server/stdio.js";
import * as ns from "./srv.js";
function h2() {
  console.log("ran h2");
  return { content: [{ type: "text", text: "h2" }] };
}
ns.srv["registerTool"]("a", { description: "a" }, h2);
await ns.srv.connect(new StdioServerTransport());
