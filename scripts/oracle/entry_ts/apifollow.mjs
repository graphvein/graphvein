// apifollow follows the functions behind the read rows of the TypeScript
// entry API audit across releases: for each named class member or
// top-level function it prints, per release, where the JavaScript source
// defines it and a hash of its text (comments and white space removed), so
// that the releases where a function changes can be read (behaviour lines).
// It parses the sources with the TypeScript compiler API; it never imports
// or runs the libraries.
//
// Usage:
//
//	node apifollow.mjs TYPESCRIPT_DIR FILE_GLOB NAME[,NAME...] PACKAGE_DIR...
//	node apifollow.mjs TYPESCRIPT_DIR FILE_GLOB NAME --diff OLD_DIR NEW_DIR
//
// FILE_GLOB is a path inside the package (`lib/command.js`) or a directory
// with `*.js` / `*.mjs` (`dist/*.mjs`, `dist/esm/server/*.js`). NAME is
// `Class.member` or a top-level function name. The first form prints one
// JSON object per release and name: {release, name, where, hash}; a
// change of hash between consecutive releases is a change point. The
// second prints the normalized text of NAME in both releases, for reading.
import fs from "node:fs";
import path from "node:path";
import crypto from "node:crypto";
import { createRequire } from "node:module";

const args = process.argv.slice(2);
const [tsDir, fileGlob, namesArg] = args;
const ts = createRequire(path.join(path.resolve(tsDir), "x.js"))("typescript");

function files(root) {
  if (!fileGlob.includes("*")) return fs.existsSync(path.join(root, fileGlob)) ? [fileGlob] : [];
  const dir = path.dirname(fileGlob);
  const ext = path.basename(fileGlob).replaceAll("*", "");
  if (!fs.existsSync(path.join(root, dir))) return [];
  return fs.readdirSync(path.join(root, dir)).filter((f) => f.endsWith(ext)).sort().map((f) => path.posix.join(dir, f));
}

// normalized returns the text of a node without comments and with white
// space collapsed (printer output, so formatting-only changes vanish).
const printer = ts.createPrinter({ removeComments: true });
function normalized(node, sf) {
  return printer.printNode(ts.EmitHint.Unspecified, node, sf).replace(/\s+/g, " ");
}

function find(root, name) {
  const [cls, member] = name.includes(".") ? name.split(".") : [null, name];
  for (const rel of files(root)) {
    const sf = ts.createSourceFile(rel, fs.readFileSync(path.join(root, rel), "utf8"), ts.ScriptTarget.Latest, true, ts.ScriptKind.JS);
    let hit = null;
    const visit = (node) => {
      if (hit) return;
      // A class declaration, or a bundler's `var Name = class { ... }`.
      const clsName = (ts.isClassDeclaration(node) || ts.isClassExpression(node)) && node.name ? node.name.text :
        ts.isClassExpression(node) && ts.isVariableDeclaration(node.parent) && ts.isIdentifier(node.parent.name) ? node.parent.name.text : null;
      if (cls && clsName === cls) {
        const parts = node.members.filter((m) => m.name && !ts.isPrivateIdentifier(m.name) && m.name.getText(sf) === member ||
          (member === "constructor" && ts.isConstructorDeclaration(m)));
        if (parts.length) {
          hit = { where: `${rel}:${sf.getLineAndCharacterOfPosition(parts[0].getStart(sf)).line + 1}`, text: parts.map((p) => normalized(p, sf)).join("\n") };
          return;
        }
      }
      if (!cls && ts.isFunctionDeclaration(node) && node.name && node.name.text === member) {
        hit = { where: `${rel}:${sf.getLineAndCharacterOfPosition(node.getStart(sf)).line + 1}`, text: normalized(node, sf) };
        return;
      }
      ts.forEachChild(node, visit);
    };
    visit(sf);
    if (hit) return hit;
  }
  return null;
}

function version(dir) {
  return JSON.parse(fs.readFileSync(path.join(dir, "package.json"), "utf8")).version;
}
function cmp(a, b) {
  const x = a.split(".").map(Number), y = b.split(".").map(Number);
  for (let i = 0; i < 3; i++) if (x[i] !== y[i]) return x[i] - y[i];
  return 0;
}

if (args[3] === "--diff") {
  for (const dir of [args[4], args[5]]) {
    const h = find(dir, namesArg);
    process.stdout.write(`== ${version(dir)} ${h ? h.where : "(absent)"}\n${h ? h.text.replace(/; /g, ";\n") : ""}\n`);
  }
} else {
  const dirs = args.slice(3).sort((a, b) => cmp(version(a), version(b)));
  for (const name of namesArg.split(",")) {
    for (const dir of dirs) {
      const h = find(dir, name);
      const hash = h ? crypto.createHash("sha256").update(h.text).digest("hex").slice(0, 12) : "";
      process.stdout.write(JSON.stringify({ release: version(dir), name, where: h ? h.where : "", hash }) + "\n");
    }
  }
}
