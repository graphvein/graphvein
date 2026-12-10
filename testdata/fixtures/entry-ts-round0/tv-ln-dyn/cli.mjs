#!/usr/bin/env node
import { Command } from "commander";
const program = new Command("p");
program.command("a").action(() => console.log("ran a"));
await import("./bad.mjs");
program.parse();
