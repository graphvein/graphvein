#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("h1");
program.command("a").action(() => console.log("ran a"));
var later;
later.setup();
program.command("b").action(() => console.log("ran b"));
program.parse();
