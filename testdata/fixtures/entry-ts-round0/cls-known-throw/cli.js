#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("near");
function runA() {
  console.log("ran runA");
}
function runB() {
  console.log("ran runB");
}
program.command("a").action(runA);
const cfg = {};
cfg.toString();
" x ".trim();
structuredClone({});
if (typeof notDeclared === "undefined") cfg.done = true;
const alias = cfg;
alias.init = () => {};
cfg.init();
program.command("b").action(runB);
program.parse();
