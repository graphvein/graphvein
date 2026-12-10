#!/usr/bin/env node
import { Command } from "commander";
const program = new Command("typeof");
function runA() {
  console.log("ran runA");
}
program.command("a").action(runA);
if (typeof settings === "undefined") program.command("b").action(runA);
let settings = {};
program.parse();
