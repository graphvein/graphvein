import { program, Command } from "commander";
function runLeaf() {
  console.log("ran runLeaf");
}
program.helpCommand("assist [cmd]");
const group = program.command("group");
group.command("leaf").action(runLeaf);
program.parse();
