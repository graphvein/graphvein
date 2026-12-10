#!/usr/bin/env node
import { Command } from "commander";
const program = new Command("p");
async function f() { return { then() {} }; }
await f();
program.command("a").action(() => console.log("ran a"));
program.parse();
