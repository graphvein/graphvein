#!/usr/bin/env node
const { Command } = require("commander");
Object.assign(Object.getPrototypeOf({}), { hidden: true });
const program = new Command("p");
program.command("a", {}).action(() => console.log("ran a"));
program.command("b").action(() => console.log("ran b"));
program.parse();
