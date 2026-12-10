// mcp-preload: loaded with `node --import` into a fixture MCP server
// program by run.mjs. It replaces the transport of every server the
// program connects (the SDK's own `connect`, on the server's real Protocol
// object, still runs: a registration after it still throws) with one end
// of the SDK's in-memory transport, and after the program's own code has
// run (a short timer), lists the tools through a real client on the other
// end and calls each one with empty arguments (v2: a close of the
// program's servers waits until then). The fixture handlers print
// `ran <name>`; the preload records those lines per call. One JSON line
// prefixed `@@oracle ` goes to standard output; then the process exits.
//
// Environment: ORACLE_MCP_SDK (directory of the @modelcontextprotocol/sdk
// package whose Client and InMemoryTransport are used), ORACLE_MCP_FLAVOUR
// (`v1`: patch the sdk's Protocol; `v2`: patch @modelcontextprotocol/server's
// Protocol and Server), ORACLE_MCP_SERVER (directory of the v2 package),
// ORACLE_MCP_WAIT (milliseconds before listing, default 300).
import path from "node:path";
import { pathToFileURL } from "node:url";
import { createRequire } from "node:module";

const sdk = process.env.ORACLE_MCP_SDK;
const flavour = process.env.ORACLE_MCP_FLAVOUR || "v1";
const wait = Number(process.env.ORACLE_MCP_WAIT || 300);
const imp = (p) => import(pathToFileURL(p).href);

const { Client } = await imp(path.join(sdk, "dist/esm/client/index.js"));
const { InMemoryTransport } = await imp(path.join(sdk, "dist/esm/inMemory.js"));

const out = { servers: [] };
let timer = null;
const realWrite = process.stdout.write.bind(process.stdout);
let capture = null;
process.stdout.write = (chunk, ...rest) => {
  if (capture) { capture.push(String(chunk)); return true; }
  return realWrite(chunk, ...rest);
};

const queue = [];
async function listAndCall(entry, b) {
  try {
    const client = new Client({ name: "oracle", version: "1.0.0" });
    client.__oracleClient = true;
    await client.connect(b);
    const listed = await client.listTools();
    entry.tools = listed.tools.map((t) => ({ name: t.name, title: t.title ?? null, annotations: t.annotations ?? null }));
    for (const t of listed.tools) {
      capture = [];
      try {
        await client.callTool({ name: t.name, arguments: {} });
      } catch (e) {
        entry.calls[t.name + "!error"] = String(e && e.message || e).slice(0, 120);
      }
      const text = capture.join("");
      capture = null;
      entry.calls[t.name] = text.split("\n").filter((l) => l.startsWith("ran ")).map((l) => l.slice(4).trim());
    }
  } catch (e) {
    capture = null;
    entry.error = String(e && e.message || e).slice(0, 200);
  }
}

function patch(proto, label) {
  const orig = proto.connect;
  if (!orig || orig.__oraclePatched) return;
  const wrapped = async function (transport) {
    // The oracle's own client is a Protocol too.
    if (this.__oracleClient) return orig.call(this, transport);
    const [a, b] = InMemoryTransport.createLinkedPair();
    const entry = { via: label, tools: null, calls: {}, error: null };
    out.servers.push(entry);
    queue.push([entry, b]);
    const r = await orig.call(this, a);
    // List after the program's own code has run (one timer for all the
    // servers it connects).
    clearTimeout(timer);
    timer = setTimeout(async () => {
      for (const [e, end] of queue) await listAndCall(e, end);
      finish();
    }, wait);
    return r;
  };
  wrapped.__oraclePatched = true;
  proto.connect = wrapped;
}

// A server v2 `serveStdio` program closes its server when standard input
// ends (the oracle writes one message and closes it): until the listing
// is done, a close of a program's server is held off.
let listed = false;
function holdClose(proto) {
  const orig = proto.close;
  if (!orig || orig.__oraclePatched) return;
  const wrapped = async function (...args) {
    if (this.__oracleClient || listed) return orig.apply(this, args);
    return undefined;
  };
  wrapped.__oraclePatched = true;
  proto.close = wrapped;
}

function finish() {
  listed = true;
  realWrite("@@oracle " + JSON.stringify(out) + "\n");
  process.exit(0);
}

if (flavour === "v1") {
  const { Protocol } = await imp(path.join(sdk, "dist/esm/shared/protocol.js"));
  patch(Protocol.prototype, "esm");
  const req = createRequire(path.join(sdk, "package.json"));
  try {
    const cjs = req(path.join(sdk, "dist/cjs/shared/protocol.js"));
    patch(cjs.Protocol.prototype, "cjs");
  } catch { /* no CommonJS build */ }
} else {
  const srv = await imp(path.join(process.env.ORACLE_MCP_SERVER, "dist/index.mjs"));
  // Server overrides connect from 2.3.0; patch the class that defines it.
  if (Object.prototype.hasOwnProperty.call(srv.Server.prototype, "connect")) patch(srv.Server.prototype, "v2-server");
  else patch(srv.Protocol.prototype, "v2-protocol");
  holdClose(srv.Protocol.prototype);
  if (Object.prototype.hasOwnProperty.call(srv.Server.prototype, "close")) holdClose(srv.Server.prototype);
  holdClose(srv.McpServer.prototype);
}
