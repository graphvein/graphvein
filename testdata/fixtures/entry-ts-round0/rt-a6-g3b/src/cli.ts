#!/usr/bin/env node
import { Command } from "commander";
const program = new Command("g3");
program.command("a").action(() => console.log("ran a"));
program.parse();
