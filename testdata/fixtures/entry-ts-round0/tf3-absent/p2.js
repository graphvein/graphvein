#!/usr/bin/env node
const { Command } = require("commander");
const o = {};
const holder = [o];
holder.forEach((h) => {
  h.name = "b";
});
const program = new Command("p2");
program.command(o.name ?? "a").action(function runX() {
  console.log("ran runX");
});
program.parse();
