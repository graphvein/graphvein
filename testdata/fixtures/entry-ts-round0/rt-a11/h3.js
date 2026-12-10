#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("h3");
program.command("a").action(() => console.log("ran a"));
const cfg = {};
cfg.init();
program.command("b").action(() => console.log("ran b"));
program.parse();
