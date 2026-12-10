#!/usr/bin/env node
const { Command } = require("commander");
const o = { other: 1 };
const program = new Command("p4");
program.command(o.name ?? "a").action(function runX() {
  console.log("ran runX");
});
program.command(o.title || "c").action(function runC() {
  console.log("ran runC");
});
program.parse();
