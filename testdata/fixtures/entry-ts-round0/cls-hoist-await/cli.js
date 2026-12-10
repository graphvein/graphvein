import { program, Command } from "commander";
function runA() {
  console.log("ran runA");
}
function runH() {
  console.log("ran runH");
}
function runT() {
  console.log("ran runT");
}
program.command("a").action(runA);
setup();
await Promise.resolve();
program.command("t").action(runT);
program.parse();
function setup() {
  program.command("h").action(runH);
}
