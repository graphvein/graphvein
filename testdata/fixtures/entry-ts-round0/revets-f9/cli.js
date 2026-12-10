import { program, Command } from "commander";
function runS() {
  console.log("ran runS");
}
const shared = new Command("shared").action(runS);
const g1 = program.command("g1");
const g2 = program.command("g2");
g1.addCommand(shared, { hidden: true });
g2.addCommand(shared);
program.parse();
