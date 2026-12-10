#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("p");
Array.prototype[Symbol.iterator] = function* () { yield "z"; };
const names = ["a", "b"];
for (const n of names) {
  program.command(n).action(() => console.log("ran " + n));
}
program.parse();
