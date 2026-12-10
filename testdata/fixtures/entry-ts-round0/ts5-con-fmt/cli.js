#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("p");
console.log("%s", { toString() { throw new Error("boom"); } });
program.command("a").action(() => console.log("ran a"));
program.parse();
