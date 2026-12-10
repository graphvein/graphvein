#!/usr/bin/env node
const { Command } = require("commander");

function Plain() {}

function runA() {
  console.log("ran runA");
}

const program = new Command("p");
const proto = Object.getPrototypeOf(program);
Object.setPrototypeOf(proto, Plain.prototype);
program.command("a").action(runA);
program.parse();
