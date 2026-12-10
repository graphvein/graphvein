#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("t1");
try {
  undefinedFn();
  program.command("b").action(function runB() {
    console.log("ran runB");
  });
} catch (e) {}
try {
  if (process.env.FIXTRY) throw new Error("x");
  program.command("d").action(function runD() {
    console.log("ran runD");
  });
} catch (e) {}
program.command("c").action(function runC() {
  console.log("ran runC");
});
program.command("e").action(function runE() {
  console.log("ran runE");
});
program.parse();
