// Checks an installed launcher: arguments, output, exit code, standard input
// and signals pass through it unchanged. Run by scripts/test-npm.sh.
//
//   node check.cjs LAUNCHER VERSION FOLDER
"use strict";
const assert = require("node:assert/strict");
const { spawn, spawnSync } = require("node:child_process");
const fs = require("node:fs");
const path = require("node:path");

const [launcher, version, folder] = process.argv.slice(2);
const node = process.execPath;
const run = (args, options) => spawnSync(node, [launcher, ...args], { encoding: "utf8", ...options });

const shown = run(["version"]);
assert.equal(shown.stdout.split("\n")[0], `graphvein ${version}`);
assert.equal(shown.status, 0);
const unknown = run(["no such command"]);
assert.equal(unknown.status, 2);
assert.match(unknown.stderr, /unknown command "no such command"/);

const repository = path.join(folder, "a repository");
fs.mkdirSync(repository, { recursive: true });
fs.writeFileSync(path.join(repository, "a.js"), "export function hello() {}\n");
const env = { ...process.env, GRAPHVEIN_STORE_DIR: path.join(folder, "stores"), GRAPHVEIN_WORKSPACE_FILE: path.join(folder, "workspace.yaml") };
const indexed = run(["index", repository], { env });
assert.equal(indexed.status, 0, indexed.stderr);

// An MCP session on standard input and output, ended by closing the input
// once the answer is there.
async function session() {
  const server = spawn(node, [launcher, "mcp", repository], { env, stdio: ["pipe", "pipe", "inherit"] });
  const ended = new Promise((resolve) => server.on("exit", (code) => resolve(code)));
  const answer = new Promise((resolve) => {
    let text = "";
    server.stdout.on("data", (data) => {
      text += data;
      if (text.includes("\n")) resolve(JSON.parse(text.split("\n")[0]));
    });
    ended.then((code) => resolve({ ended: code }));
  });
  const params = { protocolVersion: "2025-06-18", capabilities: {}, clientInfo: { name: "check", version: "1" } };
  server.stdin.write(JSON.stringify({ jsonrpc: "2.0", id: 1, method: "initialize", params }) + "\n");
  assert.match((await answer).result.serverInfo.name, /graphvein/i);
  server.stdin.end();
  assert.equal(await ended, 0);
}

// A signal to the launcher alone ends the server behind it. Windows has no
// such signals.
async function signals() {
  for (const signal of ["SIGINT", "SIGTERM"]) {
    const server = spawn(node, [launcher, "serve", "--addr", "127.0.0.1:0", repository], { env, stdio: ["ignore", "pipe", "pipe"] });
    let text = "";
    const address = await new Promise((resolve, reject) => {
      const read = (data) => {
        text += data;
        const found = /http:\/\/127\.0\.0\.1:\d+/.exec(text);
        if (found) resolve(found[0]);
      };
      server.stdout.on("data", read);
      server.stderr.on("data", read);
      server.on("exit", () => reject(new Error("serve ended: " + text)));
    });
    assert.ok((await fetch(address)).ok);
    server.removeAllListeners("exit");
    const ended = new Promise((resolve) => server.on("exit", (code, by) => resolve([code, by])));
    server.kill(signal);
    // Graphvein ends itself on Ctrl+C; another signal ends it as it would without the launcher.
    assert.deepEqual(await ended, signal === "SIGINT" ? [0, null] : [null, "SIGTERM"]);
    await assert.rejects(fetch(address), `the server still answers after ${signal}`);
  }
}
session().then(() => (process.platform === "win32" ? undefined : signals())).then(
  () => console.log("The npm launcher passes everything through."),
  (error) => {
    console.error(error);
    process.exit(1);
  },
);
