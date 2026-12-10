#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("h5");
program.command("a").action(() => console.log("ran a"));
const s = "x";
s.notAMethod();
program.command("b").action(() => console.log("ran b"));
program.parse();
