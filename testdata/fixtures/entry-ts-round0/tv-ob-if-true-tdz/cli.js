#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("p");
program.command("a").action(() => console.log("ran a"));
if (true) {
  later;
}
program.command("b").action(() => console.log("ran b"));
const later = 1;
program.parse();
