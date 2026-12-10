import { program, Command } from "commander";
function runA() {
  console.log("ran runA");
}
program.command("d").nameFromFilename("/x/renamed.js").action(runA);
program.parse();
