#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("p");
program.command("a").action(() => console.log("ran a"));
program.command("b").action(() => console.log("ran b"));
const o = { v: process.argv, fix() { this.v[2] = "a"; } };
o.fix();
program.parse();
