#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("c21");
program.command("a").action(() => console.log("ran a"));
async function main() {
  await program.parseAsync();
}
main();
program.command("late").action(() => console.log("ran late"));
