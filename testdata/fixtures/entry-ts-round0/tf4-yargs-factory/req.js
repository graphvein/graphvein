#!/usr/bin/env node
const y = require("yargs/yargs");
y.command("x", "x", {}, function runX() {
  console.log("ran runX");
});
y.parse();
