// Oracle of the CommonJS require rows (RQ-2..RQ-4, MA-1..MA-3 of
// docs/lang/typescript-structure.md): Node's own require.resolve, run on a
// synthetic tree the Go test writes (no corpus or third-party code is
// loaded; module-alias is required only to register its resolver hook).
//
// Usage: node oracle.cjs <root> <cases.json> [<module-alias package dir>]
// cases.json: { "links": { "node_modules/<name>": "<member dir>" },
//   "cases": [ { "id", "file", "spec", "register": null |
//   { "base": "<dir>" } | { "default": "<package dir>" } } ] }
// Prints one JSON line per case: { "id", "file" } (a path relative to the
// root), { "id", "builtin" }, { "id", "outside" } (a path outside the
// root) or { "id", "error" } (the error code).
"use strict";
const fs = require("fs");
const path = require("path");
const { execFileSync } = require("child_process");

const [root, casesPath, aliasDir, group] = process.argv.slice(2);
const spec = JSON.parse(fs.readFileSync(casesPath, "utf8"));

function key(c) {
  if (!c.register) return "plain";
  return c.register.base !== undefined ? "base:" + c.register.base : "default:" + c.register.default;
}

if (group === undefined) {
  // Parent: create the workspace links as package managers do, then run
  // each registration group in its own process (module-alias changes
  // the loader of the whole process).
  for (const [link, target] of Object.entries(spec.links || {})) {
    const at = path.join(root, link);
    fs.mkdirSync(path.dirname(at), { recursive: true });
    if (!fs.existsSync(at)) fs.symlinkSync(path.join(root, target), at, "dir");
  }
  const groups = [...new Set(spec.cases.map(key))];
  for (const g of groups) {
    process.stdout.write(execFileSync(process.execPath, [__filename, root, casesPath, aliasDir || "", g], { encoding: "utf8" }));
  }
  process.exit(0);
}

const Module = require("module");
if (group.startsWith("base:")) {
  require(aliasDir)({ base: path.join(root, group.slice(5)) });
} else if (group.startsWith("default:")) {
  // init() without a base reads the package.json above the node_modules
  // folder module-alias is installed in: install a copy there.
  const at = path.join(root, group.slice(8), "node_modules", "module-alias");
  if (!fs.existsSync(at)) fs.cpSync(aliasDir, at, { recursive: true });
  require(path.join(at, "register.js"));
}
for (const c of spec.cases) {
  if (key(c) !== group) continue;
  let out;
  try {
    const r = Module.createRequire(path.join(root, c.file)).resolve(c.spec);
    if (Module.isBuiltin(r)) out = { builtin: r };
    else {
      const rel = path.relative(fs.realpathSync(root), r);
      out = rel.startsWith("..") || path.isAbsolute(rel) ? { outside: r } : { file: rel.split(path.sep).join("/") };
    }
  } catch (e) {
    out = { error: e.code || String(e) };
  }
  process.stdout.write(JSON.stringify({ id: c.id, ...out }) + "\n");
}
