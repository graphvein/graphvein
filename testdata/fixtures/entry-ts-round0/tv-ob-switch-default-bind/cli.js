#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("p");
program.command("a").action(() => console.log("ran a"));
switch (process.env.X) {
  default: {
    const v = null.x;
  }
}
program.command("b").action(() => console.log("ran b"));
program.parse();
