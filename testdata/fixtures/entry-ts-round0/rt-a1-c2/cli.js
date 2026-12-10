#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("c2");
program.command("b").action(() => console.log("ran b"));
program.command("a").action(new Handlers().run);
class Handlers { run() { console.log("ran a"); } }
program.parse();
