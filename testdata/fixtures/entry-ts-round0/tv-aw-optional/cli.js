#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("p");
function prep(n) {
  program.command(n).action(() => console.log("ran " + n));
  return n;
}
function noop() {}
const holder = {};
async function main() {
  holder?.x?.(await noop(prep("a")), prep("b"));
}
main();
program.command("late").action(() => console.log("ran late"));
program.parse();
