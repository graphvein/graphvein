#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("p");
const m = import.meta;
program.command("a").action(() => console.log("ran a"));
program.parse();
