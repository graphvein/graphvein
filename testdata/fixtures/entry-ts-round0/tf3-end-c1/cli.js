#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("c1");
program.command("a").action(function runA() {
  console.log("ran runA");
});
if (process.env.FIXTHROW) {
  throw new Error("stop");
}
program.command("b").action(function runB() {
  console.log("ran runB");
});
program.parse();
