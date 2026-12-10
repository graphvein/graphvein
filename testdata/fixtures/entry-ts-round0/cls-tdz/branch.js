#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("branch");
function runA() {
  console.log("ran runA");
}
function runB() {
  console.log("ran runB");
}
program.command("a").action(runA);
if (process.env.FIXTDZ) console.log(h);
program.command("b").action(runB);
const h = runA;
program.parse();
