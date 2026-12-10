#!/usr/bin/env node
const { Command } = require("commander");
Error.prototype["info"] = function () {
  return { message: this.message || "" };
};
const program = new Command("p");
program.command("a").action(() => console.log("ran a"));
program.command("b").action(() => console.log("ran b"));
program.parse();
