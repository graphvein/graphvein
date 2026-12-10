// apilist lists the public API of the TypeScript entry libraries
// (commander, @commander-js/extra-typings, yargs, @modelcontextprotocol/sdk
// 1.x, @modelcontextprotocol/server 2.x) from their npm tarballs, for the
// library API audit of the TypeScript entry rows. It parses the packages'
// declaration files and JavaScript sources with the TypeScript compiler
// API; it never imports or runs the libraries.
//
// Usage:
//
//	node apilist.mjs TYPESCRIPT_DIR LIBRARY PACKAGE_DIR...
//
// TYPESCRIPT_DIR holds node_modules/typescript (scratch). Each PACKAGE_DIR
// is one extracted release (its package.json names the version). The
// output, one JSON object per line on standard output, is the union over
// the releases: every symbol with the releases that have it (ranges over
// the given releases in version order), its signature and position at the
// newest release that has it, and the implementation line where the
// JavaScript source defines it.
//
// Symbols: every export of the library's entry modules (classes,
// interfaces, type aliases, functions, variables) and their members
// (methods, properties, accessors, constructors, interface and object
// type members), the EventEmitter methods a class inherits from
// node:events, and the members the JavaScript source of the reached
// classes defines without declaring them (underscore methods and fields:
// a program can still call them).
import fs from "node:fs";
import path from "node:path";
import { createRequire } from "node:module";

const [tsDir, library, ...pkgDirs] = process.argv.slice(2);
if (!tsDir || !library || pkgDirs.length === 0) {
  console.error("usage: node apilist.mjs TYPESCRIPT_DIR LIBRARY PACKAGE_DIR...");
  process.exit(2);
}
const ts = createRequire(path.join(path.resolve(tsDir), "x.js"))("typescript");

// Entry modules per library: declaration files (exports listed), the
// JavaScript files searched for implementations, the classes whose
// undeclared source members are listed, and JavaScript-only entry modules.
const config = {
  commander: {
    dts: [["commander", "typings/index.d.ts"]],
    impl: ["lib/command.js", "lib/option.js", "lib/argument.js", "lib/help.js", "lib/error.js", "index.js", "esm.mjs"],
    sourceClasses: [["commander", "lib/command.js", "Command"]],
    jsExports: [],
  },
  "@commander-js/extra-typings": {
    dts: [["@commander-js/extra-typings", "index.d.ts"]],
    impl: ["index.js", "esm.mjs"],
    sourceClasses: [],
    jsExports: [["@commander-js/extra-typings (index.js)", "index.js"], ["@commander-js/extra-typings (esm.mjs)", "esm.mjs"]],
  },
  yargs: {
    dts: [],
    impl: ["build/lib/yargs-factory.js", "build/lib/command.js"],
    sourceClasses: [
      ["yargs", "build/lib/yargs-factory.js", "YargsInstance"],
      ["yargs (getInternalMethods().getCommandInstance())", "build/lib/command.js", "CommandInstance"],
    ],
    jsExports: [["yargs", "index.mjs"], ["yargs/helpers", "helpers/helpers.mjs"], ["yargs (index.cjs)", "index.cjs"]],
  },
  "@modelcontextprotocol/sdk": {
    dts: [
      ["server/mcp.js", "dist/esm/server/mcp.d.ts"],
      ["server/index.js", "dist/esm/server/index.d.ts"],
      ["shared/protocol.js", "dist/esm/shared/protocol.d.ts"],
      ["experimental/tasks/mcp-server.js", "dist/esm/experimental/tasks/mcp-server.d.ts"],
      ["experimental/tasks/server.js", "dist/esm/experimental/tasks/server.d.ts"],
      ["server/stdio.js", "dist/esm/server/stdio.d.ts"],
      ["server/streamableHttp.js", "dist/esm/server/streamableHttp.d.ts"],
      ["server/webStandardStreamableHttp.js", "dist/esm/server/webStandardStreamableHttp.d.ts"],
      ["server/sse.js", "dist/esm/server/sse.d.ts"],
      ["server/completable.js", "dist/esm/server/completable.d.ts"],
      ["inMemory.js", "dist/esm/inMemory.d.ts"],
    ],
    impl: "dist/esm/**/*.js",
    sourceClasses: [],
    jsExports: [],
  },
  "@modelcontextprotocol/server": {
    dts: [["@modelcontextprotocol/server", "dist/index.d.mts"], ["@modelcontextprotocol/server/stdio", "dist/stdio.d.mts"]],
    impl: "dist/*.mjs",
    sourceClasses: [],
    jsExports: [],
  },
}[library];
if (!config) {
  console.error(`apilist: unknown library ${library}`);
  process.exit(2);
}

