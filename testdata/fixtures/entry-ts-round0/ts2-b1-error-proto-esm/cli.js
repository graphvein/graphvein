#!/usr/bin/env node
import { Command } from "commander";
import { BadRequest } from "./errors.js";

function runA() {
  console.log("ran runA");
}
function runB() {
  console.log("ran runB");
  console.log("info", new BadRequest("x").info().message);
}
const program = new Command("p");
program.command("a").action(runA);
program.command("b").action(runB);
program.parse();
