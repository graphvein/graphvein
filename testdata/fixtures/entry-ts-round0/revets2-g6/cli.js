import { program, Command } from "commander";
function h1() {
  console.log("ran h1");
}
function h2() {
  console.log("ran h2");
}
program.command("a").action(h1);
function extra(p = program) {
  p.command("a").action(h2);
}
extra();
program.parse();
