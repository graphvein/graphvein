#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("p");
console.log("%s %d", "x", 1, { a: "b", n: [1, 2] }, null);
console.error({ nested: { list: ["q"] } });
program.command("a").action(() => console.log("ran a"));
program.parse();
