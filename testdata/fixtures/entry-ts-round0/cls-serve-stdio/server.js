import { serveStdio } from "@modelcontextprotocol/server/stdio";
import { createServer } from "./tools.js";
// The SDK calls the factory at the connection's first message, with the
// connection's context, and connects the server it returns.
serveStdio((ctx) => createServer(ctx.era));
