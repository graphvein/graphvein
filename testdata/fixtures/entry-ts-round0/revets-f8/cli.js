import { program, Command } from "commander";
function runList() {
  console.log("ran runList");
}
program.command("list").action(runList);
program.command("install", "install things").alias("list");
program.parse();
