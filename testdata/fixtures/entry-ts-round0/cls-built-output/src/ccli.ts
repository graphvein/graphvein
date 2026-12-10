import { Command } from "commander";
function runC() {
  console.log("ran runC");
}
export function run() {
  const program = new Command();
  program.command("c").action(runC);
  program.parse();
}
