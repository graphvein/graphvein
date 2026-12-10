#!/usr/bin/env node
import yargs from "yargs";
import { hideBin } from "yargs/helpers";
const a = { command: "a", describe: undefined, desc: false, handler: () => console.log("ran a") };
const b = { command: "b", describe: null, desc: "shown", handler: () => console.log("ran b") };
const c = { command: "c", describe: 7, description: false, handler: () => console.log("ran c") };
yargs(hideBin(process.argv)).command(a).command(b).command(c).parse();
