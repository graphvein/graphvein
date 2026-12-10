import { program, Command } from "commander";
function h1() {
  console.log("ran h1");
}
function h2() {
  console.log("ran h2");
}
function h3() {
  console.log("ran h3");
}
program.command("a").action(h1);
function ghost() {
  program.command("ghost").action(h2);
}
function dev() {
  program.command("devtool").action(h3);
}
if (process.env.FIXCLI_DEV) dev();
program.parse();
