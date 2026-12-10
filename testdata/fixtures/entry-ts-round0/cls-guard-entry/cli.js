#!/usr/bin/env node
const { program } = require("commander");
function runRun() {
  console.log("ran runRun");
}
program.command("run").action(runRun);
// The guard in the program's own entry file: it holds.
if (require.main === module) program.parse();
