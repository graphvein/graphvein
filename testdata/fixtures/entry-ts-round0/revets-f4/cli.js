import { program, Command } from "commander";
function runB() {
  console.log("ran runB");
}
function runC() {
  console.log("ran runC");
}
program.command("b", { isDefault: true }).action(runB);
program.command("c", { isDefault: true }).action(runC);
program.parse();
