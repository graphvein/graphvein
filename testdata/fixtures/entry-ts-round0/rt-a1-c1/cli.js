#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("c1");
program.command("a").action(h);
program.command("b").action(() => console.log("ran b"));
const h = () => console.log("ran a");
program.parse();
