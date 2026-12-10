#!/usr/bin/env node
const { program } = require("./prog");
require("r0-ts5-self-cond-node/reg");
program.command("a").action(() => console.log("ran a"));
program.parse();
