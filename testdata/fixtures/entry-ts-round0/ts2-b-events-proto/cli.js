#!/usr/bin/env node
const { EventEmitter } = require("node:events");
const { Command } = require("commander");
EventEmitter.prototype.on = function () {
  throw new Error("no listeners");
};
const program = new Command("p");
program.option("-v, --verbose");
program.command("a").action(() => console.log("ran a"));
program.command("b").action(() => console.log("ran b"));
program.parse();
