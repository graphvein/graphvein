#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("p");
const orig = Array.prototype.values;
Array.prototype[Symbol.iterator] = function () { return orig.call(["z"]); };
const names = ["a", "b"];
for (const n of names) {
  program.command(n).action(() => console.log("ran " + n));
}
program.parse();
