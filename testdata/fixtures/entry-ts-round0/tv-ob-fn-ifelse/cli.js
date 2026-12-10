#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("p");
function f() {
  if (process.env.X) {
    throw new Error("x");
  } else {
    throw new Error("y");
  }
}
program.command("a").action(() => console.log("ran a"));
f();
program.command("b").action(() => console.log("ran b"));
program.parse();
