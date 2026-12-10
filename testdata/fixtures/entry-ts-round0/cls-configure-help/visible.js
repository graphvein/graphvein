import { Command } from "commander";
function runA() {
  console.log("ran runA");
}
function runB() {
  console.log("ran runB");
}
const program = new Command();
program.name("visible").configureHelp({
  // Lists every child, hidden or not: help shows the hidden command.
  visibleCommands: (cmd) => cmd.commands,
});
program.command("b").description("b").action(runB);
program.command("a", { hidden: true }).description("a").action(runA);
program.parse();
