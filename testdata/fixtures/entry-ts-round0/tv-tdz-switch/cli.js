#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("p");
program.command("a").action(() => console.log("ran a"));
switch (1) {
  case 1:
    x;
    break;
  case 2:
    let x = 1;
}
program.command("b").action(() => console.log("ran b"));
program.parse();
