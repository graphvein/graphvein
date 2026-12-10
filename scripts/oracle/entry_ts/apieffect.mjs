// apieffect computes, for each method of one class of a library release,
// the fields of `this` it may write, directly or through the class's own
// methods it calls on `this` (name-based, over-approximate), for the
// library API audit of the TypeScript entry rows: a method whose closure
// writes none of the fields the rows read is a candidate for "no effect".
// It parses the JavaScript source with the TypeScript compiler API; it
// never imports or runs the library.
//
// Usage:
//
//	node apieffect.mjs TYPESCRIPT_DIR PACKAGE_DIR FILE_GLOB CLASS
//
// Writes counted: `this.f = ...`, compound assignments, `delete this.f`,
// `this.f.push/splice/unshift/pop/shift/sort/reverse/fill/copyWithin/set/
// delete/clear/add(...)`, `this.f[k] = ...`, and TypeScript's compiled
// private fields (`__classPrivateFieldSet(this, _Class_f, ...)` and
// mutating calls on `__classPrivateFieldGet(this, _Class_f, "f")`). One
// JSON object per method on standard output: {method, writes, reads,
// calls, line}; reads are the this-fields (and compiled private fields)
// the method or its callees mention at all.
import fs from "node:fs";
import path from "node:path";
import { createRequire } from "node:module";

const [tsDir, root, fileGlob, cls] = process.argv.slice(2);
const ts = createRequire(path.join(path.resolve(tsDir), "x.js"))("typescript");

function files() {
  if (!fileGlob.includes("*")) return [fileGlob];
  const dir = path.dirname(fileGlob);
  const ext = path.basename(fileGlob).replaceAll("*", "");
  return fs.readdirSync(path.join(root, dir)).filter((f) => f.endsWith(ext)).sort().map((f) => path.posix.join(dir, f));
}

// withoutClassPrefix drops the "_<class>_" prefix TypeScript's private
// field helpers give a field's WeakMap (the class name is matched as text,
// never as a regular expression).
function withoutClassPrefix(text) {
  const prefix = `_${cls}_`;
  return text.startsWith(prefix) ? text.slice(prefix.length) : text;
}

const mutators = new Set(["push", "splice", "unshift", "pop", "shift", "sort", "reverse", "fill", "copyWithin", "set", "delete", "clear", "add"]);

// field returns the this-field a node denotes, or null.
function field(node, sf) {
  if (ts.isPropertyAccessExpression(node) && node.expression.kind === ts.SyntaxKind.ThisKeyword) return node.name.getText(sf);
  if (ts.isElementAccessExpression(node) && node.expression.kind === ts.SyntaxKind.ThisKeyword) return "[" + node.argumentExpression.getText(sf) + "]";
  if (ts.isCallExpression(node) && /^__classPrivateFieldGet$/.test(node.expression.getText(sf)) && node.arguments.length >= 2 &&
    node.arguments[0].kind === ts.SyntaxKind.ThisKeyword) {
    return "#" + withoutClassPrefix(node.arguments[1].getText(sf));
  }
  return null;
}

let found = false;
for (const rel of files()) {
  const sf = ts.createSourceFile(rel, fs.readFileSync(path.join(root, rel), "utf8"), ts.ScriptTarget.Latest, true, ts.ScriptKind.JS);
  const visit = (node) => {
    const name = (ts.isClassDeclaration(node) || ts.isClassExpression(node)) && node.name ? node.name.text :
      ts.isClassExpression(node) && ts.isVariableDeclaration(node.parent) && ts.isIdentifier(node.parent.name) ? node.parent.name.text : null;
    if (name === cls && !found) {
      found = true;
      const info = new Map();
      for (const m of node.members) {
        if (!m.name && !ts.isConstructorDeclaration(m)) continue;
        if (m.name && ts.isPrivateIdentifier(m.name)) continue;
        let mname = ts.isConstructorDeclaration(m) ? "constructor" : m.name.getText(sf);
        if (m.name && ts.isComputedPropertyName(m.name)) mname = "[" + mname.replace(/^\[|\]$/g, "").replace(/^\(?[\s\S]*,\s*/, "").replace(/\)$/, "") + "]";
        const writes = new Set(), calls = new Set(), reads = new Set();
        const walk = (n) => {
          const r = field(n, sf);
          if (r) reads.add(r);
          if (ts.isBinaryExpression(n) && n.operatorToken.kind >= ts.SyntaxKind.FirstAssignment && n.operatorToken.kind <= ts.SyntaxKind.LastAssignment) {
            let l = n.left;
            const f = field(l, sf);
            if (f) writes.add(f);
            while (ts.isPropertyAccessExpression(l) || ts.isElementAccessExpression(l)) {
              l = l.expression;
              const g = field(l, sf);
              if (g) { writes.add(g); break; }
            }
          }
          if (ts.isDeleteExpression(n)) {
            let l = n.expression;
            while (ts.isPropertyAccessExpression(l) || ts.isElementAccessExpression(l)) {
              const g = field(l, sf);
              if (g) { writes.add(g); break; }
              l = l.expression;
            }
          }
          if (ts.isCallExpression(n)) {
            const e = n.expression;
            if (ts.isPropertyAccessExpression(e)) {
              if (e.expression.kind === ts.SyntaxKind.ThisKeyword) calls.add(e.name.getText(sf));
              const g = field(e.expression, sf);
              if (g && mutators.has(e.name.getText(sf))) writes.add(g);
            }
            if (/^__classPrivateFieldSet$/.test(e.getText(sf)) && n.arguments.length >= 2 && n.arguments[0].kind === ts.SyntaxKind.ThisKeyword) {
              writes.add("#" + withoutClassPrefix(n.arguments[1].getText(sf)));
            }
          }
          ts.forEachChild(n, walk);
        };
        if (m.body) walk(m.body);
        if (ts.isPropertyDeclaration(m) && m.initializer) walk(m.initializer);
        const prev = info.get(mname);
        if (prev) { writes.forEach((w) => prev.writes.add(w)); calls.forEach((c) => prev.calls.add(c)); reads.forEach((c) => prev.reads.add(c)); }
        else info.set(mname, { writes, calls, reads, line: `${rel}:${sf.getLineAndCharacterOfPosition(m.getStart(sf)).line + 1}` });
      }
      // Closure over this-method calls.
      let changed = true;
      while (changed) {
        changed = false;
        for (const v of info.values()) {
          for (const c of v.calls) {
            const w = info.get(c);
            if (!w) continue;
            for (const f of w.writes) if (!v.writes.has(f)) { v.writes.add(f); changed = true; }
            for (const f of w.reads) if (!v.reads.has(f)) { v.reads.add(f); changed = true; }
          }
        }
      }
      for (const [k, v] of [...info.entries()].sort()) {
        process.stdout.write(JSON.stringify({ method: k, writes: [...v.writes].sort(), reads: [...v.reads].sort(), calls: [...v.calls].sort(), line: v.line }) + "\n");
      }
    }
    ts.forEachChild(node, visit);
  };
  visit(sf);
}
if (!found) {
  console.error(`apieffect: class ${cls} not found`);
  process.exit(1);
}
