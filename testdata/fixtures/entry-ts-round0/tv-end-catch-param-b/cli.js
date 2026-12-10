#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("p");
try {
  const v = null.x;
} catch ({ nope: { deeper } }) {
program.command("c").action(() => console.log("ran c"));
}
program.command("a").action(() => console.log("ran a"));
program.parse();
