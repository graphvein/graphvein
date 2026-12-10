#!/usr/bin/env node
import "./b.mjs";
import { Command } from "commander";
export const program = new Command("p");
program.command("a").action(() => console.log("ran a"));
program.parse();
