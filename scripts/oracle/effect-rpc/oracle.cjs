// The Effect RPC oracle (ADR 0137, docs/extract/effect-rpc.md): it runs one
// project of testdata/fixtures/effect-rpc with a real release of the library
// and writes what the library says about it. Fixtures only; it never runs
// code of another repository.
//
//   node oracle.cjs --install <folder with node_modules> --project <fixture project> --work <empty folder> --out <file>
//
// Output: groups (every exported group with the paths of its procedures),
// layers (every exported handler layer with the paths it handles and the
// names of the functions), sends (the paths each exported function whose name
// starts with "call" really sends, read from the HTTP requests).
"use strict";
const fs = require("fs");
const path = require("path");
const { createRequire } = require("module");

const args = {};
for (let i = 2; i < process.argv.length; i += 2) args[process.argv[i].slice(2)] = path.resolve(process.argv[i + 1]);
const ts = require(path.join(args.install, "node_modules/typescript"));

// The project is copied, so its imports find the installed packages.
const project = path.join(args.work, "project");
fs.mkdirSync(args.work, { recursive: true });
fs.symlinkSync(path.join(args.install, "node_modules"), path.join(args.work, "node_modules"));
const src = path.join(args.project, "src");
const files = fs.readdirSync(src).filter((f) => f.endsWith(".ts")).sort();
fs.mkdirSync(project, { recursive: true });
fs.writeFileSync(path.join(project, "package.json"), '{"type":"commonjs"}');
for (const f of files) {
  const out = ts.transpileModule(fs.readFileSync(path.join(src, f), "utf8"), {
    fileName: f,
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022, esModuleInterop: true, useDefineForClassFields: false },
  });
  fs.writeFileSync(path.join(project, f.replace(/\.ts$/, ".js")), out.outputText);
}

const load = createRequire(path.join(project, "index.js"));

// The answers let a function that sends several requests go on.
const answers = { UserUpdate: "ada", "users.get": { id: "1" }, ListUsers: ["ada"], "files.write": 1, "admin.files.write": 1, "books.list": "a", "books.save": 1, "books.drop": "b", "inks.list": "c", GetOrder: "d" };
const streams = new Set(["users.watch", "files.read", "admin.files.read", "books.watch", "WatchOrders"]);
let sent = [];
globalThis.fetch = async (url, init) => {
  let body = init.body;
  if (body && typeof body.getReader === "function") body = await new Response(body).text();
  if (body instanceof Uint8Array) body = Buffer.from(body).toString("utf8");
  const requests = [].concat(JSON.parse(body)).filter((r) => r._tag === "Request");
  const out = [];
  for (const r of requests) {
    sent.push(r.tag);
    out.push({ _tag: "Exit", requestId: r.id, exit: streams.has(r.tag) || answers[r.tag] === undefined ? { _tag: "Success", value: null } : { _tag: "Success", value: answers[r.tag] } });
  }
  return new Response(JSON.stringify(out), { headers: { "content-type": "application/json" } });
};

const isGroup = (v) => v && typeof v.toLayer === "function" && v.requests && typeof v.requests.keys === "function";
const paths = (context) =>
  [...(context.unsafeMap ?? context.mapUnsafe).entries()]
    .filter(([key]) => /rpc\/Rpc\//.test(key))
    .map(([key, value]) => ({ path: key.slice(key.indexOf("rpc/Rpc/") + 8), handler: value.handler.name }))
    .sort((a, b) => (a.path < b.path ? -1 : 1));

(async () => {
  const { Effect, Layer } = load("effect");
  const out = { groups: {}, layers: {}, sends: {} };
  for (const f of files) {
    const m = load("./" + f.replace(/\.ts$/, ".js"));
    for (const [name, v] of Object.entries(m).sort((a, b) => (a[0] < b[0] ? -1 : 1))) {
      const id = `${f}#${name}`;
      if (isGroup(v)) out.groups[id] = [...v.requests.keys()].sort();
      else if (/Live$/.test(name) && Layer.isLayer(v) && name !== "ProtocolLive") out.layers[id] = paths(await Effect.runPromise(Effect.scoped(Layer.build(v))));
      else if (/^build/.test(name)) out.layers[id] = paths(await Effect.runPromise(Effect.scoped(v)));
      else if (typeof v === "function" && /^call/.test(name)) {
        sent = [];
        let failure;
        const run = Promise.resolve()
          .then(() => v())
          .catch((e) => (failure = String(e && e.message ? e.message : e).split("\n")[0]));
        await Promise.race([run, new Promise((r) => setTimeout(r, 2000))]);
        out.sends[id] = { sent, ...(failure ? { failure } : {}) };
      }
    }
  }
  fs.writeFileSync(args.out, JSON.stringify(out, null, 2) + "\n");
  process.exit(0);
})().catch((e) => {
  console.error(e);
  process.exit(1);
});
