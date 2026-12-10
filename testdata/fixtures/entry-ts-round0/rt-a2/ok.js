#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("ok");
function runA() {
  console.log("ran runA");
}
program.command("a").action(() => {
  if (process.argv.length > 99) console.log("many");
  runA();
});
program.command("b").action(function runB() {
  console.log("ran runB");
});
program.parse();
