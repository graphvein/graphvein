#!/usr/bin/env node
const { Command } = require("commander");
const program = new Command("f1");
program.command("a").action(() => console.log("ran a"));
outer: {
  break outer;
  program.command("dead1").action(() => console.log("ran dead1"));
}
do {
  break;
  program.command("dead2").action(() => console.log("ran dead2"));
} while (false);
switch ("x") {
  case "y":
    program.command("dead3").action(() => console.log("ran dead3"));
}
while (false) { program.command("dead4").action(() => console.log("ran dead4")); }
for (const k of []) { program.command("dead5").action(() => console.log("ran dead5")); }
function f() { return; program.command("dead6"); }
f();
try { throw new Error("x"); program.command("dead7"); } catch {}
program.parse();
