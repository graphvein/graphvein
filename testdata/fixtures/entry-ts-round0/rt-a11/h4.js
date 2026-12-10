#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("h4");
program.command("a").action(() => console.log("ran a"));
const n = null;
n.x = 1;
program.command("b").action(() => console.log("ran b"));
program.parse();
