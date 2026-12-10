#!/usr/bin/env node
const { Command } = require("commander");
require("./lib");
function runRun() {
  console.log("ran runRun");
}
const program = new Command();
program.name("dump").command("run").action(runRun);
program.parse();
