#!/usr/bin/env node
const { Command } = require("commander");
Object.prototype.name = "b";
const o = {};
const program = new Command("p3");
program.command(o.name ?? "a").action(function runX() {
  console.log("ran runX");
});
program.parse();
