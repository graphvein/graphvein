#!/usr/bin/env node
import { Command } from "commander";
const program = new Command("p");
program.command("a").action(() => console.log("ran a"));
if (__filename === process.argv[1]) {
program.command("b").action(() => console.log("ran b"));
}
program.parse();
