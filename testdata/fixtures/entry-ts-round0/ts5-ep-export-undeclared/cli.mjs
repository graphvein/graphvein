#!/usr/bin/env node
import { Command } from "commander";
const program = new Command("p");
import { x } from "./m.mjs";
program.command("a").action(() => console.log("ran a"));
program.parse();
