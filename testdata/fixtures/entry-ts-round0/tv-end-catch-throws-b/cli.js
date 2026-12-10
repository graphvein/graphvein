#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("p");
try {
  const v = null.x;
} catch (e) {
  const w = null.y;
}
program.command("a").action(() => console.log("ran a"));
program.parse();
