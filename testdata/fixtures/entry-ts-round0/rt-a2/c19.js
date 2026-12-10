#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("c19");
function runA() {
  console.log("ran runA");
}
function runB() {
  console.log("ran runB");
}
program.command("a").action(runA);
program.command("b").action(runB);
const p = process;
p.argv = ["node", "x", "a"];
program.parse();
