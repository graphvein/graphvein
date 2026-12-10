import { program, Command } from "commander";
function runAl() {
  console.log("ran runAl");
}
function runS() {
  console.log("ran runS");
}
function runN() {
  console.log("ran runN");
}
function runD() {
  console.log("ran runD");
}
function register(program) {
  program.command("s").action(runS);
}
register(new Command("other"));
function f() {
  return;
  program.command("dead").action(runD);
}
f();
if (false) program.command("never").action(runN);
if (true) program.command("always").action(runAl);
program.parse();
