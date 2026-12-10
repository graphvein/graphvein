#!/usr/bin/env node
const { Command } = require("commander");
function setName(t) {
  t.name = "b";
}
const o = {};
setName.call(null, o);
const program = new Command("p1");
program.command(o.name ?? "a").action(function runX() {
  console.log("ran runX");
});
program.parse();
