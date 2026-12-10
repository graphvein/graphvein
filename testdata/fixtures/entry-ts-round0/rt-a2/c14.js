#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("c14");
function runA() {
  console.log("ran runA");
}
function runB() {
  console.log("ran runB");
}
program.command("a").action(runA);
program.command("b").action(runB);
const argv = process.argv;
argv[2] = "a";
program.parse(argv);
