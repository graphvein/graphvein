#!/usr/bin/env node
import { Command } from "commander";
const program = new Command("p");
import { reg } from "./b.mjs";
program.command("a").action(() => console.log("ran a"));
export const shared = 1;
program.command("b").action(() => console.log("ran b"));
program.parse();
