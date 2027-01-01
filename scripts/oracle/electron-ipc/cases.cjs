// The oracle of the small cases of Electron messages (ADR 0155): it starts
// each file of testdata/fixtures/electron-ipc/cases with a released Electron
// and writes which handler answers each function whose name starts with "call",
// and which listener hears each one whose name starts with "send".
// Fixtures only; it never runs code of another repository.
//
//   node cases.cjs --electron <folder of the Electron release> \
//     --cases <folder> --work <empty folder> --out <file>
//
// A case is one text file: a sentence, "run: <folders>" when it holds several
// apps, and the files below lines "-- name --". It needs a display; without
// one, start it with xvfb-run.
"use strict";
const fs = require("fs");
const path = require("path");
const { spawnSync } = require("child_process");

const args = {};
for (let i = 2; i < process.argv.length; i += 2) args[process.argv[i].slice(2)] = path.resolve(process.argv[i + 1]);

const watch = `const places = () => [...new Error().stack.matchAll(/case[\\\\/]([\\w./-]+\\.js):(\\d+)/g)].map((m) => m[1] + ":" + m[2]);
module.exports = (target, methods, report) => {
  let inside = false;
  for (const name of methods) {
    const original = target[name];
    target[name] = function (channel, run) {
      if (inside) return original.call(target, channel, run);
      const at = places();
      inside = true;
      const told = (...a) => { report({ channel, at }); return run(...a); };
      // removeListener looks for the function behind a listener there.
      told.listener = run;
      try {
        return original.call(target, channel, at.length === 0 ? run : told);
      } finally {
        inside = false;
      }
    };
  }
};
`;
const boot = (folder, out) => `const { app, BrowserWindow, ipcMain } = require("electron");
const fs = require("fs"), path = require("path");
let hits = [];
ipcMain.on("oracle:heard", (_event, hit) => hits.push(hit));
require("./watch.js")(ipcMain, ["handle", "handleOnce", "on", "once"], (hit) => hits.push(hit));
app.disableHardwareAcceleration();
const folder = path.join(__dirname, "case", ${JSON.stringify(folder)});
const main = require(path.join(folder, "main.js"));
const wait = (ms) => new Promise((done) => setTimeout(done, ms));
app.whenReady().then(async () => {
  const window = new BrowserWindow({ show: false, webPreferences: { sandbox: false, preload: path.join(__dirname, "preload.js"), additionalArguments: ["--case=" + folder] } });
  await window.loadFile(path.join(__dirname, "page.html"));
  const page = path.join(folder, "page.js");
  const run = (code) => window.webContents.executeJavaScript(code);
  const source = fs.existsSync(page) ? fs.readFileSync(page, "utf8") : "";
  if (source) await run(source + "\\nnull");
  const calls = {};
  const note = async (name, act) => {
    hits = [];
    let failure = "";
    try { await act(); } catch (e) { failure = String(e.message).replace(/^.*?Error: (?=No handler)/, "").split("\\n")[0]; }
    await wait(40);
    calls[name] = { hits, failure };
  };
  for (const name of JSON.parse(await run("JSON.stringify(Object.keys(preload))"))) await note("preload.js#" + name, () => run("Promise.resolve(preload." + name + "()).then(() => null)"));
  for (const m of source.matchAll(/^function (call\\w+)/gm)) await note("page.js#" + m[1], () => run("Promise.resolve(" + m[1] + "()).then(() => null)"));
  for (const name of Object.keys(main).filter((k) => k.startsWith("send"))) await note("main.js#" + name, () => main[name](window));
  fs.writeFileSync(${JSON.stringify(out)}, JSON.stringify(calls));
  app.exit(0);
});
`;
const preload = `const { contextBridge, ipcRenderer } = require("electron");
require("./watch.js")(ipcRenderer, ["on", "once"], (hit) => ipcRenderer.send("oracle:heard", hit));
const folder = process.argv.find((a) => a.startsWith("--case=")).slice(7);
const fixture = require("path").join(folder, "preload.js");
const own = require(fixture);
contextBridge.exposeInMainWorld("preload", Object.fromEntries(Object.entries(own).filter(([k]) => k.startsWith("call"))));
`;

const result = {};
for (const file of fs.readdirSync(args.cases).filter((f) => f.endsWith(".txt") && f !== "said.txt").sort()) {
  const name = file.slice(0, -4);
  const work = path.join(args.work, name);
  const [head, ...parts] = fs.readFileSync(path.join(args.cases, file), "utf8").split(/^-- (.+) --\n/m);
  for (let i = 0; i < parts.length; i += 2) {
    const to = path.join(work, "case", parts[i]);
    fs.mkdirSync(path.dirname(to), { recursive: true });
    fs.writeFileSync(to, parts[i + 1]);
    // A package of the case stands where Node looks for it.
    const m = /^([\w-]+-package)\//.exec(parts[i]);
    if (m) {
      const installed = path.join(work, "node_modules", parts[i]);
      fs.mkdirSync(path.dirname(installed), { recursive: true });
      fs.writeFileSync(installed, parts[i + 1]);
    }
  }
  fs.writeFileSync(path.join(work, "watch.js"), watch);
  fs.writeFileSync(path.join(work, "preload.js"), preload);
  fs.writeFileSync(path.join(work, "page.html"), "<!doctype html><title>case</title>");
  fs.writeFileSync(path.join(work, "package.json"), '{"name":"case","main":"boot.js"}');
  result[name] = {};
  for (const folder of (/^run: (.*)$/m.exec(head)?.[1] ?? ".").split(" ")) {
    const out = path.join(work, "out.json");
    fs.rmSync(out, { force: true });
    fs.writeFileSync(path.join(work, "boot.js"), boot(folder, out));
    const done = spawnSync(path.join(args.electron, "electron"), ["--no-sandbox", "--user-data-dir=" + path.join(work, "data"), work], { encoding: "utf8", timeout: 60000 });
    if (!fs.existsSync(out)) {
      process.stderr.write(name + " " + folder + ": no result\n" + done.stdout + done.stderr);
      process.exit(1);
    }
    for (const [call, v] of Object.entries(JSON.parse(fs.readFileSync(out, "utf8")))) result[name][(folder === "." ? "" : folder + "/") + call] = v;
  }
}
fs.writeFileSync(args.out, JSON.stringify(result, null, 1) + "\n");
