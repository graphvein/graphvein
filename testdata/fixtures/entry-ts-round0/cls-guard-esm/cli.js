#!/usr/bin/env node
import { program } from "commander";
import "./lib.js";
function runRun() {
  console.log("ran runRun");
}
program.command("run").action(runRun);
program.parse();
