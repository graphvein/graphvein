#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("ck");
program.command("a").action(function runA() {
  console.log("ran runA");
});
program.command(process.argv.length > 99 ? "a" : "b").action(function runB() {
  console.log("ran runB");
});
program.parse();
