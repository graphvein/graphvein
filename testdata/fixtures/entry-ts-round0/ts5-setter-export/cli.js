#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("p");
const m = require("./m");
program.command("a").action(() => console.log("ran a"));
program.parse();
