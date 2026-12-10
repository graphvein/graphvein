import { program, Command } from "commander";
function runB() {
  console.log("ran runB");
}
program.command("Build").action(runB);
program.parse();
