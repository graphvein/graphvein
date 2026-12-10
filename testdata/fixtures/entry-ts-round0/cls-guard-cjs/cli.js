#!/usr/bin/env node
const { program } = require("commander");
require("./lib");
function runRun() {
  console.log("ran runRun");
}
program.command("run").action(runRun);
program.parse();
