#!/usr/bin/env node
const { Command } = require("commander");

function stub() {
  console.log("ran stub");
}

function runA() {
  console.log("ran runA");
}

Object.assign(Object.getPrototypeOf(new Command("q")), { parse: stub });

const program = new Command("c");
program.command("a").action(runA);
program.parse();
