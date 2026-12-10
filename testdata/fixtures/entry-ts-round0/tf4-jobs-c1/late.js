#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("late");
program.command("a").action(function runA() {
  console.log("ran runA");
});
queueMicrotask(() => {
  throw new Error("stop");
});
async function main() {
  await null;
  program.parse();
}
main();
