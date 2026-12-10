#!/usr/bin/env node
import { Command } from "commander";
const program = new Command("p");
class K { constructor(private x: number) {} }
program.command("a").action(() => console.log("ran a"));
program.parse();
