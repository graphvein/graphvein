// The Effect HTTP oracle (ADR 0153, docs/extract/effect-http.md): it runs one
// project of testdata/fixtures/effect-http with a real release of the library
// and writes what the library does with it. Fixtures only; it never runs code
// of another repository.
//
//   node oracle.cjs --install <folder with node_modules> --project <fixture project> --work <empty folder> --out <file>
//
// Output: sends (the method and address of every request that an export whose
// name starts with "send" hands to the HTTP client), commands (every command
// below an export whose name starts with "cli", with its path, alias and
// whether help leaves it out), served (the status and body that the server of an
// export named webServer gives for every request in probes.json beside src),
// tools (the tools that the layer toolLayers registers with an MCP server).
"use strict";
const fs = require("fs");
const path = require("path");
const { createRequire } = require("module");

const args = {};
for (let i = 2; i < process.argv.length; i += 2) args[process.argv[i].slice(2)] = path.resolve(process.argv[i + 1]);
const ts = createRequire(path.join(args.install, "index.js"))("typescript");

// The project is copied, so its imports find the installed packages.
const project = path.join(args.work, "project");
fs.mkdirSync(project, { recursive: true });
fs.symlinkSync(path.join(args.install, "node_modules"), path.join(args.work, "node_modules"));
fs.writeFileSync(path.join(project, "package.json"), '{"type":"module"}');
const src = path.join(args.project, "src");
const files = fs.readdirSync(src).filter((f) => f.endsWith(".ts")).sort();
for (const f of files) {
  const out = ts.transpileModule(fs.readFileSync(path.join(src, f), "utf8"), {
    fileName: f,
    compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022, useDefineForClassFields: false },
  });
  // Node.js wants the extension of a relative import.
  const text = out.outputText.replace(/((?:from\s+|import\()")(\.\.?\/[^"]+)(")/g, "$1$2.mjs$3");
  fs.writeFileSync(path.join(project, f.replace(/\.ts$/, ".mjs")), text);
}
fs.writeFileSync(
  path.join(project, "run-oracle.mjs"),
  `
import { Effect } from "effect";
const http = await import(${JSON.stringify(httpModule())});
const files = ${JSON.stringify(files.map((f) => f.replace(/\.ts$/, "")))};
const { HttpClient, HttpClientResponse } = http;
const out = { sends: {}, commands: {}, served: {}, tools: {} };
const probes = ${JSON.stringify(probes())};
let sent = [];
const recorder = HttpClient.make((request) => {
  sent.push(request.method + " " + request.url);
  return Effect.succeed(HttpClientResponse.fromWeb(request, new Response("{}", { status: 200 })));
});
async function tree(root) {
  const list = [];
  if (root.descriptor) {
    // Effect 3 keeps the names and subcommands in the descriptor; a
    // command without subcommands names itself.
    const D = await import("@effect/cli/CommandDescriptor");
    const { HashMap, HashSet } = await import("effect");
    const visit = (d, path) => {
      list.push({ path });
      for (const [name, sub] of HashMap.toEntries(D.getSubcommands(d))) if (sub !== d) visit(sub, [...path, name]);
    };
    visit(root.descriptor, [...HashSet.values(D.getNames(root.descriptor))].slice(0, 1));
  } else {
    const visit = (c, path) => {
      list.push({ path: [...path, c.name], ...(c.alias ? { alias: c.alias } : {}), ...(c.unlisted ? { unlisted: true } : {}) });
      const last = new Map(c.subcommands.flatMap((g) => g.commands).map((s) => [s.name, s]));
      for (const s of last.values()) visit(s, [...path, c.name]);
    };
    visit(root, []);
  }
  return list.sort((a, b) => (a.path.join(" ") < b.path.join(" ") ? -1 : 1));
}
for (const f of files) {
  const m = await import("./" + f + ".mjs");
  for (const [name, v] of Object.entries(m).sort((a, b) => (a[0] < b[0] ? -1 : 1))) {
    if (name === "toolLayers") {
      const { Layer } = await import("effect");
      const { McpServer } = await import("effect/ai/McpServer");
      const added = [];
      const recording = Layer.effect(McpServer, Effect.map(McpServer.make, (server) => ({ ...server, addTool: (o) => Effect.sync(() => void added.push(o.tool)) })));
      await Effect.runPromise(Effect.scoped(Layer.build(v.pipe(Layer.provide(recording)))));
      for (const tool of added) out.tools[tool.name] = { readOnly: tool.annotations?.readOnlyHint, destructive: tool.annotations?.destructiveHint };
      continue;
    }
    if (name === "workerServer") {
      for (const at of ["/queue/depth", "/queue/size"]) {
        const answer = await Effect.runPromise(Effect.gen(function* () {
          const handler = yield* v();
          return yield* Effect.promise(() => handler(new Request("http://localhost" + at)));
        }).pipe(Effect.scoped));
        out.served["GET " + at] = { status: answer.status, body: (await answer.text()).slice(0, 40) };
      }
      continue;
    }
    if (name === "webServer") {
      const { handler } = v();
      for (const probe of probes) {
        const [method, at] = probe.split(" ");
        const response = await handler(new Request("http://localhost" + at, { method }));
        out.served[probe] = { status: response.status, body: (await response.text()).slice(0, 40) };
      }
      continue;
    }
    if (/^cli[A-Z]/.test(name)) {
      const root = Effect.isEffect(v) && v.name === undefined && v.descriptor === undefined ? await Effect.runPromise(v) : v;
      out.commands[f + ".ts#" + name] = await tree(root);
      continue;
    }
    if (!/^send/.test(name)) continue;
    sent = [];
    let failure;
    await Effect.runPromise(Effect.scoped(Effect.provideService(v, HttpClient.HttpClient, recorder))).catch((e) => (failure = String(e?.message ?? e).split("\\n")[0]));
    out.sends[f + ".ts#" + name] = { sent, ...(failure ? { failure } : {}) };
  }
}
for (const part of Object.keys(out)) if (Object.keys(out[part]).length === 0) delete out[part];
process.stdout.write(JSON.stringify(out, null, 1) + "\\n");
process.exit(0);
`,
);
function probes() {
  const file = path.join(args.project, "probes.json");
  return fs.existsSync(file) ? JSON.parse(fs.readFileSync(file, "utf8")) : [];
}
function httpModule() {
  if (fs.existsSync(path.join(args.install, "node_modules/@effect/platform"))) return "@effect/platform";
  return fs.existsSync(path.join(args.install, "node_modules/effect/src/http")) ? "effect/http" : "effect/unstable/http";
}
const run = require("child_process").spawnSync(process.execPath, [path.join(project, "run-oracle.mjs")], { encoding: "utf8" });
if (run.status !== 0) {
  process.stderr.write(run.stderr + run.stdout);
  process.exit(1);
}
fs.writeFileSync(args.out, run.stdout);
