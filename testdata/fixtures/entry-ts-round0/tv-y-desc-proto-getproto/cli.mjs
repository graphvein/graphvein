#!/usr/bin/env node
import yargs from "yargs";
import { hideBin } from "yargs/helpers";
Object.getPrototypeOf({}).desc = "inherited";
const m0 = { command: "a",  handler: () => console.log("ran a") };
const m1 = { command: "b", describe: "s", handler: () => console.log("ran b") };
yargs(hideBin(process.argv)).command(m0).command(m1).parse();
