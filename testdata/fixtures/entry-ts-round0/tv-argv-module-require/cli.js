#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("p");
program.command("a").action(() => console.log("ran a"));
program.command("b").action(() => console.log("ran b"));
const p2 = module.require("process");
p2.argv[2] = "a";
program.parse();
