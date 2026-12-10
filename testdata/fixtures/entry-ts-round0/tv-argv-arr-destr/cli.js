#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("p");
program.command("a").action(() => console.log("ran a"));
program.command("b").action(() => console.log("ran b"));
const [first, ...rest] = [process.argv];
first[2] = "a";
program.parse();