// The EventEmitter methods of node:events (Node.js API reference, class
// EventEmitter), listed for a class that extends EventEmitter.
const eventEmitterMethods = [
  "addListener", "emit", "eventNames", "getMaxListeners", "listenerCount", "listeners", "off", "on", "once",
  "prependListener", "prependOnceListener", "rawListeners", "removeAllListeners", "removeListener", "setMaxListeners",
];

function versionKey(v) {
  return v.split(".").map((x) => parseInt(x, 10));
}
function compareVersions(a, b) {
  const x = versionKey(a), y = versionKey(b);
  for (let i = 0; i < 3; i++) if (x[i] !== y[i]) return x[i] - y[i];
  return 0;
}

function oneLine(text) {
  const s = text.replace(/\/\*[\s\S]*?\*\//g, "").replace(/\/\/[^\n]*/g, "").replace(/\s+/g, " ").trim();
  return s.length > 240 ? s.slice(0, 237) + "..." : s;
}
function lineOf(sf, node) {
  return sf.getLineAndCharacterOfPosition(node.getStart(sf)).line + 1;
}
function memberName(m, sf) {
  if (!m.name) return null;
  if (ts.isComputedPropertyName(m.name)) {
    // A compiler folds field initialisations into a computed key as a
    // comma expression: the key is its last operand.
    let e = m.name.expression;
    while (ts.isBinaryExpression(e) && e.operatorToken.kind === ts.SyntaxKind.CommaToken) e = e.right;
    if (ts.isParenthesizedExpression(e)) e = e.expression;
    while (ts.isBinaryExpression(e) && e.operatorToken.kind === ts.SyntaxKind.CommaToken) e = e.right;
    return "[" + e.getText(sf) + "]";
  }
  if (ts.isPrivateIdentifier(m.name)) return null; // #private: unreachable from outside
  return m.name.getText(sf).replace(/^["']|["']$/g, "");
}
function modifiers(m) {
  const mods = ts.getCombinedModifierFlags ? ts.getCombinedModifierFlags(m) : 0;
  const out = [];
  if (mods & ts.ModifierFlags.Private) out.push("private");
  if (mods & ts.ModifierFlags.Protected) out.push("protected");
  if (mods & ts.ModifierFlags.Static) out.push("static");
  if (mods & ts.ModifierFlags.Readonly) out.push("readonly");
  if (mods & ts.ModifierFlags.Abstract) out.push("abstract");
  return out;
}
function memberKind(m) {
  if (ts.isMethodDeclaration(m) || ts.isMethodSignature(m)) return "method";
  if (ts.isPropertyDeclaration(m) || ts.isPropertySignature(m)) {
    if (m.type && (ts.isFunctionTypeNode(m.type))) return "method";
    return "property";
  }
  if (ts.isGetAccessorDeclaration(m)) return "getter";
  if (ts.isSetAccessorDeclaration(m)) return "setter";
  if (ts.isConstructorDeclaration(m) || ts.isConstructSignatureDeclaration(m)) return "constructor";
  if (ts.isCallSignatureDeclaration(m)) return "call";
  if (ts.isIndexSignatureDeclaration(m)) return "index";
  return null;
}

// The implementation index of one release: class name -> member -> line,
// and top-level function/const name -> line, over the implementation files.
function walkFiles(root, pattern) {
  if (Array.isArray(pattern)) return pattern.filter((f) => fs.existsSync(path.join(root, f)));
  const [base, glob] = pattern.split(/\/(?=[^/]*\*)/);
  const deep = glob.startsWith("**/");
  const ext = glob.slice(glob.lastIndexOf("*") + 1);
  const out = [];
  const walk = (rel) => {
    const abs = path.join(root, rel);
    if (!fs.existsSync(abs)) return;
    for (const e of fs.readdirSync(abs, { withFileTypes: true })) {
      const r = path.posix.join(rel, e.name);
      if (e.isDirectory()) { if (deep && e.name !== "examples" && e.name !== "node_modules") walk(r); }
      else if (e.name.endsWith(ext)) out.push(r);
    }
  };
  walk(base);
  return out.sort();
}
function implIndex(root) {
  const classes = new Map();
  const top = new Map();
  for (const rel of walkFiles(root, config.impl)) {
    const text = fs.readFileSync(path.join(root, rel), "utf8");
    const sf = ts.createSourceFile(rel, text, ts.ScriptTarget.Latest, true, ts.ScriptKind.JS);
    const visit = (node, depth) => {
      // A class declaration, or a bundler's `var Name = class { ... }`.
      const name = (ts.isClassDeclaration(node) || ts.isClassExpression(node)) && node.name ? node.name.text :
        ts.isClassExpression(node) && ts.isVariableDeclaration(node.parent) && ts.isIdentifier(node.parent.name) ? node.parent.name.text : null;
      if (name) {
        if (!classes.has(name)) {
          const members = new Map();
          for (const m of node.members) {
            const n = memberName(m, sf);
            if (n && !members.has(n)) members.set(n, `${rel}:${lineOf(sf, m)}`);
          }
          members.set("<class>", `${rel}:${lineOf(sf, node)}`);
          classes.set(name, members);
        }
      } else if (ts.isFunctionDeclaration(node) && node.name && depth <= 1) {
        if (!top.has(node.name.text)) top.set(node.name.text, `${rel}:${lineOf(sf, node)}`);
      } else if (ts.isVariableStatement(node) && depth <= 1) {
        for (const d of node.declarationList.declarations) {
          if (ts.isIdentifier(d.name) && !top.has(d.name.text)) top.set(d.name.text, `${rel}:${lineOf(sf, d)}`);
        }
      }
      ts.forEachChild(node, (c) => visit(c, depth + 1));
    };
    visit(sf, 0);
  }
  return { classes, top };
}

// optionRows lists the members of object-literal parameter types of a
// method or function (`registerTool(name, config: { title?: ... })`): the
// keys of an options object the library reads.
function optionRows(fn, sf, mod, full, impl) {
  const out = [];
  for (const p of fn.parameters || []) {
    if (!p.type || !ts.isTypeLiteralNode(p.type) || !ts.isIdentifier(p.name)) continue;
    for (const m of p.type.members) {
      const n = memberName(m, sf);
      if (!n) continue;
      out.push({ module: mod, kind: "option", name: `${full}(${p.name.text}).${n}`, signature: oneLine(m.getText(sf)),
        pos: `${posRel(sf)}:${lineOf(sf, m)}`, impl });
    }
  }
  return out;
}
let posRoot = "";
function posRel(sf) {
  return path.relative(posRoot, sf.fileName).split(path.sep).join("/");
}

// listRelease returns the symbols of one extracted release.
function listRelease(root) {
  posRoot = root;
  const rows = [];
  const seen = new Set();
  const impl = implIndex(root);
  const add = (r) => {
    const key = `${r.module}\u0000${r.kind}\u0000${r.name}`;
    if (seen.has(key)) return;
    seen.add(key);
    rows.push(r);
  };
  const implOf = (owner, member) => {
    const c = impl.classes.get(owner);
    if (c && member && c.has(member)) return c.get(member);
    if (c && !member) return c.get("<class>");
    if (!member && impl.top.has(owner)) return impl.top.get(owner);
    return "";
  };

  // Declaration files.
  const entries = config.dts.filter(([, f]) => fs.existsSync(path.join(root, f)));
  if (entries.length) {
    const program = ts.createProgram(entries.map(([, f]) => path.join(root, f)), {
      allowJs: false, noEmit: true, skipLibCheck: true, types: [], noResolve: false,
      module: ts.ModuleKind.NodeNext, moduleResolution: ts.ModuleResolutionKind.NodeNext, target: ts.ScriptTarget.ES2022,
    });
    const checker = program.getTypeChecker();
    for (const [mod, f] of entries) {
      const sf = program.getSourceFile(path.join(root, f));
      const msym = checker.getSymbolAtLocation(sf);
      if (!msym) continue;
      const exports = checker.getExportsOfModule(msym).slice().sort((a, b) => a.name.localeCompare(b.name));
      for (const ex of exports) {
        let sym = ex;
        if (sym.flags & ts.SymbolFlags.Alias) {
          try { sym = checker.getAliasedSymbol(sym); } catch { /* unresolved */ }
        }
        const decls = sym.declarations || [];
        if (decls.length === 0) {
          // A re-export from a package outside this one (v2's
          // @modelcontextprotocol/core): the export specifier's line.
          const spec = (ex.declarations || [])[0];
          const pos = spec ? `${posRel(spec.getSourceFile())}:${lineOf(spec.getSourceFile(), spec)}` : "";
          add({ module: mod, kind: "export", name: ex.name, signature: "(re-export from another package)", pos, impl: "" });
          continue;
        }
        const d = decls[0];
        const dsf = d.getSourceFile();
        const rel = path.relative(root, dsf.fileName).split(path.sep).join("/");
        const pos = `${rel}:${lineOf(dsf, d)}`;
        let kind = "export";
        if (ts.isClassDeclaration(d)) kind = "class";
        else if (ts.isInterfaceDeclaration(d)) kind = "interface";
        else if (ts.isTypeAliasDeclaration(d)) kind = "type";
        else if (ts.isFunctionDeclaration(d)) kind = "function";
        else if (ts.isVariableDeclaration(d)) kind = "variable";
        else if (ts.isEnumDeclaration(d)) kind = "enum";
        else if (ts.isModuleDeclaration(d)) kind = "namespace";
        let sig = "";
        if (kind === "function") sig = oneLine(d.getText(dsf).replace(/^export\s+/, "").replace(/^declare\s+/, ""));
        else if (kind === "variable") sig = oneLine(d.type ? d.type.getText(dsf) : "");
        else if (kind === "class" || kind === "interface") {
          const h = (d.heritageClauses || []).map((c) => oneLine(c.getText(dsf))).join(" ");
          sig = h;
        } else if (kind === "type") sig = oneLine(d.type.getText(dsf));
        const shown = ex.name;
        add({ module: mod, kind, name: shown, signature: sig, pos, impl: implOf(sym.name, null) });
        // Members.
        let members = null;
        if (ts.isClassDeclaration(d) || ts.isInterfaceDeclaration(d)) members = [];
        for (const dd of decls) {
          if (ts.isClassDeclaration(dd) || ts.isInterfaceDeclaration(dd)) members.push(...dd.members.map((m) => [m, dd.getSourceFile()]));
        }
        if (kind === "type") {
          members = [];
          const collect = (t) => {
            if (!t) return;
            if (ts.isTypeLiteralNode(t)) members.push(...t.members.map((m) => [m, dsf]));
            else if (ts.isIntersectionTypeNode(t)) t.types.forEach(collect);
            else if (ts.isParenthesizedTypeNode(t)) collect(t.type);
          };
          collect(d.type);
        }
        if (kind === "function") optionRows(d, dsf, mod, shown, implOf(sym.name, null)).forEach(add);
        if (members) {
          const done = new Map();
          const options = [];
          for (const [m, msf] of members) {
            const mk = memberKind(m);
            if (!mk || mk === "index") continue;
            let n = mk === "constructor" ? "constructor" : mk === "call" ? "(call)" : memberName(m, msf);
            if (n === null) continue;
            const mods = modifiers(m);
            const k = mods.includes("static") ? "static " + mk : mk;
            const mkind = (kind === "class" ? "" : kind + " ") + k;
            const full = `${shown}.${n}`;
            const id = `${mkind} ${full}`;
            if (done.has(id)) { done.get(id).overloads++; continue; }
            const mrel = path.relative(root, msf.fileName).split(path.sep).join("/");
            let msig = oneLine(m.getText(msf));
            const r = { module: mod, kind: mkind, name: full, signature: msig, pos: `${mrel}:${lineOf(msf, m)}`, impl: implOf(sym.name, n === "constructor" ? "constructor" : n), overloads: 1 };
            done.set(id, r);
            optionRows(m, msf, mod, full, r.impl).forEach((o) => options.push(o));
          }
          for (const r of done.values()) {
            if (r.overloads > 1) r.signature += ` (+${r.overloads - 1} overloads)`;
            delete r.overloads;
            add(r);
          }
          options.forEach(add);
          // Inherited EventEmitter methods.
          if (ts.isClassDeclaration(d)) {
            for (const hc of d.heritageClauses || []) {
              for (const t of hc.types) {
                if (t.expression.getText(dsf) === "EventEmitter") {
                  for (const m of eventEmitterMethods) {
                    add({ module: mod, kind: "inherited method", name: `${shown}.${m}`, signature: "node:events EventEmitter", pos, impl: "" });
                  }
                }
              }
            }
          }
        }
      }
    }
  }

  // Undeclared members of the reached classes, from the JavaScript source.
  for (const [mod, rel, cls] of config.sourceClasses) {
    const abs = path.join(root, rel);
    if (!fs.existsSync(abs)) continue;
    const sf = ts.createSourceFile(rel, fs.readFileSync(abs, "utf8"), ts.ScriptTarget.Latest, true, ts.ScriptKind.JS);
    const declared = new Set(rows.filter((r) => r.name.startsWith(cls + ".")).map((r) => r.name));
    const visit = (node) => {
      if (ts.isClassDeclaration(node) && node.name && node.name.text === cls) {
        const h = (node.heritageClauses || []).map((c) => oneLine(c.getText(sf))).join(" ");
        if (!rows.some((r) => r.kind === "class" && r.name === cls)) {
          add({ module: mod, kind: "class", name: cls, signature: h, pos: `${rel}:${lineOf(sf, node)}`, impl: `${rel}:${lineOf(sf, node)}` });
        }
        if (/extends EventEmitter/.test(h)) {
          for (const m of eventEmitterMethods) {
            if (!declared.has(`${cls}.${m}`)) add({ module: mod, kind: "inherited method", name: `${cls}.${m}`, signature: "node:events EventEmitter (" + h + ")", pos: `${rel}:${lineOf(sf, node)}`, impl: "" });
          }
        }
        for (const m of node.members) {
          const mk = memberKind(m);
          if (!mk || mk === "index") continue;
          const n = mk === "constructor" ? "constructor" : memberName(m, sf);
          if (n === null) continue;
          const isStatic = (ts.getCombinedModifierFlags(m) & ts.ModifierFlags.Static) !== 0;
          const full = `${cls}.${n}`;
          const params = m.parameters ? "(" + m.parameters.map((p) => oneLine(p.getText(sf))).join(", ") + ")" : "";
          if (!declared.has(full)) add({ module: mod, kind: (isStatic ? "static " : "") + "source " + mk, name: full, signature: params, pos: `${rel}:${lineOf(sf, m)}`, impl: `${rel}:${lineOf(sf, m)}` });
          if (mk === "constructor" && m.body) {
            // Fields set in the constructor: this.x = ...
            const fields = (n2) => {
              if (ts.isBinaryExpression(n2) && n2.operatorToken.kind === ts.SyntaxKind.EqualsToken &&
                ts.isPropertyAccessExpression(n2.left) && n2.left.expression.kind === ts.SyntaxKind.ThisKeyword &&
                !ts.isPrivateIdentifier(n2.left.name)) {
                const f = `${cls}.${n2.left.name.text}`;
                if (!declared.has(f)) add({ module: mod, kind: "source field", name: f, signature: "", pos: `${rel}:${lineOf(sf, n2)}`, impl: `${rel}:${lineOf(sf, n2)}` });
              }
              ts.forEachChild(n2, fields);
            };
            fields(m.body);
          }
        }
      }
      ts.forEachChild(node, visit);
    };
    visit(sf);
    // yargs: the argv getter YargsFactory defines on each instance.
    if (cls === "YargsInstance") {
      const visit2 = (node) => {
        if (ts.isCallExpression(node) && node.expression.getText(sf) === "Object.defineProperty" && node.arguments.length >= 2 &&
          ts.isStringLiteral(node.arguments[1])) {
          add({ module: mod, kind: "source getter", name: `${cls}.${node.arguments[1].text}`, signature: "Object.defineProperty in YargsFactory", pos: `${rel}:${lineOf(sf, node)}`, impl: `${rel}:${lineOf(sf, node)}` });
        }
        ts.forEachChild(node, visit2);
      };
      visit2(sf);
    }
  }

  // Exports of JavaScript-only entry modules.
  for (const [mod, rel] of config.jsExports) {
    const abs = path.join(root, rel);
    if (!fs.existsSync(abs)) continue;
    const sf = ts.createSourceFile(rel, fs.readFileSync(abs, "utf8"), ts.ScriptTarget.Latest, true, ts.ScriptKind.JS);
    const exp = (name, node, sig) => add({ module: mod, kind: "export", name, signature: sig, pos: `${rel}:${lineOf(sf, node)}`, impl: `${rel}:${lineOf(sf, node)}` });
    for (const st of sf.statements) {
      if (ts.isExportDeclaration(st)) {
        if (!st.exportClause) exp("*", st, "export * from " + (st.moduleSpecifier ? st.moduleSpecifier.getText(sf) : ""));
        else if (ts.isNamedExports(st.exportClause)) for (const e of st.exportClause.elements) exp(e.name.text, e, oneLine(e.getText(sf)));
        else exp("* as " + st.exportClause.name.text, st, oneLine(st.getText(sf)));
      } else if (ts.isExportAssignment(st)) {
        exp("default", st, oneLine(st.expression.getText(sf)));
      } else if (ts.isVariableStatement(st) && st.modifiers && st.modifiers.some((m) => m.kind === ts.SyntaxKind.ExportKeyword)) {
        for (const d of st.declarationList.declarations) {
          if (ts.isIdentifier(d.name)) exp(d.name.text, d, oneLine(d.initializer ? d.initializer.getText(sf) : ""));
          else if (ts.isObjectBindingPattern(d.name)) for (const e of d.name.elements) exp(e.name.getText(sf), e, "destructured from " + oneLine(d.initializer.getText(sf)));
        }
      } else if ((ts.isFunctionDeclaration(st) || ts.isClassDeclaration(st)) && st.name && st.modifiers && st.modifiers.some((m) => m.kind === ts.SyntaxKind.ExportKeyword)) {
        exp(st.name.text, st, "");
      } else if (ts.isExpressionStatement(st)) {
        // CommonJS: exports.x = ..., module.exports = ...
        const e = st.expression;
        if (ts.isBinaryExpression(e) && e.operatorToken.kind === ts.SyntaxKind.EqualsToken) {
          const l = e.left.getText(sf);
          const m = /^(?:module\.)?exports\.([A-Za-z_$][\w$]*)$/.exec(l);
          if (m) exp(m[1], st, oneLine(e.right.getText(sf)));
          else if (/^(?:exports = )?module\.exports$/.test(l) || l === "module.exports") exp("module.exports", st, oneLine(e.right.getText(sf)));
          else if (ts.isBinaryExpression(e.right) && /module\.exports/.test(e.right.getText(sf))) exp("module.exports", st, oneLine(e.right.right.getText(sf)));
        }
      }
    }
  }
  return rows;
}

// Union over the releases.
const releases = pkgDirs.map((d) => {
  const pj = JSON.parse(fs.readFileSync(path.join(d, "package.json"), "utf8"));
  if (pj.name !== library) throw new Error(`${d}: package ${pj.name}, want ${library}`);
  return { dir: d, version: pj.version };
}).sort((a, b) => compareVersions(a.version, b.version));
const order = releases.map((r) => r.version);
const union = new Map();
for (const r of releases) {
  for (const row of listRelease(r.dir)) {
    const key = `${row.module}\u0000${row.kind}\u0000${row.name}`;
    let u = union.get(key);
    if (!u) { u = { row, versions: [] }; union.set(key, u); }
    u.versions.push(r.version);
    u.row = row; // newest wins (releases are in order)
  }
}
function ranges(vs) {
  const idx = vs.map((v) => order.indexOf(v)).sort((a, b) => a - b);
  const out = [];
  let start = idx[0], prev = idx[0];
  for (const i of idx.slice(1).concat([Infinity])) {
    if (i === prev + 1) { prev = i; continue; }
    out.push(start === prev ? order[start] : `${order[start]}..${order[prev]}`);
    start = prev = i;
  }
  return out.join(", ");
}
const out = [...union.values()].map(({ row, versions }) => ({
  library, module: row.module, kind: row.kind, name: row.name, signature: row.signature,
  releases: ranges(versions), pos: row.pos ? `${row.pos}@${versions[versions.length - 1]}` : "",
  impl: row.impl ? `${row.impl}@${versions[versions.length - 1]}` : "",
}));
out.sort((a, b) => (a.module + "\u0000" + a.name + "\u0000" + a.kind).localeCompare(b.module + "\u0000" + b.name + "\u0000" + b.kind));
for (const r of out) process.stdout.write(JSON.stringify(r) + "\n");
