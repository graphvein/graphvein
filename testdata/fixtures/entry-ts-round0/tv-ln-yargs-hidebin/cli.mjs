#!/usr/bin/env node
import { Command } from "commander";
import { helper } from "./lib.json" with { type: "json" };
const program = new Command("p");
program.command("a").action(() => console.log("ran a"));
program.parse();
