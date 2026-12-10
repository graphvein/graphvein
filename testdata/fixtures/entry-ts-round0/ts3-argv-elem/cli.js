#!/usr/bin/env node
const { Command } = require("commander");
const path = require("path");

function home() {
  return path.dirname(path.resolve(process.argv[1]));
}

function runA() {
  if (home() !== "") console.log("ran runA");
}

const program = new Command("p");
program.command("a").action(runA);
program.parse();
