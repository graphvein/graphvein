import { program, Command } from "commander";
function buildA() {
  console.log("ran buildA");
}
program.command("build").action(buildA);
program.parse();
