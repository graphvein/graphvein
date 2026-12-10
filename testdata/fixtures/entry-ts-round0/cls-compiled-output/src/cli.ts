import { program, Command } from "commander";
function runSource() {
  console.log("ran runSource");
}
program.command("source").action(runSource);
program.parse();
