import { program, Command } from "commander";
function runA() {
  console.log("ran runA");
}
program.command("same").alias("same").action(runA);
program.parse();
