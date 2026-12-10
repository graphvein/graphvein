#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("sync");
program.command("a").action(function runA() {
  console.log("ran runA");
});
queueMicrotask(() => {
  throw new Error("stop");
});
program.parse();
