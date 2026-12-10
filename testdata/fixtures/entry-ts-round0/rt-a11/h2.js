#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("h2");
program.command("a").action(() => console.log("ran a"));
undeclaredHelper();
program.command("b").action(() => console.log("ran b"));
program.parse();
