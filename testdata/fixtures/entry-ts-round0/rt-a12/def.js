#!/usr/bin/env node
import commander from "commander";
const program = new commander.Command("def");
program.command("a").action(() => console.log("ran a"));
program.parse();
