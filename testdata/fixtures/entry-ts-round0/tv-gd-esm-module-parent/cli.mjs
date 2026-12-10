#!/usr/bin/env node
import { Command } from "commander";
const program = new Command("p");
program.command("a").action(() => console.log("ran a"));
if (!module.parent) {
program.command("b").action(() => console.log("ran b"));
}
program.parse();
