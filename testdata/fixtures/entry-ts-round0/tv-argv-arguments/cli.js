#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("p");
program.command("a").action(() => console.log("ran a"));
program.command("b").action(() => console.log("ran b"));
function fix() { arguments[0][2] = "a"; }
fix(process.argv);
program.parse();
