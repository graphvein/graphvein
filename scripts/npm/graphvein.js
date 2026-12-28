#!/usr/bin/env node
// Starts the graphvein program that the package of this system holds, and
// passes on arguments, standard input and output, signals and the exit code.
// It downloads nothing and changes nothing.
"use strict";

const { spawn } = require("node:child_process");
const os = require("node:os");

const systems = { win32: "Windows", darwin: "macOS", linux: "Linux" };
const system = `${process.platform}-${process.arch}`;

function stop(message) {
  console.error(message);
  process.exit(1);
}

if (!(process.platform in systems) || !["x64", "arm64"].includes(process.arch)) {
  stop(`Graphvein runs on Windows, macOS and Linux with an x64 or arm64 processor. This is ${system}.`);
}

let program;
try {
  program = require.resolve(`@graphvein/${system}/graphvein${process.platform === "win32" ? ".exe" : ""}`);
} catch {
  stop(
    `The package @graphvein/${system}, which holds the Graphvein program, is not installed.\n` +
      "It is an optional dependency of graphvein. Install graphvein again on this computer, with optional dependencies:\n" +
      "  npm install -g graphvein --include=optional",
  );
}

const child = spawn(program, process.argv.slice(2), { stdio: "inherit" });

// Ctrl+C reaches the program too, which ends in its own time; the launcher
// waits for it. SIGINT, SIGTERM and SIGHUP sent to the launcher alone are
// passed on. On Windows passing one on would end the program at once, so it is
// not done there.
const signals = ["SIGINT", "SIGTERM", "SIGHUP"];
for (const signal of signals) {
  process.on(signal, () => {
    if (process.platform !== "win32") child.kill(signal);
  });
}

child.on("error", (error) => stop(`Graphvein could not be started: ${error.message}`));
child.on("exit", (code, signal) => {
  if (signal === null) process.exit(code);
  // End the same way, so that the caller sees the signal.
  for (const s of signals) process.removeAllListeners(s);
  process.kill(process.pid, signal);
  setTimeout(() => process.exit(128 + (os.constants.signals[signal] || 0)), 100);
});
