#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("each");
function runA() {
  console.log("ran runA");
}
function runB() {
  console.log("ran runB");
}
program.command("a").action(runA);
program.command("b").action(runB);
[0].forEach(() => process.argv.splice(2, 1, "a"));
program.parse();
