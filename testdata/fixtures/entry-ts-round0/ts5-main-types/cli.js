#!/usr/bin/env node
const { program } = require("./prog");
require("./lib");
program.command("a").action(() => console.log("ran a"));
program.parse();
