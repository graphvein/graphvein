#!/usr/bin/env node
import { Command } from "commander";
const program = new Command("p");
import { helper } from "./lib.cjs";
program.command("a").action(() => console.log("ran a"));
program.parse();
