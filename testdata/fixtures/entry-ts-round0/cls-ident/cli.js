import { program, Command } from "commander";
function runA() {
  console.log("ran runA");
}
function runB() {
  console.log("ran runB");
}
function runC() {
  console.log("ran runC");
}
program["command"]("a").action(runA);
program.\u0063ommand("b").action(runB);
const key = "isDefault";
program.command("c", { [key]: true }).action(runC);
program.parse();
