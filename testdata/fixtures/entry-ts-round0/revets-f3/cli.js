import { program, Command } from "commander";
function runMove() {
  console.log("ran runMove");
}
const other = new Command("other");
const move = other.command("move [src]").action(runMove);
program.addCommand(move);
program.parse();
