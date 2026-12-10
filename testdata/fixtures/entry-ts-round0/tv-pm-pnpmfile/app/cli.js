#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("p");
program.command("a").action(() => console.log("ran a1"));
program.command("a").action(() => console.log("ran a2"));
program.command("b").action(() => console.log("ran b"));
program.parse();
