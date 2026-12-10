#!/usr/bin/env node
import { Command } from "commander";
const program = new Command("p");
program.command("a").action(() => console.log("ran a"));
if (require.main === module) {
program.command("c").action(() => console.log("ran c"));
}
program.command("b").action(() => console.log("ran b"));
program.parse();
