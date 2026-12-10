#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("p");
program.command("a").action(() => console.log("ran a"));
const has = "x" in "abc";
program.command("b").action(() => console.log("ran b"));
program.parse();
