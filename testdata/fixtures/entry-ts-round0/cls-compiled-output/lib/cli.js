import { program, Command } from "commander";
function runBuilt() {
  console.log("ran runBuilt");
}
program.command("built").action(runBuilt);
program.parse();
