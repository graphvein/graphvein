#!/usr/bin/env node
const yargs = require("yargs/yargs");
const { hideBin } = require("yargs/helpers").default;
yargs(hideBin(process.argv)).command("a", "a", {}, () => console.log("ran a")).parse();
