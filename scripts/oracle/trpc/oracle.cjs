// The tRPC oracle (ADR 0104, docs/extract/trpc.md): it runs one project of
// testdata/fixtures/trpc with a real tRPC release and writes what the
// runtime and the TypeScript compiler say about it. Fixtures only; it never
// runs code of another repository.
//
//   node oracle.cjs --install <folder with node_modules> --project <fixture project> --work <empty folder> --out <file>
//
// Output: routers (every exported router with its procedures' paths and
// types), failures (modules and functions that throw), calls (the paths and
// types each exported function really calls), types (compiler errors).
"use strict";
const fs = require("fs");
const path = require("path");
const Module = require("module");
const util = require("util");

const args = {};
for (let i = 2; i < process.argv.length; i += 2) args[process.argv[i].slice(2)] = path.resolve(process.argv[i + 1]);
const ts = require(path.join(args.install, "node_modules/typescript"));

const files = [];
(function list(dir) {
  for (const e of fs.readdirSync(dir, { withFileTypes: true })) {
    const p = path.join(dir, e.name);
    if (e.isDirectory()) list(p);
    else if (/\.tsx?$/.test(e.name)) files.push(p);
  }
})(path.join(args.project, "src"));
files.sort();

// The project is copied, so its imports find the installed packages.
fs.mkdirSync(args.work, { recursive: true });
fs.cpSync(args.project, path.join(args.work, "project"), { recursive: true });
fs.symlinkSync(path.join(args.install, "node_modules"), path.join(args.work, "project/node_modules"));
const built = path.join(args.work, "project/built");
fs.mkdirSync(built, { recursive: true });
fs.writeFileSync(path.join(built, "package.json"), '{"type":"commonjs"}');
for (const f of files) {
  const rel = path.relative(path.join(args.project, "src"), f).replace(/\.tsx?$/, ".js");
  const out = ts.transpileModule(fs.readFileSync(f, "utf8"), {
    fileName: f,
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022, jsx: ts.JsxEmit.ReactJSX, esModuleInterop: true },
  });
  fs.mkdirSync(path.dirname(path.join(built, rel)), { recursive: true });
  fs.writeFileSync(path.join(built, rel), out.outputText);
}

// recorded collects what the function being run calls.
let recorded = [];
const isRouter = (v) => v && (typeof v === "object" || typeof v === "function") && v._def && v._def.router === true;

// watch makes every procedure of a router record its path and type when a
// caller, a helper or an adapter runs it.
const watched = new WeakSet();
function watch(router) {
  if (!isRouter(router) || watched.has(router)) return router;
  watched.add(router);
  const all = router._def.procedures;
  for (const key of Object.keys(all)) {
    const real = all[key];
    if (typeof real !== "function") continue;
    const wrapped = (opts) => {
      recorded.push({ path: opts.path, type: kindOf(real) });
      return real(opts);
    };
    wrapped._def = real._def;
    all[key] = wrapped;
  }
  return router;
}
const kindOf = (p) => p._def.type || (p._def.query ? "query" : p._def.mutation ? "mutation" : "subscription");

async function load(router) {
  for (;;) {
    const lazy = Object.values(router._def.lazy || {});
    if (lazy.length === 0) return;
    for (const l of lazy) await l.load();
  }
}

const resolve = Module._resolveFilename;
Module._resolveFilename = function (request, ...rest) {
  if (request.startsWith("~/")) request = path.join(built, request.slice(2));
  return resolve.call(this, request, ...rest);
};
const loadModule = Module._load;
const { observable } = require(path.join(args.install, "node_modules/@trpc/server/observable"));
Module._load = function (request, ...rest) {
  const real = loadModule.call(this, request, ...rest);
  if (request === "@trpc/client") {
    // The terminating link records the operation instead of sending it.
    const link = () => () => ({ op }) =>
      observable((observer) => {
        recorded.push({ path: op.path, type: op.type });
        observer.next({ result: { type: "data", data: null } });
        observer.complete();
      });
    return new Proxy(real, { get: (t, k) => (k === "httpBatchLink" ? link : t[k]) });
  }
  if (request.startsWith("@trpc/server/adapters/")) {
    return new Proxy(real, { get: (t, k) => (k === "fetchRequestHandler" ? (o) => t[k]({ ...o, router: watch(o.router) }) : t[k]) });
  }
  return real;
};

(async () => {
  const out = { trpc: require(path.join(args.install, "node_modules/@trpc/server/package.json")).version, routers: [], failures: [], calls: [], types: [] };
  const modules = [];
  for (const f of files) {
    const rel = path.relative(args.project, f);
    const js = path.join(built, path.relative(path.join(args.project, "src"), f).replace(/\.tsx?$/, ".js"));
    try {
      modules.push([rel, require(js)]);
    } catch (e) {
      out.failures.push({ file: rel, name: null, error: String(e.message) });
    }
  }
  for (const [file, exports] of modules) {
    for (const [name, value] of Object.entries(exports)) {
      if (!isRouter(value)) continue;
      try {
        await load(value);
      } catch (e) {
        out.failures.push({ file, name, error: String(e.message) });
      }
      const procedures = {};
      for (const [p, proc] of Object.entries(value._def.procedures)) procedures[p] = kindOf(proc);
      out.routers.push({ file, name, procedures });
      watch(value);
    }
  }
  // A function is run where it is written: barrels (index files) come last.
  const ran = new Set();
  modules.sort((a, b) => /\/index\.ts$/.test(a[0]) - /\/index\.ts$/.test(b[0]));
  for (const [file, exports] of modules) {
    for (const [name, value] of Object.entries(exports)) {
      if (ran.has(value)) continue;
      ran.add(value);
      // Components and hooks need a renderer: the compiler checks them.
      if (typeof value !== "function" || util.types.isProxy(value) || value._def || /^(use|[A-Z])/.test(name) || file === "src/server/trpc.ts") continue;
      recorded = [];
      let error = null;
      try {
        const argument = name === "rename" ? exports.client : name === "handle" ? new Request("http://x/internal/flush", { method: "POST" }) : "x";
        const result = await value(argument, "y");
        if (isRouter(result)) await load(result);
      } catch (e) {
        error = String(e.message);
      }
      await new Promise((r) => setTimeout(r, 5));
      const seen = new Set();
      const calls = recorded.filter((c) => !seen.has(c.path + c.type) && seen.add(c.path + c.type)).sort((a, b) => (a.path < b.path ? -1 : 1));
      if (calls.length > 0) out.calls.push({ file, name, calls });
      if (error) out.failures.push({ file, name, error });
    }
  }
  const config = ts.getParsedCommandLineOfConfigFile(path.join(args.work, "project/tsconfig.json"), { noEmit: true }, { ...ts.sys, onUnRecoverableConfigFileDiagnostic: () => {} });
  const program = ts.createProgram(config.fileNames, config.options);
  for (const d of ts.getPreEmitDiagnostics(program)) {
    const where = d.file ? path.relative(path.join(args.work, "project"), d.file.fileName) + ":" + (d.file.getLineAndCharacterOfPosition(d.start).line + 1) : "";
    out.types.push(where + " " + ts.flattenDiagnosticMessageText(d.messageText, " ").slice(0, 300));
  }
  fs.writeFileSync(args.out, JSON.stringify(out, null, 2) + "\n");
  process.exit(0);
})().catch((e) => {
  console.error(e);
  process.exit(1);
});
