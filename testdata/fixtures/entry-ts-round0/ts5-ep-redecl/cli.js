#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("p");
var x = 1;
let x = 2;
program.command("a").action(() => console.log("ran a"));
program.parse();
