#!/usr/bin/env node
const { Command } = require("commander");

function stub() {
  console.log("ran stub");
}

function runA() {
  console.log("ran runA");
}

const probe = new Command("q");
const proto = Object.getPrototypeOf(probe);
proto.parse = stub;

const program = new Command("c");
program.command("a").action(runA);
program.parse();
