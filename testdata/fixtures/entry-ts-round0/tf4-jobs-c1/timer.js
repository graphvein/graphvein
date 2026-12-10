#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("timer");
program.command("a").action(function runA() {
  console.log("ran runA");
});
setTimeout(() => {
  process.exit(3);
}, 0);
async function main() {
  await null;
  program.parse();
}
main();
