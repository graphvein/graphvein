import { program, Command } from "commander";
function h1() {
  console.log("ran h1");
}
function h2() {
  console.log("ran h2");
}
program.command("a").action(h1);
function later() {
  program.command("late").action(h2);
}
program.parse();
later();
