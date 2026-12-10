#!/usr/bin/env node
import { Command } from "commander";
import { helper } from "./lib.js";
const program = new Command("cimp");
program.command("a").action(() => console.log("ran a"));
program.parse();
