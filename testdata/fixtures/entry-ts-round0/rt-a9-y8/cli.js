#!/usr/bin/env node
const yargs = require("yargs").default;
const { hideBin } = require("yargs/helpers");
yargs(hideBin(process.argv)).command("a", "a", {}, () => console.log("ran a")).parse();
