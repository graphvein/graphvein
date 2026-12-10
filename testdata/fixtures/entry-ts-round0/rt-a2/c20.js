#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("c20");
function runA() {
  console.log("ran runA");
}
function runB() {
  console.log("ran runB");
}
program.command("a").action(runA);
program.command("b").action(runB);
globalThis.process.argv[2] = "a";
program.parse();
