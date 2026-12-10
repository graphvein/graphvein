#!/usr/bin/env node
const { Command } = require("commander");

class BadInput extends Error {
  constructor(message) {
    super(message);
    Object.setPrototypeOf(this, BadInput.prototype);
  }
}

function runA() {
  try {
    throw new BadInput("x");
  } catch (e) {
    if (e instanceof BadInput) console.log("ran runA");
  }
}

const program = new Command("p");
program.command("a").action(runA);
program.parse();
