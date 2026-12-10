#!/usr/bin/env node
const { Command } = require("commander");

function plain(value) {
  const proto = Object.getPrototypeOf(value);
  return proto === Object.prototype || proto === null;
}

function runA() {
  if (plain({})) console.log("ran runA");
}

const program = new Command("p");
program.command("a").action(runA);
program.parse();
