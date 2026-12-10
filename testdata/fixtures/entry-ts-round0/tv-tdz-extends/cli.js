#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("p");
program.command("a").action(() => console.log("ran a"));
class A extends B {}
program.command("b").action(() => console.log("ran b"));
class B {}
program.parse();
