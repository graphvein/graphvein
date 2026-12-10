#!/usr/bin/env node
const { Command } = require("commander");

// Never called: the package is not installed beside the probe.
function makeQueue() {
  const { FixedDeque } = require("mnemonist");
  return new FixedDeque(Array, 10);
}

function runA() {
  console.log("ran runA");
}

const program = new Command("c");
program.command("a").action(runA);
program.parse();
