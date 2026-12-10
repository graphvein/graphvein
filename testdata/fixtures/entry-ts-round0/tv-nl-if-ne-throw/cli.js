#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("p");
program.command("a").action(() => console.log("ran a"));
if ("a" !== "b") {
  throw new Error("x");
}
program.command("b").action(() => console.log("ran b"));
program.parse();
