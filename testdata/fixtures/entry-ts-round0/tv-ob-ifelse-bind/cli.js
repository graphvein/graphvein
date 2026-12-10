#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("p");
program.command("a").action(() => console.log("ran a"));
if (process.env.X) {
  const v = null.x;
} else {
  const w = null.y;
}
program.command("b").action(() => console.log("ran b"));
program.parse();
