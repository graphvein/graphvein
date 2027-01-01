// oracle.cjs MODULES ROOT: every call and `new` in the files of ROOT whose
// callee the TypeScript checker resolves to a function, method or class of
// ROOT, with the identity Graphvein gives that declaration. Used by
// TestCallerOracle (internal/lang/typescript/callers_test.go) on our own
// fixture; it reads files only.
const path = require("path");
const ts = require(path.join(process.argv[2], "node_modules", "typescript"));
const root = process.argv[3];

const config = ts.readConfigFile(path.join(root, "tsconfig.json"), ts.sys.readFile).config;
const parsed = ts.parseJsonConfigFileContent(config, ts.sys, root);
const files = ts.sys.readDirectory(root, [".ts", ".tsx", ".js"]);
const program = ts.createProgram(files, { ...parsed.options, allowJs: true, checkJs: true, noLib: false });
const checker = program.getTypeChecker();
const rel = (f) => path.relative(root, f).split(path.sep).join("/");
const escape = (s) => encodeURIComponent(s).replace(/[!'()*]/g, (c) => "%" + c.charCodeAt(0).toString(16).toUpperCase());

// owners is the qualified name of a declaration: the named functions,
// methods, classes and object constants around it, and its own name.
function qualified(d) {
  const parts = [];
  for (let n = d; n && !ts.isSourceFile(n); n = n.parent) {
    if (ts.isVariableDeclaration(n)) {
      const f = n.initializer;
      if (f && (ts.isArrowFunction(f) || ts.isFunctionExpression(f) || ts.isObjectLiteralExpression(f))) parts.unshift(n.name.getText());
    } else if (ts.isFunctionDeclaration(n) || ts.isClassLike(n) || ts.isMethodDeclaration(n)) {
      if (n.name) parts.unshift(n.name.getText());
    } else if (ts.isFunctionExpression(n) && n.name && !ts.isVariableDeclaration(n.parent)) {
      parts.unshift(n.name.getText());
    }
  }
  return parts.join(".");
}

function target(symbol) {
  while (symbol && symbol.flags & ts.SymbolFlags.Alias) symbol = checker.getAliasedSymbol(symbol);
  for (const d of (symbol && symbol.declarations) || []) {
    const file = d.getSourceFile().fileName;
    if (!file.startsWith(root + path.sep) && !file.startsWith(root + "/")) continue;
    let kind = "";
    if (ts.isFunctionDeclaration(d) && d.body) kind = "function";
    else if (ts.isMethodDeclaration(d) && d.body) kind = "method";
    else if (ts.isClassLike(d)) kind = "class";
    else if (ts.isVariableDeclaration(d) && d.initializer && (ts.isArrowFunction(d.initializer) || ts.isFunctionExpression(d.initializer))) kind = "function";
    if (kind) return `${kind}:${rel(file).split("/").map(escape).join("/")}#${escape(qualified(d))}`;
  }
  return "";
}

const out = [];
for (const name of files) {
  const file = program.getSourceFile(name);
  const lines = file.getLineStarts();
  const at = (pos) => {
    const line = file.getLineAndCharacterOfPosition(pos).line;
    return [line + 1, Buffer.byteLength(file.text.slice(lines[line], pos))];
  };
  const visit = (n) => {
    if (ts.isCallExpression(n) || ts.isNewExpression(n)) {
      const c = n.expression;
      const symbol = ts.isIdentifier(c) ? checker.getSymbolAtLocation(c) : ts.isPropertyAccessExpression(c) ? checker.getSymbolAtLocation(c.name) : undefined;
      const to = target(symbol);
      if (to) {
        const [start_line, start_column] = at(n.getStart());
        const [end_line, end_column] = at(n.end);
        out.push({ file: rel(name), span: { start_line, start_column, end_line, end_column }, source: "", target: to });
      }
    }
    ts.forEachChild(n, visit);
  };
  visit(file);
}
console.log(JSON.stringify(out));
