#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("aw");
function prep(name) {
  program.command(name).action(function runPrep() {
    console.log("ran " + name);
  });
  return 1;
}
function register(_) {
  program.command("b").action(function runB() {
    console.log("ran runB");
  });
}
function noop() {}
const holder = {};
async function main() {
  register(await prep("a"));
}
async function second() {
  noop(prep("o"), await noop());
}
async function third() {
  const r = { a: prep("l"), b: await noop(), c: prep("t") };
  return r;
}
async function fourth() {
  holder.v = await prep("s");
}
main();
second();
third();
fourth();
program.parse();
