#!/usr/bin/env node
const { Command } = require("commander");
const O = Object;
O.prototype.isDefault = true;
const program = new Command("p");
program.command("a", {}).action(() => console.log("ran a"));
program.command("b").action(() => console.log("ran b"));
program.parse();
