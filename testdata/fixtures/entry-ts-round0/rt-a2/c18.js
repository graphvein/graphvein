#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("c18");
function runA() {
  console.log("ran runA");
}
function runB() {
  console.log("ran runB");
}
program.command("a").action(runA);
program.command("b").action(runB);
const fix = (v) => {
  v[2] = "a";
};
fix(process.argv);
program.parse();
