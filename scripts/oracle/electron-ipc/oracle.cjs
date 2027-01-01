// The oracle of Electron messages (ADR 0155, docs/extract/electron-ipc.md): it
// starts testdata/fixtures/electron-ipc/app with a released Electron and
// writes which handler answers each function whose name starts with "call".
// Fixtures only; it never runs code of another repository.
//
//   node oracle.cjs --electron <folder of the Electron release> \
//     --install <folder with node_modules: typescript, @electron-toolkit/preload> \
//     --project <fixture app> --work <empty folder> --out <file>
//
// It needs a display; without one, start it with xvfb-run.
"use strict";
const fs = require("fs");
const path = require("path");
const { spawnSync } = require("child_process");

const args = {};
for (let i = 2; i < process.argv.length; i += 2) args[process.argv[i].slice(2)] = path.resolve(process.argv[i + 1]);
const ts = require(path.join(args.install, "node_modules/typescript"));

const project = path.join(args.work, "project");
fs.mkdirSync(project, { recursive: true });
fs.symlinkSync(path.join(args.install, "node_modules"), path.join(args.work, "node_modules"));
const walk = (folder) => fs.readdirSync(folder, { withFileTypes: true }).flatMap((e) => (e.isDirectory() ? walk(path.join(folder, e.name)) : [path.join(folder, e.name)]));
for (const file of walk(path.join(args.project, "src"))) {
  const to = path.join(project, path.relative(args.project, file));
  fs.mkdirSync(path.dirname(to), { recursive: true });
  if (!file.endsWith(".ts") || file.endsWith(".test.ts")) {
    fs.copyFileSync(file, to);
    continue;
  }
  const page = file.includes(path.join("src", "page"));
  let text = ts.transpileModule(fs.readFileSync(file, "utf8"), {
    fileName: path.relative(args.project, file),
    compilerOptions: { module: ts.ModuleKind.CommonJS, target: ts.ScriptTarget.ES2022, esModuleInterop: true, inlineSourceMap: !page },
  }).outputText;
  if (page) {
    // A page has no modules: each file is a function that is called once.
    const name = path.basename(file, ".ts");
    text = `window.modules ??= {}; ((exports) => { const require = (n) => window.modules[n.replace("./", "")];\n${text}\n})(window.modules[${JSON.stringify(name)}] = {});`;
  }
  fs.writeFileSync(to.replace(/\.ts$/, ".js"), text);
}
const html = path.join(project, "src/page/index.html");
fs.writeFileSync(html, fs.readFileSync(html, "utf8").replace('<script src="app.js">', '<script src="bridge.js"></script><script src="app.js">'));
fs.writeFileSync(path.join(project, "package.json"), '{"name":"fixture-app","main":"oracle-main.js"}');

// Notes where a handler is registered, and when it runs.
fs.writeFileSync(
  path.join(project, "oracle-watch.js"),
  `process.setSourceMapsEnabled(true);
const places = () => [...new Error().stack.matchAll(/(src\\/[\\w./-]+\\.ts):(\\d+)/g)].map((m) => m[1] + ":" + m[2]);
module.exports = (target, methods, report) => {
  for (const name of methods) {
    const original = target[name].bind(target);
    target[name] = (channel, run) => {
      const at = places();
      return original(channel, at.length === 0 ? run : (...a) => { report({ channel, at }); return run(...a); });
    };
  }
};
`,
);
// Runs in front of the preload script, and gives its functions to the oracle.
const preload = path.join(project, "src/preload/index.js");
fs.renameSync(preload, path.join(project, "src/preload/fixture.js"));
fs.writeFileSync(
  preload,
  `const { contextBridge, ipcRenderer } = require("electron");
require("../../oracle-watch.js")(ipcRenderer, ["on", "once"], (hit) => ipcRenderer.send("oracle:heard", hit));
const fixture = require("./fixture.js");
contextBridge.exposeInMainWorld("preload", Object.fromEntries(Object.entries(fixture).filter(([k]) => k.startsWith("call"))));
`,
);
fs.writeFileSync(
  path.join(project, "oracle-main.js"),
  `const { app, ipcMain } = require("electron");
const fs = require("fs");
let hits = [];
ipcMain.on("oracle:heard", (_event, hit) => heard.push(hit));
const heard = [];
require("./oracle-watch.js")(ipcMain, ["handle", "handleOnce", "on", "once"], (hit) => hits.push(hit));
app.disableHardwareAcceleration();
const fixture = require("./src/main/index.js");
const wait = (ms) => new Promise((done) => setTimeout(done, ms));
const result = { electron: process.versions.electron, calls: {}, heard: [] };
app.whenReady().then(async () => {
  await wait(1500);
  const run = (code) => fixture.main.webContents.executeJavaScript(code);
  const names = JSON.parse(await run('JSON.stringify({ page: Object.keys(modules.app).filter((k) => k.startsWith("call")), preload: Object.keys(preload) })'));
  for (const [file, list, from] of [["src/page/app.ts", names.page, "modules.app"], ["src/preload/index.ts", names.preload, "preload"]]) {
    for (const name of list) {
      hits = [];
      let failure = "";
      try {
        await run(\`Promise.resolve(\${from}.\${name}(true)).then(() => null)\`);
      } catch (e) {
        failure = String(e.message).replace(/^.*?Error: (?=No handler)/, "");
      }
      await wait(60);
      result.calls[file + "#" + name] = { hits: hits.map((h) => ({ channel: h.channel, at: h.at })), failure };
    }
  }
  hits = [];
  fixture.callReload();
  result.calls["src/main/index.ts#callReload"] = { hits, failure: "" };
  result.heard = heard;
  fs.writeFileSync(${JSON.stringify(args.out)}, JSON.stringify(result, null, 1) + "\\n");
  app.exit(0);
});
`,
);
const done = spawnSync(path.join(args.electron, "electron"), ["--no-sandbox", project], { stdio: "inherit", timeout: 60000 });
process.exit(done.status ?? 1);
