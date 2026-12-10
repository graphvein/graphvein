#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("fn");
function runA() {
  console.log("ran runA");
}
program.command("a").action(runA);
function setup() {
  program.command("b").action(later);
}
setup();
const later = () => console.log("ran later");
program.parse();
