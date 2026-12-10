#!/usr/bin/env node
import { Command } from "commander";
Error.prototype["info"] = function () {
  return this.message;
};
Object.prototype.hidden = true;
const program = new Command("p");
program.command("a", {}).action(() => console.log("ran a"));
program.command("b").action(() => console.log("ran b"));
program.parse();
