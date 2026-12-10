import { program, Command } from "commander";
function h1() {
  console.log("ran h1");
}
function h2() {
  console.log("ran h2");
}
const a = program.command("a").action(h1);
const holder = {};
holder.cmd = a;
holder.cmd.action(h2);
for (const c of [a]) c.alias("ax");
program.parse();
