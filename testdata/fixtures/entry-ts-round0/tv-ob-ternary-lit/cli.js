#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("p");
program.command("a").action(() => console.log("ran a"));
const v = 2 > 1 ? null.x : 0;
program.command("b").action(() => console.log("ran b"));
program.parse();
